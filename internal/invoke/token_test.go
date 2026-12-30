package invoke

import (
	"context"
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
	c, err := client(req)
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

// saltos responde 302 para cada destino, na ordem, e grava a URL e o
// Authorization de cada requisição.
type saltos struct {
	destinos []string
	visto    []string
	versao   string // X-GitHub-Api-Version da primeira requisição
}

func (s *saltos) RoundTrip(r *http.Request) (*http.Response, error) {
	if len(s.visto) == 0 {
		s.versao = r.Header.Get("X-GitHub-Api-Version")
	}
	s.visto = append(s.visto, r.URL.Host+" "+strings.Join(r.Header.Values("Authorization"), ","))
	resp := &http.Response{StatusCode: 200, Header: http.Header{}, Body: http.NoBody, Request: r}
	if n := len(s.visto); n <= len(s.destinos) {
		resp.StatusCode = http.StatusFound
		resp.Header.Set("Location", s.destinos[n-1])
	}
	return resp, nil
}

// Com Authorization da pessoa, o token do gh não vai em nenhum salto
// (SPEC-003-42).
func TestAuthorizationDaPessoaSemTokenDoGh(t *testing.T) {
	ambienteGh(t, "")
	t.Setenv("GH_TOKEN", "falso")
	t.Cleanup(func() { Transport = nil })
	const api, up = "https://api.github.com/x", "https://uploads.github.com/y"
	for _, c := range []struct {
		nome     string
		header   http.Header
		destinos []string
		want     []string
	}{
		{"mesma origem", http.Header{"Authorization": {"meu"}}, []string{api}, []string{"api.github.com meu", "api.github.com meu"}},
		{"outro host do gh", http.Header{"Authorization": {"meu"}}, []string{up}, []string{"api.github.com meu", "uploads.github.com "}},
		{"subdomínio", http.Header{"Authorization": {"meu"}}, []string{"https://gist.github.com/y"}, []string{"api.github.com meu", "gist.github.com "}},
		{"ida e volta", http.Header{"Authorization": {"meu"}}, []string{"https://evil.com/y", up}, []string{"api.github.com meu", "evil.com ", "uploads.github.com "}},
		{"vazio", http.Header{"Authorization": {""}}, []string{up}, []string{"api.github.com ", "uploads.github.com "}},
		{"sem Authorization", http.Header{}, []string{up}, []string{"api.github.com token falso", "uploads.github.com token falso"}},
	} {
		s := &saltos{destinos: c.destinos}
		Transport = s
		req, _ := http.NewRequest("GET", api, nil)
		req.Header = c.header
		fontes := AuthHeaders(req)
		if _, _, _, err := Send(req, nil); err != nil {
			t.Errorf("%s: %v", c.nome, err)
		}
		if !slices.Equal(s.visto, c.want) {
			t.Errorf("%s: %q, queria %q", c.nome, s.visto, c.want)
		}
		if s.versao == "" {
			t.Errorf("%s: sem os headers padrão do cliente do gh", c.nome)
		}
		// Outro envio da mesma requisição, como na paginação: a mesma regra.
		s.visto = nil
		if _, _, _, err := Send(req, nil); err != nil || !slices.Equal(s.visto, c.want) {
			t.Errorf("%s: segundo envio: %q %v, queria %q", c.nome, s.visto, err, c.want)
		}
		doGh := slices.Contains(fontes, AuthHeader{"Authorization", "gh"})
		if doGh != (len(c.header) == 0) {
			t.Errorf("%s: AuthHeaders %v", c.nome, fontes)
		}
	}
}

// SPEC-017-46: com corpo urlencoded, GH_DEBUG=api não põe o corpo (com a
// senha) no stderr; sem ele, o log do go-gh segue como antes.
func TestGhDebugSemCorpoUrlencoded(t *testing.T) {
	ambienteGh(t, "")
	t.Setenv("GH_TOKEN", "falso")
	t.Setenv("GH_DEBUG", "api")
	Transport = &falsoGitHub{auth: map[string]string{}}
	t.Cleanup(func() { Transport = nil })
	log := func(form bool) string {
		f, err := os.CreateTemp(t.TempDir(), "stderr")
		if err != nil {
			t.Fatal(err)
		}
		old := os.Stderr
		os.Stderr = f
		defer func() { os.Stderr = old }()
		req, _ := http.NewRequest("POST", "https://api.github.com/x", strings.NewReader("password=SEGREDO-9f3a"))
		req = req.WithContext(context.WithValue(req.Context(), stateKey{}, &callState{form: form}))
		c, err := client(req)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.Do(req); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(f.Name())
		return string(b)
	}
	if got := log(false); !strings.Contains(got, "SEGREDO-9f3a") {
		t.Fatalf("sem urlencoded o log deveria seguir: %q", got)
	}
	if got := log(true); got != "" {
		t.Errorf("log com urlencoded: %q", got)
	}
}
