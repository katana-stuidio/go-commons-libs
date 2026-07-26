package nats

import (
	"context"
	"errors"
	"testing"
	"time"

	n "github.com/nats-io/nats.go"
)

func TestIsTransient(t *testing.T) {
	if !isTransient(n.ErrTimeout) {
		t.Error("ErrTimeout should be transient")
	}
	if !isTransient(n.ErrNoResponders) {
		t.Error("ErrNoResponders should be transient")
	}
	if !isTransient(fmt_wrap(n.ErrTimeout)) {
		t.Error("wrapped ErrTimeout should be transient")
	}
	for _, err := range []error{errors.New("boom"), n.ErrConnectionClosed, context.Canceled} {
		if isTransient(err) {
			t.Errorf("%v should not be transient", err)
		}
	}
}

func fmt_wrap(err error) error { return errors.Join(errors.New("wrap"), err) }

func TestBackoffBounds(t *testing.T) {
	base := 100 * time.Millisecond
	for attempt := 0; attempt < 5; attempt++ {
		wantMax := base << attempt
		for i := 0; i < 100; i++ {
			got := backoff(base, attempt)
			if got < 0 || got >= wantMax {
				t.Fatalf("backoff(%v, %d) = %v, want in [0, %v)", base, attempt, got, wantMax)
			}
		}
	}
}

func TestWithRetry_SucceedsAfterTransientFailures(t *testing.T) {
	c := &Client{maxRetries: 3, retryWait: time.Millisecond}
	calls := 0
	err := c.withRetry(context.Background(), func() error {
		calls++
		if calls < 3 {
			return n.ErrTimeout
		}
		return nil
	})
	if err != nil {
		t.Fatalf("withRetry: %v", err)
	}
	if calls != 3 {
		t.Fatalf("calls = %d, want 3", calls)
	}
}

func TestWithRetry_NoRetryOnNonTransient(t *testing.T) {
	c := &Client{maxRetries: 3, retryWait: time.Millisecond}
	boom := errors.New("boom")
	calls := 0
	err := c.withRetry(context.Background(), func() error {
		calls++
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1 (no retry for non-transient)", calls)
	}
}

func TestWithRetry_GivesUpAfterMaxRetries(t *testing.T) {
	c := &Client{maxRetries: 2, retryWait: time.Millisecond}
	calls := 0
	err := c.withRetry(context.Background(), func() error {
		calls++
		return n.ErrTimeout
	})
	if !errors.Is(err, n.ErrTimeout) {
		t.Fatalf("expected ErrTimeout, got %v", err)
	}
	if calls != 3 { // 1 initial + 2 retries
		t.Fatalf("calls = %d, want 3", calls)
	}
}

func TestWithRetry_HonorsContextCancellation(t *testing.T) {
	c := &Client{maxRetries: 10, retryWait: time.Hour}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := c.withRetry(ctx, func() error { return n.ErrTimeout })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestSentinel_ErrClosed_OnZeroClient(t *testing.T) {
	c := &Client{}
	c.closed.Store(true)

	if err := c.Publish(context.Background(), "s", nil); !errors.Is(err, ErrClosed) {
		t.Errorf("Publish: expected ErrClosed, got %v", err)
	}
	if err := c.PublishMsg(context.Background(), &n.Msg{Subject: "s"}); !errors.Is(err, ErrClosed) {
		t.Errorf("PublishMsg: expected ErrClosed, got %v", err)
	}
	if _, err := c.Subscribe("s", func(*n.Msg) {}); !errors.Is(err, ErrClosed) {
		t.Errorf("Subscribe: expected ErrClosed, got %v", err)
	}
	if err := c.EnsureStream(context.Background(), StreamConfig{Name: "x"}); !errors.Is(err, ErrClosed) {
		t.Errorf("EnsureStream: expected ErrClosed, got %v", err)
	}
}

func TestSentinel_ErrNotConnected(t *testing.T) {
	c := &Client{}
	if err := c.HealthCheck(context.Background()); !errors.Is(err, ErrNotConnected) {
		t.Errorf("expected ErrNotConnected, got %v", err)
	}
}

func TestSubscribeWithOptions_ConflictingDeliveryPolicies(t *testing.T) {
	c := &Client{}
	_, err := c.SubscribeWithOptions("s", func(*n.Msg) {}, SubscribeOptions{
		MaxDeliver: 3,
		Backoff:    []time.Duration{time.Second},
	})
	if err == nil {
		t.Fatal("expected error for Backoff + MaxDeliver")
	}
}

func TestWithMsgID_AppliedAndEmptyFallback(t *testing.T) {
	var cfg publishConfig
	WithMsgID("order-123")(&cfg)
	if got := cfg.resolveMsgID(); got != "order-123" {
		t.Errorf("resolveMsgID = %q, want order-123", got)
	}

	for _, opts := range [][]PublishOption{{}, {WithMsgID("")}} {
		var emptyCfg publishConfig
		for _, opt := range opts {
			opt(&emptyCfg)
		}
		id := emptyCfg.resolveMsgID()
		if id == "" {
			t.Fatal("expected generated nuid fallback, got empty ID")
		}
		if other := (publishConfig{}).resolveMsgID(); other == id {
			t.Fatalf("generated IDs should be unique, got %q twice", id)
		}
	}
}

func TestDialOptions_InvalidNKeyFile(t *testing.T) {
	cfg := Config{NKeyFile: "/nonexistent/seed.nk"}
	if _, err := cfg.dialOptions(); err == nil {
		t.Fatal("expected error for missing NKey seed file")
	}
}

func TestDialOptions_Assembled(t *testing.T) {
	cfg := Config{Name: "svc", User: "u", Password: "p", Token: "t", CredsFile: "/x.creds"}
	opts, err := cfg.dialOptions()
	if err != nil {
		t.Fatalf("dialOptions: %v", err)
	}
	// Name, UserInfo, Token, UserCredentials = 4 options.
	if len(opts) != 4 {
		t.Fatalf("len(opts) = %d, want 4", len(opts))
	}
}
