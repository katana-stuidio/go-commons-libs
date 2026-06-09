# Proposal: Implement Real go-observability Adapter

## Problem

The `create-go-commons-library` change was archived with a placeholder stub in `observability/adapters/goobservability/`. The adapter's `New()` function returns `observability.NoOp()` unconditionally and does not import `github.com/katana-studio/go-observability`.

This violates the capability specification, which requires the adapter to delegate to real `go-observability` implementations.

## Goal

Replace the placeholder stub with a real adapter that:
1. Imports and uses `github.com/katana-studio/go-observability`
2. Implements all public `observability` interfaces by delegating to the underlying library
3. Maps `observability.Attribute` to the target library's attribute format
4. Provides integration tests proving delegation works
5. Declares a tagged semantic version dependency

## Scope

**In scope:**
- `observability/adapters/goobservability/adapter.go`
- `observability/adapters/goobservability/adapter_test.go`
- Root `go.mod` (add tagged dependency only)

**Out of scope:**
- `postgres/`, `redis/`, `nats/`, `clickhouse/`, `sqlite/`
- `observability/` core interfaces (they are the stable contract)
- `examples/`, `VERSION`, SEMVER policy, CI workflows
- Any documentation beyond adapter-specific package docs

## Non-Goals

- Do not change any existing public API in `observability/`
- Do not introduce breaking changes to adapter `Config` or `New` signature
- Do not add features beyond delegation (no caching, no batching, no custom logic)

## Success Criteria

- `go test ./observability/adapters/...` passes
- `go test -race ./observability/adapters/...` passes
- `go vet ./...` passes
- `go build ./...` passes
- The adapter imports `github.com/katana-studio/go-observability` at a tagged version
- Integration tests prove that calls to `observability.Logger.Info` etc. propagate to the real underlying implementation
