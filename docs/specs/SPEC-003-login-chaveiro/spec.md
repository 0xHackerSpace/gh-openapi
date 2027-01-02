---
id: SPEC-003
titulo: Login com o token no chaveiro do sistema
status: implementada
verificacao: automatizada
origem: fluxo
criado_em: 2026-12-05
atualizado_em: 2026-12-30
implementado_por:
  - internal/credential/credential.go
  - internal/keystore/keystore.go
  - internal/invoke/auth.go
  - internal/invoke/invoke.go
  - internal/invoke/token.go
  - internal/catalog/catalog.go
  - cmd/auth.go
  - cmd/api.go
  - cmd/call.go
  - cmd/generated.go
  - cmd/cmd.go
  - e2e/mealie_test.go
  - .github/workflows/ci.yml
---

# SPEC-003 — Login com o token no chaveiro do sistema

## Intenção

Depois das SPEC-001 e SPEC-002, a pessoa registra o Mealie e usa os
comandos gerados, mas autentica cada chamada repetindo
`-H "Authorization: Bearer ..."`. Isso põe o token no histórico do shell,
na lista de processos e em todo script, e não serve para a fatia 4: o
agente MCP não pode receber o token como parâmetro de tool (decisão do
briefing). A fatia 3 dá à API registrada uma credencial própria, informada
**uma vez**, guardada no chaveiro do sistema e enviada sozinha nas chamadas
dessa API, e só para o host dela.

Hoje há dois envios de credencial, e esta fatia precisa conviver com os
dois:

- O token do `gh` (PR #7, `internal/invoke/token.go`): só por `https`, só
  para hosts do GitHub ou que o `gh` conhece, e redirect que o levaria para
  fora é recusado. Essa regra não muda (SPEC-001, fora de escopo).
- O `-H` da pessoa: antes de SPEC-003-41, ia em toda requisição, inclusive em
  redirect. Para host que o `gh` não conhece, valia a regra padrão do Go, que
  descarta `Authorization` ao trocar de domínio, mas repassa a subdomínio e
  repassa qualquer outro header (ex.: `X-API-Key`) a qualquer host.

A SPEC-001-30 deixou para esta fatia garantir que a credencial da API
registrada nunca acompanhe host diferente do registrado. O registro já fixa
o endereço base (SPEC-001-23, 28); aqui a credencial fica presa a ele.

Alternativas descartadas, por decisão do briefing: token em arquivo de
configuração; token como flag ou parâmetro de tool. Também descartado:
gravar o token em texto puro quando não há chaveiro (o que o `gh` faz): sem
chaveiro, o token vem de variável de ambiente e nada vai para o disco.

## Comportamento esperado

**Login.** A pessoa faz login numa API registrada, pelo nome. A credencial
é lida do terminal sem eco, ou da entrada padrão (para scripts e CI), e
nunca de argumento da linha de comando. Ela vai para o chaveiro do sistema,
ligada ao nome da API e à **origem** (esquema, host e porta) do endereço
base registrado naquele momento. Login de novo substitui a anterior. Sem
chaveiro disponível (container, CI, Linux sem serviço de segredos), o login
falha sem gravar nada em lugar nenhum e diz o nome da variável de ambiente
que serve de alternativa. O login não confere a credencial contra a API.

**Variável de ambiente.** Cada API registrada tem uma variável com nome
fixo, derivado do nome registrado: `GH_OPENAPI_TOKEN_<NOME>`, em maiúsculas
e com `-` trocado por `_` (ex.: `mealie-casa` lê
`GH_OPENAPI_TOKEN_MEALIE_CASA`). Como os nomes registrados só têm
minúsculas, dígitos e hífen (SPEC-001-08), duas APIs nunca caem na mesma
variável. A credencial da variável vale para a origem do endereço base
registrado, igual à do chaveiro.
_Emenda (issue #103, 2026-12-30): além desta, cada esquema tem a variável
`GH_OPENAPI_TOKEN__<NOME>__<ESQUEMA>`; esta continua valendo só para o
primeiro esquema enviável, abaixo da do esquema (SPEC-016-07 a 11).
(Autorizado pelo Ian em 2026-12-30, issue #103.)_

**Esquema.** A forma de envio vem dos `securitySchemes` da spec
registrada. Esta fatia envia `http` `bearer` (header `Authorization:
Bearer`), `apiKey` em header e `oauth2` ou `openIdConnect` com um token já
obtido, enviado como `bearer` (decisão 1). Quando a spec declara mais de
um esquema que esta fatia envia, o login pergunta qual usar, ou aceita a
escolha por flag; quando não declara nenhum, vale `bearer`. Esquema que esta
fatia não envia é recusado no login, com mensagem que o nomeia.

**Envio.** Uma requisição de comando gerado ou de `call`, com API
registrada, leva a credencial dela quando, ao mesmo tempo:

- a origem da URL é exatamente a origem gravada no login (sem normalizar
  subdomínio, como no PR #7);
- a operação exige o esquema escolhido (pelo `security` dela ou, sem ele,
  pelo `security` global). Operação com `security: []` não leva. Spec sem
  `securitySchemes` leva em todas as operações.

Em qualquer outro caso a requisição sai sem a credencial. Isso cobre
`--server` com outra origem (SPEC-001-30), endereço vindo de `servers`
relativo ao protocolo (`//host`) ou de `servers` da operação, e redirect.
Redirect para outra origem, ou de `https` para `http`, numa requisição que
levou a credencial, não é seguido: a extensão para e diz o destino (mesma
política do token do `gh`). Redirect na mesma origem é seguido com a
credencial.
_Emenda (issue #6, aprovada em 2026-12-21):
`servers` do caminho ou da operação em outra origem deixa de sair sem a
credencial; a chamada é recusada antes do envio (SPEC-001-37)._

**Relação com o `-H` e com o token do `gh`.** Por chamada vale uma
credencial só, nesta ordem: o `-H` da pessoa com o mesmo header do esquema;
a credencial da API (variável de ambiente, senão chaveiro; decisão 4);
o token do `gh`, pela regra do PR #7. Uma API com credencial própria nunca
recebe o token do `gh`, mesmo que o host dela seja um que o `gh` conhece.
Sem login nem variável, o comportamento de hoje não muda. `call` com spec
por caminho ou URL (sem registro) nunca usa credencial de login.
_Emenda (issue #103, 2026-12-30): vale uma credencial por esquema enviável,
e vão todas as do primeiro requisito completo da operação (SPEC-016); o `-H`
vence só no header do próprio esquema, e a API com qualquer fonte de
credencial nunca recebe o token do `gh`. (Autorizado pelo Ian em 2026-12-30,
issue #103.)_

**Estado e logout.** A pessoa vê, por API, se há credencial, de onde ela
vem (chaveiro ou variável), o esquema e a origem a que está presa, e se a
origem atual do registro ainda é essa. Nunca o valor. Logout apaga a
credencial do chaveiro; se a variável de ambiente estiver definida, avisa
que ela continua valendo. Remover a API (`api remove`) apaga também a
credencial dela no chaveiro.

**Mudança de host.** Se `api refresh` (confirmado, SPEC-001-22) ou uma
substituição (`api add` sobre nome existente) muda a origem do endereço
base, a credencial gravada é apagada do chaveiro na mesma confirmação, que
diz isso antes de gravar (decisão 2). Até lá, ela já não seria enviada,
porque está presa à origem antiga.

**`http`.** A credencial da API só vai por `https` ou, por `http`, a host de
loopback (`localhost`, `127.0.0.0/8`, `::1`). Login numa API com endereço
base `http` em outro host só é aceito com confirmação explícita, gravada com
a credencial (decisão 5).

**Sigilo.** O valor da credencial, venha do login, da variável, do `-H` ou
do `gh`, não aparece em saída, erro, aviso, ajuda ou `--dry-run`. No
`--dry-run` o header da credencial aparece com o valor mascarado e a origem
dela (`login`, `env`, `-H`, `gh`). Erro de validação de parâmetro de header
não repete o valor enviado, só o nome do header e a regra violada (issue
#10, achado do `seguranca`).

**Flags de credencial.** Um parâmetro declarado na spec que coincide com o
lugar da credencial do esquema escolhido (o header `Authorization` em
`http`, `oauth2` e `openIdConnect`, ou o header do `apiKey`) não vira flag
do comando gerado; a credencial vem do login, da variável ou do `-H`. A
fatia 4 herda essa regra para as tools (decisão 3; muda a SPEC-002-22).
_Emenda (issue #125, 2027-01-01): o header de credencial não tira a flag
nem o `-p` de um parâmetro de query ou path de mesmo nome, também só com
caixa diferente (SPEC-026-18, decisão 4). (Autorizado pelo Ian em 2027-01-01, issue #125.)_

**Mealie.** O `securitySchemes` do Mealie declara `oauth2` com fluxo
`password` e `tokenUrl` em `/api/auth/token` (não conferido na `v3.32.0`,
ver Notas). Esse fluxo pede usuário e senha num corpo
`application/x-www-form-urlencoded`, que a SPEC-002-32 recusa. Nesta fatia
o login no Mealie recebe um token já obtido: na prática, um token de API
de longa duração criado no próprio Mealie, como o CI já faz
(`scripts/mealie-ci.sh`). Login por usuário e senha fica fora desta versão
(decisão 1).

## Critérios de aceitação

### Login e chaveiro

- **SPEC-003-01** — Depois do login numa API registrada, comandos gerados e
  `call` pelo nome autenticam sem `-H`, inclusive em outro processo e em
  outro diretório do mesmo usuário.
- **SPEC-003-02** — O login lê a credencial do terminal sem eco ou da
  entrada padrão; nenhuma flag nem argumento posicional recebe o valor.
- **SPEC-003-03** — A credencial fica só no chaveiro do sistema: nenhum
  arquivo da extensão (registro, apelidos, instantâneo da spec, cache)
  contém o valor (SPEC-001-12 continua valendo).
- **SPEC-003-04** — Sem chaveiro disponível, o login falha com código
  diferente de zero, nada é gravado em disco, e a mensagem cita o nome
  exato da variável de ambiente da API.
- **SPEC-003-05** — Login numa API não registrada falha com a mensagem de
  SPEC-001-16, sem gravar nada.
- **SPEC-003-06** — Login de novo na mesma API substitui a credencial
  anterior; credenciais de outras APIs não mudam.
  _Emendado em 2026-12-08 pela SPEC-008: vale também entre login colado e
  login pelo navegador (`--web`), nos dois sentidos, sem deixar resto da
  anterior no chaveiro (SPEC-008-22)._
  _Emenda (issue #103, 2026-12-30): login de novo substitui só a credencial
  do mesmo esquema; a de outro esquema fica quando os dois vão juntos em
  algum requisito, senão sai e o login diz qual (SPEC-016-02, 40, decisão
  5). (Autorizado pelo Ian em 2026-12-30, issue #103.)_
- **SPEC-003-07** — A credencial gravada fica presa à origem (esquema, host
  e porta) do endereço base registrado no momento do login, e o login
  mostra essa origem.

### Variável de ambiente

- **SPEC-003-08** — A variável de uma API é `GH_OPENAPI_TOKEN_` seguido do
  nome registrado em maiúsculas, com `-` trocado por `_`.
  _Emenda (issue #103, 2026-12-30): cada esquema tem também a variável
  `GH_OPENAPI_TOKEN__<NOME>__<ESQUEMA>` (SPEC-016-07). (Autorizado pelo Ian
  em 2026-12-30, issue #103.)_
- **SPEC-003-09** — Com a variável definida e sem chaveiro, comandos
  gerados e `call` pelo nome autenticam, com a mesma regra de origem e de
  esquema da credencial do chaveiro.
  _Emenda (issue #103, 2026-12-30): vale por esquema: a variável do esquema,
  depois a da API (só o primeiro enviável), depois o chaveiro (SPEC-016-08,
  09). (Autorizado pelo Ian em 2026-12-30, issue #103.)_
- **SPEC-003-10** — Com a variável e uma credencial no chaveiro, vale a
  variável, e o estado diz isso (decisão 4).
  _Emenda (issue #103, 2026-12-30): a ordem é por esquema; o chaveiro
  continua valendo nos esquemas sem variável, e a variável que dois pares
  (API, esquema) leem não vale (SPEC-016-09, 10). (Autorizado pelo Ian em
  2026-12-30, issue #103.)_
- **SPEC-003-11** — Variável definida vazia conta como ausente.
  _Emenda (issue #103, 2026-12-30): vale também para a variável de cada
  esquema (SPEC-016-11). (Autorizado pelo Ian em 2026-12-30, issue #103.)_

### Esquema

- **SPEC-003-12** — Com spec que declara `http` `bearer`, a credencial vai
  em `Authorization: Bearer <valor>`; com `apiKey` em header, vai no header
  declarado, sem prefixo; com `oauth2` ou `openIdConnect`, vai como
  `bearer`.
  _Emendado em 2026-12-08 pela SPEC-008: com `oauth2` (fluxo
  `authorizationCode`) ou `openIdConnect`, o token também pode vir do
  login pelo navegador (`api login --web`), com renovação; o envio segue
  este critério._
- **SPEC-003-13** — Spec sem `securitySchemes` usa `bearer` em todas as
  operações.
- **SPEC-003-14** — Com mais de um esquema enviável, o login pergunta qual
  usar ou aceita a escolha por flag; sem terminal e sem a flag, recusa.
  _Emenda (issue #103, 2026-12-30): um esquema por login, repetível com
  `--scheme` para os esquemas que vão juntos (SPEC-016-01). (Autorizado pelo
  Ian em 2026-12-30, issue #103.)_
- **SPEC-003-15** — Esquema que esta fatia não envia (`apiKey` em query ou
  cookie, `http` `basic`, `mutualTLS`, ou outro) é recusado no login com
  mensagem que o nomeia, sem gravar nada.
- **SPEC-003-16** — Operação com `security: []`, ou cujo `security` não
  inclui o esquema escolhido, sai sem a credencial.
  _Emenda (issue #103, 2026-12-30): o envio segue o primeiro requisito
  completo da operação, não cada esquema citado; requisito com parte das
  credenciais é recusado antes do envio (SPEC-016-12 a 20). (Autorizado pelo
  Ian em 2026-12-30, issue #103.)_

### Host e redirect

- **SPEC-003-17** — A credencial da API só vai em requisição cuja origem é
  exatamente a gravada no login; subdomínio, outra porta ou outro esquema
  não recebem.
- **SPEC-003-18** — `call` ou comando gerado com `--server` de outra origem
  sai sem a credencial da API, e um aviso no stderr diz que ela não foi
  enviada; com `--server` na mesma origem, ela vai.
- **SPEC-003-19** — Endereço vindo de `servers` relativo ao protocolo
  (`//host`) ou de `servers` do caminho ou da operação só recebe a
  credencial se a origem resultante for a gravada.
  _Emenda (issue #6, aprovada em 2026-12-21):
  `servers` do caminho ou da operação fora da origem da base nem chega ao
  envio; a chamada é recusada (SPEC-001-37 e 45)._
- **SPEC-003-20** — Redirect (301, 302, 303, 307, 308) para outra origem, ou
  de `https` para `http`, numa requisição que levou a credencial da API, não
  é seguido; o erro nomeia o destino sem credencial na URL, e o código de
  saída é diferente de zero.
- **SPEC-003-21** — Redirect na mesma origem é seguido e leva a credencial.
- **SPEC-003-40** — Numa requisição sem a credencial da API, redirect que
  repetiria em outra origem um método diferente de GET e HEAD (307 e 308) não
  é seguido; o erro nomeia o destino sem senha, e o código de saída é
  diferente de zero. Na mesma origem, e quando o redirect vira GET, segue como
  antes. (Decisão do Ian em 2026-12-21, issue #10.)
- **SPEC-003-41** — Numa requisição sem a credencial da API, o redirect seguido
  para outra origem não leva o corpo nem os headers da chamada (`-H`, `-p` e o
  `Referer`), só o `Accept`. A comparação é com a origem da primeira requisição, em todos
  os saltos. Na mesma origem tudo segue. O token do `gh` mantém a regra
  própria. (Headers: decisão do Ian em 2026-12-21, issue #10; corpo: revisão de
  `seguranca` no PR #55.)
- **SPEC-003-42** — A chamada em que a pessoa informou `Authorization` (`-H` ou
  `-p`, também vazio) não leva o token do `gh` em nenhum salto nem página,
  mesmo quando o redirect tira o header dela. Os outros headers que o cliente
  do `gh` acrescenta seguem iguais. (Autorizado pelo Ian em 2026-12-21; achado da revisão
  do PR #55.)
  _Emenda (issue #131, 2027-01-02): a parte do `-p` deixa de valer para o
  `Authorization`, que é header ignorado (SPEC-029) e recusado no `-p`; o
  `-H` segue. (Autorizado pelo Ian em 2027-01-02, issue #131.)_
- **SPEC-003-22** — `api refresh` ou substituição que muda a origem do
  endereço base, numa API com credencial no chaveiro, pede confirmação que
  diz, antes de gravar, que a credencial será apagada; confirmada, a
  credencial é apagada do chaveiro e nada é enviado à nova origem até novo
  login; recusada, nada muda (decisão 2).
  _Emenda (issue #103, 2026-12-30): apaga as credenciais de todos os
  esquemas, e a confirmação lista os esquemas (SPEC-016-33). (Autorizado
  pelo Ian em 2026-12-30, issue #103.)_
- **SPEC-003-23** — `call` com spec por caminho ou URL (sem registro) nunca
  envia credencial de login nem de variável `GH_OPENAPI_TOKEN_*`.
- **SPEC-003-39** — A credencial da API só vai em requisição `https` ou
  `http` a host de loopback (`localhost`, `127.0.0.0/8`, `::1`). Login numa
  API com endereço base `http` em outro host pede confirmação explícita que
  diz que a credencial irá sem criptografia; confirmado, isso fica gravado
  com a credencial e ela é enviada a essa origem; sem terminal, ou sem
  resposta afirmativa, o login é recusado sem gravar nada. A credencial da
  variável de ambiente, que não passa por login, nunca vai por `http` fora
  de loopback (decisão 5).

### Relação com `-H` e com o token do `gh`

- **SPEC-003-24** — Com `-H` no mesmo header do esquema, vai o valor do
  `-H`, e a credencial da API não vai em nenhum outro lugar da requisição.
  _Emenda (issue #103, 2026-12-30): vale por esquema: o `-H` ou `-p` no
  header de um esquema o conta como atendido (SPEC-016-15). (Autorizado pelo
  Ian em 2026-12-30, issue #103.)_
- **SPEC-003-25** — Uma API com credencial própria (login ou variável)
  nunca envia o token do `gh`, mesmo com host que o `gh` conhece.
  _Emenda (issue #103, 2026-12-30): com credencial (ou qualquer fonte) de
  qualquer esquema (SPEC-016-21). (Autorizado pelo Ian em 2026-12-30, issue
  #103.)_
- **SPEC-003-26** — Sem login nem variável, o envio do token do `gh` segue
  igual ao de hoje (PR #7, SPEC-001), e os testes de `token.go` passam sem
  mudança.

### Estado, logout e remoção

- **SPEC-003-27** — O estado de uma API diz se há credencial, a fonte
  (chaveiro ou variável), o esquema, a origem presa e se ela difere da
  origem atual do registro; nunca o valor nem parte dele.
  _Emendado em 2026-12-08 pela SPEC-008: para login pelo navegador, a
  fonte é "navegador" e o estado mostra também o que pede a SPEC-008-34
  (`client_id`, origens do provedor, escopos, validade, token de
  renovação, última renovação recusada)._
  _Emenda (issue #103, 2026-12-30): o estado é por esquema enviável e lista
  os requisitos da spec, completos ou com o que falta (SPEC-016-29, 30).
  (Autorizado pelo Ian em 2026-12-30, issue #103.)_
- **SPEC-003-28** — Há estado de todas as APIs registradas de uma vez, com
  as mesmas informações por API.
  _Emenda (issue #103, 2026-12-30): cada API com o estado por esquema e os
  requisitos (SPEC-016-29, 30). (Autorizado pelo Ian em 2026-12-30, issue
  #103.)_
- **SPEC-003-29** — Logout apaga a credencial da API no chaveiro; depois
  dele, comandos da API saem sem credencial de login. Se a variável estiver
  definida, o logout avisa que ela continua valendo.
  _Emendado em 2026-12-08 pela SPEC-008: com login pelo navegador, apaga
  todos os itens que ele gravou e avisa que os tokens seguem válidos no
  provedor até vencer (SPEC-008-35)._
  _Emenda (issue #103, 2026-12-30): o logout apaga as credenciais de todos
  os esquemas e cita cada variável da API que continua definida
  (SPEC-016-32). (Autorizado pelo Ian em 2026-12-30, issue #103.)_
- **SPEC-003-30** — Logout sem credencial gravada termina sem erro e diz
  que não havia credencial.
  _Emenda (issue #103, 2026-12-30): vale para o conjunto (SPEC-016-32).
  (Autorizado pelo Ian em 2026-12-30, issue #103.)_
- **SPEC-003-31** — `api remove` apaga também a credencial da API no
  chaveiro; registrar de novo o mesmo nome não recupera a credencial antiga.
  _Emendado em 2026-12-08 pela SPEC-008: inclui todos os itens de um login
  pelo navegador; o mesmo vale para a credencial apagada por mudança de
  origem (SPEC-003-22)._
  _Emenda (issue #103, 2026-12-30): `api remove` apaga as credenciais de
  todos os esquemas (SPEC-016-33). (Autorizado pelo Ian em 2026-12-30, issue
  #103.)_
- **SPEC-003-32** — Login, logout e estado ficam sob `gh openapi api`
  (`login`, `logout`, `status`), ao lado de SPEC-001-33.

### Sigilo

- **SPEC-003-33** — Nenhuma saída, erro, aviso, ajuda ou mensagem de
  confirmação mostra o valor da credencial da API, do `-H` de credencial ou
  do token do `gh`.
- **SPEC-003-34** — No `--dry-run`, o header da credencial aparece com o
  valor mascarado e a fonte (`login`, `env`, `-H` ou `gh`).
  _Emenda (issue #103, 2026-12-30): cada header de credencial aparece
  mascarado com a fonte própria (SPEC-016-28). (Autorizado pelo Ian em
  2026-12-30, issue #103.)_
- **SPEC-003-35** — Erro de validação de parâmetro de header (tipo, `enum`,
  `pattern` ou outra regra) nomeia o header e a regra, e não repete o valor
  enviado, em comando gerado e em `call` (issue #10).

### Flags de credencial

- **SPEC-003-36** — Parâmetro da spec no lugar da credencial do esquema
  escolhido (header `Authorization` em `http`, `oauth2` e `openIdConnect`,
  ou o header do `apiKey`) não vira flag do comando gerado; a ajuda do
  comando diz que a autenticação vem de `api login`, da variável ou de `-H`.
  Emenda a SPEC-002-22 (decisão 3); a fatia 4 aplica a mesma regra às
  tools.
  _Emenda (issue #103, 2026-12-30): vale para o header de todos os esquemas
  enviáveis, e a linha de autenticação nomeia os esquemas de cada requisito
  (SPEC-016-26, 27). (Autorizado pelo Ian em 2026-12-30, issue #103.)_
  _Emenda (issue #125, 2027-01-01): o header de credencial segue sem flag e
  sem `-p`, mas não tira a flag nem o `-p` de um parâmetro de query ou path
  de mesmo nome (também só com caixa diferente); esse `-p` vai ao outro
  parâmetro, e o header leva o login. No `call`, `-p header:<nome>=v` segue
  a SPEC-016-15 (SPEC-026-18, decisões 4 e 6). (Autorizado pelo Ian em 2027-01-01, issue #125.)_
  _Emenda (issue #131, 2027-01-02): o header `Authorization` declarado como
  parâmetro é header ignorado (SPEC-029), e não parâmetro de credencial: sem
  flag, sem `-p` (também no `call`) e fora da tool; a ajuda e o `show` o
  listam como ignorado, com o texto de credencial quando há esquema enviável
  nele. O header do `apiKey` segue esta regra.
  (Autorizado pelo Ian em 2027-01-02, issue #131.)_

### Mealie real

- **SPEC-003-37** — Um teste de ponta a ponta no CI, contra Mealie
  `v3.32.0`, faz login com o token de API pela entrada padrão e cria, lista
  e apaga (com `--yes`) uma receita por comandos gerados, sem `-H`.
- **SPEC-003-38** — No mesmo teste, com a variável de ambiente no lugar do
  chaveiro, a listagem autentica; depois do logout e sem a variável, a
  mesma listagem recebe 401 do Mealie.

## Fora de escopo

- Login pelo navegador, fluxos OAuth2 com troca de código, renovação de
  token e Entra ID (fatia 8). _Cobertos pela SPEC-008 (aprovada em
  2026-12-08), com `api login --web`; sem `--web`, esta spec segue igual._
- Login por usuário e senha (fluxo `password` do `oauth2`) e corpo
  `application/x-www-form-urlencoded` (decisão 1).
  _Emenda (issue #80, 2026-12-30): o corpo urlencoded é enviado pela SPEC-017;
  o login por usuário e senha segue fora (SPEC-017-53). (Autorizado pelo Ian
  em 2026-12-30, issue #80.)_
- `apiKey` em query ou cookie, `http` `basic`, `mutualTLS`, mais de uma
  credencial por API e requisitos que exigem dois esquemas juntos.
  _Emenda (issue #103, 2026-12-30): uma credencial por esquema e requisitos
  com dois esquemas juntos saem do fora de escopo: cobertos pela SPEC-016.
  (Autorizado pelo Ian em 2026-12-30, issue #103.)_
- Conferir a credencial contra a API no login, e expiração. _A validade
  e a renovação do login pelo navegador estão na SPEC-008; o token colado
  segue sem validade._
- Servidor MCP (fatia 4); aqui só a regra que ele herda (SPEC-003-36).
- Mudar a regra do token do `gh` (PR #7).
- Credencial para spec usada por caminho ou URL, sem registro.
- Gravar credencial em arquivo quando não há chaveiro.
- Demais itens da issue #10, salvo SPEC-003-35.

## Questões em aberto

Nenhuma. As cinco dúvidas do rascunho foram decididas pelo Ian em
2026-12-07, todas como o rascunho recomendava (abaixo).

## Decisões do dono

Decididas pelo Ian em 2026-12-07 e já refletidas no texto e nos critérios
acima.

1. **Login por usuário e senha (Mealie): (A), só token colado.** O login
   recebe um token já obtido; no Mealie, um token de API de longa duração
   criado no próprio Mealie (o que o CI já faz). Sem fluxo `password` e sem
   corpo `application/x-www-form-urlencoded` nesta fatia. Motivo: o token
   de sessão do Mealie expira e pediria renovação (fatia 8); pôr senha na
   extensão não traz ganho para a v1.
   _Emendada em 2026-12-08 pela SPEC-008: o login colado continua o
   padrão; `api login --web` acrescenta o authorization code com PKCE e a
   renovação. O fluxo `password` segue fora._
2. **Credencial depois de mudança de host: (A), apagada na mesma
   confirmação.** `api refresh` ou substituição que muda a origem apaga a
   credencial do chaveiro, e a confirmação diz isso antes de gravar
   (SPEC-003-22). Menos segredo esquecido no chaveiro.
3. **Parâmetro de credencial declarado na spec: (A), deixa de virar flag**
   na CLI e, na fatia 4, nas tools (SPEC-003-36). Emenda a SPEC-002-22
   (nota no critério); a mudança de código fica nas tarefas desta fatia. O
   `-H` cobre o uso manual.
4. **Variável e chaveiro ao mesmo tempo: (A), vale a variável** (como
   `GH_TOKEN` no `gh`), e `api status` diz qual vale (SPEC-003-10, 27).
5. **Credencial por `http`: (C).** Só `https` ou loopback; outro `http` só
   com confirmação explícita no login, gravada com a credencial
   (SPEC-003-39, critério novo desta decisão).

## Notas de estado

**Implementação (2026-12-08, `implementador`, ramo `docs/spec-fatia-3`):
parcial.** Todas as tarefas de T01 a T16 têm código. Exercitado por teste
unitário (`go test ./...` e `go test -race ./...`, chaveiro sempre pelo
mock da `go-keyring`): 01 a 36 e 39 (01 com segunda execução em outra
pasta; 02 sem o terminal real; 14 e 39 com terminal simulado). Não
exercitado: 37 e 38 (e2e escrito, `go vet -tags e2e` verde, mas não rodou:
sem Mealie nem docker nesta etapa; falta o job `e2e` no PR); chaveiro real
(Secret Service no CI, macOS, Windows); leitura sem eco num terminal real.

Esquema do Mealie `v3.32.0`: conferido só no código-fonte (`UserAPIRouter`
depende de `get_current_user`, que usa `OAuth2PasswordBearer` com
`tokenUrl` `/api/auth/token`), o que faz o FastAPI declarar `security` por
operação. A spec servida ainda não foi aberta; o e2e afirma o esquema e o
`security` de `GET /api/recipes` e para se não conferirem.

Decisões técnicas D1 a D4 do plano: todas (A), pelo Ian em 2026-12-07.

**Teste real (2026-12-08, Mealie `v3.32.0`, terminal real):** passaram
login com a confirmação de `http` fora de loopback (39), leitura do token
sem eco (02), `api status` (27), `api logout` (29), a variável
`GH_OPENAPI_TOKEN_*` por loopback (09) e a máscara do `--dry-run` (34).
Não testados no real: o caminho sem chaveiro (04), `--scheme` (14) e
redirect (20, 21); seguem cobertos só por teste unitário.

Ajustes antes do merge (2026-12-08): `api --help` mostra o uso; `api add
--force` sobre registro ilegível volta a substituir (a credencial de outra
origem passa pela confirmação); `api status` diz quando a credencial vale
mas não é enviada por `http` fora de loopback; `make e2e` roda com `-v` e
diz se usou o chaveiro real ou o mock, sem imprimir o token.

**CI (2026-12-08, run 47978081612, segundo a sessão principal; não
conferido pelo `produto`):** job `e2e` verde contra Mealie `v3.32.0`,
incluindo `TestLoginNoMealie` (SPEC-003-37 e 38, e a afirmação do esquema
e do `security` de `GET /api/recipes` na spec servida). Eram os únicos
critérios sem execução; a spec passa a `implementada`. Não conferido: se o
log desse run diz `chaveiro: REAL` ou `MOCK`; chaveiro em macOS e Windows
segue não verificado.

Notas do rascunho (2026-12-05), mantidas para registro. Não verificado:

- O `securitySchemes` do Mealie `v3.32.0`: o texto acima vem do padrão do
  FastAPI no Mealie (`oauth2` `password`, `tokenUrl` relativo) e do script
  do CI; não foi aberta a spec da `v3.32.0` (sem docker nesta etapa). Se a
  spec declarar o esquema de outra forma, revisar SPEC-003-12 e 37.
- Se o `-H Authorization` vence o token do `gh` hoje (ordem de headers no
  `go-gh`): não conferido; SPEC-003-24 e 25 fixam o resultado esperado.
- Comportamento do chaveiro em macOS e Windows.
