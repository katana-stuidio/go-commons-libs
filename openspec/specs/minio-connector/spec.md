# minio-connector Specification

## Purpose
Conector de object storage MinIO (S3-compatible) para upload, leitura e remoção de arquivos, com configuração exclusivamente via variáveis de ambiente (nada hardcoded), telemetria plugável e lifecycle padronizado. Módulo independente (princípio à la carte).

## Requirements

### Requirement: Configuração via Variáveis de Ambiente
O sistema SHALL fornecer `ConfigFromEnv() (Config, error)` que lê a configuração exclusivamente de variáveis de ambiente: `MINIO_ENDPOINT`, `MINIO_ACCESS_KEY`, `MINIO_SECRET_KEY` e `MINIO_BUCKET` (obrigatórias), `MINIO_USE_SSL`, `MINIO_REGION` e `MINIO_AUTO_CREATE_BUCKET` (opcionais). Nenhum endpoint, credencial ou bucket SHALL ter valor default hardcoded. Quando uma ou mais obrigatórias estiverem ausentes, o erro SHALL listar todas as variáveis faltantes.

#### Scenario: Configuração completa
- **WHEN** todas as variáveis obrigatórias estão definidas
- **THEN** `ConfigFromEnv` SHALL retornar uma `Config` válida sem erro

#### Scenario: Variáveis ausentes
- **WHEN** `MINIO_ENDPOINT` e `MINIO_SECRET_KEY` não estão definidas
- **THEN** `ConfigFromEnv` SHALL retornar erro listando ambas as variáveis ausentes

#### Scenario: Opcionais com default de parsing
- **WHEN** `MINIO_USE_SSL` não está definida
- **THEN** `UseSSL` SHALL ser `false` (apenas parsing de env; nenhum endpoint/credencial é defaultado)

### Requirement: Construtor Fail-Fast
O sistema SHALL expor `New(ctx, cfg, obs) (*Client, error)` que valida a config, estabelece o cliente e verifica a existência do bucket no construtor. Com `AutoCreateBucket=true`, o bucket SHALL ser criado quando inexistente. Config com campos obrigatórios vazios SHALL falhar antes de qualquer chamada de rede.

#### Scenario: Bucket existente
- **WHEN** `New` é chamado com credenciais válidas e bucket existente
- **THEN** o cliente SHALL ser retornado pronto para uso

#### Scenario: Bucket criado automaticamente
- **WHEN** `AutoCreateBucket=true` e o bucket não existe
- **THEN** `New` SHALL criar o bucket e retornar o cliente

#### Scenario: Config inválida
- **WHEN** `New` é chamado com `Endpoint` ou credenciais vazias
- **THEN** SHALL retornar erro descritivo sem tentar conexão

### Requirement: Operações de Objeto
O sistema SHALL expor `Upload(ctx, key, reader, size, contentType) error`, `Download(ctx, key) (io.ReadCloser, error)` e `Delete(ctx, key) error`. O `io.ReadCloser` retornado por `Download` SHALL ser fechado pelo caller (documentado no godoc). Objeto inexistente em `Download` SHALL retornar erro que satisfaz `errors.Is(err, minio.ErrNotFound)`.

#### Scenario: Roundtrip
- **WHEN** um arquivo é enviado via `Upload` e lido via `Download` com a mesma key
- **THEN** o conteúdo lido SHALL ser idêntico ao enviado

#### Scenario: Download de objeto inexistente
- **WHEN** `Download` é chamado com uma key inexistente
- **THEN** o erro SHALL satisfazer `errors.Is(err, minio.ErrNotFound)`

#### Scenario: Delete
- **WHEN** `Delete` é chamado com uma key existente
- **THEN** downloads subsequentes da key SHALL retornar `ErrNotFound`

### Requirement: Telemetria Plugável e Erros Sentinel
As operações SHALL emitir spans (`minio.Upload`, `minio.Download`, `minio.Delete`) e métricas de duração `storage_operation_duration_ms` com labels `operation` e `status`, usando as interfaces de `observability`. O pacote SHALL exportar os sentinelas `ErrClosed` e `ErrNotFound`. Atributos SHALL NOT incluir a key do objeto (cardinalidade).

#### Scenario: Métrica de operação
- **WHEN** um `Upload` é executado
- **THEN** a métrica `storage_operation_duration_ms` SHALL ser emitida com `operation=upload` e `status=success|error`

### Requirement: Lifecycle Padronizado
O sistema SHALL expor `Shutdown(ctx) error` idempotente (no-op de recursos, pois o cliente é stateless HTTP) após o qual operações SHALL retornar `ErrClosed`. `HealthCheck(ctx)` SHALL verificar a alcançabilidade do bucket.

#### Scenario: Operação após shutdown
- **WHEN** qualquer operação é chamada após `Shutdown`
- **THEN** o erro SHALL satisfazer `errors.Is(err, minio.ErrClosed)`

#### Scenario: Shutdown idempotente
- **WHEN** `Shutdown(ctx)` é chamado duas vezes
- **THEN** a segunda chamada SHALL retornar sem erro e sem bloquear

#### Scenario: HealthCheck
- **WHEN** `HealthCheck(ctx)` é chamado com o servidor alcançável
- **THEN** SHALL retornar nil; com o servidor inalcançável, SHALL retornar erro
