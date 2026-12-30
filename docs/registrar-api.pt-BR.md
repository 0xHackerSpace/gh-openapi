# Registrar uma API

[English](registrar-api.md) · **Português**

Registre uma API uma vez e use o nome no lugar da spec (arquivo ou URL).

```bash
gh openapi api add mealie https://mealie.exemplo/openapi.json   # mostra o que ficou valendo
gh openapi list mealie
gh openapi api list
gh openapi api show mealie
gh openapi api refresh mealie     # relê a origem
gh openapi api remove mealie
```

- O registro guarda uma cópia da spec e o endereço base das chamadas, fixados
  no momento do registro, em `<config do gh>/openapi/apis/` (respeita
  `GH_CONFIG_DIR`). Nunca guarda credencial: ela fica no chaveiro (veja
  [Login com token](login-token.pt-BR.md)).
- `api refresh` mostra o que mudou antes de gravar. Mudança de esquema, host
  ou porta do endereço base pede confirmação (`--yes` pula) e apaga a
  credencial. `api add --force` sobrescreve um registro existente.
- Endereço base: o `--server` informado (URL `http` ou `https` absoluta, sem
  usuário, senha, query nem fragmento); senão o primeiro `servers` absoluto
  da spec; senão o derivado da URL de origem. Item que não serve para a chamada
  (esquema que não é `http` nem `https`, caminho relativo sem `/` inicial,
  query ou fragmento) é pulado; se nenhum servir, o `api add` pede `--server`,
  e o `api refresh` falha até a API ser registrada de novo com
  `api add --force --server`. O `servers` de uma operação ou
  de um caminho não o muda: só vale nas chamadas dessa operação, na mesma
  origem (veja [Comandos gerados](comandos-gerados.pt-BR.md)).
- Item e variáveis de `servers`: `--server-item N` escolhe o item `N` (a
  partir de 1, como o `show` numera) do `servers` da raiz, e
  `--server-var nome=valor` (repetível) dá valor a uma variável, conferido
  contra o `enum` (comparação exata). O resultado é o endereço base, e a
  escolha faz parte do registro: `api add` e `api show` mostram o item e os
  valores, as chamadas e o servidor MCP os usam sem as flags, e o
  `api refresh` os reaplica (se o item, a variável ou o valor do `enum` deixou
  de existir, ele falha e mantém o registro; escolha de novo com
  `api add --force`). Valor fora do `enum` é recusado, com o nome da variável
  e os valores aceitos; o item seguinte nunca é tentado no lugar. `--server`
  não combina com elas.

  ```bash
  gh openapi api add acme-eu ./acme.yaml --server-var region=eu
  gh openapi api add acme-us ./acme.yaml --server-var region=us
  ```
- Um nome registrado vence um arquivo de mesmo nome (`./nome` usa o arquivo).
- `mcp` é comando da extensão e não pode ser nome de API registrada.
- Referências `$ref` externas só são seguidas dentro da origem da spec.

Detalhes abaixo; veja também a [SPEC-001](specs/SPEC-001-registrar-api/spec.md).

## Detalhes

**Registro por nome:** registre a API uma vez e use o nome no lugar da spec.
O registro guarda uma cópia da spec e o endereço base das chamadas, fixados
no momento do registro, em `<config do gh>/openapi/apis/` (respeita
`GH_CONFIG_DIR`). Nunca guarda credencial: ela fica no chaveiro do sistema
(veja **Login** abaixo).

```bash
gh openapi api add mealie https://mealie.exemplo/openapi.json   # mostra o que ficou valendo
gh openapi list mealie
gh openapi call mealie get_app_info_api_app_about_get --dry-run
gh openapi api list | api show mealie | api remove mealie
gh openapi api refresh mealie        # relê a origem; mudança de esquema, host ou porta da base pede confirmação (--yes)
```
