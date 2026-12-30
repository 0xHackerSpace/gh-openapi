---
spec: SPEC-019
criado_em: 2026-12-30
atualizado_em: 2026-12-30
---

# Tarefas — SPEC-019

Passos executáveis derivados do `plan.md`, em ordem de execução. Cada
tarefa é pequena o bastante para ser concluída e verificada isoladamente.

## Convenções

- `[ ]` pendente · `[x]` concluída · `[~]` em andamento · `[!]` bloqueada
- Toda tarefa referencia o(s) critério(s) que ajuda a satisfazer
- Tarefa bloqueada declara o que a desbloqueia
- Teste de URL confere `RawQuery`, a `RequestURI` do servidor de teste ou o
  `--dry-run`, nunca `URL.Query()`, que descarta par com `;`

## Tarefas

- [x] **T01** — Depois do merge da SPEC-018, partir da `main` e conferir os cinco
  itens do "Contrato exigido da SPEC-018" do plano e o que ela entregou de
  018-38 e 39. Item faltando volta para a sessão principal. Desbloqueia: merge da
  SPEC-018 e aprovação deste plano · _(SPEC-019-01, SPEC-019-26, SPEC-019-27)_
  Feito: itens 1 a 4 cumpridos; item 5 adaptado (ver "Conferência" no plano)
- [x] **T02** — Criar `testdata/query-allow.yaml` e testes de caracterização,
  **antes** de mudar código: query de parâmetros sem `allowReserved`; vazio sem
  `allowEmptyValue` em texto, inteiro e booleano; `--q` sem valor; path, header
  e cookie · _(SPEC-019-01, SPEC-019-13, SPEC-019-16, SPEC-019-18,
  SPEC-019-23)_
- [x] **T03** — Modo reservado na função de codificação de dado, para escalar e
  lista. Testes: cada exemplo da spec, todos os bytes, nome com reservados,
  `explode` true e false, `spaceDelimited` e `pipeDelimited` ·
  _(SPEC-019-02, SPEC-019-03, SPEC-019-04, SPEC-019-05, SPEC-019-06,
  SPEC-019-07, SPEC-019-08, SPEC-019-09)_
- [x] **T04** — Modo reservado nos valores de propriedade de objeto, em `form`
  (com e sem `explode`) e `deepObject` · _(SPEC-019-26)_
- [x] **T05** — Validação do valor decodificado (`fixes.query` e valor tipado
  para o que é juntado). Testes: `a%2Fb` com `enum`, `;` com `maxLength`, item
  com vírgula, propriedade de objeto, inválido sem requisição também em
  `--dry-run` · _(SPEC-019-20, SPEC-019-26)_
- [x] **T06** — `AllowsEmpty`, envio de `nome=` e `route()` (tira os informados
  vazios e zera o campo nos demais). Testes: tabela por tipo e restrição,
  `anyOf` e `oneOf`, `required`, lista `["", "abc"]`, ausente, path, header e
  cookie, os três estilos sem o campo · _(SPEC-019-10, SPEC-019-11,
  SPEC-019-12, SPEC-019-13, SPEC-019-14, SPEC-019-23, SPEC-019-27)_
- [x] **T07** — Swagger 2.0: copiar `allowEmptyValue` para o parâmetro
  `in: query` em `fix2`/`markParam`; `testdata/query-allow-swagger2.yaml` com
  inline, `$ref` e path item. Testes de envio e validação; ajuda e tool fecham em
  T08 e T09 · _(SPEC-019-22)_
- [x] **T08** — CLI: lista `--q=` vira `[""]` e texto da ajuda. Testes em `cmd`:
  `--q=`, `--q ""` em não booleano, `-p q=` no comando e no `call`, booleano,
  `--q` sem valor, `--help`, estilos do critério 27, Swagger 2.0 ·
  _(SPEC-019-15, SPEC-019-16, SPEC-019-17, SPEC-019-18, SPEC-019-22,
  SPEC-019-27)_
- [x] **T09** — MCP: `anyOf` e descrição em `schema.go`. Testes: schema aceita
  `""` e `[""]`; `[]` e `null` não vão; `examples` e `deprecated` preservados;
  estilos do critério 27 iguais; Swagger 2.0 · _(SPEC-019-14, SPEC-019-15,
  SPEC-019-22, SPEC-019-25, SPEC-019-27)_
- [x] **T10** — Paridade byte a byte (comando gerado, `call`, tool e
  `--dry-run`) e laço 3.0/3.1 sobre os testes de T03 a T09 ·
  _(SPEC-019-19, SPEC-019-21)_
- [x] **T11** — `query()` em `pages.go` não some com par que tem `;`; teste de
  paginação seguindo o `next` da API · _(SPEC-019-24)_
  Feito só o unitário de `query()` (`TestPagesQueryPontoEVirgula`); o seguir
  do `next` não mudou e segue coberto pelos testes da SPEC-005, sem operação
  paginável com `allowReserved` na fixture
- [x] **T12** — Guias `comandos-gerados`, `servidor-mcp`, `swagger2` e
  `limitacoes` (`.md` e `.pt-BR.md`), conforme "Docs e guias" do plano ·
  _(SPEC-019-17, SPEC-019-25)_
- [x] **T13** — Emendas em SPEC-002, 004, 007 e 012; SPEC-017 se já estiver na
  `main`, senão avisar a sessão principal; conferir 018-38 e 39 ·
  _(SPEC-019-24, SPEC-019-26, SPEC-019-27)_
  Feito: SPEC-002, 004, 007 e 012 emendadas; SPEC-018-38 entregue e 39
  conferido. A SPEC-017 não está na `main`: emenda pendente, avisada à sessão
  principal.
- [x] **T14** — `make vet test build`, sem relaxar o que os testes atuais
  esperam · _(SPEC-019-01, SPEC-019-24)_

## Retrabalho 1

Achados do `revisor` no PR #115 (2026-12-30):

- [x] **R1** — SPEC-019-22 a partir do 2.0: 11 (operação `r` obrigatória em
  `testdata/query-allow-swagger2.yaml`), 14 (`null` na tool), 16 (`--b`
  sozinho), 18 (`--i` no fim), 19 conferido na rede · _(SPEC-019-22)_
- [x] **R2** — Seção "Compatibilidade" na spec, com o efeito de `route()` em
  query com `content` conferido contra a `main` (sem mudança) ·
  _(SPEC-019-12, 23, 24)_
- [x] **R3** — 20 pela tool; 23 com path vazio · _(SPEC-019-20, 23)_
- [x] **R4** — `anyOf`/`oneOf` com valor não vazio que não decodifica: o
  motivo é "does not match the schema (...)" · _(SPEC-019-12)_

## Retrabalho 2

Achados do `revisor` no PR #115 (2026-12-30):

- [x] **S1** — `sentNonEmpty` só em schema com `anyOf`/`oneOf`; testes de
  `["1",""]` e `["",""]` em lista de inteiros (com e sem o campo), `csv` do
  2.0 com dois vazios e `content` com `null` · _(SPEC-019-12, 22)_
- [x] **S2** — Cenário `content` JSON `integer` com `allowEmptyValue` e
  `-p c=` rodado na `main` (vai `c=`) e no ramo (era recusado): `route()`
  restrito a parâmetro com `schema`; teste na suíte · _(SPEC-019-24)_
- [x] **S3** — "Compatibilidade": `["",""]` só em item não texto; Swagger
  2.0; mensagem de `anyOf`/`oneOf`; tool aceita `""` · _(SPEC-019-22, 25)_
- [x] **S4** — Teste da tool confere `  - <nome>: ` na mensagem ·
  _(SPEC-019-20)_

## Verificação final

Executada após a última tarefa, antes de declarar a spec implementada:

- [x] Todo critério de aceitação da spec foi exercitado
- [x] `status` e `verificacao` da spec atualizados para o valor real
- [x] `implementado_por` lista os arquivos que de fato a realizam
- [x] Seção "Notas de estado" da spec preenchida com o que foi e o que
      não foi exercitado
- [x] Índice de `docs/specs/README.md` atualizado
