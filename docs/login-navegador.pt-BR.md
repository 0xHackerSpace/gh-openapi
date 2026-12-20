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
[README](../README.pt-BR.md); regras na
[SPEC-008](specs/SPEC-008-login-navegador/spec.md).
