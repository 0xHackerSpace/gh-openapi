package cmd

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/0xHackerSpace/gh-openapi/internal/registry"
	"github.com/spf13/pflag"
)

const apiUsage = `uso: gh openapi api <add|list|show|remove|refresh|login|logout|status>
  api add <nome> <origem> [--server URL] [--force] [--yes]
  api list
  api show <nome>
  api remove <nome>
  api refresh <nome> [--yes]
  api login <nome> [--scheme NOME]
  api login <nome> --web --client-id ID [--issuer URL | --auth-url URL --token-url URL] [--scope ESCOPO]... [--scheme NOME]
  api logout <nome>
  api status [<nome>]`

func apiCmd(args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New(apiUsage)
	}
	rest := args[1:]
	switch args[0] {
	case "help", "-h", "--help":
		_, err := fmt.Fprintln(out, apiUsage)
		return err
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
	case "login":
		return apiLogin(rest, out)
	case "logout":
		return apiLogout(rest, out)
	case "status":
		return apiStatus(rest, out)
	default:
		return fmt.Errorf("subcomando desconhecido %q\n%s", args[0], apiUsage)
	}
}

func apiAdd(args []string, out io.Writer) error {
	fs := pflag.NewFlagSet("api add", pflag.ContinueOnError)
	server := fs.String("server", "", "endereço base das chamadas (padrão: servers da spec ou a origem)")
	force := fs.Bool("force", false, "substitui um registro existente")
	yes := fs.Bool("yes", false, "confirma apagar a credencial de login quando a origem muda")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 2 {
		return errors.New("uso: gh openapi api add <nome> <origem> [--server URL] [--force] [--yes]")
	}
	name := fs.Arg(0)
	if err := registry.ValidNewName(name); err != nil {
		return err
	}
	_, err := registry.Get(name)
	// Registro ilegível com --force é substituído, como antes; conta como
	// existente para a credencial antiga passar pela mesma confirmação.
	exists := err == nil || (*force && !errors.Is(err, registry.ErrNotRegistered))
	if err != nil && !exists && !errors.Is(err, registry.ErrNotRegistered) {
		return err
	}
	if exists && !*force {
		return fmt.Errorf("API `%s` já está registrada; use --force para substituir", name)
	}
	e, warnings, total, err := registry.Prepare(name, fs.Arg(1), *server)
	if err != nil {
		return err
	}
	stale := false
	if exists {
		var msg string
		if msg, stale = staleCredential(name, e.Base); stale && !*yes {
			ok, err := confirm(out, "Atenção: "+msg+". Gravar?")
			if err != nil {
				return fmt.Errorf("%s: confirme com --yes (nada foi gravado)", msg)
			}
			if !ok {
				return errors.New("registro cancelado; nada foi gravado")
			}
		}
	}
	if err := registry.Save(e); err != nil {
		return err
	}
	fmt.Fprintf(out, "API `%s` registrada.\n\n", e.Name)
	printEntry(out, e)
	switch {
	case !exists:
		// Registro novo nunca recupera credencial que sobrou (SPEC-003-31).
		dropCredential(out, name, " (sobra de um registro anterior)")
	case stale:
		dropCredential(out, name, "; faça login de novo")
	}
	printWarnings(out, warnings, total)
	return warnAliases(out, e.Name)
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
	warnMCPRegistry()
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "NOME\tTÍTULO\tORIGEM\tENDEREÇO BASE")
	for _, e := range entries {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", e.Name, line(e.Title), line(e.Source), line(e.Base))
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
	if e.Name == "mcp" {
		warnMCPRegistry()
	}
	printEntry(out, e)
	return printAliases(out, e.Name)
}

func apiRemove(args []string, out io.Writer) error {
	if len(args) != 1 {
		return errors.New("uso: gh openapi api remove <nome>")
	}
	aliases, err := registry.Aliases(args[0])
	if err != nil {
		return err
	}
	if err := registry.Remove(args[0]); err != nil {
		return err
	}
	fmt.Fprintf(out, "API `%s` removida.\n", args[0])
	if aliases != nil {
		fmt.Fprintf(out, "Arquivo de apelidos %s apagado.\n", registry.AliasFile(args[0]))
	}
	dropCredential(out, args[0], "")
	return nil
}

func apiRefresh(args []string, out io.Writer) error {
	fs := pflag.NewFlagSet("api refresh", pflag.ContinueOnError)
	yes := fs.Bool("yes", false, "confirma a mudança de origem (esquema, host ou porta) do endereço base e apagar a credencial de login")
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
	diff("Endereço base", line(old.Base), line(e.Base))
	diff("Operações", fmt.Sprint(old.Operations), fmt.Sprint(e.Operations))
	diff("Versão da API", line(old.APIVersion), line(e.APIVersion))
	w.Flush()

	var msgs []string
	// Esquema, host ou porta: a origem inteira (SPEC-007-11, D1), em toda
	// versão e com ou sem credencial.
	if oldOrigin, newOrigin := credential.OriginOf(old.Base), credential.OriginOf(e.Base); oldOrigin != newOrigin {
		msgs = append(msgs, fmt.Sprintf("a origem do endereço base muda de %s para %s", line(oldOrigin), line(newOrigin)))
	}
	credMsg, stale := staleCredential(old.Name, e.Base)
	if stale {
		msgs = append(msgs, credMsg)
	}
	if len(msgs) > 0 && !*yes {
		msg := strings.Join(msgs, "; ")
		ok, err := confirm(out, "\nAtenção: "+msg+". Gravar?")
		if err != nil {
			return fmt.Errorf("%s: confirme com --yes (nada foi gravado)", msg)
		}
		if !ok {
			return errors.New("atualização cancelada; nada foi gravado")
		}
	}
	if err := registry.Save(e); err != nil {
		return err
	}
	fmt.Fprintf(out, "\nAPI `%s` atualizada.\n", e.Name)
	if stale {
		dropCredential(out, e.Name, "; faça login de novo")
	}
	printWarnings(out, warnings, total)
	return warnAliases(out, e.Name)
}

func printEntry(out io.Writer, e *registry.Entry) {
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintf(w, "Nome:\t%s\n", e.Name)
	fmt.Fprintf(w, "Origem:\t%s\n", line(e.Source))
	fmt.Fprintf(w, "OpenAPI:\t%s\n", line(e.OpenAPI))
	fmt.Fprintf(w, "Título:\t%s\n", line(e.Title))
	fmt.Fprintf(w, "Versão da API:\t%s\n", line(e.APIVersion))
	fmt.Fprintf(w, "Operações:\t%d\n", e.Operations)
	fmt.Fprintf(w, "Endereço base:\t%s (%s)\n", line(e.Base), e.BaseFrom)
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
		fmt.Fprintf(out, "  - %s\n", line(w))
	}
}

// printAliases diz se há arquivo de apelidos, onde fica, quantos valem e
// quais entradas foram recusadas (SPEC-002-20).
func printAliases(out io.Writer, name string) error {
	file := registry.AliasFile(name)
	if data, err := registry.Aliases(name); err != nil || data == nil {
		fmt.Fprintf(out, "Apelidos:       nenhum (crie %s)\n", file)
		return err
	}
	_, _, c, problems, err := apiCatalog(name)
	if err != nil {
		return err
	}
	n := 0
	for _, e := range c.Entries {
		if e.Alias {
			n++
		}
	}
	fmt.Fprintf(out, "Apelidos:       %s (%d válidos)\n", file, n)
	writeProblems(out, name, problems)
	if len(problems) > 0 {
		fmt.Fprintln(out)
	}
	return nil
}

// warnAliases avisa, depois de gravar o registro, as entradas de apelido
// que a spec nova recusa (SPEC-002-21). O arquivo não é alterado.
func warnAliases(out io.Writer, name string) error {
	if data, err := registry.Aliases(name); err != nil || data == nil {
		return err
	}
	_, _, _, problems, err := apiCatalog(name)
	if err != nil {
		return err
	}
	if len(problems) > 0 {
		fmt.Fprint(out, "\nAviso:")
		writeProblems(out, name, problems)
		fmt.Fprintln(out)
	}
	return nil
}
