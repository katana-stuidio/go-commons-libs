# Proposal: fix-docs-and-license

## Why

Três problemas de documentação/governança (achados 🟠 altos — `analise-codigo.html`,
seções 2 e 10): **(1)** o exemplo do adaptador no `README.md:146` ignora o `error`
retornado por `goobservability.New` — não compila como escrito, justamente o exemplo
que um novo usuário copia primeiro; **(2)** o README declara licença MIT mas **não
existe arquivo `LICENSE`** na raiz — sem ele, legalmente o código não está licenciado;
**(3)** `RELEASE_NOTES.md:39` afirma que o `atomicBool` customizado foi substituído
por `sync/atomic.Bool`, mas ele continua em `clickhouse/clickhouse.go:225-240` —
release notes imprecisas.

## What Changes

- **README.md:** corrigir o exemplo do adaptador para `obs, err := goobservability.New(...)`
  com tratamento de erro; adicionar menção ao diretório `examples/` (5 exemplos
  executáveis não documentados).
- **LICENSE:** novo arquivo na raiz com o texto padrão MIT (copyright katana-studio).
- **RELEASE_NOTES.md:** corrigir a afirmação sobre `atomicBool` para refletir a
  realidade (substituído no `nats`; ainda presente no `clickhouse` — limpeza
  planejada no change `standardize-lifecycle`).

## Capabilities

### New Capabilities

(nenhuma)

### Modified Capabilities

- `adapter`: nova requirement exigindo que a assinatura real do construtor
  (`New(cfg) (observability.Observability, error)`) esteja refletida na documentação
  e exemplos do repositório.

## Non-goals

- **Não** criar `CONTRIBUTING.md`, `SECURITY.md` ou `CHANGELOG.md` (Onda 3,
  change `improve-ci`/governança).
- **Não** remover o `atomicBool` do clickhouse (Onda 2, `standardize-lifecycle`) —
  aqui apenas corrigimos o registro histórico.
- **Não** reescrever o README (estrutura atual é boa; só correções pontuais).

## Impact

- **Arquivos:** `README.md`, `LICENSE` (novo), `RELEASE_NOTES.md`.
- **Código:** nenhum.
- **Specs:** delta ADDED em `adapter`.
