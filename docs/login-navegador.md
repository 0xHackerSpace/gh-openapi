# Browser login (OAuth2, Entra ID)

**English** · [Português](login-navegador.pt-BR.md)

For APIs without a long-lived token: `api login --web` opens the browser,
receives the token from the provider and refreshes it on its own. Authorization
code flow with PKCE (`S256`), redirecting to `http://127.0.0.1:<port>/callback`.
Public client only: `client_id` is required and there is no `client_secret`.

```bash
gh openapi api login graph --web --client-id <id>
gh openapi api login graph --web --client-id <id> \
  --issuer https://login.microsoftonline.com/<tenant>/v2.0 --scope https://graph.microsoft.com/User.Read
gh openapi api login graph --web --client-id <id> \
  --auth-url https://provider/authorize --token-url https://provider/token --scope api
```

- Provider URLs, in this order: flags (`--issuer`, or `--auth-url` and
  `--token-url`); the `authorizationCode` flow of the `oauth2` scheme;
  `openIdConnectUrl`.
- Before opening the browser, the login shows the origins and scopes and asks
  for confirmation for URLs outside the API's origin.
- The token is refreshed automatically before each call; if the refresh fails,
  log in again.
- Requires a keychain. Without one, use `GH_OPENAPI_TOKEN_<NAME>` with a pasted
  token.
- Remote machine: forward the listener's port with `ssh -L`.
- Browser: `GH_BROWSER`, the `gh config` `browser` setting, `BROWSER`, otherwise
  `xdg-open`/`open`/`rundll32`.

Entra ID: create a public client App Registration, platform **Mobile and
desktop applications**, URI `http://127.0.0.1/callback`. Example spec:
`testdata/entra-graph-me.yaml` (replace `<TENANT_ID>`). Step by step in the
**Details** below; rules in
[SPEC-008](specs/SPEC-008-login-navegador/spec.md).

## Details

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
  refused. The variable `GH_OPENAPI_TOKEN__<NAME>__<SCHEME>` (or, for the first
  supported scheme, `GH_OPENAPI_TOKEN_<NAME>`) takes precedence over the
  login, without refresh. The browser login can live next to a pasted token
  of another scheme that goes together with it; only the browser login of the
  requirement a call uses is refreshed, and a refresh the provider refuses
  (a 4xx other than 408 and 429, or no refresh token) lets the call use
  another complete requirement, with a warning; 408, 429 and network errors
  make the call fail
  ([token login](login-token.md#schemes-that-go-together)).
- **Keychain:** required (without it, `--web` is refused; use the variable with
  a pasted token). The credential is split into several keychain items
  (`gh-openapi`, users `<api>` and `<api>#...`), to fit the limits of Windows
  and macOS; limit of 32,000 bytes. `api status` shows the `client_id`, the
  origins, the granted scopes, the expiry, whether there is a refresh token and
  whether the last refresh was refused; never values. `api logout` and
  `api remove` delete everything; the tokens remain valid at the provider until
  they expire (there is no revocation). If the keychain does not delete an item,
  login and logout end with an error that says which login is in effect, names
  the items left and what to do; `api remove` prints it as a warning. The next
  login, refresh or logout tries to delete them again, but a new login is
  refused while older leftovers remain.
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
