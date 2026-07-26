# Tasks: fix-benchmarks

## 1. Postgres

- [x] 1.1 `BenchmarkQueryContext`: fechar `rows` a cada iteração (fix do vazamento que trava o pool)
- [x] 1.2 DSN via `os.Getenv("POSTGRES_DSN")` com `b.Skip` explicativo quando ausente, em ambos os benchmarks
- [x] 1.3 `b.ReportAllocs()` em `BenchmarkExecContext` e `BenchmarkQueryContext`

## 2. Redis

- [x] 2.1 Endereço via `os.Getenv("REDIS_ADDR")` com `b.Skip` explicativo, nos 3 benchmarks
- [x] 2.2 `b.ReportAllocs()` em `BenchmarkGetOrSet`, `BenchmarkIncr` e `BenchmarkPublish`

## 3. NATS

- [x] 3.1 URL via `os.Getenv("NATS_URL")` com `b.Skip` explicativo
- [x] 3.2 `b.ReportAllocs()` em `BenchmarkPublish`

## 4. Convenção e Verificação

- [x] 4.1 Adicionar ao `AGENTS.md` (seção 3, item de benchmarks) que o endereço vem do mesmo env do CI com skip quando ausente
- [x] 4.2 `gofmt -l .` vazio, `go vet ./...` verde, `go build ./...` verde
- [x] 4.3 Smoke test com serviços disponíveis: `POSTGRES_DSN=... REDIS_ADDR=... NATS_URL=... go test -bench=. -benchtime=10x ./postgres/... ./redis/... ./nats/...` executando de verdade (sem skip) e sem travar; e sem as vars, confirmar skip limpo
