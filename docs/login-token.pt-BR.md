# Login com token

[English](login-token.md) · **Português**

Cada API registrada pode ter uma credencial própria, guardada no chaveiro do
sistema (nunca em arquivo).

```bash
gh openapi api login mealie                          # pede o token sem eco
printf '%s' "$TOKEN" | gh openapi api login mealie   # scripts e CI
gh openapi api login minha-api --scheme chaveApi     # spec com mais de um esquema
gh openapi api status [mealie]                       # de onde vem; nunca o valor
gh openapi api logout mealie
```

- O token nunca vai por flag nem argumento.
- A forma de envio vem dos `securitySchemes` da spec: `http bearer`, `oauth2`
  e `openIdConnect` vão em `Authorization: Bearer`; `apiKey` em header vai no
  header declarado, com o valor puro. Recusados: `apiKey` em query ou cookie,
  `http basic`, `mutualTLS`.
- A credencial fica presa à origem (esquema, host e porta) do endereço base e
  só vai para essa origem. Por `http`, só para loopback.
- Sem chaveiro (container, CI), use `GH_OPENAPI_TOKEN_<NOME>`, com o nome em
  maiúsculas e `-` trocado por `_` (`mealie-casa` lê
  `GH_OPENAPI_TOKEN_MEALIE_CASA`).
- Por esquema, vence o `-H` com o header do esquema; depois a da API
  (variável, senão chaveiro); depois, sem nenhuma credencial da API, o token
  do `gh`. Uma API com credencial própria nunca recebe o token do `gh`.
  Esquemas que vão juntos: um login por esquema (abaixo).
- No `--dry-run` o header de credencial aparece mascarado, com a fonte.

Detalhes abaixo (regras do token do `gh` por host); veja também a
[SPEC-003](specs/SPEC-003-login-chaveiro/spec.md) e a
[SPEC-016](specs/SPEC-016-seguranca-and/spec.md).

## Esquemas que vão juntos

O `security` de uma operação é uma lista de alternativas; cada item lista
esquemas que têm de ir **juntos** (por exemplo um `apiKey` em `X-API-Key` e um
`bearer`). A extensão guarda uma credencial por esquema e envia todas as do
primeiro item completo:

```bash
gh openapi api login minha-api --scheme api-key   # primeiro esquema
gh openapi api login minha-api --scheme bearer    # segundo esquema; o primeiro fica
gh openapi api status minha-api                   # um bloco por esquema e cada requisito: completo ou faltando
gh openapi api show minha-api                     # os requisitos da spec, sem ler o chaveiro
```

- Login em outro esquema mantém a credencial que já existe só quando os dois
  esquemas aparecem juntos em algum requisito da spec; senão a substitui, como
  antes, e diz qual foi apagada. Login de novo no mesmo esquema substitui só
  ela.
- Depois do login, ele diz quais esquemas ainda faltam nos requisitos daquele
  esquema, com o comando e a variável de cada um.
- Variáveis: cada esquema lê `GH_OPENAPI_TOKEN__<NOME>__<ESQUEMA>` (dois `_`
  depois de `TOKEN`; o esquema em maiúsculas, todo caractere fora de `A-Z0-9`
  vira `_`: API `mealie`, esquema `api-key` lê
  `GH_OPENAPI_TOKEN__MEALIE__API_KEY`). Para um esquema, a ordem é: a
  variável dele; `GH_OPENAPI_TOKEN_<NOME>` (só no primeiro esquema enviável);
  o chaveiro. Variável que dois pares (API, esquema) leriam não é usada por
  nenhum, com aviso no stderr e no `api status`.
- Cada chamada usa o primeiro item do `security` em que todos os esquemas têm
  credencial que pode ir a esta requisição (origem presa, `https` ou
  loopback); o header que você dá com `-H` ou `-p` conta para o esquema dele.
  Item vazio (`{}`) só vale quando nenhum outro está completo.
- Quando nenhum item está completo e algum tem parte das credenciais, a
  chamada é recusada antes do envio (código diferente de zero; erro da tool no
  MCP), com os esquemas que faltam, o comando de login e a variável; nunca
  valores. O `-H` de exemplo é só da CLI; no MCP, a variável só vale depois
  de reiniciar o servidor. Esquema que a extensão não envia (`apiKey` em query,
  `http basic`) fica por sua conta, com aviso: na CLI, dê com `-p` ou `-H`;
  no MCP o aviso só nomeia o esquema.
- `api logout` apaga as credenciais de todos os esquemas de uma vez.

## Detalhes

**Login:** cada API registrada pode ter uma credencial própria, informada
uma vez e guardada no chaveiro do sistema (nunca em arquivo):

```bash
gh openapi api login mealie                      # pede o token sem eco no terminal
printf '%s' "$TOKEN" | gh openapi api login mealie   # scripts e CI: pela entrada padrão
gh openapi api login minha-api --scheme chaveApi # spec com mais de um esquema
gh openapi api status [mealie]                   # de onde vem, esquema e origem; nunca o valor
gh openapi api logout mealie                     # apaga do chaveiro
```

O token nunca vai por flag nem argumento. A forma de envio vem dos
`securitySchemes` da spec: `http` `bearer`, `oauth2` e `openIdConnect` vão em
`Authorization: Bearer <token>` (com um token já obtido, como um token de API
criado no próprio Mealie; ou pelo navegador, abaixo); `apiKey` em header vai no header declarado,
com o valor puro: se o header for `Authorization` com prefixo (NetBox
`Token <t>`, Jellyfin), cole o valor já com o prefixo no login.
Spec sem `securitySchemes` usa `bearer`. Os demais esquemas (`apiKey` em query
ou cookie, `http` `basic`, `mutualTLS`) são recusados no login.

A credencial fica presa à **origem** (esquema, host e porta) do endereço base
no momento do login e só vai em requisição para essa origem exata, nas
operações cujo `security` cita o esquema (`security: []` sai sem). `--server`
de outra origem sai sem ela, com aviso no stderr; operação ou caminho com
`servers` em outra origem é recusado antes do envio, e a credencial não vai
para lá; redirect para outra origem
ou de `https` para `http` não é seguido. Sem a credencial, só `GET` e `HEAD`
seguem redirect para outra origem: escrita e `DELETE` nunca são repetidos lá,
o corpo não é enviado e dos headers passados por `-H` ou `-p` só o `Accept` vai junto. De `http` para
`https` no mesmo host também é outra origem: registre o endereço `https`. Por `http`, só vai a `localhost`,
`127.0.0.0/8` ou `::1`; para outro host `http`, o login pede confirmação
explícita. `api refresh` ou `api add --force` que mudam a origem apagam a
credencial, depois de confirmar (`--yes`); `api remove` também apaga.

Sem chaveiro (container, CI, Linux sem serviço de segredos), use a variável
`GH_OPENAPI_TOKEN_<NOME>`, com o nome em maiúsculas e `-` trocado por `_`
(`mealie-casa` lê `GH_OPENAPI_TOKEN_MEALIE_CASA`). Ela vale sobre o
chaveiro, presa à origem atual do registro, para o primeiro esquema
enviável (o do `security` global primeiro, depois por nome; `api status`
mostra qual), abaixo da variável do próprio esquema, e nunca vai por `http`
fora de loopback. Para cada esquema, a ordem é: o `-H` com o header do
esquema; a variável do esquema; esta variável (só o primeiro esquema); o
chaveiro. A chamada envia todas as credenciais do primeiro requisito de
`security` completo ([esquemas que vão juntos](#esquemas-que-vão-juntos));
sem nenhuma credencial da API, o token do `gh`. Uma API com credencial
própria nunca recebe o token do `gh`. `call` com spec por caminho ou URL nunca usa credencial de
login nem a variável.

Um parâmetro de header chamado `Authorization` na spec é ignorado, como manda
a OpenAPI: sem flag, sem `-p` (recusado também no `call`) e sem propriedade
na tool MCP; a credencial vem do login, da variável ou de `-H`, e o `--help`
e o `show` dizem isso. Um parâmetro da spec no lugar de outra credencial (o
header de um `apiKey`) não vira flag do comando gerado nem aceita `-p` nele.
Um parâmetro de query ou path com o mesmo nome (também com outra caixa) tem
flag e `-p` próprios, e o valor dele nunca vai ao header. No `call`, `-p`
com o header do `apiKey` continua aceito; nesse caso a credencial do login
não é anexada. Quando há um
parâmetro de query ou path com o mesmo nome, `-p nome=valor` vai a esse
parâmetro e o login segue no header; `-p header:<nome>=valor` troca a
credencial do `apiKey` pelo valor (com `Authorization`, é recusado). No `--dry-run` o header de
credencial aparece mascarado, com a fonte: `Authorization: *** (login)`
(`env`, `-H`, `gh`).

**Token do `gh`:** sem credencial própria da API, o token do `gh` só é
enviado por `https`:

- o login de `github.com` vai só para `github.com`, `api.github.com`,
  `uploads.github.com` e `codeload.github.com`, inclusive em redirect `https`
  entre eles (ex.: tarball e zipball); qualquer outro `*.github.com` fica sem
  token;
- outro host que o `gh` conhece (configurado no `gh` ou em `GH_HOST`, como um
  GitHub Enterprise, `*.ghe.com` ou `github.localhost`) recebe o próprio token
  só no host exato, sem subdomínio; um `api_host` diferente do host fica sem
  token, e a porta não é conferida;
- `http` e qualquer outro host nunca recebem o token, mesmo com
  `GH_ENTERPRISE_TOKEN` no ambiente. Um redirect que levaria o token para eles
  não é seguido: o `call` falha com o destino. `--dry-run` mostra só
  `Authorization: *** (gh)`;
- a chamada com `Authorization` seu (`-H` ou `-p`) nunca leva o token do `gh`,
  nem depois de um redirect que retira o seu header.

Para qualquer outra API sem login nem variável, a requisição vai sem
credencial; use `-H "Authorization: ..."`, que é enviado como informado.
