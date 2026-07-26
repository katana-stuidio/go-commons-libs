package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/katana-studio/go-commons-libs/observability"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

// startPostgres spins up a real PostgreSQL container and returns a connected
// *DB with a small pool, so leak checks exercise connection reuse.
func startPostgres(t *testing.T) (*DB, string) {
	t.Helper()
	testcontainers.SkipIfProviderIsNotHealthy(t)

	ctx := context.Background()
	container, err := tcpostgres.Run(ctx, "postgres:16-alpine",
		tcpostgres.WithDatabase("testdb"),
		tcpostgres.WithUsername("test"),
		tcpostgres.WithPassword("test"),
		// PostgreSQL restarts once during init; wait for the second "ready" log.
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(60*time.Second)),
	)
	if err != nil {
		t.Fatalf("start postgres container: %v", err)
	}
	t.Cleanup(func() {
		if err := container.Terminate(ctx); err != nil {
			t.Logf("terminate postgres container: %v", err)
		}
	})

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("postgres connection string: %v", err)
	}

	db := connect(t, dsn)
	return db, dsn
}

func connect(t *testing.T, dsn string) *DB {
	t.Helper()
	db, err := New(context.Background(), Config{DSN: dsn, MaxOpenConns: 2}, observability.NoOp())
	if err != nil {
		t.Fatalf("postgres.New: %v", err)
	}
	t.Cleanup(func() { _ = db.Shutdown(context.Background()) })
	return db
}

// connectAppUser returns a DB authenticated as the non-superuser role created
// by setupRLSTable. Superusers bypass RLS even with FORCE, so policy tests
// must run through this role.
func connectAppUser(t *testing.T, dsn string) *DB {
	t.Helper()
	appDSN := strings.Replace(dsn, "test:test@", "appuser:appuser@", 1)
	if appDSN == dsn {
		t.Fatalf("unexpected DSN format: %s", dsn)
	}
	return connect(t, appDSN)
}

// setupRLSTable creates a row-level-security table whose policy filters rows
// by a generic session variable read with current_setting.
func setupRLSTable(t *testing.T, db *DB) {
	t.Helper()
	ctx := context.Background()
	stmts := []string{
		`CREATE TABLE documents (
			id     serial PRIMARY KEY,
			tenant text NOT NULL,
			title  text NOT NULL
		)`,
		`ALTER TABLE documents ENABLE ROW LEVEL SECURITY`,
		// FORCE so even the table owner (the test user) is subject to the policy.
		`ALTER TABLE documents FORCE ROW LEVEL SECURITY`,
		`CREATE POLICY tenant_isolation ON documents
			USING (tenant = current_setting('app.current_tenant', true))
			WITH CHECK (tenant = current_setting('app.current_tenant', true))`,
		// Non-superuser role: superusers bypass RLS even with FORCE.
		`CREATE ROLE appuser LOGIN PASSWORD 'appuser' NOSUPERUSER`,
		`GRANT SELECT, INSERT, UPDATE, DELETE ON documents TO appuser`,
		`GRANT USAGE ON SEQUENCE documents_id_seq TO appuser`,
	}
	for _, s := range stmts {
		if _, err := db.ExecContext(ctx, s); err != nil {
			t.Fatalf("setup: %v", err)
		}
	}
}

func withTenant(ctx context.Context, db *DB, tenant string, fn func(tx *sqlx.Tx) error) error {
	return db.WithSessionVars(ctx, map[string]string{"app.current_tenant": tenant}, fn)
}

func insertDoc(ctx context.Context, tx *sqlx.Tx, tenant, title string) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO documents (tenant, title) VALUES ($1, $2)`, tenant, title)
	return err
}

func countDocs(ctx context.Context, tx *sqlx.Tx) (int, error) {
	var n int
	err := tx.GetContext(ctx, &n, `SELECT count(*) FROM documents`)
	return n, err
}

func TestIntegration_WithSessionVars_RLS(t *testing.T) {
	admin, dsn := startPostgres(t)
	setupRLSTable(t, admin)
	db := connectAppUser(t, dsn)
	ctx := context.Background()

	// Insert rows as two different "tenants" through the policy.
	if err := withTenant(ctx, db, "acme", func(tx *sqlx.Tx) error {
		if err := insertDoc(ctx, tx, "acme", "acme-1"); err != nil {
			return err
		}
		return insertDoc(ctx, tx, "acme", "acme-2")
	}); err != nil {
		t.Fatalf("insert acme: %v", err)
	}
	if err := withTenant(ctx, db, "globex", func(tx *sqlx.Tx) error {
		return insertDoc(ctx, tx, "globex", "globex-1")
	}); err != nil {
		t.Fatalf("insert globex: %v", err)
	}

	// Each tenant sees exactly its own rows.
	for tenant, want := range map[string]int{"acme": 2, "globex": 1} {
		err := withTenant(ctx, db, tenant, func(tx *sqlx.Tx) error {
			n, err := countDocs(ctx, tx)
			if err != nil {
				return err
			}
			if n != want {
				return fmt.Errorf("tenant %s sees %d rows, want %d", tenant, n, want)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	// Without the variable set, the policy hides everything.
	err := withTenant(ctx, db, "unknown", func(tx *sqlx.Tx) error {
		n, err := countDocs(ctx, tx)
		if err != nil {
			return err
		}
		if n != 0 {
			return fmt.Errorf("unknown tenant sees %d rows, want 0", n)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestIntegration_WithSessionVars_NoPoolLeak(t *testing.T) {
	db, _ := startPostgres(t)
	ctx := context.Background()

	// Run several transactions setting a variable, then verify repeatedly on
	// bare pool connections that the variable is unset (empty string).
	for i := 0; i < 5; i++ {
		err := db.WithSessionVars(ctx,
			map[string]string{"app.leak_check": fmt.Sprintf("value-%d", i)},
			func(tx *sqlx.Tx) error {
				var got string
				if err := tx.GetContext(ctx, &got,
					`SELECT current_setting('app.leak_check', true)`); err != nil {
					return err
				}
				if want := fmt.Sprintf("value-%d", i); got != want {
					return fmt.Errorf("inside tx: got %q, want %q", got, want)
				}
				return nil
			})
		if err != nil {
			t.Fatalf("WithSessionVars: %v", err)
		}
	}

	for i := 0; i < 10; i++ {
		var got string
		if err := db.GetContext(ctx, &got,
			`SELECT current_setting('app.leak_check', true)`); err != nil {
			t.Fatalf("direct query: %v", err)
		}
		if got != "" {
			t.Fatalf("session var leaked to pooled connection: %q", got)
		}
	}
}

func TestIntegration_WithSessionVars_RollbackOnError(t *testing.T) {
	admin, dsn := startPostgres(t)
	setupRLSTable(t, admin)
	db := connectAppUser(t, dsn)
	ctx := context.Background()

	fnErr := errors.New("boom")
	err := withTenant(ctx, db, "acme", func(tx *sqlx.Tx) error {
		if err := insertDoc(ctx, tx, "acme", "rolled-back"); err != nil {
			return err
		}
		return fnErr
	})
	if !errors.Is(err, fnErr) {
		t.Fatalf("expected fn error, got %v", err)
	}

	err = withTenant(ctx, db, "acme", func(tx *sqlx.Tx) error {
		n, err := countDocs(ctx, tx)
		if err != nil {
			return err
		}
		if n != 0 {
			return fmt.Errorf("rolled-back row is visible (count=%d)", n)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestIntegration_WithSessionVars_PanicRollsBackAndRethrows(t *testing.T) {
	admin, dsn := startPostgres(t)
	setupRLSTable(t, admin)
	db := connectAppUser(t, dsn)
	ctx := context.Background()

	defer func() {
		p := recover()
		if p != "kaboom" {
			t.Fatalf("expected panic 'kaboom', got %v", p)
		}

		// After the panic, the insert must have been rolled back.
		err := withTenant(ctx, db, "acme", func(tx *sqlx.Tx) error {
			n, err := countDocs(ctx, tx)
			if err != nil {
				return err
			}
			if n != 0 {
				return fmt.Errorf("row inserted before panic is visible (count=%d)", n)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}()

	_ = withTenant(ctx, db, "acme", func(tx *sqlx.Tx) error {
		if err := insertDoc(ctx, tx, "acme", "panic-row"); err != nil {
			return err
		}
		panic("kaboom")
	})
	t.Fatal("expected panic")
}

func TestIntegration_ExecContext_ReturnsRealTypes(t *testing.T) {
	db, _ := startPostgres(t)
	ctx := context.Background()

	res, err := db.ExecContext(ctx, `CREATE TABLE typed (id int)`)
	if err != nil {
		t.Fatalf("ExecContext: %v", err)
	}
	if _, err := res.RowsAffected(); err != nil {
		t.Fatalf("sql.Result.RowsAffected: %v", err)
	}

	rows, err := db.QueryContext(ctx, `SELECT 1`)
	if err != nil {
		t.Fatalf("QueryContext: %v", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		t.Fatal("expected one row")
	}
	var one int
	if err := rows.Scan(&one); err != nil || one != 1 {
		t.Fatalf("scan: one=%d err=%v", one, err)
	}
}
