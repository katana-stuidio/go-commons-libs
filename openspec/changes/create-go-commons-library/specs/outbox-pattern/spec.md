## POSTPONED Requirements

### Requirement: Worker de Leitura da Tabela Outbox
**Status:** Postponed to v0.2.0+
O sistema MAY fornecer um worker que periodicamente consulta a tabela `outbox` no PostgreSQL e publica os eventos no NATS JetStream.

#### Scenario: Não aplicável no v0.1.0
- **WHEN** o usuário importa `go-commons-libs` v0.1.0
- **THEN** nenhum pacote `outbox` SHALL estar disponível

### Requirement: Transação Atômica entre Postgres e Outbox
**Status:** Postponed to v0.2.0+
O sistema MAY garantir que a inserção do dado de negócio e do evento outbox ocorram na mesma transação SQL.

## Reason

O Outbox Pattern é um padrão de **arquitetura de aplicação**, não uma primitiva de infraestrutura. Sua implementação correta requer:
- Gerenciamento de schema da tabela `outbox` (migrations)
- Polling worker com locking para evitar concorrência
- Semântica de at-least-once delivery
- Idempotência no lado do consumidor (fora do escopo desta biblioteca)
- Dead-letter queue (DLQ) para mensagens permanentemente falhas
- Monitoramento operacional (lag, throughput)

Esses requisitos fogem do escopo de uma biblioteca de infraestrutura v0.1.0. Será revisitado como módulo separado (`outbox/`) que depende explicitamente de `postgres/` + `nats/` quando o ecossistema estiver maduro.

## Migration

Serviços que precisam de Outbox no curto prazo devem implementar o padrão diretamente na aplicação, usando os pacotes `postgres/` e `nats/` desta biblioteca como building blocks.
