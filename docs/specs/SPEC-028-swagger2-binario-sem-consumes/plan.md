---
spec: SPEC-028
criado_em: 2027-01-01
atualizado_em: 2027-01-01
---

# Plano — SPEC-028

Aprovado pelo Ian em 2027-01-01, com as recomendações (A) das decisões pendentes 1 a 3 (seção "Decidido pelo Ian em 2027-01-01" no fim).

A spec foi aprovada em 2027-01-01 (decisões 1 a 5); este plano não reabre
nenhuma delas. As decisões que o plano leva ao dono estão em "Decisões
pendentes", no fim. A decisão pendente 1 muda o texto de SPEC-028-08 a 10
na tool. Base: `main` em a4f18a1. O `go.mod` tem `kin-openapi` v0.154.0 e o
`CLAUDE.md` cita v0.153.0; a divergência só é apontada e nada muda. Nada
foi executado para escrever este plano: tudo vem da leitura do código.

## Abordagem

### Causa (lida, não executada)

`openapi3filter.decodeBody` (`kin-openapi` v0.154.0,
`req_resp_decoder.go:1461`) desvia para `FileBodyDecoder` quando o schema
do media type é `isBinary`, ou seja `Type.Is("string") && Format ==
"binary"`. O desvio vem antes de olhar o `Content-Type`. O decoder devolve
os bytes crus como string, e o `VisitJSON` confere uma string. Por isso
qualquer corpo passa, e `maxLength` e afins contam as aspas. O ramo `+json`
(linha 1475) também exclui o binário.

### Regra: uma cópia da operação, só para a validação

A validação já roda sobre uma rota montada à parte: `route()` em
`internal/invoke/invoke.go:625` copia a operação quando precisa trocar
parâmetros. A correção segue o mesmo molde, num arquivo novo:
`internal/invoke/binjson.go`, com `jsonBinary(o *openapi3.Operation)
*openapi3.Operation`.

- Percorre `o.RequestBody.Value.Content`. Para cada chave de tipo-base JSON
  (`application/json`, `*+json`, `text/json`, sem parâmetros e sem caixa,
  pelo mesmo critério do `spec.Format`) cujo schema é `isBinary` (o mesmo
  predicado da biblioteca), põe na cópia um `MediaType` novo com
  `SchemaRef{Value: &v}`. `v` é uma cópia rasa do schema com `Format = ""`.
- As outras chaves (`application/octet-stream`, `*/*`, `application/*`,
  multipart, urlencoded) ficam como estão.
- Sem chave afetada, devolve `o` sem cópia.
- **Nunca altera no lugar.** O schema de `#/definitions`, o de
  `#/parameters` e o mesmo `SchemaRef` que o `fixBody` põe em cada tipo do
  `consumes` são compartilhados. Alterar no lugar mudaria a ajuda, o `show`,
  o schema da tool e o corpo arquivo (11 e 12).

Em `route()`, a linha 626 (`item, o := doc.Paths.Value(op.Path), op.Op`)
passa a ser `item, o := doc.Paths.Value(op.Path), jsonBinary(op.Op)`. O `fix` dos parâmetros segue em cima da cópia. A chamada fica numa
linha só, para reduzir o conflito com a SPEC-026 (ver "Conflitos").

Efeitos, pela leitura:

- **Decisão 4 sem código a mais.** A biblioteca escolhe o media type pelo
  `Content-Type` da requisição validada (`validate_request.go:370-371`), e
  esse já é o enviado de fato, com o `-H` aplicado (`invoke.go:388-390`).
  - JSON escolhido: cai na cópia, que usa o decodificador JSON (16).
  - `-H Content-Type: application/octet-stream` na op mista: cai na chave
    octet-stream, intacta, com `FileBodyDecoder`; o corpo vai cru (17).
  - Tipo não declarado: `Content.Get` (`openapi3/content.go:78-100`) tenta
    o tipo exato, o tipo-base, `tipo/*` e `*/*`; sem nenhum, devolve nil,
    e a biblioteca recusa com `header Content-Type has
    unexpected value "..."` (`validate_request.go:372-377`), que vira
    `Problem{In: "body"}` (`problems`, `invoke.go:776-777`) (18).
  - 17 e 18 **já devem passar na base**: T02 os caracteriza, com cláusula
    de parada.
- **Tipos JSON.** Com `format` vazio, `application/json` e `text/json`
  usam o decodificador registrado (`text/json`: `internal/invoke/upload.go:26`).
  Um `+json` sem decodificador registrado cai no ramo `+json` da linha
  1475. Valem 01, 03 e 05.
- **Mensagem.** Texto que não é JSON dá o erro de decodificação e valor de
  outro tipo dá o `SchemaError` de tipo, pelo mesmo `problems` dos outros
  corpos JSON (01, 03 e 10). `-f` monta um objeto (`cmd/generated.go:441-473`
  e `call`), recusado pelo tipo (04).
- **Restrições de string.** Passam a ser conferidas sobre a string
  decodificada (07).
- **Nulo.** `Nullable` fica na cópia: `x-nullable`, convertido pela
  `openapi2conv`, e `nullable` do 3.0 aceitam `null`, e sem eles `null` é
  recusado (08). `type: [string, "null"]` e `anyOf` com `null` não são
  `isBinary` e ficam como hoje (08 na 3.1, 14).
- **O que sai na rede.** `Prepare` continua enviando `in.Body` e o mesmo
  `Content-Type` (06). Ajuda, `show` e schema da tool leem o conteúdo
  original (11).
- **Upload.** O `vop` do multipart e do urlencoded valida um objeto, e o
  corpo arquivo (`planFile`) valida sem corpo. Nenhum deles tem chave JSON
  com schema binário na raiz (12 e 13).

Fica de fora de propósito, porque a SPEC-028-12 manda não mudar: uma op que
só declara `*/*` ou `application/*` binário e recebe `-H Content-Type:
application/json`. `Content.Get` casa o curinga, que segue corpo arquivo.

### Tipo-base JSON

`spec.JSONType(t string) bool`, em `internal/spec/upload.go`, ao lado de
`baseType`. É verdadeiro para `application/json`, sufixo `+json` e
`text/json`, sobre `baseType(t)`. `Format` não muda: as três escolhas dele
têm ordem e ficam como estão.

### Tool: `body: null`

`arguments` (`internal/mcpserver/server.go:456-458`) trata `body: null` como
não informado, a mesma convenção de SPEC-017-27 e SPEC-018-26. Na tool,
portanto, `null` não chega ao validador como `null`:

- com corpo obrigatório, é recusado como obrigatório ausente;
- com corpo opcional, a chamada sai sem corpo.

Isso diverge da CLI em SPEC-028-01 (`null`), 08 e 09 (decisão pendente 1).
Este plano não muda `server.go`.

## Artefatos

| Arquivo | Ação | Papel |
|---|---|---|
| `internal/invoke/binjson.go` | criar | `jsonBinary`: cópia da operação com o schema binário das chaves JSON sem `format`, só para a validação |
| `internal/invoke/invoke.go` | alterar | `route()`: só a linha 626 (`jsonBinary(op.Op)` no lugar de `op.Op`) |
| `internal/spec/upload.go` | alterar | `JSONType` (exportada, sobre `baseType`) |
| `internal/spec/upload_test.go` | alterar | casos de `JSONType` |
| `internal/invoke/binjson_test.go` | criar | `Prepare` direto: recusa, aceite, restrições, nulo, tipo enviado de fato, schema compartilhado intacto |
| `testdata/swagger2-binario-json.yaml` | criar | fixture 2.0 com a linha `consumes: GLOBALC` trocada pelo teste (ver Fixtures) |
| `testdata/binario-json-30.yaml`, `testdata/binario-json-31.yaml` | criar | fixtures 3.0 e 3.1 (ver Fixtures) |
| `cmd/binario_json_test.go` | criar | comando gerado, `call`, tool e `--dry-run` contra `httptest` com contador; `-H`; ajuda e `show` |
| `internal/mcpserver/binario_json_test.go` | criar | schema da entrada `body` e descrição iguais à base; `isError` na recusa |
| `cmd/lista_vazia_test.go` | alterar | `binJSON` (linhas 47-80; usos em 94 e 265): o `1` passa a ser recusado sem envio, também no `--dry-run` (15) |
| `docs/swagger2.md`, `docs/swagger2.pt-BR.md` | alterar | linha sobre `in: body` binário com `consumes` JSON ou sem `consumes` (ver Emendas) |
| `docs/upload.md`, `docs/upload.pt-BR.md` | alterar | só se o Ian aprovar a decisão pendente 3 |
| `docs/specs/SPEC-024-swagger2-lista-vazia/spec.md`, `docs/specs/SPEC-007-swagger-2/spec.md` | alterar | emendas |
| `docs/specs/README.md` | alterar | linha da SPEC-028 no índice |

Nenhum arquivo de `internal/spec/swagger2.go`, `internal/catalog`,
`internal/mcpserver` (fora de teste) ou `internal/credential` muda. O
`go.mod` e o `go.sum` não mudam.

### Fixtures

- `testdata/swagger2-binario-json.yaml`: tem `host` e a linha `consumes:
  GLOBALC` no topo, trocada pelo teste como em `registraListas`
  (`cmd/lista_vazia_test.go:21`). Todo `in: body` é `required: true`, salvo
  onde está dito. Operações:
  - `bin-sem` (`{type: string, format: binary}`) e `file-sem` (`{type:
    file}`), sem `consumes` (01, 02);
  - `bin-vazio` e `file-vazio` com `consumes: []` (02);
  - `bin-ref`, o binário por `#/parameters`, e `bin-item`, no path item
    (02);
  - `bin-json`, `bin-vnd` e `bin-textjson`, com `consumes`
    `[application/json]`, `[application/vnd.x+json]` e `[text/json]` na
    operação (05);
  - `bin-max` (`maxLength: 3`), `bin-min` (`minLength: 3`), `bin-pattern`
    (`pattern: '^a'`) e `bin-enum` (`enum: [x]`) (07);
  - `bin-nulo`, com `x-nullable: true` (08);
  - `misto`, com `consumes: [application/json, application/octet-stream]`
    (16, 17);
  - `octet`, com `consumes: [application/octet-stream]`, e `bin-def`: o
    mesmo `#/definitions/Bin` usado por uma op com `consumes:
    [application/json]` e por outra com `[application/octet-stream]` (12 e
    risco de schema compartilhado);
  - `objeto` (`{a: string}`), `str` (`type: string` sem `format`), `bin-prop`
    (objeto com propriedade binária) e `form` (`formData` com `type: file`)
    (13, 14).
- `testdata/binario-json-30.yaml`: `requestBody` binário em
  `application/json`, `application/vnd.x+json` e `text/json` (05);
  `nullable: true` (08); misto `application/json` + `application/octet-stream`
  (16); `application/octet-stream`, `*/*` e `application/*` binários (12);
  multipart e urlencoded com campo binário (13); `anyOf` de binário com
  `null` (14).
- `testdata/binario-json-31.yaml`: binário em `application/json`,
  `application/vnd.x+json` e `text/json` (05); `type: [string, "null"]` com
  `format: binary` (08); `type: string` com `contentMediaType`, sem
  `format` (14).

Globais usados: ausente, `[application/json]`, `[application/vnd.x+json]`
e `[text/json]` (05, "no topo"), e `[application/octet-stream]` (02, com
`consumes: []` na operação).

"PNG" nos testes são os 8 bytes de assinatura mais alguns bytes, gravados
num arquivo temporário para o `--input`.

## Cobertura dos critérios

"Na rede" é o que um `httptest.Server` recebeu: método, URL, headers e
corpo. "Sem envio" quer dizer contador do `httptest` igual antes e depois.
Testes de CLI e tool usam `GH_CONFIG_DIR` temporário e `keyring.MockInit`
(helper `isolate`). "Vermelho na base" é o teste que falha na `main` em
a4f18a1, antes de T04.

| Critério | Como é satisfeito | Como é verificado |
|---|---|---|
| SPEC-028-01 | `jsonBinary`: a chave `application/json` do `bin-sem` é validada como JSON | `Prepare` (T03) e CLI (T05): `1`, `true`, `{"a":"x"}`, `["a"]` e `null` recusados; o erro cita o corpo e `string`; sem envio. Vermelho na base. `null` pela tool: decisão pendente 1 |
| SPEC-028-02 | a cópia vale para todo conteúdo que o `fixBody` monta | `file-sem`, `bin-vazio`, `file-vazio`, `bin-ref` e `bin-item`, com cada global (ausente, `[application/octet-stream]` no caso de `consumes: []`): mesmos valores de 01 recusados. Vermelho na base |
| SPEC-028-03 | decodificador JSON no lugar do `FileBodyDecoder` | `--input` com `abc` (sem aspas) e com o PNG, pelo comando gerado e pelo `call`: recusa sem envio, com o mesmo tipo de motivo do `abc` no `objeto` (caracterizado em T02). Vermelho na base |
| SPEC-028-04 | `-f` monta objeto, recusado pelo tipo | `-f a=x` no comando gerado e no `call` do `bin-sem`: recusa sem envio. Vermelho na base |
| SPEC-028-05 | `JSONType` cobre `+json` e `text/json`; `+json` cai no ramo da linha 1475 | 01 e 03 em `bin-json`, `bin-vnd` e `bin-textjson`; em `bin-sem` com os globais `[application/json]`, `[application/vnd.x+json]` e `[text/json]`; e no 3.0 e no 3.1 com as três chaves. Vermelho na base |
| SPEC-028-06 | `Prepare` envia `in.Body` e o `Content-Type` de antes | `"abc"`: na rede `POST`, a mesma URL, `Content-Type: application/json` e o corpo `"abc"`, iguais ao registrado na base (T02) |
| SPEC-028-07 | restrições sobre a string decodificada | na base o corpo cru tem as aspas. Vermelhos na base, aceitos depois: `"abc"` com `maxLength: 3`, `"ab"` com `pattern: '^a'`, `"x"` com `enum: [x]`. Vermelho na base, recusado depois: `"ab"` com `minLength: 3`. Recusados antes e depois: `"abcd"` com `maxLength`, `"ba"` com `pattern`, `"y"` com `enum`. Aceito antes e depois: `"abc"` com `minLength: 3` |
| SPEC-028-08 | `Nullable` preservado na cópia; 3.1 fora de `isBinary` | CLI: `null` aceito e enviado como `null` em `bin-nulo` (2.0) e no 3.0 `nullable`; recusado sem `nullable` (01). 3.1 `[string, "null"]`: `1` recusado, `"abc"` e `null` enviados como vieram, antes e depois (caracterização T02). Tool: decisão pendente 1 |
| SPEC-028-16 | JSON escolhido (`spec.Format`) valida pela cópia | caracterização (T02): 2.0 `misto` e 3.0 misto, sem `-H`, `"abc"` sai `application/json` (se não sair JSON, parar). Depois: `1` e o PNG recusados sem envio (vermelhos na base) |
| SPEC-028-17 | a chave octet-stream não é copiada; a biblioteca segue o `Content-Type` enviado | caracterização (T02), verde na base e depois: `-H "Content-Type: application/octet-stream"` com o PNG no comando gerado e no `call` chega byte a byte com esse tipo; o `--dry-run` mostra método, URL, esse `Content-Type` e termina com os bytes do PNG, e não envia (decisão pendente 2) |
| SPEC-028-18 | recusa da biblioteca para tipo não declarado | caracterização (T02): `bin-sem` com `-H "Content-Type: application/octet-stream"` e o PNG é recusado sem envio, e o erro cita `Content-Type`. Se a base aceitar, parar e voltar à sessão principal |
| SPEC-028-09 | um caminho só (`Prepare`) | em `cmd/binario_json_test.go`, para cada caso de 01 a 08 e 16: comando gerado, `call`, tool e `--dry-run` dos dois têm o mesmo resultado (recusa, ou o mesmo método, URL, `Content-Type` e corpo), e o contador do `httptest` confere. O `-H` de 17 e 18 é só da CLI. `null` pela tool: decisão pendente 1 |
| SPEC-028-10 | `errorResult` da tool com os `Problem` de `Prepare` | tool com `1`, `{"a":"x"}` e `maxLength` excedido: `isError`, motivo com o mesmo texto do problema da CLI (o rótulo muda: `body` na tool, como hoje), sem envio |
| SPEC-028-11 | a ajuda, o `show` e a tool leem o conteúdo original | caracterização (T02): texto de `--help`, `show` e `inputSchema.properties.body` da tool em `bin-sem`, `bin-vnd`, 3.0 e 3.1 gravado na base; igual depois |
| SPEC-028-12 | só chaves JSON são copiadas | caracterização (T02): o PNG por `--input` e pela tool (caminho) em `octet`, no `bin-def` octet-stream e no 3.0 `application/octet-stream`, `*/*` e `application/*` chega byte a byte com o mesmo `Content-Type`; igual depois. O `bin-def` JSON recusa `1` depois de T04, e o octet-stream irmão segue aceitando o PNG |
| SPEC-028-13 | raiz objeto não é `isBinary` | caracterização (T02): multipart e urlencoded do 3.0, `form` (`formData`) e `bin-prop` com os valores de hoje (aceites e recusas); iguais depois |
| SPEC-028-14 | fora de `isBinary` | caracterização (T02): `objeto`: `{"a":"x"}` aceito, `1` e `abc` recusados; `str`: `"abc"` aceito, `1` recusado; `anyOf` com `null` (3.0): `"abc"` e `null` aceitos, `1` recusado; 3.1 `contentMediaType`: `"abc"` aceito, `1` recusado; iguais depois |
| SPEC-028-15 | só o `binJSON` muda | `make vet test`; diff dos testes existentes restrito a `cmd/lista_vazia_test.go` (`binJSON` e comentários de 91-92 e 264); `git diff main -- go.mod go.sum` vazio |

## Testes existentes afetados

- `cmd/lista_vazia_test.go:47-80` (`binJSON`): hoje confere que `1` chega à
  rede pelas três interfaces e aparece no `--dry-run`. Passa a conferir a
  recusa sem envio, também no `--dry-run`, e `isError` na tool. Chamadas em
  94 (`bin-sem`, `file-sem`, `bin`, `file`, sem global) e 265 (`bin` e
  `file` com cada global).
- Busca por `format: binary` e `type: file` em `testdata/` e nos
  `*_test.go`: nenhum outro corpo JSON com schema binário na raiz. Os
  outros casos são `application/octet-stream`, `*/*`, `text/plain`,
  multipart, urlencoded ou `formData`. Não executado: pode haver teste que
  dependa disso por um caminho que a busca não acha.
- `internal/mcpserver/lista_vazia_test.go` (`bin_create`, `file_create`)
  confere só descrições, que não mudam (11).

## O que roda no CI e o que fica sem verificação

- **CI do PR:** `go vet ./...`, `go test` de todos os pacotes, `-race` nos
  pacotes de sempre e o e2e com Mealie (3.1) e Gitea (2.0). Localmente, só
  `make vet test`; nada de docker nem `make e2e`.
- **e2e:** não se sabe se o Mealie ou o Gitea têm corpo JSON com schema
  `string` binário na raiz. Se tiverem e o e2e mandar valor que não é
  string, ele quebra. É o sinal a observar.
- **Lido, não executado:** o desvio de `isBinary` (linha 1461), o ramo
  `+json` (1475), a escolha do media type pelo header
  (`validate_request.go:370-377`), o `x-nullable` convertido em `Nullable`
  (conferido pelo `especialista-openapi`) e `body: null` na tool
  (`server.go:456-458`).
- **Sem verificação:** nenhuma API real com esse schema foi identificada. O
  texto exato do erro de decodificação JSON para o PNG também não foi
  conferido: ele pode citar um caractere de controle, e o `clean` do
  `problems` deve tratar isso (risco abaixo).

## Emendas (aplicadas na implementação)

No formato
`_Emenda (issue #129, 2027-01-01): ... (Autorizado pelo Ian em 2027-01-01, issue #129.)_`:

- **SPEC-024-03**: o valor que não é string no corpo binário passa a ser
  recusado, igual na operação sem `consumes` (SPEC-028-01, 02); o teste
  confere a recusa.
- **SPEC-024-15**: a exceção do corpo binário deixa de valer; a recusa não
  envia nada, também em `--dry-run` (SPEC-028-09).
- **SPEC-007-18**: no corpo JSON com schema `string` binário, o valor é
  validado como string JSON (SPEC-028). Só esclarece.

Documentação (fora de `docs/specs/`). `docs/swagger2.md`, linhas 100-101
("A binary `in: body` with a non-JSON `consumes` is the whole body as a
file."), e `docs/swagger2.pt-BR.md`, linha 94: acrescentar que um
`in: body` binário com `consumes` JSON, ou sem `consumes`, é corpo JSON.
Nele só passa uma string JSON, e um arquivo em `--input` é recusado. Com
`consumes` misto, `-H "Content-Type: application/octet-stream"` manda o
arquivo. `docs/upload.md` e o par `.pt-BR.md`: decisão pendente 3.
`CHANGELOG.md` fica para o release.

O índice (`docs/specs/README.md`) ganha a linha da SPEC-028, com o status
real, na verificação final.

## Conflitos prováveis com SPEC-026 e SPEC-027

- **SPEC-026 (#125), parâmetros e `invoke`.** A spec cita `Prepare` e o
  laço de parâmetros (`invoke.go:252-342`). Pela natureza dela, também
  deve mexer em `route()` (o `fix` dos parâmetros, 627-664) e em
  `validate`. Este plano põe a regra em arquivo próprio e muda uma linha
  de `route()` (626). O conflito textual provável é nessa linha, e é
  trivial. Há um conflito lógico possível: se a SPEC-026 trocar o `o :=
  op.Op` ou a cópia `c := *o`, a cópia dela precisa partir de
  `jsonBinary(op.Op)`. Quem juntar depois refaz em cima da `main` e roda
  os dois conjuntos de testes. Helpers de teste em `cmd` (nomes como
  `corpoArq`) podem colidir: os novos usam nomes próprios.
- **SPEC-027 (#126), `internal/spec/swagger2.go` e índice.** Não há código
  em comum: este plano não toca `swagger2.go`. As colisões são de texto:
  - linha do índice em `docs/specs/README.md`, depois da 51, onde as duas,
    mais a SPEC-026, acrescentam linha;
  - emendas em `docs/specs/SPEC-024-swagger2-lista-vazia/spec.md` e em
    `docs/specs/SPEC-007-swagger-2/spec.md`, com o `atualizado_em` delas;
  - `docs/swagger2.md` e o par `.pt-BR.md`: a SPEC-027 tira a ressalva da
    issue #126 (linhas 53-54 e 49-51), e este plano mexe perto das linhas
    100-101.

  Quem juntar por último refaz essas linhas.

## Conformidade com o briefing

- **Uma fonte.** A regra fica em `internal/invoke`, no caminho único de
  validação (`Prepare`/`validate`) da CLI, do `call`, da tool e do
  `--dry-run`.
- **Sem dependência nova:** só `kin-openapi` e a biblioteca padrão.
- **Corpo validado antes do envio** (regra do `CLAUDE.md`, SPEC-007-18).
- Não toca credencial, destino nem headers enviados; nenhum token nos
  testes (chaveiro mock).
- Nomes, ajuda, `show` e schema da tool não mudam.
- Docs com o par `.pt-BR.md`; spec e plano em português.

## Alternativas descartadas

- **Registrar um `BodyDecoder` próprio para `application/json`.** O desvio
  de `isBinary` vem antes do registro (linha 1461) e não seria alcançado.
  Além disso, o registro é global ao processo.
- **Tirar o `format: binary` no `fixBody` ou na conversão.** Mudaria a
  ajuda, o `show`, o schema da tool e o `spec.Format`, e só cobriria o 2.0
  (decisão 1 pede também 3.x).
- **Validar à parte em `Prepare`** (decodificar `in.Body` e chamar
  `VisitJSON`). Seria uma segunda regra de validação do corpo, com
  mensagens e opções próprias (regex, 3.1). A cópia reaproveita o
  validador e as mensagens de hoje.
- **Usar `mt` (o tipo escolhido) em vez do `Content-Type` enviado.**
  Contraria a decisão 4 (17 e 18).
- **Usar `spec.binaryString`** (que inclui `contentMediaType` e `type` com
  `null`). Mudaria 08 na 3.1 e 14, que não estão no desvio da biblioteca.

## Riscos

- **Schema compartilhado alterado no lugar.** Sinal: o `bin-def` ou o
  `octet` passam a recusar o PNG, ou a ajuda, o `show` ou a tool perdem o
  `format: binary` (12 e 11 em T02).
- **Base diferente da leitura em 17 ou 18.** Por exemplo, o `-H` não chega
  à validação, ou o tipo não declarado é aceito. Sinal: T02 falha. Parar e
  voltar à sessão principal, porque 17 e 18 passariam a pedir código novo.
- **Mensagem do PNG.** O erro de decodificação JSON pode repetir um byte do
  arquivo. Sinal: texto de controle na saída. `clean` deveria tratar; se
  não tratar, volta ao `revisor`.
- **Quebra de uso real** (aceita pela decisão 3): arquivo cru em `--input`
  numa op que só declara JSON passa a ser recusado. Sinal: e2e ou issue.
- **Conflito com a SPEC-026** em `route()` (acima).

## Decisões pendentes

Para o Ian, junto da aprovação do plano:

1. **`body: null` na tool.** Hoje `arguments`
   (`internal/mcpserver/server.go:456-458`) trata `body: null` como não
   informado (convenção de SPEC-017-27 e SPEC-018-26). Na tool, o `null`
   não chega como `null`: com corpo obrigatório, é recusado como
   obrigatório ausente, e não pelo tipo; com corpo opcional, sai sem corpo.
   Isso diverge do texto de SPEC-028-01 (motivo), 08 (`null` enviado) e 09
   e 10 (mesmo resultado e mesmo motivo da CLI).
   - (A) Manter a convenção: na tool, `body: null` é "corpo não
     informado". A spec ganha uma nota em 08 a 10: o `null` de 01 e 08 é
     só da CLI; pela tool, o resultado segue o `required` do corpo.
   - (B) Na tool, mandar o `null` literal quando o schema do corpo aceita
     nulo. Isso muda `server.go` e a convenção, para todo corpo.

   **Recomendação: (A).** Não muda a convenção das outras specs nem o
   código da tool, e o caso (corpo binário nulo em JSON) é raro. Com (A),
   T05 confere a tool pelo `required`. A emenda da SPEC-028 (08 a 10)
   precisa do Ian, porque o plano não edita a spec.
2. **`--dry-run` de 17 imprime o PNG cru.** `cmd/call.go:277-278` imprime o
   corpo que não é upload como veio, e hoje já é assim. **Recomendação:**
   manter (fora do escopo). O teste de 17 confere método, URL,
   `Content-Type`, o sufixo com os bytes e o contador, sem mudar a saída.
   A outra opção é resumir o corpo binário no `--dry-run`, o que pede spec
   própria.
3. **`docs/upload.md` e o par `.pt-BR.md`.** A regra vale também no 3.x
   (decisão 1), e o guia de upload fala de corpo binário. **Recomendação:**
   acrescentar uma frase ("`format: binary` under a JSON media type is a
   JSON string, not a file"). A outra opção é mudar só `docs/swagger2*.md`,
   como a spec pede.

## Decidido pelo Ian em 2027-01-01

1. (A): na tool, `body: null` continua sendo corpo não informado (SPEC-017-27, SPEC-018-26); a spec ganha uma nota nos critérios 08 a 10.
2. (A): o `--dry-run` do critério 17 imprime o arquivo cru, como hoje.
3. (A): `docs/upload.md` e o par `.pt-BR.md` ganham uma frase sobre a regra no 3.x.
