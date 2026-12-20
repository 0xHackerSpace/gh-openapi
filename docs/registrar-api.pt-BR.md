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
- Endereço base: o `--server` informado; senão o primeiro `servers` absoluto
  da spec; senão o derivado da URL de origem.
- Um nome registrado vence um arquivo de mesmo nome (`./nome` usa o arquivo).
- `mcp` é comando da extensão e não pode ser nome de API registrada.
- Referências `$ref` externas só são seguidas dentro da origem da spec.

Veja o [README](../README.pt-BR.md) e a [SPEC-001](specs/SPEC-001-registrar-api/spec.md).
