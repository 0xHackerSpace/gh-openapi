---
id: SPEC-025
titulo: Senha em const ou enum dentro de allOf fora do schema e dos erros da tool
status: implementada
verificacao: automatizada
origem: issue
criado_em: 2026-12-31
atualizado_em: 2027-01-01
implementado_por:
  - internal/spec/form.go
  - internal/mcpserver/schema.go
  - internal/invoke/form.go
  - internal/catalog/catalog.go
---

# SPEC-025 — Senha em const ou enum dentro de allOf fora do schema e dos erros da tool

Issue de origem: 0xHackerSpace/gh-openapi#123.

## Intenção

A SPEC-022 tirou a chave de senha do `const`, `enum`, `example`,
`examples` e `default` de um campo objeto explodido do corpo urlencoded, e
trata como senha o campo cujo `const`, `enum` inteiro ou ramos
`anyOf`/`oneOf` exigem a senha. Dois caminhos ficaram de fora (SPEC-022,
"Fora de escopo") e são o objeto desta spec:

1. **`allOf` do campo, incluindo `$ref` com `const` ou `enum` ao lado, na
   3.1.** Um `creds` escrito como
   `{$ref: '#/components/schemas/Creds', const: {user: u, password: <s>}}`
   chega como um `allOf` com o `const` num ramo (a `kin-openapi` faz isso com
   toda restrição ao lado de `$ref` na 3.1). Ramo `allOf` não é olhado: o
   valor da senha aparece no `tools/list`, e o campo não é tratado como
   senha. A chamada com `creds` é recusada pela validação, sem o valor, e
   não envia a senha. O mesmo vale para um `allOf` escrito à mão na spec,
   em 3.0 ou 3.1.
2. **Ramos irmãos do corpo, na 3.0.** Quando o campo é declarado em mais de
   um ramo `allOf`, `anyOf` ou `oneOf` do corpo, só a primeira declaração
   conta para esconder o motivo do erro de validação da tool. A senha de um
   `enum` de outra declaração pode aparecer nesse motivo (lido, não
   verificado). Nenhum dos dois casos faz a tool enviar a senha.

O problema é de vazamento para o agente: um texto de senha da spec chega ao
cliente MCP, no `tools/list` ou num resultado de tool. A CLI não muda.

Alternativas descartadas:

- **Tirar todo `allOf` do schema da tool.** Some restrição útil de campos
  sem senha, e o `$ref` com `description` ou `maxLength` ao lado, comum na
  3.1, perderia a restrição.
- **Esconder o motivo de todo erro de validação de campo objeto explodido
  na tool.** Fecha o caso 2 sem olhar ramos, mas tira do agente o motivo de
  erros que não têm senha nenhuma.

## Comportamento esperado

**Regra do `allOf` do campo** (questão 1). `allOf` exige que o valor
satisfaça todo ramo. Por isso, ao contrário de `anyOf`/`oneOf` (SPEC-022,
decisão 4), basta **um** ramo `allOf` exigir a senha (`const` com a chave,
ou `enum` com a chave em todo item) para o campo exigir a senha. A regra se
compõe com a da SPEC-022 em qualquer profundidade: um `allOf` dentro de um
ramo `anyOf` torna esse ramo exigente; um `anyOf` dentro de um ramo `allOf`
só o torna exigente se todo ramo do `anyOf` exige.

**Schema da tool.** A chave de senha (pelo nome, em qualquer caixa, ou por
ser propriedade de senha declarada, como na SPEC-022) sai do `const`,
`enum`, `example`, `examples` e `default` também dentro de ramos `allOf` do
campo, em qualquer profundidade, junto com os ramos `anyOf` e `oneOf` que a
SPEC-022 já cobre. Pela questão 2, a propriedade de senha declarada num
ramo `allOf` do campo também sai do schema da tool, com o nome dela em
`required` daquele ramo. Ramos sem senha e campos que não são objeto
explodido não mudam.

**Chamada pela tool.** Campo que exige a senha pela regra acima é tratado
como a senha da SPEC-017-47 e 48 e da SPEC-022 (decisão 1): obrigatório, a
operação fica só na CLI; opcional, o campo sai do schema da tool, e a
chamada que o traz é recusada sem requisição. Com a senha só em parte dos
itens do `enum` de um ramo `allOf`, só a chave sai desses itens, e o campo
segue na tool.

**Motivo do erro na tool** (questão 3). Quando o corpo declara o mesmo
campo em mais de um lugar (no topo e em ramos `allOf`, `anyOf` ou `oneOf`
do corpo, em qualquer profundidade), os valores de senha dos itens do
`enum` de **todas** essas declarações contam para esconder o motivo do erro
de validação da tool, como a SPEC-022 faz para a primeira. Continua valendo
a emenda da issue #118: só valor de item de `enum` esconde motivo; valor de
`const`, `example`, `examples` e `default` não. Pela recomendação da
questão 3, um ramo do corpo que exige a senha não faz o campo ser tratado
como senha: só o motivo do erro fica escondido.

**Valor nunca no resultado.** Nenhum resultado de tool traz valor de senha
do schema vindo de ramo `allOf` do campo ou de outra declaração do campo
nos ramos do corpo.

**CLI.** O comando gerado e o `call` validam contra o schema inteiro,
enviam a senha e a mascaram no `--dry-run` e nos erros (SPEC-017-46,
SPEC-022-09). A máscara passa a cobrir a propriedade de objeto explodido
que qualquer declaração do campo tem como senha (retrabalho 1): mascara
tudo o que mascarava antes, e mais.

## Critérios de aceitação

Nos exemplos, o corpo urlencoded tem o campo objeto `creds`, explodido em
`form` (na 3.1, o `encoding` de `creds` declara `style: form` e
`explode: true`; na 3.0 é o padrão). O componente `Creds` tem `user` e,
onde o critério diz, `password`. O valor de senha é um sentinela. Cada
critério com `creds` vale com `creds` obrigatório e opcional, salvo onde
diz. "Tratado como senha" é o comportamento de SPEC-022-01, 06, 07, 08 e
11: obrigatório, a operação fica só na CLI; opcional, `creds` sai do schema
da tool e a chamada que o traz é recusada sem requisição.

### `$ref` com `const` ou `enum` ao lado (3.1)

- **SPEC-025-01** — Com `creds: {$ref: Creds, const: {user: u, password:
  <sentinela>}}`, o JSON inteiro de `tools/list` não contém o sentinela, e
  `creds` é tratado como senha. Vale com `Creds` com e sem a propriedade
  `password` declarada.
- **SPEC-025-02** — Com `creds: {$ref: Creds, enum: [...]}` em que todo
  item traz a chave `password` com um sentinela, vale SPEC-025-01.
- **SPEC-025-03** — Com `creds: {$ref: Creds, enum: [...]}` em que só parte
  dos itens traz a chave `password`, `tools/list` não contém o sentinela, a
  chave sai desses itens, os outros aparecem como antes, e `creds` não é
  tratado como senha: segue no schema da tool e a operação não fica só na
  CLI.
- **SPEC-025-04** — Com `creds: {$ref: Creds, const: {user: u}}` (sem chave
  de senha em nenhuma caixa), o schema da tool de `creds` é o mesmo de
  antes desta spec.

### `allOf` escrito no campo (3.0 e 3.1)

- **SPEC-025-05** — Com `creds: {allOf: [{$ref: Creds}, {const: {user: u,
  password: <sentinela>}}]}` na 3.1, e com
  `creds: {allOf: [{$ref: Creds}, {enum: [...]}]}` (todo item com a senha)
  na 3.0 e na 3.1, valem SPEC-025-01 e 02: sem sentinela no `tools/list`, e
  `creds` tratado como senha.
- **SPEC-025-06** — Com `creds` nulável (`anyOf` de `null` e de um ramo
  objeto cujo `allOf` traz o `const` com a senha), `tools/list` não contém
  o sentinela e `creds` não é tratado como senha (o ramo `null` não exige a
  senha, SPEC-022 decisão 4); o ramo objeto aparece sem a chave.
- **SPEC-025-07** — Com `creds: {allOf: [{$ref: Creds}, {oneOf: [A, B]}]}`,
  em que só o ramo `A` tem `const` com a senha, `tools/list` não contém o
  sentinela e `creds` não é tratado como senha; com `A` e `B` ambos com
  `const` com a senha, `creds` é tratado como senha.
- **SPEC-025-08** — Com chave `PASSWORD` ou `client_secret` em qualquer
  caixa no `const`, `enum`, `example`, `examples` ou `default` de um ramo
  `allOf` de `creds`, a chave sai do schema da tool, declarada ou não como
  propriedade (como SPEC-022-04).

### Propriedade de senha declarada em `allOf` do campo (questão 2)

- **SPEC-025-09** — Com `creds: {allOf: [{$ref: Creds}]}` e `Creds` com
  as propriedades `user` e `password`, o schema da tool de `creds` não
  contém a propriedade `password`, nem no ramo, nem em `$defs` alcançado a
  partir de `creds` (quando `Creds` não é usado por outra entrada da mesma
  tool, como SPEC-022-03); a descrição da tool cita `creds/password` e diz que só
  a CLI a envia (SPEC-017-47). Com `password` obrigatória em `Creds` e
  `creds` obrigatório, vale SPEC-017-48 (operação só na CLI).
- **SPEC-025-10** — Com `Creds` só com `user`, o schema da tool de `creds`
  é o mesmo de antes desta spec.

### Ramos irmãos do corpo (3.0)

- **SPEC-025-11** — Numa spec 3.0, com o corpo `type: object` com dois
  ramos `allOf` que declaram `creds`, o primeiro com `enum` sem senha e o
  segundo com `enum` em que os itens trazem a chave `password` com um
  sentinela, nenhum resultado de tool contém o sentinela, com qualquer
  valor de `creds` (igual a um item de cada `enum`, fora dos dois, `{}`,
  `null`).
- **SPEC-025-12** — SPEC-025-11 vale também com `creds` declarado no topo
  do corpo e repetido num ramo `allOf`, e com `creds` declarado em ramos
  `anyOf` e `oneOf` do corpo (corpo com `type: object`).
- **SPEC-025-13** — Nos casos de SPEC-025-11 e 12, o `tools/list` não
  contém o sentinela, e, pela questão 3, `creds` não passa a ser tratado
  como senha por causa do ramo do corpo.
- **SPEC-025-14** — Com as senhas só em `example` ou `default` do `creds`
  de um ramo do corpo, um erro de validação de outro campo da mesma chamada
  mantém o motivo (emenda da issue #118 na SPEC-022).

### Resultado da tool e CLI

- **SPEC-025-15** — Em toda operação dos critérios acima, nenhum resultado
  de tool contém o sentinela, com qualquer argumento (sem `creds`, `creds`
  sem senha, `creds` com outra senha, `creds` com a senha do schema), e a
  chamada recusada não faz requisição (um `httptest` confere).
- **SPEC-025-16** — Pelo comando gerado e pelo `call`, nas mesmas
  operações, `creds` que satisfaz o schema é enviado, valor que não
  satisfaz é recusado sem requisição, e a senha informada sai mascarada no
  `--dry-run` e nos erros, como antes desta spec (SPEC-017-46,
  SPEC-022-09).
- **SPEC-025-17** — Os testes da SPEC-017 e da SPEC-022 passam sem mudança;
  `go.mod` e `go.sum` sem diff contra a `main`.

## Compatibilidade

Mudanças para quem usa a extensão hoje (`main` em 345ba73), só em corpo
urlencoded com campo objeto explodido:

- Pela questão 1, campo cujo ramo `allOf` (inclusive o `$ref` com `const`
  ou `enum` ao lado, na 3.1) exige a senha passa a ser tratado como senha:
  obrigatório, a operação fica só na CLI na tool; opcional, o campo sai do
  schema da tool. Hoje a tool já não consegue enviá-lo (a chamada com a
  senha é recusada, e sem ela falha na validação), então nada que
  funcionava deixa de funcionar.
- A chave de senha sai de `const`, `enum`, `example`, `examples` e
  `default` dos ramos `allOf` do campo.
- Pela questão 2, a propriedade de senha declarada em ramo `allOf` do campo
  sai do schema da tool e entra na descrição.
- Na 3.0, o motivo de erro que citaria o `enum` com senha de outra
  declaração do campo nos ramos do corpo vira o motivo fixo de valores
  escondidos. Efeito aceito na SPEC-022: um valor de senha curto esconde
  também o motivo de outro problema da mesma chamada que o contenha.
- CLI: envia o mesmo; a máscara cobre também a propriedade de senha de
  outra declaração do campo.
- Pela decisão 10, campo obrigatório cujos ramos `anyOf`/`oneOf` todos
  exigem a senha deixa a operação só na CLI. Hoje a tool anuncia
  `[{not: {}}]` e nenhuma chamada passa. Exceção: com um ramo `null` entre
  os ramos (3.1, `type: [object, "null"]`), a base 4711f19 aceitava
  `creds: null` e enviava o corpo sem `creds` (conferido num teste local
  descartado); passa a ser só CLI, como o "ou null" de um ramo só já era.

## Fora de escopo

- **Chave mais funda**, **`$ref` a componente usado por outra entrada da
  mesma tool**, senha em texto livre e campos que não são de corpo
  urlencoded: seguem como na SPEC-022 ("Fora de escopo").
- **`$ref` a componente alcançado por `not`, `items`,
  `additionalProperties`, `if`, `then`, `else` ou `prefixItems`**: segue
  fora; só o `allOf` sai da lista da SPEC-022.
- **Tratar como senha pelos ramos do corpo** (questão 3): um ramo `allOf`,
  `anyOf` ou `oneOf` do corpo que exige a senha não muda o schema da tool
  nem manda a operação para a CLI; só esconde o motivo do erro.
- **Campos do corpo declarados só em ramos.** O schema da tool de corpo
  urlencoded só lista os campos do topo do corpo (SPEC-017, Notas de
  estado); isso não muda.
- **`example` e `default` ao lado de `$ref` na 3.1.** A `kin-openapi` os
  aplica na cópia do componente, não num ramo `allOf`; já estão cobertos
  pela SPEC-022.
- **`dependentRequired` e `dependentSchemas`.** A senha exigida por essas
  palavras não conta para tratar o campo como senha (decisão 8).
- **CLI na 3.0.** O erro de validação da CLI continua citando o `enum`
  inteiro, com a senha do schema: é a spec que a pessoa já tem
  (SPEC-022-09).

## Questões em aberto

**[RESOLVIDA] 1. Ramo `allOf` que exige a senha faz o campo ser
senha.** Tirar a chave fecha o vazamento no `tools/list`; falta decidir o
que a tool faz com o campo.
(A) Basta um ramo `allOf` exigir a senha para o campo ser tratado como
senha (SPEC-022 decisão 1): obrigatório, só CLI; opcional, sai do schema.
(B) Só tirar a chave dos ramos; o campo segue na tool, e a chamada é
recusada pela validação, como hoje.
**Recomendação: (A).** É a mesma regra da SPEC-022 para o `const` de topo,
lida pela semântica do `allOf` (todo ramo vale, então um basta); o agente
recebe a orientação para a CLI em vez de um erro que tentaria corrigir, e
o schema não anuncia um valor impossível. Os critérios estão escritos por
(A); com (B), SPEC-025-01, 02, 05 e 07 (segundo caso) viram "`creds` segue
no schema sem a chave e a chamada é recusada pela validação, sem o
sentinela", e SPEC-025-15 continua valendo.

**[RESOLVIDA] 2. Propriedade de senha declarada em ramo `allOf`
do campo.** Limite antigo (SPEC-017, Notas de estado; SPEC-022, "Fora de
escopo"): a chave `password` de `Creds` aparece no schema da tool, sem
valor; a chamada que a traz já é recusada.
(A) Entra: a propriedade sai do schema da tool, como a de `properties` do
campo (SPEC-025-09, 10).
(B) Fica fora; só valores (`const`, `enum`, exemplos, `default`) saem.
**Recomendação: (A).** É o mesmo percurso dos ramos `allOf` que o caso 1
exige, e o `$ref` da 3.1 com restrição ao lado leva o componente para
dentro de um `allOf`; sem (A), a chave fica visível nesses casos, embora o
valor não. Com (B), SPEC-025-09 e 10 saem e, nos critérios 01, 05 e 07, o
firme é "sem sentinela"; a chave pode aparecer.

**[RESOLVIDA] 3. Ramos do corpo que exigem a senha.**
(A) Só esconder o motivo do erro: os valores de senha dos itens do `enum`
de toda declaração do campo contam (SPEC-025-11 a 14).
(B) Também tratar o campo como senha quando um ramo `allOf` do corpo o
declara com a senha exigida.
**Recomendação: (A).** Fecha o vazamento da issue com o menor efeito: o
`tools/list` desses corpos não mostra os ramos, e nenhuma API real
conhecida (Mealie, NetBox) tem essa forma. Com (B), entram critérios de
"tratado como senha" para corpo com `allOf`, e "Fora de escopo" perde o
item correspondente.

## Decisões do dono

1. **Ramo `allOf` que exige a senha.** (A): basta um ramo `allOf` exigir a senha para o campo ser tratado como senha, pela decisão 1 da SPEC-022: obrigatório, só CLI; opcional, sai do schema da tool (SPEC-025-01, 02, 05, 07). Decidido pelo Ian em 2026-12-31.
2. **Propriedade de senha declarada em ramo `allOf` do campo.** (A): entra; a propriedade sai do schema da tool, como a de `properties` do campo (SPEC-025-09, 10). Decidido pelo Ian em 2026-12-31.
3. **Ramos do corpo que exigem a senha.** (A): só escondem o motivo do erro; os valores de senha dos itens do `enum` de toda declaração do campo contam, e o campo não vira senha (SPEC-025-11 a 14). Decidido pelo Ian em 2026-12-31.
4. **Caso 3.1 nos erros.** Os critérios SPEC-025-11 a 13 valem também na 3.1: corpo com `$ref` e `enum`, sem `const`, cai no validador legado, que cita o `enum` inteiro. Decidido pelo Ian em 2026-12-31, após a conferência do `especialista-openapi`; prevalece sobre o texto do critério citado.
5. **Recusa atual na primeira declaração do corpo.** A recusa "só CLI" que `internal/invoke/form.go:83` já faz, quando a primeira declaração num ramo do corpo exige a senha, continua (SPEC-025-13). Decidido pelo Ian em 2026-12-31, após a conferência do `especialista-openapi`; prevalece sobre o texto do critério citado.
6. **`required` em outro ramo `allOf`.** O `required: [password]` de qualquer ramo `allOf` do campo conta, por exemplo `{$ref: Creds, required: [password]}` na 3.1: a propriedade sai do schema da tool e vale a SPEC-017-48 (SPEC-025-09). Decidido pelo Ian em 2026-12-31, após a conferência do `especialista-openapi`; prevalece sobre o texto do critério citado.
7. **Ramos `anyOf` do corpo (SPEC-025-12).** O caso `anyOf` do corpo não vaza na `main` (o validador diz só `doesn't match any schema from "anyOf"`): o teste dele fica como guarda, não como comportamento novo. Decidido pelo Ian em 2027-01-01.
8. **`dependentRequired` e `dependentSchemas`.** Ficam em "Fora de escopo". Decidido pelo Ian em 2027-01-01.
9. **Escolhas do retrabalho 1.** Aceitas as três: com o `enum` na primeira declaração do campo e o `pin: {format: password}` em outra, o campo vira senha; sem ramo `anyOf`/`oneOf` que sobre, a lista vira `[{not: {}}]`; o "ou null" da 3.1 com o objeto que exige a senha vira só `{type: null}`. Emendas na SPEC-017-47 e na SPEC-022. Decidido pelo Ian em 2027-01-01.
10. **Todo ramo exige a senha.** Campo cujos ramos `anyOf` (ou `oneOf`) todos exigem a propriedade de senha pelo `required` (direto ou por `allOf` dentro do ramo; o ramo `null` não conta) tem a senha exigida: obrigatório, a operação fica só na CLI (SPEC-017-48). Só alguns ramos: o ramo que a exige sai e o campo segue na tool. Decidido pelo Ian em 2027-01-01.

## Emendas necessárias

A fazer quando esta spec for aprovada:

- **SPEC-017-47**: a chave e a propriedade de senha saem também dos ramos
  `allOf` do campo (SPEC-025-01 a 10, conforme as questões 1 e 2).
- **SPEC-017-48**: campo com ramo `allOf` que exige a senha é tratado como
  campo de senha (questão 1).
- **SPEC-022, "Fora de escopo"**: os itens "`allOf` do campo", "`$ref` com
  `const` ou `enum` ao lado, na 3.1" e "Ramos irmãos no corpo, na 3.0"
  passam a apontar para a SPEC-025; `allOf` sai da lista de "`$ref` a
  componente fora do caminho tratado".
- **SPEC-017, Notas de estado**: o limite "dentro de `allOf` do campo,
  segue no schema" passa a apontar para a SPEC-025 (se a questão 2 for
  (A)).
- **SPEC-017-47** (retrabalho do PR #128): o ramo `anyOf`/`oneOf` do
  campo cujo `required` cita a senha sai inteiro do schema da tool, em vez
  de só perder o nome do `required` (decisão 9). Feita em 2027-01-01, com a
  da SPEC-017-48 (decisão 10) e a da SPEC-022.

## Notas de estado

Rascunho de 2026-12-31 (`produto`), da `main` em 345ba73.

Lido: `CLAUDE.md`, `docs/specs/README.md`, o modelo, a SPEC-022 inteira e a
SPEC-017 (critérios 46 a 48 e 62, Notas de estado sobre `allOf`). Código
lido para situar o problema (não é o COMO):

- `applyRefSiblings` (`kin-openapi` v0.154.0, `openapi3/loader.go`): na
  3.1, `description`, `default`, `example`, `examples` e outras anotações
  ao lado de `$ref` vão para a cópia do componente; toda outra palavra
  (`const`, `enum`, `properties`...) vira um ramo novo no fim do `allOf`.
  Na 3.0, nada ao lado de `$ref` é aplicado.
- `FormValueSecrets` (`internal/spec/form.go`) desce só por `anyOf` e
  `oneOf`; `FormSecretProps` só olha `properties` do topo do campo;
  `dropPropsIn` (`internal/mcpserver/schema.go`) também não percorre
  `allOf`. O `converter` leva o ramo do `$ref` com irmãos para o lado do
  `$ref` no schema da tool, por isso o `const` aparece no `tools/list`.
- No `invoke` (`internal/invoke/form.go`), `p.prop` devolve a primeira
  declaração do campo (topo, depois `allOf`, `anyOf`, `oneOf`); os valores
  que escondem o motivo (`schemaSecrets`, usados em `sanitize`) vêm só
  dela.
- `formBody` monta a tool só dos campos do topo do corpo; por isso os
  ramos do corpo não aparecem no `tools/list` (lido, não verificado).
- Nenhum teste de `internal/` e `cmd/` fixa o comportamento atual de senha
  em `allOf` do campo (busca por `allOf` nos `*_test.go`): SPEC-025-17 é
  satisfazível. `TestFormAllOfENulo` é de corpo em `allOf` e não muda.

Não verificado:

- O texto da issue #123: sem `Bash` nesta sessão, `gh issue view` não
  rodou. Os dois casos vêm do pedido da sessão principal e da SPEC-022.
- Nada foi executado. A premissa do caso 2 (senha do `enum` de outra
  declaração aparece no motivo do erro na 3.0) segue só lida; os
  critérios 11 a 15 estão escritos pelo resultado, valem qualquer que seja.
- Se a validação da 3.0 ou o Swagger 2.0 convertido produzem essas formas
  por outro caminho.

Implementada em 2026-12-31 (`implementador`, ramo `123-senha-allof-tool`,
da `main` em 345ba73), pelo plano aprovado: `allOfProps`,
`FormSecretProps` e `valueWalk` (`internal/spec/form.go`); `dropPropsIn`
desce em `allOf` e limpa `required` fora do guarda de `properties`
(`internal/mcpserver/schema.go`); `declarations` leva o `enum` de toda
declaração do campo a `addSchemaSecret`, e `cliOnly` segue só pela primeira
(`internal/invoke/form.go`). `catalog.go` e `server.go` sem mudança.

Premissas da T01, rodadas na `main` antes de mudar código (sentinela
omitido): o sentinela aparece no `tools/list` de 01 (`Creds` com e sem
`password`) e de 05; aparece no resultado da tool em 03 (3.1, valor fora do
`enum`: `value is not one of the allowed values [...]`, validador legado) e
em 11/12 com dois ramos `allOf`, topo mais ramo `allOf` e ramos `oneOf`, na
3.0 e na 3.1 (`$ref` e `enum`, sem `const`: legado, decisão 4). Com ramos
`anyOf` do corpo o validador diz só `doesn't match any schema from
"anyOf"`, sem o `enum`, na 3.0 e na 3.1: esse caso de 12 não vaza na
`main` e o teste dele é guarda. Desvio da T01: essa premissa não se
confirmou e a implementação seguiu (o código não depende dela); aceitar o
`anyOf` de SPEC-025-12 como guarda fica para o Ian. O caso 3.1 de 14 cai no
legado (motivo `value must be an integer`, igual ao da 3.0).

Testes (`allofsenha_test.go` em `internal/spec`, `internal/mcpserver`,
`internal/invoke` e `cmd`), escritos antes da mudança. Falham na `main`:
`TestFormValueSecretsAllOf`, `TestFormSecretPropsAllOf`,
`TestAllofSenhaCampoSenha`, `TestAllofSenhaParcial`,
`TestAllofSenhaPropriedade`, `TestAllofSenhaCorpo`,
`TestAllofSenhaVarredura` e `TestAllofSenhaCorpoNoSecrets`. Passam na
`main` por natureza (guarda e caracterização): `TestAllofSenhaCaracterizacao`
(04, 10), `TestAllofSenhaCLI` (16), `TestAllofSenhaPrimeiraDeclaracao`
(decisão 5), `TestAllofSenhaExemploNoRamo` e
`TestAllofSenhaExemploNoRamoNaoEscondeMotivo` (14; conferido por mutação:
com `example` e `default` em `Values`, os dois falham). Os testes da
SPEC-017 e da SPEC-022 passam sem mudança; `go.mod` e `go.sum` sem diff.
`go test -race` de `internal/mcpserver`, `internal/invoke` e `cmd` passou
(só local).

Não verificado: API real com essa forma (Mealie e NetBox não têm); cliente
MCP real (só o do go-sdk); Swagger 2.0 convertido; CI do PR.

Retrabalho 1 do PR #128 (`implementador`, 2026-12-31), pelas revisões de
`seguranca`, `revisor` e `especialista-openapi`:

- Propriedade de senha pelo `format` (sem nome de senha) passa a valer em
  todo ramo do campo (`allOf`, `anyOf`, `oneOf`, em qualquer profundidade) e
  em toda declaração do campo no corpo: `secretProps` e `FormDeclarations`
  (`internal/spec/form.go`), passadas a `FormValueSecrets` pelo catálogo e
  pelo `invoke`. Antes, o `const`/`enum` num ramo `allOf` dentro de
  `oneOf`/`anyOf`, ou o `enum` numa declaração sem `properties` com o
  `pin: {format: password}` em outra, deixava a senha no `tools/list` e no
  motivo do erro. `allOfProps` saiu; `catalog.go` passou a mudar (passa
  as declarações). Efeito, escolha do `implementador` (a confirmar pelo
  Ian frente à decisão 3): com o `enum` na primeira declaração e o
  `pin: {format: password}` só em outra, todo item com `pin` torna o campo
  senha (fora da tool; só CLI). A entrada da tool com `pin` declarado só em
  outra declaração não é recusada como senha: cai na validação do `enum`,
  com o motivo escondido (resíduo, não tratado).
- Basta uma declaração do nome ser de senha (OU), no lugar da primeira:
  `{$ref: Creds, properties: {token: {format: password}}}` na 3.1 tira
  `token` da tool, e o `invoke` recusa e mascara a propriedade explodida
  pelo mesmo critério (`FormSecretProps` somado ao `subProp`).
- `dropPropsIn`: o ramo `anyOf`/`oneOf` cujo `required` (ou o de um ramo
  `allOf` dele) cita um nome retirado sai inteiro; topo e ramo `allOf`
  seguem só sem o nome (decisão 6). Sobrou um ramo: a lista fica com ele.
  Não sobrou nenhum: a lista vira `[{not: {}}]` (nenhum valor sem a senha;
  decisão do `implementador`, fixada em teste). Efeito no "ou null" da 3.1:
  `anyOf: [{objeto com required: [password]}, {type: null}]` vira
  `anyOf: [{type: null}]` (antes a tool anunciava o objeto sem a senha, que
  a validação recusaria). Emenda da SPEC-017-47 pendente (acima).
- Testes novos (T11), que falham na base 3dc60bc:
  `TestAllofSenhaPinEmRamos`, `TestAllofSenhaTokenOu`,
  `TestAllofSenhaRamoRequired` (`internal/mcpserver`),
  `TestAllofSenhaPinOutraDeclaracao` e `TestAllofSenhaTokenOuInvoke`
  (`internal/invoke`), e o subcaso `token ou` de `TestAllofSenhaCLI`
  (`cmd`, máscara `***` no `--dry-run`). Conferido numa cópia de 3dc60bc
  (`git archive`) com os testes novos. Os das SPEC-017, 022 e 025 passam sem mudança.
- Fora: `dependentRequired`/`dependentSchemas` (decisão do Ian).

Não verificado no retrabalho: cliente MCP real; API real com essas formas;
CI do PR.

Retrabalho 2 do PR #128 (`implementador`, 2027-01-01), pela revisão do
`revisor` e pelas decisões 7 a 10:

- `secretProps` (`internal/spec/form.go`) passa a contar como exigido o
  nome que todo ramo `anyOf` (ou todo `oneOf`) do campo exige, pelo
  `required` do ramo, de um `allOf` dele ou de todos os ramos
  `anyOf`/`oneOf` dele, fora o ramo `null`, com guarda de ciclo
  (`everyRequires`, `requiredBy`). `FormSecretProps` devolve esse nome em
  `required`, e `secretFields` (`server.go`) já manda a operação para a CLI
  quando o campo é obrigatório (decisão 10). Só alguns ramos: nada muda.
- Testes novos (T12), que falham na base 4711f19:
  `TestFormSecretPropsTodosRamos` (`internal/spec`) e
  `TestAllofSenhaTodosRamosExigem` (`internal/mcpserver`). Neles, o "ou
  null" de um ramo só já ia para a CLI na base (pelo `withoutNull`) e é
  guarda; o "ou null" entre dois ramos exigentes (3.1) falhava.
  `TestAllofSenhaPinOutraDeclaracao` passou a conferir o motivo ("allowed
  values hidden" ou "only goes through the CLI").
- Guia `servidor-mcp` (`.md` e `.pt-BR.md`), comentário de
  `FormSecretProps`, `plan.md` e as emendas das decisões 9 e 10.

Não verificado no retrabalho 2: propriedade de senha declarada só dentro
de ramos `anyOf`/`oneOf` do campo (sem declaração no topo nem em `allOf`)
segue como entrada da tool, na base e depois (visto num teste local
descartado); não tratado, depende de decisão do Ian. Cliente MCP
real; API real; CI do PR.
