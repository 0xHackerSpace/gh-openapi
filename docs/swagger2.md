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
- Lists in query, header, path and `formData` follow `collectionFormat` (`csv`
  when absent, `ssv`, `tsv`, `pipes`, `multi`).
- `formData` with `type: file` is a multipart upload; without a file it would be
  `application/x-www-form-urlencoded` and is refused.
- Login: each entry of `securityDefinitions` is a scheme; `basic` and `apiKey`
  in query are refused.
- Not supported: Swagger 1.x, vendor extensions that change behavior
  (`x-ms-*`) and XML bodies.

See the [README](../README.md) and [SPEC-007](specs/SPEC-007-swagger-2/spec.md).
