---
spec: SPEC-007
criado_em: 2026-12-08
atualizado_em: 2026-12-08
---

# Tarefas — SPEC-007

Passos executáveis derivados do `plan.md`, em ordem de execução. Cada
tarefa é pequena o bastante para ser concluída e verificada isoladamente.
Cada uma traz o próprio teste; "verifica" diz o que tem de passar antes de
marcar `[x]`. Toda tarefa termina com `make vet test build` verde. Testes
unitários usam `keyring.MockInit()` (nunca o chaveiro do sistema, nem o do
desktop), o `GH_CONFIG_DIR` temporário do `TestMain`, pastas de
`t.TempDir()`, servidores `httptest` com contador de requisições e corpo
gravado, e o cliente MCP do SDK por transporte em memória; nenhum fala com
rede de fora. Credenciais e conteúdo de arquivo são sentinelas falsos
(ex.: `SENTINELA-7a2e`), nunca token real.

## Convenções

- `[ ]` pendente · `[x]` concluída · `[~]` em andamento · `[!]` bloqueada
- Toda tarefa referencia o(s) critério(s) que ajuda a satisfazer
- Tarefa bloqueada declara o que a desbloqueia

## Divisão em PRs

**Um PR** para a fatia, fechando a issue da fatia 7, e **um commit de
squash** na `main` (`feat(SPEC-007): ...`). Dentro do branch, cada tarefa
pode ser um commit.

T04 (junção de referências externas) e T05 (base) vêm separadas para o
`seguranca` lê-las sozinhas: uma decide o que é lido de disco e rede, a
outra para onde vão as chamadas e a credencial. Revisão do PR: `revisor`,
`verificador`, `seguranca` (obrigatório; foco em T01, T03, T04, T05, T06,
T10 e T11; lista no plano, parte 12) e `especialista-openapi` (T03: tabela
de lacunas da `openapi2conv` e correções; T04: junção; T07 e T08:
`collectionFormat`; T01: leitura da spec do Gitea).

**Decisões do dono** (spec, 1 a 3, 2026-12-08): todas como recomendado.
**Aprovadas pelo Ian em 2026-12-08:** D1 A (`api refresh` por origem em
toda versão), pergunta 1 A (spec emendada com 40 a 45) e pergunta 2 A
(manual contra fixtures locais; API real só no e2e do CI).

**Estado (`implementador`, 2026-12-08).** T01: script e serviço
(`gitea/gitea:28.4.0`) prontos, sem push; `TestSondaGitea` saiu no
retrabalho 1 (pedido da sessão principal), sem ter rodado no CI. Lido na fonte da tag (`templates/swagger/
v1-swagger.generated.json`, sem rodar o Gitea): `swagger: "2.0"`, sem
`host`, `basePath` `/api/v1` (com o subcaminho do servidor), `schemes
[https, http]`; `securityDefinitions` `AuthorizationHeaderToken` (`apiKey`
header `Authorization`), `Token`/`AccessToken`/`SudoParam` (`apiKey`
query), `BasicAuth`, `SudoHeader`, `TOTPHeader`; anexo de release com
`consumes [multipart/form-data, application/octet-stream]` e `attachment`
`formData` `file`; **a resposta 200 de `GET /user/repos` não declara
`Link` em `headers`** (nenhuma resposta da spec declara). Pela regra da
T01, a paginação do e2e (36) para e vai ao dono. T10: item 4 (43)
parado; ver a tarefa. T14: do `testador-real`.

## Tarefas

### Antes de implementar

- [~] **T01** — Sonda do Gitea **só no CI do PR** (plano, partes 9 e
  11). O `implementador` escolhe a tag estável exata de `gitea/gitea`
  (nunca `latest`), cria `scripts/gitea-ci.sh` e o serviço `gitea` no job
  `e2e` do `ci.yml`, e um teste temporário `TestSondaGitea` (tag `e2e`)
  que registra no log, sem token nem senha: tag da imagem; `swagger`,
  `host`, `basePath`, `schemes` de `/swagger.v1.json`; nome, tipo, `in` e
  `name` de cada `securityDefinitions` e o `security` global; se a
  resposta 200 de `GET /user/repos` declara `Link` em `headers`;
  `consumes` e parâmetros de `POST
  /repos/{owner}/{repo}/releases/{id}/assets`; forma da resposta da
  criação de token; se `Authorization: token <tok>` e `Bearer <tok>` são
  aceitos. Nenhum container no firepanda. Verifica: job `e2e` verde com o
  log da sonda; `**[testador-real]**` (ou `verificador`) comenta na issue
  sem segredo; o teste temporário sai antes do merge; se `Link` não é
  declarado, **parar** e levar ao dono (36). · _(SPEC-007-33,
  SPEC-007-36, SPEC-007-37)_
- [x] **T02** — Fixtures do plano: `testdata/swagger2.yaml`,
  `testdata/swagger2.json`, `testdata/swagger2-split/` e
  `testdata/swagger2-ruim/`. Verifica: leitura do `especialista-openapi`
  (cada caso da tabela de artefatos presente; 2.0 válido onde deve ser).
  · _(SPEC-007-01, SPEC-007-03, SPEC-007-05, SPEC-007-14)_

### Núcleo (`internal/spec`)

- [x] **T03** — `spec.load` como ponto único (Read e `LoadSnapshot`),
  descoberta da versão, `checkVersion` com 2.0, `Version`;
  `swagger2.go`: conferência (passo 1), renomeação `formData` ×
  `definitions` (passo 3), conversão com `Loader` sem referência externa,
  todas as correções da tabela de lacunas (servers pela decisão 2 e
  `noBase`, `consumes`, `produces`, corpo de `#/parameters`, `formData`
  sem `consumes`, marcas de `collectionFormat` e estilo de query), marca
  de 2.0 de tipo próprio, `Collection`, `FieldCollection`, `NoBase`.
  Ajustar o teste de hoje que espera 2.0 recusado. Verifica: YAML e JSON
  abrem; `Version` = `swagger 2.0`; `swagger: "1.2"` e `openapi: 3.2.0`
  recusados com a versão; cada fixture ruim → mensagem com o problema e
  `METHOD /path`, igual em 20 execuções; sete métodos e `"METHOD /path"`;
  servers: `[http, https]` → `https`, `[http]` → `http`, sem `schemes`
  com `loc` `http` → `http`, sem `loc` → `https`, `[ws]` → nenhum e
  `NoBase`, sem `host` → relativo com `basePath`; `schemes` de operação
  ignorado; `consumes` ausente → `application/json` (corpo) e multipart
  ou urlencoded (`formData`); corpo de `#/parameters` com o `consumes` da
  operação; resposta com o `produces` global; marca de cada formato
  (ausente = `csv`) em query, header, path e `formData`, e estilo de
  query; `parameters` `formData` com nome de `definition` → o campo
  aponta para o schema do campo; uma spec 3.x e uma 2.0 com
  `x-gh-openapi-swagger2` e `x-gh-openapi-collection` escritos à mão não
  ligam `Version`, `NoBase` nem `Collection`; `show` sem tipo vazio nas
  refs locais; spec 3.x sem a palavra `swagger` não passa pela leitura
  2.0 (contador no teste). · _(SPEC-007-01, SPEC-007-02, SPEC-007-03,
  SPEC-007-04, SPEC-007-05, SPEC-007-07, SPEC-007-08, SPEC-007-10,
  SPEC-007-12, SPEC-007-19, SPEC-007-22, SPEC-007-24)_
- [x] **T04** — Junção de referências externas no 2.0 (plano, parte 3)
  pelo `readRef` comum (mesmos `allowed` e `fetch` de hoje), nomes sem
  colisão, refs locais do arquivo externo reescritas, ciclo, relativos
  contra a URL final, instantâneo 2.0 juntado. Verifica: `swagger2-split/`
  com `list`, `show` de cada operação e `call --dry-run` iguais aos da
  versão num arquivo só (saídas comparadas), dois `Pet` diferentes
  preservados, `discriminator` em texto e `type: file` externos
  convertidos, ciclo termina; ida e volta do fragmento por `openapi2.T`
  sem mudança de campo (se mudar, parar e levar à sessão principal);
  `$ref` para outro host, `file:`, absoluto e `../fora.yaml` → recusa com
  a referência, por arquivo e por `httptest`, no `api add` e no `list`
  direto, contador do outro host 0; path item externo → recusa com a
  referência; registrar, apagar a pasta e abrir pelo nome com um
  `readRef` que falha o teste se chamado. `-race`. · _(SPEC-007-13,
  SPEC-007-14, SPEC-007-15)_

### Registro e base (`internal/registry`, `cmd/api.go`)

- [x] **T05** — `Entry.OpenAPI = spec.Version(doc)`; `baseFor` recusa
  `NoBase` sem `--server`; `Resolve` no uso direto devolve a base por
  `spec.Read` + `baseFor` (erro de base → base vazia). Verifica: `api
  add`, `api list` e `api show` com `swagger 2.0` e nenhuma saída com
  `3.0.3`; base pela decisão 2 por URL e por arquivo; sem `host` por URL
  → origem + `basePath`, também no `call --dry-run` direto; arquivo sem
  `host` → recusa no registro e no `call` sem `--server`; `[ws]` →
  recusa sem `--server`, também por URL; `host` com `user:senha@` →
  recusa sem a senha na mensagem; fixture com desvio registrada com
  avisos; fixture ruim não cria nem altera registro (`add` e `--force`);
  spec 3.x com `servers` só relativo, direto por URL, com a mesma base do
  registro. · _(SPEC-007-02, SPEC-007-05, SPEC-007-06, SPEC-007-07,
  SPEC-007-09)_
- [x] **T06** — `api refresh` compara a origem (`credential.OriginOf`)
  em vez do host. Depende de D1 (com B, só para APIs 2.0). Verifica:
  troca de host, de porta e de `https` para `http` (fixture servida por
  `httptest` que muda entre as leituras) → pede confirmação; sem
  terminal e sem `--yes`, recusa sem gravar; confirmada, credencial
  (mock) apagada; sem mudança de origem, nada é perguntado; testes de
  `refresh` de hoje verdes (ou listados no PR, se D1 = A mudar algum). ·
  _(SPEC-007-11)_

### Envio (`internal/invoke`)

- [x] **T07** — Lista em query, header e path pelo `spec.Collection`;
  cópia da validação com vírgula e `route` de cópia sem explode (plano,
  parte 5). Verifica, contra `httptest`: `csv` (e ausente) `a,b`, `ssv`
  `a b`, `tsv` `a\tb`, `pipes` `a|b`, `multi` repetido, em query; header
  e path pelo separador; `integer` com `tsv` e `pipes` validado (valor
  inválido recusado, contador 0); 3.x sem marca igual a hoje (query
  repetida, header com vírgula, path último valor); enum, limites,
  `pattern` e tipo de parâmetros do 2.0 recusados também em `--dry-run`;
  `x-nullable` aceita `null` e sem ele recusa; operação sem `produces`
  com global `application/xml` não lida como JSON; `consumes` só XML
  recusado pela SPEC-002-32. Se `openapi3filter` não decodificar
  `spaceDelimited`/`pipeDelimited`, levá-los à regra da cópia. ·
  _(SPEC-007-17, SPEC-007-19, SPEC-007-20, SPEC-007-21, SPEC-007-22)_
- [x] **T08** — `formData` no upload: lista de texto juntada por
  `spec.FieldCollection` (`upload.go`). Verifica, com `multipart.Reader`
  no `httptest`: os três casos de `consumes` do 24 → multipart com as
  partes certas; `multi` uma parte por item; `csv`, ausente, `ssv`,
  `tsv`, `pipes` uma parte juntada; 3.x sem marca igual a hoje; campo de
  texto inválido e arquivo obrigatório ausente → erro antes de abrir
  arquivo, contador 0; `formData` sem arquivo sem `consumes` e só
  urlencoded → `UnsupportedBodyError`, contador 0; com `consumes`
  multipart e sem arquivo → multipart de texto; `in: body` com
  `octet-stream` e `type: file` ou `string` `binary` → corpo inteiro,
  bytes iguais. · _(SPEC-007-23, SPEC-007-24, SPEC-007-25, SPEC-007-26,
  SPEC-007-27, SPEC-007-28)_

### CLI, MCP, equivalência e documentação

- [x] **T09** — `cmd/swagger2_test.go` com as fixtures e textos (`usageText`,
  ajuda de `api add`). Verifica: `list`, `show`, `call --dry-run` e `api
  add` em YAML e JSON, por arquivo e por `httptest`; `call --dry-run` com
  `basePath` e sem; nomes de comando e tool pela SPEC-002/004 (tabela no
  teste) e apelido aplicado; corpo por flag de campo, `-f`, `--input` e
  `body` da tool, inválido recusado; upload pelo gerado, `call -f
  attachment=@` e tool com `--upload-dir` (teto, `--dry-run` por parte,
  redirect recusado); `urlencoded` recusado nas três interfaces, ajuda e
  `show` com o formato; `api login --scheme` entre vários e `api status`
  com o nome; `apiKey` header puro, `oauth2` dos quatro fluxos em
  `Bearer`, `basic` e `apiKey` query recusados com a mensagem da 3.x;
  `security` global, da operação e `[]`; sem `securityDefinitions` →
  `Bearer`; sentinelas no chaveiro (mock), na variável e no `gh`:
  credencial só na origem presa, `http` fora de loopback sem credencial,
  `--server` de outra origem sem credencial, máscara no `--dry-run`;
  `Paginável: sim` com `Link` e com `next`, `--paginate` e `paginate`
  contra `httptest` de três páginas; uma tool por operação com anotações
  pelo método; **equivalência**: o mesmo `httptest` grava gerado, `call` e
  tool com os mesmos valores (corpo JSON, upload `formData`, lista em
  query) com método, URL, headers (fora o separador) e corpo/partes
  iguais; varredura de stdout, stderr, erros e resultado da tool sem
  sentinela nem credencial; tool pelo nome depois de apagar os arquivos
  da spec dividida. `-race`. · _(SPEC-007-01, SPEC-007-02, SPEC-007-08,
  SPEC-007-15, SPEC-007-16, SPEC-007-18, SPEC-007-20, SPEC-007-23,
  SPEC-007-27, SPEC-007-29, SPEC-007-30, SPEC-007-31, SPEC-007-32,
  SPEC-007-33, SPEC-007-34, SPEC-007-35)_
- [!] **T10** — Itens 3.x das limitações (plano, parte 7, itens 1, 3, 4,
  5 e 6; o item 2 está em T05). **Bloqueada** até a resposta A na
  pergunta 1 e a emenda da spec pelo `produto` (critérios 40 a 45).
  Verifica: dois `Pet` externos e um `defs_Pet` na raiz → três schemas,
  `show` igual ao da spec num arquivo só; redirect de `$ref` para outra
  pasta recusado com referência e destino, para a mesma pasta aceito, na
  3.x e no 2.0; `default: ""` → texto vazio; primeiro server relativo e
  segundo com variável sem default → base do primeiro; só o segundo →
  erro com a variável; `:{port}` com `abc` único → erro com o item, com
  outro utilizável → o outro; testes antigos de `servers` que mudam,
  listados no PR. · _(SPEC-007-40, SPEC-007-41, SPEC-007-42,
  SPEC-007-43, SPEC-007-44, SPEC-007-45; SPEC-007-38)_
  **Estado:** 40, 41 (T05), 42, 44 e 45 feitos e testados. **43
  bloqueado:** `openapi3.ServerVariable.Default` é `string` e a
  `kin-openapi` não distingue `default: ""` de default ausente (o próprio
  `Validate` dela trata `""` como ausente). Cumprir 43 faria uma variável
  declarada sem default virar texto vazio em vez de erro, o que contradiz
  44. Desbloqueia: o dono escolhe entre ler o YAML cru para saber se a
  chave existe, ou retirar 43.
- [x] **T11** — `README.md` (seção Swagger 2.0) e comentário do `e2e` no
  `Makefile`. Verifica: leitura do `revisor` contra a ajuda e o
  comportamento. `CLAUDE.md` (`make e2e` precisa também do Gitea): a
  sessão principal decide. · _(SPEC-007-01, SPEC-007-07, SPEC-007-27)_

### Ponta a ponta e compatibilidade

- [!] **T12** — `TestSwagger2NoGitea` em `e2e/swagger2_gitea_test.go`
  (nome para rodar depois dos testes do Mealie com chaveiro real) (plano,
  parte 10), com esquema de login, formato do valor e conferências
  ajustados pela sonda (T01); `scripts/gitea-ci.sh` e serviço no `ci.yml`
  definitivos (tag exata). `keyring.MockInit()` sempre: nenhum chaveiro
  real. Verifica: job `e2e` verde com: registro pela URL, `swagger 2.0`,
  base `$GITEA_URL/api/v1`; login pela entrada padrão; pelo gerado, pelo
  `call` e pela tool: repositório criado, release, anexo `formData` com o
  nome enviado conferido pela API, listagem com `--paginate`/`paginate` e
  `limit=1` com as três repos e mais de uma página, repositório apagado
  (404 depois); `t.Cleanup` apaga sobras; toda saída por `redact`. ·
  _(SPEC-007-01, SPEC-007-02, SPEC-007-07, SPEC-007-33, SPEC-007-36,
  SPEC-007-37)_
  **Estado:** `e2e/swagger2_gitea_test.go` pronto (registro, login
  `--scheme AuthorizationHeaderToken` com o valor `token <tok>`,
  repositório, release, anexo, listagem e remoção nas três interfaces;
  `--dry-run` conferido contra a spec da tag). **Bloqueada** na parte da
  listagem com `--paginate`: a spec do Gitea não declara `Link` (ver
  T01); o teste lista sem `--paginate`. Não rodou: só o CI tem o Gitea.
- [~] **T13** — Compatibilidade e log: suíte inteira com `-race` em
  `spec`, `invoke` e `cmd`; testes que já existiam sem mudança, salvo os
  de recusa do 2.0 (e, com A na pergunta 1, os de `servers` antigos),
  listados no PR; `-count=20` nos testes de mensagem e nome do 2.0;
  `GOOS=windows go build ./...` e `GOOS=darwin go build ./...`; `git diff
  main -- go.mod go.sum` vazio e `go mod tidy -diff` vazio; o
  `verificador` lê o log do job `e2e` e confirma que nem o token, nem a
  senha do admin, nem o sentinela aparecem. Verifica: `make vet test
  build`, `go vet -tags e2e ./e2e`, jobs `test` e `e2e` verdes. ·
  _(SPEC-007-37, SPEC-007-38, SPEC-007-39)_
- [ ] **T14** — Manual (`testador-real`), plano parte 11. Pergunta 2
  respondida (A): binário do branch contra as
  fixtures 2.0 em loopback (`python3 -m http.server` numa pasta de
  rascunho): `api add` por URL e por arquivo, `list`, `show`, `call
  --dry-run` (lista em query, `formData`, `basePath`), spec dividida
  registrada e arquivos apagados, `api refresh` com troca de esquema;
  cliente MCP real (`claude -p` com `--mcp-config`) listando as tools e
  chamando um GET servido pelo mesmo servidor. Nenhum container no
  firepanda; nenhum Gitea real; chaveiro isolado (D-Bus próprio; nunca o
  do desktop) ou só a variável; token nunca impresso. Verifica:
  comentário `**[testador-real]**` na issue com comandos, resultados e o
  que não foi verificado. · _(SPEC-007-01, SPEC-007-11, SPEC-007-15,
  SPEC-007-34)_

## Verificação final

Executada após a última tarefa, antes de declarar a spec implementada:

- [ ] Todo critério de aceitação da spec foi exercitado: unit 01 a 35, 38
      e 39; e2e 01, 02, 07, 33, 36 e 37; 40 a 45 se emendados
- [ ] Sonda (T01) e manual (T14) feitos e comentados na issue
- [x] D1 e as perguntas 1 e 2 respondidas pelo Ian e refletidas no código
- [x] `status` e `verificacao` da spec atualizados para o valor real
- [x] `implementado_por` lista os arquivos que de fato a realizam
- [x] Seção "Notas de estado" da spec preenchida com o que foi e o que
      não foi exercitado (incl. Gitea só no CI, lacunas do plano)
- [x] Índice de `docs/specs/README.md` atualizado
