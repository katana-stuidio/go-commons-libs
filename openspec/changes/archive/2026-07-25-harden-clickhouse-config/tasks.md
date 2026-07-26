# Tasks: harden-clickhouse-config

## 1. Config e Montagem de Opções

- [x] 1.1 Adicionar `Username`, `Password`, `TLSConfig *tls.Config` e `DialTimeout` à `Config` com godoc e defaults em `setDefaults()` (`Username`: `default`; `DialTimeout`: 5s; `TLSConfig`: nil)
- [x] 1.2 Extrair a montagem de `*clickhouse.Options` para método interno puro (ex.: `func (c *Config) options() *clickhouse.Options`) repassando Auth completa, TLS e DialTimeout; `New` passa a consumi-lo
- [x] 1.3 Godoc do pacote/Config: plaintext sem senha é adequado apenas para desenvolvimento local; nunca logar a Config (credenciais)

## 2. Testes Unitários

- [x] 2.1 Testar `options()`: Username/Password/TLSConfig/DialTimeout repassados fielmente; defaults corretos
- [x] 2.2 `go test -race ./clickhouse/...` verde (unitários)

## 3. Testes de Integração

- [x] 3.1 Remover `CLICKHOUSE_SKIP_USER_SETUP=1` dos testes existentes; container passa a usar `CLICKHOUSE_PASSWORD` e os testes conectam com `Username`/`Password` da nova Config
- [x] 3.2 Novo teste: auth com credenciais válidas conecta; credenciais inválidas falham o `New` com erro descritivo
- [x] 3.3 Novo teste TLS: gerar CA+self-signed em runtime (crypto/x509), configurar o container para TLS na porta nativa (9440), conectar com `TLSConfig{InsecureSkipVerify: true}` (apenas no teste) e fazer ping/insert/select
- [x] 3.4 `go test -race -count=1 ./clickhouse/...` verde com Docker (integração rodando de verdade)

## 4. Verificação Final

- [x] 4.1 `gofmt -l .` vazio, `go vet ./...` verde, `go build ./...` verde
- [x] 4.2 Confirmar que a conexão default (sem auth/TLS) continua funcionando (regressão dos testes existentes)
