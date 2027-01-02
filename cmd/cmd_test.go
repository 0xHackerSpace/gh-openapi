package cmd

import (
	"bytes"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/invoke"
	"github.com/spf13/pflag"
	"github.com/zalando/go-keyring"
)

const (
	petstore  = "../testdata/petstore.yaml"
	openapi31 = "../testdata/openapi31.yaml"
)

// TestMain isola os testes do diretório de configuração real do usuário
// (registros de APIs ficam em GH_CONFIG_DIR) e do chaveiro real (mock da
// go-keyring).
func TestMain(m *testing.M) {
	keyring.MockInit()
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
	if err != nil || !strings.Contains(out, "petId") || !strings.Contains(out, "required") {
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
	invoke.Transport = &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	t.Cleanup(func() { invoke.Transport = nil })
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
	if _, err := run(t, "call", petstore, "listPets", "--server", origem.URL); err == nil || !strings.Contains(err.Error(), "not followed") {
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

// #68: --server com senha é recusado, também no --dry-run, sem repeti-la.
func TestCallDryRunNaoMostraSenhaDaURL(t *testing.T) {
	out, err := run(t, "call", petstore, "listPets", "--server", "https://u:s3nha@api.example.com", "--dry-run")
	if err == nil || strings.Contains(out+err.Error(), "s3nha") || !strings.Contains(err.Error(), "embedded credential") {
		t.Fatalf("dry-run: %q %v", out, err)
	}
}

func TestCallDryRunNaoMostraToken(t *testing.T) {
	ambienteGh(t, "localhost")
	out, err := run(t, "call", petstore, "listPets", "--server", "https://localhost", "--dry-run")
	// SPEC-003-34: o Authorization do gh aparece, mascarado e com a fonte.
	if err != nil || strings.Contains(out, "falso") || !strings.Contains(out, "Authorization: *** (gh)") {
		t.Fatalf("dry-run expôs credencial ou não mostrou a fonte: %v", err)
	}
}

// show: parâmetro com content mostra o tipo do schema dele; anyOf repetido
// não repete o tipo (issue #6).
func TestShowTipos(t *testing.T) {
	p := filepath.Join(t.TempDir(), "s.yaml")
	os.WriteFile(p, []byte(`openapi: 3.0.3
info: {title: t, version: '1'}
paths:
  /x:
    get:
      operationId: op
      parameters:
        - {name: c, in: query, content: {application/json: {schema: {type: object}}}}
        - {name: d, in: query, schema: {anyOf: [{type: string}, {type: string, nullable: true}]}}
      responses: {'200': {description: ok}}
`), 0o600)
	out, err := run(t, "show", p, "op")
	if err != nil || !regexp.MustCompile(`(?m)^  c +query +object$`).MatchString(out) ||
		!regexp.MustCompile(`(?m)^  d +query +string\|null$`).MatchString(out) {
		t.Fatalf("show: %q %v", out, err)
	}
}

// --help e -h dos subcomandos com FlagSet não são erro (#41).
func TestAjudaDosSubcomandosNaoEErro(t *testing.T) {
	for _, c := range [][]string{{"api", "add"}, {"api", "refresh"}, {"api", "login"}, {"call"}, {"list"}, {"init"}, {"mcp"}} {
		for _, h := range []string{"--help", "-h"} {
			if _, err := run(t, append(append([]string{}, c...), h)...); err != nil {
				t.Errorf("%v %s: %v", c, h, err)
			}
		}
	}
}

// --help e -h mostram o uso também depois do nome, e não executam nada (#47).
func TestAjudaEmQualquerPosicao(t *testing.T) {
	t.Setenv("GH_CONFIG_DIR", t.TempDir())
	if _, err := run(t, "api", "add", "pets", petstore, "--server", "https://api.example.com"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{"show", "api list", "api show", "api remove", "api status", "api logout"} {
		for _, extra := range [][]string{{"--help"}, {"-h"}, {"pets", "--help"}, {"-h", "pets"}} {
			out, err := run(t, append(strings.Fields(c), extra...)...)
			if err != nil || !strings.HasPrefix(out, "usage: gh openapi "+c) || strings.Count(out, "\n") != 1 {
				t.Errorf("%s %v: %q %v", c, extra, out, err)
			}
		}
	}
	for c, want := range map[string]string{"component:schemas": schemasUsage + "\n", "mcp": mcpHelp} {
		for _, extra := range [][]string{{"--help"}, {"-h"}, {"pets", "--help"}, {"-h", "pets"}} {
			if out, err := run(t, append([]string{c}, extra...)...); err != nil || out != want {
				t.Errorf("%s %v: %q %v", c, extra, out, err)
			}
		}
	}
	if _, err := run(t, "api", "show", "pets"); err != nil {
		t.Errorf("a ajuda alterou o registro: %v", err)
	}
}

// As flags de paginação do call têm descrição na ajuda (#41).
func TestFlagsDePaginacaoTemDescricao(t *testing.T) {
	fs := pflag.NewFlagSet("call", pflag.ContinueOnError)
	addPagingFlags(fs, callPaging)
	for _, n := range callPaging {
		if fs.Lookup(n).Usage == "" {
			t.Errorf("--%s sem descrição", n)
		}
	}
}

// show mostra o tipo de parâmetro e campo declarados por allOf (#6), e o
// comando gerado envia todos os valores de um header de lista por allOf.
func TestShowTipoPorAllOf(t *testing.T) {
	f := filepath.Join(t.TempDir(), "allof.yaml")
	if err := os.WriteFile(f, []byte(`openapi: 3.0.3
info: {title: x, version: "1"}
servers: [{url: "https://api.example.com"}]
paths:
  /pets:
    post:
      operationId: addPet
      parameters:
        - {name: limit, in: query, schema: {allOf: [{$ref: "#/components/schemas/Limit"}]}}
        - {name: X-Tags, in: header, schema: {allOf: [{type: array, items: {type: string}}]}}
      requestBody:
        content:
          application/json:
            schema:
              type: object
              properties:
                owner: {nullable: true, allOf: [{$ref: "#/components/schemas/Owner"}]}
      responses: {"200": {description: ok}}
  /owners:
    get: {operationId: listOwners, responses: {"200": {description: ok}}}
components:
  schemas:
    Limit: {type: integer}
    Owner: {type: object}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, "show", f, "addPet")
	if err != nil || !regexp.MustCompile(`limit +query +integer\n`).MatchString(out) || !strings.Contains(out, "- owner: object|null\n") {
		t.Errorf("show: %q %v", out, err)
	}
	if _, err := run(t, "api", "add", "allof", f); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { run(t, "api", "remove", "allof") })
	out, err = run(t, "allof", "pets", "create", "--x-tags", "a", "--x-tags", "b", "--dry-run")
	if err != nil || !strings.Contains(out, "X-Tags: a,b\n") {
		t.Errorf("comando gerado: %q %v", out, err)
	}
}

// Authorization por -H (o -p no header declarado é recusado, SPEC-029-04):
// o redirect para outra porta do host do gh não leva o header da pessoa nem
// o token do gh (SPEC-003-42).
func TestCallAuthorizationPorParametro(t *testing.T) {
	ambienteGh(t, "127.0.0.1")
	got := "x"
	outro := servidor(&got, true)
	defer outro.Close()
	primeiro := ""
	origem := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		primeiro = r.Header.Get("Authorization")
		http.Redirect(w, r, outro.URL+"/x", http.StatusFound)
	}))
	defer origem.Close()
	confiaEm(t, origem)
	spec := filepath.Join(t.TempDir(), "s.json")
	if err := os.WriteFile(spec, []byte(`{"openapi":"3.0.3","info":{"title":"t","version":"1"},"paths":{"/a":{"get":{"operationId":"a",
	"parameters":[{"name":"authorization","in":"header","schema":{"type":"string"}}],"responses":{"200":{"description":"ok"}}}}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, "call", spec, "a", "--server", origem.URL, "-p", "authorization=meu"); err == nil || strings.Contains(err.Error(), "meu") || primeiro != "" {
		t.Fatalf("-p authorization: %v", err)
	}
	if _, err := run(t, "call", spec, "a", "--server", origem.URL, "-H", "Authorization: meu"); err != nil {
		t.Fatal(err)
	}
	if primeiro != "meu" || got != "" {
		t.Errorf("primeiro salto %q, segundo %q", primeiro, got)
	}
}
