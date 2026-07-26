# clickhouse-connector Specification

## Purpose
Conector ClickHouse para armazenamento analítico de eventos genéricos (timestamp, name, payload JSON) com inserção em lote via buffer interno, flush automático por contagem/intervalo e telemetria plugável. Módulo independente e autocontido (princípio à la carte): consumidores que só precisam de ClickHouse não recebem código de outros conectores.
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
- `Table string` — nome da tabela de destino dos eventos (default: `analytics_events`)
- `AutoCreateTable bool` — quando `true`, executa o DDL de criação da tabela genérica no construtor (default: `false`)
- `MaxBufferEvents int` — teto de eventos retidos no buffer em caso de falhas sucessivas de flush (default: 10 × `BatchSize`)
- `OnFlushError func(error)` — hook opcional invocado quando um flush em background falha (default: nil, erro descartado)
- `Username string` — usuário de autenticação (default: `default`)
- `Password string` — senha de autenticação (default: vazio)
- `TLSConfig *tls.Config` — configuração TLS injetada pelo caller (default: nil = plaintext); a lib SHALL NOT habilitar `InsecureSkipVerify` por conta própria
- `DialTimeout time.Duration` — timeout de estabelecimento de conexão (default: 5s)

Campos adicionais podem ser adicionados em releases futuras sem breaking changes desde que documentados.

#### Scenario: Configuração mínima
- **WHEN** o usuário cria `clickhouse.Config{Addr: "localhost:9000"}`
- **THEN** o construtor SHALL aceitar a configuração e aplicar defaults para campos omitidos

#### Scenario: Tabela customizada
- **WHEN** o usuário cria `clickhouse.Config{Addr: "...", Table: "meus_eventos"}`
- **THEN** todos os INSERTs SHALL ser direcionados à tabela `meus_eventos`

#### Scenario: Criação automática de tabela
- **WHEN** o usuário cria `clickhouse.Config{Addr: "...", AutoCreateTable: true}` e a tabela não existe
- **THEN** o construtor SHALL executar o DDL `CREATE TABLE IF NOT EXISTS` com o schema genérico antes de retornar

#### Scenario: Credenciais explícitas
- **WHEN** o usuário configura `Username` e `Password` válidos contra um servidor que exige autenticação
- **THEN** a conexão SHALL ser estabelecida com sucesso; credenciais inválidas SHALL falhar o `New` com erro descritivo

#### Scenario: Conexão TLS
- **WHEN** o usuário fornece um `TLSConfig` e o servidor suporta TLS
- **THEN** a conexão SHALL ser estabelecida sobre canal TLS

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

O INSERT SHALL usar a API de batch do driver (`PrepareBatch`/`Append`/`Send`) na tabela configurada, com o schema genérico: coluna `timestamp` (`DateTime64(3)`), coluna `name` (`String`) e coluna `payload` (`String` contendo o JSON serializado de `Event.Payload`).

Em caso de falha no INSERT, o batch SHALL ser recolocado no início do buffer para nova tentativa no próximo ciclo de flush, respeitando o teto `MaxBufferEvents`; eventos excedentes (mais antigos) SHALL ser descartados com emissão da métrica `analytics_events_dropped`.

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

#### Scenario: Dados persistidos legíveis
- **WHEN** um flush é executado com sucesso
- **THEN** os eventos SHALL ser recuperáveis via `SELECT` na tabela configurada com timestamp, name e payload JSON íntegros

#### Scenario: Falha no INSERT requeueia o batch
- **WHEN** o `INSERT` falha (ex.: conexão perdida)
- **THEN** os eventos do batch SHALL retornar ao buffer e o erro SHALL ser retornado ao caller do `Flush` síncrono

#### Scenario: Buffer excede o teto
- **WHEN** falhas sucessivas fazem o buffer exceder `MaxBufferEvents`
- **THEN** os eventos mais antigos SHALL ser descartados e a métrica `analytics_events_dropped` SHALL ser emitida com a quantidade descartada

#### Scenario: Flush em background com erro
- **WHEN** um flush disparado pelo ticker falha
- **THEN** o hook `Config.OnFlushError` SHALL ser invocado com o erro, se configurado; o flush em background SHALL usar contexto com timeout derivado de `FlushInterval`

### Requirement: Erros Sentinel do Store
O sistema SHALL exportar o erro sentinel `clickhouse.ErrClosed`, retornado (com wrap compatível com `errors.Is`) por `RecordEvent` e `Flush` quando o store já foi encerrado via `Shutdown`.

#### Scenario: RecordEvent após shutdown
- **WHEN** `RecordEvent` é chamado após `Shutdown`
- **THEN** o erro retornado SHALL satisfazer `errors.Is(err, clickhouse.ErrClosed)`

#### Scenario: Flush após shutdown
- **WHEN** `Flush` é chamado após `Shutdown`
- **THEN** o erro retornado SHALL satisfazer `errors.Is(err, clickhouse.ErrClosed)`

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

#### Scenario: HealthCheck em Store zero-value
- **WHEN** `HealthCheck(ctx)` é chamado em um `Store` não inicializado (zero-value)
- **THEN** o método SHALL retornar um erro descritivo; nenhum panic SHALL ocorrer

### Requirement: Error Handling Sem Panic
O sistema SHALL NOT usar `panic` ou `log.Fatal`. Todas as falhas recuperáveis SHALL retornar `error`.

#### Scenario: Falha de conexão
- **WHEN** `clickhouse.New(ctx, cfg, obs)` falha devido a endereço inválido
- **THEN** o sistema SHALL retornar um `error` descritivo; nenhum `panic` SHALL ocorrer

### Requirement: Conexão Segura
O sistema SHALL permitir autenticação por usuário/senha e transporte TLS na conexão com o ClickHouse, em paridade de postura com os conectores `nats` e `redis`. A montagem das opções de conexão (`*clickhouse.Options`) SHALL ser isolada em função interna pura, testável sem servidor. A lib SHALL NOT logar credenciais e SHALL documentar que plaintext sem senha é adequado apenas para desenvolvimento local.

#### Scenario: Opções montadas fielmente
- **WHEN** uma `Config` com `Username`, `Password`, `TLSConfig` e `DialTimeout` é convertida em opções do driver
- **THEN** os valores SHALL ser repassados sem alteração às opções correspondentes do `clickhouse-go`

#### Scenario: Dial timeout respeitado
- **WHEN** `New` é chamado contra um endereço inalcançável com `DialTimeout` configurado
- **THEN** o erro SHALL ocorrer em tempo compatível com o timeout, sem bloqueio indefinido
