# Tasks: modularize-go-modules

## 1. Documentação da Decisão

- [x] 1.1 README: seção "Module layout" explicando módulo único + pruning (o que cada consumidor puxa) reforçando a Golden Rule
- [x] 1.2 AGENTS.md seção 3: registrar a decisão de módulo único e o gatilho de revisão (v1.0 / demanda real)
- [x] 1.3 AGENTS.md seção 4: remover o item "deps test-only no grafo" do backlog (decidido como não-issue)

## 2. Verificação

- [x] 2.1 Demonstrar o pruning: `go mod why` ou build de um main.go temporário que importa só `postgres` fora do repo, confirmando que clickhouse-go/nats/sqlite3/testcontainers não são baixados para o build; remover o temporário
- [x] 2.2 Confirmar que nenhum import cruzado entre conectores existe (grep) — cenário da spec
