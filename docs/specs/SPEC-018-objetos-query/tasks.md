---
spec: SPEC-018
criado_em: 2026-12-30
atualizado_em: 2026-12-30
---

# Tarefas — SPEC-018

Passos executáveis derivados do `plan.md`, em ordem de execução. Cada
tarefa é pequena o bastante para ser concluída e verificada isoladamente.

## Convenções

- `[ ]` pendente · `[x]` concluída · `[~]` em andamento · `[!]` bloqueada
- Toda tarefa referencia o(s) critério(s) que ajuda a satisfazer
- Tarefa bloqueada declara o que a desbloqueia
- Teste de query confere `req.URL.RawQuery`, a URI crua do servidor de teste
  ou a linha do `--dry-run`, nunca `URL.Query()`
- "Sem envio": o `httptest` conta zero requisições
- Plano aprovado e D1 a D5 decididos pelo Ian em 2026-12-30

## Tarefas

- [x] **T01** — Criar `testdata/objetos-query.yaml` (3.1.0) e
  `testdata/objetos-query-30.yaml` (3.0.3), com as operações listadas em
  "Fixture" no plano. Testes:
  - os dois arquivos carregam e listam todas as operações, inclusive as de
    estilo inválido;
  - os dois só diferem na linha `openapi`.

  Reler os casos "query object" de
  `$(go env GOMODCACHE)/github.com/getkin/kin-openapi@v0.154.0/openapi3filter/req_resp_decoder_test.go`
  e registrar nas notas o que não foi conferido (codificação contra a OAS
  oficial) · _(SPEC-018-01, 02, 03, 04, 05, 06)_
- [x] **T02** — `internal/invoke/style.go`: `Value`, `ReadJSON`, `Escaper`
  (`Name`, e `Data` com o `sep` cru; sem `Reserved`, que a SPEC-019
  acrescenta), `Pair`, `Join`, `Delimited` (com o separador codificado),
  `Serialize` e `StyleError`, sem política de produto. Testes em
  `style_test.go`, sem spec nem rede:
  - as 15 células (5 estilos, 3 formas), com as não definidas devolvendo
    `StyleError`;
  - aninhamento em `deepObject` (3 níveis) e lista dentro dele;
  - valor vazio nos três formatos;
  - `{"a&b":"c=d e+f"}`;
  - separador no dado (`a,b`, espaço, `|`);
  - `Space: "+"`, para a SPEC-017 (espaço do dado `+` com separador `%20`);
  - ordem e dígitos (`9007199254740993`), nome repetido, sobra depois do
    valor.

  · _(SPEC-018-01, 02, 03, 04, 05, 07, 17, 21, 22, 24, 31, 32)_
- [x] **T03** — `readObject` (`pathparam.go`) passa a usar `ReadJSON` e
  mantém a recusa de aninhamento e `null` e as mensagens dele. Teste: os
  testes da SPEC-012 (`pathparam_test.go`, `estilos_test.go`, MCP) passam
  sem mudança · _(SPEC-018-18, 37)_
- [x] **T04** — Montagem da query em `Prepare`, já com o escape decidido em
  D1:
  - trocar `url.Values`/`Encode` por partes ordenadas (estável) pelo nome
    do parâmetro;
  - escalar e lista com explode: um par por valor;
  - lista 3.x sem explode: `Delimited` (`,`, `%20`, `%7C`);
  - Swagger 2.0: `Delimited` com o separador do `collectionFormat`;
  - checagem explícita de estilo em query (só quando informado).

  Atualizar `invoke_test.go:565` (`csv=1,2&...&sp=1%202&...`) e
  `cmd/swagger2_test.go` (linha 229: `csv=a,b`, `ssv=c%20d`,
  `pipes=3%7C4`, `tsv=1%092`; linha 648: `=1,2`). Testes:
  - lista `a,b`+`c` dá `color=a%2Cb,c`;
  - `matrix`, `label`, `simple` e um nome inventado são recusados;
    não informados, não bloqueiam;
  - os testes atuais de escalar e lista com explode ficam como estão
    (`mcp_test.go:85`, `invoke_test.go:373`).

  D1 decidido (`%20`) · _(SPEC-018-02, 03, 04, 08, 09, 32, 35, 36)_
- [x] **T05** — `internal/invoke/queryparam.go`: objeto em query no
  `Prepare` (`ReadJSON`, política, `Serialize`). Recusas:
  - mais de um valor;
  - não objeto e nome repetido;
  - `null` em qualquer nível;
  - `[` ou `]` no nome em `deepObject`;
  - combinações não definidas, aninhamento e lista;
  - colisão com os declarados (`op.Params`), entre objetos informados e da
    chave crua de `deepObject`.

  `{}` sai de `used`. Mensagens com `spec.Line`. Testes em
  `queryparam_test.go`, com `Prepare` e a query crua:
  - cada recusa nomeia o parâmetro, a propriedade, o estilo e, na colisão,
    o outro parâmetro;
  - controle cru (`\x1b`, `\n`) no estilo, no nome e no valor;
  - o caso de 31;
  - `null` com schema que aceita `null`: documento inline por versão
    (`nullable` na 3.0, `type: [integer, "null"]` na 3.1), fora da fixture
    comum.

  D4 decidido (só query) · _(SPEC-018-07, 11, 14, 18, 20, 22, 23, 24, 25, 27, 28,
  30, 31, 33, 34)_
- [x] **T06** — Validação:
  - `fixes` chaveado por lugar e nome;
  - valor tipado para objeto e lista 3.x sem explode, com `VisitJSON` e
    `Problem{In: "query"}`, motivo "property X" ou "item N";
  - `route()` tira todo objeto em query e toda lista sem explode e zera
    `AllowEmptyValue` nos estilos `spaceDelimited`, `pipeDelimited` e
    `deepObject`;
  - o obrigatório ausente desses é conferido em `invoke`, também quando é
    declarado no path item.

  Testes:
  - propriedade obrigatória ausente, `{"R":"100"}`, `enum`, `maximum`,
    `additionalProperties: false`, livre e com schema;
  - inteiros grandes (`int64`) e booleanos na query crua;
  - `deepObject` e `form` obrigatórios ausentes;
  - `{}` obrigatório;
  - `minLength: 1` com propriedade vazia;
  - `id` em path e em query na mesma operação;
  - `-p csv=1,2` em lista de inteiro sem explode segue valendo dois itens
    pela CLI (D5, SPEC-018-40; teste em `cmd/objetos_query_test.go`);
  - com e sem `allowEmptyValue` nos três estilos: mesma query e mesma
    recusa;
  - `TestOpcionalNaoInformado` segue passando (a mensagem cita
    `deepObject`).

  · _(SPEC-018-15, 16, 17, 19, 23, 24, 39)_
- [x] **T07** — Tabela completa: 15 células × 3.0 e 3.1 pela fixture de T01,
  cada uma conferindo a query inteira recebida por um `httptest`; as
  células não definidas conferem a recusa, sem envio · _(SPEC-018-01, 02,
  03, 04, 05, 06, 07, 08)_
- [x] **T08** — CLI:
  - flag de query objeto como `StringArray` em `newFlags.add`, lida com
    `GetStringArray` em `runEntry`;
  - `call.go` acumula `-p` de objeto em query;
  - `commandHelp` põe a nota de objeto JSON também em query.

  Testes em `cmd/objetos_query_test.go`:
  - `--help`;
  - a mesma query em gerado, `call` e `--dry-run` para objeto `form`,
    `deepObject` aninhado e lista sem explode, com chaves fora de ordem
    alfabética;
  - flag repetida, `-p` repetido e `call -p` repetido recusados, sem envio;
  - obrigatório ausente nomeia a `--flag`;
  - estilo inválido recusado, com a operação ainda na ajuda;
  - objeto com `page` na operação paginável, com `--paginate` no gerado e
    em `call`: recusa, sem envio.

  · _(SPEC-018-09, 10, 11, 13, 14, 19, 29)_
- [x] **T09** — MCP: `arguments` aceita objeto (`RawMessage`) em query; em
  header continua recusado. Atualizar `handler_test.go:282`. Testes em
  `internal/mcpserver/objetos_query_test.go`:
  - `inputSchema` do parâmetro objeto (tipo, propriedades, `required`);
  - mesmas URIs cruas de T08, com o argumento como `json.RawMessage`;
  - `{"color":null}`, opcional e obrigatório;
  - `{}`;
  - estilo inválido, com a tool ainda em `tools/list`;
  - header objeto recusado;
  - `paginate: true` com a colisão de `page`: recusa, sem envio;
  - obrigatório ausente nomeia a propriedade da tool.

  · _(SPEC-018-09, 10, 11, 12, 19, 23, 26, 29, 37)_
- [x] **T10** — Docs (`.md` e `.pt-BR.md`):
  - `comandos-gerados`: nova seção de estilos de query, como informar o
    objeto, recusas e a mudança de URL;
  - `servidor-mcp`: objeto em query aceito;
  - `limitacoes`: `deepObject` com lista segue recusado; aninhamento;
  - `swagger2`: URLs de `csv`, `ssv` e `tsv`.

  Destacar a mudança de URL na descrição do PR · _(SPEC-018-13, 35, 36)_
- [!] **T10b** — SPEC-018-38 (`allowReserved` em valor de propriedade):
  implementado e testado no PR da SPEC-019, sobre `Escaper` (contrato do
  plano). Aqui, só o teste sem o campo (= 31, em T05). Desbloqueia: merge da
  SPEC-019; até lá a SPEC-018 fica `parcial` · _(SPEC-018-38)_
- [x] **T11** — Emendas listadas na spec: SPEC-002 ("Flags", SPEC-002-22 e
  "Limites conhecidos"), SPEC-004 ("Tools" e SPEC-004-12), SPEC-012 ("Fora
  de escopo") e SPEC-007-20. Se aprovadas, as emendas de D1 (SPEC-018-36 e
  Compatibilidade) e de D2 (SPEC-018-29).

  D1, D2, D3, D4 e D5 (critério novo SPEC-018-40) aplicados · _(SPEC-018-29,
  35, 36, 37, 40)_
- [x] **T12** — `make vet test build`, sem relaxar os testes de SPEC-002,
  004, 005, 007 e 012, salvo os listados em Artefatos do plano. Conferir que
  `go.mod` e `go.sum` não mudaram · _(SPEC-018-36, 37)_

## Retrabalho 1 (PR #114)

- [x] **R1** — Decisão A: `splitLists` (`cmd/generated.go`) divide também
  `spaceDelimited` e `pipeDelimited` pelo separador do estilo; SPEC-018-40
  emendado (inclui Swagger 2.0) · _(SPEC-018-40)_
- [x] **R2** — Decisão B: "Formas" e SPEC-018-07 emendados (`deepObject`
  sem `explode` vale `true`) · _(SPEC-018-07)_
- [x] **R3** — Compatibilidade: `-p ids=007`/`+5` em lista de inteiros sem
  explode passa a ser recusado · _(SPEC-018-37)_
- [x] **R4** — Tool: array em parâmetro objeto de query recusado com "the
  parameter takes a JSON object, not a list" · _(SPEC-018-18)_
- [x] **R5** — Erro de schema em propriedade aninhada de `deepObject`
  nomeia o caminho (`a/b`) · _(SPEC-018-15)_
- [x] **R6** — Testes: 10 (gerado, `call`, `--dry-run` e tool), 11 (`form`
  e `pipe` sem explode pela CLI), 15 (`--dry-run`), 24 (aceito por
  `Prepare`), 27 (outro parâmetro informado), 31 (reservados no nome; uma
  chave só no servidor), 32 (espaço e `|` em lista), 36 (lista com explode e
  espaço), 39 (mesma query com e sem `allowEmptyValue`, também sem
  `minLength`) · _(SPEC-018-10, 11, 15, 24, 27, 31, 32, 36, 39)_

## Retrabalho 2 (PR #114)

- [x] **R7** — Fixture com `deepObject` sem `explode` declarado
  (`/deep-default-rgb`, 3.0 e 3.1) e caso aceito em `TestQueryObjetoAceito`
  (`color%5BR%5D=1&color%5BB%5D=2`) · _(SPEC-018-07, decisão B)_
- [x] **R8** — Critério 11 pela CLI em `pipeDelimited` e `spaceDelimited`
  com chaves fora da ordem alfabética (`{"R":2,"B":1}`) · _(SPEC-018-11)_
- [x] **R9** — Mensagens da tool sobre objeto em parâmetro passam o nome por
  `spec.Line` (`internal/mcpserver/server.go`) · _(SPEC-018-34)_

## Verificação final

Executada após a última tarefa, antes de declarar a spec implementada:

- [~] Todo critério de aceitação da spec foi exercitado (falta SPEC-018-38,
      no PR da SPEC-019)
- [x] `status` e `verificacao` da spec atualizados para o valor real
      (`parcial`, `automatizada`)
- [x] `implementado_por` lista os arquivos que de fato a realizam
- [x] Seção "Notas de estado" da spec preenchida com o que foi e o que
      não foi exercitado
- [x] Índice de `docs/specs/README.md` atualizado
