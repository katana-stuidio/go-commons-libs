# sqlite-helper Specification

## Purpose

Test-only SQLite helper providing in-memory databases for fast unit tests. Not a production connector.

## Requirements

### Requirement: Constructor Contract
O sistema SHALL expor um construtor público para criação de instâncias SQLite em memória, destinadas exclusivamente a testes unitários. Cada instância SHALL representar exatamente um banco de dados consistente durante todo o seu ciclo de vida, independente de uso concorrente: o pool de conexões SHALL ser limitado a 1 conexão (`SetMaxOpenConns(1)`), pois com `:memory:` cada conexão criaria um banco distinto.

#### Scenario: Construtor padrão
- **WHEN** o usuário chama `sqlite.NewInMemory()`
- **THEN** o sistema SHALL retornar uma conexão `*sqlx.DB` funcional usando SQLite em memória

#### Scenario: Consistência sob concorrência
- **WHEN** múltiplas goroutines executam writes e reads concorrentes na mesma instância
- **THEN** todas as operações SHALL enxergar o mesmo banco e nenhum erro `no such table` SHALL ocorrer

#### Scenario: Isolamento entre instâncias
- **WHEN** duas instâncias `NewInMemory` são criadas
- **THEN** dados escritos em uma SHALL NOT ser visíveis na outra

### Requirement: Uso Exclusivo em Testes
O sistema SHALL NOT expor funcionalidades de SQLite além do necessário para testes unitários rápidos. O pacote `sqlite/` é um helper de teste, não um conector de produção.

#### Scenario: Ausência de telemetria obrigatória
- **WHEN** o usuário usa `sqlite.NewInMemory()`
- **THEN** nenhuma observabilidade plugável é necessária; o helper SHALL retornar um `*sqlx.DB` puro

#### Scenario: Isolamento do pacote postgres
- **WHEN** o pacote `postgres/` é importado em produção
- **THEN** o driver SQLite SHALL NOT ser carregado como dependência transitória
