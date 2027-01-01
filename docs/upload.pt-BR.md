# Upload de arquivos

[English](upload.md) · **Português**

Operação cujo corpo é `multipart/form-data` com campo binário, ou o arquivo
inteiro (`application/octet-stream`, `image/*` e similares), envia arquivos. A
ajuda, `show` e a descrição da tool dizem quais campos são arquivo.

```bash
gh openapi mealie recipes image update --slug bolo --image foto.jpg --extension jpg
gh openapi mealie recipes create ai create --images a.jpg --images b.jpg   # lista: flag repetida
cat foto.png | gh openapi mealie recipes image update --slug bolo --image - --extension png
gh openapi call mealie "PUT /api/recipes/{slug}/image" -p slug=bolo -f image=@foto.jpg -f extension=jpg
gh openapi call petstore uploadFile -p petId=1 --input foto.png       # corpo inteiro
```

- No `-f`, `campo=@CAMINHO` indica arquivo e `campo=@@texto` envia o texto
  `@texto`. Corpo inteiro vai por `--input CAMINHO`; `-` lê da entrada padrão.
- `--dry-run` mostra cada parte (caminho, nome, tamanho, tipo), nunca o
  conteúdo.
- Teto: 100 MiB na CLI (`--max-upload N`, em MiB) e 20 MiB na tool. Upload com
  arquivo nunca segue redirect.
- Na tool MCP, o servidor só lê arquivos dentro das pastas dadas por
  `--upload-dir`:

  ```bash
  claude mcp add mealie -- gh openapi mcp mealie --upload-dir ~/fotos-receitas
  ```

  Caminho fora da pasta é recusado. Autorize uma pasta só com o que pode ser
  enviado.

Detalhes abaixo; veja também a [SPEC-006](specs/SPEC-006-upload-arquivos/spec.md).

## Detalhes

**Upload de arquivos:** operação cujo corpo é `multipart/form-data` (campo
`string` com `format: binary` na 3.0 ou com `contentMediaType` na 3.1,
sozinho, com `null` ou em lista) ou é o arquivo inteiro
(`application/octet-stream`, `image/*`, `text/plain` binário, `*/*`
binário) envia arquivos. A ajuda, `show` e a descrição da tool dizem o
formato e quais campos são arquivo.
`format: binary` num media type JSON (`application/json`, `+json`,
`text/json`) é uma string JSON, não um arquivo: outro valor (salvo `null`,
quando o schema aceita nulo), ou um arquivo em `--input`, é recusado antes
do envio.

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
arquivo e multipart com arquivo; no `formData` do Swagger 2.0, nunca vai
JSON (só os tipos de formulário do `consumes` contam, veja
[Swagger 2.0](swagger2.pt-BR.md)). `text/json` conta como JSON. Operação que aceita multipart e
`application/x-www-form-urlencoded` segue multipart, com ou sem arquivo; o
corpo só de formulário está em [comandos gerados](comandos-gerados.pt-BR.md).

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
