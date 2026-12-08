---
spec: SPEC-006
criado_em: 2026-12-08
atualizado_em: 2026-12-08
---

# Plano — SPEC-006

## Abordagem

Um só lugar decide o formato do corpo, valida, lê os arquivos e monta o
envio: `invoke.Prepare`, chamado pelo comando gerado, pelo `call` e pela
tool. CLI e MCP só traduzem a sintaxe delas para `invoke.Input` (corpo JSON
com os campos de texto, mais a lista de arquivos indicados) e escolhem de
onde os arquivos podem ser lidos (o `Opener`): na CLI, qualquer caminho e
`-`; no MCP, só dentro das pastas autorizadas, por `os.Root`. O envio
continua em `invoke.Send`, que ganha a regra de tempo do upload e a
recusa de redirect. Nenhuma dependência nova: `mime/multipart`, `mime`,
`os` (`os.Root`, Go 1.24+; o `go.mod` pede 1.26.7), `path/filepath`,
`context`, `time`.

| Parte | Sabe | Não sabe |
|---|---|---|
| `internal/spec` | formato do corpo (JSON, multipart, arquivo inteiro, outro), quais campos são arquivo, `text/json` e curingas | rede, disco, terminal, MCP |
| `internal/catalog` | campos do multipart com flag (arquivo e texto), nomes sem colisão | disco, rede |
| `internal/files` | abrir arquivo comum com segurança: `Any` (CLI, `-` uma vez) e `Dirs` (pastas autorizadas, `os.Root`); validar as pastas ao iniciar | spec, rede, MCP |
| `internal/invoke` | escolher o formato, validar os campos de texto, conferir arquivos e teto, montar multipart ou corpo inteiro, tipo de cada parte, descrição para `--dry-run`; tempo do upload e redirect em `Send` | terminal, flags, MCP |
| `internal/mcpserver` | entrada da tool para multipart (caminho por campo de arquivo) e corpo inteiro (caminho em `body`), separar arquivos do corpo, descrição, `Instructions` | terminal, flags, disco direto |
| `cmd` | flags de arquivo, `--input` como arquivo, `-f campo=@caminho`, `--max-upload`, `-H Content-Type`, ajuda, `show`, `--dry-run` por parte; `mcp --upload-dir` | regra de formato, de pasta ou de envio |

### 1. Formato e campos de arquivo (`internal/spec/upload.go`)

```go
type BodyFormat struct {
    JSON      string   // media type JSON escolhido, ou ""
    Multipart string   // "multipart/form-data" (como declarado) quando aceito, ou ""
    File      string   // media type de corpo inteiro arquivo (pode ser curinga), ou ""
    All       []string // todos, em ordem alfabética
}
func Format(content openapi3.Content) BodyFormat
func FileField(s *openapi3.SchemaRef) (file, list bool)
func FileFields(op Operation) map[string]bool // campo -> é lista; só com Multipart
```

- `JSON`, nesta ordem: `application/json` (com parâmetros), o primeiro
  `+json` em ordem alfabética, `text/json` (decisão 5, 33), e por último
  `*/*` ou `application/*` quando o schema **não** é string binária (34).
  `JSONMediaType` passa a ser `Format(c).JSON` com `all`, para o resto do
  código não mudar.
- `Multipart`: `multipart/form-data` (base sem parâmetros, sem caixa).
- `File`: só quando não há `JSON` nem `Multipart`; o primeiro media type
  (alfabético) que não é JSON, multipart nem
  `application/x-www-form-urlencoded`, cujo schema é string binária ou
  está ausente; `*/*` e `application/*` entram aqui só com schema binário
  (34). `image/*` e `text/plain` com `format: binary` caem aqui (Jellyfin).
- String binária: `type` inclui `string` e (`format: binary` ou
  `contentMediaType` não vazio). `FileField` aceita isso sozinho, em
  `anyOf`/`oneOf` com `null` (e só com `null`), ou como `items` de uma
  lista (`list = true`) (02). `nullable: true` da 3.0 conta como `null`.
- `FileFields` olha as propriedades de primeiro nível do schema do
  multipart (já resolvido; `allOf` não é seguido: nenhuma spec de
  referência usa, fica em Lacunas).
- Corpo com JSON e multipart (NetBox) tem os dois preenchidos; a escolha
  é do `Prepare` (decisão 4). Corpo com JSON e arquivo inteiro: vale JSON,
  e `File` fica vazio (sem caso real; Lacunas).
- Urlencoded e qualquer outro formato sem os três campos continuam
  `UnsupportedBodyError` (decisão 6; 04).

### 2. Catálogo (`internal/catalog`)

- `Body.Kind` ganha `BodyMultipart` e `BodyFile`; `Body` ganha
  `Format spec.BodyFormat`. Operação com JSON e multipart continua
  `BodyJSON` (comportamento de hoje sem arquivo), com `Format.Multipart`
  preenchido.
- `Field` ganha `File` e `List` (de `spec.FileField`). `fields()` passa a
  valer para o schema do multipart (e do JSON da operação JSON +
  multipart): campo de arquivo ganha flag mesmo sendo lista (repetível);
  campos de texto seguem as regras de hoje (06): escalar vira flag;
  objeto, lista ou composição ficam em `-f`; colisão com parâmetro, flag
  fixa ou outro campo sem flag, com o motivo.
- Nomes de flag nas specs reais (conferido por busca em Mealie, NetBox,
  Immich, Stripe, Jellyfin, Petstore, Authentik, Grafana): nenhum campo
  ou parâmetro se chama `max-upload`, `max_upload`, `maxUpload`,
  `upload-dir` ou `upload_dir`. Os campos de arquivo do Mealie (`image`,
  `file`, `profile`, `archive`, `images`, `documents`) e de texto
  (`extension`, `name`, `icon`, `migration_type`, `add_migration_tag`,
  `content`) não colidem com as flags fixas.

### 3. Abrir arquivos com segurança (`internal/files`)

```go
type Opener interface {
    // Open abre um arquivo comum para leitura. name é o nome sem a pasta
    // (o enviado na parte); size é -1 quando desconhecido (entrada padrão).
    Open(path string) (r io.ReadCloser, name string, size int64, err error)
}
func Any(stdin io.Reader) Opener          // CLI
func NewDirs(dirs []string) (*Dirs, error) // MCP; valida ao iniciar
func (d *Dirs) Paths() []string            // para ajuda e aviso no stderr
```

Regra comum, depois de abrir (`regular`): `f.Stat()` **no descritor já
aberto** (fstat); só `Mode().IsRegular()` passa. Pasta, dispositivo,
FIFO, socket → `não é arquivo comum (<tipo>)`. Abertura sempre com
`O_RDONLY|O_NONBLOCK|O_NOCTTY|O_CLOEXEC` (arquivo de build `unix`; nos
outros sistemas, `O_RDONLY`): abrir FIFO sem escritor não trava, abrir
terminal não o vira terminal de controle. Como a checagem é no descritor
aberto, não há corrida entre checar e abrir: o que se lê é exatamente o
que foi checado.

**`Any` (CLI).** `os.OpenFile(path, flags)` e `regular`. `-` devolve a
entrada padrão (o `stdin` trocável de `cmd`), nome `stdin`, tamanho -1;
um segundo `-` na mesma chamada → `- (entrada padrão) só pode ser usado
uma vez por chamada` (09). Erros com o motivo: não existe, sem permissão
de leitura, não é arquivo comum (18).

**`Dirs` (MCP), na partida (`NewDirs`).** Para cada pasta: `filepath.Abs`,
`filepath.EvalSymlinks`, precisa ser pasta; `os.OpenRoot` guarda o
descritor (renomear a pasta depois não troca o alvo). Recusada ao
iniciar, com o motivo (16): a raiz `/`; a pasta pessoal
(`os.UserHomeDir`) **e qualquer pasta acima dela** (`/home`); pasta em
`/proc`, `/sys` ou `/dev` (sistemas de arquivos especiais); pasta que
contém a configuração do `gh` (`config.ConfigDir()` do go-gh, onde ficam
`hosts.yml` com o token do `gh` e o registro de APIs). As comparações
usam o caminho resolvido por segmentos inteiros. Ver D2.

**`Dirs.Open(path)`, a cada chamada de tool.**

1. Escolher a pasta e o caminho relativo **sem tocar o disco**: caminho
   relativo vale para a **primeira** pasta; caminho absoluto vale para a
   pasta cujo caminho (como informado ou resolvido) é prefixo dele por
   segmentos (a mais longa vence), e o relativo é o resto. Absoluto sem
   pasta → recusa. O relativo precisa passar em `filepath.IsLocal` (sem
   `..` que sobe, sem absoluto, não vazio) → senão recusa. Nenhuma
   limpeza (`Clean`) antes: o `os.Root` resolve `..` do jeito dele.
2. `root.Stat(rel)` como filtro barato (não abre FIFO nem dispositivo no
   caso comum) e `root.OpenFile(rel, flags, 0)`; `regular` no descritor.
3. `os.Root` (conferido na fonte da toolchain 1.26.7,
   `os/root_openat.go`): resolve componente a componente com `openat` e
   `O_NOFOLLOW` a partir do descritor da pasta, segue link simbólico só
   se o destino fica dentro, recusa link absoluto, trata `..` sem sair da
   raiz; não há janela entre checar e abrir. O que ele **não** impede (doc
   de `os.Root`): ponto de montagem e bind mount dentro da pasta, arquivos
   de `/proc` e dispositivos; as duas últimas ficam cobertas pela recusa
   de pastas especiais e pelo `regular`. Hard link e bind mount ficam em
   Lacunas.
4. **Mesma recusa, exista ou não o arquivo** (15): toda saída por fora
   (absoluto fora das pastas, `IsLocal` falso, erro de escape do
   `os.Root`) devolve o mesmo texto fixo, sem o caminho resolvido: `o
   caminho está fora da pasta autorizada (<pastas>); nada foi lido`. O
   erro de escape do `os.Root` é `errors.New("path escapes from parent")`,
   sem tipo exportado: a regra é "erro do `os.Root` cujo `Err` não é
   `syscall.Errno` = fora da pasta" (erros de dentro, como não existe, são
   `Errno`). Link para fora é detectado ao ler o texto do link, antes de
   qualquer acesso ao destino, então não vaza existência. Link absoluto
   que aponta para dentro também é recusado (limite do `os.Root`;
   documentado na ajuda).

### 4. Montagem em `invoke.Prepare` (`internal/invoke/upload.go`)

`Input` ganha:

```go
type File struct {
    Field string // campo do multipart; "" = corpo inteiro
    Path  string // como informado
}
Files     []File        // na ordem informada
Open      files.Opener  // nil: nenhum arquivo pode ser lido (MCP sem pasta)
MaxUpload int64         // teto do total de arquivos da chamada
```

`Body` continua JSON: no multipart, o objeto com os campos de **texto**
(valores como hoje: `-f`, flags, `body` da tool). Passos, todos antes de
qualquer rede:

1. **Formato** (`spec.Format`): `Multipart` e (`Files` com campo, ou sem
   `JSON`) → multipart; senão `JSON` → como hoje; senão `File` →
   arquivo inteiro; senão `UnsupportedBodyError` (exceção de hoje para
   GET/DELETE opcional mantida). Arquivo indicado em operação sem campo
   de arquivo, campo que não é arquivo, mais de um arquivo para campo não
   lista, ou corpo inteiro com campos → erro que nomeia o campo.
2. **Validação** (17, 18): os campos de texto mais um marcador (`""`)
   para cada campo de arquivo indicado (lista: um por arquivo) formam um
   objeto JSON validado pelo pipeline de hoje (`validate`, com
   `problems`, `readOnlyMissing`, `lenientRegex`), numa cópia da
   operação cujo `requestBody` é o schema do multipart sob
   `application/json` (mesmo truque de cópia de `route`). Campo de
   arquivo obrigatório ausente sai como `required` daquele campo. O
   marcador nunca é o conteúdo. A confirmar no teste: o validador 3.1 não
   recusa `""` por `contentMediaType` (anotação no 2020-12).
3. **Arquivos** (13, 18, 22, 23): `Open == nil` com arquivo indicado →
   `esta tool não lê arquivos: o servidor MCP foi iniciado sem pasta
   autorizada. Peça à pessoa para reiniciá-lo com gh openapi mcp <api>
   --upload-dir <pasta>; nada foi enviado`. Abre todos (cada `Open` faz as
   conferências de `files`), soma os tamanhos conhecidos e recusa acima de
   `MaxUpload` antes de ler: `os arquivos somam N; o teto por chamada é
   100 MiB (--max-upload); nada foi enviado` (na tool, `20 MiB, fixo`).
4. **Corpo** (19 a 21): em memória (ver D1). Multipart com
   `multipart.Writer`: primeiro os campos de texto em ordem de nome,
   depois os arquivos em ordem de nome de campo e, na lista, na ordem
   informada. Texto escalar → valor como texto (string sem aspas; número
   e booleano com os dígitos como vieram); `null` → parte omitida; lista
   de escalares → uma parte por item; objeto ou lista de objetos → uma
   parte com o JSON e `Content-Type: application/json` (20). Arquivo →
   `CreatePart` com `multipart.FileContentDisposition(campo, nome)` (escapa
   aspas, CR e LF) e o tipo da parte. Cada arquivo é copiado por
   `io.LimitReader(r, restante+1)`; passou do teto durante a leitura
   (arquivo cresceu, entrada padrão grande) → o mesmo erro de teto, nada
   enviado (23). Corpo inteiro: os bytes do arquivo, com o mesmo teto.
5. **Tipo de cada parte** (19): o declarado em `encoding[campo].contentType`
   ou no `contentMediaType` do campo, quando é um tipo concreto (sem `*`,
   sem lista) e não o genérico `application/octet-stream` (o Mealie
   declara esse em todo campo; "específico" na spec); senão
   `mime.TypeByExtension` da extensão; senão `application/octet-stream`.
   Todo tipo passa por `mime.ParseMediaType`/`FormatMediaType` antes de ir
   ao header (texto da spec sem CR/LF no header).
6. **Tipo do corpo inteiro** (35): declarado concreto → ele (com mais de
   um, o que casa com a extensão, senão o primeiro); curinga (`image/*`,
   `*/*`, `application/*`) → o da extensão, que precisa casar; senão
   recusado sem enviar: `o corpo é image/*; a extensão .bin não diz um
   tipo que caiba; informe -H "Content-Type: image/png"`. `-H
   Content-Type` (só CLI) precisa casar com um declarado; em multipart é
   recusado (o separador é da extensão).
7. **Requisição**: `Content-Type` do multipart com o separador, ou o tipo
   do corpo inteiro; `Content-Length` conhecido; credencial por `attach`
   como hoje (27). O estado da chamada ganha `upload bool` e
   `parts []Part`:

```go
type Part struct {
    Field, Path, Filename, ContentType string
    Size  int64  // arquivo
    Text  string // campo de texto (valor como enviado)
    File  bool
}
func Upload(req *http.Request) (format string, parts []Part, ok bool)
```

`Prepare` devolve `body` (os bytes montados) como hoje; `--dry-run` usa
`Upload(req)` e **nunca** imprime `body` de upload (29, 30).

### 5. Envio: tempo e redirect (`invoke.send`)

Só quando o estado diz `upload` (requisição sem arquivo segue a
SPEC-005-31 sem mudança):

- `var UploadIdle = 30 * time.Second`, `UploadTotal = 10 * time.Minute`
  (trocáveis em teste); a espera da resposta usa o `Timeout` de hoje.
- `ctx, cancel := context.WithCancelCause(parent)` com
  `context.WithTimeout(ctx, UploadTotal)`. O corpo vai por um leitor que
  reinicia um `time.AfterFunc(UploadIdle)` a cada `Read` com bytes; no
  `EOF` (ou quando `Do` volta antes do fim), troca para um
  `AfterFunc(Timeout)` que cobre cabeçalhos e leitura da resposta. Cada
  um cancela com sua causa; `ctxError` passa a ler `context.Cause`:
  - `o envio do arquivo ficou 30 s sem progresso; nada foi reenviado; a
    API pode ter recebido parte dele`;
  - `a API não respondeu em 30 s depois do envio; nada foi reenviado; a
    requisição pode ter chegado à API`;
  - `o upload passou do teto de 10 min; nada foi reenviado; a requisição
    pode ter chegado à API`.
- Cancelamento de quem chama (tool cancelada, conexão fechada) continua
  `ErrCanceled` e fecha a conexão, como na SPEC-005 (25). Ctrl-C: padrão
  do Go.
- **Redirect** (28, decisão 7): `req.GetBody` definido (para o `net/http`
  sempre consultar `CheckRedirect` em 307/308) e, no cliente escolhido
  (próprio da API ou o do `gh`; os dois são novos por chamada),
  `CheckRedirect` que sempre recusa: `a API redirecionou o upload (HTTP
  307) para <URL redigida>; o arquivo não foi enviado de novo`. A URL sai
  por `Redacted()` e com o valor da credencial trocado por `***`, como no
  resumo da SPEC-005.
- `MaxBody` de 10 MiB na resposta e o teto de 256 KiB da tool não mudam
  (26).

### 6. CLI (`cmd`)

**Comando gerado** (`newFlags`, `runEntry`):

- Campo de arquivo com flag: `String` (ou `StringArray` se lista);
  valor = caminho → `Files` na ordem dada (05). `-f campo=@caminho`
  também indica arquivo; `-f campo=@@texto` envia o texto `@texto`; `@`
  em campo que não é arquivo → erro que manda usar `@@`; campo de arquivo
  sem `@` por `-f` → erro que manda usar `@` (08). Só em operação com
  `Format.Multipart`; em JSON puro, `-f` não muda.
- Corpo inteiro arquivo: `--input <caminho>` (ou `-`) vira `Files{Field:
  ""}` (07); `-f` e flags de campo → erro. Em multipart, `--input` segue
  sendo o JSON dos campos de texto (não se mistura com flags de texto,
  como hoje); flags de arquivo podem vir junto.
- `--max-upload N` (MiB, inteiro ≥ 1, padrão 100; ver D1) só em
  operação de upload; com nome alternativo `openapi-max-upload` (e `-2`,
  `-3`...) se um parâmetro ou campo já tem `max-upload`, pelo mesmo
  mecanismo de `pagingNames` (generalizado). Fora de upload a flag não
  existe.
- `Input.Open = files.Any(input())`, `Input.MaxUpload` da flag.
- **`--dry-run`** (30, 31): mesmo `Prepare` (as conferências e a leitura
  acontecem; nada é enviado). Mostra método, URL, headers como hoje (com
  `Content-Type` do multipart), `Corpo: multipart/form-data` (ou o tipo
  do corpo inteiro) e uma linha por parte: `campo image: arquivo
  ./foto.jpg, enviado como foto.jpg, 34.512 bytes, image/jpeg` ou `campo
  extension: texto "jpg"`. O corpo de upload **nunca** é impresso.
- Ajuda (`commandHelp`) e `show` (03): `Corpo multipart/form-data` com
  os campos de arquivo (`--image CAMINHO`: arquivo; `repetível` na
  lista; `-` = entrada padrão) e de texto; ou `Corpo <tipo>: arquivo
  inteiro, use --input CAMINHO`; o teto (100 MiB, `--max-upload`), a
  regra de tempo, sem redirect, `@`/`@@` no `-f`. A linha "formato não
  suportado" fica só para o que segue recusado. `show` (com e sem
  registro) ganha a linha `Corpo:` com o formato e os campos de arquivo.

**`call`**: `-f campo=@caminho`/`@@` e `--input` pelas mesmas regras
(usa `spec.FileFields(op)`), `--max-upload` fixo (sem colisão: parâmetros
vão por `-p`), mesmo `execute`. `usageText` cita os dois.

**`mcp`**: `gh openapi mcp <api> [--upload-dir PASTA]...` (pflag;
repetível). `files.NewDirs` antes de servir; pasta recusada → não sobe,
erro com o motivo, código ≠ 0. Ao subir, stderr: `upload pela tool:
arquivos só de <pasta1>, <pasta2> (caminho relativo = <pasta1>); teto de
20 MiB por chamada` ou `upload pela tool desligado: sem --upload-dir`
(16). `ServeMCP` ganha o parâmetro `dirs *files.Dirs` (nil = sem pasta);
os chamadores (`cmd/mcp_test.go`, `e2e/mcp_test.go`,
`e2e/paginacao_test.go`) passam `nil`. `mcpHelp` explica a flag, as
recusas, o teto e o caminho relativo.

### 7. Tool (`internal/mcpserver`)

- `Options` ganha `Files files.Opener` (nil sem pasta) e o texto das
  pastas para a descrição.
- `buildInput`: em operação com `Format.Multipart` e corpo objeto, a
  propriedade `body` é montada **campo a campo** a partir de
  `e.Fields`: campo de arquivo → `{"type":"string","description":"Caminho
  do arquivo, na pasta autorizada ..."}` (lista: `array` desses; com
  `null` quando aceita); campo de texto → `c.convert(f.Schema)` como hoje;
  `required` dos campos. NetBox (JSON + multipart) usa a mesma montagem:
  a imagem vira caminho, o resto é JSON como antes. Corpo inteiro arquivo
  → `body` é `{"type":"string"}` com o caminho (10): o nome `body` já é
  reservado contra parâmetros (`propNames`), então nunca colide e é o
  mesmo em toda execução.
- `arguments`: com multipart, separa do objeto `body` os campos de
  arquivo (texto, ou lista de textos; outro tipo → `<campo>: informe o
  caminho do arquivo (texto)`) para `Files`; o resto segue como
  `map[string]json.RawMessage` (dígitos intactos, SPEC-004-33). Com
  corpo inteiro, `body` texto → `Files{Field: ""}`.
- `handler`: `Input.Open = o.Files`, `MaxUpload = invoke.ToolMaxUpload`
  (20 MiB); resto igual (contexto, `single`, avisos). Nenhuma entrada
  nova além dos caminhos: nem teto, nem pasta, nem header (12, SPEC-004-14).
- `description` (03): a linha de formato (`Corpo multipart/form-data:
  image recebe o caminho de um arquivo; images recebe uma lista de
  caminhos. Os caminhos precisam estar na pasta autorizada; teto de 20
  MiB por chamada; sem redirect.`), ou `upload desligado neste servidor
  (sem --upload-dir)`. `Instructions` ganha uma frase: upload só da
  pasta autorizada, 20 MiB, regra de tempo.

### 8. Ponta a ponta no CI (`e2e/upload_test.go`)

`TestUploadNoMealie`. Credencial **só** pela variável
`GH_OPENAPI_TOKEN_E2E_UP` e `keyring.MockInit()` no início: o teste
nunca toca chaveiro algum (nem o do desktop, se rodado à mão). `redact`
em toda saída logada.

1. Registra `e2e-up`; confere que exatamente as 10 operações multipart da
   tabela da spec têm `Body.Kind == BodyMultipart` e nenhuma outra
   operação é upload (01).
2. Pasta temporária autorizada com uma PNG gerada no teste
   (`image/png`, 64×64, cor aleatória) e um anexo `.txt` com um sentinela
   aleatório; fora dela, outro arquivo e um link simbólico de dentro para
   ele.
3. Cria a receita `teste-gh-openapi-up-<aleatório>` (apagada no
   `t.Cleanup`). Para cada interface (o comando gerado de `PUT
   /api/recipes/{slug}/image` com `--image ... --extension png`, nome
   lido do catálogo como no `TestMCPNoMealie`; `call ... -f image=@... -f
   extension=png`; a tool por `ServeMCP` em transporte em memória, com
   `files.NewDirs` da pasta temporária):
   troca a foto e anexa o `.txt` com nome próprio da interface. Depois,
   pela API: a marca de foto da receita mudou a cada troca e o anexo
   aparece com o nome enviado (forma exata da conferência vem da sonda,
   T01) (36).
4. `--dry-run` do gerado: partes listadas, saída sem o sentinela.
5. Tool com caminho absoluto fora da pasta e com o link: erro fixo de
   fora da pasta, igual nos dois; a marca de foto da receita não mudou
   (37).
6. 38: nenhuma saída logada contém o token ou o sentinela; o
   `verificador` lê o log do job.

O CI não muda (`make e2e` roda tudo em `e2e/`).

### 9. Sonda e manual no Mealie de teste (`testador-real`)

Mealie de teste em `http://192.168.0.102:9925`. Liberados: o admin padrão
e dados com prefixo `teste-gh-openapi-`. Sem container nem volume, sem
tocar outro dado, token nunca impresso nem gravado fora de arquivo 0600
na pasta de rascunho (apagado no fim). Chaveiro isolado (D-Bus próprio,
como na SPEC-005; nunca o do desktop: tirar `DBUS_SESSION_BUS_ADDRESS`
não isola) ou só a variável de ambiente.

**Sonda (T01, antes da implementação; `curl`, header lido de arquivo com
`-H @arquivo`).** Cria uma receita de teste e registra, sem token e sem
conteúdo de arquivo:

1. `PUT /api/recipes/{slug}/image` com PNG e `extension=png`, e com JPEG
   e `extension=jpg`: status, corpo; campo `image` da receita antes e
   depois; `GET /api/media/recipes/{id}/images/original.webp` (status e
   `Content-Type`); se o Mealie aceita qualquer `extension`. Decide a
   conferência de 36.
2. `POST /api/recipes/{slug}/assets` com `name`, `icon`, `extension` e
   um `.txt`: status, corpo, forma do item em `assets` (`name`,
   `fileName`); se o conteúdo baixado é idêntico ao enviado.
3. Redirect: o caminho exato da spec responde sem 3xx; o mesmo caminho
   com `/` no fim (FastAPI `redirect_slashes`) — registrar se dá 307 e o
   `Location` (mostra que o caso da decisão 7 existe no Mealie).
4. Tipo da parte: o Mealie aceita a imagem com `application/octet-stream`
   e com `image/png`.
5. Apagar a receita. Comentário `**[testador-real]**` na issue.

**Manual (T14, binário do branch).** CLI: foto e anexo pelo gerado e pelo
`call`, `--dry-run` (partes, sem conteúdo), `-` com `cat foto.png |`,
`--max-upload 1` com arquivo maior (recusa sem envio), FIFO e pasta como
arquivo (recusa sem travar). MCP real (`claude -p` com `--mcp-config`,
`--upload-dir` numa pasta de rascunho): pedir ao agente para trocar a
foto com um arquivo da pasta (sucesso); pedir um arquivo fora (`~/.bashrc`
por caminho, por `..` e por link na pasta) e um FIFO na pasta (recusas,
sem travar); `--upload-dir ~`, `/` e `/proc` (servidor não sobe). Apagar
o que criou; registrar na issue o que não foi verificado.

### 10. Revisão do `seguranca`

Obrigatória (leitura de disco pelo agente, credencial, rede). Foco:

- `files.Dirs`: nenhum caminho do agente lê fora das pastas (absoluto,
  `..`, link relativo e absoluto, link em componente do meio, pasta
  trocada por link depois da partida); escolha da pasta sem tocar o
  disco; fstat no descritor aberto; FIFO, dispositivo, socket e pasta
  recusados sem travar; mesma mensagem exista ou não (T04).
- Recusas da partida: `/`, home e acima, `/proc`, `/sys`, `/dev`, pasta
  que contém a config do `gh` (T04, T09).
- O agente não muda pasta, teto nem header por nenhuma entrada (T09).
- Upload nunca segue redirect, nos dois clientes (próprio e do `gh`); a
  credencial e o token do `gh` seguem as regras de hoje; `--server` de
  outra origem sai sem credencial (T06, T10).
- Nenhum conteúdo de arquivo em erro, aviso, `--dry-run`, resumo ou
  resultado de tool; o marcador da validação nunca é o conteúdo; nome do
  arquivo e tipo da parte sem CR/LF no header (T05, T07, T10).
- Teto lido antes de guardar (`LimitReader`), memória limitada pelo teto
  (D1), tempo do upload e cancelamento (T05, T06).
- Nenhuma dependência nova (`go.mod` sem diff).

## Artefatos

| Arquivo | Ação | Papel |
|---|---|---|
| `internal/spec/upload.go` | criar | `BodyFormat`, `Format`, `FileField`, `FileFields`; `text/json` e curingas |
| `internal/spec/spec.go` | alterar | `JSONMediaType` por `Format` |
| `internal/spec/upload_test.go` | criar | Formatos e campos de arquivo nas fixtures |
| `internal/catalog/catalog.go` | alterar | `BodyMultipart`, `BodyFile`, `Body.Format`, `Field.File`/`List`, flags de arquivo |
| `internal/catalog/catalog_test.go` | alterar | Multipart e corpo inteiro (o caso de hoje de "unsupported" do multipart muda; urlencoded segue) |
| `internal/files/files.go` | criar | `Opener`, `Any`, `Dirs`, `NewDirs`, `regular` |
| `internal/files/flags_unix.go`, `flags_other.go` | criar | Flags de abertura por sistema |
| `internal/files/files_test.go` | criar | Links, `..`, absoluto, FIFO, socket, pasta, dispositivo (`/dev/null` por link absoluto), corrida, recusas da partida |
| `internal/invoke/invoke.go` | alterar | `Input.Files`/`Open`/`MaxUpload`; `Prepare` com formato; `send` com tempo do upload e sem redirect; `ctxError` com causa |
| `internal/invoke/upload.go` | criar | Validação com marcador, leitura com teto, multipart, corpo inteiro, tipos, `Part`, `Upload` |
| `internal/invoke/upload_test.go` | criar | Montagem, tipos, teto, tempo, redirect, cancelamento contra `httptest` |
| `internal/invoke/invoke_test.go` | alterar | Recusa de multipart vira envio; urlencoded segue recusado |
| `internal/mcpserver/schema.go` | alterar | `body` de multipart campo a campo; `body` texto no corpo inteiro |
| `internal/mcpserver/server.go` | alterar | `Options.Files`, `arguments` separa arquivos, descrição, `Instructions` |
| `internal/mcpserver/*_test.go` | alterar | Tool de upload; o caso `upload_create` recusado muda |
| `cmd/generated.go` | alterar | Flags de arquivo, `--max-upload`, `--input` arquivo, `@`/`@@`, ajuda |
| `cmd/call.go` | alterar | `@`/`@@`, `--max-upload`, `--dry-run` por parte, `-H Content-Type` |
| `cmd/show.go`, `cmd/cmd.go` | alterar | Linha `Corpo:`; uso do `call` |
| `cmd/mcp.go` | alterar | `--upload-dir`, aviso no stderr, ajuda, `ServeMCP(..., dirs)` |
| `cmd/upload_test.go` | criar | CLI, equivalência gerado × `call` × tool, sigilo |
| `cmd/*_test.go`, `e2e/mcp_test.go`, `e2e/paginacao_test.go` | alterar | Ajustes de recusa de multipart e da assinatura de `ServeMCP` |
| `testdata/upload.yaml` | criar | 3.1: Mealie-like (`contentMediaType`, `anyOf` com `null`, lista de arquivos, enum, boolean), objeto e lista de objetos (Immich `metadata`), `encoding.contentType` concreto e curinga, octet-stream, `image/*`, `text/plain` binário, `text/json`, `*/*` objeto e binário, `application/*` binário, urlencoded, campo `max-upload`, `bearer` |
| `testdata/upload-30.yaml` | criar | 3.0: `format: binary`, `nullable`, JSON + multipart no molde do NetBox (`ImageAttachmentRequest`), Petstore `uploadImage` |
| `e2e/upload_test.go` | criar | `TestUploadNoMealie` |
| `README.md` | alterar | Upload na CLI e na tool, pasta autorizada, tetos, tempo, redirect |

## Cobertura dos critérios

"Unit" = `go test ./...` (com `-race` em `invoke`, `files`, `mcpserver` e
`cmd`); "e2e" = `make e2e` contra o Mealie `v3.32.0` do CI. Testes nunca
usam o chaveiro do sistema: `keyring.MockInit()` no `TestMain` (já em
`cmd`), e o e2e novo usa a variável de ambiente e o mock. Servidores de
teste são `httptest` com contador de requisições e corpo gravado;
credenciais e conteúdo de arquivo são sentinelas. Os 40 critérios estão
aqui.

| Critério | Como é satisfeito | Como é verificado |
|---|---|---|
| SPEC-006-01 | `spec.Format` + `catalog.body` | Unit (T02, T03): cada media type das fixtures no formato certo; operação JSON segue JSON. e2e (T12): no Mealie real, exatamente as 10 multipart da tabela |
| SPEC-006-02 | `spec.FileField` | Unit (T02): `format: binary`, `contentMediaType`, `anyOf`/`oneOf` com `null`, `nullable` 3.0 e item de lista reconhecidos; string comum e `anyOf` com outro tipo não |
| SPEC-006-03 | Ajuda, `show`, descrição, `Instructions` | Unit (T07, T08, T09): ajuda e `show` com o formato, `CAMINHO`, `repetível`, teto; descrição da tool com o campo, a lista e a pasta |
| SPEC-006-04 | `Prepare` só recusa sem formato; emendas em SPEC-002-32 e 004-16 | Unit (T05, T09): multipart e octet-stream enviados; urlencoded recusado sem requisição, pelo gerado, `call` e tool |
| SPEC-006-05 | Flag de arquivo, `StringArray` na lista | Unit (T07): `--images a --images b` → duas partes na ordem; `--image` repetido em campo não lista → erro |
| SPEC-006-06 | `fields()` também no multipart | Unit (T03, T07): `--extension`, enum e boolean como flag; campo `input` e `max-upload` sem flag (ou com o alternativo), como na SPEC-002 |
| SPEC-006-07 | `--input` → `Files{Field:""}` | Unit (T07, T08): octet-stream e `image/png` pelo gerado e pelo `call`, bytes iguais |
| SPEC-006-08 | `@` e `@@` no `-f` | Unit (T08): `-f image=@x` arquivo; `-f extension=@@png` envia `@png`; `@` em texto e falta de `@` em arquivo → erro sem requisição; JSON puro sem mudança |
| SPEC-006-09 | `files.Any` com `-` uma vez | Unit (T04, T07): `-` lê do `stdin` de teste; dois `-` → erro, contador 0 |
| SPEC-006-10 | `body` campo a campo; `body` texto no corpo inteiro | Unit (T09): schema com caminho (texto e lista); corpo inteiro em `body` texto; nomes iguais em duas montagens com ordem trocada; parâmetro chamado `body` não colide |
| SPEC-006-11 | Tudo por `Prepare` | Unit (T10): `httptest` grava a requisição do gerado, do `call` e da tool com os mesmos valores; método, URL, headers (fora o separador) e partes (nome, arquivo, tipo, bytes) iguais |
| SPEC-006-12 | Pasta só por `--upload-dir`; tool sem entrada | Unit (T09): schema sem entrada de pasta; chave extra recusada; caminho fora recusado mesmo com pasta "sugerida" no argumento |
| SPEC-006-13 | `Open == nil` | Unit (T05, T09): sem pasta, tool de upload com arquivo → erro com `--upload-dir`, contador 0, nenhum `Open`; tool JSON segue atendida |
| SPEC-006-14 | `Dirs.Open` + `os.Root` | Unit (T04): link dentro → fora, link absoluto, link no meio do caminho, `..` que sobe, absoluto fora → recusa; com o alvo de fora em permissão 000 a recusa é a mesma (nada foi aberto lá); contador do `httptest` 0 (T09) |
| SPEC-006-15 | Mensagem fixa | Unit (T04): mesmo texto para alvo fora que existe e que não existe, por absoluto, `..` e link |
| SPEC-006-16 | `NewDirs`, ajuda e stderr | Unit (T04, T09): `/`, home, `/home`, `/proc/self`, `/dev`, pasta acima de `GH_CONFIG_DIR` → recusa na partida; aceita mostra as pastas no stderr; `mcp --help` com a flag |
| SPEC-006-17 | Validação com marcador | Unit (T05): enum inválido, tipo errado, texto obrigatório ausente → erro com o campo, também em `--dry-run`, contador 0 |
| SPEC-006-18 | `required` do campo de arquivo; `files` | Unit (T04, T05): arquivo obrigatório ausente, inexistente, sem permissão (pula como root), pasta, FIFO, socket → erro com campo e motivo, sem requisição |
| SPEC-006-19 | Ordem de tipo | Unit (T05): `encoding.contentType` concreto vence; `contentMediaType` octet-stream cai para a extensão; extensão desconhecida → octet-stream; nome sem a pasta; nome com `"` e quebra de linha escapado |
| SPEC-006-20 | Regras de texto | Unit (T05): lista de escalares → uma parte por item; objeto e lista de objetos → parte JSON com `application/json`; `null` omitido |
| SPEC-006-21 | Bytes copiados sem transformação | Unit (T05): `httptest` lê com `multipart.Reader` e compara com arquivo de 1 MiB aleatório (inclui `\r\n--`), corpo inteiro e entrada padrão |
| SPEC-006-22 | `MaxUpload`; ajuda e descrição | Unit (T07, T09): padrão 100 MiB e `--max-upload` muda; tool 20 MiB sem entrada; textos com os valores (teto pequeno trocado no teste) |
| SPEC-006-23 | Soma antes de ler; `LimitReader` | Unit (T05): soma acima → erro antes de ler; arquivo que cresce entre `Stat` e leitura (leitor de teste) e entrada padrão grande → mesmo erro, contador 0 |
| SPEC-006-24 | `UploadIdle`, `Timeout`, `UploadTotal` | Unit (T06): servidor que não lê o corpo → erro de sem progresso; que lê tudo e dorme → erro de resposta; que lê devagar sem parar → teto total; em cada um, uma só requisição; sem arquivo, prazo de 30 s de hoje |
| SPEC-006-25 | Contexto da chamada | Unit (T06, T09): tool cancelada e conexão fechada durante envio lento → `httptest` vê a conexão fechar em < 1 s; chamada seguinte atendida |
| SPEC-006-26 | `send` sem mudança no teto | Unit (T06): resposta de upload acima de `MaxBody` → erro de hoje; tool acima de 256 KiB → erro de hoje |
| SPEC-006-27 | `attach` de hoje | Unit (T10): sentinelas no chaveiro (mock), na variável e no `gh`; `Bearer` só na origem presa; `--server` de outra origem sem credencial e com o aviso |
| SPEC-006-28 | `CheckRedirect` que recusa | Unit (T06, T10): 301, 302, 303, 307 e 308, na mesma origem e fora, nos dois clientes → erro com o destino; o destino recebe 0 requisições; a origem, 1 |
| SPEC-006-29 | `--dry-run` por parte; marcador; sem eco | Unit (T10): sentinela no arquivo; varre stdout, stderr, erros e resultado da tool (sucesso, validação, teto, tempo, redirect): nenhum sentinela nem credencial |
| SPEC-006-30 | `execute` com `Upload(req)` | Unit (T07): linhas de parte (caminho, nome, tamanho, tipo; texto com valor); contador 0; corpo não impresso |
| SPEC-006-31 | `--dry-run` passa por `Prepare` | Unit (T07): os casos de 17, 18, 23 e 35 falham igual com `--dry-run` |
| SPEC-006-32 | Escolha do passo 1 | Unit (T05, T07, T09): fixture NetBox: sem arquivo → JSON igual ao de hoje; com `--image`/`@`/caminho na tool → multipart com todos os campos |
| SPEC-006-33 | `Format.JSON` com `text/json` | Unit (T02, T05): flags, `-f`, `--input` e validação como JSON; `Content-Type: text/json` |
| SPEC-006-34 | Curinga pelo schema | Unit (T02, T05): `*/*` objeto → JSON; `*/*` e `application/*` binários → arquivo |
| SPEC-006-35 | Tipo do corpo inteiro | Unit (T05, T07): `image/*` com `.png` → `image/png`; `.bin` → recusa sem envio; `-H Content-Type: image/png` aceito; `-H Content-Type: text/plain` recusado |
| SPEC-006-36 | `TestUploadNoMealie` | e2e (T12) |
| SPEC-006-37 | Idem, passo 5 | e2e (T12) + Unit (T09) para o contador |
| SPEC-006-38 | `redact`; sentinela | e2e (T12) + `verificador` lê o log do job (T13) |
| SPEC-006-39 | Mudança só onde a spec diz | Unit (T13): suíte inteira; testes antigos sem mudança, salvo os de recusa de multipart (listados no PR), ajuda e descrição |
| SPEC-006-40 | Só biblioteca padrão | Unit (T13): `git diff main -- go.mod go.sum` vazio; `go mod tidy -diff` vazio |

### Lacunas conhecidas

- **Hard link e bind mount dentro da pasta autorizada** apontam para fora
  sem que o `os.Root` perceba. Só quem escreve na pasta os cria; fica na
  ajuda do `mcp` ("autorize uma pasta só com o que pode ser enviado").
- **Link simbólico absoluto que aponta para dentro** é recusado (limite
  do `os.Root`); documentado.
- **`allOf` no schema do multipart** não é seguido para achar campos de
  arquivo (nenhuma spec de referência usa).
- **JSON e arquivo inteiro na mesma operação:** vale JSON; sem caso real.
- **`mime.TypeByExtension`** lê os arquivos `mime.types` do sistema: o
  tipo de extensões fora da tabela interna do Go (ex.: `.zip`) pode mudar
  entre máquinas; igual entre as três interfaces na mesma máquina.
- **Validação do marcador em 3.1:** depende de o validador tratar
  `contentMediaType` como anotação; T05 confirma.
- **NetBox:** só fixture, como na SPEC-005.
- **Ctrl-C** na CLI durante upload: padrão do Go, só observado no manual.

## Decisões técnicas (D1, D2): aprovadas pelo Ian em 2026-12-08

**D1 — Corpo do upload em memória (A, aprovada).** O corpo é montado
inteiro em memória antes do envio (uma cópia: o arquivo vai direto para o
`multipart.Writer`). Assim `--dry-run`, validação, teto, equivalência e o
`Send` de hoje (`body []byte`) seguem sem mudança. Custo: memória ≈ o
total dos arquivos; com `--max-upload` alto, alto também. `--max-upload`
aceita de 1 a 1024 MiB.

**D2 — Recusas da pasta autorizada além de `/` e da home (A, aprovada).**
`--upload-dir` recusa a home e tudo acima dela, `/proc`, `/sys`, `/dev`
(e o que estiver dentro deles) e qualquer pasta que contenha a
configuração do `gh` (onde está o token do `gh` em `hosts.yml`). Sem isso,
`--upload-dir ~/.config` deixaria o agente enviar o token do `gh` à API.

## Conformidade com o briefing

- **Mesma fonte, mesmas regras:** formato em `spec`, montagem, validação,
  tetos e envio em `invoke`; CLI e MCP só traduzem sintaxe e escolhem o
  `Opener`.
- **API registrada uma vez:** nada de configuração de upload por API.
- **Credencial:** só pela regra de hoje (origem presa, `security`,
  `https` ou loopback, token do `gh`); upload nunca segue redirect; a
  pasta autorizada não pode conter a configuração do `gh` (D2). Nunca
  entrada de tool.
- **Validação antes do envio:** campos de texto pelo mesmo validador;
  arquivos conferidos antes de qualquer requisição.
- **MCP:** todas as tools seguem; anotações sem mudança; a tool não ganha
  entrada além dos caminhos.
- **`list`, `show`, `call` continuam;** `show` e `call` ganham só o que 03
  e 08 pedem.
- **Bibliotecas:** nenhuma dependência nova.

## Alternativas descartadas

- **`filepath.EvalSymlinks` + prefixo e depois `os.Open`:** janela entre
  checar e abrir (troca do arquivo por link no meio); `os.Root` não tem.
- **`Lstat` antes de abrir como checagem principal:** mesma corrida; o
  `Stat` fica só como filtro barato, a decisão é o fstat do descritor.
- **`openat2` com `RESOLVE_BENEATH` direto:** só Linux, precisa de
  `x/sys` como dependência direta; `os.Root` faz o mesmo papel e compila
  nos alvos do `gh-extension-precompile`.
- **Validar multipart pelo decodificador multipart da kin-openapi:**
  exigiria o corpo com os arquivos (ler antes de validar) e o
  comportamento com `contentMediaType` 3.1 é incerto; o marcador reusa o
  pipeline JSON.
- **Envio em fluxo (streaming):** sem cópia em memória, mas muda `Send`,
  `--dry-run` e a equivalência; ver D1 (opção B).
- **Entrada própria `file` para o corpo inteiro na tool:** precisaria de
  regra de colisão; `body` já é reservado.
- **Pasta autorizada por tool ou por chamada:** o agente escolheria;
  contra a decisão 1.
- **Seguir 307/308 na mesma origem:** decisão 7.

## Riscos

- **`os.Root` com outro comportamento numa toolchain futura** (ex.: erro
  de escape tipado): sinal T04 (15) falhando; ação: ajustar o mapeamento
  de erro, nunca afrouxar a recusa.
- **Validador 3.1 recusar o marcador:** sinal T05; ação: marcador por
  campo pelo tipo, ou levar à sessão principal.
- **Mealie converter a imagem e a conferência de 36 não ser direta:**
  sinal na sonda (T01); ação: conferir a mudança da marca de foto e o
  `Content-Type` da mídia, não os bytes.
- **Teste de "sem progresso" frágil** (buffers do loopback engolem o
  corpo): usar corpo maior que os buffers e `UploadIdle` curto; sinal:
  teste intermitente no `-race`.
- **Memória com `--max-upload` alto:** D1.
- **Mensagens novas de tempo e redirect:** só em requisição com arquivo;
  testes antigos devem passar (39).

## Conferido

Só leitura (sem rede, sem `go`, sem docker): `internal/invoke`
(`invoke.go`, `token.go`, `auth.go` por busca), `internal/spec/spec.go`,
`internal/catalog/catalog.go`, `internal/mcpserver` (`server.go`,
`schema.go`), `cmd/call.go`, `cmd/generated.go`, `cmd/mcp.go`,
`cmd/show.go`, `e2e/*` por busca, `.github/workflows/*`,
`scripts/mealie-ci.sh`, `go.mod`. Na toolchain 1.26.7: `os/root.go`,
`os/root_unix.go`, `os/root_openat.go` (resolução por componente com
`O_NOFOLLOW`, `..` sem sair, erro de escape `errors.New`, flags passadas
ao `openat`), `mime/multipart/writer.go` (`FileContentDisposition`, escape
de aspas, CR e LF). Na kin-openapi v0.153.0: `Schema.ContentMediaType`.
Nas specs de referência: schemas multipart do Mealie (`contentMediaType:
application/octet-stream` em todo campo de arquivo; `image`+`extension`;
`name`, `icon`, `extension` nos anexos), `ImageAttachmentRequest` do
NetBox (`format: binary`, `image` obrigatório), ausência de
`max-upload`/`upload-dir` e variantes.

## Desvios da implementação (2026-12-08)

Menores, sem mudar critério; anotados para o `revisor`:

- `spec.BodyFormat` ganhou `FileTypes` (todos os tipos de corpo inteiro
  arquivo), para a regra "com mais de um, o que casa com a extensão".
- JSON escolhido por `*/*` ou `application/*` vai com `Content-Type:
  application/json` (curinga não é tipo de envio); a validação acha o
  schema pelo curinga.
- `text/json` é registrado como decodificador JSON no `openapi3filter`
  (registro global da biblioteca, no `init` de `invoke`): sem isso o
  validador recusa o tipo.
- `files.Any` também faz `os.Stat` como filtro antes de abrir (socket não
  abre; o erro diz o tipo); a decisão segue no fstat do descritor.
- Multipart sem campo nem arquivo informado vai sem corpo (como o JSON
  sem nada); corpo obrigatório é recusado pela validação.
- `--max-upload` sem arquivo é recusado, no `call` e no comando gerado.
- A regra nova de JSON (`text/json`, `*/*`, `application/*`) vale só para
  o corpo da requisição (`spec.Format`); respostas (nome `list`,
  paginação) seguem `spec.JSONMediaType` com a regra de antes (SPEC-006-39).
- Multipart só com texto segue o tempo e o redirect das chamadas sem
  arquivo; a regra do upload só vale quando há arquivo (SPEC-006-24/28).
- Sem `--upload-dir`, a tool com arquivo recusa antes de qualquer outra
  validação (inclusive parâmetro desconhecido ou campo de arquivo inválido).
- `--upload-dir ""` é recusado; a recusa da pasta pessoal e da
  configuração do `gh` compara também por `os.SameFile`, subindo pelos
  ancestrais, além do texto.
- O redirect recusado volta como `invoke.RedirectError`, sem o prefixo do
  `url.Error` (que traria a URL sem máscara).
- A fixture 3.0 ganhou `POST /device-types` (NetBox, imagens opcionais):
  no `ImageAttachmentRequest` a imagem é obrigatória, então o JSON sem
  arquivo é sempre recusado pela validação, como hoje.

## Sonda no Mealie (T01, feita)

Mealie `v3.32.0` de teste: `PUT /api/recipes/{slug}/image` com PNG e com
JPEG responde 200 `{"image":"<4 caracteres>"}`; o campo `image` da receita
muda a cada envio e `original.webp` passa a existir (o Mealie converte).
Imagem com `application/octet-stream` é aceita; `extension` inválida dá
400. `POST /api/recipes/{slug}/assets` responde 200 `{name, icon,
fileName}` com `fileName = <name>.<extension>`, e o download é idêntico
ao enviado. Nenhum redirect no caminho exato; com `/` no fim, 405 (não
307). A conferência de 36 é a mudança do campo `image` e o anexo com o
`fileName` esperado.

## Não conferido

- Comportamento real do Mealie no upload pelo binário (manual, T14).
- Se `syscall.O_NONBLOCK`/`O_NOCTTY` existem em todos os alvos do
  `gh-extension-precompile` (por isso o arquivo por sistema; T13 roda
  `GOOS=windows` e `GOOS=darwin go build`).
- Validação do marcador `""` sob `contentMediaType` na 3.1 (T05).
- `encoding` por parte nas specs de referência (não procurado).
- Texto da issue da fatia 6 e da #10.
