---
id: SPEC-006
titulo: Upload de arquivos (multipart/form-data e corpo binário)
status: implementada
verificacao: automatizada
origem: fluxo
criado_em: 2026-12-08
atualizado_em: 2026-12-30
implementado_por:
  - internal/spec/upload.go
  - internal/spec/spec.go
  - internal/catalog/catalog.go
  - internal/files/files.go
  - internal/files/flags_unix.go
  - internal/files/flags_other.go
  - internal/invoke/upload.go
  - internal/invoke/invoke.go
  - internal/invoke/auth.go
  - internal/mcpserver/schema.go
  - internal/mcpserver/server.go
  - cmd/generated.go
  - cmd/call.go
  - cmd/show.go
  - cmd/mcp.go
  - cmd/cmd.go
  - README.md
---

# SPEC-006 — Upload de arquivos (multipart/form-data e corpo binário)

## Intenção

Hoje as operações cujo corpo é `multipart/form-data` ou um arquivo inteiro
têm comando, ajuda e tool, mas recusam o envio (SPEC-002, "Corpo que não é
JSON"; SPEC-002-32; SPEC-004-16). No Mealie isso deixa sem uso a foto da
receita, os anexos, a foto do usuário, a importação por zip, a migração de
outros sistemas e o envio de backup. A fatia 6 (`CLAUDE.md`, Versão 1) faz
essas operações enviarem arquivos pelo comando gerado, pelo `call` e pela
tool MCP, com as mesmas regras nas três (`CLAUDE.md`, Produto).

Enviar arquivo traz um risco que as fatias anteriores não tinham: a
extensão passa a ler arquivos da máquina e mandá-los para fora. Na CLI quem
escolhe o arquivo é a pessoa. No MCP é o agente, e um agente induzido (por
um texto da própria API, por exemplo) pode apontar `~/.ssh/id_ed25519` ou o
`.env` de um projeto e enviá-lo à API. Por isso o acesso a arquivos pela
tool é limitado (decisão 1).

Operações reais consideradas (specs de referência, só leitura):

| API | Operação | Corpo | Arquivo(s) |
|---|---|---|---|
| Mealie (3.1) | `PUT /api/recipes/{slug}/image` | multipart | `image`, mais `extension` |
| Mealie | `POST /api/recipes/{slug}/assets` | multipart | `file`, mais `name`, `icon`, `extension` |
| Mealie | `PUT /api/recipes/timeline/events/{item_id}/image` | multipart | `image`, mais `extension` |
| Mealie | `POST /api/users/{id}/image` | multipart | `profile` |
| Mealie | `POST /api/recipes/create/zip` | multipart | `archive` |
| Mealie | `POST /api/groups/migrations` | multipart | `archive`, mais `migration_type` (enum), `add_migration_tag` |
| Mealie | `POST /api/admin/backups/upload` | multipart | `archive` |
| Mealie | `POST /api/recipes/create/ai` e `.../create/ai/stream` | multipart | listas `images` e `documents` (zero ou mais arquivos), mais textos opcionais |
| Mealie | `POST /api/admin/debug/openai/{provider_id}` | multipart | `image` opcional (`string` ou `null`) |
| Immich (3.0) | `POST /assets` | multipart | `assetData`, `sidecarData`; `metadata` é lista de objetos |
| NetBox (3.0) | toda escrita (ex.: anexos de imagem, tipos de device) | JSON **ou** multipart, mesmo schema | `image`, `front_image`, `rear_image`, `file` |
| Petstore 3 | `POST /pet/{petId}/uploadImage` | `application/octet-stream` | o corpo inteiro |
| Jellyfin | `POST /Branding/Splashscreen` e outras de imagem | `image/*` | o corpo inteiro (a spec diz base64) |
| Jellyfin | `POST /ClientLog/Document` | `text/plain`, `format: binary` | o corpo inteiro |
| Stripe | `POST /v1/files` | multipart | `file` |

São 10 operações multipart no Mealie `v3.32.0`, todas listadas acima; o
Mealie não tem operação de corpo binário inteiro. A 11ª operação não JSON
do Mealie, `POST /api/auth/token` (`application/x-www-form-urlencoded`,
usuário e senha), não é upload (decisão 6). Na spec 3.1 do Mealie o campo
de arquivo é marcado por `contentMediaType` (`type: string`,
`contentMediaType: application/octet-stream`); nas specs 3.0 (Immich,
NetBox, Petstore) por `format: binary`.

Alternativas descartadas: aceitar o conteúdo do arquivo como texto ou base64
nos parâmetros da CLI (quem tem o arquivo tem o caminho; base64 só
complica); deixar o MCP ler qualquer caminho, como a CLI (risco de
exfiltração acima); gerar uma tool separada "enviar arquivo" (contraria uma
tool por operação, SPEC-004).

## Comportamento esperado

**Quais operações.** Uma operação envia arquivo quando o corpo dela aceita
`multipart/form-data` com ao menos um campo de arquivo, ou quando o corpo
inteiro é um arquivo. Campo de arquivo é um campo `string` com
`format: binary` (3.0) ou com `contentMediaType` (3.1), sozinho, dentro de
`anyOf`/`oneOf` com `null`, ou como item de uma lista (vários arquivos no
mesmo campo). Corpo inteiro é arquivo quando o media type não é JSON nem
multipart e o schema é `string` binário ou está ausente (ex.:
`application/octet-stream`, `image/*`, `text/plain` binário). Multipart sem
campo de arquivo também passa a ser enviado, só com os campos de texto. A
ajuda do comando, o `show` e a descrição da tool dizem quais campos são
arquivo e qual o formato do corpo.

**Indicar o arquivo, CLI.** No comando gerado, cada campo de arquivo vira
uma flag que recebe o caminho do arquivo; campo lista de arquivos aceita a
flag repetida. Os campos de texto do multipart viram flags como os campos
JSON de hoje (SPEC-002). Corpo inteiro arquivo é indicado pela flag de
entrada de corpo que já existe (`--input`). No `call` o mesmo vale pelas
formas de campo de corpo que já existem, com uma marcação que separa
caminho de texto. `-` lê o arquivo da entrada padrão, uma vez por chamada.

**Indicar o arquivo, MCP.** Na tool, o campo de arquivo é uma entrada de
texto com o caminho do arquivo; lista de arquivos, uma lista de caminhos;
corpo inteiro arquivo, uma entrada própria com o caminho, cujo nome nunca
colide com parâmetro da spec (como na SPEC-005-07). A tool só lê arquivos
dentro de uma pasta que a pessoa autorizou ao iniciar o servidor; sem
pasta autorizada, as tools de upload existem mas recusam a chamada,
dizendo como autorizar (decisão 1). Caminho fora da pasta, inclusive por
link simbólico, `..` ou caminho absoluto, é recusado sem ler nada e sem
dizer se o arquivo existe.

**Montar o envio.** Cada parte do multipart leva o nome do campo; a parte
de arquivo leva o nome do arquivo (sem a pasta) e um tipo de conteúdo: o
declarado na spec (`encoding.contentType` ou `contentMediaType` específico),
senão o deduzido da extensão do arquivo, senão
`application/octet-stream`. Campo escalar vai como texto; lista de
escalares, uma parte por item; objeto ou lista de objetos, uma parte JSON
(padrão do OpenAPI para multipart). Corpo inteiro arquivo vai com o tipo
de conteúdo declarado; se a spec declara um curinga (`image/*`, `*/*`), o
tipo vem da extensão e precisa caber no curinga, senão a pessoa o informa
por header (decisão 5).

**Validação.** Antes de enviar, também em `--dry-run`, os campos de texto
do multipart são validados contra o schema como o corpo JSON (SPEC-002):
obrigatórios, tipo, `enum`, restrições. Campo de arquivo obrigatório
ausente é recusado. O arquivo indicado precisa existir, ser arquivo comum
(não pasta, dispositivo, pipe ou socket, salvo `-` na CLI) e ser legível;
senão nada é enviado e o erro diz o campo e o motivo. O conteúdo do arquivo
não é validado contra o schema.

**Tamanho.** Cada chamada tem um teto para o total de arquivos enviados
(decisão 2). Arquivo acima do teto é recusado antes de enviar, com erro que
diz o teto e o tamanho; arquivo que cresce durante o envio, ou entrada
padrão acima do teto, interrompe o envio com o mesmo erro. Os tetos de
resposta (10 MiB; 256 KiB na tool) da SPEC-005 não mudam.

**Tempo.** O tempo máximo de 30 s por requisição (SPEC-005-31) não comporta
arquivos grandes em rede lenta; o upload tem regra de tempo própria
(decisão 3). Estourar o tempo falha a chamada com erro que diz o limite, e
o upload não é reenviado. Cancelar no cliente MCP, fechar a conexão ou
Ctrl-C interrompem o envio em andamento (SPEC-005-32 a 34).

**Credencial, origem e redirect.** O upload segue as regras de credencial
da SPEC-003 e da SPEC-004 sem exceção: a credencial só vai à origem presa,
o token do `gh` só aos hosts da regra dele, `--server` de outra origem sai
sem credencial. Uma requisição com arquivo nunca segue redirect, nem na
mesma origem: a chamada falha com o destino, e o arquivo não é enviado de
novo (decisão 7). Nenhum dado do arquivo (conteúdo ou trecho) aparece em
erro, aviso, resumo ou `--dry-run`.

**`--dry-run`.** Mostra o método, a URL, os headers (credencial mascarada,
como hoje), o formato do corpo e, por parte, o nome do campo e, para
arquivo, o caminho, o nome enviado, o tamanho e o tipo de conteúdo; campo
de texto mostra o valor. Nunca mostra o conteúdo do arquivo e nada é
enviado. As conferências de existência, tipo, leitura, tamanho e pasta
autorizada (no MCP não há `--dry-run`) valem também no `--dry-run`.

**Operação que aceita JSON e multipart.** (NetBox.) Sem arquivo indicado,
o envio continua JSON, como hoje. Com arquivo indicado para um campo de
arquivo, o envio é multipart com os mesmos campos (decisão 4).

**`text/json` e curingas** (item da fatia 6 nas limitações). `text/json`
passa a contar como JSON, depois de `application/json` e dos `+json`.
Corpo declarado só como `*/*` (ou `application/*`) é JSON quando o schema é
objeto, lista ou ausente com valor JSON informado, e arquivo quando o
schema é `string` binário (decisão 5).

## Critérios de aceitação

### Operações e ajuda

- **SPEC-006-01** — Uma operação envia arquivo se, e só se, o corpo aceita
  `multipart/form-data` ou o corpo inteiro é arquivo, pela regra de
  "Quais operações". No Mealie `v3.32.0`, as 10 operações multipart da
  tabela da Intenção são reconhecidas, e nenhuma operação JSON passa a ser
  tratada como upload.
- **SPEC-006-02** — Campo de arquivo é reconhecido por `format: binary`
  (3.0) e por `contentMediaType` (3.1), sozinho, junto de `null` em
  `anyOf`/`oneOf`, ou como item de lista; os fixtures cobrem as quatro
  formas.
- **SPEC-006-03** — A ajuda do comando gerado e o `show` dizem o formato
  do corpo e, para cada campo de arquivo, que ele recebe um caminho e se
  aceita vários; a descrição da tool diz o mesmo e diz que os caminhos
  precisam estar na pasta autorizada.
- **SPEC-006-04** — Operação de upload deixa de ser recusada por formato
  (muda SPEC-002-32 e SPEC-004-16 para essas operações); a recusa continua
  para os outros formatos não JSON (decisão 6).
  _Emenda (issue #80, 2026-12-30): urlencoded passa a ser enviado pela
  SPEC-017; na tool, o motivo da decisão 6 segue valendo para campo de senha
  (decisões 1 e 7 da SPEC-017). (Autorizado pelo Ian em 2026-12-30, issue
  #80.)_

### Indicar o arquivo

- **SPEC-006-05** — No comando gerado, cada campo de arquivo é uma flag que
  recebe caminho; campo lista de arquivos aceita a flag repetida, e os
  arquivos vão na ordem informada.
- **SPEC-006-06** — No comando gerado, os campos de texto do multipart
  viram flags pelas mesmas regras dos campos JSON (SPEC-002), inclusive a
  de colisão com parâmetro e flag fixa.
- **SPEC-006-07** — Corpo inteiro arquivo é indicado por `--input
  <caminho>` no comando gerado e no `call`.
- **SPEC-006-08** — No `call`, campo de arquivo e campo de texto do
  multipart são informados pelas formas de campo de corpo que já existem;
  a marcação de caminho distingue arquivo de texto, e um texto que começa
  com a marcação tem forma documentada de ser enviado como texto.
- **SPEC-006-09** — Na CLI, `-` como caminho lê da entrada padrão; mais de
  um `-` na mesma chamada é recusado sem enviar.
- **SPEC-006-10** — Na tool, campo de arquivo é entrada de texto (caminho),
  lista de arquivos é lista de textos e corpo inteiro arquivo tem entrada
  própria; o nome dela não colide com parâmetro da spec e é o mesmo em toda
  execução sobre a mesma spec.
- **SPEC-006-11** — Para os mesmos valores e arquivos, comando gerado,
  `call` e tool enviam requisições equivalentes: mesmo método, URL,
  headers (fora o separador do multipart) e as mesmas partes, com mesmo
  nome, nome de arquivo, tipo e conteúdo.

### Acesso a arquivos pelo MCP (decisão 1)

- **SPEC-006-12** — O servidor MCP só lê arquivo de upload dentro da pasta
  autorizada pela pessoa ao iniciar o servidor; o agente não muda a pasta
  por nenhuma entrada de tool.
- **SPEC-006-13** — Sem pasta autorizada, toda tool de upload com arquivo
  indicado devolve erro que diz como autorizar, sem ler nenhum arquivo e
  sem requisição à API; as demais tools seguem como antes.
- **SPEC-006-14** — Caminho que, depois de resolver `..` e links
  simbólicos, cai fora da pasta autorizada é recusado sem ler o arquivo e
  sem requisição; um teste com link simbólico dentro da pasta apontando
  para fora confere a recusa.
- **SPEC-006-15** — O erro de caminho recusado é o mesmo exista ou não o
  arquivo fora da pasta (não revela existência).
- **SPEC-006-16** — A pasta autorizada aparece na ajuda do `mcp` e no
  aviso que o servidor escreve no stderr ao iniciar; nunca é a raiz do
  sistema nem a pasta pessoal inteira (recusado ao iniciar) (decisão 1).

### Validação e montagem

- **SPEC-006-17** — Campos de texto do multipart são validados contra o
  schema antes de enviar, também em `--dry-run`, como o corpo JSON
  (SPEC-002); falha não envia nada e diz o campo.
- **SPEC-006-18** — Campo de arquivo obrigatório ausente, arquivo
  inexistente, não legível ou que não é arquivo comum é recusado sem
  enviar; o erro diz o campo e o motivo.
- **SPEC-006-19** — Cada parte de arquivo leva o nome do campo, o nome do
  arquivo sem a pasta e o tipo de conteúdo pela ordem: declarado na spec,
  deduzido da extensão, `application/octet-stream`.
- **SPEC-006-20** — Lista de escalares vai como uma parte por item; objeto
  ou lista de objetos (Immich `metadata`) vai como uma parte JSON.
- **SPEC-006-21** — O conteúdo enviado de cada arquivo é idêntico, byte a
  byte, ao arquivo lido; um teste com `httptest` compara o recebido com o
  original, inclusive para arquivo binário não texto.

### Tamanho e tempo (decisões 2 e 3)

- **SPEC-006-22** — O total de arquivos de uma chamada tem teto: na CLI,
  100 MiB, mudável por flag; na tool, 20 MiB, fixo (decisão 2). Os valores
  estão na ajuda do comando e na descrição da tool.
- **SPEC-006-23** — Acima do teto, a chamada é recusada antes de enviar,
  com erro que diz o teto e o tamanho; arquivo que cresce durante o envio,
  ou entrada padrão acima do teto, interrompe o envio com o mesmo erro e
  nada é reenviado.
- **SPEC-006-24** — Requisição com arquivo segue a regra de tempo da
  decisão 3: o envio falha se ficar 30 s sem progresso; depois do envio, a
  resposta tem 30 s; a chamada inteira tem teto de 10 min. Ao estourar
  qualquer um, falha com erro que diz o limite e não é reenviada.
  Requisição sem arquivo mantém os 30 s da SPEC-005-31.
- **SPEC-006-25** — Cancelar a chamada de tool, fechar a conexão MCP ou
  Ctrl-C interrompem o envio do arquivo em andamento; um teste com servidor
  lento confere que a conexão fecha logo após o cancelamento.
- **SPEC-006-26** — Os tetos de resposta da SPEC-005 (10 MiB e 256 KiB)
  valem para a resposta de um upload sem mudança.

### Credencial, origem e redirect

- **SPEC-006-27** — O upload leva credencial pelas mesmas regras da
  SPEC-003 e da SPEC-004-22 (origem presa, `security`, `https` ou
  loopback, token do `gh`); `--server` de outra origem sai sem credencial,
  com o aviso de hoje.
- **SPEC-006-28** — Requisição com arquivo não segue redirect (decisão 7):
  falha com o destino, e um teste com `httptest` que responde 307 e 308
  confere que o arquivo não chega ao destino nem é enviado de novo.
- **SPEC-006-29** — Nem o conteúdo nem trecho do arquivo aparecem em erro,
  aviso, resumo, `--dry-run` ou resultado de tool produzidos pela
  extensão; o valor da credencial também não.

### `--dry-run`

- **SPEC-006-30** — Com `--dry-run`, o comando mostra método, URL, headers
  (credencial mascarada), formato do corpo e, por parte: nome do campo e,
  para arquivo, caminho, nome enviado, tamanho e tipo de conteúdo; campo de
  texto mostra o valor. Nada é enviado.
- **SPEC-006-31** — `--dry-run` faz as mesmas conferências de validação,
  arquivo e tamanho do envio real e falha nos mesmos casos.

### JSON e multipart, `text/json` e curingas (decisões 4 e 5)

- **SPEC-006-32** — Em operação que aceita JSON e multipart (NetBox), sem
  arquivo indicado o envio é JSON, como hoje; com arquivo indicado num
  campo de arquivo, é multipart com todos os campos informados.
- **SPEC-006-33** — Corpo declarado só como `text/json` é tratado como
  JSON (flags, `-f`, `--input`, validação), enviado com esse tipo.
- **SPEC-006-34** — Corpo declarado só como `*/*` ou `application/*` é
  JSON quando o schema não é `string` binário, e arquivo quando é.
  _Emenda (issue #117, 2026-12-30): não vale para o `consumes` de operação
  `formData` do Swagger 2.0, onde curinga conta como ausente (SPEC-021-19).
  (Autorizado pelo Ian em 2026-12-30, issue #117.)_
- **SPEC-006-35** — Corpo arquivo com curinga (`image/*`) vai com o tipo
  deduzido da extensão quando ele cabe no curinga; senão é recusado sem
  enviar, salvo tipo informado por `-H Content-Type` na CLI, que precisa
  caber no curinga.

### Mealie de ponta a ponta

- **SPEC-006-36** — Um teste de ponta a ponta no CI, contra Mealie
  `v3.32.0`, cria uma receita e, pelo comando gerado, pelo `call` e pela
  tool, troca a foto dela (`PUT /api/recipes/{slug}/image`) e anexa um
  arquivo (`POST /api/recipes/{slug}/assets`); depois a receita lida da API
  mostra a foto trocada e o anexo com o nome enviado. No fim apaga o que
  criou.
- **SPEC-006-37** — No mesmo teste, a tool com caminho fora da pasta
  autorizada é recusada e nenhuma requisição chega ao Mealie.
- **SPEC-006-38** — O log do CI não contém o token de teste do Mealie nem
  o conteúdo dos arquivos enviados.

### Compatibilidade

- **SPEC-006-39** — Operações sem upload mantêm os critérios das SPEC-001 a
  005, e os testes existentes passam, salvo os que conferem a recusa de
  multipart (SPEC-002-32, SPEC-004-16), ajustados ao novo comportamento.
  `text/json` e curingas (33 a 35) são a única outra mudança sem pedido.
  _Emenda (issue #80, 2026-12-30): urlencoded passa a ser enviado pela
  SPEC-017; na tool, o motivo da decisão 6 segue valendo para campo de senha
  (decisões 1 e 7 da SPEC-017). (Autorizado pelo Ian em 2026-12-30, issue
  #80.)_
- **SPEC-006-40** — Nenhuma dependência nova (o envio multipart usa o que
  já existe no projeto ou a biblioteca padrão).

## Fora de escopo

- `application/x-www-form-urlencoded` (Mealie `POST /api/auth/token`,
  Stripe inteiro): segue recusado (decisão 6).
  _Emenda (issue #80, 2026-12-30): urlencoded passa a ser enviado pela
  SPEC-017; na tool, o motivo da decisão 6 segue valendo para campo de senha
  (decisões 1 e 7 da SPEC-017). (Autorizado pelo Ian em 2026-12-30, issue
  #80.)_
- Download: resposta binária (imagem, zip) salva em arquivo. Segue como
  hoje, sujeita ao teto de 10 MiB.
- Conteúdo de arquivo inline na tool (texto ou base64) (decisão 1).
- Upload em partes, retomável ou com barra de progresso.
- `encoding` com headers por parte além do tipo de conteúdo, e
  `multipart/mixed` ou `multipart/related`.
- Validar o conteúdo do arquivo (formato da imagem, tamanho em pixels).
- Corpo base64 que a spec descreve só em texto (Jellyfin
  `UploadCustomSplashscreen` diz "base64" no resumo, mas declara binário):
  vai o arquivo como está; a pessoa converte antes.
- Mudar tetos e tempo por API registrada ou variável de ambiente.
- Swagger 2.0 `in: formData` (fatia 7); login pelo navegador (fatia 8).

## Decisões do dono

Decididas pelo Ian em 2026-12-08, todas como recomendado (opção A de
cada uma):

1. **Acesso a arquivos pela tool MCP (A).** Pasta autorizada ao iniciar o
   servidor (flag do `mcp`, repetível); sem ela, upload pela tool
   recusado; o caminho resolvido (links, `..`) precisa ficar dentro; raiz
   e pasta pessoal inteira recusadas. Descartadas: `roots` do cliente MCP
   (quem controla é o cliente do agente), qualquer caminho (exfiltração
   livre) e só conteúdo inline (gasta contexto; o agente precisaria ter
   os bytes).
2. **Teto de tamanho (a proposta).** CLI 100 MiB por chamada, mudável por
   flag; tool 20 MiB, fixo.
3. **Tempo do upload (A).** Com arquivo, o envio falha se ficar 30 s sem
   progresso; depois do envio, a resposta tem 30 s; teto total de 10 min.
4. **Operação que aceita JSON e multipart (A).** JSON por padrão;
   multipart só quando um campo de arquivo é informado.
   _Emenda (issue #117, 2026-12-30): não vale para operação `formData` do
   Swagger 2.0, que nunca sai JSON (SPEC-021-02, 03). (Autorizado pelo Ian em
   2026-12-30, issue #117.)_
5. **`text/json`, `*/*` e curingas (a proposta).** `text/json` é JSON;
   `*/*` e `application/*` decididos pelo schema (binário é arquivo, o
   resto JSON); `image/*` com tipo pela extensão ou por `-H` na CLI.
   _Emenda (issue #117, 2026-12-30): `*/*` e `application/*` decididos pelo
   schema não valem para o `consumes` de operação `formData` do Swagger 2.0,
   onde curinga conta como ausente (SPEC-021-19). (Autorizado pelo Ian em
   2026-12-30, issue #117.)_
6. **`application/x-www-form-urlencoded` (A).** Fora desta fatia: no
   Mealie só serve ao login com usuário e senha, e na tool a senha
   viraria entrada (iria ao histórico do agente).
   _Emenda (issue #80, 2026-12-30): urlencoded passa a ser enviado pela
   SPEC-017; na tool, o motivo desta decisão segue valendo para campo de senha
   (decisões 1 e 7 da SPEC-017). (Autorizado pelo Ian em 2026-12-30, issue
   #80.)_
7. **Redirect em upload (A).** Requisição com arquivo nunca segue
   redirect, nem na mesma origem: erro com o destino, e o arquivo não é
   enviado de novo.

## Notas de estado

Rascunho de 2026-12-08 (`produto`); aprovada pelo Ian no mesmo dia (ver
"Decisões do dono"). Lido: `CLAUDE.md`, `README.md`,
SPEC-002 (corpo não JSON, plano do `Body`), SPEC-005, o código de escolha
do media type JSON (`internal/spec`) por busca, e as specs de referência
(Mealie, Immich, NetBox, Jellyfin, Petstore 3, Stripe) por busca de media
type e de campo binário.

Na aprovação, esta spec emendou SPEC-002-32 e SPEC-004-16 (nota de emenda
em cada critério): as operações de upload deixam de ser recusadas por
formato; urlencoded e os demais formatos não JSON seguem recusados.

Não verificado:

- O texto do item "fatia 6" nas limitações (issue não lida, sem acesso ao
  GitHub): `text/json` e `*/*` vêm do pedido da sessão principal. Nas
  specs de referência, `text/json` só aparece no Jellyfin, sempre junto de
  `application/json`; `*/*` em corpo de pedido não aparece em nenhuma.
- Se o Mealie aceita qualquer extensão em `extension` e se a leitura da
  receita mostra a foto trocada de forma comparável (o Mealie converte a
  imagem); o e2e (36) precisa de sonda no plano.
- Se o Mealie ou o proxy de teste redirecionam algum upload (afeta a
  decisão 7).
- `encoding` declarado por parte nas specs de referência (não procurado).
- Upload de release do GitHub (`uploads.github.com`, corpo binário): spec do
  GitHub não estava no conjunto de referência.

**Implementação (2026-12-08, `implementador`, ramo `docs/spec-fatia-6`):
parcial.** D1 e D2 aprovadas pelo Ian (opção A): corpo em memória com
`--max-upload` de 1 a 1024 MiB; `--upload-dir` recusa a home e tudo acima,
`/proc`, `/sys`, `/dev` e pasta que contém a configuração do `gh`. T01
(sonda) feita antes; T02 a T10 com código e teste; nenhuma dependência
nova (`go.mod` e `go.sum` sem diff contra a `main`).

Exercitado por teste unitário (`go test ./...` e `go test -race ./...`,
chaveiro sempre pelo mock, servidores `httptest`, cliente MCP do SDK por
transporte em memória): 01 a 35 e 39 a 40; 37 só pelo contador
(`TestUploadTool`). Nas fixtures (`testdata/upload.yaml` 3.1 e
`testdata/upload-30.yaml` 3.0), mais a contagem das 10 operações
multipart feita localmente contra a spec nightly do Mealie (não
commitada).

Não exercitado:

- 36 a 38 no Mealie real: `e2e/upload_test.go` foi escrito e compilado,
  mas não rodou (sem Mealie nesta sessão); roda no job `e2e` do PR. 38
  depende também da leitura do log pelo `verificador`.
- Manual (T14): binário com `claude -p` real, FIFO, `-` pela entrada
  padrão no terminal, `--upload-dir ~`, `/` e `/proc` pelo binário.
- NetBox, Immich, Petstore e Jellyfin: só fixture.
- Hard link e ponto de montagem dentro da pasta autorizada (não
  detectados; documentado). Ctrl-C na CLI durante upload: padrão do Go,
  não observado.

**2026-12-08, manual (T14) feito; estado: implementada.** No Mealie `v3.32.0`
de teste passaram foto e anexo pelo comando gerado, `call`, entrada padrão e
cliente MCP real, as recusas (fora da pasta, sem `--upload-dir`, tetos) e o
`--dry-run`. Por `http` fora de loopback a variável de ambiente do token não é
enviada (regra da SPEC-003): ali é preciso `api login`. Não exercitado contra
API real: corpo de arquivo inteiro, redirect, tempos limite, Ctrl-C, bind
mount, as outras 8 operações multipart; Windows e macOS só compilados.
