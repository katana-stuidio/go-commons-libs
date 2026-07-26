# Delta Spec: postgres-connector (fix-benchmarks)

## ADDED Requirements

### Requirement: Benchmarks Executáveis
Os benchmarks do pacote SHALL ler o endereço do serviço da mesma variável de ambiente usada no CI (`POSTGRES_DSN`, `REDIS_ADDR` ou `NATS_URL`, conforme o conector) e SHALL dar `b.Skip` com mensagem clara quando a variável estiver ausente ou o serviço inalcançável. Todo benchmark SHALL chamar `b.ReportAllocs()` e SHALL NOT vazar recursos (rows, conexões, mensagens) durante o loop.

#### Scenario: Variável de ambiente ausente
- **WHEN** o benchmark é executado sem a variável de ambiente configurada
- **THEN** o benchmark SHALL ser pulado com `b.Skip` explicando qual variável configurar

#### Scenario: Benchmark executa com serviço disponível
- **WHEN** a variável de ambiente aponta para um serviço saudável
- **THEN** o benchmark SHALL executar todas as iterações sem esgotar o pool de conexões e reportando alocações
