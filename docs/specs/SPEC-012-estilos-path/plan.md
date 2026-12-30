---
spec: SPEC-012
criado_em: 2026-12-29
atualizado_em: 2026-12-29
---

# Plano — SPEC-012

Plano aprovado pelo Ian em 2026-12-29, com as recomendações da seção
"Decisões do Ian".

## Abordagem

Toda a regra fica em `internal/invoke`, por onde já passam o comando gerado,
`call`, a tool MCP e o `--dry-run` (`invoke.Prepare`). `Input` não muda: lista
chega como vários valores em `Params`, objeto como um texto JSON.

### Montagem (`internal/invoke/pathparam.go`, novo)

- **Forma do valor**, por `spec.TypeName` sem `null`: só `array` é lista, só
  `object` é objeto, o resto é escalar (uniões ficam como escalar). `Shape(s)`
  é exportado, para a ajuda e o MCP.
- **Estilo**: `p.SerializationMethod()` (padrão `simple`, `explode: false`).
  Essa função não acusa estilo inválido em path: a recusa de estilo fora de
  `simple`, `matrix` e `label` é uma checagem explícita, antes de ler o valor.
- **Objeto**: lido por tokens (`json.Decoder` com `UseNumber`), o que mantém a
  ordem e os dígitos e permite recusar nome repetido, valor objeto, lista ou
  `null`, texto que não é objeto e sobra depois do `}`.
- **Escape**: `url.PathEscape` em cada item, nome e valor. Ele escapa `;`, `,`,
  `/`, `?`, `#`, `%` e espaço, mas **não** escapa `=` nem `.` (conferido em
  `net/url/encoding_table.go` do Go 1.27.5). Em objeto com `explode: true`,
  `=` vira `%3D`. Em `label` com `explode: true`, `.` em item, nome ou valor é
  recusado. Os delimitadores do estilo entram literais.
- **Vazios**: em `matrix`, valor vazio (escalar, item, propriedade ou o
  resultado inteiro juntado sem `explode`) sai sem o `=` (`;color`). Lista sem
  itens e objeto `{}` são "não informados". Segmento `.` ou `..` já é recusado
  por `dotSegments`, sem mudança.
- **`[""]`** (um item vazio) depende da entrada: `--color ""` numa flag de
  lista chega sem itens (`GetStringArray` do pflag v1.1.0 devolve `[]`), logo
  não informado; `-p color=` e `[""]` na tool são uma lista com um item vazio.
  Em `matrix` vale a regra acima, em `label` o segmento vira `.` e é recusado,
  e em `simple` o resultado vazio conta como não informado (como o escalar `""`
  hoje, para não enviar `/items/`).

### Ligação no `Prepare` (`internal/invoke/invoke.go`)

- O ramo de `case "path"` com `sep != ""` (Swagger 2.0) fica como está e vem
  primeiro. O código novo vale só com `sep == ""`: o ramo do Swagger re-divide
  valor já juntado, o oposto de SPEC-012-12.
- `used` passa a guardar se o parâmetro foi informado, para lista ou objeto
  vazios não virarem "parameter does not exist" nem entrarem em `informed`. Um
  `Params[k]` sem valores (flag de lista com `""`) também não é desconhecido.

### Validação

O decoder de path da kin-openapi não serve para lista e objeto: ele divide pelo
delimitador (quebra SPEC-012-12, 15 e 16) e trata `""` como ausente. A forma
validada é separada da enviada, como já se faz com `fixes`.

- **Escalar**: `pathParams[name]` = prefixo do estilo (`""`, `"."` ou
  `";nome="`) + valor cru. O decoder tira o prefixo, então `.blue` informado é
  validado como `.blue`. Em `simple` nada muda.
- **Lista e objeto**: o valor tipado é conferido com `Schema.VisitJSON`, com as
  mesmas opções de `openapi3filter.ValidateParameter` (`MultiErrors`,
  `lenientRegex`, JSON Schema 2020-12 na 3.1). O erro é embrulhado em
  `openapi3filter.RequestError{Parameter: p, Err: err}` e passa por
  `problems()`: mensagens, valores do `enum` e rótulos ficam iguais.
  `route()` tira esse parâmetro da cópia da operação e do path item, senão o
  filtro o acusa de ausente.
- **Tipo dos itens**: o texto do item vira JSON pelo schema de `items`, com a
  regra que hoje é `fieldValue` (`cmd/generated.go`). Ela é **movida** para
  `invoke` e usada pelos dois. Item sem tipo declarado é texto. O JSON é
  decodificado com `UseNumber`. Falha de conversão sai como
  `Problem{In: "path", Name}`, para o rótulo (`--flag`, `-p`, propriedade da
  tool) aparecer.
- Objeto é validado a partir do próprio JSON informado, com `UseNumber`.

### Entradas

- **CLI**: a flag de lista já é repetível e `call` já acumula `-p` de lista;
  objeto já é flag de texto. Muda só a ajuda (`commandHelp`): em parâmetro de
  path lista, "repeat the flag for each item" (ou o `-p`); em objeto, "JSON
  object".
- **MCP** (`arguments`, `internal/mcpserver/server.go`): parâmetro de path com
  `Shape` objeto recebe o JSON cru (bytes como vieram) como valor único.
  Objeto em qualquer outro parâmetro continua recusado. O schema da tool já
  declara array e objeto; não muda.

## Artefatos

| Arquivo | Ação | Papel |
|---|---|---|
| `internal/invoke/pathparam.go` | criar | forma, estilo, escape, vazios, recusas, valor tipado |
| `internal/invoke/invoke.go` | alterar | ramo `path`, `used`, validação e `route()` |
| `cmd/generated.go` | alterar | ajuda; `fieldValue` passa a vir de `invoke` |
| `internal/mcpserver/server.go` | alterar | objeto em parâmetro de path |
| `testdata/estilos.yaml` | criar | fixture 3.1: cada estilo, explode e forma, e um path com `style: form` |
| `internal/invoke/pathparam_test.go` | criar | 18 células, escape, vazios, recusas, validação |
| `cmd/generated_test.go`, `internal/mcpserver/handler_test.go` | alterar | mesma URL por entrada, ajuda |
| `docs/comandos-gerados.md`, `docs/servidor-mcp.md`, `docs/limitacoes.md` e os pares `.pt-BR.md` | alterar | como informar; mudança de `label` |
| `docs/specs/SPEC-002-comandos-gerados/spec.md`, `docs/specs/SPEC-004-servidor-mcp/spec.md` | alterar | emendas aprovadas |

## Cobertura dos critérios

"Na rede" quer dizer conferir `req.URL.EscapedPath()`, a URI crua recebida no
servidor de teste ou a linha do `--dry-run`, nunca `URL.Path` (decodificado).

| Critério | Como é satisfeito | Como é verificado |
|---|---|---|
| SPEC-012-01 | montagem `simple`, explode false | tabela em `pathparam_test.go` |
| SPEC-012-02 | montagem `simple`, explode true | idem |
| SPEC-012-03 | montagem `label`, explode false | idem |
| SPEC-012-04 | montagem `label`, explode true | idem |
| SPEC-012-05 | montagem `matrix`, explode false | idem |
| SPEC-012-06 | montagem `matrix`, explode true | idem |
| SPEC-012-07 | 18 casos (3 estilos, 2 explode, 3 formas) | caminho completo de cada um, na rede |
| SPEC-012-08 | caminho único em `Prepare` | mesma URL esperada: comando gerado, `call`, `--dry-run` e tool |
| SPEC-012-09 | flag repetida, `-p` repetido, array na tool | testes por entrada, com ordem não alfabética |
| SPEC-012-10 | leitura por tokens; MCP passa o JSON cru | chaves fora de ordem; no MCP, argumento como `json.RawMessage` (um `map` é reordenado pelo cliente) |
| SPEC-012-11 | `commandHelp` | teste da saída de `--help` |
| SPEC-012-12 | `VisitJSON` sobre o valor tipado, sem dividir texto | obrigatório, tipo de item e propriedade, `enum`, `maxLength`; item com `,`, `;`, `.` |
| SPEC-012-13 | dígitos crus e `UseNumber` | `9007199254740993` e `9223372036854775807` (`format: int64`) em lista e objeto |
| SPEC-012-14 | `url.PathEscape` | texto exato da spec, na rede |
| SPEC-012-15 | escape por item | os dois exemplos da spec |
| SPEC-012-16 | `=` vira `%3D` em objeto com explode | `{"a=b":"c;d"}` em `matrix`; também `simple` e `label` |
| SPEC-012-17 | recusa de `.` em `label` com explode | item, nome, valor recusados; escalar `1.5` dá `.1.5`; nada enviado |
| SPEC-012-18 | escalar `simple` no mesmo `PathEscape` e mesmo decoder | testes atuais sem alteração e um caso com `a b/c` |
| SPEC-012-19 | `;color` quando vazio; prefixo cru no validador | escalar, item de lista, propriedade; schema com `minLength: 1` recusa |
| SPEC-012-20 | `dotSegments`, sem mudança | `label` com `""`, `.` e lista `[""]` |
| SPEC-012-21 | vazio não marca informado | `[]`, `{}` e flag de lista `""`: "required and missing" |
| SPEC-012-22 | checagem explícita do estilo | `form`, `deepObject`, `spaceDelimited`, inventado: nas 4 entradas; operação segue em `--help` e `tools/list` |
| SPEC-012-23 | leitura por tokens | não JSON, aninhado, nome repetido, sobra, `null` |
| SPEC-012-24 | ramo do Swagger e de query e header intactos | `make vet test build`; testes de SPEC-002, 004 e 007 sem relaxar |
| SPEC-012-25 | o valor nunca é inspecionado por prefixo | `.blue` dá `..blue`; `;color=blue` dá `;color=%3Bcolor=blue` |

## Conformidade com o briefing

- Uma fonte e uma regra para CLI e MCP: tudo em `invoke`.
- Validação contra o schema antes do envio, sem opção de pular.
- Sem dependência nova; só `kin-openapi` e biblioteca padrão.
- Docs com par `.pt-BR.md`. O `CHANGELOG.md` só tem seções de release, então
  infere-se que é escrito no release (do Ian); o PR deve destacar a mudança de
  SPEC-012-25.

## Conferência da tabela "Style Examples"

Lido no plano: `openapi3filter/req_resp_decoder_test.go` da kin-openapi
**v0.154.0** (a do `go.mod`; `CLAUDE.md` e a spec ainda citam v0.153.0). Os
casos "path primitive", "path array" e "path object" concordam com as formas de
SPEC-012-01 a 06.

**Não conferido:** a coluna "empty" (SPEC-012-19 a 21), sem caso nesses testes,
e o texto oficial da OpenAPI (sem acesso à web).

## Alternativas descartadas

- Entregar o valor montado ao decoder da kin: divide pelo delimitador.
- Trocar `Schema` por `content: application/json` na cópia da rota: o decoder
  de conteúdo usa `float64` e estraga inteiro grande, e trocá-lo afetaria os
  parâmetros com `content` da mesma operação.
- Unificar com o `collectionFormat` do Swagger 2.0: re-divide valores.
- Campo novo em `Input` para objeto: obrigaria as três entradas a saber o tipo.

## Riscos

- `call -p ids=a,b` em lista de path da 3.x: a URL continua `a%2Cb`, mas a
  validação passa a ver um item só (SPEC-012-12); quem contava com a divisão é
  recusado se os itens tiverem `enum` ou tipo numérico.
- `VisitJSON` com `json.Number` e `format: int64` na 3.1 não foi exercitado.
  Sinal: o teste de SPEC-012-13 falha.
- Schema de objeto só com `properties`, sem `type`, continua tratado como
  escalar, como hoje.
- Lista com item sem `type` mas com `enum` numérico seria validada como texto.
- A conversão de item é mais rígida que o decoder da kin: `007` e `+5` passam
  num inteiro escalar, mas não num item de lista.

## Decisões do Ian

Aprovadas com o plano, conforme as recomendações abaixo.

1. **`null` como valor de propriedade de objeto** (`{"R":null}`): recusado
   antes do envio. Decidido pelo Ian em 2026-12-29. A spec diz "só
   propriedades com valor escalar" e não cita `null`; não há forma na URL, e o
   MCP já recusa `null` como item de lista. Alternativas descartadas: omitir a
   propriedade ou enviá-la vazia.
2. **Lista de um item vazio em `matrix` sem `explode`** (`-p color=`): vai
   como `;color`. Decidido pelo Ian em 2026-12-29. SPEC-012-19 só fala do
   escalar e de `explode: true`; `;color` é o que a RFC 6570 manda para
   resultado vazio (citada de memória). Alternativa descartada: `;color=`.
3. **Lista `[""]` em `simple`**: tratada como não informada (obrigatório
   recusado), em vez de enviar o segmento vazio. Decidido pelo Ian em
   2026-12-29.
