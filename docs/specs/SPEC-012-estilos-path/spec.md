---
id: SPEC-012
titulo: Estilos de parâmetro de path (matrix, label e simple)
status: implementada
verificacao: automatizada
origem: fluxo
criado_em: 2026-12-29
atualizado_em: 2026-12-29
implementado_por:
  - internal/invoke/pathparam.go
  - internal/invoke/invoke.go
  - cmd/generated.go
  - internal/mcpserver/server.go
---

# SPEC-012 — Estilos de parâmetro de path (matrix, label e simple)

## Intenção

A OpenAPI 3.0 e a 3.1 deixam um parâmetro de path declarar como o valor entra
na URL (`style` e `explode`). A extensão só trata o estilo `simple` com um
valor escalar. Uma API que declara `matrix` (`;color=blue`) ou `label`
(`.blue`) não pode ser usada como a especificação manda, nem por pessoa nem
por agente (issue #95).

Esta spec faz o valor de um parâmetro de path ir na forma declarada, para
escalar, lista e objeto, com o mesmo resultado nos comandos gerados, em
`call`, nas tools MCP e em `--dry-run`.

Alternativas descartadas: a pessoa escrever os delimitadores dentro do valor
(em `matrix` eles são escapados; em `label` o ponto passaria, mas só para
escalar e lista, e um agente não sabe que precisaria fazer isso); usar
`simple` quando o estilo não é reconhecido (envia uma URL que a API não
pediu, sem aviso).

## Comportamento esperado

**Formas.** O parâmetro de path segue o `style` (`simple`, o padrão; `matrix`;
`label`) e o `explode` (padrão `false`) declarados, conforme a seção "Style
Examples" do Parameter Object da OpenAPI. Os delimitadores do estilo vão
literais na URL; o que é dado informado é escapado, para não virar delimitador
nem separar segmento, consulta ou fragmento.

**Como informar.** Escalar: como hoje. Lista: a flag (ou `-p`) repetida, um
item por vez; no MCP, um array. Objeto: um objeto JSON no valor da flag ou de
`-p` (`--color '{"R":100,"G":200,"B":150}'`), na mesma convenção de `-f` para
campos do corpo (SPEC-002); no MCP, um objeto JSON. As propriedades vão na URL
na ordem em que foram informadas. Só propriedades com valor escalar.

**Recusas.** Antes de qualquer requisição, inclusive em `--dry-run`, com
mensagem que nomeia o parâmetro: estilo que não vale para path; objeto
malformado ou aninhado; valor que não confere com o schema; e os casos de
ambiguidade listados nos critérios. A operação continua listada, com comando e
tool; só a chamada que informa o parâmetro é recusada.

**Emendas necessárias** (a fazer quando esta spec for aprovada):

- SPEC-002, parágrafo "Flags" e SPEC-002-22: parâmetro de path objeto é
  informado por JSON, e lista por flag repetida, também na 3.x.
- SPEC-004-12 e o parágrafo "Tools": a tool aceita array e objeto em
  parâmetro de path conforme o schema (hoje recusa objeto em qualquer
  parâmetro). SPEC-004-17 e 18 passam a cobrir esses valores, sem mudar de
  texto.
- SPEC-007-20 não muda: Swagger 2.0 segue o `collectionFormat`.

## Critérios de aceitação

Nos exemplos, o caminho é `/items/{color}` e a coluna mostra o que substitui
`{color}`. Valores: escalar `blue`; lista `blue`, `black`, `brown`; objeto
`{"R":100,"G":200,"B":150}`.

### Tabela da OpenAPI

- **SPEC-012-01** — `simple`, `explode: false`: escalar dá `blue`; lista,
  `blue,black,brown`; objeto, `R,100,G,200,B,150`.
- **SPEC-012-02** — `simple`, `explode: true`: escalar dá `blue`; lista,
  `blue,black,brown`; objeto, `R=100,G=200,B=150`.
- **SPEC-012-03** — `label`, `explode: false`: escalar dá `.blue`; lista,
  `.blue,black,brown`; objeto, `.R,100,G,200,B,150`.
- **SPEC-012-04** — `label`, `explode: true`: escalar dá `.blue`; lista,
  `.blue.black.brown`; objeto, `.R=100.G=200.B=150`.
- **SPEC-012-05** — `matrix`, `explode: false`: escalar dá `;color=blue`;
  lista, `;color=blue,black,brown`; objeto, `;color=R,100,G,200,B,150`.
- **SPEC-012-06** — `matrix`, `explode: true`: escalar dá `;color=blue`;
  lista, `;color=blue;color=black;color=brown`; objeto, `;R=100;G=200;B=150`.
- **SPEC-012-07** — Cada célula de SPEC-012-01 a 06 tem teste que confere o
  caminho completo da requisição (ex.: `/items/;color=blue`).

### Mesmo resultado em todas as entradas

- **SPEC-012-08** — Para os mesmos valores, o comando gerado, `call`, a tool
  MCP e o `--dry-run` produzem o mesmo caminho.
- **SPEC-012-09** — Lista informada por flag repetida, por `-p` repetido ou por
  array na tool leva todos os itens, na ordem informada, em qualquer estilo.
- **SPEC-012-10** — Objeto informado por flag, `-p` ou tool leva as
  propriedades na ordem informada.
- **SPEC-012-11** — A ajuda do comando diz como informar parâmetro de path que
  é lista (flag repetida) e objeto (JSON).
- **SPEC-012-12** — Valor de path é validado contra o schema antes do envio
  (obrigatório, tipo de cada item e propriedade, `enum` e restrições), como
  em SPEC-002-28; um item que contém o delimitador do estilo é validado como
  um item só.
- **SPEC-012-13** — Inteiro acima de 2^53 dentro de lista ou objeto vai com os
  mesmos dígitos (como SPEC-004-33).

### Escape

- **SPEC-012-14** — Em `matrix`, o escalar `a;b,c/d e%f?g#h` dá
  `;color=a%3Bb%2Cc%2Fd%20e%25f%3Fg%23h`.
- **SPEC-012-15** — Em `matrix` com `explode: false`, a lista `a,b` e `c` dá
  `;color=a%2Cb,c`; com `explode: true`, a lista `x;color=y` e `z` dá
  `;color=x%3Bcolor=y;color=z`.
- **SPEC-012-16** — Em objeto com `explode: true`, `=`, o delimitador do estilo
  e os caracteres de SPEC-012-14 dentro de nome ou valor são escapados: o
  objeto `{"a=b":"c;d"}` em `matrix` dá `;a%3Db=c%3Bd`.
- **SPEC-012-17** — Em `label` com `explode: true`, item de lista ou nome ou
  valor de objeto que contém `.` é recusado antes do envio. Escalar com ponto é
  aceito (`1.5` dá `.1.5`).
- **SPEC-012-18** — O escalar em `simple` é enviado como antes desta spec.

### Vazios

- **SPEC-012-19** — Em `matrix`, escalar vazio (`""`) dá `;color`, desde que o
  schema aceite texto vazio; item ou propriedade vazios com `explode: true`
  seguem a mesma forma (nome sem `=`).
- **SPEC-012-20** — Valor em `label` que deixaria o segmento inteiro igual a
  `.` ou `..` (vazio, ou o próprio `.`) é recusado sem envio, como já ocorre
  com parâmetro de path que monta esses segmentos.
- **SPEC-012-21** — Lista ou objeto vazios contam como não informados: o
  parâmetro obrigatório é recusado como ausente.

### Recusas

- **SPEC-012-22** — Parâmetro de path com `style` diferente de `simple`,
  `matrix` e `label` (ex.: `form`, `deepObject`, `spaceDelimited` ou um nome
  inexistente) é recusado antes do envio, com mensagem que nomeia o parâmetro
  e o estilo, no comando gerado, em `call`, na tool e em `--dry-run`. Nunca é
  enviado como `simple`.
- **SPEC-012-23** — Valor que não é JSON de objeto num parâmetro objeto, objeto
  com propriedade que é objeto ou lista, ou com nome repetido, é recusado
  antes do envio.

### Compatibilidade

- **SPEC-012-24** — Os critérios das SPEC-002, 004 e 007 continuam valendo,
  salvo as emendas acima e SPEC-012-25; parâmetros de query e header e listas
  de Swagger 2.0 não mudam.
- **SPEC-012-25** — Valor que já traz o prefixo do estilo é tratado como dado:
  em `label`, `.blue` dá `..blue`; em `matrix`, `;color=blue` dá
  `;color=%3Bcolor=blue`. **Muda o comportamento** para quem hoje escreve o
  prefixo à mão em `label`.

## Fora de escopo

- `style` e `explode` de parâmetros de query (`deepObject` incluído), header e
  cookie. _Emenda (SPEC-018, 2026-12-30): query passou para a SPEC-018;
  header e cookie seguem fora._
- Parâmetro declarado com `content` em vez de `schema`.
- `allowReserved`. _Emenda (SPEC-019, 2026-12-30): em query, passou para a
  SPEC-019; em path segue fora._
- Objeto ou lista aninhados dentro do valor de um parâmetro.
- Parâmetro cujo schema aceita mais de uma forma (ex.: texto ou objeto): sem
  garantia nova.
- Swagger 2.0: não tem `style`; vale a SPEC-007.
- Recusar ou avisar no `api add` sobre estilo inválido além dos avisos que já
  existem.

## Questões em aberto

Nenhuma.

## Decisões do dono

Aprovação do Ian de 2026-12-29, com as recomendações, repassada pela sessão
principal.

1. **Separador de `label` com `explode: false`.** Vírgula
   (`.blue,black,brown`), conforme OAS 3.1.1 e RFC 6570, para 3.0 e 3.1
   (SPEC-012-03). Decidido pelo Ian em 2026-12-29.
2. **`simple` com lista e objeto.** Entra no escopo (SPEC-012-01, 02 e 09).
   Decidido pelo Ian em 2026-12-29.
3. **Objeto pela CLI.** JSON no valor da flag ou de `-p`. Decidido pelo Ian em
   2026-12-29.
4. **Ponto dentro do dado em `label` com `explode: true`.** Recusado antes do
   envio (SPEC-012-17). O custo aceito é não enviar número decimal, e-mail ou
   nome de arquivo dentro de lista ou objeto nesse estilo. Decidido pelo Ian em
   2026-12-29.
5. **Valor vazio.** `matrix` gera `;color`; `label` recusa o segmento que
   viraria `.` (SPEC-012-19 a 21). Decidido pelo Ian em 2026-12-29.

## Notas de estado

Escrita e aprovada em 2026-12-29 (`produto`). Plano aprovado em 2026-12-29,
com as três decisões do Ian registradas no `plan.md` (`null` em propriedade
recusado; `[""]` em `matrix` sem `explode` dá `;color`; `[""]` em `simple`
conta como não informado).

Implementada em 2026-12-29 (`implementador`). Todos os critérios têm teste
automatizado, com a fixture `testdata/estilos.yaml` (OpenAPI 3.1):

- `internal/invoke/pathparam_test.go`: as 18 células (01 a 07, caminho
  inteiro por `EscapedPath`), escape (14 a 16, 18), ponto em `label` (17),
  vazios (19 a 21), estilo inválido (22), objeto malformado (23), validação
  de lista e objeto (12, 13, inteiros `9007199254740993` e
  `9223372036854775807` com `format: int64`), prefixo como dado (25) e
  parâmetro declarado no path item; a validação de lista e objeto também com
  a mesma fixture marcada como 3.0.3 (`TestPathStyleValidation30`).
- `cmd/estilos_test.go`: flag repetida, `-p` repetido, `call -p`, objeto por
  flag e por `-p`, `--dry-run` e a URI crua recebida pelo servidor de teste,
  todos com o mesmo caminho (08 a 10); `--help` (11); estilo inválido nas
  quatro entradas da CLI, com a operação ainda na ajuda (22); flag de lista
  com `""` e objeto `{}` como não informados (21).
- `internal/mcpserver/handler_test.go` (`TestEstilosDePath`): array e objeto
  (`json.RawMessage`) com as mesmas URLs da CLI, `[]` e `{}`, estilo
  inválido com a tool ainda em `tools/list`, `null` em propriedade e objeto
  em query ainda recusado.
- 24: `go test ./...` sem alterar os testes existentes de SPEC-002, 004 e
  007.

Conferido na fonte: a tabela "Style Examples" (01 a 06) contra os casos
"path primitive", "path array" e "path object" de
`openapi3filter/req_resp_decoder_test.go` da `kin-openapi` v0.154.0 (a do
`go.mod`; `CLAUDE.md` ainda cita v0.153.0). Concordam.

Não verificado:

- O texto oficial da OpenAPI (sem acesso à web), inclusive a coluna "empty"
  (19 a 21), que segue a memória dela e a RFC 6570 citada de memória.
- O texto da issue #95: usado o resumo passado pela sessão principal.
- `make e2e` e o Mealie real: não rodados nesta implementação.
- Mensagem de item com tipo errado: sai do validador ("item 2: got string,
  want integer"); o `enum` de item aparece na própria mensagem do validador,
  não no sufixo "(allowed values: ...)" dos parâmetros escalares.
