# Design: harden-clickhouse-config

## Context

`nats` é a referência interna de configuração de segurança (User/Password/Token/
NKey/Creds/TLSConfig) e `redis` injeta `*tls.Config` pronto. ClickHouse precisa do
mínimo equivalente: auth básica + TLS + dial timeout. clickhouse-go v2 suporta
nativamente `Auth{Username, Password, Database}`, `TLS *tls.Config` e `DialTimeout`.

## Goals / Non-Goals

**Goals:** paridade de postura de segurança com os demais conectores; montagem de
opções testável sem servidor; integração provando auth e TLS reais.

**Non-Goals:** lifecycle, mTLS gerenciado, features extras do driver.

## Decisions

### D1 — `TLSConfig *tls.Config` injetado, em vez de flag `Secure bool`
Mesmo padrão do `redis.Config`: o caller controla certs, CAs e versões; a lib não
opina. nil = plaintext (preserva comportamento atual). `InsecureSkipVerify` jamais é
setado pela lib — só aparece em testes.
- **Alternativa:** `Secure bool` + `InsecureSkipVerify bool`. Rejeitada — menos
  flexível e incentiva bypass de verificação.

### D2 — `Username` default `default`, `Password` default `""`
São os defaults do próprio ClickHouse; comportamento idêntico ao atual para quem não
configurar nada (sem breaking de fato).

### D3 — `DialTimeout` default 5s
Explicitar evita o default implícito do driver (1s, curto demais para redes
reais/latência de container). `<= 0` → 5s, seguindo o padrão dos demais defaults.

### D4 — Extrair `cfg.options()` para testabilidade
A montagem de `*clickhouse.Options` vira método interno puro: unit tests validam
auth/TLS/timeout sem subir servidor; `New` apenas consome. Também elimina o risco de
drift entre o que se configura e o que se testa.

### D5 — Testes TLS com self-signed gerado em runtime
O teste gera CA+cert (stdlib `crypto/x509`), monta no container via configuração do
servidor e conecta com `tls.Config{InsecureSkipVerify: true}` — prova o caminho TLS
ponta a ponta sem infra de certificados. Auth testado com `CLICKHOUSE_PASSWORD`
(usando as novas credenciais da Config, eliminando o workaround
`CLICKHOUSE_SKIP_USER_SETUP=1`).

## Risks / Trade-offs

- [Cert self-signed em teste não valida cadeia de confiança] → aceito; o que se
  valida é que a lib repassa o `*tls.Config` e estabelece canal TLS. Validação de
  cadeia é responsabilidade do caller.
- [Senha em Config pode vazar em logs do caller] → documentado: nunca logar Config;
  a lib não loga credenciais.
