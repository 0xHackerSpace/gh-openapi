# Swagger 2.0

[English](swagger2.md) · **Português**

Uma spec `swagger: "2.0"` é usada como uma 3.x, com as mesmas regras: registro,
comandos gerados, `call`, tools MCP, login, paginação e upload. A conversão é
feita em memória a cada abertura; o registro guarda a spec 2.0 como publicada.

O que é próprio do 2.0:

- Endereço base: `host` + `basePath`, com `https` se `schemes` o lista, senão
  `http`. Sem `host`, a origem da URL da spec mais o `basePath` (lida de
  arquivo, pede `--server`). `ws` e `wss` não contam.
- Corpo: `in: body` no formato do `consumes` (da operação, senão global; sem
  nenhum, JSON). A resposta segue o `produces`.
- Listas em query, header, path e `formData` seguem o `collectionFormat`
  (`csv` quando ausente, `ssv`, `tsv`, `pipes`, `multi`).
- `formData` com `type: file` é upload multipart; sem arquivo seria
  `application/x-www-form-urlencoded` e é recusado.
- Login: cada entrada de `securityDefinitions` é um esquema; `basic` e
  `apiKey` em query são recusados.
- Fora: Swagger 1.x, extensões de fornecedor que mudam comportamento
  (`x-ms-*`) e corpo XML.

Veja o [README](../README.pt-BR.md) e a [SPEC-007](specs/SPEC-007-swagger-2/spec.md).
