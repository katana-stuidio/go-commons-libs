# Tasks: fix-clickhouse-flush

## 1. Config e Sentinel

- [x] 1.1 Adicionar campos `Table`, `AutoCreateTable`, `MaxBufferEvents` e `OnFlushError` à `Config` com godoc e defaults em `setDefaults()` (`Table`: `analytics_events`; `MaxBufferEvents`: 10 × `BatchSize`)
- [x] 1.2 Adicionar regex de validação de identificador de tabela (`^[A-Za-z_][A-Za-z0-9_]*$`, padrão `postgres/session.go`) e validar `cfg.Table` no `New`, retornando erro descritivo
- [x] 1.3 Exportar sentinel `var ErrClosed = errors.New("clickhouse: store is closed")` e fazer `RecordEvent`/`Flush` retornarem wrap dele (`errors.Is`) pós-`Shutdown`

## 2. DDL e Construtor

- [x] 2.1 Implementar `createTableDDL(table string) string` com schema genérico (`timestamp DateTime64(3)`, `name String`, `payload String`, `ENGINE = MergeTree ORDER BY (timestamp, name)`)
- [x] 2.2 No `New`, quando `AutoCreateTable=true`, executar `CREATE TABLE IF NOT EXISTS` após o ping; em falha, fechar conexão e retornar erro com wrap

## 3. Flush Real

- [x] 3.1 Implementar `insertBatch(ctx, batch []Event) error` usando `PrepareBatch`/`Append(timestamp, name, payloadJSON)`/`Send` na tabela configurada, serializando `Payload` com `encoding/json`
- [x] 3.2 Reescrever `Flush`: swap do buffer (O(1)), early-return vazio, `insertBatch`, e em falha requeue do batch no início do buffer respeitando `MaxBufferEvents` (descartar mais antigos + métrica `analytics_events_dropped`)
- [x] 3.3 Manter métricas existentes (`analytics_flush_duration_ms` com `flush.count`) e registrar erro no span em falha
- [x] 3.4 `backgroundFlush`: derivar `context.WithTimeout(context.Background(), FlushInterval)` e invocar `cfg.OnFlushError(err)` quando configurado

## 4. Testes Unitários

- [x] 4.1 Testar defaults de `setDefaults` para os novos campos e validação de nome de tabela inválido (incluindo payloads de SQL injection: `"; DROP TABLE"`, `foo;bar`, `1table`)
- [x] 4.2 Testar `errors.Is(err, ErrClosed)` em `RecordEvent` e `Flush` após `Shutdown`
- [x] 4.3 Testar requeue com buffer fake de falha (sem Docker): verificar que eventos voltam ao buffer e que o teto `MaxBufferEvents` descarta os mais antigos
- [x] 4.4 `go test -race ./clickhouse/...` verde

## 5. Testes de Integração (testcontainers)

- [x] 5.1 Criar `clickhouse_integration_test.go` com container ClickHouse e `AutoCreateTable: true`
- [x] 5.2 Testar flush por `BatchSize`: gravar N eventos, fazer `SELECT` e validar timestamp/name/payload JSON íntegros
- [x] 5.3 Testar flush por ticker (`FlushInterval` curto) e flush no `Shutdown` (eventos pendentes persistidos)
- [x] 5.4 Testar flush com ctx cancelado/deadline: retorna erro sem bloquear
- [x] 5.5 `go test -race -v ./clickhouse/...` verde com Docker disponível

## 6. Benchmark e Verificação Final

- [x] 6.1 Corrigir `BenchmarkFlush` para inserir eventos dentro do loop (ou re-inserir via `b.StopTimer`/`StartTimer`) medindo flush com dados reais + `b.ReportAllocs()`; endereço via env `CLICKHOUSE_ADDR` com skip quando ausente
- [x] 6.2 `gofmt -l .` vazio, `go vet ./...` verde, `go build ./...` verde
- [x] 6.3 Atualizar godoc do pacote e de `Flush` documentando: tabela precisa existir (ou `AutoCreateTable`), possibilidade de duplicatas em requeue pós-commit parcial, e contrato do `OnFlushError` (leve e thread-safe)
