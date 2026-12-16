# Documentação

Guias de uso da extensão `gh openapi`, por recurso. O [README](../README.md) do
repositório traz a instalação e a visão geral; o texto completo e detalhado de
cada comportamento continua nele e nas especificações.

| Guia | Assunto | Especificação |
|---|---|---|
| [Registrar uma API](registrar-api.md) | `api add/list/show/refresh/remove`, endereço base | [SPEC-001](specs/SPEC-001-registrar-api/spec.md) |
| [Comandos gerados e apelidos](comandos-gerados.md) | um comando por operação, flags, apelidos | [SPEC-002](specs/SPEC-002-comandos-gerados/spec.md) |
| [Login com token](login-token.md) | token no chaveiro, `GH_OPENAPI_TOKEN_<NOME>`, token do `gh` | [SPEC-003](specs/SPEC-003-login-chaveiro/spec.md) |
| [Login pelo navegador](login-navegador.md) | OAuth2 (PKCE), Entra ID | [SPEC-008](specs/SPEC-008-login-navegador/spec.md) |
| [Servidor MCP](servidor-mcp.md) | `gh openapi mcp`, tools | [SPEC-004](specs/SPEC-004-servidor-mcp/spec.md) |
| [Paginação](paginacao.md) | `--paginate` e tetos | [SPEC-005](specs/SPEC-005-paginacao/spec.md) |
| [Upload de arquivos](upload.md) | multipart, corpo inteiro, `--upload-dir` | [SPEC-006](specs/SPEC-006-upload-arquivos/spec.md) |
| [Swagger 2.0](swagger2.md) | o que muda em relação à 3.x | [SPEC-007](specs/SPEC-007-swagger-2/spec.md) |
| [Referência de comandos](referencia.md) | comandos, flags fixas, variáveis | |
| [Limitações conhecidas](limitacoes.md) | tetos, recusas | |

As [especificações](specs/README.md) são documentação de projeto (o quê e por
quê), não guias de uso.
