---
spec: SPEC-004
criado_em: 2026-12-08
atualizado_em: 2026-12-08
---

# Tarefas — SPEC-004

Passos executáveis derivados do `plan.md`, em ordem de execução. Cada
tarefa é pequena o bastante para ser concluída e verificada isoladamente.
Cada uma traz o próprio teste; "verifica" diz o que tem de passar antes de
marcar `[x]`. Toda tarefa termina com `make vet test build` verde. Testes
unitários usam `keyring.MockInit()` (nunca o chaveiro do sistema), o
`GH_CONFIG_DIR` temporário do `TestMain`, servidores `httptest` e o
cliente MCP do SDK por transporte em memória; nenhum fala com rede de
fora. Valores de credencial nos testes são sentinelas falsos (ex.:
`SENTINELA-7a1d`), nunca token real.

## Convenções

- `[ ]` pendente · `[x]` concluída · `[~]` em andamento · `[!]` bloqueada
- Toda tarefa referencia o(s) critério(s) que ajuda a satisfazer
- Tarefa bloqueada declara o que a desbloqueia

## Divisão em PRs

**Um PR** para a fatia, fechando a issue da fatia 4 (e marcando na issue
#10 os itens que ela fecha), e **um commit de squash** na `main`
(`feat(SPEC-004): ...`). Dentro do branch, cada tarefa pode ser um commit.

T01 e T02 (mudanças no núcleo de hoje) vêm antes do pacote novo, para o
`revisor` e o `especialista-openapi` as lerem sozinhas. Revisão do PR:
`revisor`, `verificador`, `seguranca` (obrigatório: credencial e rede;
foco em T02, T06, T07, T08, T09, T12 e T13; lista no plano, parte 8) e
`especialista-openapi` (T01: segmento misto; T02: pattern, composição,
query com `null`; T04: conversão de schema 3.0 e 3.1; T10: inteiro
`int64`).

**Decisões do dono** (spec, 1 a 5, 2026-12-08): todas (A/B) como
recomendado. **D1 a D4 do plano:** decididas pelo Ian em 2026-12-08, todas
A (ver o plano): D1 propriedades planas (T04); D2 `mcp mcp` serve o
registro antigo (T09); D3 login em pty com chaveiro isolado, sem túnel SSH
(T17); D4 aceitar a omissão de `readOnlyHint` falso (T05; a v1.9.1 não
omite, então o critério 15 fica como está).

## Tarefas

### Núcleo de hoje

- [x] **T01** — Em `internal/catalog`: (a) `words` em `basicNames` tira
  os `{...}` do segmento e usa o resto normalizado como palavra
  (decisão 4), sem mexer em `isParam`, `isItem`, `shape` e prefixo comum;
  (b) `Entry.Tool` depois dos apelidos, com o encurtamento do plano
  (55 + `_` + 8 hex de `sha256` do nome inteiro) e a conferência de
  unicidade (16 hex no segundo, `shortcut:` comentado). Fixture
  `testdata/mcp.yaml` (parte dela: segmento misto e nome > 64). Verifica:
  `/report-{year}` → `report ...`; `/files/{name}.json` → `files json ...`;
  `{id}` sozinho sem palavra; todos os testes de nome de hoje sem mudança;
  nome de 80 caracteres → 64, só `[a-z0-9_]`, igual em duas montagens com
  operações em outra ordem, e distinto de outro nome longo com os mesmos
  55 primeiros caracteres; comando gerado com o nome inteiro; apelido
  longo também encurta. · _(SPEC-004-09, SPEC-004-10, SPEC-004-28,
  SPEC-004-29)_
- [x] **T02** — Em `internal/invoke`: avisos por chamada (`Warn` global
  sai; `Warnings(req)` e `ValidationError.Warnings`; aviso de origem e de
  `http` de `auth.go` na lista da chamada); varredura dos patterns dos
  schemas usados pela chamada (parâmetros informados e corpo, com
  composição, `items`, `properties`, guarda de ciclo), independente do
  cache da kin-openapi; `readOnlyMissing` descendo por `allOf`, `anyOf`,
  `oneOf`; query `["array","null"]` (teste primeiro, depois a correção do
  plano, com `shortcut:`). Ajustar os dois testes que trocam `Warn` para
  ler `Warnings`. Verifica: mesma operação com pattern não RE2 preparada
  duas vezes no mesmo processo → aviso nas duas, também quando a validação
  recusa outro campo; operação sem o pattern → sem aviso; aviso de origem
  da credencial em `Warnings`; `readOnly` obrigatório sob cada composição
  omitido → envia, obrigatório comum sob composição omitido → recusa;
  `tagIds` com dois valores aceito, valor fora do `items` recusado; testes
  de hoje verdes com `-race`. · _(SPEC-004-21, SPEC-004-27, SPEC-004-31,
  SPEC-004-32)_

### Servidor MCP (`internal/mcpserver`)

- [x] **T03** — Adicionar `github.com/modelcontextprotocol/go-sdk`
  (estável mais recente; v1.9.0 é a do cache local) e conferir, num teste
  pequeno em `internal/mcpserver`, a API de baixo nível: `AddTool` com
  schema `json.RawMessage`, handler recebe `Arguments` crus, o SDK **não**
  valida os argumentos contra o schema, `NewInMemoryTransports`, o JSON da
  lista de tools com `ToolAnnotations` (`readOnlyHint` falso aparece ou
  não: D4). Anotar no PR a versão e as indiretas. Se o SDK validar
  argumentos ou recusar schema 2020-12 com `$defs`, parar e levar à sessão
  principal. Verifica: o teste verde; `go.mod` só com o SDK e indiretas;
  revisão do `seguranca` nas indiretas. · _(SPEC-004-01, SPEC-004-15)_
- [x] **T04** — `internal/mcpserver/schema.go` e `nullable` da 3.0 em
  `spec.typeName` (`|null`). Schema de entrada por entrada do catálogo:
  propriedades dos parâmetros (menos `Credential`) com o nome de D1,
  `body` quando o corpo é JSON, `required`, `additionalProperties: false`;
  conversão do schema da spec (`nullable`, `exclusiveMinimum`/`Maximum`
  booleanos, `$ref` → `$defs`, ciclo, palavras só do OpenAPI fora,
  `readOnly` fora do `required`). Fixture `testdata/mcp-30.yaml`.
  Verifica: tipo, `required`, `enum`, descrição de path, query e header;
  `Authorization` de `auth.yaml` ausente; nome com `[` e parâmetro `body`
  com nome alternativo e o original na descrição; `slug` parâmetro e
  `body.slug` juntos; corpo obrigatório em `required`; nenhuma propriedade
  `server`, `header`, `dry_run`, `yes`, `token`; `$ref` cíclico sem laço
  infinito e com `$defs`; 3.0 `nullable` → `["string","null"]`;
  `TypeName` com `string|null`; todo schema gerado é JSON válido e aceito
  pelo SDK. · _(SPEC-004-12, SPEC-004-13, SPEC-004-14, SPEC-004-30)_
- [x] **T05** — `mcpserver.New`: uma tool por entrada, nome `e.Tool`,
  descrição (`METHOD /path`, resumo, descrição, linha de corpo não
  suportado) com `spec.Line`/`spec.Text` (movidas de `cmd`, que passa a
  usá-las por `var line = spec.Line`), anotações da decisão 2 com
  `DestructiveHint` sempre preenchido. Verifica, pelo cliente em memória:
  `len(tools) == len(c.Entries)` em `mcp.yaml`, `nomes.yaml` e
  `auth.yaml`; `recipes_list` e `recipes_exports_get_by_slug` na fixture de
  nomes do Mealie; apelido como nome; ESC e `\r` fora da descrição;
  GET/HEAD/OPTIONS só leitura, PUT/PATCH/DELETE/`bulk-delete`
  destrutivas, POST não; tool de corpo `multipart` obrigatório existe e
  cita o formato. · _(SPEC-004-08, SPEC-004-09, SPEC-004-11, SPEC-004-15,
  SPEC-004-16)_
- [x] **T06** — Handler da tool (parte 4, passos 1 a 8): argumentos crus
  → `invoke.Input` (texto, dígitos de número, booleano, array, `null`
  como ausente, objeto recusado, chave desconhecida recusada), `body` com
  os bytes recebidos, `Auth` a cada chamada, `Prepare`/`Send`, resultado
  `HTTP <status>` + corpo, `IsError` ≥ 400 e em todo erro, avisos no fim,
  `recover`, sem confirmação. Verifica, com `httptest`: obrigatório
  ausente, tipo, `enum`, `maxLength` em parâmetro e corpo → erro com a
  propriedade e a regra e nenhuma requisição; header com `enum` e
  `pattern` e valor sentinela → erro sem o sentinela; 200, 204, 404, 500;
  DELETE enviado sem terminal; corpo `multipart` obrigatório recusado sem
  requisição, GET com corpo não JSON opcional enviado; `{"Authorization":
  "x"}` e `{"server": "..."}` recusados; rede fechada, redirect recusado e
  cada erro acima seguidos de chamada válida atendida; `slug` no caminho e
  no corpo; `9007199254740993` e `9223372036854775807` no corpo e em
  parâmetro chegam com os mesmos dígitos; query array. · _(SPEC-004-07,
  SPEC-004-13, SPEC-004-14, SPEC-004-16, SPEC-004-18, SPEC-004-19,
  SPEC-004-20, SPEC-004-26, SPEC-004-31, SPEC-004-33)_
- [x] **T07** — Concorrência, com `-race`: 20 chamadas simultâneas (de
  goroutines, pelo mesmo cliente em memória) a tools diferentes, metade
  com pattern não RE2, com valores distintos ecoados pelo `httptest`; a
  segunda chamada da mesma tool com pattern no mesmo servidor. Verifica:
  cada resultado com o próprio corpo e só os próprios avisos; aviso
  presente em todas as chamadas que usam o pattern; `go test -race
  ./internal/mcpserver ./internal/invoke` verde. · _(SPEC-004-21,
  SPEC-004-27)_

### CLI (`cmd`)

- [x] **T08** — `cmd/mcp.go`: `gh openapi mcp <api>` e `ServeMCP(ctx,
  api, transport, stderr)` na ordem do plano (parte 5), `Auth` por
  `effective` sob `sync.Mutex`, `StdioTransport`, fim por sinal ou por
  fechamento do cliente, `out` nunca usado. Verifica: cliente em memória
  lista e chama uma tool contra `httptest`; nome não registrado → código
  ≠ 0 e mensagem de SPEC-001-16; `./x.yaml` e `https://...` recusados;
  `out` vazio em todos os casos; sobre um par de pipes, cada linha escrita
  pelo servidor é JSON-RPC válido, também com apelido recusado e pattern
  não RE2 (avisos só no `stderr` capturado); origem `httptest` com
  contador: zero requisições ao subir e listar; depois de `api refresh` e
  de mudar os apelidos, servidor novo mostra a mudança. · _(SPEC-004-01,
  SPEC-004-02, SPEC-004-03, SPEC-004-06)_
- [x] **T09** — Nome reservado: `registry.ValidNewName` com `mcp`;
  `api add` usa; `case "mcp"` em `Run`; avisos em `api list`, `api show` e
  em `gh openapi mcp <não registrado>` quando existe registro `mcp`;
  `gh openapi mcp mcp` conforme D2. Verifica: `api add mcp ...` recusado
  sem gravar; registro `mcp` plantado direto no diretório de config segue
  em `list mcp`, `show mcp ...`, `call mcp ... --dry-run`, `api show mcp`,
  `api remove mcp`, com aviso; `gh openapi mcp recipes list` com esse
  registro → erro e aviso para renomear; `ValidName("mcp")` nil; testes de
  `list`, `show`, `call`, `help`, `api` reservados sem mudança. ·
  _(SPEC-004-04)_
- [x] **T10** — CLI ligada às mudanças do núcleo: `Tool MCP: <nome>` (e
  `(encurtado de ...)`) em `commandHelp` e `showCommand`; `execute`
  imprime os avisos da chamada no `stderr`, sem o `init` com `seen`;
  `buildBody` com `json.RawMessage`. Verifica: `show` e `--help` com a
  linha; dois `cmd.Run` seguidos (gerado e `call`) com pattern não RE2 →
  aviso nos dois; `call -f n=9007199254740993`, gerado `--n` e `-f`, e
  parâmetro de query com o mesmo número chegam com os mesmos dígitos, e
  `9223372036854775807` com `format: int64` (se a validação recusar,
  registrar e levar ao `especialista-openapi`, ver Riscos do plano);
  `mcp-30.yaml`: flag de escalar `nullable`, `--campo null` aceito,
  `string|null` na ajuda e no `show`; `tagIds` por flag repetida e por
  `call -p`. Registrar na tarefa os testes antigos que mudarem. ·
  _(SPEC-004-27, SPEC-004-28, SPEC-004-30, SPEC-004-31, SPEC-004-33)_
- [x] **T11** — Equivalência gerado × tool em `cmd/mcp_test.go`: o mesmo
  `httptest` grava a requisição do comando gerado e da tool com os mesmos
  valores (path, query repetida, header, corpo). Verifica: método, URL e
  headers iguais (exceto os que o cliente HTTP põe sozinho, se diferirem,
  listados no teste), corpo igual como JSON. · _(SPEC-004-17)_
- [x] **T12** — Credencial pelo servidor, com `MockInit` e variável:
  login → `Bearer`; variável → idem; origem presa diferente da base →
  sem credencial e aviso no resultado; `security: []` → sem; redirect para
  outra origem recusado; host conhecido do `gh` sem credencial da API →
  regra do PR #7; login e logout com o servidor no ar valem na chamada
  seguinte; sem credencial, lista as tools e 401 do `httptest` vira
  `IsError` com `HTTP 401` e o corpo. Verifica: os casos acima com `-race`.
  · _(SPEC-004-22, SPEC-004-23, SPEC-004-24)_
- [x] **T13** — Varredura de sigilo: sentinelas distintos no chaveiro
  (mock), na variável e no `gh` (`GH_ENTERPRISE_TOKEN`); JSON da lista de
  tools e de cada resultado (sucesso, validação, header inválido, redirect
  recusado, rede, 401, pânico provocado no handler por teste) e o `stderr`
  capturado sem nenhum sentinela. Verifica: o teste verde; revisão do
  `seguranca`. · _(SPEC-004-25)_
- [x] **T14** — Ajuda e documentação: `usageText` com `gh openapi mcp
  <api>` e o bloco "Servidor MCP" (uma API por processo, stdio, nome com
  `_` e encurtamento, anotações, credencial, `mcp` reservado, exemplo
  `claude mcp add mealie -- gh openapi mcp mealie`); `gh openapi mcp
  --help`; `README.md`. Verifica: `TestSemArgumentosMostraAjuda` e teste
  novo da ajuda do `mcp` verdes; leitura do `revisor`. · _(SPEC-004-05)_

### Ponta a ponta e compatibilidade

- [~] **T15** — `TestMCPNoMealie` em `e2e/mealie_test.go` (plano, parte
  6): API `e2e-mcp`, `GH_CONFIG_DIR` temporário, chaveiro real ou mock
  como em `TestLoginNoMealie`; em processo: 288 tools, anotações de
  `recipes_list`, da de apagar receita, de uma PUT/PATCH e de uma POST,
  nenhuma entrada de credencial; sete receitas, uma entrada de plano por
  dia numa semana fixa futura, consulta da semana com os `recipeId`
  certos, limpeza no `t.Cleanup`; corpo inválido sem mudar a contagem;
  logout com o servidor no ar → 401; amostra de cada verbo da spec pelo
  gerado e pela tool (lista de verbos tirada do catálogo, falha com verbo
  sem amostra); nomes do e2e da SPEC-002 iguais. Processo separado: `go
  build` do binário, `CommandTransport`, variável
  `GH_OPENAPI_TOKEN_E2E_MCP`, `ListTools` e `recipes_list`. Medir e logar
  o tamanho de `tools/list`. Antes, conferir na spec servida o caminho e
  os campos do plano de refeições e as operações de `bulk-*`; se não
  existirem como o plano supõe, parar e levar ao `especialista-openapi` e
  à sessão principal. Toda saída logada passa por `redact`. Verifica: job
  `e2e` verde no PR. · _(SPEC-004-01, SPEC-004-03, SPEC-004-08,
  SPEC-004-09, SPEC-004-15, SPEC-004-23, SPEC-004-24, SPEC-004-29,
  SPEC-004-34, SPEC-004-35, SPEC-004-36, SPEC-004-37, SPEC-004-38)_
  _Escrito em `e2e/mcp_test.go`; `go vet -tags e2e` verde, **não rodado**
  (sem Mealie nem docker nesta etapa): falta o job `e2e` do PR. Caminho e
  campos do plano de refeições e as operações `bulk-*` conferidos no
  código-fonte do Mealie `v3.32.0` (rotas `households/mealplans` com
  `start_date`/`end_date`, corpo `date`/`entryType`/`recipeId`;
  `PUT`/`PATCH /api/recipes` com lista de `RecipeDraft`; `DELETE
  /api/households/shopping/items?ids=`), não na spec servida. Não
  conferido: se o `PUT`/`PATCH /api/recipes` do Mealie acha a receita
  pelo `id` do corpo como o teste supõe._
- [~] **T16** — Compatibilidade e log: suíte completa, com `-race` em
  `invoke`, `mcpserver` e `cmd`; diff nos testes que já existiam limitado
  aos de aviso (`Warn` → `Warnings`) e aos registrados em T10, anotados no
  PR; `git diff main -- go.mod` só com o SDK e indiretas. O `verificador`
  lê o log do job `e2e` e confirma que o token não aparece (só `***`).
  Verifica: `make vet test build`; job `test` e `e2e` verdes. ·
  _(SPEC-004-38, SPEC-004-40)_
  _Local verde: `make vet test build`, `go test -race ./...`, `go vet
  -tags e2e ./e2e`, `gofmt -l`, `go mod tidy -diff`. Testes antigos
  alterados: `invoke/auth_test.go` e `invoke/invoke_test.go` (avisos por
  `Warnings`) e `cmd/api_test.go` (`TestUsoPeloNome`, linha `Tool MCP:`).
  `go.mod`: só o SDK v1.9.1 como direta e indiretas dele. Falta: jobs do
  PR e a leitura do log pelo `verificador`._
- [ ] **T17** — Manual (`testador-real`), no Mealie de teste do firepanda
  (`http://192.168.0.102:9925`, liberado), pela parte 7 do plano: depende
  de D3 (decidida: `api login` num pty, com chaveiro isolado e não o do
  desktop, confirmando o `http` fora de loopback no login; sem túnel
  SSH). Só dados criados por
  ele; nenhum container ou volume; token nunca impresso. Registrar na
  issue: comandos, configuração do cliente sem token, contagem e anotações
  vistas no cliente, as sete entradas pela API e, se o Ian olhar, na tela
  do planejador; o que não foi verificado. Verifica: comentário
  `**[testador-real]**` na issue. · _(SPEC-004-39)_
  _D3 decidida; depende do `testador-real` e do Mealie de teste._

## Verificação final

Executada após a última tarefa, antes de declarar a spec implementada:

- [~] Todo critério de aceitação da spec foi exercitado (tabela de
      cobertura do plano, linha a linha): unit sim (01 a 33, 40); e2e
      escrito, falta rodar no CI (34 a 38)
- [ ] Manual (39) feito pelo `testador-real`, ou registrado como não
      verificado nas Notas de estado
- [ ] Itens da issue #10 fechados por esta fatia marcados na issue
- [x] `status` e `verificacao` da spec atualizados para o valor real
- [x] `implementado_por` lista os arquivos que de fato a realizam
- [x] Seção "Notas de estado" da spec preenchida com o que foi e o que
      não foi exercitado (incl. plano de refeições, segmento misto e nomes
      > 64 no Mealie `v3.32.0`, versão do SDK, paralelismo do SDK)
- [x] Índice de `docs/specs/README.md` atualizado
