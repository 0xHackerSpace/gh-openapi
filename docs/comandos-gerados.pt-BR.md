# Comandos gerados e apelidos

[English](comandos-gerados.md) · **Português**

Cada operação de uma API registrada vira um comando, montado em tempo de
execução a partir da spec gravada (nenhum código é gerado). O nome são as
palavras do caminho, sem o prefixo comum a todos, mais um verbo: `list`,
`get`, `create`, `update`, `patch`, `delete` e `bulk-<verbo>`. Colisões
recebem `-by-<parâmetro>` e, se preciso, um sufixo numérico.

```bash
gh openapi mealie --help                         # recursos
gh openapi mealie recipes --help                 # comandos do recurso
gh openapi mealie recipes list --per-page 10     # GET /api/recipes?perPage=10
gh openapi mealie recipes create --name Bolo
gh openapi mealie recipes delete --slug bolo     # pergunta; --yes pula
```

- Parâmetros de path, query e header viram flags em minúsculas com hífen
  (`perPage` vira `--per-page`); campos escalares de primeiro nível do corpo
  JSON também, menos os `readOnly`. O resto vai por `-p nome=valor`,
  `-f chave=valor` ou `--input`.
- O `--help` do comando mostra, para cada flag, o tipo, `required`, as
  restrições em forma curta e a primeira linha do description (cortada em 80
  caracteres); veja [Schemas de components](schemas.pt-BR.md).
- Antes de enviar (também em `--dry-run`), parâmetros e corpo são validados
  contra o schema da operação; se algo não confere, nada é enviado.
- DELETE pergunta no terminal; `--yes` pula e é obrigatório sem terminal.
- `show` de uma API registrada mostra o comando gerado.
- O `show` lista os exemplos da spec abaixo de cada parâmetro, media type do
  corpo e campo do corpo (os do próprio parâmetro ou media type valem sobre os
  do schema); o `--help` não. Exemplos nunca são enviados nem mudam a
  validação; não há flag para preencher o corpo a partir de um exemplo.

## Apelidos

O arquivo opcional `<config do gh>/openapi/apis/<api>.aliases` dá outro nome a
uma operação, e esse nome substitui o gerado:

```
# <apelido> = <operationId | METHOD /path>
receitas listar = GET /api/recipes
receitas nova = create_one_api_recipes_post
```

Palavras só com letras minúsculas, dígitos e hífen. Entrada inválida é
recusada com o número da linha e a operação fica com o nome gerado.

Detalhes abaixo; veja também a [SPEC-002](specs/SPEC-002-comandos-gerados/spec.md).

## Detalhes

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
registrada mostra também o comando gerado (`Comando: gh openapi <api> ...`). Corpo
`multipart/form-data` é upload (ver o [guia de upload](upload.pt-BR.md)).
Operações com outro formato de corpo têm comando e ajuda, mas recusam o
envio; GET e DELETE em que esse corpo é opcional vão sem corpo quando nenhum
é informado.

Dois parâmetros com o mesmo nome em lugares diferentes (ex.: query `x` e
header `x`) ganham cada um `--<in>-<nome>` (`--query-x`, `--header-x`); se
essa flag já for de uma flag fixa, de outro parâmetro ou de um campo, o
parâmetro vai por `-p <in>:<nome>=valor`, e a ajuda diz isso.
`-p <in>:<nome>=valor` (`path`, `query` ou `header`) vale em qualquer
operação e no `call`; o nome do header casa sem diferenciar caixa, os de
path e query com caixa exata, e um parâmetro chamado literalmente
`<in>:<nome>` vence. Cada valor vai só ao seu parâmetro e é validado só
contra o schema dele. `-p nome=valor` com um nome assim é recusado, sem
envio, e a mensagem mostra a flag e o `-p <in>:<nome>=VALUE` de cada um.

Um parâmetro de header chamado `Accept`, `Content-Type` ou `Authorization`
(em qualquer caixa) é ignorado, como manda a OpenAPI: não ganha flag nem
`-p` (a chamada é recusada sem envio), e o `--help` e o `show` o listam como
ignorado. O `Content-Type` vem do corpo, o `Authorization` da credencial, e
qualquer um dos três pode ir por `-H`. Dois parâmetros de header cujos nomes
só diferem na caixa são um header só: o da operação substitui o do path item,
e dois no mesmo nível ganham uma flag, com o primeiro nome, conferida contra
os dois schemas e obrigatória se um deles for.

### Corpo de formulário (`application/x-www-form-urlencoded`)

O corpo de formulário é informado como o corpo JSON: campos escalares de
primeiro nível viram flags, o resto vai por `-f chave=valor` (JSON quando
válido, senão texto) ou o corpo inteiro por `--input` como objeto JSON
(`a=1&b=2` é recusado). O objeto é validado contra o schema como o corpo
JSON e só depois codificado, em ordem de nome do campo, pelo `encoding` da
operação:

| Campo | Vai como |
|---|---|
| escalar | `color=blue` (o espaço vira `+`) |
| lista, sem `encoding` | `color=blue&color=black` |
| objeto, sem `encoding` | 3.0: `R=100&G=200`; 3.1: um par com o texto JSON |
| `style: form`, `explode: false` | `color=blue,black` / `color=R,100,G,200` |
| `spaceDelimited` / `pipeDelimited` | `color=blue%20black` / `color=blue%7Cblack` |
| `deepObject` | `color%5BR%5D=100` (objeto aninhado aceito) |
| `contentType` JSON (`application/json`, `+json` ou lista com vírgula que tenha um) | um par com o texto JSON |

`allowReserved: true` deixa os caracteres reservados literais, como nos
parâmetros de query (menos `&`, `#`, `+`, `[` e `]`). Aninhamento que a
tabela não define, `null` dentro de lista ou objeto, `style` inválido e nome
enviado por dois campos são recusados antes do envio. Campo `null` conta como
não informado; lista ou objeto vazio também. No Swagger 2.0, `formData` sem
arquivo é corpo de formulário: lista segue o `collectionFormat`, e texto
vazio exige `allowEmptyValue: true`. O header é o media type declarado (com o
`charset`, quando declarado). Quando a operação aceita também JSON, vai JSON;
com multipart, multipart.

Campo de senha (`format: password`, ou chamado `password` ou `client_secret`,
sem diferenciar maiúsculas) é enviado pela CLI, mas sai como `***` no
`--dry-run` e nunca aparece em erro; com corpo de formulário, o `GH_DEBUG`
não registra a requisição. Para não deixá-lo na linha de comando
nem no histórico do shell, passe o corpo pela entrada padrão: `--input -`. A
tool MCP nunca o recebe (ver o [guia do servidor MCP](servidor-mcp.pt-BR.md)).
`api login` não muda: continua recebendo um token já obtido.

### Estilos de parâmetro de path

O parâmetro de path vai na URL no `style` (`simple`, o padrão; `label`;
`matrix`) e no `explode` declarados, como na tabela "Style Examples" da
OpenAPI. Lista é informada repetindo a flag (ou o `-p`), um item por vez;
objeto, como objeto JSON no valor da flag ou do `-p`, com propriedades
escalares, na ordem informada:

```sh
gh openapi loja items get --color blue --color black   # matrix: /items/;color=blue,black
gh openapi loja items get --color '{"R":100,"G":200}'  # matrix, explode: /items/;R=100;G=200
```

O que é dado vai escapado (`;`, `,`, `/`, `?`, `#`, `%`, espaço, e `=` em
objeto com `explode`); os delimitadores do estilo vão literais. Antes do envio
(também em `--dry-run`), a chamada é recusada quando o estilo não é `simple`,
`label` nem `matrix`, quando o objeto não é JSON, é aninhado, repete uma
propriedade ou tem propriedade `null`, quando item, nome ou valor tem `.` em
`label` com `explode`, e quando o valor não confere com o schema (cada item é
validado como um item só). Lista ou objeto vazios contam como não informados.
Em `matrix`, valor vazio vai como `;color`.

**Mudança de comportamento:** o valor é sempre dado. Em `label`, `.blue` passa
a ir como `..blue`; quem escrevia o prefixo à mão deve tirá-lo.

### Estilos de parâmetro de query

O parâmetro de query vai no `style` (`form`, o padrão; `spaceDelimited`;
`pipeDelimited`; `deepObject`) e no `explode` declarados, como na tabela
"Style Examples" da OpenAPI. Lista é informada repetindo a flag (ou o `-p`);
objeto, como objeto JSON no valor da flag ou do `-p`, enviado com as
propriedades na ordem informada:

```sh
gh openapi loja items list --filter '{"status":"open","owner":"ana"}'  # form, explode: ?status=open&owner=ana
gh openapi loja items list --filter '{"status":"open"}'                # deepObject: ?filter%5Bstatus%5D=open
gh openapi loja items list --ids 1 --ids 2                             # form, sem explode: ?ids=1,2
```

Os separadores do estilo vão como a OpenAPI define (vírgula literal, espaço
como `%20`, `|` como `%7C`); o dado vai escapado (a vírgula do dado vai `%2C`,
o espaço sempre `%20`), assim como os colchetes de `deepObject` (`%5B`, `%5D`).
Em `deepObject`, objeto dentro de objeto vai como `filter[a][b]=1`. Pela linha
de comando, o valor de lista sem `explode` é dividido pelo separador do estilo
(`--ids 1,2` em `form`, `-p "ids=1 2"` em `spaceDelimited`, `-p "ids=1|2"` em
`pipeDelimited`: dois itens, como antes); separador dentro de um item só vai
pela tool MCP, como item do array. Em `deepObject`, `explode` vale `true` por
padrão; array informado na tool para parâmetro objeto é recusado.

Antes do envio (também em `--dry-run`), a chamada é recusada quando o estilo
não é um dos quatro (só quando o parâmetro é informado), quando a combinação
não é definida pela OpenAPI (`deepObject` com escalar, lista ou
`explode: false`; `spaceDelimited` ou `pipeDelimited` com objeto e
`explode: true`), quando o valor não é objeto JSON ou a flag do objeto é
repetida, quando uma propriedade é `null`, objeto ou lista (fora de
`deepObject`) ou lista (em `deepObject`), quando um nome de propriedade de
`deepObject` tem `[` ou `]`, quando uma propriedade de objeto `form` com
`explode` tem o nome de outro parâmetro de query da operação (também com
`--paginate`), e quando o valor não confere com o schema. Objeto vazio conta
como não informado.

**Mudança de comportamento:** lista em query sem `explode` passa a ir com a
vírgula literal e o espaço como `%20` (`csv=1,2` em vez de `csv=1%2C2`;
`sp=1%202` em vez de `sp=1+2`; `pp=1%7C2` não muda), e o espaço em qualquer
valor de query vai `%20` em vez de `+`. Servidores que decodificam a query leem
o mesmo valor; quem compara a URL crua vê outra.

### `allowReserved` e `allowEmptyValue` em query

Com `allowReserved: true`, o valor de um parâmetro de query (cada item de
lista e cada valor de propriedade de objeto) vai com os reservados
`: / ? @ ! $ ' ( ) * , ;` e `=` literais: `--path a/b:c` vai como
`?path=a/b:c`. `&`, `#`, `+`, `[` e `]` continuam escapados, então um valor
nunca cria outro parâmetro nem fragmento; o espaço vai `%20`. `%` seguido de
dois dígitos hexadecimais vai como veio (`a%2Fb` fica `a%2Fb`, e o servidor lê
`a/b`); qualquer outro `%` vai `%25`. A vírgula que separa itens ou
propriedades (`form` sem `explode`) vai literal, e a vírgula dentro do dado vai
`%2C`. O nome do parâmetro é sempre escapado. A validação vê o valor como o
servidor o lê: `a%2Fb` é validado como `a/b`.

Com `allowEmptyValue: true` (query, estilo `form` ou ausente), o parâmetro pode
ser informado vazio, e então vai como `nome=` sem conferir o schema (também em
inteiro, booleano, lista, objeto ou parâmetro obrigatório):

```sh
gh openapi shop items list --flag=      # ?flag=
gh openapi shop items list -p flag=     # o mesmo; também call -p flag=
```

Flag booleana só recebe o vazio como `--flag=` (ou `-p flag=`): `--flag ""` é
recusado e `--flag` sozinho continua mandando `true`. Flag que não é booleana
continua exigindo valor (`--flag` no fim da linha é erro; `--flag ""` também
manda vazio). Não informar o parâmetro é diferente de informá-lo vazio: ele não
vai. Valor não vazio é validado como sempre. O `--help` mostra
`to send it empty: --flag=` nesses parâmetros. Sem `allowEmptyValue`, o vazio
se comporta como antes (texto vai `flag=`; inteiro ou booleano é recusado). O
campo é ignorado em `spaceDelimited`, `pipeDelimited` e `deepObject`, e em
parâmetro de path, header e cookie.

Antes de enviar, também em `--dry-run` e também em `call`, parâmetros e corpo
são validados contra o schema da operação (obrigatórios, tipo, `enum` e as
demais restrições); se algo não confere, nada é enviado e a mensagem diz o
que falhou. Não há como pular a validação: um header da spec enviado por
`-H` também é validado. Campo `readOnly` não é exigido
na requisição, e um `pattern` que o regexp do Go não aceita (ex.: lookahead)
fica sem conferência, com aviso no stderr a cada chamada que o usa. DELETE, no comando gerado e em
`call`, pergunta no terminal mostrando a URL; `--yes` envia sem perguntar e é
obrigatório sem terminal.

**Uniões com `discriminator`:** quando o corpo JSON (na raiz, numa
propriedade, num item de lista, numa parte de `allOf` ou dentro da variante
escolhida de outra união assim) é recusado num `oneOf` ou `anyOf` com
`discriminator`, a mensagem usa o valor da propriedade discriminadora. Um
valor conhecido nomeia a variante que ele indica e só os campos dela que
falharam, ex.: `field bark (-f bark=...): maximum string length is 3
("petType": "dog" indicates Dog)`. Propriedade ausente, valor que não é string ou valor
desconhecido lista os valores reconhecidos: as chaves do `mapping` e o nome
de componente de cada variante. O `discriminator` é só uma dica: o que é
aceito ou recusado não muda, e um corpo que o validador aceita é enviado
mesmo que a variante indicada o recusasse. Um `discriminator` que não dá
para usar (`mapping` apontando para fora das variantes ou para schema
inexistente, ou variante que não é `$ref` para `#/components/schemas`) é
ignorado, com aviso no stderr a cada chamada que o usa. Os textos das regras
de cada campo continuam vindo do validador e mudam entre 3.0 e 3.1. Na 3.1
com palavras da JSON Schema 2020-12 (ex.: `const`), o validador ignora o
`discriminator`; quando a variante indicada sozinha não tem problema que
bloqueie (ex.: só um campo `readOnly` ausente), a mensagem mantém os
problemas que o validador apontou, que podem ser campos de outras
variantes, com o sufixo da variante indicada.

**Operações deprecated** continuam sendo comandos. A listagem e a ajuda do
comando as marcam (`[deprecated]` nas listagens), parâmetro deprecated tem
`deprecated` na linha dele, e toda chamada que passa pela validação escreve
`warning: deprecated operation: METHOD /path` no stderr, antes da pergunta do
DELETE (portanto também no DELETE recusado ou cancelado). A chamada em si não
muda.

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
absoluto da spec; senão o derivado da URL de origem. O `--server` precisa ser
URL `http` ou `https` absoluta, sem usuário, senha, query nem fragmento;
senão o comando é recusado antes de qualquer envio. No registro, item de
`servers` com variável sem default, ou que não vira URL válida (ex.: porta
`abc`), é pulado; se nenhum servir, o erro nomeia o item. No uso direto por
URL, a base é a mesma que o registro pela mesma URL daria. No uso direto por
arquivo, só o primeiro item de `servers` conta: se ele não servir, a chamada
é recusada e pede `--server`.

O endereço da chamada é o `--server`; senão o `servers` da operação; senão o
do caminho; senão o endereço base. O `servers` declarado substitui a base
inteira, inclusive o prefixo, mas só na mesma origem (esquema, host e porta):
com base `https://api.example.com/v1` e `/v2` declarado, a chamada vai para
`https://api.example.com/v2`. Em outra origem a chamada é recusada antes de
qualquer envio, e `--server` com esse endereço é o jeito de chamar, sem a
credencial da API. Numa lista, vale o primeiro item na origem da base. São
pulados: variável sem default, endereço relativo sem `/` inicial, esquema
diferente de `http` e `https`, usuário ou senha, query ou fragmento. `show`,
`--help` e `--dry-run` mostram o endereço ou a recusa.

`--server-var nome=valor` (repetível) e `--server-item N` escolhem, só para
aquela chamada, os valores das variáveis e o item da lista que vale (a da
operação, senão a do caminho, senão a da raiz). Sem `--server-item`, o item é
o gravado no registro, senão o que a seleção automática escolhe. Valor fora do
`enum` é recusado (comparação exata, com o nome da variável e os valores
aceitos), assim como variável que o item não declara. O resultado precisa
ficar na origem (esquema, host e porta) do endereço base: em outra origem a
chamada é recusada antes de qualquer envio, com ou sem credencial, e a
mensagem mostra o endereço e indica `--server` ou o registro da API com outro
nome e essa escolha. No uso direto (arquivo ou URL), a comparação é com a base
que esse uso tem sem as flags. `--server` não combina com elas. Quando a lista
tem mais de um item ou alguma variável, `show` e `--help` numeram os itens e
listam, por variável, o default, o `enum` e a primeira linha da descrição,
marcando o item e os valores em vigor.

```bash
gh openapi acme orders list --server-var version=v2 --dry-run
```

Um nome registrado vence
um arquivo de mesmo nome (`./nome` usa o arquivo). Referências `$ref`
externas só são seguidas dentro da origem da spec (mesmo esquema, host e
porta, ou arquivos sob a pasta da spec), também no uso direto por caminho ou
URL; redirecionada para outra pasta, é recusada (os relativos dela
resolveriam errado). Duas referências externas com o mesmo nome ficam as
duas na cópia registrada.
