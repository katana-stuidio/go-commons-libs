# Proposal: Fix Adoption Blockers (postgres, redis, nats, observability)

## Problem

Code review of v0.1.0 found defects that block safe adoption of the library:

1. **postgres**: `DB.ExecContext`/`DB.QueryContext` shadow the embedded `*sqlx.DB` methods but
   return `(any, error)` instead of the real `database/sql` types, breaking callers that expect
   `sql.Result` / `*sql.Rows`. `New` also pings twice (`sqlx.ConnectContext` already pings).
2. **postgres**: no generic primitive for per-transaction session variables, which is the
   standard building block for patterns such as Row-Level Security (RLS) in PostgreSQL.
3. **redis**: no TLS support; `New` ignores `ctx` and never fails fast on unreachable servers.
4. **nats**: no auth/TLS options; `MaxRetries`/`RetryWait` are documented but dead config;
   JetStream message IDs are timestamp-based (collision-prone); error sentinels are missing;
   `Drain` and `Shutdown` share one `sync.Once` so `Drain → Shutdown` does not work; `Subscribe`
   cannot create durable consumers.

## Goal

Fix all critical and important review items while keeping the library **generic** — usable by
any Go project, with zero coupling to any specific application. Pre-1.0 breaking changes are
allowed and documented in `RELEASE_NOTES.md`.

## Scope

**In scope:**
- `postgres/`: fix shadowed methods (return real types, keep telemetry), remove double ping,
  add `WithSessionVars` generic session-variable primitive with real RLS integration tests.
- `redis/`: `TLSConfig` in `Config`, fail-fast `Ping` honoring `ctx` in `New`.
- `nats/`: auth/TLS/name options in `Config`, best-effort ctx-honoring dial, retry with
  backoff+jitter for transient publish errors, `nuid`-based message IDs, `ErrClosed` /
  `ErrNotConnected` sentinels, independent `Drain`/`Shutdown` once semantics,
  `SubscribeWithOptions` (durable consumers).
- `observability/`: export `NoopSpan`; remove duplicated private noop spans in redis/nats.
- Replace custom `atomicBool` with `sync/atomic.Bool`.
- Real integration tests with testcontainers (postgres, redis, nats+JetStream).
- README usage sections, RELEASE_NOTES breaking changes.

**Out of scope:**
- `clickhouse/`, `sqlite/`, `examples/` (only fixed if compilation breaks).
- Any application-specific naming (no hardcoded tenant keys, etc.).

## Non-Goals

- No RLS-specific API — only the generic `WithSessionVars` primitive; RLS appears only in
  docs/examples.
- No new connectors or observability features beyond `NoopSpan`.

## Success Criteria

- `go build ./...`, `go vet ./...`, `gofmt -l .` clean.
- `go test -race ./...` passes, including testcontainers integration tests proving:
  - session variables are transaction-scoped and do not leak to other pooled connections;
  - a real RLS policy using `current_setting` filters rows per session variable;
  - redis `New` fails fast on unreachable server and works with a real server;
  - nats publish/subscribe round-trip works against a real JetStream server and
    `Drain → Shutdown` succeeds in sequence.
- Breaking changes documented in `RELEASE_NOTES.md`.
