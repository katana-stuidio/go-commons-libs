// Package postgres provides a PostgreSQL connector using pgx/v5 + sqlx.
package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
	"github.com/katana-studio/go-commons-libs/observability"
)

// Config holds PostgreSQL connection settings.
type Config struct {
	// DSN is the PostgreSQL Data Source Name.
	DSN string
	// MaxOpenConns is the maximum number of open connections (default: 25).
	MaxOpenConns int
	// MaxIdleConns is the maximum number of idle connections (default: 5).
	MaxIdleConns int
	// ConnMaxLifetime is the maximum lifetime of a connection (default: 1h).
	ConnMaxLifetime time.Duration
}

func (c *Config) setDefaults() {
	if c.MaxOpenConns <= 0 {
		c.MaxOpenConns = 25
	}
	if c.MaxIdleConns <= 0 {
		c.MaxIdleConns = 5
	}
	if c.ConnMaxLifetime <= 0 {
		c.ConnMaxLifetime = time.Hour
	}
}

// DB wraps sqlx.DB with telemetry and lifecycle methods.
type DB struct {
	*sqlx.DB
	obs          observability.Observability
	shutdownOnce sync.Once
}

// New creates a new PostgreSQL connection pool.
func New(ctx context.Context, cfg Config, obs observability.Observability) (*DB, error) {
	cfg.setDefaults()

	sqlDB, err := sqlx.ConnectContext(ctx, "pgx", cfg.DSN)
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}

	sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	sqlDB.SetConnMaxLifetime(cfg.ConnMaxLifetime)

	return &DB{DB: sqlDB, obs: obs}, nil
}

// Shutdown closes the underlying connection pool. It is idempotent:
// repeated calls return nil without additional effects.
//
// The ctx is accepted for contract symmetry with the other connectors
// (redis, nats, clickhouse). The pool is always closed, even when ctx is
// already cancelled: resource release never depends on a live context. If
// ctx is cancelled before the close completes, Shutdown returns ctx.Err()
// and the close still proceeds to completion in the background.
func (db *DB) Shutdown(ctx context.Context) error {
	var err error
	db.shutdownOnce.Do(func() {
		done := make(chan error, 1)
		go func() { done <- db.DB.Close() }()
		select {
		case closeErr := <-done:
			err = closeErr
		case <-ctx.Done():
			err = ctx.Err()
		}
	})
	return err
}

// HealthCheck verifies the database connection is active.
func (db *DB) HealthCheck(ctx context.Context) error {
	return db.DB.PingContext(ctx)
}

// ExecContext executes a query with telemetry, returning the real
// database/sql types of the embedded *sqlx.DB.
func (db *DB) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	ctx, finish := db.startSpan(ctx, "ExecContext", query)
	res, err := db.DB.ExecContext(ctx, query, args...)
	finish(ctx, err)
	return res, err
}

// QueryContext executes a query with telemetry, returning the real
// database/sql types of the embedded *sqlx.DB.
func (db *DB) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	ctx, finish := db.startSpan(ctx, "QueryContext", query)
	rows, err := db.DB.QueryContext(ctx, query, args...)
	finish(ctx, err)
	return rows, err
}

// startSpan begins a telemetry span for op and returns the possibly-enriched
// context plus a finish function that records duration, metrics and errors.
func (db *DB) startSpan(ctx context.Context, op, query string) (context.Context, func(context.Context, error)) {
	if db.obs.Tracer == nil {
		return ctx, func(context.Context, error) {}
	}

	ctx, span := db.obs.Tracer.Start(ctx, "postgres."+op)
	span.SetAttributes(
		observability.String("db.system", "postgresql"),
		observability.String("db.statement", query),
		observability.String("db.operation", op),
	)

	start := time.Now()
	return ctx, func(ctx context.Context, err error) {
		defer span.End()

		if db.obs.Meter != nil {
			status := "ok"
			if err != nil {
				status = "error"
			}
			db.obs.Meter.RecordDuration(ctx, "db_query_duration_ms", time.Since(start),
				observability.String("db.operation", op),
				observability.String("db.status", status),
			)
		}

		if err != nil {
			span.RecordError(err)
		}
	}
}
