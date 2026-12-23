# Creating a spec

**English** · [Português](criar-spec.pt-BR.md)

`gh openapi init` writes a minimal, valid OpenAPI 3.1 template, to describe your
own API or to try the extension without a real one.

```bash
gh openapi init                                   # writes ./openapi.yaml
gh openapi init api/spec.yaml --title "Orders" --server https://orders.example.com
gh openapi init --component Pet --component Owner  # Pet and Owner instead of Item
gh openapi list ./openapi.yaml                    # already works
gh openapi api add orders ./openapi.yaml          # register it, when you want
```

- Default file: `openapi.yaml`; YAML only. The directory of the file must exist.
- `--title` (default `My API`) and `--server` (default
  `https://api.example.com`, an absolute http(s) URL without credentials, query
  or fragment, the same rule as `api add --server`). The title is escaped by
  the YAML library, so quotes and colons are safe.
- An existing file is never overwritten; the command fails with an error unless
  you pass `--force`. The file is written atomically, with mode 0644.
- `init` does not register the API: it only writes the file and prints the next
  step. `init` cannot be the name of a new registered API.
- The template has `info` (title, version `0.1.0`), `servers`, an example schema
  in `components.schemas` and two operations on it. By default the schema is
  `Item` (`id` integer read-only, `name` string required, `price` number
  `minimum: 0`), with `GET /items` (`listItems`, 200 with an array of
  `$ref: '#/components/schemas/Item'`) and `POST /items` (`createItem`, required
  body `$ref` Item, 201).
- `--component NAME` replaces `Item`; repeat it for several
  (`--component Pet --component Owner`). Each name gets its schema, `GET
  /<name>s` (`list<Name>s`) and `POST /<name>s` (`create<Name>`). `NAME` matches
  `^[A-Za-z][A-Za-z0-9]*$`; the first letter becomes uppercase in the schema and
  the path is lowercase. The plural just appends `s`. An invalid or repeated
  name is an error.

Details below; see also [SPEC-009](specs/SPEC-009-init/spec.md).

## Details

**Start a spec:** `gh openapi init [FILE] [--title TEXT] [--server URL] [--force]`
writes a minimal, valid OpenAPI 3.1 template (default `openapi.yaml`; never
overwrites without `--force`; does not register the API). Then
`gh openapi list ./openapi.yaml`. See [Creating a spec](criar-spec.md).
