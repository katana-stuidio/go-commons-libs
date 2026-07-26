# Design: fix-benchmarks

## Context

Benchmarks existem em 4 pacotes; 3 deles (postgres, redis, nats) nunca rodam por
apontarem para endereços garantidamente inalcançáveis. O CI já define os nomes de
variáveis de ambiente canônicos (`POSTGRES_DSN`, `REDIS_ADDR`, `NATS_URL`,
`CLICKHOUSE_ADDR`) no job de integração — reutilizá-los mantém uma única convenção.

## Goals / Non-Goals

**Goals:** benchmarks executáveis quando o serviço está disponível; skip limpo quando
não está; zero vazamento de recursos; alocações reportadas.

**Non-Goals:** testcontainers em benchmarks; CI de benchmark; clickhouse (já feito).

## Decisions

### D1 — Env vars do CI como fonte de endereço, em vez de testcontainers
`os.Getenv("POSTGRES_DSN")` etc.; vazio → `b.Skip("set POSTGRES_DSN to run")`.
Subir um container por benchmark distorce medições (startup no caminho) e não roda
em `go test -bench` rápido. Env é o padrão já usado pelo CI e pelo change anterior.

### D2 — Fix do vazamento de rows
`rows, err := db.QueryContext(...); if err == nil { rows.Close() }` dentro do loop.
O erro é ignorado propositalmente (benchmark mede caminho feliz; servidor down → skip
na construção).

### D3 — `b.ReportAllocs()` em todos
Custo zero, informação permanente. `b.ResetTimer()` após o setup, já existente.

## Risks / Trade-offs

- [Benchmark rodando contra servidor compartilhado mede ruído de rede] → aceito;
  benchmarks de lib de conectores são smoke de throughput, não micro-otimização.
