package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"slices"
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

// saveCredential, putCredential e deleteCredential são trocáveis em teste:
// o chaveiro simulado não falha só em parte da gravação.
var (
	saveCredential   = keystore.Save
	putCredential    = keystore.Put
	deleteCredential = keystore.Delete
)

// store grava c pela decisão 5 da SPEC-016: as credenciais de esquemas que
// vão junto do de c num requisito ficam (putCredential); sem nenhum, o
// login substitui tudo, como antes (saveCredential). dropped são os
// esquemas que saíram.
func store(out io.Writer, doc *openapi3.T, c credential.Credential) (dropped []string, err error) {
	if keep := credential.Together(doc, c.Scheme.Name); len(keep) > 0 {
		return putCredential(c, keep)
	}
	all, lerr := keystore.LoadAll(c.API)
	for _, x := range all {
		if x.Scheme.Name != c.Scheme.Name {
			dropped = append(dropped, x.Scheme.Name)
		}
	}
	if err = saveCredential(c); err == nil && lerr != nil && !errors.Is(lerr, keystore.ErrUnavailable) {
		// O item que não se lia foi trocado pelo login: nunca em silêncio.
		fmt.Fprintf(out, "Warning: the stored credential of %s could not be read and was replaced by this login.\n", c.API)
	}
	return dropped, err
}

// afterLogin diz, depois de gravar o esquema s, quais credenciais saíram
// (SPEC-016-40) e o que ainda falta nos requisitos que citam s
// (SPEC-016-04), com o login e a variável de cada um; nunca falha.
func afterLogin(out io.Writer, e *registry.Entry, doc *openapi3.T, s credential.Scheme, dropped []string) {
	for _, d := range dropped {
		fmt.Fprintf(out, "Credential for scheme %s deleted (it is never required together with %s).\n", line(credential.Scheme{Name: d}.Label()), line(s.Label()))
	}
	r, err := keystore.Resolve(e, doc)
	if err != nil {
		return
	}
	has := map[string]bool{}
	first := ""
	for i, src := range r.Sources {
		has[src.Scheme.Name] = src.Cred != nil
		if i == 0 {
			first = src.Scheme.Name
		}
	}
	for _, req := range credential.AllRequirements(doc) {
		if !slices.Contains(req.Schemes, s.Name) {
			continue
		}
		// Nunca é escolhido (SPEC-016-17): não sugerir completá-lo.
		if sameHeader(r.Sources, req) {
			fmt.Fprintf(out, "Requirement %s cannot be sent (two schemes in the same header).\n", line(req.Label()))
			continue
		}
		for _, src := range r.Sources {
			if n := src.Scheme.Name; n != s.Name && slices.Contains(req.Schemes, n) && !has[n] {
				fmt.Fprintf(out, "Requirement %s still needs: %s (%s).\n", req.Label(), line(src.Scheme.Label()), credential.Hint(e.Name, src.Scheme, true, n == first))
			}
		}
	}
}

// credentials é o conjunto de credenciais da API registrada (SPEC-016):
// por esquema, variável do esquema, da API (só o primeiro) ou chaveiro; nil
// quando o argumento não é registro ou a API não tem fonte nenhuma. Fora do
// --dry-run, Renew renova o login pelo navegador vencido ou a vencer, só o
// do requisito que a chamada usa (SPEC-008-25); o --dry-run nunca fala com
// o provedor nem grava no chaveiro.
func credentials(reg *registry.Entry, doc *openapi3.T, dry bool) (*credential.Set, error) {
	if reg == nil {
		return nil, nil
	}
	r, err := keystore.Resolve(reg, doc)
	if err != nil || !r.Any(reg.Name) {
		return nil, err
	}
	set := &credential.Set{API: reg.Name}
	for _, s := range r.Sources {
		if s.Cred != nil {
			set.Creds = append(set.Creds, s.Cred)
		}
		if len(s.Clash) > 0 {
			set.Warnings = append(set.Warnings, clashWarning(s))
		}
	}
	if !dry {
		set.Renew = func(c *credential.Credential) (*credential.Credential, error) {
			// shortcut: no MCP a renovação usa este contexto, não o da tool;
			// passar o da tool se precisar.
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			return oauth.Ensure(ctx, c)
		}
	}
	return set, nil
}

// clashWarning nomeia a variável que mais de um par (API, esquema) lê e os
// pares; nunca o valor (SPEC-016-10).
func clashWarning(s keystore.Source) string {
	return fmt.Sprintf("the variable %s is read by more than one scheme (%s): it was not used", s.Var, line(strings.Join(s.Clash, ", ")))
}

// headerHint é authHint do esquema enviável cujo header é header: o
// primeiro leva a variável da API, os outros --scheme e a variável própria
// (SPEC-016-09).
func headerHint(api string, doc *openapi3.T, header string) string {
	sendable, _ := credential.Schemes(doc)
	for i, s := range sendable {
		if strings.EqualFold(s.Header, header) {
			if i == 0 {
				return authHint(api, header)
			}
			return credential.Hint(api, s, true, false)
		}
	}
	return authHint(api, header)
}

// authHint diz de onde vem a credencial; header é o do -H de exemplo, só
// quando cabe num comando sem aspas (ressalva 2 da SPEC-016).
func authHint(api, header string) string {
	if !credential.Safe(header) {
		return fmt.Sprintf("use gh openapi api login %s or the %s variable", api, credential.EnvName(api))
	}
	return fmt.Sprintf("use gh openapi api login %s, the %s variable or -H \"%s: ...\"", api, credential.EnvName(api), header)
}

// authHelp é a parte de autenticação da ajuda de um comando gerado
// (SPEC-016-27): com um requisito de um esquema, uma linha; com mais, um
// requisito por linha, os esquemas que vão juntos unidos por "+".
func authHelp(out io.Writer, api string, doc *openapi3.T, op *openapi3.Operation) {
	reqs := credential.OpRequirements(doc, op)
	sendable, _ := credential.Schemes(doc)
	byName := map[string]credential.Scheme{}
	for _, s := range sendable {
		byName[s.Name] = s
	}
	first := ""
	if len(sendable) > 0 {
		first = sendable[0].Name
	}
	switch {
	case len(reqs) == 0:
		return
	case len(reqs) == 1 && len(reqs[0].Schemes) == 1 && len(reqs[0].Unsent) == 0:
		s := byName[reqs[0].Schemes[0]]
		if s.Name != first {
			fmt.Fprintf(out, "\nAuthentication: %s.\n", credential.Hint(api, s, true, false))
			return
		}
		hint := authHint(api, s.Header)
		if v := credential.SchemeEnvName(api, s.Name); v != "" {
			hint = strings.Replace(hint, " variable", " variable (or "+v+")", 1)
		}
		fmt.Fprintf(out, "\nAuthentication: %s.\n", hint)
		return
	}
	fmt.Fprintln(out, "\nAuthentication (any one line; schemes joined by + go together):")
	var unsent []string
	for _, req := range reqs {
		var how []string
		for _, n := range req.Schemes {
			how = append(how, line(byName[n].Label())+": "+credential.Hint(api, byName[n], true, n == first))
		}
		if len(how) == 0 {
			how = append(how, "no credential")
		}
		fmt.Fprintf(out, "  %s: %s\n", req.Label(), strings.Join(how, "; "))
		for _, u := range req.Unsent {
			if !slices.Contains(unsent, u) {
				unsent = append(unsent, u)
			}
		}
	}
	if len(unsent) > 0 {
		fmt.Fprintf(out, "Not sent by this extension (give with -p or -H): %s\n", line(strings.Join(unsent, ", ")))
	}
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
	dropped, err := store(out, doc, c)
	switch {
	case errors.Is(err, keystore.ErrLeftover):
		warnEnv(out, doc, name, s)
		return err // já diz o que ficou gravado
	case err != nil && strings.Contains(err.Error(), "nothing was written"):
		return err
	case err != nil:
		return fmt.Errorf("%v: nothing was written; use the %s environment variable", err, envFor(doc, name, s))
	}
	fmt.Fprintf(out, "Credential for %s saved in the keychain (scheme %s), pinned to %s.\n", name, line(s.Label()), origin)
	afterLogin(out, e, doc, s, dropped)
	warnEnv(out, doc, name, s)
	return nil
}

// envFor é a variável que dá a credencial do esquema s: a do esquema, ou a
// da API no bearer padrão (D3 da SPEC-016) e no primeiro enviável.
func envFor(doc *openapi3.T, name string, s credential.Scheme) string {
	sendable, _ := credential.Schemes(doc)
	if s.Name == "" || len(sendable) > 0 && sendable[0].Name == s.Name {
		return credential.EnvName(name)
	}
	return credential.SchemeEnvName(name, s.Name)
}

// warnEnv avisa que a variável do esquema s ou, no primeiro esquema
// enviável, a da API, se definida, vale sobre o login (SPEC-016-09).
func warnEnv(out io.Writer, doc *openapi3.T, name string, s credential.Scheme) {
	if v := credential.SchemeEnvName(name, s.Name); v != "" && os.Getenv(v) != "" {
		fmt.Fprintf(out, "Warning: the %s variable is set and takes precedence over the keychain.\n", v)
		return
	}
	if sendable, _ := credential.Schemes(doc); keystore.Env(name) != "" && len(sendable) > 0 && sendable[0].Name == s.Name {
		fmt.Fprintf(out, "Warning: the %s variable is set and takes precedence over the keychain.\n", credential.EnvName(name))
	}
}

const loginUsage = "usage: gh openapi api login <name> [--scheme NAME] (the token comes from the terminal or standard input)\n" +
	"     gh openapi api login <name> --web --client-id ID [--issuer URL | --auth-url URL --token-url URL] [--scope SCOPE]... [--scheme NAME]\n" +
	"One login per scheme; repeat with --scheme for schemes that go together.\n" +
	"Variables: GH_OPENAPI_TOKEN_<NAME> (first scheme) and GH_OPENAPI_TOKEN__<NAME>__<SCHEME> (each scheme)"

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
	old, _ := keystore.LoadAll(name)
	had, err := deleteCredential(name)
	var schemes []string
	web := false
	for _, c := range old {
		schemes = append(schemes, line(c.Scheme.Label()))
		web = web || c.OAuth != nil
	}
	switch {
	case errors.Is(err, keystore.ErrLeftover): // devolvido no fim, depois dos avisos
	case err != nil:
		return fmt.Errorf("%v: nothing was deleted", err)
	case had && len(schemes) > 1:
		fmt.Fprintf(out, "Credentials for %s deleted from the keychain (schemes %s).\n", name, strings.Join(schemes, ", "))
	case had && len(schemes) == 1:
		fmt.Fprintf(out, "Credential for %s deleted from the keychain (scheme %s).\n", name, schemes[0])
	case had:
		fmt.Fprintf(out, "Credential for %s deleted from the keychain.\n", name)
	default:
		fmt.Fprintf(out, "There was no credential for %s in the keychain.\n", name)
	}
	if web {
		fmt.Fprintln(out, "The browser login tokens remain valid at the provider until they expire (there is no revocation).")
	}
	// Variáveis que continuam valendo (SPEC-016-32): a da API e a de cada
	// esquema, pela spec do registro ou, sem ele, pelos esquemas gravados.
	vars := []string{credential.EnvName(name)}
	names := map[string]bool{}
	for _, c := range old {
		names[c.Scheme.Name] = true
	}
	if _, doc, rerr := registered(name); rerr == nil {
		sendable, _ := credential.Schemes(doc)
		for _, s := range sendable {
			names[s.Name] = true
		}
	}
	for n := range names {
		if v := credential.SchemeEnvName(name, n); v != "" && !slices.Contains(vars, v) {
			vars = append(vars, v)
		}
	}
	slices.Sort(vars[1:])
	for _, v := range vars {
		if os.Getenv(v) != "" {
			fmt.Fprintf(out, "Warning: the %s variable is set and still applies.\n", v)
		}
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
	fmt.Fprintf(w, "API:\t%s\n", e.Name)
	doc, err := spec.LoadSnapshot([]byte(e.Spec))
	if err != nil {
		fmt.Fprintf(w, "Credential:\tunknown (unreadable registration)\n")
		return
	}
	r, err := keystore.Resolve(e, doc)
	if err != nil {
		fmt.Fprintf(w, "Credential:\tunreadable item in the keychain (log in again)\n")
		fmt.Fprintf(w, "Current origin:\t%s\n", credential.OriginOf(e.Base))
		return
	}
	if len(r.Sources) == 0 && keystore.Env(e.Name) != "" {
		fmt.Fprintf(w, "Credential:\t%s variable set, but the spec has no supported scheme\n", credential.EnvName(e.Name))
	}
	// Um bloco por esquema enviável (SPEC-016-29); nunca valor.
	for _, src := range r.Sources {
		printSource(w, e.Name, src, r.Current)
	}
	for _, o := range r.Orphans {
		fmt.Fprintf(w, "Credential:\tkeychain, with the scheme %s that the spec no longer sends (log in again)\n", line(o.Scheme.Label()))
	}
	fmt.Fprintf(w, "Current origin:\t%s\n", r.Current)
	if r.Unavailable {
		fmt.Fprintf(w, "Keychain:\tunavailable\n")
	}
	// Requisitos distintos da spec (SPEC-016-30): presença de fonte, sem a
	// origem da chamada nem renovação.
	has := map[string]bool{}
	for _, src := range r.Sources {
		has[src.Scheme.Name] = src.Cred != nil
	}
	if reqs := credential.AllRequirements(doc); len(reqs) > 0 {
		fmt.Fprintf(w, "Requirements:\t\n")
		for _, req := range reqs {
			var missing []string
			for _, n := range req.Schemes {
				if !has[n] {
					missing = append(missing, line(credential.Scheme{Name: n}.Label()))
				}
			}
			state := "complete"
			switch {
			case len(req.Schemes) == 0:
				state = "nothing to send"
			case sameHeader(r.Sources, req):
				state = "cannot be sent (two schemes in the same header)"
			case len(missing) > 0:
				state = "missing " + strings.Join(missing, ", ")
			}
			fmt.Fprintf(w, "  %s: %s\n", req.Label(), state) // sem tab: não alarga a coluna
		}
	}
}

// sameHeader diz se dois esquemas do requisito usam o mesmo header: ele
// nunca é escolhido (SPEC-016-17).
func sameHeader(sources []keystore.Source, req credential.Requirement) bool {
	var seen []string
	for _, src := range sources {
		if slices.Contains(req.Schemes, src.Scheme.Name) {
			if credential.HasFold(seen, src.Scheme.Header) {
				return true
			}
			seen = append(seen, src.Scheme.Header)
		}
	}
	return false
}

// printSource é o bloco de um esquema em api status.
func printSource(w io.Writer, api string, src keystore.Source, current string) {
	s, c := src.Scheme, src.Cred
	fmt.Fprintf(w, "Scheme:\t%s (%s in %s)\n", line(s.Label()), s.Kind, line(s.Header))
	var vars []string
	if src.APIVar {
		vars = append(vars, credential.EnvName(api))
	}
	if src.Var != "" {
		vars = append(vars, src.Var)
	}
	ignored := ""
	for _, x := range src.Ignored {
		if x != "keychain" {
			ignored += fmt.Sprintf(" (%s also set, ignored)", x)
		}
	}
	switch {
	case c != nil && c.Source == "env":
		v := credential.EnvName(api)
		if src.Var != "" && os.Getenv(src.Var) != "" && len(src.Clash) == 0 {
			v = src.Var
		}
		if src.Stored != nil {
			ignored += " (the keychain also has one, ignored)"
		}
		fmt.Fprintf(w, "Credential:\t%s variable%s\n", v, ignored)
	case c != nil && c.OAuth != nil:
		fmt.Fprintf(w, "Credential:\tkeychain (browser login)%s\n", ignored)
	case c != nil:
		fmt.Fprintf(w, "Credential:\tkeychain%s\n", ignored)
	default:
		fmt.Fprintf(w, "Credential:\tnone (%s)\n", strings.TrimPrefix(credential.Hint(api, s, !src.APIVar, src.APIVar), "use "))
	}
	if len(vars) > 0 {
		fmt.Fprintf(w, "Variables:\t%s\n", strings.Join(vars, ", "))
	}
	if len(src.Clash) > 0 {
		fmt.Fprintf(w, "Variable:\t%s ignored: also read by %s\n", src.Var, line(strings.Join(src.Clash[1:], ", ")))
	}
	if c == nil {
		return
	}
	if c.OAuth != nil {
		printOAuth(w, c.OAuth)
	}
	pinned := c.Origin
	if c.Origin != current {
		pinned += " (differs: log in again)"
	}
	fmt.Fprintf(w, "Pinned origin:\t%s\n", pinned)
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

// staleCredential diz se a API tem credencial no chaveiro presa a origem
// diferente da de newBase, com a frase da confirmação (SPEC-003-22).
// Chaveiro indisponível conta como sem credencial: a gravada, se houver,
// continua presa à origem antiga e não vai à nova. Credencial ilegível não
// diz a origem: com oldBase de outra origem (ou desconhecido, ""), conta
// como presa à antiga e é apagada com a mesma confirmação.
func staleCredential(name, oldBase, newBase string) (string, bool) {
	o := credential.OriginOf(newBase)
	all, err := keystore.LoadAll(name)
	if keystore.Illegible(err) && (oldBase == "" || credential.OriginOf(oldBase) != o) {
		return fmt.Sprintf("the base URL origin changes to %s: the unreadable login credentials for %s will be deleted from the keychain", o, name), true
	}
	if err != nil || len(all) == 0 {
		return "", false
	}
	var schemes []string
	from := ""
	for _, c := range all {
		schemes = append(schemes, line(c.Scheme.Label()))
		if c.Origin != o && from == "" {
			from = c.Origin
		}
	}
	if from == "" {
		return "", false
	}
	if len(all) == 1 {
		return fmt.Sprintf("the base URL origin changes from %s to %s: the login credential for %s will be deleted from the keychain (scheme %s)", from, o, name, schemes[0]), true
	}
	// Troca de origem apaga todas, numa confirmação só (SPEC-016-33).
	return fmt.Sprintf("the base URL origin changes from %s to %s: the login credentials for %s (schemes %s) will be deleted from the keychain", from, o, name, strings.Join(schemes, ", ")), true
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
