# Design: Fix Adoption Blockers

## Decisions

### D1. postgres: keep method names, return real types
`DB.ExecContext` and `DB.QueryContext` keep their names (telemetry stays transparent) but now
return `(sql.Result, error)` and `(*sql.Rows, error)` — the exact types of the embedded
`*sqlx.DB` methods. This removes the dangerous shadowing where callers received `any` and had
to type-assert. It is a **breaking change** for any caller that consumed `any`, documented in
RELEASE_NOTES.

Alternative considered: rename to `ExecWithTelemetry`/`QueryWithTelemetry`. Rejected: it would
push every caller to remember a non-standard name to get telemetry; same-name with correct
types keeps the "embedding over wrapping" architecture intact.

### D2. postgres: `WithSessionVars` via `set_config`, not `SET LOCAL`
```go
func (db *DB) WithSessionVars(ctx context.Context, vars map[string]string, fn func(tx *sqlx.Tx) error) error
```
- Opens a transaction (`BeginTxx`), applies each variable with
  `SELECT set_config($1, $2, true)` — fully parameterized, transaction-local (`is_local=true`).
  `SET LOCAL key = $1` is **not** parameterizable for values in PostgreSQL, so `set_config` is
  the safe primitive.
- Keys are validated against `^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)*$`
  (qualified GUC names allowed, e.g. `prefix.name`); invalid keys abort before opening a tx.
- On `fn` error → rollback; on panic inside `fn` → rollback and re-panic; on success → commit.
- Generic by design: the library never prescribes key names; the RLS pattern is shown only in
  README/examples.

### D3. redis: TLS + fail-fast New
`Config.TLSConfig *tls.Config` is forwarded to `gr.Options.TLSConfig`. `New` now performs
`Ping(ctx)` and returns an error on failure (consistent with postgres/nats constructors).
Breaking change documented.

### D4. nats: dial options from Config
`Config` gains `Name`, `User`, `Password`, `Token`, `NKeyFile`, `CredsFile`, `TLSConfig`.
`New` assembles `[]nats.Option`; seed/creds file errors surface at construction.

`nats.Connect` is not context-aware. `New` dials in a goroutine and selects on `ctx.Done()`;
if the dial later succeeds after cancellation, the connection is closed immediately. This is
best-effort and documented.

### D5. nats: retry with backoff + jitter for transient publish errors
`MaxRetries`/`RetryWait` become real: `Publish`/`PublishMsg` retry only transient errors
(`nats.ErrTimeout`, `nats.ErrNoResponders`) with exponential backoff (`RetryWait << attempt`)
plus full jitter (`[0, wait)`), honoring `ctx` cancellation between attempts.

### D6. nats: message IDs via nuid
`nuid.New().Next()` replaces `time.Now().UnixNano()` IDs. `nuid` is already a transitive
dependency of `nats.go` and becomes a direct one.

### D7. nats: sentinels and lifecycle
- `var ErrClosed = errors.New("nats: client is closed")` and
  `var ErrNotConnected = errors.New("nats: not connected")` replace ad-hoc `fmt.Errorf`.
- `Drain` and `Shutdown` get separate `sync.Once` fields, so `Drain(ctx)` followed by
  `Shutdown(ctx)` works; both remain individually idempotent.

### D8. nats: durable consumers via `SubscribeWithOptions`
New method (keeps `Subscribe` signature stable):
```go
type SubscribeOptions struct {
    Durable    string
    QueueGroup string
    AckWait    time.Duration
    MaxDeliver int
    Backoff    []time.Duration
}
func (c *Client) SubscribeWithOptions(subject string, handler func(*nats.Msg), opts SubscribeOptions) (*nats.Subscription, error)
```
`Subscribe` delegates to `SubscribeWithOptions` with zero options. `nats.ManualAck()` is
always applied; `Backoff` and `MaxDeliver` are mutually exclusive per nats.go semantics
(Backoff wins when both set — validated with an error).

### D9. observability: exported `NoopSpan`
`observability.NoopSpan` (value type) is exported; the private `noopSpan` duplicates in
`redis` and `nats` are deleted. Custom `atomicBool` in nats is replaced by `sync/atomic.Bool`.

## Testing strategy

- Unit tests for key validation, option assembly, sentinel errors, retry classification.
- Integration tests with testcontainers (images `postgres:16-alpine`, `redis:7-alpine`,
  `nats:2.10-alpine -js`), skipping gracefully when Docker is unavailable.
- The core test: RLS policy `tenant = current_setting('app.current_tenant', true)` with
  `FORCE ROW LEVEL SECURITY`, exercised through `WithSessionVars` on a pooled `DB`, plus a
  leak check that the variable is empty on subsequent checkouts.
