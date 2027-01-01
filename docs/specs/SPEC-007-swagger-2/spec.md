---
id: SPEC-007
titulo: Swagger 2.0
status: implementada
verificacao: automatizada
origem: fluxo
criado_em: 2026-12-08
atualizado_em: 2027-01-01
implementado_por:
  - internal/spec/swagger2.go
  - internal/spec/spec.go
  - internal/registry/registry.go
  - internal/invoke/invoke.go
  - internal/invoke/upload.go
  - cmd/api.go
  - cmd/cmd.go
  - scripts/gitea-ci.sh
  - .github/workflows/ci.yml
---

# SPEC-007 — Swagger 2.0

## Intenção

Hoje uma especificação Swagger 2.0 é recusada ao abrir (SPEC-001-05). Muitas
APIs ainda publicam só 2.0: Gitea (o do homelab incluso), Docker Engine,
Kubernetes, Petstore v2 e serviços gerados por versões antigas do
Swashbuckle e do go-swagger. Para essas APIs a extensão não serve, nem na
CLI nem no MCP. A fatia 7 (`CLAUDE.md`, Versão 1) faz uma spec 2.0 ser
registrada e usada como uma 3.x: comandos gerados, `call`, tools MCP,
login, paginação e upload, com as mesmas regras e a mesma fonte
(`CLAUDE.md`, Produto).

O que muda para a pessoa é só a entrada: o 2.0 descreve as mesmas coisas
com outros nomes. O endereço vem de `host`, `basePath` e `schemes` (não de
`servers`); os formatos, de `consumes` e `produces`; o corpo, de um
parâmetro `in: body`; formulário e arquivo, de parâmetros `in: formData`
com `type: file`; a autenticação, de `securityDefinitions`. Cada um tem
regras padrão que diferem da 3.x (ex.: lista em query sem
`collectionFormat` vai separada por vírgula; sem `schemes`, vale o esquema
de onde a spec foi lida). Esta spec diz o resultado esperado em cada caso.

Entram também os itens da fatia 7 anotados nas limitações: o endereço base
de uma spec 2.0 (o equivalente a `servers`) e o instantâneo da spec com
`$ref` externo (hoje internalizado ao registrar, SPEC-001-29).

Alternativas descartadas: pedir que a pessoa converta a spec para 3.x
antes (ferramenta externa, e o registro perderia a origem para `api
refresh`); gerar e gravar um arquivo 3.x convertido como origem (mesmo
problema, e a pessoa veria uma versão que a API não publica); outra
biblioteca de conversão (dependência nova; a `kin-openapi` v0.153.0 já tem
conversão, ver Notas de estado).

Specs reais: nenhuma das specs de referência disponíveis nesta etapa é
2.0 (Authentik, Grafana, Immich, Jellyfin, Mealie, NetBox, Petstore 3 e
Stripe são todas 3.0 ou 3.1). A API real do teste de ponta a ponta é a
decisão 1.

## Comportamento esperado

**Abrir e registrar.** Uma spec com `swagger: "2.0"`, em JSON ou YAML, de
arquivo ou URL, abre em `list`, `show`, `call` e `api add` como uma 3.x.
Registro, listagem e detalhes mostram a versão como `swagger 2.0` (a que a
API publica), com título, versão da API e número de operações. Outro valor
em `swagger` (ex.: `1.2`) segue recusado, com a versão na mensagem. Uma
spec 2.0 que não dá para usar (ex.: `host` com esquema ou caminho, dois
parâmetros `in: body` na mesma operação, `body` e `formData` juntos) é
recusada com mensagem que aponta o problema, sem stack trace e sem gravar
nada. Desvios de validação que não impedem o uso viram avisos, como na
SPEC-001-32.

**Endereço base.** A regra da SPEC-001-28 vale com `host`, `basePath` e
`schemes` no papel de `servers`: o `--server` informado; senão a URL
montada de esquema, `host` e `basePath`; sem `host`, a origem da URL de
onde a spec foi lida mais o `basePath`. Spec 2.0 lida de arquivo sem
`host` e sem `--server` é recusada, como a 3.x sem `servers` absoluto.
Qual esquema vale quando `schemes` lista vários, ou nenhum, é a decisão 2.
Só `http` e `https` contam: `ws` e `wss` são ignorados. O `basePath` entra
em toda URL chamada. `schemes` declarado numa operação não muda a URL
(como `servers` de operação, SPEC-003-19). A base fica presa no registro e
só muda por `api add`, `api add --force` ou `api refresh` confirmado
(SPEC-001-22 e 23); mudança de `host` ou de esquema conta como mudança de
origem, inclusive para apagar a credencial (SPEC-003).
_Emenda (issue #6, aprovada em 2026-12-21): a
comparação com `servers` de operação deixa de valer, porque na 3.x ele passa
a mudar a URL na mesma origem (SPEC-001-34 a 54). Para o 2.0 nada muda:
`schemes` de operação segue sem efeito (critério 10)._

**Referências.** `$ref` locais (`#/definitions`, `#/parameters`,
`#/responses`) funcionam, inclusive parâmetro reutilizado `in: body` ou
`in: formData`. `$ref` externo segue a política de origem da SPEC-001-24
e 29 sem mudança: aceito só na mesma origem remota ou sob a pasta da spec
local, e o que ele aponta (schema, parâmetro, resposta) tem o mesmo
resultado que teria escrito dentro da spec. Depois de registrada, a spec
2.0 com `$ref` externo abre pelo nome sem ler disco nem rede
(SPEC-001-17), mesmo que os arquivos referenciados sumam.

**Parâmetros e corpo.** Os nomes dos comandos e tools, as flags, os
apelidos e a validação antes do envio seguem a SPEC-002 e a SPEC-004 sem
mudança. Parâmetros de path, query e header viram flags e entradas de tool
com o tipo, `enum`, `default` e limites declarados. O parâmetro `in: body`
é o corpo: flags de campo, `-f`, `--input` e a entrada `body` da tool,
como o corpo JSON de hoje. O formato do corpo vem do `consumes` da
operação, senão do global; sem nenhum, é JSON. Lista em query, header ou
path é enviada pelo `collectionFormat`: `csv` (o padrão quando ausente),
`ssv`, `tsv`, `pipes` ou `multi`. `x-nullable: true` aceita `null`. A
resposta é lida pelo `produces` da operação, senão o global, senão JSON.
_Emenda (issue #124, 2026-12-31): `consumes: []` ou
`produces: []` na operação limpa o global: vale a regra de "sem nenhum"
(corpo `in: body` e resposta JSON; em `formData`, o padrão urlencoded ou
multipart, SPEC-021-18), em qualquer operação (SPEC-024). (Autorizado pelo Ian em 2026-12-31, issue #124.)_

**Upload.** Uma operação com parâmetro `in: formData` de `type: file` é
upload multipart pela SPEC-006 inteira: flag de caminho no comando gerado,
`-f campo=@caminho` no `call`, caminho na tool, `--upload-dir`, tetos,
tempo, redirect e `--dry-run`. Isso vale com `consumes` listando
`multipart/form-data`, com `consumes` ausente e com `consumes` listando
multipart e `application/x-www-form-urlencoded`. Os demais campos
`formData` são as partes de texto, validados como na SPEC-006-17. Lista em
`formData` segue o `collectionFormat`: `multi` vai uma parte por item; os
outros, uma parte só com os valores juntados (padrão `csv`). Operação
`formData` sem arquivo é a decisão 3. Corpo `in: body` com `consumes` não
JSON e schema `string` binário ou `type: file` é corpo inteiro arquivo
(SPEC-006).

**Login.** Cada entrada de `securityDefinitions` é um esquema do login, com
o mesmo nome (`api login --scheme <nome>`). `apiKey` em header vai no
header declarado, com o valor puro; `oauth2`, de qualquer fluxo, vai em
`Authorization: Bearer`; `basic` e `apiKey` em query são recusados no
login, como hoje na 3.x. `security` global e por operação, inclusive
`security: []`, decide o envio pelas regras da SPEC-003; sem
`securityDefinitions`, vale `bearer`. Origem presa, variável de ambiente,
token do `gh` e sigilo seguem a SPEC-003 sem exceção.

**Paginação.** A regra da SPEC-005 vale: resposta de sucesso que declara o
header `Link` em `headers`, ou cujo schema tem `next` e a lista de itens,
é paginável.

**MCP.** Toda operação é tool, com `readOnlyHint` e `destructiveHint` pelo
método, nome igual ao comando e a mesma validação, credencial e envio
(SPEC-004).

## Critérios de aceitação

### Abrir e registrar

- **SPEC-007-01** — Uma spec `swagger: "2.0"` abre sem erro em `list`,
  `show` e `call --dry-run`, em JSON e em YAML, por arquivo e por URL, e é
  registrada por `api add`.
- **SPEC-007-02** — `api add`, `api list` e `api show` de uma spec 2.0
  mostram a versão `swagger 2.0`, o título, a versão da API e o número de
  operações; nunca a versão de uma forma convertida (ex.: `3.0.3`).
- **SPEC-007-03** — `list` de uma spec 2.0 mostra todas as operações de
  `paths` (GET, PUT, POST, DELETE, OPTIONS, HEAD e PATCH), com o mesmo
  `operationId`, ou `"METHOD /path"` quando ausente.
- **SPEC-007-04** — `swagger` com valor diferente de `2.0` (ex.: `1.2`) e
  `openapi: 3.2.0` seguem recusados, com a versão encontrada na mensagem.
  SPEC-001-05 passa a aceitar 2.0 (emenda na aprovação).
- **SPEC-007-05** — Spec 2.0 inutilizável (`host` com esquema ou caminho,
  dois parâmetros `in: body`, `body` e `formData` na mesma operação) é
  recusada com mensagem que nomeia o problema e, quando há, a operação;
  sem stack trace e sem criar nem alterar registro.
- **SPEC-007-06** — Desvios de validação de uma spec 2.0 utilizável não
  impedem o registro e aparecem como avisos (SPEC-001-32).

### Endereço base

- **SPEC-007-07** — Sem `--server`, a base de uma spec 2.0 com `host` é
  esquema + `host` + `basePath`, com o esquema da decisão 2; sem `host`, é
  a origem da URL de onde a spec foi lida + `basePath`; lida de arquivo,
  sem `host` e sem `--server`, o registro e o `call` são recusados.
- **SPEC-007-08** — `call --dry-run` de uma API 2.0 com `basePath: /api/v1`
  mostra a URL base + `/api/v1` + caminho da operação; sem `basePath`, a
  URL não ganha prefixo.
- **SPEC-007-09** — Spec 2.0 cujo `schemes` só tem `ws` ou `wss`, sem
  `--server`, é recusada como spec sem base; `ws` e `wss` nunca viram
  base.
- **SPEC-007-10** — `schemes` declarado numa operação não muda a URL dela.
- **SPEC-007-11** — `api refresh` que muda `host`, porta ou esquema da base
  de uma API 2.0 pede confirmação (SPEC-001-22) e, confirmado, apaga a
  credencial presa à origem antiga (SPEC-003).

### Referências

- **SPEC-007-12** — `$ref` locais para `#/definitions`, `#/parameters`
  (inclusive `in: body` e `in: formData`) e `#/responses` são resolvidas;
  `show` não mostra tipo vazio para nenhuma delas.
- **SPEC-007-13** — `$ref` externo numa spec 2.0 segue SPEC-001-24 e 29:
  fora da origem é recusado com a referência na mensagem, também no uso
  direto por caminho ou URL.
- **SPEC-007-14** — Uma spec 2.0 dividida em arquivos (schema, parâmetro
  e resposta em arquivo à parte, na mesma pasta) tem o mesmo `list`, o
  mesmo `show` de cada operação e o mesmo `call --dry-run` que a mesma
  spec num arquivo só.
- **SPEC-007-15** — Registrada a spec do critério 14, apagar os arquivos
  referenciados não muda `list`, `show`, `call --dry-run` nem a tool pelo
  nome, e o uso pelo nome não lê disco nem rede além do registro.

### Parâmetros e corpo

- **SPEC-007-16** — Comandos gerados, flags, apelidos e nomes de tool de
  uma spec 2.0 seguem a SPEC-002 e a SPEC-004 sem regra própria.
- **SPEC-007-17** — Parâmetros de path, query e header de uma spec 2.0
  têm tipo, `enum`, `default` e limites (`minimum`, `maxLength`,
  `pattern`...) validados antes do envio, também em `--dry-run`, como na
  SPEC-002.
- **SPEC-007-18** — O parâmetro `in: body` é o corpo: flags de campo, `-f`,
  `--input` e a entrada `body` da tool, validado contra o schema dele.
  _Emenda (issue #129, 2027-01-01): no corpo JSON com schema `string`
  binário, o valor é validado como string JSON (SPEC-028). Só esclarece.
  (Autorizado pelo Ian em 2027-01-01, issue #129.)_
- **SPEC-007-19** — O formato do corpo vem do `consumes` da operação,
  senão do global; sem nenhum, o corpo vai como `application/json`.
  `consumes` só com formatos não JSON e sem arquivo segue a regra de
  recusa da SPEC-002-32.
  _Emenda (issue #80, 2026-12-30): `formData` sem arquivo vai como urlencoded
  (SPEC-017-34 a 36, 61). SPEC-007-24 não muda. (Autorizado pelo Ian em
  2026-12-30, issue #80.)_
  _Emenda (issue #117, 2026-12-30): o `consumes` de operação `formData` só
  conta com os tipos de formulário; JSON, XML e curinga são ignorados, e sem
  nenhum tipo de formulário vale como ausente; `consumes: []` na operação
  limpa o global (SPEC-021). (Autorizado pelo Ian em 2026-12-30, issue #117.)_
  _Emenda (issue #124, 2026-12-31): `consumes: []` na operação `in: body`
  também limpa o global: vale a regra de "sem nenhum", `application/json`
  (SPEC-024-01 a 03). (Autorizado pelo Ian em 2026-12-31, issue #124.)_
- **SPEC-007-20** — Lista em query, header ou path vai pelo
  `collectionFormat`: `csv` (também quando ausente) `a,b`; `ssv` `a b`;
  `tsv` com tabulação; `pipes` `a|b`; `multi` o parâmetro repetido (só em
  query). Comando gerado, `call` e tool enviam a mesma URL.
  Na 3.x, em query e header, `-p` repetido no `call` também leva todos os
  valores quando a lista é declarada por `allOf`, `anyOf` ou `oneOf`, com o
  separador do `style` quando `explode` é `false` (issue #10).
  _Emenda (SPEC-018, 2026-12-30): em query, a vírgula de `csv` vai literal e
  a do dado `%2C`; `ssv` usa `%20`, `tsv` `%09` e `pipes` `%7C` (como antes)
  (SPEC-018-35)._
  _Emenda (SPEC-019, 2026-12-30): `allowEmptyValue` de parâmetro
  `in: query` vale como na 3.x (SPEC-019-22); o de `formData` fica com a
  SPEC-017._
- **SPEC-007-21** — Campo com `x-nullable: true` aceita `null`; sem ele,
  `null` é recusado na validação.
- **SPEC-007-22** — A resposta é tratada pelo `produces` da operação,
  senão o global, senão como JSON; uma operação sem `produces` numa spec
  com `produces` global não JSON não é tratada como JSON.
  _Emenda (issue #124, 2026-12-31): `produces: []` na operação limpa o
  global, também com resposta `$ref` para `#/responses`: a resposta é
  tratada como JSON (SPEC-024-07 a 09). (Autorizado pelo Ian em 2026-12-31, issue #124.)_
  _Emenda (issue #126, 2027-01-01): o `produces` da operação com itens
  vale também para a resposta `$ref` para `#/responses`, como para a mesma
  resposta inline (SPEC-027-01 a 08). (Autorizado pelo Ian em 2027-01-01, issue #126.)_

### Upload

- **SPEC-007-23** — Operação com `formData` de `type: file` é upload
  multipart com todos os critérios da SPEC-006 (flag de caminho, `-f
  campo=@caminho`, caminho na tool, `--upload-dir`, tetos, tempo,
  redirect, `--dry-run`, sigilo do conteúdo).
- **SPEC-007-24** — O critério 23 vale com `consumes` só multipart, com
  `consumes` ausente (operação e global) e com `consumes` multipart e
  `application/x-www-form-urlencoded` juntos.
  _Emenda (issue #117, 2026-12-30): vale também com JSON no `consumes` ao lado
  de multipart (SPEC-021-02 a 04). (Autorizado pelo Ian em 2026-12-30,
  issue #117.)_
- **SPEC-007-25** — Campos `formData` sem arquivo da mesma operação são
  partes de texto, validados antes de abrir arquivo, como na SPEC-006-17;
  `formData` de arquivo obrigatório ausente é recusado sem enviar.
- **SPEC-007-26** — Lista em `formData` com `collectionFormat: multi` vai
  uma parte por item; com `csv` (ou ausente), `ssv`, `tsv` ou `pipes`, uma
  parte só com os valores juntados pelo separador.
- **SPEC-007-27** — Operação `formData` sem nenhum campo de arquivo segue a
  decisão 3.
  _Emenda (issue #80, 2026-12-30): `formData` sem arquivo vai como urlencoded
  (SPEC-017-34 a 36, 61). (Autorizado pelo Ian em 2026-12-30, issue #80.)_
  _Emenda (issue #117, 2026-12-30): `formData` sem arquivo vai como formulário
  também com JSON no `consumes` (SPEC-021-01, 02). (Autorizado pelo Ian em
  2026-12-30, issue #117.)_
- **SPEC-007-28** — Corpo `in: body` com `consumes` não JSON (ex.:
  `application/octet-stream`) e schema `string` binário ou `type: file` é
  corpo inteiro arquivo, pela SPEC-006 (`--input`, tool, tetos).
  _Emenda (issue #124, 2026-12-31): não vale com `consumes: []` na operação:
  o corpo sai JSON (SPEC-024-03). (Autorizado pelo Ian em 2026-12-31, issue #124.)_

### Login e credencial

- **SPEC-007-29** — Cada entrada de `securityDefinitions` é um esquema do
  login com o mesmo nome; `api login --scheme <nome>` escolhe entre
  vários, e `api status` mostra o nome.
- **SPEC-007-30** — `apiKey` em header vai no header declarado com o valor
  puro; `oauth2`, com qualquer fluxo (`implicit`, `password`,
  `application`, `accessCode`), vai em `Authorization: Bearer`; `basic` e
  `apiKey` em query são recusados no login com a mesma mensagem da 3.x.
- **SPEC-007-31** — `security` global, `security` da operação e
  `security: []` decidem o envio como na SPEC-003; spec sem
  `securityDefinitions` usa `bearer`.
- **SPEC-007-32** — Origem presa, `http` só em loopback, variável
  `GH_OPENAPI_TOKEN_<NOME>`, token do `gh`, redirect e máscara no
  `--dry-run` valem para APIs 2.0 sem exceção; nenhum valor de credencial
  aparece em saída, erro ou aviso.

### Paginação e MCP

- **SPEC-007-33** — Operação GET cuja resposta de sucesso declara o header
  `Link` em `headers`, ou tem schema com `next` e a lista de itens, é
  `Paginável: sim` e `--paginate` e a entrada `paginate` da tool funcionam
  pela SPEC-005.
- **SPEC-007-34** — `gh openapi mcp <api 2.0>` serve uma tool por
  operação, com anotações pelo método (SPEC-004); a chamada passa pela
  mesma validação, credencial e envio do comando gerado.
- **SPEC-007-35** — Para os mesmos valores, comando gerado, `call` e tool
  enviam requisições equivalentes (método, URL, headers e corpo; no
  multipart, as mesmas partes) numa fixture 2.0 com corpo JSON, upload
  `formData` e lista em query.

### API real

- **SPEC-007-36** — Um teste de ponta a ponta no CI, contra a API 2.0 da
  decisão 1, registra a API pela URL da spec dela, faz login pela entrada
  padrão e, pelo comando gerado, pelo `call` e pela tool, cria, lista com
  `--paginate`, envia um arquivo `formData` e apaga o que criou.
  _Emendado em 2026-12-08 (E2): o Gitea não declara o header `Link`, então
  lista sem `--paginate`; a paginação 2.0 é provada por fixtures._
- **SPEC-007-37** — O log desse teste não contém o token de teste nem o
  conteúdo dos arquivos enviados.

### Itens 3.x das limitações (emenda de 2026-12-08, pergunta 1 do plano)

- **SPEC-007-40** — Duas referências externas cujo nome internalizado
  seria o mesmo (entre si ou com um componente da raiz) ficam as duas na
  spec registrada; nenhuma operação muda de schema.
- **SPEC-007-41** — Spec 3.x com `servers` só relativo, usada direto por
  URL, tem a mesma base que teria registrada pela mesma URL.
- **SPEC-007-42** — `$ref` externo cuja leitura é redirecionada (na mesma
  origem) para outra pasta é recusado com a referência e o destino; para
  a mesma pasta é aceito.
- **SPEC-007-43** — _Retirado pelo dono em 2026-12-08 (E1)._ A biblioteca não
  distingue `default: ""` de default ausente: os dois contam como ausente.
- **SPEC-007-44** — Um item de `servers` com variável sem default não
  impede o uso de outro item utilizável; sem nenhum utilizável, a
  mensagem nomeia a variável.
  _Emenda (issue #93, 2026-12-29): variável sem default é utilizável quando
  recebe valor por `--server-var` (SPEC-011-05). (Autorizado pelo Ian em 2026-12-29, issue #93.)_
- **SPEC-007-45** — Item de `servers` que não vira URL válida depois das
  variáveis (ex.: `:{port}` com default `abc`) dá erro que nomeia o item
  quando é o único; nunca vira silenciosamente a origem.
  _Emenda (issue #65): vale também para o item que a CLI recusaria como
  `servers` de operação (SPEC-001-44 e 47): esquema diferente de `http` e
  `https` (`ftp://x.example/api`, ou `localhost:8080/api`, em que `localhost`
  é lido como esquema), relativo sem `/` inicial (`api.example.com/v1`) e
  item com query ou fragmento. Ele é pulado quando há outro utilizável; sem
  nenhum, o erro nomeia o item, diz o motivo e pede `--server`. Seguem iguais:
  `url: ""` vale `/`, `//host` é resolvido contra a origem, relativo com `/`
  e `--server`, que vence tudo. No 2.0, `basePath` sem `/` inicial
  (`api/v1`) vale a partir da raiz, como `/api/v1`. (Autorizado pelo Ian em
  2026-12-21, issue #65.)_

### Compatibilidade

- **SPEC-007-38** — Specs 3.0 e 3.1 mantêm os critérios das SPEC-001 a
  006, e os testes existentes passam, salvo o que confere a recusa do 2.0
  (SPEC-001-05), ajustado.
- **SPEC-007-39** — Nenhuma dependência nova: `go.mod` e `go.sum` sem
  diff contra a `main`.

## Fora de escopo

- Swagger 1.x e OpenAPI 3.2.
- Exportar a spec convertida para 3.x ou gravar arquivo convertido.
- `schemes` por operação mudando a URL (critério 10).
- `ws` e `wss`.
- Extensões de fornecedor que mudam comportamento (ex.: `x-ms-pageable`,
  `x-ms-parameterized-host` do Azure, `x-nullable` fora de schema).
- Resposta binária (`type: file` em resposta) salva em arquivo: segue como
  hoje, com o teto de 10 MiB (como na SPEC-006).
- `application/x-www-form-urlencoded`, salvo o que a decisão 3 incluir.
  _Emenda (issue #80, 2026-12-30): `formData` sem arquivo vai como urlencoded
  (SPEC-017-34 a 36, 61). (Autorizado pelo Ian em 2026-12-30, issue #80.)_
- Corpo XML (`consumes`/`produces` só `application/xml`): recusado como
  outro formato não JSON (SPEC-002-32).
  _Emenda (issue #117, 2026-12-30): vale para `in: body`; em `formData`, o XML
  do `consumes` é ignorado e o corpo sai como formulário (SPEC-021-05).
  (Autorizado pelo Ian em 2026-12-30, issue #117.)_
  _Emenda (issue #124, 2026-12-31): com `consumes: []` na operação
  `in: body`, o corpo sai JSON, não é recusado (SPEC-024-01). (Autorizado pelo Ian em 2026-12-31, issue #124.)_
- Login pelo navegador (fatia 8).

## Questões em aberto

Nenhuma. As três dúvidas do rascunho foram decididas em 2026-12-08 (ver
"Decisões do dono").

## Decisões do dono

Decididas pelo Ian em 2026-12-08, todas como recomendado (opção A de
cada uma):

1. **API 2.0 real do teste de ponta a ponta (A).** Gitea descartável no CI
   do GitHub, com versão fixada (2.0, anexo de release por `formData` de
   arquivo, token em header). Nada sobe no homelab. Descartadas:
   Petstore v2 (demo) e só fixtures com teste manual no Gitea do
   homelab.
2. **Esquema da base (A).** Com `host`: `https` se estiver em `schemes`,
   senão `http`; sem `schemes`, o esquema da URL de onde a spec foi lida;
   spec lida de arquivo, sem `schemes`, usa `https`. Descartadas: o
   primeiro listado (põe `http` na frente em `[http, https]`) e pedir
   `--server` quando há os dois.
3. **`formData` sem arquivo (A).** O envio seria
   `application/x-www-form-urlencoded`, que segue recusado como na 3.x
   (decisão 6 da SPEC-006), com o comando e a ajuda dizendo o motivo.
   Descartadas: aceitar urlencoded só no 2.0 ou em toda versão.
   _Emenda (issue #80, 2026-12-30): `formData` sem arquivo vai como urlencoded
   (SPEC-017-34 a 36, 61); a SPEC-017 muda esta decisão. (Autorizado pelo Ian
   em 2026-12-30, issue #80.)_

## Notas de estado

**Implementação (`implementador`, 2026-12-08).** Decisões do plano pelo
Ian no mesmo dia: D1 A (`api refresh` pede confirmação ao trocar esquema,
host ou porta, em toda versão), pergunta 1 A (critérios 40 a 45 acima) e
pergunta 2 A (manual contra fixtures locais; API real só no e2e do CI).

Exercitado por teste unitário (`make vet test build`, `go test -race
./...`, `-count=20` nos testes de mensagem e nome): 01 a 35, 38 a 42, 44 e
45, com `httptest`, chaveiro mock e cliente MCP em memória. `go.mod` e
`go.sum` sem diff contra a `main` (39); `GOOS=windows` e `darwin`
compilam.

Retrabalho 1 (`implementador`, 2026-12-08): `call -p` repetido em
parâmetro de lista acumula os itens (escalar segue com o último), e o
`call` entra na equivalência de `multi` (20, 35); 2.0 que não lê mostra o
erro de leitura do 2.0; `formData` não herda `consumes` global sem tipo de
formulário; a junção de externos percorre `additionalProperties` e headers
de resposta, e `$ref` local dentro de `additionalProperties` resolve.

Não exercitado ou parcial:

- **43 bloqueado.** `openapi3.ServerVariable.Default` (kin-openapi
  v0.153.0) é `string`: `default: ""` e default ausente chegam iguais, e o
  `Validate` da biblioteca trata `""` como ausente. Cumprir 43 faria uma
  variável sem default virar texto vazio, contra 44. Volta ao dono: ler o
  YAML cru para saber se a chave existe, ou retirar 43.
- **36 e 37 (Gitea `gitea/gitea:28.4.0`) só no CI do PR**, que ainda não
  rodou: `scripts/gitea-ci.sh`, o serviço no `ci.yml` e
  `TestSwagger2NoGitea` estão prontos e passam no `go vet -tags e2e`. A
  sonda temporária (T01) saiu no retrabalho 1; o que ela registraria foi
  lido da spec da tag na fonte do Gitea. Os comandos do teste foram conferidos com
  `--dry-run` contra a spec da tag lida da fonte do Gitea.
- **Paginação no Gitea (33 no e2e, parte de 36) parada:** a spec da tag
  não declara `Link` em `headers` em nenhuma resposta, então `GET
  /user/repos` não é `Paginável` pela SPEC-005. Pela regra do plano, a
  decisão vai ao dono; o e2e lista sem `--paginate`.
- Manual do `testador-real` (T14) não feito.

### Rascunho e plano

Rascunho de 2026-12-08 (`produto`); aprovada pelo Ian no mesmo dia (ver
"Decisões do dono"). Na aprovação, esta spec emendou SPEC-001-05 (nota de
emenda no critério): Swagger 2.0 passa a ser aceito.

**Itens da fatia 7 nas limitações (texto lido pelo `planejador`,
2026-12-08).** O texto da issue não é o que o rascunho supôs (ver "Não
verificado" abaixo): são seis defeitos da leitura 3.x, não o endereço
base do 2.0. Colisão de nome em `InternalizeRefs` que perde schema
externo sem erro; `servers` relativo que funciona pelo nome e falha no uso
direto por URL; `$ref` externo redirecionado que resolve os relativos
contra a URL antiga; em `servers`, `default: ""` recusado como ausente,
variável sem default no segundo item que aborta mesmo com o primeiro
utilizável e `:{port}` com default inválido que cai calado na origem.
Nenhum critério acima os cobre; o plano propõe os critérios e leva a
inclusão ao dono (pergunta 1 do plano).

Lido: `CLAUDE.md`, `README.md`,
`docs/specs/README.md`, SPEC-001 (spec e trechos do plano), SPEC-003
(envio), SPEC-006, `internal/spec/spec.go`, e na `kin-openapi` v0.153.0 o
pacote `openapi2` (só tipos e leitura) e o `openapi2conv` inteiro.

**O que a biblioteca já cobre (leitura do código, sem rodar).**
`openapi2conv.ToV3WithLoader` converte o documento 2.0 em 3.0.3:

- `host` + `basePath` + `schemes` viram um `servers` por esquema, na
  ordem de `schemes`; sem `schemes`, `https`; sem `host`, `servers`
  relativo com o `basePath`; `host` com `/` é erro.
- `in: body` vira `requestBody` com o `consumes` da operação ou global;
  `formData` vira um corpo objeto, `type: file` vira `string`
  `format: binary`; dois `body`, ou `body` com `formData`, é erro;
  `body`/`formData` do path item vão para cada operação.
- `#/definitions`, `#/parameters` (inclusive `body` e `formData`
  reutilizados) e `#/responses` viram `components`.
- `securityDefinitions`: `basic` vira `http basic`, `apiKey` mantém
  `in`/`name`, `oauth2` vira o fluxo equivalente (fluxo desconhecido é
  erro); `security` global e por operação copiados.
- `collectionFormat` em query: `csv`, `ssv`, `pipes`, `multi`;
  `x-nullable`, `discriminator` e headers de resposta convertidos.
- Usa o `Loader` passado para resolver referências, então a política de
  origem do `ReadFromURIFunc` atual pode valer.

**O que ela não cobre** (cada item tem critério acima):

- Sem `consumes`, o corpo vira `*/*`; para `formData` com arquivo, isso
  cai na regra de `*/*` da SPEC-006 (objeto vira JSON), não multipart
  (critério 24).
- Sem `schemes`, usa `https`, não o esquema de onde a spec foi lida; com
  vários, a ordem da lista (critério 7, decisão 2).
- `collectionFormat` ausente vira o padrão da 3.x (parâmetro repetido),
  não `csv`; `tsv` não tem equivalente; `collectionFormat` em `formData`,
  header e path é ignorado (critérios 20 e 26).
- Resposta sem `produces` na operação usa `application/json`, ignorando o
  `produces` global (critério 22).
- `schemes` por operação é ignorado (é o comportamento pedido, critério
  10).
- `$ref` externo é resolvido depois da conversão, como objeto 3.x: um
  parâmetro ou resposta 2.0 em arquivo externo não é convertido, e um
  schema externo com `discriminator` em texto ou `type: file` pode falhar
  ou ficar errado. Não testado; o critério 14 cobre.
- O pacote `openapi2` não tem `Loader` próprio nem validação: avisos de
  validação viriam do documento convertido e podem citar nomes 3.x
  (`components`, `requestBody`); o critério 6 só exige que não impeçam o
  uso.
- O documento convertido diz `openapi: 3.0.3`; o critério 2 exige mostrar
  `swagger 2.0`.

Não verificado:

- O texto dos itens "servers" e "InternalizeRefs" da fatia 7 nas
  limitações (issue não lida, sem acesso ao GitHub). Interpretei como o
  endereço base vindo de `host`/`basePath`/`schemes` (critérios 7 a 11) e
  o instantâneo com `$ref` externo (critérios 14 e 15). Se o item diz
  outra coisa (ex.: `servers` de operação na 3.x, ou nomes que o
  `InternalizeRefs` gera), a sessão principal deve trazer o texto.
- Nenhuma conversão rodou (sem `Bash`): tudo acima vem da leitura do
  código da v0.153.0.
- Gitea e Petstore v2 (decisão 1): `securityDefinitions`, `basePath`,
  `consumes` do anexo e se a listagem declara `Link` em `headers` não
  foram conferidos; a paginação do e2e (36) pode não ser detectável pela
  spec do Gitea.
- Specs de referência: confirmei só a versão de cada uma (nenhuma 2.0).

**2026-12-08, estado: implementada.** E1 e E2 decididos pelo dono (acima).
Manual (T14) contra fixtures em loopback com cliente MCP real: roteiro passou.
Não exercitado: API 2.0 real fora do Gitea do CI, HTTPS de fato, upload pela
tool contra servidor real, `csv`/`ssv`/`tsv` em `formData`. Fica um aviso
repetido no `api refresh` quando há credencial.

