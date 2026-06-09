package clickhouse

import (
	"context"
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

	if err := store.RecordEvent(ctx, Event{Name: "test"}); err == nil {
		t.Error("expected error after shutdown")
	}
}
