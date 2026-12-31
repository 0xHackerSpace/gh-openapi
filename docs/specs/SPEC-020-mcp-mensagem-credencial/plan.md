---
spec: SPEC-020
criado_em: 2026-12-30
atualizado_em: 2026-12-30
---

# Plano — SPEC-020

Aprovado pelo Ian em 2026-12-30, com as recomendações (seção "Decidido pelo
Ian em 2026-12-30" no fim). Ordem de merge do lote: SPEC-020, SPEC-022,
SPEC-021.

Escrito a partir da `main` em 3e5468d, com a spec
aprovada em 2026-12-30 (decisão 1: opção B). As decisões pendentes deste
plano, com recomendação, estão no fim.

## Abordagem

A CLI é o padrão e não muda byte nenhum. A tool ganha um texto próprio só em
dois pontos, e esse texto nasce onde a mensagem da CLI é montada, a partir dos
mesmos dados. Nada de regex nem de corte de texto em `server.go`.

### Requisito incompleto

1. **`credential.LoginHint`** (`internal/credential/credential.go`): o corpo
   de `Hint` sem a cauda `or -H "<Header>: ..."`. `Hint` passa a ser
   `LoginHint(...)` mais a cauda, com saída idêntica à de hoje. As cinco
   chamadas de `Hint` em `cmd/auth.go` e a de `choose.go` continuam como
   estão, então `api login`, `api status`, `api show`, a ajuda e o `-p`
   recusado (`headerHint`) não mudam.

   ```go
   // LoginHint é Hint sem o -H de exemplo: o que a tool MCP mostra (SPEC-020).
   func LoginHint(api string, s Scheme, withScheme, apiVar bool) string
   ```

2. **`credential.Incomplete`** (`internal/credential/choose.go`): o bloco
   `if len(partials) > 0 && anon == nil` monta dois textos no mesmo laço, o da
   CLI (com `Hint`, como hoje) e o da tool (com `LoginHint`, mais as duas
   frases fixas abaixo), e devolve:

   ```go
   // Incomplete é a recusa de requisito incompleto (SPEC-016-18). Error é a
   // mensagem da CLI; Tool, a do resultado da tool MCP (SPEC-020).
   type Incomplete struct{ cli, tool string }

   func (e *Incomplete) Error() string { return e.cli }
   func (e *Incomplete) Tool() string  { return e.tool }
   ```

   `ch.Err` passa de `errors.New(b.String())` para `&Incomplete{...}`. O
   `AuthError` de `internal/invoke/auth.go` segue embrulhando `ch.Err` sem
   mudança; `--dry-run`, comando gerado e `call` continuam lendo `Error()`.

3. **`internal/mcpserver/server.go`**, `handler`, caso `AuthError`: se
   `errors.As(err, &inc)` achar um `*credential.Incomplete`, o texto é
   `inc.Tool()`; senão (renovação recusada, erro de rede), `err.Error()` como
   hoje. `spec.Text` e `withWarnings` continuam aplicados.

O texto da tool (ilustrativo: as variáveis citadas e qual esquema é o
`first` saem de `LoginHint` e de `Choose`, como na CLI; o teste compara com a
linha da CLI, não com este exemplo):

```
the credentials of c do not cover any security requirement of this operation; nothing was sent
  requirement X-API-Key + bearer: missing bearer (no credential)
    bearer: use gh openapi api login c --scheme bearer, the GH_OPENAPI_TOKEN_C or GH_OPENAPI_TOKEN__C__BEARER variable
<F1>
<F2>
```

Textos fixos, em inglês como o resto das mensagens (decisão pendente 1):

- **F1 (SPEC-020-03):** `The person sets up these credentials in a terminal
  with the commands above; this tool does not take credentials.` (Neutra
  quanto a quantos logins: num requisito AND faltando dois esquemas, a pessoa
  precisa de todos.)
- **F2 (SPEC-020-05):** `A variable only applies if it is set in the
  environment the MCP client starts this server with, and only after the
  server restarts; a login applies to the next call, without a restart.`

F1 e F2 vão uma vez por resultado, depois de todos os requisitos. Nenhuma das
duas tem `-H`, `-p`, `Cookie:` nem `: ...`. A linha de requisito com dois
esquemas no mesmo header (`p.dup`) não muda e não tem `-H`.

### Recusa de cookie

`internal/invoke/invoke.go`, `Prepare`, caso `"cookie"`: o `fmt.Errorf` cru
vira um erro com tipo, com o mesmo `Error()` de hoje:

```go
// CookieError recusa parâmetro in: cookie informado: a extensão não o envia.
type CookieError struct{ Name string }

func (e *CookieError) Error() string // o texto de hoje, com -H "Cookie: <nome>=..."
```

`server.go`, `handler`, ganha um caso antes do `err != nil` genérico:
`errors.As(err, &ce)` devolve **F3**:

- **F3 (SPEC-020-09, 14):** `parameter "<nome>" is a cookie parameter, which
  this extension does not send; nothing was sent` (o nome com `%q`, como
  hoje).

Cookie sozinho não vira entrada de tool (`internal/catalog/catalog.go`,
`params`) e a chave é recusada antes por `arguments` (`unknown parameter:
<nome>`), sem `-H`: SPEC-020-09 é só teste. (`arguments` foi lido;
`params` não, e a ausência do cookie no schema vem das notas da spec e fica
conferida pelo teste.) F3 aparece no caso da
SPEC-020-14 (nome repetido em path, query ou header).

### Renovação recusada e aviso de esquema não enviado

Sem mudança de código. A renovação recusada vem de `internal/oauth/ensure.go`
(`log in again with gh openapi api login --web <api> [--scheme <s>]`) e o
aviso de esquema não enviado já sai sem `UnsentCLI` (`withWarnings`). F1 e F2
**não** entram na mensagem de renovação (decisão pendente 2). SPEC-020-08 é
coberto por teste dos três caminhos.

### Testes

Ficam em `cmd`, de ponta a ponta (registro, login no `keyring.MockInit`,
`GH_CONFIG_DIR` temporário por `isolate`, `servir`, `chamarTool`), e em
unitários de `internal/credential` e `internal/invoke`.

- **Opção isolada**, pela definição da spec, num helper de teste:

  ```go
  var opcaoIsolada = regexp.MustCompile(`(^|[\s"'])-[Hp]($|[\s"'])`)
  ```

  Exemplo de header: o texto não contém `: ...`. Controle positivo: a
  mensagem da CLI do mesmo cenário casa com a regex e contém `: ...`; sem
  isso, um helper errado faria todos os "não contém" passarem em vazio.
- **Fixture nova** `testdata/mcp-credencial.yaml` (3.1, API `c`, sem editar
  `auth-and.yaml`, que outros testes leem):
  - esquemas: `X-API-Key` (`apiKey` em header `X-API-Key`), `bearer`
    (`http` `bearer`), `my-portal` (`apiKey` em header `X-Hub`, nomes que
    derrubam um `Contains` ingênuo), `evil$(id)` (`apiKey` em header
    `X-Ruim`, fora de `[A-Za-z0-9._-]`, o mesmo nome hostil de
    `TestAndNomesHostis`), `extra` (`apiKey` em header `X-Extra`);
  - operações: `/e` `[{X-API-Key, bearer}]`; `/portal` `[{my-portal,
    bearer}]`; `/ruim` `[{evil$(id), bearer}]`; `/tres` `[{X-API-Key, bearer,
    extra}]`; e, com `security: []`, `/cookie` (só cookie `sess`), `/cq`
    (cookie `sess` e query `sess`), `/cp/{sess}` (cookie `sess` e path
    `sess`), `/ch` (cookie `sess` e header `sess`).
- **SPEC-020-06:** `/tres` com `X-API-Key` por login (sentinela) e `bearer`
  pela variável `GH_OPENAPI_TOKEN__C__BEARER` (outro sentinela); falta
  `extra`. O requisito segue incompleto com dois valores reais; o resultado e
  o stderr do servidor não têm nenhum sentinela (`semAnd`).
- **Caracterização antes do código:** os testes de hoje conferem prefixos
  (`cmd/and_test.go:90-91` param em `variable`). T01 fixa linhas inteiras da
  CLI na `main` em 3e5468d, para que tirar o `-H` da CLI por engano quebre.

## Artefatos

| Arquivo | Ação | Papel |
|---|---|---|
| `internal/credential/credential.go` | alterar | `LoginHint`; `Hint` reusa |
| `internal/credential/choose.go` | alterar | `Incomplete` com os dois textos, F1 e F2 |
| `internal/credential/choose_test.go` | alterar | `Hint` igual; `Incomplete.Error()` igual ao de hoje; `Tool()` sem `-H` |
| `internal/invoke/invoke.go` | alterar | `CookieError` no caso `"cookie"` de `Prepare` |
| `internal/invoke/invoke_test.go` | alterar | `TestCookieRecusado` confere o tipo e o texto de hoje |
| `internal/mcpserver/server.go` | alterar | `handler`: `Incomplete.Tool()` e F3 |
| `testdata/mcp-credencial.yaml` | criar | fixture descrita acima |
| `cmd/mcpcredencial_test.go` | criar | caracterização da CLI; tool de 01 a 09 e 14; CLI de 10 a 12 |
| `docs/servidor-mcp.md`, `docs/servidor-mcp.pt-BR.md` | alterar | uma frase: requisito incompleto e cookie na tool |
| `docs/login-token.md`, `docs/login-token.pt-BR.md` | alterar | o item de requisito incompleto diz que o `-H` de exemplo é só da CLI |
| `docs/specs/SPEC-016-seguranca-and/spec.md` | alterar | emenda |
| `docs/specs/SPEC-004-servidor-mcp/spec.md` | alterar | emenda |
| `docs/specs/SPEC-020-mcp-mensagem-credencial/spec.md` | alterar | só no fim: `status`, `implementado_por`, notas |
| `docs/specs/README.md` | alterar | índice (linha incluída com este plano) |

`go.mod`, `go.sum`, `cmd/auth.go`, `internal/catalog` e `internal/oauth` não
mudam.

### Docs e guias

`docs/servidor-mcp.md` (e o par `.pt-BR.md`), no parágrafo que já fala do
aviso de esquema não enviado: "When a security requirement is missing part of
its credentials, the result names the missing schemes and the login command
the person runs in a terminal, without a `-H` example; a variable only
applies after the server restarts. A cookie parameter is refused without
suggesting a header."

`docs/login-token.md` (e o par), item "When no item is complete...": hoje diz
que a recusa, inclusive o erro da tool, traz "the login command, the variable
and the `-H` example". Passa a dizer que o `-H` de exemplo é só da CLI e que,
no MCP, a variável só vale depois de reiniciar o servidor.

Conferido por busca, sem nada a mudar: `README.md`, `README.pt-BR.md`,
`docs/referencia*.md` e `docs/login-navegador*.md`. `limitacoes` não muda: a linha do cookie fala da CLI,
que não muda (decisão pendente 3). `CHANGELOG.md` fica para o release.

### Emendas (aplicadas na implementação)

Formato: `_Emenda (issue #113, 2026-12-30): ... (Autorizado pelo Ian em
2026-12-30, issue #113.)_`

- **SPEC-016**, parágrafo "MCP" ("com a mesma informação da CLI"): na tool,
  os esquemas que faltam, o comando de login e a variável, sem o `-H` de
  exemplo, com a frase da SPEC-020-03 e a nota da SPEC-020-05.
- **SPEC-016-25**: o mesmo, citando SPEC-020-01 a 05. SPEC-016-18 não muda.
- **SPEC-004-24** (já emendada pela issue #103): o resultado de erro da tool
  segue a SPEC-020.

### Índice

Linha incluída em `docs/specs/README.md` com este plano:
`| [SPEC-020](./SPEC-020-mcp-mensagem-credencial/spec.md) | Mensagens da tool
MCP sobre credencial sem sugerir -H | aprovada | ausente |`. Na verificação
final, vira `implementada` e `automatizada`.

## Cobertura dos critérios

"Sem `-H`/`-p`" é o helper de opção isolada; "sem exemplo" é não conter
`: ...`. Testes de tool em `cmd/mcpcredencial_test.go`, salvo indicação.

| Critério | Como é satisfeito | Como é verificado |
|---|---|---|
| SPEC-020-01 | `Incomplete.Tool()` com `LoginHint(..., true, ...)` | `/e` só com `X-API-Key`: resultado de erro com `c`, `bearer` e `gh openapi api login c --scheme bearer`; `/portal` com `--scheme my-portal`; zero requisições no `httptest` |
| SPEC-020-02 | `LoginHint` sem a cauda | `/e` só com `bearer`: contém `X-API-Key: use gh openapi api login c --scheme X-API-Key`, não contém `X-API-Key: ...` nem `: ...`, sem `-H`/`-p`; idem `/e` só com `X-API-Key` (falta `bearer`) e `/portal` (header `X-Hub`) |
| SPEC-020-03 | F1 em `Tool()` | o resultado contém F1 exatamente uma vez |
| SPEC-020-04 | `LoginHint` mantém `(choose the scheme in the terminal)` | `/ruim` só com `bearer`: contém `choose the scheme in the terminal`, não contém `--scheme evil` |
| SPEC-020-05 | `LoginHint` cita as mesmas variáveis de `Hint`; F2 | para cada esquema que falta, as variáveis do resultado são as da linha da CLI (`credential.SchemeEnvName` e, no primeiro, `credential.EnvName`); contém F2 uma vez. Reinício real: sem verificação (ver Riscos) |
| SPEC-020-06 | nenhum valor entra em `Incomplete` (só nomes e motivos) | `/tres` com dois sentinelas (login e variável) e `extra` faltando: `semAnd` no resultado e no stderr do servidor |
| SPEC-020-07 | `o.Set()` relido a cada chamada (sem mudança) | depois do erro de 01, login de `bearer` por `keystore.Put`; a chamada seguinte, no mesmo servidor, sai com os dois headers |
| SPEC-020-08 | 01 a 05; `withWarnings`; mensagem de `ensure.go` | três resultados sem `-H`/`-p`: requisito incompleto (`/e`); aviso de esquema não enviado (`auth-and.yaml`, `misto_`, resultado inteiro e não só as linhas `warning:`); renovação recusada pela tool (`novoWeb` com `TokenRefuse`, como `TestAndRenovacaoRecusada`, servido por `servir`), com e sem outro requisito completo |
| SPEC-020-09 | `params` sem cookie; `arguments` recusa a chave | `/cookie`: o schema da tool não tem `sess`; chamada com `sess` é erro, zero requisições, sem `-H` nem `Cookie:` |
| SPEC-020-10 | `Incomplete.Error()` = texto de hoje | caracterização (T01): mensagem inteira, linha a linha, pelo comando gerado, `call` e `call --dry-run`, escrita na `main` em 3e5468d e passando antes e depois; `choose_test.go:191-193` sem mudança |
| SPEC-020-11 | `Hint` = `LoginHint` + cauda; `cmd/auth.go` sem mudança | caracterização (T01): linhas inteiras de `api login` (`still needs`), `api status` e `api show` com a fixture nova; `choose_test.go:372` sem mudança |
| SPEC-020-12 | `CookieError.Error()` = texto de hoje | `call c getCookie -p sess=v` e o comando gerado de `/cq` com `--sess v`: erro igual ao de hoje (caracterização, T01), zero requisições; `TestCookieRecusado` sem mudança no texto |
| SPEC-020-13 | nenhum teste de hoje confere `-H` na tool | `make vet test` sem relaxar teste (nenhum ajuste esperado); `git diff main -- go.mod go.sum` vazio |
| SPEC-020-14 | `CookieError` e F3 no `handler` | `/cq`, `/cp/{sess}` e `/ch` com `sess` pela tool: erro com `"sess"` e `nothing was sent`, sem `-H` nem `Cookie:`, `httptest` com zero requisições |

## O que roda no CI e o que fica sem verificação

- **CI do PR** (lido em `.github/workflows/ci.yml`): `go vet ./...`,
  `go test ./...` com cobertura e `go test -race` em `./internal/oauth/...`,
  `./internal/keystore` e `./cmd` (todos os testes acima, em processo, com
  `keyring.MockInit` e `GH_CONFIG_DIR` temporário), e o `make e2e` com o
  Mealie descartável e chaveiro real, que não exercita requisito incompleto
  nem cookie.
- **Local:** `make vet test`. Sem docker e sem e2e.
- **Sem verificação:** o reinício real do servidor MCP para a variável valer
  (em processo, `t.Setenv` vale sem reiniciar, porque a variável é lida a
  cada chamada; só o texto de F2 é testado); clientes MCP reais lendo o
  resultado; a mensagem de renovação com texto do provedor (o `why` de
  `ensure.go` vem do provedor, limpo e cortado em 200 bytes, e pode em tese
  ter `-H`).

## Conformidade com o briefing

- Mesma fonte e mesma regra para CLI e MCP: a escolha do requisito, a
  validação e o envio não mudam; só o texto do resultado da tool.
- O token nunca é parâmetro de tool, e a tool não sugere onde pô-lo.
- Sem dependência nova; `kin-openapi` e `go-sdk` sem mudança.
- Docs com par `.pt-BR.md`; spec e plano em português.

## Alternativas descartadas

- **Tirar o `-H` com regex ou `TrimSuffix` em `server.go`**, como o
  `UnsentCLI`: a cauda está no meio de cada linha, depende do header da spec e
  quebraria em silêncio se `Hint` mudar.
- **Parâmetro `tool bool` em `Hint` e em `Choose`:** espalha a interface por
  `cmd/auth.go` e pela assinatura de `Choose`, que não precisa saber quem lê.
- **Flag em `invoke.Input` para a recusa de cookie:** o `invoke` passaria a
  conhecer a interface; o erro com tipo segue o padrão de `AuthError` e
  `ValidationError`.
- **Recusar o cookie em `server.go` antes de `Prepare`:** duplicaria a regra
  de quando o cookie conta como informado.

## Conflitos prováveis com SPEC-021 e SPEC-022

- `internal/invoke/invoke.go` (`Prepare`), com a SPEC-021: aqui só o caso
  `"cookie"` e o tipo novo; conflito textual pequeno se a 021 mexer no mesmo
  laço de parâmetros.
- `internal/invoke/invoke_test.go`, com a SPEC-021: só `TestCookieRecusado`.
- `internal/mcpserver/server.go` (`handler`), provável com a SPEC-022, que
  mexe em senha de formulário (`secretFields`/`cliOnly` ficam no começo do
  mesmo `handler`). Aqui só o `switch` depois de `Prepare`.
- `docs/servidor-mcp.md` e `.pt-BR.md`: provável com a SPEC-022 (schema da
  tool) e possível com a 021.
- `docs/specs/README.md`: as três incluem uma linha no fim do índice; quem
  juntar depois resolve com as três linhas em ordem.
- `docs/specs/SPEC-004-servidor-mcp/spec.md`: só se outra também emendar a
  SPEC-004 (pelas specs lidas, não).

Ordem sugerida: qualquer uma primeiro; a segunda e a terceira fazem rebase
na `main` antes do PR. Esta é a menor das três.

## Riscos

- **Nome de esquema hostil.** A linha de cada esquema começa pelo rótulo
  vindo da spec (`Clean`). Um esquema chamado, por exemplo, `x -H` poria um
  `-H` isolado no resultado. Não é sugestão da extensão e a spec não o cobre;
  fica sem tratamento (decisão pendente 4). Sinal: teste com esse nome acharia
  o `-H`.
- **Texto do provedor na renovação recusada** (ver acima). Sinal: resultado
  de renovação com `-H` vindo do `why`.
- **Alguém chamar `Hint` onde devia chamar `LoginHint` no futuro.** Os testes
  de 02 e 08 pegam no caminho da tool.
- **Conflito com 021/022** nos arquivos listados. Sinal: rebase com conflito.

## Decidido pelo Ian em 2026-12-30

Todas as recomendações abaixo foram aceitas.

1. **Texto exato de F1, F2 e F3.** **Recomendação:** os textos acima, em
   inglês como as demais mensagens.
2. **F1 e F2 na renovação recusada.** A SPEC-020-03 fala de "esse resultado"
   (requisito incompleto). A mensagem de renovação já diz o comando de login
   e não cita variável. **Recomendação:** não incluir.
3. **`docs/limitacoes`.** A linha do cookie fala da CLI, que não muda.
   **Recomendação:** não mexer; a frase nova vai em `servidor-mcp`.
4. **Nome de esquema com ` -H ` ou ` -p `** (e o header da spec que a linha
   `p.dup` imprime entre aspas). **Recomendação:** não tratar
   nesta spec (é texto da spec da API, não sugestão); se o Ian quiser,
   pôr o rótulo entre aspas na linha da tool, o que muda o formato que a
   SPEC-020-02 exige (`X-API-Key: use ...`), então seria emenda da spec.
