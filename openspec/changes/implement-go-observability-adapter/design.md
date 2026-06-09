## Context

The archived `create-go-commons-library` change left `observability/adapters/goobservability/` as an unfulfilled promise. The repository `github.com/katana-studio/go-observability` is now public and versioned, making real integration possible.

## Goals / Non-Goals

**Goals:**
- Implement a real, zero-allocation-when-possible adapter that maps `observability/` interfaces to `go-observability` concrete types.
- Preserve the architectural guarantee that only the adapter package imports `go-observability`.
- Add integration tests that validate end-to-end delegation (not just "does not panic").
- Declare a pinned, tagged dependency on `github.com/katana-studio/go-observability`.

**Non-Goals:**
- Do not change `observability/` interfaces.
- Do not modify any connector packages.
- Do not implement caching, batching, or custom retry inside the adapter.
- Do not support runtime adapter swapping or plugin architecture.

## Decisions

1. **Direct Delegation, No Middle Layer**
   - *Rationale*: The adapter's only job is impedance matching between two type systems. Any logic added here creates a third abstraction layer, increasing maintenance.
   - *Decision*: Each adapter method delegates directly to the corresponding `go-observability` method after attribute mapping.

2. **Attribute Mapping via Conversion Function**
   - *Rationale*: `observability.Attribute` is an opaque struct with `Key() string` and `Value() any`. `go-observability` likely uses its own attribute representation.
   - *Decision*: A single private function `toGoObsAttrs(attrs ...observability.Attribute)` performs the conversion. If the underlying library supports `any` values, the conversion is a shallow slice transform with zero allocations per attribute.

3. **Error Propagation from Underlying Logger**
   - *Rationale*: `observability.Logger.Error` accepts an `error` parameter. The underlying library may or may not accept errors directly.
   - *Decision*: Append the error as an attribute (e.g., `error.message`) before delegating, ensuring no information loss regardless of the target API shape.

4. **Span Lifetime Managed by Caller**
   - *Rationale*: `observability.Tracer.Start` returns `(context.Context, Span)`. The underlying tracer likely does the same.
   - *Decision*: The adapter span wraps the underlying span. `End()` delegates directly. `SetAttributes` maps and delegates. `RecordError` delegates directly if supported, or appends as attribute.

5. **Meter Delegation Without Aggregation**
   - *Rationale*: `observability.Meter` defines `RecordDuration` and `IncrementCounter`. The underlying meter may use different method names or units.
   - *Decision*: Map `RecordDuration` to the underlying duration recording API (converting `time.Duration` to the unit expected by the library). Map `IncrementCounter` to the underlying counter increment API.

6. **Version Pinning in go.mod**
   - *Rationale*: Reproducible builds require a tagged version, not a pseudo-version or local replace.
   - *Decision*: Add `require github.com/katana-studio/go-observability v0.1.0` to root `go.mod`. If future `go-observability` releases introduce breaking changes, the adapter is updated independently.

## Risks / Trade-offs

- **[Risk]** `go-observability` v0.1.0 API may not perfectly align with `observability/` interfaces.
  → **Mitigation**: The adapter absorbs differences. If gaps are large (missing methods, incompatible signatures), the adapter documents the limitation in package comments. Pre-v1.0 breaking changes are allowed per SEMVER policy.

- **[Risk]** Adding `go-observability` to root `go.mod` forces all consumers to download it transitively, even if they never import the adapter.
  → **Mitigation**: This is a known single-module limitation. The design.md of the parent change explicitly defers multi-module split to v0.2.0. Acceptable for v0.1.0.

- **[Risk]** `go-observability` may bring heavy transitive dependencies (Zap, OpenTelemetry SDK, etc.).
  → **Mitigation**: Expected and acceptable. Consumers who care about minimal dependency trees should use `observability.NoOp()` or implement custom adapters. The adapter is opt-in.

## Migration Plan

- No migration needed. The stub is a drop-in replacement: existing callers of `goobservability.New(Config{...})` will receive a real implementation instead of no-op.

## Open Questions

- Should the adapter expose a `Close() error` or `Shutdown(ctx)` if `go-observability` requires lifecycle management? (Defer until API is inspected.)
