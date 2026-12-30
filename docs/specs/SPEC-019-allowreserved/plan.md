---
spec: SPEC-019
criado_em: 2026-12-30
atualizado_em: 2026-12-30
---

# Plano — SPEC-019

Aprovado pelo Ian em 2026-12-30, com as recomendações (seção "Decidido pelo
Ian em 2026-12-30" no fim). Começou depois do merge da SPEC-018 (#94) na
`main`; "como hoje" aqui é o comportamento depois dela. O `plan.md` da SPEC-018
não existia quando este plano foi escrito; a conferência do contrato contra o
código está logo abaixo.

## Abordagem

A regra fica em `internal/invoke` (`Prepare`), por onde passam o comando
gerado, `call`, a tool MCP e o `--dry-run`. `Input` não muda.

### Contrato exigido da SPEC-018

A conferir na `main` antes de começar (T01). Se faltar algum item, a tarefa
volta para a sessão principal.

1. A query enviada é montada por pares já codificados, sem passar por
   `url.Values.Encode()` (que reordena, troca espaço por `+` e recodificaria o
   que vai literal).
2. Uma única função codifica dado de query (escalar, item de lista, valor de
   propriedade de objeto). Cada dado é codificado sozinho, antes de ser juntado.
3. O separador do estilo é emitido fora dessa função; o mesmo caractere dentro
   do dado continua codificado.
4. Nome de parâmetro, nome de propriedade e colchetes de `deepObject` usam
   codificação própria, que nunca recebe `allowReserved`.
5. A forma validada é separada da enviada também para lista e objeto de query
   (valor tipado ou `fixes.query`), para que o valor possa ser decodificado
   antes da validação.

**Conferência (T01, 2026-12-30, `implementador`, `main` em 26eebbb).** Itens
1 a 4 cumpridos: a query é montada por `Pair` e `Join` (`queryparam.go`,
`joinQuery`); `Escaper.Data` (`style.go`) codifica cada dado; o separador é
emitido por `Delimited` e `Serialize`; `Escaper.Name` e os `%5B`/`%5D` de
`deepObject` ficam fora de `Data`. `Data` recebia `sep` mas o ignorava (bastava
`QueryEscape`); o modo reservado passou a usá-lo. Item 5 parcial: lista sem
explode e objeto são validados pelo valor tipado, mas escalar e lista com
explode são lidos pela `kin-openapi` da URL enviada, por `URL.Query()`, que
descarta o par com `;` cru; a cópia validada do Swagger 2.0 também passa por
`URL.Query()` e `Encode()`. Adaptação, sem voltar à sessão principal: com
`allowReserved`, `buildQuery` devolve os valores como o servidor os lê
(`check`, `QueryUnescape` do dado já codificado) e eles vão por
`fixes.query`, que troca o par descartado; o valor tipado (lista sem explode e
strings de objeto, em qualquer nível) também é decodificado. O Swagger 2.0 não
tem `allowReserved`, então a cópia dele nunca tem `;` cru.

### `allowReserved`

A função de codificação de dado ganha o modo reservado, ativo só quando o
parâmetro é `in: query`, tem `schema` e `allowReserved: true`. Ela percorre os
bytes do valor:

- `%` seguido de dois hexadecimais: os três bytes vão como estão;
- `: / ? @ ! $ ' ( ) * ; =`: literais;
- `,`: literal, salvo quando a vírgula é o separador (lista ou objeto `form`
  sem `explode`), caso em que vai `%2C`;
- qualquer outro byte: a codificação da SPEC-018 (`v[i:i+1]`, nunca
  `string(v[i])`, que estraga byte não ASCII).

Sem o modo, o caminho é o da SPEC-018, sem mudança de bytes.

### Validação com `allowReserved`

**Achado que muda o desenho** (lido em `net/url/url.go` do Go instalado):
`ParseQuery` considera inválido o par com `;` cru, e `URL.Query()` o descarta
em silêncio. A `kin-openapi` lê a query por `URL.Query()`. Sem tratamento, um
valor com `;` seria dado como "required and missing" ou passaria sem validação.

O validador nunca lê a forma reservada. Para cada parâmetro informado com
`allowReserved`, ele recebe o que o servidor lê: cada dado codificado passa por
`url.QueryUnescape` e é recodificado normalmente, pelo gancho `fixes.query` que
já existe. Lista e objeto juntados por separador são validados pelo valor tipado
(item a item, decodificado depois de separar), como o path da SPEC-012, para que
`a%2Cb` continue sendo um item só.

### `allowEmptyValue`

Um predicado exportado, usado por envio, validação, ajuda, CLI e schema da
tool:

```go
// AllowsEmpty: query, com schema, allowEmptyValue e estilo form (ou ausente).
func AllowsEmpty(p *openapi3.Parameter) bool
```

- **Envio:** se `AllowsEmpty` e os valores são exatamente `[""]`, vai `nome=` e
  nada mais é interpretado (nem lista, nem objeto JSON, nem `collectionFormat`).
  O nome entra num conjunto de "informados vazios".
- **Validação (`route()`):** a cópia validada **tira** os parâmetros
  informados vazios e põe `AllowEmptyValue = false` em **todos** os demais. A
  `kin-openapi` v0.154.0 honra o campo em qualquer estilo e local, e numa lista
  `["", "abc"]` de inteiros com o campo ela aceita tudo sem conferir `abc`. Com
  este desenho, o vazio não depende do decoder (vale para `allOf`, `anyOf`,
  `oneOf`, `enum`, `pattern`), o valor não vazio é validado como sem o campo, e
  path, header e cookie ignoram o campo.
- **Swagger 2.0:** a conversão da `kin-openapi` copia o campo só para o schema.
  `fix2`/`markParam` passa a copiá-lo para o parâmetro `in: query`, **antes** do
  retorno antecipado para parâmetro que não é lista, nas três chamadas
  existentes (componentes, path item, operação).
- **CLI, lista:** `--q=` chega do `pflag` como lista sem itens e hoje conta como
  não informado. Em `runEntry`, lista mudada, vazia e com `AllowsEmpty` vira
  `[""]`. Sem o campo, nada muda.
- **Booleano:** `--q` continua `true` (`NoOptDefVal`); `--q=` já chega como `""`.
- **Ajuda:** acrescenta `; to send it empty: --q=` (ou `-p q=` sem flag).
- **MCP:** a propriedade do schema vira `anyOf` do schema original com
  `{"const": ""}` e, em lista, também com a forma `[""]` (array de exatamente um
  item `""`). `description`, `examples` e `deprecated` ficam no nível de fora,
  como `value()` já faz para `orNull` (extrair o mesmo trecho). A descrição
  ganha `May be sent empty ("").`. `arguments` não muda: `""` e `[""]` já viram
  `[""]`; `[]` e `null` já são não informado.

### Paginação

`pages.go` segue a URL da API, sem mudança. A função `query()`, que só escreve o
resumo "to continue", passa a trocar `;` por `%3B` antes de ler, para não sumir
com o par.

## Artefatos

| Arquivo | Ação | Papel |
|---|---|---|
| `internal/invoke` (arquivo da SPEC-018 com a codificação da query) | alterar | modo reservado; forma validada decodificada |
| `internal/invoke/invoke.go` | alterar | vazio no envio; `route()` |
| `internal/invoke/queryparam.go` (ou o arquivo da SPEC-018) | criar/alterar | `AllowsEmpty` |
| `internal/invoke/pages.go` | alterar | `query()` com `;` |
| `internal/spec/swagger2.go` | alterar | `allowEmptyValue` no parâmetro |
| `cmd/generated.go` | alterar | lista vazia e ajuda |
| `internal/mcpserver/schema.go` | alterar | `anyOf` e descrição |
| `testdata/query-allow.yaml` | criar | fixture 3.x |
| `testdata/query-allow-swagger2.yaml` | criar | fixture 2.0 |
| `internal/invoke/queryallow_test.go` | criar | codificação, validação, vazios |
| `cmd/queryallow_test.go`, `internal/mcpserver/queryallow_test.go` | criar | paridade, ajuda, schema |
| `internal/spec/swagger2_test.go` | alterar | cópia do campo |
| `docs/comandos-gerados`, `docs/servidor-mcp`, `docs/swagger2`, `docs/limitacoes` (`.md` e `.pt-BR.md`) | alterar | como informar; limite do `;` |
| specs citadas em "Emendas" | alterar | emendas aprovadas |

### Fixtures

- `query-allow.yaml`: 3.1. O teste troca a linha `openapi: 3.1.0` por `3.0.3`
  para rodar as duas versões, então os schemas usam só o que vale em ambas (um
  arquivo só, em vez do par `-30.yaml` do repo, para as duas não divergirem).
  Parâmetros: pares com e sem `allowReserved` e com e sem `allowEmptyValue`, para
  texto, inteiro, número, booleano, lista (`explode` true e false), `minLength`,
  `enum`, `pattern`, `format`, `required`; lista `spaceDelimited` e
  `pipeDelimited` e objeto `deepObject`, `form` com e sem `explode`; um parâmetro
  em path, header e cookie com os dois campos; um paginável.
- `query-allow-swagger2.yaml`: `in: query` com `allowEmptyValue` escalar
  (inteiro, booleano, texto), lista (`csv`, `multi`), um em `$ref` de
  `#/parameters`, um no path item.

### Docs e guias

Em inglês, com par `.pt-BR.md`: `--q=`/`-p q=`/`""`; diferença entre vazio e não
informado; caracteres literais com `allowReserved` e regra do `%`; servidores que
rejeitam `;` cru; `--q ""` em booleano (decisão 1). `CHANGELOG.md` fica para o
release.

### Emendas (aplicadas na implementação)

- SPEC-002 ("Flags", "Validação antes do envio", SPEC-002-31).
- SPEC-004 ("Tools", SPEC-004-12).
- SPEC-007 (`allowEmptyValue` de `in: query`).
- SPEC-012 ("Fora de escopo", linha `allowReserved`).
- SPEC-017: nota sobre o Encoding Object e o `formData`. A spec não está nesta
  árvore; emendar se já estiver na `main`, senão avisar a sessão principal.
- SPEC-018: o texto lido já traz 018-38 e 018-39; só conferir (decisão 5).

## Cobertura dos critérios

"Na rede" é a `RequestURI` recebida pelo servidor de teste, `req.URL.RawQuery`
ou a linha do `--dry-run`. Nunca `r.URL.Query()`, que descarta par com `;`.

| Critério | Como é satisfeito | Como é verificado |
|---|---|---|
| SPEC-019-01 | modo reservado desligado por padrão | caracterização escrita antes da mudança; `false` e ausente dão os mesmos bytes |
| SPEC-019-02 | conjunto literal | `a:/?@!$'()*,;=b` dá `q=` com o mesmo texto, na rede |
| SPEC-019-03 | demais bytes pela SPEC-018 | `a[0]&x=1#f+g` dá `q=a%5B0%5D%26x=1%23f%2Bg`; espaço `%20` |
| SPEC-019-04 | `&` e `#` sempre codificados | todos os bytes de 0 a 255 num valor: dividindo a query crua por `&`, mesmos nomes com e sem o campo; sem `#` |
| SPEC-019-05 | `%XX` passa, resto `%25` | `a%2Fb`, `50%`, `%zz`, `%`, `%4`, `%%41` |
| SPEC-019-06 | caminho da SPEC-018 | espaço, `"<>\|{}`, controle, não ASCII: igual com e sem o campo |
| SPEC-019-07 | nome fora da função de dado | parâmetro chamado `a:b[c]` |
| SPEC-019-08 | item a item | lista `explode: true` com caracteres de 02, 03 e 05 |
| SPEC-019-09 | vírgula separadora fora da função; `,` do dado `%2C` | `a,b` e `c` dão `q=a%2Cb,c`; `spaceDelimited` `%20`, `pipeDelimited` `%7C`; vírgula do dado literal nesses dois |
| SPEC-019-10 | `AllowsEmpty` envia `q=` e sai da validação | tabela por tipo e restrição; também com `anyOf`/`oneOf` |
| SPEC-019-11 | removido da cópia validada | `required: true` com vazio |
| SPEC-019-12 | `AllowEmptyValue=false` na cópia | mesma recusa com e sem o campo; lista `["", "abc"]` de inteiros recusada |
| SPEC-019-13 | sem o campo, caminho intacto | caracterização de texto, inteiro e booleano escrita antes da mudança |
| SPEC-019-14 | não informado não entra em `Params` | ausente e `null`, com e sem o campo |
| SPEC-019-15 | `[""]` na CLI; MCP já dá `[""]` e `[]` vazio | `--q=`, `-p q=` no comando e no `call`, `""`, `[""]`, `[]` |
| SPEC-019-16 | `NoOptDefVal` e `--q=` | `--q` dá `q=true`; `--q=` dá `q=`; sem o campo, o de 13 |
| SPEC-019-17 | ajuda pelo `AllowsEmpty` | saída de `--help`, com flag e sem flag |
| SPEC-019-18 | `pflag` sem mudança | `--q` no fim em texto, inteiro e lista é erro; `--q valor` funciona |
| SPEC-019-19 | caminho único em `Prepare` | mesma query esperada no comando gerado, `call`, tool (URI no servidor) e `--dry-run` |
| SPEC-019-20 | valida o valor decodificado | `a%2Fb` com `enum: [a/b]`; valor com `;` e `maxLength`; inválido: zero requisições, também em `--dry-run`, mensagem com o nome |
| SPEC-019-21 | mesma fixture em 3.0 e 3.1 | testes de 01 a 20, 26 e 27 em laço pelas duas versões |
| SPEC-019-22 | cópia do campo em `fix2`/`markParam` | a partir de `query-allow-swagger2.yaml`: 10 a 12, 14 a 19 e 25 |
| SPEC-019-23 | modo reservado só em query; campo zerado na cópia | path, header e cookie: mesmo envio e mesma recusa com e sem os campos (decisão 3) |
| SPEC-019-24 | sem mudança nos demais caminhos | `make vet test build` sem relaxar testes; paginação segue o `next`; resumo com `;` |
| SPEC-019-25 | `anyOf` com `""` e descrição | schema da tool por tipo, validando `""` e `[""]` contra ele; `examples` e `deprecated` no nível de fora |
| SPEC-019-26 | valor de propriedade usa a função de dado; validação tipada decodificada | `form` com e sem `explode` e `deepObject` (nomes codificados, valores reservados literais) |
| SPEC-019-27 | `AllowsEmpty` falso nesses estilos | para cada estilo, envio, recusa, ajuda e schema iguais aos do parâmetro sem o campo |

## Conformidade com o briefing

- Uma fonte e uma regra para CLI e MCP; validação antes do envio, sem pular.
- Sem dependência nova: `kin-openapi` e biblioteca padrão.
- Docs com par `.pt-BR.md`; spec e plano em português.
- Não toca credencial nem destino (`credential.Origin` não depende da query).
  `apiKey` em query já é recusado no login.

## Alternativas descartadas

- Montar com `url.Values.Encode()` e desfazer a codificação por substituição:
  não distingue dado de separador.
- Confiar no `AllowEmptyValue` da `kin-openapi`: vale em qualquer estilo e
  local, falha em `anyOf`/`oneOf` e aceita lista mista sem conferir.
- Entregar ao validador a query reservada: o Go descarta o par com `;`.
- Mudar o `pflag` ou pré-processar os argumentos para aceitar `--q ""` em
  booleano: afetaria todas as flags booleanas.

## Riscos

- **`;` literal.** Servidor em Go (`net/url`) descarta o par inteiro;
  outros podem tratar `;` como separador. O parâmetro some, contra a intenção do
  critério 04 (decisão 4). Sinal: a API responde como se o parâmetro não
  tivesse sido enviado.
- **SPEC-018 diferente do contrato.** Sinal: T01 falha; o plano é revisto.
- **Validação de lista sem `explode` pela `kin-openapi`** separa depois de
  decodificar e conta `%2C` como separador. Sinal: o teste de item com vírgula
  e `enum` falha.
- Proxy ou `RoundTripper` que reescreva a query anularia o modo reservado.
  Sinal: a `RequestURI` do teste difere do `--dry-run`.
- Cliente MCP que não aceite `anyOf` numa propriedade: não verificado.

## Decidido pelo Ian em 2026-12-30

Aprovação do plano com as recomendações abaixo, repassada pela sessão
principal:

1. `--q ""` em booleano continua erro; booleano usa `--q=` ou `-p q=`
   (registrado na spec, "Como informar o vazio").
2. Objeto `form` com `allowEmptyValue` informado vazio vai `nome=`.
3. `allowEmptyValue` é ignorado em header, path e cookie; a redação do
   critério 23 foi ajustada.
4. Com `allowReserved`, `;` vai literal; o guia `limitacoes` avisa que servidor
   Go descarta o par e indica `%3B`.
5. Este PR também implementa SPEC-018-38 (T10b da SPEC-018), e a SPEC-018
   passa de `parcial` para `implementada` no índice e no frontmatter.

Regras já aprovadas na spec: literais com `allowReserved` = reservados menos
`& # + [ ]`; `%XX` válido passa; `%` solto vira `%25`; vírgula separadora
literal e a do dado `%2C`; espaço `%20` na query.

### Decisões pendentes, como foram apresentadas

1. **`--q ""` em booleano** no comando gerado: o `pflag` lê `""` como argumento
   solto e o comando falha (inferido do código, não executado). A spec cita
   `--nome ""` em geral; o critério 16 só cita `--q=`. **Recomendação:** manter o
   erro, documentar e citar na spec que booleano usa `--q=` ou `-p q=`.
2. **Objeto em `form` com `allowEmptyValue` informado vazio.** O critério 10 não
   lista objeto. **Recomendação:** vai como `nome=`, pelo texto de
   "Comportamento esperado".
3. **`allowEmptyValue` em header, path e cookie.** Hoje a `kin-openapi` honra o
   campo ali; ignorá-lo pode passar a recusar um header vazio não texto que hoje
   é aceito. O critério 23 diz "não muda a recusa de hoje" e o texto da spec diz
   "os dois são ignorados". **Recomendação:** ignorar (a OpenAPI só define o
   campo em query) e ajustar a redação do critério 23. A outra opção é zerar o
   campo só em query.
4. **`;` literal com servidor que o rejeita.** Já decidido (decisão 1 da spec),
   mas o efeito no Go é novo. **Recomendação:** manter e documentar em
   `limitacoes`; a pessoa pode informar `%3B`, que passa como está.
5. **SPEC-018-38 e 39 repetem 019-26 e 27**, e a SPEC-018 é implementada antes.
   **Recomendação:** 018-38 é implementado e testado nesta spec; 018-39 vale o
   que a SPEC-018 entregar, e esta reusa. O plano da SPEC-018 deve dizer isso.
