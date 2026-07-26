# Design: fix-ghost-tests

## Context

Teste fantasma é pior que teste ausente: gera falsa confiança e cobertura de
mentira. A correção deve tornar cada teste **determinístico** (sem depender de
servidor local) e **capaz de falhar**.

## Goals / Non-Goals

**Goals:** zero testes que só logam; cada teste reescrito falha se o comportamento
regredir. **Non-Goals:** ampliar cobertura além dos 4 pontos; mexer em skips
legítimos.

## Decisions

### D1 — Construção lazy (`sqlx.Open`/`gr.NewClient`) para testes postgres
`sqlx.Open` não disca: permite construir um `*DB` apontando para endereço
inalcançável e afirmar que `HealthCheck` retorna erro e `Shutdown` retorna nil —
sem Docker, sem flake. (Mesmo padrão já usado no `TestShutdown_Idempotent` do
change `standardize-lifecycle`.)

### D2 — Zero-value `Client` para o nats
`HealthCheck` já tem o caminho `c.nc == nil → ErrNotConnected`; testá-lo
diretamente é o teste determinístico que o nome sempre prometeu.

### D3 — Fallback do adapter via zero-value + documentação da restrição
`Attribute` tem campos não-exportados; o branch `default` só é alcançável
externamente com valor `nil` (zero-value). O teste documenta isso e cobre o mesmo
fallback em `toLoggerFields` (que nunca foi testado para o default).

## Risks / Trade-offs

- [Construção lazy testa implementação interna (embedded *sqlx.DB)] → aceito;
  o pacote é dono da struct e o teste é do próprio pacote.
