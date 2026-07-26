# Delta Spec: clickhouse-connector (harden-clickhouse-config)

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

## ADDED Requirements

### Requirement: Conexão Segura
O sistema SHALL permitir autenticação por usuário/senha e transporte TLS na conexão com o ClickHouse, em paridade de postura com os conectores `nats` e `redis`. A montagem das opções de conexão (`*clickhouse.Options`) SHALL ser isolada em função interna pura, testável sem servidor. A lib SHALL NOT logar credenciais e SHALL documentar que plaintext sem senha é adequado apenas para desenvolvimento local.

#### Scenario: Opções montadas fielmente
- **WHEN** uma `Config` com `Username`, `Password`, `TLSConfig` e `DialTimeout` é convertida em opções do driver
- **THEN** os valores SHALL ser repassados sem alteração às opções correspondentes do `clickhouse-go`

#### Scenario: Dial timeout respeitado
- **WHEN** `New` é chamado contra um endereço inalcançável com `DialTimeout` configurado
- **THEN** o erro SHALL ocorrer em tempo compatível com o timeout, sem bloqueio indefinido
