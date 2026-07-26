# Proposal: harden-redis-getorset

## Why

`GetOrSet` é vulnerável a **cache stampede** (thundering herd): num miss, N
goroutines concorrentes executam `factory()` simultaneamente e todas fazem `SET`
(`redis/redis.go:75-102`). Para um helper de cache-aside, esse é exatamente o cenário
que ele deveria mitigar (achado 🟠 alto — `analise-codigo.html`, seção 4). Agravante:
a `factory` não recebe `context.Context` — não é cancelável nem herda o trace
(achado 🟡 médio). A janela sem consumidores em produção permite corrigir a
assinatura agora (**breaking** aceito).

## What Changes

- **Deduplicação de miss por processo:** `golang.org/x/sync/singleflight` — num miss,
  apenas uma goroutine executa factory+SET por chave; as demais aguardam e recebem o
  mesmo resultado. `x/sync` já é dependência indireta (vira direta).
- **BREAKING — factory recebe ctx:** assinatura vira
  `factory func(ctx context.Context) (string, error)`. O único caller interno
  (`examples/redis-cache/main.go`) é atualizado no mesmo change.
- **Métrica:** nova label/atributo `shared=true` (ou contador
  `cache_singleflight_shared`) para misses compartilhados pelo singleflight.
- **Godoc:** documentar que a deduplicação é por processo (para herd distribuído
  multi-instância, o caller deve usar lock distribuído ou aceitar execuções
  redundantes) e que a factory deve respeitar o ctx.

## Capabilities

### New Capabilities

(nenhuma)

### Modified Capabilities

- `redis-connector`: nova requirement "Cache-Aside com Deduplicação de Miss"
  formalizando o contrato de `GetOrSet` (singleflight, factory com ctx, métricas).

## Non-goals

- **Não** implementar lock distribuído (`SET NX` + espera) para herd multi-instância
  — complexidade desproporcional ao momento; documentado como limitação.
- **Não** adicionar `Username`/ACL nem pool/timeouts à `Config` (achados médios —
  candidatos a change futuro).
- **Não** mudar o tratamento de erro de `Publish` nem o `MaxRetries <= 0 → 3`
  (achados médios — candidatos a change futuro de consistência do módulo).

## Impact

- **Código:** `redis/redis.go`, `redis/redis_test.go`,
  `redis/redis_integration_test.go`, `examples/redis-cache/main.go`, `go.mod`
  (`x/sync` direta).
- **API pública:** **BREAKING** na assinatura da factory de `GetOrSet`.
- **Specs:** delta ADDED em `redis-connector`.
