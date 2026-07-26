package postgres

import (
	"context"
	"os"
	"testing"

	"github.com/katana-studio/go-commons-libs/observability"
)

func BenchmarkExecContext(b *testing.B) {
	dsn := os.Getenv("POSTGRES_DSN")
	if dsn == "" {
		b.Skip("set POSTGRES_DSN to run this benchmark")
	}

	ctx := context.Background()
	db, err := New(ctx, Config{DSN: dsn}, observability.NoOp())
	if err != nil {
		b.Skipf("no postgres available: %v", err)
	}
	defer func() { _ = db.Shutdown(ctx) }()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = db.ExecContext(ctx, "SELECT 1")
	}
}

func BenchmarkQueryContext(b *testing.B) {
	dsn := os.Getenv("POSTGRES_DSN")
	if dsn == "" {
		b.Skip("set POSTGRES_DSN to run this benchmark")
	}

	ctx := context.Background()
	db, err := New(ctx, Config{DSN: dsn}, observability.NoOp())
	if err != nil {
		b.Skipf("no postgres available: %v", err)
	}
	defer func() { _ = db.Shutdown(ctx) }()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rows, err := db.QueryContext(ctx, "SELECT 1")
		if err == nil {
			_ = rows.Close()
		}
	}
}
