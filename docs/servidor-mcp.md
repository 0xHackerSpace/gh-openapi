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
- GET, HEAD and OPTIONS are read-only; DELETE, PUT and PATCH are destructive;
  POST is not. DELETE is sent without asking: the protection is the annotation
  in the client.
- Same validation, credential and sending as the generated command. Login and
  logout take effect on the next call; the spec and aliases are read at startup.
- Upload: `--upload-dir DIR` (repeatable). Without it, upload tools refuse
  files. See [Upload](upload.md).

See [SPEC-004](specs/SPEC-004-servidor-mcp/spec.md).
