# Tasks: standardize-lifecycle

## 1. Postgres

- [x] 1.1 Substituir `Close()` por `Shutdown(ctx) error` idempotente (`sync.Once`) em `postgres.DB`; godoc documentando o contrato e o comportamento com ctx cancelado
- [x] 1.2 Atualizar testes de `postgres/` e `examples/postgres-only/main.go` para `Shutdown(ctx)`

## 2. Redis

- [x] 2.1 Substituir o `Close()` explícito por `Shutdown(ctx) error` idempotente em `redis.Client` (remover o método `Close` redundante com o embedding); godoc do contrato
- [x] 2.2 Atualizar testes de `redis/` (inclui `b.Cleanup` do bench) e `examples/redis-cache/main.go`

## 3. ClickHouse — Limpeza de Dívida

- [x] 3.1 Substituir `atomicBool` customizado por `sync/atomic.Bool` e remover o tipo local
- [x] 3.2 Substituir `noopSpan` privado por `observability.NoopSpan` e remover o tipo local
- [x] 3.3 Renomear campo `close sync.Once` para `shutdownOnce`
- [x] 3.4 `HealthCheck` com guarda de conn nil (erro descritivo, sem panic) + teste de zero-value

## 4. Testes e Verificação

- [x] 4.1 Testes de idempotência de `Shutdown` para postgres e redis (dupla chamada sem erro)
- [x] 4.2 `go test -race -count=1 ./postgres/... ./redis/... ./clickhouse/...` verde com Docker
- [x] 4.3 `gofmt -l .` vazio, `go vet ./...` verde, `go build ./...` verde (inclui todos os examples)
- [x] 4.4 Atualizar `AGENTS.md` seção 3: lifecycle `Close()` legado → regra `Shutdown(ctx) error` idempotente em todos os conectores
