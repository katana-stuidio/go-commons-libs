package clickhouse

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/katana-studio/go-commons-libs/observability"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// clickHouseImage is a version available in the local Docker cache of the
// development environment; the native protocol port is 9000 and the HTTP
// port 8123 is used only for the readiness check.
const clickHouseImage = "clickhouse/clickhouse-server:25.3-alpine"

// startClickHouse starts a ClickHouse container for one test and returns its
// native protocol address (host:9000 mapped). The container is terminated when
// the test finishes; the HTTP port 8123 is used only for the readiness check.
func startClickHouse(t *testing.T) string {
	t.Helper()
	testcontainers.SkipIfProviderIsNotHealthy(t)

	ctx := context.Background()
	req := testcontainers.ContainerRequest{
		Image:        clickHouseImage,
		ExposedPorts: []string{"9000/tcp", "8123/tcp"},
		// Skip the entrypoint user setup so the default user keeps an empty
		// password and is reachable over the mapped network port (the
		// connector intentionally has no auth settings yet).
		Env: map[string]string{"CLICKHOUSE_SKIP_USER_SETUP": "1"},
		WaitingFor: wait.ForHTTP("/ping").
			WithPort("8123/tcp").
			WithStartupTimeout(60 * time.Second),
	}
	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: req,
		Started:          true,
	})
	if err != nil {
		t.Fatalf("start clickhouse container: %v", err)
	}
	t.Cleanup(func() {
		if err := container.Terminate(ctx); err != nil {
			t.Logf("terminate clickhouse container: %v", err)
		}
	})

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

// newIntegrationStore creates a Store against the container at addr with
// AutoCreateTable enabled for the given table.
func newIntegrationStore(t *testing.T, addr, table string, cfg Config) *Store {
	t.Helper()
	cfg.Addr = addr
	cfg.Table = table
	cfg.AutoCreateTable = true
	store, err := New(context.Background(), cfg, observability.NoOp())
	if err != nil {
		t.Fatalf("clickhouse.New: %v", err)
	}
	t.Cleanup(func() { _ = store.Shutdown(context.Background()) })
	return store
}

// eventRow mirrors the generic events table for SELECT assertions.
type eventRow struct {
	Timestamp time.Time `ch:"timestamp"`
	Name      string    `ch:"name"`
	Payload   string    `ch:"payload"`
}

// queryEvents reads all rows of the given table through a throwaway
// connection, so it also works after the store under test is shut down.
func queryEvents(t *testing.T, addr, table string) []eventRow {
	t.Helper()
	ctx := context.Background()

	conn, err := clickhouse.Open(&clickhouse.Options{Addr: []string{addr}})
	if err != nil {
		t.Fatalf("open query connection: %v", err)
	}
	defer func() { _ = conn.Close() }()

	var rows []eventRow
	if err := conn.Select(ctx, &rows, "SELECT timestamp, name, payload FROM "+table+" ORDER BY name"); err != nil {
		t.Fatalf("select from %s: %v", table, err)
	}
	return rows
}

// waitForRowCount polls the table until it has the expected number of rows or
// the timeout elapses.
func waitForRowCount(t *testing.T, addr, table string, want int, timeout time.Duration) []eventRow {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		rows := queryEvents(t, addr, table)
		if len(rows) >= want {
			return rows
		}
		if time.Now().After(deadline) {
			t.Fatalf("timeout waiting for %d rows in %s, got %d", want, table, len(rows))
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func TestIntegration_FlushByBatchSize(t *testing.T) {
	const table = "it_batch_size"
	addr := startClickHouse(t)
	store := newIntegrationStore(t, addr, table, Config{
		BatchSize:     3,
		FlushInterval: time.Hour, // only count-triggered flushes
	})
	ctx := context.Background()

	ts := time.Now().Truncate(time.Millisecond)
	events := []Event{
		{Timestamp: ts, Name: "e1", Payload: map[string]any{"path": "/a", "n": 1}},
		{Timestamp: ts.Add(time.Second), Name: "e2", Payload: map[string]any{"path": "/b", "n": 2}},
		{Timestamp: ts.Add(2 * time.Second), Name: "e3", Payload: map[string]any{"path": "/c", "n": 3}},
	}
	for i, ev := range events {
		if err := store.RecordEvent(ctx, ev); err != nil {
			t.Fatalf("RecordEvent %d: %v", i, err)
		}
	}

	rows := waitForRowCount(t, addr, table, len(events), 10*time.Second)
	if len(rows) != len(events) {
		t.Fatalf("row count = %d, want %d", len(rows), len(events))
	}
	for i, ev := range events {
		row := rows[i]
		if row.Name != ev.Name {
			t.Errorf("row %d: name = %q, want %q", i, row.Name, ev.Name)
		}
		if !row.Timestamp.Equal(ev.Timestamp) {
			t.Errorf("row %d: timestamp = %v, want %v", i, row.Timestamp, ev.Timestamp)
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(row.Payload), &payload); err != nil {
			t.Errorf("row %d: payload is not valid JSON: %v", i, err)
			continue
		}
		want, _ := json.Marshal(ev.Payload)
		got, _ := json.Marshal(payload)
		if string(got) != string(want) {
			t.Errorf("row %d: payload = %s, want %s", i, got, want)
		}
	}
}

func TestIntegration_FlushByTicker(t *testing.T) {
	const table = "it_ticker"
	addr := startClickHouse(t)
	store := newIntegrationStore(t, addr, table, Config{
		BatchSize:     1000, // never reached by count
		FlushInterval: 200 * time.Millisecond,
	})
	ctx := context.Background()

	for _, name := range []string{"t1", "t2"} {
		if err := store.RecordEvent(ctx, Event{Timestamp: time.Now(), Name: name}); err != nil {
			t.Fatalf("RecordEvent: %v", err)
		}
	}

	// The ticker must flush even though the buffer never filled.
	waitForRowCount(t, addr, table, 2, 10*time.Second)
}

func TestIntegration_FlushOnShutdown(t *testing.T) {
	const table = "it_shutdown"
	addr := startClickHouse(t)
	cfg := Config{
		BatchSize:       1000,      // never reached by count
		FlushInterval:   time.Hour, // never reached by ticker
		Table:           table,
		AutoCreateTable: true,
		Addr:            addr,
	}
	ctx := context.Background()
	store, err := New(ctx, cfg, observability.NoOp())
	if err != nil {
		t.Fatalf("clickhouse.New: %v", err)
	}

	if err := store.RecordEvent(ctx, Event{Timestamp: time.Now(), Name: "pending"}); err != nil {
		t.Fatalf("RecordEvent: %v", err)
	}
	if err := store.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}

	rows := waitForRowCount(t, addr, table, 1, 10*time.Second)
	if rows[0].Name != "pending" {
		t.Errorf("row name = %q, want pending", rows[0].Name)
	}

	// Operations after shutdown must report ErrClosed.
	if err := store.RecordEvent(ctx, Event{Name: "x"}); !errors.Is(err, ErrClosed) {
		t.Errorf("RecordEvent after shutdown: expected ErrClosed, got %v", err)
	}
	if err := store.Flush(ctx); !errors.Is(err, ErrClosed) {
		t.Errorf("Flush after shutdown: expected ErrClosed, got %v", err)
	}
}

func TestIntegration_FlushContextCanceled(t *testing.T) {
	const table = "it_ctx"
	store := newIntegrationStore(t, startClickHouse(t), table, Config{
		BatchSize:     1000,
		FlushInterval: time.Hour,
	})
	ctx := context.Background()

	if err := store.RecordEvent(ctx, Event{Timestamp: time.Now(), Name: "blocked"}); err != nil {
		t.Fatalf("RecordEvent: %v", err)
	}

	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()

	done := make(chan error, 1)
	go func() { done <- store.Flush(canceledCtx) }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("Flush with canceled context: expected error, got nil")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Flush with canceled context blocked indefinitely")
	}
}
