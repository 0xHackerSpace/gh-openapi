---
id: SPEC-015
titulo: discriminator guiando o erro de validação e o MCP
status: implementada
verificacao: automatizada
origem: issue
criado_em: 2026-12-29
atualizado_em: 2026-12-30
implementado_por:
  - internal/spec/discriminator.go
  - internal/invoke/discriminator.go
  - internal/invoke/invoke.go
  - internal/mcpserver/schema.go
---

# SPEC-015 — discriminator guiando o erro de validação e o MCP

Issue de origem: 0xHackerSpace/gh-openapi#99.

## Intenção

Em OpenAPI 3.0 e 3.1, o `discriminator` diz qual propriedade do corpo indica
a variante de uma união (`oneOf` ou `anyOf`). O `component:schemas` o mostra
(SPEC-010-11), mas o erro de validação não o usa de forma uniforme e a tool
MCP não o informa. Com uma união grande, a pessoa ou o agente recebe um erro
genérico, que não diz qual variante foi indicada, que valores a propriedade
aceita nem que campo está errado.

Esta fatia usa o valor da propriedade para escrever o erro e descreve o
discriminador na tool MCP. O `discriminator` é tratado como dica: não muda o
que é aceito ou recusado.

Alternativas descartadas: fazer a variante indicada decidir o aceitar ou
recusar (decisão do Ian, Q1); restringir o schema da tool por variante; e
dependência nova.

## Comportamento esperado

Nesta spec, **união discriminada** é um `oneOf` ou `anyOf` do corpo JSON com
`discriminator` no mesmo schema. **Valor reconhecido** é uma chave do
`mapping` ou o nome do componente de uma variante da união. O destino de uma
chave do `mapping` pode ser um `$ref` ou só o nome do componente.

Um corpo é aceito ou recusado exatamente como antes desta spec. Quando é
recusado numa união discriminada, o erro diz qual variante o valor indica e
que campo dela falhou, sem os problemas das outras. Se a propriedade está
ausente, não é string ou tem valor não reconhecido, o erro lista os valores
reconhecidos. Vale nas posições do corpo de SPEC-015-13, no comando gerado, em
`call` e na tool.

No schema de entrada da tool, o lugar da união diz qual é a propriedade
discriminadora e qual variante cada valor indica, sem restringir o schema.

As regras de validação antes do envio e de texto da spec sem caracteres de
controle são as de SPEC-002-29 a 31 e SPEC-004-41.

## Critérios de aceitação

"Recusado" significa recusado pelas regras de validação anteriores a esta
spec, que não mudam.

### Variante indicada

- **SPEC-015-01** — Com `mapping`, um valor que é chave dele indica o schema
  de destino, escrito como `$ref` ou como nome de componente.
- **SPEC-015-02** — O nome do componente de uma variante a indica mesmo sem
  `mapping`.
- **SPEC-015-03** — Com `mapping` parcial, as variantes fora dele são
  indicadas pelo nome do componente.
- **SPEC-015-04** — Uma variante com chave no `mapping` também é indicada pelo
  nome do componente, salvo quando esse nome é chave de outro destino, caso em
  que vale o `mapping`.
- **SPEC-015-05** — Todo corpo é aceito ou recusado como antes desta spec, na
  mesma versão de spec e interface.
- **SPEC-015-06** — Um corpo recusado sem nenhum problema na variante indicada
  mantém o motivo que tinha antes e passa a nomear a variante indicada.

### Erros

- **SPEC-015-07** — Para o mesmo valor e a mesma variante indicada, um corpo
  recusado em `oneOf` e em `anyOf` traz os mesmos problemas dessa variante.
- **SPEC-015-08** — Um valor recusado que não é objeto (inclusive `null`) tem
  a mesma mensagem de antes.
- **SPEC-015-09** — O erro de um corpo recusado e inválido na variante
  indicada nomeia o valor do discriminador, o schema indicado e cada campo e
  regra violados nele, sem problemas de outras variantes e sem só a frase
  genérica de `oneOf` ou `anyOf`.
- **SPEC-015-10** — O erro de um corpo recusado sem a propriedade
  discriminadora nomeia a propriedade, o caminho da união e todos os valores
  reconhecidos.
- **SPEC-015-11** — O erro de um corpo recusado com valor não reconhecido ou
  que não é string traz a mesma informação de SPEC-015-10.
- **SPEC-015-12** — A lista de valores reconhecidos sai completa, em ordem
  alfabética, sem repetição e sem caracteres de controle ou de formato crus.

### Corpo, campos aninhados e versões

- **SPEC-015-13** — SPEC-015-01 a 12 valem com a união na raiz do corpo, numa
  propriedade, num item de lista, numa parte de `allOf` e dentro da variante
  indicada de outra união discriminada.
- **SPEC-015-14** — O erro de uma união aninhada traz o caminho até o campo,
  com o índice quando há lista (ex.: `pets/1/name`).
- **SPEC-015-15** — Quando a mesma união e o mesmo corpo são recusados em spec
  3.0, em spec 3.1 e em spec 3.1 cujas variantes usam palavras da 2020-12
  (ex.: `const`), o erro traz a mesma variante indicada e, conforme o caso, os
  mesmos campos violados nela ou os mesmos valores reconhecidos.
- **SPEC-015-16** — Os campos apontados na variante indicada seguem as regras
  atuais de validação, inclusive campos `readOnly` obrigatórios omitidos
  (SPEC-004-32) e `pattern` que o RE2 não compila (SPEC-004-27).
- **SPEC-015-17** — Uma união com `discriminator` defeituoso (chave de
  `mapping` que aponta para fora das variantes ou para schema inexistente, ou
  variante sem nome de componente, exceto a que só aceita `null`) tem o mesmo
  erro de antes, e toda chamada que a usa avisa que o `discriminator` foi
  ignorado e por quê: no stderr do comando gerado e de `call`, e no resultado
  da tool (como em SPEC-004-27).

### Interfaces

- **SPEC-015-18** — Comando gerado, `call` e tool trazem os mesmos problemas
  para o mesmo corpo recusado, inclusive com `--dry-run` na CLI.
- **SPEC-015-19** — No schema de entrada da tool, cada união discriminada do
  corpo, na raiz, aninhada ou em `$defs`, traz na descrição o nome da
  propriedade e a variante que cada valor reconhecido indica, sem perder a
  descrição que a spec já tinha ali.
- **SPEC-015-20** — Os textos do `discriminator` na descrição da tool seguem
  SPEC-004-41 para caracteres de controle e de formato.
- **SPEC-015-21** — Fora das descrições de SPEC-015-19 e 20, o schema de
  entrada das tools não muda: o discriminador não restringe nada.
- **SPEC-015-22** — Uma união sem `discriminator` tem o mesmo resultado,
  mensagem e schema de tool de antes.
- **SPEC-015-23** — Um `discriminator` em schema sem `oneOf` nem `anyOf`
  (base de herança por `allOf`) não muda o resultado, a mensagem nem o schema
  da tool, e não gera aviso.

## Fora de escopo

- Mudar o que é aceito ou recusado, inclusive igualar 3.0 e 3.1: um corpo que
  o validador aceita é enviado, ainda que o discriminador indique uma variante
  em que ele seria inválido.
- `discriminator` na base de uma herança por `allOf`, sem `oneOf`/`anyOf`.
  Inclui o `discriminator` de Swagger 2.0, que só existe nessa forma.
- União sob `not`, sob `if`/`then`/`else`, sob `additionalProperties` ou
  dentro de `oneOf`/`anyOf` sem `discriminator`: erro como hoje.
- Parâmetros de path, query e header, corpo `multipart/form-data` e respostas.
- Flags geradas a partir das variantes; `--help` e `show` não mudam.
- `component:schemas`, que segue mostrando a propriedade e o `mapping`
  declarado (SPEC-010-11).
- Trocar o texto de erros de validação que não envolvem união discriminada.
- Dependência nova.

## Emendas necessárias

A fazer na implementação:

- **SPEC-002-29** — em união discriminada, o erro aponta a variante indicada
  pelo valor. Vale também para `call` (SPEC-002-48). O limite conhecido nas
  Notas de estado sobre mensagens da biblioteca ganha a exceção.
- **SPEC-004-12 e 13** — a descrição dentro do schema de entrada passa a
  informar o discriminador.
- **SPEC-004-18** — o erro de união discriminada nomeia a variante ou os
  valores reconhecidos.

## Questões em aberto

Nenhuma. Decidido pelo Ian em 2026-12-29:

1. O discriminator muda só a mensagem de erro, não o que é aceito ou
   recusado.
2. Discriminator defeituoso é ignorado, com aviso.
3. Herança por `allOf` fica fora.
4. Variante com chave no `mapping` aceita também o nome do componente.

## Notas de estado

Rascunho e aprovação em 2026-12-29 (`produto`). Nada implementado nem
executado.

Lido no código da `kin-openapi` v0.154.0 (leitura, sem rodar), para o plano:

- Só o validador embutido (o usado em 3.0) considera o `discriminator`, e só
  em `oneOf`/`anyOf`. O validador 2020-12 não o considera.
- Em spec 3.1, um corpo com `$ref` de componente usa o embutido, salvo se
  houver palavra da 2020-12 (`const`, `if`, `$defs`...) no schema.
- No embutido, o `discriminator` já decide o aceitar ou recusar: com `mapping`
  parcial, o nome implícito é recusado; destino fora das variantes recusa sem
  motivo; propriedade ausente, não string ou desconhecida é recusada sem
  listar os valores. SPEC-015-05 mantém isso.
- Consequência: em spec validada pelo embutido, o nome de componente de
  SPEC-015-03 e 04 pode continuar recusado quando há `mapping`, mesmo
  constando como valor reconhecido. O erro cai em SPEC-015-06.
- Com a variante escolhida, o `oneOf` guarda os erros dela; o `anyOf` os
  descarta e devolve só a frase genérica.

Não verificado:

- O comportamento acima em execução, e o que o validador 2020-12 informa
  sobre a variante que falhou.
- O texto da issue #99 e do OpenAPI: os itens vêm do pedido da sessão
  principal.
- Uniões discriminadas no Mealie e no NetBox: nenhuma medição.
- `mapping` para arquivo externo: a spec gravada internaliza essas
  referências e pode renomear componentes repetidos (`_2`), o que mudaria o
  nome implícito.
- SPEC-011 a 014 não estão nesta árvore de trabalho. `CLAUDE.md` cita a
  `kin-openapi` v0.153.0 e o projeto usa a v0.154.0.

Implementação em 2026-12-30 (`implementador`, issue #99), com testes
automatizados em 3.0, 3.1 que cai no validador embutido e 3.1 com `const`
(2020-12) (`testdata/discriminator-30.yaml`, `-31.yaml`, `-31-2020.yaml`):
`internal/spec`, `internal/invoke`, `internal/mcpserver` e `cmd`. Todos os
critérios SPEC-015-01 a 23 têm teste.

Conferido em execução (T01, `kin-openapi` v0.154.0, antes de mudar código):

- Na união, o `SchemaError` traz `Schema` não nil, com o mesmo ponteiro de
  `Discriminator` do componente, nos dois validadores. `SchemaField` é
  `oneOf`, `anyOf` ou `discriminator`, e `JSONPointer` é o caminho da união
  (`pets/1`, `pets/1/toy`), também no 2020-12, onde o erro da união aparece
  duas vezes (envelope e erro).
- O 2020-12 só valida o corpo quando o schema tem palavra da 2020-12 e
  compila: um `pattern` fora do RE2 em qualquer parte faz o corpo inteiro
  voltar ao embutido. Por isso o `pattern` do fixture ficou em `Gecko`, numa
  união à parte, e não em `Lizard` como no plano.
- A variante validada sozinha pode cair em outro validador que a raiz (em
  3.1 embutido, `Cat` sozinho compila no 2020-12): o texto da regra pode
  mudar entre a mensagem antiga e a nova; o campo e a variante, não.
- `api add` e `spec.Load` aceitam `mapping` com destino inexistente.
- No embutido, o nome implícito com `mapping` parcial é recusado
  (`has invalid value`) e o 2020-12 aceita; o 2020-12 recusa `oneOf` que
  casa duas variantes. Os dois caem em SPEC-015-06.

Achados anteriores a esta spec, mantidos por SPEC-015-05 (dependem do Ian):

- No embutido (3.0 e 3.1 sem palavra da 2020-12), um valor que é chave do
  `mapping` com destino fora das variantes ou inexistente (`liz` em
  `PetBadOutside`, `ghost` em `PetBadMissing`) é recusado pela biblioteca
  com a lista de erros vazia. O achatamento não gera problema e o corpo é
  **enviado**. Agora a chamada avisa que o `discriminator` foi ignorado.
- No 2020-12, `readOnly` obrigatório ausente dentro de `oneOf` (`Lizard`
  sem `id`) recusa o corpo, porque o filtro vem depois da decisão do
  `oneOf` (limite já listado na SPEC-002). A mensagem cai em SPEC-015-06:
  os problemas de outras variantes com o sufixo de `Lizard`.

Formato adotado:

- Sufixo ` ("petType": "dog" indicates Dog)`; união aninhada leva um sufixo
  por nível (`pet/toy/size ... ("kind": "Ball" indicates Ball) ("petType":
  "dog" indicates Dog)`). Valor não reconhecido cortado em 100 caracteres.
- `Quote` é a string JSON do texto passada por `Escape`, como a nota de
  `invisible`: controle e formato saem em `\u` (`\u200b`, `\u001b`, par
  UTF-16 acima de U+FFFF), e o valor escrito vale no JSON da chamada. O
  plano dizia `%q` de `Escape`, que dobraria a barra (`\\u200b`).
- Avisos: `discriminator "<propriedade>" ignored: <motivo>`.

Não verificado:

- Uniões discriminadas no Mealie e no NetBox: nenhuma medição.
- `mapping` para arquivo externo e componente renomeado (`_2`) na
  internalização.
- Desempenho da explicação em corpo recusado com lista grande.
- `make e2e` (precisa de Mealie de teste) e o CI do PR.
