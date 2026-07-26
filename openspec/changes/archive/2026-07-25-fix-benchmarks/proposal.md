# Proposal: fix-benchmarks

## Why

Os benchmarks do repositório **nunca executam**: apontam para servidores inexistentes
(`localhost:1`, DSN `postgres://localhost:1/nonexistent`), então `New` sempre falha e
`b.Skip` dispara em qualquer ambiente — inclusive CI (achado 🟠 alto —
`analise-codigo.html`, seções 2, 4 e 6). Pior: `BenchmarkQueryContext` do postgres
**vaza `*sql.Rows`** (nunca chama `rows.Close()`), esgotando o pool após
`MaxOpenConns` iterações e bloqueando indefinidamente (achado 🔴 crítico —
`postgres/bench_test.go:34-37`). Nenhum benchmark usa `b.ReportAllocs()`.

O módulo clickhouse já foi corrigido no change `fix-clickhouse-flush` (env
`CLICKHOUSE_ADDR` + dados reais); este change estende o mesmo padrão aos demais.

## What Changes

- **postgres/bench_test.go:** fechar `rows` em `BenchmarkQueryContext` (fix crítico);
  DSN via env `POSTGRES_DSN` (mesmo nome do CI) com `b.Skip` quando ausente;
  `b.ReportAllocs()` em todos os benchmarks.
- **redis/bench_test.go:** endereço via env `REDIS_ADDR` com skip quando ausente;
  `b.ReportAllocs()`.
- **nats/bench_test.go:** URL via env `NATS_URL` com skip quando ausente;
  `b.ReportAllocs()`.
- Documentar no `AGENTS.md` (seção 3) o padrão: benchmark lê o mesmo env do CI e
  dá skip quando ausente — benchmarks executáveis localmente e em CI sem custo extra.

## Capabilities

### New Capabilities

(nenhuma)

### Modified Capabilities

- `postgres-connector`: nova requirement "Benchmarks Executáveis" (benchmarks com
  endereço via env, skip documentado, recursos fechados, `ReportAllocs`).
- `redis-connector`: idem.
- `nats-connector`: idem.

## Non-goals

- **Não** migrar benchmarks para testcontainers (subir container por benchmark é
  pesado; env + skip atende local e CI).
- **Não** adicionar job de benchmark ao CI nem comparação com benchstat (futuro,
  se necessário).
- **Não** tocar nos benchmarks do clickhouse (já corrigidos em `fix-clickhouse-flush`).

## Impact

- **Código:** `postgres/bench_test.go`, `redis/bench_test.go`, `nats/bench_test.go`,
  `AGENTS.md` (uma linha de convenção).
- **API pública:** nenhuma (apenas arquivos `_test.go`).
- **Specs:** delta ADDED em 3 specs de conectores.
