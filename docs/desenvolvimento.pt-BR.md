# Desenvolvimento

[English](desenvolvimento.md) · **Português**

```bash
make build     # compila ./gh-openapi
make test      # go test ./...
make vet       # go vet ./...
make e2e       # contra Mealie e Gitea de teste (veja CONTRIBUTING.md)
make changelog # gera o CHANGELOG.md (exige git-cliff)
make install   # instala a extensão local: gh extension install .
gh openapi help
```

Estrutura:

- `main.go` — ponto de entrada, só repassa os argumentos
- `cmd/` — comandos `init`, `list`, `show`, `call`, `api`, `mcp` e os gerados por API
  registrada (testáveis sem subir o processo)
- `internal/spec/` — carga da spec (política de `$ref`, versão, conversão do
  Swagger 2.0, instantâneo, avisos de validação) e busca de operações
- `internal/registry/` — APIs registradas por nome e arquivo de apelidos
- `internal/catalog/` — nome de cada operação (verbos, desempate, apelidos,
  forma MCP) e as entradas dela (parâmetros, campos do corpo)
- `internal/invoke/` — monta, valida contra o schema e envia a requisição,
  com a credencial da API (só na origem presa) ou a regra de token do `gh`
- `internal/credential/` — esquemas enviáveis da spec, `security`, origem e
  nome da variável (sem I/O)
- `internal/mcpserver/` — servidor MCP (`github.com/modelcontextprotocol/go-sdk`):
  uma tool por operação, schema de entrada a partir da spec; nome,
  validação, credencial e envio vêm de `catalog` e `invoke`
- `internal/keystore/` — credencial no chaveiro do sistema
  (`github.com/zalando/go-keyring`; login pelo navegador em várias partes,
  com troca atômica), trava entre processos e credencial efetiva
- `internal/oauth/` — login pelo navegador (descoberta OIDC, PKCE, receptor
  em loopback, troca, renovação, navegador), só biblioteca padrão;
  `oauth/oauthtest` é o provedor falso dos testes
- `testdata/` — specs de exemplo usadas nos testes
- `e2e/`, `scripts/mealie-ci.sh` e `scripts/gitea-ci.sh` — testes contra um
  Mealie e um Gitea (Swagger 2.0) descartáveis (`make e2e`)
- `docs/specs/` — especificações; regras de trabalho em `CLAUDE.md`
- `.github/workflows/ci.yml` — vet, testes e e2e em PR e na `main`
- `.github/workflows/release.yml` — a cada tag `v*`, publica binários
  pré-compilados (`cli/gh-extension-precompile`)

## Release

```bash
git tag v0.1.0 && git push origin v0.1.0
```

Depois, qualquer pessoa instala com `gh extension install 0xHackerSpace/gh-openapi`.

## GIFs de demonstração

Os GIFs do README são gravados com o [VHS](https://github.com/charmbracelet/vhs)
a partir dos tapes em [`demo/`](demo/); o `demo/setup.sh` traz o comando para
gerá-los de novo.
