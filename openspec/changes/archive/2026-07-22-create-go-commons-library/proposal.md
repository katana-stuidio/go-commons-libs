## Why

Atualmente, cada serviço Go da Katana Studio duplica código de infraestrutura para conectar PostgreSQL, Redis, NATS e ClickHouse, além de reimplementar padrões de observabilidade e configuração. Isso reduz a velocidade de desenvolvimento, aumenta a inconsistência operacional e dificulta a manutenção.

Precisamos de uma biblioteca compartilhada, framework-agnostic, composta por **pacotes independentes** que podem ser adotados individualmente. Cada projeto deve importar apenas a infraestrutura que utiliza — nunca ser forçado a instalar, inicializar ou entender tecnologias que não usa.

## What Changes

- Criar o módulo raiz `github.com/katana-studio/go-commons-libs` em Go 1.26.3.
- Implementar pacotes independentes e autocontidos, cada um com seu próprio construtor e configuração:
  - `postgres/` — conector PostgreSQL 17.4 baseado em `jackc/pgx/v5` + `jmoiron/sqlx`, com pool configurável, health checks e spans de tracing automáticos.
  - `sqlite/` — helper embarcado para testes unitários sem dependência de serviço externo.
  - `redis/` — wrapper sobre `redis/go-redis` com métodos de conveniência (`GetOrSet`, `Incr`, `Publish`) e métricas de latência.
  - `nats/` — wrapper NATS 2.11 + JetStream para publish/subscribe, usando retry nativo do JetStream.
  - `clickhouse/` — driver nativo ClickHouse 26.3 LTS com interface `AnalyticsStore`, bulk insert bufferizado e separação estrita de abstrações relacionais.
- Definir interfaces **públicas** de observabilidade (`Logger`, `Tracer`, `Meter`) em `observability/` para desacoplar todos os pacotes de qualquer biblioteca de observabilidade específica.
- Fornecer uma implementação `NoOp` em `observability/` para testes sem dependências externas.
- Fornecer um pacote adaptador `observability/adapters/goobservability` que implementa as interfaces públicas usando `github.com/katana-studio/go-observability`. Serviços internos da Katana usam o adaptador; consumidores externos podem fornecer sua própria implementação ou no-op.
- Garantir que não há construtor central, pacote de configuração global ou acoplamento entre conectores. Cada pacote é uma unidade de adoção independente.
- Adotar rigorosamente práticas Go idiomáticas: sem reflection, sem Service Locator, sem singletons globais, sem containers de dependência, sem Builder Pattern desnecessário. Preferir código explícito, composição e segurança em tempo de compilação.

## Capabilities

### New Capabilities
- `postgres-connector`: Conexão PostgreSQL com pgx/v5 + sqlx, pool configurável, health checks e telemetria automática.
- `sqlite-helper`: SQLite embarcado para testes unitários rápidos.
- `redis-connector`: Wrapper Redis com operações de conveniência e métricas de latência.
- `nats-connector`: Wrapper NATS JetStream para publicação e assinatura.
- `clickhouse-connector`: Driver ClickHouse nativo com bulk insert, interface desacoplada `AnalyticsStore` e buffer de eventos.
- `observability-adapter`: Adaptador que conecta as interfaces públicas de observabilidade à biblioteca `go-observability`.

### Modified Capabilities
<!-- Nenhuma capability existente está sendo modificada nesta mudança. -->

### Postponed Capabilities
- `outbox-pattern`: Worker transacional entre PostgreSQL e NATS JetStream. **Adiado para v0.2.0+**. Requer coordenação operacional complexa (schema, polling, DLQ, idempotência no consumidor) que não se encaixa no escopo de uma biblioteca de infraestrutura v0.1.0.

## Impact

- **Novo repositório**: `go-commons-libs` será a fonte de verdade para infraestrutura compartilhada.
- **API pública**: Interfaces estáveis em cada pacote independente; versão inicial `v0.1.0`.
- **Dependências externas por pacote**:
  - `postgres/`: `jackc/pgx/v5`, `jmoiron/sqlx`
  - `redis/`: `redis/go-redis`
  - `nats/`: `nats-io/nats.go`
  - `clickhouse/`: `ClickHouse/clickhouse-go`
  - `observability/adapters/goobservability`: `github.com/katana-studio/go-observability`
- **Observabilidade**: Core packages dependem apenas de `observability/` (interfaces públicas). O adaptador `go-observability` é opcional e opt-in.
- **Testes**: SQLite embarcado para testes unitários do pacote `postgres` sem depender de PostgreSQL rodando. Cobertura mínima de 85% no projeto e 90% nos pacotes de infraestrutura.
- **Benchmarks**: Suites de benchmark obrigatórias para os caminhos críticos de PostgreSQL, Redis, NATS e ClickHouse.
- **Concorrência**: Todos os pacotes MUST passar em `go test -race ./...`. Nenhuma condição de corrida é permitida.
- **Shutdown**: `Shutdown(ctx)` MUST respeitar deadlines, cancellation, ser idempotente e nunca bloquear indefinidamente.
- **Error Handling**: Sem `panic` ou `log.Fatal` em código de biblioteca. Falhas recuperáveis MUST retornar erros.
- **Arquitetura**: Sem reflection, sem `unsafe`, sem `go:linkname`, sem Service Locator, sem singletons globais. Código explícito e compile-time safe.
- **Versionamento**: Semantic Versioning com arquivo `VERSION` como fonte única de verdade. Versão inicial `0.0.0`, primeira release `v0.1.0`. Antes de `v1.0.0`, breaking changes são permitidos com documentação em release notes.
