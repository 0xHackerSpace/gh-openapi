# Component schemas

**English** · [Português](schemas.pt-BR.md)

`gh openapi component:schemas` shows the schemas in `components.schemas` with
their documentation, without going through an operation. It works with a
registered name, a file or a URL, like `list` and `show`.

```bash
gh openapi component:schemas billing             # name, type, title or 1st line of description
gh openapi component:schemas billing Customer    # one schema in detail
```

The detail shows:

- the title and the full description;
- the type, or the composition: `One of: A | B`, `Any of: ...`, and
  `All of: A | B (fields merged below)`; the discriminator with its property
  and mapping (`Discriminator: type (card = CardMethod, pix = PixMethod)`);
- each field with type (the name of the referenced schema, `array of X`,
  `one of: A | B`), required, constraints in short form and the first line of
  its description;
- the local `$defs`, by name;
- the operations that use it, directly or through another schema, and where:
  parameter, request body or response;
- the schema's `externalDocs` link (`External docs: URL — first line of its
  description`), only for an absolute `http` or `https` URL, without user and
  password; it is never fetched.

Boolean schemas appear as `any value` (`true`) and `none` (`false`).

## Descriptions and constraints in the help

The `--help` of generated commands and `show` list, for each parameter and
field, the type, `required`, the constraints in short form (`format`,
`pattern`, `minimum`/`maximum`, `exclusive minimum`, `multiple of`, `length
2..80`, `items 1..5`, `unique items`, `default`, `const`, `read-only`,
`write-only`, `deprecated`), the first line of the description (cut at 80
characters, with `…`) and the enum values:

```
--name   field name: string, required, length 2..120
--limit  query limit: integer, minimum 1, maximum 100, default 20. Items per page
```

With `allOf`, the constraints of every part are listed, and the enum shows only
the values all parts accept.

`readOnly` body fields do not become flags (the server fills them); they still
go through `-f name=value`. The MCP tools receive the full description, also
the one written next to a `$ref` (OpenAPI 3.1).

See [SPEC-010](specs/SPEC-010-component-schemas/spec.md).
