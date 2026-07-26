package clickhouse

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/katana-studio/go-commons-libs/observability"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// clickHouseImage is a version available in the local Docker cache of the
// development environment; the native protocol port is 9000 (9440 with TLS)
// and the HTTP port 8123 is used only for the readiness check.
const clickHouseImage = "clickhouse/clickhouse-server:25.3-alpine"

// clickHouseTestPassword is assigned to the default user in every test
// container via the CLICKHOUSE_PASSWORD entrypoint variable, so all tests
// exercise authenticated connections.
const clickHouseTestPassword = "it-test-password"

// tlsServerConfig enables the secure native port (9440) on the test container
// and points the server at the mounted test certificates.
const tlsServerConfig = `<clickhouse>
	<tcp_port_secure>9440</tcp_port_secure>
	<openSSL>
		<server>
			<certificateFile>/etc/clickhouse-server/certs/server.crt</certificateFile>
			<privateKeyFile>/etc/clickhouse-server/certs/server.key</privateKeyFile>
			<verificationMode>none</verificationMode>
			<loadDefaultCAFile>false</loadDefaultCAFile>
			<disableProtocols>sslv2,sslv3</disableProtocols>
		</server>
	</openSSL>
</clickhouse>
`

// startClickHouse starts a ClickHouse container for one test with password
// auth enabled on the default user and returns a Config pointing at its
// mapped native port (9000). The container is terminated when the test
// finishes; the HTTP port 8123 is used only for the readiness check.
func startClickHouse(t *testing.T) Config {
	t.Helper()
	return startClickHouseContainer(t, "9000/tcp", nil)
}

// startClickHouseTLS is like startClickHouse but mounts a runtime-generated
// CA/server certificate pair and a config enabling the secure native port,
// returning a Config pointing at the mapped 9440 port. The caller still has
// to set Config.TLSConfig.
func startClickHouseTLS(t *testing.T) Config {
	t.Helper()
	certPEM, keyPEM := generateServerCert(t)
	files := []testcontainers.ContainerFile{
		{Reader: bytes.NewReader(certPEM), ContainerFilePath: "/etc/clickhouse-server/certs/server.crt", FileMode: 0o644},
		{Reader: bytes.NewReader(keyPEM), ContainerFilePath: "/etc/clickhouse-server/certs/server.key", FileMode: 0o644},
		{Reader: strings.NewReader(tlsServerConfig), ContainerFilePath: "/etc/clickhouse-server/config.d/tls.xml", FileMode: 0o644},
	}
	return startClickHouseContainer(t, "9440/tcp", files)
}

// startClickHouseContainer runs one container with CLICKHOUSE_PASSWORD set and
// returns a Config with Addr/Username/Password filled for the given native
// port. files are copied into the container before startup (used for TLS).
func startClickHouseContainer(t *testing.T, nativePort string, files []testcontainers.ContainerFile) Config {
	t.Helper()
	testcontainers.SkipIfProviderIsNotHealthy(t)

	ctx := context.Background()
	req := testcontainers.ContainerRequest{
		Image:        clickHouseImage,
		ExposedPorts: []string{"9000/tcp", "9440/tcp", "8123/tcp"},
		Env:          map[string]string{"CLICKHOUSE_PASSWORD": clickHouseTestPassword},
		Files:        files,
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
	port, err := container.MappedPort(ctx, nativePort)
	if err != nil {
		t.Fatalf("container mapped port: %v", err)
	}
	return Config{
		Addr:     host + ":" + port.Port(),
		Username: "default",
		Password: clickHouseTestPassword,
	}
}

// generateServerCert creates a CA and a localhost server certificate signed
// by it, returned as PEM blocks, so the TLS integration test can run without
// any pre-existing certificate infrastructure.
func generateServerCert(t *testing.T) (certPEM, keyPEM []byte) {
	t.Helper()

	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate CA key: %v", err)
	}
	caTmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "clickhouse-it-ca"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatalf("create CA certificate: %v", err)
	}
	caCert, err := x509.ParseCertificate(caDER)
	if err != nil {
		t.Fatalf("parse CA certificate: %v", err)
	}

	serverKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate server key: %v", err)
	}
	serverTmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(2),
		Subject:               pkix.Name{CommonName: "localhost"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:              []string{"localhost"},
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
		BasicConstraintsValid: true,
	}
	serverDER, err := x509.CreateCertificate(rand.Reader, serverTmpl, caCert, &serverKey.PublicKey, caKey)
	if err != nil {
		t.Fatalf("create server certificate: %v", err)
	}
	keyDER, err := x509.MarshalECPrivateKey(serverKey)
	if err != nil {
		t.Fatalf("marshal server key: %v", err)
	}

	certPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: serverDER})
	keyPEM = pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	return certPEM, keyPEM
}

// newIntegrationStore creates a Store against the container described by cfg
// with AutoCreateTable enabled for the given table.
func newIntegrationStore(t *testing.T, cfg Config, table string) *Store {
	t.Helper()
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
// connection built from the same options as the store, so it also works after
// the store under test is shut down and on authenticated/TLS endpoints.
func queryEvents(t *testing.T, cfg Config, table string) []eventRow {
	t.Helper()
	ctx := context.Background()

	cfg.setDefaults()
	conn, err := clickhouse.Open(cfg.options())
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
func waitForRowCount(t *testing.T, cfg Config, table string, want int, timeout time.Duration) []eventRow {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		rows := queryEvents(t, cfg, table)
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
	cfg := startClickHouse(t)
	cfg.BatchSize = 3
	cfg.FlushInterval = time.Hour // only count-triggered flushes
	store := newIntegrationStore(t, cfg, table)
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

	rows := waitForRowCount(t, cfg, table, len(events), 10*time.Second)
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
	cfg := startClickHouse(t)
	cfg.BatchSize = 1000 // never reached by count
	cfg.FlushInterval = 200 * time.Millisecond
	store := newIntegrationStore(t, cfg, table)
	ctx := context.Background()

	for _, name := range []string{"t1", "t2"} {
		if err := store.RecordEvent(ctx, Event{Timestamp: time.Now(), Name: name}); err != nil {
			t.Fatalf("RecordEvent: %v", err)
		}
	}

	// The ticker must flush even though the buffer never filled.
	waitForRowCount(t, cfg, table, 2, 10*time.Second)
}

func TestIntegration_FlushOnShutdown(t *testing.T) {
	const table = "it_shutdown"
	cfg := startClickHouse(t)
	cfg.BatchSize = 1000          // never reached by count
	cfg.FlushInterval = time.Hour // never reached by ticker
	cfg.Table = table
	cfg.AutoCreateTable = true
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

	rows := waitForRowCount(t, cfg, table, 1, 10*time.Second)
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
	cfg := startClickHouse(t)
	cfg.BatchSize = 1000
	cfg.FlushInterval = time.Hour
	store := newIntegrationStore(t, cfg, table)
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

func TestIntegration_Auth(t *testing.T) {
	ctx := context.Background()
	base := startClickHouse(t)

	// Valid credentials connect and ping.
	store, err := New(ctx, base, observability.NoOp())
	if err != nil {
		t.Fatalf("New with valid credentials: %v", err)
	}
	if err := store.HealthCheck(ctx); err != nil {
		t.Errorf("HealthCheck with valid credentials: %v", err)
	}
	if err := store.Shutdown(ctx); err != nil {
		t.Errorf("Shutdown: %v", err)
	}

	// Wrong password must fail New with a descriptive error.
	invalid := base
	invalid.Password = "wrong-password"
	if _, err := New(ctx, invalid, observability.NoOp()); err == nil {
		t.Fatal("New with invalid credentials: expected error, got nil")
	} else if !strings.Contains(err.Error(), "ping clickhouse") {
		t.Errorf("error should wrap the ping failure, got: %v", err)
	}
}

func TestIntegration_TLSConnection(t *testing.T) {
	const table = "it_tls"
	cfg := startClickHouseTLS(t)
	// InsecureSkipVerify is set ONLY in this test, against the self-signed
	// certificate generated above; the library never sets it on its own.
	cfg.TLSConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // test-only, see comment
	store := newIntegrationStore(t, cfg, table)
	ctx := context.Background()

	if err := store.HealthCheck(ctx); err != nil {
		t.Fatalf("HealthCheck over TLS: %v", err)
	}
	if err := store.RecordEvent(ctx, Event{Timestamp: time.Now(), Name: "tls-event"}); err != nil {
		t.Fatalf("RecordEvent over TLS: %v", err)
	}
	if err := store.Flush(ctx); err != nil {
		t.Fatalf("Flush over TLS: %v", err)
	}

	rows := waitForRowCount(t, cfg, table, 1, 10*time.Second)
	if rows[0].Name != "tls-event" {
		t.Errorf("row name = %q, want tls-event", rows[0].Name)
	}
}
