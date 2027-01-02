---
spec: SPEC-026
criado_em: 2027-01-01
atualizado_em: 2027-01-01
---

# Tarefas — SPEC-026

Passos executáveis derivados do `plan.md`, em ordem de execução. Cada
tarefa é pequena o bastante para ser concluída e verificada isoladamente.

## Convenções

- `[ ]` pendente · `[x]` concluída · `[~]` em andamento · `[!]` bloqueada
- Toda tarefa referencia o(s) critério(s) que ajuda a satisfazer
- Tarefa bloqueada declara o que a desbloqueia
- Nenhuma tarefa começa antes da aprovação do plano pelo Ian
- Molde YAML 3.1 inline em `cmd/homonimos_test.go`, gravado em
  `t.TempDir()` e registrado como `h` (segundo parâmetro `x`) e `k`
  (controle, `y`); fixtures de `testdata/` não mudam
- Testes de `cmd` com `isolate(t)`, `chaveiro(t)` (`keyring.MockInit`),
  `novoDestino` e, na tool, `servir`/`chamarTool`; nada de docker, Mealie
  ou e2e
- "Sem requisição" é o contador do `httptest`
- **V**: o teste novo falha por assert na a4f18a1 e passa depois. Rodar na
  base antes de mudar o código e anotar a falha no comentário da tarefa na
  issue #125
- A suíte fica verde ao fim de cada tarefa: quem muda um comportamento
  gravado na T01 inverte o assert no mesmo passo

## Tarefas

- [x] **T01** — Caracterização, **antes** de qualquer mudança de código,
  em `cmd/homonimos_test.go` (verde na a4f18a1):
  - (a) `call h getqh -p x=v` envia `?x=v` e `X: v`;
  - (b) a tool de `/qh` com `{"query_x":"a","header_x":"b"}` manda o
    mesmo valor nos dois lugares (gravar qual);
  - (c) a `--help` das três operações não tem flag para os homônimos, e
    `--x`/`--query-x` dão `unknown flag`;
  - o `InputSchema` das três tools, gravado como constante (como
    `schemasCookie`);
  - query `x` `string` `required` com só `-H "x: b"`: recusado, zero
    requisições;
  - sha256 da `--help` de todos os comandos e do JSON de todas as tools
    de `e2e/testdata/mealie-min.yaml`, `testdata/paginacao-30.yaml` e
    `testdata/upload-30.yaml`, registrados com `--server` fixo, gravado
    como constante.

  Se algum item contradisser a spec, parar, registrar o que foi visto nas
  "Notas de estado" da spec e voltar à sessão principal antes da T03.
  Desbloqueia: aprovação do plano · _(SPEC-026-01, SPEC-026-08,
  SPEC-026-15, SPEC-026-22)_
- [x] **T02** — `internal/spec/homonimos.go`: `Place`, `Destinations`,
  `Qualified` (plano, seção 1). Unitários em
  `internal/spec/homonimos_test.go`:
  - `Destinations` nas ordens e com path item, sem cookie, sem header de
    credencial (`x` e `X-Key`/`x-key`), ordem fixa da saída;
  - `Qualified` com literal `query:id`, `header:X` contra o header `x`,
    `query:X` recusado, `cookie:`/`body:`/`query:z` recusados.

  _(SPEC-026-11, SPEC-026-12, SPEC-026-18, SPEC-026-19, SPEC-026-20)_
- [x] **T03** — `invoke.Prepare` (plano, seção 2):
  - `Input.ByPlace`;
  - `AmbiguousError` antes do laço;
  - dono do nome no laço;
  - `used`/`known`/`informed` por lugar;
  - `validate` (l. 538), `route` (l. 647), `optionalAbsent` (l. 699);
  - o `-H` marca só o header.

  No mesmo passo, `arguments` da tool (`server.go` l. 486 e 497) passa a
  `ByPlace`. Sem isso, a tool cairia na recusa nova.

  Testes em `internal/invoke/homonimos_test.go`. **V** por `Params`:
  - `{"x"}` em `/qh` dá `AmbiguousError`;
  - `-H "x: b"` com query `x` lista `required`: recusado.

  Por `ByPlace`:
  - cada valor ao seu lugar;
  - validação pelo próprio schema;
  - `required` de um não satisfeito pelo outro;
  - sem aviso do `pattern` do não informado;
  - credencial `x` + query `x`: `Params{"x"}` vai só à query, e o header
    leva o login (`Set` de teste).

  Inverter, na T01:
  - (a): `call -p x=v` passa a ser recusado, com zero requisições;
  - (b): cada valor vai ao seu lugar.

  Ajustar `TestQueryMesmoNomeQuePath` (`queryparam_test.go:205`) conforme
  a decisão pendente 1. Se o Ian escolher (B), parar e voltar ao plano. Os
  testes da SPEC-023 seguem sem mudança.
  _(SPEC-026-01, SPEC-026-05, SPEC-026-06, SPEC-026-07, SPEC-026-08,
  SPEC-026-16, SPEC-026-18, SPEC-026-19)_
- [x] **T04** — `catalog.params` (plano, seção 3):
  - `Homonym` e `Key()`;
  - candidato `--<in>-<nome>`;
  - só a credencial fora da contagem;
  - desempate contra flag fixa, `norm` de não homônimo e outro candidato;
  - passada em `Build` contra flag de campo.

  Unitários em `internal/catalog/homonimos_test.go`:
  - flags das três operações;
  - SPEC-026-13 nas 6 ordens;
  - query `X` ao lado dos homônimos `x` sem flag;
  - campo `query-x` (o homônimo perde a flag, sem pânico do `pflag` em
    `newFlags`);
  - campo `x` sem flag (SPEC-002-25);
  - query `x` com `--x` ao lado do header de credencial `x`, e `x-key`
    com `--x-key` ao lado de `X-Key`.

  Inverter a T01 (c): as flags passam a existir. `TestFlagsQueColidem` e
  `TestParametroDeCredencialSemFlag` seguem sem mudança.
  _(SPEC-026-02, SPEC-026-13, SPEC-026-18, SPEC-026-20)_
- [x] **T05** — Gerado, flags e ajuda (`cmd/generated.go`):
  - flags a `ByPlace`;
  - ajuda com `Key()` (`-p query:x=VALUE`, dicas de lista e de vazio);
  - `genLabel` com `Key()` e o `in` na checagem da credencial.

  Testes **V**:
  - 02: ajuda das três operações;
  - 13: ajuda e `--query-x` do `query-x`.

  _(SPEC-026-02, SPEC-026-13)_
- [x] **T06** — Gerado, `-p` (`cmd/generated.go`; ramo de
  `AmbiguousError` em `execute`, `cmd/call.go`):
  - `spec.Qualified`;
  - nome com destino único a `ByPlace`;
  - recusa de credencial só sem outro destino;
  - conflito por lugar.

  Testes **V** pelo gerado:
  - 04;
  - 05: mensagem com a flag e o `-p` qualificado, também em `--dry-run`,
    zero requisições;
  - 10;
  - 11: `-p query:id` igual a `-p id`, e o literal `query:id`;
  - 12.

  _(SPEC-026-04, SPEC-026-05, SPEC-026-10, SPEC-026-11, SPEC-026-12)_
- [x] **T07** — Gerado, envio e validação contra o controle (sem código
  novo além do de T03 a T06; ajuste pontual se algum falhar). Testes:
  - 03: nas três operações, inclusive a recusa pela falta do path, com
    `--path-x`;
  - 06: envio, erro só com `--query-x`, stderr sem aviso de `pattern`;
  - 07: as três variantes, com o texto igual ao do controle salvo o
    rótulo;
  - 08: lista e objeto; `-H "x: b"` com `--header-x c`.

  _(SPEC-026-03, SPEC-026-06, SPEC-026-07, SPEC-026-08)_
- [x] **T08** — Gerado, listas e `--dry-run`: `splitLists` divide também
  `ByPlace[{query, nome}]`. Testes **V**:
  - 09: flags e `-p`;
  - 14: `--dry-run` de 03, 04 e 09, igual ao que o destino recebe, com
    zero requisições.

  _(SPEC-026-09, SPEC-026-14)_
- [x] **T09** — `call` (`cmd/call.go`, plano, seção 5):
  - `-p` qualificado e de destino único a `ByPlace`;
  - `list` por lugar;
  - `callLabel(doc, op)`.

  Testes **V** pelo `call`:
  - 04 e 05 (só `-p` na mensagem, também em `--dry-run`);
  - 06 e 07 (rótulo `-p query:x`/`-p header:x`);
  - 09, 11 e 12;
  - 14 (`--dry-run`).

  _(SPEC-026-04, SPEC-026-05, SPEC-026-06, SPEC-026-07, SPEC-026-09,
  SPEC-026-11, SPEC-026-12, SPEC-026-14)_
- [x] **T10** — Tool MCP: `label` (`server.go` l. 622-640) com o `in` na
  checagem da credencial. Testes **V** em `cmd/homonimos_test.go`:
  - 16 nas três tools, igual à tool do controle, inclusive `path_x`
    ausente;
  - 17: 06, 07 e 09 pela tool, com erro nomeando
    `query_x`/`header_x`/`path_x`, sem citar o outro, e sem aviso de
    `pattern`;
  - 15: `InputSchema` igual ao gravado em T01.

  _(SPEC-026-15, SPEC-026-16, SPEC-026-17)_
- [x] **T11** — Credencial (plano, seção 7), em `cmd/homonimos_test.go`,
  com fixture inline: `apiKey` no header `x` declarado + query `x`, e a
  variante `X-Key`/`x-key`, login gravado no chaveiro mock com valor
  sentinela. Testes **V**:
  - (a) ajuda com `--x`; `--x v` e `-p x=v` enviam `?x=v` e o login no
    header; `-p header:x=v` recusado com `headerHint`;
  - (b) `call -p x=v` igual; `call -p header:x=v` envia `X: v`, e a
    sentinela não aparece em lugar nenhum da requisição; `--dry-run`
    mostra `*** (-p)`;
  - (c) tool `{"x":"v"}` com o login no header; schema sem o header;
  - (d) nenhum caso leva `v` ao header;
  - (e) tudo com `X-Key`/`x-key`.

  Pedir a revisão do `seguranca` nesta tarefa, com o diff de T02 a T11.
  _(SPEC-026-18)_ _Testes feitos (`TestHomonimosCredencial`,
  `TestHomonimoCredencial`); o pedido ao `seguranca` fica com a sessão
  principal, na T16._ _Demanda 23: com `NoSecrets`, `Prepare` recusa
  `ByPlace` no header da credencial (`TestHomonimoCredencialNoSecrets`)._
- [x] **T12** — Ordem, cookie e Swagger 2.0, em `cmd/homonimos_test.go`:
  - 03, 04, 05, 13 e 16 em laço com a ordem invertida, um homônimo no path
    item e o outro na operação, e o inverso;
  - cookie `x` + query `x` + header `x`: 03 a 05 e 16, sem `Cookie`;
  - Swagger 2.0 inline com query `x` e header `x`: 03, 05 e 16.

  Os testes da SPEC-023 seguem sem mudança.
  _(SPEC-026-19, SPEC-026-20, SPEC-026-21)_
- [x] **T13** — Compatibilidade: o sha256 gravado na T01 confere depois da
  mudança. `make vet test build` sem relaxar testes;
  `go test -race ./cmd ./internal/invoke ./internal/catalog
  ./internal/mcpserver`; `git diff main -- go.mod go.sum` vazio;
  `git diff main --stat -- '*_test.go'` só com os arquivos da tabela
  "Artefatos" do plano · _(SPEC-026-22)_ _Diferença: também
  `internal/invoke/invoke_test.go` (`TestInputSemPular` lista os campos de
  `Input` e ganhou `ByPlace`). O resto passou: sha256, `make vet test
  build`, `-race` e `go.mod`/`go.sum` sem diff. Ajuste aprovado pelo
  Ian em 2027-01-01 (demanda 21)._
- [x] **T14** — Guias em inglês com par `.pt-BR.md`, conforme "Docs e
  guias" do plano: `comandos-gerados`, `servidor-mcp` (l. 100-102 e
  127-128), `limitacoes` (l. 32-34), `login-token` (l. 129-133),
  `referencia` (l. 29 e 67). `fixedFlagsHelp` e `cmd/cmd.go` conforme a
  decisão pendente 2 · _(SPEC-026-02, SPEC-026-04, SPEC-026-05,
  SPEC-026-16, SPEC-026-18)_
- [x] **T15** — Emendas, no formato `_Emenda (issue #125, 2027-01-01): ...
  (Autorizado pelo Ian em 2027-01-01, issue #125.)_`:
  - SPEC-002, "Flags";
  - SPEC-003-36 e "Flags de credencial";
  - SPEC-023, decisão 1;
  - SPEC-016-15, se a decisão pendente 3 for (A).

  Na SPEC-026:
  - `status`, `verificacao`, `implementado_por`;
  - "Notas de estado", com o resultado da T01 e o ajuste de
    `TestQueryMesmoNomeQuePath`;
  - a linha nova da SPEC-026 no índice de `docs/specs/README.md`, com o
    status real (rebasear se a SPEC-027 ou a 028 tiverem entrado antes).

  _(SPEC-026-02, SPEC-026-04, SPEC-026-05, SPEC-026-18, SPEC-026-19)_
- [ ] **T16** — Portão de revisão antes do merge: `revisor`, `verificador`
  e `seguranca` (credencial, T11) aprovados; `especialista-openapi` sobre
  o par `name` + `in` e a caixa do header (decisão 8). CI do PR verde.
  Rebase sobre a `main` depois da SPEC-027 e da 028 (conflitos no
  `Prepare` e no índice; ver o plano) e suíte inteira de novo ·
  _(SPEC-026-18, SPEC-026-22)_

## Verificação final

Executada após a última tarefa, antes de declarar a spec implementada:

- [x] Todo critério de aceitação da spec foi exercitado
- [x] `status` e `verificacao` da spec atualizados para o valor real
- [x] `implementado_por` lista os arquivos que de fato a realizam
- [x] Seção "Notas de estado" da spec preenchida com o que foi e o que
      não foi exercitado
- [x] Índice de `docs/specs/README.md` com a linha da SPEC-026
