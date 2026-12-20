# Command reference

**English** · [Português](referencia.pt-BR.md)

`<spec>` is the name of a registered API, a local file or an http(s) URL.
`<op>` is the `operationId` or `"METHOD /path"`. The built-in help
(`gh openapi help`) is the complete source.

| Command | What it does |
|---|---|
| `gh openapi list <spec> [--tag T] [--filter TEXT]` | lists the operations |
| `gh openapi init [FILE] [--title TEXT] [--server URL] [--component NAME]... [--force]` | writes a minimal OpenAPI 3.1 template |
| `gh openapi show <spec> <op>` | the operation's parameters and body, with constraints and descriptions |
| `gh openapi component:schemas <spec> [NAME]` | lists the schemas in `components.schemas`, or shows one ([schemas](schemas.md)) |
| `gh openapi call <spec> <op> [flags]` | calls the operation |
| `gh openapi <api> <resource...> <verb> [flags]` | generated command (registered API) |
| `gh openapi api add <name> <source> [--server URL] [--force] [--yes]` | registers |
| `gh openapi api list \| show <name> \| remove <name>` | queries and removes |
| `gh openapi api refresh <name> [--yes]` | rereads the source |
| `gh openapi api login <name> [--scheme NAME]` | stores the token in the keychain |
| `gh openapi api login <name> --web --client-id ID [--issuer URL \| --auth-url URL --token-url URL] [--scope SCOPE]...` | browser login |
| `gh openapi api logout <name>` / `api status [<name>]` | deletes / shows where the credential comes from |
| `gh openapi mcp <api> [--upload-dir DIR]...` | MCP server |

## Fixed flags of `call` (and of generated commands)

| Flag | Effect |
|---|---|
| `-p, --param name=value` | path, query or header parameter (repeatable) |
| `-f, --field key=value` | JSON body field; `field=@PATH` uploads a file |
| `--input file` | whole body (`-` reads from standard input) |
| `-H, --header K:V` | header (repeatable) |
| `--server URL` | overrides the spec's server |
| `--dry-run` | shows the request without sending it |
| `--yes` | sends DELETE without asking |
| `--paginate`, `--max-pages`, `--max-items` | [pagination](paginacao.md) |
| `--max-upload N` | upload limit in MiB ([upload](upload.md)) |

## Environment variables

| Variable | Use |
|---|---|
| `GH_OPENAPI_TOKEN_<NAME>` | the API's token (name in uppercase, `-` becomes `_`), in place of the keychain |
| `GH_CONFIG_DIR` | the `gh` configuration directory where the registry lives |
| `GH_BROWSER`, `BROWSER` | browser for the `--web` login |
