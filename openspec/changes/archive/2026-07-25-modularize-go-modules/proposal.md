# Proposal: modularize-go-modules

## Why

O princípio nº 1 do projeto é a modularidade à la carte (usuário importa só o
conector que precisa). A análise levantou a dúvida se um **módulo Go único** entrega
esse princípio, já que `go.mod` lista todas as dependências de todos os conectores
(testcontainers, sqlite3-CGO etc. como requires diretos — achado 🟡 médio,
`analise-codigo.html`, seção 9). Era preciso avaliar formalmente: módulo único vs
multi-módulo (go.mod por conector) vs meio-termo (extrair sqlite).

## What Changes

**Decisão (aprovada pelo usuário): manter módulo Go único.** Com *module graph
pruning* (Go ≥1.17), o consumidor só baixa/compila as dependências dos pacotes que
importa — o pruning já entrega o isolamento prático do à la carte. Multi-módulo foi
rejeitado neste momento: multiplicaria tags/releases (N tags por versão + cascata de
versões com o módulo `observability`, do qual todos os conectores dependem) e a
complexidade de CI/release para uma lib 0.x. Extração do sqlite foi rejeitada como
custo sem benefício prático (CGO só compila se o pacote `sqlite` for importado).

Deliverables (documentação da decisão):

- README: seção explicando o modelo de módulo único + pruning (o que um consumidor
  de cada conector realmente puxa).
- AGENTS.md: convenção registrando a decisão e o gatilho de revisão (v1.0 ou demanda
  real de versionamento independente).
- Nova capability spec `modularity` formalizando: módulo único, independência entre
  conectores (sem imports cruzados), dependência permitida apenas ao pacote
  `observability`.

## Capabilities

### New Capabilities

- `modularity`: modelo de módulo único com isolamento prático via pruning;
  independência entre conectores; critério de revisão da decisão.

### Modified Capabilities

(nenhuma)

## Non-goals

- **Não** criar go.work nem go.mod por conector.
- **Não** extrair o helper sqlite para módulo separado ou `internal/`.
- **Não** remover dependências test-only do go.mod (impossível em módulo único —
  Go não tem test-scoped deps; mitigado pelo pruning).

## Impact

- **Arquivos:** `README.md`, `AGENTS.md`, nova spec `modularity`.
- **Código/go.mod:** nenhuma mudança.
