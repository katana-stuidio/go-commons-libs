// Package nats provides a NATS JetStream connector.
package nats

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/katana-studio/go-commons-libs/observability"
	n "github.com/nats-io/nats.go"
)

// Config holds NATS connection settings.
type Config struct {
	// URL is the NATS server endpoint (default: nats://localhost:4222).
	URL string
	// MaxRetries is the number of retries for JetStream publish (default: 3).
	MaxRetries int
	// RetryWait is the interval between retries (default: 1s).
	RetryWait time.Duration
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

	return &Client{nc: nc, js: js, obs: obs}, nil
}

// Publish sends a message to a JetStream subject with native retry.
func (c *Client) Publish(ctx context.Context, subject string, payload []byte) error {
	if c.closed.Load() {
		return fmt.Errorf("nats client is closed")
	}

	ctx, span := c.startSpan(ctx, "nats.Publish")
	defer span.End()
	span.SetAttributes(observability.String("mq.destination", subject))

	start := time.Now()
	_, err := c.js.Publish(subject, payload,
		n.MsgId(fmt.Sprintf("%d", time.Now().UnixNano())),
	)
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
func (c *Client) Subscribe(subject string, handler func(msg *n.Msg)) error {
	if c.closed.Load() {
		return fmt.Errorf("nats client is closed")
	}

	_, err := c.js.Subscribe(subject, func(msg *n.Msg) {
		handler(msg)
	}, n.ManualAck())
	if err != nil {
		return fmt.Errorf("subscribe %q: %w", subject, err)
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
