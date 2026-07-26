# Tasks: improve-ci

## 1. Configuração de Lint

- [x] 1.1 Criar `.golangci.yml` com o conjunto curado de linters (errcheck, govet, staticcheck, unused, ineffassign, gosimple, misspell, gofmt, goimports, revive)
- [x] 1.2 Rodar `golangci-lint run` localmente e corrigir TODOS os achados no código (mudanças mínimas, sem alterar lógica) até baseline limpo

## 2. Workflow CI

- [x] 2.1 Adicionar step de golangci-lint ao job lint (action oficial ou go run pinado)
- [x] 2.2 Job de cobertura: `go test -race -coverprofile=coverage.out` nos pacotes unitários + total no log + upload artifact
- [x] 2.3 Job govulncheck (versão pinada)
- [x] 2.4 Step `go mod tidy` + `git diff --exit-code go.mod go.sum`
- [x] 2.5 Remover job redundante "Check goroutine leaks"; adicionar health check ao serviço NATS
- [x] 2.6 Criar `.github/dependabot.yml` (gomod + github-actions, semanal)

## 3. Documentação e Verificação

- [x] 3.1 AGENTS.md seção 1: adicionar comandos locais de lint e govulncheck
- [x] 3.2 Validar o workflow: `golangci-lint run` limpo, `govulncheck ./...` limpo, `go mod tidy` sem diff, actionlint ou parse YAML válido
