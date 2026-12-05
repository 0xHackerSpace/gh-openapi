# gh-openapi

Extensão do [GitHub CLI](https://cli.github.com) (`gh`), escrita em Go com
[go-gh](https://github.com/cli/go-gh).

## Uso

Lê uma especificação OpenAPI 3.x (arquivo ou URL, JSON ou YAML) e permite
explorar e chamar as operações mapeadas.

```bash
S=https://raw.githubusercontent.com/github/rest-api-description/main/descriptions/api.github.com/api.github.com.json

gh openapi list $S --filter "repos/get"          # operações (id, método, caminho, resumo)
gh openapi list $S --tag repos                   # filtra por tag
gh openapi show $S repos/get                     # parâmetros e corpo da operação
gh openapi call $S repos/get -p owner=cli -p repo=cli
gh openapi call $S issues/create -p owner=O -p repo=R -f title="Bug" --dry-run
```

A operação é indicada pelo `operationId` ou por `"METHOD /path"`. Parâmetros
de path, query e header vão em `-p nome=valor`; o corpo JSON vai em `-f`
(repetível) ou `--input arquivo`. `--server URL` troca o servidor da spec.

**Autenticação:** o token do `gh` só é enviado por `https` e só para o host
dele, normalizado como o `gh` faz: `github.com` e seus subdomínios (ex.:
`api.github.com`, `uploads.github.com`, com o login de `github.com`) ou um host
que o `gh` conhece (configurado no `gh` ou em `GH_HOST`), cada um com o
próprio token. `http` e outros hosts não recebem o token, mesmo com
`GH_ENTERPRISE_TOKEN` no ambiente, e `--dry-run` não o mostra. Um redirect que
levaria o token para `http`, outro host ou subdomínio não é seguido: o `call`
falha com o destino. Para qualquer outra API a requisição vai sem credencial;
use `-H "Authorization: ..."`, que é enviado como informado.

## Desenvolvimento

```bash
make build     # compila ./gh-openapi
make test      # go test ./...
make install   # instala a extensão local: gh extension install .
gh openapi help
```

Estrutura:

- `main.go` — ponto de entrada, só repassa os argumentos
- `cmd/` — comandos `list`, `show` e `call` (testáveis sem subir o processo)
- `internal/spec/` — carga da spec e busca de operações
- `testdata/` — spec de exemplo usada nos testes
- `e2e/` e `scripts/mealie-ci.sh` — testes contra um Mealie descartável (`make e2e`)
- `docs/specs/` — especificações; regras de trabalho em `CLAUDE.md`
- `.github/workflows/ci.yml` — vet, testes e e2e em PR e na `main`
- `.github/workflows/release.yml` — a cada tag `v*`, publica binários
  pré-compilados (`cli/gh-extension-precompile`)

## Release

```bash
git tag v0.1.0 && git push origin v0.1.0
```

Depois, qualquer pessoa instala com `gh extension install IanOliv/gh-openapi`.
