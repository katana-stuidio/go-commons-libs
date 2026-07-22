package redis

import (
	"context"
	"testing"

	"github.com/katana-studio/go-commons-libs/observability"
)

func BenchmarkGetOrSet(b *testing.B) {
	ctx := context.Background()
	cfg := Config{Addr: "localhost:1"}
	client, err := New(ctx, cfg, observability.NoOp())
	if err != nil {
		b.Skipf("no redis: %v", err)
	}
	defer client.Close()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = client.GetOrSet(ctx, "bench-key", 0, func() (string, error) {
			return "value", nil
		})
	}
}

func BenchmarkIncr(b *testing.B) {
	ctx := context.Background()
	cfg := Config{Addr: "localhost:1"}
	client, err := New(ctx, cfg, observability.NoOp())
	if err != nil {
		b.Skipf("no redis: %v", err)
	}
	defer client.Close()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = client.Incr(ctx, "bench-incr")
	}
}

func BenchmarkPublish(b *testing.B) {
	ctx := context.Background()
	cfg := Config{Addr: "localhost:1"}
	client, err := New(ctx, cfg, observability.NoOp())
	if err != nil {
		b.Skipf("no redis: %v", err)
	}
	defer client.Close()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = client.Publish(ctx, "bench-channel", "payload")
	}
}
