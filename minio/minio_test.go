package minio

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/katana-studio/go-commons-libs/observability"
	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

// setRequiredEnv sets all required variables to valid test values.
func setRequiredEnv(t *testing.T) {
	t.Helper()
	t.Setenv(envEndpoint, "minio.test:9000")
	t.Setenv(envAccessKey, "test-access")
	t.Setenv(envSecretKey, "test-secret")
	t.Setenv(envBucket, "test-bucket")
}

func TestConfigFromEnv_Complete(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv(envUseSSL, "true")
	t.Setenv(envRegion, "us-east-1")
	t.Setenv(envAutoCreateBucket, "true")

	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv: %v", err)
	}
	if cfg.Endpoint != "minio.test:9000" {
		t.Errorf("Endpoint = %q, want minio.test:9000", cfg.Endpoint)
	}
	if cfg.AccessKey != "test-access" {
		t.Errorf("AccessKey = %q, want test-access", cfg.AccessKey)
	}
	if cfg.SecretKey != "test-secret" {
		t.Errorf("SecretKey = %q, want test-secret", cfg.SecretKey)
	}
	if cfg.Bucket != "test-bucket" {
		t.Errorf("Bucket = %q, want test-bucket", cfg.Bucket)
	}
	if !cfg.UseSSL {
		t.Error("UseSSL = false, want true")
	}
	if cfg.Region != "us-east-1" {
		t.Errorf("Region = %q, want us-east-1", cfg.Region)
	}
	if !cfg.AutoCreateBucket {
		t.Error("AutoCreateBucket = false, want true")
	}
}

func TestConfigFromEnv_MissingRequired(t *testing.T) {
	// Empty values are treated as missing; t.Setenv also shields the test
	// from variables defined in the outer environment.
	t.Setenv(envEndpoint, "")
	t.Setenv(envAccessKey, "test-access")
	t.Setenv(envSecretKey, "")
	t.Setenv(envBucket, "test-bucket")

	_, err := ConfigFromEnv()
	if err == nil {
		t.Fatal("ConfigFromEnv: expected error, got nil")
	}
	for _, name := range []string{envEndpoint, envSecretKey} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error should list missing variable %s, got: %v", name, err)
		}
	}
	// Variables that are set must NOT be listed.
	for _, name := range []string{envAccessKey, envBucket} {
		if strings.Contains(err.Error(), name+" is not set") {
			t.Errorf("error should not list set variable %s, got: %v", name, err)
		}
	}
}

func TestConfigFromEnv_OptionalDefaults(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv(envUseSSL, "")
	t.Setenv(envRegion, "")
	t.Setenv(envAutoCreateBucket, "")

	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv: %v", err)
	}
	if cfg.UseSSL {
		t.Error("UseSSL = true, want false when MINIO_USE_SSL is unset")
	}
	if cfg.Region != "" {
		t.Errorf("Region = %q, want empty when MINIO_REGION is unset", cfg.Region)
	}
	if cfg.AutoCreateBucket {
		t.Error("AutoCreateBucket = true, want false when MINIO_AUTO_CREATE_BUCKET is unset")
	}
}

func TestConfigFromEnv_InvalidOptionalBool(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv(envUseSSL, "not-a-bool")

	_, err := ConfigFromEnv()
	if err == nil {
		t.Fatal("ConfigFromEnv: expected error for invalid MINIO_USE_SSL, got nil")
	}
	if !strings.Contains(err.Error(), envUseSSL) {
		t.Errorf("error should mention %s, got: %v", envUseSSL, err)
	}
}

func TestNew_InvalidConfig(t *testing.T) {
	tests := []struct {
		name string
		cfg  Config
	}{
		{"zero config", Config{}},
		{"missing endpoint", Config{AccessKey: "a", SecretKey: "s", Bucket: "b"}},
		{"missing access key", Config{Endpoint: "e:9000", SecretKey: "s", Bucket: "b"}},
		{"missing secret key", Config{Endpoint: "e:9000", AccessKey: "a", Bucket: "b"}},
		{"missing bucket", Config{Endpoint: "e:9000", AccessKey: "a", SecretKey: "s"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Must fail before any network call: an unreachable endpoint
			// would otherwise block or return a dial error instead.
			_, err := New(context.Background(), tt.cfg, observability.NoOp())
			if err == nil {
				t.Fatal("New: expected error for invalid config, got nil")
			}
			if !strings.Contains(err.Error(), "required") {
				t.Errorf("error should describe missing required fields, got: %v", err)
			}
		})
	}
}

func TestClient_OperationsAfterShutdown(t *testing.T) {
	// A zero-value Client is enough: the closed guard runs before the
	// underlying SDK is touched, so no server is required.
	c := &Client{}
	ctx := context.Background()

	if err := c.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	// Shutdown is idempotent: the second call returns without error.
	if err := c.Shutdown(ctx); err != nil {
		t.Fatalf("second Shutdown: %v", err)
	}

	if err := c.Upload(ctx, "k", strings.NewReader("data"), 4, "text/plain"); !errors.Is(err, ErrClosed) {
		t.Errorf("Upload after shutdown: expected ErrClosed, got %v", err)
	}
	if _, err := c.Download(ctx, "k"); !errors.Is(err, ErrClosed) {
		t.Errorf("Download after shutdown: expected ErrClosed, got %v", err)
	}
	if err := c.Delete(ctx, "k"); !errors.Is(err, ErrClosed) {
		t.Errorf("Delete after shutdown: expected ErrClosed, got %v", err)
	}
	if err := c.HealthCheck(ctx); !errors.Is(err, ErrClosed) {
		t.Errorf("HealthCheck after shutdown: expected ErrClosed, got %v", err)
	}
}
