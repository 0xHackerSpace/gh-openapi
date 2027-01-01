---
spec: SPEC-025
criado_em: 2026-12-31
atualizado_em: 2026-12-31
---

# Tarefas — SPEC-025

Passos executáveis derivados do `plan.md`, em ordem de execução. Cada
tarefa é pequena o bastante para ser concluída e verificada isoladamente.
Todas dependem da aprovação do plano pelo Ian.

## Convenções

- `[ ]` pendente · `[x]` concluída · `[~]` em andamento · `[!]` bloqueada
- Toda tarefa referencia o(s) critério(s) que ajuda a satisfazer
- Tarefa bloqueada declara o que a desbloqueia
- Testes em arquivos novos `allofsenha_test.go`; `constsenha_test.go`,
  `testdata/` e os testes da SPEC-017 não mudam
- Fixtures em YAML inline, gravado em `t.TempDir()`; na 3.1, `creds` com
  `encoding` `style: form` e `explode: true`; as fixtures 3.1 de 03 e de
  11 a 14 com `$ref` a componente no corpo e sem `const` nem outra palavra
  de guarda, para cair no validador legado (plano, decisão 4)
- Testes de `cmd` com `isolate(t)` (`GH_CONFIG_DIR` temporário), o
  `keyring.MockInit` de `cmd/cmd_test.go` e destino `httptest`; nada de
  docker, Mealie ou e2e
- Sentinela próprio, conferido no JSON inteiro de `tools/list` e no texto de
  cada resultado, também por pedaço

## Tarefas

- [x] **T01** — Caracterização, **antes** de mudar código, em
  `internal/mcpserver/allofsenha_test.go` e `cmd/allofsenha_test.go`:
  schema da tool de 04 (`Creds` com e sem `password`) e de 10, gravado como
  esperado; comando gerado e `call` das operações de 01 a 14 (válido
  enviado, inválido recusado, `--dry-run` com `***`). Premissas, rodadas na
  `main` e registradas na issue (saída, sem a senha): o sentinela aparece no
  `tools/list` de 01 e 05; aparece no resultado da tool em 03 (3.1, valor
  fora do `enum`) e em 11/12 (3.0 e 3.1 legado), com o motivo citando o
  `enum`. Se alguma não se confirmar, parar e voltar à sessão principal ·
  _(SPEC-025-04, SPEC-025-10, SPEC-025-16)_
  Resultado: confirmadas, menos 12 com ramos `anyOf` do corpo (o validador
  não cita o `enum`; teste vira guarda). Decisão do Ian pendente; ver Notas
  de estado da spec.
- [x] **T02** — `internal/spec/form.go`: `allOfProps`; `FormSecretProps`
  por ela (decisão 6: `required` de qualquer ramo); `valueWalk` com `props`,
  `collect` descendo `AllOf`, `requires` com (d) algum ramo `allOf` exige.
  Testes em `internal/spec/allofsenha_test.go`: `$ref` com `const` e com
  `enum` todo/parcial (3.1), `allOf` à mão (3.0 e 3.1), `anyOf` com `null`
  sobre `allOf`, `allOf` sobre `oneOf` com um e dois ramos, caixa
  (`PASSWORD`, `client_secret`, `Client_Secret`) em `const`, `enum`,
  `example`, `examples`, `default`, propriedade `format: password` com outro
  nome declarada em ramo irmão, `password` só em `{$ref: Creds}` e
  `{$ref: Creds, required: [password]}`, ciclo, campo não explodido;
  sem `allOf`, saída igual à de hoje · _(SPEC-025-01, SPEC-025-02,
  SPEC-025-03, SPEC-025-05, SPEC-025-06, SPEC-025-07, SPEC-025-08,
  SPEC-025-09, SPEC-025-10)_
- [x] **T03** — `internal/mcpserver/schema.go`, `dropPropsIn`: ramos
  `AllOf` com `branches`; limpeza de `Required` fora do guarda de
  `Properties`. Testes de `tools/list` em
  `internal/mcpserver/allofsenha_test.go`, obrigatório e opcional: sem
  sentinela (01 a 08), chave fora dos itens e os outros iguais (03), ramo
  objeto sem a chave (06), chave em qualquer caixa fora (08), sem
  `password` no schema de `creds` nem em `$defs` (09); 04 e 10 iguais à
  caracterização de T01 · _(SPEC-025-01, SPEC-025-02, SPEC-025-03,
  SPEC-025-04, SPEC-025-05, SPEC-025-06, SPEC-025-07, SPEC-025-08,
  SPEC-025-09, SPEC-025-10)_
- [x] **T04** — "Tratado como senha" pela tool (sem código novo esperado em
  `server.go`/`catalog.go`; se faltar, parar e voltar à sessão principal):
  obrigatório, descrição "only runs on the CLI" com `gh openapi <api> <op>`
  e toda chamada recusada com zero requisições; opcional, `creds` fora do
  schema, sem `creds` envia o corpo de antes, com `{"user":"u"}`, `{}`,
  `null` e a senha recusado com zero requisições. Casos que não são senha
  (03, 06, 07 com um ramo): `creds` na tool, sem "only runs on the CLI", e
  chamada com `creds` fora do `enum` ou que não bate (03 no validador
  legado): resultado sem o sentinela.
  Descrição de 09 com `creds/password` e "only the CLI sends it"; 09 com
  `password` obrigatória (em `Creds` e pela decisão 6) e `creds`
  obrigatório: só CLI · _(SPEC-025-01, SPEC-025-02, SPEC-025-03,
  SPEC-025-05, SPEC-025-06, SPEC-025-07, SPEC-025-09)_
- [x] **T05** — `internal/invoke/form.go`: `declarations(s, name)` (topo,
  `allOf`, `anyOf`, `oneOf`, com `seen`; `property` não muda); sob
  `NoSecrets`, `Values` de toda declaração vão a `addSchemaSecret`;
  `cliOnly` só pela primeira. Testes em `internal/invoke/allofsenha_test.go`
  e pela tool: 3.0 e 3.1 legado (decisão 4), corpo `type: object` com dois
  ramos `allOf`, topo mais ramo, ramos `anyOf` e `oneOf`; `creds` igual a um
  item de cada `enum`, fora dos dois, `{}`, `null`: nenhum resultado com o
  sentinela; `tools/list` sem o sentinela e `creds` do topo na tool; primeira
  declaração num ramo do corpo exigindo a senha: recusa "only goes through
  the CLI" de hoje (decisão 5); senha só em `example`/`default` de ramo:
  motivo de outro campo mantido; sem `NoSecrets`, caminho da CLI igual ·
  _(SPEC-025-03, SPEC-025-11, SPEC-025-12, SPEC-025-13, SPEC-025-14)_
- [x] **T06** — Varredura pela tool, em `internal/mcpserver/allofsenha_test.go`:
  toda operação de 01 a 14, com sem `creds`, `creds` sem senha, com outra
  senha e com a do schema: nenhum resultado com o sentinela; toda recusa com
  zero requisições no `httptest` · _(SPEC-025-15)_
- [x] **T07** — CLI em `cmd/allofsenha_test.go`: comando gerado e `call`
  nas operações de 01 a 14: `creds` que satisfaz enviado (corpo no
  `httptest`), que não satisfaz recusado com zero requisições, `--dry-run` e
  erro com `***` e sem a senha informada; resultado igual à caracterização
  de T01 · _(SPEC-025-16)_
- [x] **T08** — Guias `servidor-mcp` e `limitacoes` (`.md` e `.pt-BR.md`),
  conforme "Docs e guias" do plano: item "Form body" com o `allOf`; tirar
  "ramo `allOf`" da lista do que segue visível · _(SPEC-025-01,
  SPEC-025-09, SPEC-025-11)_
- [x] **T09** — Emendas no formato `_Emenda (issue #123, 2026-12-31): ...
  (Autorizado pelo Ian em 2026-12-31, issue #123.)_`: SPEC-017-47 e 48
  (depois da emenda da issue #118), SPEC-017 Notas de estado (item do
  `allOf` do campo), SPEC-022 "Fora de escopo" (três itens e o `allOf` da
  lista de `$ref`), conforme "Emendas" do plano. SPEC-025: `status`,
  `verificacao`, `implementado_por`, Notas de estado; linha do índice de
  `docs/specs/README.md` ao status real · _(SPEC-025-01, SPEC-025-02,
  SPEC-025-05, SPEC-025-07, SPEC-025-09, SPEC-025-11, SPEC-025-13)_
- [x] **T10** — `make vet test build` sem relaxar testes (os da SPEC-017 e
  da SPEC-022 sem mudança); `go test -race ./internal/mcpserver`;
  `git diff main -- go.mod go.sum` vazio · _(SPEC-025-17)_

- [x] **T11** — Retrabalho 1 do PR #128: propriedade de senha de qualquer
  ramo e declaração do campo reconhecida no `const`/`enum`
  (`secretProps`, `FormDeclarations`); OU entre declarações em
  `FormSecretProps` e no `invoke`; ramo `anyOf`/`oneOf` que exige a senha
  sai inteiro em `dropPropsIn` (nenhum: `[{not: {}}]`); testes que falham
  na base; nits de `plan.md`, `spec.md` e `limitacoes.pt-BR.md`; guia
  `servidor-mcp` (`.md` e `.pt-BR.md`) · _(SPEC-025-01, SPEC-025-09,
  SPEC-025-11, SPEC-025-15)_
- [x] **T12** — Retrabalho 2 do PR #128: em `secretProps`, nome que todo
  ramo `anyOf`/`oneOf` exige (fora o `null`) conta como exigido
  (decisão 10); testes que falham na base (`TestFormSecretPropsTodosRamos`,
  `TestAllofSenhaTodosRamosExigem`) e o caso "só alguns ramos" com `creds`
  obrigatório; motivo conferido em `TestAllofSenhaPinOutraDeclaracao`;
  comentário de `FormSecretProps`; guia `servidor-mcp` (`.md` e
  `.pt-BR.md`) · _(SPEC-025-09, SPEC-025-15)_
- [x] **T13** — Decisões 7 a 10 do Ian (2027-01-01) na spec; "Fora de
  escopo" com `dependentRequired`/`dependentSchemas`; `spec.md` (CLI,
  Compatibilidade, Notas de estado) e `plan.md` pelo implementado;
  emendas na SPEC-017-47, SPEC-017-48 e SPEC-022 · _(SPEC-025-17)_

## Verificação final

Executada após a última tarefa, antes de declarar a spec implementada:

- [x] Todo critério de aceitação da spec foi exercitado
- [x] `status` e `verificacao` da spec atualizados para o valor real
- [x] `implementado_por` lista os arquivos que de fato a realizam
- [x] Seção "Notas de estado" da spec preenchida com o que foi e o que
      não foi exercitado (incluindo o `-race` de `mcpserver`, só local, e as
      premissas de T01)
- [x] Índice de `docs/specs/README.md` atualizado
