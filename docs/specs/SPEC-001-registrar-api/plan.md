---
spec: SPEC-001
criado_em: 2026-12-05
atualizado_em: 2026-12-05
---

# Plano — SPEC-001

## Abordagem

Três partes, com dependência num só sentido: `cmd` usa `internal/registry`,
que usa `internal/spec`. Os dois pacotes de `internal/` não escrevem em
terminal nem leem flags: devolvem valores e erros. É esse núcleo que as
fatias 2 (comandos gerados), 3 (login) e 4 (MCP) vão reusar; nada delas é
construído aqui.

### 1. Abrir a spec (`internal/spec`)

- **Biblioteca.** Subir `kin-openapi` de v0.131.0 para v0.153.0. Conferido
  em pasta temporária: só a troca de versão já faz a spec do Mealie abrir
  (288 operações, `openapi: 3.1.0`), e os testes atuais de `cmd` passam sem
  mudança de código. A v0.131.0 falha com
  `cannot unmarshal number into field Schema.exclusiveMinimum of type bool`.
- **Leitura com política de origem.** `Load` passa a usar um
  `Loader.ReadFromURIFunc` próprio, que decide o que pode ser lido:
  - origem remota: só URLs com o mesmo esquema, host e porta da origem;
  - origem local: só arquivos sob a pasta da spec (`filepath.Rel` sem `..`),
    nunca `http(s)`;
  - recusa com erro que mostra a URL resolvida da referência
    (`referência externa recusada: <url> (fora da origem <origem>)`).
  A leitura em si usa `openapi3.ReadFromURIs(ReadFromHTTP(cliente),
  ReadFromFile)`, **sem** `DefaultReadFromURI`: esse tem cache global por
  processo (`URIMapCache`), o que faria um `refresh` (e, na fatia 4, um
  servidor MCP de vida longa) ler conteúdo velho. O cliente HTTP é próprio:
  timeout de 30 s, nenhum header de autenticação, e redirecionamento só
  para a mesma origem (`CheckRedirect`).
  Com `ReadFromURIFunc` definido a biblioteca ignora `IsExternalRefsAllowed`
  (documentado na v0.153.0), então a política fica toda nessa função.
- **Versão.** Depois de carregar, aceitar qualquer `3.0.x` e `3.1.x`
  (`^3\.[01](\.\d+)?$`), inclusive patches que a biblioteca não lista.
  Limite: um patch 3.1 não listado é carregado pela biblioteca com a
  semântica da 3.0; os avisos de validação passam `IsOpenAPI31OrLater()`.
  Fora disso, erro que nomeia a versão encontrada: o campo
  `openapi`, ou `swagger: 2.0` (a v0.153.0 carrega Swagger 2.0 sem erro e
  deixa `swagger` em `doc.Extensions`; conferido). 3.2 também é recusada.
- **Instantâneo.** A leitura devolve também o texto a guardar no registro:
  os bytes originais da raiz quando nenhuma referência externa foi lida
  (sem perda; é o caso do Mealie), ou, quando houve referência externa,
  `doc.InternalizeRefs` seguido de `json.Marshal` (conferido: recarrega com
  o mesmo número de operações). Para abrir o instantâneo: `LoadFromData`
  com referências externas proibidas (`IsExternalRefsAllowed = false`, sem
  `ReadFromURIFunc`), o que garante que usar pelo nome não faz rede nem lê
  disco (SPEC-001-17).
- **Avisos de validação.** Só em `api add` e `api refresh`:
  `doc.Validate(ctx, EnableMultiError())`, e cada erro vira aviso (primeira
  linha, no máximo 5 mostrados mais o total). Validação nunca impede o
  registro: a spec do Mealie tem 21 desvios (exemplos inválidos e
  `itemSchema`, campo da 3.2) e a da API do GitHub também falha na
  validação; as duas abrem e listam normalmente. `list`, `show` e `call`
  não validam (a validação do Mealie leva cerca de 1 s).
- **Tipo legível.** `TypeName(*openapi3.SchemaRef) string`: junta
  `Type.Slice()` com `|`; se vazio, junta os tipos de `anyOf`/`oneOf`
  recursivamente. Conferido no Mealie: 449 dos 735 parâmetros não têm
  `type` direto, só `anyOf: [{type: string}, {type: "null"}]` (formato do
  FastAPI); hoje `show` mostra o tipo vazio. Com `TypeName` nenhum fica
  vazio no Mealie nem na API do GitHub (aparece `string|null`).

### 2. Registro (`internal/registry`)

- **Onde.** Um arquivo JSON por API em
  `<config.ConfigDir()>/openapi/apis/<nome>.json`, com `config.ConfigDir()`
  do `go-gh` (já é dependência; respeita `GH_CONFIG_DIR`, o que isola os
  testes). Pasta `0700`, arquivo `0600`. Gravação atômica: arquivo
  temporário na mesma pasta e `os.Rename`. Um arquivo só por API evita
  estado meio gravado (SPEC-001-07, SPEC-001-21).
- **Conteúdo** (`Entry`): `name`, `source` (URL ou caminho absoluto),
  `base`, `base_from` (`informado`, `servers` ou `origem`), `openapi`,
  `title`, `api_version`, `operations`, `updated_at` e `spec` (o
  instantâneo como texto). Não há campo de credencial nem de header.
- **Nome.** `^[a-z][a-z0-9-]*$`; recusados `list`, `show`, `call`, `help` e
  `api`. A mensagem mostra o formato aceito.
- **Endereço base** (SPEC-001-28): `--server` informado; senão o primeiro
  `servers` absoluto; senão o `servers` relativo resolvido contra a URL
  final da origem (depois de redirecionamento na mesma origem), ou, sem
  `servers`, esquema+host+porta da origem. `url: ""` (NetBox) vale `/`;
  `//host` ganha o esquema da origem. Variáveis (`{region}`) são trocadas
  pelo `default`; variável sem `default` é erro que pede `--server`. Origem
  em arquivo sem base absoluta e sem `--server`: erro.
- **Origem.** URL com `User` (credencial embutida) é recusada antes de
  qualquer leitura. `http://` é aceito; a CLI mostra o aviso a partir de
  `source`, sem gravar nada a mais.
- **API do pacote** (o que as fatias seguintes usam): `ValidName`, `Get`,
  `List`, `Remove`, `Save`, `Prepare(nome, origem, server)` (lê e monta a
  `Entry` sem gravar, para que a CLI mostre e confirme antes) e
  `Resolve(arg) (doc, base, *Entry, error)`. Ordem do `Resolve`
  (SPEC-001-31): nome válido com registro, registro; `http(s)://`, URL;
  arquivo existente, arquivo; nome válido sem registro, erro "API `x` não
  está registrada; veja `gh openapi api list`"; o resto, o erro de leitura
  de arquivo atual. `./nome` não é nome válido, então cai em arquivo.

### 3. CLI (`cmd`)

- `cmd/api.go` com `api add <nome> <origem> [--server URL] [--force]`,
  `api list`, `api show <nome>`, `api remove <nome>`,
  `api refresh <nome> [--yes]`. Saída em texto, no estilo de `list`
  (`tabwriter`).
- `add`: `Prepare`; se o nome existe e não há `--force`, erro sem tocar no
  arquivo; grava; mostra os campos de SPEC-001-06, o aviso de `http://` e
  os avisos de validação.
- `refresh`: `Prepare` com a origem e, se `base_from` for `informado`, o
  mesmo `base`; mostra as diferenças de base, operações e versão da API;
  se o host da base mudou, exige `--yes` ou confirmação `s/N` quando
  stdin e stdout são terminal (`term.IsTerminal` do `go-gh`, sem
  `prompter`, que puxaria `survey`); sem isso, recusa e não grava.
- `remove`: apaga o arquivo, sem confirmação (é desfeito por `api add`).
- `list`, `show` e `call` trocam `spec.Load` por `registry.Resolve`. Em
  `call`, a base é `--server`, senão a do registro, senão o comportamento
  atual (`servers[0]`). `show` usa `spec.TypeName`.
- `Run` ganha o caso `api`; o texto de ajuda descreve o registro.

### 4. Ponta a ponta

Novo teste em `e2e/` (tag `e2e`), com `GH_CONFIG_DIR` temporário: registra
`mealie` por `$MEALIE_URL/openapi.json`, confere 288 linhas em `list`,
saída igual de `list` por nome e por URL, e
`call mealie get_app_info_api_app_about_get --dry-run` começando por
`GET $MEALIE_URL/api/app/about`. O job `e2e` do CI já roda `make e2e`;
o workflow não muda. O teste atual com `mealie-min.yaml` fica.

## Artefatos

| Arquivo | Ação | Papel |
|---|---|---|
| `go.mod`, `go.sum` | alterar | `kin-openapi` v0.153.0 (só indiretas novas, ver Conformidade) |
| `internal/spec/spec.go` | alterar | Leitura com política de origem, cliente HTTP, checagem de versão, instantâneo, avisos de validação, `TypeName` |
| `internal/spec/spec_test.go` | criar | Política de `$ref` (remoto e local, com `httptest` e `t.TempDir`), versões, `TypeName`, instantâneo |
| `testdata/openapi31.yaml` | criar | Spec 3.1 pequena: `exclusiveMinimum` numérico, `anyOf` com `null`, tipo em lista, um exemplo inválido, sem `servers` |
| `internal/registry/registry.go` | criar | `Entry`, armazenamento, nome, endereço base, `Prepare`, `Resolve` |
| `internal/registry/registry_test.go` | criar | Gravação atômica, nomes, base, resolução, ausência de credencial |
| `cmd/api.go` | criar | Subcomandos `api add/list/show/remove/refresh` |
| `cmd/api_test.go` | criar | Testes de CLI do registro com `GH_CONFIG_DIR` temporário e `httptest` |
| `cmd/cmd.go` | alterar | Caso `api` e ajuda |
| `cmd/list.go`, `cmd/show.go`, `cmd/call.go` | alterar | `registry.Resolve`; `TypeName`; base do registro |
| `e2e/mealie_test.go` | alterar | Teste de SPEC-001-27 |

## Cobertura dos critérios

Iniciada pelo `arquiteto`; completada pelo `planejador`. Todos os 33
critérios têm linha. "Unit" = `go test ./...` (job `test` do CI); "e2e" =
`make e2e` contra o Mealie `v3.32.0` do CI. Os testes de `cmd` e de
`registry` rodam com `GH_CONFIG_DIR` em `t.TempDir()` (nunca o diretório
real do usuário) e servem specs por `httptest`. A tarefa de cada linha está
em `tasks.md`.

| Critério | Como é satisfeito | Como é verificado |
|---|---|---|
| SPEC-001-01 | kin-openapi v0.153.0 | e2e: `list`, `show` e `call --dry-run` pela URL `$MEALIE_URL/openapi.json` **e** por cópia baixada para `t.TempDir()` (a cópia não tem `servers`: o `call` passa `--server`). Unit: os mesmos três comandos sobre `testdata/openapi31.yaml` |
| SPEC-001-02 | idem | e2e: `list` pela URL tem 288 linhas |
| SPEC-001-03 | `spec.TypeName` em `show` | Unit: tabela de `TypeName` (tipo simples, lista `["string","null"]`, `anyOf`/`oneOf` com `null`, aninhado). e2e: `show` em cada uma das 288 operações sem erro, e `spec.TypeName` não vazio para todo parâmetro com schema (o pacote `e2e` importa `internal/spec`, mesmo módulo) |
| SPEC-001-04 | Testes atuais; a política de `$ref` não afeta specs sem `$ref` externo | Unit: testes atuais de `cmd` sem mudança de asserção. API REST do GitHub: **manual** (`list` sobre a descrição 3.0 publicada, registrado no PR); não há teste automático, para não baixar 14 MB no CI |
| SPEC-001-05 | Checagem de versão depois do `Load` | Unit: Swagger 2.0 e `openapi: 3.2.0` recusados; o erro contém a versão (`2.0`, `3.2.0`) e não contém `goroutine` nem `panic` |
| SPEC-001-06 | `Prepare` + `Save` + saída de `api add` | Unit (`cmd/api_test.go`): `api add` de spec servida por `httptest`; a saída tem nome, origem, versão OpenAPI, título, versão da API, operações e endereço base, e `registry.Get` devolve a entrada |
| SPEC-001-07 | `Prepare` antes de `Save`; gravação atômica | Unit: arquivo ausente, servidor `httptest` fechado (rede fora), 404 e YAML inválido; para cada um, a pasta de registros continua vazia e a mensagem tem o motivo. Também com registro prévio e `--force`: o arquivo fica byte a byte igual |
| SPEC-001-08 | `ValidName` | Unit: tabela (`mealie`, `a1-b` aceitos; `Mealie`, `1a`, `-a`, `a_b`, `a.b`, `./a`, vazio recusados); a mensagem mostra o formato |
| SPEC-001-09 | Lista de reservados em `ValidName` | Unit: `list`, `show`, `call`, `help`, `api` recusados |
| SPEC-001-10 | `--force` | Unit: segundo `add` sem `--force` falha e o arquivo fica igual (bytes e `updated_at`); com `--force` muda |
| SPEC-001-11 | Arquivo em `config.ConfigDir()` | Unit: registra, faz `t.Chdir` para outra pasta e usa o nome; a leitura vem do disco (nova chamada de `Run`, sem estado em memória). "Fim do processo" é coberto porque nada fica em memória entre chamadas; o e2e também usa o registro gravado |
| SPEC-001-12 | `Entry` sem campo de credencial; recusa de URL com `User` antes de qualquer leitura | Unit: `https://user:senha@host/x` recusada e o `httptest` não recebe requisição; com `GH_TOKEN` falso no ambiente, o JSON gravado não contém o token nem `Authorization`; o servidor `httptest` confere que a leitura da spec chega sem `Authorization` |
| SPEC-001-13 | `registry.Resolve` em `list`, `show`, `call` | Unit: saída de `list` e `show` igual por nome e por caminho; `call --dry-run` igual por nome e por caminho com `--server` igual à base do registro. e2e: `list` igual por nome e por URL |
| SPEC-001-14 | Base do registro em `call` | Unit: spec sem `servers` registrada por URL `httptest`; `call --dry-run` começa por `GET <origem>/<caminho>`. e2e: `call mealie get_app_info_api_app_about_get --dry-run` começa por `GET $MEALIE_URL/api/app/about` |
| SPEC-001-15 | Ordem do `Resolve` | Unit: testes atuais com `../testdata/petstore.yaml` passam sem `GH_CONFIG_DIR` com registros; novo teste com URL `httptest` não registrada. Com a opção A, spec direta com `$ref` fora da origem é recusada (T17) |
| SPEC-001-16 | Erro do `Resolve` | Unit: `list naoexiste` dá erro que contém "não está registrada" e `gh openapi api list` |
| SPEC-001-17 | Instantâneo aberto com refs externas proibidas | Unit: registra por `httptest`, fecha o servidor, e `list`/`show`/`call --dry-run` pelo nome funcionam. Idem com spec local: apagar o arquivo de origem (e o arquivo referenciado, ver 29) depois do registro |
| SPEC-001-18 | `api list` | Unit: dois registros; cada linha tem nome, título, origem e base |
| SPEC-001-19 | `api show` | Unit: a saída tem os campos de SPEC-001-06 e `updated_at`; nome inexistente dá o erro de 16 |
| SPEC-001-20 | `api remove` apaga o arquivo | Unit: com `a` e `b`, remove `a`; `list`/`show`/`call` com `a` dão o erro de 16 e `b` continua funcionando |
| SPEC-001-21 | `api refresh` com `Prepare` e diff antes de `Save` | Unit: o servidor muda número de operações e `info.version`; a saída mostra antes e depois de cada um. Com o servidor fechado ou devolvendo 500, o arquivo fica byte a byte igual |
| SPEC-001-22 | Confirmação se o host da base muda | Unit: `servers` muda de host; sem `--yes`, em teste (stdin/stdout não são terminal), a atualização é recusada e o arquivo não muda; com `--yes`, grava. Pergunta `s/N` em terminal real: **manual** |
| SPEC-001-23 | Base só muda em `add`, `add --force` ou `refresh` confirmado | Unit: registra, o servidor passa a devolver outro `servers`; `call --dry-run` pelo nome segue com a base antiga até um `refresh --yes` |
| SPEC-001-24 | `ReadFromURIFunc` com política | Unit (`internal/spec`): spec remota com `$ref` para `file:///…`, para caminho absoluto do disco e para outro `httptest` (outra porta = outra origem) é recusada no registro; a mensagem contém a referência; nenhum arquivo de teste fora da origem é lido (arquivo sentinela em `t.TempDir()`). Ver nota sobre caminho absoluto em spec remota |
| SPEC-001-25 | Aviso a partir do esquema de `source` | Unit: `api add` e `api show` de origem `http://` mostram o aviso; origem `https://` (`httptest.NewTLSServer`) e arquivo não mostram |
| SPEC-001-26 | Nada de credencial no registro nem no cliente de leitura | Unit: com `GH_TOKEN` e `GH_ENTERPRISE_TOKEN` falsos no ambiente, as saídas e erros de `api add/list/show/remove/refresh` não contêm o token. Fora: `call --dry-run` (ver Riscos) |
| SPEC-001-27 | `e2e/mealie_test.go` | Job `e2e` do CI no PR; não roda sem Mealie |
| SPEC-001-28 | Regra de base em `registry` | Unit: tabela com `--server`; `servers` absoluto; `servers` relativo (`/api`) com origem URL; sem `servers` com origem URL; origem arquivo sem `servers` absoluto e sem `--server` (erro) |
| SPEC-001-29 | `ReadFromURIFunc` com política; instantâneo internalizado | Unit: spec remota com `$ref` relativo na mesma origem e spec local com `$ref` para arquivo na mesma pasta ou subpasta são aceitas; `../fora.yaml` é recusado; depois do registro a fonte do `$ref` é removida e o nome continua funcionando |
| SPEC-001-30 | `--server` vence a base só na chamada | Unit: `call nome --server http://outro --dry-run` usa `outro`; em seguida `api show` mostra a base original e o arquivo não mudou |
| SPEC-001-31 | Ordem do `Resolve` | Unit: `t.Chdir` para pasta com arquivo `mealie` e registro `mealie`; `list mealie` usa o registro e `list ./mealie` usa o arquivo (specs com operações diferentes) |
| SPEC-001-32 | Validação vira aviso em `add` e `refresh` | Unit: `api add` de `testdata/openapi31.yaml` (tem exemplo inválido) grava e mostra ao menos um aviso; com mais de 5 desvios mostra 5 e o total |
| SPEC-001-33 | `cmd/api.go` e caso `api` em `Run` | Unit: os cinco subcomandos existem (cobertos pelos testes acima); `gh openapi help` cita `api`; `api xyz` dá erro de uso |

### Lacunas e verificações fracas

Apontadas pelo `planejador`; nenhuma muda a abordagem.

- **SPEC-001-01, 02, 03, 27 dependem do e2e.** Só o job `e2e` do CI os
  confere contra o Mealie de verdade; localmente `make e2e` exige um Mealie.
  O plano original só verificava 01 pela URL; a cópia em arquivo foi
  incluída acima. Para a cópia, `call --dry-run` precisa de `--server`,
  porque a spec do Mealie não traz `servers` (suposição a confirmar).
- **SPEC-001-03 "nunca vazio".** `TypeName` cobre `type` direto e
  `anyOf`/`oneOf`; schema sem tipo nenhum (`{}`, só `allOf`, `$ref` para
  objeto sem `type`) ainda sai vazio. Conferido vazio zero só no Mealie e na
  API do GitHub (segundo o `arquiteto`). Se o e2e achar vazio, incluir
  `allOf` na mesma função; não decidido aqui.
- **SPEC-001-04, API do GitHub:** só manual.
- **SPEC-001-22, confirmação em terminal:** `Run(args, out)` não recebe
  stdin, e os testes não têm terminal; só o caminho de recusa e o `--yes`
  são automatizados. A pergunta `s/N` fica manual.
- **SPEC-001-24, caminho absoluto em spec remota.** Com o novo leitor, um
  `$ref: /etc/x.yaml` dentro de spec remota é resolvido contra a URL
  (`http://origem/etc/x.yaml`, mesma origem) e não lê o disco; o erro
  seria o da leitura HTTP (404), não "referência externa recusada". O
  teste deve exigir que o disco não seja lido; se a mensagem tiver de
  apontar a referência também nesse caso, a política precisa recusar
  antes de resolver. O implementador confere qual dos dois acontece e
  registra no PR.
- **SPEC-001-26:** não cobre `call --dry-run`, que segue imprimindo headers
  passados por `-H` (ver Riscos). É o texto da spec, não lacuna do plano.
- **Testes atuais de `cmd`:** hoje não isolam `GH_CONFIG_DIR`. Com o
  `Resolve`, passam a ler o diretório de registros: precisam do
  isolamento (tarefa própria), senão um registro real do desenvolvedor
  pode mudar o resultado.

### Decisão (resolvida: opção A): política de `$ref` nos usos diretos

Decidida pelo Ian em 2026-12-05: **opção A**, a recomendação do
`arquiteto`. A regra vale em todo uso (registro e caminho ou URL direto);
SPEC-001-15 e SPEC-001-24 foram ajustadas na spec.

| | A — política em toda leitura (recomendada) | B — política só em `api add` e `api refresh` |
|---|---|---|
| `list/show/call <caminho\|URL>` | Spec com `$ref` para outro host, para `file:` ou fora da pasta passa a ser recusada | Igual a hoje: `IsExternalRefsAllowed = true`, qualquer `$ref` é seguido |
| Coerência com a spec | Vai além do texto: SPEC-001-24 fala em "recusada no registro" e o Comportamento diz que caminho/URL "continua funcionando como hoje" (SPEC-001-15). Pela regra do processo, pede ajuste na spec (ex.: estender 24 aos usos diretos) | Segue o texto atual sem mudança |
| Segurança | Uma spec remota aberta direto não lê o disco nem outro host | Uma spec remota aberta direto ainda pode ler arquivo local (o caso conferido pelo `arquiteto`) |
| Código | `spec.Load(ref)` sempre com o leitor próprio | `Load` ganha um modo (ex.: `LoadForRegistry` com a política e `Load` como hoje, mas sem o cache global) |
| Tarefas | T05 aplica a política dentro de `Load`; T17 tem um teste de uso direto recusado | T05 cria só o caminho do registro; T17 tem um teste de uso direto que **continua** seguindo `$ref` externo |
| Fatias 2 e 4 | Herdam a política sem mudança | Precisam escolher o modo de novo quando abrirem spec sem registro |

Nenhuma outra tarefa muda. T05 e T17 seguem a opção A e estão
desbloqueadas em `tasks.md`.

## Conformidade com o briefing

- **Bibliotecas:** só `kin-openapi` v0.153.0 muda. Nenhuma dependência
  direta nova; `go.mod` ganha indiretas que vêm com ela
  (`santhosh-tekuri/jsonschema/v6`, `go.yaml.in/yaml/v4`,
  `go-openapi/swag/jsonname`, `kr/pretty`) e perde outras (`oasdiff/yaml*`,
  `mailru/easyjson`, `perimeterx/marshmallow`...). Conferido com
  `go get` e `go mod tidy` numa cópia. `config` e `term` são pacotes do
  `go-gh`, já usado. `go-keyring` e o SDK MCP não entram nesta fatia.
- **Sem gerar código por API:** a spec é lida em tempo de execução, do
  instantâneo.
- **Credenciais:** o registro não guarda nenhuma; a leitura da spec nunca
  manda token. O nome e a `base` do registro são o que a fatia 3 vai usar
  para escolher a credencial e restringir o host.
- **`list`, `show` e `call` continuam**, com caminho ou URL como antes.
- **Mesmo núcleo para CLI e MCP:** `internal/spec` e `internal/registry`
  não dependem de `cmd`.
- Nomes de comandos gerados, apelidos, validação de parâmetros e confirmação
  de `DELETE` ficam para as fatias deles.

## Alternativas descartadas

- **Reler a origem a cada uso** (registro guarda só URL): viola SPEC-001-17
  e SPEC-001-23.
- **`IsExternalRefsAllowed = true` com o leitor padrão** (como hoje):
  conferido que uma spec remota com `$ref: file:///...` ou caminho absoluto
  faz a extensão ler arquivo local. Também não distingue mesma origem de
  outro host.
- **`IsExternalRefsAllowed = false`:** recusaria também as referências
  permitidas por SPEC-001-29.
- **`DefaultReadFromURI`:** cache global por processo; `refresh` e o MCP
  leriam conteúdo velho.
- **Sempre internalizar e reserializar:** funciona no Mealie e no GitHub,
  mas pode perder campos que a biblioteca não modela; guardar os bytes
  originais quando não há referência externa é sem perda.
- **Metadados e spec em arquivos separados, ou um índice único:** listagem
  mais rápida, mas dois arquivos por gravação ou um arquivo disputado por
  todas as APIs. Um arquivo por API basta para a escala desta fatia.
- **`os.UserConfigDir()`:** funciona, mas foge do lugar onde o `gh` guarda
  configuração e não respeita `GH_CONFIG_DIR`.
- **`prompter` do `go-gh` para confirmar:** puxa `survey` para uma pergunta
  `s/N`.
- **Bloquear o registro quando a validação falha:** Mealie e GitHub seriam
  recusados.

## Riscos

- **Mealie v3.32.0 não conferido diretamente.** A release não publica a
  spec como arquivo e o repo não a versiona. Usei a spec de
  `demo.mealie.io/openapi.json` (versão `nightly`, baixada em 2026-12-05,
  3 dias após a v3.32.0): 288 operações, `openapi: 3.1.0`, sem `servers`,
  `exclusiveMinimum: 0.0`. Sinal de divergência: o e2e falha na contagem
  ou na abertura.
- **Política de `$ref` também nos usos diretos.** O plano aplica a mesma
  leitura em `list/show/call <caminho|URL>`. Uma spec que hoje abre com
  `$ref` para outro host ou fora da pasta passaria a ser recusada.
  Alternativa descartada: política só em `api add/refresh`. **Decidido
  pelo Ian: opção A**; ver "Decisão" em Cobertura dos critérios.
- **`call --dry-run` mostra `-H Authorization: ...`** como hoje. A spec
  limita SPEC-001-26 a registro, listagem, detalhes e erro; o plano não
  muda o dry-run.
- **Origem com segredo na query** (`?api_key=...`) é gravada e mostrada;
  SPEC-001-12 só cobre `user:senha@`. Sinal: alguém registrar assim.
- **`servers` com variáveis** usam o `default` de cada variável; não há
  como escolher outro valor além de `--server`.
- **Link simbólico** sob a pasta da spec local pode apontar para fora;
  a checagem é por caminho, não por `EvalSymlinks`.
- **Specs grandes:** a da API do GitHub (14 MB) leva cerca de 0,9 s para
  abrir; `api list` lê o arquivo inteiro de cada API. Sem critério de
  desempenho nesta fatia; o teste com NetBox dirá.
- **Avisos de validação** podem ser longos (as mensagens da biblioteca
  incluem o schema); por isso só a primeira linha de cada um e no máximo 5.
- **Corrida entre dois `api add`** do mesmo nome: o último `rename` vence.
  Aceito.

## Não conferido

- A spec do Mealie exatamente na v3.32.0 (ver Riscos), e Mealie rodando.
- `refresh` e confirmação em terminal real; Windows e macOS
  (`ConfigDir`, `rename` sobre arquivo existente).
- Redirecionamento entre origens no cliente HTTP (desenhado, não testado).
