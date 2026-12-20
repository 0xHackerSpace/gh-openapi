# gh-openapi

**English** · [Português](README.pt-BR.md)

[![ci](https://github.com/0xHackerSpace/gh-openapi/actions/workflows/ci.yml/badge.svg)](https://github.com/0xHackerSpace/gh-openapi/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/0xHackerSpace/gh-openapi)](https://goreportcard.com/report/github.com/0xHackerSpace/gh-openapi)
[![coverage](https://raw.githubusercontent.com/0xHackerSpace/gh-openapi/badges/.badges/main/coverage.svg)](https://github.com/0xHackerSpace/gh-openapi/actions/workflows/ci.yml)
[![License: MPL-2.0](https://img.shields.io/badge/license-MPL--2.0-brightgreen)](LICENSE)
[![Go 1.26.7](https://img.shields.io/badge/go-1.26.7-00ADD8?logo=go&logoColor=white)](go.mod)

An extension for the [GitHub CLI](https://cli.github.com) (`gh`), written in Go
with [go-gh](https://github.com/cli/go-gh).

Documentation: [per-feature guides](docs/README.md) ·
[specifications, in Portuguese](docs/specs/README.md) · [how to contribute](CONTRIBUTING.md) ·
[changelog](CHANGELOG.md) · [security](SECURITY.md)

## Installation

```bash
gh extension install 0xHackerSpace/gh-openapi
gh extension upgrade openapi
```

While the repository is private, installing requires an authenticated `gh`
with access to it (or use local development, in the **Development** section).

## Usage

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
query and header parameters are passed with `-p name=value`; the JSON body, with `-f`
(repeatable) or `--input file`. `--server URL` overrides the spec's server.
`show` and the `--help` of generated commands list each parameter and field
with its constraints (format, pattern, limits, default...) and the first line
of its description; `component:schemas` lists the schemas of
`components.schemas` or shows one, with the operations that use it. See
[Component schemas](docs/schemas.md).

**Start a spec:** `gh openapi init [FILE] [--title TEXT] [--server URL] [--force]`
writes a minimal, valid OpenAPI 3.1 template (default `openapi.yaml`; never
overwrites without `--force`; does not register the API). Then
`gh openapi list ./openapi.yaml`. See [Creating a spec](docs/criar-spec.md).

**Registry by name:** register the API once and use the name in place of the
spec. The registry keeps a copy of the spec and the base URL of the calls,
both fixed at registration time, in `<gh config>/openapi/apis/` (honors
`GH_CONFIG_DIR`). It never stores a credential: that stays in the system
keychain (see **Login** below).

```bash
gh openapi api add mealie https://mealie.example/openapi.json   # shows what took effect
gh openapi list mealie
gh openapi call mealie get_app_info_api_app_about_get --dry-run
gh openapi api list | api show mealie | api remove mealie
gh openapi api refresh mealie        # re-reads the source; a change of scheme, host or port of the base URL asks for confirmation (--yes)
```

**Generated commands:** each operation of a registered API becomes a command,
built at run time from the stored spec (no code is generated). The name is the
words of the path, without the prefix common to all of them (in Mealie,
`/api`), plus a verb: `list`, `get`, `create`, `update`, `patch`, `delete`,
and `bulk-<verb>` for PUT, PATCH and DELETE on the collection when the item
has the same method. Collisions get `-by-<parameter>` and, if needed, a
numeric suffix.

```bash
gh openapi mealie --help                         # resources
gh openapi mealie recipes --help                 # commands of the resource
gh openapi mealie recipes list --per-page 10     # GET /api/recipes?perPage=10
gh openapi mealie recipes create --name Cake     # authenticates with the login (below)
gh openapi mealie recipes patch --slug cake --description "carrot"
gh openapi mealie recipes delete --slug cake     # asks first; --yes skips
```

Each path, query and header parameter becomes a lowercase, hyphenated flag
(`perPage` becomes `--per-page`), and so does each top-level scalar field of
the JSON body (including `string|null`; `null` becomes null). Object or list
fields, bodies that are not objects, and parameters or fields named like a
fixed flag (or a field named like a parameter, such as `slug` in
`recipes update`) go through `-p name=value`, `-f key=value` or `--input`; the
command help says which. The fixed flags are those of `call` (`-p`, `-f`,
`--input`, `-H`, `--server`, `--dry-run`) plus `--yes` and `--help`. Boolean
flag: `--x` sends `true` and `--x=false` sends `false`. `show` for a
registered API also shows the generated command (`Command: gh openapi <api> ...`).
Operations with a `multipart/form-data` or `application/x-www-form-urlencoded`
body have a command and help, but refuse to send; GET and DELETE where that
body is optional are sent without a body when none is given.

Before sending, also under `--dry-run` and also in `call`, parameters and body
are validated against the operation's schema (required, type, `enum` and the
other constraints); if anything does not match, nothing is sent and the
message says what failed. Validation cannot be skipped: a spec header sent
with `-H` is validated too. A `readOnly` field is not required in the
request, and a `pattern` that Go's regexp does not accept (e.g. lookahead) is
left unchecked, with a warning on stderr on every call that uses it. DELETE,
in the generated command and in `call`, asks in the terminal showing the URL;
`--yes` sends without asking and is required without a terminal.

**Aliases:** the optional file `<gh config>/openapi/apis/<api>.aliases` gives
an operation another name, and that name **replaces** the generated one:

```
# <alias> = <operationId | METHOD /path>
recipes list-all = GET /api/recipes
recipes new = create_one_api_recipes_post
```

Words made only of lowercase letters, digits and hyphens. An entry with an
invalid format, a nonexistent target, a repeated alias, a second entry for the
same operation, or a name equal to the generated name of another operation is
refused with the line number (`api show`, the help and the errors list it) and
the operation keeps its generated name. `api refresh` and `api add --force`
keep the file and warn about the entries that stopped applying; `api remove`
deletes the file.

The base URL is `--server` when given; otherwise the first absolute `servers`
entry of the spec; otherwise the one derived from the source URL. A `servers`
item with a variable without a default, or that does not become a valid URL
(e.g. port `abc`), is skipped; if none is usable, the error names the item. In
direct use by URL, the base is the same one registering that URL would give. A
registered name wins over a file with the same name (`./name` uses the file).
External `$ref` references are only followed inside the spec's origin (same
scheme, host and port, or files under the spec's directory), also in direct use
by path or URL; if redirected to another directory, it is refused (its relative
references would resolve wrongly). Two external references with the same name
both stay in the registered copy.

**Login:** each registered API can have its own credential, given once and
kept in the system keychain (never in a file):

```bash
gh openapi api login mealie                      # asks for the token without echo in the terminal
printf '%s' "$TOKEN" | gh openapi api login mealie   # scripts and CI: via standard input
gh openapi api login my-api --scheme apiKey      # spec with more than one scheme
gh openapi api status [mealie]                   # where it comes from, scheme and origin; never the value
gh openapi api logout mealie                     # deletes it from the keychain
```

The token never goes through a flag or argument. How it is sent comes from the
spec's `securitySchemes`: `http` `bearer`, `oauth2` and `openIdConnect` go in
`Authorization: Bearer <token>` (with a token you already have, such as an API
token created in Mealie itself; or through the browser, below); `apiKey` in a
header goes in the declared header, with the raw value: if the header is
`Authorization` with a prefix (NetBox `Token <t>`, Jellyfin), paste the value
with the prefix at login. A spec without `securitySchemes` uses `bearer`. The
other schemes (`apiKey` in query or cookie, `http` `basic`, `mutualTLS`) are
refused at login.

The credential is tied to the **origin** (scheme, host and port) of the base
URL at the time of login and is only sent in requests to that exact origin, on
operations whose `security` names the scheme (`security: []` is sent without it).
`--server` with another origin is sent without it, with a warning on stderr; a
redirect to another origin or from `https` to `http` is not followed. Over
`http`, it only goes to `localhost`, `127.0.0.0/8` or `::1`; for any other
`http` host, the login asks for explicit confirmation. `api refresh` or
`api add --force` that change the origin delete the credential, after
confirming (`--yes`); `api remove` deletes it too.

Without a keychain (container, CI, Linux without a secrets service), use the
variable `GH_OPENAPI_TOKEN_<NAME>`, with the name in uppercase and `-` replaced
by `_` (`mealie-home` reads `GH_OPENAPI_TOKEN_MEALIE_HOME`). It takes
precedence over the keychain, is tied to the registration's current origin, uses
the first supported scheme (global `security` first, then by name; `api status`
shows which), and never goes over `http` outside loopback. Each call uses a
single credential, in this order: the `-H` with the same header as the scheme;
the API's own (variable, otherwise keychain); the `gh` token. An API with its
own credential never receives the `gh` token. `call` with a spec by path or
URL never uses a login credential or the variable.

A spec parameter in place of the credential (the `Authorization` header, or an
`apiKey` header) does not become a flag of the generated command nor accept
`-p`: the credential comes from the login, the variable or `-H`. In `call`,
`-p` with that header is still accepted; in that case the login credential is
not attached. In `--dry-run` the credential header appears masked, with the
source: `Authorization: *** (login)` (`env`, `-H`, `gh`).

**`gh` token:** without an API credential of its own, the `gh` token is only
sent over `https`:

- the `github.com` login goes only to `github.com`, `api.github.com`,
  `uploads.github.com` and `codeload.github.com`, including in an `https`
  redirect between them (e.g. tarball and zipball); any other `*.github.com`
  is sent without a token;
- another host that `gh` knows (configured in `gh` or in `GH_HOST`, such as a
  GitHub Enterprise, `*.ghe.com` or `github.localhost`) receives its own token
  only on the exact host, without subdomains; an `api_host` different from the
  host is sent without a token, and the port is not checked;
- `http` and any other host never receive the token, even with
  `GH_ENTERPRISE_TOKEN` in the environment. A redirect that would take the
  token to them is not followed: `call` fails with the destination.
  `--dry-run` shows only `Authorization: *** (gh)`.

For any other API without a login or variable, the request is sent without a
credential; use `-H "Authorization: ..."`, which is sent as given.

**Browser login (OAuth2, Entra ID):** for APIs without a long-lived token,
`api login --web` opens the browser, receives the token from the provider and
refreshes it by itself. Authorization code flow with PKCE (`S256`), returning to a
temporary receiver at `http://127.0.0.1:<port>/callback` (it only accepts
connections from the computer itself and the `state` of this login; it waits
up to 5 minutes or Ctrl+C). Public client only: `client_id` is required and
there is no `client_secret` in a flag, prompt or variable.

```bash
gh openapi api login graph --web --client-id <id>          # URLs and scopes from the spec
gh openapi api login graph --web --client-id <id> \
  --issuer https://login.microsoftonline.com/<tenant>/v2.0 --scope https://graph.microsoft.com/User.Read
gh openapi api login graph --web --client-id <id> \
  --auth-url https://provider/authorize --token-url https://provider/token --scope api
```

- **Provider URLs**, in this order: the flags (`--issuer`, whose OIDC
  discovery gives the URLs; or `--auth-url` and `--token-url` together);
  the `authorizationCode` flow of the `oauth2` scheme (`--scheme` chooses;
  Swagger 2.0 `accessCode` counts); the `openIdConnectUrl` of an
  `openIdConnect` scheme. A relative URL is resolved against the base URL.
  In discovery, the document's `issuer` must equal the requested one (in Entra,
  use the tenant GUID; `common` and `organizations` do not pass). Only `https`,
  or `http` on loopback.
- **Confirmation:** before opening the browser, the login shows the origins of
  the API and of the authorization and token URLs, the `client_id` and the
  scopes. URLs that come from the spec and are outside the API's origin
  (whoever controls them receives the code and the refresh token) ask for
  confirmation in the terminal; without a terminal, give the URLs by flag.
- **Scopes:** `--scope` (repeatable); without it, those of the spec's flow;
  with none, the login is refused. `offline_access` is added when discovery
  lists it in `scopes_supported` (without discovery, request it with `--scope`
  if the provider requires it to return the refresh token).
- **Refresh:** before each call (CLI and MCP tools), a token that has expired
  or expires within 60 s is refreshed at the token URL stored at login (an
  `api refresh` that changes the URLs in the spec does not change this),
  and the new pair is stored. Never in `--dry-run`. Without an expiry given by
  the provider, the token is used until the API refuses it. If the refresh fails,
  the call is not sent and the error says to redo `gh openapi api login --web
  <name>`; no other command opens the browser. CLI and MCP server refreshing at
  the same time do not get in each other's way (lock in
  `<gh config>/openapi/locks/`, empty file).
- **Sending:** the same rules as the pasted token (pinned origin, `security`,
  `https` or loopback, redirect). With `--issuer`, `--auth-url` or
  `--token-url`, the scheme must be sent as `Authorization: Bearer`: `apiKey` is
  refused. The variable `GH_OPENAPI_TOKEN_<NAME>` takes precedence over the
  login, without refresh.
- **Keychain:** required (without it, `--web` is refused; use the variable with
  a pasted token). The credential is split into several keychain items
  (`gh-openapi`, users `<api>` and `<api>#...`), to fit the limits of Windows
  and macOS; limit of 32,000 bytes. `api status` shows the `client_id`, the
  origins, the granted scopes, the expiry, whether there is a refresh token and
  whether the last refresh was refused; never values. `api logout` and
  `api remove` delete everything; the tokens remain valid at the provider until
  they expire (there is no revocation).
- **Remote machine:** the receiver's port appears in the `redirect_uri` of the
  URL printed on stderr; forward it (`ssh -L <port>:127.0.0.1:<port>
  <machine>`) and open the URL in the local browser.
- **Browser:** `GH_BROWSER`, the `browser` key of `gh config`, `BROWSER`,
  otherwise `xdg-open`/`open`/`rundll32` (launcher split by space, no quotes).
  If it does not open, the URL is on stderr.

**Entra ID:** create a public-client App Registration (Entra admin center,
App registrations > New registration, accounts in this directory only). In
Authentication > Add a platform > **Mobile and desktop applications**, URI
`http://127.0.0.1/callback` (Entra ignores the loopback port; if the portal
refuses, add it in `replyUrlsWithType` of the Manifest with `"type":
"InstalledClient"`). Do not use the Web platforms (would require
`client_secret`) or SPA. In API permissions, the delegated one the API asks
for (e.g. Graph `User.Read`). The `client_id` is the *Application (client)
ID*. Example local spec: `testdata/entra-graph-me.yaml` (replace
`<TENANT_ID>`).

**MCP server:** the same registered API becomes a local MCP server, over
standard input and output, in which each operation is a tool. One process
serves one API; for several, one entry per API in the client. Registered APIs
only (not a file or URL).

```bash
claude mcp add mealie -- gh openapi mcp mealie   # Claude Code
gh openapi mcp --help
```

The tool has the name of the generated command (or of the alias) with `_` in
place of space and hyphen (`recipes list` becomes `recipes_list`). A name over
64 characters is shortened in a stable way (55 characters, `_` and 8 digits of
the sha256 of the full name); the command keeps the full name, and `show` and
the command's `--help` show `MCP tool: <name>`. The tool's input has one
property per path, query and header parameter, with the original name
(`<in>_<name>` when it repeats, is `body` or has a character outside
`[A-Za-z0-9_.-]`), and the JSON body in `body`, as an object. There is no input
for a credential, a free header, the server, `--dry-run`, `--yes` or for
skipping validation. GET, HEAD and OPTIONS are read-only; DELETE, PUT and PATCH
are destructive; POST is not. The call goes through the same validation,
credential and sending as the generated command, and DELETE is sent without
asking (the only safeguard is the client honoring the destructive annotation). The result carries
`HTTP <status>` and the response body; status >= 400 comes as an error.
Warnings (unchecked pattern, credential not sent) come at the end of the
result. The credential comes from the login or the variable, with the rules
above; login and logout apply to the next call, without a restart. Spec and
aliases are read at startup.

**All pages:** an operation is pageable when it is a GET and the spec's
success response says where the next page is (a `next` field in the object, as
in Mealie and NetBox, or the declared `Link` header, as in GitHub) and where
the items are (the list itself, or the only list property of the object:
`items`, `results`). The command help, `show` and the tool description say
`Pageable: yes` or `Pageable: no`. The fetch only happens when asked:

```bash
gh openapi mealie recipes list --per-page 50 --paginate | jq length
gh openapi mealie recipes list --paginate --max-pages 5 --max-items 200
gh openapi call mealie "GET /api/recipes" -p perPage=50 --paginate
```

`--paginate` (and, in MCP, the `paginate: true` input of pageable tools)
makes the first request as it would be without the flag, with the same
parameters and validation, and follows the URL the API indicates (`next`
or `Link rel="next"`) until it indicates no other page or sends an empty page.
A relative link is resolved from the page's URL; if it starts with `/` and
is only the tail of the requested path (Mealie sends `/recipes?page=2` for
`/api/recipes`), it gets the missing prefix, without changing the origin. The
output is a JSON list with only the items, in the order received (the
envelope, such as `total` and `page`, is dropped); the summary (pages, items,
stop reason and, when there is one, how to continue) goes to stderr in the CLI
and comes before the list in the tool result. On a non-pageable operation,
`--paginate` is refused without sending; `--dry-run --paginate` shows only the
first request. If a parameter or field of the operation is already called
`paginate`, `max-pages` or `max-items`, it keeps the flag and pagination uses
`--openapi-<name>` (in the tool, `openapi_paginate`).

Limits: in the CLI, 100 pages and 10,000 items per fetch (`--max-pages`,
`--max-items`, only works with `--paginate`); in the tool, 20 pages, 1,000 items and
256 KiB of list, fixed. Reaching a limit is not an error: the summary gives the
URL to continue (and, when the cut fell in the middle of a page, how many
items of it to discard). Each page goes to the same origin with the same
credential, redirect and `gh` token rules; a next-page link outside the API's
origin (another host, another port, `https` to `http`), with a user and
password, or with another scheme stops the fetch with an error, without asking
anything there, and the message carries only the origin. A page indicated
again is an error. A failure on a page after the first stops the fetch: the
output carries the items already obtained and the error says the page and the
reason (nonzero exit code; in the tool, an error result). A failure on the
first page comes out as without `--paginate`. The CLI keeps the list in
memory: in the worst case, 100 pages of up to 10 MiB.

**Time and size:** every request to the API (generated command, `call`, tool,
paginated or not) times out after 30 s (upload with a file: its own
rule, below) and reads at most 10 MiB of response; above that, the call
fails with the limit in the error, and nothing is resent. In the tool, the
body of a non-paginated response above 256 KiB becomes an error with the
status and the size (the request was sent; use filters or a smaller page).
Canceling the call in the MCP client, or closing the connection, interrupts
the request in progress and no following page is requested; Ctrl-C does the
same in the CLI.

**File upload:** an operation whose body is `multipart/form-data` (`string`
field with `format: binary` in 3.0 or with `contentMediaType` in 3.1, alone,
with `null` or in a list) or is the whole file (`application/octet-stream`,
`image/*`, binary `text/plain`, binary `*/*`) sends files. The help, `show`
and the tool description say the format and which fields are files.

```bash
gh openapi mealie recipes image update --slug cake --image photo.jpg --extension jpg
gh openapi mealie recipes create ai create --images a.jpg --images b.jpg   # list: repeated flag
cat photo.png | gh openapi mealie recipes image update --slug cake --image - --extension png
gh openapi call mealie "PUT /api/recipes/{slug}/image" -p slug=cake -f image=@photo.jpg -f extension=jpg
gh openapi call petstore uploadFile -p petId=1 --input photo.png       # whole body
gh openapi my-api splash create --input photo.bin -H "Content-Type: image/png"
```

In the generated command, each file field is a flag that takes the path
(repeatable for a list, in the order given); text fields become flags as in
JSON. In `-f`, `field=@PATH` marks a file and `field=@@text` sends the text
`@text`; a file field without `@` and `@` on a text field are refused (on a
JSON-only operation, `-f` does not change). A whole body goes through
`--input PATH`. `-` reads from standard input, once per call. Each part
carries the file name without the directory and the type declared in the spec
(`encoding.contentType` or a concrete `contentMediaType`, other than the
generic `application/octet-stream`), otherwise the one from the extension,
otherwise `application/octet-stream`; text goes as text, a list of scalars one
part per item, an object a JSON part. A body with a wildcard type (`image/*`)
uses the type from the extension, which must fit; otherwise give `-H
"Content-Type: ..."`. Text fields are validated against the spec before any
file is opened, also in `--dry-run`, which shows each part (path, sent name,
size and type; text with the value) and never the content. An operation that
accepts JSON and multipart (NetBox) goes JSON without a file and multipart
with a file. `text/json` counts as JSON; `application/x-www-form-urlencoded`
remains refused.

In the tool, the file field of `body` takes the path (list: list of paths)
and, for a whole body, `body` is the path. The server only reads files inside
the directories given by `--upload-dir` (repeatable; a relative path applies to
the first):

```bash
claude mcp add mealie -- gh openapi mcp mealie --upload-dir ~/recipe-photos
```

Without `--upload-dir`, the upload tools exist but refuse files, without
reading anything or calling the API. A path outside the directory (absolute, `..`,
a symbolic link that leaves it, or an absolute link, even pointing inside) is
refused with the same error whether or not the file exists; directory, pipe,
socket and device are also refused, without hanging. `--upload-dir` refuses at
startup an empty path, the root, the home directory and everything above it,
`/proc`, `/sys`, `/dev` and a directory that contains the `gh` configuration
(where its token lives), comparing the path and the directory's identity. The
directory is opened at startup: swapping it for a link afterwards does not change
the target. Hard links and mount points inside the directory are not detected:
authorize a directory containing only what may be sent. No tool input changes the
directory, limit or header.

Upload limits and time: the total upload size per call is limited to 100 MiB in the
CLI (`--max-upload N`, in MiB, from 1 to 1024; `--openapi-max-upload` if the
operation already has that name; only works with a file) and a fixed 20 MiB in the
tool; above that, nothing is sent. The body is built in memory (about the size
of the files). With a file, sending fails after 30 s without progress; the
response must arrive within 30 s after the upload finishes; the whole call,
10 min; nothing is resent. An upload with a file never follows a redirect, even on the same origin: the call
fails with the destination. Text-only multipart follows the time and redirect
of the other calls. The credential follows the usual rules (pinned origin,
`gh` token).

**Swagger 2.0:** a `swagger: "2.0"` spec is used as a 3.x one, with the same
rules: registry, generated commands, `call`, MCP tools, login, pagination and
upload. The conversion is done in memory on every open; the registry keeps
the 2.0 spec as published (with external `$ref` merged into a single file) and
`api show` shows `swagger 2.0`. What is specific to 2.0:

- Base URL: `host` + `basePath`, with `https` if `schemes` lists it, otherwise
  `http`; without `schemes`, the scheme the spec was read from (`https` when
  read from a file). Without `host`, the origin of the spec URL plus the
  `basePath` (read from a file, it asks for `--server`). `ws` and `wss` do not
  count: a spec with only those asks for `--server`. An operation's `schemes`
  does not change the URL. A `host` with a scheme, path or `user:password@` is
  refused.
- Body: the `in: body` parameter, in the format of the operation's `consumes`,
  otherwise the global one; with none, JSON. The response follows the
  operation's `produces`, otherwise the global one, otherwise JSON.
- Lists in query, header, path and `formData` are serialized per `collectionFormat`: `csv`
  (also when absent) `a,b`, `ssv` `a b`, `tsv` with a tab, `pipes` `a|b`,
  `multi` repeated (in `formData`, one part per item). In `call`, a repeated
  `-p` on a list parameter accumulates the items (`-p tags=a -p tags=b`), in
  any format; a value already joined with the format's separator also works
  (`-p tags=a,b` in `csv`, `-p "tags=a b"` in `ssv`). On a scalar parameter
  the last `-p` wins.
- `formData` does not inherit a global `consumes` without a form type (e.g.
  only `application/json`): it follows the rule for when there is no
  `consumes`.
- `formData` with `type: file` is a multipart upload (also without
  `consumes`); `formData` without a file would be
  `application/x-www-form-urlencoded` and is refused, as in 3.x. A binary
  `in: body` with a non-JSON `consumes` is the whole body as a file.
- Login: each `securityDefinitions` entry is a scheme (`api login --scheme
  <name>`); `apiKey` in a header takes the value as typed (e.g. `token abc` in
  Gitea), `oauth2` of any flow goes as `Bearer`; `basic` and `apiKey` in query
  are refused.
- An unusable spec (two `in: body`, `body` with `formData`, unknown `oauth2`
  flow) is refused with the operation in the message. Out of scope: Swagger
  1.x, vendor extensions that change behavior (`x-ms-*`), XML body.

`mcp` is a command of the extension and cannot be the name of a registered
API; an old registration with that name keeps working in `list`, `show`,
`call` and `api`, loses its generated commands (the extension warns you to
rename it) and can be served with `gh openapi mcp mcp`.

## Development

```bash
make build     # builds ./gh-openapi
make test      # go test ./...
make vet       # go vet ./...
make e2e       # against throwaway Mealie and Gitea (see CONTRIBUTING.md)
make changelog # generates CHANGELOG.md (requires git-cliff)
make install   # installs the local extension: gh extension install .
gh openapi help
```

Layout:

- `main.go` — entry point, just forwards the arguments
- `cmd/` — the `init`, `list`, `show`, `call`, `api`, `mcp` commands and those
  generated per registered API (testable without starting the process)
- `internal/spec/` — spec loading (`$ref` policy, version, Swagger 2.0
  conversion, snapshot, validation warnings) and operation lookup
- `internal/registry/` — APIs registered by name and the aliases file
- `internal/catalog/` — the name of each operation (verbs, tie-breaking,
  aliases, MCP form) and its inputs (parameters, body fields)
- `internal/invoke/` — builds, validates against the schema and sends the
  request, with the API's credential (only on the pinned origin) or the `gh`
  token rule
- `internal/credential/` — the spec's supported schemes, `security`, origin and
  variable name (no I/O)
- `internal/mcpserver/` — MCP server (`github.com/modelcontextprotocol/go-sdk`):
  one tool per operation, input schema from the spec; name, validation,
  credential and sending come from `catalog` and `invoke`
- `internal/keystore/` — credential in the system keychain
  (`github.com/zalando/go-keyring`; browser login in several parts, with atomic
  swap), inter-process lock and effective credential
- `internal/oauth/` — browser login (OIDC discovery, PKCE, loopback receiver,
  exchange, refresh, browser), standard library only; `oauth/oauthtest` is the
  fake provider used by the tests
- `testdata/` — example specs used in the tests
- `e2e/`, `scripts/mealie-ci.sh` and `scripts/gitea-ci.sh` — tests against a
  throwaway Mealie and Gitea (Swagger 2.0) (`make e2e`)
- `docs/specs/` — specifications; working rules in `CLAUDE.md`
- `.github/workflows/ci.yml` — vet, tests and e2e on PRs and on `main`
- `.github/workflows/release.yml` — on every `v*` tag, publishes precompiled
  binaries (`cli/gh-extension-precompile`)

## Release

```bash
git tag v0.1.0 && git push origin v0.1.0
```

After that, anyone can install it with `gh extension install 0xHackerSpace/gh-openapi`.

## Contributing and license

See [CONTRIBUTING.md](CONTRIBUTING.md), the [Code of Conduct](CODE_OF_CONDUCT.md)
and the [security](SECURITY.md) policy. Changes in [CHANGELOG.md](CHANGELOG.md).

Licensed under the [Mozilla Public License 2.0](LICENSE).
