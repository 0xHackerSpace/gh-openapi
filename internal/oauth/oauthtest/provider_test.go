package oauthtest

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func postForm(t *testing.T, u string, f url.Values, auth string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest("POST", u, strings.NewReader(f.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	resp, err := (&http.Client{Transport: LoopbackOnly}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var m map[string]any
	json.NewDecoder(resp.Body).Decode(&m)
	return resp.StatusCode, m
}

// codigo pede um código ao /authorize sem seguir o redirect.
func codigo(t *testing.T, p *Provider, challenge string) string {
	t.Helper()
	q := url.Values{"response_type": {"code"}, "client_id": {"c"}, "redirect_uri": {"http://127.0.0.1:9/callback"},
		"code_challenge": {challenge}, "code_challenge_method": {"S256"}, "state": {strings.Repeat("s", 43)}}
	c := &http.Client{Transport: LoopbackOnly, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := c.Get(p.AuthURL() + "?" + q.Encode())
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	loc, _ := url.Parse(resp.Header.Get("Location"))
	return loc.Query().Get("code")
}

// T01: o provedor falso confere PKCE, uso único do código, rotação e
// registra client_secret e Authorization como falha; só em loopback.
func TestProvedor(t *testing.T) {
	p := New()
	defer p.Close()
	if h, _, _ := net.SplitHostPort(p.Listener.Addr().String()); h != "127.0.0.1" {
		t.Errorf("escuta em %s", h)
	}
	v := strings.Repeat("v", 43)
	sum := sha256.Sum256([]byte(v))
	ch := base64.RawURLEncoding.EncodeToString(sum[:])
	troca := url.Values{"grant_type": {"authorization_code"}, "client_id": {"c"}, "redirect_uri": {"http://127.0.0.1:9/callback"}}

	code := codigo(t, p, ch)
	f := url.Values{}
	for k, vs := range troca {
		f[k] = vs
	}
	f.Set("code", code)
	f.Set("code_verifier", "errado")
	if st, m := postForm(t, p.TokenURL(), f, ""); st != 400 || m["error"] != "invalid_grant" {
		t.Errorf("verificador errado: %d %v", st, m)
	}
	code = codigo(t, p, ch)
	f.Set("code", code)
	f.Set("code_verifier", v)
	st, m := postForm(t, p.TokenURL(), f, "")
	if st != 200 || !strings.HasPrefix(m["access_token"].(string), SentAccess) {
		t.Fatalf("troca: %d %v", st, m)
	}
	if st, _ := postForm(t, p.TokenURL(), f, ""); st != 400 {
		t.Error("código reusado aceito")
	}
	r1 := m["refresh_token"].(string)
	ren := url.Values{"grant_type": {"refresh_token"}, "client_id": {"c"}, "refresh_token": {r1}}
	if st, _ := postForm(t, p.TokenURL(), ren, ""); st != 200 {
		t.Error("renovação")
	}
	if st, _ := postForm(t, p.TokenURL(), ren, ""); st != 400 {
		t.Error("token de renovação antigo aceito depois da rotação")
	}
	ren.Set("client_secret", "x")
	postForm(t, p.TokenURL(), ren, "Basic eA==")
	if pr := strings.Join(p.Problems(), ";"); !strings.Contains(pr, "client_secret") || !strings.Contains(pr, "Authorization") {
		t.Errorf("falhas: %v", pr)
	}
	if _, err := (&http.Client{Transport: LoopbackOnly}).Get("https://example.com/"); err == nil {
		t.Error("transporte de teste saiu de loopback")
	}
}
