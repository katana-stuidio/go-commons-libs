# Architecture Review: create-go-commons-library
**Reviewer:** Principal Go Architect  
**Date:** 2026-06-08  
**Status:** Changes Required Before Implementation

---

## Executive Summary

The proposal correctly identifies duplication of infrastructure code as a problem. However, the current design introduces a **centralized configuration god-object** (`New(WithPostgres, WithRedis...)`) that contradicts the stated goal of independent, reusable packages. The design also couples all packages to `go-observability` as a hard dependency, over-engineers the Redis layer with an implicit circuit breaker, and places the Outbox Pattern — the most operationally complex component — in the initial release.

**Recommendation:** Restructure into **truly independent Go modules/sub-packages** with no central constructor, make observability **pluggable via interfaces**, drop the circuit breaker and Outbox from v0.1.0, and simplify the API surface to minimize breaking changes before v1.0.

---

## 1. Modular Architecture — CRITICAL

### Finding: Centralized Constructor Creates a Monolith

The current design proposes a central `New()` constructor with functional options:

```go
New(WithPostgres(cfg), WithRedis(cfg), WithNATS(cfg))
```

This pattern forces the following problems:

- **A single `pkg/config` package must understand every connector.** Adding a new database in the future requires modifying `pkg/config`, violating the Open/Closed principle.
- **Import leakage at the module level.** Even if individual packages are clean, a user importing the root module for `WithPostgres` may transitively resolve all `go.mod` dependencies (NATS, Redis, ClickHouse) during `go mod tidy`.
- **No clear adoption path for Project D** (ClickHouse-only). The user must still understand the existence of `WithPostgres`, `WithRedis`, etc., even if unused.

### Recommendation: Eliminate the Central Constructor

Each package must be independently instantiable:

```go
// Project A: PostgreSQL only
import "github.com/katana-studio/go-commons-libs/postgres"
db, err := postgres.New(ctx, postgres.Config{DSN: "..."})

// Project D: ClickHouse only
import "github.com/katana-studio/go-commons-libs/clickhouse"
store, err := clickhouse.New(ctx, clickhouse.Config{Addr: "..."})
```

There is **no root `New()` function** and **no `pkg/config` god package**. Each connector owns its own configuration struct and constructor.

---

## 2. Dependency Isolation — CRITICAL

### Finding: Root Module Will Carry All Dependencies

Go modules do not have "optional dependencies" in the npm sense. If `go-commons-libs/go.mod` declares `nats-io/nats.go`, every consumer of the module will resolve it during `go mod tidy`, even if they never import `pkg/mq`. While Go's linker eliminates unused code, the **dependency resolution burden** (transitive modules, version conflicts, security scanning) affects all consumers.

### Recommendation: Multi-Module Repository (or Clear Sub-Package Boundaries)

**Option A (Recommended for v0.1.0):** Use a single module but ensure the root package contains **no code that imports optional dependencies**. Place each connector in its own sub-directory with its own `go.mod` if needed, or at minimum ensure `go.mod` at root only has common dependencies (stdlib + observability interface).

**Option B (Future):** Convert to a multi-module repository:
```
go-commons-libs/
├── go.mod                  # core interfaces only (no drivers)
├── postgres/go.mod         # depends on core + jackc/pgx/v5 + sqlx
├── redis/go.mod            # depends on core + redis/go-redis
├── nats/go.mod             # depends on core + nats-io/nats.go
├── clickhouse/go.mod       # depends on core + clickhouse-go
```

For v0.1.0, **Option A is sufficient** if we strictly avoid root-package imports of drivers. However, the project should state explicitly: *"This repo may become multi-module in v0.2.0 if dependency isolation becomes insufficient."*

---

## 3. Observability Integration — CRITICAL

### Finding: Hard Dependency on `go-observability` Prevents External Adoption

The design states: *"Todos os pacotes dependem de go-observability... sem fallback para log padrão do Go."* This creates two problems:

1. **Vendor lock-in to internal library.** External teams (or future Katana teams) cannot adopt `go-commons-libs` without also adopting `go-observability`, which may have its own transitive dependencies (Zap, OpenTelemetry SDK, Prometheus client).
2. **Testing friction.** Unit tests must initialize `go-observability` or provide complex mocks.

### Recommendation: Pluggable Observability via Minimal Interfaces

Define **tiny internal interfaces** that match the subset of `go-observability` actually used:

```go
package commons // or internal/obs

type Logger interface {
    Debug(ctx context.Context, msg string, attrs ...Attribute)
    Info(ctx context.Context, msg string, attrs ...Attribute)
    Error(ctx context.Context, msg string, attrs ...Attribute)
}

type Tracer interface {
    Start(ctx context.Context, name string) (context.Context, Span)
}

type Span interface {
    End()
    RecordError(err error)
    SetStatus(code codes.Code, description string)
}

type Meter interface {
    RecordDuration(ctx context.Context, name string, duration time.Duration, attrs ...Attribute)
    IncrCounter(ctx context.Context, name string, attrs ...Attribute)
}
```

Each connector accepts these interfaces in its constructor:

```go
func New(cfg Config, obs Observability) (*Client, error)

type Observability struct {
    Logger Logger
    Tracer Tracer
    Meter  Meter
}
```

Provide an **adapter package** `observability/adapters/goobservability` that implements these interfaces using `go-observability`. Internal Katana services use the adapter. External users can provide their own implementation or a no-op.

**Impact:** The `go-observability` dependency moves from `pkg/db`, `pkg/cache`, etc., to the adapter package. The core packages depend only on stdlib + internal interfaces.

---

## 4. Database Layer — HIGH

### Finding: SQLX is Appropriate, but pgx/v5 is the Better Default

SQLX (`jmoiron/sqlx`) remains a reasonable choice for `StructScan` and named queries. However, the design leaves the driver decision as an "open question." `lib/pq` is in maintenance mode. `jackc/pgx/v5` is the actively developed standard, supports `database/sql` via `pgx/stdlib`, and integrates with SQLX seamlessly.

### Recommendation: Standardize on pgx/v5 + sqlx

```go
import _ "github.com/jackc/pgx/v5/stdlib"
import "github.com/jmoiron/sqlx"

db, err := sqlx.Connect("pgx", dsn)
```

**Rationale:**
- Active development, better performance, prepared statement caching.
- Supports `pgx` native mode if we later need advanced features (COPY, LISTEN/NOTIFY).
- `lib/pq` should be explicitly ruled out.

### Additional Recommendation: Expose `sqlx.DB` Interface, Not a Full Wrapper

The current plan wraps every SQLX method (`ExecContext`, `QueryContext`, etc.). This creates a large API surface that must be maintained and will drift as SQLX evolves.

**Better approach:** Embed `*sqlx.DB` and only override methods that need instrumentation:

```go
type DB struct {
    *sqlx.DB
    obs  Observability
}

func (db *DB) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
    ctx, span := db.obs.Tracer.Start(ctx, "db.exec")
    defer span.End()
    // ... timing, logging ...
    return db.DB.ExecContext(ctx, query, args...)
}
```

This gives users access to all SQLX methods (including future ones) while instrumenting the most common paths. Document that advanced users can fall back to `db.DB` for uninstrumented access.

---

## 5. Redis Layer — MEDIUM

### Finding: Implicit Circuit Breaker is Hidden Complexity

The proposal mentions *"circuit breaker implícito"* in the cache-connector capability, but there is no design detail, no spec requirement, and no task for it. A circuit breaker is a distributed systems primitive with significant operational implications (threshold tuning, half-open state, failure counting windows).

### Recommendation: Remove Circuit Breaker from v0.1.0

An implicit, non-configurable circuit breaker is dangerous. A misconfigured breaker could cause cascading failures during Redis maintenance.

**v0.1.0 scope:** Simple wrapper with retry at the Redis client level (go-redis already provides `MaxRetries`). Document that circuit breaker patterns should be implemented at the application or service-mesh level, not inside the library.

**Post-v0.1.0:** If needed, introduce an **explicit, opt-in** circuit breaker with clear configuration:
```go
redis.New(cfg, redis.WithCircuitBreaker(cb.Config{...}))
```

---

## 6. NATS Layer — MEDIUM

### Finding: JetStream Abstraction is Reasonable but Needs Clarification

The spec requires:
- `Publish(ctx, subject, payload)` with ack
- `Subscribe(subject, handler)` with auto-ack
- Retry with exponential backoff

### Recommendations:

1. **Clarify ack behavior.** Auto-ack after handler success is dangerous if the handler panics after side effects. Recommend **manual ack** inside the handler, or provide two APIs:
   - `SubscribeAutoAck(subject, handler)` — simple, risky
   - `Subscribe(subject, HandlerWithAck)` — handler receives `*nats.Msg` and calls `msg.Ack()` explicitly

2. **Simplify retry.** Retry on publish should use NATS's built-in retry (JetStream publish already has `RetryAttempts` and `RetryWait`). A custom wrapper adds complexity without clear benefit. If custom retry is needed, make it opt-in:
   ```go
   nats.New(cfg, nats.WithPublishRetry(policy.Retry{...}))
   ```

3. **Expose raw connection.** Power users will need access to `*nats.Conn` or `jetstream.JetStream`. Provide a getter `Client().Raw()` or similar to prevent the wrapper from becoming a straitjacket.

---

## 7. ClickHouse Layer — LOW

### Finding: Design is Sound

The current design correctly:
- Uses native `clickhouse-go` driver instead of SQLX.
- Defines `AnalyticsStore` interface for decoupling.
- Implements bulk insert buffering.
- Treats analytics as a separate concern.

### Minor Recommendations:

1. **Buffer flush on shutdown must be non-blocking or context-aware.** The spec says *"todos os eventos pendentes no buffer SHALL ser persistidos antes do retorno."* If ClickHouse is down during shutdown, this blocks indefinitely. Change to:
   ```go
   func (s *Store) Shutdown(ctx context.Context) error
   ```
   Flush with `ctx` deadline; return error if flush fails. Do not guarantee 100% persistence at the cost of hanging shutdown.

2. **Make `BatchSize` and `FlushInterval` explicit in Config.** Avoid magic defaults. Document trade-offs (latency vs. throughput).

---

## 8. Outbox Pattern — CRITICAL

### Finding: Outbox is Too Complex for v0.1.0

The Outbox Pattern requires:
- Database schema management (who creates the `outbox` table?)
- Polling worker with configurable interval
- At-least-once delivery semantics
- Idempotency on the consumer side (which this library does NOT control)
- Retry with backoff for failed messages
- Dead-letter handling for permanently failed messages
- Locking mechanism to prevent multiple workers processing the same row
- Observability of the worker itself (is the outbox lagging?)

The spec requires *"garantir ordenação por created_at e idempotência"* but provides no mechanism for idempotency (unique message IDs? deduplication on NATS? consumer-side idempotency?).

### Recommendation: REMOVE Outbox from v0.1.0

The Outbox Pattern is an **application-level architectural pattern**, not an infrastructure primitive. It requires coordination between:
- The application transaction (business logic)
- The outbox table schema (DBA / migration)
- The NATS consumer (idempotency logic)
- Operational monitoring (lag alerts, DLQ)

**Revised scope:**
- **v0.1.0:** Do not implement Outbox. Provide excellent PostgreSQL and NATS packages independently.
- **v0.2.0 (or separate module):** Design `outbox` as a separate Go module that depends on both `postgres` and `nats` modules. It should provide:
  - A migration helper for the outbox table schema
  - A `Publisher` interface that wraps the polling worker
  - Explicit configuration for polling interval, batch size, retry policy, and DLQ
  - Clear documentation that idempotency must be implemented by consumers

---

## 9. API Stability — HIGH

### Finding: Large API Surface Will Require Breaking Changes

The current plan exports wrappers for every method of every driver. This maximizes the surface area for breaking changes.

### Recommendations to Minimize Breaking Changes Before v1.0:

1. **Prefer embedding over wrapping.** As noted in the Database section, embed the underlying client and only override methods that need instrumentation. This forwards compatibility automatically.

2. **Use opaque structs.** Return concrete structs, not interfaces, from constructors:
   ```go
   func New(cfg Config, obs Observability) (*Client, error)
   ```
   Users depend on the struct's methods, which can grow. Interfaces freeze the API.

3. **Keep Config structs flat and additive.** Never remove fields. Use `Deprecated` comments for fields replaced by better options.

4. **Mark the module as unstable.** Use `v0.x` tags and document that APIs may change until v1.0. This is already planned, but reinforce it in README.

5. **Avoid functional options at the root level.** Functional options are excellent for optional behavior, but they make the API harder to discover via autocomplete. A flat `Config` struct per package is clearer:
   ```go
   postgres.New(ctx, postgres.Config{DSN: "...", MaxOpenConns: 10})
   ```
   vs.
   ```go
   postgres.New(ctx, postgres.WithDSN("..."), postgres.WithMaxOpenConns(10))
   ```
   The struct is self-documenting and IDE-friendly.

---

## 10. Scope Reduction — HIGH

### Recommended v0.1.0 Scope (Minimal Stable Release)

| Package | Status | Notes |
|---------|--------|-------|
| `postgres` | ✅ Include | pgx/v5 + sqlx, instrumented, health check |
| `sqlite` | ✅ Include | In-memory helper for tests, under `postgres` or separate `sqlite` package |
| `redis` | ✅ Include | go-redis wrapper, GetOrSet, Incr, telemetry. **NO circuit breaker.** |
| `nats` | ✅ Include | JetStream publish/subscribe, telemetry. **NO custom retry** (use NATS built-in). |
| `clickhouse` | ✅ Include | Native driver, AnalyticsStore interface, bulk buffer. |
| `outbox` | ❌ **Postpone** | Too complex, requires operational coordination. |
| `config` (root) | ❌ **Remove** | Each package owns its Config. No root god-object. |
| `observability adapter` | ✅ Include | `observability/adapters/goobservability` implements core interfaces. |

### Removed from v0.1.0:
- Central `New()` constructor
- `pkg/config` god package
- Circuit breaker in Redis
- Custom publish retry in NATS (defer to NATS client)
- Outbox Pattern
- Implicit / magic defaults (all config explicit)

---

## Revised Package Structure

```
github.com/katana-studio/go-commons-libs
├── README.md
├── go.mod                    # core interfaces + stdlib only
├── internal/
│   └── obs/                  # Logger, Tracer, Meter interfaces
├── observability/
│   └── adapters/
│       └── goobservability/  # adapter for github.com/katana-studio/go-observability
├── postgres/
│   ├── config.go
│   ├── db.go                 # wraps *sqlx.DB, embeds for fwd compat
│   ├── health.go
│   └── go.mod                # (future: multi-module)
├── sqlite/
│   └── sqlite.go             # test helper
├── redis/
│   ├── config.go
│   ├── client.go
│   └── health.go
├── nats/
│   ├── config.go
│   ├── client.go
│   └── health.go
└── clickhouse/
    ├── config.go
    ├── store.go
    └── interface.go          # AnalyticsStore
```

**Key rule:** No package imports another sibling package. `clickhouse` does not know `postgres` exists. `nats` does not know `redis` exists. The only shared dependency is `internal/obs`.

---

## Final Recommendation

**DO NOT proceed with `/skill:openspec-apply-change` on the current proposal.**

The current design has the right technologies but the wrong architecture for the stated goal of "independent, reusable packages."

**Required actions before implementation:**

1. **Rewrite `proposal.md`** to eliminate the central constructor and `pkg/config` monolith. State clearly that each package is independently importable.
2. **Rewrite `design.md`** to adopt pluggable observability interfaces and the revised package structure.
3. **Update `specs/config-loader/spec.md`** to remove the "central config" requirements; replace with per-package config specs if needed, or remove the capability entirely.
4. **Remove `specs/outbox-pattern/spec.md`** or mark it as `## POSTPONED Requirements`.
5. **Update `tasks.md`** to reflect the reduced scope (no outbox, no circuit breaker, no root config, observability adapters first).

Once the artifacts are revised, the implementation can proceed with confidence that v0.1.0 will be a stable, adoptable foundation.
