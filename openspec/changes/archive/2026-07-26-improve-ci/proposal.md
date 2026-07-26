# Proposal: improve-ci

## Why

O CI atual cobre apenas gofmt + vet + testes (achado 🟠 alto — `analise-codigo.html`,
seção 9): **sem medição de cobertura** (RELEASE_NOTES citam 91.5% sem nada que meça),
**sem security scan** (`govulncheck`), **sem lint real** (staticcheck/golangci-lint
teria pego o `_ = batch` do clickhouse), sem Dependabot, sem verificação de
`go mod tidy`. Há também dívidas menores: job "Check goroutine leaks" redundante
(reexecuta os mesmos testes sem flags diferentes) e serviço NATS sem health check.

## What Changes

- **Lint real:** `.golangci.yml` com conjunto curado (errcheck, govet, staticcheck,
  unused, ineffassign, gosimple, misspell, gofmt, goimports, revive) + job no CI.
  Achados existentes no código são corrigidos no mesmo change (baseline limpo).
- **Coverage:** job que roda `go test -race -coverprofile` nos pacotes unitários e
  publica o total (artifact + log; sem serviço externo por ora).
- **Security:** job `govulncheck` (via `golang.org/x/vuln/cmd/govulncheck`).
- **Dependabot:** `.github/dependabot.yml` para `gomod` e `github-actions` (semanal).
- **Higiene:** remover job redundante de goleak (goleak já roda via `TestMain` nos
  testes com `-race`); health check no serviço NATS; step `go mod tidy` + `git diff
  --exit-code` para go.mod/go.sum consistentes.
- **AGENTS.md:** comandos de verificação local atualizados (lint + vuln).

## Capabilities

### New Capabilities

- `ci-quality-gates`: gates de qualidade do CI (lint, cobertura, vulnerabilidades,
  tidy) e sua execução local equivalente.

### Modified Capabilities

(nenhuma)

## Non-goals

- **Não** integrar Codecov/Coveralls (serviço externo — avaliar depois; o job já gera
  o coverprofile como artifact).
- **Não** pinar actions por SHA (Dependabot cobre atualizações; revisitar se houver
  requisito de supply chain mais rígido).
- **Não** criar workflow de release/tag (será feito manualmente na v0.2.0; automação
  é decisão futura).
- **Não** adicionar matriz de versões Go/OS (lib exige Go 1.26.4 único).

## Impact

- **Arquivos:** `.github/workflows/ci.yml`, `.golangci.yml` (novo),
  `.github/dependabot.yml` (novo), `AGENTS.md`, e eventuais correções pontuais de
  código apontadas pelo lint (mantidas mínimas).
- **Specs:** nova capability `ci-quality-gates`.
