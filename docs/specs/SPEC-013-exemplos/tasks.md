---
spec: SPEC-013
criado_em: 2026-12-29
atualizado_em: 2026-12-29
---

# Tarefas — SPEC-013

## Convenções

- `[ ]` pendente · `[x]` concluída · `[~]` em andamento · `[!]` bloqueada
- Toda tarefa referencia o(s) critério(s) que ajuda a satisfazer
- Cada tarefa de código entra com os testes dela e `make vet test build` verde

## Tarefas

- [x] **T01** — Antes de mexer no código, guardar fora do repositório a saída
      do `show` e da lista de tools das fixtures sem exemplo, para comparar no
      fim · _(SPEC-013-26)_
- [x] **T02** — Fixtures `testdata/exemplos.yaml` (3.1), `exemplos-30.yaml` e
      `exemplos-swagger2.yaml`, com os casos dos testes abaixo ·
      _(SPEC-013-01, 05, 06, 07)_
- [x] **T03** — `internal/spec/examples.go`: `SchemaValues`, `SiblingExamples`,
      `SchemaExamples`, `ParamExamples`, `MediaExamples`, `ExampleJSON`, tetos
      e `Escape` (tirado de `mcpserver.invisible`, que passa a usá-lo) ·
      _(SPEC-013-01, 02, 03, 04, 05, 07, 08, 22)_
      Testes: cada nível; `example` com `examples`; `content`; `false`, `0`,
      `""`; sem exemplo; ordem estável; valor que não vira JSON; `&<>` sem
      escape; data e inteiro grande em YAML.
- [x] **T04** — `cmd/show.go`: linhas de parâmetro, media type e campo, tetos,
      corte, externos, escapes e header de credencial ·
      _(SPEC-013-09, 10, 11, 16, 18, 19, 22, 23, 25)_
      Testes (`cmd/examples_test.go`): formato e recuo; 5 exemplos; 2.000 e
      2.001 runas; URL com usuário, senha, query e fragmento; 4 externos;
      bidi, largura zero, tag e DEL; credencial com spec registrada e por
      arquivo; corpo com campo de arquivo mostra o exemplo do corpo; Swagger
      2.0 com exemplo de campo e de definição.
- [x] **T05** — `internal/mcpserver/schema.go`: `examples` em `converter.value`
      (e no `anyOf` do `orNull`) e em `converter.siblings`
      · _(SPEC-013-04, 05, 06, 14, 15, 18, 20)_
      Testes: percorrer os schemas das tools sem achar `example`, nome,
      `summary` nem `description`; `$defs`; `$ref` com irmão sobre componente
      com `example` e com `examples`; 1 grande e 4 pequenos; Swagger 2.0.
- [x] **T06** — `catalog.Param.Spec` e `buildInput`: exemplos do parâmetro (com
      `content`) e do media type na propriedade, sem exemplo de corpo inteiro
      quando há campo de arquivo · _(SPEC-013-01, 02, 03, 13, 16, 25)_
      Testes: substituição sobre schema inline e sobre `$ref`; `content`;
      multipart com arquivo e campo de texto; corpo-arquivo; tool sem a
      credencial.
- [x] **T07** — `invisible` em dois passos (schema sem exemplos e completo) ·
      _(SPEC-013-24)_
      Testes: exemplo invisível aparece escapado depois dos textos antigos; com
      20 textos antigos, o exemplo só conta como não mostrado; o schema segue
      exato; chamada com o valor exato passa.
- [x] **T08** — Testes do que não muda, já com os exemplos no `show` e nas
      tools: `--help` e `component:schemas` sem exemplo; mesma spec com e sem
      exemplos dá a mesma requisição e a mesma recusa, por comando e por tool ·
      _(SPEC-013-12, 17)_
- [x] **T09** — Teste de `externalValue`: servidor `httptest` com contador e
      arquivo sentinela; registrar, `show` e servidor MCP sem requisição nem
      leitura · _(SPEC-013-21)_
- [x] **T10** — Comparar a saída com a de T01 e rodar `make vet test build` ·
      _(SPEC-013-26)_
- [x] **T11** — Docs: `docs/referencia`, `comandos-gerados` e `servidor-mcp`
      (en e pt-BR) · _(SPEC-013-09, 13, 18, 20, 22)_

## Verificação final

- [x] Todo critério de aceitação da spec foi exercitado
- [x] `status` e `verificacao` da spec atualizados para o valor real
- [x] `implementado_por` lista os arquivos que de fato a realizam
- [x] Seção "Notas de estado" da spec preenchida com o que foi e o que não foi
      exercitado
- [x] Índice de `docs/specs/README.md` atualizado (a SPEC-013 ainda não está
      nele)
