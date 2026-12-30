---
spec: SPEC-017
criado_em: 2026-12-30
atualizado_em: 2026-12-30
---

# Plano — SPEC-017

Status: aprovado pelo Ian em 2026-12-30, com as recomendações de D1 a D4 e
as escolhas do plano (ver "Decidido pelo Ian em 2026-12-30", no fim).
Implementado no ramo `feat/80-form-urlencoded` (ver "Implementação").

**Pré-requisito:** a branch da SPEC-017 sai da `main` depois do merge da
SPEC-018 (#94) e da SPEC-019 (#97), nessa ordem (decisão 9 da spec). O plano
diz abaixo o que a 017 reusa de cada uma ("Reuso da SPEC-018 e da SPEC-019").
Os planos dessas duas não existiam quando este foi escrito: o reuso está
descrito por comportamento, e os nomes de função são os da implementação que
for para a `main`.

**Revisão obrigatória do `seguranca`** no PR (campo de senha, credencial,
máscara do `--dry-run`, entrada de tool). O `especialista-openapi` revisa a
serialização (T06) contra a OAS 3.0, a 3.1.1 e o Swagger 2.0.

## Abordagem

O corpo urlencoded segue o caminho já usado pelo multipart sem arquivo
(SPEC-006): a pessoa e o agente informam um **objeto JSON**, que é validado
como corpo JSON numa cópia da operação, e só depois da validação vira o texto
`nome=valor&...` enviado. Tudo isso fica em `invoke.Prepare`, chamado pelo
comando gerado, pelo `call` e pela tool. Assim as três interfaces enviam os
mesmos bytes (SPEC-017-09) e a validação dá a mesma mensagem do JSON
(SPEC-017-10).

A regra de campo de senha fica num só lugar (`internal/spec`) e é usada pelo
catálogo (ajuda), por `invoke` (máscara do `--dry-run` e dos erros) e por
`mcpserver` (campo fora da tool, recusa da chamada).

Nenhuma dependência nova: `net/url` (`QueryEscape`), `encoding/json`
(`Decoder` com `UseNumber` e `Token`), `strings`, `sort`.

| Parte | Sabe | Não sabe |
|---|---|---|
| `internal/spec` | se o corpo aceita urlencoded, se o schema é objeto, qual campo é de senha | rede, terminal, MCP |
| `internal/catalog` | `BodyForm`, campos do corpo urlencoded com flag, marca de senha | rede, envio |
| `internal/invoke` | escolher o formato, normalizar, validar, serializar pelo `encoding`, `Content-Type`, corpo mascarado do `--dry-run`, erros sem o valor da senha | terminal, flags, MCP |
| `internal/mcpserver` | `body` campo a campo sem os campos de senha, descrição, recusa da chamada com senha | terminal, flags |
| `cmd` | ajuda, `show`, `--dry-run` com o corpo mascarado, uso do `call` | regra de formato e de serialização |

### 1. Formato (`internal/spec/upload.go`, `internal/spec/form.go`)

- `BodyFormat` ganha `Form string`: o primeiro media type (alfabético) cuja
  base é `application/x-www-form-urlencoded`, como declarado, com os
  parâmetros (`; charset=utf-8`). Preenchido sempre que existe, qualquer que
  seja o schema.
- `FormObject(s *openapi3.SchemaRef) (ok bool, typ string)`: schema ausente,
  `type: object`, ou sem `type` com `properties` (inclusive depois de `$ref`,
  já resolvido pelo loader) é objeto. Composição sem `type` (`allOf` de
  objetos) conta como objeto quando todas as partes são objeto. O resto
  devolve o tipo para a mensagem (`string`, `array`).
- `File` continua calculado como hoje (urlencoded nunca é arquivo).
- **Precedência em `Prepare`** (a mesma em `catalog.body`):
  1. multipart, quando há arquivo de campo ou não há JSON (como hoje);
  2. JSON (SPEC-017-38);
  3. arquivo inteiro (como hoje; ver D1);
  4. urlencoded (SPEC-017-01, 41);
  5. recusa (`UnsupportedBodyError`), com a exceção de hoje de GET e DELETE.

  Multipart e urlencoded juntos, sem arquivo, continuam multipart só com os
  campos de texto (passo 1, SPEC-017-40, decisão 2).
- Urlencoded com schema que não é objeto: `UnsupportedBodyError` ganha
  `Reason`, e a mensagem fica `the body of this operation is
  application/x-www-form-urlencoded and its schema is not an object
  (string); nothing was sent` (SPEC-017-02). O catálogo marca a operação como
  `BodyUnsupported`, com o mesmo motivo na ajuda.

### 2. Campo de senha (`internal/spec/form.go`)

```go
// Secret diz se o campo de primeiro nível do corpo urlencoded é de senha
// (SPEC-017-62): format password, ou nome password/client_secret sem caixa.
func Secret(name string, s *openapi3.SchemaRef) bool
// SecretName vale só pelo nome (para chave que não é campo do schema).
func SecretName(name string) bool
```

- `format: password` é lido no schema do campo sem o `null` de
  `anyOf`/`oneOf` (`withoutNull`, já existe). `passwd` e `secret` não contam.
- Vale só para campos de primeiro nível do corpo urlencoded (ver D4). Corpo
  JSON e multipart não mudam.

### 3. Catálogo (`internal/catalog/catalog.go`)

- `BodyForm = "form"`. `body()` usa a precedência acima; `MediaType` é o
  `Form` declarado e `Schema` o schema dele.
- `fields()` passa a valer para `BodyForm`, com as mesmas regras de nome,
  tipo, ajuda e colisão do JSON (SPEC-017-05). Campo de senha também ganha
  flag (a spec decidiu flag ou `-f`; ver Riscos).
- `Field` ganha `Secret bool`.

### 4. Plano do corpo urlencoded (`internal/invoke/form.go`)

`planForm(doc, op, f, in)`, chamado por `Prepare` no passo 4 da precedência:

1. **Entrada.** `in.Body` precisa ser objeto JSON. Outro texto (inclusive
   `a=1&b=2`) dá `the body is application/x-www-form-urlencoded: pass the
   fields as a JSON object; nothing was sent` (SPEC-017-07). `--input` com
   `-f` segue recusado onde já é hoje (`buildBody`, `genFlags.body`).
2. **Normalização antes de validar.** O objeto é lido em ordem
   (`json.Decoder`, `UseNumber`; os valores seguem `json.RawMessage`, com os
   dígitos como vieram, SPEC-017-12). Campo com lista vazia ou objeto vazio é
   tirado (conta como não informado; obrigatório falha como ausente,
   SPEC-017-26). `null` **fica** para a validação (SPEC-017-27). Nome
   repetido no objeto de primeiro nível: vale o último, como no corpo JSON
   (`json.Unmarshal`), para a validação ver o mesmo objeto (SPEC-017-10).
   `-H Content-Type` é recusado como no multipart (`-H Content-Type does not
   apply to application/x-www-form-urlencoded: the extension sends the
   declared media type; nothing was sent`): a cópia validada só tem
   `application/json`, e o header enviado é o declarado (SPEC-017-42).
   Escolha do plano; ver "Escolhas do plano".
3. **Validação.** Cópia da operação (`bodyOnly`) cujo `requestBody` é o
   schema do urlencoded sob `application/json`, como em `planMultipart`. O
   corpo validado é o objeto normalizado. O `jsonBody` de `validate` é esse
   schema: o erro de união discriminada (SPEC-015), o filtro de `readOnly` e
   os avisos de `pattern` e de `discriminator` saem iguais aos do JSON
   (SPEC-017-10). Sem objeto informado, a requisição vai sem corpo, e corpo
   obrigatório é recusado pela validação, como no multipart.
4. **Swagger 2.0, `allowEmptyValue`** (SPEC-017-61). Só quando
   `spec.Version(doc) == "swagger 2.0"`: campo com string vazia cujo schema
   não tem `AllowEmptyValue` (a `openapi2conv` v0.154.0 copia o
   `allowEmptyValue` do `formData` para o schema do campo; conferido na
   fonte, `openapi2_conv.go:355`) vira `Problem{In: "body", Name: campo,
   Reason: "empty value is not allowed (allowEmptyValue is not true)"}`. Na
   3.x, não há conferência (SPEC-017-26).
5. **Serialização** (seção 5), depois da validação. Erro de forma (estilo
   inválido, aninhamento, colisão, `deepObject` com escalar) é
   `ValidationError` com `In: "body"` e `Name` = campo, para o rótulo de cada
   interface (`--flag`, `field x (-f x=...)`, `body/x`) sair como hoje.
6. **Requisição.** `Content-Type` = `cleanType(Form)` com os parâmetros
   (SPEC-017-42); no 2.0 sem `consumes`, o `fixBody` já declara
   `application/x-www-form-urlencoded`. Corpo, `ContentLength` e
   `GetBody` como no upload. O estado da chamada ganha `form bool`, `shown
   []byte` (o corpo mascarado) e `secrets []string` (os valores de senha
   informados, não vazios).
7. **Envio.** Nada muda em `send`: tempo de 30 s, teto de resposta, regras de
   credencial, origem presa e redirect são os do JSON (SPEC-017-43). O
   `withFile` fica falso, então as regras de upload não entram.

### 5. Serialização (`internal/invoke/form.go`)

Campos em ordem de nome (bytes), um ou mais pares por campo; itens de lista e
propriedades de objeto na ordem informada (SPEC-017-24). `null` de primeiro
nível não gera par (SPEC-017-27). Escalar: string como texto; número com os
dígitos do `json.Number`; booleano `true`/`false`.

Para cada campo, a forma vem do `encoding[campo]` (só se o nome é propriedade
do schema, SPEC-017-22) e da versão da spec:

| Situação | Forma |
|---|---|
| `encoding` com `contentType` JSON (`application/json` ou `+json`) e sem `style`, `explode` e `allowReserved` | um par, valor = texto JSON compacto (SPEC-017-29) |
| 3.1, sem `encoding` (ou `encoding` sem `style`, `explode`, `allowReserved` e `contentType`), valor objeto | um par com o texto JSON, também aninhado (SPEC-017-14, 57) |
| 2.0 (documento marcado) e lista | `collectionFormat` do campo (`spec.FieldCollection`): `csv` vírgula literal, `ssv` `%20`, `tsv` `%09`, `pipes` `%7C`, `multi` repetido (SPEC-017-35) |
| demais | `style` (padrão `form`) e `explode` (padrão `true` em `form`, `false` em `spaceDelimited`/`pipeDelimited`, `true` em `deepObject`) |

Por estilo, com nome `n`:

- `form`, explode: escalar `n=v`; lista `n=a&n=b`; objeto `k1=v1&k2=v2`
  (SPEC-017-14 na 3.0, 15).
- `form`, sem explode: `n=a,b`; objeto `n=k1,v1,k2,v2` (16).
- `spaceDelimited`/`pipeDelimited` sem explode: separador `%20` ou `%7C`
  (17, 18); com explode, lista como `form` com explode, escalar `n=v` (19;
  objeto: ver D2).
- `deepObject`: `n%5Bk%5D=v`, aninhado `n%5Ba%5D%5Bb%5D=1` (20, 58). Escalar
  e lista no topo, lista em qualquer nível e `explode: false` declarado são
  recusados com campo e estilo (20, 58, 59). Nome de propriedade com `[` ou
  `]` **não** é recusado: vai codificado (SPEC-017-31; diferente da
  SPEC-018-33).
- `style` fora de `form`, `spaceDelimited`, `pipeDelimited` e `deepObject`
  (`simple`, `label`, `matrix`, nome inexistente) é recusado quando o campo é
  informado, com campo e estilo (21). Não informado, não bloqueia (como
  SPEC-018-09).
- Aninhamento (28): lista de objetos e lista de listas sempre recusadas
  (salvo contentType JSON, 29); objeto com propriedade objeto ou lista
  recusado na 3.0, ou com `style` `form`/`spaceDelimited`/`pipeDelimited`
  declarado. `null` dentro de lista ou de objeto: ver D3.
- Colisão (25): em `form` com explode, nome gerado por propriedade igual ao
  de outro campo **informado**, ou ao de propriedade de outro objeto
  explodido na mesma chamada, é recusado com o nome repetido. Diferente da
  SPEC-018-27, que olha os parâmetros declarados.
- Lista vazia e objeto vazio já saíram na normalização. String vazia dá
  `n=` (26), salvo a recusa do 2.0 (seção 4, passo 4).

**Codificação de caracteres.**

- Nome do campo e de propriedade: `url.QueryEscape` (espaço `+`, não ASCII em
  UTF-8 por porcentagem; SPEC-017-32, 56).
- Dado sem `allowReserved`: `url.QueryEscape` (SPEC-017-30). O separador
  ativo dentro do dado sai codificado: vírgula `%2C` em `form` sem explode,
  `%7C`, `%5B`, `%5D` (31). Os separadores literais são só `=`, `&` e a
  vírgula de `form` sem explode.
- Dado com `allowReserved: true` no `encoding` do campo: a regra da SPEC-019
  com **espaço `+`** em vez de `%20`. Reservados literais, menos `&`, `#`,
  `+`, `[` e `]`; `%XX` válido passa; `%` solto vira `%25` (33, 55). A
  vírgula do dado em `form` sem explode segue `%2C`, e a separadora fica
  literal (60). Nome sempre pela regra sem `allowReserved` (56).
- Corpo mascarado (`shown`): o mesmo texto, com o valor de cada campo de
  senha trocado por `***` (literal, sem codificar).

### 6. Reuso da SPEC-018 e da SPEC-019

O que a 017 usa delas, e o que muda no corpo:

| Peça | Vem de | Na query | No corpo urlencoded |
|---|---|---|---|
| Leitura de objeto JSON em ordem, com aninhamento e `json.Number` | SPEC-018 | sim | sim |
| Montagem por estilo e explode (`form`, `spaceDelimited`, `pipeDelimited`, `deepObject`, aninhado em `deepObject`) | SPEC-018 | sim | sim, com o escape do dado trocável |
| Separadores (`,` literal, `%20`, `%7C`, `%5B`/`%5D`) e separador do dado codificado | SPEC-018-32, 019-09 | sim | iguais |
| Espaço no dado | — | `%20` | **`+`** (SPEC-017-30) |
| Regra de `allowReserved` (reservados, `%XX`, `%25`) | SPEC-019 | sim | igual, com espaço `+` |
| Nome de propriedade com `[`/`]` em `deepObject` | SPEC-018-33 | recusado | **codificado e enviado** (017-31) |
| Colisão em `form` com explode | SPEC-018-27 a 30 | parâmetro declarado | **campo informado** (017-25) |
| `null` em propriedade | SPEC-018-25 | recusado | D3 |
| Objeto 3.1 sem `encoding` como JSON; `contentType` JSON; `allowEmptyValue` do 2.0 | — | não | só na 017 |

Contrato que a T06 precisa da implementação delas na `main`:

1. Uma montagem por estilo que receba o escape do dado e o do nome como
   parâmetro (ou um modo "corpo"), sem embutir o `%20` do espaço.
2. A recusa de nome com colchetes (018-33), a colisão com parâmetros
   declarados (018-27 a 30) e a de `null` (018-25) fora do núcleo comum, na
   camada da query.
3. Erros de forma devolvidos como motivo sem o valor informado (o chamador
   põe o nome do campo ou do parâmetro).
4. O escape de `allowReserved` com o espaço e o conjunto "sempre codificado"
   como parâmetro (a vírgula de `form` sem explode entra nesse conjunto).

Se a `main` não expuser isso, a T06 faz o menor ajuste que parametriza, sem
mudar a query: os testes da 018 e da 019 seguem verdes, sem mudança (porta
da T06). Se o ajuste mudar a query, a tarefa para e volta à sessão principal.

### 7. Campo de senha nas interfaces

**CLI.** Informado por flag ou `-f`, como os demais (SPEC-017-46).

- `--dry-run` imprime `invoke.Shown(req)` no lugar do corpo quando existe
  (`password=***`). As linhas de header seguem a máscara de hoje.
- Erros, em duas camadas, no caminho urlencoded de `Prepare`:
  1. **Problema de campo de senha:** o `Reason` nunca vem do texto da
     biblioteca. Ausente (`missing property`) fica como está, porque não tem
     valor. Qualquer outro vira um texto fixo montado do schema do campo
     (tipo e restrições declaradas, pelo mesmo resumo da ajuda):
     `the value does not match the schema (password field, value hidden):
     string, maxLength 64`.
  2. **`scrub` no resto:** cada `Reason` e `Warning` de `ValidationError`, e
     o texto de qualquer outro erro do caminho urlencoded, tem o valor de
     cada senha informada trocado por `***`, na forma crua (texto do
     `RawMessage`, também para senha que não é string) e na forma escapada
     em JSON (`json.Marshal`, sem as aspas). Os erros de forma (estilo,
     aninhamento, colisão) já são montados sem valor. A troca vale para
     qualquer tamanho de senha: uma senha curta pode deixar outra mensagem
     com `***` no meio, e a segurança vence a leitura.

  Os testes usam um sentinela com `"`, `\`, espaço e `ç`, e um caso de senha
  numérica.
- `genFlags.body`: o erro de `FieldValue` de campo de senha sai sem o valor
  (`--password: not of type integer`).

**Tool MCP.**

- `buildInput` para `BodyForm` monta `body` campo a campo a partir de
  `e.Fields`, como `multipartBody`: campo comum é `c.convert(f.Schema)`;
  campo de senha fica de fora, também do `required`. Converter o schema
  inteiro levaria o campo para `$defs` quando o corpo é `$ref` de componente
  (comum em FastAPI; a T01 confirma o do Mealie); campo a campo falha
  fechado. Schema sem `properties` vira `{"type":"object"}`. Os exemplos de
  corpo inteiro (SPEC-013, `MediaExamples`) não entram no `body` da tool
  urlencoded, porque podem trazer a chave de senha; os exemplos de cada
  campo seguem pelo `c.convert` (escolha do plano).
- `description` ganha a linha `Body application/x-www-form-urlencoded: give
  the fields as an object; sent form-encoded.` e, com campo de senha,
  `Field password is a password: it is not a tool input; only the CLI sends
  it (gh openapi <api> <comando>).` Com senha obrigatória: `This operation
  only runs on the CLI: ...` (SPEC-017-47, 48).
- `handler`: com campo de senha obrigatório, toda chamada é recusada antes de
  ler os argumentos, com o comando gerado (`gh openapi <api> <palavras>`) e
  `nothing was sent` (48). Senão, chave de `body` que é campo de senha ou
  cujo nome passa em `SecretName` é recusada sem eco do valor:
  `body/password: password fields are not tool inputs; only the CLI sends
  them; nothing was sent` (47). Sem campo de senha, a tool segue o caminho do
  JSON (`arguments` repassa os bytes de `body`).

### 8. Ajuda, `show` e descrição

- `commandHelp`: `BodyForm` entra no `case` do JSON, com o cabeçalho
  `Body (application/x-www-form-urlencoded[, required]):`. Campo de senha
  leva `password: masked in --dry-run; not a tool input`. Operação JSON +
  urlencoded ganha `Also accepts application/x-www-form-urlencoded; JSON is
  sent.` (SPEC-017-38). "unsupported format" fica só para o que segue
  recusado.
- `show` (`bodyFormatLine`): `form-urlencoded (application/x-www-form-urlencoded)`;
  com JSON junto, `JSON (application/json); also accepts
  application/x-www-form-urlencoded`. Multipart com urlencoded: `multipart/form-data
  ...; also accepts application/x-www-form-urlencoded`.
- `cmd/cmd.go`: o uso do `call` (linha "application/x-www-form-urlencoded
  remains refused") e o texto do Swagger 2.0 (linha 41) mudam.

### 9. Ponta a ponta no CI (`e2e/form_test.go`)

`TestFormNoMealie`, contra o Mealie `v3.32.0` do CI:

- **Credencial do teste.** `scripts/mealie-ci.sh` já usa o usuário inicial
  público do Mealie. Ele passa a exportar `MEALIE_USER` e `MEALIE_PASSWORD`
  pelo `GITHUB_ENV`, cada um antes com `::add-mask::`. O teste lê das
  variáveis e nunca as loga.
- `redact` (`e2e/mealie_test.go`) passa a cobrir `MEALIE_PASSWORD` e aceita
  valores extras: o token obtido em tempo de execução entra no `redact` logo
  que é lido, antes de qualquer log.
- Passos: registra a API sem credencial; confere no catálogo que `POST
  /api/auth/token` é `BodyForm` e que o conjunto de operações JSON e
  multipart é o mesmo da sonda (T01) (SPEC-017-04); obtém o token pelo
  comando gerado e pelo `call` e usa cada um com `-H "Authorization: Bearer
  ..."` numa listagem que responde 200 (49); senha errada dá status >= 400;
  corpo sem o campo obrigatório é recusado com `nothing was sent`, e o
  schema da tool não tem `password` e a descrição diz que ele só vai pela CLI
  (50); nenhuma saída logada contém a senha nem os tokens, e o `verificador`
  lê o log do job (51).
- O CI não muda além do script: `make e2e` roda o diretório `e2e/`.

## Artefatos

| Arquivo | Ação | Papel |
|---|---|---|
| `internal/spec/upload.go` | alterar | `BodyFormat.Form` |
| `internal/spec/form.go` | criar | `FormObject`, `Secret`, `SecretName` |
| `internal/spec/form_test.go` | criar | Formato, objeto, senha |
| `internal/catalog/catalog.go` | alterar | `BodyForm`, precedência, `fields()` no urlencoded, `Field.Secret` |
| `internal/catalog/catalog_test.go`, `upload_test.go` | alterar | `POST /api/auth/token` e `POST /token` passam a `BodyForm` |
| `internal/invoke/invoke.go` | alterar | Precedência em `Prepare`; `UnsupportedBodyError.Reason`; estado `form`, `shown`, `secrets`; `scrub` |
| `internal/invoke/form.go` | criar | `planForm`, normalização, `allowEmptyValue` do 2.0, serialização, `Shown` |
| `internal/invoke/form_test.go` | criar | Tabela de serialização 3.0/3.1/2.0 com `httptest`, validação, sentinela de senha |
| `internal/invoke/invoke_test.go`, `swagger2_test.go`, `upload_test.go` | alterar | Casos de recusa de urlencoded (`getToken`, `enviarFormulario`, caso "urlencoded" com arquivo) viram envio ou outra recusa; a recusa por formato segue testada com `application/xml` |
| `internal/spec/upload_test.go` | alterar | `getToken` passa a ter `Form` |
| `cmd/generated_test.go` | alterar | `switch` por `Body.Kind` (~132 a 146) ganha `BodyForm`; recusa de "não JSON" (~472) conferida contra o media type da fixture `nj` |
| `internal/mcpserver/schema.go` | alterar | `formBody` campo a campo sem senha |
| `internal/mcpserver/server.go` | alterar | Descrição, recusa de senha obrigatória e de chave de senha |
| `internal/mcpserver/form_test.go` | criar | Schema da tool, descrição, recusas, contador do `httptest` |
| `cmd/generated.go` | alterar | Ajuda do `BodyForm`, marca de senha, erro de `FieldValue` sem valor |
| `cmd/call.go` | alterar | `--dry-run` com `invoke.Shown` |
| `cmd/show.go`, `cmd/cmd.go` | alterar | Linha `Corpo:`; uso do `call`; texto do 2.0 |
| `cmd/form_test.go` | criar | Gerado × `call` × tool, `--dry-run`, ajuda, `show`, sentinela |
| `cmd/swagger2_test.go`, `cmd/upload_test.go` | alterar | "unsupported format" do urlencoded vira o formato |
| `testdata/form-30.yaml`, `testdata/form-31.yaml` | criar | A mesma API em 3.0 e 3.1 (ver Fixtures) |
| `testdata/swagger2-form.yaml` | criar | `formData` sem arquivo: `consumes` ausente, só urlencoded, multipart + urlencoded; `collectionFormat`; `allowEmptyValue` |
| `testdata/upload.yaml` | alterar | Comentário de `/token` ("segue recusado") |
| `e2e/form_test.go` | criar | `TestFormNoMealie` |
| `e2e/mealie_test.go` | alterar | `redact` com `MEALIE_PASSWORD` e valores extras |
| `scripts/mealie-ci.sh` | alterar | Exporta `MEALIE_USER` e `MEALIE_PASSWORD` mascarados |
| `docs/limitacoes.md`, `swagger2.md`, `upload.md`, `comandos-gerados.md`, `servidor-mcp.md` e pares `.pt-BR.md` | alterar | Urlencoded suportado, campo de senha, `--input` com JSON para não pôr a senha na linha de comando |
| `docs/specs/SPEC-002`, `003`, `004`, `006`, `007`, `019` `/spec.md` | alterar | Emendas (T14) |

### Fixtures

`form-30.yaml` e `form-31.yaml` têm as mesmas operações (o implementador
pode gerar uma da outra no teste, com o mesmo conteúdo):

- `POST /cores`: campo `color` sem `encoding`, mais um campo por célula da
  tabela (`form`/explode true e false, `spaceDelimited`, `pipeDelimited`,
  `deepObject`, `deepObject` com `explode: false`, `style: matrix`, `style:
  inexistente`), cada um com schema `oneOf` escalar/lista/objeto o bastante
  para os três valores da spec; `meta` com `contentType: application/json`;
  `extra` com `contentType: text/plain`; `encoding` para nome que não é
  campo; `allowReserved: true` em escalar e em `form` sem explode.
- `POST /token`: `username` obrigatório, `password` opcional sem `format`
  (molde do Mealie), `client_secret`, `Password` e `passwd`; corpo `$ref` de
  componente; `; charset=utf-8` no media type.
- `POST /login`: `pin` com `format: password` obrigatório.
- `POST /misto-json`: JSON e urlencoded. `POST /misto-multipart`: multipart e
  urlencoded. `POST /xml`: urlencoded e `application/xml` com schema objeto.
  `POST /texto`: urlencoded com schema `string`. `POST /semschema`:
  urlencoded sem schema.
- `POST /validar`: `enum`, `integer`, `qtd` string, `maxLength`, `format:
  email` (mensagem do 2020-12 com valor), união discriminada, campo `readOnly`
  obrigatório, `nullable`/`type: [string, "null"]` obrigatório.
- `bearer` em `securitySchemes`, para os testes de credencial.

## Cobertura dos critérios

"Unit" = `go test ./...` (com `-race` em `invoke`, `mcpserver` e `cmd`);
"e2e" = `make e2e` contra o Mealie `v3.32.0` do CI. Servidores de teste são
`httptest` com contador de requisições e corpo gravado. Credenciais e
senhas são sentinelas (`SENHA-SENTINELA-<aleatório>`). Os 62 critérios
estão aqui, em ordem numérica.

| Critério | Como é satisfeito | Como é verificado |
|---|---|---|
| SPEC-017-01 | `Format.Form`, precedência, `planForm` | Unit (T03, T05, T10): `/token` (com `; charset`), `/semschema` e `/cores` enviados pelo gerado, `call` e tool; sem `UnsupportedBodyError` |
| SPEC-017-02 | `FormObject` + `UnsupportedBodyError.Reason` | Unit (T03, T05): `/texto` recusado com o formato e "not an object (string)", contador 0, nas três interfaces |
| SPEC-017-03 | Ajuda, `show`, descrição | Unit (T08, T09): os três textos com `application/x-www-form-urlencoded` e sem "unsupported format" |
| SPEC-017-04 | `catalog.body` | e2e (T12): `POST /api/auth/token` é `BodyForm`; conjuntos JSON e multipart iguais aos da sonda (T01) |
| SPEC-017-05 | `fields()` no `BodyForm` | Unit (T04, T08): flags com nome, tipo, enum na ajuda; colisão com parâmetro e com flag fixa como no JSON |
| SPEC-017-06 | `-f` como no JSON | Unit (T08): `-f tags='["a","b"]'`, `-f color='{"R":1}'`, `-f nome=texto` no gerado e no `call` |
| SPEC-017-07 | `planForm`, passo 1 | Unit (T05, T08): `--input` objeto envia; `a=1&b=2` e `[1]` recusados com a mensagem; `--input` + `-f` recusado |
| SPEC-017-08 | `formBody` | Unit (T09): schema da tool com os campos e tipos, sem senha; `body` em `required` quando o corpo é obrigatório |
| SPEC-017-09 | Tudo por `Prepare` | Unit (T10): `httptest` grava as três requisições com os mesmos valores; método, URL, headers e corpo iguais byte a byte |
| SPEC-017-10 | Validação sob `application/json` | Unit (T05, T10): para cada caso de `/validar`, a mesma lista de problemas do mesmo objeto como JSON (operação JSON gêmea na fixture), nas três interfaces e em `--dry-run` |
| SPEC-017-11 | Validação não reescreve; serialização dos dígitos | Unit (T05): `qtd=007` string enviado `qtd=007`; `007` em `integer` recusado como no JSON |
| SPEC-017-12 | `json.Number`/`RawMessage` | Unit (T06): `9007199254740993` em campo, item e propriedade, com os mesmos dígitos |
| SPEC-017-13 | Recusa antes de `Send` | Unit (T05, T10): todo caso de recusa com contador do `httptest` 0 |
| SPEC-017-14 | Tabela da seção 5 | Unit (T06): escalar, lista, objeto 3.0 explodido, objeto 3.1 em JSON |
| SPEC-017-15 | `form` explode declarado | Unit (T06): objeto `R=100&G=200&B=150` em 3.0 e 3.1 |
| SPEC-017-16 | `form` sem explode | Unit (T06): os três valores |
| SPEC-017-17 | `spaceDelimited` | Unit (T06): lista e objeto com `%20` |
| SPEC-017-18 | `pipeDelimited` | Unit (T06): lista e objeto com `%7C` |
| SPEC-017-19 | Explode em space/pipe | Unit (T06): lista repetida, escalar `color=blue`; objeto conforme D2 |
| SPEC-017-20 | `deepObject` | Unit (T06): objeto com colchetes codificados; escalar e lista recusados com campo e estilo |
| SPEC-017-21 | Recusa de estilo | Unit (T06, T10): `matrix`, `simple`, `label` e nome inexistente recusados nas três interfaces e em `--dry-run`; comando e tool existem |
| SPEC-017-22 | `encoding` só para propriedades | Unit (T06): corpo igual com e sem a entrada órfã, sem erro |
| SPEC-017-23 | Tabela em 3.0 e 3.1 | Unit (T06): um teste em tabela por célula de 14 a 20, 57 e 58, nas duas fixtures, conferindo o corpo recebido pelo `httptest` |
| SPEC-017-24 | Ordem por nome; ordem informada dentro | Unit (T06, T10): vários campos; objeto com propriedades fora de ordem alfabética; 20 execuções iguais; mesma ordem nas três interfaces |
| SPEC-017-25 | Colisão em `form` explodido | Unit (T06): objeto com `name` + campo `name` recusado com o nome; dois objetos com a mesma propriedade também |
| SPEC-017-26 | Normalização; `n=` | Unit (T05, T06): `""` dá `nome=`; `[]` e `{}` não vão; obrigatório com `[]` recusado como ausente |
| SPEC-017-27 | `null` validado e omitido | Unit (T05, T06): `null` aceito (inclusive obrigatório) não vai; `null` não aceito recusado |
| SPEC-017-28 | Recusa de aninhamento | Unit (T06): lista de objetos, lista de listas, objeto aninhado em 3.0 e com `style` declarado em 3.1, cada um recusado com o campo |
| SPEC-017-29 | `contentType` JSON | Unit (T06): `meta` objeto, lista e escalar viram um par JSON; `text/plain` cai no estilo |
| SPEC-017-30 | `url.QueryEscape` | Unit (T06): o escalar do critério dá exatamente o corpo do critério |
| SPEC-017-31 | Separador do dado codificado | Unit (T06): `a,b`/`c` em `form` sem explode, `a\|b`/`c` em `pipeDelimited`, propriedade `a]b` em `deepObject` |
| SPEC-017-32 | UTF-8 por porcentagem | Unit (T06): `ç` em valor, nome de campo e nome de propriedade |
| SPEC-017-33 | Escape com `allowReserved` | Unit (T06): os dois escalares do critério |
| SPEC-017-34 | `fixBody` + `Form` | Unit (T03, T10): `swagger2-form.yaml` com `consumes` ausente e só urlencoded enviado pelas três interfaces |
| SPEC-017-35 | `collectionFormat` | Unit (T06): `csv`, ausente, `ssv`, `tsv`, `pipes`, `multi` |
| SPEC-017-36 | Validação do schema convertido | Unit (T05): tipo, `enum`, limites recusados antes do envio; `default` não preenchido |
| SPEC-017-37 | Precedência (multipart com arquivo) | Unit (T11): fixtures 2.0 de hoje com `type: file` seguem multipart, também com `consumes` multipart + urlencoded e arquivo |
| SPEC-017-38 | JSON antes de urlencoded | Unit (T05, T08): `/misto-json` envia JSON por flag, `-f`, `--input` e tool; `show` e ajuda com os dois formatos e o enviado |
| SPEC-017-39 | Multipart com arquivo | Unit (T11): `/misto-multipart` com arquivo envia multipart |
| SPEC-017-40 | Multipart sem arquivo | Unit (T11): `/misto-multipart` e a operação 2.0 equivalente, sem arquivo, enviam multipart só com texto, nas três interfaces |
| SPEC-017-41 | Precedência (urlencoded antes da recusa) | Unit (T05): `/xml` envia urlencoded |
| SPEC-017-42 | `cleanType(Form)`; `-H Content-Type` recusado | Unit (T07): `; charset=utf-8` no header recebido; 2.0 sem `consumes` com `application/x-www-form-urlencoded`; `-H Content-Type` recusado sem envio |
| SPEC-017-43 | `send` sem mudança | Unit (T07): credencial só na origem presa; `--server` de outra origem sem credencial; redirect pela regra do JSON; prazo de 30 s; teto de resposta |
| SPEC-017-44 | `Shown` no `--dry-run` | Unit (T08): saída com método, URL, headers mascarados e o corpo exato, com `password=***`; contador 0 |
| SPEC-017-45 | `--dry-run` passa por `Prepare` | Unit (T08): os casos de recusa de 10, 20, 21, 25, 28, 59 e 61 falham igual com `--dry-run` |
| SPEC-017-46 | Flag/`-f`; `Shown`; motivo fixo do campo de senha; `scrub` | Unit (T05, T08, T10): sentinela (com `"`, `\`, espaço e `ç`) e senha numérica por flag e `-f` chegam ao `httptest`; `--dry-run`, erro de `maxLength`, de `format` e de `enum` do campo e avisos sem o valor, cru ou escapado |
| SPEC-017-47 | `formBody`; recusa da chave | Unit (T09): schema sem `password`, `client_secret`, `Password`; descrição com a frase; chamada com `password` ou `PASSWORD` recusada, contador 0, sem eco |
| SPEC-017-48 | Recusa de senha obrigatória | Unit (T09): `/login` em `tools/list`; toda chamada recusada com o comando gerado; `/token` (senha opcional) envia sem ela |
| SPEC-017-49 | `TestFormNoMealie` | e2e (T12) |
| SPEC-017-50 | Idem | e2e (T12) |
| SPEC-017-51 | `add-mask`, `redact` com valores extras | e2e (T12) + `verificador` lê o log do job (T16) |
| SPEC-017-52 | Mudança só onde a spec diz | Unit (T11): suíte inteira; só mudam os testes de recusa de urlencoded (listados no PR) |
| SPEC-017-53 | `api login` intocado | Unit (T11): `git diff` sem mudança em `cmd/auth.go`, `internal/keystore`, `internal/oauth`; testes de login passam |
| SPEC-017-54 | Sem dependência | Unit (T11): `git diff main -- go.mod go.sum` vazio |
| SPEC-017-55 | `%XX` e `%` solto | Unit (T06): `50%25 e 100%` dá `color=50%25+e+100%25`; não ASCII com `allowReserved` |
| SPEC-017-56 | Nome sem `allowReserved` | Unit (T06): nome com `:`/`ç` codificado com `allowReserved: true`; `allowReserved: false` igual a ausente |
| SPEC-017-57 | Objeto 3.1 sem `encoding` | Unit (T06): `{"a":{"b":1},"c":[1,2]}` num par JSON em 3.1; recusado em 3.0 |
| SPEC-017-58 | `deepObject` aninhado | Unit (T06): `color%5Ba%5D%5Bb%5D=1`; lista em qualquer nível recusada |
| SPEC-017-59 | `deepObject` com `explode: false` | Unit (T06): recusado com campo e estilo |
| SPEC-017-60 | `allowReserved` em `form` sem explode | Unit (T06): `a,b`/`c` dá `color=a%2Cb,c` |
| SPEC-017-61 | `allowEmptyValue` do 2.0 | Unit (T05): `""` aceito com `true`; recusado sem ele, com campo e `allowEmptyValue`; 3.x vale 26 |
| SPEC-017-62 | `spec.Secret` | Unit (T03): `format: password`, `password`, `client_secret`, `Password`, `CLIENT_SECRET` são senha; `passwd`, `secret` não |

### Lacunas conhecidas

- **`allowReserved: false` declarado é igual a ausente:** a `kin-openapi` guarda
  `AllowReserved bool`, sem distinguir. Para o critério 29 e para a regra do
  objeto 3.1, `allowReserved: false` não conta como "declarado".
- **Campo de senha dentro de `allOf` no topo do corpo:** `e.Fields` só lê as
  `properties` do topo (como no multipart). A recusa da chave pelo nome
  (`SecretName`) no handler cobre o envio; o schema da tool pode mostrar um
  campo `format: password` que só exista numa parte de `allOf`. Nenhuma spec
  de referência faz isso.
- **`-f` sem `=`:** a mensagem de `parsePairs` repete o item inteiro, antes de
  se saber qual campo é senha. Só acontece com o argumento malformado.
- **Senha na linha de comando:** flag e `-f` deixam a senha no histórico do
  shell e na lista de processos. A spec decidiu assim; a ajuda e o guia
  indicam `--input -` com o JSON pela entrada padrão.
- **NetBox e Stripe:** sem medição; só fixtures.

## Decisões técnicas para o Ian (D1 a D4)

**D1 — Urlencoded junto com corpo inteiro arquivo** (ex.: urlencoded e
`application/octet-stream` na mesma operação). A spec não cobre.
- A (recomendada): o arquivo inteiro continua vencendo, como hoje
  (SPEC-006 e SPEC-017-52 sem mudança). Sem caso real conhecido.
- B: urlencoded vence; muda o comportamento de hoje dessas operações.

**D2 — Objeto em `spaceDelimited` ou `pipeDelimited` com `explode: true`.**
SPEC-017-19 diz "o resultado de SPEC-017-14", que na 3.1 é o JSON num par e
na 3.0 o objeto explodido; a SPEC-018-07 recusa a mesma combinação na query.
- A (recomendada): objeto explodido (`R=100&G=200&B=150`) em 3.0 e 3.1. Com
  `style` declarado, o `contentType` padrão não vale (OAS 3.1.1), como no
  critério 15.
- B: recusar, como a SPEC-018-07.
- C: seguir a versão, como o critério 14 (JSON na 3.1).

**D3 — `null` em propriedade de objeto ou item de lista** (fora do JSON num
par). A spec é omissa; a SPEC-018-25 recusa; o multipart omite.
- A (recomendada): recusar antes do envio, com o campo e a propriedade ou o
  item, como a SPEC-018-25.
- B: omitir o par (como o multipart omite a parte).

**D4 — `password` aninhado** (ex.: campo `creds` objeto com `password`
dentro). A spec define campo de senha de primeiro nível. Fato que pesa: em
`form` com explode (3.0 sem `encoding`, ou `explode: true` declarado),
`{"creds":{"password":"x"}}` vai no fio como `password=x`, igual a um campo
de topo. Pela tool isso passaria, e no `--dry-run` sairia sem máscara.
- A (recomendada): propriedade de objeto **explodido** em `form` cujo nome
  passa em `SecretName` (ou que tem `format: password`) é tratada como campo
  de senha: mascarada no `--dry-run` e nos erros da CLI, e recusada na tool
  (`body/creds/password: ...`), sem eco. Dentro de JSON num par e de
  `deepObject` (`creds[password]=`), segue comum, como a spec diz.
- B: só primeiro nível, como o texto da spec; o caso fica nas Lacunas e no
  guia.
- C: procurar em qualquer nível e em qualquer forma. Mais código e mais
  recusas, sem caso real conhecido.

### Decidido pelo Ian em 2026-12-30

- **D1 = A:** urlencoded junto de corpo inteiro arquivo: o arquivo continua
  vencendo (precedência JSON, multipart, arquivo inteiro, urlencoded).
- **D2 = A:** objeto em `spaceDelimited`/`pipeDelimited` com `explode: true`
  vai explodido (`R=100&G=200&B=150`), em 3.0 e 3.1.
- **D3 = A:** `null` dentro de lista ou de objeto é recusado antes do envio,
  com o campo e o item ou a propriedade (como SPEC-018-25).
- **D4 = A:** propriedade de senha de objeto explodido em `form` é tratada
  como campo de senha: mascarada no `--dry-run` e nos erros da CLI e
  recusada na tool. Dentro de JSON num par e de `deepObject`, segue comum.
- As escolhas abaixo foram aprovadas como estão.

### Decidido pelo Ian em 2026-12-30 (Retrabalho 1, revisões do PR #116)

- **R1:** a propriedade de senha de objeto explodido (D4, ex.:
  `creds.password`) sai do schema da tool e entra na descrição (frase da
  senha, com o caminho `creds/password`); obrigatória num campo obrigatório,
  a tool só roda pela CLI (SPEC-017-48). A escolha de "objeto explodido" é
  uma só (`spec.FormExploded`), usada pelo catálogo e pelo envio.
- **R2:** com corpo urlencoded, o cliente do go-gh sobe com `LogIgnoreEnv`:
  `GH_DEBUG=api` não mostra o corpo (com a senha) no stderr.
- **R3:** a correção de texto do critério 13 e da "Compatibilidade" da
  SPEC-019 fica como emenda "Autorizado pelo Ian em 2026-12-30, issue #80".
- Achados corrigidos no mesmo retrabalho: `-H Content-Type` só é recusado
  com corpo informado; o motivo fixo do campo de senha não passa pelo
  `scrub`; `contentType` em lista com JSON vale como JSON (SPEC-017-29).
- Fora deste PR (issue própria): `formData` do Swagger 2.0 com `consumes`
  JSON.

## Escolhas do plano (sem texto na spec; o Ian pode trocar ao aprovar)

- **Nome repetido no objeto de topo:** vale o último, como no JSON (seção 4).
- **`-H Content-Type` em urlencoded:** recusado, como no multipart (seção 4).
- **Ordem entre campos:** por nome, em bytes (SPEC-017-24 só pede ordem
  estável e igual nas três interfaces).
- **Colisão (25) também entre propriedades de dois objetos explodidos.**
- **Estilo inválido só recusa quando o campo é informado** (como a
  SPEC-018-09).
- **Exemplos de corpo inteiro fora da tool urlencoded** (seção 7).

## Conformidade com o briefing

- **Mesma fonte, mesmas regras:** formato, validação, serialização e máscara
  em `invoke`; regra de senha em `spec`; CLI e MCP só traduzem.
- **Validação antes do envio:** o objeto é validado pelo mesmo validador do
  JSON, antes de virar texto; recusa sem requisição.
- **Credencial:** regras do JSON sem mudança; a senha do corpo nunca é
  entrada de tool (decisão 6 da SPEC-006); `api login` não muda.
- **MCP:** todas as operações seguem como tools, com as anotações de hoje; a
  tool com senha obrigatória existe e recusa.
- **`list`, `show`, `call` continuam;** `show` ganha a linha do formato.
- **Bibliotecas:** nenhuma dependência nova (`go.mod` sem diff).
- **Docs:** guias em inglês com par `.pt-BR.md`; emendas em português.

## Alternativas descartadas

- **Validar pelo `UrlencodedBodyDecoder` da `kin-openapi`.** Ele recusa
  objeto fora de `deepObject` e de `form` sem explode (`urlencodedObjectEncoded`)
  e converte texto em número antes de validar. Daria outra mensagem que a do
  JSON (contra 10) e aceitaria `007` como inteiro (contra 11). Lido na fonte
  da v0.154.0 (`openapi3filter/req_resp_decoder.go`, ~1600).
- **`url.Values.Encode()` para montar o corpo.** Ordena as chaves e perde a
  ordem das propriedades e dos itens (contra 24), e não deixa os separadores
  literais.
- **Converter o schema inteiro na tool e apagar o campo de senha.** Com
  `$ref`, o campo iria para `$defs` e apareceria no schema.
- **Mascarar só no `cmd`.** A tool e o `call` também mostram erro;
  `Prepare` é o único ponto que vê o valor e o campo.
- **Corpo já codificado em `--input`:** fora de escopo na spec.

## Riscos

- **A `main` da 018/019 não ter o núcleo parametrizável.** Sinal: a T06
  precisa mexer na saída da query para servir o corpo. Ação: parar e levar à
  sessão principal.
- **Mensagem do validador com o valor por outro caminho** (2020-12 com
  `format`, `const`, `enum`). Sinal: sentinela em algum erro na T10. Ação:
  `scrub` cobre a troca; o teste varre stdout, stderr, erro e resultado da
  tool.
- **`Password` e `password` no mesmo schema.** Os dois são senha; o
  `SecretName` sem caixa cobre o envio pela tool.
- **Mealie ter outras operações urlencoded** além de `POST /api/auth/token`.
  Sinal: a sonda (T01). Ação: o critério 04 confere o conjunto medido, não
  "só uma".
- **Mudança de ordem dos campos** para quem compara corpo cru: não há quem,
  porque urlencoded era recusado.
- **Fixture com `encoding` inválido para a `kin-openapi`.** `Encoding.Validate`
  (v0.154.0) acusa `style: matrix`, estilo inexistente e `deepObject` com
  `explode: false`. O registro trata a validação do documento como aviso
  (`internal/spec/spec.go`, ~577 a 585), então a fixture deve registrar com
  avisos; lido, não executado. Sinal: `api add` da fixture falha na T02.
  Ação: separar esses campos numa fixture própria ou montar o documento no
  teste; se nem assim der, os critérios 21 e 59 voltam à sessão principal.

## Conferido

Só leitura (sem `go`, sem rede, sem docker): `internal/spec/upload.go`,
`internal/spec/swagger2.go` (`fixBody`, `collectionKey`, `Separator`),
`internal/catalog/catalog.go`, `internal/invoke/invoke.go`, `upload.go`,
`pathparam.go` (`readObject`, `FieldValue`), `internal/mcpserver/schema.go` e
`server.go`, `cmd/call.go` (`execute`, `buildBody`, `--dry-run`),
`cmd/generated.go` (`body`, `commandHelp`), `cmd/show.go`
(`bodyFormatLine`), `scripts/mealie-ci.sh`, `.github/workflows/ci.yml`,
`e2e/*` por busca. Na `kin-openapi` v0.154.0 (a do `go.mod`): `Encoding`
(`ContentType`, `Style`, `Explode *bool`, `AllowReserved bool`),
`UrlencodedBodyDecoder`, `openapi2conv` (`formData` → schema com
`AllowEmptyValue`). Os testes que hoje afirmam a recusa de urlencoded, por
busca (`unsupported`, `only JSON is supported`, `getToken`,
`enviarFormulario`, `formulario_create`): `internal/invoke/invoke_test.go`
(~104, ~430), `internal/invoke/swagger2_test.go` (~118, ~179),
`internal/invoke/upload_test.go` (~224), `internal/spec/upload_test.go`
(~37), `internal/catalog/catalog_test.go` (~425, fixture
`testdata/nomes.yaml`, `/api/auth/token` com `username` e `password` inline),
`internal/catalog/upload_test.go` (~24), `cmd/swagger2_test.go` (~286 a
301), `cmd/upload_test.go` (~317), `cmd/generated_test.go` (~132 a 146,
~472). A T11 ajusta também o que mais a suíte acusar.

## Não conferido

- Os planos e o código da SPEC-018 e da SPEC-019 (não existiam).
- O schema real de `POST /api/auth/token` no Mealie `v3.32.0` (`password`
  opcional e sem `format`, `username` obrigatório ou não): vem da spec; a
  sonda (T01) confirma.
- Se o validador 2020-12 põe o valor em mensagens de `format` e `enum`
  (motivo do `scrub`; a T10 confere).
- O texto oficial da OAS 3.0, 3.1.1 e do Swagger 2.0.
- A issue #80.

## Implementação

Adaptações do plano ao código da SPEC-018 e da SPEC-019 na `main` 334e71f
(o plano foi escrito antes dele):

- **Núcleo reusado sem mudança.** `style.go` já expõe o contrato da seção 6:
  `Escaper{Space, Reserved}` (`"+"` no corpo, `"%20"` na query), `Data` com
  o separador ativo, `Name`, `Delimited`, `Serialize` e `ReadJSON`.
  `style.go` e `queryparam.go` não mudaram; os testes da 018 e da 019 passam
  sem mudança.
- **`Serialize` recusa `null` e objeto em space/pipe com explode.** O `null`
  de topo sai antes (não informado, SPEC-017-27) e o aninhado é recusado
  por uma caminhada própria com o caminho (D3); objeto em
  `spaceDelimited`/`pipeDelimited` com explode é remapeado para `form` antes
  de chamar `Serialize` (D2).
- **Nome repetido.** O topo é lido com `json.Unmarshal` (vale o último, como
  no JSON); cada campo é lido por `ReadJSON`, que recusa nome repetido
  dentro de um objeto (mensagem sem valor).
- **Estilo inválido** é recusado pelo chamador com a mensagem própria do
  corpo (`style "matrix" is not valid for a form-urlencoded field`).
- **Envio.** O caminho urlencoded mantém `up == nil` até a validação (para o
  `jsonBody` e o explainer da SPEC-015) e troca corpo, `Content-Type`,
  `ContentLength` e `GetBody` depois dela: um 307/308 reenvia o urlencoded,
  não o JSON da validação (`TestFormRedirect307`).
- **`{}` informado** é validado como o objeto vazio do JSON (mesma mensagem
  do critério 10) e, sem par, vai sem corpo nem `Content-Type`.
- **Urlencoded com schema que não é objeto** em GET/DELETE opcional e sem
  corpo informado vai sem corpo, como o formato não suportado de hoje.
- **`scrub`** cobre, além do JSON cru e do escapado em JSON, as formas `%q`
  (também ASCII) e a citação do validador 2020-12 (`'...'` com `\"` e `\'`
  trocados): um `pattern` de outro campo com o mesmo valor citava a senha
  nessa forma (achado por teste).
- **Campos em `allOf`.** O `encoding`, a senha e o `allowEmptyValue` do
  2.0 acham o campo também dentro de `allOf`/`anyOf`/`oneOf` (`subProp`),
  não só em `properties` do topo.
- **Tool.** `invoke.Input.NoSecrets` (só o servidor MCP o liga) recusa, em
  `invoke`, o campo de senha de topo e a propriedade de senha de objeto
  explodido (D4), sem eco; `mcpserver` não reimplementa a regra.
- **Senha por flag.** Campo de senha ganha flag pelas regras do JSON; no
  `/token` da fixture, `password` e `Password` colidem e vão por `-f`.
- **Mealie.** A T01 (sonda) não foi feita: o e2e confere o critério 04 pela
  estrutura (operação com JSON segue `BodyJSON`; multipart sem JSON segue
  `BodyMultipart`) e escolhe o corpo inválido do critério 50 pelo schema
  real: obrigatório ausente quando há campo obrigatório, senão tipo errado
  em `username`.
