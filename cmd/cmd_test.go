package cmd

import (
	"bytes"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
)

const (
	petstore  = "../testdata/petstore.yaml"
	openapi31 = "../testdata/openapi31.yaml"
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

func run(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := Run(args, &out)
	return out.String(), err
}

func TestSemArgumentosMostraAjuda(t *testing.T) {
	out, err := run(t)
	if err != nil || !strings.Contains(out, "gh openapi") {
		t.Fatalf("ajuda inesperada: %q %v", out, err)
	}
}

func TestComandoDesconhecido(t *testing.T) {
	if _, err := run(t, "xyz"); err == nil {
		t.Error("esperava erro")
	}
}

func TestList(t *testing.T) {
	out, err := run(t, "list", petstore)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"listPets", "createPet", "getPet"} {
		if !strings.Contains(out, id) {
			t.Errorf("faltou %s em %q", id, out)
		}
	}
	out, _ = run(t, "list", petstore, "--filter", "detalha")
	if strings.Contains(out, "listPets") || !strings.Contains(out, "getPet") {
		t.Errorf("filtro falhou: %q", out)
	}
}

func TestShow(t *testing.T) {
	out, err := run(t, "show", petstore, "getPet")
	if err != nil || !strings.Contains(out, "petId") || !strings.Contains(out, "obrigatório") {
		t.Fatalf("show inesperado: %q %v", out, err)
	}
	if _, err := run(t, "show", petstore, "GET /pets/{petId}"); err != nil {
		t.Errorf("busca por método+caminho falhou: %v", err)
	}
	if _, err := run(t, "show", petstore, "nope"); err == nil {
		t.Error("esperava erro")
	}
}

func TestCallDryRun(t *testing.T) {
	out, err := run(t, "call", petstore, "getPet", "-p", "petId=a b", "--dry-run")
	if err != nil || !strings.Contains(out, "GET http://localhost/v1/pets/a%20b") {
		t.Fatalf("dry-run inesperado: %q %v", out, err)
	}
	if _, err := run(t, "call", petstore, "getPet", "--dry-run"); err == nil {
		t.Error("esperava erro de parâmetro obrigatório")
	}
	if _, err := run(t, "call", petstore, "listPets", "-p", "x=1", "--dry-run"); err == nil {
		t.Error("esperava erro de parâmetro inexistente")
	}
}

func TestCallEnviaRequisicao(t *testing.T) {
	var gotMethod, gotURL, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotURL = r.Method, r.URL.String()
		b := new(bytes.Buffer)
		b.ReadFrom(r.Body)
		gotBody = b.String()
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	out, err := run(t, "call", petstore, "listPets", "--server", srv.URL, "-p", "limit=5")
	if err != nil || gotMethod != "GET" || gotURL != "/pets?limit=5" || !strings.Contains(out, `"ok": true`) {
		t.Fatalf("GET: %q %q %q %v", gotMethod, gotURL, out, err)
	}
	if _, err = run(t, "call", petstore, "createPet", "--server", srv.URL, "-f", "name=rex", "-f", "age=3"); err != nil {
		t.Fatal(err)
	}
	if gotMethod != "POST" || !strings.Contains(gotBody, `"name":"rex"`) || !strings.Contains(gotBody, `"age":3`) {
		t.Errorf("POST: %s %s", gotMethod, gotBody)
	}
}

func TestCallErroHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"erro":"x"}`, 404)
	}))
	defer srv.Close()
	if _, err := run(t, "call", petstore, "getPet", "--server", srv.URL, "-p", "petId=1"); err == nil {
		t.Error("esperava erro para HTTP 404")
	}
}

func TestOpenAPI31(t *testing.T) {
	out, err := run(t, "list", openapi31)
	if err != nil || !strings.Contains(out, "listRecipes") || !strings.Contains(out, "getRecipe") {
		t.Fatalf("list: %q %v", out, err)
	}
	out, err = run(t, "show", openapi31, "listRecipes")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"search", "orderBy"} {
		if !strings.Contains(out, p+strings.Repeat(" ", 20-len(p))+" query   string|null") {
			t.Errorf("tipo de %s não é string|null: %q", p, out)
		}
	}
	out, err = run(t, "call", openapi31, "getRecipe", "-p", "slug=bolo", "--server", "http://x", "--dry-run")
	if err != nil || !strings.Contains(out, "GET http://x/recipes/bolo") {
		t.Fatalf("dry-run: %q %v", out, err)
	}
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

// servidor grava o header Authorization recebido em *auth.
func servidor(auth *string, comTLS bool) *httptest.Server {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*auth = r.Header.Get("Authorization")
		w.Write([]byte(`{}`))
	})
	if comTLS {
		return httptest.NewTLSServer(h)
	}
	return httptest.NewServer(h)
}

// confiaEm faz o transporte aceitar o certificado autoassinado dos servidores
// de teste, inclusive acessados como "localhost".
func confiaEm(t *testing.T, _ *httptest.Server) {
	t.Helper()
	testTransport = &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	t.Cleanup(func() { testTransport = nil })
}

func TestCallNaoEnviaTokenParaHostDesconhecido(t *testing.T) {
	ambienteGh(t, "")
	var got string
	srv := servidor(&got, true)
	defer srv.Close()
	confiaEm(t, srv)
	if _, err := run(t, "call", petstore, "listPets", "--server", srv.URL); err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Error("token enviado a host que o gh não conhece")
	}
}

func TestCallNaoEnviaTokenSemHTTPS(t *testing.T) {
	ambienteGh(t, "127.0.0.1")
	var got string
	srv := servidor(&got, false)
	defer srv.Close()
	if _, err := run(t, "call", petstore, "listPets", "--server", srv.URL); err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Error("token enviado por http")
	}
}

func TestCallEnviaTokenParaHostConhecido(t *testing.T) {
	ambienteGh(t, "127.0.0.1")
	var got string
	srv := servidor(&got, true)
	defer srv.Close()
	confiaEm(t, srv)
	if _, err := run(t, "call", petstore, "listPets", "--server", srv.URL); err != nil {
		t.Fatal(err)
	}
	if got != "token falso" {
		t.Error("token do host conhecido não foi enviado")
	}
	// Authorization passado com -H continua valendo.
	if _, err := run(t, "call", petstore, "listPets", "--server", srv.URL, "-H", "Authorization: Bearer meu"); err != nil {
		t.Fatal(err)
	}
	if got != "Bearer meu" {
		t.Error("o -H Authorization foi trocado")
	}
}

func TestCallRedirectNaoLevaToken(t *testing.T) {
	ambienteGh(t, "127.0.0.1")
	var gotHTTP, gotOutro, gotOrigem string
	semTLS := servidor(&gotHTTP, false)
	defer semTLS.Close()
	outro := servidor(&gotOutro, true) // mesmo processo, acessado como "localhost"
	defer outro.Close()
	destino := ""
	origem := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotOrigem = r.Header.Get("Authorization")
		if r.URL.Path == "/fim" {
			w.Write([]byte(`{}`))
			return
		}
		http.Redirect(w, r, destino, http.StatusFound)
	}))
	defer origem.Close()
	confiaEm(t, origem)

	// http para o mesmo host: o go-gh recolocaria o token, então não segue.
	destino, gotHTTP = semTLS.URL+"/x", ""
	if _, err := run(t, "call", petstore, "listPets", "--server", origem.URL); err == nil || !strings.Contains(err.Error(), "não seguido") {
		t.Errorf("redirect para http deveria ser recusado: %v", err)
	}
	if gotHTTP != "" {
		t.Error("token seguiu para http")
	}
	// Outro host: segue, sem o token.
	destino, gotOutro = strings.Replace(outro.URL, "127.0.0.1", "localhost", 1)+"/x", "x"
	if _, err := run(t, "call", petstore, "listPets", "--server", origem.URL); err != nil {
		t.Fatal(err)
	}
	if gotOutro != "" {
		t.Error("token seguiu para outro host")
	}
	// Mesmo host por https: segue com o token.
	destino, gotOrigem = origem.URL+"/fim", ""
	if _, err := run(t, "call", petstore, "listPets", "--server", origem.URL); err != nil || gotOrigem != "token falso" {
		t.Errorf("redirect no mesmo host deveria levar o token: %v", err)
	}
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

// enviaToken faz GET em u pelo cliente de ghClient, com redirect para destino
// (se houver), e devolve o Authorization visto em cada URL e o erro.
func enviaToken(t *testing.T, u, destino string) (map[string]string, error) {
	t.Helper()
	f := &falsoGitHub{destino: destino, auth: map[string]string{}}
	testTransport = f
	t.Cleanup(func() { testTransport = nil })
	req, _ := http.NewRequest("GET", u, nil)
	c, err := ghClient(req.URL)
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

func TestCallDryRunNaoMostraToken(t *testing.T) {
	ambienteGh(t, "localhost")
	out, err := run(t, "call", petstore, "listPets", "--server", "https://localhost", "--dry-run")
	if err != nil || strings.Contains(out, "falso") || strings.Contains(out, "Authorization") {
		t.Fatalf("dry-run expôs credencial: %v", err)
	}
}
