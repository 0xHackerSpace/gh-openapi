// Package cmd concentra os comandos da extensão. Fica separado do main
// para ser testável sem executar o processo.
package cmd

import (
	"fmt"
	"io"

	"github.com/cli/go-gh/v2/pkg/api"
)

// Run executa a extensão com os argumentos (sem o nome do binário).
func Run(args []string, out io.Writer) error {
	if len(args) == 0 {
		return usage(out)
	}
	switch args[0] {
	case "whoami":
		return whoami(out)
	case "help", "-h", "--help":
		return usage(out)
	default:
		return fmt.Errorf("comando desconhecido %q (use 'gh openapi help')", args[0])
	}
}

func usage(out io.Writer) error {
	_, err := fmt.Fprint(out, `gh openapi — extensão do gh CLI

Uso:
  gh openapi <comando>

Comandos:
  whoami   mostra o usuário autenticado (exemplo de chamada à API)
  help     mostra esta ajuda
`)
	return err
}

func whoami(out io.Writer) error {
	client, err := api.DefaultRESTClient()
	if err != nil {
		return err
	}
	var resp struct{ Login string }
	if err := client.Get("user", &resp); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "autenticado como %s\n", resp.Login)
	return err
}
