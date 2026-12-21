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
- Por chamada vale uma credencial só: `-H` com o header do esquema; a da API
  (variável, senão chaveiro); o token do `gh`. Uma API com credencial própria
  nunca recebe o token do `gh`.
- No `--dry-run` o header de credencial aparece mascarado, com a fonte.

Detalhes abaixo (regras do token do `gh` por host); veja também a
[SPEC-003](specs/SPEC-003-login-chaveiro/spec.md).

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
chaveiro, presa à origem atual do registro, com o primeiro esquema enviável
(o do `security` global primeiro, depois por nome; `api status` mostra qual),
e nunca vai por `http` fora de loopback. Por chamada vale uma credencial só,
nesta ordem: o `-H` com o mesmo header do esquema; a da API (variável, senão
chaveiro); o token do `gh`. Uma API com credencial própria nunca recebe o
token do `gh`. `call` com spec por caminho ou URL nunca usa credencial de
login nem a variável.

Um parâmetro da spec no lugar da credencial (o header `Authorization`, ou o
header de um `apiKey`) não vira flag do comando gerado nem aceita `-p`: a
credencial vem do login, da variável ou de `-H`. No `call`, `-p` com esse
header continua aceito; nesse caso a credencial do login não é anexada. No `--dry-run` o header de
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
