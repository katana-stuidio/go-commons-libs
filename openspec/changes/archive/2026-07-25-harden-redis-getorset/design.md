# Design: harden-redis-getorset

## Context

Cache-aside clássico: GET → miss → factory → SET. O gargalo é o miss sob
concorrência. Análise de alternativas já feita com o usuário: singleflight local
(protege o caso comum — muitas goroutines no mesmo processo) sem a complexidade de
lock distribuído.

## Goals / Non-Goals

**Goals:** uma execução de factory por chave por processo; factory cancelável via
ctx; observabilidade do compartilhamento. **Non-Goals:** lock distribuído; demais
achados do módulo.

## Decisions

### D1 — `singleflight.Group` por Client, chave = cache key
```go
val, err, shared := c.sfGroup.Do(key, func() (any, error) {
    // re-GET dentro do flight (outra goroutine pode ter populado), factory, SET
})
```
O re-GET dentro do flight evita executar a factory quando outra goroutine acabou de
popular a chave entre o GET inicial e a entrada no flight.
- **Alternativa:** `SET NX` + polling. Rejeitada — polling introduz latência e
  complexidade; singleflight resolve o caso dominante (mesmo processo) com stdlib-adjacent
  (`x/sync`).

### D2 — BREAKING na factory: `func(ctx context.Context) (string, error)`
Cancelamento e propagação de trace. Momento ideal (zero consumidores). O ctx passado
é o enriquecido pelo span de `GetOrSet`.

### D3 — Telemetria do compartilhamento
`shared` do singleflight vira atributo `cache.shared` na métrica de duração do miss —
visibilidade de quanto tráfego foi economizado.

### D4 — Erros da factory não são cacheados nem compartilhados além do flight
Comportamento natural do singleflight: todos do flight recebem o mesmo erro; a
próxima chamada tenta de novo. Documentado.

## Risks / Trade-offs

- [Factory lenta bloqueia todas as goroutines do flight] → inerente ao padrão e
  desejado (é a proteção); caller deve usar ctx com timeout.
- [Herd multi-instância persiste] → documentado; mitigação futura via lock
  distribuído se houver demanda real.
- [Breaking na assinatura] → aceito explicitamente pelo usuário (janela pré-produção);
  único caller conhecido atualizado no change.
