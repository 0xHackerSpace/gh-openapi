# Known limitations

**English** · [Português](limitacoes.pt-BR.md)

- A `application/x-www-form-urlencoded` body is sent (see [generated
  commands](comandos-gerados.md)), but the MCP tool never takes a password
  field: an operation with a required password field only runs on the CLI.
  This includes an object field whose `const`, every `enum` item, every
  `anyOf`/`oneOf` branch or any one `allOf` branch carries the password.
  The password key still shows in the tool schema when it is nested deeper
  in a value, is in a component reached another way (`items`, `not`,
  `additionalProperties`...) or shared with another input of the same tool,
  or is in free text (`description`, `title`); no such case sends it. A
  charset other than UTF-8 is not converted, and the body nesting that
  OpenAPI does not define is refused.
- XML bodies and vendor extensions that change behavior (`x-ms-*`) are not
  supported. Neither is Swagger 1.x.
- Path parameters: only `simple`, `label` and `matrix` styles (others are
  refused on send); object properties must be scalar, and in `label` with
  `explode` an item, name or value cannot contain `.`.
- Query parameters: `form`, `spaceDelimited`, `pipeDelimited` and
  `deepObject` styles. A list in `deepObject` (e.g. Stripe `expand`) is
  refused, and so are nested objects outside `deepObject`. `style` and
  `explode` of headers and cookies, and parameters declared with `content`,
  are not supported.
- `allowReserved` sends `;` literal. A server written in Go (`net/url`)
  drops the whole pair with a raw `;`, and others may take it as a separator:
  the API answers as if the parameter was not sent. Give `%3B` instead, which
  goes as given. `&` cannot be sent as a raw character. `allowReserved` and
  `allowEmptyValue` only apply to query: in path, header and cookie they are
  ignored.
- `in: cookie` parameters do not go by flag or `-p` (the call is refused);
  use `-H "Cookie: name=value"`. If exactly one path, query or header
  parameter has the same name, the flag and `-p` go to that parameter and the
  call is sent; with two or more, use `-p <in>:<name>=value` or the
  `--<in>-<name>` flag.
- Header parameters named `Accept`, `Content-Type` or `Authorization` are
  ignored: send them with `-H` (CLI) or through the credential. An API whose
  only way to authenticate is such a parameter, without a supported security
  scheme, cannot be used from the MCP tool.
- `servers` of an operation or path in another origin (scheme, host or port)
  only with `--server`. `--server-item` and `--server-var` choose the item and
  the variable values, but in a call they never leave the origin of the base
  URL: for another origin, use `--server` or register the API under another
  name with that choice.
- Security schemes refused at login: `apiKey` in query or cookie,
  `http basic`, `mutualTLS`.
- Schemes that go together: each scheme needs its own login (no login of
  several schemes in one command, no logout of a single scheme); a
  requirement with two schemes in the same header is never sent.
- Limits: 30 s per request, 10 MiB per response, 64 MiB per remote spec
  read (the spec and each external reference); pagination with 100 pages and
  10,000 items in the CLI, and 20 pages, 1,000 items and 256 KiB in the MCP
  tool; upload with 100 MiB in the CLI and 20 MiB in the tool.
- A `pattern` that Go's regexp does not accept (e.g. lookahead) is not checked,
  with a warning on stderr.
- Browser login: public client only, no `client_secret`; the token is not
  revoked on logout; requires the keychain.
- Hard links and mount points inside an `--upload-dir` directory are not
  detected.
- The spec of a registered API stays fixed until `api refresh`; the MCP server
  reads the spec and aliases only at startup.

Details in each [guide](README.md); rationale in the
[specifications](specs/README.md).
