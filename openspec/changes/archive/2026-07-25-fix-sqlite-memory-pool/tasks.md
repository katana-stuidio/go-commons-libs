# Tasks: fix-sqlite-memory-pool

## 1. Fix

- [x] 1.1 Adicionar `db.SetMaxOpenConns(1)` em `NewInMemory` e corrigir o godoc (cada instância = um banco; pool de 1 conexão garante consistência sob concorrência)

## 2. Testes

- [x] 2.1 Teste de isolamento: duas instâncias não enxergam dados uma da outra
- [x] 2.2 Teste de concorrência: N goroutines (ex.: 32) fazendo inserts/selects concorrentes na mesma instância sem `no such table` (falharia sem o fix)
- [x] 2.3 `db.Close()` verificado via `t.Cleanup` nos testes novos e existente

## 3. Verificação

- [x] 3.1 `gofmt -l .` vazio, `go vet ./...` verde, `go build ./...` verde
- [x] 3.2 `go test -race -count=1 ./sqlite/...` verde
