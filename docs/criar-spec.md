# Creating a spec

**English** · [Português](criar-spec.pt-BR.md)

`gh openapi init` writes a minimal, valid OpenAPI 3.1 template, to describe your
own API or to try the extension without a real one.

```bash
gh openapi init                                   # writes ./openapi.yaml
gh openapi init api/spec.yaml --title "Orders" --server https://orders.example.com
gh openapi list ./openapi.yaml                    # already works
gh openapi api add orders ./openapi.yaml          # register it, when you want
```

- Default file: `openapi.yaml`; YAML only. The directory of the file must exist.
- `--title` (default `My API`) and `--server` (default
  `https://api.example.com`, an absolute http(s) URL without credentials, the
  same rule as `api add --server`). The title is escaped by the YAML library,
  so quotes and colons are safe.
- An existing file is never overwritten; the command fails with an error unless
  you pass `--force`. The file is written atomically, with mode 0644.
- `init` does not register the API: it only writes the file and prints the next
  step. `init` cannot be the name of a new registered API.
- The template has `info` (title, version `0.1.0`), `servers` and one operation:
  `GET /items` (`listItems`), answering 200 `ok`.

See the [README](../README.md) and [SPEC-009](specs/SPEC-009-init/spec.md).
