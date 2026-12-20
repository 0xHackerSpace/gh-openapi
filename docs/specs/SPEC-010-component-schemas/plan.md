---
spec: SPEC-010
criado_em: 2026-12-20
atualizado_em: 2026-12-20
---

# Plano — SPEC-010

## Abordagem

Um formatador só, em `internal/spec/describe.go`: `Summary` (primeira linha,
corte por runas) e `Constraints` (restrições curtas). O `describe` de
`cmd/generated.go` passa a receber o schema e monta a linha da decisão 3; o
`--help`, o `show` e o `component:schemas` usam ele (o último por
`describeAs`, com o nome do schema referenciado no lugar do tipo).

O `readOnly` sai das flags em `catalog.fields`, como um motivo de `NoFlag`; o
campo fica em `Entry.Fields`, porque o MCP multipart, o `genLabel` e o
`freeFlag` percorrem essa lista.

`cmd/schemas.go` tem o comando novo e os auxiliares: `objectFields` (campos
com `allOf` mesclado, usado também pelo `show`), `typeLabel`/`refNames`
(composição legível) e `usedBy`/`refers` (percorre parâmetros, corpo e
respostas de cada operação comparando o `$ref`, com conjunto de visitados
para ciclos).

No MCP, o `converter` recebe `components.schemas` da spec: o `$defs` sai do
componente e o description de quem usa vai junto do `$ref` quando difere.

## Artefatos

| Arquivo | Ação | Papel |
|---|---|---|
| `internal/spec/describe.go` | criar | `Summary`, `Constraints` |
| `internal/catalog/catalog.go` | alterar | `readOnly` sem flag |
| `cmd/generated.go` | alterar | `describe`/`describeAs` com restrições e resumo |
| `cmd/show.go` | alterar | parâmetros e campos com a linha da decisão 3 |
| `cmd/schemas.go` | criar | comando `component:schemas` |
| `cmd/cmd.go` | alterar | despacho e ajuda geral |
| `internal/registry/registry.go` | alterar | nome reservado |
| `internal/mcpserver/schema.go`, `server.go` | alterar | description ao lado do `$ref`; `$defs` do componente |
| `testdata/schemas31.yaml` | criar | fixture |
| `internal/spec/describe_test.go`, `cmd/schemas_test.go` | criar | testes |
| `cmd/generated_test.go` | alterar | linha de `perPage` com `minimum 1` |

## Cobertura dos critérios

| Critério | Como é satisfeito | Como é verificado |
|---|---|---|
| 01 | `spec.Summary` | `TestSummary` |
| 02 | `spec.Constraints` | `TestConstraints` |
| 03, 04 | `describe` no `commandHelp` | `TestAjudaComRestricoes`, `TestGeradoAjuda` |
| 05 | `NoFlag` read-only em `catalog.fields` | `TestAjudaComRestricoes` |
| 06, 07 | `describe` e `objectFields` no `show` | `TestAjudaComRestricoes` |
| 08 | listagem em `componentSchemas` | `TestComponentSchemasLista` |
| 09 a 13 | `showSchema`, `objectFields`, `refNames`, `usedBy` | `TestComponentSchemasDetalhe` |
| 14 a 16 | erros, `--help`, `Run`, `ValidNewName` | `TestComponentSchemasErrosEAjuda` |
| 17 | `converter.comps` | `TestMCPDescriptionAoLadoDoRef` |

## Conformidade com o briefing

Sem dependência nova; `go.mod` e `go.sum` não mudam.

## Alternativas descartadas

- Tirar o campo `readOnly` de `Entry.Fields`: mudaria o schema MCP do multipart.
- Achar o alvo de um `$ref` pelo ponteiro: na 3.1 o `$ref` com irmãos é cópia.
- Ajuda em duas linhas por flag: quebra o `grep` e os testes existentes.

## Riscos

- Help mais longo em APIs com muitas restrições (o corte de 80 caracteres
  vale só para o description).
- `usedBy` percorre todos os schemas de todas as operações a cada consulta;
  barato para specs do tamanho do Mealie e do NetBox, não medido além disso.
