package clickhouse

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/katana-studio/go-commons-libs/observability"
)

// benchAddr returns the ClickHouse address for benchmarks, skipping when the
// CLICKHOUSE_ADDR environment variable is not set.
func benchAddr(b *testing.B) string {
	b.Helper()
	addr := os.Getenv("CLICKHOUSE_ADDR")
	if addr == "" {
		b.Skip("CLICKHOUSE_ADDR not set")
	}
	return addr
}

func BenchmarkRecordEvent(b *testing.B) {
	ctx := context.Background()
	cfg := Config{
		Addr:            benchAddr(b),
		BatchSize:       10000,
		FlushInterval:   time.Hour,
		AutoCreateTable: true,
	}
	store, err := New(ctx, cfg, observability.NoOp())
	if err != nil {
		b.Skipf("no clickhouse: %v", err)
	}
	defer func() { _ = store.Shutdown(ctx) }()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = store.RecordEvent(ctx, Event{Name: "bench", Timestamp: time.Now()})
	}
}

func BenchmarkFlush(b *testing.B) {
	ctx := context.Background()
	cfg := Config{
		Addr:            benchAddr(b),
		BatchSize:       10000,
		FlushInterval:   time.Hour,
		AutoCreateTable: true,
	}
	store, err := New(ctx, cfg, observability.NoOp())
	if err != nil {
		b.Skipf("no clickhouse: %v", err)
	}
	defer func() { _ = store.Shutdown(ctx) }()

	const batchEvents = 1000
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// Refill the buffer outside the measured window so each iteration
		// flushes a full batch of real events.
		b.StopTimer()
		for j := 0; j < batchEvents; j++ {
			if err := store.RecordEvent(ctx, Event{
				Name:      "bench",
				Timestamp: time.Now(),
				Payload:   map[string]any{"i": j},
			}); err != nil {
				b.Fatalf("RecordEvent: %v", err)
			}
		}
		b.StartTimer()

		if err := store.Flush(ctx); err != nil {
			b.Fatalf("Flush: %v", err)
		}
	}
}
