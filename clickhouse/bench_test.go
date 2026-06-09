package clickhouse

import (
	"context"
	"testing"
	"time"

	"github.com/katana-studio/go-commons-libs/observability"
)

func BenchmarkRecordEvent(b *testing.B) {
	ctx := context.Background()
	cfg := Config{Addr: "localhost:9000", BatchSize: 10000, FlushInterval: time.Hour}
	store, err := New(ctx, cfg, observability.NoOp())
	if err != nil {
		b.Skipf("no clickhouse: %v", err)
	}
	defer store.Shutdown(ctx)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = store.RecordEvent(ctx, Event{Name: "bench", Timestamp: time.Now()})
	}
}

func BenchmarkFlush(b *testing.B) {
	ctx := context.Background()
	cfg := Config{Addr: "localhost:9000", BatchSize: 10000, FlushInterval: time.Hour}
	store, err := New(ctx, cfg, observability.NoOp())
	if err != nil {
		b.Skipf("no clickhouse: %v", err)
	}
	defer store.Shutdown(ctx)

	for i := 0; i < 1000; i++ {
		_ = store.RecordEvent(ctx, Event{Name: "bench", Timestamp: time.Now()})
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = store.Flush(ctx)
	}
}
