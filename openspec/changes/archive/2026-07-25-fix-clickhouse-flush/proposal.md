# Proposal: fix-clickhouse-flush

## Why

O método `Flush` do conector ClickHouse **nunca executa o INSERT** — descarta o batch
silenciosamente (`_ = batch`, `clickhouse/clickhouse.go:147-149`). Todo evento passado a
`RecordEvent` é perdido sem erro, inclusive no `Shutdown`, e spans/métricas reportam
sucesso falso (achado 🔴 crítico — `analise-codigo.html`, seção 2). O código atual
**viola a própria spec** `clickhouse-connector`, que exige "INSERT em lote e limpar o
buffer" nos cenários de flush por contagem, timeout, síncrono e shutdown.

Agravantes identificados na análise que pertencem ao mesmo tema:

- Não há nenhum teste de buffer/flush nem teste de integração — por isso o bug passou
  (achado 🟠 alto — `clickhouse/clickhouse_test.go`).
- `backgroundFlush` usa `context.Background()` sem timeout e descarta erros de flush
  (`clickhouse/clickhouse.go:205`).
- `BenchmarkFlush` mede flush com batch vazio (`clickhouse/bench_test.go:35-42`).

## What Changes

- Implementar o INSERT real em `Flush` via `driver.Batch` do clickhouse-go
  (`PrepareBatch` → `Append` por evento → `Send`), respeitando o deadline do ctx.
- Adicionar campo `Table` à `Config` (default: `analytics_events`) e flag
  `AutoCreateTable` (default: `false`) que, quando habilitada, executa o DDL da tabela
  genérica no `New`.
- Schema genérico da tabela: `timestamp DateTime64(3)`, `name String`,
  `payload String` (JSON serializado de `map[string]any`), engine `MergeTree`
  ordenada por `(timestamp, name)`.
- Falha no INSERT: o batch retorna ao início do buffer (requeue) até um teto de
  `MaxBufferEvents` (default: 10 × `BatchSize`); acima do teto, os eventos mais
  antigos são descartados com métrica `analytics_events_dropped` e erro retornado
  ao caller do `Flush` síncrono.
- `backgroundFlush`: derivar ctx com timeout (`FlushInterval`) e reportar erros via
  novo hook opcional `Config.OnFlushError func(error)` (default: descarta, mantendo
  comportamento atual documentado).
- Corrigir `BenchmarkFlush` para medir flush com dados reais.
- Adicionar testes de integração com testcontainers: acúmulo no buffer, flush por
  `BatchSize`, flush por ticker, flush no `Shutdown`, requeue em falha e leitura dos
  dados persistidos.
- Erro de "store is closed" vira sentinel exportado `clickhouse.ErrClosed`
  (`errors.Is`) — alinhando ao padrão do pacote `nats`.

## Capabilities

### New Capabilities

(nenhuma)

### Modified Capabilities

- `clickhouse-connector`: a requirement "Bulk Insert com Buffer Interno" passa a
  detalhar o INSERT real (tabela configurável, schema genérico, requeue em falha com
  teto); a requirement "Configuração ClickHouse" ganha os campos `Table`,
  `AutoCreateTable`, `MaxBufferEvents` e `OnFlushError`; nova requirement de tratamento
  de erro de flush com sentinel `ErrClosed`.

## Non-goals

- **Não** adicionar auth/TLS/timeouts de conexão à `Config` — isso é o change
  `harden-clickhouse-config` (Onda 2).
- **Não** remover `atomicBool`/`noopSpan` caseiros nem renomear campo `close` —
  limpeza pertence ao change `standardize-lifecycle` (Onda 2).
- **Não** suportar schemas customizados por evento (colunas arbitrárias) — o conector
  permanece genérico (timestamp, name, payload JSON); evolução futura via interface
  se necessário.
- **Não** implementar retries com backoff dentro do flush — falha requeueia e o próximo
  ciclo (ticker/chamada) tenta de novo.

## Impact

- **Código:** `clickhouse/clickhouse.go` (Flush, Config, New, backgroundFlush),
  `clickhouse/clickhouse_test.go`, novo `clickhouse/clickhouse_integration_test.go`,
  `clickhouse/bench_test.go`.
- **API pública (adições, sem breaking):** `Config.Table`, `Config.AutoCreateTable`,
  `Config.MaxBufferEvents`, `Config.OnFlushError`, sentinel `clickhouse.ErrClosed`.
- **Specs:** delta em `openspec/specs/clickhouse-connector/spec.md`.
- **Dependências:** nenhuma nova (usa clickhouse-go já presente; testcontainers já
  presente para testes).
- **Comportamento:** quem usa `RecordEvent` hoje passa a ter dados realmente
  persistidos — mudança de comportamento desejada e alinhada à spec; tabela precisa
  existir no servidor (ou `AutoCreateTable: true`).
