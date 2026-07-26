# Design: fix-clickhouse-flush

## Context

O `Store` do ClickHouse acumula `Event` em buffer e deveria persistir em lote, mas
`Flush` descarta o batch (`_ = batch`, `clickhouse/clickhouse.go:147-149`) — stub
deixado na implementação inicial. A spec `clickhouse-connector` já exige INSERT real,
logo este change é uma **correção de conformidade**, não uma feature nova. Não há
consumidores em produção, então adições de API são livres; breaking changes continuam
evitadas neste change (ficam para a Onda 2).

Estado atual relevante:
- `Event{Timestamp, Name, Payload map[string]any}` — modelo genérico, sem schema tipado.
- `driver.Conn` do clickhouse-go já expõe `PrepareBatch(ctx, query)` → `Append(...)` → `Send()`.
- Flush ocorre em 3 gatilhos: `BatchSize` atingido (via `RecordEvent`), ticker
  (`backgroundFlush`) e chamada síncrona (`Flush`/`Shutdown`).

## Goals / Non-Goals

**Goals:**
- `Flush` persiste de fato os eventos (INSERT em lote na tabela configurada).
- Nenhum evento é perdido **silenciosamente**: falha → requeue com teto + métrica + erro.
- Cobertura de testes que teria pego o bug (integração com testcontainers + leitura real).
- Benchmark de flush medindo trabalho real.

**Non-Goals:**
- Auth/TLS/timeouts de conexão (change `harden-clickhouse-config`).
- Limpeza de `atomicBool`/`noopSpan` caseiros (change `standardize-lifecycle`).
- Schemas customizados por domínio; outbox/exactly-once; retry com backoff interno.

## Decisions

### D1 — Schema genérico fixo + `Config.Table`, em vez de interface de schema
Tabela `(timestamp DateTime64(3), name String, payload String JSON)` com engine
`MergeTree ORDER BY (timestamp, name)`. O `Payload` é serializado com `encoding/json`.
- **Alternativa considerada:** interface `SchemaMapper` permitindo colunas arbitrárias
  por domínio. Rejeitada agora (YAGNI — sem consumidores); o design não a impede no
  futuro, pois o INSERT fica isolado num método interno `insertBatch`.

### D2 — `AutoCreateTable` default `false`
DDL só via opt-in explícito: criar tabelas em produção como efeito colateral de um
construtor é surpresa perigosa (permissões, engines diferentes em cluster). Quando
habilitado, o `New` executa `CREATE TABLE IF NOT EXISTS` após o ping.
- **Alternativa:** default `true` para DX. Rejeitada — princípio da menor surpresa;
  testes de integração usarão `AutoCreateTable: true`.

### D3 — Requeue com teto em falha de INSERT, em vez de descartar
`Flush` faz swap do buffer (atômico sob mutex). Se `insertBatch` falhar, o batch volta
ao **início** do buffer (`s.buffer = append(batch, s.buffer...)`) preservando ordem.
Se o buffer exceder `MaxBufferEvents`, descarta os mais antigos, incrementa o contador
`analytics_events_dropped` e retorna erro ao caller síncrono.
- **Alternativa:** descartar na primeira falha. Rejeitada — recria o problema
  original (perda silenciosa) sob outra forma.
- **Alternativa:** retry com backoff interno. Rejeitada — acoplamento e bloqueio; o
  ticker/nova chamada já provê re-tentativa natural.

### D4 — Hook `OnFlushError` para o flush em background, em vez de log
O pacote não loga (o `obs.Logger` existe mas não é consumido por nenhum módulo —
achado da análise). Hook explícito é testável e não impõe dependência de logging.
`backgroundFlush` deriva `context.WithTimeout(context.Background(), FlushInterval)`
— o ctx do caller não existe nesse ponto e `context.Background()` puro pode travar a
goroutine para sempre (achado 🟡 `clickhouse.go:205`).

### D5 — Sentinel `ErrClosed`
`var ErrClosed = errors.New("clickhouse: store is closed")` retornado com
`fmt.Errorf("%w", ErrClosed)` por `RecordEvent`/`Flush` pós-`Shutdown`. Segue o padrão
já consolidado do pacote `nats` (`ErrClosed`/`ErrNotConnected`).

### D6 — INSERT via batch nativo, uma única statement
`PrepareBatch(ctx, "INSERT INTO "+quotedTable)` → um `Append(timestamp, name,
payloadJSON)` por evento → `Send()`. O nome da tabela é validado por regex
(`^[A-Za-z_][A-Za-z0-9_]*$`, mesmo padrão do `postgres/session.go`) pois identificadores
não são parametrizáveis — prevenção de SQL injection.

### D7 — Swap de slice em vez de cópia
`s.buffer` é trocado por um slice novo no início do `Flush` (O(1)) em vez de
`make+copy` (O(n)) — achado de performance menor, custo zero.

### D8 — Zero dependências fora do módulo (princípio da modularidade)
A lib é **à la carte**: quem consome só ClickHouse não pode receber código nem
dependências de postgres/redis/nats. Este change só toca `clickhouse/` e não
introduz nenhum import novo fora de `clickhouse-go` (já dependência do módulo) e
`observability/` (interface comum permitida). O DDL, o schema genérico e o hook
`OnFlushError` vivem inteiramente dentro do pacote `clickhouse`.

## Risks / Trade-offs

- [Requeue após `Send` parcial pode duplicar eventos] → ClickHouse insere blocos
  atomicamente; falha de rede pós-commit é indistinguível de falha pré-commit.
  Aceito para analytics (tolerante a duplicatas); documentado no godoc de `Flush`.
  Tabelas `ReplicatedMergeTree` deduplicam blocos idênticos nativamente.
- [`Shutdown` com flush falhando perde o buffer ao fechar a conexão] → `Shutdown`
  retorna o erro do flush; caller decide (reabrir/persistir dead-letter). Métrica
  `analytics_events_dropped` registra o descarte final. Documentado.
- [Tabela inexistente e `AutoCreateTable=false` → todo flush falha] → erro claro do
  driver propagado; teste de integração cobre o caminho feliz com `AutoCreateTable`.
- [JSON de `map[string]any` tem ordem de chaves instável] → irrelevante para
  armazenamento/consulta (payload é opaco); não usado como chave de dedup.
- [`OnFlushError` chamado na goroutine do ticker] → documentado que o hook deve ser
  leve e thread-safe.

## Migration Plan

Sem migração de dados (não havia persistência). Para usuários da lib:
1. Criar a tabela `analytics_events` no ClickHouse (DDL documentado no godoc/README)
   **ou** habilitar `AutoCreateTable`.
2. Opcional: configurar `OnFlushError` para observar falhas de flush em background.

Rollback: reverter o change; comportamento volta ao stub (sem dados a preservar).

## Open Questions

- Nenhuma bloqueante. (Pós-Onda 2: avaliar schema customizável quando houver o
  primeiro consumidor real com necessidade de colunas tipadas.)
