package postgres

import (
	"context"
	"database/sql"
	"testing"

	"github.com/jmoiron/sqlx"
)

// Compile-time guarantee: instrumented methods return the real database/sql
// types of the embedded *sqlx.DB (no shadowing with `any`).
var (
	_ func(*DB, context.Context, string, ...any) (sql.Result, error) = (*DB).ExecContext
	_ func(*DB, context.Context, string, ...any) (*sql.Rows, error)  = (*DB).QueryContext
)

func TestValidateSessionKeys(t *testing.T) {
	valid := []string{
		"work_mem",
		"app.current_tenant",
		"a.b.c",
		"_private.x1",
	}
	for _, k := range valid {
		if err := validateSessionKeys(map[string]string{k: "v"}); err != nil {
			t.Errorf("key %q should be valid: %v", k, err)
		}
	}

	invalid := []string{
		"",
		"1abc",
		"app.tenant; DROP TABLE users",
		"app.tenant'--",
		"app tenant",
		"app..tenant",
		"app.",
		".app",
		"app.tenant-id",
	}
	for _, k := range invalid {
		if err := validateSessionKeys(map[string]string{k: "v"}); err == nil {
			t.Errorf("key %q should be rejected", k)
		}
	}
}

func TestWithSessionVars_InvalidKeyFailsBeforeTx(t *testing.T) {
	// A nil *DB would panic if a transaction were attempted; an invalid key
	// must fail before touching the database.
	db := &DB{}
	err := db.WithSessionVars(context.Background(),
		map[string]string{"bad;key": "v"},
		func(tx *sqlx.Tx) error { return nil },
	)
	if err == nil {
		t.Fatal("expected validation error")
	}
}
