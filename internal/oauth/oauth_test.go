package oauth

import (
	"context"
	"encoding/base64"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/0xHackerSpace/gh-openapi/internal/oauth/oauthtest"
	"github.com/zalando/go-keyring"
)

// TestMain: chaveiro mock, configuração temporária, só loopback e nenhum
// navegador de verdade.
func TestMain(m *testing.M) {
	keyring.MockInit()
	dir, err := os.MkdirTemp("", "gh-openapi-oauth-")
	if err != nil {
		panic(err)
	}
	os.Setenv("GH_CONFIG_DIR", dir)
	Transport = oauthtest.LoopbackOnly
	OpenBrowser = func(string) error { return errors.New("teste: navegador real proibido") }
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func provedor(t *testing.T) *oauthtest.Provider {
	t.Helper()
	p := oauthtest.New()
	t.Cleanup(p.Close)
	return p
}

func mustURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// T04: https ou loopback; sem usuário:senha@ nem fragmento (SPEC-008-05).
func TestCheckEndpoint(t *testing.T) {
	for _, ok := range []string{"https://login.example.com/x", "http://127.0.0.1:8080/t", "http://[::1]/t", "http://localhost:9/t"} {
		if err := CheckEndpoint(mustURL(t, ok)); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{"http://exemplo.com/t", "ftp://x/t", "https://user:SENHA-9z@x.com/t", "https://x.com/t#frag", "/relativo"} {
		err := CheckEndpoint(mustURL(t, bad))
		if err == nil || strings.Contains(err.Error(), "SENHA-9z") {
			t.Errorf("%s: %v", bad, err)
		}
	}
}

// T04: descoberta com issuer exato; offline_access só quando listado
// (SPEC-008-04, 09).
func TestDiscover(t *testing.T) {
	p := provedor(t)
	e, err := Discover(context.Background(), p.URL, true)
	if err != nil || e.Auth.String() != p.AuthURL() || e.Token.String() != p.TokenURL() || e.Issuer != p.URL {
		t.Fatalf("%+v %v", e, err)
	}
	if strings.Contains(strings.Join(e.ScopesSupported, " "), "offline_access") {
		t.Error("offline_access sem estar listado")
	}
	p.Set(func(p *oauthtest.Provider) { p.Offline = true })
	if e, _ := Discover(context.Background(), p.URL+"/.well-known/openid-configuration", false); !strings.Contains(strings.Join(e.ScopesSupported, " "), "offline_access") {
		t.Error("offline_access listado não veio")
	}
	for _, iss := range []string{"https://outro.example.com", p.URL + "/"} {
		p.Set(func(p *oauthtest.Provider) { p.Issuer = iss })
		_, err := Discover(context.Background(), p.URL, true)
		if err == nil || !strings.Contains(err.Error(), iss) || !strings.Contains(err.Error(), "("+p.URL+")") {
			t.Errorf("issuer %s: %v", iss, err)
		}
	}
	if _, err := Discover(context.Background(), p.URL+"/sem-sufixo", false); err == nil || !strings.Contains(err.Error(), "emissor desconhecido") {
		t.Errorf("openIdConnectUrl sem sufixo: %v", err)
	}
	if _, err := Discover(context.Background(), "http://exemplo.com", true); err == nil || !strings.Contains(err.Error(), "não é https") {
		t.Errorf("descoberta http fora de loopback: %v", err)
	}
}

// T04: URL de autorização com os parâmetros exatos e a query original;
// PKCE S256 e state de 32 bytes, novos a cada login (SPEC-008-12).
func TestAuthURLPKCEState(t *testing.T) {
	v1, c1, err := NewPKCE()
	v2, c2, _ := NewPKCE()
	s1, _ := NewState()
	s2, _ := NewState()
	if err != nil || v1 == v2 || c1 == c2 || s1 == s2 {
		t.Fatal("pares repetidos")
	}
	if b, err := base64.RawURLEncoding.DecodeString(s1); err != nil || len(b) != 32 {
		t.Errorf("state: %d bytes %v", len(b), err)
	}
	e := Endpoints{Auth: mustURL(t, "https://login.example.com/authorize?tenant=x&prompt=login")}
	u := mustURL(t, AuthURL(e, "cliente", "http://127.0.0.1:5/callback", s1, c1, []string{"a", "b"}))
	q := u.Query()
	want := map[string]string{"response_type": "code", "client_id": "cliente", "redirect_uri": "http://127.0.0.1:5/callback",
		"scope": "a b", "state": s1, "code_challenge": c1, "code_challenge_method": "S256", "tenant": "x", "prompt": "login"}
	for k, v := range want {
		if q.Get(k) != v {
			t.Errorf("%s = %q", k, q.Get(k))
		}
	}
	if len(q) != len(want) {
		t.Errorf("parâmetros a mais: %v", q)
	}
	// O método plain não existe no pacote.
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, _ := os.ReadFile(f)
		if strings.Contains(strings.ToLower(string(b)), "plain") {
			t.Errorf("%s cita plain", f)
		}
	}
}

// login faz o fluxo inteiro contra o provedor, sem cmd: receptor, navegador
// simulado e troca.
func login(t *testing.T, p *oauthtest.Provider) (Token, string, error) {
	t.Helper()
	e := Endpoints{Auth: mustURL(t, p.AuthURL()), Token: mustURL(t, p.TokenURL())}
	r, err := Listen()
	if err != nil {
		t.Fatal(err)
	}
	st, _ := NewState()
	v, c, _ := NewPKCE()
	go p.Browse(AuthURL(e, "cliente", r.RedirectURI(), st, c, []string{"a"}))
	code, err := r.Wait(context.Background(), st)
	if err != nil {
		return Token{}, v, err
	}
	tok, err := Exchange(context.Background(), e, "cliente", code, v, r.RedirectURI())
	return tok, v, err
}

// T04: troca e renovação com o provedor falso; respostas inválidas
// recusadas; redirect do /token não seguido (SPEC-008-18, 24, 25).
func TestExchangeRefresh(t *testing.T) {
	p := provedor(t)
	p.Set(func(p *oauthtest.Provider) { p.ClientID = "cliente"; p.TokenType = "bearer"; p.Scope = "a b" })
	tok, _, err := login(t, p)
	if err != nil || !strings.HasPrefix(tok.Access, oauthtest.SentAccess) || !strings.HasPrefix(tok.Refresh, oauthtest.SentRefresh) ||
		tok.Expiry.IsZero() || strings.Join(tok.Granted, " ") != "a b" {
		t.Fatalf("troca: %v", err)
	}
	if pr := p.Problems(); len(pr) > 0 {
		t.Errorf("o provedor achou: %v", pr)
	}
	tu := mustURL(t, p.TokenURL())
	t2, err := Refresh(context.Background(), tu, "cliente", tok.Refresh, []string{"a"})
	if err != nil || t2.Access == tok.Access || t2.Refresh == tok.Refresh {
		t.Fatalf("renovação: %v", err)
	}
	// Rotação: o token de renovação anterior não vale mais.
	_, err = Refresh(context.Background(), tu, "cliente", tok.Refresh, nil)
	var pe *ProviderError
	if !errors.As(err, &pe) || pe.Code != "invalid_grant" || pe.Status != 400 {
		t.Errorf("renovação com o antigo: %v", err)
	}
	// Sem refresh_token na resposta, o anterior continua.
	p.Set(func(p *oauthtest.Provider) { p.NoRefresh = true })
	if t3, err := Refresh(context.Background(), tu, "cliente", t2.Refresh, nil); err != nil || t3.Refresh != t2.Refresh {
		t.Errorf("sem refresh_token: %v", err)
	}

	for nome, set := range map[string]func(p *oauthtest.Provider){
		"mac":        func(p *oauthtest.Provider) { p.NoRefresh = false; p.TokenType = "mac" },
		"sem access": func(p *oauthtest.Provider) { p.TokenType = ""; p.TokenMode = oauthtest.TokenNoAccess },
	} {
		p.Set(set)
		if _, _, err := login(t, p); err == nil || strings.Contains(err.Error(), "SENTINELA") {
			t.Errorf("%s: %v", nome, err)
		}
	}
	p.Set(func(p *oauthtest.Provider) { p.TokenMode = oauthtest.TokenRedirect })
	if _, _, err := login(t, p); err == nil || !strings.Contains(err.Error(), "redirect") || strings.Contains(err.Error(), "x=1") || p.Count("elsewhere") != 0 {
		t.Errorf("redirect: %v (destino %d)", err, p.Count("elsewhere"))
	}
	// expires_in número, texto e ausente.
	for _, ei := range []any{120, "120", nil} {
		p.Set(func(p *oauthtest.Provider) { p.TokenMode = ""; p.TokenType = ""; p.ExpiresIn = ei })
		tok, _, err := login(t, p)
		if err != nil || (ei == nil) != tok.Expiry.IsZero() {
			t.Errorf("expires_in %v: %v %v", ei, tok.Expiry, err)
		}
		if ei != nil && time.Until(tok.Expiry) > 121*time.Second {
			t.Errorf("expires_in %v: %v", ei, tok.Expiry)
		}
	}
	// Nenhuma requisição ao provedor leva header de autenticação.
	for _, r := range p.Requests() {
		if r.Header.Get("Authorization") != "" || r.Form.Has("client_secret") {
			t.Errorf("%s %s com credencial", r.Method, r.Path)
		}
	}
}

// T04: erro do provedor numa linha, saneado e truncado; nunca o corpo
// (SPEC-008-37).
func TestErroDoProvedor(t *testing.T) {
	p := provedor(t)
	p.Set(func(p *oauthtest.Provider) { p.TokenMode = oauthtest.TokenLong })
	_, v, err := login(t, p)
	msg := err.Error()
	if strings.ContainsAny(msg, "\n\x1b‮") || !strings.Contains(msg, "invalid_request") || !strings.Contains(msg, "linha1 linha2") ||
		!strings.Contains(msg, "…") || len([]rune(msg)) > 500 || strings.Contains(msg, oauthtest.SentBody) || strings.Contains(msg, v) {
		t.Errorf("erro: %q", msg)
	}
	for _, r := range msg {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			t.Errorf("caractere %U", r)
		}
	}
	p.Set(func(p *oauthtest.Provider) { p.TokenMode = oauthtest.TokenNoJSON })
	if _, _, err := login(t, p); err == nil || !strings.Contains(err.Error(), "respondeu 500") || strings.Contains(err.Error(), oauthtest.SentBody) {
		t.Errorf("sem JSON: %v", err)
	}
	// Erro de rede: só o host, nunca a query.
	_, err = Refresh(context.Background(), mustURL(t, "http://127.0.0.1:1/token?segredo=SENTINELA-Q"), "c", "SENTINELA-RENOVACAO-x", nil)
	if err == nil || strings.Contains(err.Error(), "SENTINELA") {
		t.Errorf("rede: %v", err)
	}
}
