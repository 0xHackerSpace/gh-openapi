// Package oauth faz o login pelo navegador (SPEC-008): descoberta OIDC,
// PKCE e state, URL de autorização, receptor em loopback, troca do código,
// renovação e abertura do navegador. Só biblioteca padrão. Não conhece
// terminal nem MCP; o chaveiro, só pela API do keystore.
//
// Segredos (código, verificador, token de acesso, token de renovação,
// id_token) nunca entram em erro nem em saída: os erros de rede são
// reescritos com só o host, e o erro do provedor só leva error e
// error_description saneados.
package oauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
)

// Transport fica nil em produção; os testes o trocam por um que recusa
// qualquer host fora de loopback, como invoke.Transport.
var Transport http.RoundTripper

const (
	reqTimeout = 30 * time.Second
	maxBody    = 1 << 20
	wellKnown  = "/.well-known/openid-configuration"
)

// Endpoints são os endereços do provedor.
type Endpoints struct {
	Auth, Token     *url.URL
	Issuer          string   // "" sem descoberta
	ScopesSupported []string // da descoberta
}

// Token é a resposta do endereço de token. O id_token é descartado.
type Token struct {
	Access, Refresh string
	Expiry          time.Time // zero = validade desconhecida
	Granted         []string
}

// ProviderError é a recusa do endereço de token ou do retorno: só o código
// e a descrição, saneados.
type ProviderError struct {
	Status     int // 0 no retorno do navegador
	Code, Desc string
	statusText string
}

func (e *ProviderError) Error() string {
	switch {
	case e.Code == "":
		return "the provider responded " + e.statusText
	case e.Desc == "":
		return "the provider refused: " + e.Code
	}
	return fmt.Sprintf("the provider refused: %s: %s", e.Code, e.Desc)
}

// Clean deixa s numa linha: caracteres de controle e de formato (ex.:
// U+202E) viram espaço, e o texto é truncado em 200 runes.
func Clean(s string) string {
	r := []rune(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, s))
	if len(r) > 200 {
		return string(r[:200]) + "…"
	}
	return string(r)
}

// CheckEndpoint aceita só https, ou http em loopback, sem usuário:senha@ e
// sem fragmento. A mensagem nunca repete a senha.
func CheckEndpoint(u *url.URL) error {
	switch {
	case u == nil || u.Host == "":
		return errors.New("URL without host")
	case u.User != nil:
		return errors.New("URL with embedded credential (user:password@) is refused")
	case u.Fragment != "":
		return fmt.Errorf("URL %s with fragment (#) is refused", credential.Origin(u))
	case u.Scheme == "https":
		return nil
	case u.Scheme == "http" && credential.Loopback(u.Hostname()):
		return nil
	}
	return fmt.Errorf("%s is not https (http only on loopback)", credential.Origin(u))
}

// client é o cliente das requisições ao provedor: sem header de
// autenticação nenhum, tempo limitado e redirect nunca seguido.
func client() *http.Client {
	return &http.Client{Transport: Transport, Timeout: reqTimeout,
		CheckRedirect: func(req *http.Request, _ []*http.Request) error {
			u := *req.URL
			u.RawQuery, u.Fragment, u.User = "", "", nil
			return &redirectError{to: u.String()}
		}}
}

type redirectError struct{ to string }

func (e *redirectError) Error() string {
	return "redirected to " + e.to + " (redirect is not followed)"
}

// do envia req e lê a resposta até maxBody. Erro de rede vira texto com só
// o host: *url.Error cita a URL inteira.
func do(req *http.Request, what string) (int, string, []byte, error) {
	resp, err := client().Do(req)
	if err != nil {
		var re *redirectError
		var ue *url.Error
		switch {
		case errors.As(err, &re):
			return 0, "", nil, fmt.Errorf("the %s %s", what, re.Error())
		case errors.As(err, &ue) && ue.Timeout():
			return 0, "", nil, fmt.Errorf("the %s (%s) did not respond within %s", what, req.URL.Host, reqTimeout)
		case errors.As(err, &ue):
			return 0, "", nil, fmt.Errorf("failed to talk to the %s (%s): %s", what, req.URL.Host, Clean(ue.Err.Error()))
		}
		return 0, "", nil, fmt.Errorf("failed to talk to the %s (%s)", what, req.URL.Host)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return 0, "", nil, fmt.Errorf("failed to read the response of the %s (%s)", what, req.URL.Host)
	}
	if len(data) > maxBody {
		return 0, "", nil, fmt.Errorf("the response of the %s (%s) exceeds 1 MiB", what, req.URL.Host)
	}
	return resp.StatusCode, resp.Status, data, nil
}

// Discover lê o documento de descoberta OIDC. Com issuer, raw é o emissor
// e o documento vem de <raw sem / final>/.well-known/openid-configuration;
// sem, raw é o openIdConnectUrl e o emissor esperado é ele sem esse sufixo.
// O issuer do documento tem de ser igual, texto exato, ao esperado.
func Discover(ctx context.Context, raw string, issuer bool) (Endpoints, error) {
	expected, docURL := raw, strings.TrimRight(raw, "/")+wellKnown
	if !issuer {
		var ok bool
		if expected, ok = strings.CutSuffix(raw, wellKnown); !ok {
			return Endpoints{}, fmt.Errorf("the openIdConnectUrl does not end in %s: unknown issuer; provide --issuer, or --auth-url and --token-url", wellKnown)
		}
		docURL = raw
	}
	u, err := url.Parse(docURL)
	if err != nil {
		return Endpoints{}, errors.New("discovery URL invalid")
	}
	if err := CheckEndpoint(u); err != nil {
		return Endpoints{}, fmt.Errorf("discovery URL: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return Endpoints{}, errors.New("discovery URL invalid")
	}
	req.Header.Set("Accept", "application/json")
	code, status, data, err := do(req, "discovery document")
	if err != nil {
		return Endpoints{}, err
	}
	if code != http.StatusOK {
		return Endpoints{}, fmt.Errorf("the discovery document (%s) responded %s", u.Host, Clean(status))
	}
	var d struct {
		Issuer          string   `json:"issuer"`
		Authorization   string   `json:"authorization_endpoint"`
		Token           string   `json:"token_endpoint"`
		ScopesSupported []string `json:"scopes_supported"`
	}
	if json.Unmarshal(data, &d) != nil {
		return Endpoints{}, fmt.Errorf("the discovery document (%s) is not valid JSON", u.Host)
	}
	if d.Issuer != expected {
		return Endpoints{}, fmt.Errorf("the issuer of the discovery document (%s) differs from the requested one (%s)", Clean(d.Issuer), Clean(expected))
	}
	e := Endpoints{Issuer: d.Issuer, ScopesSupported: d.ScopesSupported}
	for _, p := range []struct {
		dst  **url.URL
		raw  string
		name string
	}{{&e.Auth, d.Authorization, "authorization_endpoint"}, {&e.Token, d.Token, "token_endpoint"}} {
		v, err := url.Parse(p.raw)
		if err != nil || p.raw == "" || !v.IsAbs() {
			return Endpoints{}, fmt.Errorf("the discovery document has no valid %s", p.name)
		}
		*p.dst = v
	}
	return e, nil
}

func random32() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

// NewPKCE dá um verificador de 32 bytes aleatórios e o desafio S256 dele.
func NewPKCE() (verifier, challenge string, err error) {
	if verifier, err = random32(); err != nil {
		return "", "", err
	}
	sum := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(sum[:]), nil
}

// NewState dá um state de 256 bits aleatórios.
func NewState() (string, error) { return random32() }

// AuthURL é a URL de autorização: mantém a query que o endereço já tem e
// define os parâmetros do código com PKCE S256.
func AuthURL(e Endpoints, clientID, redirect, state, challenge string, scopes []string) string {
	u := *e.Auth
	q := u.Query()
	q.Set("response_type", "code")
	q.Set("client_id", clientID)
	q.Set("redirect_uri", redirect)
	q.Set("scope", strings.Join(scopes, " "))
	q.Set("state", state)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	u.RawQuery = q.Encode()
	return u.String()
}

// Exchange troca o código no endereço de token, com o verificador.
func Exchange(ctx context.Context, e Endpoints, clientID, code, verifier, redirect string) (Token, error) {
	return post(ctx, e.Token, url.Values{"grant_type": {"authorization_code"}, "code": {code},
		"redirect_uri": {redirect}, "client_id": {clientID}, "code_verifier": {verifier}})
}

// Refresh renova no endereço de token gravado. Sem token de renovação na
// resposta, o anterior continua.
func Refresh(ctx context.Context, tokenURL *url.URL, clientID, refresh string, scopes []string) (Token, error) {
	f := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}, "client_id": {clientID}}
	if len(scopes) > 0 {
		f.Set("scope", strings.Join(scopes, " "))
	}
	t, err := post(ctx, tokenURL, f)
	if err == nil && t.Refresh == "" {
		t.Refresh = refresh
	}
	return t, err
}

// post envia o formulário ao endereço de token e valida a resposta.
func post(ctx context.Context, tokenURL *url.URL, form url.Values) (Token, error) {
	if err := CheckEndpoint(tokenURL); err != nil {
		return Token{}, fmt.Errorf("token URL: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL.String(), strings.NewReader(form.Encode()))
	if err != nil {
		return Token{}, errors.New("token URL invalid")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	code, status, data, err := do(req, "token URL")
	if err != nil {
		return Token{}, err
	}
	var r struct {
		Access    string          `json:"access_token"`
		Type      string          `json:"token_type"`
		ExpiresIn json.RawMessage `json:"expires_in"`
		Refresh   string          `json:"refresh_token"`
		Scope     string          `json:"scope"`
		Error     string          `json:"error"`
		Desc      string          `json:"error_description"`
	}
	jerr := json.Unmarshal(data, &r)
	if code < 200 || code > 299 {
		pe := &ProviderError{Status: code, statusText: Clean(status)}
		if jerr == nil {
			pe.Code, pe.Desc = Clean(r.Error), Clean(r.Desc)
		}
		return Token{}, pe
	}
	switch {
	case jerr != nil:
		return Token{}, errors.New("the token URL response is not valid JSON")
	case r.Access == "":
		return Token{}, errors.New("the token URL response has no access_token")
	case !strings.EqualFold(r.Type, "bearer"):
		return Token{}, fmt.Errorf("the token URL returned token_type %q; only Bearer is accepted", Clean(r.Type))
	}
	t := Token{Access: r.Access, Refresh: r.Refresh, Granted: strings.Fields(r.Scope)}
	if n := strings.Trim(string(r.ExpiresIn), `"`); n != "" && n != "null" {
		secs, err := strconv.ParseInt(n, 10, 64)
		if err != nil || secs < 0 {
			return Token{}, errors.New("the token URL response has an invalid expires_in")
		}
		t.Expiry = time.Now().Add(time.Duration(secs) * time.Second)
	}
	return t, nil
}
