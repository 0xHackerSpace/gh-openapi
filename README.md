# gh-openapi

Extensão do [GitHub CLI](https://cli.github.com) (`gh`), escrita em Go com
[go-gh](https://github.com/cli/go-gh).

## Uso

Lê uma especificação OpenAPI 3.0 ou 3.1 (arquivo ou URL, JSON ou YAML) e
permite explorar e chamar as operações mapeadas.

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

**Registro por nome:** registre a API uma vez e use o nome no lugar da spec.
O registro guarda uma cópia da spec e o endereço base das chamadas, fixados
no momento do registro, em `<config do gh>/openapi/apis/` (respeita
`GH_CONFIG_DIR`). Nunca guarda credencial.

```bash
gh openapi api add mealie https://mealie.exemplo/openapi.json   # mostra o que ficou valendo
gh openapi list mealie
gh openapi call mealie get_app_info_api_app_about_get --dry-run
gh openapi api list | api show mealie | api remove mealie
gh openapi api refresh mealie        # relê a origem; mudança de host pede confirmação (--yes)
```

O endereço base é o `--server` informado; senão o primeiro `servers`
absoluto da spec; senão o derivado da URL de origem. Um nome registrado vence
um arquivo de mesmo nome (`./nome` usa o arquivo). Referências `$ref`
externas só são seguidas dentro da origem da spec (mesmo esquema, host e
porta, ou arquivos sob a pasta da spec), também no uso direto por caminho ou
URL.

**Autenticação:** o token do `gh` só é enviado por `https`:

- o login de `github.com` vai só para `github.com`, `api.github.com`,
  `uploads.github.com` e `codeload.github.com`, inclusive em redirect `https`
  entre eles (ex.: tarball e zipball); qualquer outro `*.github.com` fica sem
  token;
- outro host que o `gh` conhece (configurado no `gh` ou em `GH_HOST`, como um
  GitHub Enterprise, `*.ghe.com` ou `github.localhost`) recebe o próprio token
  só no host exato, sem subdomínio; um `api_host` diferente do host fica sem
  token, e a porta não é conferida;
- `http` e qualquer outro host nunca recebem o token, mesmo com
  `GH_ENTERPRISE_TOKEN` no ambiente. Um redirect que levaria o token para eles
  não é seguido: o `call` falha com o destino. `--dry-run` não mostra o token.

Para qualquer outra API a requisição vai sem credencial; use
`-H "Authorization: ..."`, que é enviado como informado.

## Desenvolvimento

```bash
make build     # compila ./gh-openapi
make test      # go test ./...
make install   # instala a extensão local: gh extension install .
gh openapi help
```

Estrutura:

- `main.go` — ponto de entrada, só repassa os argumentos
- `cmd/` — comandos `list`, `show`, `call` e `api` (testáveis sem subir o processo)
- `internal/spec/` — carga da spec (política de `$ref`, versão, instantâneo,
  avisos de validação) e busca de operações
- `internal/registry/` — APIs registradas por nome
- `testdata/` — specs de exemplo usadas nos testes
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
