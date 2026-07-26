# Proposal: fix-ghost-tests

## Why

Três testes **nunca falham** e um é falsa cobertura (achados 🟠/🟡 —
`analise-codigo.html`, seções 3, 6 e 8): **(1)** `TestHealthCheck_NoConnection`
(postgres) — se `New` falhar (cenário esperado), apenas `return`; se conectar, só
`t.Log`; **(2)** `TestDB_Shutdown` (postgres) — `return` silencioso se `New` falha,
teste passa sem testar nada; **(3)** `TestHealthCheck_NotConnected` (nats) — o nome
promete o oposto do que testa: conectando, apenas `t.Logf` no erro;
**(4)** `TestToOTelAttributes_UnknownType` (adapter) — o caso "custom type" nunca é
exercitado (o próprio comentário admite); só valida zero-value e um String normal.

A regra do AGENTS.md (Google Go Style Guide, item 8) proíbe teste que só loga no
caminho de erro esperado — estes são os violadores remanescentes.

## What Changes

- **postgres:** `TestHealthCheck_NoConnection` reescrito de forma determinística —
  `*DB` construído com `sqlx.Open` (lazy, sem dial) contra endereço inalcançável:
  `HealthCheck` DEVE retornar erro (assert). `TestDB_Shutdown` usa a mesma
  construção lazy: `Shutdown` DEVE retornar nil sem servidor.
- **nats:** `TestHealthCheck_NotConnected` reescrito contra `Client` zero-value:
  DEVE retornar `errors.Is(err, ErrNotConnected)` — determinístico, sem servidor.
- **adapter:** `TestToOTelAttributes_UnknownType` substituído por
  `TestToOTelAttributes_Fallback` table-driven honesto: zero-value (`nil` →
  `"<nil>"`) como único caminho externo para o branch `default` (campos de
  `Attribute` são não-exportados — documentado no teste); mesmo fallback coberto em
  `toLoggerFields`.

## Capabilities

### New Capabilities

(nenhuma)

### Modified Capabilities

- `postgres-connector`: ADDED requirement "Testes Determinísticos de Erro" (testes
  de caminho de erro devem falhar quando o comportamento quebra — sem skip/log).
- `nats-connector`: idem.
- `observability-core`: idem (regra transversal de qualidade de testes).

## Non-goals

- **Não** adicionar teste unitário de `startSpan` com fakes nem testes de
  concorrência multi-tenant (backlog médio — avaliar com primeiro consumidor).
- **Não** mexer nos 3 testes legados que dão skip sem servidor local (padrão
  documentado e aceito: skip explícito ≠ teste fantasma).

## Impact

- **Código:** `postgres/postgres_test.go`, `nats/nats_test.go`,
  `observability/adapters/goobservability/adapter_test.go`.
- **API pública:** nenhuma.
