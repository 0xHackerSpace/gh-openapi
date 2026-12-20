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

Veja o [README](../README.pt-BR.md) e a [SPEC-006](specs/SPEC-006-upload-arquivos/spec.md).
