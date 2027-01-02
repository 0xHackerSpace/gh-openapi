# Referência de comandos

[English](referencia.md) · **Português**

`<spec>` é o nome de uma API registrada, um arquivo local ou uma URL http(s).
`<op>` é o `operationId` ou `"METHOD /path"`. A ajuda embutida
(`gh openapi help`) é a fonte completa.

| Comando | O que faz |
|---|---|
| `gh openapi list <spec> [--tag T] [--filter TEXTO]` | lista as operações |
| `gh openapi init [ARQUIVO] [--title TEXTO] [--server URL] [--component NOME]... [--force]` | grava um template mínimo de OpenAPI 3.1 |
| `gh openapi show <spec> <op>` | parâmetros e corpo da operação, com restrições e descriptions |
| `gh openapi component:schemas <spec> [NOME]` | lista os schemas de `components.schemas`, ou mostra um ([schemas](schemas.pt-BR.md)) |
| `gh openapi call <spec> <op> [flags]` | chama a operação |
| `gh openapi <api> <recurso...> <verbo> [flags]` | comando gerado (API registrada) |
| `gh openapi api add <nome> <origem> [--server URL \| --server-item N --server-var nome=valor...] [--force] [--yes]` | registra |
| `gh openapi api list \| show <nome> \| remove <nome>` | consulta e remove |
| `gh openapi api refresh <nome> [--yes]` | relê a origem |
| `gh openapi api login <nome> [--scheme NOME]` | guarda o token no chaveiro (um login por esquema; repita com `--scheme` para esquemas que vão juntos) |
| `gh openapi api login <nome> --web --client-id ID [--issuer URL \| --auth-url URL --token-url URL] [--scope ESCOPO]...` | login pelo navegador |
| `gh openapi api logout <nome>` / `api status [<nome>]` | apaga / mostra a origem da credencial |
| `gh openapi mcp <api> [--upload-dir PASTA]...` | servidor MCP |

## Flags fixas de `call` (e dos comandos gerados)

| Flag | Efeito |
|---|---|
| `-p, --param [in:]nome=valor` | parâmetro de path, query ou header (repetível); `in:` (`path`, `query`, `header`) escolhe um de dois parâmetros com o mesmo nome |
| `-f, --field chave=valor` | campo do corpo JSON; `campo=@CAMINHO` envia arquivo |
| `--input arquivo` | corpo inteiro (`-` lê da entrada padrão) |
| `-H, --header K:V` | header (repetível) |
| `--server URL` | troca o servidor da spec, também o `servers` da operação ou do caminho; URL http(s) absoluta sem usuário, senha, query nem fragmento |
| `--server-var nome=valor` | valor de uma variável da lista de `servers` que vale (repetível); conferido contra o `enum` |
| `--server-item N` | item `N` (a partir de 1, como o `show` numera) da lista de `servers` que vale |
| `--dry-run` | mostra a requisição sem enviar |
| `--yes` | envia DELETE sem perguntar |
| `--paginate`, `--max-pages`, `--max-items` | [paginação](paginacao.pt-BR.md) |
| `--max-upload N` | teto de upload em MiB ([upload](upload.pt-BR.md)) |

## Variáveis de ambiente

| Variável | Uso |
|---|---|
| `GH_OPENAPI_TOKEN_<NOME>` | token da API (nome em maiúsculas, `-` vira `_`), no lugar do chaveiro, para o primeiro esquema enviável |
| `GH_OPENAPI_TOKEN__<NOME>__<ESQUEMA>` | token de um esquema (esquema em maiúsculas, todo caractere fora de `A-Z0-9` vira `_`); vem antes de `GH_OPENAPI_TOKEN_<NOME>` e do chaveiro |
| `GH_CONFIG_DIR` | pasta de configuração do `gh` onde fica o registro |
| `GH_BROWSER`, `BROWSER` | navegador do login `--web` |

## Detalhes

Lê uma especificação Swagger 2.0, OpenAPI 3.0 ou 3.1 (arquivo ou URL, JSON
ou YAML) e permite explorar e chamar as operações mapeadas.

```bash
S=https://raw.githubusercontent.com/github/rest-api-description/main/descriptions/api.github.com/api.github.com.json

gh openapi list $S --filter "repos/get"          # operações (id, método, caminho, resumo)
gh openapi list $S --tag repos                   # filtra por tag
gh openapi show $S repos/get                     # parâmetros e corpo da operação
gh openapi component:schemas $S repository       # um schema de components.schemas
gh openapi call $S repos/get -p owner=cli -p repo=cli
gh openapi call $S issues/create -p owner=O -p repo=R -f title="Bug" --dry-run
```

A operação é indicada pelo `operationId` ou por `"METHOD /path"`. Parâmetros
de path, query e header vão em `-p nome=valor` (`-p <in>:nome=valor` quando
dois têm o mesmo nome); o corpo JSON vai em `-f`
(repetível) ou `--input arquivo`. `--server URL` troca o servidor da spec,
também o `servers` da operação ou do caminho.
`show` e o `--help` dos comandos gerados mostram cada parâmetro e campo com
as restrições (format, pattern, limites, default...) e a primeira linha do
description. O `show` também mostra, abaixo de cada parâmetro, media type do
corpo e campo do corpo, os exemplos que a spec declara (`example: <JSON>` ou
`example <nome>: <JSON>`), no máximo 3 por item, cada um cortado em até 2.000
caracteres, sem partir um escape; um `externalValue` aparece como a URL e nunca é buscado.
`component:schemas` lista os schemas de `components.schemas` ou
mostra um, com as operações que o usam. Veja
[Schemas de components](schemas.pt-BR.md).

Operação marcada `deprecated` na spec mostra `[deprecated]` no começo do resumo
no `list` (`--filter` não pesquisa a marca), e o `show` diz isso; parâmetro
deprecated tem `deprecated` na linha dele. Toda chamada de uma delas (comando
gerado ou `call`, também com `--dry-run`) que passa pela validação escreve
`warning: deprecated operation: METHOD /path` no stderr, inclusive quando o
DELETE é depois recusado ou cancelado; saída e código de saída não mudam, e não
há flag para calar o aviso. O `show` lista os links de
`externalDocs` da operação, das tags dela e da API, e
`component:schemas <spec> NOME` o do schema: só URL `http` ou `https` absoluta,
sem usuário e senha, e nunca buscada.
