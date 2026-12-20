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

See the [README](../README.md) (the rules for the `gh` token per host) and
[SPEC-003](specs/SPEC-003-login-chaveiro/spec.md).
