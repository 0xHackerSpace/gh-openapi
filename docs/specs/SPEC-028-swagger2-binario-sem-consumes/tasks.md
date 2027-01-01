---
spec: SPEC-028
criado_em: 2027-01-01
atualizado_em: 2027-01-01
---

# Tarefas — SPEC-028

Passos executáveis derivados do `plan.md`, em ordem de execução. Cada
tarefa é pequena o bastante para ser concluída e verificada isoladamente.
Começam depois da aprovação do plano pelo Ian.

## Convenções

- `[ ]` pendente · `[x]` concluída · `[~]` em andamento · `[!]` bloqueada
- Toda tarefa referencia o(s) critério(s) que ajuda a satisfazer
- Tarefa bloqueada declara o que a desbloqueia
- Testes de CLI e tool: `GH_CONFIG_DIR` temporário e `keyring.MockInit`
  (helper `isolate`). "Na rede" é o que o `httptest.Server` recebeu
  (método, URL, headers e corpo). "Sem envio" é o contador do `httptest`
  sem mudança. Sem docker nem `make e2e` local. Sem dependência nova
- "Vermelho na base" é o teste que falha na `main` em a4f18a1 antes de
  T04. Rodar e registrar a falha antes de T04
- Helpers novos em `cmd` com nomes próprios (risco de colisão com a
  SPEC-026)

## Tarefas

- [x] **T01** — Fixtures: `testdata/swagger2-binario-json.yaml` (linha
  `consumes: GLOBALC`), `testdata/binario-json-30.yaml` e
  `testdata/binario-json-31.yaml`, com as operações da seção "Fixtures" do
  plano. Helper de registro por global em `cmd/binario_json_test.go` (como
  `registraListas`) e arquivo PNG temporário para `--input`. Nenhum código
  de produção muda · _(SPEC-028-01, SPEC-028-02, SPEC-028-05, SPEC-028-07,
  SPEC-028-08, SPEC-028-12, SPEC-028-13, SPEC-028-14, SPEC-028-16,
  SPEC-028-17, SPEC-028-18)_
- [x] **T02** — Caracterização **antes** de mudar código, verde na `main`,
  em `cmd/binario_json_test.go`:
  - 16: `misto` (2.0 e 3.0) sem `-H`: `"abc"` sai `application/json`;
  - 17: `misto` (2.0 e 3.0) com `-H "Content-Type:
    application/octet-stream"` e o PNG no comando gerado e no `call` chega
    byte a byte com esse tipo, e o `--dry-run` mostra método, URL e esse
    `Content-Type`, termina com os bytes do PNG e não envia;
  - 18: `bin-sem` com o mesmo `-H` e o PNG é recusado sem envio, e o erro
    cita `Content-Type`;
  - 08 na 3.1 (`[string, "null"]`): `1` recusado, `"abc"` e `null` enviados
    como vieram;
  - 11: texto de `--help`, `show` e `inputSchema.properties.body` da tool
    em `bin-sem`, `bin-vnd`, 3.0 e 3.1, gravado para comparar depois;
  - 12: PNG em `octet`, `bin-def` octet-stream e 3.0 octet-stream, `*/*` e
    `application/*`, por `--input` e pela tool, byte a byte;
  - 13: multipart, urlencoded, `form` e `bin-prop`;
  - 14: `objeto`, `str`, `anyOf` com `null` e 3.1 `contentMediaType`;
  - base de 06: `"abc"` em `bin-sem`;
  - base de texto de 03: a mensagem de `abc` no `objeto`;
  - base da tool: `body: null` em `bin-sem`.

  **Parada:** se 16, 17 ou 18 divergirem do plano (o misto não sai JSON, o
  `-H` não chega à validação ou o tipo não declarado é aceito), parar e
  voltar à sessão principal · _(SPEC-028-06, SPEC-028-08, SPEC-028-11,
  SPEC-028-12, SPEC-028-13, SPEC-028-14, SPEC-028-16, SPEC-028-17,
  SPEC-028-18)_
- [x] **T03** — Testes vermelhos na base, em
  `internal/invoke/binjson_test.go` (`Prepare` direto, sem rede):
  - 01 (`1`, `true`, `{"a":"x"}`, `["a"]`, `null`; erro com `body` e
    `string`);
  - 02 (`file-sem`, `bin-vazio`, `file-vazio`, `bin-ref`, `bin-item`);
  - 03 (`abc` sem aspas e o PNG);
  - 05 (`bin-json`, `bin-vnd`, `bin-textjson`, globais JSON, 3.0 e 3.1 nas
    três chaves);
  - 07 (pares vermelhos e verdes da tabela do plano);
  - 08 (`null` aceito em `bin-nulo` e no 3.0 `nullable`, recusado sem
    nulo);
  - 16 (`1` e o PNG recusados em `misto`, `"abc"` aceito com
    `application/json`);
  - schema compartilhado intacto: depois de `Prepare` em `bin-def` JSON, o
    schema de `#/definitions/Bin` e o do octet-stream irmão seguem com
    `format: binary`.

  Mais um caso de CLI em `cmd/binario_json_test.go`: `bin-sem` com `1`
  (`--input` e `body` da tool) e com `-f a=x`, pelo comando gerado, pelo
  `call`, pela tool e no `--dry-run` dos dois. Todos são recusados sem
  envio, e a tool devolve `isError` com o motivo da CLI.

  Registrar quais falham na base · _(SPEC-028-01, SPEC-028-02, SPEC-028-03,
  SPEC-028-04, SPEC-028-05, SPEC-028-07, SPEC-028-08, SPEC-028-09,
  SPEC-028-10, SPEC-028-16)_
- [x] **T04** — Correção:
  - `spec.JSONType` em `internal/spec/upload.go`, com casos em
    `internal/spec/upload_test.go`: `application/json; charset=utf-8`,
    caixa alta, `application/vnd.x+json` e `text/json` verdadeiros;
    `*/*`, `application/*`, `application/octet-stream` e `text/plain`
    falsos;
  - `jsonBinary` em `internal/invoke/binjson.go`: cópia rasa da operação,
    do `RequestBody`, do `Content` e do `MediaType`, com `SchemaRef{Value:
    &v}` e `v.Format = ""`, só nas chaves `JSONType` cujo schema é
    `Type.Is("string") && Format == "binary"`. Sem chave afetada, devolve o
    mesmo ponteiro. Comentário de uma linha com a causa
    (`req_resp_decoder.go:1461`, v0.154.0) e "rever ao atualizar a
    kin-openapi";
  - `route()` em `internal/invoke/invoke.go`: só a linha 626, com
    `jsonBinary(op.Op)` no lugar de `op.Op`.

  T03 passa e T02 continua verde · _(SPEC-028-01, SPEC-028-02, SPEC-028-03,
  SPEC-028-04, SPEC-028-05, SPEC-028-06, SPEC-028-07, SPEC-028-08,
  SPEC-028-12, SPEC-028-13, SPEC-028-14, SPEC-028-16)_
- [x] **T05** — Três interfaces em `cmd/binario_json_test.go`, contra o
  mesmo `httptest` com contador. Para cada caso de 01 a 08 e 16: comando
  gerado (`--input` e `-f a=x`), `call` (`--input` e `-f a=x`), tool
  (`body`) e `--dry-run` dos dois têm o mesmo resultado:
  - recusa sem envio, também no `--dry-run`; na tool, `isError` com o
    mesmo motivo da CLI;
  - ou a mesma requisição (método, URL, `Content-Type` e corpo), igual à
    base de T02 em 06.

  `body: null` na tool segue a decisão pendente 1 do plano; com (A), é
  conferido pelo `required` do corpo, e não pelo tipo. Em
  `internal/mcpserver/binario_json_test.go` (cliente em memória): schema
  da entrada `body` e descrição iguais à base de T02 · _(SPEC-028-01,
  SPEC-028-03, SPEC-028-04, SPEC-028-06, SPEC-028-08, SPEC-028-09,
  SPEC-028-10, SPEC-028-11, SPEC-028-16)_
- [x] **T06** — Ajustar `cmd/lista_vazia_test.go`: em `binJSON` (linhas
  47-80), o `1` passa a ser recusado sem envio pelo comando gerado, pelo
  `call`, pela tool (`isError`) e no `--dry-run`, e o `"abc"` segue igual.
  Atualizar os comentários das linhas 47-49, 91-92 e 264. Nenhum outro
  teste existente muda · _(SPEC-028-01, SPEC-028-02, SPEC-028-15)_
- [x] **T07** — Guias: `docs/swagger2.md` (perto das linhas 100-101) e
  `docs/swagger2.pt-BR.md` (trecho par). Um `in: body` binário com
  `consumes` JSON, ou sem `consumes`, é corpo JSON: só passa uma string
  JSON, e um arquivo em `--input` é recusado. Com `consumes` misto, `-H
  "Content-Type: application/octet-stream"` manda o arquivo. Se o Ian
  aprovar a decisão pendente 3, uma frase em `docs/upload.md` e em
  `docs/upload.pt-BR.md` · _(SPEC-028-03, SPEC-028-05, SPEC-028-16,
  SPEC-028-17, SPEC-028-18)_
- [x] **T08** — Emendas, no formato
  `_Emenda (issue #129, 2027-01-01): ... (Autorizado pelo Ian em 2027-01-01, issue #129.)_`:
  SPEC-024-03 e SPEC-024-15 (em
  `docs/specs/SPEC-024-swagger2-lista-vazia/spec.md`) e SPEC-007-18 (em
  `docs/specs/SPEC-007-swagger-2/spec.md`), com o `atualizado_em` dessas
  specs. Se a SPEC-027 já tiver entrado na `main`, refazer em cima dela ·
  _(SPEC-028-01, SPEC-028-02, SPEC-028-09, SPEC-028-15)_
- [x] **T09** — Conferência final:
  - `make vet test`;
  - `go vet` com `-tags e2e`;
  - `-race` em `cmd`, `invoke` e `mcpserver`;
  - `gofmt -l .` vazio;
  - `git diff main -- go.mod go.sum` vazio;
  - diff dos testes existentes restrito a `cmd/lista_vazia_test.go`;
  - caracterização de T02 sem mudança.

  _(SPEC-028-11, SPEC-028-12, SPEC-028-13, SPEC-028-14, SPEC-028-15)_

## Verificação final

Executada após a última tarefa, antes de declarar a spec implementada:

- [x] Todo critério de aceitação da spec foi exercitado
- [x] `status` e `verificacao` da spec atualizados para o valor real
- [x] `implementado_por` lista os arquivos que de fato a realizam
- [x] Seção "Notas de estado" da spec preenchida com o que foi e o que
      não foi exercitado
- [x] Linha da SPEC-028 acrescentada ao índice de `docs/specs/README.md`,
      com o status real (conflito provável com as linhas da SPEC-026 e da
      SPEC-027)
