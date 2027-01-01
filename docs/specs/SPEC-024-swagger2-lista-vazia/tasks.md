---
spec: SPEC-024
criado_em: 2026-12-31
atualizado_em: 2027-01-01
---

# Tarefas — SPEC-024

Passos executáveis derivados do `plan.md`, em ordem de execução. Cada
tarefa é pequena o bastante para ser concluída e verificada isoladamente.
Começam depois da aprovação do plano pelo Ian.

## Convenções

- `[ ]` pendente · `[x]` concluída · `[~]` em andamento · `[!]` bloqueada
- Toda tarefa referencia o(s) critério(s) que ajuda a satisfazer
- Tarefa bloqueada declara o que a desbloqueia
- Testes de CLI e tool: `GH_CONFIG_DIR` temporário e `keyring.MockInit`
  (helper `isolate`); "na rede" é o que o `httptest.Server` recebeu
  (método, URL, headers e corpo). Sem docker nem `make e2e` local. Sem
  dependência nova

## Tarefas

- [x] **T01** — Caracterizar a leitura em `internal/spec/lista_vazia_test.go`:
  2.0 em YAML e em JSON com `produces: []` e `consumes: []` (em `in: body`)
  na operação chegam não nulos e vazios, e a chave ausente chega nil; a
  fixture `testdata/swagger2-lista-vazia-split/` (criada aqui) registrada e
  reaberta tem `produces: []` e `consumes: []` no instantâneo. Esperado: a
  parte do instantâneo falha para `produces` até T06. Se `[]` chegar nil na
  leitura, parar e voltar à sessão principal (risco do plano) ·
  _(SPEC-024-16)_
- [x] **T02** — Testes de caracterização **antes** de mudar código, verdes
  na `main`: `in: body` com `consumes` com itens e sem a chave (global XML
  recusado, `octet-stream` binário corpo arquivo), byte a byte na rede;
  `in: body` binário (`format: binary` e `type: file`) **sem `consumes`
  nenhum** sai `application/json` com a string JSON, e valor não string é
  recusado (base de 03; se não, parar e voltar à sessão principal);
  `produces: []` com global `[application/json]`; `produces` com itens
  (`[application/xml]`, `testdata/swagger2.yaml` `text/csv`) e chave ausente
  com global XML e JSON, inline e `$ref`; `consumes: []` e `produces: []`
  no topo sem a chave na operação; 3.0 e 3.1 com `requestBody` e resposta
  `application/xml` (recusa, `get`, não paginável); sem header `Accept` na
  rede pelo comando gerado, `call` e tool numa operação JSON sem `-H` (se
  houver `Accept`, parar e voltar à sessão principal); `--help`, `show` e
  `body.description` da tool do `in: body` binário sem `consumes` (base de
  texto de 14, caso 03). Conferem conteúdo, nome, `spec.Pageable` e rede ·
  _(SPEC-024-03, SPEC-024-05, SPEC-024-10, SPEC-024-11, SPEC-024-12,
  SPEC-024-14, SPEC-024-17, SPEC-024-18)_
  Bloqueada em 2026-12-31 (`implementador`): a base de 03 diverge do plano.
  O binário sem `consumes` nenhum sai `application/json` com `"abc"`, mas
  o valor não string (`1`) **não** é recusado: vai à rede como `1` pelo
  comando gerado, pelo `call` e pela tool, e o `--dry-run` o mostra. Objeto
  (`{a: string}`) recusa `1` normalmente. Nenhum código de produção mudou.
  Desbloqueia: decisão da sessão principal sobre SPEC-024-03 e 15 (número
  em 03).
  Concluída em 2027-01-01, pela emenda de SPEC-024-03 e 15 (Ian, opção
  (a)): o teste confere que o `1` passa no binário sem `consumes` (rede e
  `--dry-run` sem envio) e que `binVazio`/`fileVazio` sem global fazem o
  mesmo; a recusa fica para a issue #129.
- [x] **T03** — `testdata/swagger2-lista-vazia-global.yaml` (linhas
  `consumes: GLOBALC` e `produces: GLOBALP`; `in: body` com `consumes: []`
  inline, por `#/parameters` compartilhado com operação sem a chave, e no
  path item; binário e `type: file`; GET de coleção `/itens` e `/itens-ref`;
  GETs com `next` e `Link`, inline e por `#/responses`; resposta de
  `#/responses` compartilhada com GET que herda; `formData` com
  `consumes: []`) e o helper de registro por global em `cmd/lista_vazia_test.go`
  (como `registraConsumes`) · _(SPEC-024-01, SPEC-024-02, SPEC-024-03,
  SPEC-024-04, SPEC-024-06, SPEC-024-07, SPEC-024-08)_
- [x] **T04** — `fixBody`, ramo `!form`: herdar o global só com
  `op2.Consumes == nil`; atualizar o comentário; ajustar
  `internal/invoke/formdata_consumes_test.go:121` (`bVazio` passa a `jsonA`).
  Teste em `internal/spec/lista_vazia_test.go`: conteúdo `application/json`
  para cada global e forma de parâmetro; a operação irmã do mesmo
  `#/parameters` continua com o global; `formData` `consumes: []` inalterado
  · _(SPEC-024-01, SPEC-024-02, SPEC-024-03, SPEC-024-04, SPEC-024-05,
  SPEC-024-06, SPEC-024-19)_
- [x] **T05** — `fixResponses`, nesta ordem: (1) com `produces: []` (não
  nil, vazio), para cada resposta `$ref` para `#/responses/<nome>`, trocar a
  entrada de `op3.Responses` por `ResponseRef` novo, sem `Ref`, com cópia do
  `Response` e `Content` novo (`application/json` com o schema, só se a
  resposta de origem tem schema, mais os media types de `examples` da
  resposta 2.0), e sair; (2) nos outros casos, sair cedo com
  `op2.Produces != nil` em vez de `len(...) > 0`. Testes: verbo do catálogo e
  `spec.Pageable` de 07 e 08 (inline e `$ref`) iguais à base; GET irmão que
  herda a mesma resposta continua `get` e o componente continua só com o
  global; spec só com GETs (09) · _(SPEC-024-07, SPEC-024-08, SPEC-024-09,
  SPEC-024-10, SPEC-024-11)_
- [x] **T06** — `keepEmptyConsumes` vira `keepEmptyLists` e também preserva
  `produces: []` (extensão tirada no `restore`); chamada em `fromSwagger2`.
  O teste de instantâneo de T01 passa; o de SPEC-021-18
  (`TestFormDataConsumesVazioRegistrado`) continua verde · _(SPEC-024-06,
  SPEC-024-16)_
- [x] **T07** — CLI e tool em `cmd/lista_vazia_test.go`, contra o mesmo
  `httptest`: para 01 a 04 (cada global e forma de parâmetro), comando
  gerado, `call`, tool e `--dry-run` com o mesmo método, URL,
  `Content-Type` e corpo; `Content-Type` exatamente `application/json`;
  nenhum header `Accept` na rede em 01, 07 e 08 pelas três interfaces; com
  `-H "Accept: text/plain"` no comando gerado e no `call`, o header chega;
  `{"a":1}` em 01 e número em 03 recusados sem requisição (contador em 0),
  também em `--dry-run` · _(SPEC-024-01, SPEC-024-02, SPEC-024-03,
  SPEC-024-04, SPEC-024-12, SPEC-024-13, SPEC-024-15)_
  Nota (2027-01-01): pela emenda de SPEC-024-03 e 15, o número em 03 não é
  recusado; o teste confere que sai igual ao binário sem `consumes` nas
  três interfaces e que o `--dry-run` não envia (issue #129).
- [x] **T08** — Textos e nomes: em `cmd/lista_vazia_test.go`, `--help` e
  `show` de 01 a 04 citam `application/json` e não citam `xml`, `charset`,
  `octet-stream` nem `*/*`; `--help` de 07 é de `... list` e de 08 mostra as
  flags de paginação. Em `internal/mcpserver/lista_vazia_test.go` (cliente em
  memória): nome `_list` em 07, entrada de paginação e linha "Pageable" em
  08, descrição e `body.description` de 01 a 04 (conforme decisão 1 do
  plano) · _(SPEC-024-07, SPEC-024-08, SPEC-024-14)_
- [x] **T09** — Spec registrada: fixture `split` registrada com
  `GH_CONFIG_DIR` temporário, `defs.yaml` apagado, reaberta pelo nome; 01
  (rede), 07 e 08 (inline e `$ref` externo: nome, paginação) iguais à spec
  aberta direto, pelo comando gerado e pela tool · _(SPEC-024-16)_
- [x] **T10** — Guias `docs/swagger2.md` (linhas 16-17, 49-51 e 73-75) e
  `docs/swagger2.pt-BR.md` (linhas 14-15, 46-47 e 70-72): `consumes: []` e
  `produces: []` na operação limpam o global em qualquer operação; a
  resposta vira JSON (nome e paginação podem mudar); nenhum `Accept` é
  enviado · _(SPEC-024-01, SPEC-024-03, SPEC-024-07, SPEC-024-08)_
- [x] **T11** — Emendas, no formato
  `_Emenda (issue #124, 2026-12-31): ... (Autorizado pelo Ian em 2026-12-31, issue #124.)_`,
  ao lado das emendas da SPEC-021 já presentes: SPEC-007-19, 22 (com a
  resposta `$ref`) e 28; SPEC-002-32; SPEC-021-12 e "O que não muda" da
  SPEC-021; SPEC-007 "Fora de escopo" (XML); e, se o Ian aprovar a decisão
  pendente 3, SPEC-007 "Comportamento esperado" (linhas 103 a 107) ·
  _(SPEC-024-01, SPEC-024-03, SPEC-024-07, SPEC-024-08, SPEC-024-09)_
  Nota: a emenda da SPEC-007 "Comportamento esperado" entrou (decisão 3 do
  plano); `atualizado_em` de SPEC-002, 007 e 021 passou a 2026-12-31.
- [x] **T12** — `make vet test`; `git diff main -- go.mod go.sum` vazio;
  diff dos testes existentes restrito a
  `internal/invoke/formdata_consumes_test.go:121`; caracterização de T02
  sem mudança · _(SPEC-024-05, SPEC-024-06, SPEC-024-10, SPEC-024-11,
  SPEC-024-17, SPEC-024-18, SPEC-024-19)_

## Retrabalho 1 (revisões do PR #130, 2027-01-01)

- [x] **R1** — `emptyProduces` segue a cadeia de `$ref` em `#/responses`
  (`localResponse`, com guarda contra ciclo), sem mudar o componente:
  apelido local (`ListaApelido2` e `PaginaNextApelido` na fixture global) e
  apelido externo (`Lista` em `swagger2-lista-vazia-split/api.yaml`, que o
  bundle junta como `Lista_2`). Testes: JSON, `list`, paginável e
  componente intacto em `internal/spec` e `cmd`; ciclo em
  `TestListaVaziaApelidoCiclo` · _(SPEC-024-07, SPEC-024-08, SPEC-024-16)_
- [x] **R2** — `docs/swagger2.md`, `docs/swagger2.pt-BR.md` e a emenda da
  SPEC-007 em "Comportamento esperado": corpo JSON só em `in: body`
  (`formData` pela SPEC-021-18); a resposta `$ref` com `produces` com itens
  cita a issue #126
- [x] **R3** — a cópia da resposta `$ref` é comparada pelo schema em si
  (`mesmoSchema`); SPEC-024-10 e 17 ganham nome, paginação e rede em
  `TestListaVaziaBaseCLI` (`itens` com `produces: []` e global JSON) ·
  _(SPEC-024-10, SPEC-024-17)_
- [x] **R4** — `plan.md` sem "Aguarda aprovação"; "Notas de estado" com a
  base `ecb7763`; erro de `os.WriteFile` conferido em
  `cmd/lista_vazia_test.go`
- [x] **R5** — `go vet` (com e sem `-tags e2e`), `go test ./...`, `-race` em
  `cmd`, `invoke` e `mcpserver`, `gofmt -l .` vazio, `go.mod` e `go.sum`
  sem diff contra a `main`

## Verificação final

Executada após a última tarefa, antes de declarar a spec implementada:

- [x] Todo critério de aceitação da spec foi exercitado
- [x] `status` e `verificacao` da spec atualizados para o valor real
- [x] `implementado_por` lista os arquivos que de fato a realizam
- [x] Seção "Notas de estado" da spec preenchida com o que foi e o que
      não foi exercitado
- [x] Índice de `docs/specs/README.md` atualizado (a linha da SPEC-024 já
      existe como `aprovada`/`ausente`; passa ao status real)
