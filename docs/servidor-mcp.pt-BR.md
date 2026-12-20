# Servidor MCP

[English](servidor-mcp.md) · **Português**

A API registrada vira um servidor MCP local, pela entrada e saída padrão, com
uma tool por operação. Um processo serve uma API; para várias, uma entrada por
API no cliente. Só API registrada.

```bash
claude mcp add mealie -- gh openapi mcp mealie   # Claude Code
gh openapi mcp --help
```

- Nome da tool: o do comando gerado (ou do apelido) com `_` no lugar de espaço
  e hífen (`recipes list` vira `recipes_list`). Acima de 64 caracteres é
  encurtado de forma estável; `show` e o `--help` do comando mostram
  `Tool MCP: <nome>`.
- Entrada: uma propriedade por parâmetro e o corpo JSON em `body`. Não há
  entrada para credencial, header livre, servidor, `--dry-run` ou `--yes`.
  O description e as restrições de cada parâmetro e campo vão inteiros ao
  schema de entrada, inclusive um description escrito ao lado de um `$ref`
  (3.1).
- GET, HEAD e OPTIONS são só leitura; DELETE, PUT e PATCH são destrutivos;
  POST não. DELETE vai sem perguntar: a proteção é a anotação no cliente.
- Mesma validação, credencial e envio do comando gerado. Login e logout valem
  na chamada seguinte; spec e apelidos são lidos ao iniciar.
- Upload: `--upload-dir PASTA` (repetível). Sem ele, as tools de upload
  recusam arquivo. Veja [Upload](upload.pt-BR.md).

Veja a [SPEC-004](specs/SPEC-004-servidor-mcp/spec.md).
