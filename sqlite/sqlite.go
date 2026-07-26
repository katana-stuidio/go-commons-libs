// Package sqlite provides a test-only helper for in-memory SQLite databases.
// It must not be imported by production code in other packages.
package sqlite

import (
	"fmt"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
)

// NewInMemory returns a new sqlx.DB connected to an in-memory SQLite database.
// Each call creates a distinct database; data is lost when the connection closes.
//
// The connection pool is limited to a single connection: with the ":memory:"
// DSN, every new pool connection would open a separate empty database, so
// concurrent use (or an idle connection being closed and reopened) would
// intermittently fail with "no such table". One connection = one database.
func NewInMemory() (*sqlx.DB, error) {
	db, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		return nil, fmt.Errorf("open sqlite in-memory: %w", err)
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sqlite in-memory: %w", err)
	}
	return db, nil
}
