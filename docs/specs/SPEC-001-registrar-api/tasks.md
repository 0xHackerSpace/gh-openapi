---
spec: SPEC-001
criado_em: 2026-12-05
atualizado_em: 2026-12-21
---

# Tarefas — SPEC-001

Passos executáveis derivados do `plan.md`, em ordem de execução. Cada
tarefa é pequena o bastante para ser concluída e verificada isoladamente.
Cada uma traz o próprio teste; "verifica" diz o que tem de passar antes de
marcar `[x]`. Todo teste de `cmd` e `registry` usa `GH_CONFIG_DIR` em
`t.TempDir()` e specs servidas por `httptest`.

## Convenções

- `[ ]` pendente · `[x]` concluída · `[~]` em andamento · `[!]` bloqueada
- Toda tarefa referencia o(s) critério(s) que ajuda a satisfazer
- Tarefa bloqueada declara o que a desbloqueia

## Divisão em PRs

Padrão: **um PR** para a fatia, porque o squash é de um commit por fatia
(`CLAUDE.md`). Se a sessão principal preferir revisar em partes, o corte
natural é:

- **PR 1, abrir 3.1** (T01–T07): só `internal/spec`, `cmd/show.go`,
  `go.mod` e `testdata/`. Entrega 01 a 05 pelo uso direto, sem registro.
  Revisão: `revisor`, `verificador`, `especialista-openapi`; `seguranca`
  por causa da leitura remota (T05).
- **PR 2, registro** (T08–T21): `internal/registry`, `cmd/api.go`, `Resolve`
  nos comandos e e2e. Revisão: os mesmos, com `seguranca` obrigatório.

Dois PRs dão dois commits na `main` para a fatia: confirmar com a sessão
principal antes de dividir.

## Tarefas

### Abrir OpenAPI 3.1 (`internal/spec`)

- [x] **T01** — Subir `github.com/getkin/kin-openapi` para v0.153.0
  (`go get` + `go mod tidy`); nenhuma dependência direta nova. Verifica:
  `make vet test build` passa sem mudar asserção dos testes atuais; o diff
  de `go.mod` só tem a troca e as indiretas listadas em Conformidade do
  plano. · _(SPEC-001-01, SPEC-001-02, SPEC-001-04)_
- [x] **T02** — Criar `testdata/openapi31.yaml`: `openapi: 3.1.0`, sem
  `servers`, um `exclusiveMinimum` numérico, um parâmetro
  `type: [string, "null"]`, um com `anyOf: [{type: string}, {type: "null"}]`
  e um exemplo inválido. Verifica: `list`, `show` e `call --dry-run
  --server http://x` sobre ele passam em teste de `cmd`. ·
  _(SPEC-001-01, SPEC-001-03, SPEC-001-32)_
- [x] **T03** — Checagem de versão depois do carregamento: aceitar só
  `3.0` e `3.1`; para Swagger 2.0 (campo `swagger` em `doc.Extensions`) e
  outras (3.2), erro que nomeia a versão. Verifica: teste em
  `internal/spec/spec_test.go` com specs inline de 2.0 e 3.2.0; o erro
  contém a versão e não contém `goroutine`/`panic`. · _(SPEC-001-05)_
- [x] **T04** — `spec.TypeName(*openapi3.SchemaRef) string` (junta
  `Type.Slice()` com `|`; se vazio, `anyOf`/`oneOf` recursivo) e uso em
  `cmd/show.go`. Verifica: teste de tabela de `TypeName`; `show` sobre
  `testdata/openapi31.yaml` mostra `string|null` nos dois parâmetros. ·
  _(SPEC-001-03)_
- [x] **T05** — Leitor com política de origem: `ReadFromURIFunc` próprio
  sobre `ReadFromURIs(ReadFromHTTP(cliente), ReadFromFile)`, sem
  `DefaultReadFromURI`; cliente HTTP com timeout de 30 s, sem header de
  autenticação, `CheckRedirect` só para a mesma origem. Remota: só mesma
  origem (esquema, host, porta). Local: só sob a pasta da spec, nunca
  `http(s)`. Erro `referência externa recusada: <url> (fora da origem
  <origem>)`. Verifica: testes com `httptest` e `t.TempDir()` para
  `file:///`, caminho absoluto, outro host (recusados, com a referência na
  mensagem e arquivo sentinela não lido), mesma origem e mesma pasta
  (aceitos), `../fora.yaml` (recusado); o servidor confere que nenhuma
  requisição chega com `Authorization`. Decisão do Ian: opção A, a
  política fica dentro de `spec.Load` (vale em todo uso). · _(SPEC-001-12, SPEC-001-24, SPEC-001-26,
  SPEC-001-29)_
- [x] **T06** — Instantâneo: a leitura devolve os bytes originais da raiz
  quando nenhuma referência externa foi lida, ou `InternalizeRefs` +
  `json.Marshal` quando houve; função para abrir o instantâneo com
  `LoadFromData` e refs externas proibidas. Verifica: teste em que a spec
  com `$ref` na mesma pasta é lida, o arquivo referenciado é apagado e o
  instantâneo abre com o mesmo número de operações; um instantâneo com
  `$ref` externo é recusado sem ler disco nem rede. Depende de T05. ·
  _(SPEC-001-17, SPEC-001-29)_
- [x] **T07** — Avisos de validação: `Validate(ctx, EnableMultiError())`
  vira lista de avisos (primeira linha de cada erro, no máximo 5 mais o
  total); nunca impede a leitura. Só chamada por `api add/refresh`.
  Verifica: teste com `testdata/openapi31.yaml` devolve ao menos um aviso;
  spec com 7 desvios devolve 5 e o total 7. · _(SPEC-001-32)_

### Registro (`internal/registry`)

- [x] **T08** — `Entry` (campos do plano, sem credencial) e armazenamento
  em `<config.ConfigDir()>/openapi/apis/<nome>.json`: pasta `0700`,
  arquivo `0600`, gravação por temporário + `os.Rename`; `Get`, `List`,
  `Remove`, `Save`. Verifica: teste de ida e volta; permissões; falha
  simulada antes do `rename` não deixa arquivo final nem altera o
  anterior; `t.Chdir` para outra pasta e `Get` devolve a mesma entrada. ·
  _(SPEC-001-07, SPEC-001-11, SPEC-001-12)_
- [x] **T09** — `ValidName`: `^[a-z][a-z0-9-]*$` e reservados `list`,
  `show`, `call`, `help`, `api`; a mensagem mostra o formato. Verifica:
  teste de tabela do plano (aceitos e recusados). · _(SPEC-001-08,
  SPEC-001-09)_
- [x] **T10** — Regras de origem e base: recusar URL com `User` antes de
  ler; base por `--server`, primeiro `servers` absoluto, `servers` relativo
  resolvido contra a origem, ou esquema+host+porta da origem; origem em
  arquivo sem base absoluta e sem `--server` dá erro; função que diz se a
  origem é `http://` (para o aviso). Verifica: teste de tabela dos cinco
  casos de base; URL com credencial recusada sem requisição ao `httptest`. ·
  _(SPEC-001-12, SPEC-001-25, SPEC-001-28)_
- [x] **T11** — `Prepare(nome, origem, server)`: valida nome e origem, lê
  com o leitor de T05, monta a `Entry` com instantâneo e metadados, e
  devolve os avisos; não grava. Verifica: teste com `httptest` confere
  todos os campos; arquivo ausente, servidor fechado, 404 e YAML inválido
  dão erro com motivo e a pasta de registros fica vazia. ·
  _(SPEC-001-06, SPEC-001-07, SPEC-001-21)_
- [x] **T12** — `Resolve(arg) (doc, base, *Entry, error)` na ordem do plano:
  nome válido registrado; URL `http(s)://`; arquivo existente; nome válido
  sem registro dá "API `x` não está registrada; veja `gh openapi api
  list`"; o resto, o erro de leitura atual. Registro abre pelo
  instantâneo (T06). Verifica: teste de cada ramo; arquivo e registro com o
  mesmo nome resolvem para o registro, `./nome` para o arquivo; registro
  aberto com o servidor de origem fechado. · _(SPEC-001-13, SPEC-001-15,
  SPEC-001-16, SPEC-001-17, SPEC-001-31)_

### CLI (`cmd`)

- [x] **T13** — Isolar os testes atuais de `cmd`: `TestMain` ou helper que
  define `GH_CONFIG_DIR` temporário. Verifica: `go test ./cmd` passa com um
  registro qualquer presente no diretório real do usuário. · _(SPEC-001-04,
  SPEC-001-15)_
- [x] **T14** — `list`, `show` e `call` trocam `spec.Load` por
  `registry.Resolve`; em `call` a base é `--server`, senão a do registro,
  senão `servers[0]` como hoje. Verifica, em `cmd/api_test.go`: saída igual
  por nome e por caminho (13); `call --dry-run` por nome de spec sem
  `servers` começa pela origem (14); testes atuais passam (15); nome não
  registrado dá o erro de 16; servidor fechado depois do registro e o nome
  funciona (17); `servers` remoto muda e o `call` pelo nome segue com a
  base antiga (23); `--server` muda só a chamada e o arquivo do registro
  fica igual (30); arquivo e registro de mesmo nome (31). Depende de T12,
  T13. · _(SPEC-001-13, SPEC-001-14, SPEC-001-15, SPEC-001-16,
  SPEC-001-17, SPEC-001-23, SPEC-001-30, SPEC-001-31)_
- [x] **T15** — `cmd/api.go` com `api add <nome> <origem> [--server URL]
  [--force]`, `api list`, `api show <nome>`, `api remove <nome>`; caso
  `api` em `Run`; ajuda descreve o registro. `add` mostra os campos de 06,
  o aviso de `http://` e os avisos de validação. Verifica: `add` mostra e
  grava todos os campos (06); falhas de origem não criam nem alteram
  registro, inclusive com `--force` sobre registro existente (07); nome
  existente sem `--force` não muda o arquivo, com `--force` muda (10);
  registro usado depois de `t.Chdir` (11); com `GH_TOKEN` e
  `GH_ENTERPRISE_TOKEN` falsos, nem o arquivo nem as saídas e erros de
  `add/list/show/remove` contêm o token (12, 26); `api list` com dois
  registros mostra nome, título, origem e base (18); `api show` mostra os
  campos de 06 e a data (19); `remove a` faz `list/show/call a` darem o
  erro de 16 e `b` segue (20); aviso de `http://` em `add` e `show`, sem
  aviso em `https://` e arquivo (25); `add` de `testdata/openapi31.yaml`
  com `--server` mostra avisos e grava (32); `help` cita `api` e `api xyz`
  dá erro de uso (33). · _(SPEC-001-06, SPEC-001-07, SPEC-001-10,
  SPEC-001-11, SPEC-001-12, SPEC-001-18, SPEC-001-19, SPEC-001-20,
  SPEC-001-25, SPEC-001-26, SPEC-001-32, SPEC-001-33)_
- [x] **T16** — `api refresh <nome> [--yes]`: `Prepare` com a origem (e a
  base, se `base_from` for `informado`); mostra antes/depois de base,
  operações e versão da API; host da base mudou exige `--yes` ou `s/N` com
  stdin e stdout em terminal (`term` do `go-gh`); sem isso recusa e não
  grava. Verifica: mudança de operações e versão aparece na saída e é
  gravada (21); servidor fechado ou 500 deixa o arquivo igual (21); host
  mudado sem `--yes` em teste (sem terminal) recusa e o arquivo fica igual,
  com `--yes` grava (22, 23); saída sem o token falso (26); avisos de
  validação mostrados (32). · _(SPEC-001-21, SPEC-001-22, SPEC-001-23,
  SPEC-001-26, SPEC-001-32, SPEC-001-33)_
- [x] **T17** — Teste de uso direto com `$ref` externo fora da origem
  (`list <URL httptest>` cuja spec aponta para outro `httptest`). Decisão
  do Ian: opção A, espera recusa com a mensagem de T05. · _(SPEC-001-15, SPEC-001-24)_

### Ponta a ponta e fechamento

- [x] **T18** — `e2e/mealie_test.go`, com `GH_CONFIG_DIR` em `t.TempDir()`:
  `api add mealie $MEALIE_URL/openapi.json`; `list mealie` com 288 linhas e
  igual a `list $MEALIE_URL/openapi.json`; `call mealie
  get_app_info_api_app_about_get --dry-run` começa por `GET
  $MEALIE_URL/api/app/about`; `show` em cada operação sem erro e
  `spec.TypeName` não vazio para todo parâmetro com schema; cópia da spec
  baixada para `t.TempDir()` abre em `list`, `show` e `call --dry-run
  --server $MEALIE_URL`. O teste atual com `mealie-min.yaml` fica.
  Verifica: job `e2e` do CI verde no PR. Rodou no CI contra o Mealie
  `v3.32.0` no commit `c07758d` (informado pela sessão principal); o CI dos
  commits seguintes fica para a conferência final. Rodado localmente contra a spec `nightly` de `demo.mealie.io` servida
  por `http.server`: passa (288 operações, nenhum tipo vazio). · _(SPEC-001-01, SPEC-001-02,
  SPEC-001-03, SPEC-001-13, SPEC-001-14, SPEC-001-27)_
- [~] **T19** — Conferências manuais, com o resultado registrado no PR:
  `gh openapi list` sobre a descrição 3.0 da API REST do GitHub (abre e
  lista); `api refresh` com mudança de host num terminal real (pergunta
  `s/N`, `N` não grava, `s` grava). · _(SPEC-001-04, SPEC-001-22)_
  **Parcial:** falta o `s/N` num terminal real, que um agente não opera.
  Feito pelo `implementador` em 2026-12-05, falta registrar no PR: a
  descrição da API do GitHub (14 MB, baixada do `main`) abre e lista 1.288
  operações; a pergunta `s/N` foi exercitada num pseudo-terminal (`script`),
  com `N` sem gravar e `s` gravando, não num terminal operado por pessoa.
- [x] **T20** — `make vet test build` limpos; ajuda e `README.md` citam
  `api` (a `documentacao` pode assumir o README). Verifica: comandos verdes
  no CI. · _(SPEC-001-33)_

## Cobertura

| Critério | Tarefas |
|---|---|
| SPEC-001-01 | T01, T02, T18 |
| SPEC-001-02 | T01, T18 |
| SPEC-001-03 | T02, T04, T18 |
| SPEC-001-04 | T01, T13, T19 |
| SPEC-001-05 | T03 |
| SPEC-001-06 | T11, T15 |
| SPEC-001-07 | T08, T11, T15 |
| SPEC-001-08 | T09 |
| SPEC-001-09 | T09 |
| SPEC-001-10 | T15 |
| SPEC-001-11 | T08, T15 |
| SPEC-001-12 | T05, T08, T10, T15 |
| SPEC-001-13 | T12, T14, T18 |
| SPEC-001-14 | T14, T18 |
| SPEC-001-15 | T12, T13, T14, T17 |
| SPEC-001-16 | T12, T14 |
| SPEC-001-17 | T06, T12, T14 |
| SPEC-001-18 | T15 |
| SPEC-001-19 | T15 |
| SPEC-001-20 | T15 |
| SPEC-001-21 | T11, T16 |
| SPEC-001-22 | T16, T19 |
| SPEC-001-23 | T14, T16 |
| SPEC-001-24 | T05, T17 |
| SPEC-001-25 | T10, T15 |
| SPEC-001-26 | T05, T15, T16 |
| SPEC-001-27 | T18 |
| SPEC-001-28 | T10 |
| SPEC-001-29 | T05, T06 |
| SPEC-001-30 | T14 |
| SPEC-001-31 | T12, T14 |
| SPEC-001-32 | T02, T07, T15, T16 |
| SPEC-001-33 | T15, T16, T20 |

## Verificação final

Executada após a última tarefa, antes de declarar a spec implementada:

- [x] Todo critério de aceitação da spec foi exercitado (SPEC-001-22 em
      terminal só por pseudo-terminal; ver Notas de estado)
- [x] `status` e `verificacao` da spec atualizados para o valor real
- [x] `implementado_por` lista os arquivos que de fato a realizam
- [x] Seção "Notas de estado" da spec preenchida com o que foi e o que
      não foi exercitado (incluir T19 manual e a spec do Mealie exata)
- [x] Índice de `docs/specs/README.md` atualizado

---

# Tarefas — `servers` do caminho ou da operação (issue #6)

Derivadas da seção de mesmo nome no `plan.md`. Só começam depois que o Ian
aprovar o plano. Um PR só, que referencia a issue #6. A numeração começa em
T22, porque a divisão em PRs acima cita T21, que não existe.

## Tarefas

- [x] **T22** — `internal/spec/server.go` com `ServerURL` e `NoUser`, vindos de
  `expand` e `noUser` do `registry`; `baseFor` passa a usá-los e acrescenta a
  dica `; provide --server`. Verifica: `TestBaseFor` e
  `TestBaseForItensQueNaoServem` passam sem mudança; em `server_test.go`,
  variável com default, sem default e com default vazio, porta inválida, item
  vazio, item nulo sem pânico, e senha sentinela (também com `/`, `?` e `#`)
  fora de toda mensagem. · _(SPEC-001-46, SPEC-001-47, SPEC-001-49)_
- [x] **T23** — `internal/invoke/server.go` com `Address` e `ServerError`;
  comentário de `Prepare` atualizado. Verifica: tabela em `server_test.go` com
  os casos que o plano lista para cada critério; o caso `getOutro` de
  `auth_test.go` passa a chamar `Address`, espera a recusa e confere que o
  servidor de teste não recebeu nada. Depende de T22. · _(SPEC-001-34,
  SPEC-001-35, SPEC-001-36, SPEC-001-37, SPEC-001-38, SPEC-001-39,
  SPEC-001-43, SPEC-001-44, SPEC-001-45, SPEC-001-46, SPEC-001-47,
  SPEC-001-48, SPEC-001-49)_
- [x] **T24** — `call` e comando gerado usam `Address`; no gerado, antes de
  `g.body`. Verifica, em `cmd/servers_test.go`: URL do `--dry-run` e do envio;
  mesma recusa com e sem `--dry-run`; recusa com login, sem login e com
  `security: []`, sem requisição em nenhum servidor; `--server` na mesma origem
  e em outra, com o registro intacto; `api add --server` com a raiz em outra
  origem; `call` por arquivo e por URL, com e sem base; recusa sem pedido de
  renovação ao provedor, sem abrir arquivo de upload e sem perguntar no DELETE;
  na mesma origem, credencial, `--paginate` e upload chegam em `/v2`. Depende de
  T23. · _(SPEC-001-35, SPEC-001-37, SPEC-001-39, SPEC-001-40, SPEC-001-43,
  SPEC-001-53, SPEC-001-54)_
- [x] **T25** — Linha `Server:` em `show` e na ajuda do comando gerado, por um
  auxiliar só. Verifica: endereço que vale, recusa e operação sem `servers`
  (saída igual à de antes), sempre sem erro; `show` por arquivo sem base mostra
  o declarado, o motivo e `--server`; por nome e por spec com a mesma base, a
  mesma linha. Depende de T23. · _(SPEC-001-52)_
- [x] **T26** — `mcpserver.New` calcula o endereço por tool; descrição e handler
  usam o resultado; dica própria do MCP. Verifica: mesma quantidade de tools;
  descrição só muda na tool recusável; erro com as duas saídas, sem chamar
  `Auth` nem abrir arquivo; outra tool responde em seguida; comando gerado,
  `call` e tool dão a mesma URL ou recusam os três, também sem `servers`
  próprio. Depende de T24. · _(SPEC-001-50, SPEC-001-51, SPEC-001-54)_
- [x] **T27** — Testes de registro e instantâneo, sem código novo esperado.
  Verifica: `servers` de caminho e de operação iguais depois de `Read` e
  `LoadSnapshot` com `$ref` externo de schema, path item por `$ref` interno e
  externo e `servers` ao lado do `$ref`; API gravada antes da mudança, com a
  origem fora do ar, usa o endereço declarado; `servers` de operação não muda a
  base, não salva registro sem base e não faz `api refresh` perguntar nem
  apagar a credencial. Se algum caso falhar, a tarefa volta ao `arquiteto`.
  Depende de T24. · _(SPEC-001-34, SPEC-001-41, SPEC-001-42)_
- [x] **T28** — Textos: `usageText`, `fixedFlagsHelp`, `mcpHelp` e os seis
  pares de documentação listados no plano, em inglês e pt-BR. Verifica: teste
  de que `gh openapi help` e `gh openapi mcp --help` citam a regra; leitura dos
  pares lado a lado. Depende de T24 a T26. · _(SPEC-001-38, SPEC-001-39,
  SPEC-001-51, SPEC-001-52)_
- [ ] **T29** — Fechamento: `make vet test build` limpos; revisão de `revisor`,
  `verificador`, `seguranca` e `especialista-openapi`; `spec.md` com `status`,
  `implementado_por` e Notas de estado; tirar "ainda não implementada" das
  emendas em SPEC-001-14, SPEC-003 e SPEC-007; índice. Verifica: CI verde e as
  quatro aprovações no PR. Depende de todas. · _(SPEC-001-34 a SPEC-001-54)_

## Cobertura

| Critério | Tarefas |
|---|---|
| SPEC-001-34 | T23, T27 |
| SPEC-001-35 | T23, T24 |
| SPEC-001-36 | T23 |
| SPEC-001-37 | T23, T24 |
| SPEC-001-38 | T23, T28 |
| SPEC-001-39 | T23, T24, T28 |
| SPEC-001-40 | T24 |
| SPEC-001-41 | T27 |
| SPEC-001-42 | T27 |
| SPEC-001-43 | T23, T24 |
| SPEC-001-44 | T23 |
| SPEC-001-45 | T23 |
| SPEC-001-46 | T22, T23 |
| SPEC-001-47 | T22, T23 |
| SPEC-001-48 | T23 |
| SPEC-001-49 | T22, T23 |
| SPEC-001-50 | T26 |
| SPEC-001-51 | T26, T28 |
| SPEC-001-52 | T25, T28 |
| SPEC-001-53 | T24 |
| SPEC-001-54 | T24, T26 |

## Verificação final

- [ ] Todo critério de SPEC-001-34 a 54 foi exercitado
- [ ] `status` e `verificacao` da spec atualizados para o valor real
- [ ] `implementado_por` inclui os arquivos novos
- [ ] Notas de estado dizem o que foi e o que não foi exercitado
- [ ] Índice de `docs/specs/README.md` atualizado
