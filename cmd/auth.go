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
	return fmt.Sprintf("use gh openapi api login %s, a variável %s ou -H \"%s: ...\"", api, credential.EnvName(api), header)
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
		return nil, nil, fmt.Errorf("registro de %q: %w", name, err)
	}
	return e, doc, nil
}

// apiLogin grava a credencial da API no chaveiro, presa à origem do
// endereço base (SPEC-003-01 a 07, 14, 15, 39). Nada é gravado até o fim.
func apiLogin(args []string, out io.Writer) error {
	fs := pflag.NewFlagSet("api login", pflag.ContinueOnError)
	fs.SetOutput(stderr)
	want := fs.String("scheme", "", "esquema de securitySchemes a usar")
	var w webFlags
	fs.BoolVar(&w.on, "web", false, "login pelo navegador (OAuth2 com PKCE)")
	fs.StringVar(&w.clientID, "client-id", "", "client_id da App Registration de cliente público")
	fs.StringVar(&w.issuer, "issuer", "", "emissor OIDC (descoberta dos endereços)")
	fs.StringVar(&w.auth, "auth-url", "", "endereço de autorização")
	fs.StringVar(&w.token, "token-url", "", "endereço de token")
	fs.StringArrayVar(&w.scopes, "scope", nil, "escopo pedido (repetível)")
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
			return fmt.Errorf("--%s só vale com --web; nada foi gravado", f)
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
		return fmt.Errorf("%v: nada foi gravado; use a variável de ambiente %s", err, credential.EnvName(name))
	}
	value, err := readToken(out, name)
	if err != nil {
		return err
	}
	c := credential.Credential{API: name, Value: value, Source: "login", Scheme: s, Origin: origin, AllowHTTP: allowHTTP}
	if err := keystore.Save(c); err != nil {
		return fmt.Errorf("%v: nada foi gravado; use a variável de ambiente %s", err, credential.EnvName(name))
	}
	fmt.Fprintf(out, "Credencial de %s gravada no chaveiro (esquema %s), presa a %s.\n", name, line(s.Label()), origin)
	if keystore.Env(name) != "" {
		fmt.Fprintf(out, "Aviso: a variável %s está definida e vale sobre o chaveiro.\n", credential.EnvName(name))
	}
	return nil
}

const loginUsage = "uso: gh openapi api login <nome> [--scheme NOME] (o token vem do terminal ou da entrada padrão)\n" +
	"     gh openapi api login <nome> --web --client-id ID [--issuer URL | --auth-url URL --token-url URL] [--scope ESCOPO]... [--scheme NOME]"

// baseOrigin é a origem do endereço base a que a credencial fica presa; http
// fora de loopback só com confirmação no terminal (SPEC-003-39).
func baseOrigin(out io.Writer, name string, e *registry.Entry) (string, bool, error) {
	origin := credential.OriginOf(e.Base)
	u, err := url.Parse(e.Base)
	if err != nil || origin == "" {
		return "", false, fmt.Errorf("endereço base inválido no registro de %s", name)
	}
	if u.Scheme == "https" || credential.Loopback(u.Hostname()) {
		return origin, false, nil
	}
	msg := fmt.Sprintf("o endereço base de %s é http fora de loopback: a credencial irá sem criptografia para %s", name, origin)
	ok, err := confirm(out, "Atenção: "+msg+". Continuar?")
	if err != nil {
		return "", false, fmt.Errorf("%s; confirme no terminal (nada foi gravado)", msg)
	}
	if !ok {
		return "", false, errors.New("login cancelado; nada foi gravado")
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
				return credential.Scheme{}, fmt.Errorf("o esquema %s não é enviado por esta extensão; nada foi gravado", line(r))
			}
		}
		return credential.Scheme{}, fmt.Errorf("a spec não declara o esquema %q; enviáveis: %s", line(want), line(strings.Join(names, ", ")))
	}
	switch {
	case len(sendable) == 0:
		return credential.Scheme{}, fmt.Errorf("a spec só declara esquemas que esta extensão não envia: %s; nada foi gravado", line(strings.Join(refused, ", ")))
	case len(sendable) == 1:
		return sendable[0], nil
	case !isTerminal():
		return credential.Scheme{}, fmt.Errorf("a spec declara mais de um esquema enviável (%s): escolha com --scheme; nada foi gravado", line(strings.Join(names, ", ")))
	}
	fmt.Fprintln(out, "Esquemas de autenticação da spec:")
	for i, s := range sendable {
		fmt.Fprintf(out, "  %d. %s (%s em %s)\n", i+1, line(s.Label()), s.Kind, line(s.Header))
	}
	fmt.Fprint(out, "Qual usar? ")
	n, err := strconv.Atoi(strings.TrimSpace(readLine(input())))
	if err != nil || n < 1 || n > len(sendable) {
		return credential.Scheme{}, errors.New("escolha inválida; nada foi gravado")
	}
	return sendable[n-1], nil
}

// readToken lê o token sem eco no terminal, ou da entrada padrão até o fim.
// Os erros nunca repetem o valor.
func readToken(out io.Writer, name string) (string, error) {
	var b []byte
	var err error
	if ttyIn() {
		fmt.Fprintf(out, "Token de %s (não aparece ao digitar): ", name)
		b, err = readPassword()
		fmt.Fprintln(out)
	} else {
		b, err = io.ReadAll(input())
	}
	if err != nil {
		return "", errors.New("não foi possível ler o token; nada foi gravado")
	}
	v := strings.TrimSpace(string(b))
	switch {
	case v == "":
		return "", errors.New("token vazio; nada foi gravado")
	case strings.IndexFunc(v, unicode.IsControl) >= 0:
		return "", errors.New("o token tem caractere de controle (ex.: quebra de linha no meio); nada foi gravado")
	}
	return v, nil
}

// apiLogout apaga a credencial da API do chaveiro (SPEC-003-29, 30).
func apiLogout(args []string, out io.Writer) error {
	if len(args) != 1 {
		return errors.New("uso: gh openapi api logout <nome>")
	}
	name := args[0]
	if err := registry.ValidName(name); err != nil {
		return err
	}
	old, _ := keystore.Load(name)
	had, err := keystore.Delete(name)
	if err != nil {
		return fmt.Errorf("%v: nada foi apagado", err)
	}
	if had {
		fmt.Fprintf(out, "Credencial de %s apagada do chaveiro.\n", name)
		if old != nil && old.OAuth != nil {
			fmt.Fprintln(out, "Os tokens do login pelo navegador seguem válidos no provedor até vencer (não há revogação).")
		}
	} else {
		fmt.Fprintf(out, "Não havia credencial de %s no chaveiro.\n", name)
	}
	if keystore.Env(name) != "" {
		fmt.Fprintf(out, "Aviso: a variável %s está definida e continua valendo.\n", credential.EnvName(name))
	}
	return nil
}

// apiStatus mostra, por API, de onde vem a credencial, o esquema e a
// origem presa; nunca o valor (SPEC-003-10, 27, 28).
func apiStatus(args []string, out io.Writer) error {
	var entries []*registry.Entry
	switch len(args) {
	case 0:
		var err error
		if entries, err = registry.List(); err != nil {
			return err
		}
		if len(entries) == 0 {
			fmt.Fprintln(out, "Nenhuma API registrada (use gh openapi api add).")
			return nil
		}
	case 1:
		e, err := registry.Get(args[0])
		if err != nil {
			return err
		}
		entries = []*registry.Entry{e}
	default:
		return errors.New("uso: gh openapi api status [<nome>]")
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
		fmt.Fprintf(w, "Credencial:\tdesconhecida (registro ilegível)\n")
		return
	}
	c, st, err := keystore.Effective(e, doc)
	switch {
	case err != nil:
		fmt.Fprintf(w, "Credencial:\titem ilegível no chaveiro (refaça o login)\n")
	case c != nil && c.Source == "env" && st.Ignored:
		fmt.Fprintf(w, "Credencial:\tvariável %s (o chaveiro também tem uma, ignorada)\n", env)
	case c != nil && c.Source == "env":
		fmt.Fprintf(w, "Credencial:\tvariável %s\n", env)
	case c != nil && c.OAuth != nil:
		fmt.Fprintf(w, "Credencial:\tchaveiro (login pelo navegador)\n")
	case c != nil:
		fmt.Fprintf(w, "Credencial:\tchaveiro\n")
	case keystore.Env(e.Name) != "":
		fmt.Fprintf(w, "Credencial:\tvariável %s definida, mas a spec não tem esquema enviável\n", env)
	case st.SchemeMissing:
		fmt.Fprintf(w, "Credencial:\tchaveiro, com o esquema %s que a spec não envia mais (refaça o login)\n", line(st.Stored.Scheme.Label()))
	default:
		fmt.Fprintf(w, "Credencial:\tnenhuma (gh openapi api login %s ou %s)\n", e.Name, env)
	}
	if c != nil && c.OAuth != nil {
		printOAuth(w, c.OAuth)
	}
	if c != nil {
		fmt.Fprintf(w, "Esquema:\t%s (%s em %s)\n", line(c.Scheme.Label()), c.Scheme.Kind, line(c.Scheme.Header))
		fmt.Fprintf(w, "Origem presa:\t%s\n", c.Origin)
		if c.AllowHTTP {
			fmt.Fprintf(w, "http:\tconfirmado no login (sem criptografia)\n")
		} else if u, err := url.Parse(c.Origin); err == nil && u.Scheme != "https" && !credential.Loopback(u.Hostname()) {
			why := "faça o login e confirme o http"
			if c.Source == "env" {
				why = "a variável nunca vai por http fora de loopback"
			}
			fmt.Fprintf(w, "Envio:\tnão é enviada: http fora de loopback (%s)\n", why)
		}
	}
	cur := st.Current
	if c != nil && c.Origin != cur {
		cur += " (difere: refaça o login)"
	}
	fmt.Fprintf(w, "Origem atual:\t%s\n", cur)
	if st.Unavailable {
		fmt.Fprintf(w, "Chaveiro:\tindisponível\n")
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
		return fmt.Sprintf("a origem do endereço base muda de %s para %s: a credencial de login de %s será apagada do chaveiro", c.Origin, o, name), true
	}
	return "", false
}

// dropCredential apaga a credencial da API e diz na saída.
func dropCredential(out io.Writer, name, why string) {
	had, err := keystore.Delete(name)
	switch {
	case err != nil:
		fmt.Fprintf(out, "Aviso: %v; a credencial de login de %s, se houver, não foi apagada (use gh openapi api logout %s depois).\n", err, name, name)
	case had:
		fmt.Fprintf(out, "Credencial de login de %s apagada do chaveiro%s.\n", name, why)
	}
}
