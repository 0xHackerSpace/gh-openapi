---
spec: SPEC-015
criado_em: 2026-12-29
atualizado_em: 2026-12-30
---

# Tarefas — SPEC-015

Passos executáveis derivados do `plan.md`, em ordem de execução. Cada
tarefa é pequena o bastante para ser concluída e verificada isoladamente.
Os testes de cada tarefa rodam nas três versões dos fixtures: 3.0, 3.1 que
cai no validador embutido e 3.1 com `const` (2020-12).

## Convenções

- `[ ]` pendente · `[x]` concluída · `[~]` em andamento · `[!]` bloqueada
- Toda tarefa referencia o(s) critério(s) que ajuda a satisfazer
- Tarefa bloqueada declara o que a desbloqueia

## Tarefas

- [x] **T01** — **Caracterização, antes de mudar código.** Criar os fixtures
  `testdata/discriminator-30.yaml`, `discriminator-31.yaml` e
  `discriminator-31-2020.yaml` (conteúdo no `plan.md`, "Artefatos";
  o `pattern` fora do RE2 foi para `Gecko`, ver "Desvios" no plano).
  Escrever em `internal/invoke/discriminator_test.go` testes que fixam o
  comportamento atual:
  - a tabela aceita/recusa de cada corpo em cada versão, inclusive um corpo
    aceito em que o discriminador indica variante inválida (2020-12);
  - o texto de `ValidationError.Error()` e os avisos para união sem
    `discriminator`, base de herança por `allOf`, valor não objeto (`null`,
    número, lista) e cada defeito;
  - no `mcpserver`, o schema de entrada da tool dessas operações.

  Registrar nas Notas de estado o que a execução mostrou sobre
  `SchemaError.Schema`, `SchemaField` e `JSONPointer` na união (3.0 `oneOf`,
  3.0 `anyOf`, 3.1 embutido, 2020-12), e se o registro aceita `mapping` com
  destino inexistente. Se não aceitar, esse caso sai das tarefas de execução
  e vai para as Notas.
  · _(SPEC-015-05, SPEC-015-08, SPEC-015-17, SPEC-015-21, SPEC-015-22,
  SPEC-015-23)_
- [x] **T02** — `internal/spec/discriminator.go`: `Discriminated`, `Union`,
  `Values` e `Quote`, com testes de unidade em 3.0 e 3.1:
  - `mapping` com destino `$ref` e com nome;
  - sem `mapping` e com `mapping` parcial;
  - nome de componente que é chave de outro destino;
  - variante só `null` fora dos valores;
  - cada defeito e o motivo dele: destino fora das variantes, destino
    inexistente, variante inline, `propertyName` vazio;
  - `nil` sem `discriminator` e sem `oneOf`/`anyOf`;
  - valores ordenados e sem repetição;
  - chave com U+200B e U+202E escapada.

  · _(SPEC-015-01, SPEC-015-02, SPEC-015-03, SPEC-015-04, SPEC-015-12,
  SPEC-015-17, SPEC-015-22, SPEC-015-23)_
- [x] **T03** — Aviso: extrair `walkSchemas` de `patternWarnings` sem mudar
  o percurso dele, e criar `discriminatorWarnings`. Ele percorre as posições
  em escopo, conforme a decisão do Ian sobre o item 2 do plano. Chamar em
  `Prepare` com o schema do corpo JSON quando `up == nil`. Testes:
  - aviso em `Warnings(req)` de chamada aceita e em `ve.Warnings` de chamada
    recusada, sem repetição, em toda chamada (duas seguidas);
  - nenhum aviso para a base de herança, para a união válida e para o
    multipart;
  - os avisos de `pattern` continuam iguais aos da T01.

  · _(SPEC-015-17, SPEC-015-23)_
- [x] **T04** — Erro: `schemaProblems(err, ex)` (todas as chamadas atuais
  passam `nil`), o `explainer`, o mapa de sítios e o segundo passo em
  `validate`. A decisão continua com `problems(err, nil)`, e uma lista
  reescrita vazia volta para `keep`. Testes em tabela, nas três versões:
  - união na raiz, numa propriedade, em `pets[1]`, numa parte de `allOf`
    (com a outra parte também falhando) e em `Dog.toy`;
  - variante inválida: `Name` com caminho completo, sufixo com valor e
    `Dog`, sem campos só de `Cat`, sem a frase genérica;
  - `oneOf` e `anyOf` com a mesma lista;
  - propriedade ausente, não string e não reconhecida, com os valores
    ordenados;
  - nome implícito com `mapping` parcial (3.0: motivo antigo + variante);
  - `oneOf` que casa duas variantes (2020-12);
  - `Lizard` sem o campo `readOnly` obrigatório (não aparece) e com
    `pattern` não RE2 (não recusa);
  - os casos da T01 seguem com o mesmo resultado e o mesmo texto: aceita e
    recusa, valor não objeto, defeituosa, sem `discriminator`, base.

  · _(SPEC-015-01, SPEC-015-02, SPEC-015-03, SPEC-015-04, SPEC-015-05,
  SPEC-015-06, SPEC-015-07, SPEC-015-08, SPEC-015-09, SPEC-015-10,
  SPEC-015-11, SPEC-015-12, SPEC-015-13, SPEC-015-14, SPEC-015-15,
  SPEC-015-16, SPEC-015-17, SPEC-015-22)_
- [x] **T05** — Interfaces: `cmd/discriminator_test.go` (comando gerado,
  `call` e `--dry-run`, com 3.0 e 3.1) e o resultado de erro da tool em
  `internal/mcpserver/discriminator_test.go`. Conferir três coisas:
  - as linhas de problema são as mesmas nas três formas da CLI e na tool;
  - o aviso de discriminador defeituoso sai no stderr e no resultado da
    tool;
  - nada é enviado (servidor `httptest` com contador zerado).

  · _(SPEC-015-17, SPEC-015-18)_
- [x] **T06** — Descrição da tool: nota em `converter.value`, conforme a
  decisão do Ian sobre os itens 1 e 3 do plano. Testes em 3.0 e 3.1:
  - união na raiz do `body`, numa propriedade e em `$defs`, com a descrição
    da spec antes da nota;
  - todos os valores e variantes, em ordem;
  - chave com U+200B escapada, e a nota de `invisible` igual à da T01;
  - o schema sem as chaves `description` é igual ao da T01;
  - sem nota para união sem `discriminator`, base de herança e união
    defeituosa;
  - `$ref` com irmão na 3.1 não repete a nota ao lado do `$ref`.

  · _(SPEC-015-12, SPEC-015-19, SPEC-015-20, SPEC-015-21, SPEC-015-22,
  SPEC-015-23)_
- [x] **T07** — Docs: `docs/comandos-gerados.md` e `docs/servidor-mcp.md`,
  com os pares `.pt-BR.md`. Cobrir o erro com a variante indicada ou com os
  valores reconhecidos, o aviso de discriminador ignorado, a nota na
  descrição da tool e o limite (o discriminador não muda o que é aceito).
  · _(SPEC-015-09, SPEC-015-10, SPEC-015-17, SPEC-015-19)_
- [x] **T08** — Emendas nas specs emendadas, no formato
  `_Emenda (issue #99, 2026-12-29): <texto>. (Autorizado pelo Ian em
  2026-12-29, issue #99.)_`, logo abaixo de cada critério:
  - `SPEC-002-comandos-gerados/spec.md`, em **SPEC-002-29**: "em união
    discriminada do corpo JSON, o erro aponta a variante indicada pelo valor
    da propriedade, ou lista os valores reconhecidos (SPEC-015); vale também
    para `call` (SPEC-002-48)". Na lista "Limites conhecidos" das Notas de
    estado, no item "Mensagens de validação vêm da `kin-openapi`", uma
    emenda com a exceção: em união discriminada, a variante e os valores
    reconhecidos vêm da extensão, e as regras de cada campo seguem vindo da
    biblioteca.
  - `SPEC-004-servidor-mcp/spec.md`, em **SPEC-004-12** e **SPEC-004-13**:
    "a descrição de cada união discriminada no schema de entrada informa a
    propriedade discriminadora e a variante que cada valor reconhecido
    indica, sem restringir o schema (SPEC-015-19 a 21)".
  - Em **SPEC-004-18**: "o erro de união discriminada nomeia a variante
    indicada e os campos dela que falharam, ou a propriedade e os valores
    reconhecidos (SPEC-015-09 a 11)".

  · _(SPEC-015-09, SPEC-015-10, SPEC-015-11, SPEC-015-18, SPEC-015-19)_
- [x] **T09** — `make vet test build`. Atualizar `status`, `verificacao` e
  `implementado_por` da spec. Nas Notas de estado, registrar o que foi e o
  que não foi exercitado (Mealie e NetBox sem união discriminada medida;
  `mapping` para arquivo externo). Atualizar o índice de
  `docs/specs/README.md`.
  · _(SPEC-015-01 a SPEC-015-23: verificação final)_

## Verificação final

Executada após a última tarefa, antes de declarar a spec implementada:

- [x] Todo critério de aceitação da spec foi exercitado
- [x] `status` e `verificacao` da spec atualizados para o valor real
- [x] `implementado_por` lista os arquivos que de fato a realizam
- [x] Seção "Notas de estado" da spec preenchida com o que foi e o que
      não foi exercitado
- [x] Índice de `docs/specs/README.md` atualizado
