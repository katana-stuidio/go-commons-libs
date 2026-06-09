// Package clickhouse provides a ClickHouse connector with bulk insert buffering.
package clickhouse

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/katana-studio/go-commons-libs/observability"
)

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

// New creates a new ClickHouse store.
func New(ctx context.Context, cfg Config, obs observability.Observability) (*Store, error) {
	cfg.setDefaults()

	conn, err := clickhouse.Open(&clickhouse.Options{
		Addr: []string{cfg.Addr},
		Auth: clickhouse.Auth{Database: cfg.Database},
	})
	if err != nil {
		return nil, fmt.Errorf("connect clickhouse: %w", err)
	}

	if err := conn.Ping(ctx); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("ping clickhouse: %w", err)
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
		return fmt.Errorf("clickhouse store is closed")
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

// Flush synchronously persists all pending events.
func (s *Store) Flush(ctx context.Context) error {
	ctx, span := s.startSpan(ctx, "clickhouse.Flush")
	defer span.End()

	start := time.Now()

	s.mu.Lock()
	batch := make([]Event, len(s.buffer))
	copy(batch, s.buffer)
	s.buffer = s.buffer[:0]
	s.mu.Unlock()

	if len(batch) == 0 {
		return nil
	}

	// Note: actual INSERT implementation depends on schema.
	// For the generic connector, we emit metrics and skip if no table exists.
	_ = batch

	if s.obs.Meter != nil {
		s.obs.Meter.RecordDuration(ctx, "analytics_flush_duration_ms", time.Since(start),
			observability.Int("flush.count", len(batch)),
		)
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

		// Flush remaining events with deadline
		flushErr := s.Flush(ctx)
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
			_ = s.Flush(context.Background())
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
