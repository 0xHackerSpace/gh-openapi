# gh-openapi

[English](README.md) · **Português**

[![ci](https://github.com/0xHackerSpace/gh-openapi/actions/workflows/ci.yml/badge.svg)](https://github.com/0xHackerSpace/gh-openapi/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/0xHackerSpace/gh-openapi)](https://goreportcard.com/report/github.com/0xHackerSpace/gh-openapi)
[![cobertura](https://raw.githubusercontent.com/0xHackerSpace/gh-openapi/badges/.badges/main/coverage.svg)](https://github.com/0xHackerSpace/gh-openapi/actions/workflows/ci.yml)
[![Licença: MPL-2.0](https://img.shields.io/badge/licen%C3%A7a-MPL--2.0-brightgreen)](LICENSE)
[![Go 1.26.7](https://img.shields.io/badge/go-1.26.7-00ADD8?logo=go&logoColor=white)](go.mod)

Extensão do [GitHub CLI](https://cli.github.com) (`gh`), escrita em Go com
[go-gh](https://github.com/cli/go-gh).

Documentação: [guias por recurso](docs/README.pt-BR.md) ·
[especificações](docs/specs/README.md) · [como contribuir](CONTRIBUTING.md) ·
[changelog](CHANGELOG.md) · [segurança](SECURITY.md)

## Instalação

```bash
gh extension install 0xHackerSpace/gh-openapi
gh extension upgrade openapi
```

Enquanto o repositório for privado, a instalação exige um `gh` autenticado
com acesso a ele (ou use o desenvolvimento local na seção **Desenvolvimento**).

## Uso

Lê uma especificação Swagger 2.0, OpenAPI 3.0 ou 3.1 (arquivo ou URL, JSON
ou YAML) e permite explorar e chamar as operações mapeadas.

```bash
S=https://raw.githubusercontent.com/github/rest-api-description/main/descriptions/api.github.com/api.github.com.json

gh openapi list $S --filter "repos/get"          # operações (id, método, caminho, resumo)
gh openapi list $S --tag repos                   # filtra por tag
gh openapi show $S repos/get                     # parâmetros e corpo da operação
gh openapi component:schemas $S repository       # um schema de components.schemas
gh openapi call $S repos/get -p owner=cli -p repo=cli
gh openapi call $S issues/create -p owner=O -p repo=R -f title="Bug" --dry-run
```

A operação é indicada pelo `operationId` ou por `"METHOD /path"`. Parâmetros
de path, query e header vão em `-p nome=valor`; o corpo JSON vai em `-f`
(repetível) ou `--input arquivo`. `--server URL` troca o servidor da spec.
`show` e o `--help` dos comandos gerados mostram cada parâmetro e campo com
as restrições (format, pattern, limites, default...) e a primeira linha do
description; `component:schemas` lista os schemas de `components.schemas` ou
mostra um, com as operações que o usam. Veja
[Schemas de components](docs/schemas.pt-BR.md).

**Começar uma spec:** `gh openapi init [ARQUIVO] [--title TEXTO] [--server URL] [--force]`
grava um template mínimo e válido de OpenAPI 3.1 (padrão `openapi.yaml`; nunca
sobrescreve sem `--force`; não registra a API). Depois,
`gh openapi list ./openapi.yaml`. Veja [Criar uma spec](docs/criar-spec.pt-BR.md).

**Registro por nome:** registre a API uma vez e use o nome no lugar da spec.
O registro guarda uma cópia da spec e o endereço base das chamadas, fixados
no momento do registro, em `<config do gh>/openapi/apis/` (respeita
`GH_CONFIG_DIR`). Nunca guarda credencial: ela fica no chaveiro do sistema
(veja **Login** abaixo).

```bash
gh openapi api add mealie https://mealie.exemplo/openapi.json   # mostra o que ficou valendo
gh openapi list mealie
gh openapi call mealie get_app_info_api_app_about_get --dry-run
gh openapi api list | api show mealie | api remove mealie
gh openapi api refresh mealie        # relê a origem; mudança de esquema, host ou porta da base pede confirmação (--yes)
```

**Comandos gerados:** cada operação de uma API registrada vira um comando,
montado em tempo de execução a partir da spec gravada (nenhum código é
gerado). O nome são as palavras do caminho, sem o prefixo comum a todos (no
Mealie, `/api`), mais um verbo: `list`, `get`, `create`, `update`, `patch`,
`delete`, e `bulk-<verbo>` para PUT, PATCH e DELETE na coleção quando o item
tem o mesmo método. Colisões recebem `-by-<parâmetro>` e, se preciso, um
sufixo numérico.

```bash
gh openapi mealie --help                         # recursos
gh openapi mealie recipes --help                 # comandos do recurso
gh openapi mealie recipes list --per-page 10     # GET /api/recipes?perPage=10
gh openapi mealie recipes create --name Bolo     # autentica com o login (abaixo)
gh openapi mealie recipes patch --slug bolo --description "de cenoura"
gh openapi mealie recipes delete --slug bolo     # pergunta; --yes pula
```

Cada parâmetro de path, query e header vira uma flag em minúsculas com hífen
(`perPage` vira `--per-page`), e cada campo escalar de primeiro nível do
corpo JSON também (inclusive `string|null`; `null` vira nulo). Campos objeto
ou lista, corpos que não são objeto, e parâmetros ou campos com o nome de uma
flag fixa (ou o campo com o nome de um parâmetro, como `slug` em
`recipes update`) vão por `-p nome=valor`, `-f chave=valor` ou `--input`; a
ajuda do comando diz qual. As flags fixas são as de `call` (`-p`, `-f`,
`--input`, `-H`, `--server`, `--dry-run`) mais `--yes` e `--help`. Flag
booleana: `--x` envia `true` e `--x=false` envia `false`. `show` de uma API
registrada mostra também o comando gerado (`Comando: gh openapi <api> ...`). Operações
com corpo `multipart/form-data` ou `application/x-www-form-urlencoded` têm
comando e ajuda, mas recusam o envio; GET e DELETE em que esse corpo é
opcional vão sem corpo quando nenhum é informado.

Antes de enviar, também em `--dry-run` e também em `call`, parâmetros e corpo
são validados contra o schema da operação (obrigatórios, tipo, `enum` e as
demais restrições); se algo não confere, nada é enviado e a mensagem diz o
que falhou. Não há como pular a validação: um header da spec enviado por
`-H` também é validado. Campo `readOnly` não é exigido
na requisição, e um `pattern` que o regexp do Go não aceita (ex.: lookahead)
fica sem conferência, com aviso no stderr a cada chamada que o usa. DELETE, no comando gerado e em
`call`, pergunta no terminal mostrando a URL; `--yes` envia sem perguntar e é
obrigatório sem terminal.

**Apelidos:** o arquivo opcional `<config do gh>/openapi/apis/<api>.aliases`
dá outro nome a uma operação, e esse nome **substitui** o gerado:

```
# <apelido> = <operationId | METHOD /path>
receitas listar = GET /api/recipes
receitas nova = create_one_api_recipes_post
```

Palavras só com letras minúsculas, dígitos e hífen. Entrada com formato
inválido, alvo inexistente, apelido repetido, segunda entrada para a mesma
operação ou nome igual ao gerado de outra operação é recusada com o número
da linha (`api show`, a ajuda e os erros a listam) e a operação fica com o
nome gerado. `api refresh` e `api add --force` mantêm o arquivo e avisam as
entradas que deixaram de valer; `api remove` apaga o arquivo.

O endereço base é o `--server` informado; senão o primeiro `servers`
absoluto da spec; senão o derivado da URL de origem. Item de `servers` com
variável sem default, ou que não vira URL válida (ex.: porta `abc`), é
pulado; se nenhum servir, o erro nomeia o item. No uso direto por URL, a
base é a mesma que o registro pela mesma URL daria. Um nome registrado vence
um arquivo de mesmo nome (`./nome` usa o arquivo). Referências `$ref`
externas só são seguidas dentro da origem da spec (mesmo esquema, host e
porta, ou arquivos sob a pasta da spec), também no uso direto por caminho ou
URL; redirecionada para outra pasta, é recusada (os relativos dela
resolveriam errado). Duas referências externas com o mesmo nome ficam as
duas na cópia registrada.

**Login:** cada API registrada pode ter uma credencial própria, informada
uma vez e guardada no chaveiro do sistema (nunca em arquivo):

```bash
gh openapi api login mealie                      # pede o token sem eco no terminal
printf '%s' "$TOKEN" | gh openapi api login mealie   # scripts e CI: pela entrada padrão
gh openapi api login minha-api --scheme chaveApi # spec com mais de um esquema
gh openapi api status [mealie]                   # de onde vem, esquema e origem; nunca o valor
gh openapi api logout mealie                     # apaga do chaveiro
```

O token nunca vai por flag nem argumento. A forma de envio vem dos
`securitySchemes` da spec: `http` `bearer`, `oauth2` e `openIdConnect` vão em
`Authorization: Bearer <token>` (com um token já obtido, como um token de API
criado no próprio Mealie; ou pelo navegador, abaixo); `apiKey` em header vai no header declarado,
com o valor puro: se o header for `Authorization` com prefixo (NetBox
`Token <t>`, Jellyfin), cole o valor já com o prefixo no login.
Spec sem `securitySchemes` usa `bearer`. Os demais esquemas (`apiKey` em query
ou cookie, `http` `basic`, `mutualTLS`) são recusados no login.

A credencial fica presa à **origem** (esquema, host e porta) do endereço base
no momento do login e só vai em requisição para essa origem exata, nas
operações cujo `security` cita o esquema (`security: []` sai sem). `--server`
de outra origem sai sem ela, com aviso no stderr; redirect para outra origem
ou de `https` para `http` não é seguido. Por `http`, só vai a `localhost`,
`127.0.0.0/8` ou `::1`; para outro host `http`, o login pede confirmação
explícita. `api refresh` ou `api add --force` que mudam a origem apagam a
credencial, depois de confirmar (`--yes`); `api remove` também apaga.

Sem chaveiro (container, CI, Linux sem serviço de segredos), use a variável
`GH_OPENAPI_TOKEN_<NOME>`, com o nome em maiúsculas e `-` trocado por `_`
(`mealie-casa` lê `GH_OPENAPI_TOKEN_MEALIE_CASA`). Ela vale sobre o
chaveiro, presa à origem atual do registro, com o primeiro esquema enviável
(o do `security` global primeiro, depois por nome; `api status` mostra qual),
e nunca vai por `http` fora de loopback. Por chamada vale uma credencial só,
nesta ordem: o `-H` com o mesmo header do esquema; a da API (variável, senão
chaveiro); o token do `gh`. Uma API com credencial própria nunca recebe o
token do `gh`. `call` com spec por caminho ou URL nunca usa credencial de
login nem a variável.

Um parâmetro da spec no lugar da credencial (o header `Authorization`, ou o
header de um `apiKey`) não vira flag do comando gerado nem aceita `-p`: a
credencial vem do login, da variável ou de `-H`. No `call`, `-p` com esse
header continua aceito; nesse caso a credencial do login não é anexada. No `--dry-run` o header de
credencial aparece mascarado, com a fonte: `Authorization: *** (login)`
(`env`, `-H`, `gh`).

**Token do `gh`:** sem credencial própria da API, o token do `gh` só é
enviado por `https`:

- o login de `github.com` vai só para `github.com`, `api.github.com`,
  `uploads.github.com` e `codeload.github.com`, inclusive em redirect `https`
  entre eles (ex.: tarball e zipball); qualquer outro `*.github.com` fica sem
  token;
- outro host que o `gh` conhece (configurado no `gh` ou em `GH_HOST`, como um
  GitHub Enterprise, `*.ghe.com` ou `github.localhost`) recebe o próprio token
  só no host exato, sem subdomínio; um `api_host` diferente do host fica sem
  token, e a porta não é conferida;
- `http` e qualquer outro host nunca recebem o token, mesmo com
  `GH_ENTERPRISE_TOKEN` no ambiente. Um redirect que levaria o token para eles
  não é seguido: o `call` falha com o destino. `--dry-run` mostra só
  `Authorization: *** (gh)`.

Para qualquer outra API sem login nem variável, a requisição vai sem
credencial; use `-H "Authorization: ..."`, que é enviado como informado.

**Login pelo navegador (OAuth2, Entra ID):** para APIs sem token de longa
duração, `api login --web` abre o navegador, recebe o token do provedor e o
renova sozinho. Fluxo authorization code com PKCE (`S256`), retorno para um
receptor temporário em `http://127.0.0.1:<porta>/callback` (só aceita
conexão do próprio computador e o `state` deste login; espera até 5 minutos
ou Ctrl+C). Só cliente público: o `client_id` é obrigatório e não existe
`client_secret` em flag, pergunta nem variável.

```bash
gh openapi api login graph --web --client-id <id>          # endereços e escopos da spec
gh openapi api login graph --web --client-id <id> \
  --issuer https://login.microsoftonline.com/<tenant>/v2.0 --scope https://graph.microsoft.com/User.Read
gh openapi api login graph --web --client-id <id> \
  --auth-url https://provedor/authorize --token-url https://provedor/token --scope api
```

- **Endereços do provedor**, nesta ordem: as flags (`--issuer`, cuja
  descoberta OIDC dá os endereços; ou `--auth-url` e `--token-url` juntos);
  o fluxo `authorizationCode` do esquema `oauth2` (`--scheme` escolhe;
  Swagger 2.0 `accessCode` vale); o `openIdConnectUrl` de um esquema
  `openIdConnect`. Endereço relativo é resolvido contra o endereço base. Na
  descoberta, o `issuer` do documento tem de ser igual ao pedido (no Entra,
  use o GUID do tenant; `common` e `organizations` não passam). Só `https`,
  ou `http` em loopback.
- **Confirmação:** antes de abrir o navegador, o login mostra as origens da
  API e dos endereços de autorização e de token, o `client_id` e os escopos.
  Endereços vindos da spec e fora da origem da API (quem os controla recebe o
  código e o token de renovação) pedem confirmação no terminal; sem
  terminal, dê os endereços por flag.
- **Escopos:** `--scope` (repetível); sem ele, os do fluxo da spec; sem
  nenhum, o login é recusado. `offline_access` entra quando a descoberta o
  lista em `scopes_supported` (sem descoberta, peça com `--scope` se o
  provedor exigir para devolver o token de renovação).
- **Renovação:** antes de cada chamada (CLI e tools MCP), o token que venceu
  ou vence em até 60 s é renovado no endereço de token gravado no login
  (um `api refresh` que mude os endereços na spec não muda isso), e o par
  novo é gravado. Nunca no `--dry-run`. Sem validade informada pelo
  provedor, o token é usado até a API recusar. Se a renovação falhar, a
  chamada não sai e o erro manda refazer `gh openapi api login --web
  <nome>`; nenhum outro comando abre o navegador. CLI e servidor MCP
  renovando ao mesmo tempo não se atrapalham (trava em
  `<config do gh>/openapi/locks/`, arquivo vazio).
- **Envio:** as mesmas regras do token colado (origem presa, `security`,
  `https` ou loopback, redirect). Com `--issuer`, `--auth-url` ou
  `--token-url`, o esquema tem de ir em `Authorization: Bearer`: `apiKey` é
  recusado. A variável `GH_OPENAPI_TOKEN_<NOME>` vale sobre o login, sem
  renovação.
- **Chaveiro:** obrigatório (sem ele, `--web` é recusado; use a variável com
  um token colado). A credencial é dividida em vários itens do chaveiro
  (`gh-openapi`, usuários `<api>` e `<api>#...`), para caber nos limites do
  Windows e do macOS; teto de 32.000 bytes. `api status` mostra o
  `client_id`, as origens, os escopos concedidos, a validade, se há token de
  renovação e se a última renovação foi recusada; nunca valores. `api
  logout` e `api remove` apagam tudo; os tokens seguem válidos no provedor
  até vencer (não há revogação).
- **Máquina remota:** a porta do receptor aparece no `redirect_uri` da URL
  impressa no stderr; encaminhe-a (`ssh -L <porta>:127.0.0.1:<porta>
  <máquina>`) e abra a URL no navegador local.
- **Navegador:** `GH_BROWSER`, a chave `browser` do `gh config`, `BROWSER`,
  senão `xdg-open`/`open`/`rundll32` (lançador dividido por espaço, sem
  aspas). Se não abrir, a URL está no stderr.

**Entra ID:** crie uma App Registration de cliente público (Entra admin
center, App registrations > New registration, só contas deste diretório).
Em Authentication > Add a platform > **Mobile and desktop applications**,
URI `http://127.0.0.1/callback` (o Entra ignora a porta de loopback; se o
portal recusar, adicione em `replyUrlsWithType` do Manifest com `"type":
"InstalledClient"`). Não use as plataformas Web (exigiria `client_secret`)
nem SPA. Em API permissions, a delegada que a API pede (ex.: Graph
`User.Read`). O `client_id` é o *Application (client) ID*. Exemplo de spec
local: `testdata/entra-graph-me.yaml` (troque `<TENANT_ID>`).

**Servidor MCP:** a mesma API registrada vira um servidor MCP local, pela
entrada e saída padrão, em que cada operação é uma tool. Um processo serve
uma API; para várias, uma entrada por API no cliente. Só API registrada
(não arquivo nem URL).

```bash
claude mcp add mealie -- gh openapi mcp mealie   # Claude Code
gh openapi mcp --help
```

A tool tem o nome do comando gerado (ou do apelido) com `_` no lugar de
espaço e hífen (`recipes list` vira `recipes_list`). Nome acima de 64
caracteres é encurtado de forma estável (55 caracteres, `_` e 8 dígitos do
sha256 do nome inteiro); o comando segue com o nome inteiro, e `show` e o
`--help` do comando mostram `Tool MCP: <nome>`. A entrada da tool tem uma
propriedade por parâmetro de path, query e header, com o nome original
(`<in>_<nome>` quando ele se repete, é `body` ou tem caractere fora de
`[A-Za-z0-9_.-]`), e o corpo JSON em `body`, como objeto. Não há entrada
para credencial, header livre, servidor, `--dry-run`, `--yes` nem para pular
a validação. GET, HEAD e OPTIONS são só leitura; DELETE, PUT e PATCH são
destrutivos; POST não. A chamada passa pela mesma validação, credencial e
envio do comando gerado, e DELETE vai sem perguntar (a proteção é a
anotação no cliente). O resultado traz `HTTP <status>` e o corpo da
resposta; status >= 400 vem como erro. Avisos (pattern não conferido,
credencial não enviada) vêm no fim do resultado. A credencial vem do login
ou da variável, com as regras acima; login e logout valem na chamada
seguinte, sem reiniciar. Spec e apelidos são lidos ao iniciar.

**Todas as páginas:** uma operação é paginável quando é GET e a resposta de
sucesso da spec diz onde está a próxima página (um campo `next` no objeto,
como no Mealie e no NetBox, ou o header `Link` declarado, como no GitHub) e
onde estão os itens (a própria lista, ou a única propriedade lista do
objeto: `items`, `results`). A ajuda do comando, `show` e a descrição da tool
dizem `Paginável: sim` ou `não`. A busca só acontece quando pedida:

```bash
gh openapi mealie recipes list --per-page 50 --paginate | jq length
gh openapi mealie recipes list --paginate --max-pages 5 --max-items 200
gh openapi call mealie "GET /api/recipes" -p perPage=50 --paginate
```

`--paginate` (e, no MCP, a entrada `paginate: true` das tools pagináveis)
faz a primeira requisição como sem a flag, com os mesmos parâmetros e
validação, e segue o endereço que a API indicar (`next` ou `Link
rel="next"`) até ela não indicar outra página ou mandar uma página vazia.
Link relativo vale a partir do endereço da página; se começa com `/` e é só
o fim do caminho pedido (o Mealie manda `/recipes?page=2` para
`/api/recipes`), ganha o prefixo que falta, sem mudar a origem. A saída é
uma lista JSON só com os itens, na ordem recebida (o envelope, como `total`
e `page`, sai); o resumo (páginas, itens, motivo de parada e, quando há,
como continuar) vai para o stderr na CLI e vem antes da lista no resultado
da tool. Em operação não paginável, `--paginate` é recusado sem enviar;
`--dry-run --paginate` mostra só a primeira requisição. Se um parâmetro ou
campo da operação já se chama `paginate`, `max-pages` ou `max-items`, ele
fica com a flag e a paginação usa `--openapi-<nome>` (na tool,
`openapi_paginate`).

Tetos: na CLI, 100 páginas e 10.000 itens por busca (`--max-pages`,
`--max-items`, só com `--paginate`); na tool, 20 páginas, 1.000 itens e
256 KiB de lista, fixos. Atingir um teto não é erro: o resumo diz o endereço
para continuar (e, quando o corte caiu no meio de uma página, quantos itens
dela descartar). Cada página vai à mesma origem com as mesmas regras de
credencial, redirect e token do `gh`; um link de próxima página fora da
origem da API (outro host, outra porta, `https` para `http`), com usuário e
senha ou com outro esquema para a busca com erro, sem pedir nada lá, e a
mensagem traz só a origem. Página indicada de novo é erro. Falha numa página
depois da primeira para a busca: a saída traz os itens já obtidos e o erro
diz a página e o motivo (código de saída diferente de zero; na tool,
resultado de erro). Falha na primeira página sai como sem `--paginate`. A
CLI guarda a lista em memória: no pior caso, 100 páginas de até 10 MiB.

**Tempo e tamanho:** toda requisição à API (comando gerado, `call`, tool,
paginada ou não) tem tempo máximo de 30 s (upload com arquivo: regra
própria, abaixo) e toda resposta, teto de 10 MiB lidos; acima, a chamada
falha com o limite no erro, e nada é reenviado. Na tool, o corpo de uma
resposta sem paginar acima de 256 KiB vira erro com o status e o tamanho
(a requisição foi enviada; use filtros ou página menor).
Cancelar a chamada no cliente MCP, ou fechar a conexão, interrompe a
requisição em andamento e nenhuma página seguinte é pedida; Ctrl-C faz o
mesmo na CLI.

**Upload de arquivos:** operação cujo corpo é `multipart/form-data` (campo
`string` com `format: binary` na 3.0 ou com `contentMediaType` na 3.1,
sozinho, com `null` ou em lista) ou é o arquivo inteiro
(`application/octet-stream`, `image/*`, `text/plain` binário, `*/*`
binário) envia arquivos. A ajuda, `show` e a descrição da tool dizem o
formato e quais campos são arquivo.

```bash
gh openapi mealie recipes image update --slug bolo --image foto.jpg --extension jpg
gh openapi mealie recipes create ai create --images a.jpg --images b.jpg   # lista: flag repetida
cat foto.png | gh openapi mealie recipes image update --slug bolo --image - --extension png
gh openapi call mealie "PUT /api/recipes/{slug}/image" -p slug=bolo -f image=@foto.jpg -f extension=jpg
gh openapi call petstore uploadFile -p petId=1 --input foto.png       # corpo inteiro
gh openapi minha-api splash create --input foto.bin -H "Content-Type: image/png"
```

No comando gerado, cada campo de arquivo é uma flag que recebe o caminho
(repetível na lista, na ordem dada); os campos de texto viram flags como no
JSON. No `-f`, `campo=@CAMINHO` indica arquivo e `campo=@@texto` envia o
texto `@texto`; campo de arquivo sem `@` e `@` em campo de texto são
recusados (em operação só JSON, `-f` não muda). Corpo inteiro vai por
`--input CAMINHO`. `-` lê da entrada padrão, uma vez por chamada. Cada parte
leva o nome do arquivo sem a pasta e o tipo declarado na spec
(`encoding.contentType` ou `contentMediaType` concreto, fora o genérico
`application/octet-stream`), senão o da extensão, senão
`application/octet-stream`; texto vai como texto, lista de escalares uma
parte por item, objeto uma parte JSON. Corpo com tipo curinga (`image/*`)
usa o tipo da extensão, que precisa caber; senão informe `-H
"Content-Type: ..."`. Os campos de texto são validados contra a spec antes
de abrir qualquer arquivo, também em `--dry-run`, que mostra cada parte
(caminho, nome enviado, tamanho e tipo; texto com o valor) e nunca o
conteúdo. Operação que aceita JSON e multipart (NetBox) vai JSON sem
arquivo e multipart com arquivo. `text/json` conta como JSON;
`application/x-www-form-urlencoded` segue recusado.

Na tool, o campo de arquivo de `body` recebe o caminho (lista: lista de
caminhos) e, no corpo inteiro, `body` é o caminho. O servidor só lê arquivos
dentro das pastas dadas por `--upload-dir` (repetível; caminho relativo vale
para a primeira):

```bash
claude mcp add mealie -- gh openapi mcp mealie --upload-dir ~/fotos-receitas
```

Sem `--upload-dir`, as tools de upload existem mas recusam arquivo, sem ler
nada nem chamar a API. Caminho fora da pasta (absoluto, `..`, link
simbólico que sai dela, ou link absoluto, mesmo apontando para dentro) é
recusado com o mesmo erro exista ou não o arquivo; pasta, pipe, socket e
dispositivo também são recusados, sem travar. `--upload-dir` recusa ao
iniciar caminho vazio, a raiz, a pasta pessoal e tudo acima dela, `/proc`,
`/sys`, `/dev` e pasta que contém a configuração do `gh` (onde fica o token
dele), comparando o caminho e a identidade da pasta. A pasta é
aberta ao iniciar: trocá-la por um link depois não muda o alvo. Hard link e
ponto de montagem dentro da pasta não são detectados: autorize uma pasta só
com o que pode ser enviado. Nenhuma entrada da tool muda pasta, teto ou
header.

Tetos e tempo do upload: o total de arquivos de uma chamada tem teto de
100 MiB na CLI (`--max-upload N`, em MiB, de 1 a 1024; `--openapi-max-upload`
se a operação já tem esse nome; só com arquivo) e 20 MiB fixos na tool;
acima, nada é enviado. O corpo é montado em memória (cerca do tamanho dos
arquivos). Com arquivo, o envio falha se ficar 30 s sem progresso; depois
do envio, a resposta tem 30 s; a chamada inteira, 10 min; nada é
reenviado. Upload com arquivo nunca segue redirect, nem na mesma origem: a
chamada falha com o destino. Multipart só com texto segue o tempo e o
redirect das outras chamadas. A
credencial segue as regras de sempre (origem presa, token do `gh`).

**Swagger 2.0:** uma spec `swagger: "2.0"` é usada como uma 3.x, com as
mesmas regras: registro, comandos gerados, `call`, tools MCP, login,
paginação e upload. A conversão é feita em memória a cada abertura; o
registro guarda a spec 2.0 como publicada (com `$ref` externo juntado num
arquivo só) e `api show` mostra `swagger 2.0`. O que é próprio do 2.0:

- Endereço base: `host` + `basePath`, com `https` se `schemes` o lista,
  senão `http`; sem `schemes`, o esquema de onde a spec foi lida (`https`
  quando lida de arquivo). Sem `host`, a origem da URL da spec mais o
  `basePath` (lida de arquivo, pede `--server`). `ws` e `wss` não contam:
  spec só com eles pede `--server`. `schemes` de uma operação não muda a
  URL. `host` com esquema, caminho ou `usuário:senha@` é recusado.
- Corpo: o parâmetro `in: body`, no formato do `consumes` da operação,
  senão o global; sem nenhum, JSON. A resposta segue o `produces` da
  operação, senão o global, senão JSON.
- Listas em query, header, path e `formData` vão pelo `collectionFormat`:
  `csv` (também quando ausente) `a,b`, `ssv` `a b`, `tsv` com tabulação,
  `pipes` `a|b`, `multi` repetido (em `formData`, uma parte por item). No
  `call`, `-p` repetido num parâmetro de lista acumula os itens
  (`-p tags=a -p tags=b`), em qualquer formato; um valor já juntado com o
  separador do formato também vale (`-p tags=a,b` em `csv`, `-p
  "tags=a b"` em `ssv`). Em parâmetro escalar vale o último `-p`.
- `formData` não herda um `consumes` global sem tipo de formulário (ex.:
  só `application/json`): segue a regra de quando não há `consumes`.
- `formData` com `type: file` é upload multipart (também sem `consumes`);
  `formData` sem arquivo seria `application/x-www-form-urlencoded` e é
  recusado, como na 3.x. `in: body` binário com `consumes` não JSON é o
  corpo inteiro arquivo.
- Login: cada entrada de `securityDefinitions` é um esquema (`api login
  --scheme <nome>`); `apiKey` em header leva o valor como digitado (ex.:
  `token abc` no Gitea), `oauth2` de qualquer fluxo vai como `Bearer`;
  `basic` e `apiKey` em query são recusados.
- Spec inutilizável (dois `in: body`, `body` com `formData`, fluxo `oauth2`
  desconhecido) é recusada com a operação na mensagem. Fora: Swagger 1.x,
  extensões de fornecedor que mudam comportamento (`x-ms-*`), corpo XML.

`mcp` é comando da extensão e não pode ser nome de API registrada; um
registro antigo com esse nome segue em `list`, `show`, `call` e `api`, perde
os comandos gerados (a extensão avisa para renomear) e pode ser servido com
`gh openapi mcp mcp`.

## Desenvolvimento

```bash
make build     # compila ./gh-openapi
make test      # go test ./...
make vet       # go vet ./...
make e2e       # contra Mealie e Gitea de teste (veja CONTRIBUTING.md)
make changelog # gera o CHANGELOG.md (exige git-cliff)
make install   # instala a extensão local: gh extension install .
gh openapi help
```

Estrutura:

- `main.go` — ponto de entrada, só repassa os argumentos
- `cmd/` — comandos `init`, `list`, `show`, `call`, `api`, `mcp` e os gerados por API
  registrada (testáveis sem subir o processo)
- `internal/spec/` — carga da spec (política de `$ref`, versão, conversão do
  Swagger 2.0, instantâneo, avisos de validação) e busca de operações
- `internal/registry/` — APIs registradas por nome e arquivo de apelidos
- `internal/catalog/` — nome de cada operação (verbos, desempate, apelidos,
  forma MCP) e as entradas dela (parâmetros, campos do corpo)
- `internal/invoke/` — monta, valida contra o schema e envia a requisição,
  com a credencial da API (só na origem presa) ou a regra de token do `gh`
- `internal/credential/` — esquemas enviáveis da spec, `security`, origem e
  nome da variável (sem I/O)
- `internal/mcpserver/` — servidor MCP (`github.com/modelcontextprotocol/go-sdk`):
  uma tool por operação, schema de entrada a partir da spec; nome,
  validação, credencial e envio vêm de `catalog` e `invoke`
- `internal/keystore/` — credencial no chaveiro do sistema
  (`github.com/zalando/go-keyring`; login pelo navegador em várias partes,
  com troca atômica), trava entre processos e credencial efetiva
- `internal/oauth/` — login pelo navegador (descoberta OIDC, PKCE, receptor
  em loopback, troca, renovação, navegador), só biblioteca padrão;
  `oauth/oauthtest` é o provedor falso dos testes
- `testdata/` — specs de exemplo usadas nos testes
- `e2e/`, `scripts/mealie-ci.sh` e `scripts/gitea-ci.sh` — testes contra um
  Mealie e um Gitea (Swagger 2.0) descartáveis (`make e2e`)
- `docs/specs/` — especificações; regras de trabalho em `CLAUDE.md`
- `.github/workflows/ci.yml` — vet, testes e e2e em PR e na `main`
- `.github/workflows/release.yml` — a cada tag `v*`, publica binários
  pré-compilados (`cli/gh-extension-precompile`)

## Release

```bash
git tag v0.1.0 && git push origin v0.1.0
```

Depois, qualquer pessoa instala com `gh extension install 0xHackerSpace/gh-openapi`.

## Contribuindo e licença

Veja [CONTRIBUTING.md](CONTRIBUTING.md), o [Código de Conduta](CODE_OF_CONDUCT.md)
e a política de [segurança](SECURITY.md). Mudanças em [CHANGELOG.md](CHANGELOG.md).

Licenciado sob a [Mozilla Public License 2.0](LICENSE).
