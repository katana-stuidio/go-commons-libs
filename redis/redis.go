// Package redis provides a Redis connector wrapping go-redis/v9.
package redis

import (
	"context"
	"crypto/tls"
	"fmt"
	"time"

	"github.com/katana-studio/go-commons-libs/observability"
	gr "github.com/redis/go-redis/v9"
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
	obs observability.Observability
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

// Close closes the Redis connection.
func (c *Client) Close() error {
	return c.Client.Close()
}

// HealthCheck verifies the Redis connection is active.
func (c *Client) HealthCheck(ctx context.Context) error {
	return c.Client.Ping(ctx).Err()
}

// GetOrSet retrieves a key or sets it using factory if missing.
func (c *Client) GetOrSet(ctx context.Context, key string, ttl time.Duration, factory func() (string, error)) (string, error) {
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

	newVal, err := factory()
	if err != nil {
		return "", fmt.Errorf("factory error for %q: %w", key, err)
	}

	if err := c.Client.Set(ctx, key, newVal, ttl).Err(); err != nil {
		c.recordError(ctx, "GetOrSet", err)
		return "", fmt.Errorf("redis set %q: %w", key, err)
	}

	c.recordDuration(ctx, "GetOrSet", "miss", time.Since(start))
	return newVal, nil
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

func (c *Client) recordDuration(ctx context.Context, op, status string, d time.Duration) {
	if c.obs.Meter == nil {
		return
	}
	c.obs.Meter.RecordDuration(ctx, "cache_operation_duration_ms", d,
		observability.String("cache.operation", op),
		observability.String("cache.status", status),
	)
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
