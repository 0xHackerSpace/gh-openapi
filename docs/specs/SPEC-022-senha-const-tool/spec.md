---
id: SPEC-022
titulo: Senha de objeto explodido fora do const no schema da tool
status: implementada
verificacao: automatizada
origem: issue
criado_em: 2026-12-30
atualizado_em: 2026-12-31
implementado_por:
  - internal/spec/form.go
  - internal/catalog/catalog.go
  - internal/mcpserver/schema.go
  - internal/mcpserver/server.go
  - internal/invoke/form.go
---

# SPEC-022 — Senha de objeto explodido fora do const no schema da tool

Issue de origem: 0xHackerSpace/gh-openapi#118.

## Intenção

No corpo `application/x-www-form-urlencoded`, um campo objeto explodido em
`form` manda as propriedades dele como campos de topo; a propriedade de senha
desse objeto (`password`, `client_secret` ou `format: password`) não entra no
schema da tool, e a chamada que a traz é recusada (SPEC-017-47, emenda da
issue #80; SPEC-017-62). O retrabalho 2 da SPEC-017 tirou a chave de senha
também de `example`, `examples`, `default` e `enum` do objeto, porque o
exemplo a punha de volta na tool.

O `const` do objeto (OpenAPI 3.1) ficou de fora: um `const` como
`{"user": "u", "password": "p"}` leva a chave e o valor da senha ao schema
da tool, e diz ao agente que esse é o único valor aceito. É o mesmo vazamento
que o retrabalho 2 fechou, por outra palavra do schema.

Esta spec fecha o `const` com a mesma regra e decide o que a tool faz com uma
operação que, por causa do `const`, só aceita um valor com senha. Os outros
limites conhecidos ficam registrados em "Fora de escopo".

Alternativas descartadas:

- **Tirar o `const` do schema da tool sempre.** Some uma restrição útil em
  objetos sem senha, que não têm problema.
- **Validar a chamada da tool contra o schema sem a senha.** A API exige o
  valor inteiro; a requisição sairia para ser recusada.

## Comportamento esperado

**Schema da tool.** Num campo objeto explodido do corpo urlencoded, o
`const` do objeto aparece no schema da tool sem a chave de senha, como já
acontece com `example`, `examples`, `default` e `enum`. A chave sai haja ou
não propriedade de senha declarada no campo: basta a chave de senha estar no
`const`, no exemplo, no `default` ou no `enum` (questão 2). Vale também para
o `const` dos ramos `anyOf` e `oneOf` do campo (o "ou null"): a chave sai de
cada ramo que a tem, e só dele (decisão 4). `const` sem chave de senha, e
`const` de campo que não é objeto explodido, não mudam. No `enum`, a chave
sai de cada item que a tem; os itens sem ela não mudam (decisão 3).

**Chamada pela tool** (questão 1). Um `const` com a chave de senha só é
satisfeito com a senha, que a tool não recebe: o campo, quando informado, só
pode ir pela CLI. Pela decisão 1, o campo é tratado como a senha de
SPEC-017-47 e 48. O mesmo vale quando todo item do `enum` do campo traz a
chave de senha (decisão 3), e quando todo ramo `anyOf` ou `oneOf` do campo
exige a senha (decisão 4); com um ramo que não a exige (ex.: o `null` do
campo nulável, ou um ramo objeto sem `const`), o campo não é tratado como
senha e só a chave sai dos ramos que a têm. Campo obrigatório: a tool existe e aparece em
`tools/list`, toda chamada é recusada sem requisição, e o erro e a descrição
dizem que a operação só roda pela CLI, com o comando gerado. Campo opcional:
o campo sai do schema da tool, a descrição diz que só a CLI o envia, a tool
envia sem ele, e a chamada que o traz é recusada sem requisição.

_Emenda (issue #123, 2027-01-01): a propriedade de senha que conta para a
chave é a de qualquer declaração do campo (com o `enum` numa e o
`pin: {format: password}` em outra, todo item com `pin` torna o campo
senha). Ramo `anyOf`/`oneOf` cujo `required` cita a senha sai inteiro do
schema da tool; sem ramo nenhum, `[{not: {}}]`; o "ou null" da 3.1 vira só
`{type: null}`. Se todo ramo `anyOf`/`oneOf` (fora o `null`) exige a
propriedade de senha pelo `required`, ela é obrigatória, e com o campo
obrigatório a operação só roda pela CLI (SPEC-025, decisões 9 e 10).
(Autorizado pelo Ian em 2027-01-01, issue #123.)_

**Valor nunca no resultado.** Nenhum resultado de tool dessa operação traz o
valor da senha do `const`, nem em erro de validação.

**Caixa da chave** (questão 2). Pela recomendação, a chave tirada do `const`,
`example`, `examples`, `default` e `enum` é a de senha em qualquer caixa
(`Password`, `PASSWORD`), também quando não é propriedade declarada, como a
regra de nome da SPEC-017-62.

**CLI.** Não muda: o comando gerado e o `call` validam contra o `const`
inteiro, enviam a senha e a mascaram no `--dry-run` e nos erros
(SPEC-017-46).

## Critérios de aceitação

Nos exemplos, numa spec 3.1, o corpo urlencoded tem o campo objeto `creds`,
com as propriedades `user` e `password`, e o `encoding` de `creds` declara
`style: form` e `explode: true` (na 3.1, objeto sem `encoding` vai como JSON
num par e não é explodido, SPEC-017-14). O valor de senha é um sentinela.
Cada critério com `creds` vale com `creds` obrigatório e opcional, salvo
onde diz.

### Schema da tool

- **SPEC-022-01** — Com `const: {"user": "u", "password": <sentinela>}` em
  `creds`, o schema de entrada da tool não contém o sentinela em lugar
  nenhum, nem a chave `password` dentro de `creds`. Pela decisão 1, dois
  casos: com `creds` obrigatório, a operação fica só na CLI (SPEC-022-06) e
  o schema não tem o sentinela nem a chave; com `creds` opcional, o schema
  da tool não tem `creds`.
- **SPEC-022-02** — Com `creds` nulável (`anyOf` ou `oneOf` com `null`) e o
  `const` dentro do ramo objeto, o schema da tool não contém o sentinela nem
  a chave `password`; o ramo objeto mostra o `const` `{"user": "u"}`. Pela
  decisão 4, como o ramo `null` não exige a senha, `creds` não é tratado
  como senha: segue no schema da tool, obrigatório ou opcional, e a
  operação não fica só na CLI.
- **SPEC-022-03** — O mesmo vale com `creds` declarado por `$ref` a um
  componente com o `const`, quando o componente não é usado por outra
  entrada da mesma tool.
- **SPEC-022-04** — Pela questão 2, chave `Password`, `PASSWORD` ou
  `client_secret` em qualquer caixa no `const`, `example`, `examples`,
  `default` ou `enum` de `creds` também sai do schema da tool, declarada ou
  não como propriedade. Vale também quando `creds` não declara nenhuma
  propriedade de senha (ex.: só `user`, com `additionalProperties`).
- **SPEC-022-05** — `const` de objeto sem chave de senha em nenhuma caixa
  aparece no schema da tool como antes desta spec, declare `creds` ou não
  propriedade de senha.

### Chamada pela tool (questão 1)

- **SPEC-022-06** — Com o `const` de SPEC-022-01 e `creds` obrigatório, a
  tool aparece em `tools/list`, e toda chamada é recusada sem requisição (um
  `httptest` confere zero requisições), com erro que diz que a operação só
  roda pela CLI e mostra o comando gerado, como SPEC-017-48.
- **SPEC-022-11** — Com o `const` de SPEC-022-01 e `creds` opcional, a
  chamada da tool sem `creds` é enviada como antes desta spec; a chamada com
  `creds` (qualquer valor) é recusada sem requisição, com erro que diz que
  `creds` só vai pela CLI.
- **SPEC-022-07** — A descrição da tool dessa operação cita a senha com o
  caminho (`creds/password`) e diz que só a CLI a envia; com `creds`
  opcional, diz também que `creds` só vai pela CLI.
- **SPEC-022-08** — Nenhum resultado de tool dessa operação contém o
  sentinela, com qualquer argumento (sem `creds`, `creds` igual ao `const`
  sem senha, `creds` com outro valor).

### `enum` e ramos (decisões 3 e 4)

- **SPEC-022-12** — Com `enum` em `creds` em que todo item traz a chave
  `password` com um sentinela, e sem `const`, valem SPEC-022-01, 06, 07, 08
  e 11 como para o `const`: o schema não contém sentinela nem chave; com
  `creds` obrigatório, a operação fica só na CLI; com `creds` opcional,
  `creds` sai do schema da tool.
- **SPEC-022-13** — Com `enum` em `creds` em que só parte dos itens traz a
  chave `password`, a chave sai desses itens, os outros aparecem como
  antes, nenhum sentinela aparece no schema, e `creds` não é tratado como
  senha: segue no schema da tool, e a operação não fica só na CLI.
- **SPEC-022-14** — Com `creds` em `oneOf` (e, num segundo caso, `anyOf`)
  de dois ramos objeto, só um com `const` que traz a senha: a chave sai do
  `const` desse ramo, o outro ramo aparece como antes, nenhum sentinela
  aparece no schema, e `creds` não é tratado como senha.
- **SPEC-022-15** — Com `creds` em `oneOf` (e, num segundo caso, `anyOf`)
  de dois ramos objeto, ambos com `const` que traz a senha: valem SPEC-022-01,
  06, 07, 08 e 11 como para o `const` de topo.

### CLI e compatibilidade

- **SPEC-022-09** — Pelo comando gerado e pelo `call`, `creds` igual ao
  `const` é enviado; valor diferente é recusado sem requisição; no
  `--dry-run` e nos erros, a senha informada sai mascarada (SPEC-017-46).
- **SPEC-022-10** — Os testes da SPEC-017 passam sem mudança; `go.mod` e
  `go.sum` sem diff contra a `main`.

## Compatibilidade

Mudanças para quem usa a extensão hoje (`main` em 3e5468d), só em corpo
urlencoded com objeto explodido cujo schema declara propriedade de senha ou
traz chave de senha no `const`, exemplo, `default` ou `enum`:

- O `const` do objeto no schema da tool perde a chave de senha.
- Pela decisão 3, `enum` com a senha em todo item faz o campo ser tratado
  como senha, como o `const`.
- Pela decisão 4, `oneOf`/`anyOf` com a senha no `const` de todo ramo faz o
  campo ser tratado como senha; com a senha só em parte dos ramos, só a
  chave sai desses ramos.
- Pela questão 1, com o campo obrigatório, a operação passa a ser só pela
  CLI na tool; hoje a tool já não consegue enviá-la (a chamada com a senha é
  recusada, e sem ela falha na validação do `const`), então nada que
  funcionava deixa de funcionar. Com o campo opcional, o campo sai do schema
  da tool; a chamada sem ele segue funcionando, e a chamada com ele, que
  hoje já falha, passa a ser recusada com a orientação para a CLI.
- Pela questão 2, chaves de senha em outra caixa saem também de `example`,
  `examples`, `default` e `enum`.
- CLI: nada muda.

## Fora de escopo

Limites conhecidos, registrados para não parecerem esquecimento. Neles, o
que fica é o texto da senha visível no schema da tool (no caso dos ramos
irmãos, também no motivo do erro de validação); nenhum faz a tool enviar
senha:

- **Chave mais funda.** Chave de senha dentro de um objeto aninhado no
  `const`, exemplo ou `default` (ex.: `{"meta": {"password": "x"}}`). Objeto
  com propriedade objeto em `form` explodido é recusado antes do envio
  (SPEC-017-28), então ali não há campo de senha no fio a proteger.
- **`allOf` do campo.** Propriedade de senha declarada num ramo `allOf` de
  `creds` segue no schema da tool (já registrado nas Notas de estado da
  SPEC-017), e o `const` ou exemplo desse ramo também; a chamada que a traz
  segue recusada (SPEC-017-47).
  _Emenda (issue #123, 2026-12-31): tratado pela SPEC-025. (Autorizado pelo
  Ian em 2026-12-31, issue #123.)_
- **`$ref` a componente fora do caminho tratado.** Componente com a senha
  alcançado por `allOf`, `not`, `items`, `additionalProperties`, `if`,
  `then`, `else` ou `prefixItems`, ou usado por outra entrada da mesma tool,
  segue inteiro em `$defs`.
  _Emenda (issue #123, 2026-12-31): `allOf` sai desta lista; o componente
  alcançado por ramo `allOf` do campo é tratado pela SPEC-025. (Autorizado
  pelo Ian em 2026-12-31, issue #123.)_
- **`$ref` com `const` ou `enum` ao lado, na 3.1.** Um `creds` escrito como
  `{$ref: '#/components/schemas/Creds', const: {user: u, password: <s>}}`
  vira, na `kin-openapi`, um `allOf` com o `$ref` e um ramo novo com o
  `const`; como no `allOf` do campo, o campo não é tratado como senha e o
  valor aparece no `tools/list`. A chamada da tool com `creds` segue
  recusada pela validação (`'const' failed`, sem o valor) e não envia a
  senha. Vai para a issue #123.
  _Emenda (issue #123, 2026-12-31): tratado pela SPEC-025. (Autorizado pelo
  Ian em 2026-12-31, issue #123.)_
- **Ramos irmãos no corpo, na 3.0.** Quando dois ramos `allOf`, `anyOf` ou
  `oneOf` do corpo declaram `creds` com `enum` diferentes, só o primeiro
  conta para esconder o motivo do erro de validação da tool; a senha do
  `enum` do outro ramo pode aparecer nesse motivo (lido, não verificado).
  Nenhum faz a tool enviar a senha. Vai para a issue #123.
  _Emenda (issue #123, 2026-12-31): tratado pela SPEC-025 (o motivo fica
  escondido; o campo não vira senha pelos ramos do corpo). (Autorizado pelo
  Ian em 2026-12-31, issue #123.)_
- Senha citada em texto livre da spec (`description`, `title`).
- Campos que não são de corpo urlencoded (JSON, multipart, parâmetros).

## Questões em aberto

**[RESOLVIDA] 1. O que a tool faz quando o `const` exige a
senha.** Tirar a chave do `const` fecha o vazamento, mas a tool nunca
satisfaz o `const` original.
(A) Só tirar a chave do `const`; a chamada sai da tool, é validada contra o
`const` inteiro e recusada com erro de validação. Com o campo opcional, o
schema anuncia um `const` sem a senha que a validação sempre recusa.
(B) Tratar o campo como senha (SPEC-017-47, 48): obrigatório, a operação fica
só pela CLI (recusa antes de ler argumentos, com o comando gerado);
opcional, o campo sai do schema da tool e a tool envia sem ele.
(C) Tirar o `const` inteiro do schema da tool e deixar a validação recusar a
chamada com o campo.
**Recomendação: (B).** O agente recebe a orientação certa (rodar pela CLI)
em vez de um erro de validação que ele tentaria corrigir, o schema não
anuncia valor impossível, e é a regra que a SPEC-017 já tem para senha. Os
critérios estão escritos por (B) (SPEC-022-01, 06, 07, 11); com (A), 06 e 11
viram "recusada pela validação" e 01 mostra `{"user": "u"}` nos dois casos;
com (C), 01 passa a exigir `creds` sem `const`. SPEC-022-08 vale em todas.

## Decisões do dono

1. **`const` que exige a senha.** (B): o campo é tratado como senha;
   obrigatório, a operação fica só na CLI; opcional, o campo sai do schema da
   tool (SPEC-022-01, 06, 07, 11). Decidido pelo Ian em 2026-12-30.
2. **Caixa diferente.** (A): a chave de senha sai em qualquer caixa,
   declarada ou não (SPEC-022-04). Decidido pelo Ian em 2026-12-30.
3. **`enum` com a senha.** `enum` em que todo item traz a chave de senha é
   tratado igual ao `const` (decisão 1: o campo vira senha; obrigatório, só
   CLI; opcional, sai do schema da tool). Se nem todo item traz, só sai a
   chave dos itens que a têm, como hoje (SPEC-022-12, 13). Decidido pelo Ian
   em 2026-12-30.
4. **`oneOf`/`anyOf` com a senha no `const`.** Se só um ramo tem a senha no
   `const`, a chave sai só desse ramo; o campo é tratado como senha apenas
   quando todos os ramos exigem a senha (SPEC-022-02, 14, 15). Decidido pelo
   Ian em 2026-12-30.
   Consequência aceita: `creds` nulável não é tratado como senha; só a chave
   sai do ramo objeto e a operação segue na tool (SPEC-022-02). Decidido pelo
   Ian em 2026-12-30.

**[RESOLVIDA] 2. Caixa diferente.** Hoje a chave tirada de
exemplos e `default` é a da propriedade declarada, com a mesma caixa. Uma
chave `PASSWORD` não declarada (com `additionalProperties`) fica no schema da
tool, embora a chamada que a traz já seja recusada pela regra de nome
(SPEC-017-62).
(A) Tirar também as chaves de senha em qualquer caixa, declaradas ou não
(SPEC-022-04).
(B) Só a propriedade declarada, como hoje; caixa diferente vai para "Fora de
escopo".
**Recomendação: (A).** Segue a regra de nome que a SPEC-017-62 já usa no
envio e fecha o mesmo vazamento sem caso novo. Com (B), SPEC-022-04 sai.

## Emendas necessárias

A fazer quando esta spec for aprovada:

- **SPEC-017-47** (emenda da issue #80): a propriedade de senha sai também do
  `const` do objeto (SPEC-022-01 a 04).
- **SPEC-017-47** e **SPEC-017-48**: pela questão 1, campo cujo `const` exige
  a senha é tratado como campo de senha (fora do schema da tool se opcional;
  operação só pela CLI se obrigatório). O mesmo para `enum` com a senha em
  todo item e para `oneOf`/`anyOf` com a senha no `const` de todo ramo
  (decisões 3 e 4).

## Notas de estado

Rascunho de 2026-12-30 (`produto`), da `main` em 3e5468d.

Ajuste de 2026-12-30 (`produto`), pela revisão do `especialista-openapi`,
aprovado pelo Ian no mesmo dia: a retirada da chave de senha não depende de
propriedade de senha declarada ("Schema da tool", SPEC-022-04, 05,
"Compatibilidade"); hoje `dropProps` (`internal/mcpserver/schema.go`) sai
cedo quando a lista de nomes vem vazia, e `FormSecretProps` vazio não pode
impedir a retirada. SPEC-022-01 virou dois casos testáveis (obrigatório: só
CLI; opcional: fora do schema). Decisões 3 e 4 com SPEC-022-12 a 15.
SPEC-022-02 mudou por causa da decisão 4: `creds` nulável não é tratado
como senha, porque o ramo `null` não exige a senha; só sai a chave do ramo
objeto. A decisão 3 segue o `dropProps` de hoje, que tira a chave de cada
item do `enum` que a tem e deixa os outros.

Lido: `CLAUDE.md`, `docs/specs/README.md`, o modelo, SPEC-017 (critérios 46
a 48, 62, emendas e notas dos retrabalhos 1 e 2). Código lido para situar o
problema (não é o COMO): `dropProps` em `internal/mcpserver/schema.go` tira
as chaves de senha de `properties`, `required`, `example`, `examples`,
`default` e `enum`, só no nível do objeto, com comparação exata de nome, e
desce só por `anyOf` e `oneOf`; `const` não é tratado, e `allOf` não é
percorrido. `FormSecretProps` (`internal/spec/form.go`) só olha `properties`
do topo do campo. No envio, `planForm` (`internal/invoke/form.go`) recusa na
tool qualquer chave de senha pela regra de nome, sem diferenciar caixa.

Não verificado:

- O texto da issue #118: sem `Bash` nesta sessão, `gh issue view` não rodou.
  Os quatro limites vêm do pedido da sessão principal.
- Nada foi executado. Não conferi se o erro de validação de `const` da
  `kin-openapi` repete o valor esperado no resultado da tool; SPEC-022-08
  cobre o caso qualquer que seja a resposta.
- Se o valor do `const` (com a senha) aparece em erro de validação da CLI
  quando o valor informado é diferente: SPEC-022-09 só garante a senha
  informada mascarada, como SPEC-017-46.
- `const` só existe na 3.1; não conferi se a conversão do Swagger 2.0 ou a
  leitura da 3.0 produzem `const` por outro caminho. `enum` de um item com
  a senha fica coberto pela decisão 3 (todo item traz a chave).

Implementada em 2026-12-30 (`implementador`, ramo
`fix/118-senha-const-tool`), com o plano aprovado e a opção (A) da decisão
do plano (T07).

Exercitado (`go vet ./...`, `go vet -tags e2e ./...`, `go test ./...`,
`make vet test build`, `gofmt -l .` vazio, `git diff main -- go.mod go.sum`
vazio; `go test -race` de `internal/mcpserver`, `internal/invoke` e `cmd`,
só local):

- Caracterização (T01) escrita antes da mudança e igual depois:
  SPEC-022-05 em `internal/mcpserver/constsenha_test.go` (`const` sem senha,
  com e sem propriedade de senha, inline e por `$ref`; campo não explodido
  com a senha no `const`, que segue como antes) e SPEC-022-09 em
  `cmd/constsenha_test.go` (comando gerado e `call`, com `const`, `enum` e
  `oneOf`: igual enviado, diferente recusado com `'const' failed` ou
  `'enum' failed` sem requisição, senha informada mascarada no `--dry-run`).
- `spec.FormValueSecrets` em `internal/spec/constsenha_test.go`: `const`,
  `enum` todo e parcial, ramos, nulável, caixa, `format: password` com outro
  nome (`pin`), só `additionalProperties`, ciclo e campo não explodido.
- Pela tool (`internal/mcpserver/constsenha_test.go`, 3.1, `creds`
  obrigatório e opcional): SPEC-022-01, 03, 04, 06, 07, 08, 11, 12 e 15 com
  `const`, `enum`, `oneOf`, `anyOf`, `$ref` e chave `PASSWORD` (JSON inteiro
  de `tools/list` sem o sentinela; chamadas com `{}`, sem `creds`, `creds`
  `{}`, `[]`, `null`, sem senha, com outra senha e com a do `const`; zero
  requisições no obrigatório, só `nome=n` no opcional); SPEC-022-02, 04, 13
  e 14 nos casos parciais (nulável por `anyOf`, `oneOf` e `$ref`, `enum`
  parcial em 3.1 e 3.0, um ramo `oneOf`/`anyOf`, chaves em várias caixas
  sem `const`), com chamadas que não batem sem o sentinela no resultado.
- `internal/invoke/constsenha_test.go`: recusa sob `NoSecrets` com
  qualquer valor e na ordem das chaves junto com SPEC-017-47; a CLI envia o
  `const` e mascara; na 3.0 o motivo que citaria o `enum` com a senha vira
  `allowed values hidden` (T07), e a CLI segue com a mensagem da
  `kin-openapi`.
- Nos casos parciais em 3.1, o erro do validador 2020-12 é `'const'
  failed` ou `'enum' failed`, sem valor (executado; confirma a leitura do
  plano). Os testes foram conferidos quebrando de propósito a retirada do
  `const`, a recusa do `invoke` e o T07: cada um falha.

Desvio do plano: `spec.ValueSecrets` ganhou `Values` (os valores das chaves
de senha achadas), que o `invoke` usa no T07; a regra segue num só lugar, e
o campo chega também a `catalog.Field.ValueSecrets` sem uso lá. Efeito do
T07: um valor de senha do schema curto ou que não é texto (`"x"`, `7`)
esconde também o motivo de outro problema da mesma chamada que contenha
esse trecho; só na tool.

_Emenda (issue #118, 2026-12-31): `ValueSecrets.Values` traz só os valores
de senha dos itens do `enum`, o único valor que o validador cita (o legado;
o 2020-12 diz só `'enum' failed` e `'const' failed`, e o legado ignora
`const`). Valores de senha de `example`, `examples`, `default` e `const` não
entram: não chegam ao erro de validação e escondiam o motivo de problema de
outro campo da mesma chamada. O efeito acima fica restrito a valor de senha
de item do `enum`. (Autorizado pelo Ian em 2026-12-31, issue #118.)_

Não verificado: API real com `const` de senha em corpo urlencoded (nem
Mealie nem NetBox têm); cliente MCP real (só o do go-sdk); Swagger 2.0 (não
tem `const`; `enum` de objeto em `formData` não foi exercitado). A CLI na
3.0 continua citando o `enum` inteiro no erro de validação, com a senha do
schema: é a spec que a pessoa já tem, e a CLI não muda (SPEC-022-09).

Retrabalho 1 de 2026-12-31 (`implementador`), pela revisão do `revisor` e
do `seguranca`, aprovado pelo Ian: `Values` só com o `enum` (emenda acima),
com teste em `internal/invoke/constsenha_test.go` (senha só em `example` e
`default` de `creds` não esconde o motivo de outro campo, 3.0 e 3.1; falha
com o código anterior); SPEC-022-09 pela CLI também com `anyOf` e com
`creds` opcional (`cmd/constsenha_test.go`); dois limites novos em "Fora de
escopo" (`$ref` com `const`/`enum` ao lado na 3.1; ramos irmãos no corpo na
3.0), sem teste.
