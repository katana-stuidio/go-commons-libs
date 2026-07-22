# clickhouse-connector Specification

## Purpose
TBD - created by archiving change create-go-commons-library. Update Purpose after archive.
## Requirements
### Requirement: Constructor Contract
O sistema SHALL expor um construtor público com assinatura padronizada que aceite contexto, configuração e observabilidade.

#### Scenario: Construtor padrão
- **WHEN** o usuário chama `clickhouse.New(ctx, clickhouse.Config{Addr: "..."}, obs)`
- **THEN** o sistema SHALL retornar um `*clickhouse.Store` que satisfaz `AnalyticsStore`, ou erro; o parâmetro `obs` SHALL ser do tipo `observability.Observability`

### Requirement: Configuração ClickHouse
O sistema SHALL definir `clickhouse.Config` como struct pública com os seguintes campos iniciais:
- `Addr string` — endereço do servidor ClickHouse (ex: `localhost:9000`)
- `Database string` — nome do banco de dados (default: `default`)
- `BatchSize int` — número de eventos para flush automático por contagem (default: 1000)
- `FlushInterval time.Duration` — intervalo máximo entre flushes automáticos (default: 5s)

Campos adicionais podem ser adicionados em releases futuras sem breaking changes desde que documentados.

#### Scenario: Configuração mínima
- **WHEN** o usuário cria `clickhouse.Config{Addr: "localhost:9000"}`
- **THEN** o construtor SHALL aceitar a configuração e aplicar defaults para campos omitidos

### Requirement: Driver ClickHouse Nativo com Interface Desacoplada
O sistema SHALL fornecer um driver ClickHouse nativo que implemente a interface `AnalyticsStore`, permitindo futura substituição da implementação.

#### Scenario: Registro de evento
- **WHEN** o usuário chama `RecordEvent(ctx, event)`
- **THEN** o evento SHALL ser adicionado ao buffer interno para inserção em lote

#### Scenario: Interface substituível
- **WHEN** o usuário define uma implementação customizada de `AnalyticsStore`
- **THEN** o sistema SHALL aceitá-la sem exigir dependências do driver ClickHouse

### Requirement: Bulk Insert com Buffer Interno
O sistema SHALL acumular eventos em buffer e realizar inserções em lote automaticamente com base em limite de contagem ou timeout explícitos na configuração.

#### Scenario: Flush por contagem
- **WHEN** o buffer acumula `BatchSize` eventos
- **THEN** o sistema SHALL executar `INSERT` em lote no ClickHouse e limpar o buffer

#### Scenario: Flush por timeout
- **WHEN** o tempo desde o último flush excede `FlushInterval`
- **THEN** o sistema SHALL executar `INSERT` em lote mesmo que o buffer não esteja cheio

#### Scenario: Flush síncrono com contexto
- **WHEN** o usuário chama `Flush(ctx)`
- **THEN** o sistema SHALL persistir imediatamente todos os eventos pendentes no buffer, respeitando o deadline do contexto; se o deadline for atingido, SHALL retornar erro sem bloquear indefinidamente

#### Scenario: Flush síncrono no shutdown
- **WHEN** o método `Shutdown(ctx)` é invocado
- **THEN** o sistema SHALL chamar `Flush(ctx)` internamente antes de encerrar, respeitando o deadline do contexto

### Requirement: Telemetria via Interfaces Plugáveis
O sistema SHALL emitir métricas de latência para operações de registro e flush usando as interfaces públicas de observabilidade.

#### Scenario: Métrica de latência de registro
- **WHEN** `RecordEvent` é chamado
- **THEN** a métrica `analytics_record_duration_ms` SHALL ser emitida

#### Scenario: Métrica de latência de flush
- **WHEN** um flush em lote é executado
- **THEN** a métrica `analytics_flush_duration_ms` SHALL ser emitida com o número de eventos flushados

### Requirement: Health Check de Conexão
O sistema SHALL expor um método `HealthCheck(ctx)` que verifica se a conexão com o ClickHouse está ativa.

#### Scenario: Conexão saudável
- **WHEN** `HealthCheck(ctx)` é invocado com conexão ativa
- **THEN** o método SHALL retornar `nil`

#### Scenario: Conexão perdida
- **WHEN** `HealthCheck(ctx)` é invocado com conexão inativa
- **THEN** o método SHALL retornar um erro descritivo

### Requirement: Concorrência e Race Safety
O sistema SHALL ser livre de condições de corrida. O buffer interno e todos os métodos públicos do `clickhouse.Store` SHALL ser seguros para uso concorrente.

#### Scenario: Teste com race detector
- **WHEN** `go test -race ./clickhouse/...` é executado
- **THEN** nenhuma condição de corrida SHALL ser reportada

### Requirement: Shutdown Idempotente e Sem Bloqueio
O sistema SHALL expor `Shutdown(ctx)` que encerra o buffer de flush de forma segura, respeitando deadlines, cancellation e sendo idempotente.

#### Scenario: Shutdown com deadline
- **WHEN** `Shutdown(ctx)` é chamado com um contexto que possui deadline
- **THEN** a operação SHALL respeitar o deadline e retornar erro se excedido

#### Scenario: Shutdown idempotente
- **WHEN** `Shutdown(ctx)` é chamado duas vezes consecutivas
- **THEN** a segunda chamada SHALL retornar sem erro e sem bloquear

#### Scenario: Shutdown seguro para concorrência
- **WHEN** `Shutdown(ctx)` é chamado concorrentemente com `RecordEvent`
- **THEN** nenhuma condição de corrida SHALL ocorrer; o goroutine de background de flush SHALL ser terminado graciosamente

### Requirement: Error Handling Sem Panic
O sistema SHALL NOT usar `panic` ou `log.Fatal`. Todas as falhas recuperáveis SHALL retornar `error`.

#### Scenario: Falha de conexão
- **WHEN** `clickhouse.New(ctx, cfg, obs)` falha devido a endereço inválido
- **THEN** o sistema SHALL retornar um `error` descritivo; nenhum `panic` SHALL ocorrer

