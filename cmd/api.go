package cmd

import (
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/0xHackerSpace/gh-openapi/internal/registry"
	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/spf13/pflag"
)

const apiUsage = `usage: gh openapi api <add|list|show|remove|refresh|login|logout|status>
  api add <name> <source> [--server URL | --server-item N --server-var name=value...] [--force] [--yes]
  api list
  api show <name>
  api remove <name>
  api refresh <name> [--yes]
  api login <name> [--scheme NAME]
  api login <name> --web --client-id ID [--issuer URL | --auth-url URL --token-url URL] [--scope SCOPE]... [--scheme NAME]
  api logout <name>
  api status [<name>]`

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
		return fmt.Errorf("unknown subcommand %q\n%s", spec.NoUser(args[0]), apiUsage)
	}
}

func apiAdd(args []string, out io.Writer) error {
	fs := pflag.NewFlagSet("api add", pflag.ContinueOnError)
	server := fs.String("server", "", "set the base URL for calls (default: spec servers or the source)")
	force := fs.Bool("force", false, "replace an existing registration")
	yes := fs.Bool("yes", false, "confirm deleting the login credential when the origin changes")
	sf := addServerFlags(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 2 {
		return errors.New("usage: gh openapi api add <name> <source> [--server URL | --server-item N --server-var name=value...] [--force] [--yes]")
	}
	choice, err := sf.serverChoice(*server)
	if err != nil {
		return err
	}
	name := fs.Arg(0)
	if err := registry.ValidNewName(name); err != nil {
		return err
	}
	old, err := registry.Get(name)
	// Registro ilegível com --force é substituído, como antes; conta como
	// existente para a credencial antiga passar pela mesma confirmação.
	exists := err == nil || (*force && !errors.Is(err, registry.ErrNotRegistered))
	if err != nil && !exists && !errors.Is(err, registry.ErrNotRegistered) {
		return err
	}
	if exists && !*force {
		return fmt.Errorf("API `%s` is already registered; use --force to replace it", name)
	}
	e, warnings, total, err := registry.Prepare(name, fs.Arg(1), *server, choice)
	if err != nil {
		return err
	}
	stale := false
	if exists {
		var msg string
		if msg, stale = staleCredential(name, oldBase(old), e.Base); stale && !*yes {
			ok, err := confirm(out, "Warning: "+msg+". Save?")
			if err != nil {
				return fmt.Errorf("%s: confirm with --yes (nothing was written)", msg)
			}
			if !ok {
				return errors.New("registration canceled; nothing was written")
			}
		}
	}
	if err := registry.Save(e); err != nil {
		return err
	}
	fmt.Fprintf(out, "API `%s` registered.\n\n", e.Name)
	printEntry(out, e)
	switch {
	case !exists:
		// Registro novo nunca recupera credencial que sobrou (SPEC-003-31).
		dropCredential(out, name, " (left over from a previous registration)")
	case stale:
		dropCredential(out, name, "; log in again")
	}
	printWarnings(out, warnings, total)
	return warnAliases(out, e.Name)
}

func apiList(args []string, out io.Writer) error {
	const usage = "usage: gh openapi api list"
	if err := helpFlag(args, out, usage); err != nil {
		return err
	}
	if len(args) != 0 {
		return errors.New(usage)
	}
	entries, err := registry.List()
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		fmt.Fprintln(out, "No APIs registered (use gh openapi api add).")
		return nil
	}
	warnMCPRegistry()
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "NAME\tTITLE\tSOURCE\tBASE URL")
	for _, e := range entries {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", e.Name, line(e.Title), line(e.Source), line(e.Base))
	}
	return w.Flush()
}

func apiShow(args []string, out io.Writer) error {
	const usage = "usage: gh openapi api show <name>"
	if err := helpFlag(args, out, usage); err != nil {
		return err
	}
	if len(args) != 1 {
		return errors.New(usage)
	}
	e, err := registry.Get(args[0])
	if err != nil {
		return err
	}
	if e.Name == "mcp" {
		warnMCPRegistry()
	}
	printEntry(out, e)
	printRequirements(out, e)
	return printAliases(out, e.Name)
}

// printRequirements lista os requisitos de segurança distintos da spec
// registrada (SPEC-016-31), sem consultar chaveiro nem variáveis.
func printRequirements(out io.Writer, e *registry.Entry) {
	doc, err := spec.LoadSnapshot([]byte(e.Spec))
	if err != nil {
		return
	}
	reqs := credential.AllRequirements(doc)
	if len(reqs) == 0 {
		return
	}
	fmt.Fprintln(out, "Security requirements (schemes joined by + go together):")
	for _, r := range reqs {
		fmt.Fprintf(out, "  %s\n", r.Label())
	}
}

func apiRemove(args []string, out io.Writer) error {
	const usage = "usage: gh openapi api remove <name>"
	if err := helpFlag(args, out, usage); err != nil {
		return err
	}
	if len(args) != 1 {
		return errors.New(usage)
	}
	aliases, err := registry.Aliases(args[0])
	if err != nil {
		return err
	}
	if err := registry.Remove(args[0]); err != nil {
		return err
	}
	fmt.Fprintf(out, "API `%s` removed.\n", args[0])
	if aliases != nil {
		fmt.Fprintf(out, "Alias file %s deleted.\n", registry.AliasFile(args[0]))
	}
	dropCredential(out, args[0], "")
	return nil
}

func apiRefresh(args []string, out io.Writer) error {
	fs := pflag.NewFlagSet("api refresh", pflag.ContinueOnError)
	yes := fs.Bool("yes", false, "confirm the change of origin (scheme, host or port) of the base URL and deleting the login credential")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("usage: gh openapi api refresh <name> [--yes]")
	}
	old, err := registry.Get(fs.Arg(0))
	if err != nil {
		return err
	}
	server := ""
	if old.BaseFrom == registry.BaseInformado {
		server = old.Base
		// Base gravada antes da regra do #68 (query ou fragmento).
		if err := spec.CheckServer(server); err != nil {
			return fmt.Errorf("the registered base no longer follows the --server rule (%w); register again with api add --force --server (the registration was not changed)", err)
		}
	}
	var choice spec.ServerChoice
	if old.ServerChosen {
		// Item e valores juntos, conferidos como no api add; nunca pula de
		// item (SPEC-011-15, 16; decisão 2 do plano).
		choice = old.Choice()
	}
	e, warnings, total, err := registry.Prepare(old.Name, old.Source, server, choice)
	if err != nil {
		var ce *registry.ChoiceError
		if errors.As(err, &ce) {
			return fmt.Errorf("%w; the server choice of the registration no longer applies: register again with api add --force and the new --server-item/--server-var (the registration was not changed)", err)
		}
		return fmt.Errorf("%w (the registration was not changed)", err)
	}

	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	diff := func(label, a, b string) {
		if a == b {
			fmt.Fprintf(w, "%s:\t%s\t(unchanged)\n", label, a)
		} else {
			fmt.Fprintf(w, "%s:\t%s -> %s\n", label, a, b)
		}
	}
	diff("Base URL", line(old.Base), line(e.Base))
	diff("Operations", fmt.Sprint(old.Operations), fmt.Sprint(e.Operations))
	diff("API version", line(old.APIVersion), line(e.APIVersion))
	w.Flush()

	var msgs []string
	// Esquema, host ou porta: a origem inteira (SPEC-007-11, D1), em toda
	// versão e com ou sem credencial.
	if oldOrigin, newOrigin := credential.OriginOf(old.Base), credential.OriginOf(e.Base); oldOrigin != newOrigin {
		msgs = append(msgs, fmt.Sprintf("the base URL origin changes from %s to %s", line(oldOrigin), line(newOrigin)))
	}
	credMsg, stale := staleCredential(old.Name, old.Base, e.Base)
	if stale {
		msgs = append(msgs, credMsg)
	}
	if len(msgs) > 0 && !*yes {
		msg := strings.Join(msgs, "; ")
		ok, err := confirm(out, "\nWarning: "+msg+". Save?")
		if err != nil {
			return fmt.Errorf("%s: confirm with --yes (nothing was written)", msg)
		}
		if !ok {
			return errors.New("update canceled; nothing was written")
		}
	}
	if err := registry.Save(e); err != nil {
		return err
	}
	fmt.Fprintf(out, "\nAPI `%s` updated.\n", e.Name)
	if stale {
		dropCredential(out, e.Name, "; log in again")
	}
	printWarnings(out, warnings, total)
	return warnAliases(out, e.Name)
}

func printEntry(out io.Writer, e *registry.Entry) {
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintf(w, "Name:\t%s\n", e.Name)
	fmt.Fprintf(w, "Source:\t%s\n", line(e.Source))
	fmt.Fprintf(w, "OpenAPI:\t%s\n", line(e.OpenAPI))
	fmt.Fprintf(w, "Title:\t%s\n", line(e.Title))
	fmt.Fprintf(w, "API version:\t%s\n", line(e.APIVersion))
	fmt.Fprintf(w, "Operations:\t%d\n", e.Operations)
	fmt.Fprintf(w, "Base URL:\t%s (%s)\n", line(e.Base), baseFromLabel(e.BaseFrom))
	if e.ServerChosen { // SPEC-011-13
		fmt.Fprintf(w, "Server item:\t%d\n", e.ServerItem)
		if len(e.ServerVars) > 0 {
			names := make([]string, 0, len(e.ServerVars))
			for k := range e.ServerVars {
				names = append(names, k)
			}
			sort.Strings(names)
			for i, k := range names {
				names[i] = line(k) + "=" + line(e.ServerVars[k])
			}
			fmt.Fprintf(w, "Server variables:\t%s (--server-var)\n", strings.Join(names, ", "))
		}
	}
	fmt.Fprintf(w, "Updated at:\t%s\n", e.UpdatedAt.Local().Format(time.DateTime))
	w.Flush()
	if registry.Insecure(e.Source) {
		fmt.Fprintln(out, "\nWarning: the source uses http:// (no TLS); the spec may have been tampered with in transit.")
	}
}

func printWarnings(out io.Writer, warnings []string, total int) {
	if total == 0 {
		return
	}
	fmt.Fprintf(out, "\nValidation warnings (%d of %d; the spec was registered anyway):\n", len(warnings), total)
	for _, w := range warnings {
		fmt.Fprintf(out, "  - %s\n", line(w))
	}
}

// printAliases diz se há arquivo de apelidos, onde fica, quantos valem e
// quais entradas foram recusadas (SPEC-002-20).
func printAliases(out io.Writer, name string) error {
	file := registry.AliasFile(name)
	if data, err := registry.Aliases(name); err != nil || data == nil {
		fmt.Fprintf(out, "Aliases:      none (create %s)\n", file)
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
	fmt.Fprintf(out, "Aliases:      %s (%d valid)\n", file, n)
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
		fmt.Fprint(out, "\nWarning:")
		writeProblems(out, name, problems)
		fmt.Fprintln(out)
	}
	return nil
}

// baseFromLabel traduz para exibição os valores gravados em base_from (que seguem em português no registro).
func baseFromLabel(v string) string {
	switch v {
	case registry.BaseInformado:
		return "from --server"
	case registry.BaseOrigem:
		return "from source"
	}
	return v
}

// oldBase é a URL base do registro anterior; "" quando ele não se lê.
func oldBase(old *registry.Entry) string {
	if old == nil {
		return ""
	}
	return old.Base
}
