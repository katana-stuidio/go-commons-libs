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
