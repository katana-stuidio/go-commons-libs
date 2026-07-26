# Release Notes: go-commons-libs v0.1.0

## fix-adoption-blockers

### Added

- **postgres**: `WithSessionVars(ctx, vars, fn)` — generic transaction-scoped
  session variables via parameterized `SELECT set_config($1, $2, true)`.
  Keys validated against GUC identifier rules; rollback on error/panic
  (panics re-thrown); values never leak to other pooled connections. Fully
  application-agnostic; the RLS multi-tenant pattern is documented as a
  usage example in the README.
- **postgres/redis/nats**: real integration tests with testcontainers
  (PostgreSQL RLS policy enforcement, Redis round-trips, NATS JetStream
  publish/subscribe, durable consumers, Drain→Shutdown sequence).
- **redis**: `Config.TLSConfig` forwarded to go-redis.
- **nats**: `Config.Name`, `User`/`Password`, `Token`, `NKeyFile`,
  `CredsFile`, `TLSConfig` assembled into `nats.Option`s; invalid seed/creds
  files fail `New`.
- **nats**: publish retry with exponential backoff + jitter for transient
  errors (`nats.ErrTimeout`, `nats.ErrNoResponders`), honoring
  `MaxRetries`/`RetryWait` and context cancellation.
- **nats**: `SubscribeWithOptions` + `SubscribeOptions` (`Durable`,
  `QueueGroup`, `AckWait`, `MaxDeliver`, `Backoff`) for durable consumers.
- **nats**: sentinel errors `ErrClosed` and `ErrNotConnected`.
- **observability**: exported `NoopSpan`; removed private duplicates in the
  redis and nats packages.

### Changed

- **nats**: JetStream message IDs now use `nuid` instead of timestamps.
- **nats**: `Drain` and `Shutdown` are independent and both idempotent —
  `Drain(ctx)` followed by `Shutdown(ctx)` now works.
- **nats**: `New` honors `ctx` during dialing on a best-effort basis
  (the underlying `nats.Connect` is not context-aware; a connection
  established after cancellation is closed immediately).
- **postgres**: `New` no longer pings twice (`sqlx.ConnectContext` already
  verifies connectivity).
- Internal: `nats` now uses `sync/atomic.Bool` (the `clickhouse` package still
  has its own internal `atomicBool`; cleanup is planned in a future change).

### Breaking Changes

- **postgres**: `DB.ExecContext` now returns `(sql.Result, error)` and
  `DB.QueryContext` returns `(*sql.Rows, error)` instead of `(any, error)`.
  - **Rationale:** the previous signatures shadowed the embedded `*sqlx.DB`
    methods while erasing their return types, forcing unsafe type assertions.
  - **Migration:** remove type assertions on the results; use the returned
    `sql.Result` / `*sql.Rows` directly.
- **redis**: `New` now pings the server honoring `ctx` and returns an error
  when the server is unreachable (fail-fast, consistent with postgres/nats).
  - **Migration:** callers that deferred connection failures to first use
    must now handle the error from `New` (or retry construction).

### Quality Gates

- `go build ./...` — PASS
- `go vet ./...` — PASS
- `gofmt -l .` — clean
- `go test -race ./...` — PASS (including testcontainers integration tests
  for postgres RLS, redis and nats JetStream)

## implement-go-observability-adapter

### Added

- Real `go-observability` adapter implementation in `observability/adapters/goobservability/`
- `adapterLogger` delegating `Debug`, `Info`, `Warn`, `Error` to the underlying Zap logger
- `adapterTracer` + `adapterSpan` delegating `Start`, `End`, `SetAttributes`, `RecordError` to OpenTelemetry SDK
- `adapterMeter` delegating `RecordDuration` and `IncrementCounter` to OpenTelemetry instruments
- Attribute mapping preserving `string`, `int`, `float64`, `bool` types across both logger and OTel paths
- Integration tests validating logger delegation via real logger output
- Integration tests validating tracer delegation via `tracetest.InMemoryExporter`
- Integration tests validating meter delegation via OTel `MeterProvider`
- Dependency pinned to `github.com/katana-studio/go-observability v0.1.0`

### Breaking Changes

- `goobservability.New(cfg Config)` now returns `(observability.Observability, error)` instead of `observability.Observability`.
  - **Rationale:** The underlying `go-observability` library returns `(*Observability, error)` during initialization. Ignoring this error would hide configuration failures (e.g. invalid log level).
  - **Migration:** Update callers from `obs := goobservability.New(cfg)` to `obs, err := goobservability.New(cfg)`.

### Known Limitations

- **Metric instrument creation failures are silently dropped.**
  - If `meter.Int64Counter(...)` or `meter.Float64Histogram(...)` fails, the adapter returns without error because the `observability.Meter` interface does not expose errors.
- **Instrument cache may grow with unbounded metric names.**
  - The adapter caches OTel instruments in a `sync.Map` that is never purged. Use static, bounded metric names.
- **Shutdown lifecycle is not yet exposed.**
  - The adapter does not provide `Close()` or `Shutdown()`. Callers who need graceful flush of telemetry should manage the underlying `go-observability` instance separately.

### Quality Gates

- `go build ./...` — PASS
- `go vet ./...` — PASS
- `go test ./observability/adapters/...` — PASS
- `go test -race ./observability/adapters/...` — PASS
- Adapter coverage: 91.5%
