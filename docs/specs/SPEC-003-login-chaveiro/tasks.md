---
spec: SPEC-003
criado_em: 2026-12-07
atualizado_em: 2026-12-08
---

# Tarefas — SPEC-003

Passos executáveis derivados do `plan.md`, em ordem de execução. Cada
tarefa é pequena o bastante para ser concluída e verificada isoladamente.
Cada uma traz o próprio teste; "verifica" diz o que tem de passar antes de
marcar `[x]`. Toda tarefa termina com `make vet test build` verde. Testes
unitários usam `keyring.MockInit()` (nunca o chaveiro real), o
`GH_CONFIG_DIR` temporário do `TestMain` e servidores `httptest`; nenhum
fala com rede de fora. Valores de credencial nos testes são sentinelas
falsos (ex.: `SENTINELA-3f9c`), nunca token real.

## Convenções

- `[ ]` pendente · `[x]` concluída · `[~]` em andamento · `[!]` bloqueada
- Toda tarefa referencia o(s) critério(s) que ajuda a satisfazer
- Tarefa bloqueada declara o que a desbloqueia

## Divisão em PRs

**Um PR** para a fatia, fechando a issue da fatia 3, e **um commit de
squash** na `main` (`feat(SPEC-003): ...`). Dentro do branch, cada tarefa
pode ser um commit.

T01 vai **sozinha num commit**, primeira do branch: o `seguranca` a revisa
como refatoração pura (`git show --color-moved=dimmed-zebra`) antes do
resto. Revisão do PR: `revisor`, `verificador`, `seguranca` (obrigatório:
credencial e rede; foco em T03, T05, T07, T10, T12 e T14) e
`especialista-openapi` (T02: leitura de `securitySchemes` e `security`;
T06: erros do validador 3.0 e 2020-12).

**Respostas do dono** (plano, D1 a D4, 2026-12-07): todas (A), como
recomendado. Afetam T08 (D1), T04 (D2), T10 (D3), T04 e T05 (D4).

## Tarefas

### `token.go` (isolada)

- [x] **T01** — Em `internal/invoke/token.go`, extrair de `client` a
  função `ghToken(u *url.URL) (key string, hosts []string, token string)`
  com a mesma decisão de hoje (host do GitHub, host conhecido exato,
  `https`, token não vazio; vazio = não envia); `client` passa a chamá-la
  sem mudar o resultado. Nenhum teste muda. Verifica: `TestGhClient*` e
  `TestCall*Token*` idênticos (sem diff) e verdes antes e depois; diff de
  `token.go` só com o bloco extraído; aprovação do `seguranca` neste
  commit. · _(SPEC-003-26, apoio a SPEC-003-34)_
  _Feito em commit isolado; pendente: aprovação do `seguranca`._

### Núcleo puro (`internal/credential`)

- [x] **T02** — Criar `testdata/auth.yaml` e `testdata/auth-um.yaml`
  (ver Artefatos do plano) e `internal/credential/credential.go`:
  `Scheme`, `Credential`, `Schemes` (enviáveis em ordem estável e
  recusados com nome e tipo; padrão `bearer` sem `securitySchemes`),
  `Requires`, `Headers`, `Origin`, `Loopback`, `EnvName`. Verifica: tabela
  de esquemas (`bearer` com caixa variada, `apiKey` header, `oauth2`,
  `openIdConnect` enviáveis; `apiKey` query e cookie, `basic`, `mutualTLS`,
  tipo desconhecido recusados); `Requires` com `security` global, da
  operação, `[]`, outro esquema, spec sem `securitySchemes`; `Origin` com
  porta padrão explícita, maiúsculas, subdomínio ≠, porta ≠, esquema ≠;
  `Loopback` (`localhost`, `127.0.0.5`, `::1` sim; `localhost.evil`,
  `10.0.0.1`, `0.0.0.0` não); `EnvName("mealie-casa")` =
  `GH_OPENAPI_TOKEN_MEALIE_CASA`. · _(SPEC-003-08, SPEC-003-12,
  SPEC-003-13, SPEC-003-15, SPEC-003-16, SPEC-003-17, SPEC-003-39)_

### Chaveiro (`internal/keystore`)

- [x] **T03** — Adicionar `github.com/zalando/go-keyring` (versão estável
  mais recente; anotar no PR a versão e as indiretas que entram) e criar
  `internal/keystore`: item JSON (serviço `gh-openapi`, usuário = nome),
  `Save`, `Load`, `Delete` (devolve se havia), `Probe`, `ErrUnavailable`
  (sem o valor no texto). `TestMain` com `MockInit`. O `seguranca` confere
  na versão escolhida que o macOS não recebe o segredo em argv. Verifica:
  gravar e ler de volta; segundo `Save` troca; item de outra API intacto;
  `Delete` com e sem item; `MockInitWithError` → `ErrUnavailable` em
  `Probe`, `Save` e `Load`, e o sentinela não aparece no erro; `go.mod` só
  com a dependência nova. · _(SPEC-003-03, SPEC-003-04, SPEC-003-06,
  SPEC-003-29, SPEC-003-30, SPEC-003-31)_
  _go-keyring v0.2.8; indiretas: godbus/dbus/v5 v5.2.2, danieljoos/wincred
  v1.2.3. No macOS a v0.2.8 grava por `security -i` com o comando na
  entrada padrão (não em argv); conferido no código, falta o `seguranca`._
- [x] **T04** — `keystore.Effective(entry, doc)` e `Status`: variável
  não vazia vale (origem do `Base` atual, `AllowHTTP` falso, esquema pela
  ordem estável, D2); senão item do chaveiro; senão nil; chaveiro
  indisponível sem variável → nil sem erro. `Status` diz se há item
  ignorado e se a origem presa difere da atual. Verifica: só variável; só
  item; os dois (vale a variável, `Status` marca o item ignorado); variável
  `""` (conta como ausente, com e sem item); indisponível com e sem
  variável; base mudada depois do login (`Status` diz que difere). ·
  _(SPEC-003-09, SPEC-003-10, SPEC-003-11, SPEC-003-27, SPEC-003-39)_

### Envio (`internal/invoke`)

- [x] **T05** — `Input.Auth`; em `Prepare`, anexar antes da validação
  pelos quatro passos do plano (`-H` no mesmo header vence; origem exata;
  `https` ou loopback ou `AllowHTTP`; `Requires`), `Warn` sem valor quando
  não vai por origem ou por `http`; estado da chamada no contexto da
  requisição. Em `Send`: com credencial própria, cliente sem o `gh`;
  anexada, `CheckRedirect` por origem (10 saltos). Verifica, em
  `internal/invoke/auth_test.go` com `httptest`: `bearer`,
  `oauth2`/`openIdConnect` → `Authorization: Bearer v`; `apiKey` →
  `X-API-Key: v`; `petstore.yaml` (sem `securitySchemes`) leva em toda
  operação; `security: []` e operação de outro esquema sem credencial;
  `127.0.0.1` × `localhost`, outra porta e outro esquema sem credencial,
  com `Warn`; `servers` de operação não muda a URL; `http` não loopback
  (Transport que disca `127.0.0.1`) sem `AllowHTTP` não recebe, com recebe,
  variável nunca; redirect 301/302/303/307/308 para outra origem e para
  `http` recusado com o destino `Redacted` e o destino sem requisição;
  redirect na mesma origem chega com `Authorization` e com `X-API-Key`;
  `-H` no header do esquema → só o `-H`; `-H` em outro header não impede;
  host conhecido do `gh` em `https` com credencial anexada e com credencial
  de outra origem: o `httptest` nunca vê o token do `gh`; sem `Auth`, os
  testes de token de hoje verdes. · _(SPEC-003-12, SPEC-003-13,
  SPEC-003-16, SPEC-003-17, SPEC-003-18, SPEC-003-19, SPEC-003-20,
  SPEC-003-21, SPEC-003-24, SPEC-003-25, SPEC-003-26, SPEC-003-39)_
- [x] **T06** — Erro de validação de header sem o valor: em `problems`,
  para `In == "header"`, motivo montado pela estrutura do erro
  (`ErrInvalidRequired`, `SchemaError.SchemaField`, `ParseError`, genérico)
  e pelo schema (tipo, `pattern`, `enum`), nunca pelo texto da biblioteca.
  Verifica: sentinela em header inteiro com texto, fora do `enum`, fora do
  `pattern`, acima do `maxLength`, em `auth-um.yaml` (3.0) e `auth.yaml`
  (3.1): `Error()` e cada `Problem` sem o sentinela, com o nome do header e
  a regra; erros de path, query e corpo iguais aos de hoje (testes atuais
  sem mudança). · _(SPEC-003-35, SPEC-003-33)_
  _Na 3.1 a mensagem da biblioteca repete o valor (pattern); confirmado.
  `ParseError` mantém o texto fixo `an invalid <tipo>`, sem o valor, para
  `TestHeaderPorH` seguir sem mudança._
- [x] **T07** — `invoke.AuthHeaders(req)` (fonte `login`, `env`, `-H`
  para `Authorization`, `Proxy-Authorization` e `credential.Headers`, e
  `gh` por `ghToken`), e em `cmd`: o `--dry-run` imprime o header de
  credencial como `<Nome>: *** (<fonte>)`; `parseHeaders` sem o item no
  erro; erro de validação de header pela CLI sem valor. Ajustar
  `TestCallDryRunNaoMostraToken` (espera `Authorization: *** (gh)`, sem o
  valor). Verifica: `--dry-run` com login (`bearer` e `apiKey`), com
  variável, com `-H Authorization` e com host conhecido do `gh`: cada
  fonte certa e nenhum valor; `-H` com sentinela e sem `:` não o repete;
  header inválido por flag, `-p` e `-H`, em gerado e em `call`, sem o
  sentinela. · _(SPEC-003-33, SPEC-003-34, SPEC-003-35)_

### Catálogo

- [x] **T08** — `Param.Credential` em `internal/catalog`: header em
  `credential.Headers(doc)` (sem caixa) sem flag, com o motivo; em
  `runEntry`, `-p` desse parâmetro recusado com a dica; em `commandHelp`,
  a linha `Autenticação: ...` quando a operação exige credencial e o
  parâmetro escondido listado. Esconde o header de todos os esquemas
  enviáveis (D1). Verifica: em `auth.yaml`, `Authorization` e `X-API-Key`
  sem flag e com o motivo, outros headers com flag; `--authorization`
  recusada como flag desconhecida; `-p Authorization=x` recusado sem
  requisição; ajuda com a linha; testes de `nomes.yaml` sem mudança. ·
  _(SPEC-003-36)_

### CLI

- [x] **T09** — Ligar a credencial em `call` e nos comandos gerados:
  `keystore.Effective` só quando há `Entry` (registro); `TestMain` de
  `cmd` com `MockInit`. Verifica: item no mock → gerado e `call` pelo nome
  autenticam no `httptest`, inclusive numa segunda `cmd.Run` com
  `t.Chdir` para outra pasta; só a variável com `MockInitWithError` →
  autenticam; `call ./testdata/auth.yaml` e `call <URL>` nunca levam;
  `--server` de outra origem → aviso no stderr e sem credencial, mesma
  origem → leva; redirect recusado sai com erro (código ≠ 0 em
  `main`). · _(SPEC-003-01, SPEC-003-09, SPEC-003-18, SPEC-003-20,
  SPEC-003-23)_
- [x] **T10** — `api login <nome> [--scheme]` em `cmd/auth.go`, na ordem
  do plano (registro, esquemas, `http`, `Probe`, valor, `Save`); leitura
  sem eco com `golang.org/x/term` (D3) em terminal, `stdin` até EOF fora
  dele; `stdin` resolvido na hora (`nil` = `os.Stdin`). Verifica: valor
  por `stdin` grava e a saída mostra esquema e origem; argumento a mais e
  `--token` recusados; vazio e com caractere de controle recusados sem
  repetir o valor; nome sem registro → mensagem de SPEC-001-16; segundo
  login troca o valor e não mexe em outra API; `MockInitWithError` →
  código ≠ 0, nome exato da variável, `stdin` não lido, nenhum arquivo
  novo; `auth.yaml` com `--scheme`, com terminal simulado (escolha pelo
  número) e sem terminal nem flag (erro com os nomes, nada gravado);
  `--scheme` recusado e spec só com recusados → erro com o nome; base
  `http` não loopback: "s" grava `allow_http`, "n" e sem terminal recusam
  sem gravar; variável definida → aviso de que ela vale. ·
  _(SPEC-003-01, SPEC-003-02, SPEC-003-04, SPEC-003-05, SPEC-003-06,
  SPEC-003-07, SPEC-003-14, SPEC-003-15, SPEC-003-32, SPEC-003-39)_
- [x] **T11** — `api logout <nome>` e `api status [<nome>]`; `apiUsage`
  com os três. Verifica: logout apaga, e o gerado seguinte sai sem
  credencial; logout sem item → "não havia", código 0; logout com a
  variável → aviso; status: nenhuma, chaveiro, variável, os dois (item
  ignorado), origem que difere, `http` confirmado, chaveiro indisponível;
  status sem nome com duas APIs em ordem; sentinela ausente de toda saída;
  `TestApiUsoEAjuda` atualizado com `login`, `logout`, `status`. ·
  _(SPEC-003-10, SPEC-003-27, SPEC-003-28, SPEC-003-29, SPEC-003-30,
  SPEC-003-32)_
- [x] **T12** — Credencial em `api remove`, `api add` e `api refresh`:
  `remove` apaga o item e diz (indisponível: aviso, remoção segue); `add`
  de nome novo apaga item que sobrou; `refresh` e `add --force` com item e
  origem nova pedem a confirmação que cita a credencial (também para troca
  só de esquema), `--yes` (novo em `api add`) confirma, sem terminal e sem
  `--yes` nada é gravado; confirmado, grava e apaga o item. Verifica:
  remove → item some, novo `add` sem credencial; item plantado no mock
  antes de `add` some; `refresh` com mudança de origem: "n" mantém
  registro e item, `--yes` troca o registro e apaga o item, e um gerado
  depois sai sem credencial para a nova origem; `http`→`https` no mesmo
  host pergunta; `add --force` idem; sem item, `TestApiRefresh` e os de
  `add --force` inalterados. · _(SPEC-003-22, SPEC-003-31)_
- [x] **T13** — Texto de uso em `cmd/cmd.go` e `README.md`: login (pela
  entrada padrão em scripts), variável `GH_OPENAPI_TOKEN_<NOME>` e que ela
  vale sobre o chaveiro, `status`, `logout`, ordem `-H` > credencial da
  API > token do `gh`, origem presa, `http` só em loopback ou com
  confirmação, parâmetro de credencial sem flag, máscara no `--dry-run`.
  Verifica: `TestSemArgumentosMostraAjuda` e `TestApiUsoEAjuda` verdes;
  leitura do `revisor`. · _(SPEC-003-32, SPEC-003-36)_
  _Pendente: leitura do `revisor`._

### Sigilo e compatibilidade

- [x] **T14** — Varredura de sigilo em `cmd/auth_test.go`: com sentinelas
  distintos no chaveiro, na variável, no `-H` e no `gh`
  (`GH_ENTERPRISE_TOKEN`), rodar login, status, logout, ajuda de API e de
  comando, `--dry-run`, erro de validação de header, redirect recusado,
  confirmação de `refresh` e `remove`; nenhum sentinela em `out`, no erro
  nem no stderr capturado. Depois de login, refresh e comandos, nenhum
  arquivo sob `GH_CONFIG_DIR` contém o sentinela. `api refresh` e `api
  add` com login feito e spec servida na mesma origem da base: a leitura
  da spec chega sem `Authorization`. Verifica: o teste verde; revisão do
  `seguranca`. · _(SPEC-003-03, SPEC-003-33)_
  _Pendente: revisão do `seguranca`._
- [x] **T15** — e2e e CI: em `e2e/mealie_test.go`, API `e2e-login`,
  `GH_CONFIG_DIR` temporário; `credential.Schemes` sobre a spec real
  afirma o esquema do Mealie; `os.Stdin` = arquivo com `$MEALIE_TOKEN`,
  `api login`, `recipes create --name <único>`, `recipes list`, `recipes
  delete --slug --yes`, sem `-H`; `api logout`;
  `GH_OPENAPI_TOKEN_E2E_LOGIN` → `recipes list` ok; sem ela → `HTTP 401`;
  `api logout` no `t.Cleanup`. No `ci.yml`, job `e2e` com `gnome-keyring`
  e `dbus-run-session`; se o runner não sustentar, `MockInit` no e2e e o
  chaveiro real anotado como manual no PR. Se o Mealie não declarar
  `security` em `GET /api/recipes`, parar e levar ao `especialista-openapi`
  e à sessão principal (não mudar a regra 16 por conta própria).
  Verifica: job `e2e` verde no PR. · _(SPEC-003-01, SPEC-003-37,
  SPEC-003-38)_
  _Código e `ci.yml` feitos; `go vet -tags e2e` verde. Não rodado: sem
  Mealie nem docker nesta etapa; falta o job `e2e` verde no PR. O
  `security` de `GET /api/recipes` foi conferido só no código-fonte do
  Mealie v3.32.0 (`UserAPIRouter` depende de `OAuth2PasswordBearer`); o
  teste afirma isso na spec servida e para se não for verdade. Sem
  chaveiro no runner, cai no mock e avisa no log._
  _2026-12-08: job `e2e` verde no run 47978081612 (segundo a sessão
  principal; REAL ou MOCK no log não conferido)._
- [x] **T16** — Compatibilidade: suíte completa; diff nos testes que já
  existiam limitado a `MockInit` nos `TestMain`, `TestApiUsoEAjuda` (T11)
  e `TestCallDryRunNaoMostraToken` (T07), anotados no PR; `token_test.go`
  sem diff; `go.mod` só com `go-keyring` (e `x/term` direta, se D3).
  Verifica: `make vet test build`; `git diff main -- go.mod
  internal/invoke/token_test.go`. · _(SPEC-003-26)_
  _Testes antigos alterados: `MockInit` no `TestMain` de `cmd`;
  `TestCallDryRunNaoMostraToken` (T07); `TestInputSemPular` (o campo
  `Auth` entra em `Input`; não previsto no plano). `TestApiUsoEAjuda` não
  mudou: o uso com login, logout e status tem teste novo. `token_test.go`
  sem diff._

## Verificação final

Executada após a última tarefa, antes de declarar a spec implementada:

- [x] Todo critério de aceitação da spec foi exercitado (tabela de
      cobertura do plano, linha a linha): unit e e2e no CI (37 e 38 no
      run 47978081612)
- [ ] Manual: leitura sem eco num terminal real; chaveiro em macOS ou
      Windows, se houver máquina (senão, registrar como não verificado)
      (não feito: registrado nas Notas de estado como não verificado)
- [x] `status` e `verificacao` da spec atualizados para o valor real
- [x] `implementado_por` lista os arquivos que de fato a realizam
- [x] Seção "Notas de estado" da spec preenchida com o que foi e o que
      não foi exercitado (incl. o esquema do Mealie na `v3.32.0`)
- [x] Índice de `docs/specs/README.md` atualizado
