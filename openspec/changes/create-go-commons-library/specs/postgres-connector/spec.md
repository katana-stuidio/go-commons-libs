## ADDED Requirements

### Requirement: Conexão PostgreSQL com pgx/v5 + sqlx
O sistema SHALL fornecer um wrapper sobre `sqlx.DB` usando o driver `jackc/pgx/v5/stdlib`, com pool de conexões configurável.

#### Scenario: Conexão PostgreSQL com pool configurado
- **WHEN** o usuário chama `postgres.New(ctx, cfg, obs)` informando `DSN`, `MaxOpenConns`, `MaxIdleConns` e `ConnMaxLifetime`
- **THEN** o wrapper SHALL configurar o pool via `sqlx.DB` e validar a conexão no momento da inicialização

#### Scenario: Rejeição de lib/pq
- **WHEN** o usuário tenta usar `lib/pq` como driver
- **THEN** o sistema SHALL NOT suportar `lib/pq`; apenas `pgx/v5` é permitido

### Requirement: Configuração PostgreSQL
O sistema SHALL definir `postgres.Config` como struct pública com os seguintes campos iniciais:
- `DSN string` — Data Source Name para conexão PostgreSQL
- `MaxOpenConns int` — máximo de conexões abertas (default: 25)
- `MaxIdleConns int` — máximo de conexões ociosas (default: 5)
- `ConnMaxLifetime time.Duration` — tempo máximo de vida de uma conexão (default: 1h)

Campos adicionais podem ser adicionados em releases futuras sem breaking changes desde que documentados.

#### Scenario: Configuração mínima
- **WHEN** o usuário cria `postgres.Config{DSN: "postgres://..."}`
- **THEN** o construtor SHALL aceitar a configuração e aplicar defaults para campos omitidos

### Requirement: Constructor Contract
O sistema SHALL expor um construtor público com assinatura padronizada que aceite contexto, configuração e observabilidade.

#### Scenario: Construtor padrão
- **WHEN** o usuário chama `postgres.New(ctx, postgres.Config{DSN: "..."}, obs)`
- **THEN** o sistema SHALL retornar um `*postgres.DB` ou erro; o parâmetro `obs` SHALL ser do tipo `observability.Observability`

### Requirement: Embedding de sqlx.DB para Compatibilidade Futura
O sistema SHALL embeddar `*sqlx.DB` na struct pública e sobrescrever apenas os métodos que requerem instrumentação.

#### Scenario: Acesso a métodos não instrumentados
- **WHEN** o usuário precisa de um método SQLX que não possui wrapper explícito
- **THEN** ele SHALL acessá-lo diretamente via embed, preservando compatibilidade futura

#### Scenario: Instrumentação de operações comuns
- **WHEN** o usuário chama `db.ExecContext(ctx, "INSERT ...")`
- **THEN** um span SHALL ser criado com o nome da operação e a query; a latência SHALL ser emitida como métrica `db_query_duration_ms`

### Requirement: Lifecycle Close
O sistema SHALL expor `Close() error` como método explícito de liberação de recursos, delegando para o `*sqlx.DB` embeddado.

#### Scenario: Fechamento de conexão
- **WHEN** o usuário chama `db.Close()`
- **THEN** o pool de conexões PostgreSQL SHALL ser encerrado graciosamente

### Requirement: Telemetria Automática via Interfaces Plugáveis
O sistema SHALL aceitar um objeto de observabilidade que implemente interfaces públicas (`Logger`, `Tracer`, `Meter`) em vez de depender diretamente de `go-observability`.

#### Scenario: Propagação de contexto
- **WHEN** o contexto de entrada contém trace ID e correlation ID
- **THEN** o span criado SHALL herdar esses valores e propagá-los para os logs

#### Scenario: Uso de no-op em testes
- **WHEN** o usuário passa `observability.NoOp()` no construtor
- **THEN** as operações SHALL executar sem spans ou métricas, sem exigir inicialização de `go-observability`

### Requirement: Health Check de Conexão
O sistema SHALL expor um método `HealthCheck(ctx)` que verifica se a conexão com o banco está ativa.

#### Scenario: Conexão saudável
- **WHEN** `HealthCheck(ctx)` é invocado com conexão ativa
- **THEN** o método SHALL retornar `nil`

#### Scenario: Conexão perdida
- **WHEN** `HealthCheck(ctx)` é invocado com conexão inativa
- **THEN** o método SHALL retornar um erro descritivo

### Requirement: Concorrência e Race Safety
O sistema SHALL ser livre de condições de corrida. Todos os métodos públicos do `postgres.DB` SHALL ser seguros para uso concorrente.

#### Scenario: Teste com race detector
- **WHEN** `go test -race ./postgres/...` é executado
- **THEN** nenhuma condição de corrida SHALL ser reportada

### Requirement: Error Handling Sem Panic
O sistema SHALL NOT usar `panic` ou `log.Fatal`. Todas as falhas recuperáveis SHALL retornar `error`.

#### Scenario: Falha de conexão
- **WHEN** `postgres.New(ctx, cfg, obs)` falha devido a DSN inválido
- **THEN** o sistema SHALL retornar um `error` descritivo; nenhum `panic` SHALL ocorrer

#### Scenario: Query malformada
- **WHEN** `db.ExecContext(ctx, "INVALID SQL")` é invocado
- **THEN** o sistema SHALL retornar `error`; nenhum `panic` SHALL ocorrer
