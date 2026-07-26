# Design: improve-ci

## Context

Lib de infraestrutura prestes a ganhar consumidores (v0.2.0). O CI é a única
defesa automática contra regressões entre waves. O repositório já tem boa base
(race + goleak + integração real); faltam os gates estáticos e de segurança.

## Goals / Non-Goals

**Goals:** lint estático profundo, cobertura visível, scan de vulnerabilidades,
deps atualizadas automaticamente, CI sem redundâncias. Tudo reproduzível localmente.

**Non-Goals:** serviços externos de cobertura, release automation, matriz de builds.

## Decisions

### D1 — golangci-lint com conjunto curado, em vez de "tudo ligado"
Linters: `errcheck, govet, staticcheck, unused, ineffassign, gosimple, misspell,
gofmt, goimports, revive`. Cobrem os achados reais da análise (erro ignorado,
código morto, vet profundo) sem ruído de linters opinativos (ex.: line length,
cognitive complexity) que gerariam churn numa lib já consistente. Config versionada
(`.golangci.yml`) — mesma execução local e CI.

### D2 — Coverage sem threshold rígido inicialmente
Job mede e publica o total por pacote + artifact do `coverprofile`. Threshold só
depois de observarmos o baseline real por pacote (evita gate arbitrário que
incentiva teste de enfeite). Registrado como follow-up.

### D3 — govulncheck como job separado (não bloqueante de lint)
Falha de vulnerabilidade conhecida em dep direta/indireta quebra o build — correto
para lib de infra. Roda via `go run golang.org/x/vuln/cmd/govulncheck@latest` com
versão pinada no workflow para reprodutibilidade.

### D4 — Remover o job "Check goroutine leaks"
É redundante: executa exatamente os mesmos pacotes com as mesmas flags do job de
testes unitários, e o goleak já roda dentro dos `TestMain`. Menos minutos de CI,
mesma garantia.

### D5 — Dependabot semanal para gomod + github-actions
A forma padrão de manter deps sãs sem esforço; agrupa PRs pequenas.

## Risks / Trade-offs

- [Lint novo falha em código existente] → os achados são corrigidos no próprio
  change (baseline limpo é pré-requisito do job).
- [govulncheck acusa vuln em dep transitiva sem fix disponível] → tratamento caso a
  caso (suppress documentado ou bump); não esperado hoje (deps atualizadas).
