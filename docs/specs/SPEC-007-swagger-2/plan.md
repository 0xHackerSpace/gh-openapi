---
spec: SPEC-007
criado_em: 2026-12-08
atualizado_em: 2026-12-08
---

# Plano — SPEC-007

## Abordagem

Um só ponto lê qualquer spec e devolve o `*openapi3.T` que o resto do
código já usa: `spec.load` (`internal/spec/spec.go`), chamado por `Read`
(registro e uso direto) e por `LoadSnapshot` (uso pelo nome). Ele descobre
a versão; uma 3.x segue o caminho de hoje; uma 2.0 passa por
`internal/spec/swagger2.go`, que confere, junta as referências externas
no próprio 2.0, converte com `openapi2conv.ToV3WithLoader` (kin-openapi
v0.153.0) e corrige depois da conversão o que a biblioteca não cobre.
Daí em diante `catalog`, `invoke`, `credential`, `mcpserver` e `cmd`
recebem um documento 3.0 e seguem as regras das SPEC-001 a 006; só
`invoke` ganha a serialização de lista pelo `collectionFormat`.

O instantâneo do registro de uma spec 2.0 é sempre 2.0: os bytes
originais, ou o 2.0 com as referências externas juntadas, em JSON. Ao
abrir pelo nome, a mesma conversão roda de novo, sem disco nem rede.
Assim a versão mostrada é a publicada (`swagger 2.0`) e as regras próprias
do 2.0 (`collectionFormat`, `consumes` e `produces` globais) não se perdem
num 3.0 gravado.

Nenhuma dependência nova: `openapi2` e `openapi2conv` são pacotes da
`kin-openapi` v0.153.0, que já está no `go.mod`; o YAML do 2.0 é lido por
`openapi2.UnmarshalFromData`, da mesma biblioteca (nenhum import direto
de pacote YAML, que mudaria o `go.mod`).

| Parte | Sabe | Não sabe |
|---|---|---|
| `internal/spec` (`swagger2.go`, `spec.go`) | versão; conferência do 2.0; junção das referências externas pela política de origem de hoje; conversão; correções depois dela; marca de 2.0 e `collectionFormat` de cada parâmetro; `Version` | registro, credencial, terminal, MCP |
| `internal/registry` | versão mostrada (`spec.Version`); base de 2.0 só com `ws`/`wss` recusada; base no uso direto por URL | conversão |
| `internal/invoke` | lista em query, header, path e `formData` pelo `collectionFormat`; validação com a forma que o validador conhece | 2.0 em si (só lê `spec.Collection`) |
| `cmd` | textos (uso, ajuda, `api show`); `api refresh` compara a origem (D1) | conversão |
| `internal/catalog`, `internal/credential`, `internal/mcpserver` | nada muda | — |

### 1. Versão e leitura num só ponto (`internal/spec/spec.go`)

```go
// load abre bytes de spec. read == nil: referências externas proibidas
// (instantâneo). loc: endereço final da spec (nil no instantâneo).
func load(raw []byte, loc *url.URL, read readFunc) (doc *openapi3.T, snapshot []byte, err error)
type readFunc func(*url.URL) (data []byte, final *url.URL, err error)
func Version(doc *openapi3.T) string // "swagger 2.0" ou doc.OpenAPI
```

- **Descobrir a versão sem ler duas vezes as 3.x grandes.** Só quando os
  bytes têm uma chave `swagger` de primeiro nível (regex barata: YAML
  `(?m)^["']?swagger["']?\s*:` ou JSON `"swagger"\s*:`) o documento é
  lido como `openapi2.T` (`openapi2.UnmarshalFromData`, JSON ou YAML).
  `Swagger == "2.0"` → caminho 2.0. Outro valor não vazio e sem `openapi`
  → `versão não suportada: swagger 1.2 (aceitas: Swagger 2.0, OpenAPI 3.0
  e 3.1)` (04). Falso positivo (a palavra aparece numa 3.x) só custa a
  leitura extra; o caminho 3.x segue igual.
- **Caminho 3.x:** exatamente o de hoje (`loader.LoadFromDataWithPath`,
  `checkVersion`, `InternalizeRefs` quando houve referência externa),
  movido para dentro de `load`. `checkVersion` passa a citar `Swagger
  2.0` entre as aceitas; `openapi: 3.2.0` segue recusado (04).
- `Read` = `fetch`/`ReadFile` da raiz + `load(raw, root, readRef)`;
  `LoadSnapshot(data)` = `load(data, nil, nil)`. Nenhum outro lugar
  converte.
- **`Version(doc)`**: `swagger 2.0` quando o documento traz a marca de 2.0
  (parte 2, passo 6), senão `doc.OpenAPI`. `registry.Prepare` grava
  `Entry.OpenAPI = spec.Version(doc)`; `api add`, `api show` e o que
  mais imprime `Entry.OpenAPI` mostram `swagger 2.0`, nunca `3.0.3` (02).
  A linha segue `OpenAPI:` (registros 3.x sem mudança, 38).

### 2. Conversão do 2.0 (`internal/spec/swagger2.go`)

```go
func fromSwagger2(doc2 *openapi2.T, raw []byte, loc *url.URL, read readFunc) (*openapi3.T, []byte, error)
func Collection(p *openapi3.Parameter) string            // "csv", "ssv", "tsv", "pipes", "multi" ou ""
func FieldCollection(s *openapi3.SchemaRef) string       // idem, para campo formData
func NoBase(doc *openapi3.T) string                      // motivo de não haver base ("" = há)
```

Passos, nesta ordem:

1. **Conferir (05).** Antes de converter, percorrendo `paths` em ordem
   alfabética e os métodos em ordem fixa (mensagem determinística; a
   biblioteca itera mapas): `host` com `/`, `:` sobrando, esquema,
   `@`, espaço ou caractere de controle → `host inválido "<host>":
   só nome e porta, sem esquema nem caminho`; dois `in: body` (contando
   os do path item e os `$ref` para `#/parameters`) → `GET /pets: dois
   parâmetros in: body`; `body` e `formData` juntos → `POST /pets: body e
   formData na mesma operação`; fluxo `oauth2` desconhecido →
   `securityDefinitions <nome>: fluxo oauth2 "<fluxo>" desconhecido`. Erro
   da própria conversão que escapar é embrulhado em `spec Swagger 2.0
   inutilizável: <erro>` (sem stack trace). Nada é gravado: a recusa vem
   antes de `registry.Save` (como na SPEC-001-07).
2. **Juntar referências externas** (parte 3). Sem referência externa, o
   instantâneo são os bytes originais; com, é o `openapi2.T` juntado, em
   JSON.
3. **Nome em comum entre `parameters` `formData` e `definitions`.** A
   biblioteca grava o parâmetro global `formData` em
   `components.schemas[<nome>]` e depois copia `definitions` por cima:
   o campo de formulário passaria a apontar para o schema errado, sem
   erro (conferido na fonte, `ToV3WithLoader`). Antes de converter, o
   parâmetro global `formData` que tem o mesmo nome de uma `definition`
   é renomeado para `<nome>_formData` (`_2`, `_3`... se preciso) e todo
   `$ref: '#/parameters/<nome>'` é reescrito.
4. **Converter**: `openapi2conv.ToV3WithLoader(doc2, loader, loc)` com um
   `Loader` novo, `IsExternalRefsAllowed = false` (depois do passo 2 só
   sobram referências locais; uma externa que escapar vira erro, nunca
   leitura).
5. **Corrigir o que a biblioteca não cobre** (tabela abaixo), olhando o
   `openapi2.T` original lado a lado com o convertido, operação por
   operação (mesmo `path` e método).
6. **Marcar.** `doc3.Extensions["x-gh-openapi-swagger2"] = &swagger2{noBase:
   ...}` e, em cada parâmetro e campo `formData` de lista,
   `Extensions["x-gh-openapi-collection"] = collection("csv")`. São
   valores Go de tipo próprio do pacote: um YAML ou JSON nunca produz
   esse tipo, então uma spec 3.x (ou 2.0) que escreva a mesma chave não
   liga nada (`Collection`, `NoBase` e `Version` fazem asserção de tipo).
   Nenhum desses valores é gravado: o instantâneo é o 2.0.

**Lacunas da `openapi2conv` v0.153.0 (lidas na fonte do módulo,
`openapi2conv/openapi2_conv.go`) e a correção de cada uma:**

| Na biblioteca | Correção no passo 5 | Critério |
|---|---|---|
| `host` + `schemes` viram um server por esquema, na ordem da lista; sem `schemes`, `https`; `ws`/`wss` viram server | `doc3.Servers` trocado por **um** server: com `host`, `https` se listado, senão `http`; sem `schemes`, o esquema de `loc` (http/https), ou `https` sem `loc` (arquivo e instantâneo); `schemes` só com `ws`/`wss` → nenhum server e `noBase = "schemes só ws/wss"`. Sem `host`: server relativo `basePath` (ou `/`), que `baseFor` resolve contra a URL de origem | 07, 09 |
| `basePath` vazio vira `/`; com `host` ausente, só `basePath` | Idem; `basePath` entra no server e portanto em toda URL | 08 |
| `in: body` sem `consumes` (operação e global) vira `*/*` | Conteúdo trocado por `application/json` | 19 |
| `formData` sem `consumes` vira `*/*` (cairia em JSON pela regra de curinga da SPEC-006) | Com campo `type: file`: `multipart/form-data`; sem arquivo: `application/x-www-form-urlencoded` (recusado, decisão 3) | 24, 27 |
| Parâmetro global `in: body` (`#/parameters/X`) vira `requestBodies` com o `consumes` **global**, mesmo em operação com `consumes` próprio | Na operação com `consumes` próprio, o `$ref` vira uma cópia do corpo com os media types dela | 19 |
| Resposta de operação sem `produces` usa `application/json`, ignorando o `produces` global | Conteúdo da resposta refeito com o `produces` global, quando há | 22 |
| `collectionFormat` só em query, e ausente vira o padrão 3.x (repetido); `tsv` sem equivalente; header, path e `formData` ignorados | Para todo parâmetro e campo `formData` de lista: marca com o formato (ausente = `csv`). Em query, estilo para o validador: `form` sem explode para todo formato que não é `multi` (a cópia validada leva a lista juntada por `,`); `multi` → `form` com explode | 20, 26 |
| `ws`, `wss` e `schemes` de operação | Ignorados (este último a biblioteca já ignora) | 09, 10 |
| `$ref` externo resolvido **depois** da conversão, como objeto 3.x (parâmetro e resposta 2.0 externos não convertidos; `discriminator` em texto e `type: file` externos quebram) | Parte 3: junção no 2.0, antes de converter | 14 |
| Erros em inglês e de ordem variável (mapa) | Passo 1 | 05 |
| `openapi: 3.0.3` no convertido | `Version` | 02 |

Conferido na fonte e **sem** correção necessária: `#/definitions`,
`#/parameters` (inclusive `body` e `formData` reutilizados) e
`#/responses` viram `components` com os `$ref` reescritos (12);
`x-nullable` em schema vira `nullable` (21); `type: file` vira `string`
`format: binary` (25, 28); `securityDefinitions` (`basic` → `http basic`,
`apiKey` com `in`/`name`, `oauth2` dos quatro fluxos) e `security`
global e por operação, inclusive `[]` (29 a 31; `credential.Schemes` já
manda `oauth2` como `Bearer` e recusa `basic` e `apiKey` em query);
headers de resposta (`Link`) (33); as sete operações de `PathItem`
(03); `operationId` mantido (03).

### 3. Referências externas no 2.0 (`swagger2.go`, `bundle`)

Mesma política da SPEC-001-24 e 29, pelo **mesmo** `allowed` e pelo
mesmo `fetch` (cliente sem autenticação, redirecionamento só na mesma
origem) de `read`: as duas funções viram `readRef`, usada pelo `Loader`
da 3.x e pela junção do 2.0. Mensagem de recusa igual à de hoje:
`referência externa recusada: <ref> (fora da origem <origem>)` (13),
também no uso direto (`Resolve` passa por `Read`).

- Percorre o `openapi2.T`: `$ref` de schema (inclusive `properties`,
  `items`, `allOf`, `additionalProperties`), de parâmetro (path item,
  operação, globais), de resposta (operação e globais) e o `schema` de
  parâmetros e respostas. `$ref` externo de path item inteiro é recusado
  com a referência na mensagem (Lacunas).
- Cada arquivo é lido uma vez (cache pela URL final). Para navegar no
  fragmento sem pacote YAML próprio: `openapi2.UnmarshalFromData` no
  arquivo inteiro (chaves desconhecidas ficam em `Extensions`, conferido
  em `openapi2.T.UnmarshalJSON`), `json.Marshal` dele e `json.Unmarshal`
  num `map[string]any`; o fragmento (`#/definitions/Pet`, `#/Pet` ou o
  arquivo inteiro) é achado por ponteiro JSON e decodificado no tipo do
  lugar (`openapi2.SchemaRef`, `Parameter`, `Response`). T04 confere a
  ida e volta nas fixtures (risco).
- O alvo entra em `definitions`, `parameters` ou `responses` da raiz com
  nome **sem colisão**: o último segmento do fragmento (ou o nome do
  arquivo sem extensão), com `_2`, `_3`... se o nome já existe com outro
  conteúdo; o mesmo alvo (mesma URL e fragmento) reusa o nome. O `$ref`
  vira local. Refs locais (`#/...`) **dentro** do arquivo externo são
  relativas a ele: reescritas como `<arquivo>#/...` antes de seguir. Ciclo
  termina pelo mapa alvo → nome, preenchido antes de descer.
- Relativo dentro de um arquivo externo resolve contra a **URL final**
  dele (depois do redirect na mesma origem). Isso já corrige no 2.0 o
  defeito do "redirecionado" das limitações; na 3.x, ver parte 7.
- Instantâneo: `json.Marshal(doc2)` juntado. `LoadSnapshot` refaz a
  conversão sem `read`: nada lido de disco nem rede (15).

### 4. Endereço base (`internal/registry`)

- `baseFor` não muda de regra: a 2.0 chega com um server absoluto (com
  `host`), relativo (sem `host`) ou nenhum. Acrescenta só: `spec.NoBase(doc)
  != ""` e sem `--server` → `a spec só declara schemes ws/wss; informe
  --server` (09), mesmo com origem URL (hoje cairia na origem). Spec de
  arquivo sem `host` e sem `--server` cai na recusa de hoje (07). O
  `host` com credencial embutida é recusado pelo `checkURL` de hoje sobre
  o server montado.
- **Uso direto por URL** (`Resolve` sem registro): passa a usar
  `spec.Read` e `baseFor(doc, final, "")` para devolver a base; erro de
  base vira base vazia (o `call` segue pedindo `--server`, como hoje).
  Sem isso, a 2.0 sem `host` lida por URL não teria base no `call`
  direto (07), e é o mesmo defeito do `servers` relativo das limitações
  (parte 7, item 2). `invoke.Base` não muda.
- A base fica presa no registro (SPEC-001-23): `api add --force` e `api
  refresh` recalculam; uso pelo nome nunca.

### 5. Envio de lista (`internal/invoke`)

```go
// em spec: formato efetivo de um parâmetro; 3.x sem marca: "multi" em
// query e "csv" em header (o de hoje), "" em path (último valor, o de hoje).
func Collection(p *openapi3.Parameter) string
```

- `Prepare`: query `multi` → repetido (hoje); `csv`, `ssv`, `tsv`,
  `pipes` → um valor juntado por `,`, ` `, `\t`, `|` (`url.Values` faz o
  escape). Header: juntado pelo separador (hoje sempre `,`). Path: `csv`
  e demais juntam e escapam cada item com `url.PathEscape` antes de
  juntar; sem marca, último valor (hoje). Para 3.x nada muda (38).
- **Validação:** o validador da biblioteca não conhece `tsv` e, em header
  e path, só vírgula. A cópia que `validate` recebe leva a lista juntada
  por `,` em query e header (estilo `form` sem explode na query, para todo
  formato que não é `multi`), enquanto a requisição enviada leva o
  separador do formato; vale também para `ssv` e `pipes`. No path, os
  itens vão escapados e juntados (vírgula literal). Itens com o separador
  dentro (ex.: `a,b` num `csv`) viram itens separados.
- `--dry-run` mostra a URL enviada.

### 6. Upload pelo 2.0 (`internal/invoke/upload.go`)

- Com o conteúdo corrigido (parte 2), `spec.Format` já escolhe multipart
  nos três casos do 24; nada muda em `Format`, `FileFields`, `catalog`,
  `files` nem `mcpserver`.
- Campo de texto de lista: `spec.FieldCollection(campo)` = `multi` → uma
  parte por item (hoje); `csv` (também quando o 2.0 não declara
  `collectionFormat`), `ssv`, `tsv`, `pipes` → uma parte com os valores
  juntados (26). Sem marca (3.x) segue uma parte por item (SPEC-006-20). A validação dos
  campos (marcador da SPEC-006) roda antes de juntar.
- `formData` sem arquivo: `urlencoded` → `UnsupportedBodyError` de hoje,
  com o comando e a ajuda dizendo o formato (decisão 3, 27). Com
  `consumes` multipart e sem arquivo: multipart de texto, como uma 3.x
  com o mesmo conteúdo (SPEC-006 já aceita).
- `in: body` com `consumes` não JSON e schema binário → corpo inteiro
  arquivo pela SPEC-006 (28), sem código novo.

### 7. Itens 3.x das limitações (dependem da pergunta 1)

Só entram se o dono responder A na pergunta 1 (critérios propostos 40 a
45 abaixo). Cada um é pequeno e fica em `spec` ou `registry`:

1. **Colisão em `InternalizeRefs`** (`spec.load`, 3.x): resolvedor próprio
   que chama `openapi3.DefaultRefNameResolver` e, se o nome já está em
   uso no mesmo tipo de componente por **outro** alvo, acrescenta `_2`,
   `_3`...; o mesmo alvo reusa o nome. Conferido na fonte: o resolvedor
   padrão corta `#/components/<tipo>`, a extensão e a pasta em comum, e
   avisa que "pode causar colisões".
2. **`servers` relativo no uso direto por URL**: parte 4 (já necessário
   para 07).
3. **`$ref` externo redirecionado** (3.x): o `Loader` resolve os
   relativos do arquivo contra a URL pedida, não a final, e não há como
   trocar isso por fora. `readRef` aceita redirect (na mesma origem,
   como hoje) só se a pasta não muda (`final.ResolveReference(".") ==
   pedida.ResolveReference(".")`, onde os relativos resolvem igual);
   senão recusa: `referência externa <ref> redirecionada para outra pasta
   (<destino>): os relativos dela resolveriam errado`. No 2.0 a junção
   usa a URL final (parte 3); com A, aplica a mesma recusa, para as duas
   versões terem uma só regra.
4. **`default: ""`** (`registry.expand`): variável declarada com `default`
   vazio usa o vazio; só variável sem declaração ou sem `default` é
   "sem default".
5. **Variável sem default num item que não é o usado**: `baseFor` pula o
   server que não expande e segue para os outros; erro só se nenhum
   server servir e não houver origem URL; nesse caso o erro é o do
   primeiro server que falhou.
6. **`:{port}` com default inválido**: server que não vira URL válida
   depois de expandido (porta não numérica, `url.Parse` falha) segue a
   regra do item 5, com o server e o motivo na mensagem; nunca cai calado
   na origem quando é o único.

**Texto proposto dos critérios** (o `produto` o ajusta na emenda, se A):

- **SPEC-007-40** — Duas referências externas cujo nome internalizado
  seria o mesmo (entre si ou com um componente da raiz) ficam as duas na
  spec registrada; nenhuma operação muda de schema.
- **SPEC-007-41** — Spec 3.x com `servers` só relativo, usada direto por
  URL, tem a mesma base que teria registrada pela mesma URL.
- **SPEC-007-42** — `$ref` externo cuja leitura é redirecionada (na mesma
  origem) para outra pasta é recusado com a referência e o destino; para
  a mesma pasta é aceito.
- **SPEC-007-43** — Variável de `servers` com `default: ""` vale o texto
  vazio.
- **SPEC-007-44** — Um item de `servers` com variável sem default não
  impede o uso de outro item utilizável; sem nenhum utilizável, a
  mensagem nomeia a variável.
- **SPEC-007-45** — Item de `servers` que não vira URL válida depois das
  variáveis (ex.: `:{port}` com default `abc`) dá erro que nomeia o item
  quando é o único; nunca vira silenciosamente a origem. _Ampliado pela
  issue #65: ver a emenda na `spec.md`._

### 8. CLI e documentação (`cmd`, `README.md`)

- `usageText` e a ajuda de `api add`: `Swagger 2.0, OpenAPI 3.0 ou 3.1`.
- `api refresh` compara a **origem** (esquema, host e porta) por
  `credential.OriginOf` em vez de só o host: mudança de esquema também
  pede confirmação, com ou sem credencial (11; D1).
- `README.md`: seção Swagger 2.0 (o que vale igual, `collectionFormat`,
  base por `host`/`basePath`/`schemes` e a decisão 2, `formData` e
  urlencoded fora, o que fica fora de escopo).
- `Makefile` (comentário do `e2e`): passa a exigir também `GITEA_URL` e
  `GITEA_TOKEN`. `CLAUDE.md` diz que `make e2e` precisa de um Mealie: a
  sessão principal decide se atualiza (agente não edita `CLAUDE.md`).

### 9. Gitea no CI (`scripts/gitea-ci.sh`, `.github/workflows/ci.yml`)

Decisão 1: Gitea descartável no job `e2e`, ao lado do Mealie. Nada no
homelab.

- **Imagem:** `gitea/gitea:<versão>` com **tag exata** (ex.: `1.2x.y`,
  nunca `latest` nem só a menor), escolhida no T01 entre as estáveis
  publicadas e anotada no `ci.yml` e no topo do script, como
  `mealie:v3.32.0`. Serviço `gitea` com `ports: 3000:3000` e `env`:
  `GITEA__security__INSTALL_LOCK=true`, `GITEA__database__DB_TYPE=sqlite3`,
  `GITEA__server__ROOT_URL=http://localhost:3000/` (os `Link` de página
  saem na mesma origem da base, SPEC-005), `GITEA__service__DISABLE_REGISTRATION=true`,
  `GITEA__api__ENABLE_SWAGGER=true`.
- **Script** (no molde de `scripts/mealie-ci.sh`, `set -euo pipefail`,
  "não use contra um Gitea de verdade"): espera `GET
  /api/v1/version`; cria o admin `gh-openapi-ci` com senha aleatória
  (`head -c 24 /dev/urandom | base64`, `::add-mask::`) por `docker exec
  -u git "$GITEA_CONTAINER" gitea admin user create --admin ...
  --must-change-password=false` (`GITEA_CONTAINER: ${{
  job.services.gitea.id }}`); cria o token por `POST
  /api/v1/users/gh-openapi-ci/tokens` com autenticação básica (senha
  lida de variável, nunca no log) e escopos de escrita de repositório e
  usuário; `::add-mask::` no token; exporta `GITEA_URL` e `GITEA_TOKEN`
  pelo `GITHUB_ENV`. Forma exata do comando e do campo do token vem do
  T01.
- **Spec 2.0 do Gitea:** `GET $GITEA_URL/swagger.v1.json` (servida pelo
  próprio Gitea com `ENABLE_SWAGGER`), registrada **pela URL** (36). Sem
  `host` na spec (a confirmar no T01), a base é `http://localhost:3000` +
  `basePath` (`/api/v1`), por loopback: a credencial pode ir por `http`
  (SPEC-003).

### 10. Ponta a ponta (`e2e/gitea_test.go`)

`TestSwagger2NoGitea`. `keyring.MockInit()` **sempre** no início e
`GH_CONFIG_DIR` temporário: nunca toca chaveiro real (nem o do runner,
nem o do desktop se rodado à mão). `redact` cobre o token, o valor
enviado no header e o sentinela dos arquivos. Nomes com prefixo
`teste-gh-openapi-` e sufixo aleatório; `t.Cleanup` apaga por HTTP direto
o que sobrar.

1. `api add e2e-gitea $GITEA_URL/swagger.v1.json`: versão `swagger 2.0`,
   base `$GITEA_URL/api/v1` (01, 02, 07).
2. `api login e2e-gitea --scheme <esquema do T01>` com o valor pela
   entrada padrão (o formato do valor, ex.: `token <tok>`, vem do T01).
3. Para cada interface (comando gerado, com o nome lido do catálogo;
   `call`; tool por `ServeMCP` em transporte em memória com `--upload-dir`
   numa pasta temporária): cria um repositório com `auto_init`, cria uma
   release, envia um anexo (`formData` `attachment`, arquivo com
   sentinela aleatório) e confere pela API que o anexo existe com o nome
   enviado.
4. Lista `GET /user/repos` com `--paginate` (e a entrada `paginate` da
   tool) e `limit=1`: as três repos aparecem e houve mais de uma página
   (depende do T01: `Link` declarado).
5. Apaga cada repositório pela interface que o criou e confere 404.
6. 37: nenhuma saída logada contém o token, o valor do header nem o
   sentinela; o `verificador` lê o log do job.

### 11. Sonda e manual (`testador-real`)

**Sonda (T01, antes de implementar), só no CI do PR:** nenhum container
no homelab e nenhum Gitea real. O `implementador` sobe o script e o
serviço (parte 9) e um teste temporário `TestSondaGitea` (tag `e2e`) que
registra no log, sem token: versão da imagem; `swagger`, `host`,
`basePath`, `schemes`; nome, tipo, `in` e `name` de cada
`securityDefinitions` e o `security` global; se a resposta 200 de `GET
/user/repos` declara `Link` em `headers`; `consumes` e parâmetros de
`POST /repos/{owner}/{repo}/releases/{id}/assets`; forma da resposta da
criação de token; se `Authorization: token <tok>` e `Authorization:
Bearer <tok>` são aceitos. O `testador-real` (ou o `verificador`) lê o
log e comenta `**[testador-real]**` na issue; o teste temporário sai
antes do merge. Se `Link` não for declarado, **parar** e levar ao dono:
36 pede `--paginate` contra a API real e a regra da SPEC-005 não
detectaria.

**Manual (T14):** depende da pergunta 2. Com A: binário do branch contra
as fixtures 2.0 servidas em loopback (`python3 -m http.server` numa
pasta de rascunho): `api add` por URL (sem `host` → base da origem) e
por arquivo, `list`, `show`, `call --dry-run` com lista em query,
`formData` e `basePath`; registro de spec dividida e depois apagar os
arquivos; `api refresh` com troca de esquema; cliente MCP real (`claude
-p` com `--mcp-config`) listando as tools da fixture e chamando um GET
servido pelo mesmo `http.server`. Chaveiro isolado (D-Bus próprio, como
na SPEC-005) ou só a variável; nunca o do desktop. Registra na issue o que
não foi verificado.

### 12. Revisão do `seguranca`

Obrigatória (leitura de spec por rede e disco, base das chamadas e,
portanto, para onde vai a credencial). Foco:

- Junção do 2.0 (T04): só lê pelo `readRef` comum (mesma política de
  origem, mesmo cliente sem autenticação e mesmo redirect); nenhum
  caminho lê fora da pasta ou da origem (`../`, absoluto, `file:`, outro
  host, `//host`); ciclo e alvo repetido terminam; o instantâneo não
  guarda URL com credencial; abrir pelo nome não lê disco nem rede.
- Base (T03, T05): só `http`/`https` viram base; `host` com esquema,
  caminho, `@`, espaço ou controle recusado; sem `schemes`, o esquema
  vem da URL **final** de onde a spec foi lida; `ws`-só sem base; a
  credencial só vai ao host da base pela regra de hoje (`attach`, origem
  presa), inclusive pelo `--server` de outra origem (sem credencial).
- Marca de 2.0 e de `collectionFormat` (T03): uma spec não consegue
  ligá-las escrevendo a chave (tipo Go próprio).
- `api refresh` por origem (T06, D1): troca `https` → `http` no mesmo
  host pede confirmação e apaga a credencial confirmada.
- Script do Gitea (T01, T12): senha e token nunca no log
  (`::add-mask::`, sem `set -x`, sem eco); serviço só no runner.
- Com A na pergunta 1: redirect de `$ref` para outra pasta recusado
  (T10).
- Nenhuma dependência nova (`go.mod` e `go.sum` sem diff).

## Artefatos

| Arquivo | Ação | Papel |
|---|---|---|
| `internal/spec/spec.go` | alterar | `load` (ponto único), descoberta da versão, `readRef` comum, `checkVersion` com 2.0, `Version`; com A na P1: resolvedor sem colisão e regra de redirect |
| `internal/spec/swagger2.go` | criar | Conferência, junção de referências externas, renomeação `formData`/`definitions`, conversão, correções, marcas, `Collection`, `FieldCollection`, `NoBase` |
| `internal/spec/swagger2_test.go` | criar | Cada linha da tabela de lacunas; recusas; junção; instantâneo; marca não falsificável |
| `internal/spec/spec_test.go` | alterar | Teste de recusa do 2.0 vira recusa do `swagger: "1.2"`; `3.2.0` segue recusado |
| `internal/registry/registry.go` | alterar | `Entry.OpenAPI = spec.Version`; `NoBase`; `Resolve` com base no uso direto; com A na P1: `expand` e `baseFor` (itens 4 a 6) |
| `internal/registry/registry_test.go` | alterar | Base do 2.0 (decisão 2), `ws`-só, uso direto; com A: itens 4 a 6 |
| `internal/invoke/invoke.go` | alterar | Lista em query, header e path pelo `collectionFormat`; cópia da validação com vírgula |
| `internal/invoke/upload.go` | alterar | Lista em `formData` juntada pelo formato |
| `internal/invoke/swagger2_test.go` | criar | URLs, headers e partes por formato, contra `httptest` |
| `cmd/api.go` | alterar | `refresh` compara a origem (D1) |
| `cmd/cmd.go` | alterar | Uso: Swagger 2.0 |
| `cmd/swagger2_test.go` | criar | CLI ponta a ponta com fixtures; equivalência gerado × `call` × tool (35); sigilo (32) |
| `cmd/api_test.go` | alterar | Testes de recusa do 2.0 ajustados; `refresh` com troca de esquema |
| `testdata/swagger2.yaml` | criar | 2.0 YAML: `host`, `basePath`, `schemes [http, https]`, `consumes`/`produces` globais (inclusive não JSON), corpo `in: body` (direto e por `#/parameters`), `formData` com arquivo (sem `consumes`, só multipart, multipart + urlencoded), `formData` sem arquivo, `collectionFormat` dos cinco em query, header, path e `formData`, `x-nullable`, enum e limites, `securityDefinitions` (`apiKey` header e query, `basic`, `oauth2` dos quatro fluxos), `security` global, por operação e `[]`, resposta com `Link`, resposta com `next`, `options`/`head`/`patch`, operação sem `operationId`, `parameters` `formData` com nome de `definition` |
| `testdata/swagger2.json` | criar | A mesma API em JSON, sem `host` e sem `schemes` |
| `testdata/swagger2-split/` | criar | `api.yaml` + `defs.yaml` (`definitions`, `discriminator` em texto, `type: file`), `params.yaml` (`in: body` e `formData`), `responses.yaml`; dois `Pet` em arquivos diferentes; ref local dentro do arquivo externo; ciclo |
| `testdata/swagger2-ruim/` | criar | `host` com esquema, `host` com caminho, dois `body`, `body` + `formData`, `swagger: "1.2"`, `schemes: [ws]`, `$ref` fora da pasta |
| `e2e/gitea_test.go` | criar | `TestSwagger2NoGitea` |
| `scripts/gitea-ci.sh` | criar | Espera, admin, token, `GITHUB_ENV` |
| `.github/workflows/ci.yml` | alterar | Serviço `gitea` com tag exata; passo do script |
| `Makefile` | alterar | Comentário do `e2e` |
| `README.md` | alterar | Swagger 2.0 |

## Cobertura dos critérios

"Unit" = `go test ./...` (com `-race` em `spec`, `invoke` e `cmd`);
"e2e" = `make e2e` contra o Gitea de tag fixada do CI. Testes nunca usam
o chaveiro do sistema: `keyring.MockInit()` (já no `TestMain` de `cmd`;
sempre no e2e novo). Servidores de teste são `httptest` com contador de
requisições e corpo gravado; credenciais e conteúdo de arquivo são
sentinelas. Os 39 critérios estão aqui; 40 a 45 só com A na pergunta 1.

| Critério | Como é satisfeito | Como é verificado |
|---|---|---|
| SPEC-007-01 | `spec.load` com o caminho 2.0 | Unit (T03, T09): YAML e JSON por arquivo e por `httptest`, em `list`, `show`, `call --dry-run` e `api add`. e2e (T12): Gitea pela URL |
| SPEC-007-02 | `spec.Version` em `Entry.OpenAPI` | Unit (T05, T09): `api add`, `api list`, `api show` com `swagger 2.0`; nenhuma saída com `3.0.3`. e2e (T12) |
| SPEC-007-03 | Conversão (sete métodos, `operationId`) | Unit (T03): `list` da fixture com GET, PUT, POST, DELETE, OPTIONS, HEAD, PATCH; `"METHOD /path"` sem `operationId` |
| SPEC-007-04 | Descoberta da versão; `checkVersion`; emenda em SPEC-001-05 | Unit (T03): `swagger: "1.2"` e `openapi: 3.2.0` recusados com a versão na mensagem |
| SPEC-007-05 | Passo 1 (conferência) | Unit (T03, T05): cada fixture ruim → mensagem com o problema e `METHOD /path`, sem `goroutine`/`panic` na saída; `registry` sem arquivo novo nem alterado (`api add` e `--force` sobre registro existente) |
| SPEC-007-06 | `spec.Warnings` no convertido | Unit (T05): fixture com desvio (ex.: `default` fora do `enum`) registrada, avisos impressos |
| SPEC-007-07 | Server único (decisão 2) + `baseFor` + `Resolve` | Unit (T03, T05): `[http, https]` → `https`; `[http]` → `http`; sem `schemes` por `httptest` `http` → `http`; arquivo sem `schemes` → `https`; sem `host` por URL → origem + `basePath`, também no uso direto; arquivo sem `host` → recusa no registro e no `call` sem `--server` |
| SPEC-007-08 | `basePath` no server | Unit (T03, T09): `call --dry-run` com `/api/v1` + caminho; sem `basePath`, sem prefixo |
| SPEC-007-09 | `noBase` + `baseFor` | Unit (T05): `schemes: [ws]` (com `host`) → recusa sem `--server`, também por URL; `[ws, https]` → `https` |
| SPEC-007-10 | Server único da spec | Unit (T03): operação com `schemes: [http]` em spec `https` → URL `https` |
| SPEC-007-11 | `api refresh` por origem (D1) + `staleCredential` de hoje | Unit (T06): troca de host, de porta e de esquema na fixture servida → pede confirmação; sem terminal e sem `--yes`, recusa; confirmada, credencial (mock) apagada |
| SPEC-007-12 | Conversão de `#/definitions`, `#/parameters`, `#/responses` | Unit (T03): `show` de cada operação da fixture sem tipo vazio (`spec.TypeName` não vazio em parâmetros, campos e resposta) |
| SPEC-007-13 | `readRef` comum | Unit (T04): spec por `httptest` com `$ref` para outro host, `file:` e caminho absoluto; arquivo com `../fora.yaml` → recusa com a referência, no `api add` e no `list` direto; contador do outro host 0 |
| SPEC-007-14 | Junção no 2.0 (parte 3) | Unit (T04): `list`, `show` de cada operação e `call --dry-run` da `swagger2-split/` iguais aos da mesma spec num arquivo só (saídas comparadas); dois `Pet` diferentes preservados |
| SPEC-007-15 | Instantâneo 2.0 juntado; `LoadSnapshot` sem `read` | Unit (T04, T09): registrar, apagar a pasta, e `list`, `show`, `call --dry-run` e a tool pelo nome iguais; `readRef` trocado por um que falha o teste se chamado |
| SPEC-007-16 | Nada novo em `catalog`/`mcpserver` | Unit (T09): nomes de comando e tool da fixture pela regra da SPEC-002 e 004 (tabela no teste), apelido aplicado |
| SPEC-007-17 | Parâmetros convertidos com schema | Unit (T07): enum, `minimum`, `maxLength`, `pattern` e tipo errados → erro com o parâmetro, também em `--dry-run`, contador 0 |
| SPEC-007-18 | `requestBody` da conversão | Unit (T09): flag de campo, `-f`, `--input` e `body` da tool; corpo inválido recusado |
| SPEC-007-19 | Correções de `consumes` (passo 5) | Unit (T03, T07): operação, global, nenhum (→ `application/json`); `#/parameters` de corpo em operação com `consumes` próprio; só `application/xml` → recusa da SPEC-002-32 |
| SPEC-007-20 | `Collection` + `Prepare` + cópia da validação | Unit (T07): `a,b`, `a b`, `a\tb`, `a|b`, `x=a&x=b` em query; header e path pelo separador; `integer` com `tsv` validado; gerado, `call` e tool com a mesma URL (T09) |
| SPEC-007-21 | `x-nullable` → `nullable` (biblioteca) | Unit (T07): `null` aceito com `x-nullable: true`, recusado sem ele |
| SPEC-007-22 | Correção de `produces` | Unit (T03, T07): operação sem `produces` + global `application/xml` → resposta não lida como JSON (paginação e nome `list` não a tratam como JSON); com `produces` da operação, vale o dela; sem nenhum, JSON |
| SPEC-007-23 | Conteúdo multipart + SPEC-006 | Unit (T08, T09): upload pelo gerado (flag), `call -f attachment=@`, tool com `--upload-dir`; teto, `--dry-run` por parte, redirect recusado, sentinela fora das saídas |
| SPEC-007-24 | Correção de `formData` sem `consumes` | Unit (T03, T08): os três casos → multipart com as partes certas |
| SPEC-007-25 | Validação com marcador (SPEC-006) | Unit (T08): campo de texto inválido e arquivo obrigatório ausente → erro antes de abrir arquivo, contador 0 |
| SPEC-007-26 | `FieldCollection` no `build` | Unit (T08): `multi` → uma parte por item; `csv`, ausente, `ssv`, `tsv`, `pipes` → uma parte juntada |
| SPEC-007-27 | `urlencoded` recusado (decisão 3) | Unit (T08, T09): `formData` sem arquivo e sem `consumes` (ou só urlencoded) → `UnsupportedBodyError` sem requisição, no gerado, `call` e tool; ajuda e `show` com o formato |
| SPEC-007-28 | Corpo inteiro (SPEC-006) | Unit (T08): `consumes: [application/octet-stream]` com `type: file` e com `string` `binary` → `--input` e tool, bytes iguais |
| SPEC-007-29 | `securitySchemes` da conversão | Unit (T09): `api login --scheme <nome>` entre vários; `api status` com o nome |
| SPEC-007-30 | `credential.Schemes` de hoje | Unit (T09): `apiKey` header com valor puro; `oauth2` dos quatro fluxos em `Bearer`; `basic` e `apiKey` query recusados com a mensagem da 3.x |
| SPEC-007-31 | `credential.Requires` de hoje | Unit (T09): global, da operação, `[]` (sem credencial); sem `securityDefinitions` → `Bearer` |
| SPEC-007-32 | `attach` de hoje | Unit (T09): sentinelas no chaveiro (mock), na variável e no `gh`; credencial só na origem presa; `http` fora de loopback sem credencial; `--server` de outra origem sem credencial; redirect; máscara no `--dry-run`; varredura de stdout, stderr, erros e resultado da tool sem sentinela |
| SPEC-007-33 | Headers de resposta convertidos + SPEC-005 | Unit (T09): `Paginável: sim` com `Link` em `headers` e com `next`; `--paginate` e `paginate` contra `httptest` de três páginas. e2e (T12) |
| SPEC-007-34 | `ServeMCP` sem mudança | Unit (T09): uma tool por operação da fixture, anotações pelo método, chamada validada e enviada |
| SPEC-007-35 | Tudo por `Prepare` | Unit (T09): mesmo `httptest` grava gerado, `call` e tool com os mesmos valores: corpo JSON, upload `formData` (partes) e lista em query; método, URL, headers (fora o separador do multipart) e corpo iguais |
| SPEC-007-36 | `TestSwagger2NoGitea` | e2e (T12), após a sonda (T01) |
| SPEC-007-37 | `redact` e sentinela | e2e (T12) + `verificador` lê o log do job (T13) |
| SPEC-007-38 | Caminho 3.x intacto | Unit (T13): suíte inteira; testes antigos sem mudança, salvo os de recusa do 2.0 (listados no PR); com A na P1, também os que conferem o comportamento antigo de `servers` |
| SPEC-007-39 | Só pacotes da `kin-openapi` já requerida | Unit (T13): `git diff main -- go.mod go.sum` vazio; `go mod tidy -diff` vazio |
| SPEC-007-40 (proposto) | Parte 7, item 1 | Unit (T10): dois `Pet` externos e um `defs_Pet` na raiz → três schemas; `show` das operações igual ao da spec num arquivo só |
| SPEC-007-41 (proposto) | Parte 4 | Unit (T05): `servers: [{url: /api}]` por `httptest`, direto e registrada → mesma base |
| SPEC-007-42 (proposto) | Parte 7, item 3 | Unit (T10): `httptest` redireciona `a/x.yaml` → `b/x.yaml` (recusa com ref e destino) e → `a/y.yaml` (aceito), na 3.x e no 2.0 |
| SPEC-007-43 (proposto) | Parte 7, item 4 | Unit (T10): `https://h{sufixo}` com `default: ""` → `https://h` |
| SPEC-007-44 (proposto) | Parte 7, item 5 | Unit (T10): primeiro relativo, segundo com variável sem default → base do primeiro; só o segundo → erro com a variável |
| SPEC-007-45 (proposto) | Parte 7, item 6 | Unit (T10): `https://h:{port}` com `abc` como único → erro com o item; com outro utilizável → o outro |

### Lacunas conhecidas

- **`$ref` dentro de `additionalProperties`:** a `openapi2conv` só
  converte o `$ref` direto, o de `items` e os de `allOf` dali; em
  `properties`, `oneOf` e níveis mais fundos, o `$ref` ficaria
  `#/definitions/...` e quebraria a resolução. `fixAdditional` troca esses
  pela forma da 3.x depois do instantâneo (que fica 2.0); a junção de
  externos percorre `additionalProperties` e os headers de resposta.

- **`swagger: 2.0` sem aspas** (YAML lê número): a leitura como
  `openapi2.T` falha; recusado com a mensagem de leitura, não com a de
  versão. Nenhuma spec de referência é assim; a especificação 2.0 pede
  texto.
- **`$ref` externo de path item inteiro** (`paths./x: {$ref: ...}`):
  recusado com a referência na mensagem; a SPEC-007 não o cita.
- **Resposta global (`#/responses/X`) usada em operação com `produces`
  próprio** segue com o `produces` global (a biblioteca converte uma vez,
  em `components`). Sem caso real conhecido.
- **Item de lista com o separador dentro** (`a,b` num `csv`): vai como
  veio, como o 2.0 define; a API recebe um item a mais.
- **`x-nullable` em parâmetro fora de `body`:** fora de escopo (spec).
- **Avisos de validação** vêm do documento convertido e podem citar nomes
  3.x (`components`, `requestBody`); 06 só exige que não bloqueiem.
- **Instantâneo sem `loc`:** a spec 2.0 sem `schemes` aberta pelo nome
  tem `servers` com `https`; a base usada é a gravada no registro, então
  nada muda no envio.
- **Manual com API real** depende da pergunta 2.

## Decisões técnicas (D1): aprovada pelo Ian em 2026-12-08 (A)

**D1 — `api refresh` compara a origem em toda versão (recomendado A).**
(A) A pergunta de confirmação passa a valer para mudança de esquema,
host ou porta, também em specs 3.x e sem credencial guardada (hoje só o
host conta; a troca `https` → `http` só pergunta quando há credencial).
É o que 11 pede para o 2.0, e é o item "refresh de `https` para `http`"
das limitações, que ficou para depois da v1. (B) Só para APIs 2.0; 3.x
como hoje.

## Perguntas ao dono

Respondidas pelo Ian em 2026-12-08: **P1 A** (spec emendada com 40 a 45;
T10 entra) e **P2 A** (manual contra fixtures locais; API real só no e2e
do CI). D1: A.

1. **Itens 3.x das limitações na fatia 7.** O texto da issue diz seis
   defeitos da leitura 3.x (parte 7), que a spec aprovada não cobre.
   (A) Emendar a SPEC-007 com os critérios 40 a 45 propostos (o
   `produto` escreve; T10 entra). (B) Corrigir sem critério (contra o
   processo). (C) Deixar para depois da v1. Recomendação: A.
2. **Manual do `testador-real`.** (A) Sem API 2.0 real: binário e
   cliente MCP real contra fixtures servidas em loopback; a API real fica
   só no e2e do CI. (B) Gitea descartável no notebook (`docker --context
   default`, apagado no fim). (C) Gitea do homelab, só leitura, com
   token de teste. Recomendação: A.

## Conformidade com o briefing

- **Mesma fonte, mesmas regras:** uma conversão em `spec.load`; CLI e MCP
  recebem o mesmo documento 3.0 e seguem as SPEC-001 a 006.
- **API registrada uma vez, sem gerar código:** o 2.0 é convertido em
  memória a cada abertura; nada é gravado além do instantâneo 2.0.
- **Nomes:** regra da SPEC-002 sem mudança (16).
- **MCP:** todas as operações viram tools, anotações pelo método (34).
- **Credenciais:** só para o host da base, pela regra de hoje; a base do
  2.0 só aceita `http`/`https` e `host` sem esquema, caminho nem
  credencial; nunca parâmetro de tool.
- **Bibliotecas:** `kin-openapi` v0.153.0 (`openapi2`, `openapi2conv`),
  nenhuma dependência nova (39).
- **`list`, `show`, `call` continuam;** só textos mudam.
- **Validação antes do envio:** a mesma, no documento convertido; lista
  pela forma que o validador conhece.
- **Apagar:** confirmação da CLI e anotação do MCP sem mudança.
- **Release:** nada; o Gitea é só do CI.

## Alternativas descartadas

- **Gravar o 3.0 convertido como instantâneo:** perde `swagger 2.0`, o
  `collectionFormat` e os `consumes`/`produces` globais, ou exige gravar
  marcas que uma spec 3.x poderia imitar.
- **Deixar a biblioteca resolver `$ref` externo depois da conversão:**
  parâmetro e resposta 2.0 externos chegam como 3.x e quebram (fonte de
  `ToV3WithLoader`, `ResolveRefsIn`).
- **Importar um pacote YAML para a junção:** muda o `go.mod` (39); o
  `openapi2.UnmarshalFromData` já lê YAML.
- **Ler toda spec como 2.0 primeiro para descobrir a versão:** dobra o
  custo das 3.x grandes (GitHub, 14 MB); a regex só o faz quando a chave
  aparece.
- **Marcar o 2.0 com texto em `Extensions`:** falsificável por uma spec;
  o tipo Go próprio não.
- **Gitea no homelab ou Petstore v2:** decisão 1.

## Riscos

- **Ida e volta do fragmento externo por `openapi2.T`** muda algum campo
  (ex.: `info` vazio acrescentado, chave tipada normalizada): sinal T04
  (14 com saídas diferentes); ação: navegar só pelas `Extensions` e pelos
  campos tipados conhecidos, ou levar à sessão principal (nunca
  dependência nova).
- **Gitea não declara `Link` na listagem:** sinal na sonda (T01); ação:
  parar e levar ao dono (36 não seria cumprível sem emenda).
- **Login do Gitea exige prefixo (`token <tok>`) no header `apiKey`:**
  sinal T01; ação: o e2e guarda o valor com o prefixo (valor puro, 30);
  se o `api login` recusar espaço no valor, levar à sessão principal.
- **Versão do Gitea sem `swagger.v1.json` no caminho esperado, ou admin
  por `docker exec` diferente:** sinal T01; ação: ajustar o script.
- **Validador recusar a lista juntada por vírgula em header/path com
  itens `integer`:** sinal T07; ação: ajustar só a cópia da validação.
- **Ordem de mapa na biblioteca** muda nomes ou mensagens entre execuções:
  sinal em testes rodados com `-count=20`; ação: ordenar antes.
- **Testes 3.x afetados pela emenda (A na P1):** só os que conferem o
  comportamento antigo de `servers`; listados no PR.

## Conferido

Só leitura (sem `go`, sem rede, sem docker): `internal/spec/spec.go`,
`internal/registry/registry.go`, `internal/invoke/invoke.go` (até a
validação), `internal/credential/credential.go` (esquemas, `Requires`,
`Origin`), `cmd/api.go` (`refresh`, `printEntry`), `cmd/auth.go`
(`staleCredential`), `e2e/*` por busca, `scripts/mealie-ci.sh`,
`.github/workflows/ci.yml`, `Makefile`, `go.mod`. Na `kin-openapi`
v0.153.0 (cache de módulos): `openapi2conv/openapi2_conv.go` inteiro até
`FromV3` (servers, parâmetros, `formData`, corpo, respostas, schemas,
segurança, `ToV3Ref`, `stripNonExtensions`), `openapi2/marsh.go`
(`UnmarshalFromData`, JSON e YAML), `openapi2.T.UnmarshalJSON` e
`MarshalJSON` (chaves desconhecidas em `Extensions`), campos `Ref` e
`CollectionFormat` de `openapi2`, `openapi3/content.go`
(`NewContentWithSchemaRef`: sem `consumes` → `*/*`),
`openapi3/internalize_refs.go` (`DefaultRefNameResolver`, aviso de
colisão). Texto das limitações da fatia 7 (trecho passado pela sessão
principal).

## Não conferido

- Nada de Gitea: versão estável atual, caminho da spec, `host`,
  `schemes`, `securityDefinitions`, `Link` declarado, comando de admin e
  forma do token (tudo vai para a sonda, T01).
- Se `openapi3filter` decodifica `spaceDelimited` e `pipeDelimited` em
  query na v0.153.0 (T07 confere; se não, entram na regra da cópia).
- Se o `api login` aceita valor com espaço (prefixo do Gitea).
- Nenhuma conversão rodou; tudo acima vem da leitura do código.
- Ida e volta de fragmento externo por `openapi2.T` (T04).
