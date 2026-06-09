## ADDED Requirements

### Requirement: Constructor Contract
O sistema SHALL expor um construtor público com assinatura padronizada que aceite contexto, configuração e observabilidade.

#### Scenario: Construtor padrão
- **WHEN** o usuário chama `nats.New(ctx, nats.Config{URL: "..."}, obs)`
- **THEN** o sistema SHALL retornar um `*nats.Client` ou erro; o parâmetro `obs` SHALL ser do tipo `observability.Observability`

### Requirement: Configuração NATS
O sistema SHALL definir `nats.Config` como struct pública com os seguintes campos iniciais:
- `URL string` — endpoint do servidor NATS (ex: `nats://localhost:4222`)
- `MaxRetries int` — retry nativo do JetStream para publicações (default: 3)
- `RetryWait time.Duration` — intervalo entre retries (default: 1s)

Campos adicionais podem ser adicionados em releases futuras sem breaking changes desde que documentados.

#### Scenario: Configuração mínima
- **WHEN** o usuário cria `nats.Config{URL: "nats://localhost:4222"}`
- **THEN** o construtor SHALL aceitar a configuração e aplicar defaults para campos omitidos

### Requirement: Wrapper NATS JetStream com Conexão Persistente
O sistema SHALL gerenciar uma conexão NATS persistente e expor métodos para publicação e assinatura em JetStream.

#### Scenario: Publicação em stream
- **WHEN** o usuário chama `Publish(ctx, subject, payload)`
- **THEN** a mensagem SHALL ser publicada no JetStream usando retry nativo do cliente NATS

#### Scenario: Assinatura em stream
- **WHEN** o usuário chama `Subscribe(subject, handler)`
- **THEN** o handler SHALL ser invocado para cada mensagem recebida; o ack SHALL ser responsabilidade do handler (manual) ou configurável no setup da assinatura

### Requirement: Retry Nativo do JetStream
O sistema SHALL utilizar o mecanismo de retry nativo do NATS JetStream (`RetryAttempts`, `RetryWait`). Não SHALL haver retry customizado com backoff exponencial na camada de wrapper.

#### Scenario: Falha de publicação
- **WHEN** uma publicação falha por erro transitório de rede
- **THEN** o cliente NATS JetStream SHALL reattemptar conforme sua configuração nativa

#### Scenario: Sem retry customizado
- **WHEN** o usuário inspeciona o código do wrapper
- **THEN** ele SHALL NOT encontrar lógica de retry customizada; toda a resiliência de publish provém do cliente NATS

### Requirement: Telemetria via Interfaces Plugáveis
O sistema SHALL instrumentar publicações e assinaturas com spans e métricas usando as interfaces públicas de observabilidade.

#### Scenario: Span de publicação
- **WHEN** uma mensagem é publicada
- **THEN** um span SHALL ser criado com subject, tamanho do payload e resultado; métrica `mq_publish_duration_ms` SHALL ser emitida

### Requirement: Concorrência e Race Safety
O sistema SHALL ser livre de condições de corrida. Todos os métodos públicos do `nats.Client` SHALL ser seguros para uso concorrente.

#### Scenario: Teste com race detector
- **WHEN** `go test -race ./nats/...` é executado
- **THEN** nenhuma condição de corrida SHALL ser reportada

### Requirement: Shutdown Idempotente e Sem Bloqueio
O sistema SHALL expor `Shutdown(ctx)` que encerra a conexão NATS de forma segura, respeitando deadlines e sendo idempotente.

#### Scenario: Shutdown com deadline
- **WHEN** `Shutdown(ctx)` é chamado com um contexto que possui deadline
- **THEN** a operação SHALL respeitar o deadline e retornar erro se excedido

#### Scenario: Shutdown idempotente
- **WHEN** `Shutdown(ctx)` é chamado duas vezes consecutivas
- **THEN** a segunda chamada SHALL retornar sem erro e sem bloquear

### Requirement: Error Handling Sem Panic
O sistema SHALL NOT usar `panic` ou `log.Fatal`. Todas as falhas recuperáveis SHALL retornar `error`.

#### Scenario: Falha de conexão
- **WHEN** `nats.New(ctx, cfg, obs)` falha devido a URL inválida
- **THEN** o sistema SHALL retornar um `error` descritivo; nenhum `panic` SHALL ocorrer
