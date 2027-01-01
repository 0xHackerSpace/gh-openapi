---
id: SPEC-028
titulo: Corpo JSON com schema string binária recusa valor que não é string
status: implementada
verificacao: automatizada
origem: issue
criado_em: 2027-01-01
atualizado_em: 2027-01-01
implementado_por:
  - internal/invoke/binjson.go
  - internal/invoke/invoke.go
  - internal/spec/upload.go
---

# SPEC-028 — Corpo JSON com schema `string` binário recusa valor que não é string

Issue de origem: 0xHackerSpace/gh-openapi#129 (achado na implementação da
SPEC-024, issue #124).

## Intenção

Numa operação cujo corpo sai como JSON e cujo schema, na raiz, é `string`
com `format: binary` (no Swagger 2.0, também `type: file`), a validação
antes do envio não confere o valor. O caso registrado na issue é o Swagger
2.0 com `in: body` binário sem `consumes` (nem na operação nem no topo), e o
mesmo com `consumes: []` na operação (SPEC-024-03): o corpo sai
`application/json` e aceita qualquer coisa. `"abc"` sai certo, mas `1`
também passa pela validação e vai à rede, pelo comando gerado, pelo `call`,
pela tool MCP e no `--dry-run` (os dois casos têm teste). Pela leitura do
código, sem teste, o mesmo vale para `{"a":"x"}`, `true`, `null` e, na CLI,
para texto que não é JSON (ex.: os bytes de um arquivo dado em `--input`).

Isso contraria a SPEC-007-18 (o corpo é validado contra o schema) e a regra
do `CLAUDE.md` (parâmetros e corpo validados antes do envio). A SPEC-024 foi
emendada (SPEC-024-03 e 15) para registrar o comportamento e deixar a
correção para esta spec.

Pela leitura do código (não executado), a causa não é a falta de
`consumes`: é o schema `string` binário na raiz de um corpo enviado como
JSON. Por isso o mesmo buraco deve existir com `consumes` JSON explícito no
2.0 e com `application/json` de schema `string` binário no 3.0 e no 3.1 (ver
decisão 1).

Alternativas descartadas:

- **Mandar o corpo como arquivo.** A decisão 2 da SPEC-024 fechou que o
  binário sem `consumes` (e com `consumes: []`) sai JSON; reabrir isso é
  outra discussão.
- **Recusar a operação inteira** (sem comando nem tool). Deixa sem uso uma
  operação que aceita uma string JSON válida.
- **Só documentar.** Deixa a validação antes do envio furada num caso que a
  pessoa e o agente não têm como perceber.

## Comportamento esperado

"Corpo JSON binário" é o corpo enviado com um `Content-Type` JSON
(`application/json`, qualquer `+json` ou `text/json`; decisões 1 e 5) e
cujo schema, na raiz, é `string` com `format: binary`, inclusive o que vem
de `type: file` no Swagger 2.0. Vale no 2.0 com ou sem `consumes` e no 3.0 e
no 3.1 (decisão 1).

**A validação segue o `Content-Type` enviado de fato** (decisão 4). É o
que sai na requisição depois do `-H`: o `-H Content-Type` da pessoa passa
por cima do tipo que a extensão escolhe, e a validação usa o schema do
tipo que de fato vai. A escolha do tipo sem `-H` não muda: numa operação
que declara um tipo JSON e `application/octet-stream` juntos, o corpo sai
JSON (SPEC-006), e o arquivo cru é recusado; com `-H Content-Type:
application/octet-stream`, ele é validado e enviado como binário, byte a
byte. Numa operação que só declara tipo JSON, `-H` com um tipo que a
operação não declara não é contorno: a chamada é recusada antes do envio.
Numa operação que só declara `*/*` ou `application/*` binário, `-H
"Content-Type: application/json"` cai na chave curinga e o arquivo cru
segue aceito e enviado byte a byte (decisão 7).

**O valor é validado como string JSON.** O corpo tem de ser JSON válido e o
valor, uma string JSON. Número, booleano, objeto, lista, `null` (quando o
schema não aceita nulo) e texto que não é JSON são recusados antes do
envio, com a mensagem de validação do corpo que a extensão já usa para
outros corpos JSON. A recusa não envia nada, também no `--dry-run`.

**As restrições de string valem sobre o valor.** `minLength`, `maxLength`,
`pattern` e `enum` do schema são conferidos contra a string JSON
decodificada (sem as aspas), como em qualquer corpo JSON de schema
`string` (decisão 2). `format: binary` não impõe conteúdo à string.

**Nulo.** `null` é aceito só quando o schema aceita nulo (`x-nullable` no
2.0, `nullable` no 3.0), como em outro corpo JSON. No 3.1, `type: [string,
"null"]` com `format: binary`, e o binário dentro de `anyOf` com `null`,
já são validados hoje como qualquer corpo JSON (pela leitura): `1` é
recusado, `"abc"` e `null` são aceitos, antes e depois desta spec.

**Texto que não é JSON** (decisão 3). Na CLI, `--input` pode trazer bytes
que não são JSON. Com `Content-Type` JSON, eles são recusados como em outro
corpo JSON; a tool não tem esse caso, porque a entrada `body` já é um valor
JSON.

**O que sai na rede.** Um valor aceito sai byte a byte igual ao de hoje:
mesmo `Content-Type`, mesmo corpo.

**Três interfaces.** Comando gerado (`--input` e `-f`), `call` (`--input` e
`-f`), tool MCP (entrada `body`) e `--dry-run` aceitam e recusam os mesmos
valores. O schema publicado na entrada `body` da tool e a ajuda do comando
não mudam.

**O que não muda.** Corpo inteiro arquivo (SPEC-006, SPEC-007-28: `consumes`
ou `content` não JSON com schema binário, inclusive `*/*` e `application/*`
pela SPEC-006-34); campo binário dentro de multipart ou de formulário
(SPEC-006, SPEC-017, SPEC-021); propriedade binária dentro de um objeto
JSON (já validada como string); schema raiz que não é `string` binário;
corpo JSON com `contentMediaType` no 3.1 sem `format: binary`.

## Critérios de aceitação

Nos critérios, "op binária" é uma operação com corpo JSON binário no
alcance das decisões 1 e 5, chamada sem `-H Content-Type`. Os critérios
seguem as decisões do dono 1 a 7.

### Recusa

- **SPEC-028-01** — Swagger 2.0, `in: body` com schema
  `{type: string, format: binary}` e sem `consumes` na operação nem no
  topo: com corpo `1`, `true`, `{"a":"x"}`, `["a"]` ou `null`, a chamada é
  recusada antes do envio, com mensagem que cita o corpo e o tipo
  esperado (string); nenhuma requisição chega ao servidor.
  _Emenda (issue #129, 2027-01-01): com `null` num schema sem nulo, a
  recusa tem o motivo da biblioteca (`body: Value is not nullable`; na 3.1,
  `got null, want string`), igual ao de outro corpo JSON `string`; a
  mensagem não muda (decisão 6). (Autorizado pelo Ian em 2027-01-01, issue
  #129.)_
- **SPEC-028-02** — SPEC-028-01 vale com schema `{type: file}`, com
  `consumes: []` na operação (qualquer global, SPEC-024-03) e com o
  parâmetro `in: body` inline, em `#/parameters` e no path item.
- **SPEC-028-03** — Decisão 3: op binária com `--input` de texto que não é
  JSON (ex.: `abc`, sem aspas, ou um arquivo PNG), no comando gerado e no
  `call`: recusada antes do envio, como o texto que não é JSON num corpo
  JSON de schema objeto.
- **SPEC-028-04** — Op binária com `-f a=x` no comando gerado e no `call`
  (que monta um objeto): recusada antes do envio.
- **SPEC-028-05** — Decisões 1 e 5: SPEC-028-01 e 03 valem também no
  Swagger 2.0 com `consumes` `[application/json]`, `[application/vnd.x+json]`
  ou `[text/json]` na operação ou no topo, e no 3.0 e no 3.1 com
  `requestBody` de schema `{type: string, format: binary}` em
  `application/json`, num tipo `+json` (ex.: `application/vnd.x+json`) ou
  em `text/json`.

### Aceite e restrições

- **SPEC-028-06** — Op binária com corpo `"abc"`: aceita; a requisição sai
  com o mesmo método, URL, `Content-Type` e corpo de hoje (`"abc"`, com as
  aspas, `Content-Type` `application/json`).
- **SPEC-028-07** — Decisão 2: op binária com `maxLength: 3`: `"abc"` é
  aceito e `"abcd"` é recusado; com `minLength: 3`, `"ab"` é recusado; com
  `pattern: '^a'`, `"ba"` é recusado; com `enum: [x]`, `"y"` é recusado. As
  contagens não incluem as aspas.
- **SPEC-028-08** — Op binária com schema que aceita nulo (`x-nullable:
  true` no 2.0, `nullable: true` no 3.0): `null` é aceito e enviado; sem
  isso, `null` é recusado (SPEC-028-01). No 3.1, com `type: [string,
  "null"]` e `format: binary` em `application/json`: `1` é recusado sem
  envio; `"abc"` e `null` são aceitos e enviados como vieram.
  _Emenda (issue #129, 2027-01-01): na tool, `body: null` segue sendo
  corpo não informado (SPEC-017-27, SPEC-018-26): o `null` de SPEC-028-01
  e 08 é só da CLI; pela tool, o resultado segue o `required` do corpo
  (obrigatório: recusado como obrigatório ausente; opcional: sai sem
  corpo). Vale também para 09 e 10. (Autorizado pelo Ian em 2027-01-01,
  issue #129.)_

### `Content-Type` enviado de fato

- **SPEC-028-16** — Decisão 4: operação com `in: body` de schema binário e
  `consumes: [application/json, application/octet-stream]` no 2.0 (ou, no
  3.x, `requestBody` com esses dois tipos e schema binário), sem `-H`: o
  corpo sai JSON; `"abc"` é aceito com `Content-Type` `application/json`, e
  `1` e um arquivo PNG dado em `--input` são recusados sem envio.
- **SPEC-028-17** — Decisão 4: na operação de SPEC-028-16, com `-H
  "Content-Type: application/octet-stream"` no comando gerado e no `call`,
  o PNG dado em `--input` é aceito e chega ao servidor byte a byte, com
  esse `Content-Type`; o `--dry-run` mostra a mesma requisição e não envia.
- **SPEC-028-18** — Decisão 4: numa op binária que só declara tipo JSON
  (ex.: 2.0 sem `consumes`), `-H "Content-Type: application/octet-stream"`
  com o PNG em `--input` é recusado antes do envio (tipo não declarado na
  operação).

### Três interfaces e saídas

- **SPEC-028-09** — Para os mesmos valores, comando gerado, `call`, tool
  MCP e `--dry-run` do comando gerado e do `call` têm o mesmo resultado
  (recusa, ou a mesma requisição), conferido por um `httptest` que conta as
  requisições em cada caso de SPEC-028-01 a 08 e 16. O `-H` de SPEC-028-17
  e 18 é só da CLI: a tool não tem `-H`. `body: null` na tool: ver a
  emenda de SPEC-028-08.
- **SPEC-028-10** — Na tool, a recusa volta como erro da tool
  (`isError`), com o mesmo motivo da CLI, e não envia nada. `body: null`
  na tool: ver a emenda de SPEC-028-08.
- **SPEC-028-11** — A ajuda do comando gerado, o `show` e o schema da
  entrada `body` da tool de uma op binária são iguais aos de antes desta
  spec.

### O que não muda

- **SPEC-028-12** — Corpo inteiro arquivo (SPEC-007-28, SPEC-006: 2.0 com
  `consumes: [application/octet-stream]` e schema binário; 3.x com
  `application/octet-stream`, `*/*` ou `application/*` binário): envia byte
  a byte o mesmo de antes, inclusive conteúdo que não é JSON.
  _Emenda (issue #129, 2027-01-01): vale também com `-H "Content-Type:
  application/json"` na operação que só declara `*/*` ou `application/*`
  binário (decisão 7). (Autorizado pelo Ian em 2027-01-01, issue #129.)_
- **SPEC-028-13** — Campo binário em multipart, em formulário urlencoded e
  em `formData` do 2.0, e propriedade binária dentro de objeto JSON: mesmo
  resultado de antes desta spec.
- **SPEC-028-14** — Corpo JSON cujo schema raiz não é `string` binário,
  com o mesmo resultado antes e depois desta spec:
  schema objeto: `{"a":"x"}` aceito, `1` e `abc` (sem aspas) recusados;
  `string` sem `format: binary`: `"abc"` aceito, `1` recusado;
  `anyOf` de `string` binário com `null`: `"abc"` e `null` aceitos, `1`
  recusado; 3.1 com `type: string` e `contentMediaType` sem
  `format: binary`: `"abc"` aceito, `1` recusado.
- **SPEC-028-15** — Os testes existentes passam, salvo os que conferem que
  o valor que não é string é aceito no corpo binário (hoje o caso `1` de
  SPEC-024-03 e 15), ajustados a esta spec; `go.mod` e `go.sum` sem diff
  contra a `main`.

## Compatibilidade

Mudanças para quem usa a extensão hoje (`main` em a4f18a1), só em op
binária (corpo JSON com schema raiz `string` binário):

- **O caso mais provável de quebra: arquivo de verdade pelo `--input`.**
  Pela leitura, hoje os bytes de um arquivo (PNG, PDF...) dado em `--input`
  numa op binária vão à rede crus, com `Content-Type` `application/json`, e
  um servidor que ignora o `Content-Type` os aceita. Spec 2.0 com
  `type: file` em `in: body` e `consumes` global JSON (ou sem `consumes`)
  cai aqui. Pela decisão 3, essa chamada **passa a ser recusada**, e
  mandar "como string JSON" não serve para bytes arbitrários. As saídas
  dependem do que a operação declara:
  - **Sem nenhum tipo JSON** no `consumes` (ou no `content`): declarar na
    spec um tipo não JSON (ex.: `application/octet-stream`) faz o corpo
    virar arquivo inteiro (SPEC-007-28, coberto por teste da SPEC-024).
  - **JSON e não JSON juntos** (ex.: `[application/json,
    application/octet-stream]`): o corpo sai JSON e o arquivo cru é
    recusado (SPEC-028-16); o contorno é `-H "Content-Type:
    application/octet-stream"` na CLI, que manda o arquivo byte a byte
    (SPEC-028-17). Pela tool não há contorno.
  - **Só tipo JSON**: o `-H` não serve (SPEC-028-18); só mudando a spec.
- Quem hoje usa `-H Content-Type` com um tipo não JSON na operação mista
  passa a ter o corpo validado pelo schema desse tipo (decisão 4), como o
  arquivo inteiro.
- Chamada com valor JSON que não é string (número, booleano, objeto,
  lista, `null` sem nulo no schema, `-f`) **passa a ser recusada** antes do
  envio, pela CLI e pela tool. Script ou cliente MCP que manda esse valor
  hoje e recebe resposta da API quebra. A saída é mandar o valor como
  string JSON (`"..."`); não há flag para manter o comportamento antigo.
- Decisão 2: com `minLength`, `maxLength`, `pattern` ou `enum` no schema, o
  resultado pode mudar nos dois sentidos, porque a conferência passa a ser
  sobre a string sem as aspas (pela leitura, hoje é sobre o corpo cru, com
  as aspas; não executado).
- Decisões 1 e 5: a mudança atinge também 2.0 com `consumes` JSON
  explícito e 3.0/3.1 com corpo binário em `application/json`, `+json` ou
  `text/json`, não só o 2.0 sem `consumes`.
- Nada muda no que sai na rede para valor aceito, no corpo arquivo, em
  multipart, formulário, nomes, ajuda, `show` e schema da tool.

## Fora de escopo

- Mudar o formato do corpo binário sem `consumes` (segue JSON, decisão 2 da
  SPEC-024) ou o `Content-Type` escolhido.
- Conferir conteúdo de `format: binary` (base64 ou outro) na string.
- Mudar o schema publicado na tool ou a ajuda do comando para esse caso.
- Aviso no `api add` ou no `show` sobre corpo JSON binário.
- Validação de resposta.

## Questões em aberto

**[RESOLVIDA] 1. Alcance.** A issue fala do 2.0 sem `consumes`, mas
pela leitura o que abre o buraco é o schema `string` binário na raiz de um
corpo enviado como JSON, qualquer que seja a origem.
(A) Todo corpo enviado como JSON com schema raiz `string` binário: 2.0 sem
`consumes`, com `consumes: []` e com `consumes` JSON explícito; 3.0 e 3.1
com `application/json` (ou `+json`, `text/json`) e esse schema.
(B) Só o Swagger 2.0 (sem `consumes`, `consumes: []` e `consumes` JSON).
(C) Só o caso da issue: 2.0 sem `consumes` e com `consumes: []`.
**Recomendação: (A).** Uma regra só, a mesma causa, e a SPEC-007-18 e o
`CLAUDE.md` já dizem que todo corpo é validado antes do envio; (B) e (C)
deixariam o mesmo valor aceito ou recusado conforme a versão da spec ou a
origem do `Content-Type`. O custo é a mudança chegar também a specs 3.x
com esse schema (raro: binário em `application/json` é incomum).
SPEC-028-05 está escrito por (A); com (B), 05 fica só com o 2.0 e o 3.x
entra em SPEC-028-14; com (C), 05 sai e os casos de `consumes` JSON
explícito e 3.x entram em 14.

**[RESOLVIDA] 2. Restrições de string.** Além do tipo, o schema
binário pode ter `minLength`, `maxLength`, `pattern` e `enum`.
(A) Conferir todas contra a string decodificada, como em qualquer corpo
JSON de schema `string`.
(B) Conferir só o tipo (string JSON) e manter as outras como hoje.
**Recomendação: (A).** É o que "validado contra o schema" (SPEC-007-18)
quer dizer, e manter (B) preservaria uma contagem que, pela leitura, inclui
as aspas do JSON. SPEC-028-07 está escrito por (A); com (B), 07 sai e
vira "mesmo resultado de antes" em SPEC-028-14.

**[RESOLVIDA] 3. Texto que não é JSON no `--input`.** Pela
leitura, hoje a CLI manda crus, como `application/json`, os bytes de
`--input` que não são JSON (inclusive um arquivo de verdade) numa op
binária. A issue pede recusar "valor que não é string", o que não diz se
esses bytes contam.
(A) Recusar: numa op binária só passa uma string JSON, como em qualquer
corpo JSON, que já recusa texto que não é JSON.
(B) Recusar só valor JSON que não é string; texto que não é JSON segue
indo cru, como hoje.
**Recomendação: (A).** A decisão 2 da SPEC-024 diz que esse corpo é JSON;
mandar bytes que não são JSON com `Content-Type` `application/json` é um
pedido malformado, e a tool e a CLI ficam com a mesma regra. O custo é
quebrar quem hoje manda arquivo assim (ver "Compatibilidade"); a saída é
declarar `consumes` não JSON na spec. SPEC-028-03 está escrito por (A); com
(B), 03 vira "mesmo resultado de antes" (bytes crus na rede) e entra em
SPEC-028-14, e a CLI e a tool deixam de ter o mesmo conjunto de entradas.

## Decisões do dono

1. **Alcance.** (A): todo corpo JSON cujo schema raiz é string binária, no 2.0 com ou sem `consumes` e na 3.0/3.1 com `application/json`. Decidido pelo Ian em 2027-01-01.
2. **Restrições de string.** (A): `maxLength`, `pattern`, `enum` e as demais são conferidas sobre a string decodificada. Decidido pelo Ian em 2027-01-01.
3. **Texto que não é JSON no `--input`.** (A): recusado; quem manda arquivo cru declara um `consumes` não JSON (SPEC-007-28). Decidido pelo Ian em 2027-01-01.
4. **A validação segue o `Content-Type` enviado de fato.** É o tipo que vai na requisição depois do `-H`, que passa por cima do escolhido pela extensão. Na operação que aceita JSON e `application/octet-stream` juntos, o arquivo cru passa com `-H Content-Type: application/octet-stream` e é recusado sem ele. A saída "declarar um `consumes` não JSON" da decisão 3 vale para a operação sem nenhum tipo JSON; o caso misto e o contorno do `-H` têm critérios próprios (SPEC-028-16 a 18). Decidido pelo Ian em 2027-01-01.
5. **Emenda à decisão 1: tipos `+json` e `text/json`.** A regra vale também para os tipos `+json` e `text/json`, não só `application/json` (SPEC-028-05). Decidido pelo Ian em 2027-01-01.
6. **Motivo de `null` sem nulo.** Com `null` num schema sem nulo, a recusa tem o motivo da biblioteca (`body: Value is not nullable`; na 3.1, `got null, want string`), igual ao de outro corpo JSON `string`; a mensagem não muda (emenda de SPEC-028-01). Decidido pelo Ian em 2027-01-01.
7. **Curinga binário com `-H` JSON.** Operação que só declara `*/*` ou `application/*` binário, chamada com `-H "Content-Type: application/json"`, continua mandando o arquivo cru (SPEC-028-12). Decidido pelo Ian em 2027-01-01.

## Emendas necessárias

A fazer quando esta spec for aprovada, no formato
`_Emenda (issue #129, AAAA-MM-DD): ... (Autorizado pelo Ian em AAAA-MM-DD, issue #129.)_`:

- **SPEC-024-03**: o valor que não é string no corpo binário passa a ser
  recusado, igual na operação sem `consumes` (SPEC-028-01, 02); o teste
  confere a recusa.
- **SPEC-024-15**: a exceção do corpo binário deixa de valer; a recusa não
  envia nada, também em `--dry-run` (SPEC-028-09).
- **SPEC-007-18**: no corpo JSON com schema `string` binário, o valor é
  validado como string JSON (SPEC-028). Só esclarece; o texto já pede a
  validação.

Documentação fora de `docs/specs/` (o plano confirma): `docs/swagger2.md` e
`docs/swagger2.pt-BR.md`, se citarem o corpo binário sem `consumes`.

## Notas de estado

Implementada em 2027-01-01 (`implementador`), sobre a `main` em a4f18a1;
o PR #133 foi refeito sobre a `main` em 68d434d.
`internal/invoke/binjson.go`: `jsonBinary` devolve, só para a validação,
uma cópia da operação em que as chaves JSON do corpo (`spec.JSONType`:
`application/json`, `+json`, `text/json`) com schema `string` +
`format: binary` na raiz levam uma cópia rasa do schema sem o `format`;
as outras chaves e o documento não mudam. `route()` usa a cópia
(`internal/invoke/invoke.go`, uma linha). `spec.JSONType` fica em
`internal/spec/upload.go`.

Exercitado por teste (`go test`, `-race` em `cmd`, `invoke`, `mcpserver`):
01 a 18. Testes: `cmd/binario_json_test.go` (caracterização de 06, 08 na
3.1, 11 a 14 e 16 a 18, verde antes e depois; três interfaces e
`--dry-run` de 01 a 08 e 16, vermelho antes),
`internal/invoke/binjson_test.go` (`Prepare` direto e schema compartilhado
intacto no mesmo documento), `internal/mcpserver/binario_json_test.go` (10
e 11) e `internal/spec/upload_test.go` (`JSONType`); fixtures
`testdata/swagger2-binario-json.yaml`, `testdata/binario-json-30.yaml` e
`testdata/binario-json-31.yaml`. Teste existente ajustado: só `binJSON` em
`cmd/lista_vazia_test.go` (o `1` passa a ser recusado sem envio).

Com `null` num schema sem nulo, o motivo é o de qualquer corpo JSON
`string` (`body: Value is not nullable`; na 3.1, `got null, want string`),
fixado pelo teste (decisão 6). Também conferidos: `bin-ref` e `bin-item`
sem `consumes`; `format: binary` com `contentMediaType` em chave JSON na
3.1 (recusa como op binária); sem mudança, `format: byte` e `+json` com
schema objeto; `*/*` e `application/*` binários com `-H` JSON mandam o
arquivo cru (decisão 7).

Não exercitado: e2e (Mealie e Gitea); API real com corpo JSON de schema
`string` binário; clientes MCP reais. O `--dry-run` de 17 imprime o
arquivo cru, como antes (decisão 2 do plano).

Rascunho anterior:

Rascunho de 2027-01-01 (`produto`), da `main` em a4f18a1. Ajustada no
mesmo dia, depois da aprovação: decisões 4 e 5, SPEC-028-05 (tipos `+json`
e `text/json`), 08 e 14 com resultado fixo, 16 a 18 novos (tipo misto e
`-H`), compatibilidade e notas (`kin-openapi` v0.154.0, `type: file` em
`in: body`).

Lido: `CLAUDE.md`, `docs/specs/README.md`, o modelo, SPEC-024 inteira,
SPEC-007-18, 19 e 28, trechos de SPEC-006 e SPEC-021. Código lido para
situar o problema (não é o COMO):

- `internal/spec/swagger2.go` (`fixBody`): `in: body` sem `consumes`, ou com
  `consumes: []`, vira `application/json` com o schema do parâmetro. A
  biblioteca converte `type: file` em `string` + `format: binary`.
  `type: file` no schema de `in: body` não é válido no Swagger 2.0 (só em
  `formData` e na raiz do schema de resposta); a extensão o aceita por
  tolerância, e esta spec o trata como o binário.
- `internal/spec/upload.go` (`Format`): `application/json` é escolhido
  como JSON mesmo com schema binário; o corpo só vira arquivo quando não há
  tipo JSON nem multipart (linhas 84-86); `*/*` e `application/*` binários
  viram arquivo (SPEC-006-34).
- `internal/invoke/invoke.go`: o `-H` da pessoa entra em `extra` (linhas
  354-356) e é aplicado depois do `Content-Type` escolhido (linhas
  388-390), passando por cima dele; a validação lê o `Content-Type` da
  requisição.
- `internal/invoke/invoke.go` (`validate`): o corpo passa pela validação de
  requisição da `kin-openapi` v0.154.0. Em
  `openapi3filter/req_resp_decoder.go`, `decodeBody` desvia para
  `FileBodyDecoder` quando o schema é `string` + `format: binary` (`isBinary`,
  linha 1461, antes do ramo `+json`), antes de olhar o `Content-Type`; o decoder devolve os bytes crus como
  string, e o `VisitJSON` confere uma string. Isso confirma a hipótese da
  issue por leitura e explica por que qualquer corpo passa (inclusive texto
  que não é JSON) e por que `maxLength` e afins contariam as aspas.
  `isBinary` exige o tipo exatamente `string`: `type: [string, null]` no 3.1
  e `anyOf` com `null` não entram no desvio.
- `cmd/call.go` e `cmd/generated.go`: `--input` vai como os bytes do
  arquivo (só o corpo inteiro arquivo vira upload); `-f` monta um objeto
  JSON, sem recusa prévia por o schema do corpo não ser objeto.
- `x-nullable` do 2.0: a `openapi2conv` da `kin-openapi` v0.154.0 o
  converte em `Nullable` (linha 658, conferido pelo `especialista-openapi`).
- `internal/mcpserver/schema.go`: a entrada `body` do corpo JSON usa o
  schema convertido (`type: string`, `format: binary`, pela leitura); a
  tool aceita `1` hoje, segundo o teste `binJSON`.
- Testes que conferem o aceite de hoje: `cmd/lista_vazia_test.go`
  (`binJSON`, casos `bin-sem`, `file-sem`, `bin`, `file`) e a fixture
  `testdata/swagger2-lista-vazia-global.yaml`.

Não verificado:

- Nada foi executado (sem `Bash`): a causa, o aceite de texto que não é
  JSON, de `-f` e de `null`, a contagem com aspas em `maxLength`, e o mesmo
  buraco com `consumes` JSON explícito e no 3.0/3.1 vêm só da leitura. Só o
  2.0 sem `consumes` e com `consumes: []` têm teste (o `binJSON`, com `"abc"`
  e `1`).
- SPEC-028-16 a 18 (tipo misto e `-H Content-Type`) vêm da leitura de
  `invoke.go` e `upload.go` e da decisão 4; nenhum desses casos foi
  executado, inclusive a recusa do `-H` com tipo não declarado (18).
- `internal/mcpserver/lista_vazia_test.go` não foi lido.
- Se `docs/swagger2.md` cita esse caso.
- Nenhuma API real com corpo JSON de schema `string` binário foi
  identificada.
