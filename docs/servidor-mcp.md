# MCP server

**English** · [Português](servidor-mcp.pt-BR.md)

A registered API becomes a local MCP server over standard input and output,
with one tool per operation. One process serves one API; for several, add one
entry per API in the client. Registered APIs only.

```bash
claude mcp add mealie -- gh openapi mcp mealie   # Claude Code
gh openapi mcp --help
```

- Tool name: that of the generated command (or its alias) with `_` in place of
  spaces and hyphens (`recipes list` becomes `recipes_list`). Above 64
  characters it is shortened in a stable way; `show` and the command's `--help`
  print `MCP tool: <name>`.
- Input: one property per parameter and the JSON body in `body`. There is no
  input for credentials, free-form headers, server, `--dry-run` or `--yes`.
  The description and constraints of each parameter and field go in full
  into the input schema, also a description written next to a `$ref` (3.1).
  Values and property names go unchanged; if one has invisible characters, the
  tool description shows it with `\u` escapes. A `oneOf` or `anyOf` with a
  usable `discriminator` gets, at the end of its description, the property
  and the variant each recognized value indicates (`Discriminator: property
  "petType"; "Cat" = Cat, "Dog" = Dog, "cat" = Cat, "dog" = Dog.`: the
  `mapping` keys and the component names); nothing else in the schema
  changes.
- Form body (`application/x-www-form-urlencoded`): `body` is an object with
  the fields, encoded by the server like the CLI does. A password field
  (`format: password`, or named `password` or `client_secret`, any case) is
  not an input and is refused if sent; the description says so. The same
  goes for a password property of an object field sent exploded (as
  `creds/password`), also when declared in an `allOf` branch of the field;
  its key, in any case and declared or not, also leaves the field's
  `const`, `example`, `examples`, `default` and `enum` in the schema,
  including inside `allOf` branches (such as a `$ref` with `const` or
  `enum` next to it, in 3.1); an `anyOf`/`oneOf` branch of the field that
  requires it is removed from the schema entirely, and when every branch
  requires it, a required field is refused on every call, as below. A
  field whose `const`, every `enum` item,
  every `anyOf`/`oneOf` branch or any one `allOf` branch carries the
  password is a password field too: if optional, it is left out of the
  tool, which sends without it and refuses a call that carries it. If a
  password field is required, the tool exists but every call is refused
  with the CLI command to run instead. A validation error that would quote
  a password from the schema has its reason hidden, also when it comes from
  another declaration of the field in the body's `allOf`, `anyOf` or
  `oneOf` branches.
- Examples: the spec's examples go into the input schema as the JSON Schema
  `examples` keyword (never `example`), only the values: at most 3 per place,
  and an example above 2,000 characters is left out, never cut. A parameter's
  or media type's examples replace the schema's in the property; an
  `externalValue` never goes to the tool and is never fetched. File path
  inputs have no examples; with a file field, the `body` property itself
  has none either, while its text fields keep theirs.
- GET, HEAD and OPTIONS are read-only; DELETE, PUT and PATCH are destructive;
  POST is not. DELETE is sent without asking: the protection is the annotation
  in the client.
- Same validation, credential and sending as the generated command. Login and
  logout take effect on the next call; the spec and aliases are read at startup.
  An error at a union with `discriminator` names the indicated variant and its
  failing fields, or the recognized values; a `discriminator` that cannot be
  used is ignored, with a warning in the result (see
  [Generated commands](comandos-gerados.md)).
- An operation whose `security` needs schemes together gets the credentials of
  all of them; with only part of them, the tool returns an error naming the
  missing schemes and the login command, before sending (not a 401 from the
  API). Logging in to the missing scheme applies to the next call.
- An operation whose `servers` (its own or its path's) is in another origin is
  still a tool, but its description says the call is refused, and the call
  returns an error. The tool has no input for the address: run the command with
  `--server`, or register the API under another name with that address in
  `--server`. The same goes for the item and the variable values of `servers`:
  the tools have no input for them and use the choice saved in the
  registration; for another region or environment, register the API under
  another name with `--server-item`/`--server-var` and serve that name.
- Upload: `--upload-dir DIR` (repeatable). Without it, upload tools refuse
  files. See [Upload](upload.md).

See [SPEC-004](specs/SPEC-004-servidor-mcp/spec.md).

## Details

**MCP server:** the same registered API becomes a local MCP server, over
standard input and output, in which each operation is a tool. One process
serves one API; for several, one entry per API in the client. Registered APIs
only (not a file or URL).

```bash
claude mcp add mealie -- gh openapi mcp mealie   # Claude Code
gh openapi mcp --help
```

The tool has the name of the generated command (or of the alias) with `_` in
place of space and hyphen (`recipes list` becomes `recipes_list`). A name over
64 characters is shortened in a stable way (55 characters, `_` and 8 digits of
the sha256 of the full name); the command keeps the full name, and `show` and
the command's `--help` show `MCP tool: <name>`. The tool's input has one
property per path, query and header parameter (except `Accept`,
`Content-Type` and `Authorization`, which OpenAPI says to ignore; two headers
that differ only in case are one property), with the original name
(`<in>_<name>` when it repeats, is `body` or has a character outside
`[A-Za-z0-9_.-]`), and the JSON body in `body`, as an object. Each
`<in>_<name>` property sets only its own parameter. A path parameter
that is a list takes an array, and one that is an object takes a JSON object,
sent in the declared `style` with the properties in the order received (see
[Path parameter styles](comandos-gerados.md#path-parameter-styles)). A query
parameter that is an object also takes a JSON object, sent in the declared
`style` (see [Query parameter styles](comandos-gerados.md#query-parameter-styles));
an object in a header is refused. A query parameter with `allowEmptyValue`
also takes `""` (and `[""]` when it is a list), whatever its type, and its
description says `May be sent empty ("").`; `""` goes as `name=`, while `null`
and `[]` count as not given. `allowReserved` applies as in the command (see
[`allowReserved` and `allowEmptyValue` in query](comandos-gerados.md#allowreserved-and-allowemptyvalue-in-query)). There is no input
for a credential, a free header, the server, `--dry-run`, `--yes` or for
skipping validation. GET, HEAD and OPTIONS are read-only; DELETE, PUT and PATCH
are destructive; POST is not. The call goes through the same validation,
credential and sending as the generated command, and DELETE is sent without
asking (the only safeguard is the client honoring the destructive annotation). The result carries
`HTTP <status>` and the response body; status >= 400 comes as an error.
Warnings (unchecked pattern, ignored discriminator, credential not sent) come at
the end of the result; for a security scheme the extension does not send, the
warning only names it and does not suggest a tool argument for the secret.
When a security requirement is missing part of its credentials, the result
names the missing schemes and the login command the person runs in a
terminal, without a `-H` example; a variable only applies after the server
restarts. A cookie parameter is not a tool input; a path, query or header
parameter with the same name keeps its property, and the cookie is not sent.
In the CLI, `-p name=value` goes to the path, query or header parameter with
the same name when there is only one, and the cookie goes by
`-H "Cookie: name=..."`.
The credential comes from the login or the variable, with the rules
above; login and logout apply to the next call, without a restart. Spec and
aliases are read at startup.

A deprecated operation is still a tool: its description says `Deprecated` after
`METHOD /path`, a deprecated parameter has `deprecated: true` in the input
schema, and the result of every request sent ends with
`warning: deprecated operation: METHOD /path` (it does not turn the result into
an error). `externalDocs` links are not part of the tools.

`mcp` is a command of the extension and cannot be the name of a registered
API; an old registration with that name keeps working in `list`, `show`,
`call` and `api`, loses its generated commands (the extension warns you to
rename it) and can be served with `gh openapi mcp mcp`.
