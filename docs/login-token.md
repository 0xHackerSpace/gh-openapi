# Token login

**English** · [Português](login-token.pt-BR.md)

Each registered API can have its own credential, stored in the system keychain
(never in a file).

```bash
gh openapi api login mealie                          # prompts for the token, no echo
printf '%s' "$TOKEN" | gh openapi api login mealie   # scripts and CI
gh openapi api login my-api --scheme apiKeyAuth     # spec with more than one scheme
gh openapi api status [mealie]                       # where it comes from; never the value
gh openapi api logout mealie
```

- The token never goes through a flag or an argument.
- How it is sent comes from the spec's `securitySchemes`: `http bearer`,
  `oauth2` and `openIdConnect` go in `Authorization: Bearer`; an `apiKey` in a
  header goes in the declared header, with the raw value. Refused: `apiKey` in
  query or cookie, `http basic`, `mutualTLS`.
- The credential is pinned to the origin (scheme, host and port) of the base URL
  and is only sent to that origin. Over `http`, only to loopback.
- Without a keychain (container, CI), use `GH_OPENAPI_TOKEN_<NAME>`, with the
  name in uppercase and `-` replaced by `_` (`mealie-home` reads
  `GH_OPENAPI_TOKEN_MEALIE_HOME`).
- Per scheme, `-H` with the scheme's header wins; then the API's (variable,
  otherwise keychain); then, without any API credential, the `gh` token. An API
  with its own credential never receives the `gh` token. Schemes that must go
  together: one login per scheme (see below).
- In `--dry-run` the credential header appears masked, with its source.

Details below (the rules for the `gh` token per host); see also
[SPEC-003](specs/SPEC-003-login-chaveiro/spec.md) and
[SPEC-016](specs/SPEC-016-seguranca-and/spec.md).

## Schemes that go together

An operation's `security` is a list of alternatives; each item lists schemes
that must go **together** (for example an `apiKey` in `X-API-Key` and a
`bearer`). The extension keeps one credential per scheme and sends all of the
first complete item:

```bash
gh openapi api login my-api --scheme api-key      # first scheme
gh openapi api login my-api --scheme bearer       # second scheme; the first stays
gh openapi api status my-api                      # one block per scheme and each requirement: complete or missing
gh openapi api show my-api                        # the spec's requirements, without reading the keychain
```

- A login in another scheme keeps the existing credential only when the two
  schemes appear together in some requirement of the spec; otherwise it
  replaces it, as before, and says which one was deleted. A login again in the
  same scheme replaces only that one.
- After the login, it says which schemes the requirements of that scheme
  still miss, with the command and the variable of each.
- Variables: each scheme reads `GH_OPENAPI_TOKEN__<NAME>__<SCHEME>` (two `_`
  after `TOKEN`; the scheme in uppercase, every character outside `A-Z0-9`
  becomes `_`: API `mealie`, scheme `api-key` reads
  `GH_OPENAPI_TOKEN__MEALIE__API_KEY`). For one scheme, the order is: its own
  variable; `GH_OPENAPI_TOKEN_<NAME>` (only for the first supported scheme);
  the keychain. A variable that two (API, scheme) pairs would read is not
  used by any of them, with a warning on stderr and in `api status`.
- Each call uses the first item of `security` whose schemes all have a
  credential that can go to this request (pinned origin, `https` or loopback);
  a header you give with `-H` or `-p` counts for its scheme. An empty item
  (`{}`) only applies when no other item is complete.
- When no item is complete and one has part of the credentials, the call is
  refused before sending (non-zero exit; tool error in MCP), naming the
  missing schemes, the login command and the variable; never a value. The
  `-H` example is only in the CLI; in MCP the variable only applies after the
  server restarts. A scheme the extension does not send (`apiKey` in query, `http
  basic`) is left to you, with a warning: in the CLI, give it with `-p` or
  `-H`; in MCP the warning only names the scheme.
- `api logout` deletes the credentials of every scheme at once.

## Details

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
`--server` with another origin is sent without it, with a warning on stderr; an
operation or path whose `servers` is in another origin is refused before
sending, so the credential does not go there; a
redirect to another origin or from `https` to `http` is not followed. Without
the credential, only `GET` and `HEAD` follow a redirect to another origin:
writes and `DELETE` are never repeated there, the body is not sent, and of the
headers you pass with `-H` or `-p` only `Accept` goes along. `http` to `https` on the same host is
also another origin: register the `https` address. Over
`http`, it only goes to `localhost`, `127.0.0.0/8` or `::1`; for any other
`http` host, the login asks for explicit confirmation. `api refresh` or
`api add --force` that change the origin delete the credential, after
confirming (`--yes`); `api remove` deletes it too.

Without a keychain (container, CI, Linux without a secrets service), use the
variable `GH_OPENAPI_TOKEN_<NAME>`, with the name in uppercase and `-` replaced
by `_` (`mealie-home` reads `GH_OPENAPI_TOKEN_MEALIE_HOME`). It takes
precedence over the keychain, is tied to the registration's current origin, is
used for the first supported scheme (global `security` first, then by name;
`api status` shows which), below that scheme's own variable, and never goes
over `http` outside loopback. For each scheme, the order is: the `-H` with the
scheme's header; the scheme's variable; this variable (first scheme only); the
keychain. A call sends all the credentials of the first complete `security`
requirement ([schemes that go together](#schemes-that-go-together)); without
any API credential, the `gh` token. An API with its own credential never
receives the `gh` token. `call` with a spec by path or
URL never uses a login credential or the variable.

A header parameter named `Authorization` in the spec is ignored, as OpenAPI
requires: no flag, no `-p` (also refused in `call`) and no MCP tool property;
the credential comes from the login, the variable or `-H`, and `--help` and
`show` say so. A spec parameter in place of another credential (an `apiKey`
header) does not become a flag of the generated command nor accept `-p`
there. A query or path parameter with the same name (also with another case)
keeps its own flag and `-p`, and its value never goes to the header. In
`call`, `-p` with the `apiKey` header is still accepted; in that case the
login credential is not attached.
When a query or path parameter has the same name, `-p name=value` goes to
that parameter and the login stays in the header; `-p header:<name>=value`
replaces the `apiKey` credential with the value (with `Authorization` it is refused). In `--dry-run` the credential header appears masked, with the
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
  `--dry-run` shows only `Authorization: *** (gh)`;
- a call with your own `Authorization` (`-H` or `-p`) never carries the `gh`
  token, not even after a redirect that drops your header.

For any other API without a login or variable, the request is sent without a
credential; use `-H "Authorization: ..."`, which is sent as given.
