---
spec: SPEC-015
criado_em: 2026-12-29
atualizado_em: 2026-12-30
---

# Plano — SPEC-015

Status: aprovado pelo Ian em 2026-12-30; implementado na mesma data.

## Abordagem

O aceitar ou recusar continua inteiro com a `kin-openapi`: `validate` decide
como hoje. Só **depois** de uma recusa, e só para o corpo JSON, a mensagem é
reescrita nos pontos em que o erro da biblioteca é de uma união
discriminada. Os problemas da variante indicada saem de uma segunda chamada
ao mesmo validador, só contra essa variante e só com o subvalor dela. Nada é
reimplementado: o que muda é qual schema recebe o `VisitJSON` e como o erro
é achatado.

A regra "valor reconhecido → variante" fica num só lugar, `internal/spec`, e
serve ao erro (`invoke`), ao aviso e à descrição da tool (`mcpserver`).

### Resolução (`internal/spec/discriminator.go`)

`Discriminated(v *openapi3.Schema, comps openapi3.Schemas) (*Union, string)`:

- Devolve `nil, ""` quando `v.Discriminator == nil` ou `v` não tem `oneOf`
  nem `anyOf`. Herança por `allOf` cai aqui (SPEC-015-23).
- Variantes: os itens de `oneOf` e de `anyOf`. O nome de cada uma é o
  componente do `Ref` (`#/components/schemas/<Nome>`, sem outra `/`). Uma
  variante sem nome de componente torna a união defeituosa, salvo a que só
  aceita `null`: `type: null` na 3.1, ou `nullable` com `enum: [null]` na
  3.0. Essa fica fora dos valores.
- Destino de chave do `mapping`: o texto sem `/` é nome de componente; com
  `/`, tem de ser `#/components/schemas/<Nome>`. Destino que não existe em
  `comps`, ou que não é uma das variantes, torna a união defeituosa.
  `propertyName` vazio também.
- Valores reconhecidos: as chaves do `mapping` e o nome de cada variante que
  não é chave do `mapping`. Quando o nome é chave de outro destino, vale o
  `mapping` (SPEC-015-01 a 04).
- Defeito: `nil` e o motivo em inglês, uma linha, com os textos passados por
  `Escape`. Exemplo: `mapping "x" points to "#/components/schemas/Nope",
  which is not one of the variants`.
- `Union` tem `Property` e o mapa valor → (`*openapi3.SchemaRef`, nome).
  `Values()` devolve os valores sem repetição, em ordem de bytes
  (`sort.Strings`).
- `Quote(s)` é `%q` de `Escape(s)`. Vale para propriedade, valores e nomes no
  erro, no aviso e na descrição (SPEC-015-12 e 20).

### Aviso de discriminador defeituoso (`internal/invoke`)

`discriminatorWarnings(body, comps)` corre em `Prepare` ao lado de
`patternWarnings`, sobre o schema do corpo JSON e só quando não é upload
(`up == nil`). Por isso sai em toda chamada que usa o schema: aceita,
recusada e com `--dry-run`. Ele vai para `st.warnings`, portanto para o
stderr do comando gerado e de `call` e para o resultado da tool, pelos
caminhos que já existem (SPEC-004-27).

- Percorre só as posições em escopo: raiz, `properties`, `items`, partes de
  `allOf` e variantes de uniões discriminadas válidas. Tem guarda de ciclo.
- Não desce em `not`, `if`/`then`/`else`, `additionalProperties`, união sem
  `discriminator` nem união defeituosa. Ver "Para o Ian decidir", item 2.
- Texto: `discriminator "<propriedade>" ignored: <motivo>`, sem repetição.
- O walker de `patternWarnings` vira um `walkSchemas(raiz, visita, desce)`
  usado pelos dois. `patternWarnings` mantém o percurso de hoje.

### Erro da variante indicada (`internal/invoke/discriminator.go` e `invoke.go`)

1. **Decisão.** `validate` calcula `keep` como hoje, com `problems(err, nil)`
   e os filtros `readOnlyMissing` e `optionalAbsent`. `len(keep) == 0` aceita,
   como antes. Daí sai SPEC-015-05: a reescrita nunca decide.
2. **Mensagem.** Com `len(keep) > 0`, corpo JSON e `up == nil`, `validate`
   recalcula `problems(err, ex)`. O `ex` é um `*explainer` com:
   - o corpo decodificado como o filtro faz (`json.Decoder` com
     `UseNumber`);
   - as opções do corpo no `openapi3filter`: `VisitAsRequest`, `MultiErrors`,
     `SetSchemaRegexCompiler(lenientRegex)` e `EnableJSONSchema2020` na 3.1;
   - o filtro `readOnlyMissing` da operação;
   - o mapa de sítios.

   Se a lista reescrita filtrada ficar vazia, vale `keep`.
3. **Sítios.** O mapa caminho → `*openapi3.Discriminator` sai de um percurso
   do schema do corpo junto com o valor. Ele desce por `properties` presentes
   no valor, por cada índice de `items`, pelas partes de `allOf` e pela
   variante indicada de uma união discriminada válida. A chave é o caminho
   absoluto (`pets/1`). O sítio limita a reescrita às posições de
   SPEC-015-13. Uma união discriminada sob `oneOf` sem discriminador, `not` ou
   `additionalProperties` não é sítio e fica como hoje.
4. **Gancho em `schemaProblems(err, ex)`.** O parâmetro novo é `nil` nos
   parâmetros e em `problems(err, nil)`. Ao achar um `*openapi3.SchemaError`
   que ainda não foi desmontado, o gancho testa três coisas:
   - `SchemaField` é `oneOf`, `anyOf` ou `discriminator`;
   - `se.Schema.Discriminator` é o do sítio no caminho
     `ex.prefix + JSONPointer()`;
   - o valor nesse caminho é objeto.

   Quando as três valem, a subárvore inteira desse erro é trocada pela
   explicação do sítio e não é achatada. Isso tira os problemas das outras
   variantes e mantém os das outras partes de `allOf`, que são erros irmãos.
   - Com `se.Schema == nil` (o `schemaAt` do 2020-12 pode falhar), o gancho
     aceita caminho e `SchemaField` quando há um só sítio no caminho. Senão,
     achata como hoje.
   - Valor que não é objeto, inclusive `null`, achata como hoje
     (SPEC-015-08).
5. **Explicação de um sítio** (texto em inglês; `<p>` = `Quote(propriedade)`):
   - Propriedade ausente: um problema com `Name` = caminho da união e
     `Reason` = `discriminator property <p> is missing; recognized values:
     <v1>, <v2>…`.
   - Valor que não é string: `… <p> is not a string; recognized values: …`.
   - Valor não reconhecido: `… <p> has the unrecognized value <x>; recognized
     values: …`. O `<x>` passa por `Quote` e é cortado em 100 caracteres
     (SPEC-015-10 a 12).
   - Valor reconhecido: `err2 := variante.Value.VisitJSON(subvalor, opts...)`
     e `schemaProblems(err2, ex')`, com `ex'.prefix` = caminho do sítio. Assim
     uma união aninhada na variante é explicada pelo mesmo gancho
     (SPEC-015-13). Cada `Name` ganha o prefixo e cada `Reason` ganha
     ` (<p> <valor> indicates <Nome>)`. Depois passa pelo filtro
     `readOnlyMissing` (SPEC-015-16).
   - Variante sem problema depois do filtro (SPEC-015-06): a subárvore
     original achatada como hoje (`schemaProblems(se, nil)`), com o mesmo
     sufixo ` (<p> <valor> indicates <Nome>)`.
6. **Defeituosa.** `Discriminated` devolve motivo, a união não é sítio e o
   erro sai como antes (SPEC-015-17).

Os problemas reescritos saem do `VisitJSON` da variante, que é o mesmo nos
dois combinadores. Por isso `oneOf` e `anyOf` dão os mesmos problemas
(SPEC-015-07), e os campos são os mesmos na 3.0, na 3.1 embutida e na
2020-12 (SPEC-015-15). Os textos das regras seguem sendo os do validador de
cada versão, como já é hoje (SPEC-002, Notas de estado).

Comando gerado, `call`, `--dry-run` e tool passam todos por `invoke.Prepare`.
O `ValidationError` e os avisos são os mesmos e não há código novo em `cmd/`
nem em `mcpserver/server.go` (SPEC-015-18).

### Descrição na tool (`internal/mcpserver/schema.go`)

Em `converter.value`, logo depois de `set("description", ...)` e antes do
`orNull` (que já leva `description` para fora):

- com `u, why := spec.Discriminated(v, c.comps)`, `u != nil` e `why == ""`,
  a descrição ganha `Discriminator: property <p>; <v1> = <Nome1>, <v2> =
  <Nome2>.`, separada da que já havia por um espaço;
- os valores saem em `Values()`, com `Quote` em propriedade e valores e
  `Escape` nos nomes;
- sem texto bruto de controle ou formato, o `invisible` não muda
  (SPEC-015-20);
- nada mais muda no mapa: nem `enum`, nem `const`, nem `required`
  (SPEC-015-21);
- `siblings` compara `value(v)` com `value(target)`: os dois têm a mesma
  descrição gerada e a diferença não aparece ao lado do `$ref`.

`converter.value` é o ponto único de raiz, aninhado e `$defs` (SPEC-015-19).
O mesmo conversor serve parâmetros e campos de texto de multipart, e o
`$defs` é um por tool. Ver "Para o Ian decidir", item 3.

## Artefatos

| Arquivo | Ação | Papel |
|---|---|---|
| `internal/spec/discriminator.go` | criar | `Discriminated`, `Union`, `Values`, `Quote` |
| `internal/spec/discriminator_test.go` | criar | Valores reconhecidos, precedência do `mapping`, defeitos |
| `internal/invoke/discriminator.go` | criar | `explainer`, sítios, explicação, `discriminatorWarnings` |
| `internal/invoke/invoke.go` | alterar | `schemaProblems(err, ex)`, segundo passo em `validate`, aviso em `Prepare`, `walkSchemas` |
| `internal/invoke/discriminator_test.go` | criar | Caracterização, aceita/recusa, mensagens nas 3 versões |
| `internal/mcpserver/schema.go` | alterar | Nota do discriminador na descrição |
| `internal/mcpserver/discriminator_test.go` | criar | Schema da tool e resultado de erro com aviso |
| `cmd/discriminator_test.go` | criar | Comando gerado, `call`, `--dry-run`: mesmos problemas e aviso no stderr |
| `testdata/discriminator-30.yaml`, `discriminator-31.yaml`, `discriminator-31-2020.yaml` | criar | A mesma API em 3.0, em 3.1 que cai no embutido e em 3.1 com `const` nas variantes |
| `docs/comandos-gerados.md`, `servidor-mcp.md` e pares `.pt-BR.md` | alterar | Erro com a variante e descrição na tool |
| `docs/specs/SPEC-002-comandos-gerados/spec.md`, `SPEC-004-servidor-mcp/spec.md` | alterar | Emendas da SPEC-015 |

Os três fixtures têm:

- os componentes `Cat`, `Dog` e `Lizard`;
- uniões `oneOf` e `anyOf` com `mapping` completo, parcial e ausente;
- chave do `mapping` igual ao nome de outro componente;
- destino fora das variantes, destino inexistente e variante inline;
- variante que só aceita `null`;
- base de herança com `discriminator` sem `oneOf`;
- união sem `discriminator`;
- chave com caractere invisível;
- `Lizard` com `readOnly` obrigatório e `pattern` não RE2.

As operações recebem a união na raiz, numa propriedade, em `pets[]`, numa
parte de `allOf` e aninhada na variante `Dog` (`toy`). O implementador pode
gerar as três versões de um modelo no teste, desde que o conteúdo seja o
mesmo.

Sem dependência nova (`go.mod` usa `kin-openapi` v0.154.0).

## Cobertura dos critérios

| Critério | Como é satisfeito | Como é verificado |
|---|---|---|
| SPEC-015-01 | `Discriminated`: chave do `mapping` → destino, `$ref` ou nome | unit `spec`; erro da variante com as duas formas de destino |
| SPEC-015-02 | Nome do componente de cada variante entra nos valores | unit sem `mapping`; erro em 3.0, 3.1 e 2020-12 |
| SPEC-015-03 | Variantes fora do `mapping` parcial entram pelo nome | unit; erro com o nome implícito |
| SPEC-015-04 | Nome que é chave de outro destino fica com o `mapping` | unit com `Cat` → `Dog` no `mapping` |
| SPEC-015-05 | Decisão só com `problems(err, nil)`; a reescrita roda depois e não zera a lista | tabela de corpos × versões fixada na T01 antes do código e conferida depois, com variante só com `readOnly` faltando |
| SPEC-015-06 | Variante sem problema: subárvore original + sufixo da variante | 3.0 com nome implícito e `mapping` parcial; 2020-12 com `oneOf` que casa duas variantes |
| SPEC-015-07 | Problemas do `VisitJSON` da variante, igual nos dois combinadores | mesmo corpo em `oneOf` e `anyOf`, mesma lista de `Name` e sufixo |
| SPEC-015-08 | Gancho só com valor objeto | `null`, número e lista na posição da união: mensagem igual à da T01 |
| SPEC-015-09 | Sufixo com valor e variante; troca da subárvore | erro contém valor, `Dog`, campo e regra, e não contém campo só de `Cat` nem a frase genérica |
| SPEC-015-10 | Problema no caminho da união com a lista de valores | propriedade ausente na raiz (`body`) e em `pets/1` |
| SPEC-015-11 | Mesma frase para valor não string e não reconhecido | `petType: 3` e `petType: "x"` |
| SPEC-015-12 | `Values()` ordenado e sem repetição; `Quote` | unit com chave repetida pelo nome implícito e chave com U+200B |
| SPEC-015-13 | Mapa de sítios: raiz, `properties`, `items`, `allOf`, variante indicada | um caso por posição nas 3 versões; parte de `allOf` mantém o problema da outra parte |
| SPEC-015-14 | `ex.prefix` + `JSONPointer()` | `pets/1/name` e `pet/toy/size` |
| SPEC-015-15 | Mesma variante e mesmo `Name` nas três versões | teste em tabela sobre os três fixtures, comparando conjuntos de `Name` e sufixos |
| SPEC-015-16 | Mesmas opções do corpo e filtro `readOnlyMissing` na explicação | `Lizard` sem campo `readOnly` obrigatório não o aponta; `pattern` não RE2 não recusa e avisa |
| SPEC-015-17 | `Discriminated` com motivo: sem sítio, mensagem antiga; `discriminatorWarnings` em `Prepare` | mensagem igual à da T01; aviso em chamada aceita, recusada, `--dry-run`, stderr e tool; motivo certo para cada defeito |
| SPEC-015-18 | Todas as interfaces usam `Prepare` | `cmd`: comando gerado, `call` e `--dry-run`; `mcpserver`: resultado da tool com as mesmas linhas |
| SPEC-015-19 | Nota em `converter.value` | tool com a união na raiz do `body`, aninhada e em `$defs`; descrição antiga mantida antes da nota |
| SPEC-015-20 | `Quote`/`Escape` na nota | chave com U+200B e U+202E aparece como `\u200b`; `invisible` não muda |
| SPEC-015-21 | Só `description` muda | schema da tool igual ao da T01 depois de tirar as chaves `description` |
| SPEC-015-22 | Sem `discriminator`: `Discriminated` devolve `nil`; sem sítio, sem nota | mensagem e schema da tool iguais aos da T01 |
| SPEC-015-23 | Sem `oneOf`/`anyOf`: `nil`, sem aviso, sem nota | base de herança: mensagem, avisos e schema iguais aos da T01 |

## Conformidade com o briefing

- Uma regra para CLI e MCP: o erro sai de `invoke.Prepare`, e a resolução
  fica em `internal/spec`.
- O que é aceito não muda: a validação antes do envio segue a da
  `kin-openapi`.
- O token e a chamada HTTP não mudam. O valor do corpo pode aparecer na
  mensagem (já pode hoje na 2020-12), cortado e escapado.
- Sem dependência nova. Docs em inglês com par `.pt-BR.md`. Spec e emendas
  em português.

## Alternativas descartadas

- **Tirar a mensagem do erro da biblioteca.** O `anyOf` do validador
  embutido descarta os erros da variante, e o 2020-12 mistura todas as
  variantes. Não daria SPEC-015-07 nem 15.
- **Filtrar os problemas achatados por prefixo de caminho.** Apagaria os
  problemas das outras partes de `allOf`, que caem no mesmo caminho.
- **Montar uma cópia do schema com a união trocada pela variante.** A
  variante muda por item de lista: a cópia teria de depender do valor.
- **Validar a variante indicada para decidir.** Descartado na spec (Q1).

## Riscos

- **Campos do `SchemaError` lidos, não executados:** `Schema`, `SchemaField`
  e `JSONPointer` na união, nas duas versões do validador. A T01 confirma. Se
  o 2020-12 não der `Schema` nem `oneOf`, o gancho cai no caminho, e se nem
  isso bastar a mensagem fica a de hoje nas uniões 2020-12. Sinal: teste
  2020-12 da T04 sem a variante no erro.
- **Destino inexistente do `mapping`.** O loader não resolve destino local
  no documento raiz (`loader.go`), mas o registro pode validar o documento e
  recusar a spec antes. Sinal: fixture recusado no registro. Nesse caso o
  caso sai do teste de execução e fica registrado nas Notas de estado.
- **Nome mudado na internalização.** A spec gravada internaliza `$ref`
  externo e pode renomear componente (`_2`), o que muda o nome implícito. Não
  coberto.
- **Desempenho.** A explicação valida de novo só o subvalor de cada sítio, e
  só em corpo recusado. Sinal: recusa lenta em corpo com lista grande.
- **Nada foi executado neste planejamento** (o `planejador` não tem `Bash`).

## Decidido pelo Ian em 2026-12-30

As três questões foram decididas conforme a recomendação:

1. **União com discriminador defeituoso, na descrição da tool:** sem nota. A
   união defeituosa não conta como união discriminada; o aviso sai só na
   chamada.
2. **Aviso de defeito em posição fora de escopo** (sob `not`,
   `additionalProperties`, ou dentro de união sem `discriminator`): sem
   aviso. Ali o erro fica como hoje.
3. **Componente com união discriminada usado também por parâmetro ou campo
   de texto de multipart:** a nota sai onde a união aparecer no schema da
   tool. O erro continua só no corpo JSON.

## Desvios na implementação

- `Quote` é `Escape` da string JSON do texto, não `%q` de `Escape` (que
  dobraria a barra): mesmos escapes `\u` da SPEC-004-41.
- Guarda contra explicar de novo a união que já está em explicação.
- Emendas datadas de 2026-12-30, data da aprovação do plano e das tarefas
  pelo Ian; a T08 dizia 2026-12-29.
- Retrabalho 1 (PR #111, `revisor`): propriedade ausente, valor que não é
  string e valor não reconhecido só são reescritos quando o erro original
  da união tem problema que sobra depois do filtro de `readOnly`; um erro
  sem o schema (`Schema` nil) nunca é reescrito, para não confundir a união
  com outro `oneOf`/`anyOf` no mesmo caminho. A comparação linha a linha
  entre tool e CLI fica em `cmd/discriminator_test.go`.
- Sufixo do erro: ` ("<propriedade>": "<valor>" indicates <Nome>)`.
- O `pattern` fora do RE2 ficou em `Gecko`, numa união à parte: em `Lizard`
  ele faria a 3.1 com `const` voltar inteira ao validador embutido.
- `siblings` tira a nota do discriminator das duas descrições antes de
  comparar: com um irmão `description`, a nota iria também ao lado do
  `$ref`.
- O "schema da T01" no `mcpserver` é o da mesma spec com os
  `discriminator` removidos, que antes desta spec era idêntico.
