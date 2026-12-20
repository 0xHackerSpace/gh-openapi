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
| `gh openapi api add <nome> <origem> [--server URL] [--force] [--yes]` | registra |
| `gh openapi api list \| show <nome> \| remove <nome>` | consulta e remove |
| `gh openapi api refresh <nome> [--yes]` | relê a origem |
| `gh openapi api login <nome> [--scheme NOME]` | guarda o token no chaveiro |
| `gh openapi api login <nome> --web --client-id ID [--issuer URL \| --auth-url URL --token-url URL] [--scope ESCOPO]...` | login pelo navegador |
| `gh openapi api logout <nome>` / `api status [<nome>]` | apaga / mostra a origem da credencial |
| `gh openapi mcp <api> [--upload-dir PASTA]...` | servidor MCP |

## Flags fixas de `call` (e dos comandos gerados)

| Flag | Efeito |
|---|---|
| `-p, --param nome=valor` | parâmetro de path, query ou header (repetível) |
| `-f, --field chave=valor` | campo do corpo JSON; `campo=@CAMINHO` envia arquivo |
| `--input arquivo` | corpo inteiro (`-` lê da entrada padrão) |
| `-H, --header K:V` | header (repetível) |
| `--server URL` | troca o servidor da spec |
| `--dry-run` | mostra a requisição sem enviar |
| `--yes` | envia DELETE sem perguntar |
| `--paginate`, `--max-pages`, `--max-items` | [paginação](paginacao.pt-BR.md) |
| `--max-upload N` | teto de upload em MiB ([upload](upload.pt-BR.md)) |

## Variáveis de ambiente

| Variável | Uso |
|---|---|
| `GH_OPENAPI_TOKEN_<NOME>` | token da API (nome em maiúsculas, `-` vira `_`), no lugar do chaveiro |
| `GH_CONFIG_DIR` | pasta de configuração do `gh` onde fica o registro |
| `GH_BROWSER`, `BROWSER` | navegador do login `--web` |
