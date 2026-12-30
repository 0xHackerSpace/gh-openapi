---
spec: SPEC-014
criado_em: 2026-12-29
atualizado_em: 2026-12-30
---

# Tarefas — SPEC-014

## Convenções

- `[ ]` pendente · `[x]` concluída · `[~]` em andamento · `[!]` bloqueada
- Toda tarefa referencia o(s) critério(s) que ajuda a satisfazer
- Cada tarefa de código entra com os testes dela e `make vet test build` verde

## Tarefas

- [x] **T01** — Antes de mexer no código, guardar fora do repositório a saída,
      com fixtures sem `deprecated` de operação ou parâmetro e sem
      `externalDocs`, de `list`, `show`, ajuda de comando, listagem de
      comandos, `component:schemas` e lista de tools, para comparar em T11 ·
      _(SPEC-014-25)_
- [x] **T02** — Fixtures `testdata/deprecated.yaml` (3.1) e
      `testdata/deprecated-swagger2.yaml`: operação deprecated (GET paginável e
      DELETE), com e sem resumo, mais uma igual sem a marca; parâmetro
      deprecated (com flag, sem flag, de credencial, cookie, com `content`,
      marca também no schema); `externalDocs` na raiz, em tags, operação e
      schema (no 2.0, sem `deprecated` de parâmetro) ·
      _(SPEC-014-07, SPEC-014-17, SPEC-014-26)_
- [x] **T03** — `internal/spec/docs.go`: `DocLink` · _(SPEC-014-16,
      SPEC-014-20, SPEC-014-21, SPEC-014-22, SPEC-014-23)_
      Testes (`docs_test.go`, tabela): `nil`; com e sem descrição; só a
      primeira linha; ESC, quebra de linha, bidi e largura zero na descrição e
      na URL; usuário e senha (senha sentinela, sem `xxxxx`); `@` na query
      preservado; URL longa com query e fragmento; relativa, `ftp:`, `mailto:`,
      sem host, `%zz`, com espaço, vazia.
- [x] **T04** — `spec.Warnings` corta a URL depois de `url is incorrect` ·
      _(SPEC-014-22)_
      Testes (`cmd/externaldocs_test.go`): `api add` e `api refresh` com URL
      inválida com senha em `externalDocs` da raiz, de tag, de operação e de
      schema: senha ausente da saída e do erro, aviso ainda presente.
- [x] **T05** — Aviso em `invoke.Prepare`, depois do `validate` ·
      _(SPEC-014-11, SPEC-014-12, SPEC-014-13, SPEC-014-14, SPEC-014-15)_
      Testes (`internal/invoke/deprecated_test.go`): aviso presente em
      `Warnings(req)`; ausente sem a marca; ausente em
      `ValidationError.Warnings`. (`cmd/deprecated_test.go`): comando gerado e
      `call`, enviado e `--dry-run`; DELETE com terminal simulado, aviso antes
      da pergunta; stdout e erro iguais aos da operação sem a marca (200 e
      404); `--paginate` com 3 páginas, um aviso; valor inválido sem aviso.
- [x] **T06** — `cmd`: `summary` em `list` e `groupHelp`; linha em `show()` e
      `commandHelp`; marca em `Subcommands:`; marcas variádicas em `describe` ·
      _(SPEC-014-01, SPEC-014-02, SPEC-014-03, SPEC-014-04, SPEC-014-05,
      SPEC-014-06, SPEC-014-07, SPEC-014-10)_
      Testes (`cmd/deprecated_test.go`): `list` com e sem resumo e mesmas
      colunas; `--filter deprecated` e `--tag`; `show` por nome, arquivo e URL,
      linha antes da descrição; ajuda por nome gerado e por apelido; listagem
      da API, do recurso e `Subcommands:`; cada tipo de parâmetro, marca uma
      vez; mesmos nomes, flags e `--dry-run` que sem a marca.
- [x] **T07** — `show` (bloco `External docs:`) e `showSchema` ·
      _(SPEC-014-16, SPEC-014-17, SPEC-014-18, SPEC-014-19)_
      Testes (`cmd/externaldocs_test.go`): operação, duas tags com link e uma
      sem, tag repetida, item `null` em `tags`, raiz; `component:schemas NOME`;
      nada quando ausente ou omitido, comando sem erro.
- [x] **T08** — `internal/mcpserver`: `Deprecated` em `description` e
      `deprecated: true` em `build` · _(SPEC-014-08, SPEC-014-09, SPEC-014-10,
      SPEC-014-15)_
      Testes (`deprecated_test.go`): posição na descrição; propriedade inline,
      `$ref` e `content`; nome e anotações iguais aos da operação sem a marca;
      aviso em duas chamadas seguidas, paginada, 404 (erro pelo status, não
      pelo aviso), corpo acima do teto; 200 sem `IsError`; valor inválido sem
      aviso.
- [x] **T09** — Aplicar as emendas nas specs, com o texto abaixo, cada uma
      depois das emendas que o item já tiver · _(SPEC-014-04, SPEC-014-05,
      SPEC-014-06, SPEC-014-08, SPEC-014-09, SPEC-014-15, SPEC-014-19)_

      Formato de cada uma: `_Emenda (issue #88, 2026-12-29): <texto>
      (Autorizado pelo Ian em 2026-12-29, issue #88.)_`

      | Onde | Texto |
      |---|---|
      | SPEC-002-03 | a ajuda do comando e a listagem do recurso mostram a marca de deprecated (SPEC-014-04, 05). |
      | SPEC-004-11 | a descrição da tool de operação deprecated traz `Deprecated` depois de `METHOD /path` (SPEC-014-08). |
      | SPEC-004-12 | o schema de entrada declara `deprecated` do parâmetro (SPEC-014-09). |
      | SPEC-004-19 | além de status e corpo, o resultado pode trazer o aviso de operação deprecated (SPEC-014-15). |
      | SPEC-010, decisão 3 | a linha do parâmetro inclui o `deprecated` do parâmetro, uma vez só (SPEC-014-06, 07). |
      | SPEC-010-03 | a linha inclui o `deprecated` do parâmetro, não só o do schema (SPEC-014-06). |
      | SPEC-010-06 | a linha inclui o `deprecated` do parâmetro, não só o do schema (SPEC-014-06). |
      | SPEC-010, decisão 6 | o detalhe do schema mostra o `externalDocs` dele (SPEC-014-19). |
      | SPEC-010-09 | o detalhe mostra também o `externalDocs` do schema (SPEC-014-19). |

      SPEC-007: nenhuma emenda.
- [x] **T10** — Testes transversais: servidor `httptest` com contador como
      destino de todo `externalDocs` (`api add`, `list`, `show`,
      `component:schemas`, ajuda e servidor MCP, zero requisições); fixture 2.0
      por arquivo, URL e nome registrado, repetindo os casos de T05 a T08 e o
      de T04 (`api add` com URL inválida com senha) ·
      _(SPEC-014-22, SPEC-014-24, SPEC-014-26)_
- [x] **T11** — Comparar com as saídas de T01 e rodar `make vet test build` ·
      _(SPEC-014-25)_
- [x] **T12** — Docs: `docs/referencia`, `comandos-gerados`, `servidor-mcp` e
      `schemas` (en e pt-BR) · _(SPEC-014-01, SPEC-014-11, SPEC-014-15,
      SPEC-014-16, SPEC-014-19)_

## Verificação final

Executada após a última tarefa, antes de declarar a spec implementada:

- [x] Todo critério de aceitação da spec foi exercitado
- [x] `status` e `verificacao` da spec atualizados para o valor real
- [x] `implementado_por` lista os arquivos que de fato a realizam
- [x] Seção "Notas de estado" da spec preenchida com o que foi e o que
      não foi exercitado
- [x] Índice de `docs/specs/README.md` atualizado (a SPEC-014 ainda não está
      nele)
