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

	"github.com/IanOliv/gh-openapi/internal/credential"
	"github.com/IanOliv/gh-openapi/internal/invoke"
	"github.com/IanOliv/gh-openapi/internal/mcpserver"
	"github.com/IanOliv/gh-openapi/internal/registry"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const mcpHelp = `uso: gh openapi mcp <api>

Serve as operações de uma API registrada como tools MCP, pela entrada e
saída padrão, até o cliente fechar a conexão. Uma API por processo; para
várias APIs, uma entrada por API no cliente. Só API registrada (não arquivo
nem URL).

Cada operação é uma tool com o nome do comando gerado (ou do apelido) com
"_" no lugar de espaço e hífen (gh openapi mealie recipes list ->
recipes_list); nome acima de 64 caracteres é encurtado de forma estável
(veja "Tool MCP:" em gh openapi show ou no --help do comando). GET, HEAD e
OPTIONS são só leitura; DELETE, PUT e PATCH são destrutivos; POST não. A
tool valida os valores como o comando gerado e envia DELETE sem perguntar:
a proteção é a anotação no cliente.

A credencial vem do api login ou da variável GH_OPENAPI_TOKEN_<NOME>, com as
mesmas regras dos comandos; nunca é entrada de tool. Login e logout valem
na chamada seguinte, sem reiniciar. Spec e apelidos são lidos ao iniciar.

Exemplo (Claude Code):
  claude mcp add mealie -- gh openapi mcp mealie
`

// mcpCmd é gh openapi mcp <api>: serve pela entrada e saída padrão. out
// nunca é usado fora da ajuda (a saída padrão é só do protocolo).
func mcpCmd(args []string, out io.Writer) error {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		_, err := fmt.Fprint(out, mcpHelp)
		return err
	}
	if len(args) != 1 {
		warnMCPRegistry()
		return errors.New("uso: gh openapi mcp <api> (veja gh openapi mcp --help)")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return ServeMCP(ctx, args[0], &mcp.StdioTransport{}, stderr)
}

// ServeMCP serve a API registrada api pelo transporte t até o cliente
// fechar ou ctx acabar. Avisos vão para errw; nada vai para a saída padrão
// além do que o transporte escreve.
func ServeMCP(ctx context.Context, api string, t mcp.Transport, errw io.Writer) error {
	if registry.ValidName(api) != nil {
		return fmt.Errorf("%q não é nome de API: use o nome de uma API registrada (gh openapi api list)", line(api))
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
		b.WriteString("aviso:")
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
	auth := func() (*credential.Credential, error) {
		mu.Lock()
		defer mu.Unlock()
		return effective(reg, doc)
	}
	srv := mcpserver.New(mcpserver.Options{API: api, Version: version(), Doc: doc, Base: base, Catalog: c, Auth: auth})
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
const mcpRenameHint = `aviso: a API registrada como "mcp" perdeu os comandos gerados; registre-a com outro nome (gh openapi api add <novo> <origem>) e remova "mcp"`

// warnMCPRegistry avisa no stderr quando existe registro chamado mcp.
func warnMCPRegistry() {
	if _, err := registry.Get("mcp"); err == nil {
		fmt.Fprintln(stderr, mcpRenameHint)
	}
}
