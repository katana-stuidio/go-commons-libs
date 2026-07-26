# Tasks: harden-redis-getorset

## 1. Implementação

- [x] 1.1 Adicionar `golang.org/x/sync/singleflight` como dependência direta (`go mod tidy`)
- [x] 1.2 `Client` ganha campo `sfGroup singleflight.Group`; `GetOrSet`: miss entra no flight com re-GET interno antes da factory; factory executada no máximo 1x por chave por processo
- [x] 1.3 **BREAKING:** factory vira `func(ctx context.Context) (string, error)` — passar o ctx enriquecido pelo span
- [x] 1.4 Métrica de miss com atributo `cache.shared` (true/false) refletindo o `shared` do singleflight
- [x] 1.5 Godoc de `GetOrSet`: deduplicação por processo (limitação documentada), factory deve respeitar ctx, erro da factory não é cacheado
- [x] 1.6 Atualizar `examples/redis-cache/main.go` para a nova assinatura

## 2. Testes

- [x] 2.1 Unitário/integração: N goroutines (ex.: 32) simultâneas na mesma chave ausente → factory executada exatamente 1 vez (contador atômico), todas recebem o mesmo valor
- [x] 2.2 Factory recebe ctx válido (não-nil, cancelável — testar que cancelamento do caller propaga)
- [x] 2.3 Erro da factory: todas do flight recebem erro; chamada seguinte executa factory novamente (sem cache de erro)
- [x] 2.4 Regressão: hit/miss/ttl continuam corretos (testes de integração existentes adaptados à nova assinatura)
- [x] 2.5 `go test -race -count=1 ./redis/...` verde com Docker

## 3. Verificação Final

- [x] 3.1 `gofmt -l .` vazio, `go vet ./...` verde, `go build ./...` verde (inclui examples)
- [x] 3.2 `go mod tidy` executado e `go.mod`/`go.sum` consistentes
