# Swagger 2.0

[English](swagger2.md) · **Português**

Uma spec `swagger: "2.0"` é usada como uma 3.x, com as mesmas regras: registro,
comandos gerados, `call`, tools MCP, login, paginação e upload. A conversão é
feita em memória a cada abertura; o registro guarda a spec 2.0 como publicada.

O que é próprio do 2.0:

- Endereço base: `host` + `basePath`, com `https` se `schemes` o lista, senão
  `http`. Sem `host`, a origem da URL da spec mais o `basePath` (lida de
  arquivo, pede `--server`). `ws` e `wss` não contam.
- Corpo: `in: body` no formato do `consumes` (da operação, senão global; sem
  nenhum, JSON). A resposta segue o `produces`. `consumes: []` ou
  `produces: []` na operação limpa o global.
- Listas em query, header, path e `formData` seguem o `collectionFormat`
  (`csv` quando ausente, `ssv`, `tsv`, `pipes`, `multi`).
- `formData` com `type: file` é upload multipart (se o `consumes` não deixa
  multipart, valor no campo de arquivo é recusado); sem arquivo vai como
  `application/x-www-form-urlencoded`. Em `formData`, só os tipos de
  formulário do `consumes` contam: nunca JSON.
- Login: cada entrada de `securityDefinitions` é um esquema; `basic` e
  `apiKey` em query são recusados.
- Fora: Swagger 1.x, extensões de fornecedor que mudam comportamento
  (`x-ms-*`) e corpo XML.

Detalhes abaixo; veja também a [SPEC-007](specs/SPEC-007-swagger-2/spec.md).

## Detalhes

**Swagger 2.0:** uma spec `swagger: "2.0"` é usada como uma 3.x, com as
mesmas regras: registro, comandos gerados, `call`, tools MCP, login,
paginação e upload. A conversão é feita em memória a cada abertura; o
registro guarda a spec 2.0 como publicada (com `$ref` externo juntado num
arquivo só) e `api show` mostra `swagger 2.0`. O que é próprio do 2.0:

- Endereço base: `host` + `basePath`, com `https` se `schemes` o lista,
  senão `http`; sem `schemes`, o esquema de onde a spec foi lida (`https`
  quando lida de arquivo). Sem `host`, a origem da URL da spec mais o
  `basePath` (lida de arquivo, pede `--server`). `ws` e `wss` não contam:
  spec só com eles pede `--server`. `schemes` de uma operação não muda a
  URL. Com `host`, cada esquema de `schemes` da raiz é um item numerado, na
  ordem da spec (`ws` e `wss` têm número e são recusados), e
  `--server-item N` escolhe um; sem a flag, vale a escolha acima. Sem `host`
  ou sem `schemes`, a lista tem um item só. `host` com esquema, caminho ou `usuário:senha@` é recusado.
- Corpo: o parâmetro `in: body`, no formato do `consumes` da operação,
  senão o global; sem nenhum, JSON. A resposta segue o `produces` da
  operação, senão o global, senão JSON; a resposta `$ref` para
  `#/responses` segue o `produces` da operação como a mesma resposta
  inline, e assim um GET pode mudar de nome (`get` para `list` ou o
  contrário) e ganhar ou perder a paginação. A lista vazia na operação
  (`consumes: []`, `produces: []`) limpa o global em qualquer operação: o
  corpo `in: body` vai JSON (o corpo `formData` vai urlencoded, ou
  multipart com arquivo) e a resposta é lida como JSON, também quando é
  `$ref` para `#/responses`. Assim um GET pode mudar de nome (`get` para
  `list`) e passar a ser paginável. Nenhum header `Accept` é enviado a
  partir do `produces`; só o que você passa em `-H`.
- Listas em query, header, path e `formData` vão pelo `collectionFormat`:
  `csv` (também quando ausente) `a,b`, `ssv` `a b`, `tsv` com tabulação,
  `pipes` `a|b`, `multi` repetido (em query, `csv=a,b`, `ssv=a%20b`,
  `tsv=a%09b`, `pipes=a%7Cb`, com o separador dentro do dado escapado; antes,
  `csv=a%2Cb` e `ssv=a+b`) (em `formData`, uma parte por item). No
  `call`, `-p` repetido num parâmetro de lista acumula os itens
  (`-p tags=a -p tags=b`), em qualquer formato; um valor já juntado com o
  separador do formato também vale (`-p tags=a,b` em `csv`, `-p
  "tags=a b"` em `ssv`). Em parâmetro escalar vale o último `-p`.
- `allowEmptyValue` de parâmetro `in: query` (inline, de `#/parameters` ou no
  caminho) vale como na 3.x: `--flag=` ou `-p flag=` manda `flag=` sem conferir
  o schema (veja
  [`allowReserved` e `allowEmptyValue` em query](comandos-gerados.pt-BR.md#allowreserved-e-allowemptyvalue-em-query)).
  O de `formData` ainda não é tratado.
- Numa operação com `formData`, só os tipos de formulário do `consumes`
  (`application/x-www-form-urlencoded` e `multipart/form-data`, com ou sem
  parâmetros) contam; JSON, XML e curinga (`*/*`, `multipart/*`) são
  ignorados, então o corpo nunca vai JSON. O `consumes` da operação vale
  quando tem tipo de formulário; com itens, mas nenhum deles, conta como
  ausente. Sem ele, vale o global quando tem tipo de formulário (só os tipos
  de formulário dele). Sem nenhum, a regra de quando não há `consumes`.
  `consumes: []` na operação limpa o global: vale a regra de quando não há
  `consumes`. Ajuda, `show` e tool citam só os formatos que contam. Operação
  com `in: body` segue o `consumes` como antes; lá também `consumes: []`
  limpa o global (o corpo vai JSON).
- `formData` com `type: file` numa operação cujos formatos que contam não
  incluem multipart (ex.: `consumes`
  `[application/json, application/x-www-form-urlencoded]`, ou só
  urlencoded): valor no campo de arquivo é recusado antes do envio (`the
  file field requires multipart/form-data ... nothing was sent`), também em
  `--dry-run` e na tool; o arquivo nunca vai urlencoded. Sem valor nele, a
  chamada vai urlencoded com os campos de texto. Se esse campo de arquivo é
  obrigatório, a operação não é utilizável: sem ele, é recusada por
  obrigatório; com ele, por esta regra.
- `formData` com `type: file` é upload multipart (também sem `consumes`, ou
  com JSON ao lado de `multipart/form-data`); `formData` sem arquivo vai como `application/x-www-form-urlencoded` (lista
  pelo `collectionFormat`; texto vazio só com `allowEmptyValue: true`); com
  `consumes` multipart e urlencoded, segue multipart. `in: body` binário com `consumes` não JSON é o
  corpo inteiro arquivo. Com `consumes` JSON, ou sem `consumes`, é corpo
  JSON: só passa uma string JSON (e `null`, quando o schema tem
  `x-nullable: true`), e um arquivo em `--input` é recusado antes
  do envio. Com `consumes` misto (JSON e `application/octet-stream`),
  `-H "Content-Type: application/octet-stream"` manda o arquivo.
- Login: cada entrada de `securityDefinitions` é um esquema (`api login
  --scheme <nome>`); `apiKey` em header leva o valor como digitado (ex.:
  `token abc` no Gitea), `oauth2` de qualquer fluxo vai como `Bearer`;
  `basic` e `apiKey` em query são recusados.
- Spec inutilizável (dois `in: body`, `body` com `formData`, fluxo `oauth2`
  desconhecido) é recusada com a operação na mensagem. Fora: Swagger 1.x,
  extensões de fornecedor que mudam comportamento (`x-ms-*`), corpo XML.
