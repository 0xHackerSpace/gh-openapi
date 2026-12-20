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
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/pflag"
)

const mcpHelp = `uso: gh openapi mcp <api> [--upload-dir PASTA]...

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

Upload de arquivos (multipart/form-data ou corpo inteiro): a tool recebe
o caminho do arquivo, e só lê arquivos dentro das pastas autorizadas por
--upload-dir (repetível); caminho relativo vale para a primeira. Sem
--upload-dir, as tools de upload existem mas recusam arquivo. Caminho fora
da pasta (absoluto, "..", link simbólico que sai dela, ou link absoluto,
mesmo para dentro) é recusado sem ler nada; pasta, pipe, socket e
dispositivo também. --upload-dir recusa ao iniciar a raiz, a pasta pessoal
e tudo acima dela, /proc, /sys, /dev e pasta que contém a configuração do
gh. Hard link e ponto de montagem dentro da pasta não são detectados:
autorize uma pasta só com o que pode ser enviado. O total de arquivos de
uma chamada tem teto de 20 MiB, fixo. Com arquivo, o envio falha se ficar
30 s sem progresso; a resposta tem 30 s depois do envio; a chamada inteira,
10 min; upload nunca segue redirect.

Exemplo (Claude Code):
  claude mcp add mealie -- gh openapi mcp mealie
  claude mcp add mealie -- gh openapi mcp mealie --upload-dir ~/fotos-receitas
`

// mcpCmd é gh openapi mcp <api>: serve pela entrada e saída padrão. out
// nunca é usado fora da ajuda (a saída padrão é só do protocolo).
func mcpCmd(args []string, out io.Writer) error {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		_, err := fmt.Fprint(out, mcpHelp)
		return err
	}
	fs := pflag.NewFlagSet("mcp", pflag.ContinueOnError)
	fs.SetOutput(io.Discard)
	dirs := fs.StringArray("upload-dir", nil, "")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("%v (veja gh openapi mcp --help)", err)
	}
	if fs.NArg() != 1 {
		warnMCPRegistry()
		return errors.New("uso: gh openapi mcp <api> [--upload-dir PASTA]... (veja gh openapi mcp --help)")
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
		return effective(reg, doc, false) // renova sem navegador nem pergunta (SPEC-008-31)
	}
	opts := mcpserver.Options{API: api, Version: version(), Doc: doc, Base: base, Catalog: c, Auth: auth}
	if dirs != nil {
		opts.Files, opts.Dirs = dirs, dirs.Paths()
		fmt.Fprintf(errw, "upload pela tool: arquivos só de %s (caminho relativo = %s); teto de %s por chamada\n",
			line(strings.Join(dirs.Paths(), ", ")), line(dirs.Paths()[0]), invoke.Size(invoke.ToolMaxUpload))
	} else {
		fmt.Fprintln(errw, "upload pela tool desligado: sem --upload-dir")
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
const mcpRenameHint = `aviso: a API registrada como "mcp" perdeu os comandos gerados; registre-a com outro nome (gh openapi api add <novo> <origem>) e remova "mcp"`

// warnMCPRegistry avisa no stderr quando existe registro chamado mcp.
func warnMCPRegistry() {
	if _, err := registry.Get("mcp"); err == nil {
		fmt.Fprintln(stderr, mcpRenameHint)
	}
}
