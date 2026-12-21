# gh-openapi

**English** · [Português](README.pt-BR.md)

[![ci](https://github.com/0xHackerSpace/gh-openapi/actions/workflows/ci.yml/badge.svg)](https://github.com/0xHackerSpace/gh-openapi/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/0xHackerSpace/gh-openapi)](https://goreportcard.com/report/github.com/0xHackerSpace/gh-openapi)
[![coverage](https://raw.githubusercontent.com/0xHackerSpace/gh-openapi/badges/.badges/main/coverage.svg)](https://github.com/0xHackerSpace/gh-openapi/actions/workflows/ci.yml)
[![License: MPL-2.0](https://img.shields.io/badge/license-MPL--2.0-brightgreen)](LICENSE)
[![Go 1.26.7](https://img.shields.io/badge/go-1.26.7-00ADD8?logo=go&logoColor=white)](go.mod)

Turn any OpenAPI or Swagger spec into `gh` commands and MCP tools, with no code generation.

<img alt="Registering an API and calling a generated command" src="docs/demo/commands.gif" width="800" />

An extension for the [GitHub CLI](https://cli.github.com), written in Go with
[go-gh](https://github.com/cli/go-gh). It reads Swagger 2.0, OpenAPI 3.0 and
3.1 (file or URL, JSON or YAML).

## Installation

```bash
gh extension install 0xHackerSpace/gh-openapi
gh extension upgrade openapi
```

To build from source, see [Development](docs/desenvolvimento.md).

## Quick start

**Start a spec.** `init` writes a minimal, valid OpenAPI 3.1 template
([guide](docs/criar-spec.md)).

<img alt="gh openapi init and list" src="docs/demo/init.gif" width="800" />

**Register it once, then use generated commands.** Each operation becomes
`gh openapi <api> <resource...> <verb>`, with one flag per parameter and body
field ([registering](docs/registrar-api.md), [generated commands](docs/comandos-gerados.md)).

```bash
gh openapi api add petstore ./openapi.yaml
gh openapi petstore pets list
gh openapi petstore pets create --name Rex --price 12.5 --dry-run
```

**Explore the schemas** in `components.schemas`, with the operations that use
each one ([guide](docs/schemas.md)).

<img alt="gh openapi component:schemas" src="docs/demo/schemas.gif" width="800" />

**Nothing invalid is sent.** Parameters and body are validated against the
spec before the request, also under `--dry-run`.

<img alt="A value below the minimum is refused" src="docs/demo/validation.gif" width="800" />

**Or call any spec directly**, by file or URL, without registering it:

```bash
S=https://raw.githubusercontent.com/github/rest-api-description/main/descriptions/api.github.com/api.github.com.json
gh openapi list $S --filter "repos/get"
gh openapi call $S repos/get -p owner=cli -p repo=cli
```

**Serve it to agents.** The same API becomes a local MCP server, one tool per
operation ([guide](docs/servidor-mcp.md)):

```bash
claude mcp add petstore -- gh openapi mcp petstore
```

<img alt="Claude Code creating and listing pets through the MCP tools" src="docs/demo/mcp.gif" width="800" />

## Documentation

- [Per-feature guides](docs/README.md): registry, generated commands and
  aliases, token and browser login (OAuth2, Entra ID), MCP server,
  pagination, file upload, Swagger 2.0, [command reference](docs/referencia.md)
  and [known limitations](docs/limitacoes.md)
- [Specifications](docs/specs/README.md), in Portuguese
- [Development](docs/desenvolvimento.md) · [changelog](CHANGELOG.md)

## Contributing and license

See [CONTRIBUTING.md](CONTRIBUTING.md), the [Code of Conduct](CODE_OF_CONDUCT.md)
and the [security](SECURITY.md) policy.

Licensed under the [Mozilla Public License 2.0](LICENSE).
