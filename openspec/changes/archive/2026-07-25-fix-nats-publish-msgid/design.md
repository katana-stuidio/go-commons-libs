# Design: fix-nats-publish-msgid

## Context

O JetStream deduplica mensagens pelo header `Nats-Msg-Id` dentro da janela
`Duplicates` do stream (default 2min). O mecanismo existe no servidor; o cliente o
sabota gerando ID novo por tentativa. Decisão já tomada em discussão com o usuário:
implementar "Nível 1" (retry idempotente) + "Nível 2" (idempotency key do caller);
descartar hash de payload (falso positivo) e outbox (futuro).

## Goals / Non-Goals

**Goals:** retry idempotente; caller pode fornecer Msg-ID; janela de dedup
configurável; zero breaking changes.

**Non-Goals:** outbox; mudança em `PublishMsg` além de doc; fixes não relacionados
do módulo nats.

## Decisions

### D1 — ID gerado uma vez fora do closure
```go
msgID := nuid.Next() // ou o ID do caller
return c.publish(ctx, "nats.Publish", subject, func() (*n.PubAck, error) {
    return c.js.Publish(subject, payload, n.MsgId(msgID))
})
```
Corrige o bug sem tocar na API.

### D2 — Functional option variadic, em vez de novo método ou struct de options
`Publish(ctx, subject, payload, opts ...PublishOption)` com
`func WithMsgID(id string) PublishOption`. Variadic é **source-compatible** (chamadas
antigas compilam); functional options é o padrão idiomático Go para extensão futura.
- **Alternativa:** método novo `PublishWithOptions(ctx, subject, payload, PublishOptions)`.
  Rejeitada — duplica superfície de API para um parâmetro só.
- **Alternativa:** mudar assinatura para struct de options (breaking). Rejeitada —
  desnecessária com variadic.

### D3 — `StreamConfig.Duplicates time.Duration` mapeado 1:1
Zero value omite o campo (default do servidor). Documentado que a deduplicação por
Msg-ID só vale dentro da janela.

### D4 — `PublishMsg` permanece como está
Já define o header uma única vez (guarda `Get == ""`); seu comportamento é correto
para retry. Apenas godoc reforçando que o caller não deve reutilizar o `*n.Msg`
concorrentemente.

## Risks / Trade-offs

- [Caller fornece Msg-ID vazio via `WithMsgID("")`] → tratado como "não fornecido",
  cai no default `nuid`. Documentado.
- [Dois eventos de domínio distintos com mesmo ID do caller] → segundo é deduplicado
  (descartado pelo servidor com ack de sucesso). É a semântica esperada de
  idempotency key; documentado no godoc de `WithMsgID`.
- [Retry após expirar a janela `Duplicates`] → duplicata possível; limitação do
  protocolo, documentada.
