## ADDED Requirements

### Requirement: Constructor Contract
O sistema SHALL expor um construtor público com assinatura padronizada que aceite contexto, configuração e observabilidade.

#### Scenario: Construtor padrão
- **WHEN** o usuário chama `redis.New(ctx, redis.Config{Addr: "..."}, obs)`
- **THEN** o sistema SHALL retornar um `*redis.Client` ou erro; o parâmetro `obs` SHALL ser do tipo `observability.Observability`

### Requirement: Configuração Redis
O sistema SHALL definir `redis.Config` como struct pública com os seguintes campos iniciais:
- `Addr string` — endereço do servidor Redis (ex: `localhost:6379`)
- `Password string` — senha de autenticação (default: vazio)
- `DB int` — índice do banco de dados Redis (default: 0)
- `MaxRetries int` — número de retries nativos do go-redis (default: 3)

Campos adicionais podem ser adicionados em releases futuras sem breaking changes desde que documentados.

#### Scenario: Configuração mínima
- **WHEN** o usuário cria `redis.Config{Addr: "localhost:6379"}`
- **THEN** o construtor SHALL aceitar a configuração e aplicar defaults para campos omitidos

### Requirement: Wrapper Redis com Métodos de Conveniência
O sistema SHALL fornecer um wrapper sobre `redis/go-redis` que ofereça métodos de alto nível e embedde o cliente subjacente.

#### Scenario: Operação GetOrSet
- **WHEN** o usuário chama `GetOrSet(ctx, key, ttl, factory)` e a chave não existe
- **THEN** o factory SHALL ser executado, o valor armazenado com o TTL e retornado ao chamador

#### Scenario: Operação Incr
- **WHEN** o usuário chama `Incr(ctx, key)`
- **THEN** o contador SHALL ser incrementado atomicamente e o novo valor retornado

#### Scenario: Operação Publish
- **WHEN** o usuário chama `Publish(ctx, channel, payload)`
- **THEN** a mensagem SHALL ser publicada no canal Redis e um span de trace SHALL ser criado

### Requirement: Retry Nativo do go-redis
O sistema SHALL utilizar o mecanismo de retry nativo do cliente `go-redis`. Não SHALL haver circuit breaker implícito ou retry customizado na camada de wrapper.

#### Scenario: Falha transitória
- **WHEN** uma operação Redis falha por erro de rede transitório
- **THEN** o cliente `go-redis` SHALL reattemptar conforme `MaxRetries` configurado

#### Scenario: Sem circuit breaker
- **WHEN** o Redis está indisponível por manutenção prolongada
- **THEN** o wrapper SHALL retornar erro após esgotar os retries nativos; nenhum circuit breaker SHALL ser acionado automaticamente

### Requirement: Métricas de Latência e Contadores via Interfaces Plugáveis
O sistema SHALL emitir métricas de latência e contadores para todas as operações do cache, usando as interfaces de observabilidade públicas.

#### Scenario: Métrica de latência de cache
- **WHEN** qualquer operação de cache é executada
- **THEN** a métrica `cache_operation_duration_ms` SHALL ser emitida com labels de operação e status

#### Scenario: Contador de erros
- **WHEN** uma operação de cache falha
- **THEN** o contador `cache_errors_total` SHALL ser incrementado com label de tipo de erro

### Requirement: Lifecycle Close
O sistema SHALL expor `Close() error` como método explícito de liberação de recursos, delegando para o `*redis.Client` embeddado.

#### Scenario: Fechamento de conexão
- **WHEN** o usuário chama `client.Close()`
- **THEN** a conexão Redis SHALL ser encerrada graciosamente

### Requirement: Concorrência e Race Safety
O sistema SHALL ser livre de condições de corrida. Todos os métodos públicos do `redis.Client` SHALL ser seguros para uso concorrente.

#### Scenario: Teste com race detector
- **WHEN** `go test -race ./redis/...` é executado
- **THEN** nenhuma condição de corrida SHALL ser reportada

### Requirement: Error Handling Sem Panic
O sistema SHALL NOT usar `panic` ou `log.Fatal`. Todas as falhas recuperáveis SHALL retornar `error`.

#### Scenario: Falha de conexão
- **WHEN** `redis.New(ctx, cfg, obs)` falha devido a endereço inválido
- **THEN** o sistema SHALL retornar um `error` descritivo; nenhum `panic` SHALL ocorrer
