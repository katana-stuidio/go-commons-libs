# redis-connector Specification

## Purpose
TBD - created by archiving change fix-adoption-blockers. Update Purpose after archive.
## Requirements
### Requirement: TLS Support
`Config` SHALL expose `TLSConfig *tls.Config`, forwarded to the underlying go-redis client.

#### Scenario: TLS configuration forwarded
- **WHEN** `New` is called with a non-nil `TLSConfig`
- **THEN** the underlying client SHALL use TLS for its connections

### Requirement: Fail-Fast Construction
`New` SHALL verify connectivity with `Ping(ctx)` and return an error when the server is
unreachable, honoring context cancellation.

#### Scenario: Unreachable server
- **WHEN** `New` is called with an address where no server listens
- **THEN** `New` SHALL return a non-nil error and no usable client

#### Scenario: Reachable server
- **WHEN** `New` is called against a running server
- **THEN** `New` SHALL return a ready client


### Requirement: Benchmarks Executáveis
Os benchmarks do pacote SHALL ler o endereço do serviço da mesma variável de ambiente usada no CI (`POSTGRES_DSN`, `REDIS_ADDR` ou `NATS_URL`, conforme o conector) e SHALL dar `b.Skip` com mensagem clara quando a variável estiver ausente ou o serviço inalcançável. Todo benchmark SHALL chamar `b.ReportAllocs()` e SHALL NOT vazar recursos (rows, conexões, mensagens) durante o loop.

#### Scenario: Variável de ambiente ausente
- **WHEN** o benchmark é executado sem a variável de ambiente configurada
- **THEN** o benchmark SHALL ser pulado com `b.Skip` explicando qual variável configurar

#### Scenario: Benchmark executa com serviço disponível
- **WHEN** a variável de ambiente aponta para um serviço saudável
- **THEN** o benchmark SHALL executar todas as iterações sem esgotar o pool de conexões e reportando alocações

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

### Requirement: Lifecycle Padronizado
O conector SHALL expor `Shutdown(ctx context.Context) error` idempotente como contrato de encerramento, em substituição a `Close()`. Chamadas repetidas de `Shutdown` SHALL retornar sucesso sem efeitos adicionais. O ctx SHALL ser aceito por simetria de contrato entre os conectores (postgres, redis, nats, clickhouse); o godoc SHALL documentar o comportamento quando o ctx já está cancelado.

#### Scenario: Shutdown encerra o pool
- **WHEN** `Shutdown(ctx)` é chamado em um Client ativo
- **THEN** os recursos subjacentes SHALL ser liberados e operações subsequentes SHALL falhar

#### Scenario: Shutdown idempotente
- **WHEN** `Shutdown(ctx)` é chamado duas vezes consecutivas
- **THEN** a segunda chamada SHALL retornar sem erro e sem bloquear
