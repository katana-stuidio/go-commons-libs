package postgres

import (
	"context"
	"fmt"
	"regexp"
	"sort"

	"github.com/jmoiron/sqlx"
)

// sessionKeyPattern matches valid PostgreSQL GUC names, including qualified
// custom names such as "prefix.name". It exists to reject keys that could
// break or inject SQL, since SET-family commands cannot parameterize names.
var sessionKeyPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)*$`)

// WithSessionVars runs fn inside a transaction with the given session
// variables applied transaction-locally via SELECT set_config($1, $2, true).
//
// The variables are visible only inside fn (e.g. through current_setting) and
// never leak to other connections of the pool. On success the transaction is
// committed; if fn returns an error or panics, the transaction is rolled back
// (panics are re-thrown after rollback).
//
// Keys must be valid (optionally qualified) GUC identifiers; they are
// validated before the transaction begins. Values are always passed as query
// parameters, never interpolated into SQL.
//
// This is a generic primitive: the library does not prescribe variable names.
// One common usage pattern is Row-Level Security, where a policy reads a
// per-request value with current_setting (see the package README example).
func (db *DB) WithSessionVars(ctx context.Context, vars map[string]string, fn func(tx *sqlx.Tx) error) (err error) {
	if err := validateSessionKeys(vars); err != nil {
		return err
	}

	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p)
		}
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	// Deterministic order keeps tests and logs stable.
	keys := make([]string, 0, len(vars))
	for k := range vars {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, k := range keys {
		if _, err = tx.ExecContext(ctx, "SELECT set_config($1, $2, true)", k, vars[k]); err != nil {
			return fmt.Errorf("set session var %q: %w", k, err)
		}
	}

	if err = fn(tx); err != nil {
		return err
	}

	if err = tx.Commit(); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

func validateSessionKeys(vars map[string]string) error {
	for k := range vars {
		if !sessionKeyPattern.MatchString(k) {
			return fmt.Errorf("invalid session variable name %q", k)
		}
	}
	return nil
}
