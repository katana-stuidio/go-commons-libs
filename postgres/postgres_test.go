package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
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
	// sqlx.Open is lazy (no dial), so HealthCheck must surface the ping
	// failure against an unreachable address. Fails if HealthCheck ever
	// swallows the connection error.
	sqlDB, err := sqlx.Open("pgx", "postgres://localhost:1/nonexistent")
	if err != nil {
		t.Fatalf("sqlx.Open: %v", err)
	}
	db := &DB{DB: sqlDB}
	defer func() { _ = db.Shutdown(context.Background()) }()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.HealthCheck(ctx); err == nil {
		t.Fatal("HealthCheck must fail against an unreachable server, got nil")
	}
}

func TestDB_Shutdown(t *testing.T) {
	// Lazy pool (no dial): Shutdown must succeed without a server.
	sqlDB, err := sqlx.Open("pgx", "postgres://localhost:1/nonexistent")
	if err != nil {
		t.Fatalf("sqlx.Open: %v", err)
	}
	db := &DB{DB: sqlDB}

	if err := db.Shutdown(context.Background()); err != nil {
		t.Errorf("Shutdown error: %v", err)
	}
}

func TestShutdown_Idempotent(t *testing.T) {
	// sqlx.Open does not connect, so the idempotency contract is testable
	// without a server.
	sqlDB, err := sqlx.Open("pgx", "postgres://localhost:1/nonexistent")
	if err != nil {
		t.Fatalf("sqlx.Open: %v", err)
	}
	db := &DB{DB: sqlDB}

	ctx := context.Background()
	if err := db.Shutdown(ctx); err != nil {
		t.Fatalf("first Shutdown: %v", err)
	}
	if err := db.Shutdown(ctx); err != nil {
		t.Errorf("second Shutdown must return nil, got %v", err)
	}
}
