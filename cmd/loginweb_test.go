package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/0xHackerSpace/gh-openapi/internal/keystore"
	"github.com/0xHackerSpace/gh-openapi/internal/oauth"
	"github.com/0xHackerSpace/gh-openapi/internal/oauth/oauthtest"
)

const (
	oauthFix    = "../testdata/oauth.yaml"
	oauthSw2Fix = "../testdata/swagger2-oauth.yaml"
	clienteWeb  = "cliente-teste"
)

// navegadorReal conta as vezes que algum teste chamou o navegador sem o
// simulado: nunca deve passar de zero.
var navegadorReal atomic.Int32

func naoAbrir(string) error {
	navegadorReal.Add(1)
	return errors.New("teste: navegador real proibido")
}

func init() {
	oauth.Transport = oauthtest.LoopbackOnly
	oauth.OpenBrowser = naoAbrir
}

// apiWeb é a API falsa: grava cada requisição e responde {}; /oauth/... vai
// ao provedor (endereços relativos da spec, mesma origem da API).
type apiWeb struct {
	*httptest.Server
	mu   sync.Mutex
	reqs []visto
}

func (a *apiWeb) vistos() []visto {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]visto(nil), a.reqs...)
}

func (a *apiWeb) ultimo() visto {
	v := a.vistos()
	if len(v) == 0 {
		return visto{}
	}
	return v[len(v)-1]
}

type ambienteWeb struct {
	p    *oauthtest.Provider
	a    *apiWeb
	api  string
	spec string // arquivo da spec com o endereço do provedor
}

// escreverSpec copia a fixture com {{PROVEDOR}} trocado.
func escreverSpec(t *testing.T, fixture, provedor string) string {
	t.Helper()
	b, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(t.TempDir(), filepath.Base(fixture))
	if err := os.WriteFile(f, []byte(strings.ReplaceAll(string(b), "{{PROVEDOR}}", provedor)), 0o600); err != nil {
		t.Fatal(err)
	}
	return f
}

// novoWeb isola o teste (configuração, chaveiro mock), sobe o provedor e a
// API falsos, registra a API e troca o navegador pelo simulado.
func novoWeb(t *testing.T, api, fixture string) *ambienteWeb {
	t.Helper()
	isolate(t)
	chaveiro(t)
	t.Setenv("GH_OPENAPI_TOKEN_"+strings.ToUpper(strings.ReplaceAll(api, "-", "_")), "")
	p := oauthtest.New()
	t.Cleanup(p.Close)
	p.Set(func(p *oauthtest.Provider) { p.ClientID = clienteWeb })
	a := &apiWeb{}
	a.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if rest, ok := strings.CutPrefix(r.URL.Path, "/oauth"); ok {
			r.URL.Path = rest
			p.Config.Handler.ServeHTTP(w, r)
			return
		}
		b, _ := io.ReadAll(r.Body)
		a.mu.Lock()
		a.reqs = append(a.reqs, visto{r.Method, r.URL.RequestURI(), r.Header.Clone(), string(b)})
		a.mu.Unlock()
		w.Write([]byte(`{}`))
	}))
	t.Cleanup(a.Close)
	f := escreverSpec(t, fixture, p.URL)
	mustRun(t, "api", "add", api, f, "--server", a.URL)
	oauth.OpenBrowser = p.Open
	t.Cleanup(func() { oauth.OpenBrowser = naoAbrir })
	antes := navegadorReal.Load()
	t.Cleanup(func() {
		if navegadorReal.Load() != antes {
			t.Error("o navegador real foi chamado")
		}
	})
	return &ambienteWeb{p: p, a: a, api: api, spec: f}
}

// loginWeb roda api login --web com o client_id do teste.
func (w *ambienteWeb) login(t *testing.T, extra ...string) (string, error) {
	t.Helper()
	return run(t, append([]string{"api", "login", w.api, "--web", "--client-id", clienteWeb}, extra...)...)
}

// segredos são os valores que nunca podem aparecer: prefixos dos
// sentinelas e os verificadores PKCE que o provedor recebeu.
func (w *ambienteWeb) segredos() []string {
	s := []string{oauthtest.SentAccess, oauthtest.SentRefresh, oauthtest.SentCode, oauthtest.SentIDToken, oauthtest.SentBody}
	for _, r := range w.p.Requests() {
		if v := r.Form.Get("code_verifier"); v != "" {
			s = append(s, v)
		}
	}
	return s
}

func (w *ambienteWeb) semSegredo(t *testing.T, textos ...string) {
	t.Helper()
	for _, txt := range textos {
		for _, s := range w.segredos() {
			if strings.Contains(txt, s) {
				t.Errorf("segredo (%.12s...) na saída: %.200q", s, txt)
			}
		}
	}
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// nadaGravado confere que o login recusado não falou com o provedor, não
// abriu o navegador e não gravou nada.
func (w *ambienteWeb) nadaGravado(t *testing.T) {
	t.Helper()
	if n := len(w.p.Requests()); n != 0 {
		t.Errorf("%d requisições ao provedor", n)
	}
	if c, err := keystore.Load(w.api); c != nil || err != nil {
		t.Errorf("gravou: %v", err)
	}
}

// T06: sem --web, o login de hoje vale para oauth2 e openIdConnect; as
// flags novas sem --web são recusadas (SPEC-008-01).
func TestLoginSemWeb(t *testing.T) {
	w := novoWeb(t, "web", oauthFix)
	for _, s := range []string{"entra", "oidc"} {
		entrada(t, sentLogin)
		if out := mustRun(t, "api", "login", w.api, "--scheme", s); !strings.Contains(out, "pinned to") {
			t.Errorf("%s: %q", s, out)
		}
		if c, _ := keystore.Load(w.api); c == nil || c.OAuth != nil || c.Value != sentLogin {
			t.Errorf("%s: credencial colada esperada", s)
		}
	}
	for _, f := range [][]string{{"--client-id", "x"}, {"--issuer", "https://x"}, {"--auth-url", "https://x"}, {"--token-url", "https://x"}, {"--scope", "a"}} {
		_, err := run(t, append([]string{"api", "login", w.api}, f...)...)
		if err == nil || !strings.Contains(err.Error(), "only applies with --web") {
			t.Errorf("%v: %v", f, err)
		}
	}
	if len(w.p.Requests()) != 0 {
		t.Error("login colado falou com o provedor")
	}
}

// T06: recusas antes de qualquer rede: esquema sem login pelo navegador,
// flags combinadas errado, sem client_id, client_secret, sem chaveiro
// (SPEC-008-02, 03, 08, 10).
func TestLoginWebRecusas(t *testing.T) {
	w := novoWeb(t, "web", oauthFix)
	casos := []struct {
		args []string
		want string
	}{
		{[]string{"--scheme", "chave"}, "the scheme chave (apiKey in header) has no browser login; provide --issuer, or --auth-url and --token-url"},
		{[]string{"--scheme", "senha"}, "the scheme senha (oauth2 password) has no browser login"},
		{[]string{"--scheme", "chave", "--auth-url", w.p.AuthURL(), "--token-url", w.p.TokenURL()}, "the scheme chave (apiKey in header) does not receive the browser token"},
		{[]string{"--auth-url", w.p.AuthURL()}, "--auth-url and --token-url must be given together"},
		{[]string{"--token-url", w.p.TokenURL()}, "--auth-url and --token-url must be given together"},
		{[]string{"--issuer", w.p.URL, "--auth-url", w.p.AuthURL(), "--token-url", w.p.TokenURL()}, "not both"},
		{[]string{"--scheme", "entra", "--auth-url", "http://exemplo.com/a", "--token-url", w.p.TokenURL()}, "authorization URL: http://exemplo.com:80 is not https"},
		{[]string{"--scheme", "entra", "--auth-url", w.p.AuthURL(), "--token-url", "http://exemplo.com/t"}, "token URL: http://exemplo.com:80 is not https"},
		{[]string{"--scheme", "entra", "--issuer", "http://exemplo.com"}, "discovery URL: http://exemplo.com:80 is not https"},
		{[]string{"--scheme", "nada"}, `does not declare the scheme "nada"`},
	}
	for _, c := range casos {
		_, err := w.login(t, c.args...)
		if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "nothing was written") {
			t.Errorf("%v: %v", c.args, err)
		}
		w.nadaGravado(t)
	}
	if _, err := run(t, "api", "login", w.api, "--web"); err == nil || !strings.Contains(err.Error(), "missing client_id: provide --client-id") {
		t.Errorf("sem client_id: %v", err)
	}
	if _, err := w.login(t, "--client-secret", "x"); err == nil || !strings.Contains(err.Error(), "unknown flag: --client-secret") {
		t.Errorf("client_secret: %v", err)
	}
	semChaveiro(t)
	if _, err := w.login(t); err == nil || !strings.Contains(err.Error(), "GH_OPENAPI_TOKEN_<NOME>") && !strings.Contains(err.Error(), "GH_OPENAPI_TOKEN_WEB") {
		t.Errorf("sem chaveiro: %v", err)
	}
	if len(w.p.Requests()) != 0 {
		t.Error("sem chaveiro falou com o provedor")
	}

	// Spec sem esquema nenhum, sem flags; e spec só com apiKey, por flag (D2).
	isolate(t)
	chaveiro(t)
	mustRun(t, "api", "add", "pet", "../testdata/petstore.yaml", "--server", w.a.URL)
	if _, err := run(t, "api", "login", "pet", "--web", "--client-id", "c"); err == nil || !strings.Contains(err.Error(), "declares no scheme with browser login; provide --issuer, or --auth-url and --token-url") {
		t.Errorf("sem esquema: %v", err)
	}
	so := filepath.Join(t.TempDir(), "chave.yaml")
	os.WriteFile(so, []byte("openapi: 3.0.3\ninfo: {title: t, version: '1'}\ncomponents:\n  securitySchemes:\n    chave: {type: apiKey, in: header, name: X-Key}\npaths: {}\n"), 0o600)
	mustRun(t, "api", "add", "um", so, "--server", w.a.URL)
	if _, err := run(t, "api", "login", "um", "--web", "--client-id", "c"); err == nil || !strings.Contains(err.Error(), "the spec schemes (chave (apiKey in header)) have no browser login; provide --issuer") {
		t.Errorf("só apiKey: %v", err)
	}
	if _, err := run(t, "api", "login", "um", "--web", "--client-id", "c", "--auth-url", w.p.AuthURL(), "--token-url", w.p.TokenURL()); err == nil || !strings.Contains(err.Error(), "do not receive the browser token") {
		t.Errorf("sem oauth2: %v", err)
	}
}

// T06: login completo pela spec, com confirmação; resumo antes do
// navegador; todos os campos gravados; nenhum segredo na saída
// (SPEC-008-06, 07, 09, 11, 12, 19, 36).
func TestLoginWebPelaSpec(t *testing.T) {
	w := novoWeb(t, "web", oauthFix)
	errw := capturaStderr(t)
	var out bytes.Buffer
	ordem := ""
	oauth.OpenBrowser = func(u string) error {
		ordem = out.String()
		return w.p.Open(u)
	}
	terminalLogin(t, "y\n", "")
	err := Run([]string{"api", "login", w.api, "--web", "--client-id", clienteWeb, "--scheme", "entra"}, &out)
	if err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	o := out.String()
	for _, s := range []string{"API:                     " + credOrigin(w.a.URL), "Authorization URL:       " + credOrigin(w.p.URL),
		"Token URL:               " + credOrigin(w.p.URL), "client_id:               " + clienteWeb, "Scopes:                  escopo-a escopo-b",
		"come from the spec and are not on", "saved in the keychain", "the token expires at"} {
		if !strings.Contains(o, s) {
			t.Errorf("saída sem %q:\n%s", s, o)
		}
	}
	if !strings.Contains(ordem, "client_id:") || !strings.Contains(ordem, "Continue?") {
		t.Error("o resumo e a confirmação não vieram antes do navegador")
	}
	if !strings.Contains(errw.String(), "If the browser does not open, visit: "+w.p.AuthURL()+"?") {
		t.Errorf("stderr sem a URL: %q", errw.String())
	}
	if pr := w.p.Problems(); len(pr) > 0 {
		t.Errorf("o provedor achou: %v", pr)
	}
	if pg := w.p.WaitPage(5 * time.Second); !strings.Contains(pg, "Login complete") {
		t.Errorf("página: %q", pg)
	}
	c, err := keystore.Load(w.api)
	if err != nil || c == nil || c.OAuth == nil {
		t.Fatalf("gravado: %v", err)
	}
	g := c.OAuth
	if !strings.HasPrefix(c.Value, oauthtest.SentAccess) || !strings.HasPrefix(g.Refresh, oauthtest.SentRefresh) || g.ClientID != clienteWeb ||
		g.AuthURL != w.p.AuthURL() || g.TokenURL != w.p.TokenURL() || strings.Join(g.Scopes, " ") != "escopo-a escopo-b" ||
		strings.Join(g.Granted, " ") != "escopo-a escopo-b" || g.Expiry.IsZero() || c.Origin != credOrigin(w.a.URL) || c.Scheme.Name != "entra" {
		t.Errorf("campos gravados: client_id %q escopos %v", g.ClientID, g.Scopes)
	}
	w.semSegredo(t, o, errw.String(), w.p.LastPage())
	// O id_token não é gravado.
	if strings.Contains(g.Refresh+c.Value, oauthtest.SentIDToken) {
		t.Error("id_token gravado")
	}
}

func credOrigin(u string) string { return credential.OriginOf(u) }

// T06: endereços da spec em outra origem: sem terminal e com "n", recusa
// sem gravar; por flag e na origem da API (relativos), sem pergunta
// (SPEC-008-07).
func TestLoginWebConfirmacao(t *testing.T) {
	w := novoWeb(t, "web", oauthFix)
	_, err := w.login(t, "--scheme", "entra")
	if err == nil || !strings.Contains(err.Error(), "provide the URLs by flag (--issuer, or --auth-url and --token-url)") {
		t.Errorf("sem terminal: %v", err)
	}
	w.nadaGravado(t)
	terminalLogin(t, "n\n", "")
	if _, err := w.login(t, "--scheme", "entra"); err == nil || !strings.Contains(err.Error(), "canceled") {
		t.Errorf("n: %v", err)
	}
	w.nadaGravado(t)

	// Por flag: sem pergunta (o terminal simulado não tem resposta).
	terminalLogin(t, "", "")
	out, err := w.login(t, "--scheme", "entra", "--auth-url", w.p.AuthURL(), "--token-url", w.p.TokenURL(), "--scope", "x")
	if err != nil || strings.Contains(out, "Continue?") || !strings.Contains(out, "come from:          flag") {
		t.Errorf("por flag: %v\n%s", err, out)
	}
	// Relativos na origem da API: resolvidos contra a base, sem pergunta.
	out, err = w.login(t, "--scheme", "relativo")
	if err != nil || strings.Contains(out, "Continue?") {
		t.Fatalf("relativo: %v\n%s", err, out)
	}
	if c, _ := keystore.Load(w.api); c.OAuth.TokenURL != w.a.URL+"/oauth/token" || c.OAuth.AuthURL != w.a.URL+"/oauth/authorize" {
		t.Errorf("relativos: %s %s", c.OAuth.AuthURL, c.OAuth.TokenURL)
	}
}

// T06: flag vence a spec; descoberta pelo emissor com offline_access;
// openIdConnect da spec; Swagger 2.0 accessCode (SPEC-008-03, 04, 09).
func TestLoginWebEnderecos(t *testing.T) {
	w := novoWeb(t, "web", oauthFix)
	outro := oauthtest.New()
	defer outro.Close()
	outro.Set(func(p *oauthtest.Provider) { p.ClientID = clienteWeb; p.Offline = true })
	out, err := w.login(t, "--scheme", "entra", "--issuer", outro.URL, "--scope", "openid")
	if err != nil || len(w.p.Requests()) != 0 || outro.Count("/token") != 1 {
		t.Fatalf("emissor por flag: %v\n%s", err, out)
	}
	if c, _ := keystore.Load(w.api); c.OAuth.Issuer != outro.URL || strings.Join(c.OAuth.Scopes, " ") != "openid offline_access" {
		t.Errorf("descoberta: %q %v", c.OAuth.Issuer, c.OAuth.Scopes)
	}
	outro.Set(func(p *oauthtest.Provider) { p.Issuer = "https://outro.example.com" })
	if _, err := w.login(t, "--scheme", "entra", "--issuer", outro.URL, "--scope", "a"); err == nil || !strings.Contains(err.Error(), "https://outro.example.com") || !strings.Contains(err.Error(), outro.URL) {
		t.Errorf("issuer diferente: %v", err)
	}
	// Sem --scope no openIdConnect: a spec não tem escopos.
	if _, err := w.login(t, "--scheme", "oidc"); err == nil || !strings.Contains(err.Error(), "no scope") {
		t.Errorf("oidc sem escopo: %v", err)
	}
	terminalLogin(t, "y\n", "")
	if out, err := w.login(t, "--scheme", "oidc", "--scope", "openid"); err != nil || !strings.Contains(out, "openIdConnectUrl") {
		t.Errorf("oidc: %v\n%s", err, out)
	}

	sw := novoWeb(t, "sw2", oauthSw2Fix)
	terminalLogin(t, "y\n", "")
	if out, err := sw.login(t); err != nil || !strings.Contains(out, "saved in the keychain (scheme entra)") {
		t.Errorf("Swagger 2.0 accessCode: %v\n%s", err, out)
	}
}

// T06: navegador que não abre, state errado antes do certo, recusa do
// provedor e substituição sem resto (SPEC-008-11, 14, 15, 22).
func TestLoginWebNavegador(t *testing.T) {
	w := novoWeb(t, "web", oauthFix)
	errw := capturaStderr(t)
	done := make(chan struct{})
	oauth.OpenBrowser = func(u string) error {
		go func() { defer close(done); w.p.Browse(u) }() // a pessoa abre a URL à mão
		return errors.New("sem navegador")
	}
	w.p.Set(func(p *oauthtest.Provider) { p.WrongFirst = true })
	terminalLogin(t, "y\n", "")
	out, err := w.login(t, "--scheme", "entra")
	if err != nil || !strings.Contains(errw.String(), "Warning: the browser did not open (sem navegador)") {
		t.Fatalf("%v\n%s\n%s", err, out, errw.String())
	}
	<-done // o login termina antes de Browse registrar a página final
	pages := strings.Join(w.p.Pages, "\n")
	if !strings.Contains(pages, "Invalid response") || !strings.Contains(pages, "Login complete") {
		t.Errorf("páginas: %q", pages)
	}

	// Login colado por cima.
	terminalLogin(t, "", sentLogin)
	if _, err := run(t, "api", "login", w.api, "--scheme", "entra"); err != nil {
		t.Fatal(err)
	}
	if c, _ := keystore.Load(w.api); c == nil || c.OAuth != nil {
		t.Error("colado sobre web")
	}

	// Recusa do provedor: nada gravado (a credencial colada continua).
	oauth.OpenBrowser = w.p.Open
	w.p.Set(func(p *oauthtest.Provider) { p.Deny = true; p.WrongFirst = false })
	terminalLogin(t, "y\n", "")
	_, err = w.login(t, "--scheme", "entra")
	if err == nil || !strings.Contains(err.Error(), "access_denied: a pessoa recusou") || strings.ContainsAny(err.Error(), "\n\u202e") || !strings.Contains(err.Error(), "nothing was written") {
		t.Errorf("access_denied: %v", err)
	}
	if c, _ := keystore.Load(w.api); c == nil || c.Value != sentLogin {
		t.Error("a recusa mexeu na credencial")
	}
	w.semSegredo(t, out, errw.String(), errText(err))
}

// #73: --server inválido é recusado antes de renovar a credencial vencendo:
// sem ida ao /token, sem escrita no chaveiro e sem chamada à API, em call e
// nos comandos gerados (#68).
func TestServerInvalidoNaoRenova(t *testing.T) {
	w := novoWeb(t, "web", oauthFix)
	w.p.Set(func(p *oauthtest.Provider) { p.ExpiresIn = 30 })
	terminalLogin(t, "", "")
	if _, err := w.login(t, "--scheme", "entra", "--auth-url", w.p.AuthURL(), "--token-url", w.p.TokenURL(), "--scope", "a"); err != nil {
		t.Fatal(err)
	}
	antes, _ := keystore.Load(w.api)
	tokens, chamadas := w.p.Count("/token"), len(w.a.vistos())
	for _, ruim := range []string{"http://127.0.0.1:1/?x=1", "http://u:s3nh4@127.0.0.1:1", "ftp://127.0.0.1:1"} {
		for _, args := range [][]string{
			{"call", w.api, "listItens", "--server", ruim},
			{w.api, "itens", "get", "--server", ruim},
		} {
			if _, err := run(t, args...); err == nil || !strings.Contains(err.Error(), "--server") {
				t.Errorf("%q: %v", args, err)
			}
			depois, _ := keystore.Load(w.api)
			if w.p.Count("/token") != tokens || depois.Value != antes.Value || depois.OAuth.Refresh != antes.OAuth.Refresh || len(w.a.vistos()) != chamadas {
				t.Fatalf("%q: renovou, gravou ou chamou a API antes de recusar o --server", args)
			}
		}
	}
	// Controle: com o --server válido do próprio registro, a mesma chamada renova.
	mustRun(t, "call", w.api, "listItens")
	if w.p.Count("/token") != tokens+1 {
		t.Error("o controle não renovou: o teste não exercita a renovação")
	}
}

// T07: chamada com o token vencendo renova antes do envio, grava o par novo
// e a API recebe o token novo; --dry-run não renova; sem validade, nunca
// renova; variável vale sem renovar; segredos só onde devem (SPEC-008-23 a
// 25, 28, 30, 36).
func TestRenovacaoNaChamada(t *testing.T) {
	w := novoWeb(t, "web", oauthFix)
	errw := capturaStderr(t)
	w.p.Set(func(p *oauthtest.Provider) { p.ExpiresIn = 30 })
	terminalLogin(t, "", "")
	if _, err := w.login(t, "--scheme", "entra", "--auth-url", w.p.AuthURL(), "--token-url", w.p.TokenURL(), "--scope", "a"); err != nil {
		t.Fatal(err)
	}
	antes, _ := keystore.Load(w.api)
	tokens := w.p.Count("/token")

	dry := mustRun(t, "call", w.api, "listItens", "--dry-run")
	if !strings.Contains(dry, "Authorization: *** (login)") || w.p.Count("/token") != tokens {
		t.Errorf("--dry-run: %q", dry)
	}
	if c, _ := keystore.Load(w.api); c.Value != antes.Value {
		t.Error("--dry-run gravou")
	}

	out := mustRun(t, "call", w.api, "listItens")
	depois, _ := keystore.Load(w.api)
	if w.p.Count("/token") != tokens+1 || depois.Value == antes.Value || depois.OAuth.Refresh == antes.OAuth.Refresh {
		t.Fatal("não renovou")
	}
	if got := w.a.ultimo().Header.Get("Authorization"); got != "Bearer "+depois.Value {
		t.Error("a API não recebeu o token novo")
	}
	// Comando gerado também renova (o par novo ainda vence em 30 s).
	mustRun(t, w.api, "itens", "get")
	if w.p.Count("/token") != tokens+2 {
		t.Error("comando gerado não renovou")
	}
	// security: [] não leva o token.
	mustRun(t, "call", w.api, "getPublico")
	if h := w.a.ultimo().Header.Get("Authorization"); h != "" {
		t.Error("security: [] levou credencial")
	}
	// Variável definida: vale ela, sem renovar.
	n := w.p.Count("/token")
	t.Setenv("GH_OPENAPI_TOKEN_WEB", "da-variavel")
	mustRun(t, "call", w.api, "listItens")
	if w.a.ultimo().Header.Get("Authorization") != "Bearer da-variavel" || w.p.Count("/token") != n {
		t.Error("variável não valeu sozinha")
	}
	if st := mustRun(t, "api", "status", w.api); !strings.Contains(st, "GH_OPENAPI_TOKEN_WEB variable (the keychain also has one, ignored)") {
		t.Errorf("status com variável: %s", st)
	}
	t.Setenv("GH_OPENAPI_TOKEN_WEB", "")

	// Sem validade: nunca renova.
	w.p.Set(func(p *oauthtest.Provider) { p.ExpiresIn = nil })
	if _, err := w.login(t, "--scheme", "entra", "--auth-url", w.p.AuthURL(), "--token-url", w.p.TokenURL(), "--scope", "a"); err != nil {
		t.Fatal(err)
	}
	n = w.p.Count("/token")
	mustRun(t, "call", w.api, "listItens")
	mustRun(t, "call", w.api, "listItens")
	if w.p.Count("/token") != n {
		t.Error("sem validade renovou")
	}
	if st := mustRun(t, "api", "status", w.api); !strings.Contains(st, "unknown") {
		t.Errorf("status: %s", st)
	}

	// 24: código e renovação só no /token; token de acesso nunca no provedor;
	// a API nunca vê código nem renovação.
	for _, r := range w.p.Requests() {
		h := strings.Join(r.Header.Values("Authorization"), "")
		if strings.Contains(h, oauthtest.SentAccess) || r.Form.Has("client_secret") {
			t.Errorf("%s %s levou credencial", r.Method, r.Path)
		}
		if (r.Form.Has("code") || r.Form.Has("refresh_token")) && r.Path != "/token" {
			t.Errorf("segredo em %s", r.Path)
		}
	}
	for _, v := range w.a.vistos() {
		all := v.URI + v.Body + strings.Join(v.Header.Values("Authorization"), "")
		if strings.Contains(all, oauthtest.SentCode) || strings.Contains(all, oauthtest.SentRefresh) {
			t.Errorf("a API viu código ou renovação em %s", v.URI)
		}
	}
	w.semSegredo(t, out, dry, errw.String())
}

// T07: renovação recusada, sem token de renovação ou com o provedor fora do
// ar: a chamada não sai e o erro manda refazer o login; api refresh que
// muda o tokenUrl não muda a renovação (SPEC-008-26, 27, 34).
func TestRenovacaoFalha(t *testing.T) {
	w := novoWeb(t, "web", oauthFix)
	w.p.Set(func(p *oauthtest.Provider) { p.ExpiresIn = 30 })
	terminalLogin(t, "y\n", "")
	if _, err := w.login(t, "--scheme", "entra"); err != nil {
		t.Fatal(err)
	}
	oauth.OpenBrowser = naoAbrir // nenhuma chamada abre o navegador (27)
	// A spec passa a apontar para outro provedor: a renovação segue no gravado.
	outro := oauthtest.New()
	defer outro.Close()
	os.WriteFile(w.spec, []byte(strings.ReplaceAll(mustRead(t, w.spec), w.p.URL, outro.URL)), 0o600)
	mustRun(t, "api", "refresh", w.api)
	n := w.p.Count("/token")
	mustRun(t, "call", w.api, "listItens")
	if w.p.Count("/token") != n+1 || outro.Count("/token") != 0 {
		t.Error("a renovação não usou o endereço gravado")
	}

	chamadas := len(w.a.vistos())
	w.p.Set(func(p *oauthtest.Provider) { p.TokenMode = oauthtest.TokenRefuse })
	_, err := run(t, "call", w.api, "listItens")
	if err == nil || !strings.Contains(err.Error(), "gh openapi api login --web web") || !strings.Contains(err.Error(), "nothing was sent") || len(w.a.vistos()) != chamadas {
		t.Errorf("recusa: %v", err)
	}
	st := mustRun(t, "api", "status", w.api)
	if !strings.Contains(st, "refused by the provider") {
		t.Errorf("status depois da recusa: %s", st)
	}
	w.semSegredo(t, st, errText(err))

	w.p.Close()
	if _, err := run(t, "call", w.api, "listItens"); err == nil || !strings.Contains(err.Error(), "gh openapi api login --web web") || len(w.a.vistos()) != chamadas {
		t.Errorf("provedor fora do ar: %v", err)
	}
}

func mustRead(t *testing.T, f string) string {
	t.Helper()
	b, err := os.ReadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// T08: o servidor MCP renova como a CLI, sem navegador; recusa dá erro da
// tool com a instrução e o servidor segue; o login refeito vale sem
// reiniciar; nenhuma tool recebe token, código, client_id nem endereço do
// provedor (SPEC-008-31 a 33).
func TestMCPRenovacao(t *testing.T) {
	w := novoWeb(t, "web", oauthFix)
	w.p.Set(func(p *oauthtest.Provider) { p.ExpiresIn = 30 })
	terminalLogin(t, "", "")
	if _, err := w.login(t, "--scheme", "entra", "--auth-url", w.p.AuthURL(), "--token-url", w.p.TokenURL(), "--scope", "a"); err != nil {
		t.Fatal(err)
	}
	oauth.OpenBrowser = naoAbrir
	cs, errw := servir(t, w.api)
	n := w.p.Count("/token")
	text, isErr := chamarTool(t, cs, "itens_get", nil)
	c, _ := keystore.Load(w.api)
	if isErr || w.p.Count("/token") != n+1 || w.a.ultimo().Header.Get("Authorization") != "Bearer "+c.Value {
		t.Errorf("tool: %q", text)
	}
	w.p.Set(func(p *oauthtest.Provider) { p.TokenMode = oauthtest.TokenRefuse })
	chamadas := len(w.a.vistos())
	text, isErr = chamarTool(t, cs, "itens_get", nil)
	if !isErr || !strings.Contains(text, "gh openapi api login --web web") || len(w.a.vistos()) != chamadas {
		t.Errorf("recusa: %v %q", isErr, text)
	}
	// Login refeito (gravado por outro processo): a chamada seguinte autentica.
	w.p.Set(func(p *oauthtest.Provider) { p.TokenMode = ""; p.ExpiresIn = 3600 })
	oauth.OpenBrowser = w.p.Open
	terminalLogin(t, "", "")
	if _, err := w.login(t, "--scheme", "entra", "--auth-url", w.p.AuthURL(), "--token-url", w.p.TokenURL(), "--scope", "a"); err != nil {
		t.Fatal(err)
	}
	oauth.OpenBrowser = naoAbrir
	c, _ = keystore.Load(w.api)
	if text, isErr := chamarTool(t, cs, "itens_get", nil); isErr || w.a.ultimo().Header.Get("Authorization") != "Bearer "+c.Value {
		t.Errorf("depois do login refeito: %q", text)
	}
	for name, tool := range nomesDasTools(t, cs) {
		raw, _ := json.Marshal(tool.InputSchema)
		b := string(raw)
		for _, bad := range []string{"token", "client_id", "code", "authorization", w.p.URL} {
			if strings.Contains(strings.ToLower(b), strings.ToLower(bad)) {
				t.Errorf("tool %s tem entrada %q", name, bad)
			}
		}
	}
	w.semSegredo(t, text, errw.String())
}

// T09: status mostra o login pelo navegador sem valores; logout e remove
// apagam tudo, e o logout avisa da validade no provedor (SPEC-008-34, 35).
func TestStatusLogoutWeb(t *testing.T) {
	w := novoWeb(t, "web", oauthFix)
	terminalLogin(t, "", "")
	if _, err := w.login(t, "--scheme", "entra", "--auth-url", w.p.AuthURL(), "--token-url", w.p.TokenURL(), "--scope", "a"); err != nil {
		t.Fatal(err)
	}
	st := mustRun(t, "api", "status", w.api)
	for _, s := range []string{"keychain (browser login)", "client_id:", clienteWeb, "Authorization URL:", "Token URL:",
		"Granted scopes:", "Token expiry:", "Refresh token:", "yes"} {
		if !strings.Contains(st, s) {
			t.Errorf("status sem %q:\n%s", s, st)
		}
	}
	if strings.Contains(st, "recusada") {
		t.Error("recusada sem recusa")
	}
	out := mustRun(t, "api", "logout", w.api)
	if !strings.Contains(out, "remain valid at the provider until they expire") {
		t.Errorf("logout: %q", out)
	}
	if c, err := keystore.Load(w.api); c != nil || err != nil {
		t.Error("logout deixou credencial")
	}
	if out := mustRun(t, "api", "logout", w.api); !strings.Contains(out, "There was no credential") {
		t.Errorf("logout sem credencial: %q", out)
	}
	if _, err := w.login(t, "--scheme", "entra", "--auth-url", w.p.AuthURL(), "--token-url", w.p.TokenURL(), "--scope", "a"); err != nil {
		t.Fatal(err)
	}
	mustRun(t, "api", "remove", w.api)
	if c, err := keystore.Load(w.api); c != nil || err != nil {
		t.Error("remove deixou credencial")
	}
	errw := capturaStderr(t)
	run(t, "api", "login", "--help")
	help := errw.String()
	if !strings.Contains(help, "--client-id") {
		t.Errorf("ajuda: %q", help)
	}
	w.semSegredo(t, st, out, help)
	if h := strings.ToLower(help + usageText); strings.Contains(h, "client-secret") || strings.Contains(h, "client_secret") {
		t.Error("ajuda oferece client secret")
	}
}
