package redis

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/katana-studio/go-commons-libs/observability"
	"github.com/testcontainers/testcontainers-go"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
)

func startRedis(t *testing.T) *Client {
	t.Helper()
	testcontainers.SkipIfProviderIsNotHealthy(t)

	ctx := context.Background()
	container, err := tcredis.Run(ctx, "redis:7-alpine")
	if err != nil {
		t.Fatalf("start redis container: %v", err)
	}
	t.Cleanup(func() {
		if err := container.Terminate(ctx); err != nil {
			t.Logf("terminate redis container: %v", err)
		}
	})

	uri, err := container.ConnectionString(ctx)
	if err != nil {
		t.Fatalf("redis connection string: %v", err)
	}
	addr := strings.TrimPrefix(uri, "redis://")

	client, err := New(ctx, Config{Addr: addr}, observability.NoOp())
	if err != nil {
		t.Fatalf("redis.New: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func TestIntegration_HealthCheck(t *testing.T) {
	client := startRedis(t)
	if err := client.HealthCheck(context.Background()); err != nil {
		t.Fatalf("HealthCheck: %v", err)
	}
}

func TestIntegration_GetOrSet_HitMiss(t *testing.T) {
	client := startRedis(t)
	ctx := context.Background()

	calls := 0
	factory := func() (string, error) {
		calls++
		return "computed", nil
	}

	val, err := client.GetOrSet(ctx, "k1", time.Minute, factory)
	if err != nil {
		t.Fatalf("first GetOrSet: %v", err)
	}
	if val != "computed" || calls != 1 {
		t.Fatalf("miss: val=%q calls=%d", val, calls)
	}

	val, err = client.GetOrSet(ctx, "k1", time.Minute, factory)
	if err != nil {
		t.Fatalf("second GetOrSet: %v", err)
	}
	if val != "computed" || calls != 1 {
		t.Fatalf("hit: val=%q calls=%d (factory should not run on hit)", val, calls)
	}
}

func TestIntegration_GetOrSet_FactoryError(t *testing.T) {
	client := startRedis(t)
	factoryErr := errors.New("factory failed")
	_, err := client.GetOrSet(context.Background(), "k2", 0, func() (string, error) {
		return "", factoryErr
	})
	if !errors.Is(err, factoryErr) {
		t.Fatalf("expected factory error, got %v", err)
	}
}

func TestIntegration_Incr(t *testing.T) {
	client := startRedis(t)
	ctx := context.Background()

	for want := int64(1); want <= 3; want++ {
		got, err := client.Incr(ctx, "counter")
		if err != nil {
			t.Fatalf("Incr: %v", err)
		}
		if got != want {
			t.Fatalf("Incr = %d, want %d", got, want)
		}
	}
}

func TestIntegration_Publish(t *testing.T) {
	client := startRedis(t)
	ctx := context.Background()

	sub := client.Subscribe(ctx, "events")
	defer func() { _ = sub.Close() }()

	if err := client.Publish(ctx, "events", "hello"); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	msg, err := sub.ReceiveMessage(ctx)
	if err != nil {
		t.Fatalf("ReceiveMessage: %v", err)
	}
	if msg.Payload != "hello" {
		t.Fatalf("payload = %q, want hello", msg.Payload)
	}
}
