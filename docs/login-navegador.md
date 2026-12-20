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
[README](../README.md); rules in
[SPEC-008](specs/SPEC-008-login-navegador/spec.md).
