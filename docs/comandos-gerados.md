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
- `show` lists the spec's examples below each parameter, body media type and
  body field (a parameter's or media type's own examples win over the
  schema's); `--help` does not. Examples are never sent and never change the
  validation; there is no flag to fill the body from an example.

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

Details below; see also [SPEC-002](specs/SPEC-002-comandos-gerados/spec.md).

## Details

**Generated commands:** each operation of a registered API becomes a command,
built at run time from the stored spec (no code is generated). The name is the
words of the path, without the prefix common to all of them (in Mealie,
`/api`), plus a verb: `list`, `get`, `create`, `update`, `patch`, `delete`,
and `bulk-<verb>` for PUT, PATCH and DELETE on the collection when the item
has the same method. Collisions get `-by-<parameter>` and, if needed, a
numeric suffix.

```bash
gh openapi mealie --help                         # resources
gh openapi mealie recipes --help                 # commands of the resource
gh openapi mealie recipes list --per-page 10     # GET /api/recipes?perPage=10
gh openapi mealie recipes create --name Cake     # authenticates with the login (below)
gh openapi mealie recipes patch --slug cake --description "carrot"
gh openapi mealie recipes delete --slug cake     # asks first; --yes skips
```

Each path, query and header parameter becomes a lowercase, hyphenated flag
(`perPage` becomes `--per-page`), and so does each top-level scalar field of
the JSON body (including `string|null`; `null` becomes null). Object or list
fields, bodies that are not objects, and parameters or fields named like a
fixed flag (or a field named like a parameter, such as `slug` in
`recipes update`) go through `-p name=value`, `-f key=value` or `--input`; the
command help says which. The fixed flags are those of `call` (`-p`, `-f`,
`--input`, `-H`, `--server`, `--dry-run`) plus `--yes` and `--help`. Boolean
flag: `--x` sends `true` and `--x=false` sends `false`. `show` for a
registered API also shows the generated command (`Command: gh openapi <api> ...`).
`multipart/form-data` bodies are uploads (see the [upload guide](upload.md)).
Operations with another body format have a command and help, but refuse to
send; GET and DELETE where that body is optional are sent without a body when
none is given.

Two parameters with the same name in different places (e.g. query `x` and
header `x`) each get `--<in>-<name>` (`--query-x`, `--header-x`); if that flag
is taken by a fixed flag, another parameter or a field, the parameter goes by
`-p <in>:<name>=value`, and the help says so. `-p <in>:<name>=value` (`path`,
`query` or `header`) works in any operation and in `call`; a header name
matches without case, path and query names match exactly, and a parameter
literally named `<in>:<name>` wins. Each value goes only to its own
parameter and is validated only against its schema. `-p name=value` with
such a name is refused, without sending, and the message shows the flag and
the `-p <in>:<name>=VALUE` of each one.

A header parameter named `Accept`, `Content-Type` or `Authorization` (any
case) is ignored, as OpenAPI requires: it gets no flag and no `-p` (the call
is refused without sending), and `--help` and `show` list it as ignored.
`Content-Type` comes from the body, `Authorization` from the credential, and
any of the three can go with `-H`. Two header parameters whose names differ
only in case are one header: the operation's replaces the path item's, and
two at the same level get one flag, with the first name, checked against both
schemas and required if either is.

### Form body (`application/x-www-form-urlencoded`)

A form body is given like a JSON body: top-level scalar fields are flags, the
rest goes through `-f key=value` (JSON when valid, otherwise text) or the
whole body through `--input` as a JSON object (`a=1&b=2` is refused). The
object is validated against the schema like a JSON body and only then
encoded, in field-name order, following the operation's `encoding`:

| Field | Sent as |
|---|---|
| scalar | `color=blue` (a space is `+`) |
| list, no `encoding` | `color=blue&color=black` |
| object, no `encoding` | 3.0: `R=100&G=200`; 3.1: one pair with the JSON text |
| `style: form`, `explode: false` | `color=blue,black` / `color=R,100,G,200` |
| `spaceDelimited` / `pipeDelimited` | `color=blue%20black` / `color=blue%7Cblack` |
| `deepObject` | `color%5BR%5D=100` (nested objects allowed) |
| `contentType` JSON (`application/json`, `+json`, or a comma list with one) | one pair with the JSON text |

`allowReserved: true` keeps reserved characters literal as in query
parameters (except `&`, `#`, `+`, `[` and `]`). Nesting the table does not
define, `null` inside a list or object, an invalid `style` and a name sent by
two fields are refused before sending. A `null` field counts as not given;
an empty list or object too. In Swagger 2.0, `formData` without a file is a
form body: lists follow `collectionFormat`, and an empty string needs
`allowEmptyValue: true`. The header is the declared media type (with
`charset`, when declared). When the operation also accepts JSON, JSON is
sent; with multipart, multipart.

A password field (`format: password`, or named `password` or `client_secret`,
any case) is sent by the CLI but shown as `***` in `--dry-run` and never
appears in errors; with a form body, `GH_DEBUG` does not log the request. To keep it off the command line and the shell history,
pass the body on standard input: `--input -`. The MCP tool never takes it
(see the [MCP server guide](servidor-mcp.md)). `api login` does not change:
it still takes a token you already have.

### Path parameter styles

A path parameter goes in the URL in the declared `style` (`simple`, the
default; `label`; `matrix`) and `explode`, as in the OpenAPI "Style Examples"
table. A list is given by repeating the flag (or `-p`), one item each time; an
object, as a JSON object in the flag or `-p` value, with scalar properties, in
the order given:

```sh
gh openapi shop items get --color blue --color black   # matrix: /items/;color=blue,black
gh openapi shop items get --color '{"R":100,"G":200}'  # matrix, explode: /items/;R=100;G=200
```

What is data is escaped (`;`, `,`, `/`, `?`, `#`, `%`, space, and `=` in an
object with `explode`); the style delimiters go literally. Before sending
(also in `--dry-run`), the call is refused when the style is not `simple`,
`label` or `matrix`, when the object is not JSON, is nested, repeats a
property or has a `null` property, when an item, name or value contains `.` in
`label` with `explode`, and when the value does not match the schema (each item
is checked as one item). An empty list or object counts as not given. In
`matrix`, an empty value goes as `;color`.

**Behavior change:** a value is always data. In `label`, `.blue` now goes as
`..blue`; whoever wrote the prefix by hand must drop it.

### Query parameter styles

A query parameter goes in the declared `style` (`form`, the default;
`spaceDelimited`; `pipeDelimited`; `deepObject`) and `explode`, as in the
OpenAPI "Style Examples" table. A list is given by repeating the flag (or
`-p`); an object, as a JSON object in the flag or `-p` value, sent with the
properties in the order given:

```sh
gh openapi shop items list --filter '{"status":"open","owner":"ana"}'  # form, explode: ?status=open&owner=ana
gh openapi shop items list --filter '{"status":"open"}'                # deepObject: ?filter%5Bstatus%5D=open
gh openapi shop items list --ids 1 --ids 2                             # form, no explode: ?ids=1,2
```

Separators of the style go as OpenAPI defines them (comma literal, space as
`%20`, `|` as `%7C`); data is escaped (a comma in the data goes `%2C`, a space
always `%20`), and so are the `deepObject` brackets (`%5B`, `%5D`). In
`deepObject`, an object inside an object goes as `filter[a][b]=1`. From the
command line, a value of a list without `explode` is split at the style
separator (`--ids 1,2` in `form`, `-p "ids=1 2"` in `spaceDelimited`,
`-p "ids=1|2"` in `pipeDelimited`: two items, as before); a separator inside an
item only goes through the MCP tool, as an array item. In `deepObject`,
`explode` defaults to `true`; an array given to an object parameter in the tool
is refused.

Before sending (also in `--dry-run`), the call is refused when the style is not
one of the four (only when the parameter is given), when the combination is not
defined by OpenAPI (`deepObject` with a scalar, a list or `explode: false`;
`spaceDelimited` or `pipeDelimited` with an object and `explode: true`), when
the value is not a JSON object or the object flag is repeated, when a property
is `null`, an object or a list (outside `deepObject`) or a list (in
`deepObject`), when a `deepObject` property name has `[` or `]`, when a
property of a `form` object with `explode` has the name of another query
parameter of the operation (also with `--paginate`), and when the value does
not match the schema. An empty object counts as not given.

**Behavior change:** a list in query without `explode` now goes with the
literal comma and space as `%20` (`csv=1,2` instead of `csv=1%2C2`; `sp=1%202`
instead of `sp=1+2`; `pp=1%7C2` does not change), and a space in any query
value goes as `%20` instead of `+`. Servers that decode the query read the
same value; whoever compares the raw URL sees another one.

### `allowReserved` and `allowEmptyValue` in query

With `allowReserved: true`, the value of a query parameter (each list item and
each object property value) goes with the reserved characters
`: / ? @ ! $ ' ( ) * , ;` and `=` literal: `--path a/b:c` goes as
`?path=a/b:c`. `&`, `#`, `+`, `[` and `]` stay escaped, so a value never
creates another parameter or a fragment; the space goes `%20`. A `%` followed
by two hex digits goes as given (`a%2Fb` stays `a%2Fb`, and the server reads
`a/b`); any other `%` goes `%25`. The comma that separates items or properties
(`form` without `explode`) goes literal and a comma inside the data goes `%2C`.
The parameter name is always escaped. Validation sees the value as the server
reads it: `a%2Fb` is validated as `a/b`.

With `allowEmptyValue: true` (query, style `form` or absent), the parameter can
be given empty, and then goes as `name=` without checking the schema (also on
an integer, a boolean, a list, an object or a required parameter):

```sh
gh openapi shop items list --flag=      # ?flag=
gh openapi shop items list -p flag=     # same; also call -p flag=
```

A boolean flag takes the empty value only as `--flag=` (or `-p flag=`):
`--flag ""` is refused and `--flag` alone still sends `true`. A flag that is not
boolean still needs a value (`--flag` at the end of the line is an error;
`--flag ""` also sends it empty). Not giving the parameter is different from
giving it empty: it does not go. A non-empty value is validated as usual.
`--help` shows `to send it empty: --flag=` on these parameters. Without
`allowEmptyValue`, an empty value behaves as before (a text goes `flag=`; an
integer or boolean is refused). The field is ignored in `spaceDelimited`,
`pipeDelimited` and `deepObject`, and in path, header and cookie parameters.

Before sending, also under `--dry-run` and also in `call`, parameters and body
are validated against the operation's schema (required, type, `enum` and the
other constraints); if anything does not match, nothing is sent and the
message says what failed. Validation cannot be skipped: a spec header sent
with `-H` is validated too. A `readOnly` field is not required in the
request, and a `pattern` that Go's regexp does not accept (e.g. lookahead) is
left unchecked, with a warning on stderr on every call that uses it. DELETE,
in the generated command and in `call`, asks in the terminal showing the URL;
`--yes` sends without asking and is required without a terminal.

**Unions with `discriminator`:** when the JSON body (at the root, in a
property, in a list item, in an `allOf` part or inside the chosen variant of
another such union) is refused at a `oneOf` or `anyOf` that has a
`discriminator`, the message uses the value of the discriminator property. A
known value names the variant it indicates and only that variant's failing
fields, e.g. `field bark (-f bark=...): maximum string length is 3
("petType": "dog" indicates Dog)`. A missing property, a value that is not a string or an
unknown value lists the recognized values: the `mapping` keys and the
component name of each variant. The `discriminator` is only a hint: what is
accepted or refused does not change, and a body the validator accepts is sent
even if the indicated variant would reject it. A `discriminator` that cannot
be used (a `mapping` pointing outside the variants or to a missing schema, or
a variant that is not a `$ref` to `#/components/schemas`) is ignored, with a
warning on stderr on every call that uses it. The rule texts of each field
still come from the validator, and differ between 3.0 and 3.1. In 3.1 with
JSON Schema 2020-12 keywords (e.g. `const`), the validator ignores the
`discriminator`; when the indicated variant alone has no blocking problem
(e.g. only a missing `readOnly` field), the message keeps the problems the
validator reported, which can be fields of other variants, with the
indicated variant's suffix.

**Deprecated operations** are still commands. The listing and the help of the
command mark them (`[deprecated]` in listings), a deprecated parameter has
`deprecated` on its line, and every call that passes validation writes
`warning: deprecated operation: METHOD /path` on stderr, before the DELETE
question (so also when the DELETE is refused or canceled). The call itself does
not change.

**Aliases:** the optional file `<gh config>/openapi/apis/<api>.aliases` gives
an operation another name, and that name **replaces** the generated one:

```
# <alias> = <operationId | METHOD /path>
recipes list-all = GET /api/recipes
recipes new = create_one_api_recipes_post
```

Words made only of lowercase letters, digits and hyphens. An entry with an
invalid format, a nonexistent target, a repeated alias, a second entry for the
same operation, or a name equal to the generated name of another operation is
refused with the line number (`api show`, the help and the errors list it) and
the operation keeps its generated name. `api refresh` and `api add --force`
keep the file and warn about the entries that stopped applying; `api remove`
deletes the file.

The base URL is `--server` when given; otherwise the first absolute `servers`
entry of the spec; otherwise the one derived from the source URL. `--server`
must be an absolute `http` or `https` URL without a user, password, query or
fragment; otherwise the command is refused before anything is sent. When
registering, a `servers` item with a variable without a default, or that does
not become a valid URL (e.g. port `abc`), is skipped; if none is usable, the
error names the item. In direct use by URL, the base is the same one
registering that URL would give. In direct use by file, only the first
`servers` item counts: if it cannot be used, the call is refused and asks for
`--server`.

The address of a call is `--server`; otherwise the `servers` of the operation;
otherwise that of its path; otherwise the base URL. The declared `servers`
replaces the whole base, prefix included, but only in the same origin (scheme,
host and port): with base `https://api.example.com/v1` and `/v2` declared, the
call goes to `https://api.example.com/v2`. In another origin the call is
refused before anything is sent, and `--server` with that address is how to
call it, without the API credential. In a list, the first item in the origin of
the base wins. Skipped: a variable without a default, a relative address
without a leading `/`, a scheme other than `http` and `https`, a user or
password, a query or a fragment. `show`, `--help` and `--dry-run` tell the
address or the refusal.

`--server-var name=value` (repeatable) and `--server-item N` choose, for that
call only, the variable values and the item of the list that applies (the
operation's, otherwise the path's, otherwise the root's). Without
`--server-item`, the item is the one saved in the registration, otherwise the
one the automatic selection picks. A value outside the `enum` is refused
(exact match, naming the variable and the accepted values), as is a variable
the item does not declare. The result must stay in the origin (scheme, host
and port) of the base URL: in another origin the call is refused before
anything is sent, with or without a credential, and the message shows the
address and tells to use `--server` or to register the API under another name
with that choice. In direct use (file or URL), the comparison is with the base
that use has without the flags. `--server` cannot be combined with them. When
the list has more than one item or any variable, `show` and `--help` number
the items and list, for each variable, the default, the `enum` and the first
line of the description, marking the item and the values in use.

```bash
gh openapi acme orders list --server-var version=v2 --dry-run
```

A registered name wins over a file with the same name (`./name` uses the file).
External `$ref` references are only followed inside the spec's origin (same
scheme, host and port, or files under the spec's directory), also in direct use
by path or URL; if redirected to another directory, it is refused (its relative
references would resolve wrongly). Two external references with the same name
both stay in the registered copy.
