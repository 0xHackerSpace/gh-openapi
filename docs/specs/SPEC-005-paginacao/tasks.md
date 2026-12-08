---
spec: SPEC-005
criado_em: 2026-12-08
atualizado_em: 2026-12-08
---

# Tarefas — SPEC-005

Passos executáveis derivados do `plan.md`, em ordem de execução. Cada
tarefa é pequena o bastante para ser concluída e verificada isoladamente.
Cada uma traz o próprio teste; "verifica" diz o que tem de passar antes de
marcar `[x]`. Toda tarefa termina com `make vet test build` verde. Testes
unitários usam `keyring.MockInit()` (nunca o chaveiro do sistema, nem o do
desktop), o `GH_CONFIG_DIR` temporário do `TestMain`, servidores
`httptest` com contador de requisições e o cliente MCP do SDK por
transporte em memória; nenhum fala com rede de fora. Valores de
credencial são sentinelas falsos (ex.: `SENTINELA-5b2e`), nunca token
real. `invoke.Timeout` e `invoke.MaxBody` são trocados por valores
pequenos nos testes.

## Convenções

- `[ ]` pendente · `[x]` concluída · `[~]` em andamento · `[!]` bloqueada
- Toda tarefa referencia o(s) critério(s) que ajuda a satisfazer
- Tarefa bloqueada declara o que a desbloqueia

## Divisão em PRs

**Um PR** para a fatia, fechando a issue da fatia 5 (#15) e marcando na
issue #10 os itens de tamanho, tempo e cancelamento, e **um commit de
squash** na `main` (`feat(SPEC-005): ...`). Dentro do branch, cada tarefa
pode ser um commit.

T02 (tetos em `Send`) vem antes do motor, para o `revisor` e o
`seguranca` a lerem sozinha: muda o caminho de toda chamada. Revisão do
PR: `revisor`, `verificador`, `seguranca` (obrigatório: credencial e rede;
foco em T02, T04, T07 e T09; lista no plano, parte 8) e
`especialista-openapi` (T03: quando uma operação é paginável; D1: forma
do `next`).

**Decisões do dono** (spec, 1 a 6, 2026-12-08): todas como recomendado.
**D1 e D2 do plano** (2026-12-08, depois da sonda): completar o prefixo
do `next` relativo pelo caminho da operação, sempre na mesma origem
(emenda da SPEC-005-11); aceitar o pior caso de memória da CLI, sem teto
novo.

## Tarefas

### Antes de implementar

- [x] **T01** — Sonda do `next` no Mealie de teste
  (`http://192.168.0.102:9925`), só leitura, pelo `testador-real` (plano,
  parte 7, passo 1): `GH_CONFIG_DIR` temporário, `api login` num pty com
  chaveiro isolado, `recipes list --per-page 1` e o mesmo com `--search`.
  Registrar na issue: versão do Mealie, o `next` (relativo ou absoluto,
  com ou sem `/api`, se leva `search` e `orderBy`), sem token. Verifica:
  comentário `**[testador-real]**` na issue; a sessão principal leva o
  achado ao Ian para fechar D1. · _(SPEC-005-11, SPEC-005-35)_
  Feito: `next` = `/recipes?orderDirection=desc&page=2&perPage=1`
  (relativo, sem `/api`, com `search` e `orderBy`; `previous` igual),
  registrado na issue #15.

### Núcleo

- [x] **T02** — Em `internal/invoke`: `Timeout` e `MaxBody` (variáveis),
  `Send` com prazo derivado do contexto da requisição, leitura por
  `LimitReader(MaxBody+1)`, `TooLargeError` com o status, mensagens de
  prazo (com "pode ter chegado" fora de GET/HEAD/OPTIONS) e de
  cancelamento; `WithContext(req, ctx)` mantendo o estado da chamada.
  Verifica: corpo maior que `MaxBody` → erro com o teto e o status, e o
  leitor de teste mostra no máximo `MaxBody+1` bytes lidos; servidor que
  dorme → erro com o limite antes de 1 s e uma só requisição no contador;
  contexto cancelado → erro de cancelamento e conexão fechada;
  `WithContext` preserva `Warnings`, `AuthHeaders` e o `CheckRedirect` da
  origem presa; testes de hoje de `invoke` sem mudança, com `-race`. ·
  _(SPEC-005-28, SPEC-005-31, SPEC-005-38)_
- [x] **T03** — `internal/spec/paging.go`: `Paging` e `Pageable` (plano,
  parte 1). Fixtures `testdata/paginacao.yaml` (3.1) e
  `testdata/paginacao-30.yaml` (3.0, molde do NetBox). Verifica: lista do
  Mealie → `body`/`items`; `GET /api/dcim/devices/` → `body`/`results`;
  lista pura com header `Link` (nome em outra caixa) → `link`/`""`; `next`
  vindo de `allOf`; POST com `next`, GET sem `next` nem `Link`, objeto com
  duas listas e objeto sem lista → não paginável; `$ref` cíclico sem laço.
  · _(SPEC-005-01)_
- [x] **T04** — `internal/invoke/pages.go`: `Limits`, `CLILimits`,
  `ToolLimits`, `Pages`, `Paginate`, parser de `Link`, `List`, `Summary`,
  `OK` (plano, parte 3, passos 1 a 10), com a completação do prefixo do
  D1 (comentada e com teste).
  Verifica, contra `httptest`: `next` absoluto, relativo com `/` e só
  query; `Link` com vários headers, vários valores e `rel="next last"`;
  fim por `next` nulo, ausente, `""`, sem `Link` e página vazia; página
  repetida → erro com a URL e sem nova requisição; `next` para outra
  porta, para `http` saindo de `https`, com usuário/senha e com esquema
  `file:` → erro antes de pedir (segundo servidor com contador 0) e texto
  só com a origem; teto de páginas 1, 3 e 100 contra servidor sem fim →
  exatamente esse número de requisições; teto de itens no fim e no meio
  da página (`Next` e `Skip` certos), sem erro; teto de bytes cortando no
  último item que cabe e primeiro item grande demais → erro; 500, rede
  fechada, prazo, teto de bytes e redirect recusado na página 2 → nenhuma
  requisição à 3; contexto cancelado entre páginas → sem página seguinte;
  ordem dos itens, inteiro acima de 2^53 com os mesmos dígitos, envelope
  fora; corpo que não é JSON e `items` que não é lista → erro de formato;
  fuzz curto do parser de `Link` sem pânico. · _(SPEC-005-10,
  SPEC-005-11, SPEC-005-12, SPEC-005-13, SPEC-005-16, SPEC-005-19,
  SPEC-005-20, SPEC-005-21, SPEC-005-24)_

### CLI (`cmd`)

- [x] **T05** — Comando gerado: flags `--paginate`, `--max-pages`,
  `--max-items` só em operação paginável, com o nome alternativo em
  colisão (`openapi-<nome>`, depois `-2`...); ocultas e recusando em
  operação não paginável; `execute` com paginação (`--dry-run`, saída,
  código, falha na primeira página como hoje); linha `Paginável:` e
  bloco das flags na ajuda. Verifica: ajuda com `Paginável: sim` e os
  tetos, e `Paginável: não` na outra; sem `--paginate`, uma requisição e
  saída de hoje; `--paginate` em GET não paginável → erro "não é
  paginável", contador 0; parâmetro `paginate`/`max-pages` e campo
  `max-items` mantêm a flag e a paginação usa o alternativo, igual em
  duas montagens; `--max-pages 2` e `--max-items 3` mudam o teto, `0` ou
  sem `--paginate` → erro sem enviar; `--dry-run --paginate` → uma
  requisição mostrada, a linha "seguiria" e contador 0; stdout
  `json.Valid` em sucesso, teto (código 0) e erro no meio (código ≠ 0,
  stderr com a página e o motivo); 404 e rede na primeira página com e
  sem a flag → mesma saída; corpo acima de `MaxBody` e prazo pelo gerado.
  · _(SPEC-005-02, SPEC-005-03, SPEC-005-04, SPEC-005-07, SPEC-005-09,
  SPEC-005-18, SPEC-005-19, SPEC-005-22, SPEC-005-25, SPEC-005-27,
  SPEC-005-28, SPEC-005-31)_
- [x] **T06** — `call` com as três flags e o mesmo `execute`; `show` com
  a linha `Paginável:` (com e sem registro); `usageText` do `call`.
  Verifica: `call --paginate` segue as páginas; em POST e em GET não
  paginável recusa sem requisição; `show` diz `sim`/`não`; corpo acima de
  `MaxBody` pelo `call`; `TestSemArgumentosMostraAjuda` verde. ·
  _(SPEC-005-02, SPEC-005-05, SPEC-005-28)_

### Tool (`internal/mcpserver`)

- [x] **T07** — Propriedade booleana de paginação (nome sem colisão),
  linha `Paginável:` na descrição, `Instructions` do servidor (teto de
  256 KiB, 30 s, 10 MiB, o que a ausência da linha quer dizer), chave
  `paginate` em tool não paginável recusada como "não é paginável",
  `invoke.WithContext(r, ctx)` em toda chamada, paginação com
  `ToolLimits`, teto de 256 KiB sem paginar (erro com status e tamanho).
  Verifica: schema da tool paginável com o booleano e descrição com os
  tetos; não paginável sem ele, e `{"paginate":true}` → erro sem
  requisição; ausente ou `false` → resultado da SPEC-004; resultado
  paginado com as linhas do resumo e a lista; erro no meio → `IsError`
  com os itens e o motivo, e chamada seguinte atendida; falha na página 1
  igual a sem paginar; corte por 256 KiB com continuação; corpo acima de
  256 KiB sem paginar → `IsError` com `HTTP 200` e o tamanho; resposta
  acima de `MaxBody` → erro e chamada seguinte atendida; prazo pela tool;
  cancelamento pelo cliente com servidor que segura a resposta → conexão
  HTTP fecha em menos de 1 s, sem página seguinte; fechar a sessão com
  chamada em andamento → idem; duas chamadas simultâneas, uma cancelada,
  a outra termina bem (`-race`). Se o SDK não cancelar como o plano lê,
  parar e levar à sessão principal. · _(SPEC-005-02, SPEC-005-03,
  SPEC-005-06, SPEC-005-07, SPEC-005-18, SPEC-005-23, SPEC-005-26,
  SPEC-005-27, SPEC-005-28, SPEC-005-29, SPEC-005-30, SPEC-005-31,
  SPEC-005-32, SPEC-005-33, SPEC-005-34)_

### Equivalência, sigilo e documentação

- [x] **T08** — Equivalência em `cmd/paginacao_test.go`: o mesmo
  `httptest` de 3 páginas grava as requisições do comando gerado, do
  `call` e da tool com os mesmos valores (`perPage`, filtro, `page`
  inicial). Verifica: mesma sequência de método, URL e headers (exceto os
  que o cliente HTTP põe sozinho, listados no teste) e listas iguais; a
  primeira requisição igual à da chamada sem paginar. · _(SPEC-005-08,
  SPEC-005-10)_
- [x] **T09** — Credencial e sigilo por página: sentinelas no chaveiro
  (mock), na variável e no `gh` (`GH_ENTERPRISE_TOKEN`). Verifica:
  `Bearer` em todas as páginas da origem presa; credencial não anexada na
  primeira (origem diferente) também não nas outras; redirect de uma
  página para outra origem recusado; `next` para outro host, outra porta
  e `https`→`http`: o outro servidor recebe 0 requisições e nenhum
  sentinela; host conhecido do `gh` sem credencial da API → regra do PR
  #7 em cada página; servidor que ecoa o token no `next` e no corpo de
  erro: stdout, stderr e resultado da tool sem nenhum sentinela. ·
  _(SPEC-005-14, SPEC-005-15, SPEC-005-16, SPEC-005-17)_
- [x] **T10** — `README.md`: paginação (quando a operação é paginável,
  `--paginate`, `--max-pages`, `--max-items`, nome alternativo em
  colisão, entrada da tool, forma da lista, resumo, continuação, link
  fora da origem), tetos de 10 MiB e 30 s em toda chamada, 256 KiB da
  tool. Verifica: leitura do `revisor` contra a ajuda e as
  `Instructions`. · _(SPEC-005-18, SPEC-005-29)_
  Escrito; falta a leitura do `revisor`.

### Ponta a ponta e compatibilidade

- [~] **T11** — `TestPaginacaoNoMealie` em `e2e/paginacao_test.go`
  (plano, parte 6): loga o `next` redigido; 7 receitas
  `teste-gh-openapi-pag-<aleatório>-N` apagadas no `t.Cleanup`; `total`
  com o filtro; com `perPage=2`, gerado, `call` e tool → listas iguais,
  com as 7 e do tamanho do `total`; `--max-pages 2` → código 0, 4 itens,
  teto e `page=3` no stderr; `--dry-run --paginate`; toda saída por
  `redact`. Usa a completação do D1 (o `next` vem sem `/api`). Verifica: job
  `e2e` verde no PR. · _(SPEC-005-01, SPEC-005-35, SPEC-005-36,
  SPEC-005-37)_
  Escrito; `go vet -tags e2e ./e2e` verde; não rodado (sem Mealie nem
  docker nesta etapa). Falta o job `e2e` do PR.
- [~] **T12** — Compatibilidade e log: suíte inteira com `-race` em
  `invoke`, `mcpserver` e `cmd`; testes que já existiam sem mudança, salvo
  ajuda e descrição de tool (listar no PR); `git diff main -- go.mod
  go.sum` vazio; o `verificador` lê o log do job `e2e` e confirma que o
  token não aparece (só `***`). Verifica: `make vet test build`, `go vet
  -tags e2e ./e2e`, jobs `test` e `e2e` verdes. · _(SPEC-005-37,
  SPEC-005-38)_
  Local feito: `make vet test build`, `go test -race ./...`, `go vet
  -tags e2e ./e2e`, `gofmt -l` vazio, `go mod tidy -diff` vazio, `go.mod`
  e `go.sum` sem diff; testes antigos sem mudança (nenhum `_test.go`
  existente alterado). Mudam sem pedido: a ajuda dos comandos gerados
  (linha `Paginável:` e a linha de 30 s e 10 MiB), o `show` (linha
  `Paginável:`), o uso do `call` e a descrição das tools pagináveis; o
  servidor MCP ganha `Instructions`. Faltam os jobs do PR e a leitura do
  log do `e2e` pelo `verificador`.
- [ ] **T13** — Manual (`testador-real`) no Mealie de teste, plano parte
  7, passos 2 a 6: só dados `teste-gh-openapi-`, admin padrão liberado,
  nenhum container ou volume, token nunca impresso, chaveiro isolado.
  CLI (`--paginate`, teto e continuação seguida à mão, `--dry-run`,
  `call`, `jq`), Ctrl-C no meio, cliente MCP real com `paginate`.
  Verifica: comentário `**[testador-real]**` na issue com comandos,
  contagens, resumo e o que não foi verificado. · _(SPEC-005-22,
  SPEC-005-23, SPEC-005-35)_

## Verificação final

Executada após a última tarefa, antes de declarar a spec implementada:

- [ ] Todo critério de aceitação da spec foi exercitado: unit 01 a 34 e
      38; e2e 35 a 37
- [ ] Manual (T13) feito pelo `testador-real`
- [ ] Itens da issue #10 fechados por esta fatia marcados na issue
- [x] `status` e `verificacao` da spec atualizados para o valor real
      (`parcial`, `automatizada`; muda depois do e2e e do manual)
- [x] `implementado_por` lista os arquivos que de fato a realizam
- [ ] Seção "Notas de estado" da spec preenchida com o que foi e o que
      não foi exercitado (incl. `next` real do Mealie, NetBox só em
      fixture, `Link` só em fixture, Ctrl-C só observado)
- [x] Índice de `docs/specs/README.md` atualizado
