package cmd

import (
	"bytes"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const petstore = "../testdata/petstore.yaml"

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

func TestGhClientTokenSoNoHostCerto(t *testing.T) {
	ambienteGh(t, "")
	t.Setenv("GH_TOKEN", "falso")
	defer func() { testTransport = nil }()
	for u, quer := range map[string]bool{
		"https://api.github.com/x":          true, // token de github.com
		"https://API.GitHub.com/x":          true,
		"https://uploads.github.com/x":      true,
		"https://github.com/x":              true,
		"https://eu@api.github.com/x":       false, // userinfo vira Basic no http.Client; o go-gh não sobrescreve
		"http://api.github.com/x":           false,
		"https://api.github.com./x":         false,
		"https://api.github.com@evil.com/x": false,
		"https://api.github.com.evil.com/x": false,
		"https://evilgithub.com/x":          false,
		"https://ghe.corp/api/v3":           false, // GH_ENTERPRISE_TOKEN, host desconhecido
		"https://foo.ghe.com/x":             false,
	} {
		f := &falsoGitHub{auth: map[string]string{}}
		testTransport = f
		req, _ := http.NewRequest("GET", u, nil)
		c, err := ghClient(req.URL)
		if err != nil {
			t.Fatal(err)
		}
		c.Do(req)
		var got string
		for _, v := range f.auth {
			got = v
		}
		if (got == "token falso") != quer {
			t.Errorf("%s: token enviado=%v, queria %v", u, !quer, quer)
		}
	}
}

// Prova com o cliente real do go-gh que o token não segue redirect para
// http, subdomínio ou outro host, e segue só no mesmo host por https.
func TestGhClientRedirect(t *testing.T) {
	ambienteGh(t, "")
	t.Setenv("GH_TOKEN", "falso")
	defer func() { testTransport = nil }()
	for destino, segue := range map[string]bool{
		"https://api.github.com/y":     true,
		"https://API.github.com/y":     true,
		"http://api.github.com/y":      false,
		"https://uploads.github.com/y": false,
		"https://github.com/y":         false,
		"https://evil.com/y":           true, // segue, mas o go-gh não põe o token
		"http://evil.com/y":            true,
		"https://api.github.com./y":    true, // outro nome para o go-gh: sem token
	} {
		f := &falsoGitHub{destino: destino, auth: map[string]string{}}
		testTransport = f
		req, _ := http.NewRequest("GET", "https://api.github.com/x", nil)
		c, _ := ghClient(req.URL)
		_, err := c.Do(req)
		if (err == nil) != segue {
			t.Errorf("%s: seguiu=%v, queria %v (%v)", destino, err == nil, segue, err)
		}
		for u, a := range f.auth {
			if a != "" && !strings.HasPrefix(strings.ToLower(u), "https://api.github.com/") {
				t.Errorf("%s: token enviado para %s", destino, u)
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
