package oauth

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/cli/go-gh/v2/pkg/config"
)

// OpenBrowser abre a URL no navegador padrão; os testes o trocam pelo
// navegador simulado (nunca abrem navegador de verdade).
var OpenBrowser = open

// open segue a ordem do gh: GH_BROWSER, a chave browser da configuração do
// gh, BROWSER; sem lançador, o abridor do sistema. Sem shell: a URL vai
// como argumento único. Sem go-gh/pkg/browser, que traria dois módulos ao
// go.sum (SPEC-008-40).
func open(u string) error {
	launcher := os.Getenv("GH_BROWSER")
	if launcher == "" {
		if cfg, _ := config.Read(nil); cfg != nil {
			launcher, _ = cfg.Get([]string{"browser"})
		}
	}
	if launcher == "" {
		launcher = os.Getenv("BROWSER")
	}
	// shortcut: lançador dividido por espaço, sem aspas (o gh usa shlex);
	// trocar se alguém precisar de aspas.
	args := strings.Fields(launcher)
	if len(args) == 0 {
		switch runtime.GOOS {
		case "darwin":
			args = []string{"open"}
		case "windows":
			args = []string{"rundll32", "url.dll,FileProtocolHandler"}
		default:
			args = []string{"xdg-open"}
		}
	}
	path, err := exec.LookPath(args[0])
	if err != nil {
		return fmt.Errorf("lançador %s não encontrado", args[0])
	}
	cmd := exec.Command(path, append(args[1:], u)...)
	cmd.Stdout, cmd.Stderr = nil, nil
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("lançador %s não abriu: %v", args[0], err)
	}
	go cmd.Wait()
	return nil
}
