---
id: SPEC-008
titulo: Login pelo navegador (OAuth2 e Entra ID)
status: implementada
verificacao: automatizada
origem: fluxo
criado_em: 2026-12-08
atualizado_em: 2026-12-30
implementado_por:
  - internal/oauth/oauth.go
  - internal/oauth/loopback.go
  - internal/oauth/browser.go
  - internal/oauth/ensure.go
  - internal/keystore/keystore.go
  - internal/keystore/lock.go
  - internal/keystore/lock_unix.go
  - internal/keystore/lock_windows.go
  - internal/keystore/lock_other.go
  - internal/credential/credential.go
  - cmd/loginweb.go
  - cmd/auth.go
  - cmd/call.go
  - cmd/generated.go
  - cmd/mcp.go
---

# SPEC-008 — Login pelo navegador (OAuth2 e Entra ID)

## Intenção

A SPEC-003 só aceita um token já obtido, colado no login (decisão 1 dela).
Isso serve ao Mealie, que emite token de API de longa duração, mas não às
APIs protegidas por um provedor OAuth2 interativo, como o Entra ID
(Microsoft Graph, Azure, APIs internas com App Registration). Nelas não há
token de longa duração: o token de acesso vence em cerca de uma hora, e
obtê-lo exige o navegador, com MFA e acesso condicional. Hoje a pessoa
teria de tirar o token de outra ferramenta e colar de novo a cada hora, e o
servidor MCP para de funcionar quando ele vence.

A fatia 8 (`CLAUDE.md`, Versão 1) faz o login abrir o navegador, receber o
token do provedor, guardá-lo no chaveiro com o token de renovação, e
renovar sozinho, na CLI e no MCP, até o provedor recusar.

Alternativas descartadas:

- **Fluxo `implicit`**: obsoleto no OAuth 2.1, põe o token na URL e não
  tem renovação.
- **Fluxo `password` (usuário e senha)**: já descartado na SPEC-003
  (decisão 1); obsoleto, não passa por MFA e é bloqueado no Entra.
- **`client_credentials`**: identidade de aplicação, não de pessoa, e
  exige segredo.
- **Tirar o token do `az` CLI**: dependência de programa externo e de um
  `client_id` da Microsoft; o token continua vencendo no MCP.
- **Device code como fluxo principal**: ver decisão 1.

## Comportamento esperado

**Quando acontece.** O login pelo navegador é pedido explicitamente
(`api login <nome> --web`). Sem `--web`, o login segue a SPEC-003 sem
mudança: colar o token pelo terminal ou pela entrada padrão continua
valendo para qualquer esquema, inclusive `oauth2`.

**Fluxo.** Authorization code com PKCE (`S256`) e retorno para um receptor
temporário em loopback no próprio computador (RFC 8252), decisão 1. O
login mostra o que vai fazer, abre o navegador padrão na página de
autorização e escreve a mesma URL no stderr, para a pessoa abrir à mão se
o navegador não abrir. O receptor só aceita conexões do próprio
computador, só o retorno que traz o `state` gerado para este login, e fica
no ar até o primeiro retorno válido, um erro do provedor, 5 minutos ou
Ctrl+C. A página que o navegador mostra no fim diz se deu certo e que a aba
pode ser fechada; nunca mostra código nem token.

**De onde vêm os endereços do provedor.** Em ordem, o primeiro que houver:

1. Flags do login: o emissor OIDC (`--issuer`), cujo documento de
   descoberta dá os endereços; ou o endereço de autorização e o de token
   juntos.
2. O fluxo `authorizationCode` de um esquema `oauth2` da spec registrada
   (o escolhido por `--scheme`, como na SPEC-003).
3. O `openIdConnectUrl` de um esquema `openIdConnect` da spec registrada.

Na descoberta OIDC, o `issuer` do documento tem de ser igual ao emissor
pedido; senão o login é recusado. Os endereços de autorização, de token e
de descoberta só valem por `https`, ou `http` em loopback (para testes).

**Confiança na spec.** A spec registrada pode vir de uma fonte hostil, e
os endereços do provedor quase nunca estão na origem da API (no Entra,
estão em `login.microsoftonline.com`). Quem recebe o endereço de token
recebe o código de autorização e, depois, o token de renovação. Por isso,
antes de abrir o navegador, o login mostra o nome e a origem da API, a
origem do endereço de autorização, a origem do endereço de token, o
`client_id` e os escopos. Se os endereços vieram da spec (não de flag) e
qualquer um está em origem diferente da origem da API, o login pede
confirmação explícita no terminal; sem terminal, é recusado e diz que os
endereços podem ser dados por flag (decisão 3). Os endereços confirmados
ficam gravados com a credencial: renovações usam esses, nunca os de uma
versão nova da spec.

**Cliente.** O `client_id` é informado pela pessoa no login (decisão 2) e
gravado com a credencial; não é segredo. Esta fatia é só para cliente
público: não há `client_secret` em flag, pergunta, variável ou arquivo.

**Escopos.** Os escopos vêm de `--scope` (repetível); sem a flag, os
declarados no fluxo do esquema; sem nenhum dos dois, o login é recusado.
`offline_access` é pedido também quando a descoberta OIDC o lista em
`scopes_supported`, ou quando a pessoa o passa, para que o provedor
entregue o token de renovação.

**Gravação.** Com a troca do código bem-sucedida, a credencial vai para o
chaveiro, presa à origem da API como na SPEC-003-07: token de acesso,
token de renovação (se veio), validade, `client_id`, endereços
confirmados e escopos concedidos. O provedor tem de devolver
`token_type` `Bearer`; outro tipo é recusado. Tokens do Entra passam do
limite de um item do chaveiro no Windows (2560 bytes) e no macOS (cerca de
3000 bytes com serviço e usuário, pela `go-keyring` v0.2.8); o login pelo
navegador funciona nos três sistemas com tokens grandes (decisão 4), e a
credencial lida nunca mistura partes de dois logins. Sem chaveiro, o login
pelo navegador é recusado antes de abrir o navegador (decisão 5); a
variável `GH_OPENAPI_TOKEN_<NOME>` da SPEC-003 continua servindo para um
token colado.

**Envio.** O token de acesso vai em `Authorization: Bearer` pelas regras
da SPEC-003 sem exceção: só à origem presa, só nas operações cujo
`security` o exige, só por `https` ou loopback, redirect para outra origem
não seguido, variável de ambiente acima do chaveiro (decisão 4 da
SPEC-003). O código de autorização e o token de renovação só vão ao
endereço de token confirmado; o token de acesso nunca vai aos endereços do
provedor. Redirect na resposta do endereço de token não é seguido.

**Renovação.** Antes de enviar, se o token de acesso venceu ou vence em
até 60 segundos, a extensão o renova no endereço de token gravado, grava o
par novo (o provedor pode trocar o token de renovação a cada uso) e segue
com a chamada. Sem validade informada pelo provedor, o token é usado até a
API recusar, e o estado diz que a validade é desconhecida. Se a renovação
falha, a chamada não sai: o erro diz para refazer o login
(`gh openapi api login --web <nome>`) e o código de saída é diferente de
zero. A extensão nunca abre o navegador sozinha fora do `api login`. Dois
processos da mesma pessoa (ex.: CLI e servidor MCP) renovando ao mesmo
tempo não invalidam o login gravado.

**MCP.** O servidor renova como a CLI, sem navegador e sem pergunta. Se a
renovação falha, a tool devolve erro com a instrução de login, e o
servidor segue no ar; o login refeito vale na chamada seguinte, sem
reiniciar (SPEC-004). Nenhuma tool inicia login nem recebe token, código
ou `client_id`.

**Estado e logout.** `api status` mostra, para login pelo navegador: a
fonte (navegador), o `client_id`, a origem dos endereços de autorização e
de token, os escopos concedidos, quando o token de acesso vence (ou que é
desconhecido), se há token de renovação e se a última renovação foi
recusada pelo provedor. Nunca valores. `api logout` e `api remove` apagam
tudo o que o login gravou; o logout avisa que os tokens seguem válidos no
provedor até vencer (não há revogação nesta fatia).

**Sigilo.** Código de autorização, verificador PKCE, token de acesso,
token de renovação e `id_token` não aparecem em saída, erro, aviso, ajuda,
`--dry-run`, log nem na página de retorno. Erro do provedor mostra só o
código (`error`) e a descrição (`error_description`) em uma linha, sem
caracteres de controle e truncada; nunca o corpo inteiro da resposta.

## Critérios de aceitação

### Início do login

- **SPEC-008-01** — `api login <nome> --web` faz o login pelo navegador;
  sem `--web`, o login se comporta como na SPEC-003, para qualquer
  esquema, e os testes da SPEC-003 passam sem mudança.
- **SPEC-008-02** — `--web` é aceito quando há endereços do provedor por
  flag, ou quando o esquema escolhido é `oauth2` com fluxo
  `authorizationCode` ou `openIdConnect`; em qualquer outro caso é recusado
  com mensagem que nomeia o esquema e diz quais flags faltam, sem abrir o
  navegador e sem gravar nada.
- **SPEC-008-03** — Os endereços do provedor seguem a ordem: flags,
  fluxo `authorizationCode` do esquema, `openIdConnectUrl` do esquema.
  Endereço de autorização sem o de token por flag (ou o inverso), ou junto
  com `--issuer`, é recusado.
- **SPEC-008-04** — Na descoberta OIDC, documento cujo `issuer` difere do
  emissor pedido é recusado com os dois valores na mensagem, sem abrir o
  navegador.
- **SPEC-008-05** — Endereço de autorização, de token ou de descoberta que
  não seja `https`, nem `http` em loopback, é recusado sem abrir o
  navegador.
- **SPEC-008-06** — Antes de abrir o navegador, o login mostra a origem da
  API, as origens dos endereços de autorização e de token, o `client_id` e
  os escopos.
- **SPEC-008-07** — Com endereços vindos da spec e em origem diferente da
  origem da API, o login só segue com confirmação explícita no terminal;
  sem terminal ou sem resposta afirmativa, é recusado sem gravar nada, e a
  mensagem diz que os endereços podem ser dados por flag. Endereços dados
  por flag não pedem essa confirmação (decisão 3).
- **SPEC-008-08** — Sem `client_id`, o login pelo navegador é recusado com
  mensagem que diz como informá-lo (decisão 2). Nenhuma flag, pergunta ou
  variável recebe `client_secret`.
- **SPEC-008-09** — Os escopos pedidos são os de `--scope`; sem a flag, os
  do fluxo do esquema; sem nenhum, o login é recusado. `offline_access`
  entra quando a descoberta o lista em `scopes_supported`.
- **SPEC-008-10** — Sem chaveiro disponível, `--web` é recusado antes de
  abrir o navegador, e a mensagem cita a variável
  `GH_OPENAPI_TOKEN_<NOME>` como alternativa para token colado (decisão 5).

### Navegador e retorno

- **SPEC-008-11** — O login abre o navegador padrão e escreve a URL de
  autorização no stderr; se o navegador não abrir, o login continua
  esperando o retorno.
- **SPEC-008-12** — A URL de autorização pede `response_type=code`, leva o
  `client_id`, o `redirect_uri` em loopback, os escopos, um `state`
  aleatório de pelo menos 128 bits e um `code_challenge` `S256`; `state` e
  verificador são novos a cada login. O método `plain` nunca é usado.
- **SPEC-008-13** — O receptor não aceita conexão vinda de outra máquina;
  só o caminho do `redirect_uri` é atendido.
- **SPEC-008-14** — Retorno sem `state`, ou com `state` diferente, não
  conclui o login: recebe página de erro, e o receptor segue esperando o
  retorno válido.
- **SPEC-008-15** — Retorno com `error` do provedor (ex.:
  `access_denied`) encerra o login com código diferente de zero, mostra o
  `error` e a `error_description` em uma linha saneada e não grava nada.
- **SPEC-008-16** — Sem retorno válido em 5 minutos, ou com Ctrl+C, o
  login termina com código diferente de zero, o receptor fecha e nada é
  gravado.
- **SPEC-008-17** — A página de retorno não contém o código, o `state` nem
  token, e diz que a aba pode ser fechada.
- **SPEC-008-18** — O código vai só ao endereço de token confirmado, com o
  verificador PKCE. Resposta sem `access_token`, ou com `token_type` que
  não seja `Bearer` (sem diferenciar maiúsculas), é recusada sem gravar.
  Redirect do endereço de token não é seguido.

### Gravação

- **SPEC-008-19** — Login bem-sucedido grava no chaveiro o token de
  acesso, o de renovação (se veio), a validade, o `client_id`, os
  endereços confirmados, os escopos concedidos e a origem da API; nenhum
  arquivo da extensão contém token (SPEC-003-03 vale).
- **SPEC-008-20** — Login pelo navegador com token de acesso de 8 KiB e
  token de renovação de 4 KiB funciona com os limites de item do
  chaveiro do Windows (2560 bytes) e do macOS (3000 bytes) simulados, e
  no chaveiro real do Linux (decisão 4).
- **SPEC-008-21** — Gravação interrompida no meio deixa a credencial
  anterior inteira ou nenhuma; a leitura nunca combina partes de dois
  logins. Token maior que o suportado faz o login falhar com mensagem
  clara, sem deixar resto no chaveiro.
- **SPEC-008-22** — Login de novo pelo navegador substitui a credencial
  anterior da API, colada ou pelo navegador, sem deixar resto dela.
  _Emenda (issue #103, 2026-12-30): substitui só a credencial do mesmo
  esquema; a de outro esquema que vai junto em algum requisito fica
  (SPEC-016-02, 03, decisão 5). (Autorizado pelo Ian em 2026-12-30, issue
  #103.)_
- **SPEC-008-42** — Nenhum login, colado ou pelo navegador, nem logout
  termina com sucesso deixando no chaveiro partes de um login. Restos
  antigos que não saem recusam o login novo antes de gravar, e a credencial
  anterior segue como estava. Se as partes que não saem são as do login que
  o novo acabou de substituir, o novo vale, inteiro, e o comando termina com
  erro. O erro diz o que vale, os nomes dos itens que sobraram (nunca
  valores) e o que fazer. Todo resto segue registrado no chaveiro até ser
  apagado, também quando desfazer uma gravação falha ou o processo morre no
  meio, e sai no login, na renovação, no logout ou no `api remove` seguinte.
  `api remove`, `api add` e `api refresh` avisam na saída, como já fazem
  sem chaveiro. (Decisão do Ian em 2026-12-21, issue #24.)

- **SPEC-008-44** — Gravação ou remoção que o chaveiro diz ter feito e não
  fez (no Linux, confirmação cancelada) conta como falha: a extensão confere
  relendo o item. Item que o chaveiro não lê para o login e o logout sem
  mudar nada, e o erro diz qual é. Quando não dá para saber o que ficou, o
  erro diz isso, e nunca que nada mudou. (Revisão de `seguranca` no PR #56,
  issue #24.)

### Envio e renovação

- **SPEC-008-23** — O token de acesso vai em `Authorization: Bearer` com
  todas as regras de envio da SPEC-003 (origem presa, `security`, `https`
  ou loopback, redirect, variável acima do chaveiro, token do `gh` nunca
  junto).
  _Emenda (issue #103, 2026-12-30): vai junto das outras credenciais do
  requisito escolhido, e só quando a operação usa esse esquema; a renovação
  acontece só nesse caso (SPEC-016-12, 13). (Autorizado pelo Ian em
  2026-12-30, issue #103.)_
- **SPEC-008-24** — Código de autorização e token de renovação nunca vão
  à API nem a origem diferente da do endereço de token confirmado; o token
  de acesso nunca vai aos endereços do provedor.
- **SPEC-008-25** — Token de acesso vencido ou a vencer em até 60 segundos
  é renovado antes do envio; o par devolvido é gravado, e a chamada sai
  com o token novo. Um token de renovação novo substitui o anterior.
- **SPEC-008-26** — A renovação usa os endereços e o `client_id` gravados
  no login, mesmo depois de `api refresh` que mude os endereços na spec.
  Mudança da origem da API segue a SPEC-003-22.
- **SPEC-008-27** — Renovação recusada pelo provedor, sem token de
  renovação ou com erro de rede faz a chamada não sair; o erro cita
  `gh openapi api login --web <nome>` e o código de saída é diferente de
  zero. Nenhum comando além do `api login` abre o navegador.
  _Emenda (issue #103, 2026-12-30): a renovação que falha no requisito
  escolhido derruba a chamada inteira; só a recusa definitiva (4xx do
  provedor, exceto 408 e 429, que são passageiros, ou sem refresh token)
  deixa outro requisito completo valer, com
  aviso; erro passageiro falha como aqui (SPEC-016-20, D1). Com mais de um
  esquema gravado, o comando de login cita `--scheme`. (Autorizado pelo Ian
  em 2026-12-30, issue #103.)_
- **SPEC-008-28** — Sem validade informada pelo provedor, o token é usado
  sem renovação prévia, e o estado diz "validade desconhecida".
- **SPEC-008-29** — Com provedor que troca o token de renovação a cada uso
  e invalida o anterior, dois processos que renovam a mesma API ao mesmo
  tempo deixam um login gravado que ainda renova.
- **SPEC-008-43** — Restos que não saem do chaveiro não impedem a renovação:
  o par novo é gravado, a chamada sai, e os restos seguem registrados
  (SPEC-008-42). Recusar ali perderia o login, porque o provedor já pode ter
  invalidado o token de renovação anterior. Pelo mesmo motivo, se o registro
  dos restos não puder ser lido, a renovação falha antes de falar com o
  provedor, e o login gravado segue inteiro. (Issue #24.)
- **SPEC-008-30** — Com a variável `GH_OPENAPI_TOKEN_<NOME>` definida, vale
  a variável, sem renovação, e o estado diz isso (SPEC-003-10).
  _Emenda (issue #103, 2026-12-30): a variável do esquema
  (`GH_OPENAPI_TOKEN__<NOME>__<ESQUEMA>`) vale acima desta, e esta só para o
  primeiro esquema enviável (SPEC-016-09). (Autorizado pelo Ian em
  2026-12-30, issue #103.)_

### MCP

- **SPEC-008-31** — O servidor MCP renova o token como a CLI, sem abrir
  navegador e sem pergunta; a chamada da tool sai com o token novo.
- **SPEC-008-32** — Renovação que falha no MCP dá resultado de erro da
  tool com a instrução de login; o servidor segue no ar, e depois de um
  login refeito a próxima chamada autentica sem reiniciar.
- **SPEC-008-33** — Nenhuma tool inicia login nem tem entrada para token,
  código, `client_id` ou endereço do provedor (SPEC-004-14 vale).

### Estado, logout e remoção

- **SPEC-008-34** — `api status` de um login pelo navegador mostra a
  fonte, o `client_id`, as origens dos endereços, os escopos concedidos, a
  validade do token de acesso (ou "desconhecida"), se há token de
  renovação e se a última renovação foi recusada; nunca o valor nem parte
  de token.
  _Emenda (issue #103, 2026-12-30): o estado é por esquema; estes dados
  aparecem no bloco do esquema do login pelo navegador (SPEC-016-29).
  (Autorizado pelo Ian em 2026-12-30, issue #103.)_
- **SPEC-008-35** — `api logout` e `api remove` apagam tudo o que o login
  pelo navegador gravou no chaveiro; o logout avisa que os tokens seguem
  válidos no provedor até vencer.
  _Emenda (issue #103, 2026-12-30): apagam as credenciais de todos os
  esquemas da API (SPEC-016-32, 33). (Autorizado pelo Ian em 2026-12-30,
  issue #103.)_

### Sigilo

- **SPEC-008-36** — Código, verificador, token de acesso, token de
  renovação e `id_token` não aparecem em saída, erro, aviso, ajuda,
  `--dry-run`, resultado de tool nem página de retorno; no `--dry-run` o
  header vai mascarado com a fonte `login` (SPEC-003-34).
- **SPEC-008-37** — Erro do endereço de token mostra só `error` e
  `error_description`, em uma linha, sem caracteres de controle e com
  tamanho limitado; nunca o corpo da resposta.

### Testes e compatibilidade

- **SPEC-008-38** — No CI, sem rede externa e sem conta real, um provedor
  falso em loopback cobre: login completo com o navegador simulado,
  descoberta OIDC, envio, renovação com troca do token de renovação,
  renovação recusada, `state` errado, erro do provedor, tempo esgotado,
  `issuer` diferente, endereços de outra origem sem confirmação e tokens
  grandes com limite de item simulado.
- **SPEC-008-39** — Um teste manual do Ian contra o Entra ID real (decisão
  6) faz login pelo navegador com MFA, chama uma operação pela CLI e pela
  tool, passa por uma renovação, mostra `api status` e faz logout, no
  Linux; o resultado fica nas Notas de estado.
- **SPEC-008-40** — Nenhum módulo novo no `go.sum`; mudança no `go.mod`
  só com aprovação do Ian (ver Notas de estado sobre `golang.org/x/oauth2`).
- **SPEC-008-41** — O e2e do Mealie (SPEC-003-37 e 38) e os testes das
  SPEC-001 a 007 passam sem mudança.

## Fora de escopo

- Device code (decisão 1).
- `client_secret`, cliente confidencial, `client_credentials`, `password`
  e `implicit`.
- Revogação de token no logout.
- Entra com emissor `common`, `organizations` ou `consumers`: o documento
  de descoberta deles traz `issuer` com `{tenantid}` e não passa no
  critério 04; o login usa o emissor do tenant.
- Validar ou usar o `id_token` (identidade da pessoa no estado).
- Renovar ao receber 401 com token ainda válido.
- Login pelo navegador como padrão do `api login` sem `--web`.
- Token de acesso com tipo diferente de `Bearer` (DPoP, `pop`).
- Mais de um login por API (ex.: dois recursos do Entra com escopos de
  recursos diferentes na mesma API).
  _Emenda (issue #103, 2026-12-30): passa a valer por esquema: um login
  (colado ou `--web`) por esquema; dois no mesmo esquema seguem fora
  (SPEC-016). (Autorizado pelo Ian em 2026-12-30, issue #103.)_
- Abrir o navegador a partir do servidor MCP.

## Questões em aberto

Nenhuma. As seis dúvidas do rascunho foram decididas em 2026-12-08 (ver
"Decisões do dono").

## Decisões do dono

Decididas pelo Ian em 2026-12-08, todas como recomendado (opção A de
cada uma), e já refletidas no texto e nos critérios acima.

1. **Fluxo (A).** Só authorization code com PKCE (`S256`) e retorno em
   loopback. Em máquina remota, a pessoa encaminha a porta por SSH.
   Descartados: device code por flag (bloqueado com frequência por acesso
   condicional no Entra e alvo comum de phishing) e só device code.
2. **`client_id` (A).** Informado pela pessoa no login, de uma App
   Registration própria de cliente público, e gravado com a credencial.
   Sem `client_secret`. Descartado: usar o `client_id` público do `az`
   CLI (a extensão se passaria por outro aplicativo).
3. **Endereços da spec em outra origem (A).** Confirmação explícita no
   terminal mostrando as origens; sem terminal, só por flag.
   Descartados: só por flag e aceitar sem perguntar.
4. **Tamanho no chaveiro (A).** A credencial é dividida em vários itens
   do chaveiro, com leitura que nunca mistura dois logins, nos três
   sistemas. Descartados: guardar só o token de renovação e só Linux.
5. **Sem chaveiro (A).** Login pelo navegador recusado; a variável
   `GH_OPENAPI_TOKEN_<NOME>` segue para token colado. Descartados: segunda
   variável com o token de renovação e arquivo.
6. **Entra real (A).** Teste manual do Ian, com App Registration de
   cliente público no tenant dele e uma spec local pequena de `GET /me` do
   Microsoft Graph; nada de conta real no CI. Descartados: API própria
   protegida pelo Entra e só provedor falso.

## Notas de estado

**Implementação (`implementador`, 2026-12-08).** Plano aprovado pelo Ian
com D1 A (`redirect_uri` `http://127.0.0.1:<porta>/callback`) e D2 A
(`--web` com endereços por flag recusa esquema que não vai em
`Authorization: Bearer`). Só biblioteca padrão; `go.mod` e `go.sum` sem
diff contra a `main`, `go mod tidy -diff` vazio (40). Status `parcial`: o
teste manual no Entra real (39, T14) é do Ian, e o e2e com o chaveiro real
(20) só roda no CI.

Exercitado por teste unitário (`make vet test build`, `go test -race
./...`, `-count=5` nos testes novos de `cmd`, `oauth` e `keystore`), com
provedor falso em loopback (`internal/oauth/oauthtest`), navegador
simulado, transporte que recusa host fora de loopback, chaveiro mock e
cliente MCP em memória: 01 a 38 e 40. O e2e novo
(`e2e/loginweb_test.go`, 20) passou à mão com o mock; com o chaveiro real
só no CI, com `GH_OPENAPI_E2E_REAL_KEYRING=1`. `GOOS=windows` e `darwin`
compilam (`go build ./...` e `go vet ./internal/keystore`).

Diferenças do plano, sem mudar comportamento pedido:

- Concorrência (29): o teste de duas renovações ao mesmo tempo usa
  goroutines, não dois subprocessos: o mock da `go-keyring` não é
  compartilhado entre processos. A trava de arquivo entre processos de
  verdade é testada à parte (`keystore.TestLockEntreProcessos`). A trava
  também exclui goroutines do mesmo processo (canal por API), porque o
  `flock` não é visto pelo detector de corrida e o mock não tem trava.
- Solaris e illumos não têm `syscall.Flock`: lá não há trava entre
  processos (`lock_other.go`, anotado como shortcut). Os outros sistemas
  do `gh-extension-precompile` usam `flock` ou `LockFileEx`.
- O ramo `--web` ficou em `cmd/loginweb.go` (o plano dizia `cmd/auth.go`).
- `api status` usa "Endereço de autorização:" e "Endereço de token:" no
  lugar de "Autorização:" e "Token:", para não parecer valor de token.
- Os testes e2e que já usavam o chaveiro real (`TestLoginNoMealie`,
  `TestMCPNoMealie`, `TestPaginacaoNoMealie`) passaram a usá-lo só com
  `GH_OPENAPI_E2E_REAL_KEYRING=1` (antes: sempre que o chaveiro
  respondia, inclusive o do desktop); sem ela, o mock.

Não verificado: nada do Entra real (39; roteiro no plano, parte 10, e
resumo no README); job `e2e` do CI (Mealie, Gitea e chaveiro real);
`LockFileEx` no Windows real e `security` no macOS real; abertura do
navegador real (`xdg-open`, `open`, `rundll32`); leitura da chave
`browser` do `gh config`.

**Teste manual no Entra (Ian, T14, 2026-12-16).** Linux, binário da
`main` em `871f168` (`make install`), App Registration de cliente público
com `http://127.0.0.1/callback` (D1 A aceito pelo Entra com porta
qualquer: 34189, 41489, 44935), spec de `testdata/entra-graph-me.yaml`.
Passou:

- Login pela spec (07): resumo com as origens
  `https://login.microsoftonline.com:443` e
  `https://graph.microsoft.com:443`, pergunta de confirmação, navegador,
  login, gravação no chaveiro com validade (cerca de 75 a 85 min).
- Login pelo emissor (04): `--issuer` com o GUID do tenant, sem
  pergunta, "Endereços vêm de: descoberta"; `offline_access` entrou no
  pedido mesmo sem estar em `--scope`.
- Chamada pela CLI (`graph me get`, JSON do perfil) e `--dry-run`
  (`Authorization: *** (login)`); chamada pela tool `me_get` via
  `claude -p` (HTTP 200).
- `api status` sem valor de token, com "Token de renovação: sim".
- Logout com aviso de que os tokens seguem válidos; `status` sem
  credencial; `me get` depois do logout dá 401 (`Access token is
  empty`); `api remove`.

Observado: o Entra devolve token de renovação, mas "Escopos concedidos"
mostra `profile openid email https://graph.microsoft.com/User.Read`, sem
`offline_access`. Na confirmação `[s/N]`, responder `y` cancela o login
(só `s` aceita); nada é gravado.

Renovação (10), rodada pela sessão do Claude com o login do Ian: com o
token vencido às 03:44:47 (`status` mostrava "vencido"), `graph me get`
às 03:46 renovou sem novo login e devolveu o perfil; a validade passou a
05:15:05 e o `status` seguiu com "Token de renovação: sim". Logo depois,
duas chamadas simultâneas passaram, mas com o token já renovado.

Não testado no Entra real: duas renovações ao mesmo tempo (29) e se o
Entra troca o token de renovação a cada uso (o `status` não mostra valor
nem tamanho). Tamanho real dos tokens do tenant não medido (o login
gravou sem `ErrTooBig`).

**Revisão do `seguranca` (plano, parte 11, 2026-12-16).** Leitura do
código em `010abd5` (`internal/oauth/*`, `internal/keystore/*`,
`internal/credential/credential.go`, `cmd/loginweb.go`, `cmd/auth.go`,
`internal/invoke/auth.go`) e `go test -race` de `oauth`, `keystore`,
`credential` e `cmd` (verde); `GOOS=windows` e `GOOS=darwin go build`
ok. Aprovada, sem achado que bloqueie. Item a item:

- Receptor: ok. Escuta em `127.0.0.1:0` (`loopback.go:30`); 403 para
  `RemoteAddr` fora de loopback, 400 para `Host` diferente, 404 fora de
  `GET /callback` (`loopback.go:83-91`); `state` de 32 bytes de
  `crypto/rand` por login, comparado com `subtle.ConstantTimeCompare`
  antes de olhar `error` ou `code` (`:94`); um retorno só (`done` sob
  mutex); fecha no código, no erro, no `Timeout` e no Ctrl+C
  (`signal.NotifyContext`); páginas fixas com `no-store`, `no-referrer`,
  CSP `default-src 'none'` e `nosniff`.
- PKCE: ok. Verificador de 32 bytes de `crypto/rand`, `S256` fixo em
  `AuthURL`; nenhum caminho para `plain` no pacote.
- Endereços: ok. `CheckEndpoint` (https, ou http em loopback; sem
  `usuário:senha@` nem fragmento) na descoberta, na autorização e no
  token (`loginweb.go:96-99` e em todo `post`); `issuer` comparado
  exato; confirmação para endereços da spec fora da origem da API
  (`loginweb.go:128`); a renovação usa o `TokenURL` gravado
  (`ensure.go:30`), nunca a spec atual. A descoberta pelo
  `openIdConnectUrl` é um `GET` sem credencial antes da confirmação,
  como o plano aceita.
- Para onde vai cada segredo: ok. Código e token de renovação só no
  `POST` ao endereço de token; o cliente do provedor não põe header de
  autenticação e não segue redirect (`oauth.go:108-115`); o token de
  acesso só por `attach` (origem presa, https ou loopback) e redirect
  para fora da origem recusado (`invoke/auth.go`); o token do `gh` só
  entra quando a API não tem credencial própria.
- Chaveiro: ok. Partes de uma gen gravadas antes do principal, soma
  SHA-256 conferida na leitura (sem mistura); principal só com `gen`,
  `n` e `sum`; `#pending` para restos; `Delete` apaga principal, partes
  e `#pending`; trava em `<config>/openapi/locks/<api>.lock`, vazia,
  `0600` em pasta `0700`, `flock` solto na morte do processo; nome da
  API restrito a `^[a-z][a-z0-9-]*$` (sem travessia de caminho). Achado
  menor: se o chaveiro falhar ao apagar uma parte, `Delete`
  (`keystore.go:290`) não grava `#pending` com a gen, como `retire`
  faz, e o `set` de `#pending` em `save` (`keystore.go:153`) pode
  sobrescrever o ponteiro de restos que `dropPending` não conseguiu
  apagar; nos dois casos sobra parte com segredo que nenhum logout acha.
  Só com erro do chaveiro no meio; não corrigido.
- Navegador: ok. `exec.Command` sem shell, URL como último argumento
  único; a URL passa por `CheckEndpoint` antes; lançador de
  `GH_BROWSER`, `browser` do `gh config` ou `BROWSER`. A URL impressa no
  stderr leva `state` e o desafio PKCE (não o verificador), como
  previsto.
- Sigilo: ok. Erro de rede reescrito com só o host (`oauth.go:125-139`);
  erro do provedor só com `error` e `error_description` saneados
  (`Clean`: controle e `Cf` viram espaço, 200 runes); `status` não
  mostra valor de token; testes de sentinela em `oauth` e `cmd`.
- `client_secret`: ok, nenhuma flag nem campo. `go.mod` e `go.sum` sem
  diff desde `7300f04`.

Não verificado nesta revisão: `LockFileEx` no Windows real, `security`
no macOS real. O job `e2e` do CI de `010abd5` passou (`TestLoginWebChaveiro`
no chaveiro do runner, critério 20, e o e2e do Mealie, critério 41).


**Restos no chaveiro (2026-12-21, issue #24).** Os dois casos apontados
acima estão corrigidos (critérios 42 e 43): `#pending` passou a listar
todas as gens a apagar e é gravado antes de tudo. Testado só com o chaveiro
simulado e falha injetada; não exercitado em chaveiro real. Cada item
gravado ou apagado custa uma leitura a mais (critério 44); posição que já
não existia não é relida. Limites aceitos: `#pending` cabe cerca de 150
gens no Windows, e um binário anterior ainda rodando lê a lista como uma
gen só.

**Aprovação (2026-12-08).** Aprovada pelo Ian com as decisões 1 a 6 em
A. Na aprovação, esta spec emendou a SPEC-003 (notas nos critérios 06,
12, 27, 29 e 31, na decisão 1 e no fora de escopo) e o fora de escopo da
SPEC-004. Pela decisão do dono na delegação do plano, a implementação usa
só a biblioteca padrão (sem `golang.org/x/oauth2`); ver o plano.

Rascunho de 2026-12-08 (`produto`). Lido: `CLAUDE.md`,
`docs/specs/README.md`, o modelo, SPEC-003, SPEC-004 (credencial), SPEC-007,
`internal/keystore/keystore.go`, `go.mod` e os limites em
`go-keyring` v0.2.8 (`keyring.go`, `keyring_windows.go`).

**Biblioteca padrão e `golang.org/x/oauth2` (para o `arquiteto`).** A
biblioteca padrão cobre o fluxo inteiro: receptor em loopback
(`net/http`, `net`), `state` e verificador (`crypto/rand`), `S256`
(`crypto/sha256` e `base64.RawURLEncoding`), formulários (`net/url`),
resposta de token e descoberta (`encoding/json`). Abrir o navegador já
tem pacote no `go-gh`, que é dependência atual (não conferido qual versão
o expõe). `golang.org/x/oauth2` já está no `go.mod` como indireta
(v0.35.0); usá-la direto tira o `// indirect`, sem módulo novo no
`go.sum`, mas pela regra do `CLAUDE.md` precisa da aprovação do Ian. Ela
daria a URL de autorização, a troca do código, PKCE e renovação
automática; não daria descoberta OIDC, receptor, navegador, gravação no
chaveiro (com limite de tamanho), aviso de token trocado na renovação
(que a renovação automática dela não dá sem envoltório), nem a trava
entre processos do critério 29. O ganho é pequeno; a sugestão é a
biblioteca padrão.

Não verificado:

- Tamanho real dos tokens do Entra no tenant do Ian (o critério 20 supõe
  até 8 KiB de acesso e 4 KiB de renovação; token com muitos grupos pode
  passar disso).
- Se o Entra aceita `http://localhost` ou `http://127.0.0.1` com porta
  qualquer para cliente público, e qual dos dois registrar; o plano tem de
  conferir antes de fixar o `redirect_uri`.
- Se o Entra troca o token de renovação a cada uso e se mantém o anterior
  válido (o critério 29 vale para o caso pior).
- Se o Entra pede `offline_access` explícito para devolver o token de
  renovação, e se lista o escopo em `scopes_supported`.
- Chaveiro real no macOS e no Windows (como na SPEC-003).
- Nenhuma spec real com `oauth2` `authorizationCode` foi aberta nesta
  etapa; specs do Graph e do Azure podem não declarar `securitySchemes`
  (nesse caso, só as flags servem).
