---
spec: SPEC-013
criado_em: 2026-12-29
atualizado_em: 2026-12-29
---

# Plano — SPEC-013

Status: aprovado pelo Ian em 2026-12-29.

## Abordagem

A escolha do exemplo fica num só lugar, `internal/spec`, sobre os tipos do
`openapi3`; o `show` e o conversor de schema do MCP só consomem e aplicam os
próprios tetos. Nada muda em `invoke`, na validação nem na ajuda.

### Escolha (`internal/spec/examples.go`)

- `SchemaValues(schema)`: `examples` na ordem da lista; sem eles, `example`
  como lista de um item.
- `SiblingExamples(copia, alvo)`: o que um `$ref` da 3.1 declarou ao lado,
  pela diferença entre a cópia mesclada pela biblioteca e o componente
  (`examples`, senão `example`).
- `SchemaExamples(ref, components)`: o exemplo ao lado do `$ref`, quando há;
  senão `SchemaValues`.
- `ParamExamples(parametro, components)` e `MediaExamples(mediaType,
  components)`: os níveis 1 a 5 da spec. Devolvem a lista completa de valores
  (com nome, quando há), a lista de externos e se o nível escolhido foi o do
  schema.
- "Com valor" é `!= nil`, nunca um teste de verdade (`false`, `0` e `""`
  valem). Valor que não vira JSON (ex.: `.nan` em YAML) é descartado aqui, para
  não derrubar o schema inteiro da tool.
- Exemplos nomeados: ordem alfabética de nome. Item com `value` entra nos
  valores; item com `externalValue` entra nos externos, só com nome e URL. Um
  item inválido com os dois entra nas duas listas.
- `ExampleJSON(valor)`: JSON compacto **sem** o escape HTML do `json.Marshal`
  (`&`, `<`, `>` aparecem como são, comuns em filtros).
- Constantes: 3 exemplos por lugar e 2.000 caracteres. "Caractere" é a runa do
  JSON compacto, antes dos escapes `\u`, igual no `show` e na tool.
- `Escape(texto)`: controles e formato como `\uXXXX`. É o laço que hoje está
  dentro de `mcpserver.invisible`, movido para cá e usado pelos dois.

### `show` (`cmd/show.go`)

Uma função imprime os exemplos com o recuo do item mais 4 espaços (parâmetro e
media type: 6; campo: 8), nesta ordem:

1. até 3 linhas `example: <JSON>` ou `example <nome>: <JSON>`, escapadas por
   `spec.Escape`; acima de 2.000 caracteres, os 2.000 primeiros e
   `… (truncated)`;
2. `(N more examples not shown)` (singular para 1);
3. até 3 linhas `example <nome>: external value <URL> (not fetched)`, com
   `spec.Line` no nome e `spec.Line(spec.Shown(url))` na URL;
4. `(N more external examples not shown)` (ver "Decisões técnicas", item 3).

Os externos são os de `examples` do parâmetro e, em parâmetro com `content`,
também os do media type dele, nesta ordem, com um só teto de 3; no corpo, os
do media type.

- Parâmetro: `ParamExamples`, pulado quando é o header de credencial
  (`p.In == "header" && credential.HasFold(credential.Headers(doc), nome)`, a
  regra de `catalog.params`; vale também para `show <arquivo>`). A linha do
  parâmetro não muda.
- Corpo: por media type, `MediaExamples` logo abaixo da linha dele, antes dos
  campos; inclusive em corpo com campo de arquivo.
- Campo: `SchemaExamples` do schema do próprio campo, abaixo da linha dele.
- `describe` e `describeAs` (`cmd/generated.go`), usados pelo `--help` e por
  `component:schemas`, não mudam: os exemplos existem só em `show.go`.

### Tools MCP (`internal/mcpserver`)

- `converter.value` é o ponto único dos schemas aninhados: `examples` =
  `SchemaValues(v)` sem os de mais de 2.000 caracteres, depois os 3 primeiros.
  Nunca escreve `example`. `examples` entra na lista de anotações que sobem no
  `anyOf` do `orNull`.
- `converter.siblings`: tira `examples` da comparação genérica e põe ao lado do
  `$ref` os de `SiblingExamples`, com o mesmo teto. O `$defs` segue com os do
  componente.
- `catalog.Param` ganha `Spec *openapi3.Parameter`, preenchido em
  `catalog.params`: o conversor precisa de `example(s)` do parâmetro e do
  `content` dele.
- `buildInput`, parâmetro: quando `ParamExamples` escolheu um nível acima do
  schema, a propriedade recebe esses `examples` no lugar dos do schema (ou fica
  sem `examples`, se todos passam do teto). Em parâmetro com `content`, o
  schema no catálogo é `nil` e a propriedade é `{}` (comportamento atual, que
  não muda): os exemplos entram nela em qualquer nível, inclusive o do schema
  do media type.
- `buildInput`, corpo: mesma regra com `MediaExamples` do
  `Content[e.Body.MediaType]`. Só no ramo do corpo estruturado sem campo de
  arquivo. `multipartBody` e o corpo-arquivo já montam as entradas de caminho à
  mão (sem `examples`), e os campos de texto passam por `convert`.
- `invisible`: recebe dois schemas e percorre primeiro o schema **sem**
  exemplos, depois o completo. O `seen` que já existe faz o segundo passo
  acrescentar só textos vindos de exemplos, depois dos que já eram listados, no
  mesmo limite de 20, sem teto próprio (SPEC-013-24 e a emenda da
  SPEC-004-41). O schema sem exemplos sai do mesmo `buildInput` marcado para
  omitir **todos**: os do conversor e os de parâmetro e media type que o
  próprio `buildInput` acrescenta. Os dois passos são necessários porque o
  `json.Marshal` ordena as chaves e `examples` viria antes de `pattern` e de
  `properties`.
  `// shortcut:` monta cada entrada duas vezes; rever se a subida do servidor
  ficar lenta.

## Artefatos

| Arquivo | Ação | Papel |
|---|---|---|
| `internal/spec/examples.go` | criar | Escolha, externos, JSON compacto, tetos e `Escape` |
| `internal/spec/examples_test.go` | criar | Níveis, ordem, valores vazios, `$ref` com irmão |
| `cmd/show.go` | alterar | Linhas de exemplo |
| `cmd/examples_test.go` | criar | `show`, ajuda, `component:schemas`, requisição igual, sem rede |
| `internal/catalog/catalog.go` | alterar | `Param.Spec` |
| `internal/mcpserver/schema.go` | alterar | `examples` no conversor e na entrada |
| `internal/mcpserver/server.go` | alterar | `invisible` em dois passos, usando `spec.Escape` |
| `internal/mcpserver/examples_test.go` | criar | Schema das tools e descrição |
| `internal/mcpserver/invisible_test.go` | alterar | Nova assinatura de `invisible` |
| `testdata/exemplos.yaml`, `exemplos-30.yaml`, `exemplos-swagger2.yaml` | criar | Fixtures |
| `docs/referencia.md`, `comandos-gerados.md`, `servidor-mcp.md` e pares `.pt-BR.md` | alterar | O que o `show` e as tools passam a mostrar |

Sem dependência nova (`go.mod` usa `kin-openapi` v0.154.0).

## Cobertura dos critérios

| Critério | Como é satisfeito | Como é verificado |
|---|---|---|
| SPEC-013-01 | `ParamExamples`/`MediaExamples` param no primeiro nível com valor; a tool substitui os do schema | teste de unidade, `show` e tool |
| SPEC-013-02 | Nível 1 (`examples`) antes do 2 (`example`); nenhuma validação nova | teste com os dois no mesmo objeto, spec aceita |
| SPEC-013-03 | Níveis 3 a 5 pelo media type de `content`; a tool os põe na propriedade | teste de unidade, `show` e tool |
| SPEC-013-04 | `SchemaValues` | teste de unidade 3.1 |
| SPEC-013-05 | `SchemaValues` não olha a versão | teste com `exemplos-30.yaml` |
| SPEC-013-06 | A conversão da biblioteca copia `Example` do schema 2.0; nenhum código novo | teste com `exemplos-swagger2.yaml` (campo e definição) |
| SPEC-013-07 | "Com valor" é `!= nil`; nada lê `default`, `enum` ou tipo | teste com `false`, `0`, `""` e spec sem exemplo |
| SPEC-013-08 | Nomes ordenados; lista na ordem da spec | teste que roda duas vezes e compara |
| SPEC-013-09 | Impressão em `show.go` sob a linha do parâmetro | teste do `show` |
| SPEC-013-10 | `MediaExamples` sob a linha do media type | teste do `show` |
| SPEC-013-11 | `SchemaExamples` sob a linha do campo | teste do `show`, com campo de `allOf` e `$ref` |
| SPEC-013-12 | `describe`/`describeAs` e `schemas.go` não mudam | teste: `--help` e `component:schemas` sem `example:` |
| SPEC-013-13 | `buildInput` para parâmetro e `body`; `$ref` mantém o exemplo só no `$defs` | teste do schema da tool |
| SPEC-013-14 | `converter.value`; só `examples`, só valores | teste que percorre os schemas e não acha a palavra `example`, nome, `summary` nem `description` de exemplo |
| SPEC-013-15 | `converter.siblings` com `SiblingExamples` | teste 3.1 com `$ref` e exemplo ao lado, componente com `example` e com `examples` |
| SPEC-013-16 | Entradas de caminho montadas à mão; `body` sem exemplo inteiro em `multipartBody` | teste de tool e `show` com corpo multipart |
| SPEC-013-17 | `invoke`, validação e flags não mudam | teste: mesma spec com e sem exemplos, mesmo `--dry-run`/requisição e mesma recusa |
| SPEC-013-18 | Teto 3 no `show` (com contagem) e no conversor | teste com 5 exemplos |
| SPEC-013-19 | Corte em 2.000 runas em `show.go` | teste nos limites 2.000 e 2.001, com caractere multibyte |
| SPEC-013-20 | Filtro de tamanho antes do teto de 3 | teste: 1 grande e 4 pequenos dão 3 pequenos |
| SPEC-013-21 | Nenhum código lê `ExternalValue`; o loader da biblioteca não o segue (visto por busca no código dela) | teste com contador em `httptest` no registro, `show` e servidor MCP; `externalValue` para arquivo sentinela que não aparece |
| SPEC-013-22 | Lista separada de externos, `spec.Shown` + `spec.Line`, teto próprio | teste com usuário, senha, query e fragmento; valor vindo do schema junto |
| SPEC-013-23 | `spec.Escape` no valor; `spec.Line` em nome e URL | teste com bidi, largura zero, tag e DEL |
| SPEC-013-24 | Schema exato; segundo passo do `invisible` | teste: exemplo invisível na descrição, depois de 20 textos antigos não entra |
| SPEC-013-25 | `show` pula o header de credencial; a tool já não o tem | teste com spec registrada e por arquivo |
| SPEC-013-26 | Sem exemplo, nada é impresso nem acrescentado | testes existentes; teste sem `example`; comparação manual da saída antes e depois |

## Conformidade com o briefing

- Uma só fonte para CLI e MCP: a escolha fica em `internal/spec`.
- Validação, envio, credencial e nomes não mudam.
- Sem dependência nova; `list`, `show` e `call` continuam.
- Docs de usuário em inglês com par `.pt-BR.md`.

## Alternativas descartadas

- Guardar a escolha no catálogo: o `show` percorre `spec.Operation`, não o
  catálogo, e também vale sem API registrada.
- Separar os textos de exemplo dentro do `invisible` percorrendo tokens: teria
  de distinguir a palavra `examples` de uma propriedade com esse nome.
- Copiar o exemplo para a descrição: já descartado na spec.

## Riscos

- Exemplo grande em `components` usado por muitas operações aumenta a lista de
  tools (até 6.000 caracteres por lugar). Sinal: resposta de `tools/list`
  muito maior no Mealie ou no NetBox.
- YAML com data ou inteiro muito grande no exemplo pode não sair como foi
  escrito. Sinal: teste com esses valores difere do arquivo.
- `SiblingExamples` compara valores: irmão igual ao do componente não se
  repete ao lado do `$ref` (o `$defs` já o tem).
- `testdata/openapi31.yaml` já tem `example` num parâmetro: a saída do `show`
  dele muda. Os testes lidos usam `Contains` (`cmd_test.go`) ou comparam por
  nome com por caminho (`api_test.go`), que mudam igual; os demais não foram
  lidos.
- Nada foi executado neste planejamento (sem `Bash`).

## Decisões técnicas: aprovadas pelo Ian em 2026-12-29

1. **`$ref` da 3.1 com `example` ao lado e componente com `examples`.** A cópia
   mesclada tem os dois. Vale o do lado do `$ref`, no `show` e na tool.
   Decidido pelo Ian em 2026-12-29.
2. **Todos os exemplos do parâmetro ou media type acima de 2.000 caracteres.**
   A propriedade da tool fica sem `examples`, sem cair para os do schema
   (níveis não se misturam). Decidido pelo Ian em 2026-12-29.
3. **Contagem dos externos além do teto.** O `show` avisa, com
   `(N more external examples not shown)`. Decidido pelo Ian em 2026-12-29.
