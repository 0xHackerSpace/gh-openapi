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
	antigo := transport
	transport = &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	t.Cleanup(func() { transport = antigo })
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
	destino := semTLS.URL
	origem := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotOrigem = r.Header.Get("Authorization")
		http.Redirect(w, r, destino, http.StatusFound)
	}))
	defer origem.Close()
	confiaEm(t, origem)

	for _, d := range []string{semTLS.URL, strings.Replace(outro.URL, "127.0.0.1", "localhost", 1)} {
		destino, gotHTTP, gotOutro = d+"/x", "x", "x"
		if _, err := run(t, "call", petstore, "listPets", "--server", origem.URL); err != nil {
			t.Fatalf("%s: %v", d, err)
		}
		if gotOrigem != "token falso" {
			t.Error("a origem deveria receber o token")
		}
		if gotHTTP == "token falso" || gotOutro == "token falso" {
			t.Errorf("token seguiu o redirect para %s", d)
		}
	}
}

func TestGhAuthSoHostExatoComHTTPS(t *testing.T) {
	var got string
	antigo := transport
	transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		got = r.Header.Get("Authorization")
		return &http.Response{StatusCode: 200, Body: http.NoBody, Request: r}, nil
	})
	defer func() { transport = antigo }()
	a := ghAuth{host: "ghe.corp", token: "falso"}
	for url, quer := range map[string]bool{
		"https://ghe.corp/api/v3":     true,
		"https://GHE.corp:8443/x":     true,
		"http://ghe.corp/api/v3":      false,
		"https://api.ghe.corp/x":      false,
		"https://ghe.corp.evil.com/x": false,
		"https://outro.com/x":         false,
	} {
		req, _ := http.NewRequest("GET", url, nil)
		a.RoundTrip(req)
		if (got != "") != quer {
			t.Errorf("%s: token enviado=%v, queria %v", url, got != "", quer)
		}
		if req.Header.Get("Authorization") != "" {
			t.Errorf("%s: a requisição original foi alterada", url)
		}
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCallDryRunNaoMostraToken(t *testing.T) {
	ambienteGh(t, "localhost")
	out, err := run(t, "call", petstore, "listPets", "--server", "https://localhost", "--dry-run")
	if err != nil || strings.Contains(out, "falso") || strings.Contains(out, "Authorization") {
		t.Fatalf("dry-run expôs credencial: %v", err)
	}
}
