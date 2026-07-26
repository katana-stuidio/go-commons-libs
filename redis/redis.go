// Package redis provides a Redis connector wrapping go-redis/v9.
package redis

import (
	"context"
	"crypto/tls"
	"fmt"
	"sync"
	"time"

	"github.com/katana-studio/go-commons-libs/observability"
	gr "github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
)

// Config holds Redis connection settings.
type Config struct {
	// Addr is the Redis server address (default: localhost:6379).
	Addr string
	// Password is the authentication password (default: empty).
	Password string
	// DB is the Redis database index (default: 0).
	DB int
	// MaxRetries is the number of retries for failed commands (default: 3).
	MaxRetries int
	// TLSConfig enables TLS when non-nil (optional).
	TLSConfig *tls.Config
}

func (c *Config) setDefaults() {
	if c.Addr == "" {
		c.Addr = "localhost:6379"
	}
	if c.MaxRetries <= 0 {
		c.MaxRetries = 3
	}
}

// Client wraps go-redis with telemetry and convenience methods.
type Client struct {
	*gr.Client
	obs          observability.Observability
	sfGroup      singleflight.Group
	shutdownOnce sync.Once
}

// New creates a new Redis client. It verifies connectivity with a ping that
// honors ctx, returning an error when the server is unreachable.
func New(ctx context.Context, cfg Config, obs observability.Observability) (*Client, error) {
	cfg.setDefaults()

	client := gr.NewClient(&gr.Options{
		Addr:       cfg.Addr,
		Password:   cfg.Password,
		DB:         cfg.DB,
		MaxRetries: cfg.MaxRetries,
		TLSConfig:  cfg.TLSConfig,
	})

	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("ping redis: %w", err)
	}

	return &Client{Client: client, obs: obs}, nil
}

// Shutdown closes the Redis connection. It is idempotent: repeated calls
// return nil without additional effects.
//
// The ctx is accepted for contract symmetry with the other connectors
// (postgres, nats, clickhouse). The client is always closed, even when ctx
// is already cancelled: resource release never depends on a live context.
// If ctx is cancelled before the close completes, Shutdown returns
// ctx.Err() and the close still proceeds to completion in the background.
func (c *Client) Shutdown(ctx context.Context) error {
	var err error
	c.shutdownOnce.Do(func() {
		done := make(chan error, 1)
		go func() { done <- c.Client.Close() }()
		select {
		case closeErr := <-done:
			err = closeErr
		case <-ctx.Done():
			err = ctx.Err()
		}
	})
	return err
}

// HealthCheck verifies the Redis connection is active.
func (c *Client) HealthCheck(ctx context.Context) error {
	return c.Client.Ping(ctx).Err()
}

// GetOrSet retrieves a key or sets it using factory if missing.
//
// On a cache miss, concurrent calls for the same key are deduplicated with a
// per-process singleflight: only one goroutine executes the factory and the
// SET, while the others wait and receive the same result (or the same error).
// The flight re-checks the key in Redis before running the factory, avoiding
// redundant executions when another goroutine has just populated it.
//
// The deduplication is per process: it does not protect against a thundering
// herd across multiple instances — callers needing that must use a distributed
// lock or accept redundant factory executions.
//
// The factory receives the ctx enriched with the operation span and must honor
// its cancellation. Factory errors are not cached: every goroutine in the
// flight receives the error and the next call retries the factory.
func (c *Client) GetOrSet(ctx context.Context, key string, ttl time.Duration, factory func(ctx context.Context) (string, error)) (string, error) {
	ctx, span := c.startSpan(ctx, "redis.GetOrSet")
	defer span.End()

	start := time.Now()
	val, err := c.Client.Get(ctx, key).Result()
	if err == nil {
		c.recordDuration(ctx, "GetOrSet", "hit", time.Since(start))
		return val, nil
	}
	if err != gr.Nil {
		c.recordError(ctx, "GetOrSet", err)
		return "", fmt.Errorf("redis get %q: %w", key, err)
	}

	v, err, shared := c.sfGroup.Do(key, func() (any, error) {
		// Re-check the key inside the flight: another goroutine may have
		// populated it between the initial GET and entering the flight.
		val, err := c.Client.Get(ctx, key).Result()
		if err == nil {
			return val, nil
		}
		if err != gr.Nil {
			c.recordError(ctx, "GetOrSet", err)
			return "", fmt.Errorf("redis get %q: %w", key, err)
		}

		newVal, err := factory(ctx)
		if err != nil {
			return "", fmt.Errorf("factory error for %q: %w", key, err)
		}

		if err := c.Client.Set(ctx, key, newVal, ttl).Err(); err != nil {
			c.recordError(ctx, "GetOrSet", err)
			return "", fmt.Errorf("redis set %q: %w", key, err)
		}
		return newVal, nil
	})
	if err != nil {
		return "", err
	}

	c.recordDuration(ctx, "GetOrSet", "miss", time.Since(start),
		observability.Bool("cache.shared", shared))
	return v.(string), nil
}

// Incr atomically increments a key.
func (c *Client) Incr(ctx context.Context, key string) (int64, error) {
	ctx, span := c.startSpan(ctx, "redis.Incr")
	defer span.End()

	start := time.Now()
	val, err := c.Client.Incr(ctx, key).Result()
	if err != nil {
		c.recordError(ctx, "Incr", err)
		return 0, fmt.Errorf("redis incr %q: %w", key, err)
	}

	c.recordDuration(ctx, "Incr", "ok", time.Since(start))
	return val, nil
}

// Publish sends a message to a Redis channel.
func (c *Client) Publish(ctx context.Context, channel string, payload string) error {
	ctx, span := c.startSpan(ctx, "redis.Publish")
	defer span.End()
	span.SetAttributes(observability.String("mq.destination", channel))

	start := time.Now()
	err := c.Client.Publish(ctx, channel, payload).Err()
	status := "ok"
	if err != nil {
		status = "error"
		c.recordError(ctx, "Publish", err)
	}

	c.recordDuration(ctx, "Publish", status, time.Since(start))
	return err
}

func (c *Client) startSpan(ctx context.Context, name string) (context.Context, observability.Span) {
	if c.obs.Tracer == nil {
		return ctx, observability.NoopSpan{}
	}
	return c.obs.Tracer.Start(ctx, name)
}

func (c *Client) recordDuration(ctx context.Context, op, status string, d time.Duration, extra ...observability.Attribute) {
	if c.obs.Meter == nil {
		return
	}
	attrs := append([]observability.Attribute{
		observability.String("cache.operation", op),
		observability.String("cache.status", status),
	}, extra...)
	c.obs.Meter.RecordDuration(ctx, "cache_operation_duration_ms", d, attrs...)
}

func (c *Client) recordError(ctx context.Context, op string, err error) {
	if c.obs.Meter == nil {
		return
	}
	c.obs.Meter.IncrementCounter(ctx, "cache_errors_total",
		observability.String("cache.operation", op),
		observability.String("error.type", fmt.Sprintf("%T", err)),
	)
}
