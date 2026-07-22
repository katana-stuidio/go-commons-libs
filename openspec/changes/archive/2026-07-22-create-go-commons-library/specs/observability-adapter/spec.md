## ADDED Requirements

### Requirement: Interfaces Públicas de Observabilidade
O sistema SHALL definir interfaces públicas mínimas em `observability/` que permitam a instrumentação de pacotes core sem acoplamento a bibliotecas de observabilidade específicas.

#### Scenario: Interfaces exportadas
- **WHEN** um consumidor importa `github.com/katana-studio/go-commons-libs/observability`
- **THEN** ele SHALL ter acesso a `Logger`, `Tracer`, `Meter`, `Span`, `Attribute` e `Observability` (struct aggregadora)

#### Scenario: Implementação externa
- **WHEN** um consumidor externo implementa `observability.Logger` com sua própria biblioteca de logs
- **THEN** ele SHALL poder passar essa implementação para `postgres.New`, `redis.New`, `nats.New` e `clickhouse.New` sem importar pacotes internos

### Requirement: Attribute como Tipo Opaco
O sistema SHALL definir `Attribute` como um tipo opaco (opaque type) com construtores tipados. Não SHALL expor `struct{ Key string; Value any }` como API pública.

#### Scenario: Construtores de Attribute
- **WHEN** o usuário chama `observability.String("key", "value")`
- **THEN** o sistema SHALL retornar um `Attribute` que representa um par chave-valor string

#### Scenario: Tipos suportados
- **WHEN** o usuário chama `observability.Int("count", 42)`, `observability.Float64("latency", 1.5)` ou `observability.Bool("active", true)`
- **THEN** o sistema SHALL retornar `Attribute` tipados apropriadamente

#### Scenario: Uso em spans e logs
- **WHEN** o usuário passa `Attribute` para `Logger.Info` ou `Span.SetAttributes`
- **THEN** o tipo interno SHALL ser opaco; o consumidor não precisa conhecer a representação subjacente

### Requirement: Construtor Observability
O sistema SHALL fornecer `observability.New(logger, tracer, meter)` como mecanismo recomendado de construção da struct `Observability`.

#### Scenario: Construção via New
- **WHEN** o usuário chama `observability.New(myLogger, myTracer, myMeter)`
- **THEN** o sistema SHALL retornar uma `observability.Observability` válida

#### Scenario: Documentação de construção
- **WHEN** o usuário consulta a documentação do pacote
- **THEN** ele SHALL ser instruído a preferir `observability.New(...)` em vez de construir `observability.Observability{}` via literal de struct

### Requirement: Implementação NoOp
O sistema SHALL fornecer uma implementação no-op de `Observability` para uso em testes e cenários onde telemetria não é desejada.

#### Scenario: Uso em testes unitários
- **WHEN** o usuário chama `observability.NoOp()`
- **THEN** ele SHALL receber uma instância que satisfaz `Observability` sem gerar spans, métricas ou logs

### Requirement: Adaptador para go-observability
O sistema SHALL fornecer um pacote adaptador `observability/adapters/goobservability` que implemente as interfaces públicas usando `github.com/katana-studio/go-observability`.

#### Scenario: Integração com go-observability
- **WHEN** um serviço interno da Katana chama `goobservability.New(adapter.Config{...})`
- **THEN** o adaptador SHALL retornar um `observability.Observability` que delega para `go-observability`

#### Scenario: Isolamento de dependência
- **WHEN** um consumidor importa apenas `postgres/` e `observability/`
- **THEN** ele SHALL NOT depender de `go-observability` ou de suas dependências transitórias (Zap, OTel SDK, etc.)
