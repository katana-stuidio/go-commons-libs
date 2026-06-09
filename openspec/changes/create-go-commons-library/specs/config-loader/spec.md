## REMOVED Requirements

### Requirement: Configuração Centralizada via Functional Options
O sistema SHALL NOT fornecer um construtor central ou pacote de configuração global que agregue múltiplos conectores.

#### Scenario: Não aplicável
- **WHEN** um projeto precisa apenas de PostgreSQL
- **THEN** ele importa apenas `postgres/` e usa `postgres.New(...)`; nenhum conhecimento de Redis, NATS ou ClickHouse é necessário

## Reason

A configuração centralizada viola o objetivo principal da biblioteca: **pacotes independentes e adotáveis isoladamente**. Cada conector possui sua própria struct `Config` e seu próprio construtor. Não há `pkg/config`, `New(...)` central ou functional options `WithPostgres`, `WithRedis`, etc.

## Migration

Consumidores devem instanciar cada pacote independentemente:
```go
db, err := postgres.New(ctx, postgres.Config{DSN: "..."}, obs)
cache, err := redis.New(ctx, redis.Config{Addr: "..."}, obs)
```
