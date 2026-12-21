package invoke

import (
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
)

// TestMain isola os testes do diretório de configuração real do usuário
// (registros de APIs ficam em GH_CONFIG_DIR).
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "gh-openapi-test-")
	if err != nil {
		panic(err)
	}
	os.Setenv("GH_CONFIG_DIR", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// ambienteGh isola o teste da configuração real do gh e põe um token falso
// em GH_ENTERPRISE_TOKEN, que o go-gh devolve para qualquer host não-GitHub.
func ambienteGh(t *testing.T, ghHost string) {
	t.Helper()
	t.Setenv("GH_CONFIG_DIR", t.TempDir())
	t.Setenv("GH_PATH", "/nao/existe/gh")
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("GITHUB_ENTERPRISE_TOKEN", "")
	t.Setenv("GH_ENTERPRISE_TOKEN", "falso")
	t.Setenv("GH_HOST", ghHost)
}

// falsoGitHub responde 302 para destino na primeira requisição e grava o
// Authorization que o cliente do go-gh mandou para cada URL.
type falsoGitHub struct {
	destino string
	auth    map[string]string
}

func (f *falsoGitHub) RoundTrip(r *http.Request) (*http.Response, error) {
	f.auth[r.URL.String()] = r.Header.Get("Authorization")
	resp := &http.Response{StatusCode: 200, Header: http.Header{}, Body: http.NoBody, Request: r}
	if len(f.auth) == 1 && f.destino != "" {
		resp.StatusCode = http.StatusFound
		resp.Header.Set("Location", f.destino)
	}
	return resp, nil
}

// enviaToken faz GET em u pelo cliente de client, com redirect para destino
// (se houver), e devolve o Authorization visto em cada URL e o erro.
func enviaToken(t *testing.T, u, destino string) (map[string]string, error) {
	t.Helper()
	f := &falsoGitHub{destino: destino, auth: map[string]string{}}
	Transport = f
	t.Cleanup(func() { Transport = nil })
	req, _ := http.NewRequest("GET", u, nil)
	c, err := client(req.URL)
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Do(req)
	return f.auth, err
}

func TestGhClientTokenSoNoHostCerto(t *testing.T) {
	ambienteGh(t, "")
	t.Setenv("GH_TOKEN", "falso")
	for u, quer := range map[string]bool{
		"https://api.github.com/x":          true, // token de github.com
		"https://API.GitHub.com/x":          true,
		"https://uploads.github.com/x":      true,
		"https://codeload.github.com/x":     true,
		"https://github.com/x":              true,
		"https://eu@api.github.com/x":       false, // userinfo vira Basic no http.Client; o go-gh não sobrescreve
		"https://gist.github.com/x":         false,
		"https://foo.api.github.com/x":      false,
		"http://api.github.com/x":           false,
		"https://api.github.com./x":         false,
		"https://api.github.com@evil.com/x": false,
		"https://api.github.com.evil.com/x": false,
		"https://evilgithub.com/x":          false,
		"https://ghe.corp/api/v3":           false, // GH_ENTERPRISE_TOKEN, host desconhecido
		"https://foo.ghe.com/x":             false,
		"https://api.gİthub.com/x":          false, // o net/http conecta em xn--...
	} {
		got, _ := enviaToken(t, u, "")
		if (got[u] == "token falso") != quer {
			t.Errorf("%s: token enviado=%v, queria %v", u, !quer, quer)
		}
	}
}

// Hosts conhecidos fora do GitHub público: só o host exato, sem subdomínio.
func TestGhClientHostConhecidoExato(t *testing.T) {
	for _, c := range []struct{ ghHost, sim, nao string }{
		{"ghe.corp", "https://ghe.corp/api/v3", "https://api.ghe.corp/x"},
		{"t.ghe.com", "https://t.ghe.com/x", "https://api.t.ghe.com/x"},
		{"github.localhost", "https://github.localhost/x", "https://api.github.localhost/x"},
	} {
		ambienteGh(t, c.ghHost)
		t.Setenv("GH_TOKEN", "falso") // tenancy e github.localhost usam GH_TOKEN
		if got, _ := enviaToken(t, c.sim, ""); got[c.sim] != "token falso" {
			t.Errorf("%s: deveria receber o token", c.sim)
		}
		if got, _ := enviaToken(t, c.nao, ""); got[c.nao] != "" {
			t.Errorf("%s: não deveria receber o token", c.nao)
		}
		// Redirect para o subdomínio: o go-gh recolocaria o token, então falha.
		got, err := enviaToken(t, c.sim, c.nao)
		if err == nil || got[c.nao] != "" {
			t.Errorf("%s -> %s: redirect deveria ser recusado (%v)", c.sim, c.nao, err)
		}
	}
}

// O go-gh recolocaria o token: compara o host com strings.ToLower, que troca
// "İ" por "i".
func TestGhClientRedirectUnicode(t *testing.T) {
	ambienteGh(t, "")
	t.Setenv("GH_TOKEN", "falso")
	got, err := enviaToken(t, "https://api.github.com/x", "https://api.gİthub.com/y")
	if err == nil || len(got) != 1 {
		t.Errorf("redirect seguido: %d requisições, erro %v", len(got), err)
	}
}

// Prova com o cliente real do go-gh que o token só segue redirect https entre
// os hosts de githubHosts e nunca para http, outro subdomínio ou outro host.
func TestGhClientRedirect(t *testing.T) {
	ambienteGh(t, "")
	t.Setenv("GH_TOKEN", "falso")
	for destino, segue := range map[string]bool{
		"https://api.github.com/y":      true,
		"https://API.github.com/y":      true,
		"https://codeload.github.com/y": true, // tarball e zipball
		"https://uploads.github.com/y":  true,
		"https://github.com/y":          true,
		"http://api.github.com/y":       false,
		"http://codeload.github.com/y":  false,
		"https://gist.github.com/y":     false,
		"https://evil.com/y":            true, // segue, mas o go-gh não põe o token
		"http://evil.com/y":             true,
		"https://api.github.com./y":     true, // outro nome para o go-gh: sem token
	} {
		got, err := enviaToken(t, "https://api.github.com/x", destino)
		if (err == nil) != segue {
			t.Errorf("%s: seguiu=%v, queria %v (%v)", destino, err == nil, segue, err)
		}
		for u, a := range got {
			pu, _ := url.Parse(u)
			pode := pu.Scheme == "https" && slices.Contains(githubHosts, strings.ToLower(pu.Hostname()))
			if (a == "token falso") != pode {
				t.Errorf("%s: token em %s=%v, queria %v", destino, u, a != "", pode)
			}
		}
	}
}
