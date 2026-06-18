// Package nats provides a NATS JetStream connector.
package nats

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/katana-studio/go-commons-libs/observability"
	n "github.com/nats-io/nats.go"
)

// StreamConfig describes a JetStream stream to be created by the client.
type StreamConfig struct {
	// Name is the stream name.
	Name string
	// Subjects is the list of subjects the stream will capture.
	Subjects []string
	// Retention policy: "limits" (default), "interest" or "workqueue".
	Retention string
	// Storage backend: "file" (default) or "memory".
	Storage string
	// MaxMsgs is the maximum number of messages to retain.
	MaxMsgs int64
	// MaxAge is the maximum age of messages to retain.
	MaxAge time.Duration
	// Replicas is the number of stream replicas.
	Replicas int
}

// Config holds NATS connection settings.
type Config struct {
	// URL is the NATS server endpoint (default: nats://localhost:4222).
	URL string
	// MaxRetries is the number of retries for JetStream publish (default: 3).
	MaxRetries int
	// RetryWait is the interval between retries (default: 1s).
	RetryWait time.Duration
	// Streams is an optional list of JetStream streams to ensure on connect.
	Streams []StreamConfig
}

func (c *Config) setDefaults() {
	if c.URL == "" {
		c.URL = "nats://localhost:4222"
	}
	if c.MaxRetries <= 0 {
		c.MaxRetries = 3
	}
	if c.RetryWait <= 0 {
		c.RetryWait = time.Second
	}
}

// Client manages a persistent NATS connection with JetStream.
type Client struct {
	nc     *n.Conn
	js     n.JetStreamContext
	obs    observability.Observability
	closed atomicBool
	close  sync.Once
}

// New creates a new NATS JetStream client.
func New(ctx context.Context, cfg Config, obs observability.Observability) (*Client, error) {
	cfg.setDefaults()

	nc, err := n.Connect(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("connect nats: %w", err)
	}

	js, err := nc.JetStream()
	if err != nil {
		nc.Close()
		return nil, fmt.Errorf("jetstream context: %w", err)
	}

	client := &Client{nc: nc, js: js, obs: obs}
	for _, stream := range cfg.Streams {
		if err := client.EnsureStream(ctx, stream); err != nil {
			nc.Close()
			return nil, err
		}
	}
	return client, nil
}

// Publish sends a message to a JetStream subject with native retry.
func (c *Client) Publish(ctx context.Context, subject string, payload []byte) error {
	return c.publish(ctx, "nats.Publish", subject, func() (*n.PubAck, error) {
		return c.js.Publish(subject, payload,
			n.MsgId(fmt.Sprintf("%d", time.Now().UnixNano())),
		)
	})
}

// PublishMsg sends a pre-built JetStream message, preserving headers and
// optional message ID. Useful when callers need to attach metadata headers.
func (c *Client) PublishMsg(ctx context.Context, msg *n.Msg) error {
	return c.publish(ctx, "nats.PublishMsg", msg.Subject, func() (*n.PubAck, error) {
		if msg.Header.Get(n.MsgIdHdr) == "" {
			msg.Header.Set(n.MsgIdHdr, fmt.Sprintf("%d", time.Now().UnixNano()))
		}
		return c.js.PublishMsg(msg)
	})
}

func (c *Client) publish(ctx context.Context, spanName, subject string, fn func() (*n.PubAck, error)) error {
	if c.closed.Load() {
		return fmt.Errorf("nats client is closed")
	}

	ctx, span := c.startSpan(ctx, spanName)
	defer span.End()
	span.SetAttributes(observability.String("mq.destination", subject))

	start := time.Now()
	_, err := fn()
	status := "ok"
	if err != nil {
		status = "error"
		span.RecordError(err)
	}

	if c.obs.Meter != nil {
		c.obs.Meter.RecordDuration(ctx, "mq_publish_duration_ms", time.Since(start),
			observability.String("mq.destination", subject),
			observability.String("mq.status", status),
		)
	}

	return err
}

// Subscribe registers a handler for a subject. The handler is responsible for ack.
// Returns the subscription so callers can unsubscribe or drain on shutdown.
func (c *Client) Subscribe(subject string, handler func(msg *n.Msg)) (*n.Subscription, error) {
	if c.closed.Load() {
		return nil, fmt.Errorf("nats client is closed")
	}

	sub, err := c.js.Subscribe(subject, func(msg *n.Msg) {
		handler(msg)
	}, n.ManualAck())
	if err != nil {
		return nil, fmt.Errorf("subscribe %q: %w", subject, err)
	}
	return sub, nil
}

// EnsureStream creates a JetStream stream if it does not already exist.
func (c *Client) EnsureStream(ctx context.Context, cfg StreamConfig) error {
	if c.closed.Load() {
		return fmt.Errorf("nats client is closed")
	}

	ctx, span := c.startSpan(ctx, "nats.EnsureStream")
	defer span.End()
	span.SetAttributes(observability.String("stream.name", cfg.Name))

	streamCfg := n.StreamConfig{
		Name:      cfg.Name,
		Subjects:  cfg.Subjects,
		Retention: parseRetention(cfg.Retention),
		Storage:   parseStorage(cfg.Storage),
		MaxMsgs:   cfg.MaxMsgs,
		MaxAge:    cfg.MaxAge,
		Replicas:  cfg.Replicas,
	}

	_, err := c.js.StreamInfo(cfg.Name)
	if err == nil {
		return nil
	}
	if !errors.Is(err, n.ErrStreamNotFound) {
		return fmt.Errorf("stream info %s: %w", cfg.Name, err)
	}

	_, err = c.js.AddStream(&streamCfg)
	if err != nil {
		return fmt.Errorf("create stream %s: %w", cfg.Name, err)
	}
	return nil
}

// HealthCheck verifies the NATS connection status.
func (c *Client) HealthCheck(_ context.Context) error {
	if c.nc == nil || c.nc.Status() != n.CONNECTED {
		return fmt.Errorf("nats connection not healthy")
	}
	return nil
}

// Drain gracefully drains the NATS connection, allowing in-flight messages to be
// processed before closing. Idempotent with Shutdown.
func (c *Client) Drain(ctx context.Context) error {
	var err error
	c.close.Do(func() {
		c.closed.Store(true)
		done := make(chan struct{})
		go func() {
			if c.nc.IsDraining() || c.nc.IsClosed() {
				close(done)
				return
			}
			_ = c.nc.Drain()
			close(done)
		}()
		select {
		case <-done:
		case <-ctx.Done():
			err = ctx.Err()
		}
	})
	return err
}

// Shutdown closes the NATS connection gracefully. Idempotent.
func (c *Client) Shutdown(ctx context.Context) error {
	var err error
	c.close.Do(func() {
		c.closed.Store(true)
		done := make(chan struct{})
		go func() {
			c.nc.Close()
			close(done)
		}()
		select {
		case <-done:
		case <-ctx.Done():
			err = ctx.Err()
		}
	})
	return err
}

func parseRetention(s string) n.RetentionPolicy {
	switch s {
	case "interest":
		return n.InterestPolicy
	case "workqueue":
		return n.WorkQueuePolicy
	default:
		return n.LimitsPolicy
	}
}

func parseStorage(s string) n.StorageType {
	switch s {
	case "memory":
		return n.MemoryStorage
	default:
		return n.FileStorage
	}
}

func (c *Client) startSpan(ctx context.Context, name string) (context.Context, observability.Span) {
	if c.obs.Tracer == nil {
		return ctx, &noopSpan{}
	}
	return c.obs.Tracer.Start(ctx, name)
}

type noopSpan struct{}

func (n *noopSpan) End()                                     {}
func (n *noopSpan) SetAttributes(...observability.Attribute) {}
func (n *noopSpan) RecordError(error)                        {}

type atomicBool struct {
	v bool
	m sync.RWMutex
}

func (a *atomicBool) Store(v bool) {
	a.m.Lock()
	a.v = v
	a.m.Unlock()
}

func (a *atomicBool) Load() bool {
	a.m.RLock()
	defer a.m.RUnlock()
	return a.v
}
