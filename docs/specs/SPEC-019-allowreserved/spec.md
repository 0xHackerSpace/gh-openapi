---
id: SPEC-019
titulo: Parâmetros de query com allowReserved e allowEmptyValue
status: implementada
verificacao: automatizada
origem: fluxo
criado_em: 2026-12-30
atualizado_em: 2026-12-30
implementado_por:
  - internal/invoke/style.go
  - internal/invoke/queryparam.go
  - internal/invoke/invoke.go
  - internal/invoke/pages.go
  - internal/spec/swagger2.go
  - cmd/generated.go
  - internal/mcpserver/schema.go
---

# SPEC-019 — Parâmetros de query com allowReserved e allowEmptyValue

## Intenção

Um parâmetro de query pode declarar `allowReserved: true` (o valor vai com os
caracteres reservados sem codificar, ex.: `?path=a/b:c`) e
`allowEmptyValue: true` (o parâmetro pode ir vazio, ex.: `?flag=`). A extensão
não garante nenhum dos dois: codifica sempre o valor inteiro, e o valor vazio
não tem comportamento definido por spec. Uma API que depende de um deles pode
recusar a chamada ou receber outra coisa, por pessoa ou por agente
(issue #97).

Esta spec faz os dois campos valerem em parâmetro de query, com o mesmo
resultado nos comandos gerados, em `call`, nas tools MCP e em `--dry-run`.

Alternativas descartadas: a pessoa codificar o valor à mão (o `%` é
codificado de novo); escrever a query no caminho do `call` (não acha a
operação, SPEC-002, e não existe no comando gerado nem na tool).

## Comportamento esperado

**`allowReserved`.** O valor de um parâmetro de query que o declara vai com os
caracteres reservados literais, sem nunca mudar a estrutura da query: um valor
não cria outro parâmetro, não abre fragmento e não vira outro texto no
servidor. O nome do parâmetro e os demais parâmetros não mudam.

**`allowEmptyValue`.** O parâmetro que o declara aceita ser informado vazio e
vai como `nome=`, sem exigir que o vazio confira com o tipo do schema.
Informado vazio é diferente de não informado.

**Como informar o vazio.** `--nome=`, `--nome ""`, `-p nome=` ou `""` no
argumento da tool. Parâmetro ausente (ou `null` no MCP) não é enviado.
Booleano só por `--nome=` ou `-p nome=`: `--nome ""` em booleano continua erro
(decisão 1 do plano, Ian, 2026-12-30).

**Onde os campos não valem.** Em parâmetro de path, header e cookie os dois
são ignorados, sem aviso, e o envio não muda. Em query de estilo
`spaceDelimited`, `pipeDelimited` ou `deepObject`, `allowEmptyValue` é
ignorado. No Swagger 2.0 existe só `allowEmptyValue`: esta spec cobre o de
parâmetro `in: query`, e o de `formData` fica com a SPEC-017.

**Ordem de implementação.** SPEC-018, depois esta, depois SPEC-017. Nesta spec,
"antes desta spec" e "como hoje" são o comportamento depois da SPEC-018 (na
query o espaço vai `%20`, e os separadores são os dela).

**Emendas necessárias** (aplicadas na implementação, 2026-12-30; a da
SPEC-017 foi aplicada na implementação dela, issue #80):

- SPEC-002, parágrafos "Flags" e "Validação antes do envio" e SPEC-002-31:
  citar o valor vazio com `allowEmptyValue` e a codificação com
  `allowReserved` (o valor informado não muda; muda a forma na URL).
- SPEC-004-12 e o parágrafo "Tools": o esquema de entrada de um parâmetro com
  `allowEmptyValue` aceita `""` mesmo quando o tipo não é texto.
- SPEC-007: `allowEmptyValue` de parâmetro `in: query` vale como na 3.x.
- SPEC-012, "Fora de escopo": a linha `allowReserved` passa a citar esta spec
  para query.
- SPEC-017 (#80): o `allowReserved` do Encoding Object do corpo
  form-urlencoded fica lá, com a mesma regra daqui (conjunto de caracteres e
  `%`).
- SPEC-018 (#94): a forma de um objeto na query fica lá, com os separadores
  dela; o `allowReserved` vale também para os valores das propriedades
  (critério 26), e a SPEC-018 não pode dizer que não se aplica.

## Critérios de aceitação

"Query" é o texto depois do `?` como o servidor o recebe.

### allowReserved: caracteres

- **SPEC-019-01** — Em parâmetro de query sem `allowReserved` (ausente ou
  `false`), a query é byte a byte a mesma de depois da SPEC-018.
- **SPEC-019-02** — Com `allowReserved: true`, vão literais
  `: / ? @ ! $ ' ( ) * , ;` e `=`: o valor `a:/?@!$'()*,;=b` em `q` dá
  `q=a:/?@!$'()*,;=b`.
- **SPEC-019-03** — Com `allowReserved: true`, `[`, `]`, `&`, `#` e `+`
  continuam codificados (`a[0]&x=1#f+g` dá `q=a%5B0%5D%26x=1%23f%2Bg`), e o
  espaço vai `%20`.
- **SPEC-019-04** — Com qualquer valor, o servidor recebe o mesmo conjunto de
  parâmetros que receberia sem `allowReserved`: nenhum parâmetro a mais e
  nenhum fragmento.
- **SPEC-019-05** — `%` seguido de dois dígitos hexadecimais vai como está
  (`a%2Fb` dá `q=a%2Fb`); qualquer outro `%` vai como `%25` (`50%` dá
  `q=50%25`, `%zz` dá `q=%25zz`).
- **SPEC-019-06** — Caracteres fora do conjunto reservado e do não reservado
  (ex.: espaço, `"`, `<`, `>`, `|`, `{`, `}`, controle, não ASCII) são
  codificados como depois da SPEC-018 (espaço `%20`), também com
  `allowReserved`.
- **SPEC-019-07** — O nome do parâmetro é codificado como depois da SPEC-018.
- **SPEC-019-08** — Lista com `explode: true` (o padrão) repete o parâmetro, e
  cada item segue os critérios 02 a 06.
- **SPEC-019-09** — Em lista `form` com `explode: false` e `allowReserved`, a
  vírgula que separa os itens vai literal e a vírgula dentro de um item vai
  `%2C` (itens `a,b` e `c` dão `q=a%2Cb,c`). Separadores de `spaceDelimited` e
  `pipeDelimited` seguem a SPEC-018 (`%20` e `%7C`), também com
  `allowReserved`.
- **SPEC-019-26** — Com `allowReserved: true` em parâmetro de query objeto, os
  valores das propriedades seguem os critérios 02 a 06, na forma que a
  SPEC-018 define para o estilo.

### allowEmptyValue e valor vazio

- **SPEC-019-10** — Parâmetro de query com `allowEmptyValue: true` informado
  vazio vai como `q=`, para schema de texto, inteiro, número, booleano, lista e
  texto com `minLength`, `enum`, `pattern` ou `format`: o vazio não é conferido
  contra o schema. Exceção: os estilos do critério 27.
- **SPEC-019-27** — Em spec 3.0 ou 3.1, `allowEmptyValue` em query de estilo
  `spaceDelimited`, `pipeDelimited` ou `deepObject` é ignorado: envio, recusa,
  ajuda e schema da tool são os mesmos de um parâmetro sem o campo. Os
  critérios 10 a 17 e 25 não se aplicam a ele.
- **SPEC-019-11** — Esse vazio satisfaz `required: true`.
- **SPEC-019-12** — Valor não vazio de parâmetro com `allowEmptyValue` é
  validado como sem ele.
- **SPEC-019-13** — Sem `allowEmptyValue`, informar o vazio dá o mesmo
  resultado de antes desta spec (a mesma query ou a mesma recusa), fixado por
  teste para parâmetro de texto, inteiro e booleano.
  _Emenda (issue #80, 2026-12-30): a mensagem de `anyOf`/`oneOf` com valor
  não vazio que nenhuma opção decodifica ("does not match the schema", ver
  "Compatibilidade") vale também sem `allowEmptyValue` (notas do `revisor`
  no PR #115). (Autorizado pelo Ian em 2026-12-30, issue #80.)_
- **SPEC-019-14** — Parâmetro opcional não informado, ou `null` no MCP, não
  aparece na query, com ou sem `allowEmptyValue`.
- **SPEC-019-15** — Em parâmetro de lista com `allowEmptyValue`, o vazio dá
  `q=` por `--q=`, `-p q=`, `""` e `[""]` no MCP; `[]` no MCP conta como não
  informado.
- **SPEC-019-16** — Booleano: `--q` sozinho continua valendo `true`; `--q=`
  vai como `q=` com `allowEmptyValue`; sem ele, segue o critério 13.
- **SPEC-019-17** — A ajuda do comando diz, no parâmetro com
  `allowEmptyValue`, como enviá-lo vazio (`--q=`).
- **SPEC-019-18** — Flag de parâmetro não booleano sem valor (`--q` no fim da
  linha) continua sendo erro, também com `allowEmptyValue`; `--q valor`
  continua funcionando.

### Entradas, validação e versões

- **SPEC-019-19** — Para os mesmos valores, comando gerado, `call`, tool MCP e
  `--dry-run` produzem a mesma query, conferida byte a byte no comando gerado,
  em `call` e na tool pela URI recebida por um servidor de teste.
- **SPEC-019-20** — Com `allowReserved`, o valor é validado contra o schema
  como o servidor o lê (`a%2Fb` é validado como `a/b`); valor inválido é
  recusado sem requisição, também em `--dry-run`, com mensagem que nomeia o
  parâmetro.
- **SPEC-019-21** — Os critérios 01 a 20, 26 e 27 valem em spec 3.0 e 3.1, com
  teste nas duas. `allowEmptyValue` é "NOT RECOMMENDED" na OpenAPI, com
  provável remoção em versão futura, mas é respeitado, sem aviso.
- **SPEC-019-22** — Em Swagger 2.0, parâmetro `in: query` com
  `allowEmptyValue: true` segue os critérios 10 a 12, 14 a 19 e 25, com teste
  a partir de uma spec 2.0.
- **SPEC-019-23** — Em parâmetro de path, header e cookie, `allowReserved` e
  `allowEmptyValue` são ignorados: o envio e a validação são os de um
  parâmetro sem os campos. _Emenda (decisão 3 do plano, Ian, 2026-12-30):
  antes dizia "não muda o envio nem a recusa de hoje"; a `kin-openapi`
  honrava `allowEmptyValue` em header, e um header vazio não texto com o
  campo, antes aceito, passa a ser recusado como sem ele._
- **SPEC-019-24** — Os critérios das SPEC-002, 004, 005, 007 e 012 continuam
  valendo, salvo as emendas acima; a paginação segue a URL que a API indicar.
- **SPEC-019-25** — Na tool MCP, o esquema de entrada de um parâmetro de query
  com `allowEmptyValue` aceita `""` em qualquer tipo, e a descrição diz que
  ele pode ir vazio.

## Compatibilidade

Mudanças para quem usa a extensão hoje, conferidas contra a `main` em 26eebbb
(antes desta spec):

- Parâmetro com `allowReserved: true`: a URL muda (reservados literais,
  `%XX` válido passa). Sem o campo, nada muda (SPEC-019-01).
- Header vazio de tipo não texto com `allowEmptyValue`: antes aceito, agora
  recusado como sem o campo (decisão 3; SPEC-019-23). Path vazio segue
  recusado ("required and missing"), como antes.
- Lista de inteiros com `allowEmptyValue` e `["", "abc"]`: antes ia
  `l=&l=abc` sem conferir; agora recusada (SPEC-019-12).
- Lista de item não texto (ex.: inteiro) com `allowEmptyValue` e mais de um
  valor com algum vazio (`["", ""]`, `["1", ""]`): antes ia `l=&l=`; agora
  recusada com "empty value is not allowed" (o vazio só vale sozinho). Lista
  de texto segue aceita (`ls=&ls=`), fixado em
  `TestAllowEmptyListaDeTextoEAnyOf` (3.0 e 3.1).
- Lista sem `explode` e objeto `form` com `allowEmptyValue`, informados
  vazios: antes recusados (item não inteiro; "the value must be a JSON
  object"); agora vão `nome=` (SPEC-019-10, decisão 2).
- `anyOf`/`oneOf` (ex.: inteiro ou booleano) com `allowEmptyValue` e valor
  que não é nenhuma das opções (`abc`): antes ia sem conferir (a
  `kin-openapi` não decodificava o valor e o campo o deixava passar); agora é
  recusado com "does not match the schema (integer|boolean)". Essa mensagem
  só vale em schema com `anyOf` ou `oneOf` e valor enviado não vazio; nos
  demais casos (lista de inteiros com item vazio, `csv` do 2.0 com vazios) a
  mensagem segue "empty value is not allowed".
  _Emenda (issue #80, 2026-12-30): ela vale também sem `allowEmptyValue`: o
  mesmo valor já era recusado, mas com "empty value is not allowed", e agora
  diz "does not match the schema" (fixado em
  `TestAllowEmptyListaDeTextoEAnyOf`; notas do `revisor` no PR #115).
  (Autorizado pelo Ian em 2026-12-30, issue #80.)_
- Parâmetro de query declarado com `content` (sem `schema`) e
  `allowEmptyValue`: sem mudança. `AllowsEmpty` exige `schema` (sem o atalho
  do vazio) e `route()` só zera o campo em parâmetro com `schema`, então a
  `kin-openapi` honra o campo como antes. Conferido rodando o cenário
  (`content` JSON, schema `integer`, `-p c=`) na `main` 26eebbb e aqui: nos
  dois, `c=` vai, `c=null` vai e `c=x` é recusado. Fixado em
  `TestAllowEmptyValue` (operação `content`). _Corrigido no retrabalho 2:
  o retrabalho 1 zerava o campo também aqui, e o vazio e o `null` passavam a
  ser recusados._
- Swagger 2.0, parâmetro `in: query` com `allowEmptyValue` informado vazio:
  antes recusado em tipo não texto ("empty value is not allowed", porque a
  conversão punha o campo só no schema); agora vai `nome=` (SPEC-019-22).
- Tool MCP: a propriedade de parâmetro de query com `allowEmptyValue` passa a
  ser `anyOf` com `{"const": ""}` (e `[""]` em lista), aceitando `""` mesmo
  em tipo não texto (SPEC-019-25).

## Fora de escopo

- `allowReserved` e `allowEmptyValue` de corpo: Encoding Object e campos
  `formData` do Swagger 2.0 (SPEC-017).
  _Emenda (issue #80, 2026-12-30): a regra de `allowReserved` desta spec
  (reservados literais menos `&`, `#`, `+`, `[` e `]`; `%XX` válido passa e
  `%` solto vira `%25`) vale também para o `allowReserved` do Encoding
  Object do corpo `application/x-www-form-urlencoded`, com o espaço `+` em
  vez de `%20` (SPEC-017-33, 55, 56, 60); o `allowEmptyValue` de `formData`
  do Swagger 2.0 é o da SPEC-017-61. (Autorizado pelo Ian em 2026-12-30,
  issue #80.)_
- Forma de objeto em query, `deepObject` incluído (SPEC-018).
- Caracteres reservados em path, header e cookie; envio de cookie por
  parâmetro.
- Parâmetro declarado com `content` em vez de `schema`.
- Query escrita à mão no caminho do `call`.
- Aviso no `api add` sobre os campos em lugar em que não valem.

## Questões em aberto

Nenhuma.

## Decisões do dono

Aprovação do Ian de 2026-12-30, com as recomendações, repassada pela sessão
principal.

1. **Caracteres literais com `allowReserved`.** Os reservados da RFC 3986,
   menos `&`, `#` e `+` (critérios 02 a 04). O custo aceito é não enviar um `&`
   literal como caractere cru; `;` vai literal. `[` e `]` continuam
   codificados (ajuste 7 abaixo). Decidido pelo Ian em 2026-12-30.
2. **`%` já codificado.** `%XX` válido passa e `%` solto vira `%25` (critérios
   05 e 20). O custo aceito é o texto `%41` chegar ao servidor como `A`.
   Decidido pelo Ian em 2026-12-30.
3. **Vazio sem `allowEmptyValue`.** Não muda (critérios 13 e 16). Decidido
   pelo Ian em 2026-12-30.
4. **Flag sem valor.** `--q` sozinho em parâmetro não booleano continua erro;
   vazio é `--q=` (critério 18). Decidido pelo Ian em 2026-12-30.
5. **Lista `form` sem `explode`.** Vírgula separadora literal e vírgula do
   dado em `%2C` (critério 09). Decidido pelo Ian em 2026-12-30.

Decidido pelo Ian em 2026-12-30 (ajuste após conferência OAS), repassado pela
sessão principal:

6. **Objeto em query.** `allowReserved` vale também para os valores das
   propriedades (critério 26).
7. **Colchetes.** Com `allowReserved`, `[` e `]` continuam codificados, além de
   `&`, `#` e `+`, como na OpenAPI 3.1.1; `%XX` válido passa e `%` solto vira
   `%25` (critérios 02, 03 e 05).
8. **Espaço, separadores e ordem.** Na query o espaço vai `%20`, os
   separadores seguem a SPEC-018 (`|` codificado `%7C`) e a implementação é
   SPEC-018, depois SPEC-019, depois SPEC-017 (critérios 01, 06, 07 e 09).
9. **Estilos sem `allowEmptyValue`.** Ignorado em `spaceDelimited`,
   `pipeDelimited` e `deepObject` (critério 27).
10. **Texto da versão e `formData`.** "NOT RECOMMENDED, provável remoção" em
    vez de "obsoleto na 3.1"; `allowEmptyValue` de `formData` do Swagger 2.0
    fica com a SPEC-017.

A SPEC-017 (#80) aplica a mesma regra de `allowReserved` ao Encoding Object do
corpo `application/x-www-form-urlencoded`, e a SPEC-018 (#94) usa a mesma
regra de separador (decisão 5).

## Notas de estado

Escrita e aprovada em 2026-12-30 (`produto`). Implementada em 2026-12-30
(`implementador`, ramo `feat/97-allowreserved`), com o plano aprovado e as
decisões 1 a 5 do plano. Entrega também SPEC-018-38 (decisão 5).

Exercitado (`go vet ./...`, `go test ./...`, `gofmt -l .`), na fixture
`testdata/query-allow.yaml` em 3.1.0 e numa cópia em 3.0.3 feita pelo teste:
SPEC-019-01 a 21, 23, 26 e 27 por `Prepare` em
`internal/invoke/queryallow_test.go` (query crua, todos os bytes de 0 a 255,
validação decodificada, vazios por tipo e restrição, path, header e cookie);
13 e 15 a 20 pelo comando gerado (flag e `-p`), `call`,
`--dry-run` e a tool, conferindo a URI crua recebida, em
`cmd/queryallow_test.go` (ajuda com flag e só com `-p`, e 23 e 27 na
ajuda, em 3.0 e 3.1); 25 e 27 no schema da tool em
`internal/mcpserver/queryallow_test.go`, nas duas versões e no 2.0 (o `""` e o `[""]` conferidos contra
o schema gerado pela `kin-openapi`); 22 a partir de
`testdata/query-allow-swagger2.yaml` (inline, `$ref` de `#/parameters` e path
item) em `internal/invoke`, `internal/spec` e `cmd`; 24 pela suíte inteira
sem relaxar testes e pelo resumo de paginação com `;`
(`TestPagesQueryPontoEVirgula`, unitário: não há operação paginável com
`allowReserved` na fixture; seguir o `next` não mudou e segue coberto pela
SPEC-005).

Mudança de comportamento: `allowEmptyValue` deixou de valer em header (e
path), decisão 3; lista com `allowEmptyValue` e `["", "abc"]` de inteiros
passou a ser recusada (antes a `kin-openapi` aceitava sem conferir).

Retrabalho 1 (2026-12-30, achados do `revisor` no PR #115): testes do 2.0
para os critérios 11, 14, 16, 18 e 19 na rede; 20 pela tool; 23 com path
vazio; seção "Compatibilidade"; o erro de `anyOf`/`oneOf` com valor não vazio
diz "does not match the schema" em vez de "empty value is not allowed"
(`sentNonEmpty` em `invoke.go`).

Retrabalho 2 (2026-12-30, achados do `revisor` no PR #115): `sentNonEmpty`
restrito a schema com `anyOf`/`oneOf`; `route()` só zera `allowEmptyValue` em
parâmetro com `schema` (com `content`, como na `main`); testes de lista com
item vazio com e sem o campo, `csv` do 2.0 com dois vazios e `content` (vazio,
`null`, válido, inválido); "Compatibilidade" corrigida.

Não exercitado: `make e2e` contra o Mealie (só no CI); nenhuma API real com
`allowReserved` ou `allowEmptyValue` foi chamada; clientes MCP reais com
`anyOf` na propriedade. A emenda da SPEC-017 (Encoding Object e `formData`)
foi aplicada na implementação da SPEC-017 (issue #80, 2026-12-30), junto das
correções de texto do critério 13 e da "Compatibilidade" e do teste de
`ls=&ls=` (notas do `revisor` no PR #115).

Achado para o plano (leitura da `kin-openapi` v0.154.0, a do `go.mod`; não
executado): na conversão de Swagger 2.0, o `allowEmptyValue` de parâmetro de
query vai para o schema e não para o parâmetro, que é o que o validador
consulta. O critério 22 não vem de graça.

Não verificado na escrita: o texto da issue #97; o texto oficial da OpenAPI
3.0, 3.1 e do Swagger 2.0 (citados de memória). O achado do Swagger 2.0 foi
confirmado na implementação (`markParam` copia o campo; teste
`TestSwagger2AllowEmptyValue`).
