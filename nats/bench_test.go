package nats

import (
	"context"
	"testing"

	"github.com/katana-studio/go-commons-libs/observability"
)

func BenchmarkPublish(b *testing.B) {
	ctx := context.Background()
	cfg := Config{URL: "nats://localhost:1"}
	client, err := New(ctx, cfg, observability.NoOp())
	if err != nil {
		b.Skipf("no nats: %v", err)
	}
	defer client.Shutdown(ctx)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = client.Publish(ctx, "bench-subject", []byte("payload"))
	}
}
