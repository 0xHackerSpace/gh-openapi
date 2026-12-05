---
spec: SPEC-002
criado_em: 2026-12-05
atualizado_em: 2026-12-05
---

# Tarefas — SPEC-002

Passos executáveis derivados do `plan.md`, em ordem de execução. Cada
tarefa é pequena o bastante para ser concluída e verificada isoladamente.
Cada uma traz o próprio teste; "verifica" diz o que tem de passar antes de
marcar `[x]`. Toda tarefa termina com `make vet test build` verde. Testes de
`cmd` usam o `GH_CONFIG_DIR` temporário do `TestMain` e servidores
`httptest`; nenhum teste unitário fala com rede de fora.

## Convenções

- `[ ]` pendente · `[x]` concluída · `[~]` em andamento · `[!]` bloqueada
- Toda tarefa referencia o(s) critério(s) que ajuda a satisfazer
- Tarefa bloqueada declara o que a desbloqueia

## Divisão em PRs

**Um PR** para a fatia, fechando a issue da fatia 2, e **um commit de
squash** na `main` (`feat(SPEC-002): ...`). Dentro do branch, cada tarefa
pode ser um commit; o squash junta tudo.

T01 é a primeira do branch e vai **sozinha num commit**: só move a regra de
token de `cmd` para `internal/invoke`. O `seguranca` revisa esse commit
isolado (`git show --color-moved=dimmed-zebra`) como movimento puro antes
de o resto entrar. Revisão do PR: `revisor`, `verificador`,
`especialista-openapi` (nomes, validação 3.0/3.1) e `seguranca` (T01,
`invoke.Send`, confirmação do DELETE).

## Tarefas

### Movimento da regra de token (isolado)

- [x] **T01** — Criar `internal/invoke/token.go` com `ghClient`,
  `githubHosts`, `semTokenFora` e o gancho `testTransport` copiados de
  `cmd/call.go` **sem mudar uma linha de lógica**; só os nomes mudam:
  `ghClient` → `Client` (exportado por enquanto, porque `call` ainda o
  chama; T10 o torna `client`) e `testTransport` → `Transport` (mesmo
  comentário). Apagar o original de `cmd/call.go`; `call` passa a chamar
  `invoke.Client`. Mover `enviaToken` e `TestGhClient*` para
  `internal/invoke/token_test.go`, com um `TestMain` que isola
  `GH_CONFIG_DIR` como o de `cmd`; `confiaEm` e os `TestCall*Token*`
  ficam em `cmd`, trocando `testTransport` por `invoke.Transport`.
  Nenhuma asserção de teste muda. Verifica: os mesmos testes de token
  (mesmos nomes, mesmas asserções) verdes antes e depois; `git diff
  --color-moved` mostra só bloco movido e renomes; aprovação do
  `seguranca` neste commit. · _(SPEC-002-27, SPEC-002-38)_

### Núcleo: spec e registro

- [x] **T02** — `spec.Enum(*openapi3.SchemaRef) []any` ao lado de
  `TypeName`: `enum` direto, de `$ref` resolvido e de dentro de
  `anyOf`/`oneOf` (recursivo, com o mesmo controle de ciclo de
  `typeName`). Verifica: teste de tabela em `internal/spec/spec_test.go`
  com os três casos e schema sem `enum` (nil). · _(SPEC-002-03)_
- [x] **T03** — Em `internal/registry`: `AliasFile(name)`
  (`<Dir()>/<nome>.aliases`), `Aliases(name) ([]byte, error)` (nil sem
  erro quando não existe) e `Remove` apagando também o `.aliases` se
  existir. `List` segue só com `*.json`. Verifica: testes em
  `registry_test.go`: `Aliases` sem arquivo dá nil; com arquivo, o
  conteúdo; `Remove` apaga os dois e não falha sem `.aliases`; `List`
  ignora `.aliases`. · _(SPEC-002-02, SPEC-002-21)_

### Núcleo: catálogo (`internal/catalog`)

- [x] **T04** — Criar `testdata/nomes.yaml` (OpenAPI 3.1.0), conforme a
  linha de Artefatos do plano: prefixo comum `/api`; item e coleção com
  `bulk-*` (PUT, PATCH, DELETE); PUT, PATCH e DELETE fora de item sem o
  item (verbo simples, D1); GET de coleção `list` por item, por resposta
  array e por página (`items` array); GET de objeto único; folha e grupo
  (`/api/recipes` POST e `/api/recipes/create/url` POST); colisão
  resolvida por `-by-`, colisão que precisa de sufixo numérico e o par
  `a-b c` × `a b-c`; segmento `validate.txt`; parâmetros `perPage`,
  `item_id`, um com `enum` dentro de `anyOf`, um chamado `input`; campo de
  corpo igual a parâmetro (`slug`) e um chamado `server`; campos
  escalar, `string|null`, objeto, lista e `anyOf` com objeto; corpo
  array; corpo `multipart/form-data` e
  `application/x-www-form-urlencoded`; restrições `minimum`,
  `exclusiveMinimum`, `enum` e `required` no corpo; um DELETE de item.
  Verifica: `spec.Load` abre sem erro e `gh openapi list` sobre ele lista
  todas as operações. · _(apoio a SPEC-002-07 a 15, 22 a 32, 42 a 47)_
- [x] **T05** — `internal/catalog/names.go`: `norm` (camelCase com hífen,
  minúsculas, fora de `[a-z0-9]` vira `-`, sem `-` nas pontas, vazio
  descartado); prefixo comum recuando até toda operação ter uma palavra;
  verbo pela tabela da spec, incluindo a linha de D1 e o `list`/`get` de
  SPEC-002-43 (página = objeto com `items` array). Função da regra básica
  exportada no pacote para os testes de T06. Verifica: teste de tabela
  `METHOD /path` → nome sobre `nomes.yaml`, cobrindo cada linha da tabela
  de verbos; `bulk-*` só com o item; spec onde remover o prefixo deixaria
  operação sem palavra; toda palavra casa `^[a-z0-9-]+$`;
  `validate.txt` → `validate-txt`; `perPage` → `per-page`, `item_id` →
  `item-id`. · _(SPEC-002-07, SPEC-002-08, SPEC-002-09, SPEC-002-42,
  SPEC-002-43, SPEC-002-46)_
- [x] **T06** — Desempate em `names.go` e `ToolName(words []string)
  string` (palavras unidas por `_`, `-` → `_`), usado como chave de
  colisão: passos 1 a 3 do plano, tudo ordenado antes de decidir.
  Verifica: casos de `-by-<parâmetro>`, sufixo numérico em ordem de
  `METHOD /path` e `a-b c` × `a b-c`; nomes fora de colisão iguais aos da
  regra básica; `nomes.yaml` reescrito com caminhos e métodos em outra
  ordem dá o mesmo mapa; 20 construções seguidas iguais; `ToolName` único
  no catálogo. · _(SPEC-002-10, SPEC-002-11, SPEC-002-12, SPEC-002-13,
  SPEC-002-14, SPEC-002-44, SPEC-002-45)_
- [x] **T07** — `internal/catalog/catalog.go`: `Build(doc, aliases)`
  (ainda sem apelidos: `nil`), `Catalog` com uma entrada por operação
  (`spec.Operation`, palavras do nome final, nome gerado), `Find(words)`
  (nome mais longo que é prefixo das palavras; devolve a entrada e a
  sobra) e `Children(prefix)` (próximas palavras, marcando quais fecham
  comando). Verifica: para toda operação de `nomes.yaml`, `Find(nome)`
  devolve a mesma operação sem sobra; folha e grupo: `Find` acha os dois,
  `Children` marca a palavra como comando e grupo; palavra inexistente
  não acha. · _(SPEC-002-01, SPEC-002-10, SPEC-002-15)_
- [x] **T08** — `internal/catalog/aliases.go`: leitura do formato de linha
  do plano (`<apelido> = <operationId | METHOD /path>`, `#` e vazias
  ignoradas, corte no primeiro ` = `), alvo por `spec.Find`, recusas com
  `Problem{Line, Text, Reason}` (formato, alvo inexistente, apelido
  repetido, operação com segundo apelido, forma MCP igual a nome gerado
  de outra operação ou a outro apelido aceito). Apelido aceito
  substitui o nome gerado em `Find`; o desempate roda só sobre os gerados.
  Verifica: sem apelidos, catálogo igual a T07; por `operationId` e por
  `METHOD /path`; cada recusa com a linha certa, e a operação dela segue
  no nome gerado; com apelido, `Find(gerado)` não acha e `Find(apelido)`
  acha; nenhuma entrada aponta para operação diferente da do alvo
  (conferido para todas as entradas aceitas). · _(SPEC-002-09,
  SPEC-002-11, SPEC-002-16, SPEC-002-17, SPEC-002-18, SPEC-002-19)_
- [x] **T09** — Entradas no catálogo: `Params` (path, query, header; nome
  original, `in`, schema, obrigatório, descrição, `enum` via `spec.Enum`,
  nome de flag `norm`, vazio quando colide com flag fixa — `header`,
  `input`, `field`, `param`, `server`, `dry-run`, `yes`, `help` — ou com
  outro parâmetro); `Fields` (campos de primeiro nível de corpo objeto;
  flag só para escalar ou escalar com `null` (D2); sem flag, com motivo,
  para objeto, lista, outra composição, igual a parâmetro, igual a flag
  fixa, e os dois de um par que coincide); `Body` (`none`, `json` com o
  media type escolhido, `unsupported` com os media types). Verifica: teste
  sobre `nomes.yaml`: cada parâmetro com entrada; `input` sem flag;
  `slug` do corpo sem flag (motivo: parâmetro), `server` sem flag;
  escalar e `string|null` com flag; objeto, lista, `anyOf` com objeto e
  corpo array sem flag; multipart e urlencoded `unsupported` com o media
  type; `enum` dentro de `anyOf` presente. · _(SPEC-002-22, SPEC-002-24,
  SPEC-002-25, SPEC-002-32, SPEC-002-46, SPEC-002-47)_

### Núcleo: montar, validar e enviar (`internal/invoke`)

- [x] **T10** — `internal/invoke/invoke.go`: `Input`, `Base` (regra de
  hoje em `call`, movida), `Prepare` sem a validação ainda (recusa de
  corpo `unsupported` nomeando o formato; parâmetro inexistente; URL com
  `url.PathEscape` e `Add`; headers dos parâmetros, depois `-H`;
  `Content-Type` do media type JSON) e `Send` (usa o cliente de T01, que
  passa a `client`, só renomeado). `call` passa a usar `Base`, `Prepare`
  e `Send`, sem mudar o que imprime. Verifica: testes de `Prepare` (URL,
  escape, query repetida, `-H` vence, `Content-Type`, `unsupported` sem
  requisição); `Base` com `--server`, registro, `servers[0]` e relativo;
  os testes atuais de `call` sem mudança de asserção. ·
  _(SPEC-002-26, SPEC-002-27, SPEC-002-31, SPEC-002-32)_
- [x] **T11** — Validação em `Prepare`: `openapi3filter.ValidateRequest`
  sobre um clone, `Route` montada à mão, `PathParams` com os valores,
  opções do plano (`MultiError`, `SkipSettingDefaults`,
  `NoopAuthenticationFunc`); `*ValidationError{Problems}` com `In`,
  `Name` e `Reason` limpos (sem `Schema:`/`Value:` e sem
  `https://example.com/schema.json#`), para o validador antigo e o
  2020-12. Sem opção de pular. Devolve os bytes originais do corpo.
  Conferir parâmetro de path obrigatório ausente: se o filtro não recusar
  com o nome, conferir obrigatório antes de validar (ver Lacunas do
  plano). `go mod tidy`: só o `go.sum` muda (`gorilla/mux`). Verifica:
  em `petstore.yaml` (3.0) e `nomes.yaml` (3.1): inteiro com texto, fora
  do `enum`, `enum` dentro de `anyOf`, obrigatório de path e de query
  ausente, corpo sem obrigatório, tipo errado, fora do `enum`, `minimum`,
  `exclusiveMinimum`; cada erro com `In`/`Name` certos e a regra; corpo
  válido sai byte a byte (espaçamento, `1.50`); query sem default
  acrescentado; `Input` sem campo de pular (revisão). · _(SPEC-002-28,
  SPEC-002-29, SPEC-002-31, SPEC-002-49)_

### CLI

- [x] **T12** — `cmd`: extrair `confirm(out, msg)` de `api refresh`, com
  `isTerminal func() bool` e `stdin io.Reader` de pacote trocáveis em
  teste (padrão de `invoke.Transport`; proposta do `planejador`, ver
  Lacunas do plano); `api refresh` segue igual. Criar `execute(out, doc,
  op, base, input, dry, yes)` em `cmd/call.go` (`Prepare`; erro de
  validação com o nome usado pela pessoa; `--dry-run` imprime e retorna
  antes de perguntar; DELETE sem `--yes` passa por `confirm` mostrando
  `DELETE <url>`; `Send`; saída de hoje). `call` usa `execute` e ganha
  `--yes`. Verifica: por `call`, os casos de T11 recusados sem requisição
  (mensagem com `-p nome`); DELETE (spec de teste com DELETE) sem
  terminal recusado citando `--yes`, com `--yes` enviado, com terminal
  simulado: a pergunta tem `DELETE` e a URL, `n` e vazio não enviam, `s`
  envia; `--dry-run` não pergunta; GET/POST/PUT/PATCH sem terminal
  enviam; `TestApiRefresh` inalterado. · _(SPEC-002-33, SPEC-002-34,
  SPEC-002-35, SPEC-002-36, SPEC-002-37, SPEC-002-38, SPEC-002-48)_
- [x] **T13** — Despacho e comandos gerados (`cmd/generated.go`): `Run`
  manda para `runAPI` quando `args[0]` é nome válido registrado; `runAPI`
  abre o instantâneo, `catalog.Build` com `registry.Aliases`, separa as
  palavras, `Find`; erro de 05 (nomeia a palavra, cita `gh openapi <api>
  <prefixo> --help`, lista problemas de apelido); ajuda de API, grupo e
  comando (`METHOD /path`, resumo, apelido e nome substituído, flags com
  nome original, tipo, obrigatório, `enum`, descrição; campos sem flag
  com motivo; subcomandos quando folha e grupo). Ainda sem flags
  geradas: só as fixas. Verifica: teste com `nomes.yaml` registrado por
  `api add` de `httptest`: ajudas; recurso e verbo inexistentes sem
  requisição; caminho e URL no lugar do nome dão comando desconhecido;
  `recipes list --dry-run` = `GET .../recipes`; `recipes create` e
  `recipes create url` executam; para cada operação de `nomes.yaml`, o
  comando com `--dry-run` e valores válidos imprime o `METHOD` e a URL
  dela, e os de corpo não JSON recusam nomeando o formato; com apelido,
  roda pelo apelido e o gerado dá o erro de 05; a pasta de registros só
  tem `.json` (e o `.aliases` do teste). · _(SPEC-002-01, SPEC-002-02,
  SPEC-002-03, SPEC-002-05, SPEC-002-06, SPEC-002-15, SPEC-002-16,
  SPEC-002-17, SPEC-002-19, SPEC-002-32, SPEC-002-41)_
- [x] **T14** — Flags geradas: um `pflag.FlagSet` por comando com as
  fixas, `--yes`, `-h/--help`, `-p` e uma flag de texto por entrada com
  nome de flag (`StringArray` para `array`; booleana com `NoOptDefVal`);
  flag desconhecida com dica de `--help`; mesmo parâmetro por flag e
  `-p` é erro; corpo de flags de campo e `-f` (conversão pelo tipo do
  schema; texto que não converte nomeia a flag; campo repetido é erro;
  `--input` com campo é erro). Verifica: cada parâmetro de `nomes.yaml`
  por flag chega no lugar certo (path, query repetida, header);
  obrigatório ausente nomeia a flag; `--nao-existe` cita `--help`;
  `-p input=x` é parâmetro e `--input` é corpo; `--slug` é parâmetro e
  `-f slug=x` o campo; campo escalar e `string|null` por flag (`null`
  literal); objeto por `-f` e por `--input`; corpo inválido por flag, `-f`
  e `--input`, com e sem `--dry-run`, recusado sem requisição e sem
  imprimir requisição; nenhuma flag de pular validação na ajuda. ·
  _(SPEC-002-22, SPEC-002-23, SPEC-002-24, SPEC-002-25, SPEC-002-28,
  SPEC-002-30, SPEC-002-46, SPEC-002-47, SPEC-002-49)_
- [x] **T15** — Comandos gerados enviam por `execute`. Verifica: `--dry-run`
  do gerado == `call --dry-run` para GET com query, POST com corpo e
  DELETE, com os mesmos valores; resposta indentada e erro em HTTP 404;
  `--input` chega byte a byte no `httptest`; token: host desconhecido não
  recebe e host conhecido em https recebe (como os testes de `call`);
  mesma operação inválida por `call` e pelo gerado recusada; DELETE
  gerado: sem terminal recusa citando `--yes`, `--yes` envia, terminal
  simulado pergunta com a URL e `n` não envia, `--dry-run` não pergunta;
  outros métodos nunca perguntam. · _(SPEC-002-26, SPEC-002-27,
  SPEC-002-31, SPEC-002-33, SPEC-002-34, SPEC-002-35, SPEC-002-36,
  SPEC-002-37, SPEC-002-48)_
- [!] **T16** — `show` com nome registrado mostra `Comando: gh openapi
  <api> <nome>` (e "apelido de <gerado>"); `api show` mostra a linha
  `Apelidos:` e os problemas; `api refresh` e `api add --force` avisam
  entradas recusadas depois de gravar; `api remove` diz se apagou o
  arquivo de apelidos. Verifica: `show` com nome gerado e com apelido;
  `api show` sem arquivo, com arquivo válido (contagem) e com recusa;
  `refresh` com operação sumida mantém o arquivo e avisa a linha; `add
  --force` idem; `remove` apaga e um novo `add` do mesmo nome não tem
  apelidos. · _(SPEC-002-04, SPEC-002-17, SPEC-002-20, SPEC-002-21)_
  **Bloqueada só na parte do `show`** (2026-12-05, `implementador`): a
  linha `Comando:` só quando o argumento é nome registrado quebra
  SPEC-001-13 ("`show` por nome com o mesmo resultado de passar a spec
  registrada", teste `TestUsoPeloNome`), que SPEC-002-38 manda manter.
  Desbloqueia: decisão do dono entre aceitar a diferença em SPEC-001-13
  ou tirar SPEC-002-04. `api show`, `refresh`, `add --force` e `remove`
  estão feitos e testados (`TestApiApelidos`).
- [~] **T17** — Texto de uso em `cmd/cmd.go` e `README.md`: forma
  `gh openapi <api> <recurso...> <verbo>`, ajuda por nível, apelidos
  (arquivo, formato, substitui o nome), flags geradas e `-p`/`-f` para os
  que não têm flag, validação sem pular, `--yes` no DELETE (também em
  `call`). Verifica: `TestSemArgumentosMostraAjuda` e `TestApiUsoEAjuda`
  verdes; leitura do `revisor`. · _(SPEC-002-03, SPEC-002-24,
  SPEC-002-25, SPEC-002-34)_
  Texto e README feitos; testes verdes. Falta a leitura do `revisor`.
- [x] **T18** — Compatibilidade: suíte completa; o diff nos testes que já
  existiam só tem `testTransport` → `invoke.Transport` (T01) e, se
  aparecer, ajuste por validação ou DELETE, anotado no PR (na leitura do
  `planejador` nenhum é esperado). `go.mod` sem dependência direta nova.
  Verifica: `make vet test build`; `git diff main -- go.mod` vazio ou só
  indireta; `go.sum` só com `gorilla/mux`. · _(SPEC-002-06, SPEC-002-38)_

### Ponta a ponta

- [~] **T19** — Em `e2e/mealie_test.go`, com `GH_CONFIG_DIR` temporário,
  `api add mealie $MEALIE_URL/openapi.json` (mesma URL do teste atual) e
  `-H "Authorization: Bearer $MEALIE_TOKEN"`:
  1. Nomes sobre a spec real: `catalog.Build` com 288 (ou o total da
     `v3.32.0`) `ToolName` únicos; `Find(nome)` devolve a operação para
     todas; exatamente os 5 `bulk-*` de 08; `app about get`, `recipes
     list`, `recipes exports get` e `get-by-slug`, os 3 pares de 12
     distintos; nenhum nome começa por `api`; `recipes create` e `recipes
     create url` existem.
  2. CLI: `mealie recipes list --dry-run` começa com
     `GET $MEALIE_URL/api/recipes`; ajuda de `recipes update` cita `slug`
     por `-f`.
  3. Fluxo: contagem de `recipes list`; `recipes create` sem `--name`
     recusado e contagem igual; `recipes create --name <único>` (slug);
     `recipes list` acha; `recipes get --slug`; `recipes patch --slug`
     com um campo por flag; `recipes delete --slug` sem `--yes` recusado e
     `recipes get` ainda acha; `recipes delete --slug --yes`; `recipes
     get` final dá HTTP 404.
  Se os nomes da `v3.32.0` divergirem da `nightly`, corrigir as
  asserções, não a regra, e anotar no PR. Verifica: job `e2e` do CI
  verde no PR. · _(SPEC-002-01, SPEC-002-07, SPEC-002-08, SPEC-002-11,
  SPEC-002-12, SPEC-002-15, SPEC-002-25, SPEC-002-39, SPEC-002-40,
  SPEC-002-41, SPEC-002-42, SPEC-002-43, SPEC-002-44)_
  Teste escrito (`TestComandosGeradosNoMealie`); só compilado e vetado
  localmente (`go vet -tags e2e`). Falta o job `e2e` do CI verde: as
  asserções de nome são a primeira conferência na `v3.32.0`.

## Verificação final

Executada após a última tarefa, antes de declarar a spec implementada:

- [ ] Todo critério de aceitação da spec foi exercitado (tabela de
      cobertura do plano, linha a linha)
- [ ] Pergunta de confirmação num terminal real: um DELETE com resposta
      `n` e outro com `s` (manual, SPEC-002-33)
- [x] `status` e `verificacao` da spec atualizados para o valor real
- [x] `implementado_por` lista os arquivos que de fato a realizam
- [x] Seção "Notas de estado" da spec preenchida com o que foi e o que
      não foi exercitado (incl. a medição na `v3.32.0`)
- [x] Índice de `docs/specs/README.md` atualizado
