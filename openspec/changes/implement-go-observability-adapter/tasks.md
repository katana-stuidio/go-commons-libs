## 1. Discovery and Preparation

- [x] 1.1 Inspect `github.com/katana-studio/go-observability` public API (Logger, Tracer, Meter, Span, Attribute types and constructors)
- [x] 1.2 Determine exact version tag to depend on (v0.1.0 or latest)
- [x] 1.3 Add `require github.com/katana-studio/go-observability vX.Y.Z` to root `go.mod` and run `go mod tidy`

## 2. Adapter Implementation

- [x] 2.1 Implement `adapterLogger` struct wrapping `go-observability` logger; satisfy `observability.Logger`
- [x] 2.2 Implement `adapterTracer` and `adapterSpan` structs wrapping `go-observability` tracer/span; satisfy `observability.Tracer` and `observability.Span`
- [x] 2.3 Implement `adapterMeter` struct wrapping `go-observability` meter; satisfy `observability.Meter`
- [x] 2.4 Implement `toGoObsAttrs(attrs ...observability.Attribute)` conversion function preserving types (string, int, float64, bool)
- [x] 2.5 Update `goobservability.New(cfg Config)` to construct real `observability.Observability` using underlying library instead of returning `NoOp()`
- [x] 2.6 Add package-level documentation explaining the adapter contract and any known limitations

## 3. Integration Tests

- [x] 3.1 Write test proving `adapterLogger.Info` delegates to real logger (capture output or state)
- [x] 3.2 Write test proving `adapterLogger.Error` includes the error in the delegation
- [x] 3.3 Write test proving `adapterTracer.Start` creates a real span and `span.End()` closes it
- [x] 3.4 Write test proving `adapterSpan.SetAttributes` propagates attributes
- [x] 3.5 Write test proving `adapterMeter.RecordDuration` records a real duration measurement
- [x] 3.6 Write test proving `adapterMeter.IncrementCounter` increments a real counter
- [x] 3.7 Write test proving `toGoObsAttrs` preserves all supported types correctly

## 4. Quality Verification

- [x] 4.1 Run `go build ./...` and verify no compilation errors
- [x] 4.2 Run `go vet ./...` and verify no issues
- [x] 4.3 Run `go test ./observability/adapters/...` and verify all tests pass
- [x] 4.4 Run `go test -race ./observability/adapters/...` and verify no races
- [x] 4.5 Verify no other packages import `github.com/katana-studio/go-observability` (only adapter)
- [x] 4.6 Verify no reflection, unsafe, or global state in adapter code
