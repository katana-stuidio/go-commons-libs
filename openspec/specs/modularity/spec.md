# modularity Specification

## Purpose
Modelo de módulo Go único com isolamento de dependências via module graph pruning, garantindo o princípio à la carte: consumidores compilam apenas as dependências dos pacotes que importam. Conectores são independentes entre si.

## Requirements

### Requirement: Módulo Go Único com Isolamento via Pruning
O repositório SHALL ser publicado como um único módulo Go (`github.com/katana-studio/go-commons-libs`). O isolamento de dependências entre conectores SHALL ser garantido pelo module graph pruning (Go ≥ 1.17): consumidores SHALL baixar/compilar apenas as dependências dos pacotes que importam. A decisão de módulo único SHALL ser revisada apenas na v1.0 ou diante de demanda real de versionamento independente por conector.

#### Scenario: Consumidor de um único conector
- **WHEN** um consumidor importa apenas o pacote `postgres`
- **THEN** seu build SHALL NOT baixar nem compilar dependências exclusivas de outros conectores (clickhouse-go, nats.go, go-redis, sqlite3) nem dependências test-only (testcontainers, goleak)

### Requirement: Independência entre Conectores
Os pacotes conectores (`postgres`, `redis`, `nats`, `clickhouse`, `sqlite`) SHALL NOT importar uns aos outros. O único acoplamento permitido entre conectores é ao pacote `observability` (interfaces comuns). Nenhum change SHALL introduzir import cruzado entre conectores.

#### Scenario: Verificação de imports cruzados
- **WHEN** qualquer change é revisado
- **THEN** nenhum arquivo de produção de um conector SHALL importar outro conector (grep por imports cruzados retorna vazio)
