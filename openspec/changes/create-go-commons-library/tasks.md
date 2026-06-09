## 1. Setup e Fundação do Módulo

- [x] 1.1 Inicializar módulo Go `github.com/katana-studio/go-commons-libs` com Go 1.26.3
- [x] 1.2 Criar estrutura de pastas independentes: `postgres/`, `sqlite/`, `redis/`, `nats/`, `clickhouse/`, `observability/`, `observability/adapters/goobservability/`
- [x] 1.3 Configurar GitHub Actions/CI com `gofmt`, `go vet`, `go test -race`, `goleak` e `go build` para cada pacote

## 2. Observabilidade Plugável (observability/)

- [x] 2.1 Definir interfaces públicas em `observability/`: `Logger`, `Tracer`, `Meter`, `Span`
- [x] 2.2 Definir `Attribute` como tipo opaco com construtores `String()`, `Int()`, `Float64()`, `Bool()`
- [x] 2.3 Definir struct aggregadora `observability.Observability`
- [x] 2.4 Implementar construtor `observability.New(logger, tracer, meter)` e documentar como mecanismo recomendado
- [x] 2.5 Implementar `observability.NoOp()` para testes sem dependências externas
- [x] 2.6 Escrever testes unitários para garantir que `NoOp` não causa panics
- [x] 2.7 Garantir que `observability/` não depende de `go-observability` ou de outras libs externas

## 3. Adaptador go-observability

- [x] 3.1 Criar pacote `observability/adapters/goobservability`
- [x] 3.2 Implementar adapter que satisfaz `observability.Observability` usando `github.com/katana-studio/go-observability`
- [x] 3.3 Escrever testes de integração do adapter com `go-observability`

## 4. PostgreSQL Connector

- [x] 4.1 Definir `postgres.Config` com campos `DSN`, `MaxOpenConns`, `MaxIdleConns`, `ConnMaxLifetime` e defaults documentados
- [x] 4.2 Criar struct `postgres.DB` que **embedda** `*sqlx.DB` e aceite `observability.Observability`
- [x] 4.3 Padronizar driver `jackc/pgx/v5/stdlib`; adicionar `_ "github.com/jackc/pgx/v5/stdlib"`
- [x] 4.4 Implementar construtor `postgres.New(ctx, cfg, obs)` com pool configurável
- [x] 4.5 Implementar `Close() error` delegando para o `*sqlx.DB` embeddado
- [x] 4.4 Sobrescrever `ExecContext` e `QueryContext` com spans e métricas; preservar acesso direto aos demais métodos via embed
- [x] 4.6 Implementar `HealthCheck(ctx)` usando `db.PingContext`
- [x] 4.7 Escrever benchmarks para `ExecContext` e `QueryContext`
- [x] 4.8 Escrever testes unitários com stub e testes de integração com PostgreSQL em Docker
- [x] 4.9 Garantir que `postgres/` passa em `go test -race ./...` sem condições de corrida
- [x] 4.10 Verificar ausência de goroutine leaks com `go.uber.org/goleak`

## 5. SQLite Helper

- [x] 5.1 Criar pacote `sqlite/` com helper `NewInMemory()` que retorna `*sqlx.DB`
- [x] 5.2 Garantir que `sqlite/` não é importado por `postgres/` em código de produção
- [x] 5.3 Escrever testes unitários do helper
- [x] 5.4 Garantir que `sqlite/` passa em `go test -race ./...`

## 6. Redis Connector

- [x] 6.1 Definir `redis.Config` com campos `Addr`, `Password`, `DB`, `MaxRetries` e defaults documentados
- [x] 6.2 Criar struct `redis.Client` que **embedda** `*redis.Client` e aceite `observability.Observability`
- [x] 6.3 Implementar métodos de conveniência: `GetOrSet`, `Incr`, `Publish`
- [x] 6.4 Adicionar spans OpenTelemetry e métricas `cache_operation_duration_ms` / `cache_errors_total`
- [x] 6.5 Configurar retry nativo do `go-redis` via `MaxRetries` na `Config`; **não implementar circuit breaker**
- [x] 6.6 Implementar `Close() error` delegando para o `*redis.Client` embeddado
- [x] 6.7 Implementar `HealthCheck(ctx)` via `client.Ping`
- [x] 6.8 Escrever benchmarks para `GetOrSet`, `Incr` e `Publish`
- [x] 6.9 Escrever testes unitários com `miniredis` ou mock
- [x] 6.10 Garantir que `redis/` passa em `go test -race ./...` sem condições de corrida
- [x] 6.11 Verificar ausência de goroutine leaks com `go.uber.org/goleak`

## 7. NATS Connector

- [x] 7.1 Definir `nats.Config` com campos `URL`, `MaxRetries`, `RetryWait` e defaults documentados
- [x] 7.2 Criar struct `nats.Client` com conexão NATS persistente e JetStream context; aceite `observability.Observability`
- [x] 7.3 Implementar `Publish(ctx, subject, payload)` usando retry nativo do JetStream; **não implementar retry customizado**
- [x] 7.4 Implementar `Subscribe(subject, handler)` com ack manual (handler recebe `*nats.Msg`)
- [x] 7.5 Adicionar spans e métricas `mq_publish_duration_ms`
- [x] 7.6 Implementar `HealthCheck(ctx)` via `nc.Status`
- [x] 7.7 Escrever benchmarks para `Publish` e `Subscribe`
- [x] 7.8 Escrever testes de integração com NATS Server em Docker
- [x] 7.9 Garantir que `nats/` passa em `go test -race ./...` sem condições de corrida
- [x] 7.10 Verificar ausência de goroutine leaks com `go.uber.org/goleak` após `Shutdown(ctx)`
- [x] 7.11 Testar idempotência de `Shutdown(ctx)` (múltiplas chamadas seguras)

## 8. ClickHouse Connector

- [x] 8.1 Definir `clickhouse.Config` com campos `Addr`, `Database`, `BatchSize`, `FlushInterval` e defaults documentados
- [x] 8.2 Definir interface `clickhouse.AnalyticsStore` com `RecordEvent(ctx, event)` e `Shutdown(ctx)`
- [x] 8.3 Implementar `clickhouse.Store` usando `clickhouse-go` driver nativo; aceite `observability.Observability`
- [x] 8.4 Implementar buffer interno com flush por `BatchSize` e `FlushInterval` explícitos na `Config`
- [x] 8.5 Implementar `Flush(ctx)` síncrono e `Shutdown(ctx)` com deadline (não bloqueia indefinidamente)
- [x] 8.6 Implementar `HealthCheck(ctx)` para verificar conectividade com ClickHouse
- [x] 8.7 Adicionar spans e métricas `analytics_record_duration_ms` / `analytics_flush_duration_ms`
- [x] 8.8 Escrever benchmarks para `RecordEvent` e flush em lote
- [x] 8.9 Escrever testes de integração com ClickHouse em Docker
- [x] 8.10 Garantir que `clickhouse/` passa em `go test -race ./...` sem condições de corrida
- [x] 8.11 Verificar ausência de goroutine leaks com `go.uber.org/goleak` após `Shutdown(ctx)`
- [x] 8.12 Testar idempotência de `Shutdown(ctx)` (múltiplas chamadas seguras)
- [x] 8.13 Testar que `Shutdown(ctx)` respeita deadline e cancellation

## 9. Integração, Documentação e Release

- [x] 9.1 Criar `examples/` com demonstrações independentes: `postgres-only/`, `redis-cache/`, `nats-pubsub/`, `clickhouse-analytics/`, `full-observability/`
- [x] 9.2 Escrever README.md com diagrama de arquitetura, instalação, quick-start e regra de ouro: "importe apenas o que usa"
- [x] 9.3 Documentar o contrato de observabilidade: como usar `NoOp`, como usar o adapter `go-observability`, como criar adapter customizado
- [x] 9.4 Gerar documentação de pacotes (`go doc`) e garantir cobertura mínima de 85% no projeto e 90% nos pacotes de infraestrutura
- [x] 9.5 Executar test suite completo (unit + integration + race + benchmark) e corrigir regressões
- [x] 9.6 Criar arquivo `VERSION` na raiz com conteúdo inicial `0.0.0`; atualizar para `0.1.0` na release
- [x] 9.7 Criar diretório `benchmarks/` com arquivos de baseline `postgres.md`, `redis.md`, `nats.md`, `clickhouse.md`
- [x] 9.8 Documentar política de Semantic Versioning: antes do v1.0.0 breaking changes são permitidos; após v1.0.0 a compatibilidade pública MUST ser preservada
- [x] 9.9 Criar tag `v0.1.0` e publicar release notes com escopo explícito, lista de capabilities adiadas e breaking changes documentados
