# Tasks: fix-nats-publish-msgid

## 1. Fix do Retry Idempotente

- [x] 1.1 `Publish`: gerar o Msg-ID uma vez fora do closure de retry (default `nuid.Next()`), todas as tentativas usam o mesmo ID

## 2. API de Idempotency Key

- [x] 2.1 Criar tipo `PublishOption` e função `WithMsgID(id string) PublishOption`; `Publish` aceita `opts ...PublishOption` (source-compatible); ID vazio cai no default `nuid`
- [x] 2.2 Godoc de `Publish`, `WithMsgID` e `PublishMsg` documentando: idempotência de retry, semântica de idempotency key (mesmo ID → dedup com ack de sucesso), limitação da janela `Duplicates`, e não-reutilização concorrente de `*n.Msg`

## 3. Janela de Dedup no StreamConfig

- [x] 3.1 Adicionar campo `Duplicates time.Duration` a `StreamConfig` com godoc e mapeá-lo em `EnsureStream` (zero value omite)

## 4. Testes

- [x] 4.1 Unitário: `WithMsgID("")` cai no nuid; opção aplicada corretamente (testar a função de aplicação de options sem servidor)
- [x] 4.2 Integração (testcontainers): publicar com `WithMsgID("id-fixo")` duas vezes no mesmo stream → `SELECT`/fetch do stream mostra exatamente 1 mensagem
- [x] 4.3 Integração: retry com ID estável — publicar em stream com consumidor lento/indisponível simulando ack perdido, ou validar via `StreamInfo` que não há duplicata ao republicar o mesmo ID após restart do cliente
- [x] 4.4 Integração: `EnsureStream` com `Duplicates` customizado → `StreamInfo` confirma a janela configurada
- [x] 4.5 `go test -race ./nats/...` verde (unitários + integração com Docker)

## 5. Verificação Final

- [x] 5.1 `gofmt -l .` vazio, `go vet ./...` verde, `go build ./...` verde
- [x] 5.2 Confirmar que chamadas existentes de `Publish(ctx, subject, payload)` compilam sem alteração (source-compatible) — `go build ./...` + exemplos em `examples/` compilam
