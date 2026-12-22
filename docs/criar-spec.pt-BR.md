# Criar uma spec

[English](criar-spec.md) · **Português**

`gh openapi init` grava um template mínimo e válido de OpenAPI 3.1, para
descrever a sua própria API ou testar a extensão sem uma API real.

```bash
gh openapi init                                   # grava ./openapi.yaml
gh openapi init api/spec.yaml --title "Pedidos" --server https://pedidos.exemplo.com
gh openapi init --component Pet --component Owner  # Pet e Owner no lugar de Item
gh openapi list ./openapi.yaml                    # já funciona
gh openapi api add pedidos ./openapi.yaml         # registre, quando quiser
```

- Arquivo padrão: `openapi.yaml`; só YAML. A pasta do arquivo precisa existir.
- `--title` (padrão `My API`) e `--server` (padrão `https://api.example.com`,
  URL http(s) absoluta sem credencial, query nem fragmento, a mesma regra do
  `api add --server`). O título é escapado pela biblioteca de YAML, então
  aspas e dois-pontos são seguros.
- Um arquivo existente nunca é sobrescrito; o comando falha com erro, a menos
  que você passe `--force`. A escrita é atômica, com permissão 0644.
- O `init` não registra a API: só grava o arquivo e imprime o próximo passo.
  `init` não pode ser o nome de uma API registrada nova.
- O template tem `info` (título, versão `0.1.0`), `servers`, um schema de
  exemplo em `components.schemas` e duas operações sobre ele. Por padrão o
  schema é `Item` (`id` inteiro somente leitura, `name` string obrigatório,
  `price` número com `minimum: 0`), com `GET /items` (`listItems`, 200 com um
  array de `$ref: '#/components/schemas/Item'`) e `POST /items` (`createItem`,
  corpo obrigatório `$ref` Item, 201).
- `--component NOME` substitui o `Item`; repita para vários
  (`--component Pet --component Owner`). Cada nome ganha o schema, `GET
  /<nome>s` (`list<Nome>s`) e `POST /<nome>s` (`create<Nome>`). `NOME` casa com
  `^[A-Za-z][A-Za-z0-9]*$`; a primeira letra vira maiúscula no schema e o path
  fica em minúsculas. O plural só acrescenta `s`. Nome inválido ou repetido é
  erro.

Detalhes abaixo; veja também a [SPEC-009](specs/SPEC-009-init/spec.md).

## Detalhes

**Começar uma spec:** `gh openapi init [ARQUIVO] [--title TEXTO] [--server URL] [--force]`
grava um template mínimo e válido de OpenAPI 3.1 (padrão `openapi.yaml`; nunca
sobrescreve sem `--force`; não registra a API). Depois,
`gh openapi list ./openapi.yaml`. Veja [Criar uma spec](criar-spec.pt-BR.md).
