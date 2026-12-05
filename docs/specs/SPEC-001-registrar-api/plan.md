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
- **Versão.** Depois de carregar, aceitar só `OpenAPIMajorMinor()` igual a
  `3.0` ou `3.1`. Fora disso, erro que nomeia a versão encontrada: o campo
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
  `servers` absoluto; senão o `servers` relativo resolvido contra a URL de
  origem, ou, sem `servers`, esquema+host+porta da origem. Origem em arquivo
  sem base absoluta e sem `--server`: erro.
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

Iniciada pelo `arquiteto`; o `planejador` completa e ajusta.

| Critério | Como é satisfeito | Como é verificado |
|---|---|---|
| SPEC-001-01 | kin-openapi v0.153.0 | e2e (URL); teste com `testdata/openapi31.yaml` (arquivo) |
| SPEC-001-02 | idem | e2e conta 288 |
| SPEC-001-03 | `spec.TypeName` em `show` | teste unitário; e2e roda `show` em toda operação |
| SPEC-001-04 | testes atuais; política de `$ref` não afeta specs sem `$ref` externo | `go test ./...`; API do GitHub: manual |
| SPEC-001-05 | checagem de versão em `spec.Load` | teste com Swagger 2.0 e 3.2 |
| SPEC-001-06 | `api add` | `cmd/api_test.go` |
| SPEC-001-07 | `Prepare` antes de `Save`; gravação atômica | teste: origem ausente, 404, inválida |
| SPEC-001-08 | `ValidName` | teste de tabela |
| SPEC-001-09 | lista de reservados | teste de tabela |
| SPEC-001-10 | `--force` | teste |
| SPEC-001-11 | `config.ConfigDir()` | teste muda o diretório de trabalho |
| SPEC-001-12 | `Entry` sem campo de credencial; recusa de `User` na URL | teste |
| SPEC-001-13 | `registry.Resolve` | teste de saída igual; e2e |
| SPEC-001-14 | base do registro em `call` | e2e |
| SPEC-001-15 | ordem do `Resolve` | testes atuais com `petstore.yaml` |
| SPEC-001-16 | erro do `Resolve` | teste |
| SPEC-001-17 | instantâneo com refs externas proibidas | teste: servidor `httptest` desligado após o registro |
| SPEC-001-18 a 22 | `api list/show/remove/refresh` | `cmd/api_test.go` |
| SPEC-001-23 | base só muda em `add`, `--force` ou `refresh` confirmado | teste com spec remota que muda `servers` |
| SPEC-001-24, 29 | `ReadFromURIFunc` com política | `internal/spec/spec_test.go` |
| SPEC-001-25 | aviso a partir do esquema da origem | teste |
| SPEC-001-26 | nada de credencial no registro; dry-run fora do escopo (ver Riscos) | teste procura o token de teste na saída |
| SPEC-001-28 | regra de base em `registry` | teste de tabela |
| SPEC-001-30 | `--server` vence a base só na chamada | teste |
| SPEC-001-31 | ordem do `Resolve` | teste com arquivo e registro de mesmo nome |
| SPEC-001-32 | validação vira aviso | teste com `testdata/openapi31.yaml` |
| SPEC-001-33 | `cmd/api.go` | testes |
| SPEC-001-27 | `e2e/mealie_test.go` | job `e2e` do CI |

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
  Alternativa: política só em `api add/refresh`. **Decisão do Ian.**
- **`call --dry-run` mostra `-H Authorization: ...`** como hoje. A spec
  limita SPEC-001-26 a registro, listagem, detalhes e erro; o plano não
  muda o dry-run.
- **Origem com segredo na query** (`?api_key=...`) é gravada e mostrada;
  SPEC-001-12 só cobre `user:senha@`. Sinal: alguém registrar assim.
- **`servers` com variáveis** (`{host}`) não são tratados como absolutos e
  caem na regra seguinte. Atalho; resolver quando aparecer API que precise.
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
