---
id: SPEC-017
titulo: Corpo application/x-www-form-urlencoded
status: implementada
verificacao: automatizada
origem: issue
criado_em: 2026-12-30
atualizado_em: 2026-12-30
implementado_por:
  - internal/spec/form.go
  - internal/spec/upload.go
  - internal/catalog/catalog.go
  - internal/invoke/form.go
  - internal/invoke/invoke.go
  - internal/invoke/auth.go
  - internal/invoke/token.go
  - internal/mcpserver/schema.go
  - internal/mcpserver/server.go
  - cmd/generated.go
  - cmd/call.go
  - cmd/show.go
  - cmd/cmd.go
  - scripts/mealie-ci.sh
---

# SPEC-017 — Corpo application/x-www-form-urlencoded

Issue de origem: 0xHackerSpace/gh-openapi#80.

## Intenção

Operações cujo corpo é `application/x-www-form-urlencoded` têm comando, ajuda
e tool, mas recusam o envio (SPEC-002-32, SPEC-004-16, decisão 6 da SPEC-006).
No Swagger 2.0, toda operação `formData` sem arquivo cai na mesma recusa
(decisão 3 da SPEC-007). O formato é comum: endpoints de token OAuth2, APIs
mais antigas, formulários HTML expostos como API, boa parte do Stripe e, no
Mealie, `POST /api/auth/token` (usuário e senha), que o próprio CI do projeto
já chama por fora da extensão.

Esta spec faz essas operações enviarem o corpo pelo comando gerado, pelo
`call` e pela tool MCP, com a mesma validação e o mesmo resultado nas três
(`CLAUDE.md`, Produto), seguindo o `encoding` da OpenAPI 3.0/3.1 (`style`,
`explode`, `allowReserved`) e o `collectionFormat` do Swagger 2.0.

O motivo da recusa anterior (senha como entrada de tool, decisão 6 da
SPEC-006) continua valendo: a tool nunca recebe campo de senha (decisão 1).

Alternativas descartadas: aceitar o corpo já codificado como texto (`a=1&b=2`)
sem validação (contraria a validação antes do envio, `CLAUDE.md`); enviar
como JSON quando a spec só declara urlencoded (a API não pediu esse formato);
tool separada para formulários (contraria uma tool por operação, SPEC-004).

## Comportamento esperado

**Quais operações.** Uma operação tem corpo urlencoded quando o corpo dela
aceita `application/x-www-form-urlencoded` (com ou sem parâmetros de media
type, como `; charset=utf-8`) e o schema é objeto ou está ausente. Em Swagger
2.0, é a operação com parâmetros `in: formData` sem nenhum `type: file`, cujo
`consumes` lista urlencoded ou está ausente (operação e global). A escolha
entre urlencoded, JSON e multipart quando a operação aceita mais de um formato
está em "Mais de um formato".

**Informar os campos.** Os campos do corpo urlencoded são informados como os
do corpo JSON (SPEC-002): campos escalares de primeiro nível viram flags do
comando gerado, com as mesmas regras de nome e colisão; os demais vão por
`-f chave=valor` (valor JSON quando válido, senão texto); `--input` recebe um
objeto JSON. Na tool, o corpo é um objeto estruturado pelo schema, como o
corpo JSON (SPEC-004-13). Nenhuma interface aceita o corpo já codificado.

**Validação.** Antes de enviar, também em `--dry-run`, o objeto informado é
validado contra o schema como o corpo JSON (SPEC-002-28 a 31, 48, 49;
SPEC-004-18): obrigatórios, tipo, `enum`, restrições. A validação vale para o
valor informado, antes de virar texto. Corpo sem schema não é validado, como
o corpo JSON sem schema.

**Serialização.** Cada campo vira um ou mais pares `nome=valor`, unidos por
`&`, no `style` e no `explode` que o `encoding` da operação declara para
aquele campo. Sem `encoding`, vale `style: form` com `explode: true`, salvo
campo objeto em spec 3.1: ali o tipo padrão de objeto é `application/json`, e
o objeto vai como um par só, com o texto JSON codificado, inclusive quando é
aninhado (decisão 5). Escalar vai como texto: string como está, número com os
mesmos dígitos informados, booleano `true`/`false`. Lista e objeto seguem a
tabela dos critérios. A vírgula de `form`, o `=` e o `&` vão literais; o
separador de `spaceDelimited` vai `%20`; `|` de `pipeDelimited` e os
colchetes de `deepObject` vão codificados (`%7C`, `%5B`, `%5D`), como na
query (decisão 6). Tudo que é dado
é codificado. Texto vai em UTF-8 codificado por porcentagem; espaço no dado
vira `+`. Campo cujo `encoding` declara `allowReserved: true` leva os
caracteres reservados do valor literais, pela mesma regra da SPEC-019
(issue #97): menos `&`, `#`, `+`, `[` e `]`, que seguem codificados; `%XX`
válido passa como está e `%` solto vira `%25` (decisões 3 e 6). Campo `null`
conta como não informado (decisão 4). `deepObject` aceita objeto aninhado
(`color[a][b]=1`, com os colchetes codificados) e recusa `explode: false`
(decisão 8); lista dentro de
`deepObject`, lista de objetos e, em spec 3.0 ou com `style` declarado,
objeto com propriedade objeto ou lista são recusados, salvo quando o
`encoding` do campo declara `contentType` JSON: aí o valor vai como texto
JSON.

**Swagger 2.0.** Lista em campo `formData` segue o `collectionFormat`, como em
query (SPEC-007-20): `csv` (padrão), `ssv`, `tsv`, `pipes` ou `multi`. O
`allowEmptyValue` de `formData` decide se string vazia é enviada (decisão 9).

**Envio.** O header `Content-Type` é o media type declarado. Credencial,
origem, redirect, tempo e tetos seguem as regras do corpo JSON (SPEC-003,
SPEC-004-22, SPEC-005); as regras próprias de upload (SPEC-006, decisões 2,
3 e 7) não se aplicam, porque não há arquivo.

**`--dry-run`, ajuda, `show` e tool.** `--dry-run` mostra método, URL,
headers (credencial mascarada) e o corpo exatamente como seria enviado, e
nada envia. A ajuda do comando, o `show` e a descrição da tool dizem que o
corpo é `application/x-www-form-urlencoded` e deixam de dizer "unsupported
format".

**Mais de um formato.** Operação que aceita JSON e urlencoded envia JSON,
como hoje (JSON vem antes, como na decisão 4 da SPEC-006). Operação que
aceita multipart e urlencoded envia multipart, com ou sem arquivo, como hoje
(decisão 2).

**Campo de senha** (decisões 1 e 7). Campo de senha do corpo urlencoded é o
que tem `format: password` ou se chama `password` ou `client_secret` (sem
diferenciar maiúsculas; no Mealie, `password` de `POST /api/auth/token` é
opcional e não tem `format`). Ele é informado e enviado pela CLI como os demais, mas o valor sai mascarado no
`--dry-run` e nunca aparece em erro ou aviso. A tool MCP não tem esse campo
(a senha não vira entrada de tool, decisão 6 da SPEC-006, como a credencial
não é parâmetro de tool, `CLAUDE.md`). Se o campo é obrigatório, a tool
existe, mas a chamada é recusada sem enviar, com erro que diz que a operação
só roda pela CLI; se é opcional, a tool envia sem ele.

## Critérios de aceitação

Nos exemplos de serialização, o campo é `color`. Valores: escalar `blue`;
lista `blue`, `black`, `brown`; objeto `{"R":100,"G":200,"B":150}`. A coluna
mostra o corpo enviado inteiro quando `color` é o único campo informado.

### Operações e ajuda

- **SPEC-017-01** — Uma operação 3.0 ou 3.1 cujo corpo só aceita
  `application/x-www-form-urlencoded` (com ou sem `; charset=...`), com schema
  objeto ou sem schema, é enviada pelo comando gerado, pelo `call` e pela
  tool, e deixa de ser recusada por formato.
- **SPEC-017-02** — Corpo urlencoded cujo schema não é objeto (ex.: `string`,
  lista) segue recusado sem enviar, com mensagem que nomeia o formato e diz
  que o schema não é objeto.
- **SPEC-017-03** — A ajuda do comando gerado, o `show` e a descrição da tool
  de uma operação urlencoded dizem o formato `application/x-www-form-urlencoded`
  e não dizem "unsupported format".
- **SPEC-017-04** — No Mealie `v3.32.0`, `POST /api/auth/token` é
  reconhecida como urlencoded, e nenhuma operação JSON ou multipart muda de
  formato.

### Informar os campos

- **SPEC-017-05** — No comando gerado, os campos escalares de primeiro nível
  do corpo urlencoded são flags, pelas mesmas regras de nome, tipo, ajuda e
  colisão dos campos JSON (SPEC-002-24, 25, 46, 47).
- **SPEC-017-06** — Campos lista ou objeto e campos sem flag são informados
  por `-f chave=valor`, no comando gerado e no `call`, com a mesma leitura do
  valor do corpo JSON (JSON quando válido, senão texto).
- **SPEC-017-07** — `--input` com um objeto JSON informa o corpo urlencoded
  inteiro; `--input` com texto que não é objeto JSON (inclusive `a=1&b=2`) é
  recusado sem enviar, com mensagem que diz que o corpo urlencoded é
  informado como objeto JSON. `--input` e `-f` juntos seguem recusados.
- **SPEC-017-08** — Na tool, o corpo urlencoded é uma entrada objeto com o
  schema do corpo, como o corpo JSON (SPEC-004-13), sem os campos
  de senha (SPEC-017-46, 47); corpo obrigatório é obrigatório na tool.
- **SPEC-017-09** — Para os mesmos valores, comando gerado, `call` e tool
  enviam requisições equivalentes: mesmo método, URL, headers e corpo, byte a
  byte (sem campo de senha, que a tool não tem).

### Validação

- **SPEC-017-10** — O corpo urlencoded é validado contra o schema antes de
  qualquer requisição, também em `--dry-run`, com o mesmo resultado e a mesma
  mensagem que o mesmo objeto teria como corpo JSON da mesma operação, nas
  três interfaces.
- **SPEC-017-11** — Valor válido não é alterado pela validação: `-f
  qtd=007` com campo `string` envia `qtd=007`; com campo `integer`, o valor é
  recusado ou aceito como no corpo JSON, nunca reescrito.
- **SPEC-017-12** — Inteiro acima de 2^53 (ex.: `9007199254740993`), em campo,
  item de lista ou propriedade de objeto, vai com os mesmos dígitos
  (SPEC-004-33).
- **SPEC-017-13** — Recusa de validação não envia nada; um `httptest` confere
  zero requisições.

### Serialização: tabela da OpenAPI

- **SPEC-017-14** — Sem `encoding` para o campo: escalar dá `color=blue`;
  lista, `color=blue&color=black&color=brown`; objeto, em spec 3.0,
  `R=100&G=200&B=150`, e em spec 3.1, um par só com o texto JSON:
  `color=%7B%22R%22%3A100%2C%22G%22%3A200%2C%22B%22%3A150%7D` (decisão 5).
- **SPEC-017-15** — `style: form`, `explode: true` declarados: escalar e lista
  como SPEC-017-14; objeto, `R=100&G=200&B=150` em 3.0 e em 3.1.
- **SPEC-017-57** — Em spec 3.1, objeto sem `encoding` com propriedade
  objeto ou lista (ex.: `{"a":{"b":1},"c":[1,2]}`) vai como um par só com o
  texto JSON, e não é recusado; em spec 3.0, segue SPEC-017-28.
- **SPEC-017-16** — `style: form`, `explode: false`: escalar dá `color=blue`;
  lista, `color=blue,black,brown`; objeto, `color=R,100,G,200,B,150`.
- **SPEC-017-17** — `style: spaceDelimited`, `explode: false`: lista dá
  `color=blue%20black%20brown`; objeto, `color=R%20100%20G%20200%20B%20150`.
- **SPEC-017-18** — `style: pipeDelimited`, `explode: false`: o separador vai
  codificado (OAS 3.1.1, apêndice E): lista dá `color=blue%7Cblack%7Cbrown`;
  objeto, `color=R%7C100%7CG%7C200%7CB%7C150`.
- **SPEC-017-19** — `spaceDelimited` e `pipeDelimited` com `explode: true` dão
  o resultado de SPEC-017-14; com escalar, `color=blue`.
- **SPEC-017-20** — `style: deepObject` (com `explode: true`, o único
  definido): objeto dá `color%5BR%5D=100&color%5BG%5D=200&color%5BB%5D=150`
  (colchetes codificados, como na query). Escalar ou lista em `deepObject`
  são recusados antes do envio, com mensagem que nomeia o campo e o estilo.
- **SPEC-017-58** — `deepObject` aceita objeto aninhado, como na query:
  `{"a":{"b":1}}` dá `color%5Ba%5D%5Bb%5D=1`. Lista em qualquer nível dentro
  de `deepObject` é recusada antes do envio, com mensagem que nomeia o campo.
- **SPEC-017-59** — `deepObject` com `explode: false` declarado é recusado
  antes do envio, com mensagem que nomeia o campo e o estilo, como na query
  (SPEC-018-07).
- **SPEC-017-21** — `style` que não vale para urlencoded (`simple`, `label`,
  `matrix` ou nome inexistente) é recusado antes do envio, com mensagem que
  nomeia o campo e o estilo, nas três interfaces e em `--dry-run`; nunca é
  enviado como `form`. A operação continua com comando e tool.
- **SPEC-017-22** — `encoding` declarado para nome que não é campo do schema
  não muda nada nem gera erro.
- **SPEC-017-23** — Cada célula de SPEC-017-14 a 20, 57 e 58 tem teste que
  confere o corpo recebido por um `httptest`, em spec 3.0 e em spec 3.1, com o
  resultado da versão onde SPEC-017-14 e 57 o distinguem.

### Serialização: vários campos, ordem, vazios e nulos

- **SPEC-017-24** — Com vários campos, o corpo tem os pares de todos os
  campos informados, unidos por `&`; os itens de uma lista e as propriedades
  de um objeto vão na ordem informada; a ordem entre campos é a mesma em toda
  execução e nas três interfaces para os mesmos valores.
- **SPEC-017-25** — Objeto explodido em `form` (3.0 sem `encoding`, ou
  `explode: true` declarado) cujas propriedades
  geram um nome igual ao de outro campo informado (ex.: objeto com `name` e
  campo `name`) é recusado antes do envio, com mensagem que nomeia o nome
  repetido.
- **SPEC-017-26** — String vazia dá `nome=` (com o `=`); lista vazia ou objeto
  vazio contam como não informados (campo obrigatório é recusado como
  ausente).
- **SPEC-017-27** — Campo com valor `null` aceito pelo schema conta como não
  informado: não vai no corpo, também quando é obrigatório (decisão 4). `null`
  que o schema não aceita é recusado pela validação.
- **SPEC-017-28** — Lista de objetos e lista de listas são recusadas antes do
  envio, com mensagem que nomeia o campo; objeto com propriedade objeto ou
  lista também, em spec 3.0 ou com `style` `form`, `spaceDelimited` ou
  `pipeDelimited` declarado. Exceções: SPEC-017-29, 57 e 58.
- **SPEC-017-29** — Campo cujo `encoding` declara `contentType` JSON
  (`application/json` ou `+json`) e não declara `style`, `explode` nem
  `allowReserved` vai como um par só, com o valor em texto JSON codificado
  (ex.: `meta=%7B%22a%22%3A1%7D`), qualquer que seja a forma do valor.
  `contentType` de outro tipo é ignorado e vale a serialização por `style`.
  _Emenda (issue #80, 2026-12-30): `contentType` em lista separada por
  vírgula que tenha um tipo JSON (ex.: `text/plain, application/json`)
  também conta como JSON. (Autorizado pelo Ian em 2026-12-30, issue #80.)_

### Codificação de caracteres

- **SPEC-017-30** — Sem `allowReserved: true`, espaço no dado vira `+`; `+`
  no dado vira `%2B`; os caracteres `&`, `=`, `%`, `#` e `?` no dado são
  codificados por porcentagem: o escalar `a b+c&d=e%f#g?h` dá `color=a+b%2Bc%26d%3De%25f%23g%3Fh`.
- **SPEC-017-31** — Delimitador que aparece dentro do dado é codificado: em
  `form` com `explode: false`, a lista `a,b` e `c` dá `color=a%2Cb,c` (vírgula
  separadora literal); em `pipeDelimited`, a lista `a|b` e `c` dá
  `color=a%7Cb%7Cc`; em `deepObject`, a propriedade `a]b` dá
  `color%5Ba%5Db%5D=...`. Nos dois últimos, o separador e o dado têm a mesma
  forma codificada (limite do padrão; ver Notas de estado).
- **SPEC-017-32** — Texto não ASCII vai em UTF-8 codificado por porcentagem
  (`ç` dá `%C3%A7`), também no nome do campo e de propriedade.
- **SPEC-017-33** — Com `allowReserved: true` no `encoding` do campo, os
  caracteres reservados do valor vão literais, menos `&`, `#`, `+`, `[` e
  `]`, pela mesma regra da SPEC-019 (decisões 3 e 6): o escalar
  `a:b/c?d@f!g$h'i(j)k*l,m;n=o` vai igual; `a&b#c+d[e]` dá
  `color=a%26b%23c%2Bd%5Be%5D`.
- **SPEC-017-60** — Com `allowReserved: true`, lista em `form` com
  `explode: false` separa os itens por vírgula literal e codifica a vírgula
  do dado: a lista `a,b` e `c` dá `color=a%2Cb,c`, como sem `allowReserved`.
- **SPEC-017-55** — Com `allowReserved: true`, `%XX` válido no valor passa
  como está e `%` solto vira `%25`: `50%25 e 100%` dá `color=50%25+e+100%25`.
  O espaço segue `+`, e texto não ASCII segue SPEC-017-32.
- **SPEC-017-56** — `allowReserved` só muda o valor: o nome do campo e da
  propriedade seguem codificados por SPEC-017-30 a 32. Sem `allowReserved` ou
  com `false`, o corpo é o de SPEC-017-30 a 32.

### Swagger 2.0

- **SPEC-017-34** — Operação 2.0 com `formData` sem `type: file` e `consumes`
  só urlencoded, ou `consumes` ausente na operação e no global, é enviada
  como urlencoded pelas três interfaces (muda a decisão 3 e o SPEC-007-27).
  _Emenda (issue #117, 2026-12-30): urlencoded também com JSON no `consumes` e
  com `consumes` da operação só JSON (ou sem tipo de formulário), pela
  SPEC-021 (SPEC-021-01, 05). (Autorizado pelo Ian em 2026-12-30,
  issue #117.)_
- **SPEC-017-35** — Lista em `formData` urlencoded segue o
  `collectionFormat`: `csv` (e ausente) `color=blue,black,brown`; `ssv`
  `color=blue%20black%20brown`; `tsv` `color=blue%09black%09brown`; `pipes`
  `color=blue%7Cblack%7Cbrown`; `multi` `color=blue&color=black&color=brown`.
- **SPEC-017-61** — Campo `formData` 2.0 com `allowEmptyValue: true` aceita
  string vazia e envia `nome=`; sem ele (ou com `false`), string vazia é
  recusada antes do envio, com mensagem que nomeia o campo e cita
  `allowEmptyValue`. Na 3.x, o corpo urlencoded não tem `allowEmptyValue` e
  vale SPEC-017-26.
- **SPEC-017-36** — Campos `formData` 2.0 têm tipo, `enum`, `default` e
  limites validados antes do envio, como os campos `formData` de upload
  (SPEC-007-25).
- **SPEC-017-37** — Operação 2.0 com `formData` de `type: file` continua
  upload multipart (SPEC-007-23, 24), também com `consumes` multipart e
  urlencoded juntos e arquivo indicado.
  _Emenda (issue #117, 2026-12-30): vale também com JSON no `consumes`
  (SPEC-021-03, 04). (Autorizado pelo Ian em 2026-12-30, issue #117.)_

### Mais de um formato

- **SPEC-017-38** — Operação que aceita JSON e urlencoded envia JSON, nas
  três interfaces, com qualquer forma de informar o corpo; o `show` e a ajuda
  dizem os dois formatos aceitos e qual é enviado.
  _Emenda (issue #117, 2026-12-30): a preferência pelo JSON não vale para
  operação `formData` do Swagger 2.0, onde só os tipos de formulário do
  `consumes` contam (SPEC-021). (Autorizado pelo Ian em 2026-12-30,
  issue #117.)_
- **SPEC-017-39** — Operação que aceita multipart e urlencoded, com arquivo
  indicado, envia multipart pela SPEC-006.
- **SPEC-017-40** — Operação que aceita multipart e urlencoded, sem arquivo
  indicado, envia multipart só com os campos de texto, como antes desta spec
  (decisão 2), nas três interfaces e em spec 3.x e 2.0.
  _Emenda (issue #117, 2026-12-30): vale também com JSON no `consumes` de
  operação `formData` do Swagger 2.0 (SPEC-021-04). (Autorizado pelo Ian em
  2026-12-30, issue #117.)_
- **SPEC-017-41** — Operação que aceita urlencoded e outro formato que a
  extensão não envia (ex.: `application/xml`) envia urlencoded.

### Envio e `--dry-run`

- **SPEC-017-42** — O header `Content-Type` enviado é o media type declarado
  na spec, com os parâmetros dele (ex.: `; charset=utf-8`); no 2.0 sem
  `consumes`, `application/x-www-form-urlencoded`.
  _Emenda (issue #117, 2026-12-30): no 2.0, também quando o `consumes` não tem
  tipo de formulário que conte, ou é `[]` (SPEC-021-05, 18). (Autorizado pelo
  Ian em 2026-12-30, issue #117.)_
- **SPEC-017-43** — Credencial, origem presa, `http` só em loopback, token do
  `gh`, redirect, tempo de 30 s e tetos de resposta são os do corpo JSON
  (SPEC-003, SPEC-004-22, SPEC-005-31); nenhuma regra própria de upload se
  aplica.
- **SPEC-017-44** — Com `--dry-run`, o comando mostra método, URL, headers
  (credencial mascarada) e o corpo exatamente como seria enviado, salvo o
  valor de campo de senha, mascarado (SPEC-017-46); nada é enviado.
- **SPEC-017-45** — `--dry-run` falha nos mesmos casos do envio real
  (validação, estilo, aninhamento, colisão).

### Campo de senha (decisões 1 e 7)

- **SPEC-017-62** — Campo de senha do corpo urlencoded é o campo com
  `format: password` ou o campo chamado `password` ou `client_secret`, sem
  diferenciar maiúsculas (`Password`, `CLIENT_SECRET`), com ou sem `format`.
  Outro nome sem `format: password` (ex.: `passwd`, `secret`) é campo comum.
- **SPEC-017-46** — Na CLI, campo de senha (SPEC-017-62) do corpo urlencoded é
  informado (flag ou `-f`) e enviado como os demais; no `--dry-run`, o valor
  dele sai mascarado, e ele nunca aparece em erro ou aviso produzidos pela
  extensão, inclusive em erro de validação desse campo.
  _Emenda (issue #80, 2026-12-30): com corpo urlencoded, o log do go-gh
  por `GH_DEBUG` fica desligado (`LogIgnoreEnv`), porque `GH_DEBUG=api`
  mostraria o corpo, com a senha, no stderr; sem esse corpo, segue como
  antes. (Autorizado pelo Ian em 2026-12-30, issue #80.)_
- **SPEC-017-47** — O schema de entrada da tool não tem campo de senha
  (SPEC-017-62) do corpo urlencoded, e a descrição da tool diz que esse campo só
  é informado pela CLI. Valor enviado na chamada com o nome desse campo é
  recusado sem requisição.
  _Emenda (issue #80, 2026-12-30): vale também para a propriedade de
  senha de objeto explodido em `form` (D4, ex.: `creds/password`): sai do
  schema da tool, é citada na descrição com o caminho, e, obrigatória num
  campo obrigatório, faz valer SPEC-017-48. (Autorizado pelo Ian em
  2026-12-30, issue #80.)_
  _Emenda (issue #118, 2026-12-30): a chave de senha sai também do `const`
  do objeto, e de `const`, `example`, `examples`, `default` e `enum` em
  qualquer caixa, declarada ou não como propriedade (SPEC-022-01 a 05).
  (Autorizado pelo Ian em 2026-12-30, issue #118.)_
  _Emenda (issue #123, 2026-12-31): a chave e a propriedade de senha saem
  também dos ramos `allOf` do campo, em qualquer profundidade, inclusive do
  `$ref` com `const` ou `enum` ao lado na 3.1 (SPEC-025-01 a 10).
  (Autorizado pelo Ian em 2026-12-31, issue #123.)_
  _Emenda (issue #123, 2027-01-01): o ramo `anyOf`/`oneOf` do campo cujo
  `required` (ou o de um ramo `allOf` dele) cita a senha sai inteiro do
  schema da tool; sem ramo nenhum, a lista vira `[{not: {}}]`; o "ou null"
  da 3.1 com o objeto que exige a senha vira só `{type: null}`. Com o `enum`
  numa declaração do campo e a propriedade de senha (pelo `format`) em
  outra, todo item com ela torna o campo senha (SPEC-025, decisão 9).
  (Autorizado pelo Ian em 2027-01-01, issue #123.)_
- **SPEC-017-48** — Se o campo de senha é obrigatório, a tool existe e
  aparece em `tools/list`, mas toda chamada é recusada sem requisição, com
  erro que diz que a operação só roda pela CLI e mostra o comando gerado
  dela. Se é opcional, a tool envia o corpo sem ele.
  _Emenda (issue #118, 2026-12-30): campo cujo `const`, todo item do `enum`
  ou todo ramo `anyOf`/`oneOf` traz a senha é tratado como campo de senha:
  obrigatório, a operação só roda pela CLI; opcional, sai do schema da tool
  e a chamada que o traz é recusada sem requisição (SPEC-022-06, 11, 12,
  15). (Autorizado pelo Ian em 2026-12-30, issue #118.)_
  _Emenda (issue #123, 2026-12-31): campo com algum ramo `allOf` que exige
  a senha, ou com a propriedade de senha obrigatória em qualquer ramo
  `allOf`, é tratado como campo de senha (SPEC-025 decisões 1 e 6).
  (Autorizado pelo Ian em 2026-12-31, issue #123.)_
  _Emenda (issue #123, 2027-01-01): a propriedade de senha que todo ramo
  `anyOf` (ou todo `oneOf`) do campo exige, fora o ramo `null`, é
  obrigatória: com o campo obrigatório, a operação só roda pela CLI
  (SPEC-025, decisão 10). (Autorizado pelo Ian em 2027-01-01, issue #123.)_

### Mealie de ponta a ponta

- **SPEC-017-49** — Um teste de ponta a ponta no CI, contra Mealie
  `v3.32.0`, obtém um token por `POST /api/auth/token` pelo comando gerado e
  pelo `call`, com o usuário de teste do CI, e usa esse token com `-H` numa
  listagem que responde 200.
- **SPEC-017-50** — No mesmo teste, uma senha errada recebe o erro do Mealie
  (status >= 400); um corpo inválido (campo obrigatório ausente) é recusado
  sem requisição; e o schema da tool dessa operação não tem o campo
  `password` (opcional e sem `format` no Mealie, decisão 7), e a descrição
  diz que ele só vai pela CLI.
- **SPEC-017-51** — O log do CI não contém a senha nem o token de teste.

### Compatibilidade

- **SPEC-017-52** — Operações JSON, multipart e corpo inteiro arquivo mantêm
  os critérios das SPEC-002, 004, 006 e 007; os testes existentes passam,
  salvo os que conferem a recusa de urlencoded (SPEC-002-32, SPEC-004-16,
  SPEC-007-27), ajustados a esta spec.
- **SPEC-017-53** — `api login` não muda: continua recebendo um token já
  obtido (SPEC-003, decisão 1) ou pelo navegador (SPEC-008); esta spec não
  cria login por usuário e senha.
- **SPEC-017-54** — Nenhuma dependência nova: `go.mod` e `go.sum` sem diff
  contra a `main`.

## Fora de escopo

- Login por usuário e senha (fluxo `password` do `oauth2`) dentro de
  `api login`, e guardar no chaveiro o token devolvido por uma operação
  urlencoded (SPEC-003, decisão 1).
- Corpo informado já codificado (`a=1&b=2`) por `--input`, `-f` ou tool.
- Escolher o formato do corpo por flag ou por `-H Content-Type` quando a
  operação aceita mais de um.
- Aninhamento em `form`, `spaceDelimited` e `pipeDelimited` (fora o objeto
  3.1 sem `encoding`, que vai como JSON) e lista dentro de `deepObject`, que
  a OpenAPI não define.
- Distinguir, no corpo, o separador de `spaceDelimited` (`%20`) do espaço do
  dado (`+`): o servidor decodifica os dois como espaço (limite do padrão).
- `encoding.headers` (a OpenAPI os ignora fora do multipart) e `contentType`
  diferente de JSON por campo.
- Charset diferente de UTF-8 (o `charset` declarado vai no header, mas o
  texto é sempre UTF-8).
- Resposta urlencoded: segue tratada como hoje.
- `style` e `explode` de parâmetros de query, header e cookie (SPEC-012 cobre
  só path).

## Questões em aberto

Nenhuma. As quatro dúvidas do rascunho foram decididas pelo Ian em
2026-12-30 (ver "Decisões do dono").

## Decisões do dono

Decidido pelo Ian em 2026-12-30.

1. **Campo de senha (`format: password`), diferente da recomendação.** A CLI
   envia o campo, com o valor mascarado no `--dry-run` e nos erros. A tool
   MCP não tem o campo: a decisão 6 da SPEC-006 e a regra de credencial fora
   de parâmetro de tool continuam. Campo obrigatório: a tool não envia e o
   erro diz que a operação só roda pela CLI (SPEC-017-46 a 48). Descartadas:
   a tool receber a senha, com aviso (recomendação do rascunho), e nenhum
   tratamento especial.
2. **Multipart e urlencoded aceitos, sem arquivo: continua multipart**
   (SPEC-017-40), como recomendado. Descartadas: passar a urlencoded e usar
   o primeiro listado na spec.
3. **`allowReserved: true`, diferente da recomendação.** Vale, com a mesma
   regra da SPEC-019 (issue #97): reservados literais menos `&`, `#` e `+`;
   `%XX` passa e `%` solto vira `%25` (SPEC-017-33, 55, 56). Descartadas:
   ignorar `allowReserved` (recomendação do rascunho) e manter `=` também
   codificado.
4. **`null` conta como não informado** (SPEC-017-27), como recomendado.
   Descartadas: `nome=` e recusar.

Decidido pelo Ian em 2026-12-30 (ajuste após conferência OAS), depois da
conferência do `especialista-openapi` sobre as SPEC-017, 018 e 019:

5. **Objeto sem `encoding`.** Em spec 3.1 vai como JSON num par só (o
   `contentType` padrão de objeto é `application/json`), e o objeto aninhado
   deixa de ser recusado; em spec 3.0 vai explodido (`form`, `explode: true`)
   (SPEC-017-14, 15, 28, 57).
6. **Codificação de delimitadores.** Colchetes de `deepObject` vão
   codificados (`%5B`, `%5D`), como na query; `|` de `pipeDelimited` vai
   `%7C` (OAS 3.1.1, apêndice E), também no `pipes` do 2.0; com
   `allowReserved`, `[` e `]` seguem codificados, além de `&`, `#` e `+`
   (SPEC-017-18, 20, 31, 33, 35).
7. **Campo de senha por nome.** Além de `format: password`, campos chamados
   `password` ou `client_secret`, sem diferenciar maiúsculas, contam como
   senha, com as regras da decisão 1. Caso real: no Mealie, `password` de
   `POST /api/auth/token` é opcional e não tem `format` (SPEC-017-46 a 48,
   50, 62).
8. **`deepObject`.** Objeto aninhado (`a[b][c]`) aceito, como na query; lista
   dentro dele segue recusada; `explode: false` recusado, como a SPEC-018-07
   (SPEC-017-58, 59).
9. **Itens de severidade baixa.** `allowEmptyValue` de `formData` do Swagger
   2.0 fica com esta spec (SPEC-017-61); lista `form` sem `explode` com
   `allowReserved` separa por vírgula literal e codifica a do dado
   (SPEC-017-60); a ambiguidade entre o separador de `spaceDelimited` e o
   espaço do dado é limite do padrão (Fora de escopo).
   Ordem de implementação: SPEC-018, depois SPEC-019, depois SPEC-017.

## Emendas necessárias

A fazer quando esta spec for aprovada:

- **SPEC-002**, parágrafos "Flags" e "Corpo que não é JSON", e **SPEC-002-32**
  e **SPEC-002-47**: urlencoded sai da lista de formatos recusados; os campos
  escalares de primeiro nível do corpo urlencoded viram flags como os do JSON.
  SPEC-002-29 e 30 passam a valer para o corpo urlencoded.
- **SPEC-004-13**, **SPEC-004-14** e **SPEC-004-16**: a tool recebe o corpo
  urlencoded como objeto estruturado e deixa de recusá-lo, sem campo de
  senha (SPEC-017-62); a descrição diz o formato e que a senha só vai pela
  CLI; operação com senha obrigatória segue recusada na tool (SPEC-017-48).
- **SPEC-006**, "Fora de escopo" e decisão 6: urlencoded passa a ser coberto
  pela SPEC-017 na CLI; na tool, o motivo da decisão 6 (senha como entrada)
  segue valendo para campo de senha (decisões 1 e 7 desta spec).
  SPEC-006-04 e 39 citam urlencoded como recusado e mudam de texto.
- **SPEC-007-19**, **SPEC-007-27**, decisão 3 e "Fora de escopo": `formData`
  sem arquivo passa a urlencoded (SPEC-017-34 a 36). SPEC-007-24 não muda
  (decisão 2).
- **SPEC-003**, "Fora de escopo": o corpo urlencoded sai do item; o login por
  usuário e senha continua fora (SPEC-017-53).
- **SPEC-019** (issue #97): a regra de `allowReserved` passa a valer também
  para o `encoding` do corpo urlencoded (SPEC-017-33, 55, 56).
- **SPEC-012**, "Fora de escopo": sem mudança (o `style` desta spec é do
  `encoding` do corpo, não de parâmetro).

Documentação que hoje diz que urlencoded é recusado e muda junto (fora de
`docs/specs/`, para quem implementar): `docs/limitacoes`, `docs/swagger2`,
`docs/upload`, `docs/comandos-gerados` (`.md` e `.pt-BR.md`) e a ajuda do
`gh openapi`.

## Notas de estado

Implementada em 2026-12-30 (`implementador`, ramo `feat/80-form-urlencoded`,
da `main` 334e71f, com a SPEC-018 e a SPEC-019), com o plano aprovado e D1 a
D4 = A (ver `plan.md`, "Decidido pelo Ian" e "Implementação").

Exercitado (`go vet ./...`, `go vet -tags e2e ./e2e`, `go test ./...`,
`go test -race` em `invoke`, `mcpserver` e `cmd`, `gofmt -l .`), nas
fixtures `testdata/form-31.yaml` (e a mesma em 3.0.3, gerada no teste) e
`testdata/swagger2-form.yaml`:

- 14 a 22, 24 a 33, 55 a 60 e 12, cada célula em 3.0 e 3.1, conferindo o
  corpo recebido por um `httptest` (`internal/invoke/form_test.go`,
  `TestFormSerializacao`, `TestFormOrdemEstavel`); 01, 02, 07, 13, 26, 38,
  41, 42 e o `-H Content-Type` (`TestFormEntradaEFormato`); 10, 11 e 27
  contra a operação JSON gêmea (`TestFormValidacaoComoJSON`); 46 com
  sentinela (aspas, barra, espaço, `ç`) e senha numérica em erro e aviso,
  inclusive o `pattern` de outro campo com o mesmo valor
  (`TestFormSenhaNaoVaza`); 47 em `invoke` (`TestFormNoSecrets`); 43 com
  redirect 307 (`TestFormRedirect307`); 34 a 36 e 61 (`TestFormSwagger2`);
  21, 27, 46 e 47 com corpo em `allOf` (`TestFormAllOfENulo`); 37 e 39 com
  arquivo indicado (`TestFormMultipartComArquivo`).
- Retrabalho 1 (2026-12-30): senha de objeto explodido fora do schema da
  tool e na descrição, e senha aninhada obrigatória só pela CLI
  (`internal/mcpserver/form_test.go`, operação `/sessao`); `GH_DEBUG=api`
  sem o corpo urlencoded (`TestGhDebugSemCorpoUrlencoded`); `-H
  Content-Type` só recusado com corpo, e GET com corpo urlencoded informado
  e sem ele (`TestFormGetEHeader`); senha de 1 caractere com o motivo fixo
  intacto (`TestFormSenhaCurta`); 21 com `simple`, 29 com `+json` e com
  lista `text/plain, application/json` (`TestFormSerializacao`); a decisão
  de objeto explodido igual na tool e no envio
  (`TestFormExplodedIgualAoMode`); 38 com `-f` e `--input` em `misto-json`,
  40 por `call` e no 2.0, e 07 no comando gerado (`cmd/form_test.go`).
- Retrabalho 2 (2026-12-30): a senha de objeto explodido não volta ao schema
  da tool por `example`, `examples`, `default` ou `enum` do objeto, e um
  ciclo (`anyOf` com `$ref` ao próprio componente) não derruba o servidor
  (`TestFormSenhaAninhadaExemploECiclo`, conferido falhando sem a correção:
  senha no `default` e `stack overflow`).
- Revisões feitas no PR #116: `seguranca` (T15), `revisor`, `verificador` e
  `especialista-openapi` (tabela de serialização).
- 01, 03, 05, 06, 07, 09, 13, 21, 24, 25, 38, 40, 41, 44 a 46, 34 e 61 pelo
  comando gerado (flags e `-f`), `call` (`-f` e `--input`), `--dry-run` e a
  tool, em `cmd/form_test.go` (mesmos método, URL, `Content-Type`,
  credencial e corpo nas três; recusas iguais com e sem `--dry-run`; o
  sentinela não aparece em saída, stderr nem erro, inclusive no erro de
  `FieldValue` de campo de senha inteiro).
- 03, 08, 47 e 48 no servidor MCP (`internal/mcpserver/form_test.go`); 62,
  `Format.Form` e `FormObject` (`internal/spec/form_test.go`); 02, 05 e 62
  no catálogo (`internal/catalog/form_test.go`).
- 52: só mudaram os testes que conferiam a recusa de urlencoded
  (`TestPrepareRecusaCorpoNaoJSON` e `TestCorpoNaoJSONOpcional`, que passam a
  usar `application/xml`; `TestSwagger2FormData`, `TestUploadRecusas`,
  `TestEntradas`, `TestCatalogoUpload`, `TestGeradoTodasAsOperacoes`,
  `TestOpcionalNaoInformadoCLI`, `TestAjudaCorpoNaoJSONQueRecusa`,
  `TestSwagger2UploadERecusas`, `TestUploadCallEShow`)
  e `TestInputSemPular` (campo `NoSecrets`, que só recusa mais). 53 e 54:
  `cmd/auth.go`, `internal/keystore`, `internal/oauth`, `go.mod` e `go.sum`
  sem diff.

Não exercitado:

- 04 e 49 a 51 (`e2e/form_test.go`, `TestFormNoMealie`): escritos e
  compilados (`go vet -tags e2e`), não executados aqui; rodam no CI contra o
  Mealie `v3.32.0`. `scripts/mealie-ci.sh` passa a exportar `MEALIE_USER` e
  `MEALIE_PASSWORD` (mascarados), e `redact` cobre a senha e os tokens
  obtidos. A T01 (sonda do Mealie) não foi feita: o schema real de
  `POST /api/auth/token` não foi lido, e o corpo inválido do critério 50 é
  escolhido pelo teste (obrigatório ausente, se houver; senão tipo errado).
  O log do job ainda precisa ser lido pelo `verificador` (51).
- Nenhuma API real além do Mealie no CI; NetBox e Stripe só em fixture;
  nenhum cliente MCP real.
- Nome repetido dentro de um objeto de campo é recusado (`ReadJSON`), não
  "vale o último" como no topo.
- 43 só com 307: `--server` de outra origem, prazo e teto de resposta
  passam pelo `send` sem mudança e não têm teste próprio com urlencoded.
- `catalog.fields` só lê `properties` do topo do schema do corpo: corpo
  urlencoded todo em `allOf` deixa a tool sem campos (e o comando sem flags).
  Falha fechado: a senha de dentro do `allOf` não vai ao schema da tool e é
  recusada na chamada (`TestFormAllOfENulo`).
- A propriedade de senha de objeto explodido sai do schema da tool só quando
  está em `properties` do campo (ou num ramo `anyOf`/`oneOf` dele); dentro de
  `allOf` do campo, segue no schema, mas a chamada que a traz é recusada.
  _Emenda (issue #123, 2026-12-31): a SPEC-025 tira do schema da tool
  também a propriedade de senha declarada em ramo `allOf` do campo.
  (Autorizado pelo Ian em 2026-12-31, issue #123.)_

Rascunho e aprovação:

Rascunho de 2026-12-30 (`produto`); aprovada pelo Ian no mesmo dia (ver
"Decisões do dono"). Ajustada no mesmo dia após a conferência OAS do
`especialista-openapi` (decisões 5 a 9; critérios 57 a 62 novos, mudados 14,
15, 18, 20, 23, 25, 28, 31, 33, 35, 46 a 48 e 50). Implementada depois, no
mesmo dia (ver o início desta seção).

Lido: `CLAUDE.md`, `docs/specs/README.md`, o modelo, SPEC-002 (flags, corpo
não JSON, validação), SPEC-003 (decisão 1), SPEC-004 (critérios 12 a 18),
SPEC-006, SPEC-007 (formData, decisão 3), SPEC-012, SPEC-014 e SPEC-015, a
ajuda em `cmd/cmd.go` e `buildBody` em `cmd/call.go`. `scripts/mealie-ci.sh`
já chama `POST /api/auth/token` por `curl`, o que sustenta o e2e (49 a 51).

Não verificado:

- O texto da issue #80 (sem acesso ao GitHub nesta sessão): o escopo vem do
  título e do pedido da sessão principal.
- O texto oficial da OpenAPI 3.0/3.1 (Encoding Object, tabela de estilos) e
  do Swagger 2.0, citados de memória; em especial a forma de objeto em
  `spaceDelimited` e `pipeDelimited` (17, 18), o delimitador literal contra
  codificado e a regra de `contentType` sem `style` (29), que a 3.1.1
  esclareceu e a 3.0 deixa ambígua.
- O `password` do Mealie `v3.32.0` opcional e sem `format` vem da
  conferência do `especialista-openapi`, não lido aqui. Como é opcional, a
  tool de `POST /api/auth/token` envia sem senha, e o Mealie deve recusar.
- O texto das SPEC-018 e 019 (não estão nesta árvore): as regras de
  `allowReserved`, `deepObject` (SPEC-018-07) e separadores seguem o que a
  sessão principal repassou. Com `allowReserved: true`, `=` e `,` num escalar
  ficam literais, e um `=` no valor depende de o servidor cortar o par no
  primeiro `=`.
- Com `|` e colchetes codificados (31), o servidor não distingue o
  separador de `pipeDelimited` nem o colchete de `deepObject` do mesmo
  caractere no dado.
- `allowEmptyValue` de `formData` (61): a recusa sem ele segue o Swagger 2.0
  lido de memória; não conferida contra a SPEC-018.
- Como a `kin-openapi` v0.154.0 expõe `encoding` e se o validador aceita o
  corpo urlencoded como objeto (questão do plano).
- SPEC-013 e SPEC-016 não foram lidas (SPEC-016 não existe nesta árvore).
