---
spec: SPEC-027
criado_em: 2027-01-01
atualizado_em: 2027-01-01
---

# Tarefas — SPEC-027

Passos executáveis derivados do `plan.md`, em ordem de execução. Cada
tarefa é pequena o bastante para ser concluída e verificada isoladamente.
Começam depois da aprovação do plano pelo Ian.

## Convenções

- `[ ]` pendente · `[x]` concluída · `[~]` em andamento · `[!]` bloqueada
- Toda tarefa referencia o(s) critério(s) que ajuda a satisfazer
- Tarefa bloqueada declara o que a desbloqueia
- **C**: teste verde na base (a4f18a1) e depois; **V**: teste que falha
  na base e passa depois da T06. Todo **V** é escrito antes da T06, rodado
  na base, e a falha é anotada na issue #126
- Testes de CLI e tool: `GH_CONFIG_DIR` temporário e `keyring.MockInit`
  (helper `isolate`); "na rede" é o que o `httptest.Server` recebeu.
  "Gêmea" é a mesma operação com a mesma resposta inline. Sem docker nem
  `make e2e` local. Sem dependência nova

## Tarefas

- [x] **T01** — Fixtures: `testdata/swagger2-produces-ref.yaml` (linha
  `produces: GLOBALP`; `#/definitions/Item`; `#/responses` `Lista`,
  `PaginaNext`, `PaginaLink`, `ListaApelido`, `ListaApelido2`,
  `PaginaNextApelido`; GETs `$ref` e gêmeos inline com op
  `[application/json]`, `[application/xml]`,
  `[application/json; charset=utf-8]`, `[application/vnd.x+json]`,
  `[application/xml, application/json]`, sem a chave e `[]`; POST e PUT
  com `Lista` em 200 e 404) e `testdata/swagger2-produces-ref-split/`
  (`api.yaml` + `defs.yaml`, as duas formas de `$ref` externo). Helper
  de abertura por global em `internal/spec/produces_ref_test.go` (como
  `comListas`) e de registro em `cmd/produces_ref_test.go` (como
  `registraListas`) · _(SPEC-027-01, SPEC-027-02, SPEC-027-03,
  SPEC-027-04, SPEC-027-05, SPEC-027-06, SPEC-027-07, SPEC-027-08,
  SPEC-027-18)_
- [x] **T02** — Caracterização **C** em `internal/spec/produces_ref_test.go`
  e `cmd/produces_ref_test.go`, antes de mudar código: op sem a chave
  (inline e `$ref`) e gêmeas inline com globais XML, JSON, `text/plain` e
  ausente (tipos, verbo do catálogo, `spec.Pageable`); op
  `[application/xml, application/json]` com global na outra ordem (nome e
  paginação); componentes de `#/responses` com os tipos do global; spec
  com apelido em ciclo e com alvo inexistente (resultado de `Load`, erro e
  mensagem inclusive; anotar na issue se o alvo inexistente falha em
  `loader.ResolveRefsIn`); 3.0 e 3.1 com `components/responses`
  `application/xml` (`get`, não paginável); saída de
  `component:schemas Item` com a resposta `$ref` em op XML e global JSON.
  Na rede, casos de 01 e 03 pelo comando gerado, `call`, tool e
  `--dry-run`, sem `Accept`: o nome do comando e da tool é achado pelo
  `operationId` no catálogo (ele troca entre base e correção) e só método,
  URL, headers e corpo são comparados. Se algum resultado divergir do
  plano, parar e voltar à sessão principal · _(SPEC-027-11, SPEC-027-13,
  SPEC-027-14, SPEC-027-15, SPEC-027-16, SPEC-027-17, SPEC-027-19)_
- [x] **T03** — Testes **V** em `internal/spec/produces_ref_test.go`: 01 a
  05 (tipos, verbo e `Pageable` iguais aos da gêmea e o verbo esperado:
  `list` em 01 e 05, `get` em 03 e 04); 06 (para cada operação com op com
  itens e código 200 e 404: tipos, `mesmoSchema`, exemplo e header `Link`
  da gêmea; `text/plain` de `examples` presente); 07 com os apelidos; 09 e
  10 em spec escrita pelo teste (global `[text/plain]`; JSON, XML,
  `text/plain`, JSON; paths e métodos trocados e apelido); 19 (resposta da
  operação sem `Ref`; componente e operação sem a chave com o global) ·
  _(SPEC-027-01, SPEC-027-02, SPEC-027-03, SPEC-027-04, SPEC-027-05,
  SPEC-027-06, SPEC-027-07, SPEC-027-09, SPEC-027-10, SPEC-027-19)_
- [x] **T04** — Testes **V** de CLI e tool: em `cmd/produces_ref_test.go`,
  `--help` de 01 é de `... list` e igual ao da gêmea; de 02 mostra as
  flags de paginação; de 03 é de `... get` sem as flags. Em
  `internal/mcpserver/produces_ref_test.go` (cliente em memória): nome
  `_list` em 01, `_get` em 03, entrada de paginação em 02 e ausente em 03
  · _(SPEC-027-01, SPEC-027-02, SPEC-027-03)_
- [x] **T05** — Teste **V** da spec registrada em
  `cmd/produces_ref_test.go`: fixture `split` aberta direto e registrada
  com `GH_CONFIG_DIR` temporário, `defs.yaml` apagado, reaberta pelo nome;
  01 a 03 (nome pelo comando gerado e pela tool, paginação, tipos) iguais
  nas duas e à gêmea · _(SPEC-027-08)_
- [x] **T06** — `internal/spec/swagger2.go`: `emptyProduces` vira
  `ownProduces`, com os tipos `op2.Produces` (ou `application/json` com a
  lista vazia) e o mesmo `SchemaRef` do conteúdo resolvido; `fixResponses`
  chama com `op2.Produces != nil` e sai; comentários de `fixResponses` e
  `ownProduces` atualizados (o de `fixResponses` sem "a biblioteca põe
  application/json"). T02 a T05 verdes; testes da SPEC-024 sem mudança ·
  _(SPEC-027-01, SPEC-027-02, SPEC-027-03, SPEC-027-04, SPEC-027-05,
  SPEC-027-06, SPEC-027-07, SPEC-027-08, SPEC-027-09, SPEC-027-10,
  SPEC-027-12, SPEC-027-19)_
- [x] **T07** — Decisão pendente 1 do plano. Com (A): remover o bloco da
  chave ausente de `fixResponses` (`swagger2.go:715-738`) e o que sobrar
  sem uso; T02 e os testes existentes sem mudança. Com (B): nada além do
  comentário já feito na T06 · _(SPEC-027-11)_
- [x] **T08** — Guias `docs/swagger2.md` (linhas 53-54) e
  `docs/swagger2.pt-BR.md` (linhas 49-51): tirar a ressalva de que a
  resposta `$ref` para `#/responses` ainda segue o global (issue #126);
  dizer que ela segue o `produces` da operação como a inline, e que o
  nome e a paginação podem mudar · _(SPEC-027-01, SPEC-027-03)_
- [x] **T09** — Emendas, no formato
  `_Emenda (issue #126, 2027-01-01): ... (Autorizado pelo Ian em 2027-01-01, issue #126.)_`:
  SPEC-024-11; SPEC-007-22; na SPEC-007, parágrafo de corpo e resposta
  (linhas 111-113), sai a frase da issue #126. `atualizado_em` de SPEC-007
  e SPEC-024 passa à data da implementação · _(SPEC-027-01, SPEC-027-02,
  SPEC-027-03, SPEC-027-04, SPEC-027-05, SPEC-027-06, SPEC-027-07,
  SPEC-027-08)_
- [x] **T10** — `docs/specs/README.md`: linha da SPEC-027 no índice
  (`aprovada`/`ausente` até a verificação final) · _(SPEC-027-18)_
- [x] **T11** — `make vet test`; `gofmt -l .` vazio; `-race` em `cmd`,
  `internal/invoke` e `internal/mcpserver`; `git diff main -- go.mod
  go.sum` vazio; nenhum `*_test.go` nem fixture existente no diff ·
  _(SPEC-027-12, SPEC-027-17, SPEC-027-18)_

## Verificação final

Executada após a última tarefa, antes de declarar a spec implementada:

- [x] Todo critério de aceitação da spec foi exercitado
- [x] `status` e `verificacao` da spec atualizados para o valor real
- [x] `implementado_por` lista os arquivos que de fato a realizam
- [x] Seção "Notas de estado" da spec preenchida com o que foi e o que
      não foi exercitado
- [x] Índice de `docs/specs/README.md` atualizado (linha criada na T10,
      com o status real)
