# Delta Spec: adapter (fix-docs-and-license)

## ADDED Requirements

### Requirement: Documentação Fiel à Assinatura do Construtor
O construtor do adaptador SHALL ter assinatura `New(cfg Config) (observability.Observability, error)`. Toda documentação e exemplo do repositório (README, godoc, exemplos) SHALL refletir essa assinatura, incluindo o tratamento do `error` retornado — exemplos SHALL ser compiláveis como escritos.

#### Scenario: Exemplo do README compila
- **WHEN** um usuário copia o exemplo de uso do adaptador do README
- **THEN** o código SHALL ser compilável, incluindo a atribuição e checagem do `error`

#### Scenario: Assinatura documentada
- **WHEN** a assinatura de `New` muda em um change futuro
- **THEN** o mesmo change SHALL atualizar README e exemplos afetados
