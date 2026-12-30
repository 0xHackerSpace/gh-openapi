---
id: SPEC-010
titulo: Schemas — description e restrições na ajuda e comando component:schemas
status: implementada
verificacao: automatizada
origem: issue
criado_em: 2026-12-20
atualizado_em: 2026-12-21
implementado_por:
  - internal/spec/describe.go
  - internal/spec/spec.go
  - internal/catalog/catalog.go
  - internal/mcpserver/schema.go
  - internal/mcpserver/server.go
  - internal/registry/registry.go
  - cmd/generated.go
  - cmd/show.go
  - cmd/schemas.go
  - cmd/cmd.go
  - cmd/schemas_test.go
  - internal/spec/describe_test.go
  - testdata/schemas31.yaml
---

# SPEC-010 — Schemas: description e restrições na ajuda e comando component:schemas

Issue de origem: 0xHackerSpace/gh-openapi#37.

## Intenção

Os schemas de `components` só aparecem resolvidos dentro de cada operação, e
sem a documentação deles. O `--help` de um comando gerado mostra cada campo
com nome e tipo, sem as restrições que a validação antes do envio já aplica;
um campo `readOnly` (que o servidor preenche) vira flag; e não há como ver um
schema pelo nome. Esta fatia mostra na ajuda e no `show` o resumo do
description e as restrições de cada parâmetro e campo, cria
`gh openapi component:schemas` e garante que o description dos campos chega
às tools MCP.

Alternativas descartadas: mostrar o schema da resposta por operação (`show
--responses`), formatar Markdown do description, e uma ajuda em duas linhas
por flag (fica uma linha, que cabe em `grep`).

## Decisões

1. **Resumo do description:** a primeira linha não vazia, sem caracteres de
   controle, cortada em 80 caracteres (contados por caractere, não por byte)
   com `…`. Markdown não é interpretado. Sem description no parâmetro, vale o
   do schema. O texto inteiro fica para o MCP e para o detalhe do schema.
2. **Restrições em forma curta**, nesta ordem, separadas por vírgula: `format
   X`, `pattern P`, `minimum N` / `exclusive minimum N` (3.0 booleano e 3.1
   número), `maximum N` / `exclusive maximum N`, `multiple of N`, `length
   A..B` / `min length A` / `max length B`, `items A..B` / `min items A` /
   `max items B`, `unique items`, `default V`, `const V` (V em JSON),
   `read-only`, `write-only`, `deprecated`. Valem as do schema direto (na 3.1,
   com os irmãos de um `$ref` aplicados) e, depois delas, as das partes de
   `allOf`, sem repetir e com um `default` só (o primeiro); as das partes de
   `oneOf`/`anyOf` aparecem só no `component:schemas`. O `enum` segue como
   `(values: ...)`; com `allOf`, só os valores que todas as partes aceitam.
3. **Linha da ajuda:** `tipo, required, restrições. resumo (values: ...)`, a
   mesma no `--help` dos comandos gerados, no `show` e nos campos do
   `component:schemas`.
   _Emenda (issue #102, 2026-12-29): no `show`, a linha segue igual e ganha
   abaixo as linhas de exemplo da SPEC-013; `--help` e `component:schemas`
   não mostram exemplos. (Autorizado pelo Ian em 2026-12-29, issue #102.)_
   _Emenda (issue #88, 2026-12-29): a linha do parâmetro inclui o `deprecated`
   do parâmetro, uma vez só (SPEC-014-06, 07). (Autorizado pelo Ian em
   2026-12-29, issue #88.)_
4. **readOnly:** campo de primeiro nível do corpo com `readOnly` não vira
   flag; aparece como `-f nome=VALUE` com o motivo `read-only` (a validação
   não o recusa na requisição). O MCP não muda.
5. **`show`:** parâmetros com a linha da decisão 3; corpo com cada campo
   (`- nome: linha`), com os campos de `allOf` mesclados.
6. **`component:schemas <spec> [NOME]`**, com `<spec>` como em `list` e
   `show` (nome registrado, arquivo ou URL; Swagger 2.0 incluído). Sem
   `NOME`: um schema por linha, em ordem alfabética, com nome, tipo e o
   `title` ou o resumo do description. Com `NOME`: title, description
   inteiro, tipo, restrições (decisão 2), composição, `$defs` locais
   (só os nomes), campos e onde é usado.
   _Emenda (issue #88, 2026-12-29): o detalhe do schema mostra o `externalDocs`
   dele (SPEC-014-19). (Autorizado pelo Ian em 2026-12-29, issue #88.)_
7. **Composição:** `oneOf`/`anyOf` aparecem como `One of: A | B` (nome do
   schema referenciado, senão o tipo com as restrições entre parênteses);
   `allOf` aparece como `All of: A | B (fields merged below)` e os campos das
   partes são mesclados (nome repetido: vale o primeiro achado; os
   obrigatórios se somam); o discriminator mostra a propriedade e o
   mapeamento. Schema só de composição não tem linha `Type:`.
8. **Tipo de campo no `component:schemas`:** o nome do schema referenciado,
   `array of X`, `one of: A | B`, ou o tipo da spec. Schemas booleanos:
   `any value` (`true`) e `none` (`false`).
9. **Onde é usado:** as operações que alcançam o schema, direto ou por outro
   schema (qualquer subschema: propriedades, itens, composição, condicionais,
   `$defs`...), com o lugar: `parameter X`, `request body`, `response
   <código>`. Callbacks, webhooks e headers de resposta não são seguidos: um
   schema usado só ali aparece com `no operation`. A comparação é pelo
   `$ref`, porque na 3.1 um `$ref` com irmãos é uma cópia.
10. **Nome reservado:** `component:schemas` entra na lista de `ValidNewName`,
    como `init`. Na prática o `:` já é recusado pela regra de nomes, então o
    erro visto é o de nome inválido.
11. **MCP:** o description de um campo vai ao schema de entrada da tool
    (já ia). Faltava o caso 3.1 de `$ref` com description ao lado: agora o
    description de quem usa vai junto do `$ref`, e o `$defs` é montado do
    componente, não da cópia com os irmãos.
12. **Fora:** o schema da resposta de cada operação (não-objetivo; o
    `component:schemas` diz em que resposta um schema aparece).

## Comportamento esperado

`gh openapi <api> <comando> --help` e `gh openapi show` mostram, por
parâmetro e campo, `tipo, required, restrições. resumo (values: ...)`.
`gh openapi component:schemas <spec>` lista os schemas; com `NOME`, mostra o
schema em detalhe. Nome inexistente é erro que cita o nome e o comando de
listagem; spec sem `components.schemas` imprime `No schemas in
components.schemas.`. Erros em inglês com o prefixo `error:`.

## Critérios de aceitação

- **SPEC-010-01** — O resumo é a primeira linha não vazia do description, sem caracteres de controle, com no máximo 80 caracteres e `…` quando cortado.
- **SPEC-010-02** — As restrições saem na forma e na ordem da decisão 2, inclusive `exclusiveMinimum` booleano (3.0) e numérico (3.1).
- **SPEC-010-03** — O `--help` de um comando gerado mostra, por parâmetro, tipo, restrições e resumo (ex.: `query q: string, pattern ^[a-z ]+$, length 2..80. Busca livre por nome.`), sem a segunda linha do description.
  _Emenda (issue #88, 2026-12-29): a linha inclui o `deprecated` do parâmetro,
  não só o do schema (SPEC-014-06). (Autorizado pelo Ian em 2026-12-29, issue
  #88.)_
- **SPEC-010-04** — O `--help` mostra, por campo do corpo, tipo, `required`, restrições, resumo e `(values: ...)`.
- **SPEC-010-05** — Campo `readOnly` não vira flag: `--id` é recusado e a ajuda mostra `-f id=VALUE` com `no flag: read-only`.
- **SPEC-010-06** — `show` mostra os parâmetros com a linha da decisão 3.
  _Emenda (issue #102, 2026-12-29): abaixo da linha, os exemplos do parâmetro
  (SPEC-013-09). (Autorizado pelo Ian em 2026-12-29, issue #102.)_
  _Emenda (issue #88, 2026-12-29): a linha inclui o `deprecated` do parâmetro,
  não só o do schema (SPEC-014-06). (Autorizado pelo Ian em 2026-12-29, issue
  #88.)_
- **SPEC-010-07** — `show` mostra cada campo do corpo com a linha da decisão 3.
  _Emenda (issue #102, 2026-12-29): abaixo da linha, os exemplos do campo e,
  abaixo do media type, os do corpo (SPEC-013-10 e 11). (Autorizado pelo Ian
  em 2026-12-29, issue #102.)_
- **SPEC-010-08** — `component:schemas <spec>` lista os schemas em ordem alfabética com tipo e title, ou resumo do description.
- **SPEC-010-09** — `component:schemas <spec> NOME` mostra title, description inteiro, tipo e campos com tipo, `required`, restrições e resumo.
  _Emenda (issue #88, 2026-12-29): o detalhe mostra também o `externalDocs` do
  schema (SPEC-014-19). (Autorizado pelo Ian em 2026-12-29, issue #88.)_
- **SPEC-010-10** — `allOf` aparece como `All of:` e os campos das partes são mesclados.
- **SPEC-010-11** — `oneOf` aparece como `One of: A | B` e o discriminator com a propriedade e o mapeamento.
- **SPEC-010-12** — O detalhe lista as operações que usam o schema, direto ou por outro schema, com `request body`, `response <código>` ou `parameter X`; sem uso, `no operation`.
- **SPEC-010-13** — Schemas booleanos `true` e `false` são mostrados como `any value` e `none`; `$defs` locais aparecem pelo nome.
- **SPEC-010-14** — Nome inexistente é erro que cita o nome; zero ou mais de dois argumentos é erro de uso; `--help` mostra o uso; spec sem schemas imprime `No schemas in components.schemas.`.
- **SPEC-010-15** — `component:schemas` funciona com nome registrado e aparece na ajuda geral.
- **SPEC-010-16** — `api add component:schemas ...` é recusado.
- **SPEC-010-17** — Na tool MCP, um campo `$ref` com `description` ao lado (3.1) leva esse description junto do `$ref`, e o `$defs` do schema referenciado tem o description do componente.
- **SPEC-010-18** — O `enum` e as restrições de parâmetro ou campo declarado por `allOf` aparecem no `show`, no `--help` do comando gerado e no `component:schemas`, com só os valores que todas as partes aceitam (issue #6).

## Fora de escopo

Schema da resposta por operação; Markdown no description; restrições
aninhadas de objetos e listas na ajuda; irmãos de `$ref` além do description
no MCP (restrições ao lado de um `$ref` seguem valendo na validação, mas não
vão ao schema da tool).

## Questões em aberto

Nenhuma. As decisões 1, 7 e 12 respondem aos pontos em aberto da issue
(formato e limite do texto, resposta, composição) e foram tomadas pelo
implementador, pelo caminho mais simples; dependem da aprovação do Ian.

## Notas de estado

Todos os critérios têm teste automatizado: `internal/spec/describe_test.go`
(01, 02, 18) e `cmd/schemas_test.go` (03 a 18), com a fixture
`testdata/schemas31.yaml`. A saída real foi conferida à mão com o binário
contra duas specs 3.1 grandes (com `allOf`, `oneOf`, discriminator,
`$defs`, schemas booleanos e recursão) e contra a fixture Swagger 2.0.
Não exercitado: `make e2e` (Mealie e Gitea). Conhecido e fora desta fatia:
schema booleano `false` vira `{}` (aceita tudo) no schema da tool MCP,
embora a validação o recuse; e o tipo de um `oneOf` de escalares aparece
repetido no `--help` (`string|string`), como antes.
