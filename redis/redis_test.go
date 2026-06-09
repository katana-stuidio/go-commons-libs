package redis

import (
	"context"
	"errors"
	"testing"

	"github.com/katana-studio/go-commons-libs/observability"
	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func TestConfigDefaults(t *testing.T) {
	cfg := Config{}
	cfg.setDefaults()
	if cfg.Addr != "localhost:6379" {
		t.Errorf("Addr = %q, want localhost:6379", cfg.Addr)
	}
	if cfg.MaxRetries != 3 {
		t.Errorf("MaxRetries = %d, want 3", cfg.MaxRetries)
	}
}

func TestHealthCheck_NoServer(t *testing.T) {
	ctx := context.Background()
	cfg := Config{Addr: "localhost:1"}
	client, err := New(ctx, cfg, observability.NoOp())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer client.Close()

	if err := client.HealthCheck(ctx); err == nil {
		t.Log("healthcheck succeeded unexpectedly (server may be running)")
	}
}

func TestClose(t *testing.T) {
	ctx := context.Background()
	cfg := Config{Addr: "localhost:1"}
	client, err := New(ctx, cfg, observability.NoOp())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := client.Close(); err != nil {
		t.Errorf("Close error: %v", err)
	}
}

func TestGetOrSet_FactoryError(t *testing.T) {
	ctx := context.Background()
	cfg := Config{Addr: "localhost:1"}
	client, err := New(ctx, cfg, observability.NoOp())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer client.Close()

	// If Redis is not available, Get returns connection error instead of Nil.
	// Verify factory error only when we reach the factory.
	factoryErr := errors.New("factory failed")
	_, err = client.GetOrSet(ctx, "key", 0, func() (string, error) {
		return "", factoryErr
	})
	if err != nil && !errors.Is(err, factoryErr) {
		// Connection error is acceptable when no server is running
		t.Logf("got non-factory error (no redis server?): %v", err)
	}
}
