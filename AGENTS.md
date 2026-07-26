# AGENTS.md — go-commons-libs

Biblioteca Go de conectores comuns (Postgres, Redis, NATS, ClickHouse, SQLite, MinIO)
com observabilidade integrada (OpenTelemetry) via interface própria (`observability/`).

- **Módulo:** `github.com/katana-studio/go-commons-libs`
- **Versão:** 0.1.0 (ver `VERSION`)
- **Go:** 1.26.4

---

## 1. Comandos essenciais

```bash
go build ./...                    # build
go vet ./...                      # vet (obrigatório passar)
gofmt -l .                        # deve retornar vazio
go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.12.2 run ./...  # lint (mesma config do CI)
go run golang.org/x/vuln/cmd/govulncheck@v1.1.4 ./...              # scan de vulnerabilidades
go test -race ./observability/... ./sqlite/...          # unitários (sem Docker)
go test -race ./postgres/... ./redis/... ./nats/... ./clickhouse/...  # integração (Docker/testcontainers)
go test -race -coverprofile=coverage.out ./...          # cobertura
```

- Todo código novo **deve passar** por `gofmt`, `go vet` e `go test -race`.
- Pacotes com `TestMain` usam `goleak` — não introduza goroutines vazadas.
- Testes de integração usam testcontainers e pulam automaticamente sem Docker
  (`SkipIfProviderIsNotHealthy`).

## 2. Guia de estilo — Google Go Style Guide

Referência canônica do projeto: **https://google.github.io/styleguide/go/**

| Documento | Papel | Uso |
|---|---|---|
| [Guide](https://google.github.io/styleguide/go/guide) | Canônico | Regras definitivas — todo código deve seguir |
| [Decisions](https://google.github.io/styleguide/go/decisions) | Normativo | Rationale detalhado para reviews |
| [Best Practices](https://google.github.io/styleguide/go/best-practices) | Recomendado | Padrões consolidados |

Regras-chave destiladas (aplicar em todo código novo e nas correções):

1. **Formatação:** `gofmt` + `goimports`; imports agrupados stdlib → externos.
2. **Nomes:** MixedCaps; initialisms consistentes (`HTTP`, `URL`, `ID`); sem prefixo
   `Get` em getters; pacotes com nomes curtos em minúsculas; receivers curtos e
   consistentes (1-2 letras).
3. **Erros:** wrap com `fmt.Errorf("contexto: %w", err)`; erros sentinel exportados
   (`var ErrClosed = errors.New(...)`) para `errors.Is`; tratar erro **uma única vez**
   (retornar OU logar, nunca ambos); não usar `panic` em código de biblioteca.
4. **Context:** sempre primeiro parâmetro (`ctx context.Context`); nunca armazenar
   em struct; propagar para todas as chamadas de I/O; não usar `context.Background()`
   fora de `main`/testes — derivar do ctx do caller com timeout quando necessário.
5. **Interfaces:** pequenas e definidas no **consumidor** ("accept interfaces, return
   structs"); evitar embedding que exponha API de terceiros sem intenção (vaza a
   dependência e bypassa instrumentação).
6. **Concorrência:** não vazar goroutines — toda goroutine deve ter caminho de
   término claro; proteger estado compartilhado (preferir `sync/atomic` a mutex para
   flags); documentar o que é seguro para uso concorrente; shutdown idempotente com
   `sync.Once`.
7. **Comentários/godoc:** frases completas começando pelo nome do identificador;
   documentar contratos (quem fecha recursos, o que é registrado em telemetria,
   comportamento em erro/ctx cancelado).
8. **Testes:** table-driven; nomes `TestFunc_Cenario`; `t.Parallel` onde seguro;
   teste deve **falhar** quando o comportamento quebra — proibido teste que só faz
   `t.Log` no caminho de erro esperado ("teste fantasma"); usar `testify` para asserts.
9. **Recursos:** quem abre, fecha — documentar; `Close`/`Shutdown` idempotentes;
   expor timeouts e pool nas `Config` (não esconder defaults rígidos).
10. **Zero-value útil** onde possível; validar config cedo (fail-fast no `New`).

## 3. Convenções do projeto

- **PRINCÍPIO Nº 1 — Modularidade (à la carte):** cada conector é independente e
  autocontido. O usuário escolhe o que precisa: só Postgres, só NATS, só Redis, só
  ClickHouse, só MinIO, ou todos. **Nenhum conector pode depender de outro conector** — o único
  acoplamento permitido é ao pacote `observability/` (interface comum). Nenhum change
  pode introduzir import cruzado entre `postgres/`, `redis/`, `nats/`, `clickhouse/`,
  `sqlite/` e `minio/`. **Decisão (change `modularize-go-modules`): módulo Go único** — o
  module graph pruning (Go ≥ 1.17) já isola as dependências por pacote importado;
  multi-módulo foi rejeitado e será reavaliado apenas na v1.0 ou diante de demanda
  real de versionamento independente por conector.
- **Construtor padrão:** `New(ctx context.Context, cfg Config, obs *observability.Observability) (*T, error)`
  — fail-fast com ping/dial no construtor; fechar recursos parciais em erro.
- **Config por valor** com defaults aplicados no `New`; documentar cada campo.
- **Telemetria:** spans + métricas nas operações públicas; atributos de baixa
  cardinalidade; **não registrar payloads completos** (queries com literais podem
  conter PII — sanitizar ou tornar opt-in).
- **Lifecycle:** todos os conectores expõem `Shutdown(ctx) error` idempotente
  (`sync.Once`) como contrato de encerramento; `Close()` sem ctx não faz parte do
  contrato documentado (breaking em postgres/redis no change
  `standardize-lifecycle`). O ctx é aceito por simetria de contrato: recursos são
  sempre liberados, mesmo com ctx cancelado.
- **Erros sentinel** por pacote: `ErrClosed`, `ErrNotConnected` (ver `nats/` como referência).
- **Sem credenciais** em código; TLS sempre configurável via `*tls.Config` injetado.
- Benchmarks devem ser **executáveis**: endereço do serviço lido da mesma variável
  de ambiente do CI (`POSTGRES_DSN`, `REDIS_ADDR`, `NATS_URL`, `CLICKHOUSE_ADDR`)
  com `b.Skip` explicativo quando ausente; `b.ReportAllocs()`, timer reset
  corretamente, e nunca vazar recursos no loop (rows, conexões).

## 4. Pontos de atenção conhecidos

Análise estática completa em `analise-codigo.html` (25/07/2026). Status após as
Ondas 1 e 2 (ver `openspec/changes/archive/`):

**Resolvidos (Onda 1):** stub do `clickhouse.Flush` 🔴; benchmark do postgres
vazando rows 🔴; benchmarks sempre skip; Msg-ID por retry no NATS; SQLite
`:memory:` multi-conexão; README que não compilava + LICENSE ausente.

**Resolvidos (Onda 2):** ClickHouse sem auth/TLS; stampede no `GetOrSet`
(singleflight + factory com ctx — breaking); lifecycle padronizado
`Shutdown(ctx)` nos 4 conectores (breaking); adaptador com `Shutdown` idempotente
(breaking), nil-guard no logger e `RecordError` com `SetStatus(codes.Error)`;
dívida `atomicBool`/`noopSpan` do clickhouse.

**Ainda abertos (Onda 3):**
1. CI sem cobertura, `govulncheck` e lint real (só gofmt+vet) — change `improve-ci`.
2. Testes "fantasma" que nunca falham (`postgres_test.go:43`, `nats_test.go:55`)
   e teste confuso `TestToOTelAttributes_UnknownType` — change `fix-ghost-tests`.

**Backlog médio (changes futuros, avaliar com primeiro consumidor):**
- Postgres: instrumentação parcial via embedding (Get/Select/Queryx sem telemetria),
  gate Tracer/Meter inconsistente, `db.statement` com query completa (PII/cardinalidade),
  `ConnMaxIdleTime` não exposto.
- NATS: overflow no backoff com MaxRetries alto; TOCTOU em `EnsureStream`;
  `MaxRetries <= 0 → 3` impede desligar retries; `PublishAsync` ausente.
- Redis: `Publish` sem wrap de erro; sem `Username`/ACL; Config sem pool/timeouts;
  `MaxRetries <= 0 → 3` idem.
- Observability: `Logger` não consumido por nenhum módulo; cache de instrumentos
  sem limite; `RecordDuration` sem `WithUnit("ms")`.
- Geral: nenhum pendente de módulos — decisão de módulo único registrada na spec
  `modularity` (change `modularize-go-modules`).

## 5. Workflow — SDD com OpenSpec

Toda correção/feature segue **Spec-Driven Development** com OpenSpec
(`openspec/`, config em `openspec/config.yaml`):

1. **Propor:** use a skill `openspec-propose` (ou `openspec-explore` para discutir antes)
   — gera change com design, specs delta e tasks.
2. **Implementar:** use a skill `openspec-apply-change` — executa as tasks do change.
3. **Finalizar:** `openspec-sync-specs` e/ou `openspec-archive-change`.

Regras:
- **Nunca** implementar correção dos itens da seção 4 sem um change OpenSpec aprovado.
- Um change por tema coeso (ex.: `fix-clickhouse-flush`, `fix-nats-publish-msgid`).
- Ao alterar convenções documentadas aqui, atualizar este `AGENTS.md` no mesmo change.

## 6. Skills do projeto (`.kimi/skills/`)

### OpenSpec (SDD)
`openspec-explore`, `openspec-propose`, `openspec-apply-change`,
`openspec-sync-specs`, `openspec-archive-change`

### Golang (adaptadas de [samber/cc-skills-golang](https://github.com/samber/cc-skills-golang), MIT)

Curadas para este projeto (biblioteca de conectores + observabilidade):

| Grupo | Skills |
|---|---|
| Qualidade de código | `golang-code-style`, `golang-naming`, `golang-error-handling`, `golang-safety`, `golang-security`, `golang-documentation`, `golang-lint`, `golang-structs-interfaces` |
| Arquitetura & design | `golang-concurrency`, `golang-context`, `golang-database`, `golang-design-patterns`, `golang-modernize`, `golang-refactoring` |
| QA & performance | `golang-testing`, `golang-stretchr-testify`, `golang-benchmark`, `golang-performance`, `golang-observability` |
| Projeto | `golang-continuous-integration`, `golang-dependency-management` |

**Não instaladas (fora do escopo do projeto):** `golang-cli`, `golang-grpc`,
`golang-graphql`, `golang-swagger`, DI (`google-wire`, `uber-dig`, `uber-fx`,
`samber-do`), `spf13-cobra`, `spf13-viper`, `samber-lo/mo/ro/hot/slog/oops`,
`golang-gopls`, `golang-pkg-go-dev`, `golang-popular-libraries`,
`golang-stay-updated`, `golang-troubleshooting`, `golang-data-structures`,
`golang-how-to`, `golang-project-layout`.

## 7. Regras para agentes

- Mudanças **mínimas** e focadas; seguir o estilo existente do pacote.
- Não fazer `git commit/push` sem confirmação explícita do usuário.
- Não alterar lógica de testes existentes ao corrigir código de produção — testes
  só mudam quando o change OpenSpec exigir (ex.: correção de "teste fantasma").
- Toda PR/correção deve manter `gofmt`, `go vet` e `go test -race` verdes.
