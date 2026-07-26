package nats

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/katana-studio/go-commons-libs/observability"
	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func TestConfigDefaults(t *testing.T) {
	cfg := Config{}
	cfg.setDefaults()
	if cfg.URL != "nats://localhost:4222" {
		t.Errorf("URL = %q, want nats://localhost:4222", cfg.URL)
	}
	if cfg.MaxRetries != 3 {
		t.Errorf("MaxRetries = %d, want 3", cfg.MaxRetries)
	}
	if cfg.RetryWait != time.Second {
		t.Errorf("RetryWait = %v, want 1s", cfg.RetryWait)
	}
}

func TestNew_InvalidURL(t *testing.T) {
	ctx := context.Background()
	cfg := Config{URL: "invalid://nats"}
	_, err := New(ctx, cfg, observability.NoOp())
	if err == nil {
		t.Fatal("expected error for invalid URL")
	}
}

func TestShutdown_Idempotent(t *testing.T) {
	ctx := context.Background()
	cfg := Config{URL: "nats://localhost:1"}
	client, err := New(ctx, cfg, observability.NoOp())
	if err != nil {
		t.Skipf("no nats server: %v", err)
	}

	if err := client.Shutdown(ctx); err != nil {
		t.Errorf("first shutdown: %v", err)
	}
	if err := client.Shutdown(ctx); err != nil {
		t.Errorf("second shutdown: %v", err)
	}
}

func TestHealthCheck_NotConnected(t *testing.T) {
	// Zero-value client has no connection: HealthCheck must report
	// ErrNotConnected. Fails if it ever returns nil or a different error.
	client := &Client{}
	if err := client.HealthCheck(context.Background()); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("HealthCheck on zero-value client = %v, want ErrNotConnected", err)
	}
}
