# go-commons-libs

Independent, reusable infrastructure packages for Go 1.26.3.

## Packages

| Package | Description | Import |
|---------|-------------|--------|
| `postgres` | PostgreSQL connector (pgx/v5 + sqlx) | `github.com/katana-studio/go-commons-libs/postgres` |
| `redis` | Redis connector (go-redis/v9) | `github.com/katana-studio/go-commons-libs/redis` |
| `nats` | NATS JetStream connector | `github.com/katana-studio/go-commons-libs/nats` |
| `clickhouse` | ClickHouse bulk insert connector | `github.com/katana-studio/go-commons-libs/clickhouse` |
| `observability` | Pluggable telemetry interfaces | `github.com/katana-studio/go-commons-libs/observability` |
| `sqlite` | Test-only SQLite helper | `github.com/katana-studio/go-commons-libs/sqlite` |

> **Golden Rule:** Import only what you use. Each package is independent.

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
```

### Redis
```go
client, err := redis.New(ctx, redis.Config{
    Addr: "localhost:6379",
}, observability.NoOp())
if err != nil {
    log.Fatal(err)
}
defer client.Close()
```

### Observability

Use `NoOp()` for tests:
```go
obs := observability.NoOp()
```

Use the go-observability adapter for production:
```go
import "github.com/katana-studio/go-commons-libs/observability/adapters/goobservability"

obs := goobservability.New(goobservability.Config{ServiceName: "my-service"})
```

## Architecture

- **No central constructor** — each package has its own `New(ctx, cfg, obs)`
- **Embedding over wrapping** — underlying clients are embedded for forward compatibility
- **No reflection, no unsafe, no globals, no singletons**
- **No-op telemetry for tests** — no external dependencies required

## Requirements

- Go 1.26.3+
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
