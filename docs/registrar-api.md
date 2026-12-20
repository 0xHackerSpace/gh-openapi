# Registering an API

**English** · [Português](registrar-api.pt-BR.md)

Register an API once and use its name in place of the spec (file or URL).

```bash
gh openapi api add mealie https://mealie.example/openapi.json   # shows what took effect
gh openapi list mealie
gh openapi api list
gh openapi api show mealie
gh openapi api refresh mealie     # rereads the source
gh openapi api remove mealie
```

- The registration keeps a copy of the spec and the base URL of calls, both
  pinned at registration time, in `<gh config>/openapi/apis/` (honors
  `GH_CONFIG_DIR`). It never stores credentials: they live in the keychain (see
  [Token login](login-token.md)).
- `api refresh` shows what changed before writing. A change in the scheme, host
  or port of the base URL asks for confirmation (`--yes` skips it) and deletes
  the credential. `api add --force` overwrites an existing registration.
- Base URL: the `--server` given; otherwise the first absolute `servers` entry
  in the spec; otherwise the one derived from the source URL.
- A registered name wins over a file with the same name (`./name` uses the
  file).
- `mcp` is an extension command and cannot be the name of a registered API.
- External `$ref` references are only followed within the spec's origin.

See the [README](../README.md) and [SPEC-001](specs/SPEC-001-registrar-api/spec.md).
