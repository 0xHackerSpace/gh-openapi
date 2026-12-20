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

Veja o [README](../README.pt-BR.md) (regras do token do `gh` por host) e a
[SPEC-003](specs/SPEC-003-login-chaveiro/spec.md).
