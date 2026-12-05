// Package cmd concentra os comandos da extensão. Fica separado do main
// para ser testável sem executar o processo.
package cmd

import (
	"fmt"
	"io"
)

const usageText = `gh openapi — consulta APIs descritas por uma especificação OpenAPI

Uso:
  gh openapi list <spec> [--tag T] [--filter TEXTO]
  gh openapi show <spec> <operationId | "METHOD /path">
  gh openapi call <spec> <operationId | "METHOD /path"> [flags]
  gh openapi help

<spec> é um arquivo local ou uma URL http(s) (JSON ou YAML, OpenAPI 3.x).

call:
  -p, --param nome=valor   parâmetro de path, query ou header (repetível)
  -f, --field chave=valor  campo do corpo JSON (repetível; valor JSON ou texto)
      --input arquivo      corpo da requisição de um arquivo ('-' = stdin)
  -H, --header K:V         header extra (repetível)
      --server URL         sobrescreve o servidor da spec
      --dry-run            mostra a requisição sem enviar

O token do gh vai só por https e só para o host dele: github.com e seus
subdomínios (ex.: api.github.com, com o token de github.com) ou um host que o
gh conhece (configurado no gh ou em GH_HOST). http e outros hosts não recebem
o token; um redirect que o levaria para http, outro host ou subdomínio não é
seguido. Para outra API, use -H "Authorization: ...".
`

// Run executa a extensão com os argumentos (sem o nome do binário).
func Run(args []string, out io.Writer) error {
	if len(args) == 0 {
		_, err := fmt.Fprint(out, usageText)
		return err
	}
	rest := args[1:]
	switch args[0] {
	case "list":
		return list(rest, out)
	case "show":
		return show(rest, out)
	case "call":
		return call(rest, out)
	case "help", "-h", "--help":
		_, err := fmt.Fprint(out, usageText)
		return err
	default:
		return fmt.Errorf("comando desconhecido %q (use 'gh openapi help')", args[0])
	}
}
