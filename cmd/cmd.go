// Package cmd concentra os comandos da extensão. Fica separado do main
// para ser testável sem executar o processo.
package cmd

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/0xHackerSpace/gh-openapi/internal/registry"
	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/spf13/pflag"
)

const usageText = `gh openapi — query APIs described by an OpenAPI specification

Usage:
  gh openapi init [FILE] [--title TEXT] [--server URL] [--component NAME]... [--force]
  gh openapi <api> <resource...> <verb> [flags]
  gh openapi list <spec> [--tag T] [--filter TEXT]
  gh openapi show <spec> <operationId | "METHOD /path">
  gh openapi component:schemas <spec> [NAME]
  gh openapi call <spec> <operationId | "METHOD /path"> [flags]
  gh openapi api <add|list|show|remove|refresh|login|logout|status> ...
  gh openapi mcp <api> [--upload-dir DIR]...
  gh openapi help

<spec> is the name of a registered API, a local file or an http(s) URL
(JSON or YAML; Swagger 2.0, OpenAPI 3.0 or 3.1). A registered name wins over
a file with the same name; use ./name for the file. External references
($ref) are only followed within the spec's origin.

Swagger 2.0: the base comes from host, basePath and schemes (https if
listed, otherwise http; without schemes, the scheme the spec was read from;
without host, its source); ws and wss do not count. A list in query, header,
path and formData is serialized per collectionFormat (csv when absent). formData with a
file is a multipart upload; formData without a file is sent as
application/x-www-form-urlencoded.

init (writes a minimal OpenAPI 3.1 YAML template; default file openapi.yaml,
default --title "My API", default --server https://api.example.com; refuses
to overwrite an existing file without --force; does not register the API):
  gh openapi init --help

component:schemas (the schemas in components.schemas): without NAME, lists
them with their title or the first line of their description; with NAME,
shows type, composition, fields (type, required, constraints, first line of
the description) and the operations that use it.
  gh openapi component:schemas --help

api (registrations by name, kept in the gh configuration):
  api add <name> <source> [--server URL] [--force] [--yes]
          [--server-item N] [--server-var name=value]...
                           registers the spec and pins the base URL of calls;
                           --server-item and --server-var choose the item and
                           the variable values of the spec servers (enum
                           checked); api show and api refresh keep the choice
  api list                 lists the registered APIs
  api show <name>          shows the details of an API
  api remove <name>        removes the registration
  api refresh <name> [--yes]
                           rereads the source and shows what changed before
                           writing; a change in the origin of the base URL
                           (scheme, host or port) asks for confirmation and
                           deletes the credential
  api login <name> [--scheme NAME]
                           stores the credential in the system keychain; the
                           token comes from the terminal (no echo) or from
                           standard input
  api login <name> --web --client-id ID [--issuer URL | --auth-url URL
            --token-url URL] [--scope SCOPE]... [--scheme NAME]
                           browser login (OAuth2 authorization code with
                           PKCE, redirect to http://127.0.0.1:<port>/callback);
                           public client only (App Registration without a
                           secret).
                           URLs: the flags, otherwise the authorizationCode
                           flow or the openIdConnectUrl of the scheme; ones
                           from the spec and outside the API's origin ask for
                           confirmation in the terminal.
                           Scopes: --scope, otherwise those of the flow;
                           offline_access is added if the discovery lists it.
                           The token is refreshed automatically before sending
                           (CLI and MCP, never in --dry-run); if the refresh
                           fails, log in again.
                           Requires the system keychain
  api logout <name>        deletes the credential from the keychain (the
                           browser login is not revoked at the provider)
  api status [<name>]      where the credential comes from, scheme and origin
                           (never the value)

Generated commands (registered APIs only): each operation becomes a command
with the words of the path plus a verb (list, get, create, update, patch,
delete; bulk-<verb> on the collection), e.g.: gh openapi mealie recipes list.
  gh openapi <api> [<resource...>] --help   lists the commands of each level
  gh openapi <api> <command> --help         operation, flags and body fields
Each parameter and scalar body field becomes a flag (perPage -> --per-page);
those without a flag (name clashes with a fixed flag, object/list values, or
readOnly fields) are passed with -p name=value and -f key=value. The help and
show list, for each one, the type, the constraints in short form (format,
pattern, minimum/maximum, length, items, default...) and the first line of
the description, cut at 80 characters. The fixed flags are those of call, plus --yes and --help.
Aliases: <gh config>/openapi/apis/<api>.aliases, one line per alias,
"<words> = <operationId | METHOD /path>"; the alias replaces the generated
name. api show shows the file and the refused entries.

Parameter and body values are validated against the spec before sending,
also in --dry-run, in generated commands and in call; validation cannot be
skipped. DELETE asks for confirmation in the terminal; --yes sends without
asking and, without a terminal, is required.

Address of the call: --server; otherwise the servers of the operation;
otherwise those of its path; otherwise the base URL. The servers of the
operation or path only count in the same origin (scheme, host and port) as
the base URL; in another origin the call is refused before sending, and
--server with that address is how to call it (without the API credential).
show, --help and --dry-run show the address or the refusal.
--server-var name=value and --server-item N (call and generated commands)
choose the item and the variable values of the servers list that applies,
for this call only, and only in the origin of the base URL; another origin
is refused before sending (use --server, or register the API under another
name with that choice). show and --help number the items and list the
variables (default, enum, description) when there are several items or any
variable.

MCP server: gh openapi mcp <api> serves the registered API as MCP tools over
standard input and output (one API per process). Each operation is a tool
named after the command with "_" (recipes list -> recipes_list; above 64
characters, shortened). GET, HEAD and OPTIONS are read-only; DELETE, PUT and
PATCH, destructive. The tool validates like the command, sends DELETE without
asking and uses the credential from the login or the variable; it never
receives it as input. Upload through the tool only reads files from the
directories given by --upload-dir (without it, refused). "mcp" cannot be an API
name.
Client example:
  claude mcp add mealie -- gh openapi mcp mealie
Details: gh openapi mcp --help.

call:
  -p, --param name=value   set a path, query or header parameter (repeatable)
  -f, --field key=value    set a JSON body field (repeatable; JSON value or text)
      --input file         read the request body from a file ('-' = stdin)
  -H, --header K:V         add a header (repeatable)
      --server URL         override the server (from the spec or the registration) for this call only;
                           it also wins over the servers of the operation or path
      --server-var name=value
                           set a variable of the servers list that applies (repeatable)
      --server-item N      use the item N (from 1) of the servers list that applies
      --dry-run            show the request without sending it
      --yes                send DELETE without asking
      --paginate           follow the pages indicated by the API (pageable
                           GET operation: the spec declares next or the Link
                           header); the output is a list with only the items,
                           the summary goes to stderr
      --max-pages N        page limit (default 100; only works with --paginate)
      --max-items N        item limit (default 10000; only works with --paginate)
      --max-upload N       total upload size limit per call, in MiB
                           (default 100, from 1 to 1024)

File upload (multipart/form-data body or whole file): in multipart,
-f field=@PATH indicates a file ('-' = standard input, once per call) and
-f field=@@text sends the text "@text"; pass the other fields with -f as text.
A body that is the whole file: use --input PATH; with a wildcard type
(image/*), the type comes from the extension or from -H "Content-Type: ...".
In generated commands, each file field is a flag that takes the path
(repeatable on a list). With a file, the upload fails after 30 s without
progress; the response must arrive within 30 s after the upload
finishes; the whole call, 10 min. Upload never follows a redirect, not even to the same origin, and nothing is
resent. --dry-run shows the parts (path, name, size and type), never the
content.

Form body (application/x-www-form-urlencoded): give the fields like a JSON
body (field flags, -f, or --input with a JSON object); they are validated
and then sent form-encoded per the spec's encoding. A password field
(format password, or named password, or the OAuth2 client secret field) is masked in
--dry-run and errors and is not an MCP tool input; prefer --input - to keep
it off the command line.

Each request times out after 30 s and reads at most 10 MiB of response;
nothing is resent. With --paginate, each page goes to the API's origin
with the same credential rules; a next-page link outside it stops the fetch
with an error, without sending any request there. The generated commands of a
pageable operation have the same flags (openapi-<name> if a parameter
already has the name), and the MCP tool has a paginate input.

Credential of a registered API: api login, or the variable
GH_OPENAPI_TOKEN_<NAME> (uppercase, "-" becomes "_"), which wins over the
keychain. It goes only to the origin (scheme, host and port) of the login's
base URL, on the operations whose security requires it; over http, only
loopback or with confirmation at login (the variable, never). A redirect to
another origin is not followed. Without the credential, only GET and HEAD
follow it, without the body and with only the Accept header of the call.
Only one credential is sent per call, in this order: -H on the same header,
then the API's, then the gh token.
The spec's credential header does not become a flag; in --dry-run it
appears masked with the source (login, env, -H, gh).

The gh token (only without an API credential) goes only over https. The one
for github.com goes only to github.com, api.github.com, uploads.github.com
and codeload.github.com; another host that gh knows (configured in gh or in
GH_HOST) receives its own token only at the exact host, without subdomains.
http and any other host never receive the token; a redirect that would take
it to them is not followed. For another API, use -H "Authorization: ...".
`

// Run executa a extensão com os argumentos (sem o nome do binário).
func Run(args []string, out io.Writer) error {
	// --help num FlagSet já imprimiu a ajuda: não é erro (#41).
	if err := dispatch(args, out); !errors.Is(err, pflag.ErrHelp) {
		return hideUser(args, err)
	}
	return nil
}

// helpFlag imprime o uso de um comando sem FlagSet quando há -h ou --help em
// qualquer posição, e devolve pflag.ErrHelp, que Run não trata como erro (#47).
func helpFlag(args []string, out io.Writer, usage string) error {
	if !slices.Contains(args, "-h") && !slices.Contains(args, "--help") {
		return nil
	}
	if _, err := fmt.Fprintln(out, usage); err != nil {
		return err
	}
	return pflag.ErrHelp
}

var (
	urlRe = regexp.MustCompile(`(?i)https?:/`)
	// O esquema pode ter uma barra só: filepath.Clean junta as duas.
	urlUserRe = regexp.MustCompile(`(?is)https?:/+(.+@)`)
	// Numa URL válida, o usuário vai só até o fim do host: "@" no caminho não
	// é senha.
	validUserRe = regexp.MustCompile(`(?i)https?://([^/?#]+@)`)
)

// hideUser tira do erro o usuário e a senha das URLs dos argumentos. Fica num
// ponto só porque qualquer argumento pode voltar no erro, também nos do pflag
// e do sistema (SPEC-001-56).
func hideUser(args []string, err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	for _, a := range args {
		re := urlUserRe
		if i := urlRe.FindStringIndex(a); i != nil && spec.CheckURL(a[i[0]:]) == nil {
			re = validUserRe
		}
		for _, m := range re.FindAllStringSubmatch(a, -1) {
			for _, user := range []string{m[1], line(m[1])} {
				quoted := strconv.Quote(user)
				msg = strings.ReplaceAll(msg, user, "xxxxx@")
				msg = strings.ReplaceAll(msg, quoted[1:len(quoted)-1], "xxxxx@")
			}
		}
	}
	if msg == err.Error() {
		return err
	}
	return errors.New(msg)
}

func dispatch(args []string, out io.Writer) error {
	if len(args) == 0 {
		_, err := fmt.Fprint(out, usageText)
		return err
	}
	rest := args[1:]
	switch args[0] {
	case "init":
		return initCmd(rest, out)
	case "list":
		return list(rest, out)
	case "show":
		return show(rest, out)
	case "component:schemas":
		return componentSchemas(rest, out)
	case "call":
		return call(rest, out)
	case "api":
		return apiCmd(rest, out)
	case "mcp":
		return mcpCmd(rest, out)
	case "help", "-h", "--help":
		_, err := fmt.Fprint(out, usageText)
		return err
	default:
		// Uma API registrada vira grupo de comandos; caminho ou URL nunca é
		// nome válido (SPEC-002-06).
		if registry.ValidName(args[0]) == nil {
			_, err := registry.Get(args[0])
			if err == nil {
				return runAPI(args[0], rest, out)
			}
			if !errors.Is(err, registry.ErrNotRegistered) {
				return err
			}
		}
		return fmt.Errorf("unknown command %q (use 'gh openapi help')", spec.NoUser(args[0]))
	}
}
