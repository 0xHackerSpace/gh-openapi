---
id: SPEC-018
titulo: "Parâmetros: objetos em query (deepObject e form com explode)"
status: implementada
verificacao: automatizada
origem: issue
criado_em: 2026-12-30
atualizado_em: 2026-12-30
implementado_por:
  - internal/invoke/style.go
  - internal/invoke/queryparam.go
  - internal/invoke/invoke.go
  - internal/invoke/pathparam.go
  - cmd/generated.go
  - cmd/call.go
  - internal/mcpserver/server.go
---

# SPEC-018 — Parâmetros: objetos em query (deepObject e form com explode)

Issue de origem: 0xHackerSpace/gh-openapi#94.

## Intenção

A OpenAPI 3.0 e a 3.1 deixam um parâmetro de query ter schema objeto e
declarar como ele vai na URL (`style` e `explode`). O caso comum é o filtro:
`deepObject` (`filter[status]=open&filter[owner]=ana`, como no Stripe) ou
`form` com `explode` (cada propriedade vira um parâmetro da query). Hoje a
tool MCP recusa objeto em qualquer parâmetro que não seja de path ("object is
not accepted as a parameter"), e a CLI não tem forma documentada de informar
um objeto em query. Um parâmetro desses obrigatório deixa a operação
inutilizável, por pessoa e por agente.

Esta spec faz o objeto em query ir na forma declarada, com o mesmo resultado
nos comandos gerados, em `call`, nas tools MCP e em `--dry-run`, e fecha as
lacunas de lista em query que a mesma tabela da OpenAPI cobre.

Alternativas descartadas: a pessoa escrever as chaves explodidas à mão
(`-p 'filter[status]=open'` não é parâmetro da operação, escapa da validação
e um agente não sabe montá-las); aceitar o parâmetro `content`
(`application/json` em query) como substituto, que é outra declaração e fica
fora; tratar estilo não reconhecido como `form`, que envia uma URL que a API
não pediu, sem aviso (mesma decisão de SPEC-012).

## Comportamento esperado

**Formas.** O parâmetro de query segue o `style` (`form`, o padrão;
`spaceDelimited`; `pipeDelimited`; `deepObject`) e o `explode` (padrão `true`
para `form` e `deepObject`, `false` para `spaceDelimited` e `pipeDelimited`)
declarados, conforme a seção "Style
Examples" do Parameter Object da OpenAPI. Os delimitadores do estilo
(`=`, `&` e o separador da lista: vírgula literal, espaço como `%20`, `|`
como `%7C`) vão na forma da OpenAPI; o que é dado informado é escapado (a vírgula do dado vai `%2C`),
para não virar delimitador nem outro parâmetro, na mesma regra da SPEC-019
(issue #97). Os colchetes de `deepObject` vão escapados (`%5B`, `%5D`).

**Como informar.** Igual a SPEC-012 (decisão 3 dela): escalar como hoje;
lista pela flag (ou `-p`) repetida, um item por vez, e array no MCP; objeto
por objeto JSON no valor da flag ou de `-p`
(`--filter '{"status":"open","owner":"ana"}'`), e objeto JSON no MCP. As
propriedades vão na URL na ordem em que foram informadas.

**Validação.** O objeto é validado contra o schema antes de qualquer
requisição, inclusive em `--dry-run`, como os demais parâmetros (SPEC-002-28,
SPEC-004-18): obrigatório, propriedades obrigatórias, tipo de cada
propriedade pelo valor JSON informado, `enum`, `additionalProperties` e as
demais restrições.

**Recusas.** Antes de qualquer requisição, com mensagem que nomeia o
parâmetro: combinação de estilo, `explode` e forma do valor que a OpenAPI não
define; valor que não é JSON de objeto num parâmetro objeto; aninhamento, exceto
objeto dentro de objeto em `deepObject`; chave explodida que colide com
outro parâmetro de query. A
operação continua listada, com comando e tool; só a chamada que informa o
parâmetro é recusada.

## Critérios de aceitação

Nos exemplos, o parâmetro é `color`, em query, e a coluna mostra a query
string que ele gera (sem `?`). Valores: escalar `blue`; lista `blue`,
`black`, `brown`; objeto `{"R":100,"G":200,"B":150}`.

### Tabela da OpenAPI

- **SPEC-018-01** — `form`, `explode: true` (o padrão): objeto dá
  `R=100&G=200&B=150`. Escalar e lista ficam como hoje (`color=blue`;
  `color=blue&color=black&color=brown`).
- **SPEC-018-02** — `form`, `explode: false`: objeto dá
  `color=R,100,G,200,B,150`; lista, `color=blue,black,brown` (antes,
  `color=blue%2Cblack%2Cbrown`); escalar como hoje.
- **SPEC-018-03** — `spaceDelimited`, `explode: false` (o padrão): objeto dá
  `color=R%20100%20G%20200%20B%20150`; lista, `color=blue%20black%20brown`
  (antes, `color=blue+black+brown`).
- **SPEC-018-04** — `pipeDelimited`, `explode: false` (o padrão): objeto dá
  `color=R%7C100%7CG%7C200%7CB%7C150`; lista, `color=blue%7Cblack%7Cbrown`
  (como hoje). O `|` vai sempre codificado, conforme a OAS 3.1.1, apêndice E.
- **SPEC-018-05** — `deepObject`, `explode: true`: objeto dá
  `color%5BR%5D=100&color%5BG%5D=200&color%5BB%5D=150`.
- **SPEC-018-06** — Cada célula de SPEC-018-01 a 05 tem teste que confere a
  query string completa da requisição, em spec 3.0 e em spec 3.1.

### Combinações que a OpenAPI não define

- **SPEC-018-07** — `deepObject` com escalar, com lista ou com
  `explode: false`, e `spaceDelimited` ou `pipeDelimited` com objeto e
  `explode: true`, são recusados antes do envio, com mensagem que nomeia o
  parâmetro, o estilo e o motivo. Nunca são enviados em outra forma.
  `deepObject` sem `explode` declarado vale `explode: true`, como na
  `kin-openapi`; só o `false` declarado é recusado.
  _Emenda (Retrabalho 1, decisão B do Ian, 2026-12-30)._
- **SPEC-018-08** — Lista com `spaceDelimited` ou `pipeDelimited` e
  `explode: true` continua indo como hoje (parâmetro repetido).
- **SPEC-018-09** — Parâmetro de query com `style` fora de `form`,
  `spaceDelimited`, `pipeDelimited` e `deepObject` (ex.: `matrix`, `label`,
  `simple` ou um nome inexistente) é recusado antes do envio, com mensagem que
  nomeia o parâmetro e o estilo, quando informado. Não informado, não bloqueia
  a chamada (como em SPEC-002, "parâmetro opcional não informado").

### Mesmo resultado em todas as entradas

- **SPEC-018-10** — Para os mesmos valores, o comando gerado, `call`, a tool
  MCP e o `--dry-run` produzem a mesma query string.
- **SPEC-018-11** — Objeto informado por flag, `-p` ou tool leva as
  propriedades na ordem informada, em qualquer estilo.
- **SPEC-018-12** — O schema de entrada da tool declara o parâmetro de query
  objeto como objeto, com as propriedades, os tipos e as obrigatoriedades do
  schema, e a tool aceita objeto JSON nele.
- **SPEC-018-13** — A ajuda do comando diz, para parâmetro de query objeto,
  que o valor é um objeto JSON, com exemplo, como já faz para path
  (SPEC-012-11).
- **SPEC-018-14** — Flag ou `-p` de parâmetro objeto informado mais de uma
  vez é recusado antes do envio, com mensagem que nomeia o parâmetro.
  _Emenda (decisão D4 do plano, Ian, 2026-12-30): vale só para parâmetro de
  query; o objeto de path informado mais de uma vez continua com o último
  (SPEC-012 sem mudança)._

### Validação

- **SPEC-018-15** — Objeto em query é validado contra o schema antes do
  envio, inclusive em `--dry-run`: propriedade obrigatória ausente, tipo de
  cada propriedade (`{"R":"100"}` com `R` inteiro é recusado), `enum`,
  restrições e propriedade não declarada com `additionalProperties: false`
  são recusados com mensagem que nomeia o parâmetro e a propriedade.
- **SPEC-018-16** — Objeto com `additionalProperties` (livre ou com schema)
  aceita chaves não declaradas, validadas pelo schema delas, e as envia na
  forma do estilo.
- **SPEC-018-17** — Inteiro acima de 2^53 em propriedade vai com os mesmos
  dígitos (como SPEC-004-33); booleano vai como `true` ou `false`.
- **SPEC-018-18** — Valor que não é JSON de objeto num parâmetro objeto, ou
  objeto com nome de propriedade repetido, é recusado antes do envio.
- **SPEC-018-19** — Objeto obrigatório ausente é recusado com mensagem que
  nomeia a flag (CLI) ou o parâmetro (tool), também quando o estilo é
  `deepObject` (hoje sem como enviar; ver Compatibilidade).

### Aninhamento

- **SPEC-018-20** — Em `form`, `spaceDelimited` e `pipeDelimited`,
  propriedade cujo valor é objeto ou lista é recusada antes do envio, com
  mensagem que nomeia o parâmetro e a propriedade.
- **SPEC-018-21** — Em `deepObject`, propriedade cujo valor é objeto vai como
  `color[a][b]=1`, em qualquer profundidade, com os colchetes escapados como
  em SPEC-018-05 (`color%5Ba%5D%5Bb%5D=1`).
- **SPEC-018-22** — Em `deepObject`, propriedade cujo valor é lista, em
  qualquer profundidade, é recusada antes do envio, com mensagem que nomeia o
  parâmetro e a propriedade.

### Vazios e null

- **SPEC-018-23** — Objeto vazio (`{}`) conta como não informado: o
  parâmetro não vai na URL e, se obrigatório, é recusado como ausente (como
  SPEC-012-21).
- **SPEC-018-24** — Propriedade com texto vazio, quando o schema aceita, vai
  com o nome e sem valor depois do `=`: `R=&G=200` em `form` com explode;
  `color%5BR%5D=` em `deepObject`; `color=R,,G,200` em `form` sem explode.
- **SPEC-018-25** — Propriedade com valor `null` é recusada antes do envio,
  com mensagem que nomeia o parâmetro e a propriedade, mesmo quando o schema
  dela aceita `null` (mesma decisão do plano da SPEC-012).
- **SPEC-018-26** — Parâmetro objeto com valor `null` na tool conta como não
  informado, como os demais parâmetros hoje.

### Colisão de chaves

- **SPEC-018-27** — Em `form` com `explode: true`, uma propriedade cujo nome
  é igual ao de outro parâmetro de query declarado na operação é recusada
  antes do envio, informado ou não o outro parâmetro, com mensagem que nomeia o parâmetro objeto, a propriedade e o
  parâmetro com quem colide.
- **SPEC-018-28** — Dois parâmetros objeto em `form` com `explode: true`
  informados na mesma chamada com uma propriedade de mesmo nome são
  recusados antes do envio.
- **SPEC-018-29** — A regra de SPEC-018-27 vale também com `--paginate` e
  com a entrada equivalente da tool: propriedade com o nome de um parâmetro
  de paginação declarado na operação (ex.: `page`, `perPage`) é recusada.
  _Emenda (decisão D2 do plano, Ian, 2026-12-30): a extensão não acrescenta
  parâmetro de paginação à query; ela segue o `next` ou o `Link` da API
  (SPEC-005)._
- **SPEC-018-30** — Chave gerada por `deepObject` (`color[R]`) não é
  recusada por SPEC-018-27; só é recusada se outro parâmetro de query
  declarado tiver exatamente o mesmo nome (`color[R]`).

### Escape

- **SPEC-018-31** — Dado com `&`, `=`, `#`, `+`, `%`, espaço, `?` e `/`, em
  nome ou valor de propriedade, chega à API como o texto informado, sem criar
  parâmetro nem cortar a query: em `form` com explode, `{"a&b":"c=d e+f"}`
  dá `a%26b=c%3Dd%20e%2Bf` (espaço sempre `%20`, nunca `+`).
- **SPEC-018-32** — Em `form`, `spaceDelimited` e `pipeDelimited` sem
  explode, o separador do estilo dentro do dado vai escapado (`%2C`, `%20`,
  `%7C`). Em `form`, a vírgula separadora vai literal: a lista `a,b` e `c` dá
  `color=a%2Cb,c`, e o objeto `{"x":"1,2"}` dá `color=x,1%2C2`. Mesma regra
  da SPEC-019 (issue #97) e de SPEC-012-15. Em `spaceDelimited` e
  `pipeDelimited`, o separador e o mesmo caractere no dado saem iguais
  (`%20`, `%7C`): é um limite do padrão, e o dado é enviado sem recusa.
- **SPEC-018-33** — Em `deepObject`, nome de propriedade com `[` ou `]` é
  recusado antes do envio; o valor da propriedade pode conter esses
  caracteres e vai escapado.
- **SPEC-018-34** — Texto da spec e dado informado que aparecem em mensagem
  de erro saem sem caracteres de controle crus (SPEC-002-31, SPEC-004-41).
- **SPEC-018-38** — Com `allowReserved: true` no parâmetro de query, os
  valores das propriedades do objeto seguem a mesma regra dos valores
  escalares e de lista desse parâmetro. Os reservados da RFC 3986 vão
  literais, exceto `&`, `#`, `+`, `[` e `]`, que continuam codificados, e o
  separador do estilo dentro do dado, que segue SPEC-018-32. `%XX` válido vai
  como veio; `%` solto vira `%25`. Os nomes de propriedade continuam
  escapados como em SPEC-018-31 e 33. Sem `allowReserved`, vale SPEC-018-31.
  _Emenda (decisão D3 do plano, Ian, 2026-12-30): implementado e testado no
  PR da SPEC-019 (`Escaper.Reserved`, `internal/invoke/queryallow_test.go`)._
- **SPEC-018-39** — `allowEmptyValue` é ignorado em `spaceDelimited`,
  `pipeDelimited` e `deepObject` (OAS 3.1.1): não muda a URL nem a validação.
- **SPEC-018-40** — Pela linha de comando (flag do comando gerado, `-p` e
  `call -p`), o valor de lista em query da 3.x sem explode é dividido pelo
  separador do estilo, como antes desta spec: `-p csv=1,2` (`form`), `-p
  "sp=1 2"` (`spaceDelimited`) e `-p "pp=1|2"` (`pipeDelimited`) valem como
  dois itens, validados um a um. No Swagger 2.0, `csv`, `ssv`, `tsv` e
  `pipes` são divididos pelo separador do `collectionFormat` (como antes). O
  separador dentro de um item (SPEC-018-32) só vai pela tool, como item do
  array.
  _Emenda (decisão D5, Ian, 2026-12-30)._
  _Emenda (Retrabalho 1, decisão A do Ian, 2026-12-30): `spaceDelimited` e
  `pipeDelimited` também são divididos, pelo separador do estilo._

### Swagger 2.0 e compatibilidade

- **SPEC-018-35** — Em Swagger 2.0, parâmetro de query não tem schema
  objeto, e listas seguem o `collectionFormat` (SPEC-007-20) com a regra de
  SPEC-018-32: `csv` dá `color=a,b`, `ssv` `color=a%20b`, `pipes`
  `color=a%7Cb` (como hoje), `tsv` `color=a%09b`; `multi` não muda.
- **SPEC-018-36** — Parâmetro de query escalar, e lista em query com
  `explode: true`, vão com a mesma URL de antes desta spec, salvo o espaço,
  que passa de `+` a `%20` em toda a query.
  _Emenda (decisão D1 do plano, Ian, 2026-12-30): o espaço vai `%20` também
  em escalar e em lista com explode._
- **SPEC-018-37** — Os critérios das SPEC-002, 004, 005, 007 e 012 continuam
  valendo, salvo as emendas listadas abaixo; objeto em header e em cookie
  continua recusado como hoje.

## Fora de escopo

- `style` e `explode` de header e cookie, inclusive objeto em header.
- Parâmetro declarado com `content` em vez de `schema` (ex.: JSON em query).
- `allowEmptyValue` em `form` e o parâmetro de query só com o nome (sem
  `=`). A OAS 3.1.1 marca `allowEmptyValue` como NOT RECOMMENDED, com
  provável remoção.
- Parâmetro cujo schema aceita mais de uma forma (ex.: texto ou objeto, ou
  `oneOf` de objetos): sem garantia nova além da validação.
- Flags geradas a partir das propriedades do objeto (`--filter-status`): o
  objeto vai inteiro em JSON.
- Swagger 2.0 além de SPEC-018-35.
- Recusar ou avisar no `api add` sobre estilo inválido em query.
- Parâmetro `in: querystring` da OpenAPI 3.2.

## Compatibilidade (o que muda para quem usa hoje)

- **Tool MCP:** objeto em parâmetro de query deixa de ser recusado ("object
  is not accepted as a parameter"); em header segue recusado.
- **CLI:** objeto em query passa a ser lido como JSON. Quem hoje passa texto
  qualquer num parâmetro de query objeto passa a ter a chamada recusada se o
  texto não for JSON de objeto (SPEC-018-18). O que a CLI faz hoje com esse
  texto não foi verificado.
- **`deepObject` obrigatório** (limite conhecido da SPEC-002, ex.: Stripe
  `scope`, `filter`) passa a poder ser enviado. `deepObject` com lista (Stripe
  `expand`) segue recusado.
- **Muda a URL das listas em query sem explode**, na 3.x e em Swagger 2.0
  (SPEC-018-02, 03, 32 e 35). A vírgula separadora passa a ir literal e o
  espaço como `%20`; o `|` continua `%7C`:

  | Lista `1`, `2` | Antes | Depois |
  |---|---|---|
  | `form`, `explode: false` / `csv` | `csv=1%2C2` | `csv=1,2` |
  | `spaceDelimited` / `ssv` | `sp=1+2` | `sp=1%202` |
  | `pipeDelimited` / `pipes` | `pp=1%7C2` | `pp=1%7C2` (não muda) |
  | escalar ou lista com explode, `a b` | `q=a+b` | `q=a%20b` |

  O espaço passa de `+` a `%20` em toda a query, também em escalar e em
  lista com explode (decisão D1). Os servidores que decodificam a query antes de separar os itens leem o
  mesmo valor. Quem compara a URL crua (assinatura, cache, log) vê outra. A
  vírgula do dado continua `%2C`, agora diferente da separadora. Mesma regra
  da SPEC-019 (issue #97).
- Objeto em `form` com explode cuja propriedade colide com outro parâmetro de
  query declarado é recusado (SPEC-018-27); antes, objeto não era enviado.
- **Lista sem explode** (3.x) passa a ser validada item a item pelo valor
  informado, fora do decoder da `kin-openapi`. Pela CLI, `form` segue
  dividida pela vírgula, e `spaceDelimited` e `pipeDelimited` pelo separador
  do estilo (SPEC-018-40), como antes.
- Item de lista de inteiros sem explode com texto que não é JSON válido
  (`-p ids=007`, `-p ids=+5`) era aceito pelo decoder da `kin-openapi` e
  passa a ser recusado, como já acontece em path (SPEC-012). Não restaurado
  (Retrabalho 1, achado do `revisor`).
- Escalar em `spaceDelimited` ou `pipeDelimited` segue recusado pela
  validação, como antes ("invalid serialization method").

## Emendas necessárias

A fazer quando esta spec for aprovada:

- **SPEC-002, parágrafo "Flags", e SPEC-002-22:** parâmetro de query objeto
  é informado por objeto JSON no valor da flag ou do `-p`, como o de path
  (emenda da SPEC-012).
- **SPEC-002, Notas de estado, "Limites conhecidos":** o item de `deepObject`
  passa a valer só para lista (SPEC-018-07 e 22).
- **SPEC-004, parágrafo "Tools", e SPEC-004-12:** a tool aceita objeto em
  parâmetro de query conforme o schema; objeto em header continua recusado.
  SPEC-004-17 e 18 passam a cobrir esses valores, sem mudar de texto.
- **SPEC-012, "Fora de escopo":** o item "`style` e `explode` de parâmetros
  de query (`deepObject` incluído)" passa a apontar para esta spec; header e
  cookie seguem fora.
- **SPEC-007-20:** em query, a vírgula de `csv` vai literal e a do dado
  `%2C`; `ssv` usa `%20`, `tsv` `%09` e `pipes` `%7C` (como hoje)
  (SPEC-018-35).
- **SPEC-005:** nenhuma no texto; SPEC-018-29 cita os parâmetros de
  paginação.

## Questões em aberto

Nenhuma. As duas do Retrabalho 1 foram decididas pelo Ian em 2026-12-30
(decisões A e B).

## Decisões do dono

Aprovação do Ian de 2026-12-30, com as quatro recomendações, repassada pela
sessão principal.

1. **Aninhamento em `deepObject`.** Objeto dentro de objeto vira
   `color[a][b]=1`; lista, no topo ou aninhada, é recusada (SPEC-018-07, 21
   e 22). Descartadas: recusar os dois; `color[a][]=x`; `color[a][0]=x`.
   Decidido pelo Ian em 2026-12-30.
2. **Separador sem explode.** Separador literal e dado escapado, para lista e
   objeto, na 3.x e em Swagger 2.0, com espaço como `%20`; a vírgula do dado
   vai `%2C`, alinhado com a SPEC-019 (issue #97). Muda a URL das listas de
   hoje (`csv=1%2C2` vira `csv=1,2`; ver Compatibilidade). SPEC-018-02 a 04,
   31, 32 e 35. Decidido pelo Ian em 2026-12-30.
3. **Colisão em `form` com explode.** Recusada quando a propriedade tem o nome
   de outro parâmetro de query declarado na operação ou da paginação,
   informado ou não (SPEC-018-27 a 29). Decidido pelo Ian em 2026-12-30.
4. **Colchetes de `deepObject`.** Escapados (`color%5BR%5D=100`)
   (SPEC-018-05, 21, 24 e 33). Decidido pelo Ian em 2026-12-30.

Ajustes depois da conferência do `especialista-openapi`, que valem acima do
item 2 onde ele diverge:

5. **`|` de `pipeDelimited`.** Vai sempre `%7C` (OAS 3.1.1, apêndice E): a
   URL das listas `pipeDelimited` e `pipes` não muda (SPEC-018-04, 32 e 35).
   Decidido pelo Ian em 2026-12-30 (ajuste após conferência OAS).
6. **Espaço na query.** Sempre `%20` (SPEC-018-03 e 31). Decidido pelo Ian em
   2026-12-30 (ajuste após conferência OAS).
7. **`allowReserved`.** Vale também para os valores das propriedades de
   objeto; com ele, `&`, `#`, `+`, `[` e `]` continuam codificados, `%XX`
   válido passa e `%` solto vira `%25` (SPEC-018-38). Decidido pelo Ian em
   2026-12-30 (ajuste após conferência OAS).
8. **`allowEmptyValue`.** Ignorado em `spaceDelimited`, `pipeDelimited` e
   `deepObject` (SPEC-018-39). Decidido pelo Ian em 2026-12-30 (ajuste após
   conferência OAS).

## Notas de estado

Implementação em 2026-12-30 (`implementador`, ramo `feat/94-objetos-query`),
com o plano aprovado e as decisões D1 a D5. SPEC-018-38 foi entregue no PR
da SPEC-019 (decisão D3, ramo `feat/97-allowreserved`): status `implementada`.

Exercitado (`go test ./...`, `go vet ./...`, `gofmt`): SPEC-018-01 a 37,
39 e 40, nas fixtures `testdata/objetos-query.yaml` (3.1.0) e
`testdata/objetos-query-30.yaml` (3.0.3): mecanismo em
`internal/invoke/style_test.go`; política e validação por `Prepare` em
`internal/invoke/queryparam_test.go`; tabela pela URI crua recebida e a tool
em `internal/mcpserver/objetos_query_test.go`; gerado, `-p`, `call` e
`--dry-run` em `cmd/objetos_query_test.go`. Testes atualizados pela mudança
de URL: `TestQueryListaPorStyle`, `TestSwagger2Equivalencia`,
`TestListaPorComposicaoSemExplode` e o caso de objeto em query de
`TestEstilosDePath` (agora aceito).

Exercitado no PR da SPEC-019: SPEC-018-38 em
`internal/invoke/queryallow_test.go` (`form` com e sem `explode` e
`deepObject`, nas versões 3.0 e 3.1) e pela tool em
`cmd/queryallow_test.go`.

Não exercitado: `make e2e` contra o Mealie (só
no CI); nenhuma API real com objeto em query (Stripe, NetBox) foi chamada.
`deepObject` sem `explode` declarado segue o padrão da `kin-openapi`
(`explode: true`; decisão B). Achado: a afirmação "mesma regra da SPEC-012 para
path" da decisão D5 não confere com o código: em path, `-p ids=1,2` é um
item só (SPEC-012-12), então SPEC-018-40 não a cita.

Retrabalho 1 (2026-12-30, achados do `revisor` no PR #114 e decisões A e B
do Ian): a CLI divide também `spaceDelimited` e `pipeDelimited`; a tool
recusa array em parâmetro objeto de query com "the parameter takes a JSON
object, not a list"; erro de schema em propriedade aninhada de `deepObject`
nomeia o caminho (`a/b`); testes de 10 (gerado, `call`, `--dry-run` e tool
pela mesma API), 11, 15, 24, 27, 31 (uma chave só no servidor), 32, 36 e 39
(também sem `minLength`).

Retrabalho 2 (2026-12-30): fixture com `deepObject` sem `explode`
declarado (aceito como `explode: true`, SPEC-018-07), ordem fora da
alfabética no critério 11 em `pipeDelimited` e `spaceDelimited`, e nome do
parâmetro por `spec.Line` nas mensagens da tool.

Histórico anterior:

Rascunho em 2026-12-30 (`produto`); aprovada pelo Ian em 2026-12-30, com as
decisões acima, e ajustada no mesmo dia depois da conferência do
`especialista-openapi` (itens 5 a 8). Ordem de implementação acordada:
SPEC-018, depois SPEC-019, depois SPEC-017. Nada implementado nem executado.

Lido no código (leitura, sem rodar): a tool recusa objeto fora de path com
"object is not accepted as a parameter" (`internal/mcpserver/server.go`,
testes em `handler_test.go`); lista em query da 3.x já segue `form`,
`spaceDelimited` e `pipeDelimited` (`TestQueryListaPorStyle`, query
`csv=1%2C2&ex=1&ex=2&pp=1%7C2&sp=1+2&spx=1&spx=2`); `deepObject` informado é
recusado (`TestOpcionalNaoInformado`, fixture `testdata/deepobject.yaml`).

Não verificado:

- O texto da issue #94 (sem acesso ao GitHub neste agente): a spec foi
  escrita pelo título e pelo pedido da sessão principal.
- O texto oficial da OpenAPI 3.0 e 3.1.1 (sem acesso à web): a tabela "Style
  Examples" foi usada de memória. A tabela da 3.0 omite `color=` nas colunas
  de `spaceDelimited` e `pipeDelimited`; esta spec segue a forma com o nome,
  tida como a correção da 3.1.1.
- O que a CLI faz hoje com um objeto em query (texto enviado ou recusado).
- O que a `kin-openapi` v0.154.0 decodifica e valida em `deepObject`
  aninhado e em `form` com explode e `additionalProperties`: assunto do
  plano.
- Parâmetros de query objeto no Mealie e no NetBox: nenhuma medição; o caso
  real conhecido é o Stripe, também não medido aqui.
- A numeração: SPEC-016 e 017 não estão nesta árvore de trabalho; o número
  018 veio do pedido.
- A SPEC-019 (issue #97) também não está nesta árvore: o alinhamento
  (vírgula separadora literal, a do dado `%2C`) segue o que a sessão
  principal repassou; conferir os dois textos no plano.
