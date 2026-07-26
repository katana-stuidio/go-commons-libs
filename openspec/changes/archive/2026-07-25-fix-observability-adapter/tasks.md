# Tasks: fix-observability-adapter

## 1. Adapter com Lifecycle

- [x] 1.1 Criar tipo `Adapter` embutindo `observability.Observability` + `Shutdown(ctx) error` idempotente (`sync.Once`) delegando ao `goobs.Observability.Shutdown`; **BREAKING:** `New(cfg) (*Adapter, error)`
- [x] 1.2 Substituir `noopSpan` privado por `observability.NoopSpan` e remover o tipo local
- [x] 1.3 Atualizar doc do pacote: remover a limitação "Shutdown lifecycle is not exposed" das Known Limitations; documentar o contrato de `Adapter`

## 2. Fixes

- [x] 2.1 Nil-guard no `adapterLogger`: todos os métodos viram no-op seguro quando `log` é nil
- [x] 2.2 `adapterSpan.RecordError`: adicionar `span.SetStatus(codes.Error, err.Error())`

## 3. Callers

- [x] 3.1 Atualizar `examples/full-observability/main.go` para `*Adapter` + `defer adapter.Shutdown(ctx)`
- [x] 3.2 Atualizar exemplo do README (assinatura `*Adapter` + shutdown) e verificar que compila (extrair para .go temporário, `go build`, remover)

## 4. Testes

- [x] 4.1 Adaptar `adapter_test.go` à nova assinatura de `New`
- [x] 4.2 Teste: `Shutdown` idempotente (dupla chamada, segunda retorna nil) e que delega ao shutdown subjacente (providers encerrados)
- [x] 4.3 Teste: logger nil não panica em nenhum método
- [x] 4.4 Teste: `RecordError` define status `codes.Error` no span (tracetest)
- [x] 4.5 `go test -race -count=1 ./observability/...` verde

## 5. Verificação Final

- [x] 5.1 `gofmt -l .` vazio, `go vet ./...` verde, `go build ./...` verde (inclui examples)
