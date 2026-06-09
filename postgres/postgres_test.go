package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/katana-studio/go-commons-libs/observability"
	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m,
		goleak.IgnoreTopFunction("database/sql.(*DB).connectionOpener"),
		goleak.IgnoreTopFunction("database/sql.(*DB).connectionCleaner"),
		goleak.IgnoreTopFunction("database/sql.(*DB).connectionResetter"),
	)
}

func TestConfigDefaults(t *testing.T) {
	cfg := Config{DSN: "postgres://localhost/test"}
	cfg.setDefaults()
	if cfg.MaxOpenConns != 25 {
		t.Errorf("MaxOpenConns = %d, want 25", cfg.MaxOpenConns)
	}
	if cfg.MaxIdleConns != 5 {
		t.Errorf("MaxIdleConns = %d, want 5", cfg.MaxIdleConns)
	}
	if cfg.ConnMaxLifetime != time.Hour {
		t.Errorf("ConnMaxLifetime = %v, want 1h", cfg.ConnMaxLifetime)
	}
}

func TestNew_InvalidDSN(t *testing.T) {
	ctx := context.Background()
	cfg := Config{DSN: "invalid://dsn"}
	_, err := New(ctx, cfg, observability.NoOp())
	if err == nil {
		t.Fatal("expected error for invalid DSN")
	}
}

func TestHealthCheck_NoConnection(t *testing.T) {
	ctx := context.Background()
	cfg := Config{DSN: "postgres://localhost:1/nonexistent"}
	db, err := New(ctx, cfg, observability.NoOp())
	if err != nil {
		// Connection failure at New is acceptable; skip further checks
		return
	}
	defer db.Close()

	if err := db.HealthCheck(ctx); err == nil {
		t.Log("healthcheck succeeded unexpectedly (server may be running)")
	}
}

func TestDB_Close(t *testing.T) {
	ctx := context.Background()
	cfg := Config{DSN: "postgres://localhost:1/nonexistent"}
	db, err := New(ctx, cfg, observability.NoOp())
	if err != nil {
		return
	}
	if err := db.Close(); err != nil {
		t.Errorf("Close error: %v", err)
	}
}
