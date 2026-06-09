# Release Notes: go-commons-libs v0.1.0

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
