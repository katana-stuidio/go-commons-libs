# Delta Spec: redis-connector (standardize-lifecycle)

## ADDED Requirements

### Requirement: Lifecycle Padronizado
O conector SHALL expor `Shutdown(ctx context.Context) error` idempotente como contrato de encerramento, em substituição a `Close()`. Chamadas repetidas de `Shutdown` SHALL retornar sucesso sem efeitos adicionais. O ctx SHALL ser aceito por simetria de contrato entre os conectores (postgres, redis, nats, clickhouse); o godoc SHALL documentar o comportamento quando o ctx já está cancelado.

#### Scenario: Shutdown encerra o pool
- **WHEN** `Shutdown(ctx)` é chamado em um Client ativo
- **THEN** os recursos subjacentes SHALL ser liberados e operações subsequentes SHALL falhar

#### Scenario: Shutdown idempotente
- **WHEN** `Shutdown(ctx)` é chamado duas vezes consecutivas
- **THEN** a segunda chamada SHALL retornar sem erro e sem bloquear
