---
spec: SPEC-005
criado_em: 2026-12-08
atualizado_em: 2026-12-08
---

# Plano — SPEC-005

## Abordagem

Um só motor de paginação, em `internal/invoke`, chamado pelo comando
gerado, pelo `call` e pela tool. Ele não monta a primeira requisição (essa
continua sendo a de `invoke.Prepare`, com validação e credencial) nem sabe
de terminal, flag ou MCP: recebe a requisição preparada, segue as páginas
com `invoke.Send` e devolve itens, resumo e motivo de parada. Os tetos de
tamanho e de tempo entram em `invoke.Send`, então valem para toda chamada,
paginada ou não, nas três interfaces. Nenhuma dependência nova: `net/http`,
`net/url`, `encoding/json` e `context` da biblioteca padrão.

| Parte | Sabe | Não sabe |
|---|---|---|
| `internal/spec` | se a operação é paginável (onde está o `next`, onde estão os itens) | rede, terminal, MCP |
| `internal/invoke` | envio com teto de bytes e de tempo e com o contexto de quem chama; motor de páginas (seguir, origem, repetida, tetos, corte por bytes, resumo) | terminal, flags, MCP |
| `internal/mcpserver` | entrada booleana da tool, tetos da tool, contexto da chamada, resultado com resumo, teto de 256 KiB sem paginar | terminal, flags |
| `cmd` | flags `--paginate`, `--max-pages`, `--max-items` (com o nome alternativo em colisão), ajuda, `show`, `--dry-run`, saída (lista no stdout, resumo no stderr), código de saída | regra de página |

### 1. Paginável (`internal/spec/paging.go`)

```go
type Paging struct {
    Next  string // "body": campo next do objeto; "link": header Link rel="next"
    Items string // propriedade lista do objeto; "" quando a resposta é a lista
}
func Pageable(op Operation) (Paging, bool)
```

- Só GET. Resposta de sucesso: o menor código `2xx` declarado (ou `2XX`),
  com conteúdo JSON (`JSONMediaType`, já existente).
- Schema da resposta já resolvido pela kin-openapi. Propriedades de
  primeiro nível do objeto, inclusive as que vêm de `allOf` (reuso da
  ideia de `property` de `invoke`, com guarda de ciclo).
- `Next`: `"body"` se o objeto declara a propriedade `next`; senão
  `"link"` se a resposta declara o header `Link` (nome sem caixa). Sem
  nenhum dos dois: não paginável.
- `Items`: a própria resposta quando o tipo inclui `array`; senão a
  **única** propriedade de primeiro nível cujo tipo inclui `array`
  (`items` no Mealie, `results` no NetBox). Zero ou mais de uma: não
  paginável.
- Mealie: `next` é `anyOf [string, null]` e os itens são `items`
  (conferido na spec de referência). NetBox: `Paginated*List` com
  `count`, `next` (`string`, `nullable`, `format: uri`), `previous`,
  `results` (conferido em `PaginatedASNList`; o de devices segue o mesmo
  molde, a conferir no teste com a fixture).

### 2. Envio com tetos e contexto (`internal/invoke`)

- `var Timeout = 30 * time.Second` e `var MaxBody int64 = 10 << 20`,
  trocáveis em teste como `Transport`.
- `Send` (assinatura igual): `ctx, cancel := context.WithTimeout(req.Context(), Timeout)`
  com o estado da chamada preservado (o `ctx` deriva do da requisição);
  `cancel` só depois de ler o corpo. O corpo é lido por
  `io.LimitReader(r.Body, MaxBody+1)`; passou de `MaxBody` → erro
  `*TooLargeError` com o status recebido: `a resposta passou de 10 MiB
  (teto por resposta); a extensão parou de ler. A requisição foi enviada
  (HTTP 200 OK)`. Prazo estourado (o `ctx` de `Send`, não o de quem
  chama) → `a API não respondeu em 30 s (teto por requisição); nada foi
  reenviado`, e em método que não é GET/HEAD/OPTIONS acrescenta `a
  requisição pode ter chegado à API`. Cancelamento de quem chama →
  `chamada cancelada; nada foi reenviado`. Nada é retentado.
- `func WithContext(req *http.Request, ctx context.Context) *http.Request`:
  troca o contexto mantendo o estado da chamada (`stateKey`). É o que o
  handler MCP usa para a requisição seguir o cancelamento da tool; o
  `req.WithContext` comum perderia a decisão da credencial.
- O SDK MCP v1.9.1 cancela o contexto do handler quando o cliente manda
  `notifications/cancelled` e quando a leitura da conexão falha
  (`internal/jsonrpc2/conn.go`, `cancelIncoming` e o laço que cancela
  `incomingByID` no fim da leitura; conferido na leitura do código, sem
  rodar). Com o contexto do handler na requisição, 32 e 33 não precisam
  de mais nada; o teste confirma.

### 3. Motor de páginas (`internal/invoke/pages.go`)

```go
type Limits struct{ Pages, Items, Bytes int } // Bytes 0 = sem teto (CLI)
var (
    CLILimits  = Limits{Pages: 100, Items: 10000}
    ToolLimits = Limits{Pages: 20, Items: 1000, Bytes: 256 << 10}
)
type Pages struct {
    Items  []json.RawMessage // na ordem recebida, bytes como vieram
    Count  int               // páginas lidas com sucesso
    Stop   string            // motivo de parada (texto do resumo)
    Next   string            // URL para continuar (teto ou corte), redigida
    Skip   int               // itens dessa URL que já vieram (corte no meio da página)
    Failed *Response         // HTTP >= 400 na página Count+1 (status, código, corpo)
    Err    error             // rede, tempo, tamanho, origem, repetida, formato
}
func Paginate(ctx context.Context, first *http.Request, p spec.Paging, lim Limits) *Pages
func (p *Pages) List() []byte       // [item,item,...] compacto
func (p *Pages) Summary() []string  // linhas do resumo, iguais na CLI e na tool
func (p *Pages) OK() bool           // fim ou teto: sem Failed e sem Err
```

Laço, com `seen` = URLs absolutas já pedidas:

1. Antes de cada página: `ctx.Err()` → para (cancelada) sem pedir.
2. Página 1 = `first` (a de `Prepare`). Página N > 1 = `first.Clone(ctx)`
   com `URL` trocada e `Host` vazio: mesmos headers (`-H`, credencial já
   decidida), mesmo estado da chamada. Cada página vai por `Send`
   (`WithContext(req, ctx)`), então tempo, teto de bytes, `CheckRedirect`
   da origem presa e a regra do token do `gh` (cliente por host) valem em
   cada uma, sem regra copiada.
3. Resposta `>= 400` → `Failed`, para. Erro de `Send` → `Err`, para.
4. Corpo não JSON, sem a propriedade `Items`, ou `Items` que não é lista →
   `Err` (`a página N não tem o formato da spec: ...`), para.
5. Itens: acrescentados um a um; antes de cada um, confere o teto de itens
   e, com `lim.Bytes`, o tamanho da lista compacta com ele. Não cabe →
   para por teto, sem erro: `Next` = URL desta página e `Skip` = quantos
   dela já entraram (ou a próxima URL e `Skip` 0 se o corte caiu no fim da
   página). Primeiro item de todos maior que `lim.Bytes` → `Err` (`o
   primeiro item tem N bytes, acima do teto de 256 KiB`).
6. Página sem itens → fim.
7. Próximo link: `Next == "body"` → campo `next` do objeto (`null`,
   ausente ou `""` → fim; não texto → `Err`); `"link"` → `Link` com
   `rel="next"` (parser próprio, pequeno: vários headers, vários valores
   separados por vírgula, `rel` com mais de um valor; sem o rel → fim).
8. Resolver o link pela URL da página que o trouxe
   (`URL.ResolveReference`); para link que começa com `/` isso é a origem
   da API, como a spec pede. Depois, a completação do D1 (decidido): link
   que começa com `/` (não `//`), cujo caminho não é o da primeira
   requisição e é o fim dele (`/recipes` em `/api/recipes`), ganha o
   prefixo que falta. Só o caminho muda; a origem é conferida no passo 9,
   depois da completação.
9. Recusas, antes de qualquer requisição ao link: esquema que não é
   `http`/`https`; usuário ou senha na URL; origem (`credential.Origin`)
   diferente da de `first` → `Err` `a API indicou a próxima página em
   <esquema://host:porta>, fora da origem <origem>; nada foi pedido lá`
   (só a origem, nunca caminho ou query); URL em `seen` → `Err` `a API
   indicou de novo a página <URL redigida>, já buscada`.
10. `Count == lim.Pages` e há próximo link → para por teto, `Next` = o
    link. Assim nenhuma busca faz mais que `lim.Pages` requisições.

`Summary` (mesmas linhas nas três interfaces, 22, 23):
`páginas: N; itens: M; parou: <motivo>`; com `Next`: `para continuar:
<URL> (query: page=3, perPage=2)` e, com `Skip`, `descarte os primeiros K
itens dessa página`; com `Failed` ou `Err`: `falhou: página N+1
(<URL>): <motivo>` (status e até 1 KiB do corpo, por `spec.Line`). As URLs
saem por `Redacted()`; e, quando a credencial foi anexada, qualquer
ocorrência do valor dela no texto vira `***` (defesa contra API que ecoa o
token no link; 17).

### 4. CLI (`cmd`)

**Flags.** Nos comandos gerados de operação paginável: `--paginate`
(bool), `--max-pages N` e `--max-items N` (int ≥ 1, padrão de
`CLILimits`; só junto com `--paginate`, senão erro sem enviar). Nome em
colisão (SPEC-005-07): se `paginate`, `max-pages` ou `max-items` já é
flag de parâmetro ou campo da operação, o parâmetro fica com ele e a
flag de paginação vira `openapi-<nome>` (e `-2`, `-3`... se ainda
colidir); a escolha depende só das flags da operação, então é a mesma em
toda execução. `catalog.fixedFlags` **não** muda (pôr os nomes lá tiraria
a flag de um parâmetro de mesmo nome). Nas specs de referência nenhum
parâmetro ou campo se chama `paginate`, `max-pages`, `max_pages`,
`maxPages`, `max-items`, `max_items`, `all_pages` ou `allPages`
(conferido por busca nas oito specs). Em operação **não** paginável as
três flags existem ocultas (fora da ajuda) só para recusar: `a operação
<METHOD /path> não é paginável (a spec não declara next nem Link); nada
foi enviado` (03); se a operação tem parâmetro com esse nome, a flag é
dele e nada muda.

**`call`**: as mesmas três flags fixas (sem colisão: parâmetros vão por
`-p`). `--paginate` em operação não paginável (GET ou não) → o mesmo erro,
sem enviar (05).

**`execute`** ganha os valores de paginação (`*invoke.Limits`, nil = sem
paginar) e:

- `--dry-run` com `--paginate`: mostra a primeira requisição como hoje e
  uma linha `com --paginate: seguiria as páginas indicadas pela API (até
  N páginas e M itens)`; nada é enviado (09).
- DELETE nunca é paginável, então a confirmação não muda.
- Paginando: `invoke.Paginate(context.Background(), req, paging, lim)`.
  Falha na primeira página (`Count == 0` com `Failed` ou `Err` de rede,
  tempo ou tamanho) → exatamente o caminho de hoje sem a flag (corpo no
  stdout e `HTTP <status>`, ou o erro) (27). Senão: `List()` indentada
  como hoje no stdout (JSON válido sempre, `[]` se vazia), `Summary()` no
  stderr; `OK()` → código 0 (teto não é erro, 19); senão erro com a
  página que falhou e o motivo → código ≠ 0 (24, 25).
- Ctrl-C: sem tratamento de sinal novo; o padrão do Go encerra o processo
  e nenhuma página seguinte é pedida (Intenção da spec).

**Ajuda e `show`** (02, 04, 18): `commandHelp` ganha a linha `Paginável:
sim, pela próxima página em <next | header Link>; itens em <items | a
própria lista>` ou `Paginável: não`, e, quando sim, o bloco das três
flags com os tetos padrão. `show` (com ou sem registro) ganha a mesma
linha `Paginável:`. `usageText` do `call` cita as três flags.

### 5. Tool (`internal/mcpserver`)

- `Entry` não muda; `buildInput` chama `spec.Pageable(e.Op)`. Paginável →
  propriedade booleana `paginate` (ou `openapi_paginate`, `_2`... quando
  um parâmetro já ficou com o nome, pelos nomes de `propNames`), com
  descrição: busca as páginas seguintes indicadas pela API, até 20
  páginas, 1.000 itens e 256 KiB de lista, e devolve só a lista de itens
  com um resumo. Não paginável → nada (06). Tetos da tool fixos: não há
  entrada para mudá-los.
- `description` ganha `Paginável: com <nome>=true ...` nas tools
  pagináveis. `ServerOptions.Instructions` (existe na v1.9.1) diz uma vez:
  o resultado tem teto de 256 KiB; tools sem a linha `Paginável` não
  buscam páginas; tempo de 30 s e 10 MiB por requisição (02, 29).
- `arguments` separa a entrada de paginação antes dos parâmetros. Chave
  `paginate` numa tool não paginável → `a operação não é paginável;
  nada foi enviado` (no lugar de `parâmetro desconhecido`).
- Handler: `r = invoke.WithContext(r, ctx)` sempre (32 a 34, também sem
  paginar).
  - Sem paginar: resposta com corpo acima de 256 KiB → `IsError` com `HTTP
    <status>`, o tamanho, `a requisição foi enviada; o corpo não cabe no
    teto de 256 KiB do resultado da tool. Use filtros ou página menor` (o
    status evita que o agente repita um POST que deu certo) (29).
  - Paginando: falha na página 1 → o resultado de hoje (`HTTP <status>` e
    corpo, ou o erro) (27). Senão texto: linhas de `Summary()`, a
    `List()`, os avisos; `IsError` quando `!OK()` (23, 26).
  - O teto de 256 KiB vale para o corpo (sem paginar) ou para a lista
    (paginando); as linhas de status, resumo e avisos ficam fora. Escrito
    assim na descrição e nas `Instructions`.
- Sem estado novo entre chamadas: tetos são valores, o motor é por chamada.

### 6. Ponta a ponta no CI (`e2e/paginacao_test.go`)

`TestPaginacaoNoMealie`, mesma preparação do `TestMCPNoMealie` (API
`e2e-pag`, `GH_CONFIG_DIR` temporário, chaveiro real ou mock com aviso,
login pela entrada padrão, `redact` em toda saída logada):

1. Uma chamada sem paginar de `GET /api/recipes` com `perPage=1` e loga o
   `next` recebido, redigido (documenta o formato real no CI; ver D1).
2. Cria 7 receitas `teste-gh-openapi-pag-<aleatório>-N`; `t.Cleanup` as
   apaga.
3. Sem paginar, com o filtro (`search=<prefixo>`), lê `total`.
4. Com `perPage=2` e o filtro: comando gerado `recipes list --paginate`,
   `call ... -p perPage=2 -p search=... --paginate` e a tool
   `recipes_list` com `paginate: true` → as três listas iguais (por
   `slug`), com as 7 receitas criadas e tamanho igual ao `total` (35). O
   stdout é JSON válido; o stderr tem `páginas: 4`.
5. `--max-pages 2` → código 0, 4 itens, stderr com o teto e `para
   continuar` com `page=3` (36).
6. `--dry-run --paginate` → uma requisição mostrada e a linha de que
   seguiria.
7. 37: o token nunca é logado; o `verificador` lê o log do job.

O CI não muda (`make e2e` já roda tudo em `e2e/`).

### 7. Manual no Mealie de teste (`testador-real`)

Mealie de teste em `http://192.168.0.102:9925`. Liberados: o admin padrão
e dados com prefixo `teste-gh-openapi-`. O `testador-real` não mexe em
container nem volume, não toca em dado sem esse prefixo e nunca imprime o
token. `GH_CONFIG_DIR` temporário e `api login` num pty com chaveiro
isolado (não o do desktop), confirmando o `http` fora de loopback, como
na T17 da SPEC-004 (D3 de lá).

1. **Sonda (antes da implementação, só leitura):** `recipes list
   --per-page 1` e registrar o `next`: relativo ou absoluto, com ou sem
   `/api`, se leva os filtros (`search`, `orderBy`). Decide D1.
2. Binário do branch; criar 5 receitas `teste-gh-openapi-pag-<data>-N`.
3. CLI: `recipes list --search teste-gh-openapi-pag --per-page 2
   --paginate` → as 5, igual ao `total`; resumo no stderr; `| jq length`
   funciona. `--max-pages 2` → teto e `para continuar`; seguir a
   continuação à mão (`--page 3`) e conferir que traz o resto.
   `--dry-run --paginate`. O mesmo pelo `call`.
4. Ctrl-C no meio de `--paginate --per-page 1` sobre o filtro: o processo
   para e não aparece requisição depois (observação, sem log do servidor).
5. MCP real (`claude -p` com `--mcp-config`, como na SPEC-004): pedir ao
   agente a lista de todas as receitas de teste; conferir que ele usou
   `paginate`, que o resultado tem o resumo e que não há token em nada.
6. Apagar o que criou. Registrar na issue (comentário
   `**[testador-real]**`): comandos, `next` observado, resumo, contagens,
   o que não foi verificado.

### 8. Revisão do `seguranca`

Obrigatória (credencial e rede). Foco:

- Página seguinte só na origem da primeira (esquema, host e porta), checada
  antes de qualquer requisição; nenhum caminho leva credencial da API nem
  token do `gh` a outro host (T04, T09).
- Cada página passa por `Send`: `CheckRedirect` da origem presa e regra do
  token do `gh` por página; o clone da primeira requisição não leva
  credencial que a primeira não levou (T04, T09).
- Link com usuário/senha ou esquema fora de `http`/`https` recusado;
  parser de `Link` sem pânico com entrada hostil (T04).
- Resumo, erros e resultado sem o valor da credencial, com URL redigida
  e só a origem no erro de origem (T09).
- Teto de bytes lido antes de guardar (`LimitReader`), prazo por
  requisição, contexto do MCP: sem leitura sem limite e sem requisição
  presa depois do cancelamento (T02, T07).
- A tool não ganha entrada além do booleano: tetos não mudam pelo agente
  (T07).
- Nenhuma dependência nova (`go.mod` sem diff).

## Artefatos

| Arquivo | Ação | Papel |
|---|---|---|
| `internal/spec/paging.go` | criar | `Paging`, `Pageable` |
| `internal/spec/paging_test.go` | criar | Paginável e não paginável nas fixtures |
| `internal/invoke/invoke.go` | alterar | `Send` com `Timeout`, `MaxBody`, `TooLargeError`, mensagens de prazo e cancelamento; `WithContext` |
| `internal/invoke/pages.go` | criar | `Limits`, `Pages`, `Paginate`, parser de `Link`, `Summary`, `List` |
| `internal/invoke/pages_test.go` | criar | Motor contra `httptest` |
| `internal/invoke/invoke_test.go` | alterar | Testes novos de teto, prazo e contexto (os de hoje sem mudança) |
| `internal/mcpserver/schema.go` | alterar | Propriedade de paginação com nome sem colisão |
| `internal/mcpserver/server.go` | alterar | Descrição, `Instructions`, contexto, paginação, teto de 256 KiB |
| `internal/mcpserver/*_test.go` | alterar | Tool paginável, cancelamento, conexão fechada, concorrência, teto |
| `cmd/generated.go` | alterar | Flags de paginação, colisão, ajuda |
| `cmd/call.go` | alterar | Flags no `call`; `execute` com paginação, `--dry-run`, saída, código |
| `cmd/show.go` | alterar | Linha `Paginável:` |
| `cmd/cmd.go` | alterar | Uso do `call` com as flags |
| `cmd/paginacao_test.go` | criar | CLI, equivalência gerado × `call` × tool, sigilo |
| `testdata/paginacao.yaml` | criar | 3.1: lista com `next` em `items` (Mealie), lista pura com `Link`, objeto com duas listas, GET sem `next`, POST com `next`, parâmetro `paginate` e `max-pages`, campo de corpo `max-items` em GET, `bearer` |
| `testdata/paginacao-30.yaml` | criar | 3.0: `GET /api/dcim/devices/` no molde do NetBox (`count`, `next` `nullable` `uri`, `results`) |
| `e2e/paginacao_test.go` | criar | `TestPaginacaoNoMealie` |
| `README.md` | alterar | Paginação, tetos, tempo, flags, entrada da tool |

## Cobertura dos critérios

"Unit" = `go test ./...` (com `-race` em `invoke`, `mcpserver` e `cmd`);
"e2e" = `make e2e` contra o Mealie `v3.32.0` do CI. Testes nunca usam o
chaveiro do sistema: `keyring.MockInit()` no `TestMain` (já em `cmd`); o
e2e segue a regra do `TestLoginNoMealie`. Servidores de teste são
`httptest` com contador de requisições; credenciais são sentinelas. Os 38
critérios estão aqui.

| Critério | Como é satisfeito | Como é verificado |
|---|---|---|
| SPEC-005-01 | `spec.Pageable` (parte 1) | Unit (T03): fixture Mealie → `body`/`items`; NetBox 3.0 → `body`/`results`; lista com `Link` → `link`/`""`; POST com `next`, GET sem `next` nem `Link`, objeto com duas listas → não. e2e (T11): `recipes list` paginável no Mealie real |
| SPEC-005-02 | Linha `Paginável:` na ajuda e no `show`; linha na descrição e `Instructions` | Unit (T05, T06, T07): ajuda e `show` com `sim`/`não`; descrição da tool paginável com a linha e a não paginável sem; `Instructions` explica a ausência |
| SPEC-005-03 | Sem flag/entrada na não paginável; flags ocultas que recusam | Unit (T05, T07): `--paginate` em GET sem `next` → erro "não é paginável", contador do `httptest` 0; schema da tool sem `paginate`; `{"paginate":true}` → erro, sem requisição |
| SPEC-005-04 | Flags na operação paginável; sem elas, `execute` de hoje | Unit (T05): ajuda com as três flags e tetos; sem `--paginate`, uma requisição e corpo como veio |
| SPEC-005-05 | Flags no `call`, mesmo motor | Unit (T06): `call --paginate` segue as páginas; em POST e em GET não paginável recusa sem requisição |
| SPEC-005-06 | Propriedade booleana na tool paginável | Unit (T07): schema com `paginate` `boolean` e descrição; ausente ou `false` → uma requisição, resultado da SPEC-004 |
| SPEC-005-07 | `openapi-<nome>` / `openapi_paginate` em colisão | Unit (T05, T07): fixture com parâmetro `paginate` e `max-pages` e campo `max-items`: o parâmetro mantém a flag e a propriedade, a paginação usa o alternativo; duas montagens (ordem de operações trocada) dão os mesmos nomes |
| SPEC-005-08 | Mesmo `Prepare` e mesmo `Paginate` | Unit (T08): `httptest` grava a sequência de 3 páginas do gerado, do `call` e da tool: método, URL e headers iguais; listas iguais |
| SPEC-005-09 | `--dry-run` em `execute` | Unit (T05): uma requisição mostrada, linha "seguiria as páginas", contador 0 |
| SPEC-005-10 | Página 1 = requisição de `Prepare` | Unit (T04, T08): primeira requisição igual à sem flag, com `perPage` e `page` informados; valor inválido recusado antes de enviar |
| SPEC-005-11 | Campo `next` ou `Link rel="next"`; `ResolveReference` (D1) | Unit (T04): `next` absoluto, relativo com `/`, relativo só query; `Link` com vários valores e `rel` múltiplo; requisições nas URLs indicadas |
| SPEC-005-12 | Fim por `next` nulo/ausente/vazio, sem `Link` ou página vazia | Unit (T04): cada caso termina sem erro, `Stop` certo |
| SPEC-005-13 | `seen` | Unit (T04): servidor que aponta para a página 1 → erro com a URL, contador sem a repetida |
| SPEC-005-14 | Clone da primeira + `Send` por página | Unit (T09): login (mock) → `Bearer` em todas as páginas; redirect de uma página para outra origem recusado; credencial não anexada na primeira (origem diferente) também não nas outras |
| SPEC-005-15 | Origem checada antes de pedir | Unit (T09): `next` para outro `httptest` (outra porta), e para `http` saindo de `https`: o segundo servidor recebe 0 requisições; com sentinela no chaveiro, na variável e em `GH_ENTERPRISE_TOKEN` |
| SPEC-005-16 | `Err` com só a origem | Unit (T04, T09): texto tem `esquema://host:porta`, não tem caminho, query nem sentinela; CLI e tool seguem 24 a 26 |
| SPEC-005-17 | URLs redigidas; valor trocado por `***` | Unit (T09): sentinelas; servidor que ecoa o token no `next` e no corpo de erro; varre stdout, stderr e resultado da tool: nenhum sentinela |
| SPEC-005-18 | `CLILimits`, `ToolLimits`, flags | Unit (T05, T07): `--max-pages`/`--max-items` mudam o teto; sem `--paginate` ou < 1 → erro; ajuda e descrição com os valores |
| SPEC-005-19 | Parada por teto com `Next`/`Skip` | Unit (T04): teto de páginas, de itens no fim e no meio da página (`Skip`), resultado não é erro; CLI código 0 (T05) |
| SPEC-005-20 | Passo 10 do laço | Unit (T04): servidor de páginas sem fim → exatamente `Pages` requisições, para teto 1, 3 e o padrão |
| SPEC-005-21 | `List()` com os bytes dos itens | Unit (T04): ordem, sem perder nem repetir, itens com inteiro acima de 2^53 com os mesmos dígitos, envelope fora |
| SPEC-005-22 | Lista no stdout, `Summary` no stderr | Unit (T05): stdout `json.Valid` (inclusive `[]` e erro no meio), stderr com páginas, itens e motivo |
| SPEC-005-23 | Resumo + lista no resultado | Unit (T07): texto com as linhas de `Summary` e a lista |
| SPEC-005-24 | Laço para em `Failed`/`Err` | Unit (T04): 500 na página 2, rede fechada, prazo, teto de bytes e redirect recusado na página 2 → nenhuma requisição à 3 |
| SPEC-005-25 | `execute` com erro no meio | Unit (T05): itens da página 1 no stdout, stderr com página e motivo, erro ≠ nil |
| SPEC-005-26 | Handler com erro no meio | Unit (T07): `IsError`, itens e motivo; chamada seguinte atendida |
| SPEC-005-27 | Falha na página 1 = caminho de hoje | Unit (T05, T07): 404 e rede na primeira página com e sem a flag → mesma saída e mesmo erro |
| SPEC-005-28 | `LimitReader` em `Send` | Unit (T02): `MaxBody` pequeno no teste, corpo maior → erro com o teto e o status; leitor que conta bytes confirma que não leu além de `MaxBody+1`. Unit (T05, T06, T07): o erro chega pelo gerado, `call` e tool |
| SPEC-005-29 | 256 KiB: corte paginando, erro sem paginar; `Instructions` | Unit (T07): paginando, corte no último item que cabe com continuação; primeiro item grande → erro; sem paginar, corpo grande → `IsError` com status e tamanho; `Instructions` com o teto |
| SPEC-005-30 | Erro vira resultado | Unit (T07): resposta acima de `MaxBody` e de 256 KiB, depois chamada válida atendida |
| SPEC-005-31 | Prazo em `Send` | Unit (T02): `Timeout` de 200 ms no teste, servidor que dorme → erro com o limite em menos de 1 s, contador 1 (nada reenviado). Unit (T05, T07): pelo gerado e pela tool |
| SPEC-005-32 | `WithContext` + contexto do handler | Unit (T07): servidor que segura a resposta; o cliente MCP cancela o contexto da chamada; o `httptest` vê a conexão fechar em menos de 1 s; sem página seguinte |
| SPEC-005-33 | Idem; SDK cancela ao fim da leitura | Unit (T07): fechar a sessão do cliente com chamada em andamento → conexão HTTP fecha em menos de 1 s |
| SPEC-005-34 | Contexto por chamada | Unit (T07, `-race`): duas chamadas simultâneas, uma cancelada; a outra termina com sucesso; chamada seguinte atendida |
| SPEC-005-35 | `TestPaginacaoNoMealie` | e2e (T11) |
| SPEC-005-36 | Idem, `--max-pages 2` | e2e (T11) |
| SPEC-005-37 | `redact`; máscara do `mealie-ci.sh` | e2e (T11) + `verificador` lê o log do job (T12) |
| SPEC-005-38 | Mudança só onde a spec diz | Unit (T12): suíte inteira, testes antigos sem mudança (ajuda e descrição de tool podem mudar; listar no PR); `git diff main -- go.mod go.sum` vazio |

### Lacunas conhecidas

- **Formato real do `next` do Mealie `v3.32.0`:** conferido na sonda
  (T01): relativo, sem `/api`, com os filtros; coberto pela completação
  do D1. O passo 1 do e2e confere de novo no CI.
- **NetBox:** só fixture no molde da spec; sem NetBox real nesta fatia
  (decisão de produto: NetBox vem depois). O `http://` atrás de proxy fica
  sem teste real.
- **GitHub e o header `Link`:** não conferido se a spec do GitHub declara
  `Link` nas respostas; o caminho `link` só é testado com fixture.
- **Ctrl-C na CLI:** comportamento padrão do Go, sem teste automatizado;
  só a observação do `testador-real`.
- **Memória na CLI:** 100 páginas de até 10 MiB podem somar ~1 GB antes do
  teto de itens; aceito pelo dono (D2), sem teto novo.

## Decisões técnicas do dono (D1, D2)

Decididas pelo Ian em 2026-12-08, depois da sonda (T01).

**Sonda (T01, issue #15).** No Mealie `v3.32.0`, `recipes list
--per-page 1` traz `next` = `/recipes?orderDirection=desc&page=2&perPage=1`:
relativo, **sem** o prefixo `/api`, levando `search` e `orderBy` quando
informados; `previous` tem a mesma forma. Sem `/api` o Mealie responde
HTML (a página web); com `/api`, o JSON. Os filtros vêm no link, então o
risco "`next` sem os filtros" não se confirmou.

**D1 — `next` relativo sem o prefixo: completar pelo caminho da
operação.** Link relativo que começa com `/` (não `//`), cujo caminho não
é o da primeira requisição e é o fim dele por segmentos inteiros
(`/api/recipes` termina em `/recipes`), ganha o prefixo que falta
(`/api`). Regra fixa, só para link relativo, sempre na mesma origem: a
completação muda só o caminho, e a origem é conferida depois dela, antes
de cada página (passo 9). NetBox e GitHub (absolutos) não mudam. Emenda
a SPEC-005-11. Descartados: seguir a spec ao pé da letra (o Mealie não
paginaria) e esperar correção do Mealie.

**D2 — memória da CLI: aceitar o pior caso.** 100 páginas de até 10 MiB
podem somar ~1 GB antes do teto de itens; sem teto novo. Quem quer menos
usa `--max-pages` ou página menor.

## Conformidade com o briefing

- **Mesma fonte, mesmas regras:** paginável decidido em `spec`, motor e
  tetos em `invoke`; CLI e MCP só traduzem flag ou entrada em `Limits` e o
  resultado em texto (parte 3).
- **API registrada uma vez:** nada de configuração de paginação por API;
  a regra sai da spec (decisão 1).
- **Credencial:** só na origem presa, por página, pelo mesmo `Send`;
  nunca entrada de tool; link fora da origem para sem pedir (decisão 3).
- **Validação antes do envio:** a primeira requisição é a de `Prepare`;
  as seguintes são URLs da própria API, na mesma origem.
- **MCP:** todas as tools seguem; anotações sem mudança (paginação só em
  GET, já só leitura); o filtro continua do cliente.
- **`list`, `show`, `call` continuam;** `show` e `call` ganham só o que 02
  e 05 pedem.
- **Bibliotecas:** nenhuma dependência nova.

## Alternativas descartadas

- **Motor em cada interface:** três regras de origem e de teto; contra
  "mesma fonte".
- **Montar a página N com `Prepare` e parâmetros novos:** exigiria
  adivinhar o parâmetro que avança (descartado na spec) e revalidar o que
  a API mandou.
- **Nomes de paginação em `catalog.fixedFlags`:** tiraria a flag de um
  parâmetro de mesmo nome, contra 07 e 38.
- **`req.WithContext` direto no handler:** perde o estado da credencial;
  daí `invoke.WithContext`.
- **Teto de 256 KiB contando resumo e avisos:** o corte dependeria do
  texto do resumo; o teto vale para o corpo ou a lista, documentado.
- **Linha de teto em toda descrição de tool:** 288 linhas iguais no
  contexto do agente; vai uma vez em `Instructions`.
- **Tratar Ctrl-C para imprimir o que já veio:** não pedido; o padrão já
  para a busca.

## Riscos

- **`next` do Mealie (D1):** resolvido pela completação; sinal de
  regressão: e2e 35 falhando na página 2 com corpo HTML.
- **`next` do Mealie sem os filtros:** não se confirmou na sonda (o link
  leva `search` e `orderBy`). Sinal se mudar: e2e 35 com lista maior que
  o `total` filtrado.
- **SDK não cancelar o handler** como lido no código: sinal T07 (32, 33).
  Ação: levar à sessão principal antes de contornar.
- **`ServerOptions.Instructions` ignorado por clientes:** o teto ainda
  está na descrição das tools pagináveis e no erro; sinal no manual.
- **Mensagens de erro mudam** com prazo e teto: só em caso novo; testes
  antigos devem passar (38).
- **Memória da CLI** (Lacunas, D2 aceito): sinal só em API real com
  páginas enormes; ação: nova decisão do dono, não teto improvisado.
- **Corte no meio da página com `Skip`:** API que muda a ordem entre
  chamadas faz a continuação pular ou repetir; já fora de escopo
  (consistência entre páginas), dito no resumo.

## Conferido

Só leitura (sem rede, sem `go`, sem docker): `internal/invoke`
(`invoke.go`, `auth.go`, `token.go`), `internal/mcpserver` (`server.go`,
`schema.go`), `internal/catalog/catalog.go`, `cmd/call.go`,
`cmd/generated.go`, `cmd/mcp.go`, `cmd/show.go`, `go.mod`; no SDK v1.9.1:
`ServerOptions.Instructions`, cancelamento em `internal/jsonrpc2/conn.go`;
nas specs de referência: `next` do Mealie (`anyOf [string, null]`),
`PaginatedASNList` do NetBox, ausência dos nomes `paginate`, `max-pages`,
`max-items` e variantes em parâmetros e campos das oito specs.

## Não conferido

- Se o `PaginatedDevice...List` do NetBox segue o mesmo molde do
  `PaginatedASNList` (a busca exata não achou o nome).
- Comportamento real do SDK no cancelamento (só leitura de código).
- Spec do GitHub com `Link`.
- Texto das issues #10 e #15.
