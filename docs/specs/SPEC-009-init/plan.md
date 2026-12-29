---
spec: SPEC-009
criado_em: 2026-12-20
atualizado_em: 2026-12-20
---

# Plano — SPEC-009

## Abordagem

Um comando novo em `cmd/init.go`, registrado no `switch` de `Run`. O documento
é montado em structs com tags `yaml` (a ordem dos campos fixa a ordem das
chaves) e serializado por `go.yaml.in/yaml/v3`, a mesma biblioteca que o
`kin-openapi` usa para ler; o escaping do título é dela. `--server` usa
`registry.CheckServer` (hoje `spec.CheckServer`, #68), extraída da regra que `baseFor` já aplicava ao
`--server` do `api add`, para as duas entradas terem uma regra só. A escrita
é um temporário na mesma pasta, `chmod 0644` e `rename`, no formato de
`registry.Save`. Sem `--force`, um `Lstat` recusa caminho existente (arquivo,
pasta ou link).

Os components (decisões 8 e 9) saem de `initComponentNames` (normaliza e valida
nomes) e `initPaths` (monta paths e schemas), nas mesmas structs `yaml`; o
`--component` é uma `StringArray` do `pflag` (sem separar por vírgula). A
unicidade compara em minúsculas, porque o path é minúsculo.

## Artefatos

| Arquivo | Ação | Papel |
|---|---|---|
| `cmd/init.go` | criar | comando, template, escrita atômica |
| `cmd/cmd.go` | alterar | despacho e texto de ajuda geral |
| `internal/registry/registry.go` | alterar | `CheckServer`; `init` reservado em `ValidNewName` |
| `cmd/init_test.go` | criar | testes dos critérios |
| `go.mod` | alterar | `go.yaml.in/yaml/v3` passa de indireta a direta (já estava no grafo e no `go.sum`) |

## Cobertura dos critérios

| Critério | Como é satisfeito | Como é verificado |
|---|---|---|
| 01 | caminho padrão `openapi.yaml` | `TestInitCaminhoPadrao` |
| 02 | argumento posicional | `TestInitCaminhoInformadoPassaPeloRegistroEList` |
| 03 | structs do template | `TestInitCaminhoInformadoPassaPeloRegistroEList` (título, versão, base, operação) |
| 04 | `registry.Prepare` e `list` sobre o arquivo | `TestInitCaminhoInformadoPassaPeloRegistroEList`, `TestInitCaminhoPadrao` |
| 05 | padrões das flags | `TestInitCaminhoPadrao`, `TestInitCaminhoInformadoPassaPeloRegistroEList` |
| 06 | `yaml.Encoder` | `TestInitTituloComCaracteresEspeciais` |
| 07 | `strings.TrimSpace` | `TestInitTituloComCaracteresEspeciais` |
| 08 | `registry.CheckServer` (hoje `spec.CheckServer`, #68) antes de gravar | `TestInitServerInvalido` |
| 09 | `Lstat` sem `--force` | `TestInitNaoSobrescreveSemForce` |
| 10 | `rename` sobre o existente | `TestInitNaoSobrescreveSemForce` |
| 11 | `writeFileAtomic` | `TestInitNaoSobrescreveSemForce` (sem `.tmp`), `TestInitCaminhoInformado...` (0644) |
| 12 | só grava e imprime | `TestInitCaminhoPadrao` (saída); `api add` do arquivo gerado no teste de caminho informado |
| 13 | `--help` do comando e `usageText` | `TestInitHelp` |
| 14 | `NArg() > 1` | `TestInitArgumentosDemais` |
| 15 | `ValidNewName` | `TestInitNomeReservado` |
| 16 | schema `Item` e operações do template padrão | `TestInitTemplatePadraoTemItem` |
| 17 | `initPaths` por nome | `TestInitComponentPadraoEmDoisComponents` |
| 18 | `$ref` resolvido pelo gerador de comandos | `TestInitComponentPadraoEmDoisComponents` (flags, `--dry-run`, `name` ausente, `minimum`) |
| 19 | regexp em `initComponentNames` | `TestInitComponentInvalidoOuRepetido` |
| 20 | comparação em minúsculas | `TestInitComponentInvalidoOuRepetido` |

## Conformidade com o briefing

Sem dependência nova: `go.yaml.in/yaml/v3` já está no `go.sum` e é a
biblioteca do `kin-openapi` (muda só a marca `// indirect`). Mesmo assim, o
Ian confirma no PR, porque o briefing manda perguntar antes de dependência.

## Alternativas descartadas

- `--json`: o issue sugere, a decisão do Ian é só YAML.
- Plural por biblioteca ou tabela: peso desnecessário para um exemplo; fica `s`.
- Montar o YAML por `fmt.Sprintf`: quebra com aspas e dois-pontos no título.
- Recusar sobrescrita com `O_EXCL` direto no destino: não daria escrita atômica.

## Riscos

- Corrida entre dois `init` no mesmo caminho (aceita; comentário `shortcut:` no código).
- Um registro antigo chamado `init` perde os comandos gerados, como ocorreu com `mcp`.
