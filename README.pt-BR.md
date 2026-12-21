# gh-openapi

[English](README.md) · **Português**

[![ci](https://github.com/0xHackerSpace/gh-openapi/actions/workflows/ci.yml/badge.svg)](https://github.com/0xHackerSpace/gh-openapi/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/0xHackerSpace/gh-openapi)](https://goreportcard.com/report/github.com/0xHackerSpace/gh-openapi)
[![cobertura](https://raw.githubusercontent.com/0xHackerSpace/gh-openapi/badges/.badges/main/coverage.svg)](https://github.com/0xHackerSpace/gh-openapi/actions/workflows/ci.yml)
[![Licença: MPL-2.0](https://img.shields.io/badge/licen%C3%A7a-MPL--2.0-brightgreen)](LICENSE)
[![Go 1.26.7](https://img.shields.io/badge/go-1.26.7-00ADD8?logo=go&logoColor=white)](go.mod)

Transforma qualquer spec OpenAPI ou Swagger em comandos do `gh` e em tools MCP, sem gerar código.

<img alt="Registro de uma API e chamada de um comando gerado" src="docs/demo/commands.gif" width="800" />

Extensão do [GitHub CLI](https://cli.github.com), escrita em Go com
[go-gh](https://github.com/cli/go-gh). Lê Swagger 2.0, OpenAPI 3.0 e 3.1
(arquivo ou URL, JSON ou YAML).

## Instalação

```bash
gh extension install 0xHackerSpace/gh-openapi
gh extension upgrade openapi
```

Para compilar do código-fonte, veja [Desenvolvimento](docs/desenvolvimento.pt-BR.md).

## Primeiros passos

**Comece uma spec.** O `init` grava um template OpenAPI 3.1 mínimo e válido
([guia](docs/criar-spec.pt-BR.md)).

<img alt="gh openapi init e list" src="docs/demo/init.gif" width="800" />

**Registre uma vez e use os comandos gerados.** Cada operação vira
`gh openapi <api> <recurso...> <verbo>`, com uma flag por parâmetro e campo do
corpo ([registro](docs/registrar-api.pt-BR.md), [comandos gerados](docs/comandos-gerados.pt-BR.md)).

```bash
gh openapi api add petstore ./openapi.yaml
gh openapi petstore pets list
gh openapi petstore pets create --name Rex --price 12.5 --dry-run
```

**Explore os schemas** de `components.schemas`, com as operações que usam
cada um ([guia](docs/schemas.pt-BR.md)).

<img alt="gh openapi component:schemas" src="docs/demo/schemas.gif" width="800" />

**Nada inválido é enviado.** Parâmetros e corpo são validados contra a spec
antes da requisição, também em `--dry-run`.

<img alt="Um valor abaixo do mínimo é recusado" src="docs/demo/validation.gif" width="800" />

**Ou chame qualquer spec direto**, por arquivo ou URL, sem registrar:

```bash
S=https://raw.githubusercontent.com/github/rest-api-description/main/descriptions/api.github.com/api.github.com.json
gh openapi list $S --filter "repos/get"
gh openapi call $S repos/get -p owner=cli -p repo=cli
```

**Sirva para agentes.** A mesma API vira um servidor MCP local, uma tool por
operação ([guia](docs/servidor-mcp.pt-BR.md)):

```bash
claude mcp add petstore -- gh openapi mcp petstore
```

<img alt="Claude Code criando e listando pets pelas tools MCP" src="docs/demo/mcp.gif" width="800" />

## Documentação

- [Guias por recurso](docs/README.pt-BR.md): registro, comandos gerados e
  apelidos, login por token e pelo navegador (OAuth2, Entra ID), servidor
  MCP, paginação, upload de arquivos, Swagger 2.0,
  [referência de comandos](docs/referencia.pt-BR.md) e
  [limitações conhecidas](docs/limitacoes.pt-BR.md)
- [Especificações](docs/specs/README.md)
- [Desenvolvimento](docs/desenvolvimento.pt-BR.md) · [changelog](CHANGELOG.md)

## Contribuindo e licença

Veja [CONTRIBUTING.md](CONTRIBUTING.md), o [Código de Conduta](CODE_OF_CONDUCT.md)
e a política de [segurança](SECURITY.md).

Licenciado sob a [Mozilla Public License 2.0](LICENSE).
