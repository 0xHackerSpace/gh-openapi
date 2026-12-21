---
spec: SPEC-008
criado_em: 2026-12-08
atualizado_em: 2026-12-08
---

# Plano — SPEC-008

## Abordagem

O login pelo navegador é um ramo de `api login` (`--web`) que termina no
mesmo lugar do login colado: uma `credential.Credential` com `Source:
"login"` no chaveiro, presa à origem da API. Daí em diante o envio é o de
hoje (`invoke.attach`, `sameOrigin`, máscara do `--dry-run`), sem regra
nova (23). O que muda:

- **Novo pacote `internal/oauth`**, só biblioteca padrão: endereços e
  descoberta OIDC, PKCE e `state`, URL de autorização, receptor em
  loopback, troca do código, renovação, saneamento de erro do provedor e
  abertura do navegador. Não conhece terminal nem MCP.
- **`internal/keystore`** passa a gravar a credencial do navegador em
  vários itens com troca atômica (decisão 4), apaga todos eles no logout,
  no `api remove` e na troca de origem, e ganha uma trava entre processos.
- **`internal/credential`** ganha o tipo `OAuth` (dados do login pelo
  navegador), sem I/O, como hoje.
- **`cmd`**: o ramo `--web` do `api login`, o `api status` com os campos
  do 34, o aviso do logout, e `effective` passa a renovar antes do envio
  (CLI e MCP), nunca no `--dry-run`.

Nenhuma dependência nova: `go.mod` e `go.sum` sem diff (40). Não se usa
`golang.org/x/oauth2` (decisão do dono na delegação) nem o
`go-gh/pkg/browser` (ver parte 6: ele traria dois módulos novos).

| Parte | Sabe | Não sabe |
|---|---|---|
| `internal/oauth` | endereços, descoberta, `issuer`, `https`/loopback, PKCE, `state`, receptor, troca, renovação, erro do provedor, navegador | terminal, chaveiro (só pela API do `keystore`), MCP, spec além do `securitySchemes` |
| `internal/keystore` | itens do chaveiro (v1 colado, v2 navegador), troca atômica, limpeza, trava entre processos, limite de tamanho | rede, OAuth |
| `internal/credential` | tipo `OAuth`, validade (`Expiring`) | I/O |
| `cmd` | flags, resumo e confirmação no terminal, ordem do login, `status`, `logout`, quando renovar | protocolo |
| `internal/invoke`, `internal/mcpserver` | nada muda (o token chega em `in.Auth` como hoje) | — |

### 1. Tipos (`internal/credential`)

```go
type OAuth struct {
	ClientID          string
	AuthURL, TokenURL string    // confirmados no login; renovação usa estes (26)
	Issuer            string    // "" quando não houve descoberta
	Scopes            []string  // pedidos (reenviados na renovação)
	Granted           []string  // "scope" da resposta; sem ele, os pedidos
	Refresh           string    // segredo; "" = sem token de renovação
	Expiry            time.Time // zero = validade desconhecida (28)
	Refused           bool      // a última renovação foi recusada pelo provedor (34)
}
// em Credential: OAuth *OAuth // nil = token colado ou variável
func (o *OAuth) Expiring(now time.Time) bool // !Expiry.IsZero() && now.Add(60s) >= Expiry
```

`Credential.Value` segue sendo o token de acesso; `Source` segue `login`
(o `--dry-run` mostra a fonte `login`, 36). O `id_token`, se vier, é
descartado na troca e nunca gravado.

### 2. Chaveiro em vários itens (`internal/keystore`)

Limites lidos na fonte da `go-keyring` v0.2.8: Windows recusa senha acima
de 2560 bytes (`keyring_windows.go`); macOS grava
`go-keyring-base64:` + base64 da senha num comando de até 4096 bytes com
serviço e usuário (`keyring_darwin.go`), o que dá cerca de 2.950 bytes
crus; Linux sem limite prático. O mock (`keyring_mock.go`) não tem
limite nenhum.

- **Formato v2** (só login pelo navegador; o colado segue v1, sem
  mudança). Item principal, usuário `<api>` (o mesmo de hoje):
  `{"v":2,"gen":"<16 hex aleatórios>","n":<partes>,"sum":"<sha256 hex>"}`,
  sem segredo. Partes, usuários `<api>#<gen>#<i>` (`i` de 0 a `n-1`),
  cada uma com até **2000 bytes** do JSON da credencial (cabe nos dois
  limites com folga). O JSON tem token de acesso, renovação, validade,
  `client_id`, endereços, `issuer`, escopos pedidos e concedidos,
  `refused`, esquema, origem e `allow_http`.
- **Teto:** 16 partes (32.000 bytes). Acima disso, `Save` recusa **antes
  de gravar qualquer item**: `credencial do login pelo navegador grande
  demais para o chaveiro (N bytes; limite 32000); nada foi gravado` (21).
- **Troca atômica** (21, 22), sempre sob a trava da parte 3:
  1. grava `<api>#pending` = lista (por vírgula) da gen nova, da antiga e
     dos restos que ainda houver (emenda da issue #24; antes, só uma gen);
  2. grava as partes da gen nova;
  3. grava o item principal apontando para a gen nova (um `Set` só:
     substituição de um item é atômica nos três chaveiros);
  4. apaga as partes da gen antiga (se o item anterior era v2) e o
     `<api>#pending`.
  Interrompida antes do passo 3: o principal ainda aponta para a
  credencial anterior, inteira. Depois do 3: a nova, inteira. Restos de
  uma gravação interrompida ficam listados em `#pending` e são apagados
  no começo da gravação seguinte, no logout e no `api remove`. Falha num
  `Set` do passo 2 ou 3 apaga as partes já gravadas. Só sai de `#pending` a
  gen cujas partes saíram todas; o que sobra vira erro (`ErrLeftover`) no
  login e no logout, não na renovação (42, 43).
- **Leitura:** principal v1 → como hoje. v2 → lê as `n` partes da gen,
  confere a quantidade e o `sum`; parte faltando ou soma diferente →
  `item do chaveiro ilegível; refaça o login (gh openapi api login --web
  <nome>)`. Nunca combina partes de duas gens (as chaves levam a gen).
- **`Save` v1 (login colado) sobre v2** grava o principal v1 e depois
  apaga as partes v2 e o `#pending` (22; emenda SPEC-003-06).
- **`Delete`** apaga principal, partes da gen e partes de `#pending`
  (cada `i` de 0 a 15, ignorando `ErrNotFound`), e diz se havia
  credencial (35; emendas SPEC-003-29, 31; `dropCredential` do 22 da
  SPEC-003 passa por aqui sem mudança).
- **`ErrSetDataTooBig`** deixa de virar "chaveiro indisponível": `wrap`
  o mapeia para `ErrTooBig` com texto próprio (21). Vale também para o
  colado (hoje um token colado acima de 2560 bytes no Windows aparece como
  chaveiro indisponível).
- **Teste dos limites (20):** `keystore` chama o chaveiro por `var set =
  keyring.Set` (e `get`, `del`). O teste troca `set` por um que aplica a
  regra exata da fonte da biblioteca: Windows `len(senha) > 2560`; macOS
  `len("add-generic-password -U -s 'gh-openapi' -a '<usuário>' -w
  'go-keyring-base64:<base64>'\n") > 4096`; e devolve
  `keyring.ErrSetDataTooBig`. Sempre sobre `keyring.MockInit()`.
- Downgrade: um binário antigo lê o principal v2 como "ilegível; refaça o
  login". Aceito.

### 3. Trava entre processos (`internal/keystore/lock*.go`)

```go
func Lock(ctx context.Context, api string) (unlock func(), err error)
```

- Arquivo `<config.ConfigDir()>/openapi/locks/<api>.lock` (pasta `0700`,
  arquivo `0600`, vazio; nunca contém segredo).
- `lock_unix.go` (`//go:build unix`): `syscall.Flock(fd, LOCK_EX|LOCK_NB)`
  em laço com espera de 50 ms até o `ctx` acabar. `lock_windows.go`:
  `LockFileEx` com `LOCKFILE_EXCLUSIVE_LOCK|LOCKFILE_FAIL_IMMEDIATELY`
  por `syscall.NewLazyDLL("kernel32.dll")` (biblioteca padrão; conferido
  que `syscall.NewLazyDLL` existe no Go 1.26.7; `golang.org/x/sys/windows`
  mudaria o `go.mod`). O sistema solta a trava quando o processo morre:
  não há trava órfã.
- Tempo máximo de espera: 30 s; estourado, o erro diz que outro processo
  está renovando o login de `<api>` e a chamada não sai.
- Quem trava: `Save`, `Delete` e a renovação (parte 5). O MCP já serializa
  as chamadas do próprio processo com o `sync.Mutex` de `ServeMCP`; a
  trava de arquivo cobre CLI × MCP e dois MCP (29).

### 4. Login pelo navegador (`cmd/auth.go`, `internal/oauth`)

Flags novas de `api login`: `--web`, `--client-id`, `--issuer`,
`--auth-url`, `--token-url`, `--scope` (repetível). `--scheme` segue. Sem
`--web`, nenhuma delas é aceita e o caminho de hoje não muda (01). Ordem,
com "nada gravado" em toda recusa:

1. **Flags (03, 08).** `--auth-url` sem `--token-url` (ou o inverso) →
   recusa; qualquer um dos dois com `--issuer` → recusa. Sem
   `--client-id` → `falta o client_id: informe --client-id <id> (da App
   Registration de cliente público); nada foi gravado`. Não existe flag,
   pergunta nem variável de `client_secret`; a ajuda diz que só cliente
   público é aceito.
2. **Registro** (`registered`, como hoje; SPEC-003-05).
3. **Chaveiro (10).** `keystore.Probe`; indisponível → `chaveiro do
   sistema indisponível: o login pelo navegador precisa dele; para um
   token colado use a variável GH_OPENAPI_TOKEN_<NOME>; nada foi gravado`.
   Antes de qualquer rede.
4. **Esquema e endereços (02, 03).**
   - Com flags de endereço: o esquema é escolhido por `chooseScheme`
     entre os enviáveis do tipo `bearer` (os de `Authorization`); a fonte
     dos endereços é `flag`.
   - Sem flags: candidatos são os esquemas `oauth2` com
     `flows.authorizationCode` e os `openIdConnect`
     (`doc.Components.SecuritySchemes`; Swagger 2.0 `accessCode` chega
     como `authorizationCode` pela conversão da SPEC-007). `--scheme` fora
     dos candidatos, ou nenhum candidato → `o esquema <nome> (<tipo>) não
     tem login pelo navegador; informe --issuer, ou --auth-url e
     --token-url`. Vários → `chooseScheme` restrito aos candidatos. A
     fonte é `spec`.
   - `authorizationUrl`/`tokenUrl` relativos são resolvidos contra o
     endereço base do registro (OpenAPI 3: relativos ao server).
     `refreshUrl` é ignorado: a renovação usa o `tokenUrl` (Lacunas).
5. **Descoberta OIDC (04, 09).** Com `--issuer` ou `openIdConnectUrl`:
   `GET <issuer sem / final>/.well-known/openid-configuration` (ou o
   `openIdConnectUrl` como veio). O emissor esperado é o `--issuer`, ou o
   `openIdConnectUrl` sem o sufixo `/.well-known/openid-configuration`
   (sem o sufixo → recusa: emissor desconhecido). `issuer` do documento
   diferente, comparação exata de texto (OIDC Discovery 4.3) → `o emissor
   do documento de descoberta (<doc>) difere do pedido (<pedido>); nada
   foi gravado`. Usa `authorization_endpoint`, `token_endpoint` e
   `scopes_supported`. Cliente sem credencial, tempo de 30 s, corpo até 1
   MiB, redirect não seguido.
6. **`https` ou loopback (05).** `oauth.CheckEndpoint(u)`: `https`, ou
   `http` com `credential.Loopback(host)`; sem `user:senha@`, sem
   fragmento. Vale para descoberta, autorização e token, antes de abrir o
   navegador.
7. **Escopos (09).** `--scope`; senão as chaves de `scopes` do fluxo, em
   ordem alfabética (no `openIdConnect`, não há escopos na spec: só
   `--scope`); nenhum → recusa. `offline_access` acrescentado quando a
   descoberta o lista em `scopes_supported` e ele não foi pedido.
8. **Endereço base da API:** mesma regra da SPEC-003-39 (confirmação de
   `http` fora de loopback, `AllowHTTP` gravado).
9. **Resumo (06)**, sempre, na saída do login: API e origem, origem do
   endereço de autorização, origem do endereço de token, fonte (flag,
   spec ou descoberta), `client_id`, escopos.
10. **Confirmação (07).** Fonte `spec` (inclusive descoberta pelo
    `openIdConnectUrl` da spec) e origem de autorização ou de token
    diferente da origem da API → `confirm` de hoje: `Os endereços do
    provedor vêm da spec e não estão em <origem da API>; quem os controla
    recebe o código e o token de renovação. Continuar?`. Sem terminal →
    recusa com `... informe os endereços por flag (--issuer, ou --auth-url
    e --token-url); nada foi gravado`. Fonte `flag` não pergunta.
11. **Receptor e navegador** (parte 6); **troca** (parte 5).
12. **Gravação** sob a trava (`keystore.Save` v2); saída: `Login de
    <api> pelo navegador gravado no chaveiro, presa a <origem>; o token
    vence em <data local> (ou: validade desconhecida)`. Aviso da variável
    como hoje.

### 5. Protocolo (`internal/oauth`)

```go
type Endpoints struct{ Auth, Token *url.URL; Issuer string; ScopesSupported []string }
func Discover(ctx context.Context, issuerOrURL string, wellKnown bool) (Endpoints, error)
func CheckEndpoint(u *url.URL) error
func NewPKCE() (verifier, challenge string, err error)  // 32 bytes de crypto/rand, base64url; challenge = base64url(sha256)
func NewState() (string, error)                        // 32 bytes de crypto/rand, base64url (256 bits)
func AuthURL(e Endpoints, clientID, redirect, state, challenge string, scopes []string) string
func Exchange(ctx context.Context, e Endpoints, clientID, code, verifier, redirect string) (Token, error)
func Refresh(ctx context.Context, tokenURL *url.URL, clientID, refresh string, scopes []string) (Token, error)
type Token struct{ Access, Refresh string; Expiry time.Time; Granted []string } // sem id_token
var Transport http.RoundTripper // trocável em teste, como invoke.Transport
```

- **URL de autorização (12):** mantém a query que o endereço já tiver e
  define `response_type=code`, `client_id`, `redirect_uri`, `scope`
  (separados por espaço), `state`, `code_challenge`,
  `code_challenge_method=S256`. `plain` não existe no código.
- **Cliente do endereço de token (18, 24):** `http.Client` próprio, tempo
  de 30 s, `CheckRedirect` que devolve erro (`o endereço de token
  redirecionou para <destino sem query>; nada foi gravado`), nenhum
  header de autenticação (nem `Authorization`, nem o token do `gh`).
  `POST` `application/x-www-form-urlencoded`: troca com `grant_type=
  authorization_code`, `code`, `redirect_uri`, `client_id`,
  `code_verifier`; renovação com `grant_type=refresh_token`,
  `refresh_token`, `client_id`, `scope` (os pedidos). Só ao `TokenURL`
  confirmado. O token de acesso nunca é enviado a endereço do provedor.
- **Resposta (18):** corpo até 1 MiB; `access_token` não vazio;
  `token_type` igual a `Bearer` sem caixa; `expires_in` número (ou texto
  numérico) → `Expiry = agora + expires_in`; ausente → zero (28); `scope`
  → `Granted`; `refresh_token` ausente na renovação → mantém o anterior;
  presente → substitui (25).
- **Erro do provedor (15, 37):** status não 2xx com JSON → só `error` e
  `error_description`, em uma linha: runes de controle e de formato
  (`unicode.IsControl`, `unicode.Cf`, ex.: U+202E) trocadas por espaço,
  cada campo truncado em 200 runes com `…`. Sem JSON → `o provedor
  respondeu <status>`. O corpo nunca entra em erro.
- **Renovação (25 a 30), `oauth.Ensure`:**

  ```go
  func Ensure(ctx context.Context, c *credential.Credential) (*credential.Credential, error)
  ```

  1. `c == nil`, `c.Source != "login"` ou `c.OAuth == nil` → devolve `c`
     (variável vale sem renovar, 30; colado igual a hoje).
  2. `!c.OAuth.Expiring(now)` → devolve `c` (sem validade nunca renova,
     28).
  3. `keystore.Lock(ctx, api)`; relê `keystore.Load(api)`: outro processo
     pode ter renovado (29). Se o relido não está vencendo → devolve.
  4. Sem `Refresh` → erro (27). Com → `oauth.Refresh` no `TokenURL`
     gravado, com o `ClientID` gravado (26).
  5. Sucesso → `keystore.Save` do par novo (`Refused=false`); devolve.
     Recusa do provedor (`invalid_grant` ou outro 4xx) → grava
     `Refused=true` (34) e devolve erro. Erro de rede → erro, sem gravar.
  6. Erro (27): `a renovação do login de <api> falhou (<motivo saneado>):
     refaça o login com gh openapi api login --web <api>; nada foi
     enviado`. Nenhum caminho abre o navegador.
- **`cmd.effective(reg, doc, dry bool)`**: `keystore.Effective` e, se
  `!dry`, `oauth.Ensure` com contexto de 30 s. `call` e o comando gerado
  passam o `--dry-run`; o `--dry-run` nunca fala com o provedor nem grava
  no chaveiro (o header sai mascarado com fonte `login`, 36). `ServeMCP`
  passa `false` (31). `api status` não renova.
- A renovação acontece antes da validação dos parâmetros (o `effective`
  já vem antes de `Prepare` hoje). Uma chamada inválida pode renovar o
  token; nada vai à API.

### 6. Receptor e navegador (`internal/oauth/loopback.go`, `browser.go`)

```go
func Listen() (*Receiver, error)                 // net.Listen("tcp", "127.0.0.1:0")
func (r *Receiver) RedirectURI() string           // http://127.0.0.1:<porta>/callback (D1)
func (r *Receiver) Wait(ctx context.Context, state string) (code string, err error)
var Timeout = 5 * time.Minute                    // trocável em teste
var OpenBrowser = open                           // trocável em teste
```

- **Só loopback (13):** escuta só em `127.0.0.1`; o handler confere
  também que o `RemoteAddr` é loopback e que o `Host` é
  `127.0.0.1:<porta>` (contra DNS rebinding). Só `GET /callback`; outro
  caminho ou método → 404 sem conteúdo.
- **`state` (14):** comparação com `subtle.ConstantTimeCompare`. Sem
  `state` ou diferente → página de erro (400), e o receptor segue
  esperando. Também um `error` do provedor só encerra o login com o
  `state` certo (sem ele, é tratado como retorno inválido): uma página
  qualquer não derruba o login.
- **Erro do provedor (15):** `error`/`error_description` saneados como na
  parte 5; login termina com código diferente de zero, nada gravado.
- **Fim (16):** primeiro retorno válido, erro do provedor, `Timeout` ou
  `ctx` cancelado (o `api login` usa `signal.NotifyContext` com
  `os.Interrupt`, como o `mcp`). O servidor é fechado com `Shutdown` em
  todos os casos; depois do primeiro código, outro retorno recebe "login
  já concluído".
- **Página (17):** HTML fixo, sem refletir nenhum parâmetro, com
  `Cache-Control: no-store`, `Referrer-Policy: no-referrer` e
  `Content-Security-Policy: default-src 'none'`. Sucesso: `Login
  concluído. Pode fechar esta aba.` Erro: texto fixo por caso.
- **Navegador (11):** a URL vai para o stderr (`Abra no navegador, se ele
  não abrir: <url>`) e `OpenBrowser(url)` é chamado depois da
  confirmação. Falha ao abrir → aviso no stderr e o login segue
  esperando.
- **Abrir o navegador sem dependência nova.** O `go-gh` v2.17.0 tem
  `pkg/browser` (lido em
  `~/go/pkg/mod/github.com/cli/go-gh/v2@v2.17.0/pkg/browser/browser.go`),
  mas ele importa `github.com/cli/browser` e `github.com/google/shlex`,
  que **não estão no `go.sum`** (conferido): usá-lo violaria 40. `open`
  reproduz o essencial dele com `os/exec`: lançador de `GH_BROWSER`,
  senão a chave `browser` da configuração do `gh` (`config.Read`, já
  usado pela extensão), senão `BROWSER`, dividido por `strings.Fields`
  (shortcut: sem aspas, como o `shlex` faria; trocar se alguém precisar);
  sem lançador, `xdg-open` (Linux e BSD), `open` (macOS) ou `rundll32
  url.dll,FileProtocolHandler` (Windows). A URL vai como argumento único,
  sem shell; só `https` ou `http` em loopback chega aqui (parte 4, passo
  6). `exec.LookPath` (Go ≥ 1.19) já recusa executável da pasta atual.
- **Máquina remota (decisão 1):** a porta aparece no `redirect_uri` da
  URL impressa; a pessoa faz `ssh -L <porta>:127.0.0.1:<porta>` e abre a
  URL no navegador local. Sem flag de porta (não foi pedida).

### 7. Estado, logout e remoção (`cmd/auth.go`)

- `printStatus` com `c.OAuth != nil` (34): `Credencial: chaveiro (login
  pelo navegador)`, `client_id`, `Autorização: <origem>`, `Token:
  <origem>`, `Escopos: <concedidos>`, `Validade: <data local> (vencido)`
  ou `desconhecida`, `Renovação: sim|não`, e `Última renovação: recusada
  pelo provedor (refaça o login com --web)` quando `Refused`. Nunca
  valor, prefixo, tamanho nem hash de token. Com a variável definida, a
  linha de hoje (vale a variável; 30).
- `apiLogout` (35): `keystore.Delete` (todos os itens, sob a trava); com
  login do navegador, acrescenta `Os tokens seguem válidos no provedor
  até vencer (não há revogação).` `api remove` e `dropCredential` já
  chamam `keystore.Delete`.

### 8. Sigilo (36, 37)

- Segredos: código, verificador, token de acesso, token de renovação,
  `id_token`. Nenhum vai para `fmt` de saída, erro, aviso, ajuda,
  `--dry-run`, resultado de tool ou página. Erros de `net/http` e de
  `url` que poderiam trazer a URL com query (`*url.Error` cita a URL) são
  embrulhados em texto próprio com só o host; a URL de autorização (que
  tem `state` e `code_challenge`, não segredos pela spec) só vai ao
  stderr no passo do navegador.
- Os testes usam sentinelas distintos para cada segredo no provedor falso
  e varrem stdout, stderr, erros, página, resultado de tool e o
  `--dry-run`.

### 9. Provedor falso (`internal/oauth/oauthtest`)

Pacote de apoio aos testes (só importado por `_test.go` e pelo e2e), em
cima de `httptest.Server` em loopback. Nenhuma rede externa, nenhuma
conta real (38).

- `GET /.well-known/openid-configuration` com `issuer` configurável
  (igual, diferente), `scopes_supported` com ou sem `offline_access`.
- `GET /authorize`: confere `response_type=code`, `client_id`,
  `redirect_uri` em `http://127.0.0.1:<porta>/callback`,
  `code_challenge_method=S256`, `state` com ≥ 43 caracteres base64url;
  guarda o `code_challenge`; redireciona para o `redirect_uri` com `code`
  e `state` (ou `error=access_denied&error_description=...`, ou `state`
  trocado, conforme o modo).
- `POST /token`: confere o verificador contra o desafio (S256), uso
  único do código, `client_id`, ausência de `client_secret` e de header
  `Authorization`; emite tokens sentinela com tamanho configurável (8 KiB
  de acesso e 4 KiB de renovação no 20), `expires_in` configurável ou
  ausente, `token_type` configurável; renovação **com rotação** que
  invalida o token de renovação anterior (29); modos: recusa
  (`invalid_grant`), erro com descrição longa e com caracteres de
  controle, redirect, `token_type` `mac`, sem `access_token`.
- Contadores por rota e registro das requisições (para 24: nenhuma
  requisição ao provedor leva o token de acesso; nenhuma à API leva o
  código ou o token de renovação).
- **Navegador simulado:** função que recebe a URL de autorização, faz o
  `GET` no `/authorize` com um `http.Client` que segue o redirect até o
  receptor e devolve o corpo da página (17). Substitui
  `oauth.OpenBrowser` nos testes.

### 10. Roteiro do teste manual no Entra (Ian, 39)

Só o Ian executa; nenhum agente usa conta real. Linux. Os valores
(`tenant`, `client_id`) não são segredo, mas não vão para o repo nem para
a issue.

1. **App Registration** (Entra admin center, Identity > Applications >
   App registrations > New registration): nome `gh-openapi-teste`; "Contas
   somente neste diretório organizacional"; sem URI de redirecionamento
   nesta tela. Anotar o *Application (client) ID* e o *Directory (tenant)
   ID* (GUID).
2. **Plataforma** (Authentication > Add a platform > **Mobile and desktop
   applications**): URI personalizada `http://127.0.0.1/callback` (D1 A).
   Se o portal recusar `127.0.0.1`, editar o Manifest: em `replyUrlsWithType`, `{"url":
   "http://127.0.0.1/callback", "type": "InstalledClient"}`. **Não** usar
   a plataforma Web (o Entra exigiria `client_secret`, erro
   `AADSTS7000218`) nem SPA (exige `Origin`, erro `AADSTS9002327`). "Allow
   public client flows" pode ficar desligado (é para device code e
   senha).
3. **Permissão** (API permissions): Microsoft Graph, delegada,
   `User.Read` (vem por padrão). Consentimento do próprio usuário basta.
4. **Spec local** `graph-me.yaml` numa pasta de rascunho (cópia de
   `testdata/entra-graph-me.yaml` com `<TENANT_ID>` trocado): `servers`
   `https://graph.microsoft.com/v1.0`; `securitySchemes.entra` `oauth2`
   `authorizationCode` com
   `https://login.microsoftonline.com/<TENANT_ID>/oauth2/v2.0/authorize`
   e `.../token`, escopos `https://graph.microsoft.com/User.Read` e
   `offline_access`; `security` global `entra`; `GET /me` (`operationId:
   getMe`).
5. **Binário do branch:** no clone, no branch do PR, `gh extension remove
   openapi` (se já instalada) e `make install`. Não exportar
   `GH_OPENAPI_TOKEN_GRAPH` (a variável vale sobre o login).
6. **Login pela spec (confirmação, 07):** `gh openapi api add graph
   ./graph-me.yaml`; `gh openapi api login graph --web --client-id
   <client_id>`. Conferir: resumo com as origens
   `https://login.microsoftonline.com:443` e `https://graph.microsoft.com:443`
   e a pergunta de confirmação; navegador abre; login com MFA; página
   "Login concluído"; mensagem com a validade.
7. **Login pelo emissor (04):** `gh openapi api login graph --web
   --client-id <client_id> --issuer
   https://login.microsoftonline.com/<TENANT_ID>/v2.0 --scope
   https://graph.microsoft.com/User.Read`. Conferir que não pergunta, que
   `offline_access` entrou (se a descoberta o listar) e que o login
   substitui o anterior. Usar o GUID do tenant: com o nome de domínio, o
   `issuer` do documento (GUID) difere e o login é recusado (04).
8. **Chamada pela CLI:** `gh openapi graph me get` → JSON do perfil.
   `gh openapi graph me get --dry-run` → `Authorization` mascarado, fonte
   `login`.
9. **Chamada pela tool:** `claude mcp add graph -- gh openapi mcp graph`
   (ou `claude -p` com `--mcp-config`) e pedir a chamada de `me_get`.
10. **Renovação:** `gh openapi api status graph` mostra a validade
    (60 a 90 min no Entra). Depois dela, repetir 8 e 9 sem login: a
    chamada sai, e o `status` mostra a validade nova. Opcional: rodar 8 e
    9 ao mesmo tempo logo depois de vencer (29).
11. **Estado:** `gh openapi api status graph` sem nenhum valor de token.
12. **Logout:** `gh openapi api logout graph` com o aviso de que os
    tokens seguem válidos; `status` sem credencial; `me get` → 401.
    `gh openapi api remove graph`.
13. Registrar nas Notas de estado: o que passou, o commit do binário, se
    o Entra trocou o token de renovação (o `status` não mostra valor nem
    tamanho; dá para inferir pela renovação seguinte funcionar), se
    `offline_access` veio na descoberta, e o que não foi testado. Nunca
    `tenant`, `client_id` nem token.

O chaveiro é o do desktop do Ian, de propósito: é o uso real. Os itens
ficam no serviço `gh-openapi`, usuários `graph`, `graph#...`; o passo 12
os apaga.

### 11. Revisão do `seguranca`

Obrigatória (credencial, rede, chaveiro, processo local que aceita
conexão). Foco:

- **Receptor (T05):** escuta só em `127.0.0.1`; `RemoteAddr` e `Host`
  conferidos; só `GET /callback`; `state` de 256 bits de `crypto/rand`,
  comparado em tempo constante, novo a cada login; erro do provedor só
  com `state` certo; um código só; fecha em todos os caminhos (código,
  erro, 5 min, Ctrl+C); página sem reflexo de parâmetro, com `no-store`,
  `no-referrer` e CSP.
- **PKCE (T04):** verificador de 32 bytes de `crypto/rand`, `S256`
  sempre, sem caminho para `plain`.
- **Endereços (T04, T06):** `https` ou loopback em descoberta,
  autorização e token; `issuer` exato; confirmação para origem diferente
  vinda da spec; endereços gravados e reusados na renovação (26), nunca
  os de um `api refresh`; a descoberta é um `GET` sem credencial feito
  antes da confirmação (a spec escolhe o endereço; nada secreto vai).
- **Para onde vai cada segredo (T04, T07):** código e token de renovação
  só ao endereço de token gravado; token de acesso só à API (origem
  presa, `attach` de hoje), nunca ao provedor; nenhum header de
  autenticação nas requisições ao provedor; redirect do provedor não
  seguido; token do `gh` nunca junto (SPEC-003-25).
- **Chaveiro (T02, T03):** troca atômica sem mistura de gens; limpeza
  completa no logout, `remove` e troca de origem; restos de gravação
  interrompida apagados; item principal sem segredo; trava em arquivo
  sem segredo, `0600`, solta na morte do processo; nenhum arquivo da
  extensão com token (19).
- **Navegador (T05):** sem shell; URL como argumento único; só `https` ou
  loopback; o lançador vem de variável ou configuração da própria pessoa.
- **Sigilo (T10):** varredura dos sentinelas em todas as saídas;
  `*url.Error` não vaza query; erro do provedor saneado (controle e
  formato Unicode, truncado).
- `client_secret` sem nenhuma entrada (08); `go.mod` e `go.sum` sem diff.

## Artefatos

| Arquivo | Ação | Papel |
|---|---|---|
| `internal/credential/credential.go` | alterar | Tipo `OAuth`, `Credential.OAuth`, `Expiring` |
| `internal/keystore/keystore.go` | alterar | v2 em partes, troca atômica, `#pending`, `Delete` completo, `ErrTooBig`, `set`/`get`/`del` trocáveis, `Save` v1 limpa v2 |
| `internal/keystore/lock_unix.go` | criar | `Lock` com `syscall.Flock` |
| `internal/keystore/lock_windows.go` | criar | `Lock` com `LockFileEx` por `syscall.NewLazyDLL` |
| `internal/keystore/keystore_test.go` | alterar | Partes, limites simulados, interrupção, mistura, v1 × v2, limpeza |
| `internal/keystore/lock_test.go` | criar | Exclusão entre processos (subprocesso do próprio binário de teste) |
| `internal/oauth/oauth.go` | criar | `Endpoints`, `CheckEndpoint`, `Discover`, PKCE, `state`, `AuthURL`, `Exchange`, `Refresh`, saneamento de erro |
| `internal/oauth/loopback.go` | criar | Receptor |
| `internal/oauth/browser.go` | criar | `open` (lançador, `xdg-open`, `open`, `rundll32`) |
| `internal/oauth/ensure.go` | criar | `Ensure` (renovação sob a trava) |
| `internal/oauth/oauthtest/provider.go` | criar | Provedor falso e navegador simulado |
| `internal/oauth/*_test.go` | criar | Protocolo, receptor, renovação, concorrência, sigilo |
| `cmd/auth.go` | alterar | Ramo `--web`, `effective(..., dry)`, `printStatus`, aviso do logout |
| `cmd/call.go`, `cmd/generated.go`, `cmd/mcp.go` | alterar | `effective` com `dry` (`false` no MCP) |
| `cmd/api.go` | alterar | Uso e ajuda de `api login` com `--web` |
| `cmd/loginweb_test.go` | criar | Login de ponta a ponta com o provedor falso; CLI e tool |
| `testdata/oauth.yaml` | criar | Spec com `oauth2` `authorizationCode` (endereços em outra origem e relativos), `openIdConnect`, `apiKey`, `oauth2` só `password`, `security: []` |
| `testdata/entra-graph-me.yaml` | criar | Spec de `GET /me` do Graph com `<TENANT_ID>` (roteiro do Ian) |
| `e2e/loginweb_test.go` | criar | Provedor falso + chaveiro real do runner (20) |
| `.github/workflows/ci.yml` | alterar | `GH_OPENAPI_E2E_REAL_KEYRING=1` dentro do `dbus-run-session` |
| `README.md` | alterar | Login pelo navegador, Entra, máquina remota, limites |

## Cobertura dos critérios

"Unit" = `go test ./...` (com `-race` em `oauth`, `keystore` e `cmd`), no
job `test` do CI, sem rede externa. "e2e" = `make e2e`. Testes sempre com
`keyring.MockInit()` (já no `TestMain` de `cmd`; em `keystore` e `oauth`
também), `GH_CONFIG_DIR` temporário e o provedor falso em loopback. A
única exceção é o e2e do 20, que usa o chaveiro real **só** com
`GH_OPENAPI_E2E_REAL_KEYRING=1` (posto no CI dentro do `dbus-run-session`
isolado); sem ela, `MockInit`. Nunca o chaveiro do desktop.

| Critério | Como é satisfeito | Como é verificado |
|---|---|---|
| SPEC-008-01 | Ramo `--web`; flags novas só com `--web` | Unit (T06): `api login` sem `--web` igual a hoje com `oauth2` e `openIdConnect`; flags novas sem `--web` recusadas; testes da SPEC-003 sem mudança (T13) |
| SPEC-008-02 | Candidatos `authorizationCode`/`openIdConnect`; flags | Unit (T06): `apiKey`, `oauth2` só `password`, sem `securitySchemes` sem flags → recusa com o nome e as flags que faltam; contador do provedor 0, `OpenBrowser` não chamado, chaveiro vazio |
| SPEC-008-03 | Ordem flags → fluxo → `openIdConnectUrl`; combinações recusadas | Unit (T04, T06): com flags e spec, vale a flag; sem flags, o fluxo antes do `openIdConnect` (pelo `--scheme`); `--auth-url` só, `--token-url` só, e cada um com `--issuer` → recusa |
| SPEC-008-04 | `Discover` compara `issuer` exato | Unit (T04): `issuer` diferente (e com `/` final a mais) → mensagem com os dois; navegador não chamado |
| SPEC-008-05 | `CheckEndpoint` | Unit (T04): `http://exemplo` em descoberta, autorização e token → recusa; `http://127.0.0.1`, `http://[::1]`, `http://localhost` aceitos; `user:senha@` recusado sem a senha na mensagem |
| SPEC-008-06 | Resumo (parte 4, passo 9) | Unit (T06): saída tem a origem da API, as duas origens, o `client_id` e os escopos, antes da chamada a `OpenBrowser` (ordem conferida) |
| SPEC-008-07 | `confirm` com fonte `spec` e outra origem | Unit (T06): sem terminal → recusa com a dica de flag, nada gravado; terminal com `n` → recusa; `s` → segue; mesmos endereços por flag → sem pergunta; endereços da spec na origem da API → sem pergunta |
| SPEC-008-08 | `--client-id` obrigatório; nenhuma entrada de segredo | Unit (T06): sem `--client-id` → mensagem; `--client-secret` → flag desconhecida; provedor falso confirma que o `POST /token` não tem `client_secret` nem `Authorization`; ajuda sem `secret` |
| SPEC-008-09 | Escopos (parte 4, passo 7) | Unit (T04, T06): `--scope` vence; sem ele, os do fluxo; nenhum → recusa; `offline_access` entra com `scopes_supported` e não entra sem |
| SPEC-008-10 | `Probe` antes da rede | Unit (T06, `MockInitWithError`): recusa citando `GH_OPENAPI_TOKEN_<NOME>`; contadores do provedor 0 |
| SPEC-008-11 | URL no stderr; `OpenBrowser` que falha | Unit (T05, T06): stderr tem a URL; `OpenBrowser` devolvendo erro → aviso, e o navegador simulado chamado depois conclui o login |
| SPEC-008-12 | `AuthURL`, `NewPKCE`, `NewState` | Unit (T04): parâmetros exatos; `code_challenge_method=S256`; `state` decodifica em 32 bytes; dois logins com `state` e verificador diferentes; nenhuma ocorrência de `plain` (busca no pacote) |
| SPEC-008-13 | Escuta em `127.0.0.1`; `RemoteAddr`, `Host`, caminho | Unit (T05): endereço de escuta é `127.0.0.1`; `Host` diferente → 400; outro caminho e `POST` → 404; teste de `RemoteAddr` pelo handler com endereço de fora |
| SPEC-008-14 | `state` em tempo constante; segue esperando | Unit (T05): retorno sem `state` e com `state` errado → página de erro, depois o certo conclui; `error` com `state` errado não encerra |
| SPEC-008-15 | Erro do provedor com `state` certo | Unit (T05, T06): `access_denied` com descrição → saída diferente de zero, uma linha saneada, chaveiro vazio |
| SPEC-008-16 | `Timeout`, `ctx` | Unit (T05): `Timeout` de 100 ms → erro e porta fechada (nova conexão recusada); `ctx` cancelado idem; chaveiro vazio |
| SPEC-008-17 | Página fixa | Unit (T05): corpo das páginas sem o código, o `state` nem sentinela; contém "Pode fechar esta aba"; headers `no-store`, `no-referrer`, CSP |
| SPEC-008-18 | `Exchange` | Unit (T04): verificador conferido pelo provedor falso; sem `access_token`, `token_type` `mac` → recusa sem gravar; `bearer` minúsculo aceito; redirect do `/token` → recusa e o destino com contador 0 |
| SPEC-008-19 | `keystore.Save` v2 | Unit (T02, T06): `Load` devolve todos os campos; nenhum arquivo em `GH_CONFIG_DIR` (registro, apelidos, trava) contém sentinela |
| SPEC-008-20 | Partes de 2000 bytes | Unit (T02): 8 KiB + 4 KiB com `set` de limite Windows e de limite macOS → grava e lê igual. e2e (T11): login completo com o provedor falso e o chaveiro real do runner (Secret Service isolado) |
| SPEC-008-21 | Troca atômica, `#pending`, `sum`, teto | Unit (T02): `set` que falha no passo 2 e no passo 4 → `Load` devolve a anterior inteira (ou nenhuma); parte trocada à mão por outra gen → ilegível; teto excedido → erro claro, mock sem nenhum item novo |
| SPEC-008-22 | `Save` v2 sobre v1 e v2; `Save` v1 sobre v2 | Unit (T02, T06): colado → web → colado → web; a cada passo, o mock só tem os itens do login atual |
| SPEC-008-23 | `attach` de hoje com `Source: "login"` | Unit (T07): `Authorization: Bearer <sentinela>` só na origem presa; `security: []` sem; `http` fora de loopback sem; redirect para fora recusado; variável vence; token do `gh` nunca junto (host conhecido) |
| SPEC-008-24 | Cliente do provedor separado | Unit (T07): registro das requisições do provedor falso e da API falsa: código e renovação só no `/token`; token de acesso em nenhuma requisição ao provedor; API sem código nem renovação |
| SPEC-008-25 | `Ensure` | Unit (T07): `expires_in` 30 s → renovado antes do envio; a API recebe o token novo; o mock tem o par novo; token de renovação trocado |
| SPEC-008-26 | Endereços e `client_id` gravados | Unit (T07): `api refresh` com spec que muda `tokenUrl` (mesma origem da API) → renovação vai ao endereço antigo; troca de origem da API → credencial apagada (SPEC-003-22) |
| SPEC-008-27 | Erro de `Ensure` | Unit (T07): `invalid_grant`, sem token de renovação e provedor desligado → chamada não sai (contador da API 0), erro com `gh openapi api login --web <nome>`, código diferente de zero; `OpenBrowser` não chamado em nenhum comando além do login |
| SPEC-008-28 | `Expiry` zero | Unit (T07): sem `expires_in` → nenhuma renovação, mesmo antigo; `status` com "validade desconhecida" |
| SPEC-008-29 | Trava de arquivo + releitura | Unit (T03, T07): dois subprocessos renovam ao mesmo tempo contra o provedor com rotação → um `POST` de renovação só, e uma renovação seguinte funciona |
| SPEC-008-30 | Variável antes da renovação | Unit (T07): variável e login vencido → vale a variável, provedor 0; `status` diz que vale a variável |
| SPEC-008-31 | `effective(..., false)` no MCP | Unit (T08): servidor por transporte em memória; token vencido → tool renova e a API recebe o novo; `OpenBrowser` não chamado |
| SPEC-008-32 | Erro da tool | Unit (T08): renovação recusada → resultado de erro com a instrução; nova chamada depois de `Save` de outro login (simula o login refeito) → autentica, mesmo servidor |
| SPEC-008-33 | Nada no MCP | Unit (T08): schema de entrada de todas as tools da fixture sem propriedade de token, código, `client_id` ou endereço do provedor (SPEC-004-14) |
| SPEC-008-34 | `printStatus` | Unit (T09): todos os campos; validade e "desconhecida"; renovação sim/não; "recusada" depois de `invalid_grant`; varredura de sentinela |
| SPEC-008-35 | `Delete` completo; aviso | Unit (T09): `logout` e `remove` deixam o mock vazio para a API (principal, partes, `#pending`); aviso de validade no provedor |
| SPEC-008-36 | Parte 8 | Unit (T10): sentinelas de código, verificador, acesso, renovação e `id_token` ausentes de stdout, stderr, erros, ajuda, `--dry-run` (que mostra a fonte `login`), página e resultado de tool, em sucesso e em cada erro |
| SPEC-008-37 | Saneamento do erro do provedor | Unit (T04): descrição com `\n`, `\x1b[31m`, U+202E e 5.000 caracteres → uma linha, sem controle, truncada; corpo com sentinela fora de `error`/`error_description` não aparece |
| SPEC-008-38 | Provedor falso | Unit (T01 a T10) no job `test`: cada cenário listado no critério tem teste; nenhum endereço fora de loopback (o `Transport` de teste falha qualquer host que não seja loopback) |
| SPEC-008-39 | Roteiro (parte 10) | Manual do Ian (T14); resultado nas Notas de estado |
| SPEC-008-40 | Só biblioteca padrão e pacotes já usados | Unit (T13): `git diff main -- go.mod go.sum` vazio; `go mod tidy -diff` vazio; `GOOS=windows` e `GOOS=darwin go build ./...` |
| SPEC-008-41 | Caminho colado intacto | e2e (T13): job `e2e` verde (Mealie e Gitea); unit: suíte inteira, testes antigos sem mudança |
| SPEC-008-42 | `#pending` com várias gens, `ErrLeftover` | Unit (T15): restos antigos, login trocado, falha ao desfazer, principal gravado com erro e logout, com falha injetada; mensagens da CLI |
| SPEC-008-43 | `Update` ignora restos | Unit (T15): três renovações com restos presos gravam o par, e o login seguinte limpa tudo |
| SPEC-008-44 | `put` e `remove` conferem relendo | Unit (T16): `set` e `del` que devolvem nil sem efeito, `get` que falha, principal que some, `#pending` adulterado |

### Lacunas conhecidas

- **`refreshUrl`** do fluxo é ignorado: a renovação vai ao `tokenUrl`
  confirmado. Nenhum provedor conhecido do caso de uso os separa.
- **Renovação antes da validação:** chamada com parâmetro inválido pode
  renovar o token (nada vai à API).
- **MCP:** a renovação usa contexto próprio de 30 s, não o da chamada da
  tool (a assinatura de `Options.Auth` não muda). Uma tool cancelada não
  interrompe a renovação em curso. Shortcut anotado no código.
- **macOS:** cada leitura do chaveiro é um `security` executado; uma
  credencial de 12 KiB são 7 execuções por chamada (o MCP lê a cada
  chamada, SPEC-004-23). Não medido.
- **Token colado acima de 2560 bytes no Windows** segue recusado (só a
  mensagem melhora); dividir o colado não é pedido.
- **Lançador com aspas** em `GH_BROWSER`/`BROWSER`: não interpretadas
  (sem `shlex`).
- **Porta do receptor** muda a cada login (sem flag); em máquina remota a
  pessoa encaminha a porta da URL impressa.

## Decisões técnicas (D1 e D2)

Aprovadas pelo Ian com o plano em 2026-12-08: **D1 A** e **D2 A**.

**D1 — Forma do `redirect_uri` (recomendado A).** (A)
`http://127.0.0.1:<porta>/callback`, como recomenda a RFC 8252 (8.3), com
o receptor só em `127.0.0.1`; no Entra, registrar
`http://127.0.0.1/callback` (pela documentação da Microsoft, a porta de
loopback é ignorada na comparação; não conferido nesta etapa). (B)
`http://localhost:<porta>/callback`: o portal do Entra aceita sem editar o
manifest, mas o navegador pode tentar `::1` antes e depender do retorno
para IPv4. O passo 2 do roteiro mostra o que fazer em cada caso.

**D2 — `--web` com endereços por flag numa API cujos esquemas não são
`bearer` (ex.: só `apiKey`) (recomendado A).** (A) Recusar, nomeando o
esquema: o token do navegador só vai em `Authorization: Bearer`
(critério 23). (B) Aceitar e mandar `Authorization: Bearer` mesmo assim,
fora do esquema da spec. O critério 02 diz "aceito quando há endereços
por flag"; com A, a recusa acontece no passo da escolha do esquema.

## Conformidade com o briefing

- **Mesma fonte, mesmas regras:** o token do navegador entra na mesma
  `Credential` e no mesmo `attach`; CLI e MCP renovam pela mesma
  `oauth.Ensure`.
- **Credenciais:** login uma vez, no chaveiro (`go-keyring`); sem
  chaveiro, recusa (decisão 5) e a variável de sempre. O token só vai à
  origem da API; o código e o token de renovação só ao endereço de token
  confirmado; nada é parâmetro de tool.
- **Bibliotecas:** só biblioteca padrão e pacotes já usados
  (`go-keyring`, `go-gh/pkg/config`, `kin-openapi`); sem
  `golang.org/x/oauth2`, sem `go-gh/pkg/browser` (módulos novos), sem
  `golang.org/x/sys` direto (40).
- **MCP:** todas as tools seguem; nenhuma nova, nenhuma entrada nova.
- **`list`, `show`, `call`** sem mudança de comportamento; `call` e
  comando gerado renovam antes do envio.
- **Validação antes do envio:** sem mudança.
- **Apagar:** sem mudança.
- **Release:** nada.

## Alternativas descartadas

- **`golang.org/x/oauth2`:** decisão do dono (só biblioteca padrão); não
  daria descoberta, receptor, chaveiro em partes nem a trava.
- **`go-gh/pkg/browser`:** traz `github.com/cli/browser` e
  `github.com/google/shlex` ao `go.sum` (40).
- **Trava por arquivo criado com `O_EXCL`:** portátil, mas deixa trava
  órfã quando o processo morre; `flock`/`LockFileEx` não.
- **Uma gen sem `#pending`:** gravação interrompida deixaria partes que
  nenhum logout acha (a `go-keyring` não lista itens).
- **Renovar só ao receber 401:** fora de escopo pela spec; a validade
  informada basta.
- **Renovar no `--dry-run`:** falaria com o provedor e gravaria no
  chaveiro numa simulação.
- **Gravar o `id_token`:** não é usado; menos segredo guardado.

## Riscos

- **Entra recusa o `redirect_uri`** (`AADSTS50011`): sinal no passo 6 do
  roteiro; ação: D1 = B, ou registrar pelo manifest.
- **Token do tenant maior que 32.000 bytes** (muitos grupos): sinal
  `ErrTooBig` no login real; ação: subir o teto de partes (custo: mais
  leituras no macOS).
- **Entra exige `scope` diferente na renovação** ou não devolve token de
  renovação sem `offline_access` explícito: sinal no passo 10; ação:
  `--scope offline_access` no roteiro, ou ajuste no `Refresh`.
- **`Flock` em sistema de arquivos de rede** (pasta de configuração em
  NFS) pode não travar entre máquinas: fora do caso de uso (mesma
  máquina).
- **`LockFileEx` por `NewLazyDLL` sem teste no Windows:** só compila no
  CI (`GOOS=windows`); sinal na primeira execução real no Windows.
- **Ordem de testes do e2e:** `keyring.MockInit` troca o chaveiro do
  processo inteiro; o e2e do 20 precisa rodar antes dos que chamam
  `MockInit` sem condição (`paginacao`, `swagger2`, `upload`): o nome
  `loginweb_test.go` vem antes deles.

## Conferido

Só leitura (sem `go`, sem rede): `CLAUDE.md`, `docs/specs/README.md`,
SPEC-003 (spec), SPEC-004 (critérios de credencial), SPEC-007 (spec,
plano e tarefas como modelo), `internal/keystore/keystore.go`,
`internal/credential/credential.go`, `internal/invoke/auth.go`,
`internal/invoke/token.go` (`Transport`), `internal/mcpserver/server.go`
(`Auth` a cada chamada), `cmd/auth.go`, `cmd/mcp.go`, `cmd/call.go`
(ordem de `effective`), `e2e/*` (uso do `MockInit`),
`.github/workflows/ci.yml`, `go.mod`, `go.sum`. Na fonte das
dependências: `go-keyring` v0.2.8 (`keyring.go`, `keyring_windows.go`,
`keyring_darwin.go`, `keyring_mock.go`), `go-gh` v2.17.0
(`pkg/browser/browser.go` e os imports dele contra o `go.sum`),
`kin-openapi` v0.153.0 (`OAuthFlow` com `AuthorizationURL`, `TokenURL`,
`RefreshURL`, `Scopes`; `SecurityScheme.OpenIdConnectUrl`), Go 1.26.7
(`syscall.Flock` em Linux e Darwin; `syscall.NewLazyDLL` e
`LazyProc.Call` no Windows).

## Não conferido

- Nada do Entra: aceitação de `http://127.0.0.1/callback` no portal,
  porta ignorada na comparação, `scopes_supported` com `offline_access`,
  rotação do token de renovação, `scope` na renovação, tamanho dos
  tokens, erros `AADSTS*` citados (vêm da documentação, de memória).
- Nenhum código rodou (sem `Bash`).
- `LockFileEx` real no Windows e `security` real no macOS.
- Se `config.Read` do `go-gh` lê a chave `browser` sem efeito colateral
  no ambiente do MCP.
