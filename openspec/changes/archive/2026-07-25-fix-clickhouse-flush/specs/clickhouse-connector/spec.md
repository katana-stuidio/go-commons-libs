# Delta Spec: clickhouse-connector (fix-clickhouse-flush)

## MODIFIED Requirements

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

## ADDED Requirements

### Requirement: Erros Sentinel do Store
O sistema SHALL exportar o erro sentinel `clickhouse.ErrClosed`, retornado (com wrap compatível com `errors.Is`) por `RecordEvent` e `Flush` quando o store já foi encerrado via `Shutdown`.

#### Scenario: RecordEvent após shutdown
- **WHEN** `RecordEvent` é chamado após `Shutdown`
- **THEN** o erro retornado SHALL satisfazer `errors.Is(err, clickhouse.ErrClosed)`

#### Scenario: Flush após shutdown
- **WHEN** `Flush` é chamado após `Shutdown`
- **THEN** o erro retornado SHALL satisfazer `errors.Is(err, clickhouse.ErrClosed)`
