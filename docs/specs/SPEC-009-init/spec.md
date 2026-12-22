---
id: SPEC-009
titulo: Comando init, template mínimo de OpenAPI 3.1
status: implementada
verificacao: automatizada
origem: issue
criado_em: 2026-12-20
atualizado_em: 2026-12-20
implementado_por:
  - cmd/init.go
  - cmd/cmd.go
  - internal/registry/registry.go
  - cmd/init_test.go
---

# SPEC-009 — Comando init, template mínimo de OpenAPI 3.1

Issue de origem: 0xHackerSpace/gh-openapi#33.

## Intenção

Hoje não há como começar uma especificação do zero pela extensão. Quem quer
descrever a própria API, ou testar a extensão sem uma API real, monta o YAML
à mão e precisa saber de cabeça quais campos o `gh openapi` exige. O comando
`gh openapi init` grava um template mínimo e válido de OpenAPI 3.1, com o qual
`gh openapi list ./openapi.yaml` já funciona.

Alternativas descartadas: gerar a spec a partir de tráfego, de código ou de
outra API (fora de escopo da issue); registrar a API em seguida (fica para a
pessoa, que escolhe o nome).

## Decisões

1. O arquivo padrão é `openapi.yaml` e o formato é só YAML (sem `--json`).
2. Flags de preenchimento: `--title` (padrão `My API`) e `--server` (padrão
   `https://api.example.com`).
3. Arquivo existente não é sobrescrito; a recusa é um erro claro, a menos que
   se passe `--force`.
4. O comando não registra a API: só grava o arquivo e imprime o próximo passo.
5. `--server` segue a regra de servers do registro (URL http(s) absoluta, sem
   credencial embutida).
6. O título vai para o YAML com escaping correto, gerado pela biblioteca de
   YAML, nunca por concatenação de texto.
7. `init` passa a ser nome reservado para APIs novas, como `mcp` (um registro
   antigo com esse nome segue em `list`, `show`, `call` e `api`, mas perde os
   comandos gerados).
8. O template traz um schema de exemplo em `components.schemas`, para mostrar
   `$ref`. O padrão é `Item`: objeto com `id` (integer, `readOnly`), `name`
   (string, obrigatório) e `price` (number, `minimum: 0`). `GET /items`
   (`listItems`) responde 200 com array de `$ref` Item; `POST /items`
   (`createItem`) tem `requestBody` obrigatório `$ref` Item e responde 201.
9. `--component NAME` substitui o `Item` padrão e pode ser repetida. Para cada
   nome: o schema `<Name>`, o path `/<plural em minúsculas>` com `list<Plural>`
   (GET) e `create<Name>` (POST). O plural é ingênuo (acrescenta `s`; comentário
   `shortcut:` no código). `NAME` casa com `^[A-Za-z][A-Za-z0-9]*$`; a primeira
   letra vira maiúscula no schema e o path fica em minúsculas. Nome inválido ou
   repetido (sem diferenciar maiúsculas, para não gerar path ou operationId
   duplicado) é recusado com erro em inglês que cita `--component`, sem gravar.
   O YAML continua gerado pela biblioteca.

## Comportamento esperado

`gh openapi init [ARQUIVO]` grava um documento OpenAPI 3.1.0 com `info`
(título e versão `0.1.0`), `servers` com o endereço dado e o schema
`Item` e os caminhos `/items` (GET `listItems`, POST `createItem`; ver
decisões 8 e 9). Sem `ARQUIVO`, grava
`openapi.yaml` na pasta atual. A pasta do arquivo precisa existir.

O documento gerado é lido e validado pelas mesmas regras de `api add` e `list`,
sem avisos. Ao terminar, o comando diz o que gravou e o próximo passo:
`gh openapi list ./openapi.yaml` e `gh openapi api add <name> ./openapi.yaml`.
Erros em inglês com o prefixo `error:`, como nos demais comandos.

## Critérios de aceitação

- **SPEC-009-01** — Sem argumento, `init` grava `openapi.yaml` na pasta atual.
- **SPEC-009-02** — Com `ARQUIVO`, grava nesse caminho.
- **SPEC-009-03** — O arquivo tem `openapi: 3.1.0`, `info.title`, `info.version: 0.1.0`, `servers` e o GET `/items` de operationId `listItems` (decisão 8).
- **SPEC-009-04** — O arquivo gerado é aceito pelo mesmo carregamento do `api add` (sem avisos de validação, duas operações) e listado por `list`.
- **SPEC-009-05** — Sem flags, título é `My API` e servidor é `https://api.example.com`; `--title` e `--server` os substituem.
- **SPEC-009-06** — Um título com aspas, dois-pontos, `#`, quebra de linha ou valor que o YAML leria como outro tipo (`123`, `yes`) gera YAML válido, e o título lido de volta é igual ao dado.
- **SPEC-009-07** — Título vazio ou só com espaços é recusado, sem gravar.
- **SPEC-009-08** — `--server` que não é URL http(s) absoluta, ou que traz usuário e senha, é recusado com erro que cita `--server`, sem gravar.
  _Emenda (issue #68, 2026-12-22): a regra passa a ser a de `spec.CheckServer`, comum a todo `--server` (SPEC-001-39): também recusa query, fragmento e esquema em maiúsculas. (Autorizado pelo Ian em 2026-12-22, issue #68.)_
- **SPEC-009-09** — Com o arquivo já existente e sem `--force`, `init` recusa com erro que cita o arquivo e `--force`, e o conteúdo original fica intacto.
- **SPEC-009-10** — Com `--force`, o arquivo existente é sobrescrito.
- **SPEC-009-11** — A escrita é atômica (temporário na mesma pasta e rename), não deixa temporário para trás, e o arquivo fica com permissão 0644.
- **SPEC-009-12** — `init` não cria registro; a saída traz o próximo passo com `list` e `api add`.
- **SPEC-009-13** — `gh openapi init --help` mostra o uso e as flags; a ajuda geral lista o comando.
- **SPEC-009-14** — Mais de um argumento posicional é erro de uso.
- **SPEC-009-15** — `init` não é aceito como nome de API nova (`api add init ...`).
- **SPEC-009-16** — Sem `--component`, o arquivo tem `components.schemas.Item` com os campos da decisão 8, `listItems` (200, array de `$ref`) e `createItem` (corpo obrigatório `$ref`, 201).
- **SPEC-009-17** — Com `--component Pet --component Owner`, o arquivo tem os schemas `Pet` e `Owner`, os paths `/pets` e `/owners` e as operações `listPets`, `createPet`, `listOwners`, `createOwner`, e não tem `Item`; passa pelo mesmo carregamento do `api add` sem avisos e o `list` as mostra.
- **SPEC-009-18** — O `$ref` resolve: o comando gerado de `createPet` tem as flags dos campos e recusa a falta do campo obrigatório `name`.
- **SPEC-009-19** — `--component` inválido (fora de `^[A-Za-z][A-Za-z0-9]*$`) é recusado com erro que cita `--component`, sem gravar.
- **SPEC-009-20** — `--component` repetido (inclusive só por maiúsculas, como `Pet` e `pet`) é recusado com erro que cita `--component`, sem gravar.

## Fora de escopo

Saída em JSON; registrar a API em seguida; gerar spec a partir de tráfego,
código ou outra API; templates com mais operações além de list e create dos components; criar a pasta
do arquivo.

## Questões em aberto

Nenhuma.

## Notas de estado

Todos os critérios têm teste automatizado em `cmd/init_test.go`. O plural ingênuo erra em palavras como `Category`. A saída real
de `go run . init --help` e de `init` numa pasta temporária, seguida de
`list ./openapi.yaml`, foi conferida à mão. Não exercitado: `make e2e` (exige
Mealie e Gitea) e Windows (o `rename` sobre arquivo existente depende do
sistema de arquivos). A checagem de existência e o rename não são atômicos
juntos: dois `init` simultâneos no mesmo caminho podem se sobrescrever.
