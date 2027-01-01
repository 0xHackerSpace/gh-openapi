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
| `gh openapi api add <name> <source> [--server URL \| --server-item N --server-var name=value...] [--force] [--yes]` | registers |
| `gh openapi api list \| show <name> \| remove <name>` | queries and removes |
| `gh openapi api refresh <name> [--yes]` | rereads the source |
| `gh openapi api login <name> [--scheme NAME]` | stores the token in the keychain (one login per scheme; repeat with `--scheme` for schemes that go together) |
| `gh openapi api login <name> --web --client-id ID [--issuer URL \| --auth-url URL --token-url URL] [--scope SCOPE]...` | browser login |
| `gh openapi api logout <name>` / `api status [<name>]` | deletes / shows where the credential comes from |
| `gh openapi mcp <api> [--upload-dir DIR]...` | MCP server |

## Fixed flags of `call` (and of generated commands)

| Flag | Effect |
|---|---|
| `-p, --param [in:]name=value` | path, query or header parameter (repeatable); `in:` (`path`, `query`, `header`) picks one of two parameters with the same name |
| `-f, --field key=value` | JSON body field; `field=@PATH` uploads a file |
| `--input file` | whole body (`-` reads from standard input) |
| `-H, --header K:V` | header (repeatable) |
| `--server URL` | overrides the spec's server, also the `servers` of the operation or path; absolute http(s) URL without user, password, query or fragment |
| `--server-var name=value` | value of a variable of the `servers` list that applies (repeatable); checked against its `enum` |
| `--server-item N` | item `N` (from 1, as `show` numbers it) of the `servers` list that applies |
| `--dry-run` | shows the request without sending it |
| `--yes` | sends DELETE without asking |
| `--paginate`, `--max-pages`, `--max-items` | [pagination](paginacao.md) |
| `--max-upload N` | upload limit in MiB ([upload](upload.md)) |

## Environment variables

| Variable | Use |
|---|---|
| `GH_OPENAPI_TOKEN_<NAME>` | the API's token (name in uppercase, `-` becomes `_`), in place of the keychain, for the first supported scheme |
| `GH_OPENAPI_TOKEN__<NAME>__<SCHEME>` | the token of one scheme (scheme in uppercase, every character outside `A-Z0-9` becomes `_`); comes before `GH_OPENAPI_TOKEN_<NAME>` and the keychain |
| `GH_CONFIG_DIR` | the `gh` configuration directory where the registry lives |
| `GH_BROWSER`, `BROWSER` | browser for the `--web` login |

## Details

Reads a Swagger 2.0, OpenAPI 3.0 or 3.1 specification (file or URL, JSON or
YAML) and lets you explore and call the mapped operations.

```bash
S=https://raw.githubusercontent.com/github/rest-api-description/main/descriptions/api.github.com/api.github.com.json

gh openapi list $S --filter "repos/get"          # operations (id, method, path, summary)
gh openapi list $S --tag repos                   # filter by tag
gh openapi show $S repos/get                     # operation parameters and body
gh openapi component:schemas $S repository       # a schema of components.schemas
gh openapi call $S repos/get -p owner=cli -p repo=cli
gh openapi call $S issues/create -p owner=O -p repo=R -f title="Bug" --dry-run
```

The operation is given by its `operationId` or by `"METHOD /path"`. Path,
query and header parameters are passed with `-p name=value` (`-p <in>:name=value`
when two have the same name); the JSON body, with `-f`
(repeatable) or `--input file`. `--server URL` overrides the spec's server,
also the `servers` of the operation or path.
`show` and the `--help` of generated commands list each parameter and field
with its constraints (format, pattern, limits, default...) and the first line
of its description. `show` also prints, below each parameter, body media type
and body field, the examples the spec declares (`example: <JSON>` or
`example <name>: <JSON>`), at most 3 per item, each cut at up to 2,000 characters
without splitting an escape;
an `externalValue` is shown as its URL and never fetched.
`component:schemas` lists the schemas of `components.schemas` or shows one,
with the operations that use it. See [Component schemas](schemas.md).

Operations marked `deprecated` in the spec show `[deprecated]` at the start of
the summary in `list` (`--filter` does not search the mark), and `show` says so;
a deprecated parameter has `deprecated` on its line. Every call of one
(generated command or `call`, also with `--dry-run`) that passes validation
prints `warning: deprecated operation: METHOD /path` on stderr, also when a
DELETE is then refused or canceled; output and exit code do not change, and
there is no flag to silence it. `show` lists the `externalDocs`
links of the operation, of its tags and of the API, and
`component:schemas <spec> NAME` the one of the schema: only absolute `http` or
`https` URLs, without user and password, and never fetched.
