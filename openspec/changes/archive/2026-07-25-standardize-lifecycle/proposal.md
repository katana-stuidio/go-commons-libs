# Proposal: standardize-lifecycle

## Why

O encerramento dos conectores é inconsistente: `postgres.Close()` e `redis.Close()`
sem ctx vs `nats.Drain+Shutdown(ctx)` e `clickhouse.Shutdown(ctx)` (achado 🟡 médio —
`analise-codigo.html`, seção 8). Além disso, o `clickhouse` ainda carrega dívidas
registradas como falsamente resolvidas nas RELEASE_NOTES: `atomicBool` customizado
com RWMutex (`clickhouse.go:225-240`), `noopSpan` privado duplicando
`observability.NoopSpan` (`clickhouse.go:219-223`), campo `close sync.Once`
sombreando o builtin (`clickhouse.go:66`) e `HealthCheck` com nil-deref panic em
`Store` zero-value (`clickhouse.go:197`). A janela sem consumidores permite
padronizar com **breaking** controlado.

## What Changes

- **BREAKING — lifecycle unificado `Shutdown(ctx) error` idempotente** nos 4
  conectores:
  - `postgres.DB.Shutdown(ctx)` substitui `Close()` (idempotente via `sync.Once`;
    fecha o pool; ctx por simetria de contrato).
  - `redis.Client.Shutdown(ctx)` substitui `Close()` (idem).
  - O método explícito `Close()` do redis (redundante com o embedding) é removido.
  - `nats` (já tem `Drain`+`Shutdown`) e `clickhouse` (já tem `Shutdown`) não mudam
    assinatura.
  - Exemplos (`examples/postgres-only`, `examples/redis-cache`) atualizados.
- **Limpeza clickhouse (dívida das RELEASE_NOTES):** `atomicBool` →
  `sync/atomic.Bool`; `noopSpan` privado → `observability.NoopSpan` compartilhado;
  campo `close` → `shutdownOnce`.
- **Fix clickhouse:** `HealthCheck` retorna erro descritivo (em vez de panic) em
  `Store` com conexão nil (zero-value).
- **AGENTS.md:** convenção de lifecycle atualizada (a convergência vira regra).

## Capabilities

### New Capabilities

(nenhuma)

### Modified Capabilities

- `postgres-connector`: nova requirement "Lifecycle Padronizado" (`Shutdown(ctx)`
  idempotente).
- `redis-connector`: idem.
- `clickhouse-connector`: a requirement "Shutdown Idempotente e Sem Bloqueio" ganha
  cenário de `HealthCheck` seguro em zero-value (sem panic).

## Non-goals

- **Não** adicionar `Shutdown` ao adaptador `goobservability` (change
  `fix-observability-adapter`, próximo).
- **Não** remover o embedding de `*sqlx.DB`/`*gr.Client` nem instrumentar métodos
  adicionais (avaliação futura com primeiro consumidor).
- **Não** mudar a semântica de `Drain` do nats.
- **Não** padronizar `HealthCheck` entre módulos além do fix de panic (semânticas
  de ctx divergentes são achado baixo — documentação apenas).

## Impact

- **Código:** `postgres/postgres.go`, `redis/redis.go`, `clickhouse/clickhouse.go`,
  testes dos 3 pacotes, `examples/postgres-only/main.go`,
  `examples/redis-cache/main.go`, `AGENTS.md`.
- **API pública:** **BREAKING** — `postgres.DB.Close` e `redis.Client.Close`
  explícitos removidos em favor de `Shutdown(ctx) error` (no redis, o `Close`
  promovido pelo embedding deixa de ser o contrato documentado).
- **Specs:** delta em 3 specs (2 ADDED, 1 MODIFIED).
