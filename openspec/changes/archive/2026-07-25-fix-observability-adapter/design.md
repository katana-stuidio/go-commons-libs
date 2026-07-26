# Design: fix-observability-adapter

## Context

A lib externa `go-observability` v0.1.0 já expõe `Shutdown(ctx)` — a limitação do
adaptador era de fiação, não de capacidade. A janela pré-produção permite quebrar a
assinatura de `New` uma única vez para entregar o contrato definitivo, em linha com
o lifecycle padronizado dos conectores (`standardize-lifecycle`).

## Goals / Non-Goals

**Goals:** flush garantido no encerramento; zero panics com dependências nil;
spans marcados como erro nos backends; contrato alinhado a `Shutdown(ctx)` idempotente.

**Non-Goals:** mudanças na interface `observability.Meter`; cache bounded; teste
confuso de atributos (Onda 3).

## Decisions

### D1 — `*Adapter` com `observability.Observability` embutido, em vez de 3 retornos
```go
type Adapter struct {
    observability.Observability
    shutdownOnce sync.Once
    shutdown     func(ctx context.Context) error
}
func New(cfg Config) (*Adapter, error)
func (a *Adapter) Shutdown(ctx context.Context) error // idempotente
```
Embedding preserva o uso atual (`adapter.Tracer`, `adapter.Meter`, e passa-se
`adapter.Observability` aos conectores). `Shutdown` delega ao
`goobs.Observability.Shutdown` capturado no construtor; idempotência local via
`sync.Once` (o subjacente também é, mas não dependemos disso).
- **Alternativa:** `(obs, shutdownFn, err)` — três retornos é estranho e fácil de
  ignorar o segundo. Rejeitada.
- **Alternativa:** manter `New` e adicionar `NewWithShutdown`. Rejeitada — dois
  construtores para sempre; breaking agora é grátis.

### D2 — Nil-guard no adapterLogger: no-op, não panic
Métodos checam `l.log == nil` e retornam. Filosofia idêntica às guardas tipadas de
tracer/meter já existentes no arquivo. Custo: um branch por log — irrelevante.

### D3 — RecordError + SetStatus(codes.Error)
Semântica OTel correta: `RecordError` anexa o evento `exception`; `SetStatus` é o
que backends usam para sinalizar falha. `err.Error()` como descrição do status.

### D4 — `observability.NoopSpan` compartilhado
Mesma limpeza feita no clickhouse; remove o tipo local.

## Risks / Trade-offs

- [Breaking em `New`] → migração mecânica documentada; único uso interno
  (example + README) atualizado no change.
- [Shutdown do logger (Sync) não é chamado] → `goobs.Shutdown` gerencia o ciclo de
  vida interno (inclui logger se aplicável); se não incluir, documentamos.
