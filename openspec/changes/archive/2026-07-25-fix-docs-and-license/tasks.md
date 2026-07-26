# Tasks: fix-docs-and-license

## 1. README

- [x] 1.1 Corrigir o exemplo do adaptador (`README.md:146`): `obs, err := goobservability.New(...)` com checagem de erro
- [x] 1.2 Adicionar seção/menção ao diretório `examples/` listando os 5 exemplos (postgres-only, redis-cache, nats-pubsub, clickhouse-analytics, full-observability)

## 2. LICENSE

- [x] 2.1 Criar `LICENSE` na raiz com texto MIT padrão SPDX (copyright "katana-studio contributors", 2026)

## 3. RELEASE_NOTES

- [x] 3.1 Corrigir a afirmação sobre `atomicBool` (linha 39) para o estado real: substituído no `nats`; ainda presente no `clickhouse` com limpeza planejada no change `standardize-lifecycle`

## 4. Verificação

- [x] 4.1 Extrair o exemplo corrigido do README para um arquivo .go temporário e confirmar que compila (`go build`) dentro do módulo; remover o temporário
- [x] 4.2 `go build ./...`, `go vet ./...`, `gofmt -l .` verdes (sem mudanças de código, sanity check)
