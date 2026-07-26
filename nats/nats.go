// Package nats provides a NATS JetStream connector.
package nats

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"time"

	"github.com/katana-studio/go-commons-libs/observability"
	n "github.com/nats-io/nats.go"
	"github.com/nats-io/nuid"
)

// Sentinel errors returned by the client. Use errors.Is to match them.
var (
	// ErrClosed is returned when an operation is attempted on a closed client.
	ErrClosed = errors.New("nats: client is closed")
	// ErrNotConnected is returned when the connection is not in CONNECTED state.
	ErrNotConnected = errors.New("nats: not connected")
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
	// Duplicates is the window within which the server deduplicates messages
	// by Nats-Msg-Id. The zero value omits the field, keeping the server
	// default (2 minutes).
	Duplicates time.Duration
}

// Config holds NATS connection settings.
type Config struct {
	// URL is the NATS server endpoint (default: nats://localhost:4222).
	URL string
	// MaxRetries is the number of retries for JetStream publish (default: 3).
	// Only transient errors (timeouts, no responders) are retried, with
	// exponential backoff and jitter based on RetryWait.
	MaxRetries int
	// RetryWait is the base interval between publish retries (default: 1s).
	RetryWait time.Duration
	// Name is an optional human-readable connection name.
	Name string
	// User and Password enable username/password authentication (optional).
	User     string
	Password string
	// Token enables token authentication (optional).
	Token string
	// NKeyFile is the path to an NKey seed file (optional).
	NKeyFile string
	// CredsFile is the path to a JWT credentials file (optional).
	CredsFile string
	// TLSConfig enables TLS when non-nil (optional).
	TLSConfig *tls.Config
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

// dialOptions assembles the nats.Option list from Config.
func (c *Config) dialOptions() ([]n.Option, error) {
	var opts []n.Option
	if c.Name != "" {
		opts = append(opts, n.Name(c.Name))
	}
	if c.User != "" || c.Password != "" {
		opts = append(opts, n.UserInfo(c.User, c.Password))
	}
	if c.Token != "" {
		opts = append(opts, n.Token(c.Token))
	}
	if c.NKeyFile != "" {
		opt, err := n.NkeyOptionFromSeed(c.NKeyFile)
		if err != nil {
			return nil, fmt.Errorf("nkey seed file: %w", err)
		}
		opts = append(opts, opt)
	}
	if c.CredsFile != "" {
		opts = append(opts, n.UserCredentials(c.CredsFile))
	}
	if c.TLSConfig != nil {
		opts = append(opts, n.Secure(c.TLSConfig))
	}
	return opts, nil
}

// SubscribeOptions configures a JetStream subscription.
type SubscribeOptions struct {
	// Durable is the durable consumer name (optional).
	Durable string
	// QueueGroup is the queue group for load balancing (optional).
	QueueGroup string
	// AckWait is how long the server waits for an ack before redelivery (optional).
	AckWait time.Duration
	// MaxDeliver is the maximum number of delivery attempts (optional).
	// Mutually exclusive with Backoff.
	MaxDeliver int
	// Backoff is an explicit redelivery backoff schedule (optional).
	// Mutually exclusive with MaxDeliver.
	Backoff []time.Duration
}

// Client manages a persistent NATS connection with JetStream.
type Client struct {
	nc     *n.Conn
	js     n.JetStreamContext
	obs    observability.Observability
	closed atomic.Bool

	drainOnce    sync.Once
	shutdownOnce sync.Once

	maxRetries int
	retryWait  time.Duration
}

// New creates a new NATS JetStream client.
//
// Cancellation note: nats.Connect itself is not context-aware, so ctx is
// honored on a best-effort basis — the dial runs in the background and, if it
// completes after ctx is cancelled, the connection is closed immediately.
func New(ctx context.Context, cfg Config, obs observability.Observability) (*Client, error) {
	cfg.setDefaults()

	opts, err := cfg.dialOptions()
	if err != nil {
		return nil, fmt.Errorf("nats options: %w", err)
	}

	nc, err := dial(ctx, cfg.URL, opts)
	if err != nil {
		return nil, fmt.Errorf("connect nats: %w", err)
	}

	js, err := nc.JetStream()
	if err != nil {
		nc.Close()
		return nil, fmt.Errorf("jetstream context: %w", err)
	}

	client := &Client{
		nc:         nc,
		js:         js,
		obs:        obs,
		maxRetries: cfg.MaxRetries,
		retryWait:  cfg.RetryWait,
	}
	for _, stream := range cfg.Streams {
		if err := client.EnsureStream(ctx, stream); err != nil {
			nc.Close()
			return nil, err
		}
	}
	return client, nil
}

// dial connects in a goroutine so ctx cancellation can abort the wait.
func dial(ctx context.Context, url string, opts []n.Option) (*n.Conn, error) {
	type result struct {
		nc  *n.Conn
		err error
	}
	ch := make(chan result, 1)
	go func() {
		nc, err := n.Connect(url, opts...)
		ch <- result{nc: nc, err: err}
	}()

	select {
	case r := <-ch:
		return r.nc, r.err
	case <-ctx.Done():
		// The dial finishes eventually (bounded by nats timeouts); close any
		// late connection so it does not leak.
		go func() {
			if r := <-ch; r.nc != nil {
				r.nc.Close()
			}
		}()
		return nil, ctx.Err()
	}
}

// PublishOption customizes a single Publish call.
type PublishOption func(*publishConfig)

type publishConfig struct {
	msgID string
}

// resolveMsgID returns the caller-supplied ID, falling back to a generated
// nuid when empty.
func (cfg publishConfig) resolveMsgID() string {
	if cfg.msgID == "" {
		return nuid.Next()
	}
	return cfg.msgID
}

// WithMsgID sets the Nats-Msg-Id header for the publish, letting the caller
// supply its own idempotency key (e.g. a domain event ID). Publishing the
// same ID more than once within the stream's deduplication window
// (StreamConfig.Duplicates, server default 2min) is deduplicated by
// JetStream: the second publish is acknowledged with success but discarded,
// so two distinct events must not share an ID. An empty id falls back to a
// generated nuid, as if no option was provided.
func WithMsgID(id string) PublishOption {
	return func(cfg *publishConfig) {
		cfg.msgID = id
	}
}

// Publish sends a message to a JetStream subject, retrying transient errors
// with backoff and jitter (see Config.MaxRetries/RetryWait).
//
// The Nats-Msg-Id is generated once per Publish call (a nuid, unless the
// caller supplies one via WithMsgID) and reused across all retry attempts,
// so retries of a publish whose ack was lost are deduplicated by the server
// instead of stored twice. Deduplication only holds within the stream's
// Duplicates window: a retry that lands after the window expired may still
// produce a duplicate.
func (c *Client) Publish(ctx context.Context, subject string, payload []byte, opts ...PublishOption) error {
	var cfg publishConfig
	for _, opt := range opts {
		opt(&cfg)
	}
	msgID := cfg.resolveMsgID()
	return c.publish(ctx, "nats.Publish", subject, func() (*n.PubAck, error) {
		return c.js.Publish(subject, payload, n.MsgId(msgID))
	})
}

// PublishMsg sends a pre-built JetStream message, preserving headers and
// optional message ID. Useful when callers need to attach metadata headers.
//
// If msg has no Nats-Msg-Id header, one is generated (a nuid) on the first
// attempt and kept for all retries, so retried publishes are deduplicated by
// the server within the stream's Duplicates window. The caller must not
// reuse the same *n.Msg concurrently across PublishMsg calls.
func (c *Client) PublishMsg(ctx context.Context, msg *n.Msg) error {
	return c.publish(ctx, "nats.PublishMsg", msg.Subject, func() (*n.PubAck, error) {
		if msg.Header.Get(n.MsgIdHdr) == "" {
			msg.Header.Set(n.MsgIdHdr, nuid.Next())
		}
		return c.js.PublishMsg(msg)
	})
}

func (c *Client) publish(ctx context.Context, spanName, subject string, fn func() (*n.PubAck, error)) error {
	if c.closed.Load() {
		return ErrClosed
	}

	ctx, span := c.startSpan(ctx, spanName)
	defer span.End()
	span.SetAttributes(observability.String("mq.destination", subject))

	start := time.Now()
	err := c.withRetry(ctx, func() error {
		_, err := fn()
		return err
	})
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

// withRetry runs fn, retrying transient errors with exponential backoff and
// full jitter, honoring ctx cancellation between attempts.
func (c *Client) withRetry(ctx context.Context, fn func() error) error {
	var err error
	for attempt := 0; ; attempt++ {
		if err = fn(); err == nil || !isTransient(err) || attempt >= c.maxRetries {
			return err
		}
		wait := backoff(c.retryWait, attempt)
		select {
		case <-ctx.Done():
			return errors.Join(err, ctx.Err())
		case <-time.After(wait):
		}
	}
}

// backoff returns base * 2^attempt with full jitter in [0, computed).
func backoff(base time.Duration, attempt int) time.Duration {
	d := base << attempt
	if d <= 0 {
		return 0
	}
	return time.Duration(rand.Int64N(int64(d)))
}

// isTransient reports whether err is worth retrying.
func isTransient(err error) bool {
	return errors.Is(err, n.ErrTimeout) || errors.Is(err, n.ErrNoResponders)
}

// Subscribe registers a handler for a subject with default options. The
// handler is responsible for ack. Returns the subscription so callers can
// unsubscribe or drain on shutdown.
func (c *Client) Subscribe(subject string, handler func(msg *n.Msg)) (*n.Subscription, error) {
	return c.SubscribeWithOptions(subject, handler, SubscribeOptions{})
}

// SubscribeWithOptions registers a handler for a subject with the given
// options (durable name, queue group, ack wait, delivery policy). The handler
// is responsible for ack. Returns the subscription so callers can unsubscribe
// or drain on shutdown.
func (c *Client) SubscribeWithOptions(subject string, handler func(msg *n.Msg), opts SubscribeOptions) (*n.Subscription, error) {
	if c.closed.Load() {
		return nil, ErrClosed
	}
	if len(opts.Backoff) > 0 && opts.MaxDeliver > 0 {
		return nil, fmt.Errorf("subscribe %q: Backoff and MaxDeliver are mutually exclusive", subject)
	}

	subOpts := []n.SubOpt{n.ManualAck()}
	if opts.Durable != "" {
		subOpts = append(subOpts, n.Durable(opts.Durable))
	}
	if opts.AckWait > 0 {
		subOpts = append(subOpts, n.AckWait(opts.AckWait))
	}
	if opts.MaxDeliver > 0 {
		subOpts = append(subOpts, n.MaxDeliver(opts.MaxDeliver))
	}
	if len(opts.Backoff) > 0 {
		subOpts = append(subOpts, n.BackOff(opts.Backoff))
	}

	var (
		sub *n.Subscription
		err error
	)
	if opts.QueueGroup != "" {
		sub, err = c.js.QueueSubscribe(subject, opts.QueueGroup, handler, subOpts...)
	} else {
		sub, err = c.js.Subscribe(subject, handler, subOpts...)
	}
	if err != nil {
		return nil, fmt.Errorf("subscribe %q: %w", subject, err)
	}
	return sub, nil
}

// EnsureStream creates a JetStream stream if it does not already exist.
func (c *Client) EnsureStream(ctx context.Context, cfg StreamConfig) error {
	if c.closed.Load() {
		return ErrClosed
	}

	ctx, span := c.startSpan(ctx, "nats.EnsureStream")
	defer span.End()
	span.SetAttributes(observability.String("stream.name", cfg.Name))

	streamCfg := n.StreamConfig{
		Name:       cfg.Name,
		Subjects:   cfg.Subjects,
		Retention:  parseRetention(cfg.Retention),
		Storage:    parseStorage(cfg.Storage),
		MaxMsgs:    cfg.MaxMsgs,
		MaxAge:     cfg.MaxAge,
		Replicas:   cfg.Replicas,
		Duplicates: cfg.Duplicates,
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
		return ErrNotConnected
	}
	return nil
}

// Drain gracefully drains the NATS connection, allowing in-flight messages to
// be processed before closing. Idempotent and independent from Shutdown:
// Drain followed by Shutdown succeeds.
func (c *Client) Drain(ctx context.Context) error {
	var err error
	c.drainOnce.Do(func() {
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

// Shutdown closes the NATS connection gracefully. Idempotent and independent
// from Drain: calling Shutdown after Drain succeeds.
func (c *Client) Shutdown(ctx context.Context) error {
	var err error
	c.shutdownOnce.Do(func() {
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
		return ctx, observability.NoopSpan{}
	}
	return c.obs.Tracer.Start(ctx, name)
}
