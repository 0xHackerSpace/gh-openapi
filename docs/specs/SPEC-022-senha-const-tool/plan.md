---
spec: SPEC-022
criado_em: 2026-12-30
atualizado_em: 2026-12-30
---

# Plano — SPEC-022

Aprovado pelo Ian em 2026-12-30, com as recomendações (seção "Decidido pelo
Ian em 2026-12-30" no fim). Ordem de merge do lote: SPEC-020, SPEC-022,
SPEC-021.

Escrito pelo `planejador` a partir da spec aprovada
(issue #118) e da `main` em 3e5468d. A decisão pendente está no fim
("Decisão pendente").

## Abordagem

A regra "chave de senha num valor do schema" fica num só lugar,
`internal/spec/form.go`, e é usada pelo catálogo (schema e descrição da
tool) e pelo `invoke` (recusa da tool). A CLI não muda: nada do que ela usa
(`Field.Secret`, `cmd/generated.go`, `formPlan.secret`, `scrub` do valor
informado) é tocado. `invoke.Input` não ganha campo (`invoke_test.go` fixa a
lista; SPEC-022-10): a recusa nova reusa `NoSecrets`.

### Chave de senha

Uma chave `k` de um valor do schema (`const`, `example`, `examples`,
`default`, item de `enum`) é de senha quando `spec.SecretName(k)` (o nome
`password` ou `client_secret` em qualquer caixa, SPEC-017-62) ou quando `k`
é propriedade declarada de senha do campo (`spec.Secret`, que cobre
`format: password` com outro nome, ex.: `pin`). Só a chave de topo do valor
conta (chave mais funda está em "Fora de escopo").

### `spec.FormValueSecrets` (novo, `internal/spec/form.go`)

```go
// ValueSecrets são as chaves de senha nos valores do schema de um campo
// objeto explodido do corpo urlencoded (SPEC-022).
type ValueSecrets struct {
	Keys     []string // toda chave de senha achada, com a grafia da spec: sai do schema da tool
	Required []string // as que o const, todo item do enum ou todo ramo exigem; vazio: o campo não é senha
}

func FormValueSecrets(doc *openapi3.T, enc *openapi3.Encoding, s *openapi3.SchemaRef) ValueSecrets
```

- Vazio quando `!FormExploded(doc, enc)` (SPEC-022-05: campo não explodido
  não muda). Não exige `properties` (SPEC-022-04: campo só com
  `additionalProperties`), ao contrário de `FormSecretProps`.
- `Keys`: chaves de senha de `const`, `example`, `examples`, `default` e de
  cada item de `enum`, no schema e, recursivamente, nos ramos `anyOf` e
  `oneOf` (o mesmo caminho de `dropPropsIn`), com `seen` para ciclo. Ordenadas
  e sem repetição.
- `Required` (decisões 1, 3 e 4): o schema "exige a senha" se
  (a) o `const` é objeto com chave de senha; ou (b) o `enum` não é vazio e
  todo item é objeto com chave de senha; ou (c) tem `anyOf` (ou `oneOf`) e
  todo ramo exige a senha pela mesma regra. Ramo `null`, ramo objeto sem
  `const`/`enum` e ramo já visitado (ciclo) não exigem: o campo nulável não
  vira senha (SPEC-022-02). `Required` são as chaves de (a), (b) e (c),
  unidas. Sem `withoutNull`: ele esconderia o ramo `null` e contrariaria a
  decisão 4.
- Vale em qualquer versão: o `const` só passa na 3.1 (a `kin-openapi`
  recusa `const` na 3.0, `schema.go`, `reject("const")`), e `enum` de objeto
  na 3.0 segue a decisão 3 do mesmo jeito.

### Catálogo (`internal/catalog/catalog.go`)

`Field` ganha `ValueSecrets spec.ValueSecrets`, preenchido no mesmo laço de
`BodyForm` em `Build`, ao lado de `FormSecretProps`. `Field.Secret`,
`SecretProps` e `SecretRequired` não mudam (a CLI usa `Secret`).

### Schema da tool (`internal/mcpserver/schema.go`)

- `dropPropsIn`: `v.Const = strip(v.Const)`, ao lado de `Example` e
  `Default`. Nada mais muda nela.
- `formBody`: campo com `len(f.ValueSecrets.Required) > 0` fica fora do
  schema (obrigatório: a tool só recusa; opcional: SPEC-022-11). Os demais
  passam por `dropProps(f.Schema, nomes)`, com `nomes` = `f.SecretProps`
  unido a `f.ValueSecrets.Keys`. A comparação continua exata: as chaves vêm
  com a grafia da spec, então `PASSWORD` sai sem a `mcpserver` conhecer a
  regra de caixa.
- O retorno cedo de `dropProps` com `names` vazio **fica**: tirá-lo copiaria
  todo campo `$ref` para fora de `$defs` e mudaria o schema de quem não tem
  senha (SPEC-022-05 e 10). Com `Keys` preenchido, o retorno cedo já não
  impede a retirada (era o problema citado nas Notas de estado da spec).
- `$ref` (SPEC-022-03): a cópia de `dropPropsIn` sai do `$ref`, como já
  acontece com o exemplo; o componente só vai a `$defs` se outra entrada da
  mesma tool o usa ("Fora de escopo").

### Descrição e recusa da tool (`internal/mcpserver/server.go`)

- `secretFields`: para cada chave `k` de `f.ValueSecrets.Required`, põe
  `campo/k` em `all`, e também em `required` quando `f.Required`, sem
  repetir o caminho que já veio de `SecretProps`/`SecretRequired` (com
  `password` declarada, `creds/password` viria duas vezes). Com isso
  `handler` (recusa antes de ler os argumentos) e `cliOnly` já dão
  SPEC-022-06 sem mudança, com `creds/password` mesmo quando `password` não
  está no `required` do objeto ou nem é declarada.
- `formLine`: campo opcional com `Required` não vazio acrescenta à frase de
  hoje (`Password field creds/password: ... only the CLI sends it (gh
  openapi <api> <op>).`) a frase `Field creds: only the CLI sends it; the
  tool sends without it.` (SPEC-022-07).

### Recusa no envio (`internal/invoke/form.go`, `planForm`)

Com `in.NoSecrets`, antes de pular lista e objeto vazios (SPEC-017-26) e
antes de validar: chave `k` presente no objeto, com qualquer valor (inclusive
`{}`, `[]` e `null`), cujo `spec.FormValueSecrets(doc, p.encOf(k),
p.prop(k)).Required` não é vazio, é recusada com
`body/creds: this field only goes through the CLI (its allowed values carry
a password); nothing was sent` (SPEC-022-11). Ordem entre essa recusa e a de
SPEC-017-47: a primeira chave em ordem, como hoje. A CLI (`NoSecrets` falso)
não passa por aqui.

### Valor do schema em erro de validação (SPEC-022-08)

Nos casos de 01, 12 e 15 a tool recusa antes de validar: o sentinela não
chega ao erro. Nos casos parciais (02, 13, 14) o campo segue na tool e um
valor que não bate é validado contra o schema inteiro, com a senha. Lido,
não executado: para o corpo, `openapi3filter` liga o validador 2020-12 na
3.1 (`validate_request.go`, `IsOpenAPI31OrLater`), e ele diz só `'const'
failed` ou `'enum' failed` com objeto (`santhosh-tekuri/jsonschema/v6`
v6.0.3, `kind/kind.go`); `schemaProblems` usa só `Reason`. Os testes de 02,
13 e 14 chamam a tool com `creds` `{"user":"u"}` e com outro valor e
conferem o resultado sem o sentinela (3.1). Na 3.0 o validador próprio da
`kin-openapi` (`schema_3point0_validator.go`) escreve `value is not one of
the allowed values [...]` com os itens do `enum` (caso 13). Ver "Decisão
pendente".

## Artefatos

| Arquivo | Ação | Papel |
|---|---|---|
| `internal/spec/form.go` | alterar | `ValueSecrets`, `FormValueSecrets` |
| `internal/spec/constsenha_test.go` | criar | predicado: `const`, `enum`, ramos, caixa, ciclo, não explodido |
| `internal/catalog/catalog.go` | alterar | `Field.ValueSecrets` |
| `internal/catalog/constsenha_test.go` | criar | campo preenchido só em `BodyForm` explodido |
| `internal/mcpserver/schema.go` | alterar | `Const` em `dropPropsIn`; `formBody` |
| `internal/mcpserver/server.go` | alterar | `secretFields`, `formLine` |
| `internal/mcpserver/constsenha_test.go` | criar | schema, descrição, chamadas, zero requisições, sentinela |
| `internal/invoke/form.go` | alterar | recusa sob `NoSecrets` |
| `internal/invoke/constsenha_test.go` | criar | recusa, CLI inalterada |
| `cmd/constsenha_test.go` | criar | SPEC-022-09 pelo comando gerado e pelo `call` |
| `docs/servidor-mcp.md`, `docs/servidor-mcp.pt-BR.md` | alterar | item "Form body" |
| `docs/limitacoes.md`, `docs/limitacoes.pt-BR.md` | alterar | primeiro item (senha) |
| `docs/specs/SPEC-017-form-urlencoded/spec.md` | alterar | emendas de 47 e 48 |
| `docs/specs/SPEC-022-senha-const-tool/spec.md` | alterar | `status`, `verificacao`, `implementado_por`, notas |
| `docs/specs/README.md` | alterar | entrada no índice |

Fixtures: YAML 3.1 inline nos testes, gravado em `t.TempDir()`, como
`TestFormSenhaAninhadaExemploECiclo`. `testdata/form-31.yaml` e os testes da
SPEC-017 não mudam (SPEC-022-10). Sentinela próprio (ex.:
`SENHA-CONST-22`), conferido também por pedaço, como `semFormSenha`.

Os testes de `cmd` usam `isolate(t)` (`cmd/api_test.go`: GH_CONFIG_DIR
temporário) e o `keyring.MockInit` de `cmd/cmd_test.go`, destino
`httptest`; nenhum docker, Mealie ou e2e.

### Índice (`docs/specs/README.md`)

Entrada a acrescentar, no fim da tabela:

```
| [SPEC-022](./SPEC-022-senha-const-tool/spec.md) | Senha de objeto explodido fora do const no schema da tool | aprovada | ausente |
```

Já inserida pelo `planejador` (depois das linhas de SPEC-020 e 021). Na
implementação vira `implementada` e `automatizada`.

### Docs e guias

Em inglês, com par `.pt-BR.md`, no mesmo parágrafo de hoje:

- `servidor-mcp`, item "Form body": a chave de senha, em qualquer caixa, sai
  também do `const` e, declarada ou não, de `const`, `examples`, `default` e
  `enum` do objeto explodido; o campo cujo `const`, todo item do `enum` ou
  todo ramo `anyOf`/`oneOf` traz a senha é tratado como senha (opcional:
  fora da tool, que envia sem ele; obrigatório: a operação só roda pela CLI).
- `limitacoes`, primeiro item: o mesmo em uma frase, e o que segue visível
  (chave mais funda, ramo `allOf`, `$ref` fora do caminho tratado, texto
  livre), como "Fora de escopo" da spec.

`CHANGELOG.md` fica para o release.

### Emendas (aplicadas na implementação)

No formato `_Emenda (issue #118, 2026-12-30): ... (Autorizado pelo Ian em
2026-12-30, issue #118.)_`, depois da emenda da issue #80:

- **SPEC-017-47**: a chave de senha sai também do `const` do objeto, e de
  `const`, `example`, `examples`, `default` e `enum` em qualquer caixa,
  declarada ou não (SPEC-022-01 a 05).
- **SPEC-017-48**: campo cujo `const`, todo item do `enum` ou todo ramo
  `anyOf`/`oneOf` traz a senha é tratado como campo de senha: obrigatório, a
  operação só roda pela CLI; opcional, sai do schema da tool e a chamada que
  o traz é recusada (SPEC-022-06, 11, 12, 15).

Procurado `` `const` `` nas specs de 001 a 019: SPEC-004 e 013 o citam só no
limite de textos do schema, SPEC-015 no validador; nenhuma trata senha no
`const`. Não acho outra emenda.

## Cobertura dos critérios

"Sem o sentinela" é conferido no JSON inteiro de `tools/list` (schema com
`$defs` e descrição) e no texto do resultado. "Zero requisições" é o
contador do `httptest` da tool. Cada critério com `creds` roda com `creds`
obrigatório e opcional, salvo onde diz.

| Critério | Como é satisfeito | Como é verificado |
|---|---|---|
| SPEC-022-01 | `FormValueSecrets.Required` pelo `const`; `formBody` tira o campo; `strip` do `Const` | `tools/list`: sem sentinela nem `password` em `creds`; opcional: sem `creds`; obrigatório: descrição de só CLI |
| SPEC-022-02 | ramo `null` não exige; `dropPropsIn` tira a chave do `const` do ramo objeto | `anyOf` e `oneOf` com `null`: ramo objeto com `const` `{"user":"u"}`; `creds` segue no schema (e em `required` quando obrigatório); descrição sem "only runs on the CLI"; chamada com `creds` `{"user":"u"}` e com outro valor: resultado sem o sentinela |
| SPEC-022-03 | cópia de `dropPropsIn` fora do `$ref` | `creds: $ref` ao componente com `const`: sem sentinela, sem `Creds` com a senha em `$defs` |
| SPEC-022-04 | `Keys` por `SecretName` em qualquer caixa, sem exigir `properties` | `Password`, `PASSWORD`, `Client_Secret` em `const`, `example`, `examples`, `default`, `enum`; caso só com `user` e `additionalProperties` |
| SPEC-022-05 | `Keys` vazio: `dropProps` sai cedo, schema intacto | teste de caracterização escrito antes da mudança (`const` sem senha, com e sem propriedade de senha, inline e `$ref`), comparado igual depois; campo não explodido (3.1 sem `encoding`) com senha no `const` igual ao de antes |
| SPEC-022-06 | `secretFields` com `creds/password` em `required`; `handler` e `cliOnly` como hoje | `tools/list` traz a tool; `{}`, sem `creds`, `creds` igual ao `const` sem senha e com outro valor: erro "only runs on the CLI" com `gh openapi <api> <op>`; zero requisições |
| SPEC-022-07 | `secretFields` e `formLine` | descrição com `creds/password` e "only the CLI sends it"; opcional também `Field creds: only the CLI sends it` |
| SPEC-022-08 | recusa antes de validar (06, 11); nada do `const` vai à descrição | sem `creds`, `creds` igual ao `const` sem senha, `creds` com outro valor e com a senha: nenhum resultado com o sentinela, nos casos de 01, 12 e 15 |
| SPEC-022-09 | CLI sem mudança | comando gerado e `call`: `creds` igual ao `const` enviado (corpo no `httptest`); diferente recusado com zero requisições; `--dry-run` e erro com `***` e sem o sentinela informado |
| SPEC-022-10 | testes da SPEC-017 intocados; nenhuma importação nova | `make vet test`; `git diff main -- go.mod go.sum` vazio; `go test -race ./internal/mcpserver` |
| SPEC-022-11 | `formBody` tira o campo; recusa em `planForm` sob `NoSecrets` | opcional: sem `creds` envia o mesmo corpo de antes; com `creds` `{"user":"u"}`, `{}`, `null` e com a senha: erro "only goes through the CLI", zero requisições |
| SPEC-022-12 | `Required` por (b) | `enum` com a senha em todo item, sem `const`: os testes de 01, 06, 07, 08 e 11 em laço |
| SPEC-022-13 | (b) falha; `strip` por item | `enum` com a senha só em parte: sem sentinela, itens sem a chave iguais, `creds` na tool, sem só CLI; chamada com valor fora do `enum`: resultado sem o sentinela (3.1; 3.0 só com T07) |
| SPEC-022-14 | (c) falha; `strip` no ramo | `oneOf` e `anyOf` com um ramo com senha no `const`: o outro ramo igual, sem sentinela, `creds` na tool; chamada com `creds` que não bate: resultado sem o sentinela |
| SPEC-022-15 | `Required` por (c) | `oneOf` e `anyOf` com a senha no `const` dos dois ramos: os testes de 01, 06, 07, 08 e 11 em laço |

## Conformidade com o briefing

- Uma regra (`spec.FormValueSecrets`) para schema, descrição e recusa da
  tool; a CLI segue validando contra o `const` inteiro.
- Token e senha: a tool não passa a receber nada novo, só recusa mais.
- Sem dependência nova (`go.mod` e `go.sum` sem diff).
- Docs com par `.pt-BR.md`; plano em português.

## O que roda no CI e o que fica sem verificação

- **CI (`.github/workflows/ci.yml`)**: `go vet ./...` e `go test ./...` com
  cobertura cobrem todos os testes deste plano. O job `e2e` (Mealie e Gitea)
  roda, mas nenhum teste e2e toca esta spec.
- **Só local**: `go test -race ./internal/mcpserver`. O CI roda `-race` só
  em `./internal/oauth/...`, `./internal/keystore` e `./cmd`; o
  `implementador` roda o de `mcpserver` antes do PR e registra na issue.
- **Sem verificação**: nenhuma API real tem `const` com senha em corpo
  urlencoded (nem Mealie nem NetBox); só fixtures. Cliente MCP real (Claude
  Desktop etc.) não é exercitado: só o cliente do go-sdk nos testes. A
  mensagem da `kin-openapi` 3.0 para `enum` de objeto foi lida no código,
  não executada.

## Conflitos prováveis com o lote (SPEC-020 e SPEC-021)

- **SPEC-020** (mensagens de credencial da tool): `internal/mcpserver/server.go`
  (`handler`, perto de `secretFields`/`cliOnly`) e `docs/servidor-mcp*`;
  possível `internal/catalog/catalog.go`, se mexer em `params`.
  Funções diferentes; conflito de texto provável só se ambas mexerem no
  mesmo trecho de `handler`.
- **SPEC-021** (Swagger 2.0 `formData`/`consumes`): `internal/invoke/form.go`
  e `internal/spec` (se tocar `form.go`, não só `swagger2.go`),
  `internal/catalog/catalog.go` (laço de `BodyForm` em `Build`, se o tipo do
  corpo mudar ali) e `docs/specs/SPEC-017-form-urlencoded/spec.md` (emendas
  de 34 a 40, perto das de 47 e 48).
- **As três**: `docs/specs/README.md` (índice).
- Ordem sugerida: quem entra depois rebaseia; nenhum desenho depende do
  outro.

## Alternativas descartadas

- **Tirar o retorno cedo de `dropProps` e comparar por `SecretName` dentro
  dela**: copia todo campo `$ref` para fora de `$defs` (quebra 05 e 10) e
  põe a regra de caixa em dois lugares.
- **Reusar `Field.Secret` para o campo inteiro**: a CLI o usa
  (`cmd/generated.go`) e passaria a mascarar `creds` inteiro, contra 09.
- **Marcar o campo em `formPlan.secret`**: muda o mascaramento da CLI.
- **Recusar no `handler` da `mcpserver`**: a regra sairia do `invoke`, onde
  já está a de SPEC-017-47.
- **Campo novo em `invoke.Input`**: `invoke_test.go` fixa a lista
  (SPEC-022-10).

## Riscos

- **`TestFormSenhaAninhadaExemploECiclo`** tem `enum` com a senha em todo
  item de `creds`: pela decisão 3, `creds` sai da tool. O teste só exige
  `"user"` em algum lugar (vem de `ciclo`) e a descrição com
  `creds/password` (vem de `secretFields`), então deve passar sem mudança.
  Sinal: falha nesse teste; não alterar o teste, voltar à sessão principal.
- **Ciclo em `anyOf`/`oneOf`** tratado como "não exige": um componente
  recursivo com a senha em todo ramo real não vira senha, só perde a chave.
  Sinal: teste do ciclo em `internal/spec`.
- **Chave por grafia exata em `dropProps`**: se `Keys` deixar de fora uma
  grafia, ela fica no schema. Sinal: teste de 04 com o JSON inteiro.
- **Conflito de merge** com SPEC-020/021 nos arquivos acima.
- **CLI de hoje diferente do que a spec supõe.** SPEC-022-09 diz "não
  muda": a CLI valida contra o `const` inteiro. Se a caracterização (T01)
  mostrar que um `creds` diferente do `const` não é recusado na `main` (ex.:
  a validação do corpo não aplica o `const`), a tarefa para e volta à sessão
  principal: 09 deixaria de ser "sem mudança".

## Decidido pelo Ian em 2026-12-30

Opção (A), a recomendação. T07 desbloqueada.

**1. Senha do `enum` em erro de validação da tool, na 3.0.** Caso parcial
(SPEC-022-13) numa spec 3.0: `creds` segue na tool e, com valor fora do
`enum`, o validador da `kin-openapi` 3.0 responde `value is not one of the
allowed values [...]` com os itens, e a senha de algum deles vai ao
resultado da tool. Na 3.1 (02, 13, 14) a mensagem é `'const' failed` ou
`'enum' failed`, sem valor (lido, não executado; os testes de T04 e T06
confirmam, e se falharem a opção (A) passa a valer também para a 3.1). A
spec diz "Nenhum resultado de tool dessa operação traz o valor
da senha do `const`, nem em erro de validação", mas SPEC-022-08 só cobre as
operações de 01, 12 e 15.
(A) Sob `NoSecrets`, o `invoke` guarda os valores de senha achados no schema
do campo e troca o motivo do problema que os contém por um fixo, sem valor
(`the value does not match the schema (allowed values hidden: they carry a
password)`), como `sanitize` já faz com o campo de senha; um teste 3.0 de 13
confere. Uma tarefa (T07), só `internal/invoke/form.go`.
(B) Registrar em "Fora de escopo" da spec e no guia `limitacoes`.
**Recomendação: (A).** Pouco código, no mesmo `sanitize`, e fecha o mesmo
vazamento por outro caminho; a CLI não muda (só sob `NoSecrets`).
