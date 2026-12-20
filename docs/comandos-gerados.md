# Generated commands and aliases

**English** · [Português](comandos-gerados.pt-BR.md)

Each operation of a registered API becomes a command, built at run time from the
stored spec (no code is generated). The name is the words of the path, without
the prefix common to all of them, plus a verb: `list`, `get`, `create`,
`update`, `patch`, `delete` and `bulk-<verb>`. Collisions get `-by-<parameter>`
and, if needed, a numeric suffix.

```bash
gh openapi mealie --help                         # resources
gh openapi mealie recipes --help                 # commands of the resource
gh openapi mealie recipes list --per-page 10     # GET /api/recipes?perPage=10
gh openapi mealie recipes create --name Cake
gh openapi mealie recipes delete --slug cake     # asks; --yes skips
```

- Path, query and header parameters become lowercase, hyphenated flags
  (`perPage` becomes `--per-page`); so do top-level scalar fields of the JSON
  body, except `readOnly` ones. The rest goes through `-p name=value`,
  `-f key=value` or `--input`.
- The command's `--help` shows, for each flag, the type, `required`, the
  constraints in short form and the first line of the description (cut at 80
  characters); see [Component schemas](schemas.md).
- Before sending (also in `--dry-run`), parameters and body are validated
  against the operation's schema; if anything does not match, nothing is sent.
- DELETE asks in the terminal; `--yes` skips it and is required without a
  terminal.
- `show` on a registered API prints the generated command.

## Aliases

The optional file `<gh config>/openapi/apis/<api>.aliases` gives an operation
another name, and that name replaces the generated one:

```
# <alias> = <operationId | METHOD /path>
recipes browse = GET /api/recipes
recipes new = create_one_api_recipes_post
```

Words use only lowercase letters, digits and hyphens. An invalid entry is
refused with its line number and the operation keeps the generated name.

See the [README](../README.md) and [SPEC-002](specs/SPEC-002-comandos-gerados/spec.md).
