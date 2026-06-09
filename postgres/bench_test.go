package postgres

import (
	"context"
	"testing"

	"github.com/katana-studio/go-commons-libs/observability"
)

func BenchmarkExecContext(b *testing.B) {
	ctx := context.Background()
	cfg := Config{DSN: "postgres://localhost:1/nonexistent"}
	db, err := New(ctx, cfg, observability.NoOp())
	if err != nil {
		b.Skipf("no postgres available: %v", err)
	}
	defer db.Close()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = db.ExecContext(ctx, "SELECT 1")
	}
}

func BenchmarkQueryContext(b *testing.B) {
	ctx := context.Background()
	cfg := Config{DSN: "postgres://localhost:1/nonexistent"}
	db, err := New(ctx, cfg, observability.NoOp())
	if err != nil {
		b.Skipf("no postgres available: %v", err)
	}
	defer db.Close()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = db.QueryContext(ctx, "SELECT 1")
	}
}
