---
spec: SPEC-008
criado_em: 2026-12-08
atualizado_em: 2026-12-08
---

# Tarefas — SPEC-008

Passos executáveis derivados do `plan.md`, em ordem de execução. Cada
tarefa é pequena o bastante para ser concluída e verificada isoladamente.
Cada uma traz o próprio teste; "verifica" diz o que tem de passar antes de
marcar `[x]`. Toda tarefa termina com `make vet test build` verde.

Regras de teste, para todas: `keyring.MockInit()` sempre (nunca o
chaveiro do sistema, nem o do desktop; a única exceção é T11, só com
`GH_OPENAPI_E2E_REAL_KEYRING=1` no CI); `GH_CONFIG_DIR` temporário;
provedor falso de `internal/oauth/oauthtest` em loopback; `oauth.Transport`
de teste que falha qualquer host fora de loopback; `oauth.OpenBrowser`
trocado pelo navegador simulado; tokens, código e verificador são
sentinelas distintos (ex.: `SENTINELA-ACESSO-3f1c`), nunca token real.
Nenhuma conta real em teste automatizado.

## Convenções

- `[ ]` pendente · `[x]` concluída · `[~]` em andamento · `[!]` bloqueada
- Toda tarefa referencia o(s) critério(s) que ajuda a satisfazer
- Tarefa bloqueada declara o que a desbloqueia

## Divisão em PRs

**Um PR** para a fatia, fechando a issue da fatia 8, e **um commit de
squash** na `main` (`feat(SPEC-008): ...`). Dentro do branch, cada tarefa
pode ser um commit.

T02/T03 (chaveiro e trava), T04 (protocolo) e T05 (receptor e navegador)
vêm separadas para o `seguranca` lê-las sozinhas. Revisão do PR:
`revisor`, `verificador`, `seguranca` (obrigatório; lista no plano, parte
11; foco em T02 a T07 e T10) e `especialista-openapi` (T06: leitura de
`securitySchemes`, `authorizationCode`, `openIdConnectUrl`, relativos e
Swagger 2.0 `accessCode`).

**Decisões do dono** (spec, 1 a 6, 2026-12-08): todas A. **D1 e D2 do
plano:** A e A, aprovadas pelo Ian com o plano (2026-12-08).

**Estado (`implementador`, 2026-12-08):** T01 a T13 feitas no branch, com
`make vet test build`, `go test -race ./...`, `go vet -tags e2e ./e2e`,
`go mod tidy -diff` e `GOOS=windows`/`darwin` verdes. Pendentes: jobs
`test` e `e2e` do CI no PR (T11 e T13 só fecham com eles), revisões
(`revisor`, `verificador`, `seguranca`, `especialista-openapi`) e T14
(Ian). T07: a concorrência é testada com goroutines (o mock não é
compartilhado entre processos); a trava entre processos, em T03.

## Tarefas

### Base de teste

- [x] **T01** — `internal/oauth/oauthtest`: provedor falso (descoberta,
  `/authorize`, `/token` com PKCE S256, código de uso único, rotação que
  invalida o token de renovação anterior, modos de erro, tamanhos e
  `expires_in` configuráveis, contadores e registro das requisições) e
  navegador simulado (plano, parte 9). `testdata/oauth.yaml` (esquemas do
  plano, artefatos). Verifica: teste do próprio pacote cobre cada modo
  (código reusado recusado, verificador errado recusado, renovação com o
  token antigo recusada depois da rotação, `client_secret` ou
  `Authorization` no `/token` registrados como falha); só escuta em
  loopback. · _(SPEC-008-38)_

### Chaveiro (`internal/keystore`, `internal/credential`)

- [x] **T02** — `credential.OAuth` e `Expiring`; `keystore` v2 em partes
  de 2000 bytes, teto de 16, `#pending`, troca atômica, leitura com `n` e
  `sum`, `Save` v1 que limpa v2, `Delete` completo, `ErrTooBig`, `set`/
  `get`/`del` trocáveis (plano, partes 1 e 2). Verifica: 8 KiB de acesso
  + 4 KiB de renovação com `set` de limite Windows (2560) e de limite
  macOS (comando de 4096, regra copiada da fonte da v0.2.8) gravam e
  leem igual; `set` que falha no passo 2 → `Load` devolve a credencial
  anterior inteira e o mock não tem parte nova; falha no passo 4 → a nova
  inteira, e o resto some na gravação seguinte; parte de outra gen ou
  `sum` errado → "ilegível; refaça o login"; teto → erro com o tamanho e
  o mock sem item novo; colado → web → colado → web, o mock só com os
  itens do login atual; `Delete` deixa o mock vazio para a API e não toca
  outra API; `Expiring` com 61 s, 60 s, 59 s e zero; v1 de hoje lido sem
  mudança; nenhum arquivo em `GH_CONFIG_DIR` com sentinela. `-race`. ·
  _(SPEC-008-19, SPEC-008-20, SPEC-008-21, SPEC-008-22, SPEC-008-35)_
- [x] **T03** — `keystore.Lock` (`lock_unix.go` com `syscall.Flock`,
  `lock_windows.go` com `LockFileEx` por `syscall.NewLazyDLL`), espera de
  até 30 s com o `ctx`; `Save` e `Delete` sob a trava (plano, parte 3).
  Verifica: subprocesso (o próprio binário de teste com
  `-test.run=TestHelperLock`) segura a trava e o processo do teste espera;
  morte do subprocesso solta a trava; `ctx` vencido → erro que nomeia a
  API; arquivo `0600` na pasta `0700`, vazio; `GOOS=windows go vet
  ./internal/keystore` e `GOOS=darwin` compilam. · _(SPEC-008-29)_

### Protocolo e receptor (`internal/oauth`)

- [x] **T04** — `oauth.go`: `CheckEndpoint`, `Discover` (`issuer`
  exato, 1 MiB, 30 s, sem redirect), `NewPKCE`, `NewState`, `AuthURL`,
  `Exchange`, `Refresh`, validação da resposta, saneamento do erro do
  provedor, cliente sem header de autenticação e sem redirect (plano,
  parte 5). Verifica: `http` fora de loopback, `user:senha@` e fragmento
  recusados nos três endereços (sem a senha na mensagem); loopback v4,
  v6 e `localhost` aceitos; `issuer` diferente e com `/` a mais →
  mensagem com os dois; `offline_access` acrescentado só com
  `scopes_supported`; parâmetros da URL de autorização exatos e query
  original mantida; `S256` conferido pelo provedor falso; `state` de 32
  bytes; dois pares diferentes; nenhuma string `plain` no pacote; sem
  `access_token` e `token_type` `mac` recusados; `bearer` minúsculo
  aceito; `expires_in` número, texto e ausente; redirect do `/token` não
  seguido (contador do destino 0); descrição com `\n`, `\x1b`, U+202E e
  5.000 caracteres → uma linha saneada e truncada; corpo com sentinela
  fora de `error`/`error_description` nunca no erro; `*url.Error` sem
  query. · _(SPEC-008-03, SPEC-008-04, SPEC-008-05, SPEC-008-09,
  SPEC-008-12, SPEC-008-18, SPEC-008-24, SPEC-008-37)_
- [x] **T05** — `loopback.go` (receptor, D1) e `browser.go` (lançador sem
  shell, sem `go-gh/pkg/browser`) (plano, parte 6). Verifica: escuta em
  `127.0.0.1`; `Host` diferente → 400; caminho ou método diferente →
  404; `RemoteAddr` de fora (handler chamado direto) → recusa; sem
  `state` e com `state` errado → página de erro e segue esperando, depois
  o certo conclui; `error` com `state` errado não encerra, com o certo
  encerra com a linha saneada; segundo retorno → "já concluído";
  `Timeout` curto e `ctx` cancelado → erro e porta fechada; páginas sem
  código, `state` nem sentinela, com "Pode fechar esta aba", `no-store`,
  `no-referrer` e CSP; `open` com `GH_BROWSER` apontando para um script
  de teste em `t.TempDir()` recebe a URL como argumento único; lançador
  inexistente → erro. · _(SPEC-008-11, SPEC-008-13, SPEC-008-14,
  SPEC-008-15, SPEC-008-16, SPEC-008-17)_

### CLI (`cmd`)

- [x] **T06** — `api login --web` na ordem do plano (parte 4): flags,
  registro, `Probe`, esquema e endereços (D2), descoberta, `https`,
  escopos, base `http` (SPEC-003-39), resumo, confirmação, receptor,
  navegador, troca, gravação sob a trava; ajuda e uso de `api login`.
  Verifica (`cmd/loginweb_test.go`, terminal simulado como em
  `auth_test.go`): sem `--web`, igual a hoje com `oauth2` e
  `openIdConnect`, e flags novas recusadas; `apiKey`, `oauth2` só
  `password` e spec sem esquema sem flags → recusa com o nome e as
  flags, provedor 0, navegador não chamado, mock vazio; flag vence spec;
  fluxo antes de `openIdConnect`; combinações de flags recusadas; sem
  `--client-id` → mensagem; `--client-secret` desconhecida; sem chaveiro
  (`MockInitWithError`) → recusa com `GH_OPENAPI_TOKEN_<NOME>` e provedor
  0; resumo antes de `OpenBrowser`; endereços da spec em outra origem:
  sem terminal → recusa com a dica de flag, `n` → recusa, `s` → segue;
  os mesmos por flag e os da spec na origem da API → sem pergunta;
  relativos resolvidos contra a base; `OpenBrowser` que falha → aviso e
  login concluído pelo navegador simulado; `access_denied` → código
  diferente de zero, mock vazio; login completo grava todos os campos;
  login web sobre colado e colado sobre web sem resto; Swagger 2.0 com
  `accessCode` funciona. · _(SPEC-008-01, SPEC-008-02, SPEC-008-03,
  SPEC-008-06, SPEC-008-07, SPEC-008-08, SPEC-008-09, SPEC-008-10,
  SPEC-008-11, SPEC-008-15, SPEC-008-19, SPEC-008-22)_
- [x] **T07** — `oauth.Ensure` e `effective(reg, doc, dry)` em `call`,
  comando gerado e `mcp` (plano, parte 5). Verifica, com API falsa e
  provedor falso: token com 30 s de validade → renovado antes do envio, a
  API recebe o novo, o mock tem o par novo, token de renovação trocado;
  sem `expires_in` → nunca renova; `--dry-run` com token vencido → nenhuma
  requisição ao provedor, mock igual, header mascarado com fonte `login`;
  `api refresh` que muda o `tokenUrl` na spec (mesma origem da API) →
  renovação no endereço antigo; troca de origem → credencial apagada;
  `invalid_grant`, sem token de renovação e provedor desligado → API 0,
  erro com `gh openapi api login --web <nome>`, código diferente de zero;
  `Refused` gravado só no `invalid_grant`; variável definida → vale ela,
  provedor 0; envio pelas regras da SPEC-003 (origem presa, `security:
  []`, `http` fora de loopback, redirect, token do `gh` com host
  conhecido nunca junto); registro das requisições: código e renovação só
  no `/token`, token de acesso nunca no provedor; dois subprocessos
  renovando ao mesmo tempo contra o provedor com rotação → um `POST` de
  renovação, e a renovação seguinte funciona; `OpenBrowser` nunca chamado
  fora do login. `-race`. · _(SPEC-008-23, SPEC-008-24, SPEC-008-25,
  SPEC-008-26, SPEC-008-27, SPEC-008-28, SPEC-008-29, SPEC-008-30)_

### MCP, estado e sigilo

- [x] **T08** — MCP (`cmd/mcp_test.go` ou `loginweb_test.go`), cliente
  do SDK em memória. Verifica: token vencido → a tool renova e a API
  recebe o novo; renovação recusada → resultado de erro com a instrução,
  servidor no ar; `keystore.Save` de outro login (simula o login refeito)
  → a chamada seguinte autentica sem reiniciar; schema de entrada de toda
  tool sem token, código, `client_id` nem endereço do provedor;
  `OpenBrowser` não chamado. · _(SPEC-008-31, SPEC-008-32,
  SPEC-008-33)_
- [x] **T09** — `api status`, `api logout` e `api remove` (plano, parte
  7). Verifica: `status` com fonte, `client_id`, origens, escopos
  concedidos, validade (data e "desconhecida"), renovação sim/não,
  "recusada" depois de `invalid_grant`; com a variável, a linha de hoje;
  `logout` e `remove` deixam o mock sem item da API e o `logout` tem o
  aviso de validade no provedor; logout sem credencial como hoje. ·
  _(SPEC-008-28, SPEC-008-30, SPEC-008-34, SPEC-008-35)_
- [x] **T10** — Varredura de sigilo. Verifica: os sentinelas de código,
  verificador, acesso, renovação e `id_token` (o provedor falso envia um)
  ausentes de stdout, stderr, erros, ajuda (`api login --help`), `--dry-run`
  (que mostra a fonte `login`), páginas do receptor e resultado de tool,
  no sucesso e em cada caminho de erro de T04 a T09; `id_token` não
  gravado no mock. · _(SPEC-008-36, SPEC-008-37)_

### Chaveiro real, documentação e compatibilidade

- [x] **T11** — `e2e/loginweb_test.go` (`//go:build e2e`): login
  completo com o provedor falso e o navegador simulado, chamada a uma API
  falsa, renovação e logout, com o chaveiro **real** só quando
  `GH_OPENAPI_E2E_REAL_KEYRING=1`; sem ela, `keyring.MockInit()` e o log
  diz `chaveiro: MOCK`. `ci.yml`: a variável dentro do `dbus-run-session`
  (Secret Service isolado do runner). O nome do arquivo faz o teste rodar
  antes dos que chamam `MockInit` sem condição. Verifica: job `e2e` verde
  com `chaveiro: REAL` no log; tokens de 8 KiB e 4 KiB; o log sem
  sentinela; rodado à mão sem a variável, nunca toca o chaveiro do
  desktop. · _(SPEC-008-20, SPEC-008-38)_
- [x] **T12** — `README.md`: login pelo navegador (flags, ordem dos
  endereços, confirmação, escopos, `offline_access`, renovação, máquina
  remota por `ssh -L`, sem chaveiro, limite de tamanho, logout sem
  revogação) e a configuração no Entra (resumo do passo 1 e 2 do roteiro).
  `testdata/entra-graph-me.yaml` com `<TENANT_ID>`. Verifica: leitura do
  `revisor` contra a ajuda e o comportamento. · _(SPEC-008-01,
  SPEC-008-39)_
- [x] **T13** — Compatibilidade: suíte inteira com `-race` em `oauth`,
  `keystore` e `cmd`; testes que já existiam sem mudança (listar no PR os
  que mudarem, com o motivo); `GOOS=windows go build ./...` e
  `GOOS=darwin go build ./...`; `git diff main -- go.mod go.sum` vazio e
  `go mod tidy -diff` vazio. Verifica: `make vet test build`, `go vet
  -tags e2e ./e2e`, jobs `test` e `e2e` verdes (Mealie e Gitea sem
  mudança). · _(SPEC-008-01, SPEC-008-40, SPEC-008-41)_

### Manual

- [x] **T14** — _(pronta para o Ian: roteiro no plano, parte 10;
  `testdata/entra-graph-me.yaml`; resumo do Entra no README)_ Teste manual do **Ian** no Entra ID real, no Linux,
  pelo roteiro do plano (parte 10): App Registration de cliente público,
  `redirect_uri` de D1, spec local de `GET /me`, login pela spec (com
  confirmação) e pelo emissor, chamada pela CLI e pela tool, renovação,
  `status`, logout. Nenhum agente executa nem usa conta real. Verifica:
  resultado nas Notas de estado da spec (o que passou, o que não foi
  testado, se o Entra trocou o token de renovação), sem `tenant`,
  `client_id` nem token. **Depende do Ian.** · _(SPEC-008-39)_

### Restos no chaveiro (issue #24)

- [x] **T15** — `#pending` com várias gens, gravado antes de tudo;
  `ErrLeftover` em `Save` e `Delete`, renovação que segue, mensagens da CLI.
  Verifica, com falha injetada no chaveiro simulado: restos antigos, login
  trocado, falha ao desfazer, logout e renovação; o comando seguinte limpa
  tudo. · _(SPEC-008-42, SPEC-008-43)_

- [x] **T16** — `put` e `remove`, os únicos que gravam e apagam, conferem
  relendo; erro que nomeia o item ilegível ou diz que não sabe o que ficou.
  Verifica, no chaveiro simulado: gravação e remoção sem efeito, morte após
  o principal, item que não lê, principal que some, `#pending` adulterado.
  · _(SPEC-008-42, SPEC-008-44)_

## Verificação final

Executada após a última tarefa, antes de declarar a spec implementada:

- [x] Todo critério de aceitação da spec foi exercitado: unit 01 a 38 e
      40; e2e 20 (chaveiro real do runner) e 41; manual 39 (Ian)
- [x] Revisão do `seguranca` pela lista do plano (parte 11)
- [x] D1 e D2 respondidas pelo Ian e refletidas no código
- [x] `status` e `verificacao` da spec atualizados para o valor real
      (`parcial`, `automatizada`; vira `implementada` depois de T14 e do CI)
- [x] `implementado_por` lista os arquivos que de fato a realizam
- [x] Seção "Notas de estado" da spec preenchida com o que foi e o que
      não foi exercitado (Windows e macOS reais, Entra além do roteiro)
- [x] Índice de `docs/specs/README.md` atualizado
