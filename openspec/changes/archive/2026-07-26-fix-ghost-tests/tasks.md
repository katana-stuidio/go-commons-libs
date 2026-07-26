# Tasks: fix-ghost-tests

## 1. Postgres

- [x] 1.1 Reescrever `TestHealthCheck_NoConnection`: `*DB` via `sqlx.Open` (lazy) com DSN inalcançável → `HealthCheck` DEVE retornar erro (falha se retornar nil)
- [x] 1.2 Reescrever `TestDB_Shutdown`: mesma construção lazy → `Shutdown(ctx)` DEVE retornar nil sem servidor (sem early return silencioso)

## 2. NATS

- [x] 2.1 Reescrever `TestHealthCheck_NotConnected`: `Client` zero-value → `errors.Is(err, ErrNotConnected)` (falha se retornar nil ou outro erro)

## 3. Adapter

- [x] 3.1 Substituir `TestToOTelAttributes_UnknownType` por `TestToOTelAttributes_Fallback` table-driven (zero-value → `"<nil>"`; documentar que campos não-exportados tornam zero-value o único caminho externo ao branch default)
- [x] 3.2 Adicionar cobertura do branch default em `toLoggerFields` (zero-value → field string)

## 4. Verificação

- [x] 4.1 `go test -race -count=1 ./postgres/... ./nats/... ./observability/...` verde
- [x] 4.2 Mutation check manual: introduzir temporariamente a regressão (ex.: HealthCheck retornando nil) e confirmar que os novos testes FALHAM; reverter
- [x] 4.3 `gofmt -l .` vazio, `go vet ./...` verde, `golangci-lint run` limpo
