# Delta Spec: redis-connector (harden-redis-getorset)

## ADDED Requirements

### Requirement: Cache-Aside com Deduplicação de Miss
`GetOrSet(ctx, key, ttl, factory)` SHALL implementar o padrão cache-aside com deduplicação de miss por processo via singleflight: num miss, apenas uma goroutine por chave SHALL executar a factory e o SET; goroutines concorrentes na mesma chave SHALL aguardar e receber o mesmo resultado (ou o mesmo erro). A factory SHALL receber `context.Context` (assinatura `func(ctx context.Context) (string, error)`) e o ctx recebido SHALL ser o enriquecido pelo span da operação. Antes de executar a factory, o voo singleflight SHALL re-verificar a chave no Redis (re-GET) para evitar execução redundante quando outra goroutine acabou de popular. A deduplicação é por processo; o godoc SHALL documentar essa limitação.

#### Scenario: Stampede mitigado
- **WHEN** N goroutines chamam `GetOrSet` simultaneamente na mesma chave ausente
- **THEN** a factory SHALL ser executada exatamente uma vez e todas SHALL receber o mesmo valor

#### Scenario: Factory recebe contexto
- **WHEN** a factory é executada
- **THEN** ela SHALL receber um `context.Context` derivado do ctx do caller (com span), podendo ser cancelada

#### Scenario: Erro da factory não é cacheado
- **WHEN** a factory falha
- **THEN** todas as goroutines do voo SHALL receber o erro e a chave SHALL permanecer ausente (próxima chamada tenta novamente)

#### Scenario: Métrica de compartilhamento
- **WHEN** um miss é compartilhado pelo singleflight
- **THEN** a métrica de duração do miss SHALL incluir o atributo `cache.shared=true`
