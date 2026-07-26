package redis

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/katana-studio/go-commons-libs/observability"
	gr "github.com/redis/go-redis/v9"
	"github.com/testcontainers/testcontainers-go"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
)

func startRedis(t *testing.T) *Client {
	t.Helper()
	testcontainers.SkipIfProviderIsNotHealthy(t)

	ctx := context.Background()
	container, err := tcredis.Run(ctx, "redis:7-alpine")
	if err != nil {
		t.Fatalf("start redis container: %v", err)
	}
	t.Cleanup(func() {
		if err := container.Terminate(ctx); err != nil {
			t.Logf("terminate redis container: %v", err)
		}
	})

	uri, err := container.ConnectionString(ctx)
	if err != nil {
		t.Fatalf("redis connection string: %v", err)
	}
	addr := strings.TrimPrefix(uri, "redis://")

	client, err := New(ctx, Config{Addr: addr}, observability.NoOp())
	if err != nil {
		t.Fatalf("redis.New: %v", err)
	}
	t.Cleanup(func() { _ = client.Shutdown(context.Background()) })
	return client
}

func TestIntegration_HealthCheck(t *testing.T) {
	client := startRedis(t)
	if err := client.HealthCheck(context.Background()); err != nil {
		t.Fatalf("HealthCheck: %v", err)
	}
}

func TestIntegration_GetOrSet_HitMiss(t *testing.T) {
	client := startRedis(t)
	ctx := context.Background()

	calls := 0
	factory := func(context.Context) (string, error) {
		calls++
		return "computed", nil
	}

	val, err := client.GetOrSet(ctx, "k1", time.Minute, factory)
	if err != nil {
		t.Fatalf("first GetOrSet: %v", err)
	}
	if val != "computed" || calls != 1 {
		t.Fatalf("miss: val=%q calls=%d", val, calls)
	}

	val, err = client.GetOrSet(ctx, "k1", time.Minute, factory)
	if err != nil {
		t.Fatalf("second GetOrSet: %v", err)
	}
	if val != "computed" || calls != 1 {
		t.Fatalf("hit: val=%q calls=%d (factory should not run on hit)", val, calls)
	}
}

func TestIntegration_GetOrSet_FactoryError(t *testing.T) {
	client := startRedis(t)
	factoryErr := errors.New("factory failed")
	_, err := client.GetOrSet(context.Background(), "k2", 0, func(context.Context) (string, error) {
		return "", factoryErr
	})
	if !errors.Is(err, factoryErr) {
		t.Fatalf("expected factory error, got %v", err)
	}
}

func TestIntegration_GetOrSet_StampedeMitigated(t *testing.T) {
	client := startRedis(t)
	ctx := context.Background()

	const goroutines = 32
	var calls atomic.Int64
	factory := func(context.Context) (string, error) {
		calls.Add(1)
		time.Sleep(50 * time.Millisecond) // force overlap between goroutines
		return "shared-value", nil
	}

	start := make(chan struct{})
	vals := make([]string, goroutines)
	errs := make([]error, goroutines)
	var wg sync.WaitGroup
	for i := range goroutines {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start // start barrier: release all goroutines at once
			vals[i], errs[i] = client.GetOrSet(ctx, "stampede-key", time.Minute, factory)
		}()
	}
	close(start)
	wg.Wait()

	for i := range goroutines {
		if errs[i] != nil {
			t.Fatalf("goroutine %d: GetOrSet: %v", i, errs[i])
		}
		if vals[i] != "shared-value" {
			t.Fatalf("goroutine %d: val = %q, want shared-value", i, vals[i])
		}
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("factory calls = %d, want 1 (singleflight dedup)", got)
	}
}

func TestIntegration_GetOrSet_FactoryReceivesContext(t *testing.T) {
	client := startRedis(t)

	type ctxKey struct{}
	ctx := context.WithValue(context.Background(), ctxKey{}, "caller-value")

	var gotCtx context.Context
	val, err := client.GetOrSet(ctx, "ctx-key", time.Minute, func(ctx context.Context) (string, error) {
		gotCtx = ctx
		return "ok", nil
	})
	if err != nil {
		t.Fatalf("GetOrSet: %v", err)
	}
	if val != "ok" {
		t.Fatalf("val = %q, want ok", val)
	}
	if gotCtx == nil {
		t.Fatal("factory received nil context")
	}
	if got := gotCtx.Value(ctxKey{}); got != "caller-value" {
		t.Fatalf("factory ctx value = %v, want caller-value (ctx must derive from caller's)", got)
	}
}

func TestIntegration_GetOrSet_FactoryContextCancellation(t *testing.T) {
	client := startRedis(t)

	ctx, cancel := context.WithCancel(context.Background())
	factoryEntered := make(chan struct{})

	errs := make(chan error, 1)
	go func() {
		_, err := client.GetOrSet(ctx, "cancel-key", time.Minute, func(ctx context.Context) (string, error) {
			close(factoryEntered)
			<-ctx.Done() // block until the caller cancels
			return "", ctx.Err()
		})
		errs <- err
	}()

	<-factoryEntered
	cancel()

	if err := <-errs; !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestIntegration_GetOrSet_FactoryErrorNotCached(t *testing.T) {
	client := startRedis(t)
	ctx := context.Background()

	var calls atomic.Int64
	factoryErr := errors.New("factory failed")
	factory := func(context.Context) (string, error) {
		if calls.Add(1) == 1 {
			time.Sleep(50 * time.Millisecond) // force overlap so all callers join the flight
			return "", factoryErr
		}
		return "recovered", nil
	}

	// Concurrent callers in the same flight all receive the factory error.
	const goroutines = 8
	start := make(chan struct{})
	errs := make([]error, goroutines)
	var wg sync.WaitGroup
	for i := range goroutines {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, errs[i] = client.GetOrSet(ctx, "flaky-key", time.Minute, factory)
		}()
	}
	close(start)
	wg.Wait()

	for i := range goroutines {
		if !errors.Is(errs[i], factoryErr) {
			t.Fatalf("goroutine %d: err = %v, want factory error", i, errs[i])
		}
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("factory calls = %d, want 1 (error shared by the flight)", got)
	}

	// The error was not cached: the key stays absent and the next call
	// executes the factory again.
	if _, err := client.Get(ctx, "flaky-key").Result(); err != gr.Nil {
		t.Fatalf("key after factory error: err = %v, want redis.Nil", err)
	}
	val, err := client.GetOrSet(ctx, "flaky-key", time.Minute, factory)
	if err != nil {
		t.Fatalf("second GetOrSet: %v", err)
	}
	if val != "recovered" || calls.Load() != 2 {
		t.Fatalf("retry: val=%q calls=%d, want recovered/2", val, calls.Load())
	}
}

func TestIntegration_Incr(t *testing.T) {
	client := startRedis(t)
	ctx := context.Background()

	for want := int64(1); want <= 3; want++ {
		got, err := client.Incr(ctx, "counter")
		if err != nil {
			t.Fatalf("Incr: %v", err)
		}
		if got != want {
			t.Fatalf("Incr = %d, want %d", got, want)
		}
	}
}

func TestIntegration_Publish(t *testing.T) {
	client := startRedis(t)
	ctx := context.Background()

	sub := client.Subscribe(ctx, "events")
	defer func() { _ = sub.Close() }()

	if err := client.Publish(ctx, "events", "hello"); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	msg, err := sub.ReceiveMessage(ctx)
	if err != nil {
		t.Fatalf("ReceiveMessage: %v", err)
	}
	if msg.Payload != "hello" {
		t.Fatalf("payload = %q, want hello", msg.Payload)
	}
}
