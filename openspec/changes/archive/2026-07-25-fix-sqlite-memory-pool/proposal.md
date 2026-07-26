# Proposal: fix-sqlite-memory-pool

## Why

`sqlite.NewInMemory()` usa o DSN `:memory:` com o pool do `database/sql` — **cada
conexão nova do pool abre um banco em memória independente** (`sqlite/sqlite.go:14-15`).
Sob qualquer concorrência (ou reconexão de conexão idle), queries caem em bancos
diferentes e falham com `no such table` intermitente (achado 🟠 alto —
`analise-codigo.html`, seção 5). O comentário "Each call creates a distinct database"
está tecnicamente errado: cada **conexão** cria um banco distinto. O teste atual é
sequencial e nunca detecta isso; não há teste de concorrência nem de isolamento entre
instâncias.

## What Changes

- **Fix:** `db.SetMaxOpenConns(1)` em `NewInMemory` — uma única conexão = um único
  banco, determinístico sob qualquer padrão de uso. Comentário/godoc corrigido.
- **Testes:** (a) isolamento entre duas instâncias `NewInMemory`; (b) teste concorrente
  com goroutines paralelas fazendo writes/reads — que falharia sem o fix;
  (c) `db.Close()` com verificação de erro via `t.Cleanup`.

## Capabilities

### New Capabilities

(nenhuma)

### Modified Capabilities

- `sqlite-helper`: a requirement "Constructor Contract" passa a exigir banco único e
  consistente por instância sob uso concorrente (pool limitado a 1 conexão).

## Non-goals

- **Não** migrar para DSN `mode=memory&cache=shared` (shared cache tem locking por
  tabela e pode retornar `SQLITE_LOCKED` sob writes concorrentes — pior DX em testes).
- **Não** mover o pacote para `internal/` nem trocar o driver CGO por
  `modernc.org/sqlite` (decisão de módulo — change `modularize-go-modules`, Onda 2).
- **Não** adicionar `ctx` ao construtor (assinatura atual é suficiente para helper de
  teste; revisitar se a Onda 2 padronizar construtores).

## Impact

- **Código:** `sqlite/sqlite.go`, `sqlite/sqlite_test.go`.
- **API pública:** nenhuma mudança de assinatura; comportamento passa a ser o
  documentado (fix de bug).
- **Specs:** delta MODIFIED em `sqlite-helper`.
