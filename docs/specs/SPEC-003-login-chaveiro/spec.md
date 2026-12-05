---
id: SPEC-003
titulo: Login com o token no chaveiro do sistema
status: rascunho
verificacao: ausente
origem: fluxo
criado_em: 2026-12-05
atualizado_em: 2026-12-05
implementado_por: []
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
- O `-H` da pessoa: vai em toda requisição, inclusive em redirect. Para
  host que o `gh` não conhece, o redirect segue a regra padrão do Go, que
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

**Esquema.** A forma de envio vem dos `securitySchemes` da spec
registrada. Esta fatia envia `http` `bearer` (header `Authorization:
Bearer`), `apiKey` em header e `oauth2` ou `openIdConnect` com um token já
obtido, enviado como `bearer` (ver questão 1). Quando a spec declara mais de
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

**Relação com o `-H` e com o token do `gh`.** Por chamada vale uma
credencial só, nesta ordem: o `-H` da pessoa com o mesmo header do esquema;
a credencial da API (variável de ambiente, senão chaveiro; ver questão 4);
o token do `gh`, pela regra do PR #7. Uma API com credencial própria nunca
recebe o token do `gh`, mesmo que o host dela seja um que o `gh` conhece.
Sem login nem variável, o comportamento de hoje não muda. `call` com spec
por caminho ou URL (sem registro) nunca usa credencial de login.

**Estado e logout.** A pessoa vê, por API, se há credencial, de onde ela
vem (chaveiro ou variável), o esquema e a origem a que está presa, e se a
origem atual do registro ainda é essa. Nunca o valor. Logout apaga a
credencial do chaveiro; se a variável de ambiente estiver definida, avisa
que ela continua valendo. Remover a API (`api remove`) apaga também a
credencial dela no chaveiro.

**Mudança de host.** Se `api refresh` (confirmado, SPEC-001-22) ou uma
substituição (`api add` sobre nome existente) muda a origem do endereço
base, a credencial gravada deixa de ser enviada, porque está presa à origem
antiga. A confirmação diz isso antes de gravar (ver questão 2).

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
fatia 4 herda essa regra para as tools (ver questão 3).

**Mealie.** O `securitySchemes` do Mealie declara `oauth2` com fluxo
`password` e `tokenUrl` em `/api/auth/token` (não conferido na `v3.32.0`,
ver Notas). Esse fluxo pede usuário e senha num corpo
`application/x-www-form-urlencoded`, que a SPEC-002-32 recusa. Nesta fatia
o login no Mealie recebe um token já obtido: na prática, um token de API
de longa duração criado no próprio Mealie, como o CI já faz
(`scripts/mealie-ci.sh`). Login por usuário e senha fica para decisão
(questão 1).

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
- **SPEC-003-07** — A credencial gravada fica presa à origem (esquema, host
  e porta) do endereço base registrado no momento do login, e o login
  mostra essa origem.

### Variável de ambiente

- **SPEC-003-08** — A variável de uma API é `GH_OPENAPI_TOKEN_` seguido do
  nome registrado em maiúsculas, com `-` trocado por `_`.
- **SPEC-003-09** — Com a variável definida e sem chaveiro, comandos
  gerados e `call` pelo nome autenticam, com a mesma regra de origem e de
  esquema da credencial do chaveiro.
- **SPEC-003-10** — Com a variável e uma credencial no chaveiro, vale a
  variável, e o estado diz isso (ver questão 4).
- **SPEC-003-11** — Variável definida vazia conta como ausente.

### Esquema

- **SPEC-003-12** — Com spec que declara `http` `bearer`, a credencial vai
  em `Authorization: Bearer <valor>`; com `apiKey` em header, vai no header
  declarado, sem prefixo; com `oauth2` ou `openIdConnect`, vai como
  `bearer`.
- **SPEC-003-13** — Spec sem `securitySchemes` usa `bearer` em todas as
  operações.
- **SPEC-003-14** — Com mais de um esquema enviável, o login pergunta qual
  usar ou aceita a escolha por flag; sem terminal e sem a flag, recusa.
- **SPEC-003-15** — Esquema que esta fatia não envia (`apiKey` em query ou
  cookie, `http` `basic`, `mutualTLS`, ou outro) é recusado no login com
  mensagem que o nomeia, sem gravar nada.
- **SPEC-003-16** — Operação com `security: []`, ou cujo `security` não
  inclui o esquema escolhido, sai sem a credencial.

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
- **SPEC-003-20** — Redirect (301, 302, 303, 307, 308) para outra origem, ou
  de `https` para `http`, numa requisição que levou a credencial da API, não
  é seguido; o erro nomeia o destino sem credencial na URL, e o código de
  saída é diferente de zero.
- **SPEC-003-21** — Redirect na mesma origem é seguido e leva a credencial.
- **SPEC-003-22** — Depois de `api refresh` ou substituição que muda a
  origem do endereço base, a credencial gravada não é enviada à nova origem
  até novo login, e a confirmação da mudança diz isso antes de gravar.
- **SPEC-003-23** — `call` com spec por caminho ou URL (sem registro) nunca
  envia credencial de login nem de variável `GH_OPENAPI_TOKEN_*`.

### Relação com `-H` e com o token do `gh`

- **SPEC-003-24** — Com `-H` no mesmo header do esquema, vai o valor do
  `-H`, e a credencial da API não vai em nenhum outro lugar da requisição.
- **SPEC-003-25** — Uma API com credencial própria (login ou variável)
  nunca envia o token do `gh`, mesmo com host que o `gh` conhece.
- **SPEC-003-26** — Sem login nem variável, o envio do token do `gh` segue
  igual ao de hoje (PR #7, SPEC-001), e os testes de `token.go` passam sem
  mudança.

### Estado, logout e remoção

- **SPEC-003-27** — O estado de uma API diz se há credencial, a fonte
  (chaveiro ou variável), o esquema, a origem presa e se ela difere da
  origem atual do registro; nunca o valor nem parte dele.
- **SPEC-003-28** — Há estado de todas as APIs registradas de uma vez, com
  as mesmas informações por API.
- **SPEC-003-29** — Logout apaga a credencial da API no chaveiro; depois
  dele, comandos da API saem sem credencial de login. Se a variável estiver
  definida, o logout avisa que ela continua valendo.
- **SPEC-003-30** — Logout sem credencial gravada termina sem erro e diz
  que não havia credencial.
- **SPEC-003-31** — `api remove` apaga também a credencial da API no
  chaveiro; registrar de novo o mesmo nome não recupera a credencial antiga.
- **SPEC-003-32** — Login, logout e estado ficam sob `gh openapi api`
  (`login`, `logout`, `status`), ao lado de SPEC-001-33.

### Sigilo

- **SPEC-003-33** — Nenhuma saída, erro, aviso, ajuda ou mensagem de
  confirmação mostra o valor da credencial da API, do `-H` de credencial ou
  do token do `gh`.
- **SPEC-003-34** — No `--dry-run`, o header da credencial aparece com o
  valor mascarado e a fonte (`login`, `env`, `-H` ou `gh`).
- **SPEC-003-35** — Erro de validação de parâmetro de header (tipo, `enum`,
  `pattern` ou outra regra) nomeia o header e a regra, e não repete o valor
  enviado, em comando gerado e em `call` (issue #10).

### Flags de credencial

- **SPEC-003-36** — Parâmetro da spec no lugar da credencial do esquema
  escolhido (header `Authorization` em `http`, `oauth2` e `openIdConnect`,
  ou o header do `apiKey`) não vira flag do comando gerado; a ajuda do
  comando diz que a autenticação vem de `api login`, da variável ou de `-H`.

### Mealie real

- **SPEC-003-37** — Um teste de ponta a ponta no CI, contra Mealie
  `v3.32.0`, faz login com o token de API pela entrada padrão e cria, lista
  e apaga (com `--yes`) uma receita por comandos gerados, sem `-H`.
- **SPEC-003-38** — No mesmo teste, com a variável de ambiente no lugar do
  chaveiro, a listagem autentica; depois do logout e sem a variável, a
  mesma listagem recebe 401 do Mealie.

## Fora de escopo

- Login pelo navegador, fluxos OAuth2 com troca de código, renovação de
  token e Entra ID (fatia 8).
- Login por usuário e senha, salvo decisão em contrário (questão 1).
- `apiKey` em query ou cookie, `http` `basic`, `mutualTLS`, mais de uma
  credencial por API e requisitos que exigem dois esquemas juntos.
- Conferir a credencial contra a API no login, e expiração.
- Servidor MCP (fatia 4); aqui só a regra que ele herda (SPEC-003-36).
- Mudar a regra do token do `gh` (PR #7).
- Credencial para spec usada por caminho ou URL, sem registro.
- Gravar credencial em arquivo quando não há chaveiro.
- Redirect 307/308 que leva DELETE a host não confirmado sem credencial
  (issue #10, item do `seguranca`): fica na issue #10.
- Demais itens da issue #10, salvo SPEC-003-35.

## Questões em aberto

**[PRECISA ESCLARECER] 1. Login por usuário e senha (Mealie).** O esquema do
Mealie é `oauth2` `password`: o login troca usuário e senha por um token num
corpo `application/x-www-form-urlencoded`, que a SPEC-002-32 recusa.
Opções: (A) só token colado; no Mealie, um token de API de longa duração
criado no próprio Mealie (o que o CI já faz). (B) A mais (A), `api login`
suporta o fluxo `password`: pede usuário e senha sem eco, envia ao
`tokenUrl` só na origem gravada e guarda o token recebido; o corpo form vale
só para isso. (C) Liberar corpo form em geral agora (antecipa parte da
fatia 6). **Recomendação: (A).** O token de sessão do Mealie expira, o que
pede renovação (fatia 8); o token de API não expira e cobre o fluxo da
fatia 4. (B) põe senha na extensão sem ganho para a v1.

**[PRECISA ESCLARECER] 2. Credencial depois de mudança de host.** Quando
`api refresh` ou substituição muda a origem, a credencial antiga: (A) é
apagada na mesma confirmação; (B) fica inerte, presa à origem antiga, até
novo login ou logout; o estado mostra a diferença. **Recomendação: (A).**
Menos segredo esquecido no chaveiro, e a pessoa precisa logar de novo de
qualquer jeito. Com (A), SPEC-003-22 passa a dizer "é apagada".

**[PRECISA ESCLARECER] 3. Parâmetro de credencial declarado na spec.** Se
a spec declara o header `Authorization` (ou o do `apiKey`) como parâmetro,
hoje ele vira flag (SPEC-002-22). Opções: (A) deixa de virar flag
(SPEC-003-36) e a fatia 4 o tira das tools, o que muda a SPEC-002-22;
(B) continua flag na CLI e só a fatia 4 o esconde. **Recomendação: (A).**
Uma regra só para CLI e MCP, como o briefing pede; o `-H` cobre o uso
manual. Aprovar (A) inclui ajustar a SPEC-002-22 ao implementar.

**[PRECISA ESCLARECER] 4. Variável e chaveiro ao mesmo tempo.** Opções:
(A) vale a variável (como `GH_TOKEN` no `gh`); (B) vale o chaveiro, e a
variável só sem chaveiro. **Recomendação: (A).** Permite trocar a
credencial por um comando sem mexer no chaveiro, e o estado diz qual vale.

**[PRECISA ESCLARECER] 5. Credencial por `http`.** A SPEC-001-25 aceita
endereço base `http://` com aviso, e o Mealie do CI é
`http://localhost:9000`. Opções: (A) envia por `http` com aviso a cada
chamada; (B) só `https` ou host de loopback (`localhost`, `127.0.0.0/8`,
`::1`); outro `http` é recusado no login; (C) como (B), mas outro `http`
é aceito no login com confirmação explícita, gravada com a credencial.
**Recomendação: (C).** Cobre o CI e um Mealie de casa por `http` sem
mandar segredo em texto claro por descuido. A decisão vira critério.

## Notas de estado

Rascunho do `produto` (2026-12-05). Não verificado:

- O `securitySchemes` do Mealie `v3.32.0`: o texto acima vem do padrão do
  FastAPI no Mealie (`oauth2` `password`, `tokenUrl` relativo) e do script
  do CI; não foi aberta a spec da `v3.32.0` (sem docker nesta etapa). Se a
  spec declarar o esquema de outra forma, revisar SPEC-003-12 e 37.
- Se o `-H Authorization` vence o token do `gh` hoje (ordem de headers no
  `go-gh`): não conferido; SPEC-003-24 e 25 fixam o resultado esperado.
- Comportamento do chaveiro em macOS e Windows.
