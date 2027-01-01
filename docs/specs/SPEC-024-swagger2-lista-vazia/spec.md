---
id: SPEC-024
titulo: Swagger 2.0, consumes e produces vazios na operação limpam o global
status: implementada
verificacao: automatizada
origem: issue
criado_em: 2026-12-31
atualizado_em: 2027-01-01
implementado_por:
  - internal/spec/swagger2.go
---

# SPEC-024 — Swagger 2.0: `consumes: []` e `produces: []` na operação limpam o global

Issue de origem: 0xHackerSpace/gh-openapi#124 (achado do
`especialista-openapi` na revisão do PR #122).

## Intenção

No Swagger 2.0, `consumes` e `produces` da operação substituem os globais, e
a lista vazia (`consumes: []`, `produces: []`) limpa o valor global para
aquela operação. A SPEC-021 (decisão 2, SPEC-021-18) já segue essa regra em
operação com `formData`. Nos outros casos a extensão ainda trata a lista
vazia como ausente e herda o global:

- operação com `in: body` e `consumes: []`: o corpo sai no formato do
  `consumes` global (ex.: XML, que é recusado pela SPEC-002-32, ou
  `application/octet-stream`, que vira corpo arquivo pela SPEC-007-28);
- qualquer operação com `produces: []`: a resposta é tratada pelo
  `produces` global. Com global não JSON, a operação não é paginável e o
  GET de coleção pode receber o verbo `get` em vez de `list`.

Esta spec faz a lista vazia na operação valer como "nada declarado", nas
três interfaces, também para `in: body` e para `produces`.

Alternativas descartadas:

- **Manter a herança e só documentar.** Contraria a OAS 2.0 e a regra que a
  SPEC-021 já aplica ao `formData`: a mesma lista vazia teria dois
  sentidos na mesma spec.
- **Passar a enviar `Accept` a partir do `produces`.** Hoje a extensão não
  manda `Accept` sozinha (só o que a pessoa passa em `-H`); mudar isso é
  outra capacidade (ver "Fora de escopo").

## Comportamento esperado

"Lista vazia" é a chave declarada na operação com zero itens. Ela é
diferente da chave ausente: ausente segue herdando o global, como hoje.
"Operação `in: body`" é a operação 2.0 com parâmetro `in: body` (inline, de
`#/parameters` ou do path item).

**`consumes: []` em operação `in: body`** (questão 1). O global é ignorado.
O corpo segue a regra de hoje para operação sem `consumes` na operação e
sem `consumes` global: `application/json` (SPEC-007-19). Isso vale qualquer
que seja o global: JSON com parâmetros, XML, `application/octet-stream`,
curinga ou lista mista. Com schema binário (`format: binary` ou
`type: file`), vale a questão 2.

**`produces: []` na operação** (questões 3 e 4). O global é ignorado. A
resposta é tratada como na operação sem `produces` na operação e sem
`produces` global: como JSON (SPEC-007-22). Tudo o que hoje depende do tipo
da resposta segue daí: o verbo do nome (`list` ou `get`, SPEC-002) e se a
operação é paginável (SPEC-005; flag na ajuda e entrada da tool). Os dois
efeitos só existem em GET; em outro método, `produces: []` não tem efeito
visível conhecido.

**A requisição e o `Accept`.** A extensão não acrescenta `Accept` a partir
do `produces`, nem antes nem depois desta spec. `produces: []` não muda a
requisição, só o tratamento da resposta. O `Accept` dado pela pessoa em
`-H` segue como hoje.

**Ajuda, `show` e tool.** A ajuda do comando gerado, o `show` e a descrição
da tool de uma operação `in: body` com `consumes: []` citam
`application/json` como formato do corpo e não citam os tipos do global. O
efeito de `produces: []` aparece no nome do comando e da tool e na flag e
na entrada de paginação.

**Spec registrada.** A lista vazia vale igual na spec aberta direto e na
registrada e reaberta pelo nome, também com `$ref` externo e com os
arquivos referenciados apagados (SPEC-001-17).

**O que não muda.** `consumes` ou `produces` da operação com itens; chave
ausente na operação (herda o global); operação `formData` (SPEC-021,
inclusive SPEC-021-18); global vazio (`consumes: []` ou `produces: []` no
topo, que já vale como ausente); spec 3.0 e 3.1.

## Critérios de aceitação

Nos critérios, "op" é a chave na operação e "global" a do topo da spec.
Onde não se diz o contrário, os critérios estão escritos pelas
recomendações das questões em aberto.

### `consumes: []` em `in: body`

- **SPEC-024-01** — Operação `in: body` com schema objeto, op
  `consumes: []` e global `[application/xml]`: o envio sai com
  `Content-Type` `application/json` e corpo JSON; não é recusado pela
  SPEC-002-32.
- **SPEC-024-02** — Operação `in: body` com op `consumes: []` e global
  `[application/json; charset=utf-8]`, ou `[application/xml,
  application/json]`, ou `[*/*]`: o `Content-Type` é `application/json`,
  sem parâmetros, igual à mesma operação sem `consumes` na operação e sem
  global.
- **SPEC-024-03** — Questão 2: operação `in: body` com schema `string`
  binário ou `type: file`, op `consumes: []` e global
  `[application/octet-stream]`: o corpo sai JSON (`Content-Type`
  `application/json`, valor validado contra o schema), igual à mesma
  operação sem `consumes` na operação e sem global; não é o corpo arquivo
  da SPEC-007-28.
  _Emenda (issue #124, 2027-01-01): "valor validado contra o schema" segue
  a operação sem `consumes`, que hoje aceita um valor que não é string (por
  exemplo `1`) e o envia; esse ponto fica para a issue #129, e o teste
  confere a igualdade com a operação sem `consumes`, não a recusa.
  (Autorizado pelo Ian em 2027-01-01, issue #124.)_
  _Emenda (issue #129, 2027-01-01): o valor que não é string no corpo
  binário passa a ser recusado, igual na operação sem `consumes`
  (SPEC-028-01, 02); o teste confere a recusa. (Autorizado pelo Ian em
  2027-01-01, issue #129.)_
- **SPEC-024-04** — SPEC-024-01 e 02 valem com o parâmetro `in: body`
  declarado inline, em `#/parameters` e no path item.
- **SPEC-024-05** — Operação `in: body` com op `consumes` com itens, ou sem
  a chave na operação, envia byte a byte o mesmo de antes desta spec
  (SPEC-007-19, 28).
- **SPEC-024-06** — Operação `formData` com op `consumes: []` segue
  SPEC-021-18, sem mudança.

### `produces: []`

- **SPEC-024-07** — GET de coleção (sem operação de item irmã) com resposta
  200 de schema `array`, op `produces: []` e global `[application/xml]`:
  recebe o mesmo verbo e o mesmo nome de comando e de tool da mesma
  operação sem `produces` na operação e sem global (`list`, pela SPEC-002).
- **SPEC-024-08** — GET com resposta de sucesso que declara campo `next`
  ou header `Link` (SPEC-005), op `produces: []` e global
  `[application/xml]`: é paginável; a ajuda do comando gerado mostra as
  flags de paginação e a tool tem a entrada de paginação, como a mesma
  operação sem `produces` nenhum.
- **SPEC-024-09** — Questão 3: SPEC-024-07 e 08 valem sem depender de a
  spec ter, em outras operações, `in: body` ou `formData`; a regra não é
  restrita a operação com corpo.
- **SPEC-024-10** — Op `produces: []` com global `[application/json]`: nome,
  paginação e tratamento da resposta iguais aos de antes desta spec.
- **SPEC-024-11** — Op `produces` com itens, ou sem a chave na operação:
  nome, paginação e tratamento da resposta iguais aos de antes desta spec
  (SPEC-007-22).
  _Emenda (issue #126, 2027-01-01): com resposta `$ref` para
  `#/responses`, a op `produces` com itens deixa de herdar o global; vale a
  SPEC-027. (Autorizado pelo Ian em 2027-01-01, issue #126.)_
- **SPEC-024-12** — Em nenhum caso desta spec a requisição ganha header
  `Accept` que a pessoa não deu; um `httptest` confere a ausência de
  `Accept` nos casos de SPEC-024-01, 07 e 08, pelas três interfaces. Com
  `-H "Accept: ..."` no comando gerado e no `call`, o header vai como dado.

### Três interfaces e saídas

- **SPEC-024-13** — Para os mesmos valores, comando gerado, `call`, tool e
  `--dry-run` produzem a mesma requisição (método, URL, `Content-Type` e
  corpo), conferida por um `httptest` em cada caso de SPEC-024-01 a 04.
- **SPEC-024-14** — A ajuda do comando gerado, o `show` e a descrição da
  tool de uma operação de SPEC-024-01 a 04 citam `application/json` como
  formato do corpo e não citam nenhum tipo do `consumes` global.
- **SPEC-024-15** — A validação antes do envio é a do corpo JSON
  (SPEC-007-18): uma recusa não envia nada, também em `--dry-run`.
  _Emenda (issue #124, 2027-01-01): no corpo binário de SPEC-024-03, um
  valor que não é string passa, como na operação sem `consumes` (issue
  #129). (Autorizado pelo Ian em 2027-01-01, issue #124.)_
  _Emenda (issue #129, 2027-01-01): a exceção do corpo binário deixa de
  valer; a recusa não envia nada, também em `--dry-run` (SPEC-028-09).
  (Autorizado pelo Ian em 2027-01-01, issue #129.)_
- **SPEC-024-16** — Spec com `$ref` externo e com os casos de SPEC-024-01,
  07 e 08, registrada e reaberta pelo nome depois de apagar os arquivos
  referenciados: mesmo resultado da spec aberta direto; a lista vazia não
  vira chave ausente.

### O que não muda

- **SPEC-024-17** — `consumes: []` ou `produces: []` no topo da spec, sem a
  chave na operação: mesmo resultado de antes desta spec.
- **SPEC-024-18** — Spec 3.0 e 3.1: mesmo resultado de antes desta spec.
- **SPEC-024-19** — Os testes existentes passam, salvo os que conferem a
  herança do global com lista vazia na operação, ajustados a esta spec;
  `go.mod` e `go.sum` sem diff contra a `main`.

## Compatibilidade

Mudanças para quem usa a extensão hoje (`main` em 345ba73), só em spec
Swagger 2.0 com lista vazia na operação:

- `in: body` com `consumes: []` e global não JSON: o corpo passa a sair
  JSON. Com global XML, a operação deixa de ser recusada (SPEC-002-32);
  com global `application/octet-stream` e schema binário, deixa de ser
  corpo arquivo (questão 2).
- `in: body` com `consumes: []` e global JSON com parâmetros (ex.:
  `charset`): o `Content-Type` perde os parâmetros.
- `produces: []` com global não JSON: a resposta passa a ser tratada como
  JSON. **O nome do comando e da tool pode mudar** (`get` para `list` num GET
  de coleção com resposta lista), o que quebra scripts, apelidos e clientes
  MCP que usam o nome antigo; e a operação pode passar a ser paginável.
- Ajuda, `show` e descrição da tool deixam de citar o `consumes` global
  nessas operações.
- Nada muda com a chave ausente ou com itens, em `formData`, no global
  vazio, no `Accept` nem em spec 3.x.

## Fora de escopo

- Enviar `Accept` a partir do `produces` (da operação ou global).
- Escolher o formato do corpo por flag ou por `-H Content-Type` além do que
  já existe.
- Aviso no `api add` ou no `show` sobre lista vazia na operação.
- Lista vazia em outras chaves (`schemes`, `security`): `security: []` já
  tem regra própria (SPEC-007, SPEC-016).
- Mudança no `formData` (fica com a SPEC-021).

## Questões em aberto

**[RESOLVIDA] 1. `consumes: []` em operação `in: body`.**
(A) Vale o padrão de "nada declarado": `application/json` (SPEC-007-19),
como a decisão 2 da SPEC-021 faz para `formData`.
(B) Recusar o envio, com mensagem que diz que a operação não declara
formato de corpo; a operação continua com comando e tool.
(C) Enviar o corpo sem `Content-Type`.
(D) Manter como hoje (herda o global).
**Recomendação: (A).** Segue a OAS e a regra que a SPEC-021 já aplica, e
JSON é o padrão que a extensão já usa quando nada é declarado. (B) deixa
sem uso uma operação que a API provavelmente atende; (C) deixa o formato
para o servidor adivinhar. Os critérios estão escritos por (A); com (B),
SPEC-024-01 a 04 viram recusa sem envio; com (C), o `Content-Type` sai dos
critérios 01 a 03 e 13; com (D), a spec fica só com `produces`.

**[RESOLVIDA] 2. `consumes: []` com schema binário em
`in: body`.** Ex.: op `consumes: []`, global `[application/octet-stream]`,
schema `type: string, format: binary`.
(A) Igual à operação sem `consumes` nenhum: pela leitura do código (não
executado), o corpo sai JSON, com o valor validado como string, e não como
arquivo.
(B) Recusar sempre, com mensagem que diz que o corpo binário exige um
`consumes` não JSON.
(C) Manter o corpo arquivo pelo global (exceção à regra da lista vazia).
**Recomendação: (A).** Uma regra só para a lista vazia, sem exceção, e o
comportamento de "sem `consumes`" já existe e é testado. (C) reabre a
herança que esta spec fecha. SPEC-024-03 está escrito por (A); com (B),
vira recusa com essa mensagem; com (C), sai.

**[RESOLVIDA] 3. Alcance de `produces: []`.** A issue cita
`in: body`, mas a herança do `produces` global vale para qualquer operação.
(A) Todas as operações.
(B) Só operações com `in: body`.
**Recomendação: (A).** A resposta não depende do corpo. Os únicos efeitos
conhecidos de `produces` (verbo `list` e paginação) só existem em GET, que
quase nunca tem `in: body`: com (B), `produces: []` ficaria praticamente
sem efeito, e a correção de `produces` perderia o sentido. SPEC-024-09 está
escrito por (A); com (B), SPEC-024-07 a 09 saem.

**[RESOLVIDA] 4. `produces: []` e o tratamento da resposta.**
(A) Resposta tratada como JSON, o padrão de "nada declarado"
(SPEC-007-22), aceitando que o nome de um GET de coleção possa mudar de
`get` para `list` e que a operação possa passar a ser paginável.
(B) Resposta sem formato declarado: não é JSON; sem paginação e sem
`list` pelo tipo da resposta.
(C) Manter como hoje (herda o global).
**Recomendação: (A).** É o padrão que a SPEC-007-22 já define para "nada
declarado", e a mudança de nome só atinge specs com `produces: []` e global
não JSON, caso raro; o arquivo de apelidos (SPEC-002) cobre quem precisa do
nome antigo. Os critérios 07, 08 e 10 estão escritos por (A); com (B),
07 e 08 passam a dizer `get` e não paginável, e 10 muda (global JSON
também deixa de valer); com (C), a spec fica só com `consumes`.

## Decisões do dono

1. **`consumes: []` em operação `in: body`.** (A): vale o padrão de "nada declarado", `application/json` (SPEC-007-19), como a decisão 2 da SPEC-021 faz para `formData` (SPEC-024-01 a 04). Decidido pelo Ian em 2026-12-31.
2. **`consumes: []` com schema binário em `in: body`.** (A): igual à operação sem `consumes` nenhum, sem exceção para a lista vazia (SPEC-024-03). Decidido pelo Ian em 2026-12-31.
3. **Alcance de `produces: []`.** (A): vale em todas as operações, não só nas com `in: body` (SPEC-024-09). Decidido pelo Ian em 2026-12-31.
4. **`produces: []` e o tratamento da resposta.** (A): a resposta é tratada como JSON, o padrão de "nada declarado" (SPEC-007-22). Aceita-se que um GET de coleção mude de `get` para `list` e passe a ser paginável quando o global não é JSON (SPEC-024-07, 08, 10). Decidido pelo Ian em 2026-12-31.
5. **Resposta por `$ref` para `#/responses`.** O `produces: []` da operação vale também quando a resposta é `$ref` para `#/responses` (inclusive `$ref` externo que o `bundle` leva para lá); hoje a biblioteca usa o `produces` global (`openapi2_conv.go:106`) e o `fixResponses` pula ref (SPEC-024-07, 08, 16). Decidido pelo Ian em 2026-12-31, após a conferência do `especialista-openapi`; prevalece sobre o texto do critério citado.

## Emendas necessárias

A fazer quando esta spec for aprovada, no formato
`_Emenda (issue #124, AAAA-MM-DD): ... (Autorizado pelo Ian em AAAA-MM-DD, issue #124.)_`:

- **SPEC-007-19**: `consumes: []` na operação `in: body` limpa o global; vale
  a regra de "sem nenhum" (SPEC-024-01 a 03).
- **SPEC-007-22**: `produces: []` na operação limpa o global; a resposta é
  tratada como JSON (SPEC-024-07 a 09).
- **SPEC-007-28**: não vale com `consumes: []` na operação (SPEC-024-03).
- **SPEC-002-32**: operação `in: body` com `consumes: []` e global só não
  JSON deixa de ser recusada (SPEC-024-01).
- **SPEC-021-12** e o parágrafo "O que não muda" da SPEC-021: `in: body` com
  `consumes: []` passa a seguir a SPEC-024.
- **SPEC-007, "Fora de escopo", item XML** (linhas 358-362, "vale para
  `in: body`"): com `consumes: []` na operação `in: body`, o corpo sai JSON
  (SPEC-024-01).

Documentação que muda junto (fora de `docs/specs/`, o plano atualiza):
`docs/swagger2.md` e `docs/swagger2.pt-BR.md`, nos itens de corpo `in: body`
e de resposta (no pt-BR, linhas 14-15, 46-47 e 70-72), passam a dizer que
`consumes: []` e `produces: []` na operação limpam o global em qualquer
operação.

## Notas de estado

Implementada em 2027-01-01 (`implementador`), sobre a `main` em ecb7763.
`internal/spec/swagger2.go`: `fixBody` herda o `consumes` global em
`in: body` só com a chave ausente; `fixResponses` sai cedo com `produces`
da operação não nulo e, com `produces: []`, troca cada resposta `$ref` para
`#/responses` por uma cópia sem `Ref` com o conteúdo da mesma resposta
inline (o componente não muda; a entrada de `#/responses` que é apelido
de outra, local ou juntada de `$ref` externo pelo bundle, é seguida até a
resposta com conteúdo, com guarda contra ciclo); `keepEmptyConsumes` virou `keepEmptyLists`
e mantém também `produces: []` no instantâneo regravado.

Exercitado por teste (`go test`, `-race` em `cmd`, `invoke`, `mcpserver`):
01 a 19. Testes: `internal/spec/lista_vazia_test.go`,
`cmd/lista_vazia_test.go`, `internal/mcpserver/lista_vazia_test.go`; fixtures
`testdata/swagger2-lista-vazia-global.yaml` e
`testdata/swagger2-lista-vazia-split/`. Teste existente ajustado: só
`internal/invoke/formdata_consumes_test.go:121` (`bVazio` passa a JSON).
Pela emenda de 03 e 15, o valor não string no binário passa igual à
operação sem `consumes` (issue #129). Depois, a SPEC-028 mudou isso: o
valor não string passa a ser recusado (emendas de 03 e 15 da issue #129).

Não exercitado: e2e (Mealie e Gitea; se a spec do Gitea tiver lista vazia
na operação, um nome pode mudar de `get` para `list`); API real com lista
vazia na operação; clientes MCP reais com nome de tool mudado. SPEC-024-16
na CLI compara a spec registrada com os valores esperados, e a igualdade
com a spec aberta direto é conferida em `internal/spec`. Resposta `$ref`
com `produces` com itens segue herdando o global (issue #126).

Rascunho anterior:

Rascunho de 2026-12-31 (`produto`), da `main` em 345ba73.

Lido: `CLAUDE.md`, `docs/specs/README.md`, o modelo, SPEC-021 inteira,
SPEC-007 (comportamento de corpo e resposta, critérios 18 a 28). Código lido
para situar o problema (não é o COMO): em `internal/spec/swagger2.go`,
`fixBody` só trata `consumes: []` quando a operação tem `formData`; para
`in: body` a lista vazia herda o global. `fixResponses` aplica o `produces`
global sempre que a lista da operação não tem itens, vazia ou ausente. O
instantâneo regravado só preserva `consumes: []` (`keepEmptyConsumes`),
não `produces: []`. Nenhum `Accept` é acrescentado pela extensão (grep em
`cmd/`, `internal/invoke/` e `internal/mcpserver/`: só o repasse do `Accept`
da pessoa no redirect). O tipo da resposta decide o verbo `list`
(`internal/catalog/names.go`) e a paginação (`internal/spec/paging.go`,
usada na ajuda e no schema da tool). O `show` cita formatos do corpo, não
da resposta.

Não verificado:

- O texto da issue #124: sem `Bash`, `gh issue view` não rodou; o escopo vem
  do pedido da sessão principal e do código lido.
- Nada foi executado: a herança do global com lista vazia vem da leitura do
  código, não de teste.
- Se a leitura do 2.0 (`kin-openapi`) distingue `produces: []` de ausente,
  como a SPEC-021 confirmou para `consumes`.
- O que a extensão faz hoje com `in: body` binário sem `consumes` nenhum
  (base de SPEC-024-03): JSON pela leitura de `Format`
  (`internal/spec/upload.go`), não por teste.
- O texto oficial da OAS 2.0 sobre a lista vazia, citado de memória.
- Nenhuma API real com `consumes: []` ou `produces: []` na operação foi
  identificada.
