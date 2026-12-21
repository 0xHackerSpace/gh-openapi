---
spec: SPEC-003
criado_em: 2026-12-07
atualizado_em: 2026-12-08
---

# Plano — SPEC-003

## Abordagem

Dois pacotes novos e mudanças pequenas nos de hoje, com dependência num só
sentido: `cmd` → `internal/keystore` → `internal/credential`; `cmd` →
`internal/invoke` e `internal/catalog` → `internal/credential`. Só
`internal/keystore` toca o chaveiro e o ambiente; `internal/credential` é
puro (lê a spec e URLs, sem I/O). `invoke` recebe a credencial já
resolvida e decide, sozinho, se ela vai e para onde: é o mesmo caminho que
a fatia 4 (MCP) vai usar, sem que a tool veja ou receba o valor.

| Parte | Sabe | Não sabe |
|---|---|---|
| `internal/credential` | esquemas enviáveis da spec, header de cada um, se a operação exige o esquema, origem de uma URL, loopback, nome da variável | chaveiro, ambiente, terminal, rede |
| `internal/keystore` | item no chaveiro (gravar, ler, apagar), chaveiro indisponível, variável de ambiente, credencial efetiva de uma API | rede, terminal, flags |
| `internal/invoke` | anexar a credencial à requisição (origem, `http`, `security`, `-H`), redirect, quem autentica a chamada (para o `--dry-run`), erro de validação de header sem valor | chaveiro, ambiente, nomes, terminal |
| `internal/catalog` | parâmetro de header que é lugar de credencial (sem flag) | credencial, login |
| `cmd` | `api login`, `logout`, `status`; leitura sem eco; confirmações; apagar a credencial em `remove`, `refresh` e `add --force`; máscara no `--dry-run` | regras de envio |

### 1. Esquemas e origem (`internal/credential`)

```go
type Scheme struct {
    Name   string // nome em securitySchemes; "" = bearer padrão (spec sem securitySchemes)
    Kind   string // "bearer" ou "apikey"
    Header string // "Authorization" ou o header do apiKey
}
type Credential struct {
    API       string
    Value     string
    Source    string // "login" ou "env"
    Scheme    Scheme
    Origin    string // origem presa
    AllowHTTP bool   // confirmação de http fora de loopback (só login)
}
func Schemes(doc *openapi3.T) (sendable []Scheme, refused []string)
func Requires(doc *openapi3.T, op *openapi3.Operation, s Scheme) bool
func Headers(doc *openapi3.T) []string        // lugares de credencial, para o catálogo e a máscara
func Origin(u *url.URL) string                // "esquema://host:porta", porta padrão explícita, host em minúsculas
func Loopback(host string) bool               // "localhost", 127.0.0.0/8, ::1
func EnvName(api string) string               // GH_OPENAPI_TOKEN_<NOME>
```

- `Schemes` (SPEC-003-12, 13, 15): `http` com `scheme` `bearer` (sem
  caixa) → `bearer`; `apiKey` com `in: header` → `apikey` no header
  declarado; `oauth2` e `openIdConnect` → `bearer`. Recusados, pelo nome e
  tipo: `apiKey` em `query`/`cookie`, `http` `basic` (ou outro `scheme`),
  `mutualTLS`, tipo desconhecido. Sem `securitySchemes` (ou vazio):
  `[{Name: "", Kind: "bearer", Header: "Authorization"}]`. Ordem estável:
  primeiro os da ordem do `security` global, depois os demais por nome.
- `Requires` (SPEC-003-16): spec sem `securitySchemes` → sempre `true`.
  Senão, `op.Security` se não for `nil` (vazio → `false`), senão
  `doc.Security`; `true` se algum requisito cita `s.Name`. Requisito com
  dois esquemas juntos conta se cita o escolhido (o caso composto está fora
  de escopo; ver Riscos).
- `Origin` sem normalizar subdomínio (SPEC-003-17), mesma régua do PR #7.
  `https` e `http` fazem parte da origem, então troca de esquema é troca de
  origem (20, 22).
- `Headers`: o header de cada esquema enviável, sem caixa. Para a máscara
  do `--dry-run` e do `-H`, `invoke` soma `Authorization` e
  `Proxy-Authorization` (ver parte 3).

### 2. Chaveiro e variável (`internal/keystore`)

Única parte que importa `github.com/zalando/go-keyring` (decidida pelo
dono). Um item por API: serviço `gh-openapi`, usuário = nome registrado.
O segredo é um JSON pequeno, para o valor e o vínculo irem e voltarem
juntos (nada fica em arquivo, SPEC-003-03):

```json
{"v":1,"token":"...","scheme":"<nome>","origin":"https://h:443","allow_http":false}
```

```go
var ErrUnavailable = errors.New("chaveiro do sistema indisponível")
func Save(c credential.Credential) error
func Load(api string) (*credential.Credential, error) // nil, nil = não há
func Delete(api string) (bool, error)                 // havia?
func Probe() error                                    // Get de item inexistente: ErrNotFound = disponível
func Effective(e *registry.Entry, doc *openapi3.T) (*credential.Credential, Status, error)
```

- **Indisponível** (SPEC-003-04): erro de `go-keyring` que não é
  `keyring.ErrNotFound` vira `ErrUnavailable` com o texto da biblioteca
  só como causa (`%w`), nunca com o valor. `Probe` permite ao login falhar
  **antes** de pedir o token.
- **`Effective`** (SPEC-003-09, 10, 11, 39), a regra da decisão 4:
  1. variável `EnvName(api)` definida e não vazia → `Source: "env"`,
     `Origin` = origem do `Base` **atual** do registro, `AllowHTTP: false`
     (a variável não passa pelo login, então `http` fora de loopback nunca
     vale; SPEC-003-39), esquema = o primeiro de `Schemes` (ver D2);
  2. senão o item do chaveiro (`Source: "login"`);
  3. senão `nil`. Chaveiro indisponível sem variável → `nil` sem erro: a
     chamada segue como hoje (SPEC-003-26).
  `Status` traz, para `api status`, se o chaveiro também tem item (e se
  ficou ignorado pela variável), e se a origem presa difere da atual.
- **Testes nunca tocam o chaveiro real:** `keyring.MockInit()` no
  `TestMain` de `keystore` e de `cmd` (`invoke` não importa o chaveiro);
  `keyring.MockInitWithError` para o caso indisponível. Só o e2e usa chaveiro de verdade (parte 7).

### 3. Envio (`internal/invoke`)

`Input` ganha `Auth *credential.Credential`: quem preenche é o código da
CLI (e, na fatia 4, do servidor MCP), **nunca** um parâmetro de tool. As
assinaturas de `Prepare` e `Send` não mudam (os testes atuais seguem).

**`Prepare`**, depois de montar a URL e os headers (passo 3 de hoje) e
antes de validar:

1. `in.Auth == nil` → nada muda.
2. O `-H` tem o header do esquema (sem caixa) → a credencial não vai; a
   fonte desse header é `-H` (SPEC-003-24).
3. Senão a credencial vai quando, ao mesmo tempo: `Origin(req.URL) ==
   Auth.Origin` (17, 18, 19); esquema `https`, ou `http` com
   `Loopback(host)` ou `Auth.AllowHTTP` (39); `Requires(doc, op, scheme)`
   (16). `bearer` → `Authorization: Bearer <valor>`; `apikey` → o header
   declarado com o valor puro (12).
4. Não foi por origem ou por `http` (não por `security`): `Warn("a
   credencial de <api> não foi enviada: <origem> difere da presa no login
   (<origem>)")` ou o equivalente de `http`, sem valor (18).

O estado da chamada (há credencial própria; foi anexada; header; fonte;
origem) vai num valor de contexto não exportado da requisição
(`req.WithContext`). Assim `Send` e o `--dry-run` sabem o que aconteceu
sem mudar assinatura, e o MCP herda sem código a mais.

A credencial é anexada **antes** da validação: um header de credencial que
a spec declara obrigatório não falha à toa; o valor nunca aparece no erro
(item abaixo).

**`Send`** (SPEC-003-20, 21, 25, 26):

- Sem credencial própria (`in.Auth == nil`): `client(req.URL)` de hoje,
  sem mudança (26).
- Com credencial própria, anexada ou não: `&http.Client{Transport:
  Transport, CheckRedirect: ...}` — **nunca** o cliente do `gh` (25).
  Anexada: `CheckRedirect` recusa destino com `Origin` diferente da presa
  (cobre `https`→`http`) com `redirect para <URL.Redacted()> não seguido:
  levaria a credencial de <api>`, e o limite de 10 saltos como em
  `semTokenFora`. Mesma origem: segue; o `http.Client` do Go recopia os
  headers no mesmo host, inclusive `Authorization` e o do `apiKey` (21).
  Não anexada: `crossOrigin` (40, 41), que recusa repetir escrita em outra
  origem e tira o corpo e os headers, menos `Accept`; o resto segue a regra do cliente.

**Quem autentica, para o `--dry-run`** (SPEC-003-34):
`func AuthHeaders(req *http.Request) []AuthHeader` (`{Name, Source}`),
lido do estado acima, mais:

- `-H` cujo nome é `Authorization`, `Proxy-Authorization` ou um de
  `credential.Headers(doc)` → fonte `-H`;
- sem credencial própria e sem `-H Authorization`: se o `gh` mandaria o
  token para essa URL → `Authorization` com fonte `gh`. Para isso,
  `client` é dividido em `ghToken(u) (key string, hosts []string, token
  string)` + o resto, **sem mudar a decisão** (T01, isolada).

**Erro de validação de header sem o valor** (SPEC-003-35, issue #10). Em
`problems`, para `re.Parameter.In == "header"` a mensagem da biblioteca
**não é usada** (ela pode citar o valor, e o `clean` de hoje só corta o
dump de `Value:`). A regra sai da estrutura do erro:

- `ErrInvalidRequired` → `obrigatório e ausente` (como hoje);
- `*openapi3.SchemaError` → `não cumpre <SchemaField>` (`type`, `enum`,
  `pattern`, `maxLength`...), mais o que vem do **schema**: tipo
  (`spec.TypeName`), `pattern`, os valores do `enum` (já anexados hoje);
- `*openapi3filter.ParseError` → `não é <tipo>`;
- outro (inclui o validador 2020-12 da 3.1, cuja forma para parâmetro não
  foi conferida) → `não confere com o schema (<tipo>)`.

Vale para todo header de parâmetro, venha de flag, `-p` ou `-H`, em
comando gerado e em `call` (o caminho é o mesmo, `execute`). O teste usa
um valor sentinela e confere que ele não aparece em `Error()` nem em
nenhum `Problem`.

### 4. Catálogo (`internal/catalog`)

`Param` ganha `Credential bool`. Em `params`, header cujo nome (sem caixa)
está em `credential.Headers(doc)` fica com `Flag: ""`, `Credential: true` e
`NoFlag: "credencial: use gh openapi api login, GH_OPENAPI_TOKEN_<API> ou
-H"` (SPEC-003-36; emenda da SPEC-002-22). `Build` já recebe o `doc`.

- **Todos os esquemas enviáveis, não só o escolhido no login** (ver D1):
  o catálogo não lê chaveiro, então os nomes, as flags e (fatia 4) o schema
  das tools não mudam com login ou logout.
- Em `runEntry`, `-p <header de credencial>=...` é recusado com a mesma
  dica (senão o valor voltaria por linha de comando e, na fatia 4, por
  parâmetro de tool). `call -p` não muda (compatibilidade, SPEC-002-38).
- `commandHelp`: linha `Autenticação: gh openapi api login <api>,
  GH_OPENAPI_TOKEN_<API> ou -H "<header>: ..."` quando a operação exige
  credencial (`Requires`), e o parâmetro escondido listado com o motivo.

### 5. CLI (`cmd`)

- **Arquivo novo `cmd/auth.go`**, subcomandos em `apiCmd` (SPEC-003-32):
  `api login <nome> [--scheme NOME]`, `api logout <nome>`,
  `api status [<nome>]`. Uso em `apiUsage`, `usageText` e `README.md`.
- **`api login`** (01 a 07, 14, 15, 39), nesta ordem, nada gravado até o
  fim:
  1. `registry.Get` (05: erro de SPEC-001-16).
  2. `credential.Schemes`; recusado ou nenhum enviável → erro que nomeia
     os recusados (15). Mais de um: `--scheme`; sem ele, pergunta em
     terminal (lista numerada); sem terminal, erro que cita `--scheme` e os
     nomes (14).
  3. `Origin(Base)`; `http` fora de loopback → `confirm` dizendo que a
     credencial irá sem criptografia para `<origem>`; sem terminal ou "não"
     → recusa (39).
  4. `keystore.Probe`; indisponível → erro com `EnvName` exato (04).
  5. Valor: terminal → leitura sem eco (`term.ReadPassword` de
     `golang.org/x/term`, ver D3); senão `stdin` até EOF, sem espaços nas
     pontas. Vazio, ou com caractere de controle → erro **sem** o valor (02).
     Nenhuma flag nem argumento recebe o valor.
  6. `keystore.Save`; saída: `Credencial de <api> gravada no chaveiro
     (esquema <x>), presa a <origem>.` (07). Se a variável estiver
     definida: aviso de que ela vale sobre o chaveiro (decisão 4).
- **`api logout`** (29, 30): `keystore.Delete`; "não havia credencial" sem
  erro; aviso se a variável está definida.
- **`api status`** (10, 27, 28): por API, `Credencial: nenhuma | chaveiro |
  variável GH_OPENAPI_TOKEN_X (o chaveiro também tem uma, ignorada)`,
  `Esquema`, `Origem presa`, `Origem atual` com `(difere: refaça o
  login)`, `http` confirmado quando for o caso, chaveiro indisponível
  quando for o caso. Sem nome: todas, na ordem de `registry.List`. Nunca o
  valor nem parte dele.
- **`api remove`** (31): depois de `registry.Remove`, `keystore.Delete`;
  diz se apagou. Chaveiro indisponível: aviso, sem falhar a remoção.
  **`api add` de nome novo** também apaga item que tenha sobrado (ex.:
  remoção feita com o chaveiro indisponível), para que registrar de novo
  nunca recupere credencial antiga.
- **`api refresh`** (22): com item no chaveiro e `Origin` nova diferente
  da presa, a confirmação é obrigatória mesmo sem troca de host (ex.:
  `http`→`https`) e diz `a credencial de login será apagada`; `--yes`
  confirma; sem terminal e sem `--yes`, nada é gravado. Confirmado: grava o
  registro, depois `keystore.Delete` e diz que apagou.
  **`api add --force`** sobre registro com item e origem nova diferente:
  a mesma confirmação, com `--yes` novo em `api add` (hoje `add --force`
  não pergunta nada; a SPEC-003-22 exige a confirmação antes de gravar).
  Sem item no chaveiro, os dois seguem como hoje.
- **`call` e comandos gerados** (01, 09, 23): só quando o argumento é
  registro (`registry.Resolve` devolveu `Entry`), `keystore.Effective`
  preenche `in.Auth`. `call` por caminho ou URL nunca o chama (23).
- **`--dry-run`** (34): o laço que imprime headers usa
  `invoke.AuthHeaders`: header de credencial sai como `<Nome>: *** (login)`
  (`env`, `-H`, `gh`); o `Authorization` do `gh`, que hoje nem aparece,
  passa a aparecer mascarado. O teste `TestCallDryRunNaoMostraToken`
  muda: continua sem o valor, mas agora espera `Authorization: *** (gh)`
  (único teste antigo que muda; não é de `token.go`).
- **Sigilo nas mensagens** (33): `parseHeaders` hoje repete o item inteiro
  em `header inválido %q` — um `-H "Bearer x"` sem `:` imprime o token. A
  mensagem passa a citar só a posição (`-H nº 2 sem ':'`). Erros de
  `go-keyring` são embrulhados com texto fixo.
- **Entrada do login no e2e:** `stdin` passa a ser resolvido na hora
  (`nil` = `os.Stdin`), para o e2e, que roda `cmd.Run` no mesmo processo,
  trocar `os.Stdin` por um arquivo com o token. Os testes que trocam
  `stdin` hoje continuam iguais.

### 6. `$ref`, leitura da spec e `token.go`

- A leitura da spec (`spec.Read`, `api add`, `api refresh`, `$ref` dentro
  da origem) **nunca** leva credencial: o carregador não recebe `Auth`, e a
  regra de `$ref` (SPEC-001-17, 24) não muda. Isso vale mesmo quando a
  origem da spec é a mesma do endereço base (o Mealie do CI). T14 testa com
  login feito.
- `token.go`: só a extração de `ghToken` (T01), com os testes
  `TestGhClient*` intactos. A regra do PR #7 não muda (26).

### 7. Ponta a ponta

`e2e/mealie_test.go`, nome de API único (`e2e-login`, para não tocar
credencial real de quem roda local), `GH_CONFIG_DIR` temporário:

- 37: `api add`, `os.Stdin` = arquivo com `$MEALIE_TOKEN`, `api login`,
  depois `recipes create --name <único>`, `recipes list`, `recipes delete
  --slug --yes`, sem `-H`; `api logout` no `t.Cleanup`.
- 38: `api logout`; `GH_OPENAPI_TOKEN_E2E_LOGIN=$MEALIE_TOKEN` → `recipes
  list` autentica; sem a variável → HTTP 401.
- Antes: `credential.Schemes` sobre a spec real afirma o esquema do Mealie
  (primeira conferência na `v3.32.0`).
- **Chaveiro no CI:** o job `e2e` instala `gnome-keyring` e roda `make
  e2e` dentro de `dbus-run-session`, com o chaveiro desbloqueado por uma
  senha vazia gerada no próprio job. Se o runner não sustentar isso, o e2e
  usa `keyring.MockInit()` e o chaveiro real fica manual (Lacunas). Mudança
  só no `ci.yml`, nada nas configurações do GitHub.

## Artefatos

| Arquivo | Ação | Papel |
|---|---|---|
| `internal/credential/credential.go` | criar | `Scheme`, `Credential`, `Schemes`, `Requires`, `Headers`, `Origin`, `Loopback`, `EnvName` |
| `internal/credential/credential_test.go` | criar | Tabelas de esquema, `security`, origem, loopback, nome da variável |
| `testdata/auth.yaml` | criar | Spec 3.1 com `bearer`, `apiKey` em header (`X-API-Key`), `oauth2`, `openIdConnect`, `apiKey` em query e cookie, `basic`, `mutualTLS`; `security` global; operação com `security: []`; operação com `security` próprio; header `Authorization` e `X-API-Key` declarados como parâmetro; header com `enum`, `pattern`, `maxLength` e inteiro |
| `testdata/auth-um.yaml` | criar | Spec 3.0 com um só esquema `bearer` (login sem pergunta; validação 3.0) |
| `internal/keystore/keystore.go` | criar | Item no chaveiro, `ErrUnavailable`, `Probe`, `Effective` |
| `internal/keystore/keystore_test.go` | criar | Com `MockInit` e `MockInitWithError` |
| `internal/invoke/invoke.go` | alterar | `Input.Auth`, anexar, estado da chamada, `Send` com cliente próprio, `AuthHeaders`, motivo de header sem valor |
| `internal/invoke/token.go` | alterar | Extrair `ghToken` de `client` sem mudar a decisão (T01) |
| `internal/invoke/auth_test.go` | criar | Envio, origem, `http`, `security`, `-H`, redirect, `gh` nunca com credencial própria, sentinela na validação |
| `internal/catalog/catalog.go` | alterar | `Param.Credential`; sem flag |
| `internal/catalog/catalog_test.go` | alterar | Parâmetro de credencial sem flag |
| `cmd/auth.go` | criar | `api login`, `logout`, `status` |
| `cmd/auth_test.go` | criar | Testes de CLI com `MockInit`, `GH_CONFIG_DIR` temporário e `httptest` |
| `cmd/api.go` | alterar | Subcomandos; `remove`, `refresh`, `add` (`--yes`) apagando a credencial |
| `cmd/call.go` | alterar | `in.Auth` só com registro; máscara no `--dry-run`; `stdin` resolvido na hora |
| `cmd/generated.go` | alterar | `in.Auth`; `-p` de credencial recusado; linha de autenticação na ajuda; `parseHeaders` sem valor |
| `cmd/cmd.go` | alterar | Texto de uso (login, variável, ordem das credenciais, `http`) |
| `cmd/cmd_test.go`, `cmd/api_test.go`, `cmd/generated_test.go` | alterar | `MockInit` no `TestMain`; `TestCallDryRunNaoMostraToken` ajustado |
| `e2e/mealie_test.go` | alterar | Testes de 37 e 38 |
| `.github/workflows/ci.yml` | alterar | Chaveiro no job `e2e` |
| `README.md` | alterar | Login, variável, estado, logout, `http` |
| `go.mod`, `go.sum` | alterar | `github.com/zalando/go-keyring` (e, se D3 aprovada, `golang.org/x/term` passa de indireta a direta) |
| `docs/specs/SPEC-002-comandos-gerados/spec.md` | já feito | Nota da emenda na SPEC-002-22 (commit da aprovação) |

## Cobertura dos critérios

"Unit" = `go test ./...`; "e2e" = `make e2e` contra o Mealie `v3.32.0` do
CI. A coluna de verificação cita a tarefa de `tasks.md` que escreve o
teste. Os 39 critérios estão aqui (01 a 39).

| Critério | Como é satisfeito | Como é verificado |
|---|---|---|
| SPEC-003-01 | Item no chaveiro por nome; `Effective` em `call` e gerados | Unit (T09, T10): login, depois comando gerado e `call` pelo nome chegam ao `httptest` com `Authorization: Bearer <valor>`, sem `-H`, numa segunda chamada de `cmd.Run` com outro diretório de trabalho (`t.Chdir`). O "outro processo" é o mesmo item do chaveiro lido de novo; e2e (T15) com o chaveiro real |
| SPEC-003-02 | Leitura sem eco ou de `stdin`; nenhuma flag de valor | Unit (T10): valor por `stdin` grava; `api login x <valor>` é recusado como argumento a mais; `--token`/`--with-token` não existem (erro do `pflag`); vazio recusado. Terminal real sem eco: manual (Lacunas) |
| SPEC-003-03 | Valor só no item do chaveiro | Unit (T14): depois de login, refresh, comandos e `api status`, nenhum arquivo sob `GH_CONFIG_DIR` contém o sentinela |
| SPEC-003-04 | `Probe` antes de ler o valor; erro cita `EnvName` | Unit (T03): `MockInitWithError` → `ErrUnavailable`. Unit (T10): login falha, código ≠ 0, mensagem com `GH_OPENAPI_TOKEN_<NOME>` exato, pasta de config sem arquivo novo, `stdin` não lido |
| SPEC-003-05 | `registry.Get` primeiro | Unit (T10): nome sem registro → mensagem de SPEC-001-16; mock sem item |
| SPEC-003-06 | `Save` sobrescreve o item da API | Unit (T03, T10): segundo login troca o valor; item de outra API intacto |
| SPEC-003-07 | `Origin(Base)` gravada no item e impressa | Unit (T10): saída do login com a origem; item com a origem; `Origin` com porta padrão explícita (T02) |
| SPEC-003-08 | `EnvName` | Unit (T02): `mealie-casa` → `GH_OPENAPI_TOKEN_MEALIE_CASA`; nome com dígitos |
| SPEC-003-09 | `Effective` com variável; mesmas regras em `invoke` | Unit (T04): sem item, variável → `Source env`, origem do `Base` atual. Unit (T09): com `MockInitWithError` e a variável, gerado e `call` autenticam; outra origem não recebe |
| SPEC-003-10 | `Effective`: variável primeiro; `Status` | Unit (T04): item e variável → valor da variável. Unit (T11): `api status` diz variável e "chaveiro ignorado" |
| SPEC-003-11 | Vazio = ausente | Unit (T04): variável `""` com item → vale o item; sem item → `nil` |
| SPEC-003-12 | `Schemes` + anexar em `Prepare` | Unit (T02): tipo → `Kind`/`Header`. Unit (T05): `bearer` e `oauth2`/`openIdConnect` → `Authorization: Bearer v`; `apiKey` → `X-API-Key: v` sem prefixo |
| SPEC-003-13 | `Schemes` sem `securitySchemes` → `bearer`; `Requires` → `true` | Unit (T02); Unit (T05): `petstore.yaml` com credencial leva `Bearer` em toda operação |
| SPEC-003-14 | `--scheme`, pergunta, recusa sem terminal | Unit (T10): `auth.yaml` com `--scheme`; terminal simulado escolhe pelo número; sem terminal e sem flag → erro com os nomes, nada gravado |
| SPEC-003-15 | `Schemes` recusa; login nomeia | Unit (T02): query, cookie, `basic`, `mutualTLS`, desconhecido recusados. Unit (T10): `--scheme` de um recusado → erro com o nome; spec só com recusados → erro; nada gravado |
| SPEC-003-16 | `Requires` em `Prepare` | Unit (T02): tabela de `security` (global, da operação, `[]`, outro esquema). Unit (T05): `security: []` e operação de outro esquema saem sem credencial |
| SPEC-003-17 | `Origin` exata em `Prepare` | Unit (T02): subdomínio, outra porta, outro esquema, maiúsculas. Unit (T05): `httptest` em `127.0.0.1` com credencial presa a `localhost` (e o inverso), outra porta e `https`↔`http` não recebem |
| SPEC-003-18 | Origem diferente → não anexa e `Warn` | Unit (T05): `Warn` chamado sem o valor. Unit (T09): `--server` de outra origem → stderr com o aviso e `httptest` sem credencial; `--server` na mesma origem → recebe |
| SPEC-003-19 | Mesma checagem na URL final; `invoke.Base` não usa `servers` de caminho nem de operação | Unit (T05): spec com `servers` de operação apontando para outro host: URL vai à base do registro (como hoje) com credencial; `--server` montado de `//host` resolvido para outra origem não recebe. Ver Lacunas |
| SPEC-003-20 | `CheckRedirect` por origem quando anexada | Unit (T05): 301, 302, 303, 307 e 308 para outra origem e de `https` para `http`: erro com o destino (`Redacted`), destino não recebe requisição, CLI com código ≠ 0 (T09) |
| SPEC-003-21 | Mesma origem segue; Go recopia headers no mesmo host | Unit (T05): redirect `/a`→`/b` na mesma origem chega com `Authorization` e com `X-API-Key` |
| SPEC-003-22 | `refresh` e `add --force` com item e origem nova | Unit (T12): mensagem antes de gravar cita a credencial; "não" → registro e item iguais; `--yes` → registro novo, item apagado, nova origem sem credencial; troca só de esquema (`http`→`https`) também pergunta; sem item, comportamento de hoje (`TestApiRefresh` inalterado) |
| SPEC-003-23 | `Effective` só com `Entry` | Unit (T09): item e variável definidos, `call ./auth.yaml` e `call <URL de httptest>` sem credencial |
| SPEC-003-24 | Passo 2 de "anexar" | Unit (T05): `-H Authorization: X` com login `bearer` → só `X`; `-H x-api-key: X` com `apiKey` → só `X`, sem `Authorization`; `-H` em outro header não impede a credencial |
| SPEC-003-25 | `Send` com credencial própria nunca usa `client` | Unit (T05): host conhecido do `gh` (`GH_HOST=127.0.0.1`, `GH_ENTERPRISE_TOKEN` falso, `https`) com credencial anexada e com credencial de outra origem: `httptest` nunca vê o token do `gh` |
| SPEC-003-26 | `client` intacto; `ghToken` extraído sem mudar decisão | Unit (T01): `TestGhClient*` sem mudança de linha, verdes antes e depois; `TestCall*Token*` verdes (T16) |
| SPEC-003-27 | `api status <nome>` | Unit (T11): sem credencial, chaveiro, variável, ambos, origem que difere, chaveiro indisponível; sentinela ausente da saída |
| SPEC-003-28 | `api status` sem nome | Unit (T11): duas APIs, cada uma com o próprio estado, em ordem de nome |
| SPEC-003-29 | `api logout` | Unit (T11): depois do logout, comando gerado sem credencial no `httptest`; com a variável definida, aviso de que ela continua |
| SPEC-003-30 | `Delete` devolve "não havia" | Unit (T11): logout sem item → saída "não havia", código 0 |
| SPEC-003-31 | `remove` apaga o item; `add` de nome novo apaga sobra | Unit (T12): remove → item some; `add` do mesmo nome → sem credencial; item deixado de propósito no mock antes de `add` é apagado |
| SPEC-003-32 | Subcomandos em `apiCmd` | Unit (T11): `api login --help`/uso lista os três; `TestApiUsoEAjuda` atualizado; `api` sem subcomando mostra os três |
| SPEC-003-33 | Valor fora de toda saída; `parseHeaders` sem valor; erros de chaveiro com texto fixo | Unit (T07): `-H` sem `:` com sentinela não o repete. Unit (T14): varredura com sentinela no chaveiro, na variável, no `-H` e no `gh` (`GH_ENTERPRISE_TOKEN`) por login, status, logout, ajuda, `--dry-run`, erro de validação, redirect recusado, confirmação: o sentinela não aparece em `out` nem no erro nem no stderr |
| SPEC-003-34 | `invoke.AuthHeaders` + laço do `--dry-run` | Unit (T07): `--dry-run` com login → `Authorization: *** (login)`; com variável → `(env)`; com `-H` → `(-H)`; `apiKey` → `X-API-Key: *** (login)`; host conhecido do `gh` → `Authorization: *** (gh)`; nenhum com o valor |
| SPEC-003-35 | Motivo de header sem texto da biblioteca | Unit (T06): sentinela em header com `type`, `enum`, `pattern`, `maxLength`, em `auth-um.yaml` (3.0) e `auth.yaml` (3.1): nem `Error()` nem `Problem.Reason` o contêm, e cada um nomeia o header e a regra. Unit (T07): idem pela CLI, em gerado (flag e `-H`) e em `call` (`-p` e `-H`) |
| SPEC-003-36 | `Param.Credential` sem flag; `-p` recusado; linha na ajuda | Unit (T08): em `auth.yaml`, `Authorization` e `X-API-Key` sem flag, com o motivo; outros headers com flag. Unit (T08): `--authorization` é flag desconhecida; `-p Authorization=x` recusado; ajuda com a linha de autenticação |
| SPEC-003-37 | Login pela entrada padrão no e2e | e2e (T15): login com `$MEALIE_TOKEN` por `os.Stdin`; criar, listar e apagar com `--yes` sem `-H` |
| SPEC-003-38 | Variável no lugar do chaveiro; logout; 401 | e2e (T15): logout, variável → `recipes list` ok; sem variável → erro `HTTP 401` |
| SPEC-003-39 | `Loopback`/`AllowHTTP` em `Prepare`; confirmação no login; variável nunca `http` fora de loopback | Unit (T02): `Loopback` em `localhost`, `127.0.0.5`, `::1`, `localhost.evil`, `10.0.0.1`. Unit (T05): `http://127.0.0.1` recebe; `http` em host não loopback (via `--server` e base com nome resolvido localmente, ver Lacunas) sem `AllowHTTP` não recebe e avisa, com `AllowHTTP` recebe; variável nunca. Unit (T10): login em base `http` fora de loopback: terminal simulado "s" grava `allow_http`, "n" e sem terminal recusam sem gravar |

### Lacunas conhecidas

- **Chaveiro real (02 sem eco, 01 "outro processo"):** os testes unitários
  usam o mock da `go-keyring`. O chaveiro real só no e2e (Linux, Secret
  Service). macOS e Windows: manual, ou não verificado (Notas da spec).
- **Leitura sem eco num terminal real:** manual.
- **`http` fora de loopback em teste:** o `httptest` só escuta em
  `127.0.0.1`. Para exercitar o host não loopback, o teste usa um
  `Transport` que disca `127.0.0.1` para qualquer nome (o gancho
  `invoke.Transport` de hoje), com a URL em `http://api.exemplo.test`.
- **19, `servers` de caminho e de operação:** `invoke.Base` não os usa (a
  URL sai do `--server`, do registro ou do `servers[0]`), então o caso
  vira o de 17/18 sobre a URL final. Se a fatia 4 ou outra passar a usar
  `servers` de operação, a checagem de origem já está no lugar certo
  (sobre `req.URL`).
- **Mealie:** o esquema da `v3.32.0` e quais operações declaram `security`
  não foram conferidos (sem docker nesta etapa). Se `GET /api/recipes` não
  declarar `security`, a credencial não vai nele (regra 16) e 38 falha.
  Sinal: o e2e. Ver Riscos.
- **CI com chaveiro:** a receita `dbus-run-session` + `gnome-keyring` não
  foi testada no runner. Se não funcionar, 37 roda com o mock e o item
  "chaveiro real" vira manual, anotado no PR.

## Decisões técnicas para o dono (D1 a D4)

**Decididas pelo Ian em 2026-12-07, todas como recomendado (A):**

- **D1 (A):** todos os esquemas enviáveis da spec perdem a flag do header
  de credencial (T08).
- **D2 (A):** a variável usa o primeiro esquema enviável em ordem estável
  (o do `security` global, depois por nome), e `api status` mostra qual
  (T04, T11).
- **D3 (A):** `golang.org/x/term` passa a dependência direta, para a
  leitura sem eco (T10).
- **D4 (A):** a credencial da variável nunca vai por `http` fora de
  loopback (T04, T05; já no texto da SPEC-003-39).

Texto original das questões, mantido para registro:

- **D1 — Quais headers escondem a flag (36).** O critério diz "do esquema
  escolhido". O plano esconde o header de **todos** os esquemas enviáveis
  da spec, porque o catálogo não lê o chaveiro: as flags e as tools da
  fatia 4 não mudam com login e logout. Igual ao critério quando a spec tem
  um esquema (o Mealie). **Recomendação: todos.**
- **D2 — Esquema da variável com mais de um esquema enviável.** A variável
  não passa pelo login, então não há escolha gravada. **Recomendação:** o
  primeiro em ordem estável (o do `security` global, depois por nome), e
  `api status` mostra qual. Alternativa: recusar a variável nesse caso.
- **D3 — Leitura sem eco.** Exige `golang.org/x/term`, já no `go.mod`
  como indireta (via `go-gh`); passa a direta. Sem ela, só `stty` por
  `exec`, frágil e sem Windows. **Recomendação: aprovar.**
- **D4 — Variável por `http` fora de loopback.** Como a variável não passa
  pelo login, a decisão 5 foi lida como "nunca", e isso entrou no texto da
  SPEC-003-39. **Recomendação: confirmar.** Alternativa: aceitar com aviso
  a cada chamada.

## Conformidade com o briefing

- **Credenciais:** token no chaveiro do sistema com
  `github.com/zalando/go-keyring`; sem chaveiro, variável de ambiente; nada
  em arquivo (03, 04). O token só vai à origem do endereço base registrado
  (17 a 21) e nunca é parâmetro: `Input.Auth` é preenchido pelo código, e o
  parâmetro de header de credencial sai do catálogo (36), logo das tools da
  fatia 4.
- **Bibliotecas:** só `go-keyring` nova (decidida). `golang.org/x/term`
  passa de indireta a direta se D3 for aprovada. As dependências indiretas
  que a `go-keyring` puxa (no Linux, D-Bus) entram no `go.sum` e vão
  listadas no PR.
- **Mesma regra na CLI e no MCP:** anexar, redirect, máscara e catálogo
  ficam em `invoke`, `credential` e `catalog`; `cmd` só lê terminal e
  pergunta.
- **`list`, `show` e `call` continuam;** `call` só muda em: credencial de
  login para nome registrado, máscara no `--dry-run`, mensagem de `-H`
  inválido e motivo de erro de header.
- **Regra de `$ref` e leitura da spec:** sem credencial (parte 6).
- **Token do `gh`:** regra do PR #7 intacta (26); a credencial da API a
  substitui, nunca a acompanha (25).

## Alternativas descartadas

- **Metadados (esquema, origem) no `<nome>.json` do registro:** o arquivo
  é regravado por `refresh` e `add --force`, e a remoção teria de ser em
  dois lugares. No item do chaveiro, valor e vínculo vivem e morrem juntos.
- **Um item por (API, origem):** sobrariam itens de origens antigas; a
  decisão 2 apaga na troca.
- **Mudar a assinatura de `Prepare` para devolver um struct:** mexeria em
  todos os testes de `invoke`. O estado vai no contexto da requisição.
- **Anexar a credencial em `Send`, depois da validação:** um header de
  credencial obrigatório na spec falharia na validação, e o `--dry-run`
  (que não chama `Send`) não saberia o que iria.
- **Redação do valor na mensagem da biblioteca (trocar o valor por
  `***`):** depende de achar o valor em toda forma de escape; montar a
  mensagem pela estrutura do erro não depende.
- **Esconder só o header do esquema escolhido:** ver D1.
- **Ler o token por flag (`--with-token`, como o `gh`):** fere 02; a
  entrada padrão cobre scripts.

## Riscos

- **Envio de credencial a host errado** é o risco central. Mitigação:
  checagem de origem num só ponto (`Prepare`), sobre a URL final;
  `CheckRedirect` próprio; cliente do `gh` nunca junto; revisão do
  `seguranca` em T01, T05 e no PR. Sinal: qualquer teste de 17 a 21, 24 e
  25 vermelho.
- **`go-keyring` no macOS** usa o comando `security`; versões antigas
  passavam o segredo em argumento (visível em `ps`). O `seguranca` confere,
  na versão escolhida em T03, que o valor não vai em argv. Sinal: código da
  biblioteca usando `-w <senha>` fora do modo `-i`.
- **Windows:** o blob da credencial tem limite (cerca de 2,5 KB); JSON com
  token muito longo falha. Mensagem clara, sem valor. Não verificado.
- **Mesmo nome em dois `GH_CONFIG_DIR`** compartilha o item do chaveiro
  (que é por usuário). A origem presa impede envio a outro host; `api add`
  de nome novo apaga o item que encontrar. Sinal: status mostrando origem
  que a pessoa não reconhece.
- **Mealie sem `security` nas operações** ou com outro esquema: a
  credencial não iria (16). Sinal: o e2e. Ação: rever com o
  `especialista-openapi` antes de mudar a regra.
- **Requisito composto** (`{A, B}` juntos): o plano envia A se A for o
  escolhido; B não vai. Fora de escopo; a API responde 401.
- **CI sem chaveiro funcional:** ver Lacunas.
- **Mensagem de validação de header menos rica:** troca deliberada pela
  garantia de 35.
- **`TestCallDryRunNaoMostraToken` muda** (passa a esperar o header
  mascarado). Anotar no PR.

## Conferido

Só leitura de código e especificações nesta etapa (sem rede, sem docker):
`internal/invoke` (`invoke.go`, `token.go`), `internal/registry`,
`internal/catalog/catalog.go`, `cmd/api.go`, `cmd/call.go`,
`cmd/generated.go`, `cmd/cmd.go`, `e2e/mealie_test.go`,
`.github/workflows/ci.yml`, `scripts/mealie-ci.sh`, `go.mod`.

- `-H Authorization` já vence o token do `gh` hoje:
  `TestCallEnviaTokenParaHostConhecido` confere (resolve uma das "não
  verificadas" das Notas da spec).
- Nenhuma fixture atual declara `securitySchemes` nem header
  `Authorization` como parâmetro: a emenda da SPEC-002-22 não quebra teste
  existente.
- `parseHeaders` repete o item inteiro no erro (`header inválido %q`).
- `api add --force` não tem confirmação hoje; `api refresh` só confirma
  troca de host (`u.Host`), não de esquema.

## Não conferido

- API da `go-keyring` na versão a escolher (`MockInit`,
  `MockInitWithError`, `ErrNotFound`) e o modo do comando `security` no
  macOS.
- Spec do Mealie `v3.32.0` (`securitySchemes` e `security` por operação).
- Forma do erro de parâmetro no validador 2020-12 (3.1) da `kin-openapi`.
- Chaveiro no runner do GitHub; macOS e Windows.
- Conteúdo da issue #10 além do que a spec cita.
