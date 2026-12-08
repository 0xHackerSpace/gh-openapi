---
spec: SPEC-004
criado_em: 2026-12-08
atualizado_em: 2026-12-08
---

# Plano — SPEC-004

## Abordagem

Um pacote novo e mudanças pequenas nos de hoje, com dependência num só
sentido: `cmd` → `internal/mcpserver` → `internal/catalog`,
`internal/invoke`, `internal/spec`. O servidor MCP **não tem regra
própria** de nome, validação, credencial nem envio: o nome vem do
catálogo, a validação, a montagem e o envio vêm de `invoke.Prepare` e
`invoke.Send`, e a credencial vem de `keystore.Effective`, a mesma função
que a CLI chama. O que o pacote novo faz é só traduzir: entrada da tool →
`invoke.Input`, resultado de `invoke` → resultado da tool.

| Parte | Sabe | Não sabe |
|---|---|---|
| `internal/catalog` | nome da tool (forma MCP, encurtamento), segmento misto no nome | MCP, rede |
| `internal/spec` | tipo legível com `nullable` (3.0), texto sem caracteres de controle | MCP, terminal |
| `internal/invoke` | avisos por chamada (pattern, origem), `readOnly` sob composição, query `["array","null"]` | MCP, terminal, chaveiro |
| `internal/mcpserver` | tool de cada entrada do catálogo (nome, descrição, schema de entrada, anotações); argumentos → `invoke.Input`; resultado e erro da tool | chaveiro, terminal, flags |
| `cmd` | comando `gh openapi mcp <api>`, nome reservado, ajuda, nome da tool no `show` e na ajuda, avisos no stderr, precisão no `call -f` | regras de envio |

Dependência nova: `github.com/modelcontextprotocol/go-sdk` (decidida no
`CLAUDE.md`). Versão: **v1.9.0** está no cache de módulos local (tag de
2026-11-17, `go 1.25.0`, compatível com o `go 1.26.7` do repo); que seja a
mais recente **não foi conferido** (sem rede nesta etapa). T03 fixa a
versão estável mais recente e anota no PR as indiretas que entram (pelo
`go.mod` da v1.9.0: `google/jsonschema-go`, `segmentio/encoding`,
`yosida95/uritemplate`, e possivelmente `golang.org/x/oauth2` e
`golang-jwt/jwt`, conforme os pacotes importados). Só o pacote
`.../go-sdk/mcp` é importado.

### 1. Nome da tool (`internal/catalog`)

- **`Entry.Tool string`**, preenchido em `Build` **depois** dos apelidos:
  `ToolName(e.Words)`, já existente. Se passar de 64 caracteres (decisão
  3): `strings.TrimRight(nome[:55], "_") + "_" + hex(sha256(nome))[:8]`,
  sempre ≤ 64 e só `[a-z0-9_]`. O hash é do nome inteiro (que já é único,
  SPEC-002-10 e os apelidos conferem colisão pela forma MCP), então o
  curto é estável entre execuções e entre ordens de operações. `Build`
  confere que nenhum `Tool` se repete; se repetir (só por colisão de 32
  bits), o segundo em ordem de `METHOD /path` usa 16 dígitos do hash
  (`shortcut:` comentado no código). O comando gerado não muda.
- **Segmento misto** (decisão 4, emenda SPEC-002-07): em `basicNames`, a
  função `words` deixa de descartar o segmento com `{`: tira cada
  `{...}` do segmento e passa o resto por `norm`; se sobrar algo, é
  palavra (`report-{year}` → `report`; `{name}.json` → `json`; `{id}` →
  nada, como hoje). `isParam`, `isItem`, `shape` e o prefixo comum não
  mudam: o segmento segue contando como parâmetro para verbo, item e
  coleção. Nomes sem segmento misto ficam iguais (os testes de nome de
  hoje e o e2e da SPEC-002 conferem).
- `ToolName` continua a chave de colisão; nada mais muda em
  `applyAliases`.

### 2. Tipos e texto (`internal/spec`)

- **`nullable` da 3.0** (SPEC-004-30): `typeName` acrescenta `|null`
  quando `s.Value.Nullable` e o tipo não tem `null`. Com isso
  `catalog.Scalar` (via o tipo) e o `typeSet` de `cmd` passam a ver `null`
  sem código a mais: `null` aceito em `fieldValue`, `string|null` na
  ajuda e no `show`. `Scalar` olha `v.Type` direto e já é verdadeiro para
  escalar `nullable` (na 3.0 o `null` não entra no tipo), então a flag
  existe hoje; o teste confirma. A validação do corpo 3.0 já aceita `null`
  com `nullable` (kin-openapi); o teste confirma.
- **`Line` e `Text`** passam de `cmd` (`line`, `text`) para `internal/spec`,
  exportadas, para o servidor MCP limpar descrições com a mesma regra
  (SPEC-004-11). Em `cmd`, `line` e `text` viram `var line = spec.Line`,
  sem mexer nos chamadores.

### 3. Envio (`internal/invoke`)

**Avisos por chamada** (SPEC-004-21, 27). Hoje `Warn` é uma variável
global e `cmd` deduplica por processo; além disso a kin-openapi guarda o
pattern compilado num cache global por texto do pattern
(`openapi3.compiledPatterns`, `schema.go:38`, conferido na v0.153.0, e o
validador 3.0 só chama o compilador quando não está no cache,
`schema_3point0_validator.go:759`). Por isso o aviso hoje sai uma vez por
processo, e no MCP iria para a chamada errada. Mudança:

- `Warn` (global) sai. Os avisos de uma chamada (pattern não conferido e
  credencial não enviada por origem ou `http`) vão para uma lista **da
  chamada**: no estado que `Prepare` já guarda no contexto da requisição
  (`stateOf(req)`), lida por `func Warnings(req *http.Request) []string`;
  e, quando a validação recusa, em `ValidationError.Warnings`. Assinaturas
  de `Prepare` e `Send` e os campos de `Input` não mudam
  (`TestInputSemPular` segue).
- O aviso de pattern **não depende mais do compilador** chamado pela
  biblioteca: antes de validar, `Prepare` percorre os schemas que a
  chamada usa (parâmetros informados e o corpo, com `allOf`/`anyOf`/
  `oneOf`/`items`/`properties` e guarda de ciclo) e, para cada `pattern`
  que `regexp.Compile` (com a troca `\uXXXX` de hoje) recusa, acrescenta o
  aviso. `lenientRegex` continua devolvendo `matchAll` (nunca recusa
  valor), sem avisar. Resultado: o mesmo aviso em toda chamada que usa o
  pattern, sem estado entre chamadas. Os padrões recusados podem ficar
  num `sync.Map` por texto, só como cache de compilação.
- `cmd` imprime `aviso: <msg>` no stderr para cada aviso da chamada (sem
  deduplicar entre chamadas: cada processo da CLI faz uma chamada). Os dois
  testes que trocam `Warn` (`invoke/auth_test.go`, `invoke_test.go`) passam
  a ler `Warnings(req)`; é a única mudança em teste antigo de `invoke`.

**`readOnly` sob composição** (SPEC-004-32): `readOnlyMissing` desce, em
cada segmento do ponteiro, também pelos subschemas de `allOf`, `anyOf` e
`oneOf` (com guarda de ciclo), e só ignora o problema se a propriedade
achada for `readOnly`. Campo obrigatório que não é `readOnly` sob
composição segue exigido.

**Query `["array","null"]`** (SPEC-004-31): primeiro o teste (gerado,
`call` e tool, com `testdata` 3.1 no formato do `tagIds` do Immich). Se a
falha for na decodificação da kin-openapi (o tipo com `null` não é visto
como `array`), `validate` usa uma cópia rasa do parâmetro com o tipo sem
`null` só quando há valor informado (em query não há como mandar `null`).
A troca fica numa função com comentário `shortcut:` e passa pelo
`especialista-openapi`. Se a falha for em outro ponto, o implementador
registra a causa na tarefa e segue a mesma ideia no ponto certo.

**Precisão de inteiro** (SPEC-004-33): o envio já usa os bytes recebidos
(`Prepare` devolve `in.Body`). A perda está em quem monta o corpo:
`buildBody` (`call -f`) faz `json.Unmarshal` em `any` e reserializa
(float64). Passa a guardar `json.RawMessage` (valor JSON válido) ou a
string, como `genFlags.body` já faz. O comando gerado (`fieldValue`, `-f`)
já preserva os dígitos; os parâmetros vão como texto. No MCP os
argumentos são lidos como `json.RawMessage` (parte 4). A validação da
kin-openapi decodifica números em `float64`; o teste cobre `2^53+1` e
`9223372036854775807` com `format: int64` (ver Riscos).

### 4. Servidor (`internal/mcpserver`)

Nome do pacote para não sombrear o `mcp` do SDK. Usa o servidor de baixo
nível do SDK (`(*mcp.Server).AddTool(*mcp.Tool, mcp.ToolHandler)`), que
recebe os argumentos como `json.RawMessage` e **não** valida contra o
schema (a validação é a de `invoke`, a mesma da CLI). Conferir em T03 que
a versão escolhida se comporta assim; se o SDK validar por conta própria,
o schema de entrada tem de ser aceito pelo validador dele (ver Riscos).

```go
type Options struct {
    API     string
    Doc     *openapi3.T
    Base    string                                   // invoke.Base(doc, reg.Base, "")
    Catalog *catalog.Catalog
    Auth    func() (*credential.Credential, error)   // lido a cada chamada
}
func New(o Options) *mcp.Server                       // uma tool por entrada
```

- **Tools** (SPEC-004-08 a 16): uma por `catalog.Entry`, sem filtro.
  - Nome: `e.Tool`.
  - Descrição: `METHOD /path`, `spec.Line(summary)`, `spec.Text(description)`;
    para corpo não JSON, a linha `Corpo <media types>: formato não
    suportado; a chamada é recusada` (ou a variante opcional de GET e
    DELETE, como `commandHelp`).
  - Anotações (decisão 2): GET, HEAD, OPTIONS → `ReadOnlyHint: true`,
    `DestructiveHint: false`; DELETE, PUT, PATCH → `false`/`true`; POST e
    o resto (TRACE: `shortcut:`) → `false`/`false`. Sempre com ponteiro
    preenchido para `DestructiveHint` (explícito). Ver Riscos sobre
    `readOnlyHint` falso.
  - **Schema de entrada** (`schema.go`): objeto JSON Schema 2020-12 com
    uma propriedade por `catalog.Param` (menos `Credential`), e `body`
    quando `Body.Kind == BodyJSON`. Sem `additionalProperties` livre.
    - Nome da propriedade (ver D1): o nome original do parâmetro quando
      casa com `^[A-Za-z0-9_.-]{1,64}$`, não é `body` e não se repete
      entre `path`, `query` e `header`; senão `<in>_<norm(nome) com _>`.
      O mapa propriedade → parâmetro fica na tool. A descrição de cada
      propriedade traz `in` e o nome original.
    - Tipo, `enum`, `required`, `description`, `pattern`, limites e
      formato: do schema da spec, convertido por uma função que percorre o
      `openapi3.Schema` (não por `MarshalJSON` + remendo): `nullable`
      (3.0) → tipo com `null`; `exclusiveMinimum`/`Maximum` booleanos
      (3.0) → forma numérica; `$ref` para `#/components/schemas/X` →
      `#/$defs/X`, com o `$defs` da tool só com o que ela usa (cobre ciclo);
      outro `$ref` já resolvido é embutido com guarda de ciclo; palavras só
      do OpenAPI (`example`, `discriminator`, `xml`, `externalDocs`,
      `x-*`) saem. Propriedade `readOnly` sai do `required` do corpo, como
      na validação (SPEC-004-32).
    - Corpo obrigatório → `body` em `required` (SPEC-004-13).
    - Nada de entrada para credencial, header livre, servidor, simulação,
      confirmação ou para pular validação (SPEC-004-14): o schema só tem o
      que o catálogo dá.
- **Chamada** (SPEC-004-17 a 21, 26):
  1. `json.Unmarshal(raw, &map[string]json.RawMessage{})`. Chave que não é
     propriedade → erro `parâmetro desconhecido: <chave>` (sem valor).
  2. Parâmetro: string → texto; número → os dígitos como vieram; booleano
     → `true`/`false`; array de escalares → um valor por elemento; `null`
     → não informado; objeto → erro (fora de escopo, `deepObject`).
  3. `body` → `in.Body` com os bytes recebidos (sem reserializar).
  4. `in.Auth, err = o.Auth()` a cada chamada (SPEC-004-23).
  5. `invoke.Prepare(doc, e.Op, base, in)`; erro → resultado de erro. Para
     `ValidationError`, uma linha por problema com o **nome da
     propriedade** da tool (`body/<ponteiro>` no corpo) e a regra; o motivo
     de header já vem sem valor (SPEC-003-35, reuso de `headerReason`).
     `UnsupportedBodyError` → a mensagem dele.
  6. Sem confirmação nenhuma, também em DELETE (SPEC-004-20).
  7. `invoke.Send`; erro de rede ou redirect recusado → resultado de erro
     (`url.Error` já sai com `Redacted`).
  8. Resultado: texto `HTTP <status>` na primeira linha e o corpo da
     resposta como veio (sem reformatar); `IsError` quando `code >= 400`.
     Os avisos (`invoke.Warnings`, ou `ValidationError.Warnings`) vêm no
     fim, um por linha, `aviso: <msg>`, também nos resultados de erro.
  O handler **nunca** devolve `error` Go nem entra em pânico por entrada
  do agente: tudo vira `CallToolResult{IsError: true}` (SPEC-004-07).
  `recover` no handler transforma pânico inesperado em resultado de erro
  sem o valor da credencial.
- **Concorrência** (SPEC-004-21): nenhum estado mutável compartilhado
  entre chamadas: avisos no estado da requisição; cliente HTTP e
  `CheckRedirect` criados por `Send` a cada chamada (já é assim); catálogo
  e `doc` só lidos. O `Auth` de `cmd` serializa a leitura do chaveiro com
  um `sync.Mutex` (o mock da `go-keyring` v0.2.8 é um mapa sem trava,
  conferido em `keyring_mock.go`; o real passa por D-Bus). Se o SDK
  atende chamadas em paralelo não foi conferido; o teste roda com `-race`
  e chamadas de goroutines diferentes, e o resultado vale nos dois casos.

### 5. CLI (`cmd`)

- **`cmd/mcp.go`**: `gh openapi mcp <api>` (decisão 1).
  1. Um argumento só; `--help` mostra a ajuda (SPEC-004-05).
  2. `registry.ValidName(arg)` falha (caminho, URL) → erro `use o nome de
     uma API registrada (gh openapi api list)`; nome sem registro → a
     mensagem de SPEC-001-16 (SPEC-004-02). Código ≠ 0, nada no stdout.
  3. `apiCatalog(name)` (registro + apelidos; nada da origem remota,
     SPEC-004-06); apelidos recusados → aviso no stderr.
  4. `invoke.Base(doc, reg.Base, "")`.
  5. `Auth`: `effective(reg, doc)` sob `sync.Mutex`.
  6. `mcpserver.New(...).Run(ctx, &mcp.StdioTransport{})` com `ctx` que
     termina em `SIGINT`/`SIGTERM`; volta sem erro quando o cliente fecha.
  7. `out` de `cmd.Run` **não é usado** nesse caminho; nenhum `fmt.Print`;
     logger do SDK, se houver, no stderr (SPEC-004-03).
  Para teste e e2e, `func ServeMCP(ctx context.Context, api string, t mcp.Transport, stderr io.Writer) error`
  exportada, que o comando chama com `StdioTransport`.
- **Nome reservado** (SPEC-004-04, decisão 5): `ValidName` **não** ganha
  `mcp` (ele também decide se um argumento é nome em `Resolve`, e o
  registro antigo tem de seguir em `list`, `show`, `call` e `api`). Em
  `registry`, `ValidNewName(name)` = `ValidName` + recusa de `mcp` com a
  mensagem `nome reservado "mcp": é comando da extensão`; `api add` usa
  `ValidNewName`. `Run` trata `mcp` antes do `default`, então os comandos
  gerados de um registro `mcp` ficam inacessíveis. Aviso (stderr) em `api
  list` e `api show` quando existe registro `mcp`, e em `gh openapi mcp`
  quando o argumento não é registro e existe registro `mcp` (quem digita
  `gh openapi mcp recipes list` querendo o comando antigo): `a API
  registrada como "mcp" perdeu os comandos gerados; registre-a com outro
  nome (api add <novo> <origem>) e remova "mcp"`. `gh openapi mcp mcp`
  serve o registro antigo (ver D2).
- **Ajuda** (SPEC-004-05): linha `gh openapi mcp <api>` em `usageText`, e
  bloco "Servidor MCP" com: uma API por processo, stdio, tools com o nome
  do comando em `_`, anotações, credencial do login ou da variável, e o
  exemplo de cliente (`claude mcp add mealie -- gh openapi mcp mealie`).
  `README.md` com o mesmo.
- **Nome da tool** (SPEC-004-28): `commandHelp` e `showCommand` mostram
  `Tool MCP: <e.Tool>` sempre (com `(encurtado de <nome inteiro>)` quando
  for o caso).
- **Avisos**: `execute` imprime os avisos da chamada (parte 3) no
  `stderr`; o `init` com `seen` sai.
- **`call -f`** com `json.RawMessage` (parte 3).

### 6. Ponta a ponta (`e2e/mealie_test.go`, CI)

Novo `TestMCPNoMealie`, API `e2e-mcp`, `GH_CONFIG_DIR` temporário, mesma
regra de chaveiro do `TestLoginNoMealie` (real se houver, senão
`MockInit` com aviso no log). Cliente: o do próprio SDK
(`mcp.NewClient`), sem dependência a mais.

- **Em processo** (`cmd.ServeMCP` + `mcp.NewInMemoryTransports`), após
  `api add` pela URL da spec e `api login` pela entrada padrão (como hoje):
  - 34: `ListTools` devolve 288; anotações de `recipes_list` (só leitura)
    e da tool de `DELETE /api/recipes/{slug}` (destrutiva), e de uma
    PUT/PATCH (destrutiva) e uma POST (não); nenhuma propriedade com nome
    de header de credencial (`Authorization`) nem livre. Nomes como
    `token` ou `server` só são aceitos quando são parâmetro de path ou
    query que a própria spec declara (no Mealie, o `token` de
    compartilhamento de `households_mealplans_ical_get` e
    `utils_download_get`): é entrada da API (SPEC-004-12), não a
    credencial (SPEC-004-14).
  - 35: pelas tools, cria 7 receitas (nome único), lê o `id` de cada uma
    (`recipes_get`), lista com `search`; cria no plano de refeições uma
    entrada por dia de uma semana fixa no futuro distante (para não
    colidir com dado de outro teste); a tool de listagem do plano com
    `start_date`/`end_date` dessa semana devolve as sete com os `recipeId`
    certos; `t.Cleanup` apaga as entradas e as receitas pelas tools.
    Caminho, campos e nomes da tool do plano são achados por `METHOD
    /path` (ex.: `POST /api/households/mealplans`, a conferir na spec do
    `v3.32.0` em T15), não por nome fixo.
  - 36: chamada de `recipes_create` com `body` inválido (tipo errado) →
    `IsError` com o nome do campo, e o `total` de `recipes_list` antes e
    depois igual; `api logout` e variável vazia → `recipes_list` com
    `IsError` e `HTTP 401` (login e logout com o servidor no ar, sem
    reiniciar: cobre também SPEC-004-23 no Mealie).
  - 37: ao menos uma operação de cada verbo da spec do Mealie, **pelo
    comando gerado e pela tool**: `list`, `get`, `create`, `update`,
    `patch`, `delete` em receitas; `bulk-update` e `bulk-patch` em
    `/api/recipes` só com as receitas criadas pelo teste; `bulk-delete` em
    `/api/households/shopping/items` com itens de uma lista de compras
    criada pelo teste. O teste afirma antes que cada verbo existe na spec
    (lista os verbos de `c.Entries`) e falha se aparecer verbo novo sem
    amostra.
- **Processo separado** (SPEC-004-03 no binário real): `go build` do
  binário num diretório temporário e `mcp.CommandTransport` com
  `gh-openapi mcp e2e-mcp`, credencial pela variável
  `GH_OPENAPI_TOKEN_E2E_MCP` (o Mealie do CI é loopback `http`, que a
  variável aceita); `ListTools` e um `recipes_list` com sucesso. Qualquer
  byte fora do protocolo no stdout quebra o cliente: o teste falha.
- **38**: o e2e nunca imprime o token (`redact` de hoje em toda saída
  logada); o `mealie-ci.sh` já mascara o token no log (`::add-mask::`). O
  `verificador` procura o token no log do job (o valor não aparece: o
  GitHub o troca por `***`, então a busca é pelo `***` só onde se espera e
  pela ausência de `Authorization: Bearer` com valor).
- **CI**: nada novo no `ci.yml` além do que já existe (chaveiro e
  `make e2e`); o `go build` roda dentro do teste.

### 7. Manual no Mealie de teste do firepanda (`testador-real`)

Mealie de teste em `http://192.168.0.102:9925`, liberado pelo Ian para
esta fatia. O `testador-real` só cria, altera e apaga dados que ele mesmo
criou, não mexe em container nem volume, e nunca imprime o token. Passos:

1. `make build install` (ou o binário do branch), `api add
   mealie-teste <origem da spec>`; `api login mealie-teste` (ver D3:
   `http` fora de loopback).
2. `gh openapi mcp mealie-teste` configurado num cliente MCP real (ver
   D3); conferir no cliente: 288 tools (ou a contagem da versão desse
   Mealie, registrada), anotações de `recipes_list` e da de apagar.
3. Pelo agente: listar receitas, montar o cardápio de uma semana (uma
   entrada por dia, com receitas de teste que ele criou) e consultar o
   plano da semana.
4. Conferir pela API (`gh openapi mealie-teste households mealplans list
   ...`) as sete entradas e, se o Ian puder, a tela do planejador de
   refeições (SPEC-004-39: "aparecem na interface").
5. Apagar o que criou; registrar na issue: comandos, configuração do
   cliente (sem token), saída resumida, o que apareceu no Mealie, o que
   não foi verificado.
6. Rodar também `make e2e` contra esse Mealie
   (`MEALIE_URL`/`MEALIE_TOKEN` do Mealie de teste, pelo ambiente e sem
   eco), se a versão dele for a `v3.32.0`; se não for, anotar a versão e
   só o que divergir.

### 8. Revisão do `seguranca`

Obrigatória (credencial e rede). Foco:

- Nenhum caminho de argumento de tool chega a `in.Auth`, `in.Header` ou
  `Base`; o schema não tem entrada de credencial (T05, T06, T13).
- Sigilo: valor da credencial ausente da lista de tools, schemas,
  descrições, resultados, erros, avisos e stderr, inclusive em pânico
  recuperado e em `url.Error` (T13).
- stdout só com o protocolo (T08, T15).
- Avisos por chamada sem vazar entre chamadas; chaveiro serializado;
  `CheckRedirect` por chamada (T02, T07).
- `json.RawMessage` no corpo sem reserializar não abre injeção de header
  ou URL (o corpo só vai no corpo).
- Dependência nova e indiretas (T03).
- Recusa de `mcp` em registro novo sem quebrar a resolução do antigo
  (T09).

## Artefatos

| Arquivo | Ação | Papel |
|---|---|---|
| `internal/catalog/names.go` | alterar | Palavra da parte literal do segmento misto; nome curto da tool |
| `internal/catalog/catalog.go` | alterar | `Entry.Tool`; conferência de unicidade |
| `internal/catalog/catalog_test.go` | alterar | Segmento misto, nome > 64, unicidade e estabilidade |
| `internal/spec/spec.go` | alterar | `|null` com `nullable`; `Line` e `Text` exportadas |
| `internal/spec/spec_test.go` | alterar | `nullable` 3.0; `Line`/`Text` |
| `internal/invoke/invoke.go` | alterar | Avisos por chamada (`Warnings`, `ValidationError.Warnings`), varredura de pattern, `readOnly` sob composição, query `["array","null"]` |
| `internal/invoke/auth.go` | alterar | Aviso de origem/`http` para a lista da chamada |
| `internal/invoke/invoke_test.go`, `internal/invoke/auth_test.go` | alterar | Ler `Warnings(req)` no lugar de `Warn`; testes novos de 27, 31, 32, 33 |
| `internal/mcpserver/server.go` | criar | `Options`, `New`, handler da tool |
| `internal/mcpserver/schema.go` | criar | Schema de entrada a partir do catálogo e do schema da spec |
| `internal/mcpserver/server_test.go`, `schema_test.go` | criar | Cliente em memória do SDK + `httptest` |
| `internal/registry/registry.go` | alterar | `ValidNewName` com `mcp` |
| `internal/registry/registry_test.go` | alterar | `mcp` recusado em novo; `ValidName("mcp")` segue válido |
| `cmd/mcp.go` | criar | `gh openapi mcp <api>`, `ServeMCP` |
| `cmd/mcp_test.go` | criar | Comando, erro de nome, stdout, ajuda, equivalência gerado × tool, sigilo, login ao vivo |
| `cmd/cmd.go` | alterar | `case "mcp"`; texto de uso |
| `cmd/api.go` | alterar | `ValidNewName` no `add`; aviso de registro `mcp` em `list` e `show` |
| `cmd/generated.go` | alterar | `Tool MCP:` na ajuda; avisos da chamada; `line`/`text` de `spec` |
| `cmd/show.go` | alterar | `Tool MCP:` |
| `cmd/call.go` | alterar | `execute` imprime avisos da chamada; `buildBody` com `json.RawMessage` |
| `cmd/*_test.go` | alterar | Ajuste dos testes de aviso que dependiam de deduplicação (se houver) |
| `testdata/mcp.yaml` | criar | Spec 3.1: segmento misto, nome > 64, pattern não RE2 em parâmetro e corpo, query `["array","null"]`, `readOnly` obrigatório sob `allOf`/`anyOf`/`oneOf`, inteiro `int64`, corpo não JSON obrigatório e opcional em GET, parâmetro e campo `slug`, parâmetro chamado `body`, parâmetro com `[` no nome, header com `enum`, `$ref` cíclico, `bearer` |
| `testdata/mcp-30.yaml` | criar | Spec 3.0 com `nullable` em parâmetro, campo escalar, objeto e `exclusiveMinimum` booleano |
| `e2e/mealie_test.go` | alterar | `TestMCPNoMealie` (34 a 38) |
| `README.md` | alterar | Servidor MCP, configuração no cliente, nome curto, `mcp` reservado |
| `go.mod`, `go.sum` | alterar | `github.com/modelcontextprotocol/go-sdk` e indiretas |
| `docs/specs/SPEC-001-registrar-api/spec.md`, `SPEC-002-comandos-gerados/spec.md` | já feito | Notas de emenda em 001-09 e 002-07 (commit da aprovação) |

## Cobertura dos critérios

"Unit" = `go test ./...` (com `-race` nos pacotes `mcpserver`, `invoke` e
`cmd` em T07 e T16); "e2e" = `make e2e` contra o Mealie `v3.32.0` do CI.
Testes nunca usam o chaveiro do sistema: `keyring.MockInit()` no
`TestMain` (já em `cmd`; novo em `mcpserver` não é preciso, ele não lê
chaveiro); o e2e segue a regra do `TestLoginNoMealie`. Os 40 critérios
estão aqui (01 a 40).

| Critério | Como é satisfeito | Como é verificado |
|---|---|---|
| SPEC-004-01 | `cmd/mcp.go` + `mcpserver.New` + `StdioTransport` | Unit (T08): `ServeMCP` com transporte em memória, cliente do SDK lista e chama uma tool contra `httptest`. e2e (T15): binário real por `CommandTransport` |
| SPEC-004-02 | `ValidName` e `registry.Get` antes de servir | Unit (T08): nome não registrado → código ≠ 0, mensagem de SPEC-001-16; `./x.yaml` e `https://...` recusados; `out` vazio |
| SPEC-004-03 | Caminho do `mcp` sem `out`; avisos e logs no `stderr` | Unit (T08): `ServeMCP` sobre um par de pipes; cada linha do lado do servidor é JSON-RPC válido, inclusive com aviso de apelido recusado e de pattern; o `out` de `Run` fica vazio. e2e (T15): processo separado |
| SPEC-004-04 | `registry.ValidNewName`; `case "mcp"` em `Run`; avisos | Unit (T09): `api add mcp` recusado; registro `mcp` gravado direto no diretório (como versão antiga) segue em `list`, `show`, `call` e `api show`, com aviso; `gh openapi mcp recipes list` com esse registro → erro e aviso para renomear; `ValidName("mcp")` nil |
| SPEC-004-05 | `usageText`, `--help` do `mcp`, `README.md` | Unit (T14): ajuda geral cita `gh openapi mcp <api>` e o exemplo de cliente; `gh openapi mcp --help` idem; leitura do `revisor` |
| SPEC-004-06 | `apiCatalog` (registro + apelidos) ao iniciar | Unit (T08): origem `httptest` com contador: zero requisições ao subir e listar; depois de `api refresh` (spec nova) e de mudar o arquivo de apelidos, servidor novo mostra a tool nova e o apelido, o antigo segue igual |
| SPEC-004-07 | Handler sempre `IsError`, `recover` | Unit (T06): validação, rede (porta fechada), redirect recusado, 500, corpo não JSON, argumento desconhecido; depois de cada um, chamada válida responde |
| SPEC-004-08 | Uma tool por `catalog.Entry` | Unit (T05): `len(tools) == len(c.Entries)` em `mcp.yaml`, `nomes.yaml`, `auth.yaml`, incluindo corpo não JSON e operação com `security`. e2e (T15): 288 |
| SPEC-004-09 | `e.Tool` = `ToolName(e.Words)` | Unit (T05): `recipes_list` e `recipes_exports_get_by_slug` na fixture de nomes do Mealie de hoje; apelido vira nome da tool. e2e (T15): os dois nomes no Mealie |
| SPEC-004-10 | Hash do nome inteiro; unicidade conferida em `Build` | Unit (T01): duas montagens com ordem de operações trocada dão os mesmos nomes; nenhum repetido em todas as fixtures |
| SPEC-004-11 | `spec.Line`/`spec.Text` na descrição | Unit (T05): `METHOD /path`, resumo e descrição presentes; ESC e `\r` da spec somem |
| SPEC-004-12 | `schema.go`, propriedades dos parâmetros sem `Credential` | Unit (T04): tipo, `required`, `enum`, descrição de path, query e header; `Authorization` de `auth.yaml` ausente; nome com `[` vira `<in>_...` com o nome original na descrição |
| SPEC-004-13 | `body` com o schema convertido; `required` | Unit (T04): `body` objeto com as propriedades da spec; obrigatório quando o corpo é; `slug` parâmetro e `body.slug` coexistem; parâmetro chamado `body` não colide. Unit (T06): chamada com os dois chega ao `httptest` com `slug` no caminho e no corpo |
| SPEC-004-14 | Schema só do catálogo; `additionalProperties: false`; chave desconhecida recusada | Unit (T04): nenhuma propriedade `server`, `header(s)`, `dry_run`, `yes`, `authorization`, `token`; Unit (T06): `{"Authorization": "x"}` e `{"server": "..."}` → erro sem requisição |
| SPEC-004-15 | Anotações por método (decisão 2) | Unit (T05): GET, HEAD, OPTIONS, POST, PUT, PATCH, DELETE e `bulk-delete` com os dois valores; JSON da lista de tools com `destructiveHint` presente em todas e `readOnlyHint` conforme Riscos. e2e (T15) |
| SPEC-004-16 | Tool existe; descrição; `UnsupportedBodyError` | Unit (T05, T06): corpo `multipart` obrigatório → tool existe, descrição cita o formato, chamada é erro e `httptest` sem requisição; GET com corpo não JSON opcional e sem `body` → enviada |
| SPEC-004-17 | Mesmo `invoke.Prepare`/`Send` | Unit (T11): `httptest` grava a requisição do comando gerado e da tool com os mesmos valores (path, query repetida, header, corpo); método, URL e headers iguais (fora `User-Agent`, se houver), corpo igual como JSON |
| SPEC-004-18 | `ValidationError` → resultado com propriedade e regra | Unit (T06): obrigatório ausente, tipo, `enum`, `maxLength` em parâmetro e no corpo; `httptest` sem requisição; texto cita a propriedade e a regra |
| SPEC-004-19 | Resultado `HTTP <status>` + corpo; `IsError` ≥ 400 | Unit (T06): 200 com JSON, 204 vazio, 404 e 500 com corpo |
| SPEC-004-20 | Handler sem confirmação | Unit (T06): tool de DELETE chega ao `httptest` sem entrada do terminal (`isTerminal` falso) |
| SPEC-004-21 | Sem estado compartilhado; avisos na requisição; chaveiro sob trava | Unit (T07, `-race`): 20 chamadas simultâneas a tools diferentes, metade com pattern não RE2 e metade sem, com valores distintos ecoados pelo `httptest`: cada resultado tem o próprio corpo e só os próprios avisos |
| SPEC-004-22 | `Auth` → `keystore.Effective`; `invoke` como na CLI | Unit (T12, `MockInit`): login → `Bearer` no `httptest`; variável → idem; outra origem (`--server` não existe na tool: base do registro com origem presa diferente) → sem credencial e aviso no resultado; `security: []` → sem; redirect para outra origem recusado; sem credencial da API e host conhecido do `gh` → regra do PR #7 (teste de `invoke` já cobre; aqui uma chamada pela tool) |
| SPEC-004-23 | `Auth` lido a cada chamada | Unit (T12): servidor no ar; chamada sem credencial; `keystore.Save`; chamada seguinte com; `keystore.Delete`; seguinte sem. e2e (T15): logout com o servidor no ar → 401 |
| SPEC-004-24 | Servidor não exige credencial para subir | Unit (T12): sem item e sem variável, lista as tools; `httptest` responde 401 → `IsError` com `HTTP 401` e o corpo. e2e (T15) |
| SPEC-004-25 | Credencial só em `invoke`; mensagens sem valor | Unit (T13): sentinelas no chaveiro (mock), na variável e no `gh` (`GH_ENTERPRISE_TOKEN`); varre JSON da lista de tools, de cada resultado (sucesso, validação, header inválido, redirect recusado, rede, 401) e o `stderr` capturado: nenhum sentinela |
| SPEC-004-26 | `headerReason` de `invoke` | Unit (T06): header com `enum` e `pattern` com valor sentinela → erro cita a propriedade e a regra, sem o sentinela |
| SPEC-004-27 | Varredura de pattern por chamada (parte 3) | Unit (T02): mesma operação chamada duas vezes no mesmo processo → aviso nas duas, em `Warnings(req)` e em `ValidationError.Warnings`. Unit (T10): dois `cmd.Run` seguidos (gerado e `call`) → aviso no stderr nos dois. Unit (T07): segunda chamada da mesma tool no mesmo servidor tem o aviso |
| SPEC-004-28 | `Entry.Tool` curto; `Tool MCP:` em `show` e ajuda | Unit (T01): nome de 80 caracteres → 64, só `[a-z0-9_]`, estável, distinto de outro com o mesmo começo; comando gerado inteiro. Unit (T10): `show` e `--help` com `Tool MCP:` e `(encurtado de ...)` |
| SPEC-004-29 | `words` com a parte literal (decisão 4) | Unit (T01): `/report-{year}` → `report ...`; `/files/{name}.json` → `files json ...`; `{id}` sozinho segue sem palavra; testes de nome atuais sem mudança. e2e (T15): nomes conferidos pelo e2e da SPEC-002 iguais |
| SPEC-004-30 | `|null` em `typeName`; conversão no schema da tool | Unit (T04, T10): em `mcp-30.yaml`, parâmetro e campo escalar `nullable` com flag, `string|null` na ajuda e no `show`, tipo `["string","null"]` na tool; `--campo null` e `{"campo": null}` no corpo aceitos; objeto `nullable` sem flag |
| SPEC-004-31 | Teste primeiro; cópia do parâmetro sem `null` se for na kin | Unit (T02): `?tagIds=a&tagIds=b` aceito em `Prepare`; valor fora do `items` recusado. Unit (T10): gerado (flag repetida) e `call -p`. Unit (T06): tool com array |
| SPEC-004-32 | `readOnlyMissing` desce por composição | Unit (T02): `readOnly` obrigatório sob `allOf`, `anyOf`, `oneOf` omitido → envia; obrigatório não `readOnly` sob composição omitido → recusa |
| SPEC-004-33 | `buildBody` com `RawMessage`; argumentos `RawMessage` | Unit (T10): `call -f n=9007199254740993` e gerado `--n` e `-f` chegam com os mesmos dígitos ao `httptest`; idem `9223372036854775807` com `format: int64`; parâmetro de query idem. Unit (T06): tool com os dois no corpo e em parâmetro |
| SPEC-004-34 | `TestMCPNoMealie`, em processo | e2e (T15) |
| SPEC-004-35 | Idem; plano de refeições achado por `METHOD /path` | e2e (T15) |
| SPEC-004-36 | Idem; contagem antes e depois; logout | e2e (T15) |
| SPEC-004-37 | Amostra por verbo, gerado e tool | e2e (T15): lista de verbos tirada do catálogo do Mealie confere com as amostras |
| SPEC-004-38 | `redact`; máscara do `mealie-ci.sh` | e2e (T15) + `verificador` lê o log do job (T16) |
| SPEC-004-39 | Parte 7 | Manual (T17, `testador-real`), evidência na issue |
| SPEC-004-40 | Mudanças restritas | Unit (T16): suíte inteira; diff em testes antigos limitado a: leitura de `Warnings` no lugar de `Warn` (2 testes de `invoke`) e o que T10 registrar; `git diff main -- go.mod` só com o SDK e indiretas |

### Lacunas conhecidas

- **Cliente MCP real** (39): o e2e usa o cliente do SDK, não um cliente de
  mercado; o comportamento com o Claude Code (limite de nome, propriedades,
  tamanho da lista) fica no manual.
- **Mealie do firepanda em `http` fora de loopback:** pela SPEC-003-39 a
  variável nunca vai por `http` fora de loopback, e o login só confirma
  `http` em terminal. Ver D3.
- **Paralelismo do SDK:** não conferido se ele atende chamadas em paralelo
  (Notas da spec). O teste de 21 vale nos dois casos, mas não prova
  paralelismo.
- **3.1 e o cache de pattern:** o cache global conferido é do validador
  3.0; o caminho 2020-12 (3.1, `santhosh-tekuri/jsonschema`) não foi lido.
  A varredura própria (parte 3) independe dos dois.
- **Tela do Mealie** (39): o `testador-real` confere pela API; a tela, só
  se o Ian olhar.

## Decisões técnicas para o dono (D1 a D4)

**Decididas pelo Ian em 2026-12-08, todas como recomendado (A)**, com um
ajuste em D3:

- **D1 (A):** propriedades planas com o nome original, corpo em `body`,
  `<in>_<nome>` só em colisão ou caractere inválido.
- **D2 (A):** `gh openapi mcp mcp` serve o registro antigo.
- **D3 (A, ajustada):** o `testador-real` faz `api login` num pty com
  chaveiro isolado (não o do desktop), confirmando o `http` fora de
  loopback no próprio login; **sem túnel SSH**. T17 segue assim.
- **D4 (A):** aceitar que o SDK omita `readOnlyHint` falso e ajustar o
  texto de SPEC-004-15; `destructiveHint` sempre explícito. Na
  implementação (T03) a v1.9.1 do SDK **não** omite: o campo
  `ReadOnlyHint bool` tem a tag `json:"readOnlyHint"`, sem `omitempty`,
  então as duas anotações saem explícitas e o texto de 15 fica como está.

Texto original das opções:

- **D1 — Nome das propriedades da tool.** Nome original do parâmetro
  quando seguro (`^[A-Za-z0-9_.-]{1,64}$`, que é o que clientes como o da
  Anthropic aceitam em chave de propriedade, a conferir), corpo em `body`,
  e `<in>_<nome>` só em colisão ou caractere fora disso. Alternativa:
  agrupar (`path`, `query`, `header`, `body`), sem colisão nunca, mas mais
  aninhado para o agente. **Recomendação: plano.**
- **D2 — `gh openapi mcp mcp`.** Registro antigo chamado `mcp` pode ser
  servido (é registro; a decisão 5 só tira os comandos gerados).
  Alternativa: recusar. **Recomendação: servir.**
- **D3 — Teste real no firepanda.** O Mealie de teste é `http` fora de
  loopback: a variável não serve (SPEC-003-39) e o login exige terminal.
  Opções: (a) túnel SSH para `127.0.0.1` e registro pela loopback; (b) o
  Ian faz `api login` uma vez, no terminal, na máquina do teste. Cliente
  MCP real: `claude -p` com `--mcp-config` rodado pelo `testador-real`,
  ou o Ian liga no Claude Code dele. Token do Mealie de teste: quem
  fornece. **Recomendação: (a) + `claude -p`; token pelo Ian, fora do
  chat.**
- **D4 — `readOnlyHint` falso explícito.** Se o SDK omitir `readOnlyHint`
  quando falso (campo `bool` com `omitempty`, a conferir), "todas as
  anotações explícitas" (15) não sai sem contornar o SDK. O padrão do MCP
  para ausência é falso. **Recomendação: aceitar a omissão e ajustar o
  texto de 15**; `destructiveHint` segue sempre explícito.

## Conformidade com o briefing

- **Mesma fonte, mesmas regras:** nome do catálogo, validação e envio de
  `invoke`, credencial de `keystore.Effective`; o pacote MCP só traduz
  (parte 4). Nada de regra copiada.
- **Todas as operações viram tools, filtro do cliente:** uma por entrada,
  inclusive corpo não suportado (08, 16).
- **Nome com `_`:** `catalog.ToolName`, já usado como chave de colisão
  desde a SPEC-002; encurtamento só na tool (decisão 3).
- **Anotações do método:** decisão 2.
- **Credencial:** nunca parâmetro de tool; só para a origem presa; login e
  variável como na CLI (22 a 25).
- **Validação antes do envio:** a de `invoke`, sem como pular (14, 18).
- **DELETE no MCP só com a anotação:** sem confirmação (20).
- **Bibliotecas:** só `github.com/modelcontextprotocol/go-sdk` nova
  (decidida); nada de `evcc-io/openapi-mcp` nem gerador; cliente de teste
  é o do próprio SDK.
- **`list`, `show`, `call` continuam;** mudanças só as de 04 e 27 a 33
  (40).

## Alternativas descartadas

- **`mcp.AddTool` genérico com struct de entrada:** exige um tipo Go por
  operação; as tools nascem da spec em tempo de execução.
- **Validação de argumentos pelo SDK:** seria a segunda regra de
  validação, com mensagens e limites diferentes da CLI.
- **`MarshalJSON` do schema da kin-openapi + remendo:** o `$ref` sai
  apontando para `#/components`, que não existe na tool, e `nullable` e
  booleanos da 3.0 ficam.
- **Manter `Warn` global com trava:** a trava não diz de qual chamada é o
  aviso, e o cache de pattern da kin-openapi ainda o esconde na segunda
  chamada.
- **Pôr `mcp` em `ValidName`:** `Resolve` deixaria de achar o registro
  antigo em `list`, `show`, `call` e `api` (contra a decisão 5).
- **Nome curto por corte simples ou contador:** corte colide; contador
  depende da ordem.
- **Resultado com o corpo reformatado (`json.Indent`):** gasta tokens do
  agente sem informação nova.

## Riscos

- **Credencial em tool ou resultado** é o risco central. Mitigação: o
  schema só tem o que o catálogo dá (sem `Credential`), chave desconhecida
  recusada, `in.Auth` só do código, varredura de sentinelas (T13), revisão
  do `seguranca`. Sinal: T13 vermelho.
- **stdout sujo** (um `fmt.Print`, log do SDK) quebra o cliente. Sinal: o
  teste de pipes (T08) e o processo separado do e2e.
- **SDK valida argumentos ou rejeita o schema** (palavras da 2020-12 que o
  `google/jsonschema-go` não aceite, `$defs` grande): sinal em T03/T05; ação:
  voltar à sessão principal antes de mudar o desenho.
- **`readOnlyHint` omitido quando falso:** D4.
- **Lista de tools grande:** 288 tools com `$defs` por tool podem pesar no
  cliente. Sinal: o manual (39); medir o tamanho da resposta de
  `tools/list` no e2e e registrar no PR.
- **Precisão na validação:** a kin-openapi decodifica número em `float64`;
  `9223372036854775807` vira `2^63` e pode falhar `format: int64` antes do
  envio. Sinal: T10. Ação: `especialista-openapi`; se for da biblioteca,
  registrar e voltar à sessão principal (não trocar a regra de validação).
- **Query `["array","null"]`** pode exigir a cópia do parâmetro (parte 3):
  passa pelo `especialista-openapi`.
- **Plano de refeições do Mealie `v3.32.0`:** caminho e campos (`date`,
  `entryType`, `recipeId`, filtro por data) não conferidos. Sinal: T15.
- **Segmento misto no Mealie:** se houver, nomes mudam (decisão 4). Sinal:
  e2e da SPEC-002; ação: listar no PR.
- **Mock do chaveiro sem trava:** coberto pela trava em `cmd`; sinal:
  `-race` em T07/T12.
- **Testes de aviso antigos** mudam de forma (ler `Warnings`). Anotar no
  PR.

## Conferido

Só leitura de código, especificações e cache de módulos (sem rede, sem
docker, sem `go`): `internal/catalog` (`catalog.go`, `names.go`,
`aliases.go`), `internal/invoke/invoke.go`, `internal/spec/spec.go`
(`TypeName`, `Enum`), `internal/registry/registry.go` (`reserved`,
`ValidName`, `Resolve`), `cmd/cmd.go`, `cmd/generated.go`, `cmd/call.go`,
`cmd/show.go`, `cmd/auth.go`, `e2e/mealie_test.go`, `ci.yml`,
`scripts/mealie-ci.sh`, `go.mod`.

- `go-sdk` v1.9.0 e v1.8.0 no cache local; `go.mod` da v1.9.0 lido.
- Cache global de pattern da kin-openapi v0.153.0 (`schema.go:38`,
  `schema_3point0_validator.go:759`).
- `invoke.Warn` é global e `cmd` deduplica por processo; o aviso de origem
  da credencial também passa por ele.
- `buildBody` (`call -f`) reserializa por `any` (perde dígitos acima de
  2^53); `genFlags.body` e `fieldValue` preservam.
- `ValidName` decide também, em `Resolve`, se o argumento é nome.
- Mock da `go-keyring` v0.2.8 sem trava.
- Token do CI mascarado no log (`::add-mask::`).

## Não conferido

- Versão mais recente do SDK; API de baixo nível (`AddTool`,
  `ToolHandler`, `CallToolParamsRaw`, `ToolAnnotations`,
  `NewInMemoryTransports`, `CommandTransport`) na versão escolhida; se ele
  valida argumentos; paralelismo; `omitempty` de `readOnlyHint`.
- Regras de nome de propriedade dos clientes MCP (Claude Code).
- Spec do Mealie `v3.32.0`: plano de refeições, segmento misto, nomes >
  64, operações para `bulk-update`/`bulk-patch`/`bulk-delete`.
- Texto da issue #10 (os itens vêm da spec).
- Mealie do firepanda: versão, acesso e token.
