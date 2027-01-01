---
spec: SPEC-025
criado_em: 2026-12-31
atualizado_em: 2027-01-01
---

# Plano — SPEC-025

Aprovado pelo Ian em 2026-12-31, com as recomendações (seção "Decidido pelo Ian em 2026-12-31" no fim).

Escrito pelo `planejador` a partir da spec aprovada (issue #123) e da `main`
em 345ba73. As decisões 1 a 10 da spec ("Decisões do dono") valem como
escritas; as 4 a 6 prevalecem sobre o texto dos critérios que citam. Nada foi executado: o comportamento da
`kin-openapi` v0.154.0 citado aqui foi lido no código, não rodado.

## Abordagem

A mesma divisão da SPEC-022: a regra fica em `internal/spec/form.go` e é
usada pelo catálogo (schema e descrição da tool) e pelo `invoke` (recusa e
motivo escondido da tool). Muda o percurso: os ramos `allOf` do campo
passam a ser olhados, e o `invoke` olha toda declaração do campo no corpo
para esconder o motivo. Implementado (retrabalhos 1 e 2 do PR #128): a CLI
envia o mesmo, mas a máscara do `invoke` soma `FormSecretProps` ao
`subProp` (basta uma declaração do nome ser de senha) e cobre mais que
antes. `catalog.go` passa as declarações do campo (`FormDeclarations`) a
`FormValueSecrets`; `server.go` não muda: `secretFields`, `cliOnly` e
`formLine` já leem `SecretProps`, `SecretRequired` e
`ValueSecrets.Required`, que passam a vir preenchidos pelos ramos do campo.

### Forma que a `kin-openapi` entrega (lido, v0.154.0)

- `applyRefSiblings` (`openapi3/loader.go`): na 3.1, `$ref` com irmãos vira
  uma cópia do componente (com `properties`, `required` etc. dele no topo;
  `Ref` continua preenchido); as anotações (`refSiblingAnnotations`:
  `description`, `default`, `example`, `examples`, `title`, `readOnly`...)
  vão para a cópia, e toda outra palavra
  (`const`, `enum`, `required`, `properties`...) vira **um** ramo novo no
  fim do `allOf` da cópia. Na 3.0 nada ao lado de `$ref` é aplicado.
- Validador (`openapi3filter`; `compileJSONSchema2020` em
  `schema_jsonschema_validator.go`): na 3.1 o pedido é sempre o 2020-12, e
  ele só cai no legado quando o corpo **não** usa palavra de guarda
  (`const`, `prefixItems`, `contains`, `patternProperties`,
  `dependentSchemas`, `propertyNames`, `unevaluated*`, `if`/`then`/`else`,
  `dependentRequired`, `$defs`, `contentSchema`; o `WalkSubtree` segue os
  `$ref`) **e** o schema compilado tem `$ref` interno (`hasInternalRefs`)
  ou a compilação falha. O legado cita o `enum` inteiro (`value is not one
  of the allowed values [...]`); o 2020-12, só `'enum' failed`. É a decisão
  4: as fixtures 3.1 de 03 e de 11 a 14 precisam de um `$ref` a componente
  no corpo (o `Creds` do `creds`) e de nenhuma palavra de guarda; `enum`
  inline sem `$ref` vai ao 2020-12 e o teste passaria à toa. Lido, não
  executado: que o `$ref` do componente marca `hasInternalRefs` é inferido
  do nome; a T01 confirma pela mensagem.

### `internal/spec/form.go`

**`secretProps` (não exportado; implementado no lugar do `allOfProps`
planejado).** Junta os nomes das propriedades de senha declaradas em `s` e
nos ramos `allOf` dele (com `branches`, também `anyOf`/`oneOf`), em
qualquer profundidade e com `seen` contra ciclo; basta uma declaração do
nome ser de senha (OU). Junta também os nomes exigidos: o `required` desses
nós (decisão 6) e, pela decisão 10, o nome que todo ramo `anyOf` (ou todo
`oneOf`) exige, fora o ramo `null` (`everyRequires`/`requiredBy`, com
guarda de caminho contra ciclo).

```go
func secretProps(branches bool, ss ...*openapi3.SchemaRef) (secret, required map[string]bool)
```

**`FormSecretProps`.** Depois de `withoutNull` e `FormExploded`, usa
`secretProps(false, s)` em vez de `s.Value.Properties`/`s.Value.Required`.
Saída igual à de hoje quando o campo não tem `allOf` nem ramos que todos
exigem a senha (SPEC-025-10, 17). Dá SPEC-025-09 e a
decisão 6: `password` declarada só no ramo `{$ref: Creds}` entra em `all`;
obrigatória em qualquer ramo entra em `required`.

**`valueWalk`.**

- `top *openapi3.Schema` vira `secret map[string]bool` (as propriedades de
  senha do campo, em todo ramo e declaração), e `keysOf` consulta
  `SecretName` e `secret`:
  chave declarada como senha (`format: password` com outro nome) num ramo
  `allOf` irmão do `const` é de senha ("Schema da tool": "ou por ser
  propriedade de senha declarada").
- `collect` desce também em `AllOf` (hoje só `AnyOf` e `OneOf`): `Keys` e
  `Values` passam a incluir os ramos `allOf` do campo, em qualquer
  profundidade e composição (SPEC-025-01 a 08).
- `requires` (decisão 1): além de (a) `const`, (b) `enum` todo e (c) todo
  ramo `anyOf`/`oneOf`, ganha (d) **algum** ramo `allOf` exige a senha pela
  mesma regra, com o mesmo `path` contra ciclo. As chaves de (d) entram em
  `Required` junto das outras. A composição sai da recursão: `allOf` dentro
  de ramo `anyOf` torna o ramo exigente; `anyOf` dentro de ramo `allOf` só
  exige se todo ramo dele exige (SPEC-025-06, 07).

### Schema da tool (`internal/mcpserver/schema.go`, `dropPropsIn`)

- `v.AllOf = branches(v.AllOf)`, ao lado de `AnyOf` e `OneOf`: a chave sai
  de `const`, `enum`, `example`, `examples` e `default` dos ramos `allOf`, e
  a propriedade de senha sai de `properties` do ramo. O ramo `{$ref: Creds}`
  vira cópia fora do `$ref`, como já acontece com o campo: `Creds` só vai a
  `$defs` se outra entrada da mesma tool o usa (SPEC-025-09).
- A limpeza de `v.Required` sai de dentro do `if len(v.Properties) > 0`: o
  ramo `{required: [password]}` da 3.1 (decisão 6) não tem `properties`.
- Implementado no retrabalho 1 (decisão 9): ramo `anyOf`/`oneOf` cujo
  `required` (ou o de um `allOf` dele) cita um nome retirado sai inteiro
  (`requiresAny`); sem ramo nenhum, `[{not: {}}]`.
- `formBody` e o retorno cedo de `dropProps` não mudam: com `names` vazio
  o schema fica igual ao de hoje (SPEC-025-04, 10).

### Motivo escondido no `invoke` (`internal/invoke/form.go`, `planForm`)

- Helper novo, `spec.FormDeclarations(s, name)` (implementado em
  `internal/spec/form.go`, usado também pelo catálogo): toda declaração de `name` no corpo,
  no topo e nos ramos `allOf`, `anyOf` e `oneOf` em qualquer profundidade,
  na ordem de `property` (a primeira é a de `p.prop(k)`), com `seen`.
  `property` (`invoke.go`) **não** muda: o `readOnly` do corpo a usa.
- Sob `NoSecrets`: `Values` de `spec.FormValueSecrets(doc, p.encOf(k), d)`
  para cada `d` de `spec.FormDeclarations(p.schema, k)` vão a `addSchemaSecret`
  (decisão 3; SPEC-025-11, 12). `cliOnly` continua só pela primeira
  declaração (`p.prop(k)`), como em `form.go:83` hoje (decisões 3 e 5): um
  ramo do corpo que exige a senha não manda o campo para a CLI, mas a
  primeira declaração que exige continua recusando "only goes through the
  CLI" (SPEC-025-13).
- Só itens do `enum` escondem motivo (emenda da issue #118): `Values` já é
  só isso; `example`/`default` de ramo do corpo não entram (SPEC-025-14).
- A CLI (`NoSecrets` falso) não passa por aqui (SPEC-025-16).

## Artefatos

| Arquivo | Ação | Papel |
|---|---|---|
| `internal/spec/form.go` | alterar | `secretProps`, `everyRequires`, `requiredBy`, `FormDeclarations`; `FormSecretProps`; `valueWalk` (`props`, `collect`, `requires`, `secretKey`) |
| `internal/spec/allofsenha_test.go` | criar | predicado com `allOf`, `$ref` com irmãos (3.1), composição, caixa, `required` em outro ramo, ciclo |
| `internal/mcpserver/schema.go` | alterar | `dropPropsIn`: ramos `allOf`, `Required` fora do guarda |
| `internal/mcpserver/allofsenha_test.go` | criar | caracterização, `tools/list`, descrição, chamadas, zero requisições, sentinela |
| `internal/invoke/form.go` | alterar | `FormDeclarations`; `FormSecretProps` na máscara; `Values` de toda declaração sob `NoSecrets` |
| `internal/invoke/allofsenha_test.go` | criar | motivo escondido 3.0 e 3.1 legado; recusa da primeira declaração; CLI igual |
| `cmd/allofsenha_test.go` | criar | SPEC-025-16 pelo comando gerado e pelo `call` |
| `docs/servidor-mcp.md`, `docs/servidor-mcp.pt-BR.md` | alterar | item "Form body" |
| `docs/limitacoes.md`, `docs/limitacoes.pt-BR.md` | alterar | primeiro item (senha) |
| `docs/specs/SPEC-017-form-urlencoded/spec.md` | alterar | emendas de 47 e 48; Notas de estado |
| `docs/specs/SPEC-022-senha-const-tool/spec.md` | alterar | "Fora de escopo" |
| `docs/specs/SPEC-025-senha-allof-tool/spec.md` | alterar | `status`, `verificacao`, `implementado_por`, Notas de estado |
| `docs/specs/README.md` | alterar | linha da SPEC-025 (já existe como `aprovada`) |

Os testes são arquivos novos (`allofsenha_test.go`): os `constsenha_test.go`
e os testes da SPEC-017 não mudam (SPEC-025-17). Fixtures em YAML inline
gravado em `t.TempDir()`, como os da SPEC-022; `testdata/` não muda.
Sentinela próprio (ex.: `SENHA-ALLOF-25`), conferido também por pedaço,
como `semFormSenha`. Na 3.1 o `encoding` de `creds` declara `style: form` e
`explode: true` (senão o objeto vai como JSON num par e nada disto vale).

Os testes de `cmd` usam `isolate(t)` (`cmd/api_test.go`: `GH_CONFIG_DIR`
temporário) e o `keyring.MockInit` de `cmd/cmd_test.go`, destino
`httptest`; nenhum docker, Mealie ou e2e. Sem dependência nova.

### Docs e guias

Em inglês, com par `.pt-BR.md`, no mesmo parágrafo de hoje:

- `servidor-mcp`, item "Form body": a chave e a propriedade de senha saem
  também dos ramos `allOf` do campo (inclusive do `$ref` com `const` ou
  `enum` ao lado, na 3.1), e basta um ramo `allOf` exigir a senha para o
  campo ser tratado como senha.
- `limitacoes`, primeiro item: tirar "comes from an `allOf` branch" ("vem de
  ramo `allOf`") da lista do que segue visível; o resto (chave mais funda,
  componente por `items`/`not`/`additionalProperties`..., componente usado
  por outra entrada, texto livre) fica.

`CHANGELOG.md` fica para o release.

### Emendas (aplicadas na implementação)

No formato `_Emenda (issue #123, 2026-12-31): ... (Autorizado pelo Ian em
2026-12-31, issue #123.)_`, depois da emenda da issue #118:

- **SPEC-017-47** (`SPEC-017-form-urlencoded/spec.md`): a chave e a
  propriedade de senha saem também dos ramos `allOf` do campo, em qualquer
  profundidade, inclusive do `$ref` com `const` ou `enum` ao lado na 3.1
  (SPEC-025-01 a 10).
- **SPEC-017-48**: campo com algum ramo `allOf` que exige a senha, ou com a
  propriedade de senha obrigatória em qualquer ramo `allOf`, é tratado como
  campo de senha (SPEC-025 decisões 1 e 6).
- **SPEC-017, Notas de estado** (item "dentro de `allOf` do campo, segue no
  schema"): passa a apontar para a SPEC-025, que tira a propriedade do
  schema da tool.
- **SPEC-022, "Fora de escopo"**: os itens "`allOf` do campo", "`$ref` com
  `const` ou `enum` ao lado, na 3.1" e "Ramos irmãos no corpo, na 3.0"
  ganham a emenda apontando para a SPEC-025; em "`$ref` a componente fora
  do caminho tratado", a emenda registra que `allOf` saiu da lista.

## Cobertura dos critérios

"Sem o sentinela" é conferido no JSON inteiro de `tools/list` (schema com
`$defs` e descrição) e no texto de cada resultado. "Zero requisições" é o
contador do `httptest` da tool. "Tratado como senha": obrigatório, a
descrição diz "only runs on the CLI" com `gh openapi <api> <op>` e toda
chamada é recusada; opcional, `creds` fora do schema, a chamada sem `creds`
envia o corpo de antes e com `creds` (`{"user":"u"}`, `{}`, `null`, com a
senha) é recusada. Cada critério com `creds` roda obrigatório e opcional,
salvo onde diz.

| Critério | Como é satisfeito | Como é verificado |
|---|---|---|
| SPEC-025-01 | `requires` (d) pelo ramo do `const` que a `kin-openapi` cria; `formBody` tira o campo | 3.1, `Creds` com e sem `password`: sem sentinela; tratado como senha |
| SPEC-025-02 | (d) com (b) no ramo do `enum` | o mesmo de 01, com `enum` com a senha em todo item |
| SPEC-025-03 | (d) falha; `collect` e `dropPropsIn` descem no `allOf` | sem sentinela; itens sem a chave iguais aos da spec; `creds` no schema e sem "only runs on the CLI"; chamada com valor fora do `enum` (validador legado): resultado sem o sentinela |
| SPEC-025-04 | `Keys` vazio (ou só `SecretProps` de hoje): schema igual | caracterização escrita antes da mudança, `Creds` com e sem `password`, comparada igual depois |
| SPEC-025-05 | (d) por `allOf` escrito à mão | 3.1 com `const`; 3.0 e 3.1 com `enum` todo: como 01 e 02 |
| SPEC-025-06 | `anyOf` com `null` não exige; `dropPropsIn` desce `anyOf` e `allOf` | sem sentinela; `creds` no schema; ramo objeto sem a chave; chamada com `creds` que não bate: sem sentinela |
| SPEC-025-07 | (d) sobre (c): `oneOf` só exige com os dois ramos | um ramo: sem sentinela, `creds` na tool; dois ramos: tratado como senha |
| SPEC-025-08 | `collect` por `SecretName` em qualquer caixa, e `secretKey` com `props` dos ramos `allOf` | `PASSWORD` e `client_secret` (e `Client_Secret`) em `const`, `enum`, `example`, `examples`, `default` de ramo `allOf`, declarada ou não: chave fora do JSON da tool |
| SPEC-025-09 | `secretProps` em `FormSecretProps`; `dropPropsIn` no ramo; `secretFields` como hoje | sem `password` no schema de `creds` nem em `$defs`; descrição com `creds/password` e "only the CLI sends it"; `password` obrigatória em `Creds` ou por `{$ref: Creds, required: [password]}` (decisão 6) com `creds` obrigatório: só CLI |
| SPEC-025-10 | `secretProps` sem senha: retorno cedo de `dropProps` | caracterização antes da mudança, comparada igual depois |
| SPEC-025-11 | `declarations` leva os `Values` de toda declaração a `addSchemaSecret` | 3.0 e 3.1 legado (decisão 4: `$ref` e `enum`, sem `const`): `creds` igual a um item de cada `enum`, fora dos dois, `{}`, `null`: nenhum resultado com o sentinela |
| SPEC-025-12 | o mesmo de 11 | topo mais ramo `allOf`; ramos `anyOf` e `oneOf`; corpo `type: object`; 3.0 e 3.1 legado |
| SPEC-025-13 | `formBody` só vê os campos do topo; `cliOnly` só pela primeira declaração | `tools/list` sem sentinela nos casos de 11 e 12; `creds` no schema quando está no topo, sem "only runs on the CLI"; com a primeira declaração num ramo do corpo exigindo a senha, a recusa "only goes through the CLI" de hoje continua (decisão 5) |
| SPEC-025-14 | `Values` só dos itens do `enum` | senha só em `example`/`default` do `creds` de um ramo; outro campo inválido cujo motivo contém o texto desse valor: motivo mantido |
| SPEC-025-15 | recusa antes de validar (casos "tratado como senha") e motivo escondido (os outros) | laço por toda operação de 01 a 14 com sem `creds`, `creds` sem senha, com outra senha e com a do schema: nenhum resultado com o sentinela; toda recusa com zero requisições |
| SPEC-025-16 | CLI sem mudança | comando gerado e `call` nas mesmas operações: válido enviado (corpo no `httptest`), inválido recusado com zero requisições, `--dry-run` e erro com `***` e sem a senha informada; igual à caracterização |
| SPEC-025-17 | arquivos de teste novos; nenhuma importação nova | `make vet test build`; `git diff main -- go.mod go.sum` vazio; `go test -race ./internal/mcpserver` |

## Conformidade com o briefing

- Uma regra (`spec.FormValueSecrets`/`FormSecretProps`) para schema,
  descrição e recusa da tool; a CLI segue validando contra o schema inteiro.
- Token e senha: a tool não passa a receber nada novo, só recusa e esconde
  mais.
- Sem dependência nova (`go.mod` e `go.sum` sem diff).
- Docs com par `.pt-BR.md`; plano em português.

## O que roda no CI e o que fica sem verificação

- **CI**: `go vet ./...` e `go test ./...` cobrem todos os testes deste
  plano. Nenhum teste e2e toca esta spec.
- **Só local**: `go test -race ./internal/mcpserver` (o CI roda `-race` só
  em outros pacotes); o `implementador` roda e registra na issue.
- **Sem verificação**: nenhuma API real tem essa forma (Mealie, NetBox): só
  fixtures. Cliente MCP real não é exercitado, só o do go-sdk nos testes.
  Swagger 2.0 convertido não é testado (a spec não o pede; se o conversor
  gera essas formas não foi lido).

## Alternativas descartadas

- **Mudar `property` (`invoke.go`) para devolver todas as declarações**: o
  `readOnly` do corpo e `subProp` (mascaramento da CLI) a usam.
- **Tratar como senha pelos ramos do corpo**: decisão 3 (fora de escopo).
- **Recusa "só CLI" por qualquer declaração do corpo**: decisão 5 mantém
  só a primeira.
- **Juntar os ramos `allOf` num schema só antes de percorrer**: muda o
  schema da tool de quem não tem senha (SPEC-025-04, 10).

## Riscos

- **Premissa do vazamento não executada.** Se a caracterização (T01)
  mostrar que na `main` o sentinela não aparece em 03/15 (3.1 legado) ou em
  11/12 (3.0 e 3.1), o teste não prova nada. Sinal: o teste novo passa na
  `main` antes da mudança. Ação: registrar na issue e voltar à sessão
  principal antes de seguir.
- **Fixture 3.1 caindo no 2020-12.** Corpo sem `$ref` a componente, ou com
  `const` (ou outra palavra de guarda) em qualquer lugar, vai ao 2020-12 e
  o motivo deixa de citar o `enum`: o teste de 03 e de 11 a 14 passaria à
  toa. Sinal: T01 confere que a mensagem da `main` cita o `enum`; se não
  citar mesmo com `$ref`, a decisão 4 não se sustenta e volta à sessão
  principal.
- **`required` fora do guarda em `dropPropsIn`**: um ramo `anyOf`/`oneOf`
  sem `properties` com `required: [password]` perde o nome, o que hoje não
  acontece. Sem teste atual que fixe isso (a conferir na T03); se algum
  teste da SPEC-017/022 falhar, não alterar o teste, voltar à sessão
  principal.
- **Forma do schema de 03.** O campo com `$ref` e `enum` parcial passa por
  `dropProps` e sai do `$ref` (cópia inline com o `allOf`), como na SPEC-022
  para `$ref`; os itens ficam iguais. Se o `revisor` ler "aparecem como
  antes" como o schema inteiro igual, vira dúvida para a sessão principal.
- **Conflito de merge** com SPEC-023/024, em andamento: só
  `docs/specs/README.md` em comum, pelo que os títulos indicam (não lido).

## Decidido pelo Ian em 2026-12-31

1. A limpeza de `required` também vale em ramo `anyOf`/`oneOf` sem `properties` (risco 3 do plano), porque só tira do `required` a senha que já sai do schema da tool.
