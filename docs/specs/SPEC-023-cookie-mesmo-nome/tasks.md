---
spec: SPEC-023
criado_em: 2026-12-31
atualizado_em: 2026-12-31
---

# Tarefas — SPEC-023

Passos executáveis derivados do `plan.md`, em ordem de execução. Cada
tarefa é pequena o bastante para ser concluída e verificada isoladamente.

## Convenções

- `[ ]` pendente · `[x]` concluída · `[~]` em andamento · `[!]` bloqueada
- Toda tarefa referencia o(s) critério(s) que ajuda a satisfazer
- Tarefa bloqueada declara o que a desbloqueia
- Fixture: molde YAML 3.1 inline com o nome do cookie como parâmetro
  (`sess` e, no controle, `outro`), gravado em `t.TempDir()` e registrado
  como duas APIs; `testdata/mcp-credencial.yaml` não ganha operação
- Testes de `cmd` com `isolate(t)` (GH_CONFIG_DIR temporário), o
  `keyring.MockInit` de `cmd/cmd_test.go` (`chaveiro(t)`) e destino
  `httptest`; nada de docker, Mealie ou e2e
- "Sem requisição" é o contador do `httptest`

## Tarefas

- [x] **T01** — Caracterização, **antes** de mudar código, em
  `cmd/cookiehomonimo_test.go`: `InputSchema` das tools de `/cq`,
  `/cp/{sess}` e `/ch` gravado para comparar depois; operação de controle
  (`outro`) com `--sess v`, `-p sess=v` e `--dry-run` (requisição de
  referência); controle com `outro` `required` sem `-H` (texto do erro); `/cq`
  de controle com `-H "Cookie: outro=c"` e `--sess v` (os dois chegam).
  Se o `required` ausente não der erro ou o `-H` não chegar junto do
  parâmetro, parar e voltar à sessão principal (riscos do plano).
  Desbloqueia: aprovação do plano · _(SPEC-023-04, SPEC-023-06,
  SPEC-023-11)_
- [x] **T02** — `invoke.CookieHomonym` em `internal/invoke/invoke.go`, com
  teste unitário em `internal/invoke/cookiehomonimo_test.go`: cookie antes e
  depois, no path item e na operação, com path, query e header; falso sem
  homônimo e com homônimo sem cookie · _(SPEC-023-12)_
- [x] **T03** — `Prepare`: `continue` do cookie com homônimo antes de
  `used[name] = true`; laço de `schemas` sem `in: cookie` (decisão 3);
  `optionalAbsent` com `informed[p.Name] && p.In != "cookie"` (decisão 4).
  Testes de `Prepare` no mesmo arquivo: envio nas três operações e nas
  ordens; cookie `integer`/query `string`; query que recusa `v` (erro sem
  `cookie`); cookie com `pattern` não compilável sem aviso e o controle
  positivo no query com aviso; `-H "Cookie: sess=c"` com cookie `integer`
  enviado; cookie `required` ausente recusado; cookie sem homônimo segue em
  `CookieError`. No mesmo passo (a mudança quebra os dois na hora), ajustar
  `cmd/mcpcredencial_test.go`: em `TestCredCaracterizacaoCLI` (l. 118-127) o
  `gerado(t, "cq", "--sess", "v")` passa a enviar (o zero requisições conta
  só o `getCookie`); em `TestCredToolCookie` (l. 265-275) `cq_`, `cp_` e
  `ch_` passam a enviar, e o zero requisições fica só para a `cookie_`.
  Nenhum outro teste existente muda (ver riscos do plano) ·
  _(SPEC-023-01, SPEC-023-04, SPEC-023-05, SPEC-023-06, SPEC-023-07,
  SPEC-023-12, SPEC-023-13)_
- [x] **T04** — `cmd/call.go`: rótulo `-H "Cookie: <nome>=..."` em
  `execute` para problema de cookie com homônimo (decisão 5); laço `list`
  do `call` sem `in: cookie`. Testes em `cmd/cookiehomonimo_test.go` contra
  o controle: comando gerado `--sess v` e `-p sess=v`, `call -p sess=v`,
  `--dry-run` (sem `Cookie`, zero requisições), `-H "Cookie: sess=c"` com
  `--sess v`, casos de 05 com `--sess` no erro e sem aviso de `pattern` no
  stderr, cookie `required` com o rótulo trocado (e sem homônimo segue
  `-p sess`), cookie `array` com dois `-p sess=` igual ao controle, ordens e
  path item; operação só com cookie recusada com `cliCookie` ·
  _(SPEC-023-01, SPEC-023-02, SPEC-023-03, SPEC-023-04, SPEC-023-05,
  SPEC-023-06, SPEC-023-07, SPEC-023-12)_
- [x] **T05** — Tool, em `cmd/cookiehomonimo_test.go` (sem mudar
  `internal/mcpserver`, opção (A) da decisão pendente): `{"sess":"v"}` nas
  três tools igual à tool de controle, sem `Cookie`; casos de 05 e 06 pela
  tool; operação só com cookie recusada sem `-H` nem `Cookie:`, zero
  requisições; `InputSchema` igual ao de T01; ordens e path item. Se o Ian
  escolher (B), acrescentar `cookie <nome>` em `label`
  (`internal/mcpserver/server.go`) e o teste do texto ·
  _(SPEC-023-08, SPEC-023-09, SPEC-023-10, SPEC-023-11, SPEC-023-12)_
- [x] **T06** — Guia `servidor-mcp` (`docs/servidor-mcp.md` l. 117 e
  `docs/servidor-mcp.pt-BR.md` l. 116): a frase da recusa de cookie, conforme
  "Docs e guias" do plano. `docs/limitacoes*.md` não muda ·
  _(SPEC-023-08, SPEC-023-10)_
- [x] **T07** — Emendas em `docs/specs/SPEC-020-mcp-mensagem-credencial/spec.md`,
  no formato `_Emenda (issue #119, 2026-12-31): ... (Autorizado pelo Ian em
  2026-12-31, issue #119.)_`: SPEC-020-14, segunda metade de SPEC-020-12,
  parágrafo "Outras mensagens de credencial na tool" e o item de "Fora de
  escopo" (texto no plano, "Emendas"). Na SPEC-023: `status`,
  `verificacao`, `implementado_por` e "Notas de estado"; a linha da SPEC-023
  no índice de `docs/specs/README.md` (já `aprovada`) passa ao status real ·
  _(SPEC-023-01, SPEC-023-02, SPEC-023-07, SPEC-023-08)_
- [x] **T08** — `make vet test build` sem relaxar testes;
  `go test -race ./cmd ./internal/invoke`; `git diff main -- go.mod go.sum`
  vazio; `git diff main --stat` só com os arquivos da tabela "Artefatos" ·
  _(SPEC-023-13)_

## Verificação final

Executada após a última tarefa, antes de declarar a spec implementada:

- [x] Todo critério de aceitação da spec foi exercitado
- [x] `status` e `verificacao` da spec atualizados para o valor real
- [x] `implementado_por` lista os arquivos que de fato a realizam
- [x] Seção "Notas de estado" da spec preenchida com o que foi e o que
      não foi exercitado
- [x] Índice de `docs/specs/README.md` atualizado (linha da SPEC-023 já
      existe como `aprovada`)
