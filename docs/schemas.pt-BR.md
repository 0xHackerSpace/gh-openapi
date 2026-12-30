# Schemas de components

[English](schemas.md) · **Português**

`gh openapi component:schemas` mostra os schemas de `components.schemas` com a
documentação deles, sem passar por uma operação. Funciona com nome
registrado, arquivo ou URL, como `list` e `show`.

```bash
gh openapi component:schemas billing             # nome, tipo, title ou 1ª linha do description
gh openapi component:schemas billing Customer    # um schema em detalhe
```

O detalhe mostra:

- o title e o description inteiro;
- o tipo, ou a composição: `One of: A | B`, `Any of: ...` e
  `All of: A | B (fields merged below)`; o discriminator com a propriedade e o
  mapeamento (`Discriminator: type (card = CardMethod, pix = PixMethod)`);
- cada campo com tipo (o nome do schema referenciado, `array of X`,
  `one of: A | B`), obrigatório, restrições em forma curta e a primeira linha
  do description;
- os `$defs` locais, pelo nome;
- as operações que o usam, direto ou por outro schema, e onde: parâmetro,
  corpo da requisição ou resposta;
- o link de `externalDocs` do schema (`External docs: URL — primeira linha da
  descrição`), só com URL `http` ou `https` absoluta, sem usuário e senha; nada
  é buscado.

Schemas booleanos aparecem como `any value` (`true`) e `none` (`false`).

## Description e restrições na ajuda

O `--help` dos comandos gerados e o `show` mostram, para cada parâmetro e
campo, o tipo, `required`, as restrições em forma curta (`format`, `pattern`,
`minimum`/`maximum`, `exclusive minimum`, `multiple of`, `length 2..80`,
`items 1..5`, `unique items`, `default`, `const`, `read-only`, `write-only`,
`deprecated`), a primeira linha do description (cortada em 80 caracteres, com
`…`) e os valores do enum:

```
--name   field name: string, required, length 2..120
--limit  query limit: integer, minimum 1, maximum 100, default 20. Itens por página
```

Com `allOf`, aparecem as restrições de todas as partes, e do enum só os valores
que todas aceitam.

Campos `readOnly` do corpo não viram flag (o servidor preenche); continuam
aceitos por `-f nome=valor`. As tools MCP recebem o description inteiro,
inclusive o escrito ao lado de um `$ref` (OpenAPI 3.1).

Veja a [SPEC-010](specs/SPEC-010-component-schemas/spec.md).
