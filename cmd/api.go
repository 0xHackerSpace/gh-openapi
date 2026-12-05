package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/IanOliv/gh-openapi/internal/registry"
	"github.com/cli/go-gh/v2/pkg/term"
	"github.com/spf13/pflag"
)

const apiUsage = `uso: gh openapi api <add|list|show|remove|refresh>
  api add <nome> <origem> [--server URL] [--force]
  api list
  api show <nome>
  api remove <nome>
  api refresh <nome> [--yes]`

func apiCmd(args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New(apiUsage)
	}
	rest := args[1:]
	switch args[0] {
	case "add":
		return apiAdd(rest, out)
	case "list":
		return apiList(rest, out)
	case "show":
		return apiShow(rest, out)
	case "remove":
		return apiRemove(rest, out)
	case "refresh":
		return apiRefresh(rest, out)
	default:
		return fmt.Errorf("subcomando desconhecido %q\n%s", args[0], apiUsage)
	}
}

func apiAdd(args []string, out io.Writer) error {
	fs := pflag.NewFlagSet("api add", pflag.ContinueOnError)
	server := fs.String("server", "", "endereço base das chamadas (padrão: servers da spec ou a origem)")
	force := fs.Bool("force", false, "substitui um registro existente")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 2 {
		return errors.New("uso: gh openapi api add <nome> <origem> [--server URL] [--force]")
	}
	name := fs.Arg(0)
	if !*force {
		_, err := registry.Get(name)
		if err == nil {
			return fmt.Errorf("API `%s` já está registrada; use --force para substituir", name)
		}
		if !errors.Is(err, registry.ErrNotRegistered) {
			return err
		}
	}
	e, warnings, total, err := registry.Prepare(name, fs.Arg(1), *server)
	if err != nil {
		return err
	}
	if err := registry.Save(e); err != nil {
		return err
	}
	fmt.Fprintf(out, "API `%s` registrada.\n\n", e.Name)
	printEntry(out, e)
	printWarnings(out, warnings, total)
	return nil
}

func apiList(args []string, out io.Writer) error {
	if len(args) != 0 {
		return errors.New("uso: gh openapi api list")
	}
	entries, err := registry.List()
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		fmt.Fprintln(out, "Nenhuma API registrada (use gh openapi api add).")
		return nil
	}
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "NOME\tTÍTULO\tORIGEM\tENDEREÇO BASE")
	for _, e := range entries {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", e.Name, e.Title, e.Source, e.Base)
	}
	return w.Flush()
}

func apiShow(args []string, out io.Writer) error {
	if len(args) != 1 {
		return errors.New("uso: gh openapi api show <nome>")
	}
	e, err := registry.Get(args[0])
	if err != nil {
		return err
	}
	printEntry(out, e)
	return nil
}

func apiRemove(args []string, out io.Writer) error {
	if len(args) != 1 {
		return errors.New("uso: gh openapi api remove <nome>")
	}
	if err := registry.Remove(args[0]); err != nil {
		return err
	}
	fmt.Fprintf(out, "API `%s` removida.\n", args[0])
	return nil
}

func apiRefresh(args []string, out io.Writer) error {
	fs := pflag.NewFlagSet("api refresh", pflag.ContinueOnError)
	yes := fs.Bool("yes", false, "confirma a mudança de host do endereço base")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("uso: gh openapi api refresh <nome> [--yes]")
	}
	old, err := registry.Get(fs.Arg(0))
	if err != nil {
		return err
	}
	server := ""
	if old.BaseFrom == registry.BaseInformado {
		server = old.Base
	}
	e, warnings, total, err := registry.Prepare(old.Name, old.Source, server)
	if err != nil {
		return fmt.Errorf("%w (o registro não foi alterado)", err)
	}

	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	diff := func(label, a, b string) {
		if a == b {
			fmt.Fprintf(w, "%s:\t%s\t(sem mudança)\n", label, a)
		} else {
			fmt.Fprintf(w, "%s:\t%s -> %s\n", label, a, b)
		}
	}
	diff("Endereço base", old.Base, e.Base)
	diff("Operações", fmt.Sprint(old.Operations), fmt.Sprint(e.Operations))
	diff("Versão da API", old.APIVersion, e.APIVersion)
	w.Flush()

	if oldHost, newHost := host(old.Base), host(e.Base); oldHost != newHost && !*yes {
		msg := fmt.Sprintf("o host do endereço base muda de %s para %s", oldHost, newHost)
		if !term.IsTerminal(os.Stdin) || !term.IsTerminal(os.Stdout) {
			return fmt.Errorf("%s: confirme com --yes (nada foi gravado)", msg)
		}
		fmt.Fprintf(out, "\nAtenção: %s. Gravar? [s/N] ", msg)
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if a := strings.ToLower(strings.TrimSpace(line)); a != "s" && a != "sim" {
			return errors.New("atualização cancelada; nada foi gravado")
		}
	}
	if err := registry.Save(e); err != nil {
		return err
	}
	fmt.Fprintf(out, "\nAPI `%s` atualizada.\n", e.Name)
	printWarnings(out, warnings, total)
	return nil
}

func host(base string) string {
	u, err := url.Parse(base)
	if err != nil {
		return base
	}
	return u.Host
}

func printEntry(out io.Writer, e *registry.Entry) {
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintf(w, "Nome:\t%s\n", e.Name)
	fmt.Fprintf(w, "Origem:\t%s\n", e.Source)
	fmt.Fprintf(w, "OpenAPI:\t%s\n", e.OpenAPI)
	fmt.Fprintf(w, "Título:\t%s\n", e.Title)
	fmt.Fprintf(w, "Versão da API:\t%s\n", e.APIVersion)
	fmt.Fprintf(w, "Operações:\t%d\n", e.Operations)
	fmt.Fprintf(w, "Endereço base:\t%s (%s)\n", e.Base, e.BaseFrom)
	fmt.Fprintf(w, "Atualizado em:\t%s\n", e.UpdatedAt.Local().Format(time.DateTime))
	w.Flush()
	if registry.Insecure(e.Source) {
		fmt.Fprintln(out, "\nAviso: a origem usa http:// (sem TLS); a spec pode ter sido alterada no caminho.")
	}
}

func printWarnings(out io.Writer, warnings []string, total int) {
	if total == 0 {
		return
	}
	fmt.Fprintf(out, "\nAvisos de validação (%d de %d; a spec foi registrada mesmo assim):\n", len(warnings), total)
	for _, w := range warnings {
		fmt.Fprintf(out, "  - %s\n", w)
	}
}
