//go:build e2e

package e2e

// Login pelo navegador (SPEC-008-20, 38) com o provedor falso e o navegador
// simulado; nenhuma conta real. O chaveiro real só com
// GH_OPENAPI_E2E_REAL_KEYRING=1, que o CI põe dentro do dbus-run-session
// isolado; sem ela, o mock (nunca o chaveiro do desktop de quem roda).
//
// O nome do arquivo faz estes testes rodarem antes dos que chamam
// keyring.MockInit sem condição: o mock troca o chaveiro do processo
// inteiro, sem volta.

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/keystore"
	"github.com/0xHackerSpace/gh-openapi/internal/oauth"
	"github.com/0xHackerSpace/gh-openapi/internal/oauth/oauthtest"
	"github.com/zalando/go-keyring"
)

// realKeyringEnv liga o chaveiro real nos testes e2e.
const realKeyringEnv = "GH_OPENAPI_E2E_REAL_KEYRING"

// chaveiroE2E escolhe o chaveiro do teste: o real só com a variável; sem
// ela, o mock. Com a variável e o chaveiro fora do ar, o teste falha.
func chaveiroE2E(t *testing.T) {
	t.Helper()
	if os.Getenv(realKeyringEnv) != "1" {
		keyring.MockInit()
		t.Logf("chaveiro: MOCK (%s=1 liga o real; só no CI)", realKeyringEnv)
		return
	}
	if err := keystore.Probe(); err != nil {
		t.Fatalf("%s=1, mas o chaveiro do sistema não responde: %v", realKeyringEnv, err)
	}
	t.Log("chaveiro: REAL (Secret Service do sistema)")
}

// TestLoginWebChaveiro faz login pelo navegador com tokens de 8 KiB e 4
// KiB, chama uma API falsa, renova e faz logout.
func TestLoginWebChaveiro(t *testing.T) {
	const api = "e2e-web"
	t.Setenv("GH_CONFIG_DIR", t.TempDir())
	t.Setenv("GH_OPENAPI_TOKEN_E2E_WEB", "")
	chaveiroE2E(t)
	p := oauthtest.New()
	defer p.Close()
	p.Set(func(p *oauthtest.Provider) {
		p.ClientID = "e2e"
		p.AccessSize = 8192
		p.RefreshSize = 4096
		p.ExpiresIn = 30
	})
	oldT, oldB := oauth.Transport, oauth.OpenBrowser
	oauth.Transport, oauth.OpenBrowser = oauthtest.LoopbackOnly, p.Open
	defer func() { oauth.Transport, oauth.OpenBrowser = oldT, oldB }()

	var mu sync.Mutex
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got = append(got, r.Header.Get("Authorization"))
		mu.Unlock()
		w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	b, err := os.ReadFile("../testdata/oauth.yaml")
	if err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(t.TempDir(), "oauth.yaml")
	os.WriteFile(f, []byte(strings.ReplaceAll(string(b), "{{PROVEDOR}}", p.URL)), 0o600)
	runCmd(t, "api", "add", api, f, "--server", srv.URL)
	t.Cleanup(func() { runErr("api", "logout", api) })

	out := runCmd(t, "api", "login", api, "--web", "--client-id", "e2e", "--scheme", "entra",
		"--auth-url", p.AuthURL(), "--token-url", p.TokenURL(), "--scope", "a")
	c, err := keystore.Load(api)
	if err != nil || c == nil || c.OAuth == nil || len(c.Value) != 8192 || len(c.OAuth.Refresh) != 4096 {
		t.Fatalf("credencial lida do chaveiro: %v", err)
	}
	n := p.Count("/token")
	out += runCmd(t, "call", api, "listItens")
	d, _ := keystore.Load(api)
	mu.Lock()
	last := got[len(got)-1]
	mu.Unlock()
	if p.Count("/token") != n+1 || d.Value == c.Value || last != "Bearer "+d.Value {
		t.Error("renovação com tokens grandes no chaveiro")
	}
	out += runCmd(t, "api", "status", api)
	out += runCmd(t, "api", "logout", api)
	if c, _ := keystore.Load(api); c != nil {
		t.Error("logout deixou credencial")
	}
	for _, s := range []string{oauthtest.SentAccess, oauthtest.SentRefresh, oauthtest.SentCode, oauthtest.SentIDToken} {
		if strings.Contains(out, s) {
			t.Errorf("saída com segredo (%s...)", s)
		}
	}
	if pr := p.Problems(); len(pr) > 0 {
		t.Errorf("o provedor achou: %v", pr)
	}
}
