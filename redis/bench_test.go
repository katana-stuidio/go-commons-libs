package redis

import (
	"context"
	"os"
	"testing"

	"github.com/katana-studio/go-commons-libs/observability"
)

func newBenchClient(b *testing.B) *Client {
	b.Helper()
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		b.Skip("set REDIS_ADDR to run this benchmark")
	}

	ctx := context.Background()
	client, err := New(ctx, Config{Addr: addr}, observability.NoOp())
	if err != nil {
		b.Skipf("no redis: %v", err)
	}
	b.Cleanup(func() { _ = client.Shutdown(context.Background()) })
	return client
}

func BenchmarkGetOrSet(b *testing.B) {
	client := newBenchClient(b)
	ctx := context.Background()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = client.GetOrSet(ctx, "bench-key", 0, func(context.Context) (string, error) {
			return "value", nil
		})
	}
}

func BenchmarkIncr(b *testing.B) {
	client := newBenchClient(b)
	ctx := context.Background()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = client.Incr(ctx, "bench-incr")
	}
}

func BenchmarkPublish(b *testing.B) {
	client := newBenchClient(b)
	ctx := context.Background()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = client.Publish(ctx, "bench-channel", "payload")
	}
}
