---
spec: SPEC-016
criado_em: 2026-12-29
atualizado_em: 2026-12-30
---

# Plano — SPEC-016

## Abordagem

Uma API passa a ter um **conjunto** de credenciais, no máximo uma por
esquema. A escolha do requisito acontece num lugar só, `invoke.attach`
(dentro de `Prepare`), que hoje já decide se a credencial vai. O mesmo
caminho atende comando gerado, `call`, `--dry-run` e tool MCP. A
dependência entre pacotes não muda: `cmd` → `keystore` → `credential`;
`invoke` e `catalog` → `credential`.

| Parte | Muda | Não muda |
|---|---|---|
| `internal/credential` | variável por esquema, requisitos da operação e da spec, esquemas que vão juntos, escolha do requisito (função pura, com a renovação injetada) | sem I/O |
| `internal/keystore` | o item da API guarda um conjunto (formato v3 só com duas ou mais credenciais), `LoadAll`, `Put` com o que fica, `UpdateScheme`, `Resolve` (fontes por esquema, colisão de variável) | chaveiro, trava, `#pending`, partes e limpeza: as mesmas peças |
| `internal/oauth` | `Ensure` renova uma credencial do conjunto, sem mexer nas outras | protocolo, receptor, navegador |
| `internal/invoke` | `Input.Set`; `attach` escolhe o requisito, renova só o que precisa e anexa todas as credenciais dele; erro de requisito incompleto; `AuthHeaders` com vários headers | `Prepare`/`Send` com as mesmas assinaturas; redirect; token do `gh` |
| `internal/mcpserver` | `Options.Set` | nenhuma entrada nova de tool |
| `cmd` | `credentials()` no lugar de `effective()`; login com o que fica e o que falta; `status`, `show`, `logout`, `remove`, `refresh`/`add`; ajuda | flags novas: nenhuma |

Nenhuma dependência nova (39).

### 1. Regras puras (`internal/credential`)

```go
func SchemeEnvName(api, scheme string) string // GH_OPENAPI_TOKEN__<NOME>__<ESQUEMA>; "" para o bearer padrão
type Requirement struct {
	Schemes []string // nomes, ordenados; vazio = {} (anônimo)
	Unsent  []string // nomes citados que a extensão não envia ("x (http basic)", "y (no definition)")
}
func OpRequirements(doc *openapi3.T, op *openapi3.Operation) []Requirement // ordem declarada
func AllRequirements(doc *openapi3.T) []Requirement                      // global + operações, sem repetir
func Together(doc *openapi3.T, scheme string) []string                    // esquemas que aparecem junto de scheme em algum requisito
type Set struct {
	API      string
	Creds    []*Credential                       // uma por esquema, Scheme da spec atual
	Renew    func(*Credential) (*Credential, error) // nil: não renova (--dry-run, testes)
	Warnings []string                             // colisão de variável (SPEC-016-10)
}
type Choice struct {
	Send     []*Credential // do requisito escolhido; vazio = nenhuma
	Partial  []Missing     // requisitos parciais (para a mensagem de 18)
	Warnings []string
	Err      error         // requisito incompleto ou renovação (ver D1)
}
func Choose(reqs []Requirement, sendable []Scheme, set *Set, to *url.URL, given func(header string) bool) Choice
```

- **`SchemeEnvName`** (07, decisão 2): `"GH_OPENAPI_TOKEN__" + nome da API
  como em `EnvName` + "__" + esquema`, com o esquema por um mapa ASCII:
  `a-z` vira `A-Z`, `A-Z` e `0-9` ficam, e cada runa restante vira `_`
  (runa, não byte: `é` vira um `_`; sem `strings.ToUpper` Unicode, ressalva
  9 do `seguranca`). O bearer padrão (spec sem `securitySchemes`, `Name ""`) não tem
  variável de esquema: só a da API (ver D3).
- **`OpRequirements`**, nesta ordem: (1) spec sem `securitySchemes` (ou
  vazio) → um requisito com o bearer padrão, **mesmo com `security: []`**,
  como `Requires` faz hoje (SPEC-003-13, SPEC-007-31); (2) `op.Security`
  quando não é `nil` (vazio → nenhum requisito); (3) `doc.Security`. Cada
  requisito separa os nomes enviáveis (`Schemes`) dos não enviáveis
  (`Unsent`, com o tipo de `describe`). Nome citado sem definição em
  `securitySchemes` conta como não enviável.
- **`AllRequirements`** (30, 31): global e de cada operação (caminhos em
  ordem de nome; métodos na ordem fixa GET, PUT, POST, DELETE, OPTIONS,
  HEAD, PATCH, TRACE; só `kin-openapi`, sem importar `internal/spec`), sem
  repetir; a chave de comparação é a lista ordenada
  de nomes (o requisito é um map, sem ordem). `security: []` não gera
  requisito.
- **`Together`** (40, decisão 5): os nomes que aparecem num mesmo requisito
  com `scheme`, em qualquer lugar da spec (global ou operação). A regra é
  sempre em relação ao esquema do login: com A–B e A–C juntos e B–C não,
  login em C mantém A e apaga B.
- **`Choose`** (12 a 20, 41, 42), sem I/O; a renovação vem por
  `set.Renew`:
  1. Para cada esquema enviável, o estado estático: **atendido pela
     pessoa** quando `given(header)` (o header já está na requisição, por
     `-H` ou `-p`; 15); senão **utilizável** quando há credencial,
     `c.Origin == origin` e (`https`, loopback ou `c.AllowHTTP`); senão
     **ausente**, com o motivo (sem credencial; outra origem; `http` fora
     de loopback).
  2. Percorre os requisitos na ordem. Requisito vazio (`{}`) ou só com
     não enviáveis é guardado como **anônimo** e pulado (16; ver D2).
     Requisito com dois esquemas enviáveis no mesmo header (sem caixa)
     nunca é completo (17). Os demais são completos quando todo enviável é
     atendido ou utilizável; então, se algum utilizável é login pelo
     navegador vencendo (`OAuth.Expiring`) e `Renew != nil`, renova cada um
     (13: só os do candidato). A credencial devolvida por `Renew` passa de
     novo pelo mesmo predicado do passo 1 (origem, `https`/loopback/
     `AllowHTTP`, esquema): outro processo pode ter refeito o login
     (ressalva 1). Falha **definitiva** (o erro carrega
     `credential.ErrRefused`: 4xx do provedor ou sem refresh token) → o
     esquema vira ausente com o motivo e o requisito deixa de ser completo;
     segue para o próximo (20). Qualquer outra falha (rede, login apagado,
     trava, chaveiro) devolve `Err` na hora, como hoje (SPEC-008-27; D1).
  3. Primeiro completo → `Send` = as credenciais utilizáveis dele (as
     atendidas pela pessoa não vão, 15); aviso de cada `Unsent` dele:
     `the scheme <x> (<tipo>) is not sent by this extension: give it with -p
     or -H` (42).
  4. Nenhum completo: um requisito é **parcial** quando tem ao menos uma
     credencial utilizável **da API** e ao menos um enviável ausente (`-H`
     sozinho nunca torna parcial, 41). Com algum parcial e nenhum anônimo
     → `Err` (18). Com anônimo → sai sem credencial (16). Sem parcial →
     sai sem credencial, com os avisos de hoje de origem e `http` para cada
     credencial ausente por esses motivos num requisito da operação (19;
     mesmo texto de hoje, SPEC-003-18). Recusa definitiva de renovação
     sem nenhum completo → `Err` com o erro da SPEC-008-27, também com
     `{}` na lista (`{}` não é "outro requisito completo"; D1). Nomes de
     esquema e de header vindos da spec só entram em comando pronto para
     colar quando cabem em `[A-Za-z0-9._-]`; fora disso a mensagem nomeia o
     esquema (sem controle) e não monta o comando (ressalva 2).
  5. A mensagem de `Err` (18, 20) é em inglês, como as demais, e nunca
     leva valor:

     ```
     the credentials of <api> do not cover any security requirement of this operation; nothing was sent
       requirement <a> + <b>: missing <b> (<motivo>)
         log in:   gh openapi api login <api> --scheme <b>
         variable: GH_OPENAPI_TOKEN__<API>__<B>
         or:       -H "<Header>: ..."
     ```

     Um bloco por requisito parcial; o motivo é "no credential", "pinned to
     <origem>, this call goes to <origem>", "http outside loopback" ou o da
     renovação. Esquema bearer padrão: sem `--scheme` e com a variável da
     API.

`Requires` fica (testes e `--help` de uma credencial só); `Headers` já
devolve os headers de todos os esquemas enviáveis.

### 2. Chaveiro: formato e migração (`internal/keystore`)

**Onde fica cada credencial.** Os nomes dos itens **não mudam**: principal
`<api>`, partes `<api>#<gen>#<i>`, `<api>#pending`. O conjunto inteiro
mora no item principal (e nas partes), então:

- não há item por esquema, nem índice à parte: o principal **é** o
  índice; logout, `api remove` e troca de origem acham tudo sem a spec
  (a `go-keyring` não lista itens);
- nome de esquema (livre, vazio, longo, com `#`) nunca entra no nome de
  um item, só no JSON;
- trocar o conjunto é **um** `Set` no principal: a troca atômica, a gen,
  `#pending`, a conferência por releitura e a limpeza da SPEC-008 valem
  sem mudança para o conjunto (34).

**Formatos:**

| `v` | Quando é gravado | Conteúdo |
|---|---|---|
| 1 | conjunto com **uma** credencial colada | o item de hoje, sem mudança |
| 2 | conjunto com **uma** credencial do navegador | o de hoje: principal aponta para as partes com o JSON `web` |
| 3 (novo) | conjunto com **duas ou mais** | principal `{"v":3,"gen","n","sum"}` (igual ao v2, sem segredo); as partes levam `{"creds":[<web>...]}`, cada entrada com `"oauth": true/false` e os campos de `web` (colada: só `token`, `scheme`, `origin`, `allow_http`) |

- API com uma credencial continua gravando v1 ou v2: o chaveiro fica
  idêntico ao de hoje e os testes da SPEC-008-22 ("o mock só tem os itens
  do login atual") seguem.
- `state`, `Delete` e `clean` tratam v3 como v2 (`h.V == 2 || h.V == 3`
  para a gen). `loadWeb` vira `loadParts` e decodifica `web` (v2) ou
  `{"creds":[...]}` (v3), com a mesma conferência de quantidade e soma.
- Teto: 16 partes de 2000 bytes (32.000) para o conjunto inteiro. O login
  que forma um conjunto de duas ou mais (v3) tem margem: recusa acima de
  24.000 bytes, deixando 8.000 para a renovação crescer (o número é do
  `implementador`; ver "Pontos para o Ian"); a renovação
  (`UpdateScheme`) e o login de uma credencial só (v1/v2) usam o teto
  cheio, como hoje (ressalva 5). Acima,
  `Put` recusa antes de gravar, com a mensagem de hoje (risco: dois logins
  do Entra grandes; ver Riscos).

**Migração: nenhuma escrita automática.** Item v1 ou v2 gravado antes é
lido como conjunto de um, com o esquema gravado nele (35). Nada é regravado
em `status`, `--dry-run`, chamada, tool ou renovação de outro esquema. O
primeiro `api login --scheme B` num esquema que vai junto do gravado lê o
conjunto (v1 ou v2), acrescenta B e grava v3 com as duas, sob a trava, por
troca atômica: interrompida antes do `Set` do principal, o v1/v2 antigo
segue inteiro; depois, o v3 vale e as partes da gen antiga (v2) saem pela
limpeza de hoje (34, 36). A renovação de A grava o conjunto inteiro de
volta no formato que o tamanho pede (v2 se só A; v3 se A e B).

**Binário anterior** (fora de escopo, dito aqui): com v1/v2, nada muda. Com
v3, o binário anterior lê o principal como item ilegível e diz "refaça o
login"; um servidor MCP antigo no ar passa a falhar a chamada com esse
erro até ser reiniciado com o binário novo. O `state` antigo só acha a gen
do principal quando `v == 2`: o logout ou login antigo apagaria o
principal v3 e deixaria as partes (com segredo) sem rastro. Por isso,
**com v3, a gen do principal fica também listada em `#pending`** (o
binário antigo apaga toda gen de `#pending` no logout e no login). No
binário novo, `clean` já pula a gen do principal (`keep`); depois da
limpeza, `save` v3 regrava `#pending` com ela. Gravar v1/v2 tira a gen de
`#pending`, como hoje.

**API do pacote:**

```go
func LoadAll(api string) ([]credential.Credential, error) // nil, nil = não há; ordem gravada
func Put(c credential.Credential, keep []string) (dropped []string, err error)
func UpdateScheme(ctx context.Context, api, scheme string, fn func(cur *credential.Credential) (*credential.Credential, error)) (*credential.Credential, error)
func Resolve(e *registry.Entry, doc *openapi3.T) (Resolved, error)
// Mantidas, com o contrato de hoje (SPEC-016-37):
func Save(c credential.Credential) error                 // = Put(c, nil): substitui tudo, como hoje
func Load(api string) (*credential.Credential, error)    // conjunto de uma: ela; de duas ou mais: erro (ressalva 7)
func Update(ctx context.Context, api string, fn ...) ... // conjunto de uma: UpdateScheme nela; de duas ou mais: erro
func Delete(api string) (bool, error)                    // apaga o conjunto inteiro (já é assim)
func Effective(e *registry.Entry, doc *openapi3.T) (*credential.Credential, Status, error) // como hoje, sobre Load: com duas ou mais, erro
```

- **`Put`** (01, 02, 40): sob a trava, lê o conjunto (só com `keep` não
  vazio; com `keep` vazio substitui tudo, como o `Save` de hoje). Erro de
  leitura do chaveiro (indisponível, item que não lê) não vira "conjunto
  vazio": `Put` não grava e diz "nothing was written" (ressalva 3).
  Conjunto ilegível (JSON, partes ou soma) também não é descartado em
  silêncio: o login num esquema que vai junto é recusado e manda rodar
  `gh openapi api logout <api>` (Decidido pelo Ian em 2026-12-30). No login
  que substitui tudo (`keep` vazio) o item é trocado, como antes, com um
  aviso na saída (leitura do `implementador`; ver "Pontos para o Ian").
  Depois da leitura, tira a entrada do
  mesmo esquema de `c` (02) e toda entrada cujo esquema não está em `keep`
  (40; `dropped` são esses nomes); acrescenta `c`; grava pelo `save` de
  hoje, generalizado para o conjunto (v1/v2/v3 conforme o tamanho). A nova
  vai no mesmo `Set` que tira as substituídas (34). `Save(c)` = `Put(c,
  nil)`: substitui tudo, como hoje.
- **`UpdateScheme`** (03, 20; SPEC-008-29, 43): sob a trava, relê o
  conjunto, passa a `fn` a credencial do esquema, grava o conjunto com a
  nova no lugar dela; as outras entradas vão intactas.
- **`Load`**, **`Update`** e **`Effective`** com duas ou mais credenciais
  dão erro, nunca "a primeira" (ressalva 7); `LoadAll` nunca escolhe uma.
  Nenhum código de produção usa `Load`/`Effective` depois desta spec:
  `apiLogout`, `staleCredential` e `printStatus` passam a `LoadAll`/
  `Resolve`.
- **Invariante v3 em `#pending`** (ressalva 6): com o principal v3, a gen
  dele fica sempre listada em `#pending`. O próprio `clean` (que recebe a
  gen do principal e se ela é v3) nunca a tira da lista nem apaga
  `#pending` enquanto ela vale; `save` v3 a põe na lista antes de gravar o
  principal. Teste: `Save` simulado do binário anterior sobre v3 (apaga
  toda gen de `#pending` e grava v1) não deixa parte com segredo.

### 3. Fontes por esquema (`keystore.Resolve`)

```go
type Source struct {
	Scheme   credential.Scheme
	Cred     *credential.Credential // a que vale; nil = nenhuma
	Stored   *credential.Credential // a do chaveiro, se houver
	Var      string                 // SchemeEnvName; "" no bearer padrão
	APIVar   bool                   // este esquema recebe GH_OPENAPI_TOKEN_<NOME> (o primeiro enviável)
	Ignored  []string               // o que ficou de lado: "keychain", "GH_OPENAPI_TOKEN_X"
	Clash    []string               // pares "api/esquema" que leem Var (a variável não foi usada)
}
type Resolved struct {
	Sources     []Source                 // um por esquema enviável, na ordem de credential.Schemes
	Orphans     []credential.Credential  // gravadas com esquema que a spec não envia mais
	Unavailable bool
	Current     string                   // origem atual do endereço base
}
```

Para cada esquema enviável, a primeira que existir (09):

1. `Var` não vazia e sem colisão → `Source: "env"`, `Origin` = origem
   atual, `AllowHTTP: false` (08; nunca `http` fora de loopback).
2. Só no primeiro enviável: `GH_OPENAPI_TOKEN_<NOME>` não vazia → idem
   (decisão 3; SPEC-003-09, 10).
3. A gravada no chaveiro com esse esquema (`Source: "login"`).

Vazia conta como ausente (11). O que ficou abaixo da que vale entra em
`Ignored` (status, 09).

**Colisão (10).** Só é procurada quando `Var` está definida (não vazia):
custo zero no caso comum.

- Dentro da API: outro esquema enviável da mesma spec com o mesmo `Var`.
- Entre APIs: os nomes dos arquivos do registro (`registry.Names`, sem
  abrir os outros: `registry.List()` para no primeiro registro ruim); para
  cada outra API `N'`, só quando `Var` começa com `"GH_OPENAPI_TOKEN__" +
  norm(N') + "__"` (corte barato) o registro e a spec dela são lidos
  (`registry.Get`, `spec.LoadSnapshot`) e os esquemas enviáveis
  conferidos. Registro ou spec ilegível de outra API cujo nome bate o
  prefixo conta como **colisão** (a variável não é usada e há aviso; par
  `<N'>/(unreadable registration)`), nunca derruba a chamada (ressalva 4).
  Pasta do registro ilegível: idem.
- Com colisão, a variável não vale para nenhum dos pares; o esquema segue
  para a fonte 2 ou 3; `Clash` lista os pares; `cmd` põe em
  `Set.Warnings`: `the variable <VAR> is read by more than one scheme
  (<api>/<esquema>, ...): it was not used` (nome, nunca valor). A variável
  de API (`GH_OPENAPI_TOKEN_<NOME>`, um `_`) nunca coincide com a de
  esquema (dois `_`), porque nome de API começa com letra.

`Effective` (mantida, sobre `Load`) fica como hoje para uma credencial e
dá erro com duas ou mais; `Status` como hoje. Só testes antigos
e nada mais a usam.

### 4. Renovação de uma credencial (`internal/oauth`)

`Ensure(ctx, c)` passa a chamar `keystore.UpdateScheme(ctx, c.API,
c.Scheme.Name, ...)`; o resto não muda (mensagem da SPEC-008-27, `Refused`,
releitura sob a trava). Outras credenciais do conjunto são regravadas
iguais (03). Além disso:

- o erro de recusa definitiva (4xx do provedor; sem refresh token) carrega
  `credential.ErrRefused` (`errors.Is`), com o mesmo texto de hoje; os
  demais (rede, login apagado, trava, chaveiro) não (D1);
- a mensagem de refazer o login ganha `--scheme <s>` quando o conjunto
  gravado tem duas ou mais credenciais (sem mudar o texto de quem tem uma
  só), e só com o nome em `[A-Za-z0-9._-]` (ressalvas 2 e 10);
- o erro do provedor entra no texto passado por `spec.Line` e cortado em
  200 caracteres (ressalva 10).

### 5. Envio (`internal/invoke`)

```go
// em Input:
Set *credential.Set // conjunto da API registrada; nil: sem credencial própria
// Auth *credential.Credential continua: atalho de uma credencial (= Set{Creds: [Auth]}), para os testes de hoje
type AuthError struct{ Msg string; Warnings []string } // requisito incompleto (18) ou renovação (D1)
```

`attach` (já roda depois de montar URL e headers e antes de validar):

1. Sem `Set` nem `Auth` → como hoje.
2. `credential.Choose` com `OpRequirements(doc, op.Op)`, a origem da
   requisição, `given = req.Header.Get(h) != ""` (cobre `-H` e `-p` em
   header, já postos na requisição) e o `Set`.
3. `Err` → `Prepare` devolve `*AuthError` antes da validação e de
   qualquer envio (18); `execute` mostra os avisos e o erro e sai com
   código diferente de zero; o MCP devolve resultado de erro (25).
4. Senão põe cada credencial de `Send` no header dela (`Bearer ` no
   bearer) e guarda no `callState`: `own = set != nil` (mesmo sem
   enviar nenhuma: token do `gh` nunca vai, 21). `cmd` só monta o `Set`
   quando a API tem **qualquer** fonte: credencial que vale, gravada de
   esquema que a spec não envia mais (órfã), variável de esquema em
   colisão ou variável da API definida (ressalva 8; SPEC-016-21). API sem
   fonte nenhuma não passa por `Choose` (19: nenhum aviso novo), `sent []AuthHeader`
   (header e fonte de cada), `origin` (a da requisição: todas as enviadas
   têm essa origem). Avisos de `Choice` e `Set.Warnings` entram em
   `st.warnings` (stderr na CLI, resultado da tool no MCP).
- `AuthHeaders` devolve um item por header de `sent` com a fonte própria
  (`login`/`env`), e `-H`/`-p` como hoje (28). `secretsOf` já percorre
  `AuthHeaders`: a paginação mascara todos.
- `send`: `attached` vira `len(sent) > 0`; `sameOrigin(st.origin, api)`
  serve a todas (22: a mesma origem leva todas, o `net/http` mantém os
  headers em redirect de mesmo host; outra origem não é seguida).
- A renovação passa de `cmd.effective` (antes de `Prepare`, sem saber a
  operação) para dentro de `attach`, depois das recusas de endereço
  (SPEC-011-12, SPEC-001-37) e antes da validação, como hoje. Operação que
  não usa o login do navegador deixa de renovar (antes renovava toda
  chamada da API).

**`--dry-run`** (28): `Set.Renew == nil`; credencial do navegador vencida
conta como utilizável e aparece mascarada com a fonte `login`, com o
aviso `the browser login of <api> (scheme <s>) has expired; the real call
refreshes it first`. Requisito incompleto dá a mesma mensagem e o mesmo
código da chamada real. Se a chamada real falhasse na renovação, o
`--dry-run` não sabe (não fala com o provedor): limite aceito, dito no
aviso.

### 6. `cmd`

- **`credentials(reg, doc, dry) (*credential.Set, error)`** substitui
  `effective`: `keystore.Resolve`; `Set.Creds` = as `Cred` não nulas;
  `Renew` = `oauth.Ensure` com contexto de 30 s (nil com `dry`);
  `Warnings` = colisões. `call.go` e `generated.go` passam `Set` no
  `Input`. Registro ausente → `nil` (SPEC-003-23).
- **MCP** (`cmd/mcp.go`, `mcpserver.Options.Set func() (*credential.Set,
  error)`; `Auth` fica como atalho): a função de `Set` e o `Renew` tomam o
  mesmo `sync.Mutex` de hoje (o mock da `go-keyring` não tem trava).
  Lido a cada chamada: login depois vale sem reiniciar (25).
- **Login colado e `--web`** (01 a 05, 40): depois de escolher o esquema
  `s` (como hoje), `keep = credential.Together(doc, s.Name)`. Com `keep`
  vazio (spec sem AND: todo caso de hoje), grava por `saveCredential(c)`,
  que fica como está (`keystore.Save`, substitui tudo); com `keep` não
  vazio, por um seam novo, `putCredential = keystore.Put`. Assim nenhum
  teste de hoje muda (37). `dropped` sai de um `LoadAll` lido antes da
  gravação (só para a mensagem). Saída de hoje, mais:
  - `dropped` não vazio: `Credential for scheme <x> deleted (it is never
    required together with <s>).` (40);
  - `missingAfterLogin` (04): para cada requisito de `AllRequirements` que
    cita `s` e tem esquema enviável sem fonte em `Resolve` (chaveiro ou
    variável), `Requirement <a> + <b> still needs: <b> (gh openapi api login
    <api> --scheme <b>, or GH_OPENAPI_TOKEN__...)`. Código zero.
  - `warnEnv` cita a variável do esquema e, no primeiro enviável, a da API
    (texto de hoje para a da API).
  - Ajuda de `api login` (07): a linha `loginUsage` ganha `Variables:
    GH_OPENAPI_TOKEN_<NAME> (first scheme) and
    GH_OPENAPI_TOKEN__<NAME>__<SCHEME> (each scheme)`.
- **Ajuda do comando gerado** (27): com um requisito de um esquema só, a
  linha de hoje. No primeiro enviável: `Authentication: use gh openapi api
  login a, the GH_OPENAPI_TOKEN_A variable (or GH_OPENAPI_TOKEN__A__<S>)
  or -H "<Header>: ..."` (o trecho conferido pelo teste de hoje fica
  intacto até `variable`). Em outro esquema: `Authentication: use gh
  openapi api login a --scheme <s>, the GH_OPENAPI_TOKEN__A__<S> variable
  or -H "<Header>: ..."`. Bearer padrão: a linha de hoje, sem mudança. Com
  mais de um requisito ou de um esquema:

  ```
  Authentication (any one line; schemes joined by + go together):
    api-key + bearer: gh openapi api login a --scheme api-key and --scheme bearer; GH_OPENAPI_TOKEN__A__API_KEY, GH_OPENAPI_TOKEN__A__BEARER; or -H "X-API-Key: ..." -H "Authorization: Bearer ..."
    oauth: ...
  Not sent by this extension (give with -p or -H): naQuery (apiKey in query)
  ```

  `security: []` segue sem linha. Parâmetro no lugar de header de
  qualquer esquema enviável já não vira flag (`catalog`, `Headers`) (26).
- **`api status`** (29, 30, 09, 10): por API, a origem atual e, para cada
  `Source`, um bloco `Scheme:` / `Credential:` / `Variable:` /
  `Pinned origin:` (com `(differs: log in again)`), linhas de `http` de
  hoje e `printOAuth` (SPEC-008-34). As frases de hoje ficam iguais
  (`keychain`, `keychain (browser login)`, `<VAR> variable (the keychain
  also has one, ignored)`, `none (gh openapi api login ...)`); acrescenta
  o nome da variável que vale e o que ficou ignorado; colisão:
  `<VAR> ignored: also read by <api>/<esquema>`. `Orphans`: `keychain,
  with the scheme <x> that the spec no longer sends (log in again)`. Por
  fim `Requirements:` com cada um de `AllRequirements`: `a + b: complete`
  ou `a + b: missing b`, e os não enviáveis marcados. "Completo" aqui é
  só presença de fonte (sem origem da chamada nem renovação). Nunca valor.
- **`api show`** (31): em `apiShow`, depois de `printEntry` (o `api add`
  não muda), `Security requirements:` com `AllRequirements` do
  instantâneo, uma linha por requisito, `a + b`, `(anonymous)` para `{}`,
  e os não enviáveis como `naQuery (apiKey in query, not sent)`. Não chama
  `keystore` nem lê variável.
- **`api logout`** (32): `LoadAll` antes de `Delete` (que já apaga o
  conjunto); `Credentials for <api> deleted from the keychain (schemes a,
  b).` (com uma: `Credential for <api> deleted from the keychain (scheme
  a).`); aviso de validade no provedor se alguma é do navegador; aviso de
  cada variável definida: a da API e a de cada esquema enviável (a spec
  vem do registro, se houver; sem registro, as dos esquemas gravados). Sem
  nada: `There was no credential ...` (texto de hoje).
- **`api remove`, `api refresh`, `api add --force`** (33): `dropCredential`
  já chama `Delete` (conjunto inteiro). `staleCredential` passa a
  `LoadAll`: muda de origem se qualquer credencial está presa a outra; a
  frase da confirmação lista os esquemas:
  `... the login credentials for <api> (schemes a, b) will be deleted from
  the keychain` (com uma, a frase de hoje mais `(scheme a)`; o trecho
  `the base URL origin changes` fica). A saída de `dropCredential`
  (`Login credential for <api> deleted from the keychain...`) não muda:
  `TestSwagger2RefreshPorOrigem` a confere.

### 7. Sigilo (06, 38)

- Valor só em `Credential.Value`/`OAuth.Refresh` e no chaveiro. Mensagens
  novas (18, colisão, status, show, login, logout, ajuda) levam nomes de
  esquema, de variável e origens, nunca valores; nomes vindos da spec
  passam por `line()`/`spec.Line` (sem controle).
- Teste com sentinelas distintos em dois esquemas (um colado, um pelo
  navegador; e por variável), varrendo stdout, stderr, erros, ajuda,
  `--dry-run`, `status`, `show`, resultado de tool e todo arquivo em
  `GH_CONFIG_DIR`.

### 8. Testes

Sempre com `keyring.MockInit()` (já no `TestMain` de `cmd`, `keystore` e
`oauth`), `GH_CONFIG_DIR` temporário (`isolate(t)`), servidores
`httptest` em loopback e o provedor falso `oauthtest`. Nunca o chaveiro
real; o e2e de hoje segue como está.

Fixtures novas:

- `testdata/auth-and.yaml` (3.1): `apiKey` `api-key` em `X-API-Key`,
  `http` `bearer` `bearer`, `oauth2` `authorizationCode` `entra`, `apiKey`
  `naQuery` em query, `http` `basic` `basico`, e um par `dup1`/`dup2` no
  mesmo header (`X-Dup`). Operações: `/e` `[{api-key, bearer}]`; `/ou`
  `[{api-key, bearer}, {entra}]`; `/anon` `[{}, {bearer}]` e
  `[{api-key, bearer}, {}]`; `/misto` `[{bearer, naQuery}]`; `/dup`
  `[{dup1, dup2}]`; `/so` `[{bearer}]`; `/web` `[{entra, api-key}]`;
  `/publico` `security: []`. Global `[{bearer}]`.
- `testdata/swagger2-and.yaml`: o mesmo `/e` e `/ou` em Swagger 2.0
  (`securityDefinitions`, dois esquemas no mesmo item).

## Artefatos

| Arquivo | Ação | Papel |
|---|---|---|
| `internal/credential/credential.go` | alterar | `SchemeEnvName`, `Requirement`, `OpRequirements`, `AllRequirements`, `Together`, `Set` |
| `internal/credential/choose.go` | criar | `Choose`, `Missing`, mensagem de requisito incompleto |
| `internal/credential/choose_test.go` | criar | Tabela de escolha (12 a 20, 41, 42) |
| `internal/credential/credential_test.go` | alterar | `SchemeEnvName`, requisitos, `Together` |
| `internal/keystore/keystore.go` | alterar | v3, `LoadAll`, `Put`, `UpdateScheme`, `save`/`state`/`Delete` para o conjunto; `Save`/`Load`/`Update` como atalhos |
| `internal/keystore/resolve.go` | criar | `Resolve`, `Source`, `Resolved`, colisão; `Effective` derivada |
| `internal/keystore/set_test.go` | criar | Conjunto, migração v1/v2→v3, interrupção, restos, downgrade |
| `internal/keystore/resolve_test.go` | criar | Ordem de fontes, vazia, colisão na API e entre APIs, registro ilegível |
| `internal/oauth/ensure.go` | alterar | `UpdateScheme` |
| `internal/oauth/ensure_test.go` | alterar | Acrescentar caso de conjunto (os de hoje ficam) |
| `internal/invoke/invoke.go` | alterar | `Input.Set`; `AuthError` em `Prepare`; `send` com `sent` |
| `internal/invoke/auth.go` | alterar | `attach` com `Choose`; `callState.sent`; `AuthHeaders` |
| `internal/invoke/and_test.go` | criar | Envio, redirect, `-H`/`-p`, token do `gh`, máscara |
| `internal/mcpserver/server.go` | alterar | `Options.Set`; `AuthError` vira resultado de erro |
| `internal/mcpserver/server_test.go` | alterar | Acrescentar casos de conjunto |
| `cmd/auth.go` | alterar | `credentials`, login com `Put`, faltantes, `printStatus` por esquema e requisitos, logout, `staleCredential`, ajuda |
| `cmd/loginweb.go` | alterar | `Put` com `keep`; faltantes |
| `cmd/call.go`, `cmd/generated.go`, `cmd/mcp.go` | alterar | `Set` no `Input`/`Options`; `AuthError` com avisos; linha de autenticação |
| `cmd/api.go` | alterar | `apiShow` com requisitos; `apiUsage` |
| `cmd/and_test.go` | criar | CLI e MCP de ponta a ponta com o mock |
| `testdata/auth-and.yaml`, `testdata/swagger2-and.yaml` | criar | Fixtures |
| `docs/specs/SPEC-001…/spec.md`, `SPEC-002`, `SPEC-003`, `SPEC-004`, `SPEC-008` | alterar | Emendas (tarefa T15) |
| `docs/login-token.md`/`.pt-BR.md`, `docs/login-navegador.md`/`.pt-BR.md`, `docs/referencia.md`/`.pt-BR.md`, `docs/servidor-mcp.md`/`.pt-BR.md`, `docs/limitacoes.md`/`.pt-BR.md` | alterar | Guias (inglês e pt-BR); o `README` só lista os guias e não descreve login nem credenciais, então fica como está |

## Cobertura dos critérios

"Unit" = `go test ./...` (com `-race` em `credential`, `keystore`,
`invoke`, `oauth`, `cmd`), no job `test` do CI. Todos com
`keyring.MockInit()` e `GH_CONFIG_DIR` temporário.

| Critério | Como é satisfeito | Como é verificado |
|---|---|---|
| SPEC-016-01 | `Put` com `keep = Together`; v3 | Unit (T03, T08): `auth-and.yaml`, login `--scheme api-key` e `--scheme bearer`; `LoadAll` com as duas; `status` mostra as duas |
| SPEC-016-02 | `Put` tira só o mesmo esquema | Unit (T03, T08): login de novo em `api-key` com outro sentinela; `bearer` igual (valor e origem) |
| SPEC-016-40 | `Put` tira o que não está em `keep`; saída cita | Unit (T08): `auth.yaml` (sem AND) `chaveApi` e depois `oauth` → só `oauth`, saída com `chaveApi`; e A–B, A–C, B–C não: login em C mantém A e apaga B |
| SPEC-016-03 | v3 com entrada colada e `oauth: true`; `UpdateScheme` | Unit (T03, T05, T08): colado em `api-key`, `--web` em `entra` (provedor falso); renovação de `entra` vencido mantém `api-key` e grava o par novo; `status` com fonte de cada |
| SPEC-016-04 | `missingAfterLogin` | Unit (T08): login só `api-key` → código zero e a saída cita `bearer` com o comando e a variável; depois de `bearer`, nada falta |
| SPEC-016-05 | Origem e `AllowHTTP` por entrada | Unit (T03): `Put` de duas credenciais com origens e `AllowHTTP` diferentes → `LoadAll` devolve cada uma com a sua (pela CLI não dá para ter origens diferentes: troca de origem apaga todas). Unit (T08): login de `api-key` com base `http://h.example` confirmado e de `bearer` → as duas com `AllowHTTP` gravado, cada uma pela própria confirmação |
| SPEC-016-06 | Nada em arquivo | Unit (T14): sentinelas de dois esquemas ausentes de todo arquivo em `GH_CONFIG_DIR` (registro, apelidos, travas) |
| SPEC-016-07 | `SchemeEnvName`; ajuda de `api login`; `status` | Unit (T01, T08, T10): `mealie`/`api-key` → `GH_OPENAPI_TOKEN__MEALIE__API_KEY`; `a-b`/`x.Y_z` → `GH_OPENAPI_TOKEN__A_B__X_Y_Z`; `é` vira um `_`; ajuda e `status` citam o nome |
| SPEC-016-08 | `Resolve` fonte 1, origem atual, sem `http` fora de loopback | Unit (T04, T09): `MockInitWithError` + variável do esquema → header no `httptest`; base `http://h.example` → não vai, aviso |
| SPEC-016-09 | Ordem em `Resolve`; `Ignored` | Unit (T04, T10): as três fontes juntas e cada par; API var só no primeiro enviável; `status` diz qual vale e o ignorado |
| SPEC-016-10 | Colisão em `Resolve`; `Set.Warnings`; `status` | Unit (T04, T09, T10): `api-key` e `api_key` na mesma spec; API `a--b`/`c` e API `a`/`b-_c` registradas; variável não usada, cai no chaveiro; aviso no stderr e no `status` com nome e pares, sem valor; outra API com registro corrompido não derruba; `EnvName` ≠ `SchemeEnvName` para todo nome válido (teste por propriedade com nomes gerados) |
| SPEC-016-11 | Vazia = ausente | Unit (T04): variável do esquema `""` → chaveiro |
| SPEC-016-12 | `Choose` + `attach` | Unit (T02, T06, T09): `/e` com os dois → `X-API-Key` puro e `Authorization: Bearer` na mesma requisição |
| SPEC-016-13 | Primeiro completo | Unit (T02, T09): `/ou` só com `entra` → só `entra`; com os três → só `api-key` e `bearer` |
| SPEC-016-14 | `Send` só do escolhido | Unit (T02, T06): cada caso de 13 confere ausência dos outros headers |
| SPEC-016-15 | `given` | Unit (T02, T06, T09): `-H "X-API-Key: p"` e `-p` em header no `call` → vai `p`; o sentinela da API não aparece em header nenhum |
| SPEC-016-16 | Anônimo guardado e pulado | Unit (T02, T09): `[{}, {bearer}]` com `bearer` → vai; sem → sai sem e sem erro; `[{api-key, bearer}, {}]` só com `api-key` → sai sem credencial, sem erro |
| SPEC-016-41 | `-H` não conta como credencial da API | Unit (T02, T09): `/e`, `-H` em `X-API-Key`, sem credencial → sai só com o `-H`, código zero |
| SPEC-016-42 | `Unsent` com aviso | Unit (T02, T09, T11): `/misto` com `bearer` → vai; aviso no stderr e no resultado da tool nomeia `naQuery` e `-p`/`-H` |
| SPEC-016-17 | Mesmo header nunca completo | Unit (T02, T09): `/dup` com `dup1` e `dup2` → recusa de 18 |
| SPEC-016-18 | `AuthError` | Unit (T02, T06, T09): `/e` só com `api-key` → código ≠ 0, `httptest` sem requisição, mensagem com API, `bearer`, `api login ... --scheme bearer`, `GH_OPENAPI_TOKEN__A__BEARER`, `-H "Authorization: ..."`; sem sentinela |
| SPEC-016-19 | Sem parcial → como hoje | Unit (T02, T06, T09): sem credencial nenhuma, `/e` sai sem; host conhecido do `gh` com `GH_TOKEN` → regra de hoje (testes de `token.go` sem mudança) |
| SPEC-016-20 | Motivo por esquema; renovação | Unit (T02, T09): `bearer` presa a outra origem (Put direto), `http` sem confirmação, `entra` com `invalid_grant` em `/web` → 18 com o motivo de cada; D1 nos casos com outro requisito ou `{}` |
| SPEC-016-21 | `own` com qualquer credencial | Unit (T06): `Set` com credencial e `{}` escolhido, ou credencial de esquema não exigido, em host conhecido do `gh` → nenhum `Authorization` do `gh` |
| SPEC-016-22 | `sameOrigin` com `sent` | Unit (T06): redirect na mesma origem leva os dois headers; para outra origem não é seguido e o destino não recebe nada |
| SPEC-016-23 | Conversão da SPEC-007 + mesmas funções | Unit (T12): `swagger2-and.yaml` repete 12, 13, 16, 18 e o `--dry-run` |
| SPEC-016-24 | `Options.Set` | Unit (T11): tool de `/e` → os dois headers no `httptest`, iguais aos do comando gerado |
| SPEC-016-25 | `AuthError` → resultado de erro; `Set` a cada chamada | Unit (T11): tool de `/e` só com `api-key` → erro com `bearer` e o comando; servidor segue; `keystore.Put` de `bearer`; chamada seguinte autentica |
| SPEC-016-26 | `catalog` já usa `Headers` de todos | Unit (T11): schema de toda tool de `auth-and.yaml` sem `X-API-Key`, `Authorization`, `X-Dup` nem propriedade de token |
| SPEC-016-27 | Linha de autenticação nova | Unit (T10): `--help` de `/e`, `/ou`, `/misto`; `/so` com a linha de hoje (teste antigo `TestParametroDeCredencialNaCLI` sem mudança); `/publico` sem linha |
| SPEC-016-28 | `AuthHeaders` por header; `--dry-run` com `AuthError` | Unit (T09): `/e` com login e variável → dois `*** (login)`/`*** (env)`; `-H` → `*** (-H)`; incompleto → mensagem de 18 e código ≠ 0; `entra` vencido → `*** (login)` e o aviso, provedor com contador 0 |
| SPEC-016-29 | `printStatus` por esquema | Unit (T10): colado, navegador (campos da SPEC-008-34), variável do esquema e da API, origem diferente, órfã; varredura de sentinela |
| SPEC-016-30 | `AllRequirements` no `status` | Unit (T01, T10): `auth-and.yaml` lista cada requisito uma vez, completo ou faltando; spec só com `security` por operação (fixture no formato do Mealie) não fica vazia |
| SPEC-016-31 | `apiShow` | Unit (T10): mesmos requisitos agrupados e não enviáveis marcados; com `MockInitWithError` e variáveis definidas a saída é a mesma (não consulta) |
| SPEC-016-32 | `apiLogout` | Unit (T13): duas credenciais → mock vazio para a API (principal, partes, `#pending`), saída cita os dois esquemas e cada variável definida; sem nada → texto de hoje, código zero |
| SPEC-016-33 | `Delete` do conjunto; `staleCredential` com esquemas | Unit (T13): `api remove` e `api refresh`/`api add --force` com origem nova → confirmação lista os esquemas antes de gravar; confirmada, mock vazio; recusada, nada muda |
| SPEC-016-34 | Troca atômica do conjunto | Unit (T03): `set` que falha em cada passo do `Put` v1→v3 e v3→v3 → `LoadAll` devolve o conjunto anterior inteiro; restos, `del` sem efeito e `get` que falha como nos testes da SPEC-008-42 a 44, agora com conjunto |
| SPEC-016-35 | Leitura v1/v2 como conjunto de um | Unit (T03, T13): item v1 e v2 gravados com o `save` de hoje (fixture do formato bruto no mock) → `Resolve` e chamada autenticam as mesmas operações; nada regravado depois de `status`, chamada e tool (mock idêntico) |
| SPEC-016-36 | Migração no login | Unit (T03, T08): v1 e v2 antigos + login de `bearer` junto → v3 com o antigo igual (valor, origem, `AllowHTTP`, OAuth) |
| SPEC-016-37 | Atalhos mantidos; textos de hoje | Unit (T16): suíte inteira, testes antigos sem mudança de asserção; e2e (T16): job `e2e` verde (Mealie, SPEC-003-37, 38) |
| SPEC-016-38 | Seção 7 | Unit (T14): sentinelas em dois esquemas, CLI (`--dry-run`, erro de 18, `status`, `show`, ajuda, login, logout) e MCP (resultado e erro de tool, stderr do servidor) |
| SPEC-016-39 | Sem módulo novo | Unit (T16): `git diff main -- go.mod go.sum` vazio |

## Conformidade com o briefing

- **Mesma fonte, mesmas regras:** a escolha é uma função (`Choose`) chamada
  por `invoke.attach`, que serve CLI, `--dry-run` e MCP.
- **Credenciais:** segredo só no chaveiro (`go-keyring`) ou em variável; o
  formato novo usa os mesmos itens e as mesmas garantias; a credencial só
  vai à origem presa dela; nunca é parâmetro de tool (nenhuma entrada
  nova; 26).
- **Bibliotecas:** nenhuma nova (39).
- **MCP:** todas as tools seguem; erro de requisito incompleto é resultado
  de erro, não 401.
- **`list`, `show`, `call`:** seguem; `api show` ganha linhas.
- **Validação antes do envio:** a recusa de 18 também acontece antes do
  envio (e antes da validação, como a renovação de hoje).
- **Apagar:** sem mudança.

## Alternativas descartadas

- **Um item no chaveiro por esquema** (`<api>#s#<id>`): exige um índice à
  parte (a `go-keyring` não lista) e perde a troca atômica do conjunto; o
  nome do esquema entraria no nome do item (limite de 4096 do macOS).
- **Gravar sempre v3** (também com uma credencial): o binário anterior
  deixaria de ler toda credencial depois de qualquer login, e os testes da
  SPEC-008-22 sobre os itens do mock mudariam.
- **Migrar todos os itens na primeira execução:** escrita no chaveiro em
  `status`/chamada/tool, sem pedido da pessoa.
- **Escolher o requisito em `cmd` antes de `Prepare`:** `cmd` não sabe os
  headers que `-p` põe na requisição; duplicaria regra de `invoke`.
- **Renovar todas as credenciais do navegador antes da chamada** (como
  `effective` faz hoje): falha de um esquema que a operação nem usa
  derrubaria a chamada.
- **Trocar o tipo de `Input.Auth` e `Options.Auth`:** quebraria cerca de
  30 testes de hoje (37); ficam como atalho de uma credencial.

## Riscos

- **Tamanho do conjunto:** dois logins do Entra grandes passam de 32.000
  bytes. Sinal: `ErrTooBig` no segundo login. Ação: subir `maxParts` (cada
  `Delete` tenta todas as posições; no macOS, cada uma é um `security`).
- **Mudança de comportamento mandada pela spec:** operação com `{A, B}` e só
  A hoje sai com A e recebe 401; passa a ser recusada (decisão 1). Variável
  da API + chaveiro em outro esquema: hoje o chaveiro inteiro é ignorado;
  agora o chaveiro vale para os outros esquemas (09). Operação sem login
  do navegador deixa de renovar o token dele.
- **Decisão 5 com `{A, B}` e `{A, C}` em operações diferentes:** login em B
  apaga C e vice-versa (B e C nunca vão juntos), então as duas operações
  não ficam autenticadas pelo chaveiro ao mesmo tempo. Saída: a variável
  de esquema de um deles. É a regra aprovada; a mensagem do login (40)
  diz qual saiu.
- **Seams de teste:** `saveCredential` fica com o tipo de hoje e só é usado
  sem AND; o caso com AND passa por `putCredential`. Se um teste antigo
  substituir `saveCredential` numa spec com AND, ele não intercepta: hoje
  nenhum faz isso (conferido por busca).
- **Binário anterior com v3** (fora de escopo): servidor MCP antigo no ar
  dá "item ilegível" depois do segundo login, até reiniciar.
- **Colisão entre APIs** depende de ler specs de outras APIs só quando a
  variável está definida e o prefixo bate; spec enorme (NetBox) nesse caso
  raro custa uma leitura por chamada no MCP.

## Conferido

Só leitura (sem `Bash`, nada rodou): `CLAUDE.md`, `docs/specs/README.md`,
os modelos, a SPEC-016 inteira, SPEC-003 (spec e começo do plano), SPEC-008
(plano inteiro e critérios 21 a 44), critérios de credencial da SPEC-004,
SPEC-001-19, SPEC-002-22, SPEC-011-12 a 21; código:
`internal/credential/credential.go`, `internal/keystore/keystore.go`,
`internal/invoke/auth.go`, trechos de `invoke.go` (`Input`, `Prepare`,
`send`), `pages.go` (`secretsOf`), `upload.go`, `internal/oauth/ensure.go`,
`cmd/auth.go`, `cmd/loginweb.go`, `cmd/api.go`, trechos de `cmd/call.go`
(`execute`), `cmd/generated.go` (ajuda e `effective`), `cmd/mcp.go`,
`cmd/show.go`, `internal/mcpserver/server.go` (`Options.Auth`),
`testdata/auth.yaml`, `testdata/oauth.yaml` (global `[{entra}, {relativo},
{oidc}]`); uso de `keystore.*`, `saveCredential` e `Input.Auth` nos testes,
por busca. Lidos, por fixarem comportamento que este plano mexe:
`TestServerInvalidoNaoRenova`, `TestRenovacaoNaChamada`, `TestMCPRenovacao`,
`TestStatusLogoutWeb` (`cmd/loginweb_test.go`), `TestDryRunMascara`,
`TestSigiloEmMensagens`, `TestLogoutEStatus`, `TestRestosNoChaveiro`,
`TestParametroDeCredencialNaCLI` (`cmd/auth_test.go`) e
`TestSwagger2RefreshPorOrigem`. Todos usam operações que exigem o esquema
do login (a renovação dentro de `attach` ainda acontece neles) e specs sem
AND; com D1 = A, o `TestMCPRenovacao` (renovação recusada, nenhum outro
requisito com credencial) segue com o erro da SPEC-008-27.

## Não conferido

- Nenhum código rodou; números de teste e linhas vêm de busca.
- Se o `net/http` mantém `X-API-Key` em redirect de mesmo host (esperado:
  só `Authorization`, `Cookie` e `WWW-Authenticate` saem, e só para outro
  domínio); o teste de 22 confere.
- O que um binário anterior faz com v3 (o `state` antigo só acha a gen com
  `v == 2`; daí a gen v3 em `#pending`): descrito pela leitura do código;
  o teste (T03) simula o `Delete` antigo apagando só o principal e as gens
  de `#pending`, não roda o binário antigo.
- Chaveiro real em macOS e Windows com o conjunto (tamanho, número de
  chamadas ao `security`).
- Texto da issue #103 no GitHub.
- Os critérios da SPEC-004 e o alvo da SPEC-002 da emenda foram achados
  por busca: a SPEC-002 não tem critério próprio da linha de autenticação;
  o alvo é a SPEC-002-22 (e a SPEC-003-36, que criou a linha).
- SPEC-011 a 013: lidas por busca; nenhuma pede emenda (a SPEC-011-12, "sem
  renovar credencial" em recusa, segue valendo porque a renovação fica
  depois dessas recusas).
- Testes de `internal/mcpserver`, `internal/invoke` e `internal/oauth` não
  foram lidos por inteiro: só os lugares que usam `Auth`, por busca. Um
  que espere renovação numa operação que não usa o login do navegador
  quebraria (não achado).

## Decidido pelo Ian em 2026-12-30

O Ian aprovou a spec, este plano e as tarefas em 2026-12-30, com as
decisões abaixo e as ressalvas do `seguranca` (comentário na issue #103),
já refletidas no texto acima.

- **D1 = A, com limite:** a renovação que falha só deixa a chamada seguir
  com outro requisito completo (com aviso que nomeia o esquema e o comando
  de login) quando a recusa é **definitiva** (4xx do provedor ou sem
  refresh token). Erro passageiro (rede, trava, chaveiro, login apagado)
  falha como hoje (SPEC-008-27). Sem outro requisito completo, também com
  `{}` na lista, a chamada não sai e dá o erro da SPEC-008-27.
- **D2 = A:** requisito só com esquemas não enviados vale como `{}` (só
  quando nenhum outro está completo; sai sem credencial, com o aviso da
  decisão 4), com `own` verdadeiro (o token do `gh` não vai).
- **D3 = A:** o bearer padrão não tem variável de esquema; vale
  `GH_OPENAPI_TOKEN_<NOME>`.
- **Conjunto ilegível no chaveiro:** o login num esquema novo é recusado,
  nada é gravado e a mensagem manda rodar `gh openapi api logout <api>`;
  nunca é descartado em silêncio.
- **Ressalvas do `seguranca`** (1 a 10): Renew conferido de novo (§1);
  comandos só com nomes em `[A-Za-z0-9._-]` (§1, §6); erro de leitura não
  vira conjunto vazio (§2); spec ilegível de outra API conta como colisão
  (§3); margem no login v3 (§2); gen v3 sempre em
  `#pending` (§2); `Load`/`Update`/`Effective` com 2+ dão erro (§2); `own`
  com qualquer fonte (§5); `SchemeEnvName` só ASCII (§1); `--scheme` e erro
  do provedor limitado no `Ensure` (§4).

### Pontos para o Ian (leitura do `implementador`, 2026-12-30)

Os dois primeiros: **Decidido pelo Ian em 2026-12-30**, aceitos como
estão (retrabalho 2 do PR #112). Os dois últimos também foram decididos
pelo Ian em 2026-12-30, com mudança:

- **"Login num esquema novo" com conjunto ilegível:** a recusa vale quando o
  esquema do login vai junto de outro (`keep` não vazio), porque só aí o
  conjunto antigo seria mantido. Sem AND (`keep` vazio), o login substitui
  tudo, como antes da SPEC-016 (o item ilegível seria apagado de qualquer
  jeito pela decisão 5), e a saída diz `Warning: the stored credential of
  <api> could not be read and was replaced by this login.` Se o Ian quiser a
  recusa também nesse caso, muda o comportamento de hoje (SPEC-003-06).
  **Decidido pelo Ian em 2026-12-30:** aceito como está.
- **Margem da ressalva 5:** 8.000 bytes (login v3 até 24.000; renovação até
  32.000). Dois logins do Entra comuns (2 a 4 KiB cada, com o refresh) cabem
  com folga. **Decidido pelo Ian em 2026-12-30:** aceito como está.
- **Aviso de esquema não enviado no MCP** (`seguranca`, ressalva 2 no PR
  #112). **Decidido pelo Ian em 2026-12-30:** no resultado da tool o aviso
  só nomeia o esquema, sem `-p` nem `-H` (não convidar o agente a pôr
  segredo em argumento de tool); na CLI o texto fica. O `mcpserver` tira o
  fim `credential.UnsentCLI` de cada aviso em `withWarnings`.
- **408 e 429 na renovação** (`seguranca`, observação de D1 no PR #112).
  **Decidido pelo Ian em 2026-12-30:** são erro passageiro (a chamada falha
  como em erro de rede, sem cair para outro requisito e sem marcar
  `Refused`); os demais 4xx e a falta de refresh token seguem como recusa
  definitiva (`ensure.go`).

## Decisões que estavam em aberto (registro)

**D1 — Renovação que falha e outro requisito (recomendado A).** A spec diz
nas linhas 85-93 e no 20 que credencial com "renovação recusada conta como
ausente para a escolha", e nas linhas 127-132 que "renovação que falha num
esquema do requisito escolhido faz a chamada inteira não sair" (emenda da
SPEC-008-27). Com `[{entra}, {api-key}]`, renovação de `entra` falhando e
`api-key` gravada, as leituras divergem. (A) Vai `api-key` (o 20: conta
como ausente) com um aviso que diz que a renovação de `entra` falhou e o
comando `api login --web`; sem outro requisito completo, a chamada não sai
e dá o erro da SPEC-008-27, também com `{}` na lista (quem fez login
esperava autenticar). (B) Qualquer renovação que falha no primeiro
requisito candidato derruba a chamada (SPEC-008-27 sempre). (C) Como A,
mas com `{}` na lista a chamada sai anônima (leitura literal do 16). Com
um requisito só, as três dão o erro de hoje.

**D2 — Requisito só com esquemas não enviáveis (recomendado A).** Ex.:
`[{basico}, {bearer}]`. Pela decisão 4 lida ao pé da letra, `{basico}` é
"completo" (não tem enviável faltando) e, por vir antes, nada iria; hoje
o `bearer` vai. (A) Tratar como `{}`: só vale se nenhum outro está
completo; aí sai sem credencial e com o aviso da decisão 4. Mantém o hoje.
(B) Ao pé da letra: completo, nada vai.

**D3 — Variável do bearer padrão (recomendado A).** Spec sem
`securitySchemes` tem um esquema sem nome. (A) Sem variável de esquema;
vale `GH_OPENAPI_TOKEN_<NOME>` (já é o primeiro enviável). (B) Um nome
fixo, ex. `GH_OPENAPI_TOKEN__<NOME>__BEARER` (pode colidir com um esquema
real chamado `bearer` noutra versão da spec).
