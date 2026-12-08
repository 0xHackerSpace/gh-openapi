---
spec: SPEC-006
criado_em: 2026-12-08
atualizado_em: 2026-12-08
---

# Tarefas — SPEC-006

Passos executáveis derivados do `plan.md`, em ordem de execução. Cada
tarefa é pequena o bastante para ser concluída e verificada isoladamente.
Cada uma traz o próprio teste; "verifica" diz o que tem de passar antes de
marcar `[x]`. Toda tarefa termina com `make vet test build` verde. Testes
unitários usam `keyring.MockInit()` (nunca o chaveiro do sistema, nem o do
desktop), o `GH_CONFIG_DIR` temporário do `TestMain`, pastas de
`t.TempDir()`, servidores `httptest` com contador de requisições e corpo
gravado, e o cliente MCP do SDK por transporte em memória; nenhum fala com
rede de fora. Credenciais e conteúdo de arquivo são sentinelas falsos
(ex.: `SENTINELA-6c1f`), nunca token real. `invoke.Timeout`,
`invoke.UploadIdle`, `invoke.UploadTotal` e os tetos de upload são
trocados por valores pequenos nos testes.

## Convenções

- `[ ]` pendente · `[x]` concluída · `[~]` em andamento · `[!]` bloqueada
- Toda tarefa referencia o(s) critério(s) que ajuda a satisfazer
- Tarefa bloqueada declara o que a desbloqueia

## Divisão em PRs

**Um PR** para a fatia, fechando a issue da fatia 6, e **um commit de
squash** na `main` (`feat(SPEC-006): ...`). Dentro do branch, cada tarefa
pode ser um commit.

T04 (`internal/files`) e T06 (tempo e redirect em `send`) vêm separadas
para o `seguranca` lê-las sozinhas: uma decide o que o agente pode ler, a
outra muda o envio. Revisão do PR: `revisor`, `verificador`, `seguranca`
(obrigatório: disco, credencial e rede; foco em T04, T05, T06, T09 e T10;
lista no plano, parte 10) e `especialista-openapi` (T02: formato e campo
de arquivo em 3.0 e 3.1, `encoding`, curingas; T05: tipo de cada parte).

**Decisões do dono** (spec, 1 a 7, 2026-12-08): todas como recomendado.
**D1 e D2 do plano:** aprovadas pelo Ian em 2026-12-08, opção A de cada
uma: corpo em memória com `--max-upload` de 1 a 1024 MiB (D1);
`--upload-dir` recusa a home e tudo acima, `/proc`, `/sys`, `/dev` e
qualquer pasta que contenha a configuração do `gh` (D2).

## Tarefas

### Antes de implementar

- [x] **T01** — Sonda no Mealie de teste (`http://192.168.0.102:9925`),
  pelo `testador-real` (plano, parte 9): `curl` com o header da
  credencial lido de arquivo 0600 na pasta de rascunho (`-H @arquivo`,
  apagado no fim), nunca impresso; chaveiro do desktop não é usado. Cria
  e apaga uma receita `teste-gh-openapi-up-<data>`. Registra: resposta de
  `PUT .../image` com PNG e JPEG (status, campo `image` antes e depois,
  `GET /api/media/recipes/{id}/images/original.webp`), resposta de `POST
  .../assets` e a forma do item em `assets`, se o conteúdo baixado é
  idêntico, se o caminho exato responde sem 3xx e se o caminho com `/` no
  fim dá 307, se a imagem com `application/octet-stream` é aceita.
  Verifica: comentário `**[testador-real]**` na issue, sem token nem
  conteúdo de arquivo; a sessão principal ajusta a conferência de T12 se
  preciso. Feita: resultado no plano ("Sonda no Mealie"); nenhum
  redirect (com `/` no fim, 405), então T12 confere a mudança do campo
  `image` e o `fileName` do anexo. · _(SPEC-006-28, SPEC-006-36)_

### Núcleo

- [x] **T02** — `internal/spec/upload.go`: `BodyFormat`, `Format`,
  `FileField`, `FileFields`; `JSONMediaType` por `Format`. Fixtures
  `testdata/upload.yaml` (3.1) e `testdata/upload-30.yaml` (3.0) do plano.
  Verifica: `application/json`, `+json` e `text/json` → JSON nessa ordem;
  `*/*` e `application/*` com objeto → JSON, com string binária →
  arquivo; multipart → `Multipart`; JSON + multipart → os dois;
  octet-stream, `image/*` e `text/plain` binário → `File`; urlencoded →
  nenhum; campo de arquivo por `format: binary`, `contentMediaType`,
  `anyOf`/`oneOf` com `null`, `nullable` e item de lista (`list`); string
  comum e `anyOf` com outro tipo não; testes de hoje de `JSONMediaType`
  sem mudança. · _(SPEC-006-01, SPEC-006-02, SPEC-006-33, SPEC-006-34)_
- [x] **T03** — `internal/catalog`: `BodyMultipart`, `BodyFile`,
  `Body.Format`, `Field.File`/`List`; `fields()` no multipart e no JSON
  + multipart; flag para campo de arquivo (lista inclusive). Ajustar o
  teste de hoje que espera multipart `unsupported` (urlencoded segue).
  Verifica: campos de arquivo e texto com flag pelas regras da SPEC-002;
  objeto e lista de objetos sem flag; colisão com parâmetro, flag fixa
  (`input`) e outro campo sem flag, com o motivo. · _(SPEC-006-01,
  SPEC-006-06)_
- [x] **T04** — `internal/files`: `Opener`, `Any`, `Dirs`, `NewDirs`,
  `regular`, flags de abertura por sistema (plano, parte 3). Depende de
  D2. Verifica (com pastas de `t.TempDir()`): `Any` abre arquivo comum e
  recusa pasta, FIFO (sem travar: teste com prazo de 1 s), socket Unix,
  `/dev/null`, inexistente e sem permissão (pula como root), com o motivo;
  `-` lê do leitor dado e o segundo `-` é recusado. `Dirs`: relativo na
  primeira pasta; absoluto dentro de cada pasta (como informada e
  resolvida); `..` que sobe, absoluto fora, link relativo e absoluto para
  fora, link em componente do meio, link para `/dev/null` → recusa com o
  **mesmo** texto exista ou não o alvo, e o arquivo de fora nunca aberto
  (conferir por permissão 000 no alvo: a recusa não muda); link de dentro
  para dentro aceito; FIFO e pasta dentro recusados sem travar; trocar um
  arquivo por link para fora entre duas chamadas → recusa. `NewDirs`
  recusa `/`, a home (troca por `HOME` de teste), pasta acima dela,
  `/proc/self`, `/dev`, pasta acima de `GH_CONFIG_DIR`, arquivo comum e
  inexistente; aceita pasta comum e devolve `Paths()`. `-race`. ·
  _(SPEC-006-09, SPEC-006-14, SPEC-006-15, SPEC-006-16, SPEC-006-18)_
- [x] **T05** — `internal/invoke`: `Input.Files`/`Open`/`MaxUpload`,
  `Prepare` com escolha de formato, validação com marcador, conferência e
  leitura dos arquivos com teto, multipart e corpo inteiro, tipo de cada
  parte e do corpo, `-H Content-Type`, `Part` e `Upload(req)`
  (`upload.go`; plano, parte 4). Depende de D1. Ajustar os testes de hoje
  que esperam multipart recusado (urlencoded segue recusado).
  Verifica, contra `httptest` que lê com `multipart.Reader`: partes com
  nome, nome de arquivo sem a pasta e tipo pela ordem (encoding concreto,
  `contentMediaType` específico, extensão, octet-stream; octet-stream do
  Mealie cai para a extensão); nome com `"` e quebra de linha escapado;
  texto escalar, `null` omitido, lista de escalares (uma parte por item),
  objeto e lista de objetos (parte JSON); bytes idênticos para arquivo de
  1 MiB aleatório com `\r\n--` dentro, corpo inteiro e entrada padrão;
  validação de enum, tipo e obrigatório (texto e arquivo) → erro com o
  campo, contador 0; `Open == nil` com arquivo → erro com `--upload-dir`,
  nenhum `Open`; soma acima do teto → erro antes de ler; arquivo que
  cresce e entrada padrão grande → mesmo erro, contador 0; NetBox sem
  arquivo → JSON igual ao de hoje, com arquivo → multipart com todos os
  campos; `text/json` como JSON com esse `Content-Type`; `*/*` objeto e
  binário; `image/*` com `.png`, `.bin` recusado, `-H` que cabe e que não
  cabe, `-H Content-Type` em multipart recusado; urlencoded →
  `UnsupportedBodyError`; marcador aceito pelo validador 3.0 e 3.1 (se o
  3.1 recusar, parar e levar à sessão principal). · _(SPEC-006-04,
  SPEC-006-13, SPEC-006-17, SPEC-006-18, SPEC-006-19, SPEC-006-20,
  SPEC-006-21, SPEC-006-23, SPEC-006-32, SPEC-006-33, SPEC-006-34,
  SPEC-006-35)_
- [x] **T06** — `invoke.send` para upload: `UploadIdle`, `UploadTotal`,
  resposta em `Timeout` depois do envio, causas em `ctxError`,
  `GetBody` e `CheckRedirect` que sempre recusa nos dois clientes (plano,
  parte 5). Verifica: servidor que não lê o corpo (corpo maior que os
  buffers do loopback) → erro de sem progresso antes de 1 s; que lê tudo e
  dorme → erro de resposta; que lê devagar sem parar → teto total; uma só
  requisição em cada; contexto cancelado durante envio lento → conexão
  fechada em menos de 1 s, `ErrCanceled`; 301, 302, 303, 307 e 308 (mesma
  origem e fora; com credencial própria e pelo cliente do `gh` com
  `GH_ENTERPRISE_TOKEN` sentinela) → erro com o destino redigido, destino
  com 0 requisições, origem com 1; resposta acima de `MaxBody` → erro de
  hoje; requisição sem arquivo com o prazo de 30 s de hoje; testes de
  `send` de hoje sem mudança, com `-race`. · _(SPEC-006-24,
  SPEC-006-25, SPEC-006-26, SPEC-006-28)_

### CLI (`cmd`)

- [x] **T07** — Comando gerado: flags de arquivo (lista repetível),
  `-f campo=@caminho` e `@@`, `--input` como corpo inteiro, `--max-upload`
  com nome alternativo em colisão (mecanismo de `pagingNames`
  generalizado), `Open = files.Any(input())`, `--dry-run` por parte (corpo
  nunca impresso), ajuda com formato, campos de arquivo, teto, tempo e
  redirect. Depende de D1. Verifica: `--images a --images b` → partes na
  ordem; `--image` repetido em campo não lista → erro; `--extension`, enum
  e boolean como flags; `--input foto.png` em octet-stream e `image/*`;
  `--image -` lê do `stdin` de teste, dois `-` → erro, contador 0;
  `--max-upload 1` com arquivo de 2 MiB → erro, contador 0; padrão 100
  MiB na ajuda; campo `max-upload` na fixture → flag do campo e teto em
  `--openapi-max-upload`, igual em duas montagens; `--dry-run` mostra
  caminho, nome, tamanho e tipo por arquivo e o valor do texto, contador
  0, saída sem o sentinela; os casos de 17, 18, 23 e 35 falham igual com
  `--dry-run`; NetBox com e sem `--image`; `-H Content-Type` no corpo
  `image/*`. · _(SPEC-006-03, SPEC-006-05, SPEC-006-06, SPEC-006-07,
  SPEC-006-09, SPEC-006-22, SPEC-006-30, SPEC-006-31, SPEC-006-32,
  SPEC-006-35)_
- [x] **T08** — `call` com `-f campo=@caminho`/`@@` (por
  `spec.FileFields`), `--input` como corpo inteiro, `--max-upload` fixo,
  mesmo `execute`; `show` (com e sem registro) com a linha `Corpo:`;
  `usageText` do `call`. Verifica: `-f image=@x` arquivo; `-f
  extension=@@png` envia `@png`; `@` em campo de texto e campo de
  arquivo sem `@` → erro sem requisição; operação JSON pura com `-f
  x=@y` envia o texto `@y` como hoje; `--input` em octet-stream; `show`
  com o formato e os campos de arquivo; `TestSemArgumentosMostraAjuda`
  verde. · _(SPEC-006-03, SPEC-006-07, SPEC-006-08)_

### MCP

- [x] **T09** — `mcp --upload-dir` (repetível, `files.NewDirs` antes de
  servir, aviso no stderr, ajuda), `ServeMCP(..., dirs)` com os
  chamadores ajustados; tool: `body` campo a campo no multipart e no
  JSON + multipart, `body` texto no corpo inteiro, `arguments` separa os
  arquivos, `Options.Files`, `MaxUpload` de 20 MiB, descrição e
  `Instructions` (plano, partes 6 e 7). Ajustar o teste de hoje que
  espera `upload_create` recusado. Depende de D2. Verifica: schema com
  caminho (texto, lista, com `null`) e corpo inteiro em `body`; nomes
  iguais em duas montagens; parâmetro chamado `body` não colide; sem
  pasta, upload com arquivo → erro com `--upload-dir`, contador 0, e tool
  JSON atendida em seguida; com pasta, upload dentro → partes certas;
  caminho fora (absoluto, `..`, link) → erro fixo, contador 0; argumento
  extra (ex.: `upload_dir`) recusado; campo de arquivo com número ou
  objeto → erro; arquivo acima de 20 MiB (teto trocado) → erro antes de
  enviar; descrição com os campos de arquivo, a pasta e o teto, ou
  "upload desligado"; `mcp --upload-dir /`, `~` e `/proc` → não sobe,
  código ≠ 0; pasta aceita aparece no stderr; cancelar a chamada durante
  envio lento → conexão HTTP fecha em menos de 1 s e a chamada seguinte
  é atendida; NetBox: sem caminho JSON, com caminho multipart. `-race`. ·
  _(SPEC-006-03, SPEC-006-04, SPEC-006-10, SPEC-006-12, SPEC-006-13,
  SPEC-006-16, SPEC-006-22, SPEC-006-25, SPEC-006-32, SPEC-006-37)_

### Equivalência, sigilo e documentação

- [x] **T10** — `cmd/upload_test.go`: equivalência e sigilo. Verifica: o
  mesmo `httptest` grava a requisição do comando gerado, do `call` e da
  tool com os mesmos valores e arquivos (foto + `extension`; anexo com
  `name`, `icon`, `extension`; lista de arquivos; corpo inteiro): método,
  URL, headers (fora o separador e os que o cliente HTTP põe, listados no
  teste) e partes (nome, nome de arquivo, tipo, bytes) iguais. Sentinelas
  no chaveiro (mock), na variável e no `gh`: `Bearer` só na origem presa;
  `--server` de outra origem sem credencial e com o aviso; redirect de
  upload recusado pelas três interfaces sem levar credencial nem
  arquivo. Sentinela no conteúdo do arquivo: stdout, stderr, erros e
  resultado da tool (sucesso, validação, teto, tempo, redirect, fora da
  pasta) sem o sentinela e sem credencial. · _(SPEC-006-11,
  SPEC-006-27, SPEC-006-28, SPEC-006-29)_
- [x] **T11** — `README.md`: upload na CLI (flags de arquivo, `-f @`/`@@`,
  `--input`, `-`, `--max-upload`, `-H Content-Type` em curinga,
  `--dry-run`), na tool (`--upload-dir`, recusas, caminho relativo,
  limites de `os.Root`: hard link, bind mount, link absoluto), tetos,
  regra de tempo, sem redirect, urlencoded fora. Verifica: leitura do
  `revisor` contra a ajuda, o `mcp --help` e as `Instructions`. ·
  _(SPEC-006-03, SPEC-006-22)_

### Ponta a ponta e compatibilidade

- [x] **T12** — `TestUploadNoMealie` em `e2e/upload_test.go` (plano,
  parte 8), com a conferência ajustada pela sonda (T01). Credencial só
  pela variável e `keyring.MockInit()`: nenhum chaveiro. Verifica: job
  `e2e` verde no PR com: as 10 operações multipart e nenhuma outra;
  foto trocada e anexo com o nome enviado pelas três interfaces; tool
  fora da pasta (absoluto e link) recusada com o mesmo erro e foto sem
  mudança; `--dry-run` sem o sentinela; toda saída por `redact`; receita
  apagada no `t.Cleanup`. · _(SPEC-006-01, SPEC-006-36, SPEC-006-37,
  SPEC-006-38)_
- [x] **T13** — Compatibilidade e log: suíte inteira com `-race` em
  `invoke`, `files`, `mcpserver` e `cmd`; testes que já existiam sem
  mudança, salvo os de recusa de multipart, a ajuda, o `show` e a
  descrição das tools de upload (listar no PR); `GOOS=windows go build
  ./...` e `GOOS=darwin go build ./...` (alvos do
  `gh-extension-precompile`); `git diff main -- go.mod go.sum` vazio e
  `go mod tidy -diff` vazio; o `verificador` lê o log do job `e2e` e
  confirma que nem o token nem o sentinela aparecem. Verifica: `make vet
  test build`, `go vet -tags e2e ./e2e`, jobs `test` e `e2e` verdes. ·
  _(SPEC-006-38, SPEC-006-39, SPEC-006-40)_
- [x] **T14** — Manual (`testador-real`) no Mealie de teste, plano parte
  9: só dados `teste-gh-openapi-`, admin padrão liberado, nenhum
  container ou volume, token nunca impresso, chaveiro isolado (D-Bus
  próprio; nunca o do desktop) ou variável. CLI (gerado, `call`,
  `--dry-run`, `-` pela entrada padrão, `--max-upload 1`, FIFO e pasta),
  cliente MCP real com `--upload-dir` numa pasta de rascunho (dentro
  aceito; fora por caminho, `..` e link recusados; FIFO sem travar),
  `--upload-dir` `~`, `/` e `/proc` recusados. Verifica: comentário
  `**[testador-real]**` na issue com comandos, resultados e o que não foi
  verificado. · _(SPEC-006-14, SPEC-006-30, SPEC-006-36)_

## Estado da implementação (2026-12-08, `implementador`)

T02 a T10 com código e teste verdes (`make vet test build`, `go test
-race ./...`). T11: README escrito; falta a leitura do `revisor`. T12:
`e2e/upload_test.go` escrito e compilado (`go vet -tags e2e ./e2e`), **não
rodado** (sem Mealie nesta sessão; roda no job `e2e` do PR). T13: local
feito (`-race`, `GOOS=windows` e `darwin go build`, `go mod tidy -diff` e
`git diff main -- go.mod go.sum` vazios, `gofmt -l` vazio); faltam os jobs
do PR e a leitura do log pelo `verificador`. T14 (manual) pendente, do
`testador-real`.

Testes antigos ajustados ao novo comportamento (recusa de multipart,
SPEC-002-32 e SPEC-004-16 emendadas; listar no PR):
`internal/catalog/catalog_test.go` (`TestEntradas`),
`internal/invoke/invoke_test.go` (`TestPrepareRecusaCorpoNaoJSON`,
`TestInputSemPular`, `TestCorpoNaoJSONOpcional`: `DELETE /opt` multipart
com `{}` vai sem corpo), `cmd/execute_test.go` (`TestCallValida`),
`cmd/generated_test.go` (`TestGeradoAjuda`, `TestGeradoTodasAsOperacoes`,
`TestCorpoNaoJSONOpcionalCLI`, `TestAjudaCorpoNaoJSONQueRecusa`),
`internal/mcpserver` (`TestChamadaResultado`, `TestSchemaDoCorpo`,
`TestTools`), e a assinatura de `ServeMCP` em `cmd/mcp_test.go`,
`e2e/mcp_test.go` e `e2e/paginacao_test.go`.

Retrabalho 1 (`revisor`): regra de tempo e redirect só com arquivo;
respostas com a regra de JSON de antes; recusa por falta de pasta antes de
outra validação na tool; `--max-upload` sem arquivo igual no gerado e no
`call`; `--upload-dir ""` recusado; `os.SameFile` nos ancestrais; corpo
vazio protegido em `bodyFiles`. Cada um com teste sem Mealie. E o helper
`call` do e2e mantém erro local de uma linha (falha do job `e2e`).

## Verificação final

Executada após a última tarefa, antes de declarar a spec implementada:

- [x] Todo critério de aceitação da spec foi exercitado: unit 01 a 35, 37
      (contador), 39 e 40; e2e 01, 36 a 38
- [x] Manual (T14) feito pelo `testador-real`
- [x] D1 e D2 aprovados pelo Ian e refletidos no código
- [x] `status` e `verificacao` da spec atualizados para o valor real
- [x] `implementado_por` lista os arquivos que de fato a realizam
- [x] Seção "Notas de estado" da spec preenchida com o que foi e o que
      não foi exercitado (incl. sonda, NetBox só em fixture, hard link e
      bind mount, Ctrl-C só observado)
- [x] Índice de `docs/specs/README.md` atualizado
