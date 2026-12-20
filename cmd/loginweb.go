package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/signal"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/0xHackerSpace/gh-openapi/internal/keystore"
	"github.com/0xHackerSpace/gh-openapi/internal/oauth"
	"github.com/getkin/kin-openapi/openapi3"
)

// webFlags são as flags do login pelo navegador. Não há client_secret:
// só cliente público (SPEC-008-08).
type webFlags struct {
	on                            bool
	clientID, issuer, auth, token string
	scopes                        []string
}

const noneSaved = "; nada foi gravado"

// apiLoginWeb é api login --web (SPEC-008, plano parte 4): nada é gravado
// até a troca do código dar certo, e nada vai à rede antes de conferir as
// flags, o registro e o chaveiro.
func apiLoginWeb(out io.Writer, name, want string, f webFlags) error {
	// 1. Flags.
	switch {
	case (f.auth == "") != (f.token == ""):
		return errors.New("--auth-url e --token-url vão juntos" + noneSaved)
	case f.issuer != "" && f.auth != "":
		return errors.New("use --issuer ou --auth-url e --token-url, não os dois" + noneSaved)
	case strings.TrimSpace(f.clientID) == "":
		return errors.New("falta o client_id: informe --client-id <id> (da App Registration de cliente público)" + noneSaved)
	}
	// 2. Registro.
	e, doc, err := registered(name)
	if err != nil {
		return err
	}
	// 3. Chaveiro, antes de qualquer rede (SPEC-008-10).
	if err := keystore.Probe(); err != nil {
		return fmt.Errorf("%v: o login pelo navegador precisa dele; para um token colado use a variável %s%s", err, credential.EnvName(name), noneSaved)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	// 4 e 5. Esquema e endereços: flags, fluxo do esquema, openIdConnectUrl.
	byFlag := f.issuer != "" || f.auth != ""
	s, sch, err := webScheme(out, doc, want, byFlag)
	if err != nil {
		return err
	}
	base, _ := url.Parse(e.Base)
	var ep oauth.Endpoints
	var specScopes []string
	from := "flag"
	switch {
	case f.auth != "":
		if ep.Auth, err = absURL(nil, f.auth, "--auth-url"); err == nil {
			ep.Token, err = absURL(nil, f.token, "--token-url")
		}
	case f.issuer != "":
		from = "descoberta (--issuer)"
		ep, err = oauth.Discover(ctx, f.issuer, true)
	case sch.Type == "oauth2":
		from = "spec"
		flow := sch.Flows.AuthorizationCode
		if ep.Auth, err = absURL(base, flow.AuthorizationURL, "authorizationUrl"); err == nil {
			ep.Token, err = absURL(base, flow.TokenURL, "tokenUrl")
		}
		for k := range flow.Scopes {
			specScopes = append(specScopes, k)
		}
		sort.Strings(specScopes)
	default:
		from = "spec (openIdConnectUrl)"
		var u *url.URL
		if u, err = absURL(base, sch.OpenIdConnectUrl, "openIdConnectUrl"); err == nil {
			ep, err = oauth.Discover(ctx, u.String(), false)
		}
	}
	if err != nil {
		return fmt.Errorf("%v%s", err, noneSaved)
	}
	// 6. https ou loopback (SPEC-008-05).
	if err := oauth.CheckEndpoint(ep.Auth); err != nil {
		return fmt.Errorf("endereço de autorização: %v%s", err, noneSaved)
	}
	if err := oauth.CheckEndpoint(ep.Token); err != nil {
		return fmt.Errorf("endereço de token: %v%s", err, noneSaved)
	}
	// 7. Escopos (SPEC-008-09).
	scopes := f.scopes
	if len(scopes) == 0 {
		scopes = specScopes
	}
	if len(scopes) == 0 {
		return errors.New("nenhum escopo: informe --scope (repetível)" + noneSaved)
	}
	if slices.Contains(ep.ScopesSupported, "offline_access") && !slices.Contains(scopes, "offline_access") {
		scopes = append(slices.Clone(scopes), "offline_access")
	}
	// 8. Endereço base (SPEC-003-39).
	origin, allowHTTP, err := baseOrigin(out, name, e)
	if err != nil {
		return err
	}
	// 9. Resumo (SPEC-008-06).
	authO, tokenO := credential.Origin(ep.Auth), credential.Origin(ep.Token)
	fmt.Fprintf(out, "Login de %s pelo navegador:\n", name)
	fmt.Fprintf(out, "  API:                     %s\n", origin)
	fmt.Fprintf(out, "  Endereço de autorização: %s\n", line(authO))
	fmt.Fprintf(out, "  Endereço de token:       %s\n", line(tokenO))
	fmt.Fprintf(out, "  Endereços vêm de:        %s\n", from)
	fmt.Fprintf(out, "  client_id:               %s\n", line(f.clientID))
	fmt.Fprintf(out, "  Escopos:                 %s\n", line(strings.Join(scopes, " ")))
	// 10. Confirmação de endereços da spec em outra origem (SPEC-008-07).
	if strings.HasPrefix(from, "spec") && (authO != origin || tokenO != origin) {
		ok, err := confirm(out, fmt.Sprintf("Os endereços do provedor vêm da spec e não estão em %s; quem os controla recebe o código e o token de renovação. Continuar?", origin))
		if err != nil {
			return errors.New("os endereços do provedor vêm da spec e não estão na origem da API; sem terminal para confirmar, informe os endereços por flag (--issuer, ou --auth-url e --token-url)" + noneSaved)
		}
		if !ok {
			return errors.New("login cancelado" + noneSaved)
		}
	}
	// 11. Receptor, navegador e troca.
	rcv, err := oauth.Listen()
	if err != nil {
		return fmt.Errorf("%v%s", err, noneSaved)
	}
	defer rcv.Close()
	state, err := oauth.NewState()
	if err != nil {
		return fmt.Errorf("sem aleatoriedade do sistema: %v%s", err, noneSaved)
	}
	verifier, challenge, err := oauth.NewPKCE()
	if err != nil {
		return fmt.Errorf("sem aleatoriedade do sistema: %v%s", err, noneSaved)
	}
	authURL := oauth.AuthURL(ep, f.clientID, rcv.RedirectURI(), state, challenge, scopes)
	fmt.Fprintf(stderr, "Abra no navegador, se ele não abrir: %s\n", authURL)
	fmt.Fprintf(stderr, "Esperando o retorno em %s (até %s; Ctrl+C cancela).\n", rcv.RedirectURI(), oauth.Timeout)
	if err := oauth.OpenBrowser(authURL); err != nil {
		fmt.Fprintf(stderr, "Aviso: o navegador não abriu (%s); abra a URL acima à mão.\n", line(err.Error()))
	}
	code, err := rcv.Wait(ctx, state)
	if err != nil {
		return fmt.Errorf("login pelo navegador: %v%s", err, suffix(err))
	}
	tok, err := oauth.Exchange(ctx, ep, f.clientID, code, verifier, rcv.RedirectURI())
	if err != nil {
		return fmt.Errorf("troca do código: %v%s", err, noneSaved)
	}
	granted := tok.Granted
	if len(granted) == 0 {
		granted = scopes
	}
	// 12. Gravação sob a trava.
	c := credential.Credential{API: name, Value: tok.Access, Source: "login", Scheme: s, Origin: origin, AllowHTTP: allowHTTP,
		OAuth: &credential.OAuth{ClientID: f.clientID, AuthURL: ep.Auth.String(), TokenURL: ep.Token.String(), Issuer: ep.Issuer,
			Scopes: scopes, Granted: granted, Refresh: tok.Refresh, Expiry: tok.Expiry}}
	if err := keystore.Save(c); err != nil {
		return fmt.Errorf("%v%s", err, suffix(err))
	}
	when := "validade desconhecida"
	if !tok.Expiry.IsZero() {
		when = "o token vence em " + tok.Expiry.Local().Format(time.DateTime)
	}
	fmt.Fprintf(out, "Login de %s pelo navegador gravado no chaveiro (esquema %s), presa a %s; %s.\n", name, line(s.Label()), origin, when)
	if tok.Refresh == "" {
		fmt.Fprintln(out, "Aviso: o provedor não devolveu token de renovação; quando o token vencer, refaça o login (peça offline_access com --scope, se o provedor exigir).")
	}
	if keystore.Env(name) != "" {
		fmt.Fprintf(out, "Aviso: a variável %s está definida e vale sobre o chaveiro.\n", credential.EnvName(name))
	}
	return nil
}

// suffix evita repetir "nada foi gravado" quando a mensagem já diz.
func suffix(err error) string {
	if strings.Contains(err.Error(), "nada foi gravado") {
		return ""
	}
	return noneSaved
}

// absURL lê um endereço; relativo é resolvido contra o endereço base (o
// OpenAPI 3 os faz relativos ao server). Sem base, tem de ser absoluto.
func absURL(base *url.URL, raw, what string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	switch {
	case err != nil || raw == "":
		return nil, fmt.Errorf("%s inválido", what)
	case u.IsAbs():
		return u, nil
	case base == nil:
		return nil, fmt.Errorf("%s precisa ser endereço absoluto (https://...)", what)
	}
	return base.ResolveReference(u), nil
}

// webScheme escolhe o esquema do login pelo navegador. Com endereços por
// flag, os enviáveis em Authorization: Bearer (D2: apiKey é recusado); sem,
// os oauth2 com authorizationCode e os openIdConnect da spec.
func webScheme(out io.Writer, doc *openapi3.T, want string, byFlag bool) (credential.Scheme, *openapi3.SecurityScheme, error) {
	sendable, _ := credential.Schemes(doc)
	var defs openapi3.SecuritySchemes
	if doc.Components != nil {
		defs = doc.Components.SecuritySchemes
	}
	def := func(n string) *openapi3.SecurityScheme {
		if r := defs[n]; r != nil {
			return r.Value
		}
		return nil
	}
	ok := func(s credential.Scheme) bool {
		if byFlag {
			return s.Kind == credential.Bearer
		}
		v := def(s.Name)
		return v != nil && (v.Type == "oauth2" && v.Flows != nil && v.Flows.AuthorizationCode != nil ||
			v.Type == "openIdConnect" && v.OpenIdConnectUrl != "")
	}
	var cands []credential.Scheme
	var others []string
	for _, s := range sendable {
		if ok(s) {
			cands = append(cands, s)
		}
	}
	names := make([]string, 0, len(defs))
	for n := range defs {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if !slices.ContainsFunc(cands, func(s credential.Scheme) bool { return s.Name == n }) {
			others = append(others, fmt.Sprintf("%s (%s)", n, kind(def(n))))
		}
	}
	hint := "informe --issuer, ou --auth-url e --token-url"
	if byFlag {
		hint = "o token do navegador só vai em Authorization: Bearer"
	}
	if want != "" {
		for _, s := range cands {
			if s.Name == want {
				return s, def(s.Name), nil
			}
		}
		if _, exists := defs[want]; exists {
			if byFlag {
				return credential.Scheme{}, nil, fmt.Errorf("o esquema %s (%s) não recebe o token do navegador: %s%s", line(want), kind(def(want)), hint, noneSaved)
			}
			return credential.Scheme{}, nil, fmt.Errorf("o esquema %s (%s) não tem login pelo navegador; %s%s", line(want), kind(def(want)), hint, noneSaved)
		}
		return credential.Scheme{}, nil, fmt.Errorf("a spec não declara o esquema %q%s", line(want), noneSaved)
	}
	switch {
	case len(cands) == 0 && len(others) == 0:
		return credential.Scheme{}, nil, fmt.Errorf("a spec não declara esquema com login pelo navegador; %s%s", hint, noneSaved)
	case len(cands) == 0 && byFlag:
		return credential.Scheme{}, nil, fmt.Errorf("os esquemas da spec (%s) não recebem o token do navegador: %s%s", line(strings.Join(others, ", ")), hint, noneSaved)
	case len(cands) == 0:
		return credential.Scheme{}, nil, fmt.Errorf("os esquemas da spec (%s) não têm login pelo navegador; %s%s", line(strings.Join(others, ", ")), hint, noneSaved)
	}
	s, err := pickScheme(out, cands, nil, "")
	if err != nil {
		return s, nil, err
	}
	return s, def(s.Name), nil
}

// kind descreve o tipo do esquema para mensagens.
func kind(v *openapi3.SecurityScheme) string {
	switch {
	case v == nil:
		return "sem definição"
	case v.Type == "oauth2":
		var flows []string
		if v.Flows != nil {
			for _, p := range []struct {
				n string
				f *openapi3.OAuthFlow
			}{{"implicit", v.Flows.Implicit}, {"password", v.Flows.Password}, {"clientCredentials", v.Flows.ClientCredentials}, {"authorizationCode", v.Flows.AuthorizationCode}} {
				if p.f != nil {
					flows = append(flows, p.n)
				}
			}
		}
		return "oauth2 " + strings.Join(flows, ", ")
	case v.Type == "http":
		return "http " + v.Scheme
	case v.Type == "apiKey":
		return "apiKey em " + v.In
	}
	return v.Type
}

// printOAuth são as linhas do login pelo navegador em api status
// (SPEC-008-34); nunca valor, prefixo, tamanho nem hash de token.
func printOAuth(w io.Writer, o *credential.OAuth) {
	fmt.Fprintf(w, "client_id:\t%s\n", line(o.ClientID))
	fmt.Fprintf(w, "Endereço de autorização:\t%s\n", line(credential.OriginOf(o.AuthURL)))
	fmt.Fprintf(w, "Endereço de token:\t%s\n", line(credential.OriginOf(o.TokenURL)))
	fmt.Fprintf(w, "Escopos concedidos:\t%s\n", line(strings.Join(o.Granted, " ")))
	switch {
	case o.Expiry.IsZero():
		fmt.Fprintf(w, "Validade do token:\tdesconhecida (o provedor não informou; usado até a API recusar)\n")
	case !time.Now().Before(o.Expiry):
		fmt.Fprintf(w, "Validade do token:\t%s (vencido)\n", o.Expiry.Local().Format(time.DateTime))
	default:
		fmt.Fprintf(w, "Validade do token:\t%s\n", o.Expiry.Local().Format(time.DateTime))
	}
	if o.Refresh != "" {
		fmt.Fprintf(w, "Token de renovação:\tsim\n")
	} else {
		fmt.Fprintf(w, "Token de renovação:\tnão (refaça o login quando vencer)\n")
	}
	if o.Refused {
		fmt.Fprintf(w, "Última renovação:\trecusada pelo provedor (refaça o login com --web)\n")
	}
}
