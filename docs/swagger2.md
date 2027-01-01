# Swagger 2.0

**English** · [Português](swagger2.pt-BR.md)

A `swagger: "2.0"` spec is used like a 3.x one, with the same rules:
registration, generated commands, `call`, MCP tools, login, pagination and
upload. The conversion happens in memory on every open; the registration keeps
the 2.0 spec as published.

What is specific to 2.0:

- Base URL: `host` + `basePath`, with `https` if `schemes` lists it, otherwise
  `http`. Without `host`, the origin of the spec's URL plus `basePath` (if the
  spec was read from a file, `--server` is required). `ws` and `wss` do not
  count.
- Body: `in: body` in the format from `consumes` (the operation's, otherwise
  the global one; with neither, JSON). The response follows `produces`.
  `consumes: []` or `produces: []` on the operation clears the global one.
- Lists in query, header, path and `formData` follow `collectionFormat` (`csv`
  when absent, `ssv`, `tsv`, `pipes`, `multi`).
- `formData` with `type: file` is a multipart upload (if `consumes` leaves no
  multipart, a value in the file field is refused); without a file it is sent
  as `application/x-www-form-urlencoded`. In `formData`, only the form types of
  `consumes` count: never JSON.
- Login: each entry of `securityDefinitions` is a scheme; `basic` and `apiKey`
  in query are refused.
- Not supported: Swagger 1.x, vendor extensions that change behavior
  (`x-ms-*`) and XML bodies.

Details below; see also [SPEC-007](specs/SPEC-007-swagger-2/spec.md).

## Details

**Swagger 2.0:** a `swagger: "2.0"` spec is used as a 3.x one, with the same
rules: registry, generated commands, `call`, MCP tools, login, pagination and
upload. The conversion is done in memory on every open; the registry keeps
the 2.0 spec as published (with external `$ref` merged into a single file) and
`api show` shows `swagger 2.0`. What is specific to 2.0:

- Base URL: `host` + `basePath`, with `https` if `schemes` lists it, otherwise
  `http`; without `schemes`, the scheme the spec was read from (`https` when
  read from a file). Without `host`, the origin of the spec URL plus the
  `basePath` (read from a file, it asks for `--server`). `ws` and `wss` do not
  count: a spec with only those asks for `--server`. An operation's `schemes`
  does not change the URL. With `host`, each scheme of the root `schemes` is a
  numbered item, in the spec's order (`ws` and `wss` are numbered and
  refused), and `--server-item N` picks one; without the flag, the choice
  above applies. Without `host` or `schemes`, the list has a single item. A
  `host` with a scheme, path or `user:password@` is refused.
- Body: the `in: body` parameter, in the format of the operation's `consumes`,
  otherwise the global one; with none, JSON. The response follows the
  operation's `produces`, otherwise the global one, otherwise JSON; a
  response `$ref` to `#/responses` follows the operation's `produces` just
  like the same response declared inline, so a GET can change its name
  (`get` to `list` or back) and gain or lose pagination. An empty list on the
  operation (`consumes: []`, `produces: []`) clears the global one in any
  operation: the `in: body` body goes as JSON (a `formData` body goes as
  urlencoded, or multipart with a file) and the response is read as JSON,
  also when it is a `$ref` to `#/responses`. So a GET can change its
  name (`get` to `list`) and become pageable. No `Accept` header is sent
  from `produces`; only the one you pass in `-H`.
- Lists in query, header, path and `formData` are serialized per `collectionFormat`: `csv`
  (also when absent) `a,b`, `ssv` `a b`, `tsv` with a tab, `pipes` `a|b`,
  `multi` repeated (in query, `csv=a,b`, `ssv=a%20b`, `tsv=a%09b`,
  `pipes=a%7Cb`, with the separator inside the data escaped; before,
  `csv=a%2Cb` and `ssv=a+b`) (in `formData`, one part per item). In `call`, a repeated
  `-p` on a list parameter accumulates the items (`-p tags=a -p tags=b`), in
  any format; a value already joined with the format's separator also works
  (`-p tags=a,b` in `csv`, `-p "tags=a b"` in `ssv`). On a scalar parameter
  the last `-p` wins.
- `allowEmptyValue` of an `in: query` parameter (inline, from `#/parameters`
  or on the path) works as in 3.x: `--flag=` or `-p flag=` sends `flag=`
  without checking the schema (see
  [`allowReserved` and `allowEmptyValue` in query](comandos-gerados.md#allowreserved-and-allowemptyvalue-in-query)).
  The one of `formData` is not covered yet.
- In an operation with `formData`, only the form types of `consumes`
  (`application/x-www-form-urlencoded` and `multipart/form-data`, with or
  without parameters) count; JSON, XML and wildcards (`*/*`, `multipart/*`)
  are ignored, so the body never goes as JSON. The operation's `consumes`
  applies when it has a form type; with items but none of them, it counts as
  absent. Without it, the global one applies when it has a form type (only
  its form types). With neither, the rule for when there is no `consumes`.
  `consumes: []` on the operation clears the global one: the rule for when
  there is no `consumes` applies. Help, `show` and the tool only list the
  formats that count. An `in: body` operation follows `consumes` as before;
  there too, `consumes: []` clears the global one (the body goes as JSON).
- `formData` with `type: file` in an operation whose formats that count do
  not include multipart (e.g. `consumes`
  `[application/json, application/x-www-form-urlencoded]`, or only
  urlencoded): a value in the file field is refused before sending (`the
  file field requires multipart/form-data ... nothing was sent`), also in
  `--dry-run` and in the tool; the file never goes urlencoded. Without a
  value in it, the call goes urlencoded with the text fields. If that file
  field is required, the operation cannot be used: without it, it is refused
  as required; with it, by this rule.
- `formData` with `type: file` is a multipart upload (also without
  `consumes`, or with JSON next to `multipart/form-data`); `formData` without a
  file is sent as
  `application/x-www-form-urlencoded` (lists by `collectionFormat`; an empty
  string only with `allowEmptyValue: true`); with `consumes` multipart and
  urlencoded, it stays multipart. A binary
  `in: body` with a non-JSON `consumes` is the whole body as a file. With a
  JSON `consumes`, or without `consumes`, it is a JSON body: only a JSON
  string passes (and `null` when the schema has `x-nullable: true`), and a file in `--input` is refused before sending. With a
  mixed `consumes` (JSON and `application/octet-stream`),
  `-H "Content-Type: application/octet-stream"` sends the file.
- Login: each `securityDefinitions` entry is a scheme (`api login --scheme
  <name>`); `apiKey` in a header takes the value as typed (e.g. `token abc` in
  Gitea), `oauth2` of any flow goes as `Bearer`; `basic` and `apiKey` in query
  are refused.
- An unusable spec (two `in: body`, `body` with `formData`, unknown `oauth2`
  flow) is refused with the operation in the message. Out of scope: Swagger
  1.x, vendor extensions that change behavior (`x-ms-*`), XML body.
