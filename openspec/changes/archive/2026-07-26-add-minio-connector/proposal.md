# Proposal: add-minio-connector

## Why

Nova feature solicitada: conector de object storage para **MinIO** (S3-compatible)
com as operações de upload, gravação e leitura de arquivos, usando o SDK oficial
`minio-go` v7. Requisito explícito do usuário: **toda configuração sensível
(endpoint, credenciais, bucket) vem de variáveis de ambiente — nada hardcoded**,
diferente dos demais conectores que têm defaults `localhost`. Segue o princípio nº 1
(à la carte): pacote `minio/` independente, acoplado apenas a `observability/`.

## What Changes

- **Novo pacote `minio/`** com:
  - `Config{Endpoint, AccessKey, SecretKey, Bucket, UseSSL, Region, AutoCreateBucket}`
    — **sem defaults de endpoint/credenciais/bucket** (obrigatórios).
  - `ConfigFromEnv() (Config, error)` — lê `MINIO_ENDPOINT`, `MINIO_ACCESS_KEY`,
    `MINIO_SECRET_KEY`, `MINIO_BUCKET` (obrigatórias), `MINIO_USE_SSL`,
    `MINIO_REGION`, `MINIO_AUTO_CREATE_BUCKET` (opcionais); erro descritivo listando
    as variáveis ausentes.
  - `New(ctx, cfg, obs) (*Client, error)` — fail-fast: valida config, conecta e
    verifica existência do bucket (ou cria, se `AutoCreateBucket`).
  - `Upload(ctx, key, reader, size, contentType)` — put object com span+métricas.
  - `Download(ctx, key) (io.ReadCloser, error)` — get object; caller fecha.
  - `Delete(ctx, key)` — remove object.
  - `HealthCheck(ctx)` — verifica alcançabilidade do bucket.
  - `Shutdown(ctx) error` — idempotente (contrato padronizado dos conectores;
    minio-go não mantém conexões persistentes, então é no-op documentado).
  - Erros sentinel: `ErrClosed`, `ErrNotFound` (object inexistente).
- **README:** linha na tabela de pacotes + quick start com `ConfigFromEnv`.
- **Testes:** unitários (env via `t.Setenv`, validações) e integração com container
  MinIO real (roundtrip upload/download, delete, not-found, autocreate).

## Capabilities

### New Capabilities

- `minio-connector`: object storage S3-compatible (upload/download/delete) com
  configuração exclusivamente via ambiente e telemetria plugável.

### Modified Capabilities

(nenhuma)

## Non-goals

- **Não** suportar presigned URLs, multipart manual, versionamento, policies/IAM ou
  ListObjects paginado (adicionar quando houver caso de uso real).
- **Não** abstrair "qualquer S3" (a lib é à la carte; quem quiser outro backend
  cria outro conector depois — embora o endpoint configurável funcione com S3).
- **Não** ler env dentro de `New` (config explícita testável; `ConfigFromEnv` é o
  ponto de entrada para ambiente).

## Impact

- **Código:** novo `minio/` (4 arquivos + testes), `go.mod` (+`minio-go/v7`),
  `README.md`.
- **API pública:** toda nova (adição pura).
- **Specs:** nova capability `minio-connector`.
