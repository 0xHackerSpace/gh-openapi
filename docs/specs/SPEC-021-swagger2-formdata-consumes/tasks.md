---
spec: SPEC-021
criado_em: 2026-12-30
atualizado_em: 2026-12-30
---

# Tarefas — SPEC-021

Passos executáveis derivados do `plan.md`, em ordem de execução. Cada
tarefa é pequena o bastante para ser concluída e verificada isoladamente.
Começam depois da aprovação do plano pelo Ian.

## Convenções

- `[ ]` pendente · `[x]` concluída · `[~]` em andamento · `[!]` bloqueada
- Toda tarefa referencia o(s) critério(s) que ajuda a satisfazer
- Tarefa bloqueada declara o que a desbloqueia
- Testes de CLI e tool: `GH_CONFIG_DIR` temporário e `keyring.MockInit`;
  "na rede" é o que o `httptest.Server` recebeu (multipart comparado por
  partes). Sem docker nem `make e2e` local

## Tarefas

- [x] **T01** — Caracterizar `consumes: []`: teste que lê um 2.0 em YAML e
  em JSON e confere `Consumes` não nulo e vazio na operação; teste com
  `testdata/swagger2-consumes-split/` registrado e reaberto, conferindo o
  conteúdo da operação `consumes: []`. Se `[]` chegar nil, parar e voltar à
  sessão principal (risco do plano). Se só o instantâneo perder, segue para
  T05 conforme a decisão pendente 3 · _(SPEC-021-18)_
- [x] **T02** — Testes de caracterização **antes** de mudar código: conteúdo e
  requisição de `in: body` com `consumes` op, global, JSON, formulário e
  misto; corpo e headers byte a byte de `formData` com `consumes` só
  formulário (op e global), sem `consumes` e com global só JSON
  (`swagger2-form.yaml`, `swagger2.yaml`); `consumes` só urlencoded com valor
  em campo `type: file` (o texto enviado hoje, para a decisão pendente 6);
  3.0 e 3.1 com JSON + urlencoded (e campo binário com valor) indo JSON ·
  _(SPEC-021-12, SPEC-021-13, SPEC-021-14)_
- [x] **T03** — `testdata/swagger2-consumes.yaml` (casos em op, `formData`
  inline, de `#/parameters` e no path item, arquivo opcional, `password`,
  `tags` `pipes`, `vazio` com `allowEmptyValue`, `; charset=utf-8`, um
  `in: body` misto) e o gerador dos casos em global no teste (`writeSpec`) ·
  _(SPEC-021-01, SPEC-021-02, SPEC-021-03, SPEC-021-04, SPEC-021-05,
  SPEC-021-06, SPEC-021-07, SPEC-021-16, SPEC-021-17, SPEC-021-18,
  SPEC-021-19)_
- [x] **T04** — `fixBody`: tipos que contam (passos 1 a 4 do plano) e
  `formTypes`; ajustar a linha `[application/json, multipart/form-data]` de
  `TestSwagger2FormDataConsumesGlobal`. Teste em
  `internal/spec/formdata_consumes_test.go`: conteúdo de cada operação de
  T03, op e global, ordens trocadas · _(SPEC-021-01, SPEC-021-02,
  SPEC-021-03, SPEC-021-04, SPEC-021-05, SPEC-021-07, SPEC-021-12,
  SPEC-021-13, SPEC-021-15, SPEC-021-16, SPEC-021-18, SPEC-021-19)_
- [x] **T05** — Se T01 mostrou a perda e o Ian aprovou a decisão pendente 3:
  `consumes: []` preservado no instantâneo em `fromSwagger2`; o teste de T01
  passa. Senão, registrar a limitação em T10. Desbloqueia: T01 e a aprovação
  do plano · _(SPEC-021-18)_
- [x] **T06** — Marca `formData` em `fixBody` (mapa de extensões novo na
  cópia), função dos campos de arquivo da operação marcada e a recusa em
  `Prepare` (ramo `f.Form`, antes de `planForm`). Testes em
  `internal/invoke/formdata_consumes_test.go`: com valor no campo de arquivo,
  erro com `multipart/form-data` e `nothing was sent`; sem valor, urlencoded
  só com texto; `null` não conta; `$ref` de `#/parameters` compartilhado com
  `in: body` não é marcado; 3.x sem recusa; `consumes` só urlencoded conforme
  a decisão pendente 6. Desbloqueia: decisão pendente 6 ·
  _(SPEC-021-13, SPEC-021-14, SPEC-021-17)_
- [x] **T07** — `Prepare` pelos casos de T03: formato, `Content-Type`
  (`; charset=utf-8` mantido no urlencoded, padrão sem parâmetro, multipart
  com `boundary` e sem os parâmetros declarados) e corpo; `collectionFormat`
  `pipes`, `allowEmptyValue`, recusa de validação sem requisição ·
  _(SPEC-021-01, SPEC-021-02, SPEC-021-03, SPEC-021-04, SPEC-021-05,
  SPEC-021-06, SPEC-021-07, SPEC-021-10, SPEC-021-11, SPEC-021-16,
  SPEC-021-18, SPEC-021-19)_
- [x] **T08** — CLI em `cmd/formdata_consumes_test.go`: comando gerado,
  `call` e `--dry-run` contra `httptest` em cada caso de 01 a 05, 16, 18 e
  19 (mesma requisição); `--help` e `show` sem `application/json` nem
  curinga e com o tipo enviado; `password` mascarado no `--dry-run`;
  SPEC-021-17 pela flag do campo, `-f arquivo=@x` no `call` e `--dry-run`,
  contador em 0; recusas de validação também em `--dry-run` ·
  _(SPEC-021-08, SPEC-021-09, SPEC-021-10, SPEC-021-11, SPEC-021-17)_
- [x] **T09** — Tool em `internal/mcpserver/formdata_consumes_test.go`
  (cliente em memória): mesma requisição de T08 nos mesmos casos; descrição e
  `body.description` sem `application/json` nem curinga e com o tipo enviado
  (conforme decisão pendente 4); `password` fora do schema nos casos
  urlencoded; SPEC-021-17 com `--upload-dir` e sem, contador em 0 ·
  _(SPEC-021-08, SPEC-021-09, SPEC-021-10, SPEC-021-11, SPEC-021-17)_
- [x] **T10** — Guias `docs/swagger2.md` e `docs/swagger2.pt-BR.md` (regra
  do `consumes` em `formData`: só tipos de formulário, `[]`, curinga, arquivo
  sem multipart, e a decisão pendente 2) e `docs/upload.md`/`.pt-BR.md`
  (JSON + multipart: nunca JSON em `formData` 2.0) · _(SPEC-021-05,
  SPEC-021-17, SPEC-021-18, SPEC-021-19)_
- [x] **T11** — Emendas, no formato da spec: SPEC-002-32; SPEC-006 decisões 4
  e 5 e SPEC-006-34; SPEC-007-19, 24, 27 e "Fora de escopo" (XML);
  SPEC-017-34, 37, 38, 40 e 42. Antes, conferir na `main` se SPEC-020 ou 022
  já emendaram a SPEC-017 (conflito de texto) · _(SPEC-021-02,
  SPEC-021-03, SPEC-021-05, SPEC-021-19)_
- [x] **T12** — `make vet test`; `git diff main -- go.mod go.sum` vazio;
  diff dos testes existentes restrito a `TestSwagger2FormDataConsumesGlobal`;
  caracterização de T02 sem mudança · _(SPEC-021-12, SPEC-021-13,
  SPEC-021-14, SPEC-021-15)_

## Resultado

- T01: `[]` chega como lista vazia em YAML e JSON; o instantâneo regravado
  (spec com `$ref` externo) perdia a lista. T05 entrou (recomendação 3):
  `keepEmptyConsumes` em `fromSwagger2`.
- T02: caracterização em `TestFormDataConsumesCaracterizacao`, verde antes
  da mudança de `fixBody`. O caso `consumes` só urlencoded com valor no campo
  `type: file` ia como texto (`arquivo=dados&nome=x`) e passou a esperar a
  recusa (recomendação 6, emenda de SPEC-021-13).
- T03: `testdata/swagger2-consumes.yaml`; os casos em global usam
  `testdata/swagger2-consumes-global.yaml`, em que o teste troca a linha
  `consumes: GLOBAL` (uma fixture só para `spec`, `invoke` e `cmd`, em vez de
  um gerador por pacote).
- T08 e T09: a paridade das três interfaces (comando gerado, `call`, tool
  com `--upload-dir` e `--dry-run`) ficou em `cmd/formdata_consumes_test.go`,
  onde as três sobem contra o mesmo `httptest`; o teste de
  `internal/mcpserver` cobre descrição, schema, senha, envio urlencoded e as
  recusas com e sem pasta de upload.

## Verificação final

Executada após a última tarefa, antes de declarar a spec implementada:

- [x] Todo critério de aceitação da spec foi exercitado
- [x] `status` e `verificacao` da spec atualizados para o valor real
- [x] `implementado_por` lista os arquivos que de fato a realizam
- [x] Seção "Notas de estado" da spec preenchida com o que foi e o que
      não foi exercitado
- [x] Índice de `docs/specs/README.md` atualizado (a linha da SPEC-021 entra
      com este plano como `aprovada`/`ausente`; conferir depois do merge de
      SPEC-020 e 022)
