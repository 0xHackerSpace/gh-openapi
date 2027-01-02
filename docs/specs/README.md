# Especificações

Uma pasta por fatia ou capacidade: `SPEC-NNN-<slug>/`, com `spec.md` (O QUÊ),
`plan.md` (COMO) e `tasks.md` (ORDEM). Modelos em [`templates/`](./templates/).

## Etapas e portões

| Etapa | Agente | Portão |
|---|---|---|
| Especificar | `produto` | Todas as seções; critérios numerados e verificáveis |
| Esclarecer | `produto` | Nenhum `[PRECISA ESCLARECER]`; **Ian aprova** e o `status` vira `aprovada` |
| Planejar | `arquiteto`, `planejador` | Todo critério na tabela de cobertura; **Ian aprova** |
| Tarefas | `planejador` | Todo critério referenciado por uma tarefa |
| Implementar | `implementador` | Notas de estado dizem o que foi e o que não foi exercitado |

Especificação diz o QUÊ, nunca o COMO. Dúvida que muda o resultado vira
`[PRECISA ESCLARECER]`. Mudança de comportamento altera a spec existente.
Números não são reutilizados.

`status`: `rascunho`, `aprovada`, `implementada`, `parcial`, `substituida`.
`verificacao`: `automatizada`, `manual`, `ausente`.

## Índice

| ID | Título | Status | Verificação |
|---|---|---|---|
| [SPEC-001](./SPEC-001-registrar-api/spec.md) | Abrir OpenAPI 3.1 e registrar uma API por nome | implementada | automatizada |
| [SPEC-002](./SPEC-002-comandos-gerados/spec.md) | Comandos e flags gerados da especificação, com apelidos | implementada | automatizada |
| [SPEC-003](./SPEC-003-login-chaveiro/spec.md) | Login com o token no chaveiro do sistema | implementada | automatizada |
| [SPEC-004](./SPEC-004-servidor-mcp/spec.md) | Servidor MCP com todas as operações como tools | parcial | automatizada |
| [SPEC-005](./SPEC-005-paginacao/spec.md) | Busca automática de todas as páginas, com limites de resposta, timeout e cancelamento | implementada | automatizada |
| [SPEC-006](./SPEC-006-upload-arquivos/spec.md) | Upload de arquivos (multipart/form-data e corpo binário) | implementada | automatizada |
| [SPEC-007](./SPEC-007-swagger-2/spec.md) | Swagger 2.0 | implementada | automatizada |
| [SPEC-008](./SPEC-008-login-navegador/spec.md) | Login pelo navegador (OAuth2 e Entra ID) | implementada | automatizada |
| [SPEC-009](./SPEC-009-init/spec.md) | Comando init, template mínimo de OpenAPI 3.1 | implementada | automatizada |
| [SPEC-010](./SPEC-010-component-schemas/spec.md) | Schemas: description e restrições na ajuda e comando component:schemas | implementada | automatizada |
| [SPEC-011](./SPEC-011-variaveis-server/spec.md) | Variáveis de server: escolher valor e enum | implementada | automatizada |
| [SPEC-012](./SPEC-012-estilos-path/spec.md) | Estilos de parâmetro de path (matrix, label e simple) | implementada | automatizada |
| [SPEC-013](./SPEC-013-exemplos/spec.md) | Exemplos da spec no show e nas tools MCP | implementada | automatizada |
| [SPEC-014](./SPEC-014-deprecated-externaldocs/spec.md) | deprecated e externalDocs na listagem, no show, na ajuda e no MCP | implementada | automatizada |
| [SPEC-015](./SPEC-015-discriminator/spec.md) | discriminator guiando o erro de validação e o MCP | implementada | automatizada |
| [SPEC-016](./SPEC-016-seguranca-and/spec.md) | Segurança com vários esquemas juntos (AND) | implementada | automatizada |
| [SPEC-017](./SPEC-017-form-urlencoded/spec.md) | Corpo application/x-www-form-urlencoded | implementada | automatizada |
| [SPEC-018](./SPEC-018-objetos-query/spec.md) | Parâmetros: objetos em query (deepObject e form com explode) | implementada | automatizada |
| [SPEC-019](./SPEC-019-allowreserved/spec.md) | Parâmetros de query com allowReserved e allowEmptyValue | implementada | automatizada |
| [SPEC-020](./SPEC-020-mcp-mensagem-credencial/spec.md) | Mensagens da tool MCP sobre credencial sem sugerir -H | implementada | automatizada |
| [SPEC-021](./SPEC-021-swagger2-formdata-consumes/spec.md) | Swagger 2.0, formData com consumes JSON vai como formulário | implementada | automatizada |
| [SPEC-022](./SPEC-022-senha-const-tool/spec.md) | Senha de objeto explodido fora do const no schema da tool | implementada | automatizada |
| [SPEC-023](./SPEC-023-cookie-mesmo-nome/spec.md) | Parâmetro com o mesmo nome de um cookie não recusa a chamada | implementada | automatizada |
| [SPEC-024](./SPEC-024-swagger2-lista-vazia/spec.md) | Swagger 2.0, consumes e produces vazios na operação limpam o global | implementada | automatizada |
| [SPEC-025](./SPEC-025-senha-allof-tool/spec.md) | Senha em const ou enum dentro de allOf fora do schema e dos erros da tool | implementada | automatizada |
| [SPEC-026](./SPEC-026-parametros-mesmo-nome/spec.md) | Parâmetros com o mesmo nome e in diferente não se misturam | implementada | automatizada |
| [SPEC-027](./SPEC-027-swagger2-produces-responses/spec.md) | Swagger 2.0, resposta $ref para #/responses segue o produces da operação | implementada | automatizada |
| [SPEC-028](./SPEC-028-swagger2-binario-sem-consumes/spec.md) | Corpo JSON com schema string binária recusa valor que não é string | implementada | automatizada |
| [SPEC-029](./SPEC-029-headers-ignorados/spec.md) | Headers que a OAS manda ignorar e header repetido só na caixa | implementada | automatizada |
