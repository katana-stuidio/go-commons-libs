# go-commons-libs

Independent, reusable infrastructure packages for Go 1.26.4.

## Packages

| Package | Description | Import |
|---------|-------------|--------|
| `postgres` | PostgreSQL connector (pgx/v5 + sqlx) | `github.com/katana-studio/go-commons-libs/postgres` |
| `redis` | Redis connector (go-redis/v9) | `github.com/katana-studio/go-commons-libs/redis` |
| `nats` | NATS JetStream connector | `github.com/katana-studio/go-commons-libs/nats` |
| `clickhouse` | ClickHouse bulk insert connector | `github.com/katana-studio/go-commons-libs/clickhouse` |
| `minio` | MinIO object storage connector (minio-go/v7) | `github.com/katana-studio/go-commons-libs/minio` |
| `observability` | Pluggable telemetry interfaces | `github.com/katana-studio/go-commons-libs/observability` |
| `sqlite` | Test-only SQLite helper | `github.com/katana-studio/go-commons-libs/sqlite` |

> **Golden Rule:** Import only what you use. Each package is independent.
>
> **Module layout:** this repository is a single Go module, but Go's module graph
> pruning (Go >= 1.17) ensures your build only downloads and compiles the
> dependencies of the packages you actually import. Importing only `postgres`
> pulls just pgx/sqlx — never clickhouse-go, nats.go, go-redis, the CGO sqlite
> driver, or test-only dependencies (testcontainers, goleak).

## Quick Start

### PostgreSQL
```go
import (
    "github.com/katana-studio/go-commons-libs/postgres"
    "github.com/katana-studio/go-commons-libs/observability"
)

db, err := postgres.New(ctx, postgres.Config{
    DSN: "postgres://user:pass@localhost/db",
}, observability.NoOp())
if err != nil {
    log.Fatal(err)
}
defer db.Close()

// Instrumented methods return the real database/sql types:
res, err := db.ExecContext(ctx, "UPDATE users SET active = $1", true) // sql.Result
rows, err := db.QueryContext(ctx, "SELECT id FROM users")             // *sql.Rows
```

#### Transaction-scoped session variables: `WithSessionVars`

`WithSessionVars` runs a function inside a transaction with arbitrary
PostgreSQL session variables applied **transaction-locally** via the
parameterized `set_config($1, $2, true)` form. Values are visible only inside
the callback and never leak to other pooled connections. Keys are validated
against GUC identifier rules; the transaction rolls back on error or panic.

```go
err := db.WithSessionVars(ctx, map[string]string{
    "app.current_tenant": "acme", // any qualified GUC name; library is agnostic
}, func(tx *sqlx.Tx) error {
    // current_setting('app.current_tenant', true) == 'acme' only here
    _, err := tx.ExecContext(ctx, "INSERT INTO documents (tenant, title) VALUES ($1, $2)", "acme", "report")
    return err
})
```

> **Usage example (not part of the library): Row-Level Security.** A common
> pattern built on this primitive is multi-tenant isolation with RLS. The SQL
> below is an *example for your application*, not something the library
> creates:
>
> ```sql
> CREATE TABLE documents (
>     id     serial PRIMARY KEY,
>     tenant text NOT NULL,
>     title  text NOT NULL
> );
> ALTER TABLE documents ENABLE ROW LEVEL SECURITY;
> ALTER TABLE documents FORCE ROW LEVEL SECURITY; -- applies to the owner too
> CREATE POLICY tenant_isolation ON documents
>     USING (tenant = current_setting('app.current_tenant', true))
>     WITH CHECK (tenant = current_setting('app.current_tenant', true));
> -- use a NOSUPERUSER role: superusers bypass RLS even with FORCE
> ```
>
> Then every request wraps its queries with `WithSessionVars` setting the
> tenant key, and PostgreSQL itself enforces isolation.

### Redis
```go
client, err := redis.New(ctx, redis.Config{
    Addr:      "localhost:6379",
    Password:  "secret",          // optional
    TLSConfig: &tls.Config{},     // optional; enables TLS
}, observability.NoOp())
// New pings the server honoring ctx and fails fast if unreachable.
if err != nil {
    log.Fatal(err)
}
defer client.Close()

val, err := client.GetOrSet(ctx, "key", time.Minute, func() (string, error) {
    return "computed", nil
})
```

### NATS (JetStream)
```go
client, err := nats.New(ctx, nats.Config{
    URL:        "nats://localhost:4222",
    Name:       "my-service",      // optional connection name
    User:       "u", Password: "p", // or Token / NKeyFile / CredsFile
    TLSConfig:  &tls.Config{},      // optional
    MaxRetries: 3,                  // publish retries for transient errors
    RetryWait:  time.Second,        // base backoff (exponential + jitter)
    Streams: []nats.StreamConfig{
        {Name: "EVENTS", Subjects: []string{"events.>"}},
    },
}, observability.NoOp())
if err != nil {
    log.Fatal(err)
}

// Graceful lifecycle: Drain then Shutdown (independent, both idempotent).
defer client.Shutdown(ctx)

err = client.Publish(ctx, "events.created", []byte("hello"))

sub, err := client.SubscribeWithOptions("events.created", func(msg *nats.Msg) {
    // handle; you are responsible for msg.Ack()
    _ = msg.Ack()
}, nats.SubscribeOptions{
    Durable:    "worker-1",
    QueueGroup: "workers",
    AckWait:    30 * time.Second,
    MaxDeliver: 5,
})
```

Errors after close are sentinel-based: `errors.Is(err, nats.ErrClosed)` /
`nats.ErrNotConnected`. Note: `nats.New` honors `ctx` during dialing on a
best-effort basis (the underlying `nats.Connect` is not context-aware).

### MinIO (Object Storage)

All connection settings come from the environment — nothing is hardcoded or
defaulted. Required: `MINIO_ENDPOINT`, `MINIO_ACCESS_KEY`, `MINIO_SECRET_KEY`,
`MINIO_BUCKET`. Optional: `MINIO_USE_SSL`, `MINIO_REGION`,
`MINIO_AUTO_CREATE_BUCKET`.

```go
import (
    "github.com/katana-studio/go-commons-libs/minio"
    "github.com/katana-studio/go-commons-libs/observability"
)

// ConfigFromEnv fails listing every missing required variable.
cfg, err := minio.ConfigFromEnv()
if err != nil {
    log.Fatal(err)
}

// New validates the config and verifies the bucket (or creates it when
// MINIO_AUTO_CREATE_BUCKET=true) before returning.
client, err := minio.New(ctx, cfg, observability.NoOp())
if err != nil {
    log.Fatal(err)
}
defer client.Shutdown(ctx) // idempotent

err = client.Upload(ctx, "reports/q3.pdf", file, size, "application/pdf")

rc, err := client.Download(ctx, "reports/q3.pdf") // caller must close rc
if errors.Is(err, minio.ErrNotFound) {
    // object does not exist
}
```

### Observability

Use `NoOp()` for tests:
```go
obs := observability.NoOp()
```

Use the go-observability adapter for production:
```go
import (
    "context"
    "fmt"

    "github.com/katana-studio/go-commons-libs/observability/adapters/goobservability"
    "github.com/katana-studio/go-commons-libs/postgres"
)

func connect(ctx context.Context, dsn string) (*postgres.DB, error) {
    adapter, err := goobservability.New(goobservability.Config{ServiceName: "my-service"})
    if err != nil {
        return nil, fmt.Errorf("init observability: %w", err)
    }
    defer adapter.Shutdown(ctx) // flushes pending spans and metrics; idempotent

    // Pass the embedded Observability value to the connectors.
    return postgres.New(ctx, postgres.Config{DSN: dsn}, adapter.Observability)
}
```

## Examples

Runnable examples per package (see `examples/`):

| Example | What it shows |
|---------|---------------|
| `postgres-only` | PostgreSQL connector standalone |
| `redis-cache` | Cache-aside with `GetOrSet` |
| `nats-pubsub` | JetStream publish/subscribe |
| `clickhouse-analytics` | Buffered analytics events |
| `full-observability` | All signals wired through the `goobservability` adapter |

## Architecture

- **No central constructor** — each package has its own `New(ctx, cfg, obs)`
- **Embedding over wrapping** — underlying clients are embedded for forward compatibility
- **No reflection, no unsafe, no globals, no singletons**
- **No-op telemetry for tests** — no external dependencies required

## Requirements

- Go 1.26.4+
- See `go.mod` for package-specific dependencies

## Testing

```bash
go test -race ./...
```

## Versioning

This project follows [Semantic Versioning](https://semver.org/):
- Before v1.0.0: breaking changes are permitted and documented in release notes
- After v1.0.0: public API compatibility must be preserved

Current version: see `VERSION` file.

## License

MIT
