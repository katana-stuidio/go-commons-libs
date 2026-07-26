# Design: standardize-lifecycle

## Context

`nats` e `clickhouse` já convergiram para `Shutdown(ctx) error` idempotente com
`sync.Once`. Postgres e redis têm `Close()` sem ctx — herança do `database/sql`/
go-redis embutidos. Uniformizar simplifica o uso à la carte (um único contrato para
lembrar) e permite shutdown com deadline em stacks que orquestram vários conectores.

## Goals / Non-Goals

**Goals:** um contrato `Shutdown(ctx) error` idempotente em todos os conectores;
eliminar a dívida registrada nas RELEASE_NOTES; zero panics em zero-value.

**Non-Goals:** adapter (outro change); remover embedding; semântica de HealthCheck.

## Decisions

### D1 — `Shutdown(ctx) error` substitui `Close()` (sem alias deprecado)
Janela pré-produção: alias deprecado só prolongaria a inconsistência. `Shutdown` é
idempotente (`sync.Once`) e fecha o pool/cliente subjacente. O ctx é aceito por
contrato (futuro: drain com deadline) mesmo que postgres/redis o usem apenas para
short-circuit se já cancelado.
- **Alternativa:** manter `Close()` deprecado. Rejeitada — dois contratos é pior que
  um breaking documentado.

### D2 — Redis: remover o `Close()` explícito
O método só delega ao embedded `*gr.Client`; removê-lo deixa claro que o contrato é
`Shutdown`. O `Close` promovido pelo embedding continua existindo tecnicamente, mas
fora do contrato documentado (embedding é decisão de API já consolidada).

### D3 — Clickhouse: `sync/atomic.Bool` + `observability.NoopSpan` + `shutdownOnce`
Substituições 1:1 mecânicas (o atomicBool com RWMutex tem a mesma semântica do
`atomic.Bool`; o noopSpan local é idêntico ao compartilhado usado pelo nats).
Corrige de fato o que as RELEASE_NOTES de v0.1.0 anunciaram.

### D4 — `HealthCheck` com guarda de nil
`if s.conn == nil { return errors.New("clickhouse: store not initialized") }` —
zero-value seguro, sem mudar semântica para stores inicializados.

## Risks / Trade-offs

- [Breaking em Close] → mitigado pela janela sem consumidores + migracao trivial
  (`defer db.Close()` → `defer db.Shutdown(ctx)`); documentado no commit e nas
  futuras release notes de v0.2.0.
- [`Shutdown` do postgres/redis ignorar ctx na prática] → aceito e documentado no
  godoc (simetria de contrato; fechamento local é rápido e não-bloqueante).
