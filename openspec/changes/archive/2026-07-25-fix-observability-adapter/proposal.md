# Proposal: fix-observability-adapter

## Why

Três problemas no adaptador `goobservability` (achados 🟠/🟡 — `analise-codigo.html`,
seções 2 e 8): **(1)** o adaptador **não expõe Shutdown** — spans/métricas do fim do
processo são perdidos, embora a lib externa `go-observability` já ofereça
`Observability.Shutdown(ctx)` (v0.1.0, `observability.go:116`) — basta ligar os
pontos; **(2)** `adapterLogger{log: o.Logger()}` **entra em panic de nil pointer** se
o logger subjacente for nil (`adapter.go:98`) — não há guarda como existe para
tracer/meter; **(3)** `RecordError` só registra o evento `exception` mas **não marca
o span como erro** via `SetStatus(codes.Error, ...)` (`adapter.go:160-163`) —
backends OTel não sinalizam falha. Bônus: há um `noopSpan` privado duplicando
`observability.NoopSpan` (`adapter.go:265-269`).

## What Changes

- **BREAKING — `New` retorna `*Adapter`:** `New(cfg) (*Adapter, error)`, onde
  `Adapter` embute `observability.Observability` (uso idêntico ao atual nos
  conectores) e expõe `Shutdown(ctx) error` **idempotente** (`sync.Once`) que delega
  ao `go-observability.Shutdown` — flush real de tracer/meter providers.
  README e `examples/full-observability` atualizados.
- **Fix nil-guard:** `adapterLogger` vira no-op seguro quando o logger subjacente é
  nil (mesma filosofia das guardas de tracer/meter).
- **Fix RecordError:** além de `span.RecordError(err)`, o adapter span chama
  `span.SetStatus(codes.Error, err.Error())`.
- **Limpeza:** `noopSpan` privado → `observability.NoopSpan` compartilhado; doc de
  "Known Limitations" do pacote atualizada (limitação de Shutdown removida).

## Capabilities

### New Capabilities

(nenhuma)

### Modified Capabilities

- `adapter`: MODIFIED "Logger Delegation" (nil-safe) e "Tracer and Span Delegation"
  (RecordError marca status Error); ADDED "Lifecycle do Adaptador" (`Shutdown(ctx)`
  idempotente com flush) e consolidação da assinatura `New(cfg) (*Adapter, error)` na
  requirement de documentação fiel.

## Non-goals

- **Não** limitar o crescimento do cache de instrumentos (limitação documentada —
  revisitar com demanda real).
- **Não** expor erros de criação de instrumento na interface `Meter` (mudança de
  interface do pacote `observability` — avaliação futura).
- **Não** corrigir o teste confuso `TestToOTelAttributes_UnknownType` (Onda 3,
  `fix-ghost-tests`).
- **Não** adicionar TLS/auth para `OTLPEndpoint` (depende da lib externa).

## Impact

- **Código:** `observability/adapters/goobservability/adapter.go`,
  `adapter_test.go`, `README.md`, `examples/full-observability/main.go`.
- **API pública:** **BREAKING** — `New` retorna `*Adapter` em vez de
  `observability.Observability`; migração trivial (`obs` → `adapter.Observability`
  ou uso do embutido; `defer adapter.Shutdown(ctx)`).
- **Specs:** delta em `adapter` (2 MODIFIED, 1 ADDED + MODIFIED da requirement de doc).
