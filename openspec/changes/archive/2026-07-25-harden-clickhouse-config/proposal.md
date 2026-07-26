# Proposal: harden-clickhouse-config

## Why

O conector ClickHouse é o único módulo **sem nenhuma opção de segurança de conexão**:
`Config` não expõe `Username`, `Password`, TLS nem `DialTimeout`, e a conexão é
montada só com `Addr`+`Database` — plaintext e sem credenciais
(`clickhouse/clickhouse.go:124-127`). Inconsistência grave de postura: `nats.Config`
tem User/Password/Token/NKey/Creds/TLSConfig e `redis.Config` tem Password/TLSConfig
(achado 🟠 alto — `analise-codigo.html`, seções 2 e 7). A janela sem consumidores em
produção permite endurecer a API agora. A falta de auth inclusive já impactou os
testes de integração (workaround `CLICKHOUSE_SKIP_USER_SETUP=1`).

## What Changes

- **Config (adições):** `Username` (default `default`), `Password` (default vazio),
  `TLSConfig *tls.Config` (nil = plaintext; injetado pelo caller, mesmo padrão do
  redis), `DialTimeout time.Duration` (default 5s).
- **Refactor interno testável:** extrair a montagem de `*clickhouse.Options` para um
  método interno (`cfg.options()` ou similar), permitindo teste unitário da montagem
  de auth/TLS/timeout sem servidor.
- **Testes de integração:** conexão autenticada (servidor com senha) e conexão TLS
  (certificado self-signed gerado no teste, `InsecureSkipVerify` apenas no teste).
- Remover o workaround `CLICKHOUSE_SKIP_USER_SETUP=1` dos testes existentes, usando
  credenciais explícitas.
- Godoc: exemplos de configuração segura; nota de que plaintext sem senha é adequado
  apenas para desenvolvimento local.

## Capabilities

### New Capabilities

(nenhuma)

### Modified Capabilities

- `clickhouse-connector`: a requirement "Configuração ClickHouse" ganha os campos de
  segurança; nova requirement "Conexão Segura" (auth, TLS, timeout de dial).

## Non-goals

- **Não** remover `atomicBool`/`noopSpan` caseiros, renomear campo `close` ou
  padronizar lifecycle (change `standardize-lifecycle`, próximo da Onda 2).
- **Não** suportar mTLS com client certificates gerenciados pela lib (o caller injeta
  o `*tls.Config` pronto — pode incluir certs, sem código adicional).
- **Não** adicionar compression, protocolo HTTP ou múltiplos endpoints (futuro, se
  houver demanda).
- **Não** corrigir o nil-deref de `HealthCheck` em `Store` zero-value
  (`standardize-lifecycle`).

## Impact

- **Código:** `clickhouse/clickhouse.go`, `clickhouse/clickhouse_test.go`,
  `clickhouse/clickhouse_integration_test.go`.
- **API pública:** adições compatíveis na `Config` (sem breaking).
- **Specs:** delta em `clickhouse-connector` (1 MODIFIED, 1 ADDED).
- **Comportamento:** defaults preservam o comportamento atual (user `default`, sem
  senha, plaintext) — nenhuma migração necessária.
