// Package clickhouse provides a ClickHouse connector with bulk insert buffering.
//
// Events are buffered in memory and persisted in batches to a generic table
// (timestamp, name, payload JSON). The target table must exist on the server,
// or Config.AutoCreateTable must be set so the constructor creates it.
//
// Plaintext connections without a password (the defaults) are suitable only
// for local development. Production deployments should set Config.Username,
// Config.Password and Config.TLSConfig. Never log a Config value, as it
// contains credentials; the library itself never logs them.
package clickhouse

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sync"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/katana-studio/go-commons-libs/observability"
)

// ErrClosed is returned when an operation is attempted on a closed store.
var ErrClosed = errors.New("clickhouse: store is closed")

// tableNamePattern matches valid ClickHouse table identifiers. It exists to
// reject names that could break or inject SQL, since identifiers cannot be
// parameterized in INSERT/DDL statements.
var tableNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Config holds ClickHouse connection settings.
type Config struct {
	// Addr is the ClickHouse server address (default: localhost:9000).
	Addr string
	// Database is the database name (default: default).
	Database string
	// BatchSize is the number of events to trigger automatic flush (default: 1000).
	BatchSize int
	// FlushInterval is the maximum time between automatic flushes (default: 5s).
	FlushInterval time.Duration
	// Table is the destination table for events (default: analytics_events).
	// It must match ^[A-Za-z_][A-Za-z0-9_]*$ because identifiers cannot be
	// parameterized.
	Table string
	// AutoCreateTable, when true, makes New run the generic CREATE TABLE IF NOT
	// EXISTS DDL before returning (default: false). Opt-in: creating tables as a
	// constructor side effect requires appropriate server permissions.
	AutoCreateTable bool
	// MaxBufferEvents caps how many events are retained in the buffer across
	// consecutive flush failures (default: 10 x BatchSize). Above the cap, the
	// oldest events are dropped and the analytics_events_dropped metric is emitted.
	MaxBufferEvents int
	// OnFlushError is an optional hook invoked with the error when a
	// background (ticker) flush fails (default: nil, error discarded). It runs on
	// the ticker goroutine, so it must be lightweight and safe for concurrent use.
	OnFlushError func(error)
	// Username is the authentication user (default: default).
	Username string
	// Password is the authentication password (default: empty).
	Password string
	// TLSConfig enables TLS on the native protocol when non-nil (default: nil
	// = plaintext). It is injected ready by the caller, following the
	// redis.Config pattern: the caller controls CAs, certificates and
	// versions, and the library never sets InsecureSkipVerify on its own.
	TLSConfig *tls.Config
	// DialTimeout is the timeout for establishing a connection (default: 5s).
	// Values <= 0 fall back to the default, which is more forgiving than the
	// driver's implicit 1s for real networks and container startup latency.
	DialTimeout time.Duration
}

func (c *Config) setDefaults() {
	if c.Addr == "" {
		c.Addr = "localhost:9000"
	}
	if c.Database == "" {
		c.Database = "default"
	}
	if c.BatchSize <= 0 {
		c.BatchSize = 1000
	}
	if c.FlushInterval <= 0 {
		c.FlushInterval = 5 * time.Second
	}
	if c.Table == "" {
		c.Table = "analytics_events"
	}
	if c.MaxBufferEvents <= 0 {
		c.MaxBufferEvents = 10 * c.BatchSize
	}
	if c.Username == "" {
		c.Username = "default"
	}
	if c.DialTimeout <= 0 {
		c.DialTimeout = 5 * time.Second
	}
}

// options builds the clickhouse-go driver options from the config. It is a
// pure function of the receiver, kept separate from New so the auth, TLS and
// dial timeout wiring can be unit tested without a server.
func (c *Config) options() *clickhouse.Options {
	return &clickhouse.Options{
		Addr: []string{c.Addr},
		Auth: clickhouse.Auth{
			Database: c.Database,
			Username: c.Username,
			Password: c.Password,
		},
		TLS:         c.TLSConfig,
		DialTimeout: c.DialTimeout,
	}
}

// createTableDDL returns the DDL for the generic events table.
func createTableDDL(table string) string {
	return "CREATE TABLE IF NOT EXISTS " + table +
		" (timestamp DateTime64(3), name String, payload String)" +
		" ENGINE = MergeTree ORDER BY (timestamp, name)"
}

// Event is a generic event for analytics storage.
type Event struct {
	Timestamp time.Time
	Name      string
	Payload   map[string]any
}

// AnalyticsStore defines the interface for analytics storage.
type AnalyticsStore interface {
	RecordEvent(ctx context.Context, event Event) error
	Flush(ctx context.Context) error
	Shutdown(ctx context.Context) error
}

// Store implements AnalyticsStore using clickhouse-go with internal buffering.
type Store struct {
	conn   driver.Conn
	obs    observability.Observability
	buffer []Event
	mu     sync.Mutex
	ticker *time.Ticker
	stop   chan struct{}
	wg     sync.WaitGroup
	closed atomicBool
	close  sync.Once
	cfg    Config
}

// New creates a new ClickHouse store. The target table must already exist on
// the server unless cfg.AutoCreateTable is true, in which case New runs the
// generic CREATE TABLE IF NOT EXISTS DDL after pinging the server.
func New(ctx context.Context, cfg Config, obs observability.Observability) (*Store, error) {
	cfg.setDefaults()

	if !tableNamePattern.MatchString(cfg.Table) {
		return nil, fmt.Errorf("clickhouse: invalid table name %q: must match %s", cfg.Table, tableNamePattern)
	}

	conn, err := clickhouse.Open(cfg.options())
	if err != nil {
		return nil, fmt.Errorf("connect clickhouse: %w", err)
	}

	if err := conn.Ping(ctx); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("ping clickhouse: %w", err)
	}

	if cfg.AutoCreateTable {
		if err := conn.Exec(ctx, createTableDDL(cfg.Table)); err != nil {
			_ = conn.Close()
			return nil, fmt.Errorf("clickhouse: create table %q: %w", cfg.Table, err)
		}
	}

	s := &Store{
		conn:   conn,
		obs:    obs,
		buffer: make([]Event, 0, cfg.BatchSize),
		stop:   make(chan struct{}),
		cfg:    cfg,
	}

	s.ticker = time.NewTicker(cfg.FlushInterval)
	s.wg.Add(1)
	go s.backgroundFlush()

	return s, nil
}

// RecordEvent adds an event to the buffer for bulk insertion.
func (s *Store) RecordEvent(ctx context.Context, event Event) error {
	if s.closed.Load() {
		return fmt.Errorf("%w", ErrClosed)
	}

	ctx, span := s.startSpan(ctx, "clickhouse.RecordEvent")
	defer span.End()

	start := time.Now()

	s.mu.Lock()
	s.buffer = append(s.buffer, event)
	shouldFlush := len(s.buffer) >= s.cfg.BatchSize
	s.mu.Unlock()

	if s.obs.Meter != nil {
		s.obs.Meter.RecordDuration(ctx, "analytics_record_duration_ms", time.Since(start),
			observability.String("event.name", event.Name),
		)
	}

	if shouldFlush {
		return s.Flush(ctx)
	}
	return nil
}

// Flush synchronously persists all pending events with a single INSERT batch
// into the configured table, respecting the context deadline.
//
// If the INSERT fails, the batch is requeued at the front of the buffer for
// the next flush cycle, up to Config.MaxBufferEvents; the oldest events beyond
// the cap are dropped and reported via the analytics_events_dropped metric.
// Because a network failure after a partial commit is indistinguishable from a
// pre-commit failure, a requeued batch may produce duplicate rows; analytics
// workloads are expected to tolerate this (ReplicatedMergeTree tables dedup
// identical blocks natively).
func (s *Store) Flush(ctx context.Context) error {
	if s.closed.Load() {
		return fmt.Errorf("%w", ErrClosed)
	}
	return s.flush(ctx)
}

// flush is the internal flush path used by Flush, Shutdown and the background
// ticker. Unlike Flush it does not check the closed flag, so Shutdown can
// still persist pending events after marking the store closed.
func (s *Store) flush(ctx context.Context) error {
	ctx, span := s.startSpan(ctx, "clickhouse.Flush")
	defer span.End()

	start := time.Now()

	n, err := s.flushBuffer(ctx, s.insertBatch)
	if err != nil {
		span.RecordError(err)
	}

	if n > 0 && s.obs.Meter != nil {
		s.obs.Meter.RecordDuration(ctx, "analytics_flush_duration_ms", time.Since(start),
			observability.Int("flush.count", n),
		)
	}

	return err
}

// flushBuffer swaps the current buffer out (O(1)) and inserts it with insertFn.
// On failure it requeues the batch at the front of the buffer, dropping the
// oldest events beyond MaxBufferEvents, and returns the insert error wrapped.
// It returns the number of events in the flushed batch.
func (s *Store) flushBuffer(ctx context.Context, insertFn func(context.Context, []Event) error) (int, error) {
	s.mu.Lock()
	batch := s.buffer
	s.buffer = make([]Event, 0, s.cfg.BatchSize)
	s.mu.Unlock()

	if len(batch) == 0 {
		return 0, nil
	}

	if err := insertFn(ctx, batch); err != nil {
		dropped := s.requeue(batch)
		if dropped > 0 && s.obs.Meter != nil {
			s.obs.Meter.IncrementCounter(ctx, "analytics_events_dropped",
				observability.Int("dropped.count", dropped),
			)
		}
		return len(batch), fmt.Errorf("clickhouse: insert batch of %d events (%d dropped): %w", len(batch), dropped, err)
	}
	return len(batch), nil
}

// requeue puts batch back at the front of the buffer, preserving event order.
// If the buffer exceeds MaxBufferEvents, the oldest events are dropped; it
// returns the number of dropped events.
func (s *Store) requeue(batch []Event) int {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.buffer = append(batch, s.buffer...)
	if len(s.buffer) <= s.cfg.MaxBufferEvents {
		return 0
	}
	dropped := len(s.buffer) - s.cfg.MaxBufferEvents
	s.buffer = s.buffer[dropped:]
	return dropped
}

// insertBatch persists events into the configured table with a single INSERT
// statement via the driver's batch API, serializing Payload as JSON.
func (s *Store) insertBatch(ctx context.Context, batch []Event) error {
	b, err := s.conn.PrepareBatch(ctx, "INSERT INTO "+s.cfg.Table)
	if err != nil {
		return fmt.Errorf("prepare batch: %w", err)
	}
	for _, ev := range batch {
		payload, err := json.Marshal(ev.Payload)
		if err != nil {
			return fmt.Errorf("marshal payload of event %q: %w", ev.Name, err)
		}
		if err := b.Append(ev.Timestamp, ev.Name, string(payload)); err != nil {
			return fmt.Errorf("append event %q: %w", ev.Name, err)
		}
	}
	if err := b.Send(); err != nil {
		return fmt.Errorf("send batch: %w", err)
	}
	return nil
}

// Shutdown flushes pending events and closes the store. Idempotent.
func (s *Store) Shutdown(ctx context.Context) error {
	var err error
	s.close.Do(func() {
		s.closed.Store(true)
		s.ticker.Stop()
		close(s.stop)

		// Flush remaining events with deadline via the internal path, which
		// bypasses the ErrClosed guard.
		flushErr := s.flush(ctx)
		if flushErr != nil {
			err = flushErr
		}

		done := make(chan struct{})
		go func() {
			s.wg.Wait()
			close(done)
		}()

		select {
		case <-done:
		case <-ctx.Done():
			if err == nil {
				err = ctx.Err()
			}
		}

		if closeErr := s.conn.Close(); closeErr != nil && err == nil {
			err = closeErr
		}
	})
	return err
}

// HealthCheck verifies the ClickHouse connection is active.
func (s *Store) HealthCheck(ctx context.Context) error {
	return s.conn.Ping(ctx)
}

func (s *Store) backgroundFlush() {
	defer s.wg.Done()
	for {
		select {
		case <-s.ticker.C:
			ctx, cancel := context.WithTimeout(context.Background(), s.cfg.FlushInterval)
			err := s.flush(ctx)
			cancel()
			if err != nil && s.cfg.OnFlushError != nil {
				s.cfg.OnFlushError(err)
			}
		case <-s.stop:
			return
		}
	}
}

func (s *Store) startSpan(ctx context.Context, name string) (context.Context, observability.Span) {
	if s.obs.Tracer == nil {
		return ctx, &noopSpan{}
	}
	return s.obs.Tracer.Start(ctx, name)
}

type noopSpan struct{}

func (n *noopSpan) End()                                     {}
func (n *noopSpan) SetAttributes(...observability.Attribute) {}
func (n *noopSpan) RecordError(error)                        {}

type atomicBool struct {
	v bool
	m sync.RWMutex
}

func (a *atomicBool) Store(v bool) {
	a.m.Lock()
	a.v = v
	a.m.Unlock()
}

func (a *atomicBool) Load() bool {
	a.m.RLock()
	defer a.m.RUnlock()
	return a.v
}
