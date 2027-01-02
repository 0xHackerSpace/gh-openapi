---
spec: SPEC-029
criado_em: 2027-01-02
atualizado_em: 2027-01-02
---

# Plano — SPEC-029

Aprovado pelo Ian em 2027-01-02, com a recomendação (A) da decisão pendente 1 (demanda 32; seção "Decidido pelo Ian em 2027-01-02" no fim); implementação antes das SPEC-030 e 031.

Escrito pelo `planejador` a partir da spec aprovada em 2027-01-02
(decisões 1 a 7, issue #131) e da `main` em 0ebeb9a. O plano não reabre
nenhuma decisão. O que ele leva ao Ian está em "Decisões pendentes", no
fim. Nada foi executado para escrever este plano: tudo vem da leitura do
código. A T01 confere a leitura antes da correção.

**Revisão:** a mudança toca a credencial. O header `Authorization`
declarado como parâmetro deixa de ser entrada da CLI e da tool, e o
`call -p Authorization=v` passa a ser recusado (decisões 1 e 2). Por isso
o `seguranca` entra na revisão, além do `revisor` e do `verificador`. O
`especialista-openapi` confere a regra de ignorar, a comparação sem caixa
pela forma canônica e a substituição do path item pela operação (decisões
3, 6 e 7).

## Abordagem

Os dois defeitos nascem no mesmo ponto: a lista de parâmetros da
operação, `spec.Operation.Params`, montada em `spec.Operations`
(`internal/spec/spec.go:616-622`). Todo consumidor lê essa lista:
`catalog.params`, `invoke.Prepare`, `spec.Destinations`,
`spec.Qualified`, `cmd/call.go`, `cmd/show.go` e, pelo catálogo, o schema
da tool. A correção fica ali. O header ignorado sai de `Params` e vai a um
campo novo, `Operation.Ignored`. O header repetido só na caixa vira um só
em `Params`. Assim, flag, `-p`, propriedade da tool, homônimos e envio
mudam juntos, sem regra nova em cada interface.

A exceção é a validação. `invoke.route` (`invoke.go:681-734`) monta a
rota do `openapi3filter` com os parâmetros crus do path item e da
operação, e não com `Params`. O `openapi3filter` junta os dois por
`GetByInAndName`, com caixa exata, e lê o header pela forma canônica
(`openapi3filter/validate_request.go`, l. 62-68). Por isso `route` usa a
mesma regra de substituição de `Operations`. Sem isso, o `X-A` do path
item seguiria conferindo `--x-a 7` (SPEC-029-16).

### 1. Regra única: `internal/spec/ignorados.go` (novo)

```go
// IgnoredHeader diz se p é um header que a OAS manda ignorar: in header e
// nome Accept, Content-Type ou Authorization, sem caixa, pela forma
// canônica, como o openapi3filter (SPEC-029, decisões 1 e 3). Vale com
// schema ou com content (SPEC-029-22).
func IgnoredHeader(p *openapi3.Parameter) bool

// Replaces diz se p, do path item, é substituído por um parâmetro de ops,
// da operação: mesmo in e mesmo nome, com caixa exata, e em header sem
// caixa (decisão 6).
func Replaces(ops openapi3.Parameters, p *openapi3.Parameter) bool

// IgnoredKey diz se a chave de -p aponta um header ignorado da operação:
// <nome> ou header:<nome>, nome sem caixa contra op.Ignored. A chave que é
// nome de parâmetro de op.Params não é (SPEC-029-12). Devolve o nome
// declarado.
func IgnoredKey(op Operation, key string) (string, bool)
```

`IgnoredHeader` usa `http.CanonicalHeaderKey`. Nome que só contém um dos
três (`Accept-Language`, `X-Accept`, `Content-Type-Options`) tem outra
forma canônica e não casa (SPEC-029-14).

### 2. Lista da operação: `internal/spec/spec.go`

`Operation` ganha dois campos:

```go
Ignored openapi3.Parameters // headers ignorados (SPEC-029): um por nome sem caixa, na ordem da declaração
Folded  openapi3.Parameters // headers do mesmo nível que repetem, só na caixa, um de Params (decisão 7)
```

`Operations` (l. 615-623) passa a montar `Params` assim:

1. **Substituição (decisão 6).** O parâmetro do path item sai quando
   `Replaces(op.Parameters, p)`. Para path, query e cookie, a regra é a de
   hoje. Para header, passa a ser sem caixa. O `X-A` do path item sai
   diante do `x-a` da operação, em qualquer ordem.
2. **Header ignorado.** O parâmetro com `IgnoredHeader` não entra em
   `Params`. Ele vai a `Ignored`, com um item por nome sem caixa. O
   primeiro visto fica, e a operação é vista antes do path item, então o
   dela vence (SPEC-029-19).
3. **Mesmo nível (decisão 7).** Entre os headers que restam, o primeiro
   declarado de cada nome sem caixa fica em `Params`. Os outros vão a
   `Folded`. Se algum deles for `required`, o que fica é uma cópia rasa do
   `*openapi3.Parameter` com `Required: true`. O documento não muda.

Com isso, `Destinations` e `Qualified` (`homonimos.go`) não mudam. O
header ignorado deixa de ser destino real, e o query `Accept` ao lado do
header `Accept` fica com destino único (SPEC-029-12). No caso do
SPEC-029-18, sobram o header `x-a` e o query `x-a`, homônimos como na
SPEC-026. A flag é `--header-x-a` e `--query-x-a`, igual à da operação
sem o `X-A` do path item.

`swagger2.go` não muda. A 2.0 chega a `Operations` já convertida pela
`openapi2conv` (SPEC-029-15). `effective2` e `fix2` (l. 328, 452, 464)
seguem com caixa exata. Eles conferem corpos e marcam o
`collectionFormat`, que não dependem desta regra.

### 3. Envio e validação: `internal/invoke/invoke.go`

- **`Prepare`.** O laço dos parâmetros (l. 298-392) não vê mais o header
  ignorado. O `extra.Set` do `Content-Type` do parâmetro deixa de existir,
  e o `Content-Type` fica o do corpo (l. 433-442) ou o do `-H` (l.
  409-411), como hoje. O corpo é validado pelo `mt` do corpo
  (SPEC-029-05). O `Accept` e o `Authorization` só vão pelo `-H` e pela
  credencial (`attach`, sem mudança).
- **`route` (l. 681-734).** `fix(item.Parameters)` tira o parâmetro do
  path item com `spec.Replaces(o.Parameters, p)`. Só o header em outra
  caixa muda de fato: o resto o `openapi3filter` já pula. Os dois do mesmo
  nível ficam na rota, e o `openapi3filter` confere o valor único contra
  os dois schemas e os dois `required` (decisão 7). O header ignorado fica
  na rota: o `openapi3filter` já o pula, inclusive o `required`.
- **Nome do problema.** O erro do segundo do mesmo nível sai com o nome
  dele (`x-a`). Uma função nova, `canonical(op, ps []Problem)`, troca o
  nome do problema de header pelo nome de `Params` que casa sem caixa. Ela
  roda em `validate` antes de `filtered` (l. 642 e 650). Com isso,
  `optionalAbsent` acha o parâmetro que ficou, com o `Required` juntado, e
  `genLabel`, `callLabel` e o `label` da tool dão `--x-a`, `-p X-A` e
  `X-A` sem mudança.
- **Avisos de `pattern` (l. 458-472).** Com o header de `Params`
  informado, os schemas de `Folded` de mesmo nome sem caixa entram em
  `schemas`. Assim, o `pattern` que a extensão não confere no segundo
  também avisa.
- **`Input`** não muda. `TestInputSemPular` segue igual.

### 4. Catálogo: `internal/catalog/catalog.go`

Sem mudança de código. `params` lê `o.Params`: o header ignorado não vira
`Param`, e os dois do mesmo nível viram um só, sem repetir `norm(nome)`.
Por isso `X-A` ganha `--x-a` (SPEC-029-16, 17). O `Param.Credential` de
`Authorization` deixa de existir, porque ele não está mais em `Params`.
O header do `apiKey` (`X-API-Key`) segue `Credential` (SPEC-029-09).

### 5. Comando gerado e `call`: `cmd/`

- **`cmd/ignorados.go` (novo).**

  ```go
  // ignoredHint diz por onde enviar o header ignorado: com esquema
  // enviável naquele header, o texto de credencial (headerHint); senão, o -H.
  // api vazio (call com spec por caminho): só o -H.
  func ignoredHint(api string, doc *openapi3.T, name string) string

  // ignoredWhy é o motivo por nome: Content-Type vem do corpo, Accept das
  // respostas, Authorization dos esquemas de segurança.
  func ignoredWhy(name string) string
  ```

- **`-p` do gerado (`generated.go` l. 297-327) e do `call` (`call.go` l.
  119-137).** Antes de `spec.Qualified`, cada chave passa por
  `spec.IgnoredKey`. Se casar, a chamada é recusada sem requisição, também
  com `--dry-run` (o laço vem antes de `execute`). Texto proposto, sem o
  valor:

  ```
  -p Accept refused: the spec declares the header Accept, but OpenAPI says to ignore it (it comes from the responses); use -H "Accept: ..."; nothing was sent
  ```

  Com esquema enviável no header, o fim é o `headerHint` de hoje
  (`use gh openapi api login a, the GH_OPENAPI_TOKEN_A variable or -H
  "Authorization: ..."`, SPEC-029-08). O ramo de credencial de hoje
  (`generated.go` l. 306-310 e 316-320) fica para o header do `apiKey`.
- **Ajuda (`generated.go` l. 643-681).** O bloco `Parameters:` aparece
  também quando só há `Ignored`. Depois dos parâmetros, uma linha por item
  de `e.Op.Ignored`:

  ```
    (ignored)   header Content-Type: ignored by the spec (OpenAPI: it comes from the request body); use -H "Content-Type: ..."
  ```

  A linha da credencial segue a mesma regra de `ignoredHint`. A linha de
  autenticação (`authHelp`) não muda (SPEC-029-08).
- **`show` (`show.go` l. 56-73).** O mesmo, com o formato de coluna do
  `show`: `  %-20s %-7s ignored by the spec (...); use ...`. A condição do
  bloco passa a `len(o.Params) > 0 || len(o.Ignored) > 0`. O `show` da API
  registrada usa `entry.Name` como `api`. Na spec por caminho, `api` fica
  vazio.

### 6. Tool MCP: `internal/mcpserver`

Sem mudança de código. `build` (`schema.go` l. 101-137) lê `e.Params`:
sem o header ignorado, não há propriedade, nem `header_...`. `arguments`
(`server.go` l. 476-481) já recusa a chave desconhecida com `unknown
parameter: <chave>`, sem o valor (SPEC-029-10). No mesmo nível, a
propriedade é a do primeiro declarado, com o schema dele e o `required`
juntado. O valor é conferido contra os dois schemas no `Prepare`. A
descrição da tool não cita o header ignorado (decisão 5).

### 7. Credencial

| Entrada | Hoje (leitura) | Depois |
|---|---|---|
| gerado `--authorization` | existe se nenhum esquema enviável usa `Authorization` | flag desconhecida |
| gerado `-p Authorization=v` | recusado com `headerHint` se há esquema; senão, enviado | recusado, `ignoredHint` |
| `call -p Authorization=v` | enviado; login não vai (SPEC-016-15) | recusado, `ignoredHint` |
| tool `{"Authorization": "v"}` | aceito se nenhum esquema usa o header | `unknown parameter`, sem requisição |
| `-H "Authorization: ..."` | vence a credencial (SPEC-003-24) | igual |
| login, variável | `attach` | igual |

Sem `securitySchemes`, `credential.Schemes` devolve o `bearer` padrão em
`Authorization` (`credential.go:77-78`). Então, no `/h` da spec (sem
segurança), o `Authorization` já é `Credential` hoje: sem flag, fora da
tool e recusado no `-p` do gerado. Só o `call -p` o envia. Isso contradiz
SPEC-029-01 (a) e (c) para esse header. A T01 grava o que for visto, e os
testes rodam também numa **variante** de `/h` em que a spec tem um
`apiKey` em `X-Key` e `security: []`. Nela, o `Authorization` não é
credencial, e o caso descrito pela spec acontece (decisão pendente 1).

### 8. Testes

Molde YAML 3.1 inline em `cmd/ignorados_test.go`, gravado em
`t.TempDir()` e registrado como `h`, no padrão de `cmd/homonimos_test.go`.
Operações `POST /h` e `POST /c` (controle), como na spec. Três variantes
do documento:

- **sem** `components` (o `/h` literal da spec);
- **`X-Key`**: `securitySchemes: {k: {type: apiKey, in: header, name:
  X-Key}}` e `security: []`;
- **`bearer`**: `bearerAuth` com `security: [{bearerAuth: []}]`, para
  SPEC-029-08.

Variantes por parâmetro: os três headers com `required: true`; o
`Authorization` com `pattern: ^(?!z).*$`; os nomes `accept`,
`CONTENT-TYPE` e `authorization`; os três declarados com `content`.
Fixtures à parte para SPEC-029-12, 14, 15 (Swagger 2.0) e 16 a 19. Nenhuma
fixture de `testdata/` é alterada.

"Sem requisição" é o contador do `novoDestino`. "Igual à do controle"
compara `visto` (método, URI, headers e corpo). Valores dos testes de
recusa são sentinelas (`SENTINELA-029`), e o teste confere que o texto do
erro não os contém.

Os testes de `cmd` usam `isolate(t)` (com `GH_CONFIG_DIR` temporário),
`chaveiro(t)` (`keyring.MockInit`), `novoDestino` e, na tool,
`servir`/`chamarTool`. Nada de docker, Mealie ou e2e.

**Vermelho na base:** os testes de CLI e tool falham por assert na
0ebeb9a: `--accept` existe, `-p Accept=v` é enviado, a tool aceita
`Content-Type`. Os unitários de `spec` falham por compilação
(`IgnoredHeader`, `Operation.Ignored`).

## Artefatos

| Arquivo | Ação | Papel |
|---|---|---|
| `internal/spec/ignorados.go` | criar | `IgnoredHeader`, `Replaces`, `IgnoredKey` |
| `internal/spec/ignorados_test.go` | criar | os três nomes em qualquer caixa, nomes parecidos, `content`, `Replaces` por `in`, `IgnoredKey` com `header:` e com query de mesmo nome |
| `internal/spec/spec.go` | alterar | `Operation.Ignored`, `Operation.Folded`; `Operations` com substituição sem caixa em header, header ignorado fora de `Params`, mesmo nível com `Required` juntado |
| `internal/spec/spec_test.go` | alterar | `Operations`: ordem, path item contra operação nas duas caixas, mesmo nível, ignorado repetido |
| `internal/invoke/invoke.go` | alterar | `route` com `spec.Replaces`; `canonical` antes de `filtered`; `pattern` de `Folded` nos avisos |
| `internal/invoke/ignorados_test.go` | criar | `Prepare`: `Content-Type` do corpo, header ignorado `required` não recusa, 16 só contra o `integer`, 17 contra os dois e `required` juntado, nome do problema |
| `internal/catalog/catalog_test.go` | alterar | `TestParametroDeCredencialSemFlag`: `Authorization` fora de `Params` e em `Op.Ignored`; `X-API-Key` segue `Credential`. A segunda metade (header e query `authorization`, sem `securitySchemes`) ficaria verde sem conferir nada: passa a conferir o header em `Op.Ignored` e o query sem `Credential`, com `--authorization` |
| `cmd/ignorados.go` | criar | `ignoredHint`, `ignoredWhy` |
| `cmd/generated.go` | alterar | `-p` com `spec.IgnoredKey`; linhas `(ignored)` na ajuda |
| `cmd/call.go` | alterar | `-p` com `spec.IgnoredKey` |
| `cmd/show.go` | alterar | linhas dos ignorados; bloco com só ignorados |
| `cmd/ignorados_test.go` | criar | caracterização (T01); CLI, `--dry-run`, tool, credencial, caixa, Swagger 2.0, mesmo nível, compatibilidade |
| `cmd/cmd_test.go` | alterar | `TestCallAuthorizationPorParametro`: `-p authorization=meu` passa a `-H "Authorization: meu"`; o que ele confere (o header não segue o redirect) continua |
| `docs/comandos-gerados.md`, `.pt-BR.md` | alterar | header ignorado e header repetido só na caixa, depois do parágrafo das flags (l. 71-92) |
| `docs/servidor-mcp.md`, `.pt-BR.md` | alterar | l. 99-103: sem propriedade para `Accept`, `Content-Type` e `Authorization` |
| `docs/limitacoes.md`, `.pt-BR.md` | alterar | item novo: os três headers só por `-H` e pela credencial |
| `docs/login-token.md`, `.pt-BR.md` | alterar | l. 129-137 (`Authorization` declarado é ignorado; `call -p` recusado). A l. 108 fica: headers de `-p` (ex.: `X-Trace`) seguem existindo |
| `docs/referencia.md`, `.pt-BR.md` | conferir | l. 29 e 67; só muda se o texto citar os três headers |
| `docs/specs/SPEC-002-comandos-gerados/spec.md` | alterar | emenda do parágrafo "Flags" |
| `docs/specs/SPEC-003-login-chaveiro/spec.md` | alterar | emendas da SPEC-003-36 e da SPEC-003-42 |
| `docs/specs/SPEC-016-seguranca-and/spec.md` | alterar | emenda da SPEC-016-15 |
| `docs/specs/SPEC-026-parametros-mesmo-nome/spec.md` | alterar | emenda de "Fora de escopo" e da decisão 7 |
| `docs/specs/SPEC-029-headers-ignorados/spec.md` | alterar | `status`, `verificacao`, `implementado_por`, notas (com o resultado da T01) |
| `docs/specs/README.md` | alterar | linha da SPEC-029 no índice |

`catalog.go`, `internal/mcpserver/*.go`, `swagger2.go` e `auth.go` não
mudam. Se a implementação precisar mexer neles, volta ao plano.
`CHANGELOG.md` fica para o release. `go.mod` e `go.sum` não mudam.

### Docs e guias (inglês, com par `.pt-BR.md` de mesmo sentido)

- `comandos-gerados`: "A header parameter named `Accept`, `Content-Type`
  or `Authorization` (any case) is ignored, as OpenAPI requires: it gets
  no flag and no `-p`, and `--help` and `show` list it as ignored.
  `Content-Type` comes from the body, `Authorization` from the
  credential, and any of the three can go with `-H`. Two header
  parameters whose names differ only in case are one header: the
  operation's replaces the path item's, and two at the same level get one
  flag, with the first name, checked against both schemas."
- `servidor-mcp` (l. 99-103): "... per path, query and header parameter
  (except `Accept`, `Content-Type` and `Authorization`, which OpenAPI
  says to ignore) ...".
- `limitacoes`: "Header parameters named `Accept`, `Content-Type` or
  `Authorization` are ignored: send them with `-H` (CLI) or through the
  credential. An API whose only way to authenticate is such a parameter,
  without a supported security scheme, cannot be used from the MCP tool."
- `login-token`: l. 129-137, o `Authorization` declarado é ignorado pela
  spec, e `-p` nele é recusado também no `call`. O header do `apiKey`
  segue como hoje. A l. 108 não muda.

### Emendas (aplicadas na implementação)

No formato `_Emenda (issue #131, <data>): ... (Autorizado pelo Ian em
2027-01-02, issue #131.)_`, logo depois do trecho emendado:

- **SPEC-002, "Flags"**: o header ignorado não vira flag; o header
  repetido só na caixa tem uma flag só.
- **SPEC-003-36**: o `Authorization` declarado como parâmetro é header
  ignorado (SPEC-029), e não parâmetro de credencial. O header do
  `apiKey` segue a SPEC-003-36.
- **SPEC-003-42**: a parte do `-p` deixa de valer para o
  `Authorization`. O `-H` segue.
- **SPEC-016-15**: o `-p` no header de um esquema deixa de valer para o
  `Authorization` (decisão 2). Vale para os outros headers de esquema.
- **SPEC-026, "Fora de escopo" e decisão 7**: o header repetido só na
  caixa passa à SPEC-029.

## Cobertura dos critérios

**V** = vermelho na 0ebeb9a, verde depois. **C** = caracterização, verde
antes e depois. Salvo o critério dizer outra coisa, cada critério de
`/h` roda nas variantes "sem" e "`X-Key`", contra `/c`. O **V** vale na
variante "`X-Key`". Na variante "sem", o que o critério pede do
`Authorization` já vale na base, porque ele é credencial (seção 7): ali é
**C**. Se a T01 mostrar outra coisa, ela decide o rótulo.

| Critério | Como é satisfeito | Como é verificado |
|---|---|---|
| SPEC-029-01 | nada muda; T01 grava a base | **C** na 0ebeb9a (T01): (a) flags e propriedades de `/h`; (b) `--content-type text/plain` com corpo JSON leva `Content-Type: text/plain` (leitura do plano; a T01 viu a recusa pela validação do corpo, e o envio só quando o corpo também declara `text/plain`: ver "Resultado da T01" nas notas da spec); (c) `--authorization` e a propriedade `Authorization` vão no header; (d) `Content-Type` `required` ausente não recusa; (e) `X-A`/`x-a` sem flag, duas propriedades, um valor; (f) Swagger 2.0 com os três `required` ausentes não recusa. Na variante "sem", (a) e (c) para `Authorization` devem dar o contrário (seção 7): o teste grava o visto. Grava o `InputSchema` das tools. Se algo contradisser a leitura, registra nas notas da spec antes da T03 |
| SPEC-029-02 | `Operations` tira o ignorado de `Params`; catálogo sem `Param` | **V**. `--accept`, `--content-type`, `--authorization` dão `unknown flag`, zero requisições; `--x-outro` existe |
| SPEC-029-03 | linhas `(ignored)` na ajuda e no `show` | **V**. `--help` e `show` de `/h`: uma linha por header com `ignored by the spec` e `-H "<nome>: ...`; a linha do `X-Outro` igual à do controle |
| SPEC-029-04 | `spec.IgnoredKey` no `-p` do gerado e do `call` | **V**. `-p Accept=`, `-p content-type=`, `-p Authorization=`, `-p header:Authorization=` com `SENTINELA-029`, com e sem `--dry-run`, gerado e `call`: erro com `ignore` e `-H`, sem a sentinela; zero requisições |
| SPEC-029-05 | `Content-Type` só do corpo; ignorado fora do laço | **V**. gerado e `call` de `/h` com corpo `{}`: `visto` igual ao de `/c`; `Content-Type: application/json`; sem `Accept` e sem `Authorization`. Corpo `[1]` recusado como corpo, igual ao controle |
| SPEC-029-06 | `-H` como hoje (l. 409-411); sem schema do ignorado | **C**: o `openapi3filter` já pula os três. Os três `-H`, com valores fora do `enum` e do `pattern`: `visto` igual ao do controle com os mesmos `-H` |
| SPEC-029-07 | ignorado fora de `Params`; o `openapi3filter` já pula o `required` | **V** só no `pattern` com `-H "Authorization: ..."` (hoje o header informado entra nos avisos); **C** no resto. Três `required` ausentes: igual ao controle. `Authorization` com `^(?!z).*$`, sem `-H` e com `-H "Authorization: ..."`: stderr sem `pattern` |
| SPEC-029-08 | `ignoredHint` com `headerHint`; `attach` sem mudança | **C** (envio) e **V** (texto). Variante `bearer` e `testdata/auth.yaml` (`listItens`), login no chaveiro mock: requisição com `Bearer <login>`; com `-H`, o valor dele; linha `Authentication:` igual; ajuda, `show` e recusa do `-p` com `api login` e a variável. `TestParametroDeCredencialNaCLI` sem mudança |
| SPEC-029-09 | `X-API-Key` segue `Credential` | **C**. `auth.yaml` e fixture com `apiKey` em `X-API-Key` declarado: ajuda, `-p` do gerado recusado, `call -p X-API-Key=v` enviado e tool sem propriedade, como gravado na T01. `TestHomonimosCredencial` sem mudança |
| SPEC-029-10 | `build` sem o ignorado; `arguments` recusa a chave | **V**. `InputSchema` de `/h` sem chave que case sem caixa com os três nem `header_`; `{"Authorization": "SENTINELA-029"}` e `{"Content-Type": ...}`: erro com `unknown parameter`, sem a sentinela; zero requisições |
| SPEC-029-11 | mesmo `Prepare` | **V**. tool de `/h` com `body` `{}`: `visto` igual ao da tool de `/c`; 07 pela tool (sem aviso de `pattern`) |
| SPEC-029-12 | header fora de `Destinations`; `IgnoredKey` cede ao nome declarado | **V**. query `Accept` + header `Accept`: `--accept v` e `-p Accept=v` dão `?Accept=v` e nenhum header `Accept`; tool `{"Accept":"v"}` igual; `-p header:Accept=v` recusado como 04 |
| SPEC-029-13 | `CanonicalHeaderKey` em `IgnoredHeader` e fold em `IgnoredKey` | **V**. 02, 04, 05, 07 e 10 em laço com `accept`, `CONTENT-TYPE`, `authorization` |
| SPEC-029-14 | forma canônica diferente | **C**. `Accept-Language`, `X-Accept`, `Content-Type-Options`: flag, `-p`, propriedade e recusa fora do `enum`, como na T01 |
| SPEC-029-15 | 2.0 convertida passa por `Operations` | **V**. Swagger 2.0 inline, `consumes: [application/json]`, os três headers: 02, 04, 05, 07 e 10 |
| SPEC-029-16 | `Replaces` em `Operations` e em `route` | **V**. path item `X-A` (`enum: [a]`), operação `x-a` (`integer`), nas duas ordens de caixa: `--x-a` e `-p x-a` existem; ajuda, `show` e schema sem `X-A`; `--x-a 7` dá um header `X-A: 7`; `--x-a a` recusado nomeando `--x-a`, zero requisições; `-H "X-A: 7"` enviado |
| SPEC-029-17 | mesmo nível: um em `Params`, `Required` juntado, rota com os dois, `canonical` | **V**. `X-A` (`enum: ["1","2"]`) e `x-a` (`integer`, `required`): uma flag `--x-a`, propriedade `X-A`; `-p X-A=1` e `-p header:x-a=1` iguais a `--x-a 1`; `--x-a 3` e `--x-a a` recusados; sem o header: `required and missing` com `--x-a`; zero requisições nas recusas; tool com `X-A` |
| SPEC-029-18 | substituição e homônimos da SPEC-026 | **V**. header `X-A` no path item, header `x-a` e query `x-a` na operação: ajuda, `-p`, `InputSchema` e requisições iguais às da mesma operação sem o `X-A` no path item |
| SPEC-029-19 | ignorado sai antes da junção; um por nome em `Ignored` | **V**. `Content-Type` no path item e `content-type` na operação; e os dois na operação: 02 e 10; uma linha `(ignored)` na ajuda |
| SPEC-029-20 | `--dry-run` passa pelo mesmo `Prepare` | **V**. 05, 06 e 16 com `--dry-run`: linha `POST <base>/h` e headers iguais ao que o destino recebeu sem `--dry-run`; `Authorization: *** (-H)` mascarado; zero requisições |
| SPEC-029-21 | só muda quem declara os três nomes ou o header repetido só na caixa | **C**. O sha256 da ajuda de todos os comandos e do JSON das tools de `e2e/testdata/mealie-min.yaml`, `testdata/paginacao-30.yaml` e `testdata/upload-30.yaml` já está gravado em `hashesCompat` (`cmd/homonimos_test.go`, SPEC-026-22, `compat` com `--server` fixo). O teste dele segue verde sem mudança na constante. `make vet test build`; `git diff main -- go.mod go.sum` vazio; `git diff main --stat -- '*_test.go'` só com os arquivos da tabela "Artefatos" |
| SPEC-029-22 | `IgnoredHeader` não olha `schema` nem `content` | **V**. os três de `/h` com `content: {text/plain: {schema: {type: string}}}`: 02, 03, 04, 05 e 10 |

## Conformidade com o briefing

- Uma regra (`spec/ignorados.go` e `Operations`) para CLI e MCP. Nomes,
  validação e envio saem do mesmo `Prepare`.
- O token só vai para o host do `servers`. O `Authorization` deixa de ser
  entrada da tool em qualquer caso, como pede o `CLAUDE.md`. `attach` não
  muda.
- Parâmetros seguem validados antes do envio. O header repetido só na
  caixa é conferido contra os dois schemas.
- Apagar: nada muda (`--yes`, anotação).
- Sem dependência nova (`go.mod` e `go.sum` sem diff). A `kin-openapi` do
  `go.mod` é a v0.154.0 (o `CLAUDE.md` diz v0.153.0). A divergência só é
  apontada.
- Docs com par `.pt-BR.md`. Plano, emendas e tarefas em português.

## O que roda no CI e o que fica sem verificação

- **CI**: `go vet ./...` e `go test ./...` cobrem os testes deste plano,
  e `-race` roda em `./cmd`. O e2e (Mealie 3.1, Gitea 2.0) roda, mas o
  `mealie-min.yaml` não declara nenhum dos três headers.
- **Sem verificação**: nenhuma API real conhecida declara os três como
  parâmetro. Mealie e NetBox não foram conferidos por inteiro: só
  fixtures. Cliente MCP real não é exercitado, só o do go-sdk. O
  comportamento de hoje (SPEC-029-01) vem só da leitura até a T01. Isso
  inclui o efeito do `Content-Type` do parâmetro na validação do corpo e
  a 2.0 pela `openapi2conv`. Não li a issue #131, por falta de `gh`.

## Conflitos prováveis

- **SPEC-030 (#96, parâmetro com `content`, sem plano; lido das notas da
  spec).** Mexe em `catalog.params`, na ajuda de `cmd/generated.go`, em
  `cmd/show.go`, em `internal/mcpserver/schema.go` e `server.go` e no laço
  do `Prepare`. Este plano mexe na mesma ajuda (l. 643-681) e no mesmo
  bloco do `show` (l. 56-73). Conflito de texto é provável nos dois. No
  `Prepare`, os trechos são vizinhos: este mexe em `validate`, `route` e
  nos avisos, e a 030 no laço. A lógica não se cruza: o header ignorado
  sai de `Params` antes de a 030 vê-lo. Com a 029 antes, a 030 não precisa
  tratar o `Content-Type` com `content` (SPEC-029-22).
- **SPEC-031 (#82, cookie, sem plano; inferido da spec, que não cita
  arquivos).** Dar flag, `-p` e propriedade ao cookie deve mexer em
  `catalog.params`, `spec.Destinations`, no laço de `-p` do gerado e do
  `call` e na ajuda. Este plano põe uma checagem no começo dos dois laços
  de `-p` e linhas no fim da ajuda. Conflito de texto é provável nesses
  laços. A `Replaces` deste plano deixa o cookie com caixa exata, como
  hoje.
- **Guias e índice.** As três specs devem mexer em `limitacoes`,
  `comandos-gerados`, `servidor-mcp` e na linha do índice em
  `docs/specs/README.md`.
- **Ordem sugerida:** juntar a 029 primeiro. Ela é a menor no código
  (`Operations` e pontos de entrada) e tira o header ignorado antes das
  outras duas. Quem junta depois rebaseia sobre a `main` e roda a suíte
  inteira. Se a 030 ou a 031 entrarem antes, a T01 desta spec roda de
  novo sobre a `main` nova. Se a outra spec mudar `hashesCompat`, vale o
valor dela.

## Alternativas descartadas

- **Tirar o header ignorado em cada consumidor (catálogo, `Prepare`,
  tool, `show`).** Quatro regras para manter iguais. `Destinations` e
  `Qualified` também precisariam saber do caso.
- **Marcar `Param.Ignored` no catálogo e manter o parâmetro em
  `Params`.** O `Prepare` e o `call` não leem o catálogo. O valor do `-p`
  seguiria chegando ao laço do envio.
- **Recusar o `-p` do header ignorado no `Prepare`.** O texto da recusa
  precisa do nome da API (`headerHint`), que o `Prepare` não tem. As duas
  entradas da CLI já resolvem o `-p` antes do `Prepare`. A tool nunca
  produz essa chave. O `Prepare` segue recusando a chave desconhecida como
  inexistente, como defesa.
- **Juntar os dois do mesmo nível num schema `allOf` para a tool.** Cria
  schema que não está na spec. A validação contra os dois já acontece no
  `Prepare`.
- **Filtrar o header ignorado também em `route`.** O `openapi3filter`
  v0.154.0 já o pula (`isIgnoredHeaderParameter`). Filtrar de novo não
  muda o resultado.

## Riscos

- **`Operations` é usado por tudo.** Um erro na junção muda parâmetros de
  operações que não têm os três nomes. Sinal: o sha256 de SPEC-029-21 e a
  suíte inteira. Só o header é comparado sem caixa: path, query e cookie
  ficam com a regra de hoje.
- **Cópia do `*openapi3.Parameter` no mesmo nível.** Quem comparar
  ponteiro com o do documento deixa de achar o parâmetro. A busca por
  `p.Value ==`, `Spec ==` e mapa com chave `*openapi3.Parameter` fica na
  T03. O `markParam` (`swagger2.go:531`) marca o `collectionFormat` na
  conversão, antes de `Operations`: a cópia rasa leva a marca, e a T03
  confere. Sinal: 17 pela tool e pela ajuda.
- **Nome do problema no mesmo nível.** Sem `canonical`, o `required` do
  segundo declarado sumiria em `optionalAbsent` e a chamada seria
  enviada sem o header. Sinal: 17, "sem o header, recusada".
- **`route` e `Operations` discordarem.** Se só um usar `Replaces`, o
  `X-A` do path item confere o valor da operação (16). Os dois chamam a
  mesma função.
- **Credencial.** O `call -p Authorization=v` deixa de enviar. Quem o
  usava recebe a recusa, com o `-H` na mensagem, e não um envio sem
  credencial. A API que só autentica pelo parâmetro `Authorization`, sem
  esquema enviável, fica sem autenticação pela tool. Está na
  "Compatibilidade" da spec e entra no guia `limitacoes`.
- **Testes existentes.** `TestCallAuthorizationPorParametro` quebra e é
  ajustado (SPEC-029-21 o cita). `TestParametroDeCredencialSemFlag`
  segue verde, mas perde o que conferia em `Authorization`: é ajustado.
  `TestParametroDeCredencialNaCLI` deve seguir verde: a recusa cita `api
  login a` e a ajuda tem `header Authorization`. Outro teste que quebre
  sinaliza leitura errada e volta ao plano.
- **Suíte vermelha no meio.** Ao tirar o `Authorization` de `Params`
  (T03), `TestParametroDeCredencialNaCLI` depende da recusa do `-p` e da
  linha `(ignored)` na ajuda. Por isso esse código entra na T03, e a T04 e
  a T05 ficam com os testes novos.
- **Conflito de merge** com a SPEC-030 e a 031 (ver acima).

## Decisões pendentes

Para o Ian, junto da aprovação do plano:

1. **[RESOLVIDA] `Authorization` sem `securitySchemes`.** O
   `/h` da spec não tem segurança. Sem `securitySchemes`, a extensão usa
   o `bearer` padrão em `Authorization` (SPEC-003), e hoje esse header já
   é credencial. SPEC-029-01 (a) e (c) saem contraditos para ele. Resta
   saber qual texto a ajuda, o `show` e a recusa do `-p` dão nesse caso.
   (A) O texto de credencial (login, variável e `-H`), como na
   SPEC-029-08, porque o `bearer` padrão é esquema enviável. Os testes
   rodam também na variante "`X-Key`", que reproduz o caso da spec.
   (B) Só o `-H`, tratando o `bearer` padrão como "sem esquema".
   **Recomendação: (A).** É a regra de credencial de hoje
   (`credential.Headers`). O login funciona nessa API, e o texto de (B)
   esconderia a saída que existe. O critério 04 segue cumprido: a
   mensagem cita o `-H` nos dois casos. A contradição da T01 vai às
   notas da spec.

## Decidido pelo Ian em 2027-01-02

1. (A): com `Authorization` credencial pelo bearer padrão (spec sem `securitySchemes`), a ajuda, o `show` e a recusa do `-p` usam o texto de credencial (login, variável e `-H`).
