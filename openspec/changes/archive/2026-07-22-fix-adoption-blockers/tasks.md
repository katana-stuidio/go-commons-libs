# Tasks: Fix Adoption Blockers

## 1. postgres: shadowing fix + double ping

- [x] 1.1 Change `DB.ExecContext` to return `(sql.Result, error)` with telemetry preserved
- [x] 1.2 Change `DB.QueryContext` to return `(*sql.Rows, error)` with telemetry preserved
- [x] 1.3 Remove redundant `PingContext` in `New` (sqlx.ConnectContext already pings)
- [x] 1.4 Unit-test that returned types match database/sql types (compile-time + runtime)

## 2. postgres: `WithSessionVars` primitive

- [x] 2.1 Write failing tests for key validation (injection attempts rejected)
- [x] 2.2 Implement `WithSessionVars` with `set_config($1,$2,true)`, rollback on error/panic, commit on success
- [x] 2.3 Integration test (testcontainers): vars visible inside fn, invisible afterwards (no pool leak)
- [x] 2.4 Integration test (testcontainers): real RLS policy with `current_setting` + `FORCE ROW LEVEL SECURITY` filters rows per var
- [x] 2.5 Integration test: panic inside fn rolls back and re-panics

## 3. redis: TLS + fail-fast New

- [x] 3.1 Add `TLSConfig *tls.Config` to `Config`, forward to `gr.Options`
- [x] 3.2 `New` pings honoring `ctx` and returns error on failure
- [x] 3.3 Update existing unit tests for the new fail-fast behavior
- [x] 3.4 Integration test (testcontainers): connect + `GetOrSet`/`Incr` against real server; bad addr fails fast

## 4. nats: auth/TLS options + ctx dial

- [x] 4.1 Add `Name`, `User`, `Password`, `Token`, `NKeyFile`, `CredsFile`, `TLSConfig` to `Config`
- [x] 4.2 Assemble `[]nats.Option` in `New`; file-based option errors fail construction
- [x] 4.3 Best-effort ctx-honoring dial (goroutine + select, close late connections); document limitation

## 5. nats: publish retry, message IDs, sentinels

- [x] 5.1 Implement retry with exponential backoff + jitter on transient errors (`ErrTimeout`, `ErrNoResponders`) using `MaxRetries`/`RetryWait`; honor ctx between attempts
- [x] 5.2 Unit-test backoff computation bounds and transient classification
- [x] 5.3 Replace timestamp-based MsgId with `nuid.New().Next()`
- [x] 5.4 Add `ErrClosed`/`ErrNotConnected` sentinels; use everywhere

## 6. nats: lifecycle + durable consumers

- [x] 6.1 Separate `sync.Once` for `Drain` and `Shutdown`; Drain→Shutdown sequence works
- [x] 6.2 Add `SubscribeOptions` + `SubscribeWithOptions`; `Subscribe` delegates; Backoff vs MaxDeliver validation
- [x] 6.3 Replace `atomicBool` with `sync/atomic.Bool`
- [x] 6.4 Integration test (testcontainers, JetStream): stream ensure, publish/subscribe round-trip, durable consumer, retry, Drain→Shutdown

## 7. observability: NoopSpan

- [x] 7.1 Export `observability.NoopSpan`; delete private duplicates in redis/nats

## 8. Quality gates + docs

- [x] 8.1 `go build ./...`, `go vet ./...`, `gofmt -l .`, `go test -race ./...` all clean
- [x] 8.2 Update README with usage for changed packages + generic RLS example
- [x] 8.3 Update RELEASE_NOTES.md with breaking changes
- [x] 8.4 `openspec validate fix-adoption-blockers --strict` passes
