// Package postgres provides a PostgreSQL connector using pgx/v5 + sqlx.
package postgres

import (
	"context"
	"fmt"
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
	obs observability.Observability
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

	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	return &DB{DB: sqlDB, obs: obs}, nil
}

// Close closes the underlying connection pool.
func (db *DB) Close() error {
	return db.DB.Close()
}

// HealthCheck verifies the database connection is active.
func (db *DB) HealthCheck(ctx context.Context) error {
	return db.DB.PingContext(ctx)
}

// ExecContext executes a query with telemetry.
func (db *DB) ExecContext(ctx context.Context, query string, args ...any) (any, error) {
	return db.execOrQuery(ctx, "ExecContext", query, func() (any, error) {
		return db.DB.ExecContext(ctx, query, args...)
	})
}

// QueryContext executes a query with telemetry.
func (db *DB) QueryContext(ctx context.Context, query string, args ...any) (any, error) {
	return db.execOrQuery(ctx, "QueryContext", query, func() (any, error) {
		return db.DB.QueryContext(ctx, query, args...)
	})
}

func (db *DB) execOrQuery(ctx context.Context, op, query string, fn func() (any, error)) (any, error) {
	if db.obs.Tracer == nil {
		return fn()
	}

	ctx, span := db.obs.Tracer.Start(ctx, "postgres."+op)
	defer span.End()

	span.SetAttributes(
		observability.String("db.system", "postgresql"),
		observability.String("db.statement", query),
		observability.String("db.operation", op),
	)

	start := time.Now()
	res, err := fn()
	duration := time.Since(start)

	if db.obs.Meter != nil {
		status := "ok"
		if err != nil {
			status = "error"
		}
		db.obs.Meter.RecordDuration(ctx, "db_query_duration_ms", duration,
			observability.String("db.operation", op),
			observability.String("db.status", status),
		)
	}

	if err != nil {
		span.RecordError(err)
	}

	return res, err
}
