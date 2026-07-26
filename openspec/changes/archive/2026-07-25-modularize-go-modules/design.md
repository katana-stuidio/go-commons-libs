# Design: modularize-go-modules (ADR)

## Context

Avaliação arquitetural solicitada pelo roadmap (Onda 2). Dados levantados: com
module graph pruning, um consumidor que importa apenas `postgres` baixa/compila
apenas pgx+sqlx; `redis` → go-redis; `nats` → nats.go/nuid; `clickhouse` →
clickhouse-go; `observability` core → zero deps externas; adapter → otel +
go-observability. Dependências pesadas/test-only (testcontainers, goleak,
sqlite3-CGO) não entram no build de quem não importa os pacotes correspondentes.

## Goals / Non-Goals

**Goals:** decisão registrada com rationale (ADR), visível para consumidores e
agentes. **Non-Goals:** mudanças estruturais no repositório.

## Decisions

### D1 — Módulo único (escolhida)
O pruning entrega ~todo o isolamento prático; o custo residual é cosmético (o
módulo aparece inteiro no grafo de `go mod graph` do consumidor, sem download/build
das deps não importadas).

### D2 — Multi-módulo rejeitado agora (revisão na v1.0)
Multiplicador operacional: N tags por release (`postgres/vX`, `redis/vX`...),
cascata de versões com `observability` (dependência de todos os conectores), CI e
SDD mais complexos. Benefício marginal sobre o pruning não justifica para uma lib
0.x. **Gatilho de revisão:** v1.0, ou consumidor real precisando de ciclo de release
independente por conector, ou dependência pesada que o pruning não isole.

### D3 — Extração do sqlite rejeitada
`mattn/go-sqlite3` (CGO) só compila se o pacote `sqlite` for importado; helper é
test-only e o pacote é pequeno. Mover para `internal/` quebraria consumidores que o
usam em testes; módulo separado recria o problema do D2 em miniatura.

## Risks / Trade-offs

- [Consumidor em Go antigo (<1.17) sem pruning puxa tudo] → irrelevante: a lib
  exige Go 1.26.
- [Arquivo go.mod "feio" com deps de teste] → aceito; limitação conhecida do
  ecossistema Go (sem test-scoped deps).
