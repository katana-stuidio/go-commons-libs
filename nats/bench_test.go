package nats

import (
	"context"
	"os"
	"testing"

	"github.com/katana-studio/go-commons-libs/observability"
)

func BenchmarkPublish(b *testing.B) {
	url := os.Getenv("NATS_URL")
	if url == "" {
		b.Skip("set NATS_URL to run this benchmark")
	}

	ctx := context.Background()
	client, err := New(ctx, Config{URL: url}, observability.NoOp())
	if err != nil {
		b.Skipf("no nats: %v", err)
	}
	defer func() { _ = client.Shutdown(ctx) }()

	// Create the stream up front; otherwise every publish fails with
	// ErrNoResponders and the benchmark measures retry backoff instead of
	// publish throughput.
	if err := client.EnsureStream(ctx, StreamConfig{
		Name:     "BENCH",
		Subjects: []string{"bench-subject"},
		Storage:  "memory",
	}); err != nil {
		b.Fatalf("ensure stream: %v", err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = client.Publish(ctx, "bench-subject", []byte("payload"))
	}
}
