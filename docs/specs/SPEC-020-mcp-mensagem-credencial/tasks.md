---
spec: SPEC-020
criado_em: 2026-12-30
atualizado_em: 2026-12-30
---

# Tarefas — SPEC-020

Passos executáveis derivados do `plan.md`, em ordem de execução. Cada
tarefa é pequena o bastante para ser concluída e verificada isoladamente.

## Convenções

- `[ ]` pendente · `[x]` concluída · `[~]` em andamento · `[!]` bloqueada
- Toda tarefa referencia o(s) critério(s) que ajuda a satisfazer
- Tarefa bloqueada declara o que a desbloqueia
- Testes com `isolate` (`GH_CONFIG_DIR` temporário) e `chaveiro`
  (`keyring.MockInit`); sem docker nem e2e local
- "Sem `-H`/`-p`" é o helper de opção isolada do plano, nunca
  `strings.Contains`

## Tarefas

- [x] **T01** — Na `main` em 3e5468d, **antes** de mudar código: criar
  `testdata/mcp-credencial.yaml` (esquemas e operações do plano, com
  `operationId` em cada uma) e `cmd/mcpcredencial_test.go` com o helper de
  opção isolada e a caracterização da CLI por linhas inteiras: requisito
  incompleto pelo comando gerado, `call` e `call --dry-run` (`/e`, `/portal`,
  `/ruim`); `api login` (`still needs`), `api status` e `api show`; recusa de
  cookie por `call -p sess=v` e pelo comando gerado de `/cq`. Controle
  positivo do helper: a mensagem da CLI casa com a regex e contém `: ...`.
  Os testes passam na `main` · _(SPEC-020-10, SPEC-020-11, SPEC-020-12)_
- [x] **T02** — `credential.LoginHint` e `Hint` reusando-o; `Incomplete` em
  `choose.go`, com F1 e F2 só no texto da tool. Testes em `choose_test.go`:
  `Hint` e `Incomplete.Error()` iguais aos de hoje (linhas 191-193 e 372 sem
  mudança); `Tool()` com as mesmas variáveis, F1 e F2 uma vez, sem `-H`/`-p`
  nem `: ...`, com `--scheme` só para nome seguro · _(SPEC-020-01,
  SPEC-020-02, SPEC-020-03, SPEC-020-04, SPEC-020-05, SPEC-020-10,
  SPEC-020-11)_
- [x] **T03** — `invoke.CookieError` no caso `"cookie"` de `Prepare`, com o
  `Error()` de hoje. `TestCookieRecusado` confere o tipo por `errors.As` e o
  texto sem mudança · _(SPEC-020-12, SPEC-020-14)_
- [x] **T04** — `internal/mcpserver/server.go`, `handler`: `Incomplete.Tool()`
  no caso `AuthError`; caso `CookieError` com F3 antes do erro genérico ·
  _(SPEC-020-01, SPEC-020-14)_
- [x] **T05** — Testes da tool em `cmd/mcpcredencial_test.go`: `/e` (faltando
  cada um dos dois), `/portal` e `/ruim` (01 a 05, zero requisições);
  `/tres` com dois sentinelas (06); login depois do erro vale na chamada
  seguinte (07); `/cookie` sem entrada `sess` e chave recusada (09); `/cq`,
  `/cp/{sess}` e `/ch` com F3 e zero requisições (14) · _(SPEC-020-01,
  SPEC-020-02, SPEC-020-03, SPEC-020-04, SPEC-020-05, SPEC-020-06,
  SPEC-020-07, SPEC-020-09, SPEC-020-14)_
- [x] **T06** — SPEC-020-08 pela tool: requisito incompleto; aviso de esquema
  não enviado (`auth-and.yaml`, `misto_`, resultado inteiro); renovação
  recusada (`novoWeb` com `TokenRefuse` e `servir`), sem e com outro requisito
  completo. Se `servir` não servir com `novoWeb`, adaptar o teste, sem mudar
  código de produção · _(SPEC-020-08)_
- [x] **T07** — Rodar de novo a caracterização de T01 depois de T02 a T04:
  passa sem mudança de texto · _(SPEC-020-10, SPEC-020-11, SPEC-020-12)_
- [x] **T08** — `docs/servidor-mcp.md`, `docs/login-token.md` e os pares
  `.pt-BR.md`, conforme "Docs e guias" do plano · _(SPEC-020-01, SPEC-020-05,
  SPEC-020-14)_
- [x] **T09** — Emendas da SPEC-016 (parágrafo "MCP" e SPEC-016-25) e da
  SPEC-004-24, no formato do plano · _(SPEC-020-01, SPEC-020-02,
  SPEC-020-03, SPEC-020-04, SPEC-020-05)_
- [x] **T10** — `make vet test`, sem relaxar teste; `git diff main -- go.mod
  go.sum` vazio · _(SPEC-020-13)_

## Verificação final

Executada após a última tarefa, antes de declarar a spec implementada:

- [x] Todo critério de aceitação da spec foi exercitado
- [x] `status` e `verificacao` da spec atualizados para o valor real
- [x] `implementado_por` lista os arquivos que de fato a realizam
- [x] Seção "Notas de estado" da spec preenchida com o que foi e o que
      não foi exercitado (reinício real do servidor, cliente MCP real)
- [x] Índice de `docs/specs/README.md` atualizado (`implementada`,
      `automatizada`)
