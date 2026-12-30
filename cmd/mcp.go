package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/0xHackerSpace/gh-openapi/internal/files"
	"github.com/0xHackerSpace/gh-openapi/internal/invoke"
	"github.com/0xHackerSpace/gh-openapi/internal/mcpserver"
	"github.com/0xHackerSpace/gh-openapi/internal/registry"
	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/pflag"
)

const mcpHelp = `usage: gh openapi mcp <api> [--upload-dir DIR]...

Serves the operations of a registered API as MCP tools, over standard input
and output, until the client closes the connection. One API per process; for
several APIs, one entry per API in the client. Registered APIs only (not a
file or a URL).

Each operation is a tool named after the generated command (or the alias)
with "_" in place of space and hyphen (gh openapi mealie recipes list ->
recipes_list); a name above 64 characters is shortened in a stable way
(see "MCP tool:" in gh openapi show or in the command's --help). GET, HEAD
and OPTIONS are read-only; DELETE, PUT and PATCH are destructive; POST is
not. The tool validates the values like the generated command and sends
DELETE without asking: the only safeguard is the client honoring the
destructive annotation.

The servers of the operation, or of its path, replace the base URL only in the
same origin (scheme, host and port). In another origin, the tool still exists,
says so in its description and refuses the call. The tool has no input for the
address: run the command with --server, or register the API under another name
with that address in --server.

The credential comes from api login or from the variable
GH_OPENAPI_TOKEN_<NAME>, with the same rules as the commands; it is never a
tool input. Login and logout take effect on the next call, without a
restart. The spec and aliases are read at startup.

File upload (multipart/form-data or whole body): the tool receives the file
path, and only reads files inside the directories authorized by --upload-dir
(repeatable); a relative path is relative to the first one. Without
--upload-dir, the upload tools exist but refuse files. A path outside the
directory (absolute, "..", a symbolic link that leaves it, or an absolute link,
even one pointing inside) is refused without reading anything; so are a
directory, pipe, socket and device. --upload-dir refuses at startup the root,
the home directory and everything above it, /proc, /sys, /dev and a
directory that contains the gh configuration. Hard links and mount points inside the directory
are not detected: authorize a directory holding only what may be sent. The
total upload size per call is limited to 20 MiB, fixed. With a file, the upload
fails after 30 s without progress; the response must arrive within 30 s after
the upload finishes; the whole call, 10 min; upload never follows a redirect.

Example (Claude Code):
  claude mcp add mealie -- gh openapi mcp mealie
  claude mcp add mealie -- gh openapi mcp mealie --upload-dir ~/recipe-photos
`

// mcpCmd é gh openapi mcp <api>: serve pela entrada e saída padrão. out
// nunca é usado fora da ajuda (a saída padrão é só do protocolo).
func mcpCmd(args []string, out io.Writer) error {
	fs := pflag.NewFlagSet("mcp", pflag.ContinueOnError)
	fs.SetOutput(io.Discard)
	dirs := fs.StringArray("upload-dir", nil, "")
	if err := fs.Parse(args); errors.Is(err, pflag.ErrHelp) {
		_, err := fmt.Fprint(out, mcpHelp)
		return err
	} else if err != nil {
		return fmt.Errorf("%v (see gh openapi mcp --help)", err)
	}
	if fs.NArg() != 1 {
		warnMCPRegistry()
		return errors.New("usage: gh openapi mcp <api> [--upload-dir DIR]... (see gh openapi mcp --help)")
	}
	var d *files.Dirs
	if len(*dirs) > 0 {
		var err error
		if d, err = files.NewDirs(*dirs); err != nil {
			return err
		}
		defer d.Close()
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return ServeMCP(ctx, fs.Arg(0), &mcp.StdioTransport{}, stderr, d)
}

// ServeMCP serve a API registrada api pelo transporte t até o cliente
// fechar ou ctx acabar. Avisos vão para errw; nada vai para a saída padrão
// além do que o transporte escreve. dirs são as pastas de onde as tools
// podem ler arquivos de upload; nil: nenhuma (SPEC-006-13).
func ServeMCP(ctx context.Context, api string, t mcp.Transport, errw io.Writer, dirs *files.Dirs) error {
	if registry.ValidName(api) != nil {
		return fmt.Errorf("%q is not an API name: use the name of a registered API (gh openapi api list)", line(spec.NoUser(api)))
	}
	if _, err := registry.Get(api); err != nil {
		if errors.Is(err, registry.ErrNotRegistered) {
			warnMCPRegistry()
		}
		return err
	}
	doc, reg, c, problems, err := apiCatalog(api)
	if err != nil {
		return err
	}
	if len(problems) > 0 {
		var b strings.Builder
		b.WriteString("warning:")
		writeProblems(&b, api, problems)
		fmt.Fprintln(errw, b.String())
	}
	base, err := invoke.Base(doc, reg.Base, "")
	if err != nil {
		return err
	}
	// O chaveiro é lido a cada chamada, sob trava: chamadas de tool podem
	// ser simultâneas e o mock da go-keyring não tem trava.
	var mu sync.Mutex
	creds := func() (*credential.Set, error) {
		mu.Lock()
		defer mu.Unlock()
		set, err := credentials(reg, doc, false)
		if set != nil && set.Renew != nil {
			renew := set.Renew // renova sem navegador nem pergunta (SPEC-008-31)
			set.Renew = func(c *credential.Credential) (*credential.Credential, error) {
				mu.Lock()
				defer mu.Unlock()
				return renew(c)
			}
		}
		return set, err
	}
	opts := mcpserver.Options{API: api, Version: version(), Doc: doc, Base: base, Stored: reg.Choice(), Catalog: c, Set: creds}
	if dirs != nil {
		opts.Files, opts.Dirs = dirs, dirs.Paths()
		fmt.Fprintf(errw, "upload through the tool: files only from %s (relative path = %s); limit of %s per call\n",
			line(strings.Join(dirs.Paths(), ", ")), line(dirs.Paths()[0]), invoke.Size(invoke.ToolMaxUpload))
	} else {
		fmt.Fprintln(errw, "upload through the tool is off: no --upload-dir")
	}
	srv := mcpserver.New(opts)
	err = srv.Run(ctx, t)
	if err == nil || errors.Is(err, io.EOF) || errors.Is(err, context.Canceled) || errors.Is(err, mcp.ErrConnectionClosed) {
		return nil
	}
	return err
}

// version é a versão do módulo no binário ("(devel)" fora de release).
func version() string {
	if bi, ok := debug.ReadBuildInfo(); ok {
		return bi.Main.Version
	}
	return ""
}

// mcpRenameHint é o aviso de um registro antigo chamado mcp (SPEC-004-04).
const mcpRenameHint = `warning: the API registered as "mcp" lost its generated commands; register it under another name (gh openapi api add <new> <source>) and remove "mcp"`

// warnMCPRegistry avisa no stderr quando existe registro chamado mcp.
func warnMCPRegistry() {
	if _, err := registry.Get("mcp"); err == nil {
		fmt.Fprintln(stderr, mcpRenameHint)
	}
}
