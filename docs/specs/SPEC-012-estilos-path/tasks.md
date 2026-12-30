---
spec: SPEC-012
criado_em: 2026-12-29
atualizado_em: 2026-12-29
---

# Tarefas — SPEC-012

Passos executáveis derivados do `plan.md`, em ordem de execução. Cada
tarefa é pequena o bastante para ser concluída e verificada isoladamente.

## Convenções

- `[ ]` pendente · `[x]` concluída · `[~]` em andamento · `[!]` bloqueada
- Toda tarefa referencia o(s) critério(s) que ajuda a satisfazer
- Tarefa bloqueada declara o que a desbloqueia
- Teste de URL confere `EscapedPath()`, a URI crua do servidor de teste ou o
  `--dry-run`, nunca `URL.Path`

## Tarefas

- [x] **T01** — Conferir a tabela "Style Examples" contra
  `$(go env GOMODCACHE)/github.com/getkin/kin-openapi@v0.154.0/openapi3filter/req_resp_decoder_test.go`
  ("path primitive", "path array", "path object") e, se houver acesso, contra o
  texto oficial da OAS, inclusive a coluna "empty". Criar
  `testdata/estilos.yaml`. Teste: a spec carrega e lista todas as operações,
  inclusive a de `style: form`. Divergência volta para a sessão principal.
  Registrar nas notas o que não foi conferido · _(SPEC-012-01, 02, 03, 04, 05,
  06, 19, 20, 21)_
- [x] **T02** — `internal/invoke/pathparam.go`: forma e estilo, escalar e lista
  nos 3 estilos e 2 `explode`, escape, vazios, recusa de estilo e de `.`;
  ligar no `case "path"` com `sep == ""` e ajustar `used`. Validação junto:
  prefixo do estilo + valor cru em `pathParams` para escalar; `VisitJSON` para
  lista, tirando o parâmetro em `route()`, com `fieldValue` movido de
  `cmd/generated.go` para `invoke`. Testes: `[""]` por `-p`; células de
  escalar e lista da tabela da OAS; `a;b,c/d e%f?g#h`; `a,b` e `x;color=y`;
  `1.5`; `""` e `.`; lista vazia; `form`, `deepObject`, `spaceDelimited` e nome
  inventado; `.blue` e `;color=blue`; escalar `simple` `a b/c` como antes ·
  _(SPEC-012-01, 02, 03, 04, 05, 06, 14, 15, 17, 18, 19, 20, 21, 22, 25)_
- [x] **T03** — Objeto em `pathparam.go`: leitura por tokens, ordem, escape de
  `=`, `{}` como não informado, validação pelo mesmo `VisitJSON`. Testes: células de objeto da tabela da OAS com
  `{"R":100,"G":200,"B":150}` (chaves fora de ordem alfabética);
  `{"a=b":"c;d"}`; propriedade vazia; `.` em nome e valor com `label` explode;
  não JSON, aninhado, repetido, sobra e `null` · _(SPEC-012-01, 02, 03, 04, 05,
  06, 10, 16, 17, 19, 21, 23)_
- [x] **T04** — Casos de validação sobre o mecanismo de T02 e T03, com erro de
  conversão de item saindo como `Problem{In: "path", Name}`. Testes: obrigatório ausente, item e
  propriedade de tipo errado, `enum`, `maxLength`, item com o delimitador,
  `""` com `minLength: 1`, inteiros `9007199254740993` e
  `9223372036854775807` (`format: int64`), parâmetro declarado no path item ·
  _(SPEC-012-12, 13, 19, 21)_
- [x] **T05** — Fechar a tabela completa: 18 casos (3 estilos, 2 `explode`, 3
  formas), cada um com o caminho inteiro (ex.: `/items/;color=blue`) ·
  _(SPEC-012-01, 02, 03, 04, 05, 06, 07)_
- [x] **T06** — CLI: ajuda do parâmetro de path lista e objeto em
  `commandHelp`. Testes em `cmd`: `--help`; flag repetida, `-p` repetido,
  `call -p` e JSON por flag e `-p`, com a mesma URL; `--dry-run`; recusa de
  estilo com a operação ainda na ajuda; flag de lista `""` ·
  _(SPEC-012-08, 09, 10, 11, 21, 22)_
- [x] **T07** — MCP: `arguments` aceita objeto só em parâmetro de path de
  schema objeto. Testes em `handler_test.go`: array e objeto
  (`json.RawMessage`, para manter a ordem) com as mesmas URLs de T06; `[]` e
  `{}`; recusa de estilo com a tool ainda em `tools/list`; objeto em query
  continua recusado · _(SPEC-012-08, 09, 10, 21, 22)_
- [x] **T08** — Docs em `comandos-gerados`, `servidor-mcp` e `limitacoes`
  (`.md` e `.pt-BR.md`), com o aviso da mudança em `label`; destacar o mesmo na
  descrição do PR · _(SPEC-012-11, 25)_
- [x] **T09** — Emendas aprovadas: SPEC-002 (parágrafo "Flags" e SPEC-002-22) e
  SPEC-004 (parágrafo "Tools" e SPEC-004-12). SPEC-007 não muda ·
  _(SPEC-012-24)_
- [x] **T10** — `make vet test build`, sem alterar o que os testes atuais de
  SPEC-002, 004 e 007 esperam (query, header e listas de Swagger 2.0) ·
  _(SPEC-012-24)_

## Verificação final

Executada após a última tarefa, antes de declarar a spec implementada:

- [x] Todo critério de aceitação da spec foi exercitado
- [x] `status` e `verificacao` da spec atualizados para o valor real
- [x] `implementado_por` lista os arquivos que de fato a realizam
- [x] Seção "Notas de estado" da spec preenchida com o que foi e o que
      não foi exercitado
- [x] Índice de `docs/specs/README.md` atualizado (a SPEC-012 ainda não está
      nele)
