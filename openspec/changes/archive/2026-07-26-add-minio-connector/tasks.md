# Tasks: add-minio-connector

## 1. Config e Construtor

- [x] 1.1 Adicionar `github.com/minio/minio-go/v7` ao go.mod (`go get` + `go mod tidy`)
- [x] 1.2 Criar `minio/minio.go`: `Config` (sem defaults de conexão) + `validate()` + `ConfigFromEnv()` (obrigatórias com erro agregado via errors.Join; opcionais parseadas)
- [x] 1.3 Sentinelas `ErrClosed` e `ErrNotFound`
- [x] 1.4 `New(ctx, cfg, obs)`: valida → monta `minio.New` (endpoint, creds, Secure=UseSSL, Region) → `BucketExists` (ou `MakeBucket` se AutoCreateBucket) → erro com wrap em falha

## 2. Operações

- [x] 2.1 `Upload(ctx, key, reader, size, contentType)` com span + métrica `storage_operation_duration_ms{operation=upload,status=...}`; guarda de `closed`
- [x] 2.2 `Download(ctx, key)` retornando `io.ReadCloser`; mapear NoSuchKey → `ErrNotFound`; godoc "caller must close"
- [x] 2.3 `Delete(ctx, key)` com span + métrica
- [x] 2.4 `HealthCheck(ctx)` (BucketExists) e `Shutdown(ctx)` idempotente (sync.Once; marca closed)

## 3. Testes Unitários (sem servidor)

- [x] 3.1 `ConfigFromEnv`: completo, ausentes (erro lista todas), opcionais (UseSSL/Region/AutoCreateBucket) — via `t.Setenv`
- [x] 3.2 `New` com config inválida falha sem rede
- [x] 3.3 Operações após `Shutdown` retornam `ErrClosed`; `Shutdown` idempotente

## 4. Testes de Integração (testcontainers)

- [x] 4.1 `minio_integration_test.go` com `GenericContainer` (`minio/minio`, credenciais via env do container, wait na porta 9000); config do teste via `t.Setenv` + `ConfigFromEnv` (prova o caminho env de ponta a ponta)
- [x] 4.2 Roundtrip upload/download (conteúdo idêntico, incl. binário >1MB)
- [x] 4.3 Download inexistente → `errors.Is(ErrNotFound)`; Delete → subsequentes NotFound
- [x] 4.4 `AutoCreateBucket=true` cria bucket inexistente; HealthCheck ok/falha
- [x] 4.5 `go test -race -count=1 ./minio/...` verde com Docker

## 5. Documentação e Verificação Final

- [x] 5.1 README: linha na tabela de pacotes + quick start MinIO com `ConfigFromEnv` (verificar que o snippet compila)
- [x] 5.2 `gofmt -l .` vazio, `go vet ./...` verde, `go build ./...` verde, `golangci-lint run` 0 issues, `govulncheck ./minio/...` limpo
