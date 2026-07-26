package minio

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math/rand"
	"strings"
	"testing"
	"time"

	"github.com/katana-studio/go-commons-libs/observability"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// minioImage is a version available in the local Docker cache of the
// development environment.
const minioImage = "minio/minio:latest"

// Credentials assigned to every test container via the MINIO_ROOT_USER /
// MINIO_ROOT_PASSWORD entrypoint variables. The password must satisfy the
// server's 8-character minimum.
const (
	minioRootUser     = "it-minio-user"
	minioRootPassword = "it-test-password"
)

// startMinIO starts a MinIO container for one test and returns its
// host:port endpoint. The container is terminated when the test finishes.
func startMinIO(t *testing.T) string {
	t.Helper()
	container, _ := startMinIOContainer(t)
	return containerEndpoint(t, container)
}

// startMinIOContainer runs one container with root credentials set and waits
// for the ready health check on port 9000. It returns the container so tests
// can also terminate it mid-test (e.g. to exercise HealthCheck failures).
func startMinIOContainer(t *testing.T) (testcontainers.Container, context.Context) {
	t.Helper()
	testcontainers.SkipIfProviderIsNotHealthy(t)

	ctx := context.Background()
	req := testcontainers.ContainerRequest{
		Image:        minioImage,
		Cmd:          []string{"server", "/data"},
		Env:          map[string]string{"MINIO_ROOT_USER": minioRootUser, "MINIO_ROOT_PASSWORD": minioRootPassword},
		ExposedPorts: []string{"9000/tcp"},
		WaitingFor: wait.ForHTTP("/minio/health/ready").
			WithPort("9000/tcp").
			WithStartupTimeout(60 * time.Second),
	}
	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: req,
		Started:          true,
	})
	if err != nil {
		t.Fatalf("start minio container: %v", err)
	}
	t.Cleanup(func() {
		if err := container.Terminate(ctx); err != nil {
			t.Logf("terminate minio container: %v", err)
		}
	})
	return container, ctx
}

// containerEndpoint resolves the mapped 9000 port of the container.
func containerEndpoint(t *testing.T, container testcontainers.Container) string {
	t.Helper()
	ctx := context.Background()
	host, err := container.Host(ctx)
	if err != nil {
		t.Fatalf("container host: %v", err)
	}
	port, err := container.MappedPort(ctx, "9000/tcp")
	if err != nil {
		t.Fatalf("container mapped port: %v", err)
	}
	return host + ":" + port.Port()
}

// newEnvClient points the MINIO_* environment at the given endpoint and
// builds a Client through ConfigFromEnv, proving the env path end to end.
// AutoCreateBucket is enabled so each test gets its bucket for free.
func newEnvClient(t *testing.T, endpoint, bucket string) *Client {
	t.Helper()
	t.Setenv(envEndpoint, endpoint)
	t.Setenv(envAccessKey, minioRootUser)
	t.Setenv(envSecretKey, minioRootPassword)
	t.Setenv(envBucket, bucket)
	t.Setenv(envAutoCreateBucket, "true")

	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv: %v", err)
	}
	client := newWithRetry(t, cfg)
	t.Cleanup(func() { _ = client.Shutdown(context.Background()) })
	return client
}

// newWithRetry retries New while the freshly started server finishes its
// bootstrap: the /minio/health/ready endpoint may answer before the S3 API
// is initialized ("Server not initialized yet"), so the wait strategy alone
// is not enough.
func newWithRetry(t *testing.T, cfg Config) *Client {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		client, err := New(context.Background(), cfg, observability.NoOp())
		if err == nil {
			return client
		}
		if !strings.Contains(err.Error(), "not initialized") || time.Now().After(deadline) {
			t.Fatalf("minio.New: %v", err)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func TestIntegration_Roundtrip(t *testing.T) {
	client := newEnvClient(t, startMinIO(t), "it-roundtrip")
	ctx := context.Background()

	payloads := map[string][]byte{
		"text/hello.txt": []byte("hello minio"),
		// Deterministic pseudo-random binary payload larger than 1MB.
		"bin/blob.bin": randBytes(2 << 20),
	}
	for key, want := range payloads {
		if err := client.Upload(ctx, key, bytes.NewReader(want), int64(len(want)), "application/octet-stream"); err != nil {
			t.Fatalf("Upload %q: %v", key, err)
		}

		rc, err := client.Download(ctx, key)
		if err != nil {
			t.Fatalf("Download %q: %v", key, err)
		}
		got, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("read %q: %v", key, err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("roundtrip %q: content differs (got %d bytes, want %d)", key, len(got), len(want))
		}
	}
}

// randBytes returns n deterministic pseudo-random bytes (fixed seed).
func randBytes(n int) []byte {
	buf := make([]byte, n)
	rng := rand.New(rand.NewSource(42))
	_, _ = rng.Read(buf) // never fails for a non-nil Source
	return buf
}

func TestIntegration_DownloadNotFound(t *testing.T) {
	client := newEnvClient(t, startMinIO(t), "it-notfound")

	_, err := client.Download(context.Background(), "missing/key.bin")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("Download of missing key: expected ErrNotFound, got %v", err)
	}
}

func TestIntegration_Delete(t *testing.T) {
	client := newEnvClient(t, startMinIO(t), "it-delete")
	ctx := context.Background()

	payload := []byte("to be deleted")
	if err := client.Upload(ctx, "ephemeral.txt", bytes.NewReader(payload), int64(len(payload)), "text/plain"); err != nil {
		t.Fatalf("Upload: %v", err)
	}
	if err := client.Delete(ctx, "ephemeral.txt"); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	// Downloads of the deleted key must report ErrNotFound.
	_, err := client.Download(ctx, "ephemeral.txt")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("Download after delete: expected ErrNotFound, got %v", err)
	}
}

func TestIntegration_AutoCreateBucket(t *testing.T) {
	endpoint := startMinIO(t)
	ctx := context.Background()

	// Without AutoCreateBucket, New fails fast on the missing bucket.
	t.Setenv(envEndpoint, endpoint)
	t.Setenv(envAccessKey, minioRootUser)
	t.Setenv(envSecretKey, minioRootPassword)
	t.Setenv(envBucket, "it-autocreate")
	t.Setenv(envAutoCreateBucket, "false")

	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv: %v", err)
	}
	// Retry past the server bootstrap window (see newWithRetry) until New
	// fails for the expected reason: the bucket does not exist.
	deadline := time.Now().Add(15 * time.Second)
	for {
		_, err := New(ctx, cfg, observability.NoOp())
		if err == nil {
			t.Fatal("New with missing bucket and AutoCreateBucket=false: expected error, got nil")
		}
		if strings.Contains(err.Error(), "does not exist") {
			break
		}
		if !strings.Contains(err.Error(), "not initialized") || time.Now().After(deadline) {
			t.Fatalf("error should explain the bucket is missing, got: %v", err)
		}
		time.Sleep(200 * time.Millisecond)
	}

	// With AutoCreateBucket=true, New creates the bucket and the client is
	// ready to use.
	t.Setenv(envAutoCreateBucket, "true")
	cfg, err = ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv: %v", err)
	}
	client := newWithRetry(t, cfg)
	t.Cleanup(func() { _ = client.Shutdown(context.Background()) })

	if err := client.HealthCheck(ctx); err != nil {
		t.Errorf("HealthCheck: %v", err)
	}

	// A second client without AutoCreateBucket now finds the existing bucket.
	t.Setenv(envAutoCreateBucket, "false")
	cfg, err = ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv: %v", err)
	}
	client2 := newWithRetry(t, cfg)
	t.Cleanup(func() { _ = client2.Shutdown(context.Background()) })
}

func TestIntegration_HealthCheck(t *testing.T) {
	container, ctx := startMinIOContainer(t)
	client := newEnvClient(t, containerEndpoint(t, container), "it-health")

	if err := client.HealthCheck(ctx); err != nil {
		t.Fatalf("HealthCheck with reachable server: %v", err)
	}

	// Terminating the container makes the server unreachable; the explicit
	// t.Cleanup termination then fails harmlessly (logged, not fatal).
	if err := container.Terminate(ctx); err != nil {
		t.Fatalf("terminate container: %v", err)
	}
	if err := client.HealthCheck(ctx); err == nil {
		t.Fatal("HealthCheck with unreachable server: expected error, got nil")
	}
}
