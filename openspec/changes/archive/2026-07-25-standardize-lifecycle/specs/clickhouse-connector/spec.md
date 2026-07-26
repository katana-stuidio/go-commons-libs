# Delta Spec: clickhouse-connector (standardize-lifecycle)

## MODIFIED Requirements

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

#### Scenario: HealthCheck em Store zero-value
- **WHEN** `HealthCheck(ctx)` é chamado em um `Store` não inicializado (zero-value)
- **THEN** o método SHALL retornar um erro descritivo; nenhum panic SHALL ocorrer
