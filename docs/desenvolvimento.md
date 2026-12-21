# Development

**English** · [Português](desenvolvimento.pt-BR.md)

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

## Demo GIFs

The README GIFs are recorded with [VHS](https://github.com/charmbracelet/vhs)
from the tapes in [`demo/`](demo/); `demo/setup.sh` has the command to
regenerate them.
