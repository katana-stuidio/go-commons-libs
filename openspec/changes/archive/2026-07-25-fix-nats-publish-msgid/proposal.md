# Proposal: fix-nats-publish-msgid

## Why

O retry de `Publish` gera um **novo Msg-ID a cada tentativa** — `nuid.Next()` é
avaliado dentro do closure de retry (`nats/nats.go:211-215`). Se o publish original
foi aceito pelo servidor mas o ack se perdeu (timeout → erro transient), o retry usa
ID diferente e o JetStream armazena uma **mensagem duplicada**, anulando a
deduplicação nativa por `Nats-Msg-Id` (achado 🟠 alto — `analise-codigo.html`,
seção 2). A API também não permite que o caller forneça seu próprio ID de
idempotência (ex.: ID do evento de domínio), proteção end-to-end que a janela sem
consumidores em produção permite adicionar sem custo de migração.

## What Changes

- **Fix:** o Msg-ID é gerado **uma vez por operação de publish**, fora do closure de
  retry — todas as tentativas usam o mesmo ID e o JetStream deduplica retries
  duplicados dentro da janela `Duplicates` do stream.
- **API (adição, não-breaking):** opção funcional `PublishOption` com
  `WithMsgID(id string)`; `Publish` vira
  `Publish(ctx, subject, payload, opts ...PublishOption)`. Chamadas existentes
  continuam compilando inalteradas (default: `nuid`).
- **StreamConfig (adição):** campo `Duplicates time.Duration` mapeado para
  `n.StreamConfig.Duplicates`, permitindo configurar a janela de deduplicação no
  `EnsureStream` (zero value = default do servidor, 2min).
- Godoc de `Publish`/`PublishMsg` documentando a semântica de idempotência e a
  limitação da janela de dedup (fora da janela, duplicata pode ocorrer).

## Capabilities

### New Capabilities

(nenhuma)

### Modified Capabilities

- `nats-connector`: a requirement "Unique Message IDs" passa a exigir ID estável por
  operação de publish (idempotência de retry) e suporte a ID fornecido pelo caller;
  nova requirement "Janela de Deduplicação Configurável" para `StreamConfig.Duplicates`.

## Non-goals

- **Não** mudar a mutação do `*n.Msg` do caller em `PublishMsg` (documentada como
  achado baixo; evitar breaking).
- **Não** implementar hash de payload como ID (falso positivo em mensagens idênticas
  legítimas — descartado na discussão de design).
- **Não** implementar transactional outbox (documentado como limitação futura).
- **Não** corrigir overflow do backoff nem TOCTOU do `EnsureStream` (achados médios —
  candidatos a change futuro na Onda 2).

## Impact

- **Código:** `nats/nats.go` (`Publish`, nova `PublishOption`/`WithMsgID`,
  `StreamConfig.Duplicates`, `EnsureStream`), `nats/nats_test.go` e/ou
  `nats/nats_integration_test.go` (dedup real com mesmo ID).
- **API pública:** adições compatíveis (variadic option + campo de struct).
- **Specs:** delta em `nats-connector` (1 MODIFIED, 1 ADDED).
