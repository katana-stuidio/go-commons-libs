# Design: add-minio-connector

## Context

Sétimo conector da lib. Padrões consolidados a seguir: `New(ctx, cfg, obs)`
fail-fast, sentinelas com `errors.Is`, spans + métricas de duração nas operações,
`Shutdown(ctx)` idempotente, testes unitários sem servidor + integração com
testcontainers (GenericContainer — não há módulo oficial MinIO no testcontainers-go
v0.43; imagem `minio/minio`).

## Goals / Non-Goals

**Goals:** upload/download/delete com telemetria; config 100% via ambiente;
zero valores hardcoded de conexão; contrato idêntico aos demais conectores.

**Non-Goals:** features avançadas de S3; abstração multi-backend.

## Decisions

### D1 — `ConfigFromEnv` separado de `New`, em vez de New ler env
`New` recebe `Config` explícita (testável, sem hidden dependency em ambiente);
`ConfigFromEnv()` é o helper documentado para produção. Variáveis:
obrigatórias `MINIO_ENDPOINT`, `MINIO_ACCESS_KEY`, `MINIO_SECRET_KEY`,
`MINIO_BUCKET`; opcionais `MINIO_USE_SSL` (default `false` só aqui — parsing de
env, não hardcode de conexão), `MINIO_REGION`, `MINIO_AUTO_CREATE_BUCKET`.
Erro agrega TODAS as ausentes numa única mensagem (`errors.Join`).

### D2 — Sem defaults de conexão (diferente dos outros conectores)
Requisito explícito do usuário: endpoint/credenciais/bucket são obrigatórios.
`Config.validate()` rejeita vazios — falha rápida e clara em vez de conectar em
`localhost` por engano em produção.

### D3 — `Download` retorna `io.ReadCloser` (streaming), não `[]byte`
Arquivos podem ser grandes; streaming é o default seguro. Godoc documenta que o
caller DEVE fechar. Helpers de conveniência ficam para quando houver necessidade.

### D4 — `Shutdown(ctx)` no-op documentado
minio-go é um cliente HTTP stateless (sem conexões persistentes próprias);
`Shutdown` existe para simetria de contrato (Onda 2) e fecha o ciclo via
`sync.Once` marcando `closed` (operações subsequentes → `ErrClosed`).

### D5 — `ErrNotFound` mapeado de `minio.ErrorResponse.Code == "NoSuchKey"`
Chamadores distinguem "arquivo não existe" de erro de infra via `errors.Is`.

### D6 — Telemetria no padrão dos demais módulos
Spans `minio.Upload`/`minio.Download`/`minio.Delete` com atributo
`storage.bucket` (sem key do objeto — cardinalidade); métricas
`storage_operation_duration_ms` com labels `operation` e `status` (mesmo estilo
do redis); erros via `RecordError` + status Error no span.

## Risks / Trade-offs

- [Credenciais em env aparecem em `/proc` e crash dumps] → inerente ao modelo
  12-factor escolhido; documentado não logar a Config.
- [`UseSSL=false` default pode expor tráfego] → documentado: true em produção;
  false existe para dev local/CI (mesmo trade-off aceito nos demais conectores).
- [Bucket ausente sem AutoCreateBucket falha o New] → comportamento desejado
  (fail-fast), espelhando `AutoCreateTable` do clickhouse.
