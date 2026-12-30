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
- Base URL: the `--server` given (an absolute `http` or `https` URL without a
  user, password, query or fragment); otherwise the first absolute `servers`
  entry in the spec; otherwise the one derived from the source URL. An entry that
  could not be called (a scheme other than `http` or `https`, a relative path
  without a leading `/`, a query or a fragment) is skipped; if none is usable,
  `api add` asks for `--server`, and `api refresh` fails until the API is added
  again with `api add --force --server`. The `servers` of
  an operation or path does not change it: it only counts in calls to that
  operation, in the same origin (see
  [Generated commands](comandos-gerados.md)).
- Server item and variables: `--server-item N` picks the item `N` (from 1,
  as `show` numbers it) of the root `servers`, and `--server-var name=value`
  (repeatable) sets a variable, checked against its `enum` (exact match). The
  result is the base URL, and the choice is part of the registration: `api add`
  and `api show` print the item and the values, calls and the MCP server use
  them without the flags, and `api refresh` applies them again (if the item,
  the variable or the `enum` value no longer exists, it fails and keeps the
  registration; choose again with `api add --force`). A value outside the
  `enum` is refused, naming the variable and the accepted values; the next item
  is never tried in its place. `--server` cannot be combined with them.

  ```bash
  gh openapi api add acme-eu ./acme.yaml --server-var region=eu
  gh openapi api add acme-us ./acme.yaml --server-var region=us
  ```
- A registered name wins over a file with the same name (`./name` uses the
  file).
- `mcp` is an extension command and cannot be the name of a registered API.
- External `$ref` references are only followed within the spec's origin.

Details below; see also [SPEC-001](specs/SPEC-001-registrar-api/spec.md).

## Details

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
