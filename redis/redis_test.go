package redis

import (
	"context"
	"crypto/tls"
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

func TestNew_FailFast_OnUnreachableServer(t *testing.T) {
	ctx := context.Background()
	cfg := Config{Addr: "localhost:1"}
	client, err := New(ctx, cfg, observability.NoOp())
	if err == nil {
		_ = client.Close()
		t.Fatal("expected error for unreachable server")
	}
}

func TestNew_CancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cfg := Config{Addr: "localhost:6379"}
	client, err := New(ctx, cfg, observability.NoOp())
	if err == nil {
		_ = client.Close()
		t.Fatal("expected error for cancelled context")
	}
}

func TestConfig_TLSConfigAccepted(t *testing.T) {
	// TLSConfig must be accepted by Config; actual TLS handshakes are covered
	// by integration tests with a TLS-enabled server.
	cfg := Config{TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12}}
	cfg.setDefaults()
	if cfg.TLSConfig == nil {
		t.Fatal("TLSConfig was lost")
	}
}
