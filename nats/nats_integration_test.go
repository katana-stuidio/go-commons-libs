package nats

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/katana-studio/go-commons-libs/observability"
	n "github.com/nats-io/nats.go"
	"github.com/testcontainers/testcontainers-go"
	tcnats "github.com/testcontainers/testcontainers-go/modules/nats"
)

func startNATS(t *testing.T, streams ...StreamConfig) *Client {
	t.Helper()
	testcontainers.SkipIfProviderIsNotHealthy(t)

	ctx := context.Background()
	container, err := tcnats.Run(ctx, "nats:2.10-alpine")
	if err != nil {
		t.Fatalf("start nats container: %v", err)
	}
	t.Cleanup(func() {
		if err := container.Terminate(ctx); err != nil {
			t.Logf("terminate nats container: %v", err)
		}
	})

	url, err := container.ConnectionString(ctx)
	if err != nil {
		t.Fatalf("nats connection string: %v", err)
	}

	client, err := New(ctx, Config{
		URL:        url,
		Name:       "integration-test",
		Streams:    streams,
		RetryWait:  10 * time.Millisecond,
		MaxRetries: 3,
	}, observability.NoOp())
	if err != nil {
		t.Fatalf("nats.New: %v", err)
	}
	t.Cleanup(func() { _ = client.Shutdown(context.Background()) })
	return client
}

func TestIntegration_PublishSubscribeRoundTrip(t *testing.T) {
	client := startNATS(t, StreamConfig{Name: "EVENTS", Subjects: []string{"events.>"}})
	ctx := context.Background()

	received := make(chan string, 1)
	sub, err := client.Subscribe("events.created", func(msg *n.Msg) {
		received <- string(msg.Data)
		_ = msg.Ack()
	})
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	defer func() { _ = sub.Unsubscribe() }()

	if err := client.Publish(ctx, "events.created", []byte("hello")); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	select {
	case got := <-received:
		if got != "hello" {
			t.Fatalf("payload = %q, want hello", got)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("timeout waiting for message")
	}
}

func TestIntegration_PublishMsg_PreservesHeaders(t *testing.T) {
	client := startNATS(t, StreamConfig{Name: "HDR", Subjects: []string{"hdr.>"}})
	ctx := context.Background()

	received := make(chan *n.Msg, 1)
	sub, err := client.Subscribe("hdr.one", func(msg *n.Msg) {
		received <- msg
		_ = msg.Ack()
	})
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	defer func() { _ = sub.Unsubscribe() }()

	msg := n.NewMsg("hdr.one")
	msg.Header.Set("X-Trace", "abc123")
	msg.Data = []byte("payload")
	if err := client.PublishMsg(ctx, msg); err != nil {
		t.Fatalf("PublishMsg: %v", err)
	}

	select {
	case got := <-received:
		if got.Header.Get("X-Trace") != "abc123" {
			t.Fatalf("X-Trace = %q, want abc123", got.Header.Get("X-Trace"))
		}
	case <-time.After(10 * time.Second):
		t.Fatal("timeout waiting for message")
	}
}

func TestIntegration_DurableConsumer(t *testing.T) {
	client := startNATS(t, StreamConfig{Name: "DUR", Subjects: []string{"dur.>"}})

	sub, err := client.SubscribeWithOptions("dur.work", func(msg *n.Msg) {
		_ = msg.Ack()
	}, SubscribeOptions{
		Durable:    "worker-1",
		QueueGroup: "workers",
		AckWait:    5 * time.Second,
		MaxDeliver: 5,
	})
	if err != nil {
		t.Fatalf("SubscribeWithOptions: %v", err)
	}
	defer func() { _ = sub.Unsubscribe() }()

	info, err := sub.ConsumerInfo()
	if err != nil {
		t.Fatalf("ConsumerInfo: %v", err)
	}
	if info.Name != "worker-1" {
		t.Fatalf("consumer name = %q, want worker-1", info.Name)
	}
	if info.Config.MaxDeliver != 5 {
		t.Fatalf("MaxDeliver = %d, want 5", info.Config.MaxDeliver)
	}
}

func TestIntegration_DrainThenShutdown(t *testing.T) {
	client := startNATS(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := client.Drain(ctx); err != nil {
		t.Fatalf("Drain: %v", err)
	}
	if err := client.Drain(ctx); err != nil {
		t.Fatalf("second Drain: %v", err)
	}
	if err := client.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown after Drain: %v", err)
	}
	if err := client.Shutdown(ctx); err != nil {
		t.Fatalf("second Shutdown: %v", err)
	}

	if err := client.Publish(ctx, "any", nil); !errors.Is(err, ErrClosed) {
		t.Fatalf("Publish after close: expected ErrClosed, got %v", err)
	}
	if err := client.HealthCheck(ctx); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("HealthCheck after close: expected ErrNotConnected, got %v", err)
	}
}

func TestIntegration_MessageIDsUnique(t *testing.T) {
	client := startNATS(t, StreamConfig{Name: "IDS", Subjects: []string{"ids.>"}})
	ctx := context.Background()

	const total = 200
	ids := make(chan string, total)
	sub, err := client.Subscribe("ids.x", func(msg *n.Msg) {
		ids <- msg.Header.Get("Nats-Msg-Id")
		_ = msg.Ack()
	})
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	defer func() { _ = sub.Unsubscribe() }()

	for i := 0; i < total; i++ {
		if err := client.Publish(ctx, "ids.x", []byte("m")); err != nil {
			t.Fatalf("Publish %d: %v", i, err)
		}
	}

	seen := make(map[string]struct{}, total)
	for i := 0; i < total; i++ {
		select {
		case id := <-ids:
			if id == "" {
				t.Fatal("empty message ID")
			}
			if _, dup := seen[id]; dup {
				t.Fatalf("duplicate message ID %q", id)
			}
			seen[id] = struct{}{}
		case <-time.After(15 * time.Second):
			t.Fatalf("timeout after %d messages", i)
		}
	}
}
