# ci-quality-gates Specification

## Purpose
Gates de qualidade do CI (lint estático, cobertura, scan de vulnerabilidades, consistência de go.mod e atualização automática de dependências), reproduzíveis localmente com os mesmos comandos.

## Requirements

### Requirement: Lint Estático no CI
O CI SHALL executar `golangci-lint` com configuração versionada no repositório (`.golangci.yml`) contendo no mínimo: `errcheck`, `govet`, `staticcheck`, `unused`, `ineffassign`, `gosimple`, `misspell`, `gofmt`, `goimports`, `revive`. O mesmo comando SHALL ser reproduzível localmente.

#### Scenario: Código com erro ignorado
- **WHEN** um change introduz um erro ignorado (ex.: chamada sem verificar o `error` retornado)
- **THEN** o job de lint SHALL falhar no CI

#### Scenario: Execução local equivalente
- **WHEN** um desenvolvedor executa `golangci-lint run` localmente na raiz
- **THEN** o resultado SHALL ser o mesmo do CI (mesma config versionada)

### Requirement: Medição de Cobertura
O CI SHALL executar os testes unitários com `-coverprofile` e publicar o percentual total de cobertura no log do job, além de disponibilizar o coverprofile como artifact.

#### Scenario: Cobertura visível
- **WHEN** o job de testes é executado
- **THEN** o log SHALL conter o percentual total de cobertura por pacote e agregado

### Requirement: Scan de Vulnerabilidades
O CI SHALL executar `govulncheck` sobre todos os pacotes. Uma vulnerabilidade conhecida alcançável no código SHALL falhar o job.

#### Scenario: Dependência vulnerável
- **WHEN** uma dependência com CVE conhecido e alcançável é introduzida
- **THEN** o job de segurança SHALL falhar

### Requirement: Consistência de go.mod
O CI SHALL verificar que `go mod tidy` não produz alterações em `go.mod`/`go.sum`.

#### Scenario: go.mod inconsistente
- **WHEN** um change esquece de rodar `go mod tidy`
- **THEN** o CI SHALL falhar indicando a inconsistência

### Requirement: Dependabot Habilitado
O repositório SHALL ter `.github/dependabot.yml` configurado para `gomod` e `github-actions` com intervalo semanal.

#### Scenario: Dependência desatualizada
- **WHEN** uma dependência direta tem nova versão
- **THEN** o Dependabot SHALL abrir um PR de atualização
