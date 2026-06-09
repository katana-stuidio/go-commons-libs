## Context

A Katana Studio mantém múltiplos serviços Go que replicam lógica de conexão com PostgreSQL, Redis, NATS e ClickHouse. A ausência de uma biblioteca compartilhada gera inconsistências em pool de conexões, retry, health checks e observabilidade. O `go-observability` já existe como biblioteca interna, mas não deve ser imposto como dependência obrigatória de todos os pacotes. Este projeto cria `go-commons-libs` como uma coleção de **pacotes independentes**, cada um adotável isoladamente.

## Goals / Non-Goals

**Goals:**
- Fornecer pacotes idiomáticos e independentes em Go 1.26.3 para PostgreSQL, SQLite, Redis, NATS JetStream e ClickHouse.
- Garantir que cada operação de I/O seja automaticamente instrumentada com spans e métricas via interfaces de observabilidade plugáveis **públicas**.
- Garantir isolamento absoluto de dependências: pacotes que não são utilizados não forçam importação de bibliotecas externas no consumidor.
- Adotar *embedding* sobre wrapping completo para preservar compatibilidade futura e minimizar a superfície de API.
- Padronizar PostgreSQL em `jackc/pgx/v5` + `sqlx`, rejeitando explicitamente `lib/pq`.
- Seguir rigorosamente as práticas do Google Go Style Guide: sem reflection, sem Service Locator, sem singletons globais, sem containers de dependência, sem Builder Pattern desnecessário. Preferir código explícito, composição e segurança em tempo de compilação.

**Non-Goals:**
- Não implementar ORM ou query builder; o pacote `postgres/` expõe SQLX puro.
- Não suportar outros bancos relacionais além de PostgreSQL e SQLite.
- Não implementar stream processing complexo no NATS (apenas publish/subscribe básico com retry nativo do JetStream).
- Não substituir o `go-observability`; apenas integrá-lo via adaptador opt-in.
- Não fornecer um construtor central, pacote de configuração global ou padrão Outbox no v0.1.0.
- Não usar reflection para config binding, DI ou factories.

## Decisions

1. **Pacotes Independentes sem Construtor Central**
   - *Rationale*: O objetivo principal é que cada tecnologia seja adotável isoladamente. Um construtor central (`New(WithPostgres, WithRedis...)`) cria um monólito de configuração e força o consumidor a conhecer todas as opções.
   - *Decisão*: Cada pacote possui seu próprio construtor `New(ctx context.Context, cfg Config, obs observability.Observability)` e sua própria struct `Config`.

2. **Observabilidade Plugável via Interfaces Públicas**
   - *Rationale*: Acoplamento forte ao `go-observability` impede adoção externa e aumenta a fricção em testes. A solução é definir interfaces mínimas (`Logger`, `Tracer`, `Meter`) em `observability/` (pacote público), não em `internal/`.
   - *Decisão*: Core packages dependem apenas de `observability/`. O pacote `observability/adapters/goobservability` implementa essas interfaces usando `go-observability`. Serviços internos usam o adaptador; externos usam `observability.NoOp()` ou implementação customizada.

3. **pgx/v5 + sqlx para PostgreSQL; Rejeição de lib/pq**
   - *Rationale*: `lib/pq` está em modo manutenção. `jackc/pgx/v5` é o padrão ativo, oferece melhor performance, prepared statement caching e integração nativa com `database/sql` via `pgx/stdlib`.
   - *Decisão*: Driver padrão é `pgx`. `lib/pq` é explicitamente rejeitado e não será suportado.

4. **Embedding de Clientes em vez de Wrapping Completo**
   - *Rationale*: Wrapping de todos os métodos de um cliente (`ExecContext`, `QueryContext`, `SelectContext`, etc.) cria uma superfície de API enorme e sujeita a breaking changes sempre que o driver subjacente evoluir.
   - *Decisão*: Estruturas de wrapper **embeddam** o cliente subjacente (ex: `*sqlx.DB`, `*redis.Client`) e sobrescrevem apenas os métodos que precisam de instrumentação. Compatibilidade futura é preservada automaticamente.

5. **SQLite como Helper de Teste em Pacote Separado**
   - *Rationale*: SQLite permite execução de testes unitários sem Docker. Isolá-lo em `sqlite/` evita que o pacote `postgres/` carregue o driver SQLite em produção.
   - *Decisão*: `sqlite/` é um pacote auxiliar independente; `postgres/` não o importa.

6. **Redis sem Circuit Breaker no v0.1.0**
   - *Rationale*: Circuit breaker é uma primitiva de sistemas distribuídos com implicações operacionais significativas (tuning de threshold, estado half-open). Um circuit breaker implícito é perigoso.
   - *Decisão*: v0.1.0 usa apenas o retry nativo do `go-redis` (`MaxRetries`). Circuit breaker, se necessário, será um opt-in explícito em release futura.

7. **NATS com Retry Nativo do JetStream**
   - *Rationale*: O cliente NATS JetStream já possui mecanismos de retry (`RetryAttempts`, `RetryWait`). Reimplementar retry customizado adiciona complexidade sem ganho claro.
   - *Decisão*: Publicações usam retry nativo do JetStream. Não há retry customizado na camada de wrapper.

8. **ClickHouse com Interface Desacoplada e Buffer Interno**
   - *Rationale*: ClickHouse é otimizado para inserções em lote. A interface `AnalyticsStore` permite substituição futura da implementação.
   - *Decisão*: Driver nativo `clickhouse-go`, buffer interno com flush por `BatchSize` + `FlushInterval`. Shutdown é context-aware (não bloqueia indefinidamente).

9. **Outbox Pattern Adiado para v0.2.0+**
   - *Rationale*: Outbox é um padrão de arquitetura de aplicação, não uma primitiva de infraestrutura. Requer coordenação entre transação de negócio, schema de banco, consumidor idempotente e monitoramento operacional (DLQ, lag).
   - *Decisão*: Não faz parte do v0.1.0. Será revisitado como módulo separado que depende de `postgres/` + `nats/` quando o ecossistema estiver maduro.

10. **Sem Reflection, unsafe, go:linkname, Service Locator ou Singletons Globais**
    - *Rationale*: Reflection e `unsafe` quebram a segurança em tempo de compilação. `go:linkname` viola encapsulamento e compatibilidade. Service Locator e singletons globais tornam testes paralelos frágeis e escondem dependências. Builder Pattern adiciona verbosidade sem valor para structs de config simples.
    - *Decisão*: Configuração via structs planas. Construtores explícitos. Sem `reflect`, `unsafe`, `go:linkname`. Sem `sync.Once` para clientes. Sem registro global.

## Risks / Trade-offs

- **[Risk]** Interfaces de observabilidade próprias podem divergir do `go-observability` ao longo do tempo.  
  → **Mitigação**: O adaptador `goobservability` é mantido pelo mesmo time. Mudanças no `go-observability` são absorvidas no adaptador sem afetar os core packages.
- **[Risk]** Dependência opcional (NATS, Redis, ClickHouse) pode levar a erros de build se o usuário importar o pacote errado.  
  → **Mitigação**: Documentação clara de subpacotes independentes. Root module contém apenas `observability/` e adapters; nenhum import de driver no root.
- **[Risk]** SQLite não replica comportamentos de concorrência e tipos do PostgreSQL, criando falsos positivos em testes.  
  → **Mitigação**: Testes de integração obrigatórios com PostgreSQL real em CI; SQLite restrito a testes unitários rápidos.
- **[Risk]** Panics ou `log.Fatal` em código de biblioteca tornam o caller incapaz de recuperar falhas graciosamente.  
  → **Mitigação**: Biblioteca SHALL NOT usar `panic` ou `log.Fatal`. Todas as falhas recuperáveis retornam `error`. Apenas `Recover()` em middleware HTTP (fora do escopo desta lib) é permitido.
- **[Risk]** Bulk insert bufferizado no ClickHouse pode perder eventos em crash.  
  → **Mitigação**: `Flush()` síncrono exposto; flush automático no `Shutdown(ctx)` com deadline. Documentação de trade-offs.
- **[Risk]** Goroutines de background (ex: flush timer do ClickHouse, subscribers NATS) podem vazar se não forem terminadas corretamente.  
  → **Mitigação**: Todo goroutine de background MUST ser terminado após `Shutdown(ctx)`. Testes MUST usar `go.uber.org/goleak` para verificar ausência de vazamento.
- **[Risk]** Condições de corrida em shared state (ex: buffer de eventos ClickHouse, contadores internos).  
  → **Mitigação**: Shared state protegido por `sync.Mutex` ou `sync.RWMutex` explícito. `go test -race ./...` obrigatório no CI.
- **[Risk]** `Shutdown(ctx)` chamado múltiplas vezes ou concorrentemente pode causar panics ou deadlocks.  
  → **Mitigação**: `Shutdown(ctx)` implementado com `sync.Once` ou `atomic.Bool` para garantir idempotência e thread-safety. Nunca bloqueia indefinidamente.
- **[Risk]** Ausência de versionamento explícito pode causar confusão sobre compatibilidade de API.  
  → **Mitigação**: Arquivo `VERSION` na raiz do repositório como fonte única de verdade. Semantic Versioning rigoroso. Release notes documentam breaking changes antes do v1.0.0.

## Migration Plan

- Não se aplica a serviços existentes no momento (biblioteca nova). Futuramente, serviços podem migrar substituindo conexões manuais pelos wrappers da lib gradualmente, pacote por pacote.

## Open Questions

- Definir limite padrão do buffer de bulk insert do ClickHouse (ex: 1000 eventos ou 5 segundos), mantendo configuração explícita.
- Avaliar se o repositório deve se tornar multi-module na v0.2.0 para isolamento total de `go.mod`.
