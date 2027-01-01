---
spec: SPEC-021
criado_em: 2026-12-30
atualizado_em: 2026-12-30
---

# Plano — SPEC-021

Aprovado pelo Ian em 2026-12-30, com as recomendações (seção "Decidido pelo
Ian em 2026-12-30" no fim). Ordem de merge do lote: SPEC-020, SPEC-022,
SPEC-021.

A spec foi aprovada em 2026-12-30 (decisões 1 a 5);
este plano não reabre nenhuma delas. As decisões que o plano leva ao dono
estão em "Decisões pendentes", no fim. Base: `main` em 3e5468d.

## Abordagem

A regra fica num lugar só: `fixBody` (`internal/spec/swagger2.go`), que já
monta o conteúdo do corpo de toda operação 2.0 a partir do `consumes`. Numa
operação `formData`, o conteúdo passa a ter **só** os tipos de formulário que
contam. Ajuda, `show`, catálogo, schema da tool e `Prepare` leem esse
conteúdo por `spec.Format`, então o formato do envio, o texto e a tool mudam
juntos, sem regra nova nesses pacotes. A única regra nova fora de `fixBody` é
a recusa da decisão 4, em `Prepare` (`internal/invoke/invoke.go`), por onde
passam o comando gerado, o `call`, a tool e o `--dry-run`.

### `fixBody`: quais tipos contam

`form` já é calculado (algum parâmetro efetivo `in: formData`, inline, de
`#/parameters` ou do path item, por `effective2`). `formType` já tira os
parâmetros do media type e compara com igualdade, então curinga
(`*/*`, `multipart/*`, `application/*`) nunca é tipo de formulário (decisão
3). Para operação `formData`:

1. `op2.Consumes` não nulo e vazio (`consumes: []`): nenhum tipo; vale o
   padrão, e o global é ignorado (decisão 2).
2. `op2.Consumes` com ao menos um tipo de formulário: só esses tipos, como
   declarados (com os parâmetros).
3. `op2.Consumes` nulo, ou com itens mas sem tipo de formulário (JSON, XML,
   curinga): só os tipos de formulário do global (decisões 1 e 3).
4. Nenhum tipo pelos passos acima: o padrão de hoje (`multipart/form-data`
   com campo de arquivo, `application/x-www-form-urlencoded` sem).

O ramo de `in: body` não muda: `len(op2.Consumes) == 0` herda o global como
hoje (SPEC-021-12). Uma função pequena (`formTypes(list) []string`, filtro por
`formType`) evita repetir o laço.

`fixBody` também marca a operação `formData`: na cópia `v` do corpo, com mapa
de extensões **novo** (a cópia rasa de hoje compartilha o mapa com o corpo de
`#/parameters`), uma chave de tipo Go próprio, como `swagger2Mark` e
`collection` (um YAML nunca a produz). Ela só serve à recusa abaixo.

### `consumes: []` no instantâneo

`openapi2.Operation.UnmarshalJSON` (`kin-openapi` v0.154.0) lê o YAML pelo
JSON (`yamlconv`), e `[]` vira fatia vazia não nula: a distinção entre
ausente e `[]` existe na primeira leitura (lido no código, não executado; T01
confere). Mas `Operation.MarshalJSON` só escreve `consumes` com itens
(`operation.go`, linhas 59 a 61), e `fromSwagger2` regrava o instantâneo por
`json.Marshal(doc2)` quando `bundle` juntou referências externas. Numa API
registrada com `$ref` externo, `consumes: []` some do instantâneo e, na
abertura seguinte, a operação herda o global: SPEC-021-18 falharia só nesse
caso.

Correção proposta (decisão pendente 3): antes do `json.Marshal` de
`fromSwagger2`, para cada operação com `Consumes` não nulo e vazio, pôr
`Extensions["consumes"] = []any{}` e tirar a chave logo depois. O
`MarshalJSON` copia as extensões primeiro e só sobrescreve `consumes` quando
há itens; o `UnmarshalJSON` tira `consumes` das extensões e devolve a fatia
vazia. T01 escreve o teste antes; se ele já passar, a correção não entra.

### Recusa do arquivo sem multipart (decisão 4)

Hoje, sem multipart no conteúdo, `spec.MultipartSchema` é nil, então
`spec.FileFields` é nil: o catálogo não marca o campo como arquivo, a CLI dá
a ele flag de texto (`-f campo=@caminho` fica texto, `multipartFiles` em
`cmd/generated.go`), e a tool não o põe em `in.files` (o corpo urlencoded é
montado por `formBody`, `internal/mcpserver/schema.go`). Ou seja, nessa
operação um "arquivo indicado" só chega a `Prepare` como valor no campo
`type: file` (convertido em `string` `format: binary`) do corpo urlencoded.

Por isso a regra é: em `Prepare`, no ramo `f.Form != ""`, **antes** de
`planForm`, se a operação tem a marca de `formData` e o corpo informado é um
objeto com valor não `null` em campo de arquivo do schema urlencoded
(`spec.FileField`), a chamada é recusada sem requisição:

```
<campo>: the file field requires multipart/form-data, which this operation does not accept; nothing was sent
```

Vale igual para a flag do campo, `-f`, `--input`, `call` e o `body` da tool,
e em `--dry-run` (que não chega a montar a requisição). Sem valor no campo,
segue `planForm` e sai urlencoded com os campos de texto (decisão 5). A
função que lista os campos de arquivo da operação marcada fica em
`internal/spec/swagger2.go`, junto da marca, para não tocar
`internal/spec/form.go` nem `internal/invoke/form.go` (SPEC-022).

Sem a marca (3.x, ou 2.0 `in: body` com `consumes` urlencoded), nada muda:
SPEC-021-12 e 14.

**Alcance da recusa (decisão pendente 6).** A marca vale para toda operação
`formData`, então a recusa também pega a operação cujo `consumes` já era só
`[application/x-www-form-urlencoded]` (op ou global) com campo `type: file`.
Hoje, ali, o valor do campo vai como texto urlencoded (inferido da leitura:
nem `internal/invoke/form.go` nem `internal/spec/form.go` tratam campo
binário; não executado). "Arquivo sem multipart" da spec ("formatos aceitos
... não incluem multipart"; "o arquivo nunca vai urlencoded") pede a recusa
aí também; SPEC-021-13 ("só tipos de formulário ... byte a byte o mesmo")
pede o contrário. **Este plano assume a recusa em toda operação `formData`
sem multipart**; SPEC-021-13 vale para as chamadas sem valor no campo de
arquivo. Com a outra leitura, a marca só é posta quando `fixBody` tirou
algum tipo do `consumes`.

### O que sai do lugar sem código novo

- **Formato do envio.** Com só tipos de formulário no conteúdo, `Format` dá
  `JSON == ""`. `Prepare` escolhe multipart quando há multipart (com ou sem
  arquivo, porque `f.JSON == ""`), senão urlencoded: são SPEC-017-34, 39, 40 e
  SPEC-006/SPEC-007-23, 24, como a spec pede.
- **`Content-Type` (SPEC-021-06).** Conferido no código: `formPlan.apply`
  (`internal/invoke/form.go`) envia `cleanType(f.Form)`, que passa a chave do
  conteúdo por `mime.ParseMediaType`/`FormatMediaType` e mantém os parâmetros
  (`; charset=utf-8`). Como `fixBody` grava o `consumes` como declarado, a
  chave leva o parâmetro. Hoje só há teste disso em 3.x
  (`cmd/form_test.go:83`, `internal/invoke/form_test.go:252`); o 2.0 ganha o
  seu. O padrão é a constante sem parâmetro. Multipart: o `boundary` gerado
  em `internal/invoke/upload.go`, sem os parâmetros declarados.
- **Ajuda, `show`, tool (SPEC-021-09).** Leem `Body.MediaType` e
  `Format.All` do catálogo, que agora só têm os tipos de formulário.
- **Senha, `collectionFormat`, `allowEmptyValue`, validação (10, 11).** Vêm
  do tipo do corpo (`BodyForm` ou `BodyMultipart`) e de `fixBody` (marca de
  lista, inalterada): nada muda nesses caminhos.

## Artefatos

| Arquivo | Ação | Papel |
|---|---|---|
| `internal/spec/swagger2.go` | alterar | `fixBody` (tipos que contam, marca `formData`), `formTypes`, função dos campos de arquivo da operação marcada; `fromSwagger2` (`consumes: []` no instantâneo, se T01 pedir) |
| `internal/invoke/invoke.go` | alterar | `Prepare`, ramo `f.Form`: recusa da decisão 4 |
| `internal/spec/swagger2_test.go` | alterar | `TestSwagger2FormDataConsumesGlobal`, linha do global `[application/json, multipart/form-data]`: `/arq` e `/txt` passam a `multipart/form-data`; `/json` não muda |
| `testdata/swagger2-consumes.yaml` | criar | casos com `consumes` na operação, sem global |
| `testdata/swagger2-consumes-split/` | criar | mesma ideia com `$ref` externo e `consumes: []` (instantâneo) |
| `internal/spec/formdata_consumes_test.go` | criar | conteúdo por caso; `[]`; instantâneo |
| `internal/invoke/formdata_consumes_test.go` | criar | `Prepare`: formato, `Content-Type`, corpo, recusa |
| `cmd/formdata_consumes_test.go` | criar | paridade comando gerado, `call`, `--dry-run`; ajuda e `show`; senha |
| `internal/mcpserver/formdata_consumes_test.go` | criar | tool: requisição, descrição e schema, senha, recusa |
| `docs/swagger2.md`, `docs/swagger2.pt-BR.md` | alterar | regra do `consumes` em `formData` |
| `docs/upload.md`, `docs/upload.pt-BR.md` | alterar | JSON + multipart: no `formData` 2.0 nunca JSON |
| specs de "Emendas" | alterar | emendas aprovadas |
| `docs/specs/README.md` | alterar | índice (feito com este plano, `aprovada`/`ausente`) |

Nenhum arquivo de `internal/mcpserver`, `internal/catalog`, `internal/credential`
ou `cmd` (fora de teste novo) muda. `go.mod` e `go.sum` não mudam.

### Fixtures

- `testdata/swagger2-consumes.yaml`: sem `consumes` global. Uma operação por
  linha de SPEC-021-01 a 05, 07, 17, 18 e 19 com o `consumes` na operação,
  cada caso de "com arquivo" com o parâmetro `type: file` **opcional** (senão
  o "sem arquivo indicado" seria recusado por obrigatório); campos de texto
  `nome` (obrigatório), `tags` (`array`, `collectionFormat: pipes`), `vazio`
  (`allowEmptyValue: true`) e, nas operações de SPEC-021-01, 02 e 05,
  `password` **opcional** (obrigatório, a tool recusaria antes de ler os
  argumentos e a paridade de 08 não rodaria; os valores da paridade não
  informam `password`). Uma operação com `consumes` só
  `[application/x-www-form-urlencoded]` e campo `type: file` opcional
  (decisão pendente 6).
  `formData` em três formas: inline, `$ref` de `#/parameters` e no path item.
  Uma operação `in: body` com `consumes` misto (12). Um caso com
  `; charset=utf-8` no urlencoded (06).
- Casos em global (01 a 04, 16, 18 com global, 19 com global): o teste
  escreve num diretório temporário a mesma lista de operações, com o
  `consumes` da operação trocado e o global variando, como já faz
  `TestSwagger2FormDataConsumesGlobal` (`writeSpec`). Na CLI e na tool, o
  arquivo temporário é registrado com `GH_CONFIG_DIR` temporário.
- `testdata/swagger2-consumes-split/`: `api.yaml` com `$ref` externo para
  `defs.yaml` e uma operação `formData` com `consumes: []` e global
  `[multipart/form-data]`.

## Cobertura dos critérios

"Na rede" é o que um `httptest.Server` recebeu: método, URL, `Content-Type`
e corpo (multipart comparado por partes, com o `boundary` lido do header).
Testes de CLI e tool usam `GH_CONFIG_DIR` temporário e `keyring.MockInit`.

| Critério | Como é satisfeito | Como é verificado |
|---|---|---|
| SPEC-021-01 | `fixBody` passo 2 ou 3 tira o JSON; `Prepare` cai em urlencoded | conteúdo só urlencoded (op e global, as duas ordens); na rede `application/x-www-form-urlencoded` e corpo `nome=...` |
| SPEC-021-02 | idem; `Format` sem JSON vai multipart sem arquivo | conteúdo só multipart; na rede multipart só com partes de texto, igual ao da operação com `consumes` só multipart (comparação das partes) |
| SPEC-021-03 | idem | com arquivo indicado: multipart com a parte do arquivo; sem: só texto; nunca `application/json` (op e global) |
| SPEC-021-04 | conteúdo multipart + urlencoded | com e sem arquivo: multipart (SPEC-017-39, 40), op e global |
| SPEC-021-05 | passo 3 sem global de formulário, passo 4 | op `[application/json]` e op `[application/xml]`: sem arquivo urlencoded, com arquivo multipart; byte a byte igual à mesma operação sem `consumes` |
| SPEC-021-16 | passo 3 com global de formulário | op `[application/json]` com global `[multipart/form-data]` e com global `[application/x-www-form-urlencoded]`: conteúdo e rede iguais aos da operação sem `consumes` |
| SPEC-021-06 | `cleanType(f.Form)`; constante no padrão; `boundary` do `upload.go` | 2.0 com `application/x-www-form-urlencoded; charset=utf-8`: header com `; charset=utf-8`; padrão sem parâmetro; multipart com `consumes` `multipart/form-data; charset=utf-8`: header `multipart/form-data; boundary=...` sem `charset` |
| SPEC-021-07 | passo 2 antes do global | op `[application/x-www-form-urlencoded]` com global `[application/json, multipart/form-data]`: urlencoded na rede |
| SPEC-021-17 | marca `formData` + recusa em `Prepare` | op e global `[application/json, application/x-www-form-urlencoded]`, campo de arquivo opcional com valor: comando gerado (flag do campo), `call` (`-f arquivo=@x`), `--dry-run` e tool: erro com `multipart/form-data` e `nothing was sent`, contador do `httptest` em 0, nenhum corpo com o valor; sem valor: urlencoded só com `nome`; o mesmo com `consumes` só urlencoded (decisão pendente 6) |
| SPEC-021-18 | passo 1 | `consumes: []` com global `[multipart/form-data]`: sem arquivo urlencoded, com arquivo multipart; global `[application/x-www-form-urlencoded]` com arquivo: multipart, sem a recusa de 17; também pela fixture `split` registrada e reaberta (instantâneo) |
| SPEC-021-19 | `formType` não aceita curinga; passos 3 e 4 | op `[*/*]`, `[application/json, */*]`, `[multipart/*]` sem global: urlencoded sem arquivo, multipart com; mesma op com global de formulário: como 16; global só `[*/*]` sem op: padrão |
| SPEC-021-08 | um caminho só (`Prepare`) | para cada caso de 01 a 05, 16, 18 e 19: comando gerado, `call`, tool e a saída do `--dry-run` dão o mesmo método, URL, `Content-Type` (sem o `boundary`) e corpo (multipart por partes) |
| SPEC-021-09 | catálogo lê o conteúdo filtrado | nos mesmos casos: `--help`, `show` e a tool (descrição e `inputSchema.properties.body.description`, ver decisão pendente 4) sem `application/json` nem curinga e com o tipo enviado |
| SPEC-021-10 | `BodyForm`/`BodyMultipart` como hoje | casos 01 e 05 sem arquivo com `password`: fora do schema da tool, `***` no `--dry-run`; `tags` `pipes` dá `tags=a%7Cb`; `vazio=""` aceito, `nome=""` recusado citando `allowEmptyValue`; caso 02 com `password`: parte de texto como no multipart de hoje |
| SPEC-021-11 | `planForm`/`planMultipart` como hoje | `nome` ausente e `tags` fora do tipo: recusa sem requisição, também em `--dry-run`, mensagem com o campo |
| SPEC-021-12 | ramo `in: body` intacto | caracterização (T02) antes da mudança: conteúdo e rede de `in: body` com op, global, JSON, formulário e misto; iguais depois |
| SPEC-021-13 | filtro é identidade nesses casos | caracterização (T02): corpo e headers byte a byte de `consumes` só formulário (op e global), sem `consumes` e global só JSON, em `swagger2-form.yaml` e `swagger2.yaml`; iguais depois. Pela leitura da decisão pendente 6, a caracterização de urlencoded só com valor em campo de arquivo registra o texto enviado hoje e passa a esperar a recusa |
| SPEC-021-14 | `fixBody` só roda em 2.0; marca só em 2.0 | testes de SPEC-017-38 de hoje sem mudança; mais um 3.0 e um 3.1 com JSON + urlencoded e campo binário com valor: JSON, sem a recusa de 17 |
| SPEC-021-15 | só a linha 627 do teste muda | `make vet test`; `git diff main -- go.mod go.sum` vazio; diff dos testes existentes restrito a `TestSwagger2FormDataConsumesGlobal` |

## Testes existentes afetados

Lidos os `consumes` de `testdata/` e dos testes: só
`TestSwagger2FormDataConsumesGlobal` (`internal/spec/swagger2_test.go:627`)
confere JSON em operação `formData`. `testdata/swagger2.yaml`,
`swagger2.json`, `swagger2-form.yaml`, `swagger2-split*` e
`exemplos-swagger2.yaml` não têm global e, em `formData`, só `consumes` de
formulário; os `consumes` JSON/XML de lá são de `in: body`. Não executado:
pode haver outro teste que dependa disso por caminho que a busca por
`consumes` não acha.

## O que roda no CI e o que fica sem verificação

- **CI do PR** (`.github/workflows/ci.yml`): `go vet ./...`, `go test` de
  todos os pacotes com cobertura, `go test -race` em `./internal/oauth/...`,
  `./internal/keystore` e `./cmd`, e o e2e com Mealie (3.1) e Gitea (2.0).
  Localmente: só `make vet test`; nada de docker nem `make e2e`.
- **e2e:** o Mealie é 3.1 (fora do alcance desta spec). O Gitea tem um caso
  real de `consumes` misto em `formData`: o anexo de release
  (`consumes [multipart/form-data, application/octet-stream]`, campo
  `attachment` `type: file`; lido em `docs/specs/SPEC-007-swagger-2/tasks.md`,
  não na spec do Gitea). O filtro tira o `octet-stream`; o envio continua
  multipart (hoje `Format` já devolve antes de olhar arquivo inteiro), mas
  `Format.All`, a ajuda e o `show` dessa operação deixam de citar
  `application/octet-stream`. `e2e/swagger2_gitea_test.go` (linhas 181 a 191)
  envia o anexo pelo comando gerado, `call` e tool: é o sinal a observar no
  CI.
- **Sem verificação:** API real com JSON e formulário no `consumes` de
  `formData` (a spec também não identificou uma); se servidores aceitam o
  `Content-Type` urlencoded com `charset`; clientes MCP reais com a tool
  mudada.
- **Não lido:** o código da ajuda e do `show` (que eles seguem o conteúdo do
  catálogo é inferido); como o `call` trata `-f campo=@x` sem multipart além
  de `fileFields` (o valor seguiria como texto); `effective2`.
- **Conferido no código, não executado:** o urlencoded de hoje já leva o
  `; charset` declarado (`formPlan.apply` e `cleanType`); a tool só recebe
  arquivo em `formData` quando o conteúdo tem multipart (`multipartBody` e
  `bodyFiles`, com `--upload-dir`); sem multipart, o campo é texto. A leitura
  de `consumes: []` como fatia vazia e a perda no instantâneo regravado.

## Emendas (aplicadas na implementação)

No formato
`_Emenda (issue #117, 2026-12-30): ... (Autorizado pelo Ian em 2026-12-30, issue #117.)_`.

Pedidas pela spec:

- SPEC-002-32 (formData com `consumes` só XML sai como formulário).
- SPEC-006, decisões 4 e 5.
- SPEC-007-19, 24, 27.
- SPEC-017-34, 37, 38, 40.
- `docs/swagger2.md` e `docs/swagger2.pt-BR.md` (o item "`formData` does not
  inherit a global `consumes`..." e o resumo do topo).

Achadas por este plano (aprovação junto com o plano):

- SPEC-006-34 (`*/*` e `application/*` decididos pelo schema): não vale para
  `consumes` de `formData` 2.0, pelo mesmo motivo da decisão 5.
- SPEC-007, "Fora de escopo", item "Corpo XML": vale para `in: body`; em
  `formData`, o XML do `consumes` é ignorado (SPEC-021-05).
- SPEC-017-42 ("no 2.0 sem `consumes`, `application/x-www-form-urlencoded`"):
  também quando o `consumes` não tem tipo de formulário que conte, ou é `[]`.
- `docs/upload.md` e `docs/upload.pt-BR.md`, linha 67 ("accepts JSON and
  multipart (NetBox) goes JSON without a file"): no `formData` do Swagger 2.0
  nunca vai JSON.

`CHANGELOG.md` fica para o release.

## Conflitos prováveis com SPEC-020 e SPEC-022

- `internal/invoke/form.go` e `internal/spec/form.go`: SPEC-022 mexe em
  `planForm` e `FormSecretProps`. Este plano não toca esses arquivos (recusa
  em `invoke.go`, helpers em `swagger2.go`). Se SPEC-022 mudar `Prepare` em
  `invoke.go`, o conflito é no ramo `f.Form`.
- `internal/mcpserver/schema.go` (SPEC-022) e `server.go` (SPEC-020): só
  ganham um teste novo em arquivo próprio; nenhum helper de teste existente é
  alterado. Mudança de texto de descrição da tool na SPEC-020/022 pode quebrar
  as asserções de SPEC-021-09: elas conferem só ausência de
  `application/json`/curinga e presença do tipo enviado.
- `docs/specs/README.md` (índice) e `docs/specs/SPEC-017-form-urlencoded/spec.md`
  (emendas): as três specs podem emendar a SPEC-017 e todas atualizam o
  índice. Quem junta depois refaz em cima da `main`.
- `docs/servidor-mcp*.md` e `docs/comandos-gerados*.md`: este plano não os
  muda; SPEC-020/022 provavelmente sim.

## Conformidade com o briefing

- Uma fonte (`fixBody`) e uma regra (`Prepare`) para CLI e MCP; validação
  antes do envio, sem atalho.
- Sem dependência nova: `kin-openapi` e biblioteca padrão.
- Não toca credencial nem destino; nenhum token em teste (chaveiro mock).
- Docs com par `.pt-BR.md`; spec e plano em português.

## Alternativas descartadas

- Escolher o formato em `Prepare` (pular JSON quando é 2.0 `formData`):
  ajuda, `show` e tool continuariam citando JSON; duas regras em vez de uma.
- Marcar o campo de arquivo como arquivo também no urlencoded (catálogo,
  `multipartFiles`, `in.files` da tool): a tool passaria a dizer
  "multipart/form-data body" numa operação que não aceita multipart, e
  tocaria `schema.go` e `server.go` (SPEC-020 e 022) só para recusar depois.
- Detectar `formData` pela versão da spec, sem marca: recusaria valor em
  campo binário de `in: body` urlencoded do 2.0, contra SPEC-021-12.

## Riscos

- **`consumes: []` no instantâneo regravado** (acima). Sinal: o teste da
  fixture `split` reaberta sai multipart em vez de urlencoded.
- **`[]` lido como nil** por outro caminho de leitura (ex.: JSON v2 com tag
  `omitempty`). Sinal: T01 falha; volta à sessão principal, porque a decisão
  2 deixaria de ser implementável sem ler o documento cru.
- **Campo de arquivo obrigatório sem multipart** (decisão pendente 2): a
  operação fica inutilizável (recusada sem o arquivo por obrigatório, com ele
  pela decisão 4).
- **API que aceitava JSON apesar da spec** passa a receber formulário
  (Compatibilidade da spec). Sem sinal no teste; só uso real.
- **Mapa de extensões compartilhado** entre o corpo de `#/parameters` e a
  operação: marcar sem copiar marcaria outras operações. Sinal: o teste do
  `$ref` de `#/parameters` usado por operação `formData` e por `in: body`.

## Decidido pelo Ian em 2026-12-30

Todas as recomendações abaixo foram aceitas (a 6 emenda SPEC-021-13).

Para o Ian, junto da aprovação do plano:

1. **"Arquivo indicado" no urlencoded sem multipart.** Na operação de
   SPEC-021-17, o campo `type: file` hoje é flag de texto na CLI e
   propriedade de texto na tool. **Recomendação:** qualquer valor não `null`
   nesse campo conta como arquivo indicado e é recusado (pela flag, `-f`,
   `--input`, `call` e tool), sem mudar catálogo nem schema da tool. A outra
   opção é marcar o campo como arquivo em todas as interfaces (ver
   "Alternativas descartadas").
2. **Campo de arquivo obrigatório sem multipart.** **Recomendação:** manter a
   validação (sem o arquivo: recusa por obrigatório; com ele: decisão 4) e
   dizer no guia `swagger2` que a operação não é utilizável. A outra opção é
   ignorar o `required` do campo de arquivo nesse caso.
3. **`consumes: []` perdido no instantâneo de spec com `$ref` externo.**
   **Recomendação:** corrigir em `fromSwagger2` como descrito, se T01
   confirmar a perda. A outra opção é registrar como limitação em
   `docs/swagger2*` e no "Não verificado" da spec.
4. **SPEC-021-09 na tool, multipart só de texto.** A descrição da tool não
   tem linha de formato para multipart sem campo de arquivo (só a
   `description` do `body` no `inputSchema`: "multipart/form-data body, text
   fields only."). **Recomendação:** contar a descrição do `body` como parte
   da descrição da tool, sem mudar `server.go` (SPEC-020). A outra opção é
   acrescentar a linha em `description()`.
5. **Emendas achadas pelo plano** (SPEC-006-34, "Fora de escopo" da SPEC-007,
   SPEC-017-42, `docs/upload*`). **Recomendação:** aplicar junto com as
   pedidas pela spec.
6. **Recusa do arquivo também em `consumes` só urlencoded.** A spec se
   contradiz ("Arquivo sem multipart" contra SPEC-021-13; ver "Alcance da
   recusa"). **Recomendação:** recusar em toda operação `formData` sem
   multipart (o caminho do arquivo nunca é o dado que a API quer) e emendar
   SPEC-021-13 para "sem valor em campo de arquivo"; acrescentar o caso à
   "Compatibilidade" da spec. A outra opção é recusar só quando o filtro tirou
   tipo do `consumes`, mantendo hoje o texto no urlencoded só de formulário.
   Muda comportamento: decidir antes de T06.
