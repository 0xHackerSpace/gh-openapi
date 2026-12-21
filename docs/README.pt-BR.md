# Documentação

[English](README.md) · **Português**

Guias de uso da extensão `gh openapi`, por recurso. O [README](../README.pt-BR.md) do
repositório traz a instalação e um tour rápido; cada guia começa com um resumo
e termina com o texto completo e detalhado de cada comportamento.

| Guia | Assunto | Especificação |
|---|---|---|
| [Registrar uma API](registrar-api.pt-BR.md) | `api add/list/show/refresh/remove`, endereço base | [SPEC-001](specs/SPEC-001-registrar-api/spec.md) |
| [Criar uma spec](criar-spec.pt-BR.md) | `init`, template mínimo de OpenAPI 3.1 | [SPEC-009](specs/SPEC-009-init/spec.md) |
| [Schemas de components](schemas.pt-BR.md) | `component:schemas`, description e restrições na ajuda | [SPEC-010](specs/SPEC-010-component-schemas/spec.md) |
| [Comandos gerados e apelidos](comandos-gerados.pt-BR.md) | um comando por operação, flags, apelidos | [SPEC-002](specs/SPEC-002-comandos-gerados/spec.md) |
| [Login com token](login-token.pt-BR.md) | token no chaveiro, `GH_OPENAPI_TOKEN_<NOME>`, token do `gh` | [SPEC-003](specs/SPEC-003-login-chaveiro/spec.md) |
| [Login pelo navegador](login-navegador.pt-BR.md) | OAuth2 (PKCE), Entra ID | [SPEC-008](specs/SPEC-008-login-navegador/spec.md) |
| [Servidor MCP](servidor-mcp.pt-BR.md) | `gh openapi mcp`, tools | [SPEC-004](specs/SPEC-004-servidor-mcp/spec.md) |
| [Paginação](paginacao.pt-BR.md) | `--paginate` e tetos | [SPEC-005](specs/SPEC-005-paginacao/spec.md) |
| [Upload de arquivos](upload.pt-BR.md) | multipart, corpo inteiro, `--upload-dir` | [SPEC-006](specs/SPEC-006-upload-arquivos/spec.md) |
| [Swagger 2.0](swagger2.pt-BR.md) | o que muda em relação à 3.x | [SPEC-007](specs/SPEC-007-swagger-2/spec.md) |
| [Referência de comandos](referencia.pt-BR.md) | comandos, flags fixas, variáveis | |
| [Limitações conhecidas](limitacoes.pt-BR.md) | tetos, recusas | |
| [Desenvolvimento](desenvolvimento.pt-BR.md) | alvos do `make`, estrutura do código, release, GIFs de demonstração | |

As [especificações](specs/README.md) são documentação de projeto (o quê e por
quê), não guias de uso.
