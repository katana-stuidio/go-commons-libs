# postgres-connector Specification

## Purpose
TBD - created by archiving change fix-adoption-blockers. Update Purpose after archive.
## Requirements
### Requirement: Typed Instrumented Exec/Query
The `DB` type SHALL expose `ExecContext` returning `(sql.Result, error)` and `QueryContext`
returning `(*sql.Rows, error)` — the exact types of the embedded `*sqlx.DB` methods — while
preserving tracing and metrics instrumentation.

#### Scenario: Exec returns sql.Result
- **WHEN** a caller invokes `db.ExecContext(ctx, query, args...)`
- **THEN** the first return value SHALL be a `database/sql.Result`
- **AND** telemetry (span, duration metric) SHALL be recorded

#### Scenario: Query returns *sql.Rows
- **WHEN** a caller invokes `db.QueryContext(ctx, query, args...)`
- **THEN** the first return value SHALL be a `*database/sql.Rows`
- **AND** telemetry (span, duration metric) SHALL be recorded

### Requirement: Single Ping on Construction
`New` SHALL NOT perform a redundant `PingContext` after `sqlx.ConnectContext`, which already
verifies connectivity.

#### Scenario: One verification
- **WHEN** `New` is called with a valid DSN
- **THEN** connectivity SHALL be verified exactly once during construction

### Requirement: Generic Transaction-Scoped Session Variables
The package SHALL provide `WithSessionVars(ctx, vars, fn)` that opens a transaction, applies
each session variable with the parameterized `set_config($1, $2, true)` form (transaction-local),
invokes `fn` with the transaction, commits on success, and rolls back on error or panic.
The API SHALL be generic: it SHALL NOT prescribe variable names or couple to any application.

#### Scenario: Variables are transaction-local
- **WHEN** `WithSessionVars` sets variables and `fn` reads them via `current_setting`
- **THEN** the values SHALL be visible inside `fn`
- **AND** subsequent connections from the pool SHALL NOT observe the values

#### Scenario: Key validation
- **WHEN** `vars` contains a key that does not match a valid (optionally qualified) GUC identifier
- **THEN** `WithSessionVars` SHALL return an error before opening a transaction

#### Scenario: Rollback on panic
- **WHEN** `fn` panics
- **THEN** the transaction SHALL be rolled back
- **AND** the panic SHALL propagate to the caller

#### Scenario: Works with Row-Level Security
- **WHEN** a table has `FORCE ROW LEVEL SECURITY` and a policy using `current_setting('<key>', true)`
- **THEN** queries executed inside `WithSessionVars` with that key set SHALL be filtered by the policy


### Requirement: Benchmarks Executáveis
Os benchmarks do pacote SHALL ler o endereço do serviço da mesma variável de ambiente usada no CI (`POSTGRES_DSN`, `REDIS_ADDR` ou `NATS_URL`, conforme o conector) e SHALL dar `b.Skip` com mensagem clara quando a variável estiver ausente ou o serviço inalcançável. Todo benchmark SHALL chamar `b.ReportAllocs()` e SHALL NOT vazar recursos (rows, conexões, mensagens) durante o loop.

#### Scenario: Variável de ambiente ausente
- **WHEN** o benchmark é executado sem a variável de ambiente configurada
- **THEN** o benchmark SHALL ser pulado com `b.Skip` explicando qual variável configurar

#### Scenario: Benchmark executa com serviço disponível
- **WHEN** a variável de ambiente aponta para um serviço saudável
- **THEN** o benchmark SHALL executar todas as iterações sem esgotar o pool de conexões e reportando alocações

### Requirement: Lifecycle Padronizado
O conector SHALL expor `Shutdown(ctx context.Context) error` idempotente como contrato de encerramento, em substituição a `Close()`. Chamadas repetidas de `Shutdown` SHALL retornar sucesso sem efeitos adicionais. O ctx SHALL ser aceito por simetria de contrato entre os conectores (postgres, redis, nats, clickhouse); o godoc SHALL documentar o comportamento quando o ctx já está cancelado.

#### Scenario: Shutdown encerra o pool
- **WHEN** `Shutdown(ctx)` é chamado em um DB ativo
- **THEN** os recursos subjacentes SHALL ser liberados e operações subsequentes SHALL falhar

#### Scenario: Shutdown idempotente
- **WHEN** `Shutdown(ctx)` é chamado duas vezes consecutivas
- **THEN** a segunda chamada SHALL retornar sem erro e sem bloquear

### Requirement: Testes Determinísticos de Erro
Testes de caminho de erro do pacote SHALL ser determinísticos e capazes de falhar: proibido teste que apenas loga (`t.Log`) no caminho de erro esperado, retorna silenciosamente quando o setup falha, ou afirma cobertura de um branch que não é exercitado. Skip explícito por dependência externa ausente (ex.: `t.Skipf` sem Docker) é aceitável; falha silenciosa não é.

#### Scenario: Teste de erro falha na regressão
- **WHEN** o comportamento testado regride (ex.: `HealthCheck` passa a retornar nil sem conexão)
- **THEN** o teste correspondente SHALL falhar

#### Scenario: Sem retorno silencioso
- **WHEN** o setup de um teste unitário falha em ambiente válido
- **THEN** o teste SHALL falhar ou dar skip explícito — nunca passar silenciosamente
