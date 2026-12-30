# Login pelo navegador (OAuth2, Entra ID)

[English](login-navegador.md) · **Português**

Para APIs sem token de longa duração: `api login --web` abre o navegador,
recebe o token do provedor e o renova sozinho. Fluxo authorization code com
PKCE (`S256`), retorno em `http://127.0.0.1:<porta>/callback`. Só cliente
público: o `client_id` é obrigatório e não existe `client_secret`.

```bash
gh openapi api login graph --web --client-id <id>
gh openapi api login graph --web --client-id <id> \
  --issuer https://login.microsoftonline.com/<tenant>/v2.0 --scope https://graph.microsoft.com/User.Read
gh openapi api login graph --web --client-id <id> \
  --auth-url https://provedor/authorize --token-url https://provedor/token --scope api
```

- Endereços do provedor, nesta ordem: flags (`--issuer`, ou `--auth-url` e
  `--token-url`); fluxo `authorizationCode` do esquema `oauth2`;
  `openIdConnectUrl`.
- Antes de abrir o navegador, o login mostra as origens e os escopos e pede
  confirmação para endereços fora da origem da API.
- Renovação automática antes de cada chamada; se falhar, refaça o login.
- Exige chaveiro. Sem ele, use `GH_OPENAPI_TOKEN_<NOME>` com um token colado.
- Máquina remota: encaminhe a porta do receptor com `ssh -L`.
- Navegador: `GH_BROWSER`, `browser` do `gh config`, `BROWSER`, senão
  `xdg-open`/`open`/`rundll32`.

Entra ID: crie uma App Registration de cliente público, plataforma **Mobile
and desktop applications**, URI `http://127.0.0.1/callback`. Spec de exemplo:
`testdata/entra-graph-me.yaml` (troque `<TENANT_ID>`). Passo a passo no
**Detalhes** abaixo; regras na
[SPEC-008](specs/SPEC-008-login-navegador/spec.md).

## Detalhes

**Login pelo navegador (OAuth2, Entra ID):** para APIs sem token de longa
duração, `api login --web` abre o navegador, recebe o token do provedor e o
renova sozinho. Fluxo authorization code com PKCE (`S256`), retorno para um
receptor temporário em `http://127.0.0.1:<porta>/callback` (só aceita
conexão do próprio computador e o `state` deste login; espera até 5 minutos
ou Ctrl+C). Só cliente público: o `client_id` é obrigatório e não existe
`client_secret` em flag, pergunta nem variável.

```bash
gh openapi api login graph --web --client-id <id>          # endereços e escopos da spec
gh openapi api login graph --web --client-id <id> \
  --issuer https://login.microsoftonline.com/<tenant>/v2.0 --scope https://graph.microsoft.com/User.Read
gh openapi api login graph --web --client-id <id> \
  --auth-url https://provedor/authorize --token-url https://provedor/token --scope api
```

- **Endereços do provedor**, nesta ordem: as flags (`--issuer`, cuja
  descoberta OIDC dá os endereços; ou `--auth-url` e `--token-url` juntos);
  o fluxo `authorizationCode` do esquema `oauth2` (`--scheme` escolhe;
  Swagger 2.0 `accessCode` vale); o `openIdConnectUrl` de um esquema
  `openIdConnect`. Endereço relativo é resolvido contra o endereço base. Na
  descoberta, o `issuer` do documento tem de ser igual ao pedido (no Entra,
  use o GUID do tenant; `common` e `organizations` não passam). Só `https`,
  ou `http` em loopback.
- **Confirmação:** antes de abrir o navegador, o login mostra as origens da
  API e dos endereços de autorização e de token, o `client_id` e os escopos.
  Endereços vindos da spec e fora da origem da API (quem os controla recebe o
  código e o token de renovação) pedem confirmação no terminal; sem
  terminal, dê os endereços por flag.
- **Escopos:** `--scope` (repetível); sem ele, os do fluxo da spec; sem
  nenhum, o login é recusado. `offline_access` entra quando a descoberta o
  lista em `scopes_supported` (sem descoberta, peça com `--scope` se o
  provedor exigir para devolver o token de renovação).
- **Renovação:** antes de cada chamada (CLI e tools MCP), o token que venceu
  ou vence em até 60 s é renovado no endereço de token gravado no login
  (um `api refresh` que mude os endereços na spec não muda isso), e o par
  novo é gravado. Nunca no `--dry-run`. Sem validade informada pelo
  provedor, o token é usado até a API recusar. Se a renovação falhar, a
  chamada não sai e o erro manda refazer `gh openapi api login --web
  <nome>`; nenhum outro comando abre o navegador. CLI e servidor MCP
  renovando ao mesmo tempo não se atrapalham (trava em
  `<config do gh>/openapi/locks/`, arquivo vazio).
- **Envio:** as mesmas regras do token colado (origem presa, `security`,
  `https` ou loopback, redirect). Com `--issuer`, `--auth-url` ou
  `--token-url`, o esquema tem de ir em `Authorization: Bearer`: `apiKey` é
  recusado. A variável `GH_OPENAPI_TOKEN__<NOME>__<ESQUEMA>` (ou, no primeiro
  esquema enviável, `GH_OPENAPI_TOKEN_<NOME>`) vale sobre o login, sem
  renovação. O login pelo navegador convive com um token colado de outro
  esquema que vai junto dele; só renova o login do requisito que a chamada
  usa, e a renovação que o provedor recusa (4xx que não seja 408 nem 429,
  ou sem refresh token) deixa a chamada usar outro requisito completo, com
  aviso; 408, 429 e erro de rede fazem a chamada falhar
  ([login com token](login-token.pt-BR.md#esquemas-que-vão-juntos)).
- **Chaveiro:** obrigatório (sem ele, `--web` é recusado; use a variável com
  um token colado). A credencial é dividida em vários itens do chaveiro
  (`gh-openapi`, usuários `<api>` e `<api>#...`), para caber nos limites do
  Windows e do macOS; teto de 32.000 bytes. `api status` mostra o
  `client_id`, as origens, os escopos concedidos, a validade, se há token de
  renovação e se a última renovação foi recusada; nunca valores. `api
  logout` e `api remove` apagam tudo; os tokens seguem válidos no provedor
  até vencer (não há revogação). Se o chaveiro não apagar algum item, login e
  logout terminam com erro que diz qual login vale, os itens que sobraram e o
  que fazer; `api remove` mostra isso como aviso. O login, a renovação ou o
  logout seguinte tenta apagá-los de novo, mas um login novo é recusado
  enquanto houver restos antigos.
- **Máquina remota:** a porta do receptor aparece no `redirect_uri` da URL
  impressa no stderr; encaminhe-a (`ssh -L <porta>:127.0.0.1:<porta>
  <máquina>`) e abra a URL no navegador local.
- **Navegador:** `GH_BROWSER`, a chave `browser` do `gh config`, `BROWSER`,
  senão `xdg-open`/`open`/`rundll32` (lançador dividido por espaço, sem
  aspas). Se não abrir, a URL está no stderr.

**Entra ID:** crie uma App Registration de cliente público (Entra admin
center, App registrations > New registration, só contas deste diretório).
Em Authentication > Add a platform > **Mobile and desktop applications**,
URI `http://127.0.0.1/callback` (o Entra ignora a porta de loopback; se o
portal recusar, adicione em `replyUrlsWithType` do Manifest com `"type":
"InstalledClient"`). Não use as plataformas Web (exigiria `client_secret`)
nem SPA. Em API permissions, a delegada que a API pede (ex.: Graph
`User.Read`). O `client_id` é o *Application (client) ID*. Exemplo de spec
local: `testdata/entra-graph-me.yaml` (troque `<TENANT_ID>`).
