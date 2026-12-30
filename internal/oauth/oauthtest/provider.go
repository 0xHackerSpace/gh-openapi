// Package oauthtest é um provedor OAuth2/OIDC falso em loopback e um
// navegador simulado, só para testes (SPEC-008-38): nenhuma rede externa,
// nenhuma conta real. Os tokens são sentinelas, para os testes provarem por
// onde nenhum vaza.
package oauthtest

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Prefixos dos sentinelas; cada token emitido leva um número.
const (
	SentAccess  = "SENTINELA-ACESSO-"
	SentRefresh = "SENTINELA-RENOVACAO-"
	SentCode    = "SENTINELA-CODIGO-"
	SentIDToken = "SENTINELA-IDTOKEN-7d2e"
	SentBody    = "SENTINELA-CORPO-7d2e"
)

// Modos de erro do endereço de token.
const (
	TokenOK       = ""
	TokenRefuse   = "refuse"   // renovação: invalid_grant
	TokenLong     = "long"     // erro com descrição longa e caracteres de controle
	TokenRedirect = "redirect" // 302 para Elsewhere
	TokenNoAccess = "noaccess" // 200 sem access_token
	TokenNoJSON   = "nojson"   // 500 sem JSON
)

// LongDesc é a descrição do modo TokenLong.
var LongDesc = "linha1\nlinha2 \x1b[31mvermelho ‮invertido " + strings.Repeat("x", 5000)

// Req é uma requisição recebida.
type Req struct {
	Method, Path string
	Header       http.Header
	Form         url.Values
	Query        url.Values
}

// Provider é o provedor falso. Os campos de configuração podem mudar entre
// chamadas, sob Set.
type Provider struct {
	*httptest.Server
	Elsewhere *httptest.Server // destino do redirect do modo TokenRedirect

	mu          sync.Mutex
	Issuer      string // devolvido na descoberta; "" = URL do provedor
	Offline     bool   // scopes_supported lista offline_access
	ClientID    string // esperado; "" = qualquer
	AccessSize  int    // tamanho dos tokens de acesso (mínimo o sentinela)
	RefreshSize int
	ExpiresIn   any    // nil = ausente; número ou texto
	TokenType   string // "" = Bearer
	TokenMode   string
	NoRefresh   bool   // não emite token de renovação
	Deny        bool   // /authorize devolve access_denied
	WrongFirst  bool   // o navegador simulado manda antes um retorno com state errado
	Scope       string // "scope" da resposta; "" = ausente
	TokenStatus int    // != 0: o /token responde erro com este status

	seq      int
	codes    map[string]codeInfo
	refresh  map[string]bool
	Hits     map[string]int
	Reqs     []Req
	Failures []string // o que o provedor achou errado no cliente
	Pages    []string // páginas que o navegador simulado viu
}

type codeInfo struct {
	challenge, clientID, redirect string
}

var redirectRe = regexp.MustCompile(`^http://127\.0\.0\.1:[0-9]+/callback$`)
var stateRe = regexp.MustCompile(`^[A-Za-z0-9_-]{43,}$`)

// New sobe o provedor em loopback; Close no fim do teste.
func New() *Provider {
	p := &Provider{codes: map[string]codeInfo{}, refresh: map[string]bool{}, Hits: map[string]int{}, ExpiresIn: 3600}
	p.Server = httptest.NewServer(http.HandlerFunc(p.serve))
	p.Elsewhere = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		p.Hits["elsewhere"]++
		p.mu.Unlock()
		w.Write([]byte(`{"access_token":"` + SentAccess + `fora","token_type":"Bearer"}`))
	}))
	return p
}

// Close fecha os dois servidores.
func (p *Provider) Close() {
	p.Server.Close()
	p.Elsewhere.Close()
}

// Set muda a configuração sob a trava.
func (p *Provider) Set(f func(p *Provider)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	f(p)
}

// Count é o número de requisições a path ("/token", "/authorize", ...).
func (p *Provider) Count(path string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.Hits[path]
}

// Requests é uma cópia das requisições recebidas.
func (p *Provider) Requests() []Req {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]Req(nil), p.Reqs...)
}

// Problems é uma cópia das falhas do cliente registradas.
func (p *Provider) Problems() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.Failures...)
}

// LastPage é a última página que o navegador simulado viu.
// WaitPage espera até d pela página do retorno: o navegador falso roda em
// goroutine e pode gravá-la depois que o login já retornou.
func (p *Provider) WaitPage(d time.Duration) string {
	for fim := time.Now().Add(d); time.Now().Before(fim); time.Sleep(10 * time.Millisecond) {
		if s := p.LastPage(); s != "" {
			return s
		}
	}
	return p.LastPage()
}

func (p *Provider) LastPage() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.Pages) == 0 {
		return ""
	}
	return p.Pages[len(p.Pages)-1]
}

// AuthURL e TokenURL são os endereços do provedor.
func (p *Provider) AuthURL() string  { return p.URL + "/authorize" }
func (p *Provider) TokenURL() string { return p.URL + "/token" }

func (p *Provider) fail(format string, a ...any) {
	p.Failures = append(p.Failures, fmt.Sprintf(format, a...))
}

func (p *Provider) serve(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	p.mu.Lock()
	defer p.mu.Unlock()
	p.Hits[r.URL.Path]++
	form := url.Values{}
	if r.Method == http.MethodPost {
		form = r.PostForm
	}
	p.Reqs = append(p.Reqs, Req{r.Method, r.URL.Path, r.Header.Clone(), form, r.URL.Query()})
	switch r.URL.Path {
	case "/.well-known/openid-configuration":
		iss := p.Issuer
		if iss == "" {
			iss = p.URL
		}
		scopes := []string{"openid", "profile"}
		if p.Offline {
			scopes = append(scopes, "offline_access")
		}
		json.NewEncoder(w).Encode(map[string]any{"issuer": iss, "authorization_endpoint": p.AuthURL(),
			"token_endpoint": p.TokenURL(), "scopes_supported": scopes})
	case "/authorize":
		p.authorize(w, r)
	case "/token":
		p.token(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (p *Provider) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	redirect := q.Get("redirect_uri")
	switch {
	case q.Get("response_type") != "code":
		p.fail("response_type %q", q.Get("response_type"))
	case p.ClientID != "" && q.Get("client_id") != p.ClientID:
		p.fail("client_id %q", q.Get("client_id"))
	case !redirectRe.MatchString(redirect):
		p.fail("redirect_uri %q", redirect)
	case q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "":
		p.fail("code_challenge_method %q", q.Get("code_challenge_method"))
	case !stateRe.MatchString(q.Get("state")):
		p.fail("state too short or not base64url")
	}
	u, err := url.Parse(redirect)
	if err != nil {
		http.Error(w, "invalid redirect_uri", http.StatusBadRequest)
		return
	}
	back := url.Values{"state": {q.Get("state")}}
	if p.Deny {
		back.Set("error", "access_denied")
		back.Set("error_description", "a pessoa\nrecusou ‮")
	} else {
		p.seq++
		code := fmt.Sprintf("%s%d", SentCode, p.seq)
		p.codes[code] = codeInfo{q.Get("code_challenge"), q.Get("client_id"), redirect}
		back.Set("code", code)
	}
	u.RawQuery = back.Encode()
	http.Redirect(w, r, u.String(), http.StatusFound)
}

func (p *Provider) token(w http.ResponseWriter, r *http.Request) {
	f := r.PostForm
	if f.Has("client_secret") {
		p.fail("client_secret no /token")
	}
	if r.Header.Get("Authorization") != "" {
		p.fail("Authorization no /token")
	}
	if p.ClientID != "" && f.Get("client_id") != p.ClientID {
		p.fail("client_id %q no /token", f.Get("client_id"))
		oauthErr(w, "invalid_client", "")
		return
	}
	if p.TokenStatus != 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(p.TokenStatus)
		json.NewEncoder(w).Encode(map[string]string{"error": "temporarily_unavailable"})
		return
	}
	switch p.TokenMode {
	case TokenRedirect:
		http.Redirect(w, r, p.Elsewhere.URL+"/token?x=1", http.StatusFound)
		return
	case TokenLong:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "invalid_request", "error_description": LongDesc, "detalhe": SentBody})
		return
	case TokenNoJSON:
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("<html>" + SentBody + "</html>"))
		return
	}
	switch f.Get("grant_type") {
	case "authorization_code":
		c, ok := p.codes[f.Get("code")]
		delete(p.codes, f.Get("code")) // uso único
		sum := sha256.Sum256([]byte(f.Get("code_verifier")))
		switch {
		case !ok:
			oauthErr(w, "invalid_grant", "unknown or already used code")
			return
		case base64.RawURLEncoding.EncodeToString(sum[:]) != c.challenge:
			oauthErr(w, "invalid_grant", "PKCE verifier does not match")
			return
		case f.Get("redirect_uri") != c.redirect || f.Get("client_id") != c.clientID:
			oauthErr(w, "invalid_grant", "different redirect_uri or client_id")
			return
		}
	case "refresh_token":
		rt := f.Get("refresh_token")
		if p.TokenMode == TokenRefuse || !p.refresh[rt] {
			oauthErr(w, "invalid_grant", "refresh token refused")
			return
		}
		delete(p.refresh, rt) // rotação: o anterior deixa de valer
	default:
		oauthErr(w, "unsupported_grant_type", "")
		return
	}
	p.seq++
	resp := map[string]any{"access_token": pad(fmt.Sprintf("%s%d-", SentAccess, p.seq), p.AccessSize),
		"id_token": SentIDToken}
	if p.TokenMode != TokenNoAccess {
		tt := p.TokenType
		if tt == "" {
			tt = "Bearer"
		}
		resp["token_type"] = tt
	} else {
		delete(resp, "access_token")
		resp["token_type"] = "Bearer"
	}
	if p.ExpiresIn != nil {
		resp["expires_in"] = p.ExpiresIn
	}
	if !p.NoRefresh {
		rt := pad(fmt.Sprintf("%s%d-", SentRefresh, p.seq), p.RefreshSize)
		p.refresh[rt] = true
		resp["refresh_token"] = rt
	}
	if p.Scope != "" {
		resp["scope"] = p.Scope
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func pad(s string, n int) string {
	if len(s) >= n {
		return s
	}
	return s + strings.Repeat("a", n-len(s))
}

func oauthErr(w http.ResponseWriter, code, desc string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	json.NewEncoder(w).Encode(map[string]string{"error": code, "error_description": desc})
}

// Browse é o navegador simulado: abre a URL de autorização, segue o
// redirect até o receptor e guarda a página final em Pages. Com
// WrongFirst, antes manda ao receptor um retorno com state errado.
func (p *Provider) Browse(authURL string) error {
	c := &http.Client{Transport: LoopbackOnly}
	p.mu.Lock()
	wrong := p.WrongFirst
	p.mu.Unlock()
	if wrong {
		u, _ := url.Parse(authURL)
		cb := u.Query().Get("redirect_uri") + "?code=" + SentCode + "falso&state=errado"
		if body, err := get(c, cb); err == nil {
			p.mu.Lock()
			p.Pages = append(p.Pages, body)
			p.mu.Unlock()
		}
	}
	body, err := get(c, authURL)
	p.mu.Lock()
	p.Pages = append(p.Pages, body)
	p.mu.Unlock()
	return err
}

func get(c *http.Client, u string) (string, error) {
	resp, err := c.Get(u)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	return string(b), err
}

// Open serve de oauth.OpenBrowser: o navegador simulado roda em segundo
// plano, como um navegador de verdade.
func (p *Provider) Open(u string) error {
	go p.Browse(u)
	return nil
}

// LoopbackOnly é o transporte dos testes: recusa qualquer host fora de
// loopback, para nenhum teste sair da máquina.
var LoopbackOnly http.RoundTripper = loopbackOnly{}

type loopbackOnly struct{}

func (loopbackOnly) RoundTrip(r *http.Request) (*http.Response, error) {
	h := r.URL.Hostname()
	if ip := net.ParseIP(h); h != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return nil, errors.New("test: non-loopback host refused: " + h)
	}
	return http.DefaultTransport.RoundTrip(r)
}
