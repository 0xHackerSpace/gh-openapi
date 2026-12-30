---
spec: SPEC-014
criado_em: 2026-12-29
atualizado_em: 2026-12-30
---

# Plano — SPEC-014

## Abordagem

Os campos já chegam no documento: `Operation.Deprecated`,
`Parameter.Deprecated` e `ExternalDocs` (raiz, tag, operação e schema), também
na conversão do 2.0 (`openapi2conv`, kin-openapi v0.154.0 do `go.mod`, lido no
código). `catalog.Param.Spec` e `catalog.Entry.Op.Op` já os carregam:
`internal/catalog` não muda. O trabalho é mostrar.

### Textos fixos (inglês, como o resto da saída)

| Onde | Texto |
|---|---|
| Resumo no `list` e na listagem de comandos | `[deprecated] <resumo>`; sem resumo, `[deprecated]` |
| `Subcommands:` da ajuda | `verbo (see ... --help) [deprecated]` |
| `show` e ajuda do comando | linha `Deprecated: this operation is deprecated.`, depois do resumo |
| Linha de parâmetro | `deprecated` ao fim das restrições |
| Descrição da tool | parte `Deprecated`, logo depois de `METHOD /path` |
| Aviso (CLI e MCP) | `warning: deprecated operation: METHOD /path` |
| Links no `show` | bloco `External docs:` com `operation: URL — resumo`, `tag NOME: URL — resumo`, `API: URL — resumo` |
| `component:schemas NOME` | `External docs: URL — resumo` |

Sem descrição, sai só a URL. Sem link válido, o bloco não aparece.

### Marcas

- `cmd`: um helper `summary(op)` (resumo limpo com a marca), usado por `list` e
  `groupHelp`. O texto que o `--filter` pesquisa continua sendo montado com
  `o.Op.Summary` cru.
- Parâmetro: `describe` ganha um argumento variádico de marcas, acrescentadas
  em `describeAs` depois de `spec.Constraints` **se ainda não estiverem lá**
  (SPEC-014-07). `show` e `commandHelp` passam `deprecated` quando
  `Parameter.Deprecated`. Parâmetro com `content` usa o mesmo caminho.
- A linha do `show` fica em `show()`, não em `showCommand` (que só roda com API
  registrada).
- MCP: `description` acrescenta a parte `Deprecated`; `build` (em
  `schema.go`) põe `s["deprecated"] = true` na propriedade do parâmetro, só
  quando verdadeiro. As anotações não mudam.

### Aviso ao chamar

Um ponto só: `invoke.Prepare` acrescenta `deprecated operation: METHOD /path`
(sem prefixo: `warnAll` e `withWarnings` já põem `warning: `) a `st.warnings`
**depois** de `validate` passar. A CLI (`execute` → `warnAll(invoke.Warnings(req))`, antes do
`--dry-run` e da pergunta do DELETE) e a tool (`invoke.Warnings(r)` →
`withWarnings`, uma vez por resultado, também paginado e em erro) já imprimem
esses avisos: `cmd/call.go`, `cmd/generated.go` e o `handler` não mudam por
causa do aviso. Não pode entrar antes do `validate`: `ValidationError.Warnings`
copia `st.warnings` e a chamada recusada traria o aviso. Recusa na montagem do
upload devolve `req` nulo, então também não traz.

### externalDocs

Arquivo novo `internal/spec/docs.go`, com uma função pura
`DocLink(*openapi3.ExternalDocs) string` (vazio = omitir):

1. `nil`, ou URL com qualquer rune de controle, `unicode.Cf` ou espaço: omite
   (`url.Parse` não recusa bidi nem largura zero).
2. `url.Parse`; exige esquema `http` ou `https` e `Hostname()` não vazio.
3. Com `User != nil`: zera e usa `u.String()`; sem, usa o texto original,
   inteiro (query e fragmento).
4. Descrição por `spec.Summary` (primeira linha, limpa, cortada em 80); vazia,
   não aparece.

`spec.Shown`, `spec.NoUser` e `u.Redacted()` **não** servem: o primeiro corta
query e fragmento (SPEC-014-20) e os outros deixam `xxxxx@` (SPEC-014-22).

`show` chama `DocLink` para a operação, para cada tag da operação presente em
`doc.Tags` (sem repetir; laço próprio, porque `Tags.Get` quebra com item
`null`) e para a raiz. `showSchema` chama para o schema. Nada é buscado.

### Mensagem de validação da spec (SPEC-014-22)

`api add` e `api refresh` imprimem `spec.Warnings`. Uma URL de `externalDocs`
que o `url.Parse` recusa vira `url is incorrect: parse "<URL inteira>": ...`,
com a senha (lido no código da biblioteca; não executado). Em `spec.Warnings`,
cortar a mensagem logo depois de `url is incorrect`. O corte é por texto, e
não por tipo de erro, para não depender de como a biblioteca embrulha o erro.

## Artefatos

| Arquivo | Ação | Papel |
|---|---|---|
| `internal/spec/docs.go` | criar | `DocLink` |
| `internal/spec/spec.go` | alterar | `Warnings` não repete a URL inválida |
| `internal/invoke/invoke.go` | alterar | aviso de deprecated em `Prepare` |
| `cmd/list.go` | alterar | marca no resumo |
| `cmd/generated.go` | alterar | `summary`, `groupHelp`, `commandHelp` (linha, `Subcommands:`, parâmetros), marcas em `describe` |
| `cmd/show.go` | alterar | linha de deprecated, marca do parâmetro, bloco `External docs:` |
| `cmd/schemas.go` | alterar | link do schema |
| `internal/mcpserver/server.go` | alterar | `Deprecated` na descrição |
| `internal/mcpserver/schema.go` | alterar | `deprecated: true` no parâmetro |
| `testdata/deprecated.yaml`, `testdata/deprecated-swagger2.yaml` | criar | fixtures |
| `internal/spec/docs_test.go`, `internal/invoke/deprecated_test.go`, `internal/mcpserver/deprecated_test.go`, `cmd/deprecated_test.go`, `cmd/externaldocs_test.go` | criar | testes |
| `docs/referencia`, `comandos-gerados`, `servidor-mcp`, `schemas` (`.md` e `.pt-BR.md`) | alterar | guias |
| Specs 002, 004 e 010 | alterar | emendas (ver `tasks.md`, T09) |

`CHANGELOG.md` é gerado por git-cliff na release: não é editado.

## Cobertura dos critérios

| Critério | Como é satisfeito | Como é verificado |
|---|---|---|
| SPEC-014-01 | `summary(op)` no `list` | `list` com e sem resumo; mesmas colunas |
| SPEC-014-02 | `hay` do filtro e `--tag` intocados | `--filter deprecated` não acha a marcada |
| SPEC-014-03 | linha em `show()` | `show` por nome, arquivo e URL; posição antes da descrição |
| SPEC-014-04 | linha em `commandHelp` | ajuda pelo nome gerado e por apelido |
| SPEC-014-05 | `summary` em `groupHelp`; marca em `Subcommands:` | ajuda da API, do recurso e de comando com subcomandos |
| SPEC-014-06 | marca variádica em `describe` | `show` e ajuda, parâmetro com flag, sem flag, de credencial, com `content`; cookie no `show` |
| SPEC-014-07 | marca só se ausente | parâmetro e schema deprecated: uma vez |
| SPEC-014-08 | parte em `description` | teste da descrição da tool |
| SPEC-014-09 | `s["deprecated"]` em `build` | schema inline, `$ref` e `content` |
| SPEC-014-10 | nada muda em `catalog`, envio e anotações | mesma spec com e sem a marca: nomes, flags, anotações e `--dry-run` iguais |
| SPEC-014-11 | aviso em `Prepare`, impresso por `warnAll` | comando gerado e `call`, enviado e `--dry-run` |
| SPEC-014-12 | `warnAll` vem antes de `confirm` | DELETE com terminal simulado: stderr já tem o aviso quando a pergunta é lida |
| SPEC-014-13 | aviso só no stderr; fluxo intocado | stdout e erro iguais aos da operação sem a marca, com 200 e 404 |
| SPEC-014-14 | `Prepare` roda uma vez por chamada | `--paginate` com 3 páginas: um aviso |
| SPEC-014-15 | `withWarnings` do `handler` | tool: duas chamadas seguidas, paginada, 404, corpo acima do teto; valor inválido na CLI e na tool sem aviso |
| SPEC-014-16 | `DocLink` da operação no `show` | com e sem descrição |
| SPEC-014-17 | `doc.Tags` por tag da operação | duas tags com link e uma sem; `tags` com item `null` |
| SPEC-014-18 | `doc.ExternalDocs` como `API:` | `show` |
| SPEC-014-19 | `v.ExternalDocs` em `showSchema` | `component:schemas <spec> NOME` |
| SPEC-014-20 | texto original da URL | URL longa (mais de 200) com query e fragmento |
| SPEC-014-21 | `spec.Summary` (usa `Line`) | ESC, quebra de linha, bidi e largura zero na descrição |
| SPEC-014-22 | `User = nil` em `DocLink`; corte em `Warnings` | senha sentinela ausente de `show`, `component:schemas` e `api add`/`refresh`, inclusive com URL inválida |
| SPEC-014-23 | passos 1 e 2 de `DocLink` | tabela: relativa, `ftp:`, `mailto:`, sem host, `%zz`, bidi na URL, vazia |
| SPEC-014-24 | nenhum código de rede usa o campo | servidor `httptest` com contador: `api add`, `list`, `show`, `component:schemas`, ajuda e MCP; zero requisições |
| SPEC-014-25 | tudo condicionado ao campo presente | saídas das fixtures sem os campos comparadas antes e depois (T01, T11) |
| SPEC-014-26 | a conversão copia os campos; nada próprio do 2.0 | fixture 2.0 por arquivo, URL e nome, com os casos de 01 a 05, 08, 10 a 15 e 16 a 24 |

## Conformidade com o briefing

- Nomes, validação, credencial e envio continuam num lugar só; o aviso nasce em
  `internal/invoke` e vale para CLI e MCP.
- Todas as operações seguem como comandos e tools; anotações derivadas do
  método, sem mudança.
- Sem dependência nova. `list`, `show` e `call` continuam.
- Toca URL com credencial: a fatia pede `seguranca`, além de `revisor` e
  `verificador`.

## Alternativas descartadas

- Aviso em `cmd` e no `handler` separadamente: dois pontos para a mesma regra.
- `Deprecated` em `spec.Constraints` para parâmetro: a função recebe o schema,
  não o parâmetro, e é usada também por campos e por `component:schemas`.
- `spec.Shown` para o link: corta query e fragmento.
- Campo `Deprecated` novo em `catalog`: `Param.Spec` e `Entry.Op.Op` já têm.

## Riscos

- `url.Parse` segue a RFC: em `http://a:1/b@host`, `/b@host` é caminho, não
  credencial, e sai inteiro (item 3 de "Para o Ian decidir", já decidido).
- Nenhum arquivo de `testdata/` tem hoje `deprecated` ou `externalDocs`
  (busca feita): as fixtures existentes servem de base para T01.
- O corte em `spec.Warnings` depende do texto `url is incorrect` da
  biblioteca; o teste do SPEC-014-22 quebra se ela mudar.
- O corte em `spec.Warnings` vale para toda URL inválida que use esse texto, não
  só a de `externalDocs`: perde-se o detalhe do erro, não o aviso.
- Na tool, contexto já cancelado depois de `Prepare` devolve erro com o aviso,
  embora nada tenha saído (item 1 de "Para o Ian decidir", já decidido).
- Se o `show` de Mealie passar a ter o bloco `External docs:`, o `e2e` pode
  precisar de ajuste (não conferido se a spec dele usa esses campos).

## Para o Ian decidir

Os três itens abaixo foram decididos pelo Ian em 2026-12-30, conforme a
recomendação.

1. **DELETE deprecated sem terminal e sem `--yes`.** O aviso sai e depois vem a
   recusa `was not sent`. SPEC-014-12 pede o aviso antes da pergunta; o fim do
   SPEC-014-15 diz que chamada recusada antes do envio não o traz.
   Recomendação: manter o aviso (tratar "recusada" como recusa de validação ou
   montagem). O plano segue a recomendação; o mesmo vale para o DELETE
   respondido com "não" e para a tool cancelada depois da montagem e antes do
   envio.
   **Decidido pelo Ian em 2026-12-30:** o DELETE recusado ou cancelado ainda mostra o aviso.
2. **Parâmetro cookie na ajuda do comando.** Hoje a ajuda não lista parâmetro
   cookie, então não há linha onde marcar (o `show` lista e marca).
   Recomendação: não mudar a ajuda nesta fatia.
   **Decidido pelo Ian em 2026-12-30:** a ajuda continua sem listar cookie.
3. **`@` depois do caminho em URL de `externalDocs`.** Uma senha com `/` sem
   escape (`http://a:1/b@host`) é lida pela RFC como porta e caminho, e sairia
   inteira (SPEC-014-22). Cortar até o último `@`, como `NoUser`, estragaria
   link legítimo com `@` no caminho ou na query. Recomendação: manter a leitura
   da RFC.
   **Decidido pelo Ian em 2026-12-30:** a URL é lida pela RFC.
