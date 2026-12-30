---
spec: SPEC-018
criado_em: 2026-12-30
atualizado_em: 2026-12-30
---

# Plano — SPEC-018

Rascunho do `planejador` em 2026-12-30; aprovado pelo Ian em 2026-12-30 com
as recomendações de D1 a D4 e a emenda D5 (seção "Decisões do Ian").
Implementado no mesmo dia (`implementador`).

## Abordagem

Toda a regra fica em `internal/invoke`, como na SPEC-012: o comando gerado,
`call`, a tool MCP e o `--dry-run` passam por `invoke.Prepare`. `Input` não
muda: a lista chega como vários valores em `Params`, o objeto como um texto
JSON (o último, se vier mais de um: ver SPEC-018-14).

A SPEC-019 e a SPEC-017 vêm depois e precisam da mesma serialização. Por
isso o trabalho se divide em duas camadas:

1. **Mecanismo** (`internal/invoke/style.go`, novo): recebe estilo, `explode`
   e valor e devolve pares já codificados. Não recusa por política de
   produto, só pelo que a tabela da OpenAPI não define.
2. **Política da query** (`internal/invoke/queryparam.go`, novo): recusas,
   colisões, vazios e `null` da SPEC-018, a montagem da query inteira e o
   valor tipado que a validação recebe.

### Ponto de reuso: `style.go` (para SPEC-019 e SPEC-017)

As três specs divergem na política, então o mecanismo não decide:

| Caso | SPEC-018 (query) | SPEC-017 (corpo) |
|---|---|---|
| `spaceDelimited` e `pipeDelimited` com objeto e `explode: true` | recusa (07) | explode como `form` (017-19) |
| propriedade `null` | recusa (25) | campo ignorado (017-27) |
| `[` ou `]` no nome de propriedade de `deepObject` | recusa (33) | envia escapado (017-31) |
| colisão de nomes | com parâmetro de query declarado (27 a 30) | com campo informado (017-25) |
| espaço no dado | `%20` (decisão 6) | `+` (017-30) |

API proposta (os nomes são indicação; o implementador pode ajustá-los, mas a
divisão entre mecanismo e política não muda):

```go
// Valor lido, em ordem. Kind: escalar, lista, objeto ou null.
type Value struct {
	Kind  Kind
	Text  string  // escalar: texto como informado (número com os dígitos)
	Items []Value // lista
	Props []Prop  // objeto, na ordem informada
}
type Prop struct{ Name string; Value Value }

// ReadJSON lê um JSON com json.Decoder (UseNumber) por tokens: guarda a
// ordem, recusa nome repetido e sobra depois do valor e devolve também o
// valor tipado (map/[]any/json.Number) para o VisitJSON. Não recusa
// aninhamento nem null: isso é política.
func ReadJSON(raw string) (Value, any, error)

// Escaper codifica nomes e dados. Space é "%20" (query) ou "+" (corpo).
// A SPEC-019 acrescenta o campo Reserved (allowReserved: reservados da
// RFC 3986 literais, menos & # + [ ], %XX válido passa, % solto vira %25),
// que só Data consulta; Name nunca o recebe.
type Escaper struct { Space string }
func (e Escaper) Name(s string) string     // nome de parâmetro e de propriedade
func (e Escaper) Data(s, sep string) string // um dado sozinho; sep é o separador CRU do estilo, sempre escapado no dado

type Pair struct{ Key, Val string } // já codificados
func Join(ps []Pair) string         // "k=v&k=v"

// Delimited junta itens (cada um por Data) com o separador JÁ CODIFICADO ("," "%20" "%7C" "%09"):
// form e spaceDelimited/pipeDelimited sem explode e o collectionFormat do 2.0.
func Delimited(name string, items []string, sep string, e Escaper) Pair

// Serialize monta um valor no estilo e explode declarados. Devolve
// *StyleError (com o caminho da propriedade, quando há) para o que a tabela
// da OpenAPI não define: deepObject com escalar, lista ou explode false;
// spaceDelimited/pipeDelimited com objeto e explode true; aninhamento fora
// de deepObject; lista dentro de deepObject.
func Serialize(name string, v Value, style string, explode bool, e Escaper) ([]Pair, error)
```

- `Data` é `url.QueryEscape` com `+` trocado por `e.Space`. `QueryEscape`
  só deixa `A-Za-z0-9-_.~` e escapa `,`, então a vírgula do dado já sai
  `%2C`. O espaço do dado segue `Space` mesmo quando o separador é `%20`
  (SPEC-017-17). Quando a 019 ligar `Reserved`, o `sep` do estilo continua
  escapado no dado (SPEC-018-32, SPEC-019-09).
- O colchete de `deepObject` é sempre `%5B`/`%5D` (decisão 4 da spec),
  emitido fora de `Data`, e o nome de propriedade passa por `Name`.
- **SPEC-019** acrescenta `Reserved`, liga em escalar, item e valor de
  propriedade (inclusive SPEC-018-38, decisão D3) e reusa o tratamento de
  `allowEmptyValue` desta spec (SPEC-018-39).

**Contrato com o plano da SPEC-019** (pedido pela sessão principal em
2026-12-30; plano em
`/mnt/dados/github/0xHackerSpace/gh-openapi/.claude/worktrees/agent-a21efe649810141df/docs/specs/SPEC-019-allowreserved/plan.md`).
Este plano cumpre os cinco pontos:

1. A query é montada por pares já codificados, sem `url.Values.Encode`.
2. Uma função só (`Escaper.Data`) codifica cada dado de query, sozinho,
   antes de juntar: escalar, item de lista e valor de propriedade.
3. O separador do estilo é emitido fora de `Data` (`Delimited`,
   `Serialize`). O mesmo caractere dentro do dado continua codificado.
4. Nome de parâmetro, nome de propriedade e colchetes de `deepObject` têm
   codificação própria (`Name` e literais `%5B`/`%5D`), que nunca recebe
   `allowReserved`.
5. A forma validada é separada da enviada para lista sem explode e objeto
   de query (valor tipado, seção "Validação"). O escalar e a lista com
   explode continuam validados pela kin a partir da query. A 019 faz o
   caminho tipado do escalar com `allowReserved` (o `;` cru some em
   `URL.Query()`, achado da 019). **SPEC-017** chama `Serialize` e `Delimited` com
  `Space: "+"` e põe a política dela antes: troca `spaceDelimited` com
  explode por `form`, tira o `null`, aplica o JSON da 3.1.
- Testes do mecanismo (`style_test.go`) sem spec nem rede: as células da
  tabela e o escape. As outras specs reaproveitam a tabela.

### Montagem da query (`queryparam.go` e `Prepare`)

- `query url.Values` + `Encode()` saem. A query vira uma lista de partes,
  uma por parâmetro, com os pares dele, **ordenada (estável) pelo nome do
  parâmetro**, como o `Encode` fazia. Dentro de cada parte, os pares ficam na
  ordem informada (SPEC-018-11). Assim escalar e lista com explode mantêm
  posição e forma (SPEC-018-36), salvo o espaço (decisão D1).
- **Forma do valor em query.** Objeto por `Shape(...) == ShapeObject`. Lista
  pela mesma regra de hoje (`spec.TypeName` contém `array`, o que inclui a
  lista declarada por `allOf`/`anyOf`, testada em `cmd/swagger2_test.go`).
- **Escalar e lista com explode** (`form`, ou `spaceDelimited` e
  `pipeDelimited` com `explode: true`, SPEC-018-08): um par por valor, com
  `Escaper{Space: "%20"}`. A validação continua na kin.
- **Lista sem explode, 3.x:** `Delimited` com `,`, `%20` ou `%7C`.
- **Swagger 2.0** (`sep != ""`): `Delimited` com o separador do
  `collectionFormat` (`,`, `%20`, `%09`, `%7C`); `multi` igual a hoje
  (SPEC-018-35). A validação continua pelo `vfix.query` de hoje.
- **Objeto:** `ReadJSON`, depois a política, depois `Serialize`.
- **`deepObject` com escalar ou lista:** recusa própria, antes da kin, que
  nomeia o parâmetro, o estilo e o motivo (SPEC-018-07). O teste atual de
  `expand` (`TestOpcionalNaoInformado`) segue achando `deepObject` na
  mensagem.
- **Estilo:** checagem explícita antes de ler o valor. Só `""`, `form`,
  `spaceDelimited`, `pipeDelimited` e `deepObject`; senão, recusa que nomeia
  o parâmetro e o estilo (SPEC-018-09). Vale para qualquer forma do valor.
  Parâmetro não informado não passa por aqui.

### Política da query (SPEC-018)

Cada recusa sai antes da requisição como `&ValidationError{Problems:
[]Problem{{In: "query", Name, Reason}}}`. Assim os rótulos (`--flag`, `-p`,
propriedade da tool) já funcionam em `execute` e em `mcpserver.label`. Nome,
estilo e dado que entram na mensagem passam por `spec.Line` (SPEC-018-34).

- Mais de um valor num parâmetro objeto: recusa "given more than once"
  (SPEC-018-14). O caminho de path segue "último vence" (decisão D4).
- O texto não é JSON de objeto, ou repete nome: recusa (SPEC-018-18).
- `{}`: não informado (`delete(used, name)`, como no path). Se for
  obrigatório, "required and missing" (SPEC-018-23).
- Propriedade `null`, em qualquer nível: recusa que nomeia a propriedade
  (SPEC-018-25).
- `deepObject`: `[` ou `]` no nome de propriedade, em qualquer nível, é
  recusado. No valor, vai escapado (SPEC-018-33).
- Combinação não definida, aninhamento e lista: vêm do `StyleError`,
  embrulhado com o parâmetro e a propriedade (SPEC-018-07, 20, 22).
- **Colisão** (`form` com explode): o nome de cada propriedade do topo
  é comparado com os nomes dos outros parâmetros `in: query` da operação
  (`op.Params` já junta operação e path item), informados ou não
  (SPEC-018-27). Entre dois objetos `form` com explode informados, a
  comparação é entre as propriedades dos dois (SPEC-018-28). Em
  `deepObject`, a chave crua (`color[R]`, antes do escape) é comparada com
  os nomes declarados (SPEC-018-30).
- **Paginação** (SPEC-018-29): a extensão não acrescenta parâmetro à query.
  `Paginate` segue a URL que a API devolve (`next` ou `Link`), e nenhum
  código em `pages.go` ou `cmd/` escreve query. Os parâmetros de paginação
  são, então, os declarados (`page`, `perPage`), e a regra é a de
  SPEC-018-27. O teste confere a recusa também com `--paginate` e com a
  entrada de paginação da tool (decisão D2).
- `allowReserved` não é tratado nesta spec. SPEC-018-38 vai no PR da
  SPEC-019 (decisão D3).

### Validação

O decoder de query da kin-openapi não serve. Ele divide a query já
decodificada: `a%2Cb,c` daria 3 itens, e `R=100&G=200` exige que a kin
adivinhe as chaves. A forma validada passa a ser separada da enviada, como
o path da SPEC-012:

- **Valor tipado** para objeto (o `any` de `ReadJSON`) e para lista 3.x sem
  explode (`itemValue` sobre `itemsOf`, como no path), conferido com
  `VisitJSON` e as mesmas opções. O motivo diz "property X" ou "item N".
  `fixes.path map[string]any` passa a ser chaveado por lugar e nome (`path`
  e `query` podem ter o mesmo nome). O laço de `validate` deixa de exigir
  `In == "path"` e usa `Problem{In: p.Value.In}`.
- **Rota:** `route()` tira da cópia da operação e do path item **todo**
  parâmetro de query objeto e toda lista 3.x sem explode, informado ou não.
  Com isso, nem a kin reclama de um parâmetro que ela não sabe ler, nem
  decodifica um objeto `form` a partir das chaves dos outros. O obrigatório
  ausente desses parâmetros é conferido em `invoke`, com o mesmo texto
  `required and missing` (SPEC-018-19).
- **`allowEmptyValue`** (SPEC-018-39): `route()` zera `AllowEmptyValue` na
  cópia dos parâmetros `spaceDelimited`, `pipeDelimited` e `deepObject` que
  ficam na kin (o escalar). Pelo grep, a kin v0.154.0 consulta esse campo em
  `validate_request.go` (linhas 232, 272 e 279). O trecho não foi lido em
  contexto: o implementador confere em T06.
- O resto não muda: escalar, lista com explode e Swagger 2.0 seguem na kin.

### Entradas

- **CLI, comando gerado:** a flag de parâmetro de query objeto passa a ser
  `StringArray` (como a de arquivo), em `newFlags.add`, e é lida com
  `GetStringArray` em `runEntry`, para a repetição chegar ao `invoke`
  (SPEC-018-14). `-p` já acumula. A ajuda (`commandHelp`) mostra a nota de
  objeto JSON também em query (SPEC-018-13).
- **`call`:** o mapa `list` de `call.go` passa a acumular também o parâmetro
  de query objeto (hoje `parsePairs` fica com o último).
- **MCP** (`arguments`): o objeto vai como veio (`json.RawMessage`) também
  em `p.In == "query"`. Em header continua recusado. O schema da tool já
  converte o schema do parâmetro (`c.convert(p.Schema)`): só falta o teste
  (SPEC-018-12).

## Artefatos

| Arquivo | Ação | Papel |
|---|---|---|
| `internal/invoke/style.go` | criar | mecanismo comum: `Value`, `ReadJSON`, `Escaper`, `Pair`, `Join`, `Delimited`, `Serialize`, `StyleError` |
| `internal/invoke/style_test.go` | criar | células da tabela, escape, `Reserved`, árvore ordenada, sem rede |
| `internal/invoke/queryparam.go` | criar | política da query: estilo, recusas, colisão, vazios, valor tipado |
| `internal/invoke/queryparam_test.go` | criar | critérios por `Prepare`, `req.URL.RawQuery` |
| `internal/invoke/invoke.go` | alterar | montagem da query em pares ordenados; `fixes` por lugar; laço de `validate`; `route()`; obrigatório ausente |
| `internal/invoke/pathparam.go` | alterar | `readObject` passa a usar `ReadJSON`, com as mesmas mensagens |
| `internal/invoke/invoke_test.go` | alterar | `TestQueryListaPorStyle` (linha 565): `csv=1,2&ex=1&ex=2&pp=1%7C2&sp=1%202&spx=1&spx=2` |
| `cmd/generated.go` | alterar | flag objeto de query repetível, leitura, ajuda |
| `cmd/call.go` | alterar | acumular `-p` de objeto em query |
| `cmd/objetos_query_test.go` | criar | mesma query em gerado, `call` e `--dry-run`; ajuda; repetição; paginação |
| `cmd/swagger2_test.go` | alterar | linha 229: `csv=a,b`, `ssv=c%20d`; linha 648: `=1,2` |
| `internal/mcpserver/server.go` | alterar | `arguments`: objeto em query |
| `internal/mcpserver/handler_test.go` | alterar | linha 282 vira caso aceito; header objeto segue recusado |
| `internal/mcpserver/objetos_query_test.go` | criar | mesma URI crua da CLI; schema da tool; `null`; paginação |
| `testdata/objetos-query.yaml`, `testdata/objetos-query-30.yaml` | criar | mesma fixture em 3.1.0 e 3.0.3 (só a linha `openapi` difere) |
| `docs/comandos-gerados.md`, `docs/servidor-mcp.md`, `docs/limitacoes.md`, `docs/swagger2.md` e os pares `.pt-BR.md` | alterar | como informar, formas, recusas, mudança de URL |
| `docs/specs/SPEC-002-comandos-gerados/spec.md`, `SPEC-004-servidor-mcp/spec.md`, `SPEC-007-swagger-2/spec.md`, `SPEC-012-estilos-path/spec.md` | alterar | emendas listadas na spec |
| `docs/specs/SPEC-018-objetos-query/spec.md` | alterar | notas de estado; emendas de D1 e D2, se aprovadas |

**Fixture.** Mesmo conteúdo em 3.0.3 e 3.1.0, com um teste que confere que
os dois arquivos só diferem na linha `openapi`. O parâmetro é sempre `color`,
com os schemas `Cor` (texto), `Cores` (lista de texto) e `RGB` (objeto, `R`,
`G` e `B` inteiros), e operações para:

- os cinco estilos da tabela, cada um nas três formas (`/form-e/{forma}`,
  `/form-n`, `/space-n`, `/pipe-n`, `/deep-e`);
- as combinações não definidas: `deepObject` com `explode: false`,
  `spaceDelimited` e `pipeDelimited` com `explode: true`, e `matrix`,
  `label`, `simple` e um nome inventado em query;
- validação: `required`, `enum`, `format: int64`, `additionalProperties:
  false`, livre e com schema;
- `deepObject` aninhado;
- colisões: propriedade `limit` contra o parâmetro declarado `limit`; dois
  objetos; parâmetro declarado `color[R]`;
- uma operação paginável (resposta com `next` e `items`) com `page`
  declarado;
- `allowReserved: true` em objeto;
- `allowEmptyValue: true` em `spaceDelimited`, `pipeDelimited` e
  `deepObject`;
- um header objeto.

## Cobertura dos critérios

"Query" é sempre o texto cru: `req.URL.RawQuery`, a URI recebida por um
`httptest` ou a linha do `--dry-run`. Nunca `URL.Query()`, que decodifica.
"Nas 4 entradas" é comando gerado, `call`, tool e `--dry-run`. "Sem envio"
quer dizer que o `httptest` conta zero requisições.

| Critério | Como é satisfeito | Como é verificado |
|---|---|---|
| SPEC-018-01 | `Serialize` `form` com explode; escalar e lista pelo caminho de hoje | célula em `style_test.go` e em `queryparam_test.go`, 3.0 e 3.1 |
| SPEC-018-02 | `Serialize`/`Delimited` com `,` literal | idem; `TestQueryListaPorStyle` atualizado (`csv=1,2`) |
| SPEC-018-03 | separador `%20` | idem (`sp=1%202`) |
| SPEC-018-04 | separador `%7C` | idem (`pp=1%7C2`, como hoje) |
| SPEC-018-05 | `deepObject` com `%5B`/`%5D` | idem |
| SPEC-018-06 | fixture 3.0.3 e 3.1.0 | tabela de 15 células (5 estilos, 3 formas) × 2 versões, comparando a query inteira; as células não definidas conferem a recusa |
| SPEC-018-07 | `StyleError` de `Serialize` | `deepObject` com escalar, lista e `explode: false`; `spaceDelimited` e `pipeDelimited` com objeto e explode: recusa que cita parâmetro, estilo e motivo; sem envio |
| SPEC-018-08 | lista com explode: um par por item | célula `spaceDelimited`/`pipeDelimited` explode (`spx=1&spx=2`) |
| SPEC-018-09 | checagem explícita do estilo | `matrix`, `label`, `simple` e nome inventado nas 4 entradas; não informado não bloqueia; operação segue em `--help` e `tools/list` |
| SPEC-018-10 | caminho único em `Prepare` | mesma query esperada nas 4 entradas, para objeto `form`, `deepObject` aninhado e lista sem explode |
| SPEC-018-11 | `ReadJSON` por tokens; MCP passa `RawMessage` | chaves fora de ordem alfabética (`{"R":..,"G":..,"B":..}`) em cada estilo, por flag, `-p` e tool |
| SPEC-018-12 | `c.convert(p.Schema)` já existente | teste do `inputSchema`: `type: object`, propriedades, tipos e `required`; chamada com objeto aceita |
| SPEC-018-13 | `commandHelp` com nota de objeto em query | saída de `--help` |
| SPEC-018-14 | flag `StringArray`; `call` acumula; recusa em `invoke` | flag repetida, `-p` repetido, `call -p` repetido: recusa que nomeia o parâmetro; sem envio |
| SPEC-018-15 | `VisitJSON` no valor tipado, `Problem{In: "query"}` | propriedade obrigatória ausente, `{"R":"100"}`, `enum`, `maximum`, `additionalProperties: false`; mensagem com parâmetro e propriedade; também `--dry-run` |
| SPEC-018-16 | `VisitJSON` | chave não declarada aceita (livre), validada (com schema) e enviada na forma do estilo |
| SPEC-018-17 | `json.Number` e texto do token | `9007199254740993` e `9223372036854775807` (`int64`), `true`/`false` na query crua |
| SPEC-018-18 | `ReadJSON` | `abc`, `[1]`, `"x"`, `{"a":1,"a":2}`, sobra depois do `}`: recusa, sem envio |
| SPEC-018-19 | obrigatório conferido em `invoke` para os tirados da rota | `deepObject` e `form` obrigatórios ausentes: mensagem com `--flag` (CLI) e a propriedade (tool) |
| SPEC-018-20 | `StyleError` de aninhamento | `{"a":{"b":1}}` e `{"a":[1]}` em `form`, `spaceDelimited` e `pipeDelimited`: recusa com parâmetro e propriedade |
| SPEC-018-21 | `Serialize` recursivo em `deepObject` | `color%5Ba%5D%5Bb%5D=1` e três níveis |
| SPEC-018-22 | `StyleError` de lista em `deepObject` | lista no topo e aninhada: recusa com parâmetro e propriedade |
| SPEC-018-23 | `{}` apaga de `used` | opcional: some da query; obrigatório: "required and missing" |
| SPEC-018-24 | `Serialize` com valor vazio | `R=&G=200`, `color%5BR%5D=`, `color=R,,G,200`; schema com `minLength: 1` recusa |
| SPEC-018-25 | política: `null` em qualquer nível | `{"R":null}` e aninhado, com schema que aceita `null`: recusa com a propriedade |
| SPEC-018-26 | `arguments` (`null` = não informado, já hoje) | tool com `{"color":null}`: opcional some; obrigatório "required and missing" |
| SPEC-018-27 | colisão com os declarados | propriedade `limit` com `limit` declarado, informado ou não: mensagem com objeto, propriedade e o outro parâmetro |
| SPEC-018-28 | colisão entre objetos informados | dois objetos `form` com `name`: recusa; sem envio |
| SPEC-018-29 | regra de 27 (a extensão não acrescenta parâmetro; D2) | objeto com propriedade `page` na operação paginável, com `--paginate`, `call --paginate` e `paginate: true` na tool: recusa; sem envio |
| SPEC-018-30 | colisão de `deepObject` pela chave crua | `color[R]` sem declarado: aceito; com `color[R]` declarado: recusa |
| SPEC-018-31 | `Escaper.Name`/`Data` com `%20` | `{"a&b":"c=d e+f"}` dá `a%26b=c%3Dd%20e%2Bf`; `#`, `%`, `?`, `/` em nome e valor; o servidor recebe uma chave só |
| SPEC-018-32 | `Data(s, sep)` escapa o separador | lista `a,b`+`c` dá `color=a%2Cb,c`; `{"x":"1,2"}` dá `color=x,1%2C2`; espaço e `|` no dado em `spaceDelimited` e `pipeDelimited`, sem recusa |
| SPEC-018-33 | política de `deepObject` | nome com `[` ou `]` recusado; valor com `[]` vai `%5B%5D` |
| SPEC-018-34 | `spec.Line` nas mensagens | estilo, nome de propriedade e valor com `\x1b` e `\n`: mensagem sem controle cru |
| SPEC-018-35 | `Delimited` com o separador do `collectionFormat` | `cmd/swagger2_test.go` atualizado: `csv=a,b`, `ssv=c%20d`, `pipes=3%7C4`, `tsv=1%092`; `multi` igual |
| SPEC-018-36 | mesma ordem (por nome) e mesmo escape, salvo o espaço (D1) | testes atuais de escalar e lista com explode, sem mudar a expectativa (`mcp_test.go:85`, `invoke_test.go:373`); caso com espaço conforme D1 |
| SPEC-018-37 | path, header e cookie sem mudança | `make vet test build`; testes de SPEC-002, 004, 005, 007 e 012 sem relaxar, salvo os listados em Artefatos; header objeto na tool segue recusado |
| SPEC-018-38 | no PR da SPEC-019 (D3): `Escaper.Reserved` nos valores de propriedade, sobre o contrato do ponto de reuso | no plano da 019: `{"p":"a:/?@!$'()*;=b"}` literal; `& # + [ ]` codificados; `,` em `form` sem explode `%2C`; `%2F` passa; `50%` dá `50%25`; nome sempre escapado. Nesta spec, só o caso sem o campo (= 31) |
| SPEC-018-39 | `route()` zera `AllowEmptyValue` nesses estilos; objeto e lista sem explode já fora da kin | com e sem `allowEmptyValue` em `spaceDelimited`, `pipeDelimited` e `deepObject`: mesma query e mesma recusa, inclusive para o valor vazio |

## Conformidade com o briefing

- Uma fonte e uma regra para CLI e MCP: tudo em `invoke`, e as entradas só
  levam o texto ou o JSON cru.
- A validação contra o schema acontece antes do envio, inclusive em
  `--dry-run`, e não tem opção de pular.
- Nenhuma dependência nova: só `kin-openapi` v0.154.0 (a do `go.mod`; o
  `CLAUDE.md` ainda diz v0.153.0) e a biblioteca padrão.
- O MCP continua com todas as tools: a operação com parâmetro inválido
  segue listada, e só a chamada é recusada.
- Docs com par `.pt-BR.md`. O `CHANGELOG.md` só tem seções de release (feito
  pelo Ian); o PR destaca a mudança de URL das listas sem explode e do
  Swagger 2.0 (e do espaço, conforme D1).

## Conferência da tabela "Style Examples"

Lido (sem rodar): `openapi3filter/req_resp_decoder_test.go` da kin-openapi
v0.154.0, casos "query object". Eles usam `param=id,foo,name,bar` (`form`
sem explode), `id=foo&name=bar` (`form` com explode), `param=id foo name
bar`, `param=id|foo|name|bar` e `param[id]=foo&param[name]=bar`. São
entradas do decoder, já decodificadas, então confirmam a estrutura de
SPEC-018-01 a 05 (inclusive o `color=` em `spaceDelimited` e
`pipeDelimited`), mas não a codificação.

**Não conferido:** a codificação dos separadores (`%20`, `%7C`, `%5B`)
contra o texto oficial da OAS 3.1.1, por falta de acesso à web. Ela vem da
spec e da conferência do `especialista-openapi`.

## Alternativas descartadas

- **Manter `url.Values.Encode`.** Ordena as chaves (quebra SPEC-018-11),
  usa `+` para espaço e escapa a vírgula separadora.
- **Validar pela kin a partir da query montada.** O decoder divide o texto
  já decodificado (vírgula do dado), e o `form` com explode lê o objeto a
  partir de chaves soltas.
- **Política dentro de `Serialize`.** A SPEC-017 não conseguiria reusar
  (tabela do ponto de reuso).
- **Um `readObject` novo só para query.** Duplicaria a leitura por tokens.
  `ReadJSON` serve aos dois, e `readObject` vira uma camada sobre ele.
- **Flags por propriedade** (`--filter-status`): fora de escopo na spec.

## Riscos

- **Mensagem de lista sem explode muda.** A lista sai da kin para o
  `VisitJSON`, e o sufixo "(allowed values: ...)" que `problems()` põe pode
  não aparecer. Sinal: teste que procura esse texto falha. Se o texto
  importar, o implementador põe o sufixo no laço tipado.
- **`additionalProperties: false` no validador 2020-12 (3.1).** O nome da
  propriedade pode vir no texto e não no ponteiro. Sinal: o teste de
  SPEC-018-15 não acha a propriedade na mensagem (`fromText` cobre "at '/x'",
  não "additional property").
- **Tirar da rota todo objeto e lista sem explode** dispensa a kin também
  para o obrigatório. Se a checagem própria esquecer o path item, o
  obrigatório some. Sinal: teste de SPEC-018-19 com o parâmetro declarado no
  path item.
- **`http.NewRequest` com a query crua.** O Go guarda `RawQuery` como veio.
  Um `%` solto que escapasse do `Escaper` seria um erro de URL. Sinal: o
  teste de `%` solto com `Reserved`.
- **Mesmo nome em path e query.** Coberto chaveando `fixes` por lugar.
  Sinal: o teste com `id` em path e em query.
- **Lista sem explode informada já juntada.** Resolvido por D5: pela CLI,
  lista `form` sem explode é dividida pela vírgula em `cmd`
  (`splitLists`, no comando gerado e no `call`), antes do `invoke`; a tool
  não passa por ali, então a vírgula dentro de um item (SPEC-018-32) só vai
  pela tool. `spaceDelimited` e `pipeDelimited` não são divididos: um valor
  já juntado também é dividido, pelo separador do estilo (decisão A,
  Retrabalho 1). Teste em `cmd/objetos_query_test.go`.
- **Janela entre SPEC-018 e SPEC-019** (D3): `allowReserved` em objeto é
  ignorado até o merge da 019 (valor escapado como em 31). Não há release
  entre os dois merges.
- **`;` cru na query** some em `URL.Query()` (achado da 019). Nesta spec,
  `;` de dado sai sempre `%3B`, então nada muda aqui.
- **Quem compara a URL crua** (assinatura, cache) vê outra URL nas listas
  sem explode e no Swagger 2.0 (e no espaço, conforme D1). É o que a spec
  aceita em Compatibilidade.

## Decisões do Ian

Aprovadas em 2026-12-30, com as recomendações, repassadas pela sessão
principal.

1. **D1 — Espaço na query.** `%20` em toda a query, também em escalar e em
   lista com explode; SPEC-018-36 e a Compatibilidade emendadas.
   Decidido pelo Ian em 2026-12-30.
2. **D2 — Premissa de SPEC-018-29.** A extensão não acrescenta parâmetro de
   paginação à query; o critério passa a dizer "a regra de SPEC-018-27 vale
   também com `--paginate`". Decidido pelo Ian em 2026-12-30.
3. **D3 — SPEC-018-38.** Sai no PR da SPEC-019 (T10b fica pendente); a
   SPEC-018 fica `parcial` no índice até lá. Decidido pelo Ian em
   2026-12-30.
4. **D4 — Alcance de SPEC-018-14.** Objeto repetido recusado só em query; em
   path continua valendo o último. Decidido pelo Ian em 2026-12-30.
5. **D5 — Lista sem explode pela CLI** (emenda nova). A entrada pela CLI de
   lista sem explode continua dividida pela vírgula, como hoje: `-p csv=1,2`
   vale como 2 itens. Critério novo SPEC-018-40. Decidido pelo Ian em
   2026-12-30. Achado na implementação: o pedido citava "mesma regra da
   SPEC-012 para path", mas em path `-p ids=1,2` é um item só
   (SPEC-012-12); a SPEC-018-40 não repete essa comparação, e path não
   mudou.

### Retrabalho 1 (PR #114)

6. **A — Lista sem explode pela CLI.** `spaceDelimited` e `pipeDelimited`
   também são divididos pelo separador do estilo (`-p "sp=1 2"`,
   `-p "pp=1|2"`: dois itens), como antes; no Swagger 2.0 a divisão pelo
   `collectionFormat` continua no `invoke`. SPEC-018-40 emendado. Decidido
   pelo Ian em 2026-12-30.
7. **B — `deepObject` sem `explode` declarado.** Vale `explode: true`, como
   na `kin-openapi`; "Formas" e SPEC-018-07 emendados. Decidido pelo Ian em
   2026-12-30.

Achados do `revisor` tratados: `-p ids=007`/`+5` em lista de inteiros sem
explode passa a ser recusado (registrado na Compatibilidade, não
restaurado); array em parâmetro objeto de query na tool tem mensagem
própria; erro de schema em propriedade aninhada nomeia o caminho inteiro.

## Notas da implementação

- `Escaper.Data(s, sep)` não usa `sep` hoje (`url.QueryEscape` já escapa
  `,`, espaço, `|` e tabulação); o parâmetro fica para o `allowReserved` da
  SPEC-019, como no contrato.
- `Delimited` recebe o separador codificado e acha o cru com
  `url.PathUnescape` para passar a `Data`.
- `Serialize` também recusa `null` e estilo desconhecido com `StyleError`
  (quem chama tira o `null` antes, como a SPEC-017 fará).
- `deepObject` sem `explode` declarado segue o padrão da `kin-openapi`
  (`explode: true`; decisão B).
- Escalar em `spaceDelimited` e `pipeDelimited` continua recusado pela
  `kin-openapi` ("invalid serialization method"), como antes; a tabela de
  testes só confere lista e objeto nesses estilos.
- SPEC-018-39: `allowEmptyValue` zerado na cópia da rota para
  `spaceDelimited`, `pipeDelimited` e `deepObject`; sem isso, lista com
  explode `[""]` passaria (conferido).
- A colisão também compara as chaves de `deepObject` e de objetos `form`
  com explode entre si (mesma chave crua na query).
