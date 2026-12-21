package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
	"unicode"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/0xHackerSpace/gh-openapi/internal/keystore"
	"github.com/0xHackerSpace/gh-openapi/internal/oauth"
	"github.com/0xHackerSpace/gh-openapi/internal/registry"
	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/cli/go-gh/v2/pkg/term"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/spf13/pflag"
	xterm "golang.org/x/term"
)

// ttyIn e readPassword são trocáveis em teste: a leitura sem eco só existe
// com a entrada num terminal.
var (
	ttyIn        = func() bool { return term.IsTerminal(os.Stdin) }
	readPassword = func() ([]byte, error) { return xterm.ReadPassword(int(os.Stdin.Fd())) }
)

// saveCredential e deleteCredential são trocáveis em teste: o chaveiro
// simulado não falha só em parte da gravação.
var (
	saveCredential   = keystore.Save
	deleteCredential = keystore.Delete
)

// effective é a credencial da API registrada (variável, senão chaveiro);
// nil quando o argumento não é registro. Fora do --dry-run, o login pelo
// navegador vencido ou a vencer é renovado antes (SPEC-008-25); o
// --dry-run nunca fala com o provedor nem grava no chaveiro.
func effective(reg *registry.Entry, doc *openapi3.T, dry bool) (*credential.Credential, error) {
	if reg == nil {
		return nil, nil
	}
	c, _, err := keystore.Effective(reg, doc)
	if err != nil || dry {
		return c, err
	}
	// shortcut: no MCP a renovação usa este contexto, não o da tool (a
	// assinatura de Options.Auth não muda); passar o da tool se precisar.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return oauth.Ensure(ctx, c)
}

// authHint diz de onde vem a credencial; header é o do -H de exemplo.
func authHint(api, header string) string {
	return fmt.Sprintf("use gh openapi api login %s, the %s variable or -H \"%s: ...\"", api, credential.EnvName(api), header)
}

// requiredScheme é o primeiro esquema enviável que a operação exige.
func requiredScheme(doc *openapi3.T, op *openapi3.Operation) (credential.Scheme, bool) {
	sendable, _ := credential.Schemes(doc)
	for _, s := range sendable {
		if credential.Requires(doc, op, s) {
			return s, true
		}
	}
	return credential.Scheme{}, false
}

// registered lê o registro e o instantâneo da spec de uma API.
func registered(name string) (*registry.Entry, *openapi3.T, error) {
	e, err := registry.Get(name)
	if err != nil {
		return nil, nil, err
	}
	doc, err := spec.LoadSnapshot([]byte(e.Spec))
	if err != nil {
		return nil, nil, fmt.Errorf("registration of %q: %w", name, err)
	}
	return e, doc, nil
}

// apiLogin grava a credencial da API no chaveiro, presa à origem do
// endereço base (SPEC-003-01 a 07, 14, 15, 39). Nada é gravado até o fim.
func apiLogin(args []string, out io.Writer) error {
	fs := pflag.NewFlagSet("api login", pflag.ContinueOnError)
	fs.SetOutput(stderr)
	want := fs.String("scheme", "", "use this securitySchemes scheme")
	var w webFlags
	fs.BoolVar(&w.on, "web", false, "log in through the browser (OAuth2 with PKCE)")
	fs.StringVar(&w.clientID, "client-id", "", "set the client_id of the public client App Registration")
	fs.StringVar(&w.issuer, "issuer", "", "use this OIDC issuer URL for discovery")
	fs.StringVar(&w.auth, "auth-url", "", "use this authorization URL")
	fs.StringVar(&w.token, "token-url", "", "use this token URL")
	fs.StringArrayVar(&w.scopes, "scope", nil, "request this scope (repeatable)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New(loginUsage)
	}
	name := fs.Arg(0)
	if w.on {
		return apiLoginWeb(out, name, *want, w)
	}
	for _, f := range []string{"client-id", "issuer", "auth-url", "token-url", "scope"} {
		if fs.Changed(f) {
			return fmt.Errorf("--%s only applies with --web; nothing was written", f)
		}
	}
	e, doc, err := registered(name)
	if err != nil {
		return err
	}
	s, err := chooseScheme(out, doc, *want)
	if err != nil {
		return err
	}
	origin, allowHTTP, err := baseOrigin(out, name, e)
	if err != nil {
		return err
	}
	if err := keystore.Probe(); err != nil {
		return fmt.Errorf("%v: nothing was written; use the %s environment variable", err, credential.EnvName(name))
	}
	value, err := readToken(out, name)
	if err != nil {
		return err
	}
	c := credential.Credential{API: name, Value: value, Source: "login", Scheme: s, Origin: origin, AllowHTTP: allowHTTP}
	if err := saveCredential(c); errors.Is(err, keystore.ErrLeftover) {
		warnEnv(out, name)
		return err // já diz o que ficou gravado
	} else if err != nil {
		return fmt.Errorf("%v: nothing was written; use the %s environment variable", err, credential.EnvName(name))
	}
	fmt.Fprintf(out, "Credential for %s saved in the keychain (scheme %s), pinned to %s.\n", name, line(s.Label()), origin)
	warnEnv(out, name)
	return nil
}

// warnEnv avisa que a variável da API, se definida, vale sobre o login.
func warnEnv(out io.Writer, name string) {
	if keystore.Env(name) != "" {
		fmt.Fprintf(out, "Warning: the %s variable is set and takes precedence over the keychain.\n", credential.EnvName(name))
	}
}

const loginUsage = "usage: gh openapi api login <name> [--scheme NAME] (the token comes from the terminal or standard input)\n" +
	"     gh openapi api login <name> --web --client-id ID [--issuer URL | --auth-url URL --token-url URL] [--scope SCOPE]... [--scheme NAME]"

// baseOrigin é a origem do endereço base a que a credencial fica presa; http
// fora de loopback só com confirmação no terminal (SPEC-003-39).
func baseOrigin(out io.Writer, name string, e *registry.Entry) (string, bool, error) {
	origin := credential.OriginOf(e.Base)
	u, err := url.Parse(e.Base)
	if err != nil || origin == "" {
		return "", false, fmt.Errorf("invalid base URL in the registration of %s", name)
	}
	if u.Scheme == "https" || credential.Loopback(u.Hostname()) {
		return origin, false, nil
	}
	msg := fmt.Sprintf("the base URL of %s is http outside loopback: the credential would be sent unencrypted to %s", name, origin)
	ok, err := confirm(out, "Warning: "+msg+". Continue?")
	if err != nil {
		return "", false, fmt.Errorf("%s; confirm in the terminal (nothing was written)", msg)
	}
	if !ok {
		return "", false, errors.New("login canceled; nothing was written")
	}
	return origin, true, nil
}

// chooseScheme escolhe o esquema: --scheme, o único enviável, ou pergunta
// no terminal.
func chooseScheme(out io.Writer, doc *openapi3.T, want string) (credential.Scheme, error) {
	sendable, refused := credential.Schemes(doc)
	return pickScheme(out, sendable, refused, want)
}

// pickScheme é chooseScheme sobre uma lista já filtrada.
func pickScheme(out io.Writer, sendable []credential.Scheme, refused []string, want string) (credential.Scheme, error) {
	var names []string
	for _, s := range sendable {
		names = append(names, s.Label())
	}
	if want != "" {
		for _, s := range sendable {
			if s.Name == want {
				return s, nil
			}
		}
		for _, r := range refused {
			if strings.HasPrefix(r, want+" (") {
				return credential.Scheme{}, fmt.Errorf("the scheme %s is not sent by this extension; nothing was written", line(r))
			}
		}
		return credential.Scheme{}, fmt.Errorf("the spec does not declare the scheme %q; supported: %s", line(want), line(strings.Join(names, ", ")))
	}
	switch {
	case len(sendable) == 0:
		return credential.Scheme{}, fmt.Errorf("the spec only declares schemes that this extension does not send: %s; nothing was written", line(strings.Join(refused, ", ")))
	case len(sendable) == 1:
		return sendable[0], nil
	case !isTerminal():
		return credential.Scheme{}, fmt.Errorf("the spec declares more than one supported scheme (%s): choose with --scheme; nothing was written", line(strings.Join(names, ", ")))
	}
	fmt.Fprintln(out, "Authentication schemes in the spec:")
	for i, s := range sendable {
		fmt.Fprintf(out, "  %d. %s (%s in %s)\n", i+1, line(s.Label()), s.Kind, line(s.Header))
	}
	fmt.Fprint(out, "Which one to use? ")
	n, err := strconv.Atoi(strings.TrimSpace(readLine(input())))
	if err != nil || n < 1 || n > len(sendable) {
		return credential.Scheme{}, errors.New("invalid choice; nothing was written")
	}
	return sendable[n-1], nil
}

// readToken lê o token sem eco no terminal, ou da entrada padrão até o fim.
// Os erros nunca repetem o valor.
func readToken(out io.Writer, name string) (string, error) {
	var b []byte
	var err error
	if ttyIn() {
		fmt.Fprintf(out, "Token for %s (not shown while typing): ", name)
		b, err = readPassword()
		fmt.Fprintln(out)
	} else {
		b, err = io.ReadAll(input())
	}
	if err != nil {
		return "", errors.New("could not read the token; nothing was written")
	}
	v := strings.TrimSpace(string(b))
	switch {
	case v == "":
		return "", errors.New("empty token; nothing was written")
	case strings.IndexFunc(v, unicode.IsControl) >= 0:
		return "", errors.New("the token has a control character (e.g. a line break in the middle); nothing was written")
	}
	return v, nil
}

// apiLogout apaga a credencial da API do chaveiro (SPEC-003-29, 30).
func apiLogout(args []string, out io.Writer) error {
	const usage = "usage: gh openapi api logout <name>"
	if err := helpFlag(args, out, usage); err != nil {
		return err
	}
	if len(args) != 1 {
		return errors.New(usage)
	}
	name := args[0]
	if err := registry.ValidName(name); err != nil {
		return err
	}
	old, _ := keystore.Load(name)
	had, err := deleteCredential(name)
	switch {
	case errors.Is(err, keystore.ErrLeftover): // devolvido no fim, depois dos avisos
	case err != nil:
		return fmt.Errorf("%v: nothing was deleted", err)
	case had:
		fmt.Fprintf(out, "Credential for %s deleted from the keychain.\n", name)
	default:
		fmt.Fprintf(out, "There was no credential for %s in the keychain.\n", name)
	}
	if old != nil && old.OAuth != nil {
		fmt.Fprintln(out, "The browser login tokens remain valid at the provider until they expire (there is no revocation).")
	}
	if keystore.Env(name) != "" {
		fmt.Fprintf(out, "Warning: the %s variable is set and still applies.\n", credential.EnvName(name))
	}
	return err
}

// apiStatus mostra, por API, de onde vem a credencial, o esquema e a
// origem presa; nunca o valor (SPEC-003-10, 27, 28).
func apiStatus(args []string, out io.Writer) error {
	const usage = "usage: gh openapi api status [<name>]"
	if err := helpFlag(args, out, usage); err != nil {
		return err
	}
	var entries []*registry.Entry
	switch len(args) {
	case 0:
		var err error
		if entries, err = registry.List(); err != nil {
			return err
		}
		if len(entries) == 0 {
			fmt.Fprintln(out, "No APIs registered (use gh openapi api add).")
			return nil
		}
	case 1:
		e, err := registry.Get(args[0])
		if err != nil {
			return err
		}
		entries = []*registry.Entry{e}
	default:
		return errors.New(usage)
	}
	for i, e := range entries {
		if i > 0 {
			fmt.Fprintln(out)
		}
		printStatus(out, e)
	}
	return nil
}

func printStatus(out io.Writer, e *registry.Entry) {
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	defer w.Flush()
	env := credential.EnvName(e.Name)
	fmt.Fprintf(w, "API:\t%s\n", e.Name)
	doc, err := spec.LoadSnapshot([]byte(e.Spec))
	if err != nil {
		fmt.Fprintf(w, "Credential:\tunknown (unreadable registration)\n")
		return
	}
	c, st, err := keystore.Effective(e, doc)
	switch {
	case err != nil:
		fmt.Fprintf(w, "Credential:\tunreadable item in the keychain (log in again)\n")
	case c != nil && c.Source == "env" && st.Ignored:
		fmt.Fprintf(w, "Credential:\t%s variable (the keychain also has one, ignored)\n", env)
	case c != nil && c.Source == "env":
		fmt.Fprintf(w, "Credential:\t%s variable\n", env)
	case c != nil && c.OAuth != nil:
		fmt.Fprintf(w, "Credential:\tkeychain (browser login)\n")
	case c != nil:
		fmt.Fprintf(w, "Credential:\tkeychain\n")
	case keystore.Env(e.Name) != "":
		fmt.Fprintf(w, "Credential:\t%s variable set, but the spec has no supported scheme\n", env)
	case st.SchemeMissing:
		fmt.Fprintf(w, "Credential:\tkeychain, with the scheme %s that the spec no longer sends (log in again)\n", line(st.Stored.Scheme.Label()))
	default:
		fmt.Fprintf(w, "Credential:\tnone (gh openapi api login %s or %s)\n", e.Name, env)
	}
	if c != nil && c.OAuth != nil {
		printOAuth(w, c.OAuth)
	}
	if c != nil {
		fmt.Fprintf(w, "Scheme:\t%s (%s in %s)\n", line(c.Scheme.Label()), c.Scheme.Kind, line(c.Scheme.Header))
		fmt.Fprintf(w, "Pinned origin:\t%s\n", c.Origin)
		if c.AllowHTTP {
			fmt.Fprintf(w, "http:\tconfirmed at login (unencrypted)\n")
		} else if u, err := url.Parse(c.Origin); err == nil && u.Scheme != "https" && !credential.Loopback(u.Hostname()) {
			why := "log in and confirm http"
			if c.Source == "env" {
				why = "the variable is never sent over http outside loopback"
			}
			fmt.Fprintf(w, "Sent:\tno (http outside loopback; %s)\n", why)
		}
	}
	cur := st.Current
	if c != nil && c.Origin != cur {
		cur += " (differs: log in again)"
	}
	fmt.Fprintf(w, "Current origin:\t%s\n", cur)
	if st.Unavailable {
		fmt.Fprintf(w, "Keychain:\tunavailable\n")
	}
}

// staleCredential diz se a API tem credencial no chaveiro presa a origem
// diferente da de newBase, com a frase da confirmação (SPEC-003-22).
// Chaveiro indisponível conta como sem credencial: a gravada, se houver,
// continua presa à origem antiga e não vai à nova.
func staleCredential(name, newBase string) (string, bool) {
	c, err := keystore.Load(name)
	if err != nil || c == nil {
		return "", false
	}
	if o := credential.OriginOf(newBase); c.Origin != o {
		return fmt.Sprintf("the base URL origin changes from %s to %s: the login credential for %s will be deleted from the keychain", c.Origin, o, name), true
	}
	return "", false
}

// dropCredential apaga a credencial da API e diz na saída.
func dropCredential(out io.Writer, name, why string) {
	had, err := deleteCredential(name)
	switch {
	case errors.Is(err, keystore.ErrLeftover):
		fmt.Fprintf(out, "Warning: %v.\n", err)
	case err != nil:
		fmt.Fprintf(out, "Warning: %v; the login credential for %s, if any, was not deleted (use gh openapi api logout %s afterwards).\n", err, name, name)
	case had:
		fmt.Fprintf(out, "Login credential for %s deleted from the keychain%s.\n", name, why)
	}
}
