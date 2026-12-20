# File upload

**English** · [Português](upload.pt-BR.md)

An operation whose body is `multipart/form-data` with a binary field, or a whole
file (`application/octet-stream`, `image/*` and similar), uploads files. The
help, `show` and the tool description say which fields are files.

```bash
gh openapi mealie recipes image update --slug cake --image photo.jpg --extension jpg
gh openapi mealie recipes create ai create --images a.jpg --images b.jpg   # list: repeat the flag
cat photo.png | gh openapi mealie recipes image update --slug cake --image - --extension png
gh openapi call mealie "PUT /api/recipes/{slug}/image" -p slug=cake -f image=@photo.jpg -f extension=jpg
gh openapi call petstore uploadFile -p petId=1 --input photo.png       # whole-file body
```

- In `-f`, `field=@PATH` marks a file and `field=@@text` sends the text
  `@text`. A whole-file body goes through `--input PATH`; `-` reads from
  standard input.
- `--dry-run` shows each part (path, name, size, type), never the content.
- Limit: 100 MiB in the CLI (`--max-upload N`, in MiB) and 20 MiB in the tool.
  An upload with a file never follows a redirect.
- In the MCP tool, the server only reads files inside the directories given by
  `--upload-dir`:

  ```bash
  claude mcp add mealie -- gh openapi mcp mealie --upload-dir ~/recipe-photos
  ```

  A path outside the directory is refused. Authorize a directory that holds only
  what may be uploaded.

See the [README](../README.md) and [SPEC-006](specs/SPEC-006-upload-arquivos/spec.md).
