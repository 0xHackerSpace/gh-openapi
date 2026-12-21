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
- Only one credential is sent per call: `-H` with the scheme's header; then the
  API's (variable, otherwise keychain); then the `gh` token. An API with its own
  credential never receives the `gh` token.
- In `--dry-run` the credential header appears masked, with its source.

Details below (the rules for the `gh` token per host); see also
[SPEC-003](specs/SPEC-003-login-chaveiro/spec.md).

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
  `--dry-run` shows only `Authorization: *** (gh)`;
- a call with your own `Authorization` (`-H` or `-p`) never carries the `gh`
  token, not even after a redirect that drops your header.

For any other API without a login or variable, the request is sent without a
credential; use `-H "Authorization: ..."`, which is sent as given.
