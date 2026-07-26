# Design: fix-sqlite-memory-pool

## Context

Com `database/sql`, `:memory:` cria um banco por **conexão**. O pool abre conexões
sob demanda (concorrência) e pode fechar/reabrir conexões idle — ambos os caminhos
quebram o banco. Helper é test-only, então throughput não importa; determinismo sim.

## Goals / Non-Goals

**Goals:** um `*sqlx.DB` = um banco, sempre; testes que provam concorrência e
isolamento. **Non-Goals:** mudar driver, mover pacote, mexer na assinatura.

## Decisions

### D1 — `SetMaxOpenConns(1)`, em vez de shared cache
Uma conexão serializa o acesso (irrelevante para testes) e elimina a classe inteira
do bug. Shared cache (`file:x?mode=memory&cache=shared`) manteria paralelismo mas
introduz locking de tabela (`SQLITE_LOCKED` em writes concorrentes) e depende de ao
menos uma conexão permanecer aberta — mais frágil, não mais capaz.

## Risks / Trade-offs

- [Testes massivamente paralelos ficam mais lentos (serialização)] → aceito; helper é
  para unit tests rápidos, contenda não é o cenário-alvo.
