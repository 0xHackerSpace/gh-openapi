---
spec: SPEC-022
criado_em: 2026-12-30
atualizado_em: 2026-12-31
---

# Tarefas — SPEC-022

Passos executáveis derivados do `plan.md`, em ordem de execução. Cada
tarefa é pequena o bastante para ser concluída e verificada isoladamente.

## Convenções

- `[ ]` pendente · `[x]` concluída · `[~]` em andamento · `[!]` bloqueada
- Toda tarefa referencia o(s) critério(s) que ajuda a satisfazer
- Tarefa bloqueada declara o que a desbloqueia
- Fixtures em YAML 3.1 inline, gravado em `t.TempDir()`; `testdata/form-31.yaml`
  e os testes da SPEC-017 não mudam
- Testes de `cmd` com `isolate(t)` (GH_CONFIG_DIR temporário), o
  `keyring.MockInit` de `cmd/cmd_test.go` e destino `httptest`; nada de
  docker, Mealie ou e2e
- Sentinela próprio, conferido no JSON inteiro de `tools/list` e no texto de
  cada resultado

## Tarefas

- [x] **T01** — Caracterização, **antes** de mudar código: schema da tool
  com `const` sem chave de senha (com e sem propriedade de senha declarada,
  inline e por `$ref`) e de campo não explodido (3.1 sem `encoding`) com a
  senha no `const`; comando gerado e `call` com `creds` igual e diferente do
  `const`, `--dry-run` mascarado. Em `internal/mcpserver/constsenha_test.go`
  e `cmd/constsenha_test.go`. Se `creds` diferente do `const` não for
  recusado na `main`, parar e voltar à sessão principal (risco "CLI de hoje"
  do plano). Desbloqueia: aprovação do plano ·
  _(SPEC-022-05, SPEC-022-09)_
- [x] **T02** — `spec.ValueSecrets` e `spec.FormValueSecrets` em
  `internal/spec/form.go`. Testes em `internal/spec/constsenha_test.go` (novo):
  `const`, `enum` todo e parcial, `oneOf`/`anyOf` com os dois ramos e com um,
  ramo `null`, caixa (`Password`, `PASSWORD`, `Client_Secret`), chave de
  propriedade `format: password` com outro nome, só `additionalProperties`,
  ciclo, campo não explodido · _(SPEC-022-02, SPEC-022-04, SPEC-022-12,
  SPEC-022-13, SPEC-022-14, SPEC-022-15)_
- [x] **T03** — `Field.ValueSecrets` preenchido no laço de `BodyForm` de
  `catalog.Build`. Teste em `internal/catalog/constsenha_test.go`: preenchido
  só em campo explodido de urlencoded; `Secret`, `SecretProps` e
  `SecretRequired` iguais aos de antes · _(SPEC-022-01, SPEC-022-10)_
- [x] **T04** — `internal/mcpserver/schema.go`: `v.Const = strip(v.Const)` em
  `dropPropsIn`; `formBody` tira o campo com `ValueSecrets.Required` e passa
  `SecretProps` mais `ValueSecrets.Keys` a `dropProps` (o retorno cedo fica).
  Testes de schema em `internal/mcpserver/constsenha_test.go`, obrigatório e
  opcional; nos casos parciais (02, 13, 14), chamada com `creds`
  `{"user":"u"}` e com outro valor, resultado sem o sentinela (3.1) ·
  _(SPEC-022-01, SPEC-022-02, SPEC-022-03, SPEC-022-04,
  SPEC-022-05, SPEC-022-12, SPEC-022-13, SPEC-022-14, SPEC-022-15)_
- [x] **T05** — `internal/mcpserver/server.go`: `secretFields` com
  `campo/chave` de `ValueSecrets.Required`, sem repetir o que já vem de
  `SecretProps`; `formLine` com a frase do campo
  opcional. Testes: descrição; `tools/list` traz a tool; toda chamada da
  operação obrigatória recusada com o comando gerado e zero requisições ·
  _(SPEC-022-06, SPEC-022-07, SPEC-022-12, SPEC-022-15)_
- [x] **T06** — `internal/invoke/form.go`, `planForm`: com `NoSecrets`, campo
  com `ValueSecrets.Required` presente (qualquer valor, antes de pular vazio)
  é recusado com `body/<campo>: this field only goes through the CLI ...`.
  Testes em `internal/invoke/constsenha_test.go` (recusa; sem `NoSecrets` o
  caminho da CLI igual) e pela tool em `internal/mcpserver/constsenha_test.go`
  (sem o campo envia o corpo de antes; com `{"user":"u"}`, `{}`, `null` e a
  senha: recusa, zero requisições; nenhum resultado com o sentinela) ·
  _(SPEC-022-08, SPEC-022-11, SPEC-022-12, SPEC-022-15)_
- [x] **T07** — Opção (A), decidida pelo Ian em 2026-12-30: sob
  `NoSecrets`, motivo fixo para o problema cujo texto traz valor de senha do
  schema do campo. Teste 3.0 do caso parcial de `enum` ·
  _(SPEC-022-08, SPEC-022-13)_
- [x] **T08** — CLI: comando gerado e `call`, 3.1, com o `const` de
  SPEC-022-01, de `enum` (12) e de ramos (15): igual enviado, diferente
  recusado com zero requisições, `--dry-run` e erro com `***`; resultado
  igual ao da caracterização de T01 · _(SPEC-022-09)_
- [x] **T09** — Guias `servidor-mcp` e `limitacoes` (`.md` e `.pt-BR.md`),
  conforme "Docs e guias" do plano · _(SPEC-022-07, SPEC-022-11)_
- [x] **T10** — Emendas de SPEC-017-47 e 48 (issue #118); a linha da
  SPEC-022 no índice de `docs/specs/README.md` (já inserida como
  `aprovada`) passa ao status real · _(SPEC-022-01,
  SPEC-022-04, SPEC-022-06, SPEC-022-11, SPEC-022-12, SPEC-022-15)_
- [x] **T11** — `make vet test build` sem relaxar testes;
  `go test -race ./internal/mcpserver`; `git diff main -- go.mod go.sum`
  vazio · _(SPEC-022-10)_

- [x] **T12** — Retrabalho 1 (revisão do PR #121, aprovado pelo Ian em
  2026-12-31): `ValueSecrets.Values` só com os itens do `enum`, com teste de
  que senha em `example`/`default` não esconde o motivo de outro campo;
  SPEC-022-09 com `anyOf` e `creds` opcional; quebra de linha em
  `docs/limitacoes.pt-BR.md`; dois limites em "Fora de escopo" ·
  _(SPEC-022-08, SPEC-022-09)_

## Verificação final

Executada após a última tarefa, antes de declarar a spec implementada:

- [x] Todo critério de aceitação da spec foi exercitado
- [x] `status` e `verificacao` da spec atualizados para o valor real
- [x] `implementado_por` lista os arquivos que de fato a realizam
- [x] Seção "Notas de estado" da spec preenchida com o que foi e o que
      não foi exercitado (incluindo o `-race` de `mcpserver`, só local)
- [x] Índice de `docs/specs/README.md` atualizado
