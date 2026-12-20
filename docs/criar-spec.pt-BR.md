# Criar uma spec

[English](criar-spec.md) · **Português**

`gh openapi init` grava um template mínimo e válido de OpenAPI 3.1, para
descrever a sua própria API ou testar a extensão sem uma API real.

```bash
gh openapi init                                   # grava ./openapi.yaml
gh openapi init api/spec.yaml --title "Pedidos" --server https://pedidos.exemplo.com
gh openapi list ./openapi.yaml                    # já funciona
gh openapi api add pedidos ./openapi.yaml         # registre, quando quiser
```

- Arquivo padrão: `openapi.yaml`; só YAML. A pasta do arquivo precisa existir.
- `--title` (padrão `My API`) e `--server` (padrão `https://api.example.com`,
  URL http(s) absoluta sem credencial, a mesma regra do `api add --server`). O
  título é escapado pela biblioteca de YAML, então aspas e dois-pontos são
  seguros.
- Um arquivo existente nunca é sobrescrito; o comando falha com erro, a menos
  que você passe `--force`. A escrita é atômica, com permissão 0644.
- O `init` não registra a API: só grava o arquivo e imprime o próximo passo.
  `init` não pode ser o nome de uma API registrada nova.
- O template tem `info` (título, versão `0.1.0`), `servers` e uma operação:
  `GET /items` (`listItems`), que responde 200 `ok`.

Veja o [README](../README.pt-BR.md) e a [SPEC-009](specs/SPEC-009-init/spec.md).
