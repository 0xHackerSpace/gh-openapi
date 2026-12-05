---
spec: SPEC-002
criado_em: 2026-12-05
atualizado_em: 2026-12-05
---

# Plano — SPEC-002

## Abordagem

Quatro partes, com dependência num só sentido:
`cmd` → `internal/catalog` e `internal/invoke` → `internal/registry` e
`internal/spec`. Os dois pacotes novos não escrevem em terminal, não leem
flags nem stdin: recebem valores e devolvem valores e erros estruturados.
São o núcleo que a fatia 4 (MCP) vai reusar sem mudança: o catálogo dá o
nome de cada operação e as entradas dela; `invoke` monta, valida e envia.
Nada do MCP nem do login é construído aqui.

| Parte | Sabe | Não sabe |
|---|---|---|
| `internal/catalog` | nomes, desempate, apelidos, entradas (parâmetros e campos do corpo, com nome de flag), forma MCP do nome | rede, terminal, pflag |
| `internal/invoke` | endereço base, URL, corpo, validação contra o schema, recusa de corpo não JSON, envio com a regra de token | nomes, flags, apelidos, confirmação |
| `internal/registry` | onde fica o arquivo de apelidos; apagá-lo com o registro | o conteúdo dos apelidos |
| `cmd` | palavras e flags da CLI, ajuda, conversão de texto da flag para JSON, confirmação do DELETE, `--dry-run`, saída | regras de nome e de validação |

### 1. Catálogo (`internal/catalog`)

`Build(doc *openapi3.T, aliases []byte) (*Catalog, []Problem)`: uma entrada
por operação de `spec.Operations(doc)`, já com o nome final. Sem arquivo de
apelidos, `aliases` é `nil` (SPEC-002-16).

**Nome gerado** (SPEC-002-07, 09, 42, 43; regra conferida no protótipo,
ver "Conferido"):

- Palavras: segmentos literais do caminho (segmento com `{` é parâmetro),
  normalizados por `norm`: separa camelCase com hífen, minúsculas, qualquer
  sequência fora de `[a-z0-9]` vira `-`, sem `-` nas pontas; segmento que
  fica vazio é descartado. `validate.txt` vira `validate-txt`. A mesma
  `norm` faz os nomes de flag (`perPage` → `per-page`, `item_id` →
  `item-id`, SPEC-002-46).
- Prefixo comum: os segmentos literais iniciais iguais em todos os
  caminhos saem dos nomes, recuando um segmento por vez até que toda
  operação fique com ao menos uma palavra. No Mealie sai `api`.
- Verbo pela tabela da spec. "Item" = último segmento é parâmetro. "Item
  correspondente" de um caminho `P` = caminho `P/{x}` (um segmento de
  parâmetro a mais) com o mesmo método. GET de coleção é `list` se existe o
  GET do item correspondente, ou se o schema da resposta 200 JSON é
  `array`, ou é objeto com propriedade `items` do tipo `array` (página);
  senão `get`.
- **PUT, PATCH e DELETE fora de item sem o mesmo método no item** (15
  operações no Mealie, ex.: `PUT /api/households/preferences`,
  `DELETE /api/households/mealplans/ical`, `PUT /api/foods/merge`): verbo
  simples (`update`, `patch`, `delete`), como o GET de objeto único vira
  `get` (Decisão D1, resolvida; linha da tabela da spec).
- Nome = palavras + verbo, em palavras separadas.

**Desempate** (SPEC-002-11 a 14, 44, 45). A chave de colisão é a forma
MCP: palavras unidas por `_` e `-` trocado por `_` (`catalog.ToolName`,
exportada para a fatia 4). Assim `a-b c` e `a b-c` colidem já aqui.

1. Agrupar pela chave. Em cada grupo, ordenar por número de parâmetros de
   caminho e, no empate, por `METHOD /path`. O primeiro fica com o nome.
2. Cada outro recebe `-by-<norm(p)>` no verbo, onde `p` é o último
   parâmetro de caminho dele que o primeiro não tem; sem tal parâmetro, o
   último parâmetro de caminho dele; sem nenhum, não recebe.
3. Reagrupar todas as operações; em cada grupo que ainda colide, em ordem
   de `METHOD /path`, a partir da segunda o verbo ganha `-2`, `-3`...
   Repetir até não haver colisão (o sufixo é escolhido para não colidir).

Só operações em grupo de colisão mudam (13). Tudo é ordenado antes de
decidir, então a ordem do documento e o mapa do Go não influem (10, 14).

**Folha e grupo** (SPEC-002-15). O catálogo guarda os nomes como lista de
palavras; um nome pode ser prefixo de outro. A busca (`Find(words)`) pega
o nome mais longo que é prefixo das palavras informadas; `Children(prefix)`
lista as próximas palavras, marcando quais fecham um comando.

**Apelidos** (SPEC-002-16 a 19). Arquivo de texto, uma entrada por linha:

```
# <apelido> = <operationId | METHOD /path>
receitas listar = GET /api/recipes
receitas nova = create_one_api_recipes_post
```

- Linhas vazias e começadas por `#` são ignoradas. A linha é cortada no
  primeiro ` = `; o apelido são palavras separadas por espaço, cada uma
  `^[a-z0-9][a-z0-9-]*$` (começa por letra ou dígito: uma palavra que
  começa por `-` seria lida como flag); o alvo é resolvido por `spec.Find`.
- Formato próprio em vez de JSON ou YAML: com `encoding/json` uma chave
  repetida passa calada (o último vence), o que quebra SPEC-002-19; YAML
  exigiria dependência direta nova. Linha também dá onde apontar o erro.
- Cada entrada é recusada, com `Problem{Line, Text, Reason}`, quando: o
  formato é inválido; o alvo não acha operação (18); o apelido repete um
  já aceito; a operação já tem apelido aceito (um nome por operação); a
  forma MCP do apelido é igual à de um nome **gerado** de outra operação
  ou de outro apelido aceito (19). A comparação é contra os nomes gerados,
  não os finais, para não depender da ordem das linhas.
- Entrada recusada não vale e a operação fica com o nome gerado: nenhum
  comando aponta para a operação errada. Entrada aceita substitui o nome
  gerado (17): `Find` não acha mais o nome gerado.
- O desempate roda só sobre os nomes gerados, então os nomes gerados não
  dependem dos apelidos.

**Entradas de cada operação** (SPEC-002-22, 24, 25, 46, 47). O catálogo dá,
por operação:

- `Params`: cada parâmetro de path, query e header, com nome original,
  `in`, schema, obrigatório, descrição, `enum` e o nome de flag `norm(nome)`.
  O nome de flag fica vazio quando colide com uma flag fixa (`header`,
  `input`, `field`, `param`, `server`, `dry-run`, `yes`, `help`) ou com
  outro parâmetro da mesma operação; esse parâmetro é informado por
  `-p nome=valor` (ver parte 4) e a ajuda diz isso.
- `Fields`: campos de primeiro nível do corpo JSON quando o schema do corpo
  é objeto com `properties`. Vira flag o campo **escalar**: tipo direto, ou
  `anyOf`/`oneOf` só de tipos, todos em `string`, `number`, `integer`,
  `boolean` e `null` (a forma do FastAPI para `Optional[str]`, que
  `spec.TypeName` já mostra como `string|null`; Decisão D2, resolvida). Não vira
  flag, e vai por `-f` ou `--input`, o campo objeto, lista ou outra
  composição; o campo cujo nome de flag é igual ao de um parâmetro (25) ou
  ao de uma flag fixa (24); dois campos cujos nomes de flag coincidem
  (nenhum dos dois). A ajuda lista os campos sem flag com o motivo.
- `Body`: `none`, `json` (com o media type escolhido: `application/json`,
  senão o primeiro `*/*+json`) ou `unsupported` (com os media types da
  spec), para SPEC-002-32.
- `Enum` para a ajuda: do schema, de `$ref` já resolvido e de dentro de
  `anyOf`/`oneOf` (34 parâmetros do Mealie têm o `enum` só dentro de
  `anyOf`, como `orderByNullPosition`). Uma função irmã de `TypeName`, em
  `internal/spec`.

### 2. Montar, validar e enviar (`internal/invoke`)

```go
type Input struct {
    Params map[string][]string // nome original -> valores (array: repetidos)
    Body   []byte              // JSON pronto, ou nil
    Header http.Header         // -H
    Server string              // --server
}
func Base(doc *openapi3.T, regBase, server string) (string, error)
func Prepare(doc *openapi3.T, op spec.Operation, base string, in Input) (*http.Request, []byte, error)
func Send(req *http.Request, body []byte) (status string, code int, resp []byte, err error)
```

- `Base`: a regra que hoje está em `call` (`--server`, senão base do
  registro, senão `servers[0]`; precisa ser absoluta).
- `Prepare`, nesta ordem, sem rede:
  1. Corpo `unsupported`: erro que nomeia os media types (32), salvo GET e
     DELETE com corpo opcional e nada informado, que seguem sem corpo
     (decisão do Ian). `pattern` que o RE2 não compila: um compilador
     próprio (`Options.RegexCompiler` e `SetSchemaRegexCompiler`) o troca
     por um que aceita tudo e avisa por `invoke.Warn`; a CLI mostra no
     stderr.
  2. Parâmetro informado que não existe na operação: erro (como hoje).
  3. Monta URL (path com `url.PathEscape`, query com `Add` para cada
     valor), headers dos parâmetros, depois `-H` (como hoje, `-H` vence), e
     `Content-Type` do media type JSON quando há corpo.
  4. Valida com `openapi3filter.ValidateRequest` sobre um clone da
     requisição (`Route` montada à mão com `doc`, caminho, `PathItem`,
     método e operação; `PathParams` com os valores informados), com
     `Options{MultiError: true, SkipSettingDefaults: true,
     AuthenticationFunc: openapi3filter.NoopAuthenticationFunc}`. A
     segurança não é validada (a credencial não é assunto da validação; o
     token é posto depois, no envio). Para 3.1 a biblioteca usa sozinha o
     validador JSON Schema 2020-12.
  5. Erro de validação vira `*ValidationError{Problems []Problem}`, com
     `In` (`path`, `query`, `header`, `body`), `Name` (nome do parâmetro,
     de `RequestError.Parameter`; ou o campo do corpo, do
     `SchemaError.JSONPointer()` ou do trecho `at '/x'` /
     `missing property 'x'` da mensagem) e `Reason` (as linhas úteis da
     mensagem, sem o dump de `Schema:`/`Value:` e sem a URL fictícia
     `https://example.com/schema.json#` que o validador 2020 põe).
  6. Devolve a requisição e os **bytes originais** do corpo. O envio usa
     esses bytes, não o que a validação leu: o valor válido sai igual (31).
- Não há opção de pular a validação (49): `Prepare` sempre valida.
- `Send`: `client(req.URL)` + `Do` + leitura da resposta. `client` é o
  `ghClient` de hoje, **movido sem mudar uma linha de lógica** de
  `cmd/call.go` para `internal/invoke/token.go`, com `githubHosts` e
  `semTokenFora`; o gancho de teste `testTransport` vira `invoke.Transport`
  (nil em produção, mesmo comentário). Os testes `TestGhClient*` vão
  junto; os de `call` continuam em `cmd` e trocam `testTransport` por
  `invoke.Transport`. Motivo: a fatia 4 envia pelo mesmo caminho. Primeira
  tarefa da fatia, sozinha, com `seguranca` revisando o diff como
  movimento puro.

### 3. Registro (`internal/registry`)

- `AliasFile(name) string` = `<Dir()>/<nome>.aliases` (o nome já é
  validado, sem `/`). `Aliases(name) ([]byte, error)`: conteúdo, ou `nil`
  sem erro quando o arquivo não existe. `List` já filtra `*.json`.
- `Remove` apaga também `<nome>.aliases`, se existir (21: "deixam de
  valer"; sem isso um `api add` do mesmo nome os reviveria). Ver Riscos.
- `Prepare`, `Save` e `Resolve` não mudam. A fatia só usa a spec do
  instantâneo: `$ref` externo continua impossível (SPEC-001-17 e 24).

### 4. CLI (`cmd`)

- **Despacho.** `Run`, no `default`: se `args[0]` é nome válido com
  registro (`registry.Get`), vai para `runAPI`; senão, o erro atual de
  comando desconhecido. Caminho ou URL nunca é nome válido (06). Os
  comandos fixos vêm antes no `switch` e os nomes reservados já impedem
  colisão (SPEC-001-09).
- **`runAPI`** (`cmd/generated.go`): abre o instantâneo, `catalog.Build`
  com `registry.Aliases`. As palavras são os argumentos iniciais que não
  começam com `-`; o resto vai para o `pflag`. `Find` acha o comando; sobra
  de palavra, ou palavra que não leva a nada, dá o erro de 05 (nomeia a
  palavra e cita `gh openapi <api> <prefixo> --help`), e lista os
  problemas de apelido, se houver. Sem comando e com grupo (`gh openapi
  mealie`, `gh openapi mealie recipes`), ou com `-h/--help`: ajuda.
- **Ajuda** (03, 15, 17): da API e de um grupo, as próximas palavras (com
  marca do que é comando e do que é grupo) e os problemas de apelido; de um
  comando, `METHOD /path`, resumo, apelido se houver (e o nome gerado que
  ele substitui), as flags com nome original, tipo (`TypeName`),
  obrigatório, `enum` e descrição, os campos sem flag com o motivo, as
  flags fixas e, se o comando também é grupo, os subcomandos. Vai para
  `out` e retorna `nil`.
- **Flags.** Um `pflag.FlagSet` por comando: as fixas de `call`
  (`-H`, `--input`, `-f`, `--server`, `--dry-run`), `--yes`, `-h/--help`,
  `-p nome=valor` (repetível, para parâmetro sem flag gerada e igual ao de
  `call`), e uma flag por entrada com nome de flag. Todas as geradas são
  texto (`StringArray` para parâmetro de tipo `array`, repetível); as
  booleanas aceitam a forma sem valor (`NoOptDefVal = "true"`). Flag
  desconhecida: o erro do `pflag` mais "veja `gh openapi <api> <comando>
  --help`" (23). O mesmo parâmetro por flag e por `-p`: erro.
- **Corpo.** Campos por flag e `-f` formam um objeto; o valor de uma flag
  de campo vira JSON pelo tipo do schema (texto fica texto se o tipo
  aceita `string`; senão número ou booleano; `null` literal se aceita
  `null`); texto que não converte é erro que nomeia a flag. `-f` mantém a
  regra atual (JSON se válido, senão texto). Campo repetido entre flag e
  `-f`: erro. `--input` com flag de campo ou `-f`: erro, como hoje.
- **Envio comum a `call` e gerados** (26, 27, 33 a 37, 48): uma função
  `execute(out, doc, op, base, input, dry, yes)` em `cmd/call.go`:
  `invoke.Prepare`; erro de validação formatado com o nome que a pessoa
  usou (flag gerada; `-p nome` em `call`; `campo x (-f x=...)` para corpo);
  `--dry-run` imprime como hoje e retorna (sem perguntar); DELETE sem
  `--yes` passa pela confirmação; depois `invoke.Send` e a saída de hoje
  (JSON indentado, erro em HTTP >= 400).
- **Confirmação.** A pergunta `s/N` de `api refresh` sai para uma função
  `confirm(out, msg)` (terminal em stdin e stdout via `term.IsTerminal`; sem
  terminal, erro que cita `--yes`). DELETE mostra `DELETE <url>` (35:
  mensagem cita `--yes`). Só o método decide.
- **`call`**: passa a usar `execute` e ganha `--yes`. Continua com `-p`
  em mapa simples (último vence), como hoje; mudam só validação e
  confirmação (38).
- **`show`** (04, 17): quando o argumento é nome registrado, mostra também
  `Comando: gh openapi <api> <nome>` (com "apelido de <gerado>" quando
  for o caso).
- **`api show`** (20): `Apelidos: <arquivo> (N válidos)` ou
  `Apelidos: nenhum (crie <arquivo>)`, mais os problemas.
  **`api refresh` e `api add --force`** (21): depois de gravar, constroem o
  catálogo novo com o arquivo existente e avisam as entradas recusadas.
  **`api remove`**: diz se o arquivo de apelidos foi apagado.
- **Texto de uso** (`cmd/cmd.go`) e `README.md`: forma
  `gh openapi <api> <recurso...> <verbo>`, apelidos, validação, `--yes`.

### 5. Ponta a ponta

Novo teste em `e2e/mealie_test.go`, `GH_CONFIG_DIR` temporário, registro
pela URL da spec do Mealie do CI e autenticação por `-H`: `recipes create
--name <único>` (resposta é o slug), `recipes list`, `recipes get --slug`,
alteração por `recipes patch --slug` com um campo, `recipes delete --slug
--yes`, e `recipes get` final com HTTP 404 (39). Antes do DELETE:
`recipes create` sem `--name` é recusado e a contagem de `recipes list`
não muda; `recipes delete --slug` sem `--yes` (stdin do `go test` não é
terminal) é recusado e `recipes get` ainda acha a receita (40). No mesmo
arquivo, as asserções de nome sobre a spec real: 288 nomes distintos
também na forma MCP, os nomes citados em 08, 12, 42, 43 e 44, nenhum
começando por `api`. O job `e2e` do CI não muda.

## Artefatos

| Arquivo | Ação | Papel |
|---|---|---|
| `internal/catalog/catalog.go` | criar | `Build`, `Catalog`, `Find`, `Children`, `ToolName`, entradas (`Params`, `Fields`, `Body`) |
| `internal/catalog/names.go` | criar | `norm`, prefixo comum, verbo, desempate |
| `internal/catalog/aliases.go` | criar | Leitura do arquivo de apelidos e recusas com linha |
| `internal/catalog/*_test.go` | criar | Tabelas de nome, desempate, determinismo (ordem embaralhada), apelidos, entradas |
| `testdata/nomes.yaml` | criar | Spec 3.1 pequena com: prefixo comum, `bulk-*`, GET lista por item, por array e por página, objeto único, folha e grupo, as três formas de colisão (incl. `a-b c` × `a b-c` e sufixo numérico), `validate.txt`, `enum` dentro de `anyOf`, parâmetro igual a flag fixa, campo igual a parâmetro, corpo multipart e urlencoded, corpo não objeto, DELETE |
| `internal/invoke/invoke.go` | criar | `Input`, `Base`, `Prepare`, `ValidationError`, `Send` |
| `internal/invoke/token.go` | criar (movido) | `client`, `githubHosts`, `semTokenFora`, `Transport`: o código de `cmd/call.go`, sem mudança de lógica |
| `internal/invoke/*_test.go` | criar | Validação (3.0 e 3.1), mensagens, corpo intacto, recusa de não JSON, testes `TestGhClient*` movidos |
| `internal/spec/spec.go` | alterar | `Enum(*SchemaRef)` ao lado de `TypeName` |
| `internal/registry/registry.go` | alterar | `AliasFile`, `Aliases`; `Remove` apaga o arquivo de apelidos |
| `internal/registry/registry_test.go` | alterar | Remoção do arquivo de apelidos |
| `cmd/generated.go` | criar | `runAPI`, ajuda, flags geradas, conversão de valor de campo |
| `cmd/generated_test.go` | criar | Testes de CLI dos comandos gerados com `GH_CONFIG_DIR` temporário e `httptest` |
| `cmd/call.go` | alterar | `execute` comum; `--yes`; token sai para `invoke` |
| `cmd/api.go` | alterar | `confirm` extraído; apelidos em `show`, `refresh`, `add --force`, `remove` |
| `cmd/show.go` | alterar | Nome do comando quando por registro |
| `cmd/cmd.go` | alterar | Despacho para API registrada; texto de uso |
| `cmd/cmd_test.go`, `cmd/api_test.go` | alterar | `invoke.Transport`; ajustes de SPEC-002-38 |
| `e2e/mealie_test.go` | alterar | Teste de SPEC-002-39 e 40 e asserções de nome |
| `README.md` | alterar | Uso dos comandos gerados e dos apelidos |
| `go.sum` | alterar | Ver Conformidade |

## Cobertura dos critérios

Iniciada pelo `arquiteto`, completada pelo `planejador`. "Unit" =
`go test ./...`; "e2e" = `make e2e` contra o Mealie `v3.32.0` do CI.
Fixture: `testdata/nomes.yaml` (T04). A coluna de verificação cita a tarefa
de `tasks.md` que escreve o teste. Os 49 critérios estão aqui (01 a 49).

| Critério | Como é satisfeito | Como é verificado |
|---|---|---|
| SPEC-002-01 | Toda operação do catálogo tem nome e é achada por `Find`; `runAPI` executa o que `Find` acha | Unit (T07): para cada operação de `nomes.yaml`, `Find(nome)` devolve a mesma operação. Unit (T13): cada operação de `nomes.yaml` pelo comando gerado com `--dry-run` imprime o `METHOD` e a URL dela, ou (corpo não JSON) a recusa de 32 que nomeia o formato. e2e (T19): `Find(nome)` devolve a operação nas 288 do Mealie; pela CLI, uma amostra por verbo. Ver Lacunas: o `--dry-run` nas 288 foi trocado |
| SPEC-002-02 | Catálogo construído em memória a partir do instantâneo; nenhuma escrita fora de `registry.Save` e do arquivo de apelidos da própria pessoa | Unit (T13): depois de `api add` e de rodar comandos gerados (incl. ajuda e erro), a pasta de registros só tem `<nome>.json`, e `<nome>.aliases` só quando o teste o criou |
| SPEC-002-03 | Ajuda de API, grupo e comando em `cmd/generated.go`; `enum` por `spec.Enum` | Unit (T02): `Enum` sobre `enum` direto, `$ref` e dentro de `anyOf`. Unit (T13): ajuda da API lista recursos; de um recurso, os verbos; de um comando, `METHOD /path`, resumo e, por flag, nome original, tipo, obrigatório, `enum` e descrição |
| SPEC-002-04 | `show` com argumento registrado mostra `Comando: gh openapi <api> <nome>` | Unit (T16): `show <api> <operationId>` contém o nome gerado; com apelido, o apelido |
| SPEC-002-05 | Erro de `runAPI` quando `Find` não acha ou sobra palavra | Unit (T13): recurso inexistente e verbo inexistente; o erro nomeia a palavra e cita `gh openapi <api> ... --help`; `httptest` sem requisição |
| SPEC-002-06 | Despacho só para nome válido com registro | Unit (T13): `gh openapi ./x.yaml recipes list` e `gh openapi https://h/x.yaml recipes list` dão "comando desconhecido"; os testes atuais de `list`/`show`/`call` por caminho e URL seguem verdes (T18) |
| SPEC-002-41 | Palavras iniciais sem `-` + `Find` | Unit (T13): `gh openapi <api> recipes list --dry-run` imprime o `GET` de `/recipes`. e2e (T19): `mealie recipes list --dry-run` começa com `GET $MEALIE_URL/api/recipes` |
| SPEC-002-07 | `names.go`: palavras literais + verbo da tabela (com a linha de D1) | Unit (T05): tabela operação → nome sobre `nomes.yaml`, uma linha por linha da tabela de verbos. e2e (T19): os nomes citados na spec |
| SPEC-002-08 | `bulk-*` só com o mesmo método no item correspondente | Unit (T05): PUT, PATCH e DELETE de coleção com e sem o item. e2e (T19): exatamente os 5 do Mealie são `bulk-*` |
| SPEC-002-09 | `norm` nos nomes; regex `^[a-z0-9][a-z0-9-]*$` no apelido | Unit (T05): todo nome do catálogo casa a regex por palavra; `validate.txt` → `validate-txt`. Unit (T08): apelido com maiúscula, `_`, acento ou começando por `-` recusado |
| SPEC-002-10 | Tudo ordenado antes de decidir; nada depende da ordem do mapa | Unit (T06): `nomes.yaml` com caminhos e métodos reordenados (YAML reescrito em outra ordem) dá o mesmo mapa `METHOD /path` → nome; 20 construções seguidas iguais |
| SPEC-002-11 | Chave de colisão na forma MCP (`ToolName`) | Unit (T06): caso `a-b c` × `a b-c` sai distinto; em todo catálogo de teste `ToolName` é único. Unit (T08): apelido igual na forma MCP recusado. e2e (T19): 288 `ToolName` únicos |
| SPEC-002-42 | Prefixo literal comum removido enquanto toda operação mantém uma palavra | Unit (T05): spec com prefixo removível, e spec em que remover deixaria operação sem palavra (prefixo fica). e2e (T19): nenhum nome começa por `api` |
| SPEC-002-43 | Verbo do GET fora de item: `list` por item, array ou página; senão `get` | Unit (T05): os três casos de `list` e o objeto único. e2e (T19): `app about get`, `recipes list` |
| SPEC-002-12 | Desempate (passos 1 a 3) | Unit (T06): as formas de colisão do Mealie reproduzidas em `nomes.yaml`. e2e (T19): os 3 pares do Mealie distintos, com os nomes de "Conferido" |
| SPEC-002-13 | Só operações em grupo de colisão mudam | Unit (T06): nomes fora de colisão iguais aos da regra básica (função da regra básica chamada à parte) |
| SPEC-002-14 | Ordenação antes de decidir | Unit (T06): ordem embaralhada (ver 10) inclui os casos de colisão e de sufixo numérico |
| SPEC-002-15 | `Find` pega o nome mais longo; `Children` marca comando e grupo | Unit (T07): `Find` e `Children` no caso folha e grupo. Unit (T13): `recipes create` executa e `recipes create url ...` também; a ajuda de `recipes create` mostra os subcomandos. e2e (T19): `recipes create` e `recipes create url` existem no catálogo |
| SPEC-002-44 | Passo 2 do desempate (`-by-<parâmetro>`) | Unit (T06). e2e (T19): `recipes exports get` e `recipes exports get-by-slug` |
| SPEC-002-45 | Passo 3 do desempate (sufixo numérico) | Unit (T06): grupo que segue colidindo depois de `-by-`, sufixos em ordem de `METHOD /path` a partir da segunda |
| SPEC-002-16 | `Build(doc, nil)` | Unit (T08): catálogo sem apelidos igual ao gerado. Unit (T13): sem arquivo, comandos rodam pelo nome gerado |
| SPEC-002-17 | Apelido aceito substitui o nome gerado em `Find` | Unit (T08): `Find` acha pelo apelido e não pelo gerado. Unit (T13): roda pelo apelido; o nome gerado dá o erro de 05; a ajuda mostra apelido, operação e nome substituído. Unit (T16): `show` mostra o apelido |
| SPEC-002-18 | Alvo resolvido por `spec.Find` | Unit (T08): por `operationId` e por `METHOD /path`; alvo inexistente recusado com o número da linha e o texto |
| SPEC-002-19 | Recusas de `aliases.go` com `Problem{Line, Text, Reason}` | Unit (T08): formato inválido, apelido repetido, operação com dois apelidos, igual a nome gerado de outra, igual na forma MCP; a operação de cada recusa segue no nome gerado e nenhum nome aponta para outra operação. Unit (T13): a ajuda e o erro de 05 listam os problemas |
| SPEC-002-20 | `api show` com a linha `Apelidos:` | Unit (T16): sem arquivo, com arquivo válido (contagem) e com entrada recusada (problema listado) |
| SPEC-002-21 | `registry.Remove` apaga `<nome>.aliases`; `refresh` e `add --force` reconstroem o catálogo e avisam | Unit (T03): `Remove` apaga o arquivo e não falha sem ele. Unit (T16): `api remove` diz que apagou e um novo `api add` do mesmo nome não tem apelidos; `refresh` com operação sumida mantém o arquivo e avisa a entrada; idem `add --force` |
| SPEC-002-22 | `Params` com nome de flag; obrigatório pela validação (`invoke.Prepare`), mensagem com o nome da flag em `cmd` | Unit (T09): todo parâmetro de path, query e header de `nomes.yaml` tem entrada. Unit (T14): cada um aceito como flag; obrigatório de path e de query ausente nomeia a flag (`--slug`) e `httptest` sem requisição |
| SPEC-002-23 | Erro do `pflag` mais dica de ajuda | Unit (T14): `--nao-existe` recusado, a mensagem cita `--help` do comando, sem requisição |
| SPEC-002-24 | Nome de flag vazio quando colide com flag fixa ou outro parâmetro; o valor vai por `-p` | Unit (T09): parâmetro `input` e campo `server` de `nomes.yaml` sem flag. Unit (T14): `-p input=...` chega como parâmetro, `--input` segue sendo o corpo, a ajuda diz isso; nenhuma flag gerada com nome de flag fixa |
| SPEC-002-25 | Campo igual a parâmetro fica sem flag; vai por `-f` | Unit (T09, T14): `--slug` é o parâmetro, `-f slug=...` o campo, a ajuda diz isso. e2e (T19): ajuda de `recipes update` cita `slug` por `-f` |
| SPEC-002-26 | `execute` comum a `call` e gerados | Unit (T15): para as mesmas operações e valores (GET com query, POST com corpo, DELETE), saída de `--dry-run` do gerado == de `call` |
| SPEC-002-27 | `execute` e `invoke.Send`; regra de token movida sem mudança (T01) | Unit (T01): `TestGhClient*` e `TestCall*Token*` verdes antes e depois do movimento. Unit (T15): resposta indentada, erro em HTTP 404, e um teste de token (host desconhecido e host conhecido em https) repetido por comando gerado |
| SPEC-002-46 | `norm` | Unit (T05): `perPage` → `per-page`, `item_id` → `item-id`, `orderByNullPosition` → `order-by-null-position` |
| SPEC-002-47 | `Fields` (escalar ou `null`, D2) | Unit (T09): campo escalar e `string\|null` viram flag; objeto, lista, `anyOf` com objeto e corpo array não viram. Unit (T14): os sem flag chegam por `-f` e `--input` |
| SPEC-002-28 | `Prepare` passo 4 sobre os parâmetros | Unit (T11): inteiro com texto e valor fora do `enum`, em spec 3.0 (`petstore.yaml`) e 3.1 (`nomes.yaml`); `ValidationError` com `In`, `Name` e a regra. Unit (T14): mensagem da CLI com o nome da flag; `httptest` sem requisição |
| SPEC-002-29 | `Prepare` passo 4 sobre o corpo | Unit (T11): obrigatório ausente, tipo, `enum`, `minimum` e `exclusiveMinimum` (validador antigo e 2020-12); `Name` é o campo |
| SPEC-002-30 | Validação sobre o corpo final, antes do `--dry-run` | Unit (T14): corpo inválido por flag de campo, por `-f` e por `--input`, cada um com e sem `--dry-run`; nada impresso como requisição e nada enviado |
| SPEC-002-31 | Envio dos bytes originais; `SkipSettingDefaults` | Unit (T11): `Prepare` devolve os bytes recebidos, byte a byte (espaçamento, `1.50`, ordem de chaves); query sem default acrescentado. Unit (T15): o `httptest` recebe o corpo de `--input` igual ao arquivo |
| SPEC-002-32 | `Body unsupported` recusado em `Prepare` antes de montar, salvo GET e DELETE opcional sem corpo (Unit: `TestCorpoNaoJSONOpcional`, `TestCorpoNaoJSONOpcionalCLI`) | Unit (T09): `Body` de multipart e urlencoded é `unsupported` com os media types. Unit (T10): `Prepare` recusa nomeando o formato. Unit (T13): comando e ajuda existem; envio e `--dry-run` recusados, `httptest` sem requisição |
| SPEC-002-48 | `call` usa `execute` | Unit (T12): os casos de 28 a 30 por `call` dão o mesmo erro (mesmo `ValidationError`; muda só o nome mostrado: `-p nome` em vez da flag). Unit (T15): mesma operação inválida por `call` e pelo gerado, ambas recusadas sem requisição |
| SPEC-002-49 | `Prepare` sem opção de pular | Unit (T11): `Prepare` não tem parâmetro nem campo de `Input` para isso (assinatura). Unit (T14): ajuda de comando gerado e de `call` sem flag de pular. Revisão (`revisor`) |
| SPEC-002-33 | `confirm` no DELETE, com terminal e stdin trocáveis em teste | Unit (T12, T15): com terminal simulado, a pergunta contém `DELETE` e a URL; resposta `n`, vazia ou outra que não `s`/`sim` não envia; `s` envia. Terminal real: manual (ver Lacunas) |
| SPEC-002-34 | `--yes` pula `confirm` | Unit (T12, T15): gerado e `call` enviam DELETE com `--yes`, sem pergunta na saída |
| SPEC-002-35 | `confirm` sem terminal | Unit (T12, T15): recusa cita `--yes`; `httptest` sem requisição; gerado e `call` |
| SPEC-002-36 | `--dry-run` tratado antes da confirmação | Unit (T12, T15): DELETE com `--dry-run`, sem `--yes` e com terminal simulado: nenhuma pergunta, nada enviado |
| SPEC-002-37 | Só o método DELETE chama `confirm` | Unit (T12, T15): GET, POST, PUT e PATCH sem terminal e sem `--yes` enviam, sem pergunta |
| SPEC-002-38 | Testes atuais mantidos; `call` muda só em validação e DELETE | Unit (T18): suíte de antes verde; diff dos testes antigos limitado a `testTransport` → `invoke.Transport` (T01). Nenhum teste atual envia DELETE ou dado inválido por `call` (conferido na leitura: `createPet -f age=3` passa porque o schema não fecha propriedades); se algum quebrar, o ajuste é anotado no PR |
| SPEC-002-39 | Teste novo em `e2e/mealie_test.go` | e2e (T19): criar, listar, ler, alterar e apagar com `--yes`, só comandos gerados, `-H` com o token; `get` final dá HTTP 404 |
| SPEC-002-40 | idem | e2e (T19): `recipes create` sem `--name` recusado e a contagem de `recipes list` igual antes e depois; `recipes delete` sem `--yes` recusado (sem terminal) e `recipes get` ainda acha a receita |

### Lacunas conhecidas

- **33, pergunta em terminal real:** o plano do `arquiteto` deixava a
  pergunta só manual. O `planejador` propõe (T12) que `confirm` leia o
  terminal e a entrada por duas variáveis de pacote trocáveis em teste,
  como `testTransport` hoje (`isTerminal func() bool` e `stdin io.Reader`).
  Assim pergunta, "não" e "sim" ficam em teste unitário; só o terminal de
  verdade fica manual. Isso também evita que `go test` rodado num terminal
  pare esperando resposta. Se a sessão principal recusar, 33 volta a ser
  manual na pergunta e na resposta "não".
- **01 pela CLI nas 288 operações:** o plano previa `--dry-run` com valores
  fictícios nas 288. Não funciona como prova: `--dry-run` valida antes de
  imprimir (30), e na varredura do protótipo só 187 passam com corpo `{}`;
  valores fictícios teriam de casar `format` (`uuid`, `date`) e `enum` de
  cada parâmetro. Troca: o e2e confere `Find(nome) == operação` nas 288
  sobre a spec real, e a CLI numa amostra (um comando por verbo, mais
  folha e grupo). O caminho da CLI até `Find` é o mesmo para toda operação.
- **40, "o Mealie não registra a tentativa":** verificado pela contagem de
  receitas; não há log do Mealie consultado.
- **Mensagens de validação:** o texto vem da biblioteca e muda entre o
  validador 3.0 e o 2020-12 (ver Conferido); os testes conferem o nome do
  parâmetro ou campo e a regra, não a frase inteira.
- **Obrigatório de path ausente (22):** o plano entrega à validação a
  recusa de parâmetro obrigatório. Com `PathParams` sem a chave, não foi
  conferido que `openapi3filter` recusa com `RequestError.Parameter`
  preenchido (no protótipo os obrigatórios de path estavam sempre
  preenchidos). T11 testa; se não recusar, `Prepare` confere obrigatório
  antes de validar, como `call` faz hoje.
- **Spec `v3.32.0`:** as asserções de nome do e2e (T19) são a primeira
  conferência na versão do CI; se divergirem da `nightly`, corrigir o
  teste, não a regra, e anotar no PR.

## Decisões do dono (resolvidas)

Decididas pelo Ian em 2026-12-05, ambas como o plano recomendava, e já
registradas na `spec.md`.

- **D1 — resolvida.** PUT, PATCH e DELETE fora de item, sem o mesmo método
  no item, recebem o verbo simples (`update`, `patch`, `delete`; ex.:
  `foods merge update`, `households mealplans ical delete`). Linha nova na
  tabela de verbos da spec. São 15 operações no Mealie.
- **D2 — resolvida.** Campo de primeiro nível que aceita um escalar ou
  `null` (ex.: `string|null`, o `Optional[...]` do FastAPI) conta como
  escalar e vira flag (SPEC-002-47). No protótipo: 378 campos viram flag e
  76 vão por `-f`.

## Conformidade com o briefing

- **Bibliotecas:** só `kin-openapi` v0.153.0 (pacotes `openapi3filter` e
  `routers`, do mesmo módulo), `go-gh` e `pflag`, já diretas. Nenhuma
  dependência direta nova. Conferido numa cópia: `go mod tidy` com
  `openapi3filter` não muda o `go.mod`; o `go.sum` ganha 2 linhas de
  checksum de `github.com/gorilla/mux` v1.8.0 (usado nos testes da
  `kin-openapi`; não entra no binário). YAML para os apelidos foi
  descartado justamente para não tornar `yaml` direta.
- **Sem gerar código por API:** catálogo em memória, do instantâneo (02).
- **Nomes:** caminho + verbo, `bulk-<verbo>`, apelidos, desempate
  determinístico, e a forma MCP (`ToolName`) definida e usada como chave
  de colisão desde já.
- **MCP e CLI no mesmo núcleo:** `catalog` e `invoke` não importam `cmd`.
  A fatia 4 lê `Catalog` para as tools (nome, `Params`, `Fields`, método
  para `readOnlyHint`/`destructiveHint`) e chama `invoke.Prepare` e
  `invoke.Send`. A confirmação do DELETE fica em `cmd`; no MCP é só a
  anotação.
- **Credenciais:** a regra de token de `cmd/call.go` (PR #7, SPEC-001-30)
  é movida sem mudança para `invoke`; comandos gerados e `call` passam
  pelo mesmo `client`. A validação não vê nem pede credencial
  (`NoopAuthenticationFunc`). A fatia 3 troca a origem do token num lugar.
- **`$ref`:** comandos gerados só existem para API registrada, aberta do
  instantâneo com referência externa proibida. `call` por caminho ou URL
  segue com a política de origem. Conferido que o validador 2020-12 não
  lê o disco por `$schema` ou `$dynamicRef` com `file://` (ver Conferido).
- **`list`, `show`, `call` continuam;** validação antes do envio;
  confirmação do DELETE com `--yes`.

## Alternativas descartadas

- **Validar com código próprio:** reimplementar tipo, `enum`, obrigatório e
  restrições para 3.0 e 3.1; `openapi3filter` já faz, inclusive 2020-12.
- **Validar com `schema.VisitJSON` por parâmetro:** precisa repetir a
  decodificação por estilo (`form`, `explode`) que o `openapi3filter` já
  faz.
- **Roteador da biblioteca (`routers/gorillamux` ou `legacy`) para achar a
  rota:** já sabemos a operação; `gorillamux` puxaria `gorilla/mux` como
  dependência real. A `Route` é montada à mão.
- **`cobra` para a árvore de comandos e a ajuda:** dependência nova, e a
  árvore muda por API em tempo de execução; `pflag` por comando basta.
- **Um nome por operação com hífen** e **`operationId` como nome:**
  descartados na spec.
- **Apelidos em JSON ou YAML:** chave repetida some em JSON; YAML é
  dependência direta nova.
- **Apelidos dentro do `<nome>.json` do registro:** o arquivo é reescrito
  por `refresh` e `add --force`, e não é para edição à mão.
- **Prefixar a flag que colide (`--param-input`):** pode colidir de novo e
  é mais uma regra de nome; `-p` já existe em `call`.
- **Confirmação no núcleo:** o MCP não pergunta (anotação), então a
  pergunta é da CLI.
- **Deixar o envio e a regra de token em `cmd`:** a fatia 4 teria de mover
  de qualquer jeito; mover agora, sozinho e revisado, evita fazê-lo junto
  com o MCP.

## Riscos

- **Mensagens de validação da biblioteca.** Os erros do validador 2020-12
  trazem `jsonschema validation failed with
  'https://example.com/schema.json#'` e o campo só no texto (`missing
  property 'name'`). Extrair o nome do campo do texto é frágil a uma troca
  de versão da `kin-openapi`. Sinal: teste de mensagem quebra ao subir a
  biblioteca.
- **Validadores mistos.** No Mealie o `exclusiveMinimum` saiu pelo
  validador antigo (`number must be more than 0`, erro interno
  `MultiError`) e o resto pelo 2020-12. O formatador precisa tratar as
  duas formas. Sinal: mensagem sem nome de campo.
- **Spec do Mealie `v3.32.0` não conferida;** o protótipo usou a
  `nightly` de `demo.mealie.io`. Sinal: as asserções de nome do e2e
  falham. Nomes do Mealie mudam quando a spec muda; isso é esperado e o
  apelido existe para isso.
- **Nome como contrato da fatia 4:** qualquer ajuste depois (verbos,
  escalar, regra de página) muda nomes de tools.
- **"Página" = objeto com `items` array:** cobre o Mealie (`PaginationBase`);
  outras APIs usam `results` (NetBox) ou `data`. Sinal: no teste de escala
  do NetBox, coleções sem GET de item viram `get`.
- **`api remove` apaga o arquivo de apelidos**, que a pessoa editou. A
  saída diz que apagou. Alternativa seria mantê-lo e recusá-lo até um
  novo `add`; mais regra para pouco ganho.
- **Formato de apelido próprio:** `METHOD /path` com ` = ` dentro do
  caminho quebraria o corte; não existe no Mealie nem é comum.
- **Mudança em `call`:** quem envia corpo inválido ou DELETE em script sem
  `--yes` passa a falhar. Decidido na spec.
- **Movimento da regra de token:** um erro no movimento abre envio de
  token a host errado. Mitigação: tarefa isolada, testes de token
  inalterados e verdes antes e depois, revisão do `seguranca`.
- **Custo por comando:** cada invocação abre o instantâneo e monta o
  catálogo. A validação das 288 operações levou cerca de 0,1 s no total no
  protótipo; a abertura do instantâneo do Mealie não foi medida aqui.

## Conferido

Em pasta temporária fora do repo, com a spec pública de `demo.mealie.io`
(`openapi: 3.1.0`, `info.version: nightly`, 200 caminhos) e
`kin-openapi` v0.153.0:

- **Validação 3.1 (`openapi3filter.ValidateRequest`, `Route` montada à
  mão, opções acima):** `perPage=abc` recusado nomeando `perPage`;
  `orderDirection=up` recusado com os valores do `enum`; `duration=0`
  recusado por `minimum`; `tags` repetido (`anyOf` array/null) aceito;
  booleano `sim` recusado; corpo `{}` em `POST /api/recipes` recusado por
  `name` ausente; `{"name":1}` recusado com ponteiro `/name`; corpo
  ausente obrigatório recusado; `recipeScale: 0` recusado por
  `exclusiveMinimum`; `date` inválida recusada por `format`; corpo não
  array em `PUT /api/recipes` recusado; corpo válido sai byte a byte igual
  com `SkipSettingDefaults`. Varredura das 288 operações (obrigatórios de
  path preenchidos, corpo `{}` quando JSON): nenhum pânico nem erro de
  compilação de schema; 187 válidas, as demais recusadas por regra do
  schema; cerca de 0,1 s no total.
- **Leitura de disco pela validação:** schema 3.1 com `$schema` e
  `$dynamicRef` em `file://` apontando para arquivo sentinela inválido
  validou sem erro (o arquivo não foi lido); `$id` + `$ref` relativo foi
  recusado já na abertura (referência externa proibida).
- **Nomes (protótipo da regra acima):** 288 operações, 288 nomes únicos
  também na forma MCP; o desempate alterou só 3 (`groups ai-providers
  providers test create-by-provider-id`, `recipes exports get-by-slug`,
  `households shopping lists recipe create-by-recipe-id`); 5 `bulk-*`, os
  de SPEC-002-08; `recipes list`, `app about get`, `media docker
  validate-txt get`; nenhum nome com `api`; `recipes create` é folha e
  grupo; mesmo resultado em 20 construções com caminhos embaralhados; maior
  nome com 56 caracteres. Verbos: 83 `create`, 81 `get`, 46 `list`, 36
  `update`, 32 `delete`, 2 `patch`, mais os de desempate e `bulk-*`.
- **Flags no Mealie:** 735 parâmetros, nenhum conflito com flag fixa nem
  entre si depois de `norm`; 34 com `enum` só dentro de `anyOf`. Corpo:
  378 campos viram flag, 76 vão por `-f`, 2 iguais a parâmetro (`slug` em
  `PUT` e `PATCH /api/recipes/{slug}`), nenhum igual a flag fixa.
- **Dependências:** ver Conformidade.

## Não conferido

- Spec do Mealie exatamente na `v3.32.0`, e Mealie rodando (fluxo do e2e).
- Validação em spec 3.0 (`testdata/petstore.yaml`): caminho padrão da
  biblioteca, não exercitado no protótipo.
- Pergunta de confirmação em terminal real.
- Desempenho de abrir o instantâneo a cada comando; NetBox.
