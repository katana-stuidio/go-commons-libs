# Release Notes: go-commons-libs v0.3.0

New connector release: **MinIO** object storage joins the à la carte modules
(postgres, redis, nats, clickhouse, sqlite). No breaking changes.

### Added

- **minio**: new `minio/` connector for S3-compatible object storage, built on
  the official `minio-go/v7` SDK and following the library's standard patterns:
  - `ConfigFromEnv()` — 100% environment-driven configuration, with no
    hardcoded endpoints/credentials/buckets. Required: `MINIO_ENDPOINT`,
    `MINIO_ACCESS_KEY`, `MINIO_SECRET_KEY`, `MINIO_BUCKET`. Optional:
    `MINIO_USE_SSL`, `MINIO_REGION`, `MINIO_AUTO_CREATE_BUCKET`. Validation
    errors list **all** missing variables at once.
  - `New(ctx, cfg, obs)` — fail-fast constructor that verifies connectivity
    and ensures the bucket exists (creating it when `AutoCreateBucket` is set).
  - `Upload(ctx, key, reader, size, contentType)`, `Download(ctx, key)`
    (streaming — caller closes the returned `io.ReadCloser`) and
    `Delete(ctx, key)`.
  - `HealthCheck(ctx)` and idempotent `Shutdown(ctx)`.
  - Sentinel errors `ErrClosed` and `ErrNotFound` for `errors.Is` checks.
  - Full observability: spans and duration/error metrics on every public
    operation, with low-cardinality attributes only (object keys are never
    recorded).
- **tests**: 11 tests for the minio package — 6 unit tests plus 5 integration
  tests against real MinIO via testcontainers (2 MB binary round-trip,
  not-found mapping, delete, bucket auto-create, health check).
- **openspec**: `minio-connector` spec added (change `add-minio-connector`
  archived under `openspec/changes/archive/`).

### Quality Gates

- `go build ./...` — PASS
- `go vet ./...` — PASS
- `gofmt -l .` — clean
- `golangci-lint run ./...` — 0 issues
- `govulncheck ./...` — 0 vulnerabilities
- `go test -race ./minio/...` — PASS (unit + testcontainers integration)

# Release Notes: go-commons-libs v0.2.0

Second wave of hardening driven by a full static analysis (`analise-codigo.html`),
executed as 13 OpenSpec changes (see `openspec/changes/archive/`). Requires Go >= 1.26.4
(CI runs on 1.26.5).

### Breaking Changes

- **redis**: `GetOrSet` factory is now `func(ctx context.Context) (string, error)`.
  - **Migration:** add the `ctx` parameter to your factory; use it for cancellation
    and tracing.
- **postgres / redis**: `DB.Close()` and `Client.Close()` were removed. All
  connectors now expose an idempotent `Shutdown(ctx) error`.
  - **Migration:** replace `defer x.Close()` with `defer func() { _ = x.Shutdown(ctx) }()`.
- **observability/adapters/goobservability**: `New` now returns `*Adapter`
  (embedding `observability.Observability`) instead of the plain struct.
  - **Migration:** pass `adapter.Observability` (or the embedded value) to
    connectors and add `defer adapter.Shutdown(ctx)` to flush telemetry at exit.

### Added

- **clickhouse**: real batch persistence in `Flush` (driver batch API) with
  requeue-on-failure capped by `MaxBufferEvents` and `analytics_events_dropped`
  metric; `Config` gains `Table`, `AutoCreateTable`, `OnFlushError`, `Username`,
  `Password`, `TLSConfig` and `DialTimeout`; `ErrClosed` sentinel.
- **nats**: `WithMsgID` publish option (caller-supplied idempotency key) and
  `StreamConfig.Duplicates` (configurable dedup window).
- **redis**: `GetOrSet` misses are deduplicated per process via singleflight;
  miss metric gains `cache.shared` attribute.
- **ci**: golangci-lint gate (`.golangci.yml`), coverage job with artifact,
  `govulncheck` job, Dependabot (gomod + github-actions).
- **governance**: `AGENTS.md` (Google Go Style Guide adoption, SDD/OpenSpec
  workflow, à la carte modularity principle), MIT `LICENSE`, `examples/` docs.

### Fixed

- **clickhouse**: `Flush` no longer silently discards every event (was a stub).
- **nats**: publish retries reuse a single message ID, restoring JetStream
  deduplication when the ack is lost.
- **sqlite**: in-memory pool capped at 1 connection (concurrent use no longer
  lands on distinct databases).
- **postgres**: benchmark no longer leaks `*sql.Rows` (pool exhaustion).
- **benchmarks**: all executable via the same env vars used by CI.
- **observability adapter**: nil underlying logger no longer panics;
  `RecordError` now sets span status to `codes.Error`.
- **tests**: ghost tests that could never fail were rewritten and mutation-checked.
- **deps**: `golang.org/x/text` bumped to v0.39.0 (GO-2026-5970).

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
