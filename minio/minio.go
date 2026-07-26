// Package minio provides a MinIO (S3-compatible) object storage connector
// wrapping the official minio-go/v7 SDK.
//
// Unlike the other connectors, every connection setting is required: there
// are no hardcoded defaults for endpoint, credentials or bucket. Production
// code should build the Config with ConfigFromEnv, which reads MINIO_ENDPOINT,
// MINIO_ACCESS_KEY, MINIO_SECRET_KEY and MINIO_BUCKET (required) plus
// MINIO_USE_SSL, MINIO_REGION and MINIO_AUTO_CREATE_BUCKET (optional).
// Never log a Config value, as it contains credentials; the library itself
// never logs them.
package minio

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/katana-studio/go-commons-libs/observability"
	miniogo "github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// Environment variable names read by ConfigFromEnv.
const (
	envEndpoint         = "MINIO_ENDPOINT"
	envAccessKey        = "MINIO_ACCESS_KEY"
	envSecretKey        = "MINIO_SECRET_KEY"
	envBucket           = "MINIO_BUCKET"
	envUseSSL           = "MINIO_USE_SSL"
	envRegion           = "MINIO_REGION"
	envAutoCreateBucket = "MINIO_AUTO_CREATE_BUCKET"
)

// ErrClosed is returned when an operation is attempted on a closed client.
var ErrClosed = errors.New("minio: client is closed")

// ErrNotFound is returned when the requested object does not exist.
var ErrNotFound = errors.New("minio: object not found")

// Config holds MinIO connection settings. Endpoint, AccessKey, SecretKey and
// Bucket are required and have no defaults: leaving any of them empty fails
// New before any network call, instead of silently connecting to localhost.
type Config struct {
	// Endpoint is the MinIO server host:port (required, e.g. "minio.example.com:9000").
	Endpoint string
	// AccessKey is the access key credential (required).
	AccessKey string
	// SecretKey is the secret key credential (required).
	SecretKey string
	// Bucket is the target bucket name (required). It must already exist on
	// the server unless AutoCreateBucket is true.
	Bucket string
	// UseSSL enables HTTPS for the connection (default: false). Set it to
	// true in production; false exists for local development and CI.
	UseSSL bool
	// Region is the S3 region sent to the server (optional).
	Region string
	// AutoCreateBucket, when true, makes New create the bucket when it does
	// not exist (default: false). Opt-in: creating buckets as a constructor
	// side effect requires appropriate server permissions.
	AutoCreateBucket bool
}

// validate rejects configs with empty required fields. It is a pure function
// of the receiver and never performs network calls.
func (c Config) validate() error {
	var errs []error
	if c.Endpoint == "" {
		errs = append(errs, errors.New("minio: Endpoint is required"))
	}
	if c.AccessKey == "" {
		errs = append(errs, errors.New("minio: AccessKey is required"))
	}
	if c.SecretKey == "" {
		errs = append(errs, errors.New("minio: SecretKey is required"))
	}
	if c.Bucket == "" {
		errs = append(errs, errors.New("minio: Bucket is required"))
	}
	return errors.Join(errs...)
}

// ConfigFromEnv builds a Config exclusively from environment variables:
// MINIO_ENDPOINT, MINIO_ACCESS_KEY, MINIO_SECRET_KEY and MINIO_BUCKET are
// required; MINIO_USE_SSL, MINIO_REGION and MINIO_AUTO_CREATE_BUCKET are
// optional. When one or more required variables are missing, the returned
// error lists all of them (errors.Join). Optional booleans default to false
// when unset — this is env parsing only, never a connection default.
func ConfigFromEnv() (Config, error) {
	var errs []error
	required := func(name string) string {
		v := os.Getenv(name)
		if v == "" {
			errs = append(errs, fmt.Errorf("minio: required environment variable %s is not set", name))
		}
		return v
	}
	optionalBool := func(name string) bool {
		v := os.Getenv(name)
		if v == "" {
			return false
		}
		b, err := strconv.ParseBool(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("minio: invalid value %q for %s: %w", v, name, err))
			return false
		}
		return b
	}

	cfg := Config{
		Endpoint:         required(envEndpoint),
		AccessKey:        required(envAccessKey),
		SecretKey:        required(envSecretKey),
		Bucket:           required(envBucket),
		UseSSL:           optionalBool(envUseSSL),
		Region:           os.Getenv(envRegion),
		AutoCreateBucket: optionalBool(envAutoCreateBucket),
	}
	if len(errs) > 0 {
		return Config{}, errors.Join(errs...)
	}
	return cfg, nil
}

// Client wraps minio-go with telemetry and a standardized lifecycle.
// It is safe for concurrent use.
type Client struct {
	mc           *miniogo.Client
	bucket       string
	obs          observability.Observability
	closed       atomic.Bool
	shutdownOnce sync.Once
}

// New creates a new MinIO client. It fails fast: the config is validated
// before any network call, then the existence of the bucket is verified
// (or the bucket is created, when cfg.AutoCreateBucket is true).
func New(ctx context.Context, cfg Config, obs observability.Observability) (*Client, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}

	mc, err := miniogo.New(cfg.Endpoint, &miniogo.Options{
		Creds:  credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
		Secure: cfg.UseSSL,
		Region: cfg.Region,
	})
	if err != nil {
		return nil, fmt.Errorf("minio: build client: %w", err)
	}

	exists, err := mc.BucketExists(ctx, cfg.Bucket)
	if err != nil {
		return nil, fmt.Errorf("minio: check bucket %q: %w", cfg.Bucket, err)
	}
	if !exists {
		if !cfg.AutoCreateBucket {
			return nil, fmt.Errorf("minio: bucket %q does not exist and AutoCreateBucket is false", cfg.Bucket)
		}
		if err := mc.MakeBucket(ctx, cfg.Bucket, miniogo.MakeBucketOptions{}); err != nil {
			return nil, fmt.Errorf("minio: create bucket %q: %w", cfg.Bucket, err)
		}
	}

	return &Client{mc: mc, bucket: cfg.Bucket, obs: obs}, nil
}

// Upload stores the content read from reader under key, with the given
// contentType. Exactly size bytes are read from reader.
func (c *Client) Upload(ctx context.Context, key string, reader io.Reader, size int64, contentType string) error {
	if c.closed.Load() {
		return ErrClosed
	}

	ctx, span := c.startSpan(ctx, "minio.Upload")
	defer span.End()

	start := time.Now()
	_, err := c.mc.PutObject(ctx, c.bucket, key, reader, size, miniogo.PutObjectOptions{ContentType: contentType})
	c.recordOperation(ctx, span, "upload", start, err)
	if err != nil {
		return fmt.Errorf("minio: upload %q: %w", key, err)
	}
	return nil
}

// Download returns a stream of the object stored under key. The caller MUST
// close the returned ReadCloser. A missing object returns an error that
// satisfies errors.Is(err, ErrNotFound).
func (c *Client) Download(ctx context.Context, key string) (io.ReadCloser, error) {
	if c.closed.Load() {
		return nil, ErrClosed
	}

	ctx, span := c.startSpan(ctx, "minio.Download")
	defer span.End()

	start := time.Now()
	obj, err := c.mc.GetObject(ctx, c.bucket, key, miniogo.GetObjectOptions{})
	if err == nil {
		// minio-go defers the request until the first read: Stat forces it now
		// so a missing key is reported deterministically at Download time.
		_, err = obj.Stat()
	}
	if err != nil {
		if obj != nil {
			_ = obj.Close()
		}
		c.recordOperation(ctx, span, "download", start, err)
		if isNoSuchKey(err) {
			return nil, fmt.Errorf("minio: download %q: %w", key, ErrNotFound)
		}
		return nil, fmt.Errorf("minio: download %q: %w", key, err)
	}

	c.recordOperation(ctx, span, "download", start, nil)
	return obj, nil
}

// Delete removes the object stored under key. Deleting a key that does not
// exist is not an error (S3 semantics).
func (c *Client) Delete(ctx context.Context, key string) error {
	if c.closed.Load() {
		return ErrClosed
	}

	ctx, span := c.startSpan(ctx, "minio.Delete")
	defer span.End()

	start := time.Now()
	err := c.mc.RemoveObject(ctx, c.bucket, key, miniogo.RemoveObjectOptions{})
	c.recordOperation(ctx, span, "delete", start, err)
	if err != nil {
		return fmt.Errorf("minio: delete %q: %w", key, err)
	}
	return nil
}

// HealthCheck verifies the bucket is reachable on the server.
func (c *Client) HealthCheck(ctx context.Context) error {
	if c.closed.Load() {
		return ErrClosed
	}

	ctx, span := c.startSpan(ctx, "minio.HealthCheck")
	defer span.End()

	start := time.Now()
	_, err := c.mc.BucketExists(ctx, c.bucket)
	c.recordOperation(ctx, span, "healthcheck", start, err)
	if err != nil {
		return fmt.Errorf("minio: health check bucket %q: %w", c.bucket, err)
	}
	return nil
}

// Shutdown marks the client as closed: subsequent operations return ErrClosed.
// It is idempotent: repeated calls return nil without additional effects.
//
// minio-go is a stateless HTTP client with no persistent connections of its
// own, so Shutdown releases no resources — it exists for contract symmetry
// with the other connectors (postgres, redis, nats, clickhouse). The ctx is
// accepted for the same reason and is not used.
func (c *Client) Shutdown(_ context.Context) error {
	c.shutdownOnce.Do(func() {
		c.closed.Store(true)
	})
	return nil
}

// isNoSuchKey reports whether err is the S3 NoSuchKey response.
func isNoSuchKey(err error) bool {
	var resp miniogo.ErrorResponse
	if errors.As(err, &resp) {
		return resp.Code == "NoSuchKey"
	}
	return false
}

func (c *Client) startSpan(ctx context.Context, name string) (context.Context, observability.Span) {
	if c.obs.Tracer == nil {
		return ctx, observability.NoopSpan{}
	}
	spanCtx, span := c.obs.Tracer.Start(ctx, name)
	// Object keys are intentionally NOT recorded: unbounded cardinality.
	span.SetAttributes(observability.String("storage.bucket", c.bucket))
	return spanCtx, span
}

// recordOperation emits the duration metric for one operation and records the
// error on the span, keeping telemetry consistent across all operations.
func (c *Client) recordOperation(ctx context.Context, span observability.Span, op string, start time.Time, err error) {
	status := "success"
	if err != nil {
		status = "error"
		span.RecordError(err)
	}
	if c.obs.Meter == nil {
		return
	}
	c.obs.Meter.RecordDuration(ctx, "storage_operation_duration_ms", time.Since(start),
		observability.String("operation", op),
		observability.String("status", status),
		observability.String("storage.bucket", c.bucket),
	)
}
