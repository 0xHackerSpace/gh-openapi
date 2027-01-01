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

Details below; see also [SPEC-006](specs/SPEC-006-upload-arquivos/spec.md).

## Details

**File upload:** an operation whose body is `multipart/form-data` (`string`
field with `format: binary` in 3.0 or with `contentMediaType` in 3.1, alone,
with `null` or in a list) or is the whole file (`application/octet-stream`,
`image/*`, binary `text/plain`, binary `*/*`) sends files. The help, `show`
and the tool description say the format and which fields are files.
`format: binary` under a JSON media type (`application/json`, `+json`,
`text/json`) is a JSON string, not a file: any other value (except `null`
when the schema accepts null), or a file in `--input`, is refused before
sending.

```bash
gh openapi mealie recipes image update --slug cake --image photo.jpg --extension jpg
gh openapi mealie recipes create ai create --images a.jpg --images b.jpg   # list: repeated flag
cat photo.png | gh openapi mealie recipes image update --slug cake --image - --extension png
gh openapi call mealie "PUT /api/recipes/{slug}/image" -p slug=cake -f image=@photo.jpg -f extension=jpg
gh openapi call petstore uploadFile -p petId=1 --input photo.png       # whole body
gh openapi my-api splash create --input photo.bin -H "Content-Type: image/png"
```

In the generated command, each file field is a flag that takes the path
(repeatable for a list, in the order given); text fields become flags as in
JSON. In `-f`, `field=@PATH` marks a file and `field=@@text` sends the text
`@text`; a file field without `@` and `@` on a text field are refused (on a
JSON-only operation, `-f` does not change). A whole body goes through
`--input PATH`. `-` reads from standard input, once per call. Each part
carries the file name without the directory and the type declared in the spec
(`encoding.contentType` or a concrete `contentMediaType`, other than the
generic `application/octet-stream`), otherwise the one from the extension,
otherwise `application/octet-stream`; text goes as text, a list of scalars one
part per item, an object a JSON part. A body with a wildcard type (`image/*`)
uses the type from the extension, which must fit; otherwise give `-H
"Content-Type: ..."`. Text fields are validated against the spec before any
file is opened, also in `--dry-run`, which shows each part (path, sent name,
size and type; text with the value) and never the content. An operation that
accepts JSON and multipart (NetBox) goes JSON without a file and multipart
with a file; in Swagger 2.0 `formData`, it never goes JSON (only the form
types of `consumes` count, see [Swagger 2.0](swagger2.md)). `text/json` counts as JSON. An operation that accepts multipart and
`application/x-www-form-urlencoded` stays multipart, with or without a file;
a form-only body is covered in [generated commands](comandos-gerados.md).

In the tool, the file field of `body` takes the path (list: list of paths)
and, for a whole body, `body` is the path. The server only reads files inside
the directories given by `--upload-dir` (repeatable; a relative path applies to
the first):

```bash
claude mcp add mealie -- gh openapi mcp mealie --upload-dir ~/recipe-photos
```

Without `--upload-dir`, the upload tools exist but refuse files, without
reading anything or calling the API. A path outside the directory (absolute, `..`,
a symbolic link that leaves it, or an absolute link, even pointing inside) is
refused with the same error whether or not the file exists; directory, pipe,
socket and device are also refused, without hanging. `--upload-dir` refuses at
startup an empty path, the root, the home directory and everything above it,
`/proc`, `/sys`, `/dev` and a directory that contains the `gh` configuration
(where its token lives), comparing the path and the directory's identity. The
directory is opened at startup: swapping it for a link afterwards does not change
the target. Hard links and mount points inside the directory are not detected:
authorize a directory containing only what may be sent. No tool input changes the
directory, limit or header.

Upload limits and time: the total upload size per call is limited to 100 MiB in the
CLI (`--max-upload N`, in MiB, from 1 to 1024; `--openapi-max-upload` if the
operation already has that name; only works with a file) and a fixed 20 MiB in the
tool; above that, nothing is sent. The body is built in memory (about the size
of the files). With a file, sending fails after 30 s without progress; the
response must arrive within 30 s after the upload finishes; the whole call,
10 min; nothing is resent. An upload with a file never follows a redirect, even on the same origin: the call
fails with the destination. Text-only multipart follows the time and redirect
of the other calls. The credential follows the usual rules (pinned origin,
`gh` token).
