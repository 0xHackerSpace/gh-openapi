---
id: SPEC-016
titulo: Segurança com vários esquemas juntos (AND)
status: implementada
verificacao: automatizada
origem: issue
criado_em: 2026-12-29
atualizado_em: 2026-12-30
implementado_por:
  - internal/credential/credential.go
  - internal/credential/choose.go
  - internal/keystore/keystore.go
  - internal/keystore/resolve.go
  - internal/registry/registry.go
  - internal/oauth/ensure.go
  - internal/invoke/auth.go
  - internal/invoke/invoke.go
  - internal/mcpserver/server.go
  - cmd/auth.go
  - cmd/loginweb.go
  - cmd/api.go
  - cmd/call.go
  - cmd/generated.go
  - cmd/mcp.go
---

# SPEC-016 — Segurança com vários esquemas juntos (AND)

## Intenção

No OpenAPI, o `security` de uma operação (ou o global) é uma lista de
requisitos alternativos (OR); cada requisito é um conjunto de esquemas que
têm de ir **juntos** (AND). Exemplo comum: `apiKey` em `X-API-Key` **e**
`http` `bearer` em `Authorization`, no mesmo objeto. Hoje a extensão guarda
uma credencial só por API e envia uma credencial só por chamada (SPEC-003,
"Relação com o `-H` e com o token do `gh`"). Uma operação que exige dois
esquemas juntos nunca é atendida: sai com metade da autenticação e a API
recusa, com um 401 que não diz o que falta. Vale para todas as versões da
extensão e para Swagger 2.0 (convertido, SPEC-007). Issue #103.

A SPEC-003 deixou de fora, de propósito, "mais de uma credencial por API e
requisitos que exigem dois esquemas juntos". Esta spec cobre isso: uma
credencial por esquema, envio de todas as do requisito escolhido e
mensagem clara quando falta uma.

Alternativas descartadas:

- **Uma credencial com vários valores num item só, informados num login
  único.** Obriga a refazer tudo para trocar uma chave, e mistura login
  colado com login pelo navegador (SPEC-008) no mesmo passo.
- **Mandar a pessoa usar `-H` para o segundo esquema.** Não serve ao MCP
  (tool nunca recebe credencial, SPEC-004-14) e põe a chave no histórico do
  shell, que é o que a SPEC-003 quis evitar.
- **Arquivo de configuração com as chaves.** Já descartado pela SPEC-003.

Restrições que não mudam (`CLAUDE.md`, SPEC-003, SPEC-008): o segredo fica
no chaveiro do sistema e, sem chaveiro, vem de variável de ambiente; a
credencial só vai à origem presa no login; nunca é parâmetro de tool MCP;
nenhuma mensagem mostra valor de segredo.

## Comportamento esperado

**Uma credencial por esquema.** Uma API registrada pode ter, ao mesmo
tempo, uma credencial para cada esquema enviável da spec (os da SPEC-003,
"Esquema"), nos limites da decisão 5. Cada uma tem a própria fonte
(chaveiro, login pelo navegador ou variável), a própria origem presa e a própria confirmação de `http` fora
de loopback (SPEC-003-39). Todas as regras de envio da SPEC-003 e da
SPEC-008 continuam valendo para cada credencial, sem exceção.

**Login.** O login continua sendo de um esquema por vez:
`gh openapi api login <nome> [--scheme <esquema>]`, colado ou `--web`. A
escolha do esquema segue a SPEC-003-14 (o único enviável, a flag, ou a
pergunta no terminal). Para o segundo esquema, a pessoa faz outro login com
`--scheme`. Login de novo no mesmo esquema substitui só a credencial desse
esquema. A credencial de outro esquema já gravada fica quando os dois
esquemas aparecem juntos em algum requisito da spec; senão o login novo a
substitui, como hoje, e diz qual foi apagada (decisão 5). Ao terminar, se
algum requisito da spec (global ou de operação) cita o esquema gravado e
ainda falta credencial para outro esquema dele, o login diz quais esquemas
faltam e o comando para cada um, sem falhar.

**Variáveis de ambiente.** Além da variável da API da SPEC-003
(`GH_OPENAPI_TOKEN_<NOME>`), cada esquema tem uma variável própria, com
nome fixo derivado do nome da API e do nome do esquema:
`GH_OPENAPI_TOKEN__<NOME>__<ESQUEMA>` (dois `_` depois de `TOKEN`), com
`<NOME>` como na SPEC-003 e `<ESQUEMA>` em maiúsculas ASCII, todo
caractere fora de `A-Z0-9` trocado por `_` (decisão 2). Ex.: API `mealie`,
esquema `api-key` lê `GH_OPENAPI_TOKEN__MEALIE__API_KEY`. Como nome de API
começa com letra, essa variável nunca coincide com a da SPEC-003. Nomes de esquema podem ter maiúsculas, `.`, `-` e `_` (e
qualquer coisa no Swagger 2.0), então dois esquemas, ou dois pares (API,
esquema) de APIs registradas diferentes, podem cair na mesma variável.
Nesse caso a variável não é usada por nenhum deles: o esquema segue para a
fonte seguinte (abaixo), e um aviso no stderr da chamada e o estado dizem o
nome da variável e os pares que colidem. A variável da API
da SPEC-003 continua valendo para o primeiro esquema enviável, na ordem que
a SPEC-003 já usa (decisão 3). Para um mesmo esquema, a ordem é: variável
do esquema; variável da API (só para o primeiro esquema); chaveiro.
Credencial de variável nunca vai por `http` fora de loopback (SPEC-003-39).

**Escolha do requisito.** Para cada chamada, a extensão olha os requisitos
da operação (o `security` dela ou, sem ele, o global), na ordem declarada,
e usa o **primeiro completo**: aquele em que todo esquema tem credencial
que pode ir a esta requisição (origem presa igual, `https` ou loopback ou
`http` confirmado, renovação do login pelo navegador bem-sucedida). Conta
como atendido o esquema cujo header a pessoa já pôs na chamada com `-H` ou
`-p` (SPEC-003-24); nesse caso vai o valor da pessoa e a credencial da API
para aquele esquema não vai. Do requisito escolhido vão **todas** as
credenciais; de nenhum outro requisito vai nada.

Casos de borda:

- Requisito vazio (`{}`), que declara acesso anônimo, em qualquer posição
  da lista: só vale quando nenhum outro requisito está completo; aí a
  chamada sai sem credencial da API e sem erro. Com `[{}, {A}]` e
  credencial de A, vai A (como hoje).
- Requisito em que dois esquemas usam o mesmo header (ex.: dois esquemas
  em `Authorization`) nunca é completo, porque as duas credenciais não
  cabem num header.
- Requisito com esquema que a extensão não envia (`apiKey` em query ou
  cookie, `http` `basic`, `mutualTLS`): conta como completo quando os
  esquemas enviáveis dele têm credencial; elas vão, e um aviso no stderr
  (ou na tool) nomeia o esquema não enviado e diz que ele fica por conta
  da pessoa, na CLI com `-p` ou `-H` (decisão 4). É o que acontece hoje.
  No resultado da tool, o aviso só nomeia o esquema, sem `-p` nem `-H`,
  para não convidar o agente a pôr segredo em argumento de tool (decidido
  pelo Ian em 2026-12-30, PR #112).
- Spec sem `securitySchemes` e operação com `security: []` seguem a
  SPEC-003 (bearer em tudo; nada).

**Requisito incompleto.** Quando nenhum requisito está completo, nenhum é
`{}`, e algum tem parte das credenciais (ao menos uma credencial **da API**,
de login ou variável, iria, e ao menos um esquema falta), a chamada é
recusada antes do envio, com código diferente de zero na CLI e erro de
tool no MCP (decisão 1). A mensagem nomeia a API, os
esquemas que faltam em cada requisito considerado e, para cada um, o
comando de login, a variável do esquema e o `-H` de exemplo; nunca valores.
Quando nenhum requisito tem credencial da API, o comportamento de hoje não
muda: a chamada sai com o que a pessoa pôs em `-H` ou `-p`, sem credencial
da API, e vale a regra do token do `gh` (SPEC-003-26). `-H` sozinho nunca
torna um requisito parcial.

**Token do `gh`.** Uma API com qualquer credencial própria, de qualquer
esquema, nunca recebe o token do `gh` (SPEC-003-25 vale como está).

**Login pelo navegador.** `--web` grava a credencial do esquema escolhido,
como na SPEC-008, ao lado das credenciais de outros esquemas. Renovação
que falha num esquema do requisito escolhido faz a chamada inteira não
sair, com o erro da SPEC-008-27. Mais de um login `--web` na mesma API, em
esquemas diferentes, é permitido; dois no mesmo esquema seguem fora
(SPEC-008, fora de escopo).

**MCP.** O servidor escolhe o requisito e envia as credenciais pela mesma
regra da CLI, sem `-H`. Requisito incompleto vira resultado de erro da tool
com a mesma informação da CLI (esquemas que faltam e o comando de login);
o servidor segue no ar, e um login feito depois vale na chamada seguinte,
sem reiniciar (SPEC-004). Nenhuma tool ganha entrada de credencial.
_Emenda (issue #113, 2026-12-30): na tool, o resultado traz os esquemas que
faltam, o comando de login e a variável, sem o `-H` de exemplo da CLI, com a
frase de que a pessoa configura a credencial no terminal (SPEC-020-03) e a
nota de que a variável só vale ao reiniciar o servidor (SPEC-020-05).
(Autorizado pelo Ian em 2026-12-30, issue #113.)_

**Ajuda e `--dry-run`.** A linha de autenticação da ajuda de um comando
gerado nomeia todos os esquemas de cada requisito da operação, deixando
claro quais vão juntos e quais são alternativas. No `--dry-run`, cada
header de credencial aparece mascarado com a fonte dele (`login`, `env`,
`-H`, `-p`); requisito incompleto no `--dry-run` mostra a mesma mensagem e
termina como a chamada real terminaria. Parâmetro da spec no lugar do header
de qualquer esquema enviável não vira flag nem entrada de tool
(SPEC-003-36, agora para todos os esquemas).

**Estado.** `api status` mostra, por API, cada esquema enviável da spec com:
se há credencial, a fonte (chaveiro, navegador, variável do esquema ou
variável da API, com o nome), a origem presa e se ela difere da atual, e os
dados da SPEC-008-34 quando for login pelo navegador. Mostra também
credencial gravada de esquema que a spec não envia mais (como hoje). E
mostra os requisitos distintos da spec (o `security` global e os das
operações; o Mealie só declara por operação), cada um como completo ou com
os esquemas que faltam. Nunca valores.

**`api show`.** Hoje não mostra nada de autenticação. Passa a mostrar os
requisitos distintos da spec registrada (global e das operações), com os
esquemas que vão juntos agrupados, e quais esquemas a extensão não envia.
Só lê o
registro; não consulta chaveiro nem variáveis (o estado das credenciais é
do `api status`).

**Logout e remoção.** `api logout <nome>` apaga as credenciais de todos os
esquemas da API no chaveiro, de uma vez, e diz quais esquemas tinham
credencial; o aviso de variável definida cita todas as variáveis da API que
continuam valendo. `api remove` apaga todas. `api refresh` ou substituição
que muda a origem do endereço base apaga todas, na mesma confirmação, que
lista os esquemas afetados (SPEC-003-22). As garantias de gravação e
remoção da SPEC-008 (21, 42, 43, 44) valem para cada credencial e para o
conjunto: nenhum login nem logout termina com sucesso deixando parte de um
login no chaveiro.

**Compatibilidade.** A credencial gravada antes desta spec (colada ou pelo
navegador) continua valendo para o esquema em que foi gravada, sem novo
login, e autentica as mesmas operações que autenticava. Fazer login num
segundo esquema que vai junto dela num requisito não a apaga nem altera
(o caso sem AND segue a decisão 5). Gravação interrompida
deixa as credenciais anteriores inteiras. API com uma credencial só, num
esquema só, se comporta como hoje em todas as chamadas, mensagens e
códigos de saída, exceto quando a operação exige outro esquema junto (aí
vale "Requisito incompleto") e nas mensagens abaixo, que mudam também para
quem tem uma credencial só, como manda o plano aprovado pelo Ian
([`plan.md`](plan.md), seção 6):

- `api logout`: `Credential for <api> deleted from the keychain (scheme
  <s>).`, com o esquema no fim, e aviso de cada variável de esquema
  definida.
- Confirmação da mudança de origem (`api refresh`, `api add --force`): a
  frase de hoje mais `(scheme <s>)` no fim. Credencial ilegível, que não
  diz a origem, também passa por ela: `the base URL origin changes to
  <origem>: the unreadable login credentials for <api> will be deleted
  from the keychain` (ressalva 1 do `seguranca` no PR #112, não está no
  plano).
- Ajuda do comando gerado: a linha de hoje ganha a variável do esquema,
  `(or GH_OPENAPI_TOKEN__<NOME>__<ESQUEMA>)`, depois da variável da API;
  a de `api login` ganha a linha `Variables:`.
- `api status`: um bloco por esquema (`Scheme:`, `Credential:`,
  `Variable:`, `Pinned origin:`) e a lista `Requirements:`, no lugar do
  bloco único de hoje; as frases de cada campo ficam as de hoje.

## Critérios de aceitação

### Login e chaveiro

- **SPEC-016-01** — Numa API cuja spec tem um requisito `{A, B}`,
  `api login <nome> --scheme A` e depois `api login <nome> --scheme B`
  deixam as duas credenciais gravadas; `api status` mostra as duas.
- **SPEC-016-02** — Login de novo no esquema A substitui só a credencial de
  A; a de B não muda (emenda SPEC-003-06 e SPEC-008-22).
- **SPEC-016-40** — Login no esquema C, numa API com credencial gravada de
  um esquema que nunca aparece junto de C num requisito, substitui a
  anterior, como hoje, e diz qual foi apagada (decisão 5).
- **SPEC-016-03** — Login colado num esquema e `--web` em outro, na mesma
  API, convivem; cada um mantém a fonte e, no `--web`, a renovação.
- **SPEC-016-04** — Depois de gravar o esquema A, se algum requisito da
  spec cita A e outro esquema sem credencial, o login termina com código
  zero e diz os esquemas que faltam e o comando de login de cada um.
- **SPEC-016-05** — Cada credencial fica presa à origem do endereço base no
  momento do próprio login e guarda a própria confirmação de `http` fora
  de loopback.
- **SPEC-016-06** — Nenhum arquivo da extensão contém valor de credencial
  de nenhum esquema (SPEC-003-03).

### Variáveis de ambiente

- **SPEC-016-07** — Cada par (API, esquema) tem uma variável de nome fixo,
  documentado na ajuda de `api login` e citado em `api status`, derivado só
  do nome da API e do nome do esquema: `GH_OPENAPI_TOKEN__<NOME>__<ESQUEMA>`
  (decisão 2); API `mealie` com esquema `api-key` lê
  `GH_OPENAPI_TOKEN__MEALIE__API_KEY`.
- **SPEC-016-08** — Com a variável do esquema definida e sem chaveiro, as
  chamadas autenticam aquele esquema com as mesmas regras de origem e de
  `http` da SPEC-003.
- **SPEC-016-09** — Para um esquema, vale a variável do esquema; senão, só
  para o primeiro esquema enviável, a variável `GH_OPENAPI_TOKEN_<NOME>`;
  senão o chaveiro. `api status` diz qual vale e o que ficou ignorado.
- **SPEC-016-10** — Variável que dois pares (API, esquema) registrados
  leriam ao mesmo tempo não é usada por nenhum deles; o esquema segue para
  a fonte seguinte da ordem de SPEC-016-09, e um aviso no stderr da
  chamada e `api status` nomeiam a variável e os pares, sem valor. A
  variável de esquema nunca coincide com a variável de API da SPEC-003.
- **SPEC-016-11** — Variável definida vazia conta como ausente
  (SPEC-003-11).

### Escolha do requisito e envio

- **SPEC-016-12** — Operação com requisito `{A, B}` e credencial para A e
  B leva as duas na mesma requisição, cada uma no header do seu esquema.
- **SPEC-016-13** — Com requisitos `[{A, B}, {C}]`, A e B sem credencial
  completa e C com credencial, vai só C; com A, B e C completos, vão só A e
  B (primeiro completo na ordem declarada).
- **SPEC-016-14** — Nenhuma requisição leva credencial de requisito que não
  é o escolhido.
- **SPEC-016-15** — `-H` ou `-p` no header de um esquema conta esse esquema
  como atendido; vai o valor da pessoa, e a credencial da API daquele
  esquema não vai em lugar nenhum da requisição.
  _Emenda (issue #125, 2027-01-01): com um parâmetro de query ou path de
  mesmo nome, só `-p header:<nome>` (ou `-H`) conta como `-p` no header;
  `-p <nome>` vai ao outro parâmetro, e a credencial segue no header
  (SPEC-026-18, decisão 6). (Autorizado pelo Ian em 2027-01-01, issue #125.)_
  _Emenda (issue #131, 2027-01-02): o `-p` no header de um esquema deixa de
  valer para o `Authorization`, que é header ignorado e recusado no `-p`
  (SPEC-029, decisão 2); vale para os outros headers de esquema. O `-H`
  segue. (Autorizado pelo Ian em 2027-01-02, issue #131.)_
- **SPEC-016-16** — Requisito `{}`, em qualquer posição, só vale quando
  nenhum outro está completo: então a chamada sai sem credencial da API e
  sem erro. Com `[{}, {A}]` e credencial de A, vai A.
- **SPEC-016-41** — Com `{A, B}`, `-H` no header de A e nenhuma credencial
  da API, a chamada sai como hoje, só com o `-H`, sem erro.
- **SPEC-016-42** — Requisito que cita um esquema que a extensão não envia
  e um que ela envia, com credencial deste, conta como completo: vai a
  credencial, e um aviso no stderr (ou no resultado da tool) nomeia o
  esquema não enviado e diz que ele fica por conta da pessoa, com `-p` ou
  `-H` (decisão 4). No resultado da tool o aviso não contém `-p` nem `-H`
  (Ian, 2026-12-30).
- **SPEC-016-17** — Requisito com dois esquemas no mesmo header nunca é
  escolhido; se for o único com credencial, vale SPEC-016-18.
- **SPEC-016-18** — Sem requisito completo e com algum parcial, a chamada
  é recusada antes do envio, com código diferente de zero (decisão 1), e
  a mensagem nomeia a API, os esquemas que faltam e, para cada um, o comando de login, a variável do esquema e o `-H` de exemplo;
  nenhum valor de credencial.
- **SPEC-016-19** — Sem credencial de nenhum esquema, a chamada se comporta
  como hoje (sai sem credencial da API; token do `gh` pela SPEC-003-26).
- **SPEC-016-20** — Credencial de um esquema que não pode ir a esta
  requisição (outra origem, `http` fora de loopback sem confirmação,
  renovação recusada: 4xx do provedor, exceto 408 e 429, ou sem refresh
  token) conta como ausente para a escolha; 408, 429 e erro de rede fazem
  a chamada falhar (Ian, 2026-12-30); se isso deixa um
  requisito parcial, vale SPEC-016-18 e a mensagem diz o motivo daquele
  esquema.
- **SPEC-016-21** — API com credencial de qualquer esquema nunca envia o
  token do `gh` (SPEC-003-25).
- **SPEC-016-22** — Redirect numa requisição que levou credenciais só é
  seguido na mesma origem e leva todas elas; para outra origem não é
  seguido (SPEC-003-20, 21).
- **SPEC-016-23** — Swagger 2.0 com dois esquemas no mesmo item de
  `security` se comporta como OpenAPI 3 nos critérios 12 a 22.

### MCP

- **SPEC-016-24** — A tool de uma operação com requisito `{A, B}` envia as
  duas credenciais, pela mesma escolha da CLI.
- **SPEC-016-25** — Requisito incompleto na tool dá resultado de erro com
  os esquemas que faltam e o comando de login; o servidor segue no ar, e
  depois do login a chamada seguinte autentica sem reiniciar.
  _Emenda (issue #113, 2026-12-30): o resultado cita também a variável, sem
  o `-H` de exemplo, com a frase da SPEC-020-03 e a nota da SPEC-020-05
  (SPEC-020-01 a 05). (Autorizado pelo Ian em 2026-12-30, issue #113.)_
- **SPEC-016-26** — Nenhuma tool tem entrada para credencial de nenhum
  esquema, e parâmetro no lugar do header de qualquer esquema enviável não
  vira entrada (SPEC-004-14, SPEC-003-36).

### Ajuda e `--dry-run`

- **SPEC-016-27** — A ajuda de um comando gerado nomeia todos os esquemas
  de cada requisito da operação, com os que vão juntos agrupados e as
  alternativas separadas.
- **SPEC-016-28** — No `--dry-run`, cada header de credencial aparece com
  valor mascarado e a fonte própria; requisito incompleto mostra a
  mensagem de SPEC-016-18 e termina com código diferente de zero, como a
  chamada real.

### Estado, `api show`, logout e remoção

- **SPEC-016-29** — `api status` mostra, por esquema enviável: se há
  credencial, a fonte (com o nome da variável quando for o caso), a origem
  presa e se difere da atual, e os dados da SPEC-008-34 para login pelo
  navegador; mostra credencial gravada de esquema que a spec não envia
  mais; nunca valor nem parte dele.
- **SPEC-016-30** — `api status` mostra cada requisito distinto da spec
  (global e das operações, sem repetir) como completo ou com os esquemas
  que faltam; com o Mealie, que só declara `security` por operação, a
  lista não fica vazia.
- **SPEC-016-31** — `api show` mostra os mesmos requisitos distintos, com
  os esquemas de cada requisito agrupados e os não enviáveis marcados, sem
  consultar chaveiro nem variáveis.
- **SPEC-016-32** — `api logout <nome>` apaga as credenciais de todos os
  esquemas da API, diz quais esquemas tinham credencial e cita cada
  variável da API que continua definida; sem nenhuma credencial, termina
  sem erro (SPEC-003-30).
- **SPEC-016-33** — `api remove` e a mudança de origem por `api refresh` ou
  substituição apagam as credenciais de todos os esquemas; a confirmação
  da mudança de origem lista os esquemas afetados antes de gravar.
- **SPEC-016-34** — Login ou logout interrompido, ou com item que o
  chaveiro não apaga, deixa as credenciais anteriores inteiras ou nenhuma,
  e os restos seguem a SPEC-008-42 a 44; nenhum termina com sucesso
  deixando parte de uma credencial.

### Compatibilidade e sigilo

- **SPEC-016-35** — Credencial gravada por uma versão anterior (colada ou
  pelo navegador) autentica, sem novo login, as mesmas operações que
  autenticava, salvo as que exigem outro esquema junto.
- **SPEC-016-36** — Login de um segundo esquema, que aparece junto do
  anterior em algum requisito, numa API com credencial gravada por versão
  anterior mantém a anterior valendo.
- **SPEC-016-37** — Os testes das SPEC-003, 004 e 008 que não envolvem
  requisito com mais de um esquema passam sem mudança, e o e2e do Mealie
  (SPEC-003-37, 38) também.
- **SPEC-016-38** — Nenhuma saída, erro, aviso, ajuda, `--dry-run`,
  resultado de tool ou log mostra valor de credencial de nenhum esquema; um
  teste com valores sentinela em dois esquemas confere isso na CLI e no MCP.
- **SPEC-016-39** — Nenhuma dependência nova no `go.mod`.

## Fora de escopo

- Enviar `apiKey` em query ou cookie, `http` `basic` e `mutualTLS` (segue
  a SPEC-003-15).
- Logout de um esquema só (`api logout --scheme`); para trocar uma
  credencial, faz-se login de novo naquele esquema.
- Login de vários esquemas num comando só.
- Dois logins no mesmo esquema (ex.: dois recursos do Entra; SPEC-008).
- Escolher o requisito por flag ou parâmetro de tool.
- Credencial para spec usada por caminho ou URL, sem registro
  (SPEC-003-23).
- Garantir que um binário anterior ainda rodando (ex.: servidor MCP antigo)
  leia credenciais gravadas por esta versão; ver Notas.

## Emendas necessárias em outras specs

Ao aprovar, as notas de emenda entram nos critérios citados (sem reescrever
o texto aprovado):

- **SPEC-003**: parágrafo "Relação com o `-H` e com o token do `gh`" ("por
  chamada vale uma credencial só"); "Variável de ambiente"; critérios 06
  (substitui só o mesmo esquema), 08 a 11 (variável por esquema e ordem),
  14 (um esquema por login, repetível), 16 (envio pelo requisito
  escolhido, não por esquema citado), 22 (apaga todas), 24 (`-H` por
  esquema), 25, 27 e 28 (estado por esquema e requisitos), 29 a 31 (logout
  e remoção de todas), 34 (fonte por header), 36 (todos os esquemas
  enviáveis); fora de escopo ("mais de uma credencial por API e requisitos
  que exigem dois esquemas juntos" sai).
- **SPEC-008**: critérios 22 (substitui só o mesmo esquema), 23 e 27
  (renovação recusada derruba a chamada inteira), 30 (variável por
  esquema), 34 (estado por esquema), 35 (logout apaga todas); fora de
  escopo "mais de um login por API" (passa a valer por esquema).
- **SPEC-004**: parágrafo "Credencial" e critérios de credencial e de erro
  da tool (requisito incompleto vira erro da tool, não 401 da API).
- **SPEC-001**: SPEC-001-19 (campos de `api show` ganham os requisitos).
- **SPEC-002**: linha de autenticação da ajuda do comando gerado.
- **Guias em `docs/`** (README e pares `.pt-BR.md`): variáveis por esquema
  e login com `--scheme` repetido. Não é spec; fica para o `implementador`.

## Questões em aberto

Nenhuma. As cinco dúvidas do rascunho foram decididas pelo Ian em
2026-12-29, todas como o rascunho recomendava (abaixo).

## Decisões do dono

Decididas pelo Ian em 2026-12-29 e já refletidas no texto e nos critérios
acima. Mantidas as alternativas para registro.

**1. Requisito incompleto: (A), recusado antes do envio**, com a mensagem
de SPEC-016-18. Alternativas que estavam na mesa: (A) A chamada é recusada antes do envio, código diferente de
zero na CLI e erro de tool no MCP, com a mensagem de SPEC-016-18. (B) A
chamada sai com as credenciais que há (como hoje) e um aviso no stderr com
a mesma mensagem; a API decide. (C) Sai sem nenhuma credencial, com aviso.
(A) dá a "mensagem clara" da issue sem gastar uma chamada e sem mandar
segredo a uma requisição que vai falhar; muda o comportamento de quem hoje
recebe 401 nesse caso. (B) mantém o hoje, mas o erro útil fica escondido
atrás do 401.

**2. Nome da variável por esquema: (A),
`GH_OPENAPI_TOKEN__<NOME>__<ESQUEMA>`.** O nome da API
aceita `--` e hífen no fim (`^[a-z][a-z0-9-]*$`), e o nome do esquema é
livre; nenhum formato evita toda colisão, por isso SPEC-016-10 recusa as
ambíguas. Em todas as opções, `<NOME>` é como na SPEC-003 e `<ESQUEMA>`
vai em maiúsculas ASCII, com todo caractere fora de `A-Z0-9` trocado por
`_`. (A) `GH_OPENAPI_TOKEN__<NOME>__<ESQUEMA>` (dois `_` depois de
`TOKEN`): mantém o prefixo `GH_OPENAPI_TOKEN_` e nunca colide com a
variável de API da SPEC-003, porque nome de API começa com letra. (B)
`GH_OPENAPI_TOKEN_<NOME>__<ESQUEMA>`: um `_` a menos, mas colide com a
variável da API de nome com `--` (ex.: `a--b` e o par `a`/`b`). (C)
Prefixo novo, `GH_OPENAPI_SCHEME_<NOME>__<ESQUEMA>`: sem colisão, mas sai
do padrão `GH_OPENAPI_TOKEN_*`. Exemplo: API `mealie`, esquema `api-key`
lê `GH_OPENAPI_TOKEN__MEALIE__API_KEY`.

**3. Variável `GH_OPENAPI_TOKEN_<NOME>`: (A), continua valendo para o
primeiro esquema enviável.** (A) Continua valendo só para o primeiro esquema enviável
(o de hoje), abaixo da variável do esquema: nada quebra para quem a usa.
(B) Vale só quando a spec tem um esquema enviável; com mais, é ignorada e
o estado diz isso: mais explícita, mas quebra quem usa a variável numa
spec com vários esquemas.

**4. Requisito que cita um esquema que a extensão não envia (ex.:
`{bearer, api_key em query}`): (B), vai o que dá, com aviso.** (A) Nunca é completo; se for o
único com credencial, vale "requisito incompleto", e a mensagem diz que
aquele esquema a extensão não envia. (B) Conta como completo quando os
esquemas enviáveis dele têm credencial, e um aviso diz que o outro esquema
fica por conta da pessoa (`-p` ou `-H`): é o que acontece hoje, em que o
bearer vai. (A) é coerente, mas com a decisão 1 passaria a recusar
chamadas que hoje saem (a pessoa pode estar pondo a chave de query com
`-p`). Motivo da escolha: não quebrar o que hoje funciona.

**5. Login em outro esquema: (A), acumula só quando os dois esquemas vão
juntos num requisito; senão substitui.**
Hoje `api login --scheme B` apaga a credencial de A. Se tudo acumular, A
fica gravada e, numa spec `[{A}, {B}]`, A continua ganhando por vir
primeiro, sem a pessoa saber; e não há como apagar só A. (A) Acumula só
quando A e B aparecem juntos em algum requisito da spec; senão o login de
B substitui A, como hoje, e diz qual foi apagada. Specs sem AND não mudam
nada. (B) Sempre acumula, e entra `api logout <nome> --scheme <esquema>`
para apagar uma só; o login avisa quando já há credencial de outro esquema
e qual vence. (C) Sempre acumula, sem logout por esquema (só `api logout`
de tudo). Motivo da escolha: mantém os testes e o comportamento atuais em
spec sem AND.

Também decidido na aprovação: `api show` lista os requisitos da spec
(SPEC-016-31), e o estado das credenciais fica no `api status`
(SPEC-016-29, 30).

## Notas de estado

**Implementação (2026-12-30, `implementador`, issue #103).** Feita pelo
plano aprovado em 2026-12-30, com D1 a D3, a regra do conjunto ilegível e
as ressalvas 1 a 10 do `seguranca` (registradas no `plan.md`). Emendas
aplicadas nas SPEC-001-19, SPEC-002-22, SPEC-003 (parágrafos e critérios
citados acima, e o fora de escopo), SPEC-004 (parágrafo "Credencial", 22,
24, 25) e SPEC-008 (22, 23, 27, 30, 34, 35 e fora de escopo). Guias:
`docs/login-token`, `docs/login-navegador`, `docs/referencia` e
`docs/servidor-mcp`, em inglês e pt-BR.

Exercitado por testes automáticos (sempre `keyring.MockInit`, nunca o
chaveiro real; `GH_CONFIG_DIR` temporário; `httptest` e o provedor falso
`oauthtest` em loopback): `internal/credential/choose_test.go` (variável
por esquema, requisitos, `Together`, `Choose` com 12 a 20, 41, 42, D1, D2,
ressalvas 1 e 2), `internal/keystore/set_test.go` (v1/v2 lidos sem
regravar, v3, migração, interrupção em cada passo, leitura que falha,
ilegível, margem de 24.000 bytes no login v3 e teto cheio na renovação,
gen v3 em `#pending`, binário anterior simulado), `internal/keystore/
resolve_test.go` (ordem das fontes, vazia, sem chaveiro, órfã, colisão na
API e entre APIs, registro ilegível de outra API), `internal/oauth/
ensure_test.go` (conjunto, `ErrRefused`, `--scheme`),
`internal/invoke/and_test.go` (dois headers, `-H`, recusa sem envio, token
do `gh`, redirect, máscara da paginação) e `cmd/and_test.go` (login,
decisão 5, compatibilidade com v1, envio, `--dry-run`, colisão, ajuda,
`api show`, `api status`, logout, mudança de origem, `api remove`, Swagger
2.0, login pelo navegador junto de colado, MCP e varredura de sentinelas em
saídas e em `GH_CONFIG_DIR`). Os testes de antes passam sem mudança de
asserção, salvo `TestInputSemPular`, a trava de campos de `invoke.Input`,
que ganhou `Set` (como a SPEC-006 fez).

Não exercitado:

- O job `e2e` do CI (Mealie, SPEC-003-37, 38) e o chaveiro real de Linux,
  macOS e Windows com o conjunto (tamanho, número de itens).
- Um binário anterior de verdade diante do item v3: o teste só simula o
  que o código dele faz (apaga as gens de `#pending` e o principal).
- Nenhuma spec real com requisito AND (fixtures sintéticas
  `testdata/auth-and.yaml` e `testdata/swagger2-and.yaml`).
- O corte em 200 caracteres do erro do provedor na mensagem de renovação
  (ressalva 10) não tem teste próprio; o `spec.Line` e o `--scheme` têm.
- Pontos que ficaram para o Ian (no `plan.md`): o login sem AND sobre item
  ilegível substitui com aviso, e a margem de 8.000 bytes no login v3.
- Revisão do `seguranca` e do `especialista-openapi` sobre o PR (T17).

**Aprovação (2026-12-29).** Aprovada pelo Ian com as decisões 1 a 5 como
recomendado. As emendas listadas acima entram nas SPEC-001, 002, 003, 004
e 008 no plano ou na implementação; ainda não foram aplicadas.

Rascunho de 2026-12-29 (`produto`).

Lido: `CLAUDE.md`, `docs/specs/README.md`, o modelo, SPEC-003, SPEC-008
(inteiras), o parágrafo "Credencial" da SPEC-004, e o código de
`internal/credential/credential.go`, `internal/invoke/auth.go`,
`cmd/auth.go`, o formato dos itens em `internal/keystore/keystore.go`
(`Load`, `Delete`, `Effective`), `apiShow`/`printEntry` em `cmd/api.go` e a
regex de nome em `internal/registry`. Hoje `credential.Requires` conta um
requisito com dois esquemas como exigindo cada um, e `keystore.Effective`
devolve uma credencial só: confere com a issue.

Não verificado:

- O texto da issue #103 no GitHub (usei o resumo da delegação).
- SPEC-011 a 015: não existem neste worktree; podem tocar credencial ou
  `api status` e exigir emenda.
- Os critérios da SPEC-004 e da SPEC-002 citados nas emendas foram
  localizados por busca, não lidos inteiros.
- Se um binário anterior ainda rodando lê credenciais gravadas por esta
  versão (a SPEC-008 já registra limite parecido para `#pending`); fica
  fora de escopo, mas o plano deve dizer o que acontece.
- Chaveiro real em macOS e Windows (como nas SPEC-003 e 008); o número de
  itens no chaveiro cresce com o número de esquemas.
- Nenhuma spec real com requisito AND foi aberta; os exemplos são
  sintéticos.
- O `--dry-run` não renova o token do login pelo navegador (SPEC-008):
  com token vencido, ele não sabe se o requisito ficaria completo. O plano
  deve dizer como o `--dry-run` trata esse caso (SPEC-016-28).
- Testes atuais que fazem login em dois esquemas seguidos
  (`cmd/auth_test.go`, `TestDryRunMascara`; `cmd/swagger2_test.go`) foram
  só localizados; não conferi se algum espera a substituição. Com a
  decisão 5, não deveriam mudar.
