package clickhouse

import (
	"context"
	"crypto/tls"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/katana-studio/go-commons-libs/observability"
	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func TestConfigDefaults(t *testing.T) {
	cfg := Config{}
	cfg.setDefaults()
	if cfg.Addr != "localhost:9000" {
		t.Errorf("Addr = %q, want localhost:9000", cfg.Addr)
	}
	if cfg.Database != "default" {
		t.Errorf("Database = %q, want default", cfg.Database)
	}
	if cfg.BatchSize != 1000 {
		t.Errorf("BatchSize = %d, want 1000", cfg.BatchSize)
	}
	if cfg.FlushInterval != 5*time.Second {
		t.Errorf("FlushInterval = %v, want 5s", cfg.FlushInterval)
	}
	if cfg.Table != "analytics_events" {
		t.Errorf("Table = %q, want analytics_events", cfg.Table)
	}
	if cfg.MaxBufferEvents != 10*cfg.BatchSize {
		t.Errorf("MaxBufferEvents = %d, want %d", cfg.MaxBufferEvents, 10*cfg.BatchSize)
	}
	if cfg.AutoCreateTable {
		t.Error("AutoCreateTable default should be false")
	}
	if cfg.OnFlushError != nil {
		t.Error("OnFlushError default should be nil")
	}
	if cfg.Username != "default" {
		t.Errorf("Username = %q, want default", cfg.Username)
	}
	if cfg.Password != "" {
		t.Errorf("Password = %q, want empty", cfg.Password)
	}
	if cfg.TLSConfig != nil {
		t.Error("TLSConfig default should be nil")
	}
	if cfg.DialTimeout != 5*time.Second {
		t.Errorf("DialTimeout = %v, want 5s", cfg.DialTimeout)
	}
}

func TestConfigOptions(t *testing.T) {
	tlsCfg := &tls.Config{ServerName: "ch.example.com"}
	cfg := Config{
		Addr:        "localhost:9440",
		Database:    "analytics",
		Username:    "svc",
		Password:    "secret",
		TLSConfig:   tlsCfg,
		DialTimeout: 7 * time.Second,
	}
	opts := cfg.options()
	if len(opts.Addr) != 1 || opts.Addr[0] != cfg.Addr {
		t.Errorf("Addr = %v, want [%s]", opts.Addr, cfg.Addr)
	}
	if opts.Auth.Database != "analytics" {
		t.Errorf("Auth.Database = %q, want analytics", opts.Auth.Database)
	}
	if opts.Auth.Username != "svc" {
		t.Errorf("Auth.Username = %q, want svc", opts.Auth.Username)
	}
	if opts.Auth.Password != "secret" {
		t.Errorf("Auth.Password = %q, want secret", opts.Auth.Password)
	}
	if opts.TLS != tlsCfg {
		t.Errorf("TLS = %v, want the exact *tls.Config passed in", opts.TLS)
	}
	if opts.DialTimeout != 7*time.Second {
		t.Errorf("DialTimeout = %v, want 7s", opts.DialTimeout)
	}
}

func TestConfigOptions_Defaults(t *testing.T) {
	cfg := Config{}
	cfg.setDefaults()
	opts := cfg.options()
	if opts.Auth.Database != "default" {
		t.Errorf("Auth.Database = %q, want default", opts.Auth.Database)
	}
	if opts.Auth.Username != "default" {
		t.Errorf("Auth.Username = %q, want default", opts.Auth.Username)
	}
	if opts.Auth.Password != "" {
		t.Errorf("Auth.Password = %q, want empty", opts.Auth.Password)
	}
	if opts.TLS != nil {
		t.Errorf("TLS = %v, want nil (plaintext)", opts.TLS)
	}
	if opts.DialTimeout != 5*time.Second {
		t.Errorf("DialTimeout = %v, want 5s", opts.DialTimeout)
	}
}

func TestNew_InvalidTableName(t *testing.T) {
	ctx := context.Background()
	for _, table := range []string{`"; DROP TABLE users`, "foo;bar", "1table", "my-table", "my table"} {
		_, err := New(ctx, Config{Addr: "localhost:9000", Table: table}, observability.NoOp())
		if err == nil {
			t.Errorf("table %q: expected validation error, got nil", table)
		}
	}
}

func TestCreateTableDDL(t *testing.T) {
	got := createTableDDL("analytics_events")
	want := "CREATE TABLE IF NOT EXISTS analytics_events " +
		"(timestamp DateTime64(3), name String, payload String) " +
		"ENGINE = MergeTree ORDER BY (timestamp, name)"
	if got != want {
		t.Errorf("DDL = %q, want %q", got, want)
	}
}

// newTestStore builds a Store without a server connection, for buffer-level
// unit tests that inject the insert function directly.
func newTestStore(cfg Config) *Store {
	cfg.setDefaults()
	return &Store{
		obs:    observability.NoOp(),
		buffer: make([]Event, 0, cfg.BatchSize),
		cfg:    cfg,
	}
}

func TestErrClosed_RecordEventAndFlush(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(Config{})
	s.closed.Store(true)

	if err := s.RecordEvent(ctx, Event{Name: "test"}); !errors.Is(err, ErrClosed) {
		t.Errorf("RecordEvent after shutdown: expected ErrClosed, got %v", err)
	}
	if err := s.Flush(ctx); !errors.Is(err, ErrClosed) {
		t.Errorf("Flush after shutdown: expected ErrClosed, got %v", err)
	}
}

func TestFlushBuffer_Empty(t *testing.T) {
	s := newTestStore(Config{})
	called := false
	n, err := s.flushBuffer(context.Background(), func(context.Context, []Event) error {
		called = true
		return nil
	})
	if err != nil {
		t.Fatalf("flushBuffer: %v", err)
	}
	if n != 0 {
		t.Errorf("n = %d, want 0", n)
	}
	if called {
		t.Error("insertFn should not be called for an empty buffer")
	}
}

func TestFlushBuffer_RequeueOnFailure(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(Config{BatchSize: 10, MaxBufferEvents: 100})
	s.buffer = append(s.buffer,
		Event{Name: "a", Timestamp: time.Now()},
		Event{Name: "b", Timestamp: time.Now()},
	)

	fail := errors.New("insert failed")
	n, err := s.flushBuffer(ctx, func(context.Context, []Event) error { return fail })
	if !errors.Is(err, fail) {
		t.Fatalf("expected wrapped insert error, got %v", err)
	}
	if n != 2 {
		t.Errorf("n = %d, want 2", n)
	}
	if len(s.buffer) != 2 || s.buffer[0].Name != "a" || s.buffer[1].Name != "b" {
		t.Errorf("buffer = %v, want events [a b] requeued in order", eventNames(s.buffer))
	}
}

func TestFlushBuffer_RequeuePreservesOrderWithNewEvents(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(Config{BatchSize: 10, MaxBufferEvents: 100})
	s.buffer = append(s.buffer, Event{Name: "a"}, Event{Name: "b"})

	fail := errors.New("insert failed")
	if _, err := s.flushBuffer(ctx, func(context.Context, []Event) error { return fail }); err == nil {
		t.Fatal("expected error")
	}
	// New events arrive after the failed flush; they must stay behind the
	// requeued batch.
	s.buffer = append(s.buffer, Event{Name: "c"})
	if got := eventNames(s.buffer); got != "[a b c]" {
		t.Errorf("buffer = %s, want [a b c]", got)
	}
}

// fakeMeter captures IncrementCounter calls for assertions.
type fakeMeter struct {
	mu       sync.Mutex
	counters []counterCall
}

type counterCall struct {
	name  string
	attrs []observability.Attribute
}

func (f *fakeMeter) RecordDuration(context.Context, string, time.Duration, ...observability.Attribute) {
}

func (f *fakeMeter) IncrementCounter(_ context.Context, name string, attrs ...observability.Attribute) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.counters = append(f.counters, counterCall{name: name, attrs: attrs})
}

func (f *fakeMeter) droppedCount() (int, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.counters {
		if c.name != "analytics_events_dropped" {
			continue
		}
		for _, a := range c.attrs {
			if a.Key() == "dropped.count" {
				v, _ := a.Value().(int)
				return v, true
			}
		}
	}
	return 0, false
}

func TestFlushBuffer_DropsOldestAboveMaxBuffer(t *testing.T) {
	ctx := context.Background()
	meter := &fakeMeter{}
	s := newTestStore(Config{BatchSize: 2, MaxBufferEvents: 3})
	s.obs = observability.New(nil, nil, meter)
	s.buffer = append(s.buffer, Event{Name: "a"}, Event{Name: "b"})

	fail := errors.New("insert failed")
	insert := func(context.Context, []Event) error { return fail }

	// First failure: [a b] requeued, still under the cap.
	if _, err := s.flushBuffer(ctx, insert); err == nil {
		t.Fatal("expected error")
	}
	// New events arrive; buffer becomes [a b c d].
	s.buffer = append(s.buffer, Event{Name: "c"}, Event{Name: "d"})

	// Second failure swaps [a b c d] out and requeues it: 4 events over a cap
	// of 3, so the oldest ("a") must be dropped.
	if _, err := s.flushBuffer(ctx, insert); err == nil {
		t.Fatal("expected error")
	}
	if got := eventNames(s.buffer); got != "[b c d]" {
		t.Errorf("buffer = %s, want [b c d] (oldest dropped)", got)
	}
	if dropped, ok := meter.droppedCount(); !ok || dropped != 1 {
		t.Errorf("analytics_events_dropped metric = (%d, %v), want (1, true)", dropped, ok)
	}
}

func eventNames(events []Event) string {
	names := "["
	for i, e := range events {
		if i > 0 {
			names += " "
		}
		names += e.Name
	}
	return names + "]"
}

func TestNew_DialTimeout(t *testing.T) {
	ctx := context.Background()
	start := time.Now()
	// 192.0.2.0/24 (TEST-NET-1, RFC 5737) is unroutable: the dial must fail
	// near DialTimeout instead of blocking indefinitely.
	_, err := New(ctx, Config{Addr: "192.0.2.1:9000", DialTimeout: 300 * time.Millisecond}, observability.NoOp())
	if err == nil {
		t.Fatal("expected dial error against unreachable address")
	}
	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Errorf("New took %v, expected failure near the 300ms DialTimeout", elapsed)
	}
}

func TestNew_InvalidAddr(t *testing.T) {
	ctx := context.Background()
	cfg := Config{Addr: "invalid:9000"}
	_, err := New(ctx, cfg, observability.NoOp())
	if err == nil {
		t.Fatal("expected error for invalid addr")
	}
}

func TestShutdown_Idempotent(t *testing.T) {
	ctx := context.Background()
	cfg := Config{Addr: "localhost:9000"}
	store, err := New(ctx, cfg, observability.NoOp())
	if err != nil {
		t.Skipf("no clickhouse: %v", err)
	}

	if err := store.Shutdown(ctx); err != nil {
		t.Errorf("first shutdown: %v", err)
	}
	if err := store.Shutdown(ctx); err != nil {
		t.Errorf("second shutdown: %v", err)
	}
}

func TestShutdown_RespectsDeadline(t *testing.T) {
	ctx := context.Background()
	cfg := Config{Addr: "localhost:9000"}
	store, err := New(ctx, cfg, observability.NoOp())
	if err != nil {
		t.Skipf("no clickhouse: %v", err)
	}

	deadlineCtx, cancel := context.WithTimeout(ctx, 1*time.Millisecond)
	defer cancel()

	// Should not block indefinitely
	_ = store.Shutdown(deadlineCtx)
}

func TestRecordEvent_AfterShutdown(t *testing.T) {
	ctx := context.Background()
	cfg := Config{Addr: "localhost:9000"}
	store, err := New(ctx, cfg, observability.NoOp())
	if err != nil {
		t.Skipf("no clickhouse: %v", err)
	}
	_ = store.Shutdown(ctx)

	if err := store.RecordEvent(ctx, Event{Name: "test"}); !errors.Is(err, ErrClosed) {
		t.Errorf("expected ErrClosed after shutdown, got %v", err)
	}
}

func TestHealthCheck_ZeroValueStore(t *testing.T) {
	var s Store
	err := s.HealthCheck(context.Background())
	if err == nil {
		t.Fatal("expected descriptive error for zero-value Store, got nil")
	}
}
