# Delta Spec: observability-core (fix-ghost-tests)

## ADDED Requirements

### Requirement: Testes Determinísticos de Erro
Testes de caminho de erro do pacote SHALL ser determinísticos e capazes de falhar: proibido teste que apenas loga (`t.Log`) no caminho de erro esperado, retorna silenciosamente quando o setup falha, ou afirma cobertura de um branch que não é exercitado. Skip explícito por dependência externa ausente (ex.: `t.Skipf` sem Docker) é aceitável; falha silenciosa não é.

#### Scenario: Teste de erro falha na regressão
- **WHEN** o comportamento testado regride (ex.: `HealthCheck` passa a retornar nil sem conexão)
- **THEN** o teste correspondente SHALL falhar

#### Scenario: Sem retorno silencioso
- **WHEN** o setup de um teste unitário falha em ambiente válido
- **THEN** o teste SHALL falhar ou dar skip explícito — nunca passar silenciosamente
