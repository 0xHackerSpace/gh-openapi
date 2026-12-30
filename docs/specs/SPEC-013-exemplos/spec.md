---
id: SPEC-013
titulo: Exemplos da spec no show e nas tools MCP
status: implementada
verificacao: automatizada
origem: issue
criado_em: 2026-12-29
atualizado_em: 2026-12-29
implementado_por:
  - internal/spec/examples.go
  - cmd/show.go
  - internal/catalog/catalog.go
  - internal/mcpserver/schema.go
  - internal/mcpserver/server.go
---

# SPEC-013 — Exemplos da spec no show e nas tools MCP

Issue de origem: 0xHackerSpace/gh-openapi#102.

## Intenção

Muitas especificações trazem `example` e `examples` em parâmetros, corpos e
schemas, e a extensão descarta essa informação: o `show` não a mostra e o
schema das tools MCP não a leva. Pessoa e agente veem tipo e restrições, mas
não a forma de um valor real (formato de filtro, corpo aninhado, convenção de
identificador), e descobrem por tentativa e erro. Vale para OpenAPI 3.0, 3.1 e
Swagger 2.0.

Alternativas descartadas: copiar o exemplo para a descrição da tool em texto
(o JSON Schema já tem `examples`); inventar exemplo a partir de `default`,
`enum` ou tipo (passaria por dado da API); buscar `externalValue` (leitura de
rede escolhida pela spec, fora do host da API); mostrar o exemplo na linha da
ajuda (a ajuda é uma linha por flag, SPEC-010).

## Comportamento esperado

`gh openapi show` mostra, abaixo de cada parâmetro, do corpo e de cada campo
do corpo, os exemplos que a spec declara para ele. O schema de entrada das
tools MCP leva os mesmos exemplos na palavra `examples` do JSON Schema
2020-12. O exemplo é ilustrativo: aparece como está na spec, sem validar,
filtrar ou completar, e nunca muda o que é enviado nem a validação.

**Qual exemplo vale.** Para um parâmetro ou um corpo, vale o primeiro nível
desta ordem que tenha ao menos um exemplo com valor. Níveis não se misturam.

1. `examples` do parâmetro (no corpo: do media type);
2. `example` do mesmo objeto;
3. só em parâmetro declarado com `content`: `examples` e depois `example` do
   media type dele;
4. `examples` do schema;
5. `example` do schema.

A OpenAPI proíbe `example` e `examples` juntos em parâmetro e media type, mas
a extensão usa a spec mesmo inválida: a ordem acima decide. A substituição do
exemplo do schema pelo do parâmetro ou media type é a da OpenAPI. No schema
3.1, `examples` é a lista do JSON Schema 2020-12 e `example` é a forma
obsoleta. A 3.0 só define `example` no schema, mas um `examples` ali é
aproveitado: exemplo não é validado, então mostrá-lo não muda resultado.

**Swagger 2.0.** Vale o `example` de schema (corpo e definições). Parâmetro
fora do corpo não tem exemplo padrão na 2.0.

**Formato no `show`.** Cada exemplo é uma linha própria, em JSON compacto,
abaixo da linha do item, que não muda (nomes ilustrativos):

```
  perPage              query   integer, default 50
      example: 10
  filter               query   string
      example byName: "name=soup"
```

**Emendas.** Por decisão do Ian em 2026-12-29 (issue #102), estas emendas
foram aplicadas nas próprias SPEC-004 e SPEC-010, como notas nos critérios
afetados:

- **SPEC-010** (decisão 3, SPEC-010-06 e 07): o `show` ganha linhas de exemplo
  abaixo da linha comum, que segue igual nos três lugares. `--help` e
  `component:schemas` não mostram exemplos.
- **SPEC-004** (SPEC-004-12 e 13): o schema de entrada passa a declarar
  `examples`.
- **SPEC-004** (SPEC-004-41): vale também para exemplos, sem que eles tirem do
  limite de 20 textos os de `enum`, `const`, `default`, `pattern` e nomes de
  propriedade.
- **SPEC-002**: nenhuma (ver `--example` em Fora de escopo).

## Critérios de aceitação

### Escolha

- **SPEC-013-01** — Parâmetro com exemplo no próprio parâmetro e no schema
  mostra só o do parâmetro, no `show` e na tool; o mesmo vale para media type
  contra o schema do corpo.
- **SPEC-013-02** — Com `example` e `examples` no mesmo parâmetro ou media
  type, vale `examples`; a spec continua aceita.
- **SPEC-013-03** — Parâmetro declarado com `content`, sem exemplo próprio,
  usa o do media type dele e, sem este, o do schema.
- **SPEC-013-04** — Em spec 3.1, schema com `examples` e `example` usa
  `examples`; só com `example`, usa `example`.
- **SPEC-013-05** — Em spec 3.0, `examples` e `example` de schema aparecem,
  pela mesma ordem da 3.1.
- **SPEC-013-06** — Em Swagger 2.0, o `example` de um campo do corpo e o de uma
  definição usada como schema do corpo aparecem no `show` e na tool.
- **SPEC-013-07** — Exemplos `false`, `0` e `""` aparecem. Sem exemplo na spec,
  nenhum é criado a partir de `default`, `enum` ou tipo.
- **SPEC-013-08** — Exemplos nomeados saem em ordem alfabética de nome e os de
  uma lista `examples` de schema, na ordem da spec, iguais em toda execução.

### `show`

- **SPEC-013-09** — Cada parâmetro com exemplo tem, abaixo da linha dele, uma
  linha `example: <JSON>` (sem nome) ou `example <nome>: <JSON>` por exemplo.
- **SPEC-013-10** — Cada media type do corpo com exemplo do corpo o mostra, no
  mesmo formato, abaixo da linha do media type.
- **SPEC-013-11** — Cada campo do corpo que o `show` lista, com exemplo no
  schema do próprio campo, o mostra abaixo da linha do campo.
- **SPEC-013-12** — Nenhum exemplo aparece no `--help` de comando gerado nem na
  saída de `component:schemas`.

### Tools MCP

- **SPEC-013-13** — A propriedade de um parâmetro com exemplo tem `examples`
  com os valores escolhidos; a propriedade `body`, os do media type enviado ou,
  sem eles, os do schema do corpo. Quando o schema é um `$ref`, o exemplo do
  schema fica no componente em `$defs`, sem cópia na propriedade.
- **SPEC-013-14** — Todo schema aninhado (campo, item, componente em `$defs`)
  com exemplo tem `examples`; `example` vira lista de um item e nenhum schema
  de tool tem a palavra `example`. Nomes, `summary` e `description` dos
  exemplos nomeados não vão à tool.
- **SPEC-013-15** — Em spec 3.1, exemplo declarado ao lado de um `$ref` fica ao
  lado do `$ref` no schema da tool, e o componente em `$defs` mantém o dele.
- **SPEC-013-16** — Entrada que recebe caminho de arquivo (SPEC-006) não tem
  `examples`. Num corpo com campo de arquivo, a propriedade `body` também não
  leva o exemplo do corpo inteiro (traria conteúdo onde se pede caminho); os
  campos de texto mantêm os deles. No `show`, o exemplo do corpo aparece.
- **SPEC-013-17** — Uma chamada de tool e um comando com os mesmos valores
  enviam a mesma requisição que enviariam se a spec não tivesse exemplos, e a
  validação recusa e aceita os mesmos valores.

### Tamanho e `externalValue`

- **SPEC-013-18** — Cada lugar mostra no máximo 3 exemplos com valor; o `show`
  diz quantos ficaram de fora (`(2 more examples not shown)`).
- **SPEC-013-19** — No `show`, exemplo cujo JSON compacto passa de 2.000
  caracteres é cortado em até 2.000, sem partir um escape, e termina em
  `… (truncated)`.
- **SPEC-013-20** — Na tool, exemplo acima de 2.000 caracteres é omitido
  inteiro, nunca cortado; os 3 de SPEC-013-18 são contados entre os que cabem.
- **SPEC-013-21** — Nenhum `externalValue` gera requisição de rede ou leitura
  de arquivo, no registro, no `show` ou no servidor MCP.
- **SPEC-013-22** — Exemplo com `externalValue` aparece no `show` como
  `example <nome>: external value <URL> (not fetched)`, com a URL sem usuário,
  senha, query e fragmento (a mesma regra dos endereços de `servers`); não vai
  à tool. Ele não conta na escolha do nível: as linhas externas são as do
  parâmetro ou media type, mesmo que o valor mostrado venha do schema. Têm teto
  próprio de 3 por lugar, separado do de SPEC-013-18.

### Texto vindo da spec

- **SPEC-013-23** — No `show`, caracteres de controle e de formato (bidi,
  largura zero, tags) de um exemplo saem como escapes `\u`, nunca crus, e os de
  nome de exemplo e URL são tratados como o resto do texto da spec
  (SPEC-004-11). A diferença para o resto do texto, que troca esses caracteres
  por espaço, é proposital: o exemplo é um valor, e o escape o preserva.
- **SPEC-013-24** — Na tool, o exemplo segue exato no schema e a descrição
  mostra com escapes `\u` os que têm caracteres invisíveis, pelas regras da
  SPEC-004-41, depois dos textos que ela já listava.
- **SPEC-013-25** — O parâmetro no lugar da credencial (SPEC-003-36) não tem
  exemplo mostrado no `show` nem na tool.

### Compatibilidade

- **SPEC-013-26** — Para uma spec sem nenhum exemplo, a saída do `show` e a
  lista de tools são idênticas às de antes, e os testes existentes passam.

## Fora de escopo

- `--example` (ou outra forma de preencher o corpo a partir do exemplo), nos
  comandos gerados, em `call` e nas tools (decisão 1 do dono). Se um dia
  entrar, vira spec ou emenda própria: escolha entre exemplos nomeados,
  precedência contra flags, `-f` e `--input`, e a validação de SPEC-002-28 a 30.
- Exemplos de resposta (inclusive o `examples` de resposta da 2.0) e de headers
  de resposta.
- Extensões `x-example` e `x-examples`.
- Exemplos no `--help`, em `list` e em `component:schemas`.
- Validar, corrigir ou gerar exemplos; montar um corpo juntando os exemplos dos
  campos.
- Exemplo com valor `null`: pode não ser distinguido da ausência.
- `summary` e `description` dos exemplos nomeados.
- Mudar a regra de `$ref` externo: um exemplo referenciado por `$ref` segue a
  regra de referências que o registro já aplica.

## Questões em aberto

Nenhuma.

## Decisões do dono

1. **`--example`.** Fora do escopo: enviaria à API dados de ilustração em
   operação de escrita, exigiria escolher entre vários exemplos e não teria par
   no MCP. Decidido pelo Ian em 2026-12-29.
2. **`examples` de schema em spec 3.0 (SPEC-013-05).** São mostrados: exemplo
   não é validado, e um patch 3.1 tratado como 3.0 (issue #61) não perde os
   seus. Decidido pelo Ian em 2026-12-29.
3. **Exemplos por campo no `show` (SPEC-013-11).** São mostrados: é comum a
   spec declarar exemplo só nos campos. Decidido pelo Ian em 2026-12-29.
4. **Tetos (SPEC-013-18 a 20).** 3 exemplos por lugar e 2.000 caracteres cada.
   Decidido pelo Ian em 2026-12-29.
5. **`x-example` do Swagger 2.0.** Fora do escopo. Decidido pelo Ian em
   2026-12-29.

## Notas de estado

Rascunho de 2026-12-29 (`produto`), aprovado pelo Ian no mesmo dia (ver
"Decisões do dono"). Implementado em 2026-12-29 (`implementador`), com as
três decisões do plano aprovadas pelo Ian.

Exercitado por teste automatizado, todos os critérios:
`internal/spec/examples_test.go` (01 a 05, 07, 08, decisão do `$ref`),
`internal/mcpserver/examples_test.go` (01 a 03, 05 a 07, 13 a 16, 18, 20, 22,
24, 25), `cmd/examples_test.go` (06, 09 a 13, 16 a 19, 21 a 23, 25, 26; inclui `$ref`
3.1 com irmão que não é exemplo), com as
fixtures `testdata/exemplos.yaml` (3.1), `exemplos-30.yaml` e
`exemplos-swagger2.yaml`. SPEC-013-26 também foi conferido à mão: a saída do
`show` de todas as operações e o `tools/list` das 20 fixtures antigas,
gravados antes da mudança, só diferem em `testdata/openapi31.yaml`, que já
tinha `example: muitos` num parâmetro (uma linha no `show`, `examples` na
tool). O `example` de schema da Swagger 2.0 sobreviveu à conversão nos dois
casos testados (definição por `$ref` e corpo inline).

Achados:

- Inteiro grande em exemplo passa por `float64` na carga da spec (visto em
  YAML): `9007199254740993` aparece como `9007199254740992`. Limite da
  biblioteca, fixado em teste; não muda o envio.
- `.nan` em YAML derruba a carga da spec inteira (erro da biblioteca, antes
  desta fatia); o descarte de valor que não vira JSON só vale para valor
  montado em código.
- URL de `externalValue` com usuário sai como `https://xxxxx@host/...`, a
  regra de `servers` (`spec.Shown`).

Não exercitado:

- Mealie `v3.32.0` e NetBox reais: quantos exemplos têm e quanto a lista de
  tools cresce; `make e2e` não foi rodado.
- Exemplo referenciado por `$ref` externo (outro arquivo).
- O texto da issue #102.
