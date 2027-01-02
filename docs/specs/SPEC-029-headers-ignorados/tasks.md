---
spec: SPEC-029
criado_em: 2027-01-02
atualizado_em: 2027-01-02
---

# Tarefas — SPEC-029

Passos executáveis derivados do `plan.md`, em ordem de execução. Cada
tarefa é pequena o bastante para ser concluída e verificada isoladamente.

## Convenções

- `[ ]` pendente · `[x]` concluída · `[~]` em andamento · `[!]` bloqueada
- Toda tarefa referencia o(s) critério(s) que ajuda a satisfazer
- Tarefa bloqueada declara o que a desbloqueia
- Nenhuma tarefa começa antes da aprovação do plano pelo Ian
- Molde YAML 3.1 inline em `cmd/ignorados_test.go`, gravado em
  `t.TempDir()` e registrado como `h`, com `POST /h` e `POST /c`
  (controle), nas variantes "sem", "`X-Key`" e "`bearer`" do plano (seção
  8); fixtures de `testdata/` não mudam
- Testes de `cmd` com `isolate(t)` (`GH_CONFIG_DIR` temporário),
  `chaveiro(t)` (`keyring.MockInit`), `novoDestino` e, na tool,
  `servir`/`chamarTool`; nada de docker, Mealie ou e2e
- "Sem requisição" é o contador do `httptest`; valores de recusa são a
  sentinela `SENTINELA-029`, e o erro não a contém
- **V**: o teste novo falha por assert na 0ebeb9a e passa depois. Rodar na
  base antes de mudar o código e anotar a falha no comentário da tarefa na
  issue #131
- A suíte fica verde ao fim de cada tarefa: quem muda um comportamento
  gravado na T01 inverte o assert no mesmo passo

## Tarefas

- [x] **T01** — Caracterização, **antes** de qualquer mudança de código,
  em `cmd/ignorados_test.go` (verde na 0ebeb9a), nas variantes "sem" e
  "`X-Key`":
  - (a) flags `--accept`, `--content-type`, `--authorization` de `/h` e
    propriedades `Accept`, `Content-Type`, `Authorization` da tool;
  - (b) `--content-type text/plain` com corpo `{}` leva
    `Content-Type: text/plain`;
  - (c) `--authorization SENTINELA-029` e a propriedade `Authorization`
    levam o valor ao header;
  - (d) `Content-Type` `required: true` ausente, com corpo: enviado;
  - (e) header `X-A` no path item e `x-a` na operação: sem flag, duas
    propriedades, um valor na requisição;
  - (f) Swagger 2.0 inline com os três `required: true` ausentes:
    enviado;
  - `Accept-Language`, `X-Accept`, `Content-Type-Options` com flag, `-p`
    e propriedade; `apiKey` em `X-API-Key` declarado (ajuda, `-p` do
    gerado recusado, `call -p` enviado, tool sem propriedade);
  - o `InputSchema` das tools de `/h`, `/c` e da fixture de (e), gravado
    como constante;
  - conferir que o teste de `hashesCompat` (`cmd/homonimos_test.go`)
    passa na base: ele cobre SPEC-029-21 sem constante nova.

  Na variante "sem", (a) e (c) devem sair ao contrário para o
  `Authorization` (plano, seção 7): gravar o visto. Se algum item
  contradisser a leitura do plano, parar, registrar nas "Notas de estado"
  da spec e voltar à sessão principal antes da T03.
  Desbloqueia: aprovação do plano · _(SPEC-029-01, SPEC-029-09,
  SPEC-029-14, SPEC-029-21)_
- [x] **T02** — `internal/spec/ignorados.go`: `IgnoredHeader`,
  `Replaces`, `IgnoredKey` (plano, seção 1). Unitários em
  `internal/spec/ignorados_test.go`:
  - `IgnoredHeader` com `Accept`, `accept`, `CONTENT-TYPE`,
    `authorization`, com `schema` e com `content`; falso para
    `Accept-Language`, `X-Accept`, `Content-Type-Options` e para query
    `Accept`;
  - `Replaces`: header sem caixa; path, query e cookie com caixa exata;
  - `IgnoredKey`: `Accept`, `header:accept`, falso quando a chave é o
    nome de um parâmetro declarado (query `Accept`), falso sem o header em
    `Ignored`.

  _(SPEC-029-12, SPEC-029-13, SPEC-029-14, SPEC-029-22)_

  Feito: `IgnoredKey` lê `Operation.Ignored`; o campo foi declarado em
  `spec.go`, ainda sem ser preenchido (o preenchimento é da T03).
- [x] **T03** — `spec.Operations` e a validação (plano, seções 2 e 3):
  - `Operation.Ignored` e `Operation.Folded`;
  - substituição do path item por `Replaces`;
  - ignorado fora de `Params`, um por nome, o da operação primeiro;
  - mesmo nível: o primeiro fica, `Required` juntado numa cópia;
  - `invoke.route` com `spec.Replaces` em `item.Parameters`;
  - `canonical` antes de `filtered` em `validate` (as duas chamadas);
  - `pattern` de `Folded` nos avisos.

  Testes:
  - `internal/spec/spec_test.go`: `Operations` com path item contra
    operação nas duas caixas e nas duas ordens, mesmo nível com
    `required` só no segundo, `Content-Type` repetido só na caixa;
  - `internal/invoke/ignorados_test.go` (**V** por `Prepare`):
    `Content-Type` do corpo; ignorado `required` ausente não recusa;
    16 conferido só contra o `integer`; 17 contra os dois, com o
    problema `required and missing` nomeado `X-A`.

  No mesmo passo, o código da T04 (`cmd/ignorados.go` e
  `spec.IgnoredKey` nos dois laços de `-p`) e a linha `(ignored)` da
  ajuda da T05. Sem eles, `TestParametroDeCredencialNaCLI` quebra entre
  as tarefas: ele espera `api login a` na recusa de `-p authorization=x`
  e `header Authorization` na ajuda. A T04 e a T05 ficam com os testes
  novos e com o `show`.

  Procurar comparações de ponteiro com o parâmetro do documento
  (`p.Value ==`, `Spec ==`, mapa com chave `*openapi3.Parameter`) e
  conferir que a cópia leva a marca do `markParam` (`swagger2.go:531`).
  Registrar o resultado no comentário da tarefa. Inverter, na T01, (a), (b), (c), (e) e o que mudar em (d).
  Ajustar `TestParametroDeCredencialSemFlag`
  (`internal/catalog/catalog_test.go`) e `TestCallAuthorizationPorParametro`
  (`cmd/cmd_test.go`, `-p authorization=meu` passa a `-H "Authorization:
  meu"`), conforme a tabela "Artefatos" do plano.
  _(SPEC-029-01, SPEC-029-02, SPEC-029-07, SPEC-029-16, SPEC-029-17,
  SPEC-029-18, SPEC-029-19, SPEC-029-21)_

  Esteve bloqueada pela contradição de (b) na T01; a sessão principal
  confirmou em 2027-01-02 que o plano segue (ver "Notas de estado").
- [x] **T04** — `-p` no header ignorado (plano, seção 5; o código entra
  com a T03): `cmd/ignorados.go` com `ignoredHint` e `ignoredWhy`;
  `spec.IgnoredKey` antes de `spec.Qualified` no gerado (`generated.go`
  l. 297-327) e no `call` (`call.go` l. 119-137). Testes **V**:
  - 04 nas variantes "sem" e "`X-Key`", gerado e `call`, com e sem
    `--dry-run`: erro com `ignore` e `-H`, sem a sentinela, zero
    requisições;
  - 12: `-p Accept=v` vai ao query; `-p header:Accept=v` recusado.

  Decisão pendente 1 define o texto na variante "sem". Se o Ian escolher
  (B), ajustar `ignoredHint` e avisar a sessão principal.
  _(SPEC-029-04, SPEC-029-12)_
- [x] **T05** — Ajuda e `show` (plano, seção 5; a ajuda entra com a
  T03): linhas `(ignored)` com o motivo e `ignoredHint`; bloco
  `Parameters:` também com só ignorados.
  Testes **V**:
  - 03: `--help` e `show` de `/h`; a linha do `X-Outro` igual à do
    controle;
  - 19: uma linha `(ignored)` com `Content-Type`/`content-type`.

  _(SPEC-029-03, SPEC-029-19)_
- [x] **T06** — Envio pela CLI contra o controle (sem código novo além do
  de T03 a T05; ajuste pontual se algum falhar). Testes, gerado e `call`:
  - 02: `unknown flag` nas três, `--x-outro` presente;
  - 05: `visto` igual ao de `/c`, `Content-Type: application/json`, sem
    `Accept` e `Authorization`; corpo `[1]` recusado como no controle;
  - 06: os três `-H`, fora do `enum` e do `pattern`;
  - 07: três `required` ausentes; stderr sem `pattern`, sem e com
    `-H "Authorization: ..."`;
  - 13: 02, 04, 05 e 07 com `accept`, `CONTENT-TYPE`, `authorization`;
  - 14: os nomes parecidos como na T01;
  - 20: 05 e 06 em `--dry-run`, iguais ao que o destino recebe,
    `Authorization` mascarado, zero requisições.

  _(SPEC-029-02, SPEC-029-05, SPEC-029-06, SPEC-029-07, SPEC-029-13,
  SPEC-029-14, SPEC-029-20)_
- [x] **T07** — Tool MCP (sem código novo esperado). Testes **V** em
  `cmd/ignorados_test.go`:
  - 10: `InputSchema` de `/h` sem chave que case sem caixa com os três nem
    `header_`; `{"Authorization": ...}` e `{"Content-Type": ...}`
    recusados com `unknown parameter`, sem a sentinela, zero requisições;
  - 11: `body` `{}` igual à tool de `/c`; 07 pela tool;
  - 12: `{"Accept":"v"}` vai ao query;
  - 13: 10 com `accept`, `CONTENT-TYPE`, `authorization`.

  _(SPEC-029-10, SPEC-029-11, SPEC-029-12, SPEC-029-13)_
- [x] **T08** — Credencial (plano, seção 7), na variante "`bearer`" e com
  `testdata/auth.yaml` (`listItens`), login gravado no chaveiro mock com
  valor sentinela. Testes:
  - **C**: `Bearer <login>` na requisição; com `-H "Authorization: ..."`,
    o valor do `-H`; linha `Authentication:` igual;
  - **V**: ajuda, `show` e recusa do `-p` (gerado e `call`) com `api
    login`, a variável e `-H`; tool sem `Authorization`;
  - **C** (09): `apiKey` em `X-API-Key` igual ao gravado na T01;
    `TestParametroDeCredencialNaCLI` e `TestHomonimosCredencial` sem
    mudança.

  Pedir a revisão do `seguranca` nesta tarefa, com o diff de T02 a T08.
  Testes feitos; o `seguranca` revisou o PR #135, e os testes que ele
  pediu (header do `apiKey` repetido só na caixa, `--dry-run` com o login)
  entraram no retrabalho 1.
  _(SPEC-029-08, SPEC-029-09)_
- [x] **T09** — Header repetido só na caixa pela CLI e pela tool, com
  fixtures inline. Testes **V**:
  - 16 nas duas ordens e nas duas caixas: `--x-a`, `-p x-a`, propriedade
    `x-a`; ajuda, `show` e schema sem `X-A`; `--x-a 7` com um `X-A: 7`;
    `--x-a a` recusado nomeando `--x-a`; `-H "X-A: 7"` enviado;
  - 17: uma flag `--x-a`, propriedade `X-A`; `-p X-A=1` e
    `-p header:x-a=1` iguais a `--x-a 1`; `--x-a 3`, `--x-a a` e a falta
    do header recusados, zero requisições; o mesmo pela tool;
  - 18: igual à operação sem o `X-A` no path item;
  - 20: 16 em `--dry-run`.

  _(SPEC-029-16, SPEC-029-17, SPEC-029-18, SPEC-029-20)_
- [x] **T10** — Swagger 2.0 e `content`. Testes **V**:
  - 15: Swagger 2.0 inline, `consumes: [application/json]`, os três
    headers: 02, 04, 05, 07 e 10;
  - 22: os três de `/h` com `content: {text/plain: {schema: {type:
    string}}}`: 02, 03, 04, 05 e 10.

  _(SPEC-029-15, SPEC-029-22)_
- [x] **T11** — Guias em inglês com par `.pt-BR.md`, conforme "Docs e
  guias" do plano: `comandos-gerados` (depois de l. 71-92),
  `servidor-mcp` (l. 99-103), `limitacoes` (item novo), `login-token`
  (l. 129-137; a l. 108 fica); conferir `referencia` (l. 29 e 67) ·
  _(SPEC-029-02, SPEC-029-03, SPEC-029-04, SPEC-029-08, SPEC-029-10,
  SPEC-029-16, SPEC-029-17)_
- [x] **T12** — Emendas, no formato `_Emenda (issue #131, <data>): ...
  (Autorizado pelo Ian em 2027-01-02, issue #131.)_`:
  - SPEC-002, "Flags";
  - SPEC-003-36 e SPEC-003-42;
  - SPEC-016-15;
  - SPEC-026, "Fora de escopo" e decisão 7.

  Na SPEC-029:
  - `status`, `verificacao`, `implementado_por`;
  - "Notas de estado", com o resultado da T01 (a contradição de (a) e
    (c) na variante "sem"), a decisão pendente 1 e os testes ajustados;
  - a linha da SPEC-029 no índice de `docs/specs/README.md`, com o status
    real (rebasear se a SPEC-030 ou a 031 tiverem entrado antes).

  _(SPEC-029-01, SPEC-029-08, SPEC-029-09, SPEC-029-21)_
- [x] **T13** — Conferência final, sobre a `main` atual (rebaseada se a
  SPEC-030 ou a 031 entraram):
  - o teste de `hashesCompat` passa sem mudar a constante (se a SPEC-030
    ou a 031 a mudaram antes, vale o valor delas);
  - `go vet ./...`;
  - `go test ./...` sem relaxar testes;
  - `go test -race ./cmd ./internal/invoke ./internal/catalog
    ./internal/mcpserver ./internal/spec`;
  - `gofmt -l .` sem saída;
  - `make build`;
  - `git diff main -- go.mod go.sum` vazio;
  - `git diff main --stat -- '*_test.go'` só com os arquivos da tabela
    "Artefatos" do plano.

  _(SPEC-029-21)_
- [ ] **T14** — Portão de revisão antes do merge: `revisor`,
  `verificador` e `seguranca` (credencial, T08) aprovados;
  `especialista-openapi` sobre a regra de ignorar, a forma canônica e a
  substituição sem caixa (decisões 3, 6 e 7). CI do PR verde ·
  _(SPEC-029-08, SPEC-029-10, SPEC-029-16, SPEC-029-17, SPEC-029-21)_

## Verificação final

Executada após a última tarefa, antes de declarar a spec implementada:

- [x] Todo critério de aceitação da spec foi exercitado
- [x] `status` e `verificacao` da spec atualizados para o valor real
- [x] `implementado_por` lista os arquivos que de fato a realizam
- [x] Seção "Notas de estado" da spec preenchida com o que foi e o que
      não foi exercitado
- [x] Índice de `docs/specs/README.md` com a linha da SPEC-029
