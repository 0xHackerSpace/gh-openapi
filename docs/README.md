# Documentation

**English** · [Português](README.pt-BR.md)

Per-feature usage guides for the `gh openapi` extension. The repository
[README](../README.md) covers installation and a quick tour; each guide
starts with a summary and ends with the full, detailed text of each behavior.

| Guide | Subject | Specification |
|---|---|---|
| [Registering an API](registrar-api.md) | `api add/list/show/refresh/remove`, base URL | [SPEC-001](specs/SPEC-001-registrar-api/spec.md) |
| [Creating a spec](criar-spec.md) | `init`, minimal OpenAPI 3.1 template | [SPEC-009](specs/SPEC-009-init/spec.md) |
| [Component schemas](schemas.md) | `component:schemas`, descriptions and constraints in the help | [SPEC-010](specs/SPEC-010-component-schemas/spec.md) |
| [Generated commands and aliases](comandos-gerados.md) | one command per operation, flags, aliases | [SPEC-002](specs/SPEC-002-comandos-gerados/spec.md) |
| [Token login](login-token.md) | token in the keychain, `GH_OPENAPI_TOKEN_<NAME>`, `gh` token | [SPEC-003](specs/SPEC-003-login-chaveiro/spec.md) |
| [Browser login](login-navegador.md) | OAuth2 (PKCE), Entra ID | [SPEC-008](specs/SPEC-008-login-navegador/spec.md) |
| [MCP server](servidor-mcp.md) | `gh openapi mcp`, tools | [SPEC-004](specs/SPEC-004-servidor-mcp/spec.md) |
| [Pagination](paginacao.md) | `--paginate` and limits | [SPEC-005](specs/SPEC-005-paginacao/spec.md) |
| [File upload](upload.md) | multipart, whole-file body, `--upload-dir` | [SPEC-006](specs/SPEC-006-upload-arquivos/spec.md) |
| [Swagger 2.0](swagger2.md) | what differs from 3.x | [SPEC-007](specs/SPEC-007-swagger-2/spec.md) |
| [Command reference](referencia.md) | commands, fixed flags, variables | |
| [Known limitations](limitacoes.md) | limits, refusals | |
| [Development](desenvolvimento.md) | `make` targets, code layout, release, demo GIFs | |

The [specifications](specs/README.md) are project documentation (what and why,
in Portuguese), not usage guides.
