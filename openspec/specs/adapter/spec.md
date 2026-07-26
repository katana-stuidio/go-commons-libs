# adapter Specification

## Purpose
TBD - created by archiving change implement-go-observability-adapter. Update Purpose after archive.
## Requirements
### Requirement: Real Dependency Declaration
The root `go.mod` SHALL declare a tagged dependency on `github.com/katana-studio/go-observability`.

#### Scenario: Tagged version
- **WHEN** a developer inspects `go.mod`
- **THEN** they SHALL see `require github.com/katana-studio/go-observability v0.1.0` (or later tagged release)

### Requirement: Adapter Imports Real Library
The adapter package SHALL import `github.com/katana-studio/go-observability` and use its public API to construct telemetry implementations.

#### Scenario: Import verification
- **WHEN** a developer inspects `observability/adapters/goobservability/adapter.go`
- **THEN** they SHALL see a direct import of `github.com/katana-studio/go-observability`
- **AND** the `New()` function SHALL construct real implementations, not return `observability.NoOp()`

### Requirement: Logger Delegation
The adapter SHALL implement `observability.Logger` by delegating each method to the underlying `go-observability` logger. When the underlying logger is nil, the adapter logger SHALL be a safe no-op; no method SHALL panic.

#### Scenario: Info log delegation
- **WHEN** `adapterLogger.Info(ctx, "msg", attrs...)` is called
- **THEN** the call SHALL be forwarded to the real logger with mapped attributes

#### Scenario: Error log delegation
- **WHEN** `adapterLogger.Error(ctx, "msg", err, attrs...)` is called
- **THEN** the error SHALL be included in the forwarded call (either as a dedicated parameter or as an attribute)

#### Scenario: Nil underlying logger
- **WHEN** any logger method is called and the underlying logger is nil
- **THEN** the call SHALL be a no-op and no panic SHALL occur

### Requirement: Tracer and Span Delegation
The adapter SHALL implement `observability.Tracer` and `observability.Span` by delegating to the underlying `go-observability` tracer. `RecordError` SHALL both record the exception event and mark the span status as error (`SetStatus(codes.Error, ...)`) so OTel backends flag the span as failed.

#### Scenario: Start span
- **WHEN** `adapterTracer.Start(ctx, "operation")` is called
- **THEN** it SHALL return a context and an `observability.Span` that wraps the real underlying span

#### Scenario: Span lifecycle
- **WHEN** `span.End()`, `span.SetAttributes(...)`, or `span.RecordError(err)` is called on the adapter span
- **THEN** each call SHALL delegate to the corresponding method on the underlying span

#### Scenario: RecordError marks span as failed
- **WHEN** `span.RecordError(err)` is called with a non-nil error
- **THEN** the underlying span SHALL have status `codes.Error` with the error message as description, in addition to the recorded exception event

### Requirement: Meter Delegation
The adapter SHALL implement `observability.Meter` by delegating to the underlying `go-observability` meter.

#### Scenario: Record duration
- **WHEN** `adapterMeter.RecordDuration(ctx, "name", duration, attrs...)` is called
- **THEN** it SHALL record the duration in the underlying meter with mapped attributes

#### Scenario: Increment counter
- **WHEN** `adapterMeter.IncrementCounter(ctx, "name", attrs...)` is called
- **THEN** it SHALL increment the counter in the underlying meter with mapped attributes

### Requirement: Attribute Mapping
The adapter SHALL convert `observability.Attribute` values to the format expected by `go-observability`.

#### Scenario: Typed attributes
- **WHEN** attributes created by `observability.String()`, `observability.Int()`, `observability.Float64()`, or `observability.Bool()` are passed through the adapter
- **THEN** the type and value of each attribute SHALL be preserved in the underlying call

### Requirement: Integration Tests
The adapter SHALL have integration tests that prove delegation occurs, not just that the code does not panic.

#### Scenario: Logger integration test
- **WHEN** a test creates an adapter-backed `observability.Observability`
- **THEN** calling `Logger.Info` SHALL result in observable state change in the underlying `go-observability` implementation (e.g., captured log output, recorded span, incremented metric)

#### Scenario: Tracer integration test
- **WHEN** a test starts and ends a span through the adapter
- **THEN** the underlying tracer SHALL record the span with the correct name and attributes

#### Scenario: Meter integration test
- **WHEN** a test records a duration and increments a counter through the adapter
- **THEN** the underlying meter SHALL record the values

### Requirement: Preservation of Architectural Guarantees
The adapter implementation SHALL NOT use:
- reflection
- unsafe
- global mutable state
- singletons
- `log.Fatal` or `panic`

#### Scenario: Static analysis
- **WHEN** `go vet ./...` is run
- **THEN** no issues SHALL be reported for the adapter package

#### Scenario: Race detector
- **WHEN** `go test -race ./observability/adapters/...` is run
- **THEN** no races SHALL be reported


### Requirement: Documentação Fiel à Assinatura do Construtor
O construtor do adaptador SHALL ter assinatura `New(cfg Config) (*Adapter, error)`, onde `*Adapter` embute `observability.Observability` e expõe `Shutdown(ctx) error`. Toda documentação e exemplo do repositório (README, godoc, exemplos) SHALL refletir essa assinatura, incluindo o tratamento do `error` retornado e o `defer adapter.Shutdown(ctx)` — exemplos SHALL ser compiláveis como escritos.

#### Scenario: Exemplo do README compila
- **WHEN** um usuário copia o exemplo de uso do adaptador do README
- **THEN** o código SHALL ser compilável, incluindo a atribuição e checagem do `error` e o shutdown

#### Scenario: Assinatura documentada
- **WHEN** a assinatura de `New` muda em um change futuro
- **THEN** o mesmo change SHALL atualizar README e exemplos afetados

### Requirement: Lifecycle do Adaptador
O adaptador SHALL expor `Shutdown(ctx) error` idempotente que delega ao `Shutdown` da lib `go-observability`, garantindo flush de tracer e meter providers no encerramento do processo. Chamadas repetidas SHALL retornar sem efeitos adicionais.

#### Scenario: Flush no encerramento
- **WHEN** `Shutdown(ctx)` é chamado após o registro de spans e métricas
- **THEN** os providers SHALL ser flushed/encerrados via `go-observability.Shutdown`

#### Scenario: Shutdown idempotente
- **WHEN** `Shutdown(ctx)` é chamado duas vezes consecutivas
- **THEN** a segunda chamada SHALL retornar sem erro e sem bloquear
