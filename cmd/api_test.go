package cmd

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/registry"
)

const fakeToken = "ghp_tokenfalso0123456789"

// fakeAPI serve uma spec mutável em /openapi.json.
type fakeAPI struct {
	*httptest.Server
	mu     sync.Mutex
	body   string
	status int
	auth   bool
}

func newFakeAPI(t *testing.T, body string) *fakeAPI {
	t.Helper()
	f := &fakeAPI{body: body}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Header.Get("Authorization") != "" {
			f.auth = true
		}
		if f.status != 0 {
			http.Error(w, "erro", f.status)
			return
		}
		if r.URL.Path != "/openapi.json" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(f.body))
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeAPI) set(body string, status int) {
	f.mu.Lock()
	f.body, f.status = body, status
	f.mu.Unlock()
}

func (f *fakeAPI) spec() string { return f.URL + "/openapi.json" }

// apiSpec gera uma spec 3.1 com n operações; servers vazio = sem servers.
func apiSpec(version, servers string, n int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "openapi: 3.1.0\ninfo: {title: Receitas, version: %q}\n", version)
	if servers != "" {
		fmt.Fprintf(&b, "servers: [{url: %q}]\n", servers)
	}
	b.WriteString("paths:\n")
	for i := range n {
		fmt.Fprintf(&b, "  /recipes%d:\n    get:\n      operationId: op%d\n      responses: {\"200\": {description: ok}}\n", i, i)
	}
	return b.String()
}

// isolate dá a cada teste uma pasta de configuração vazia e um token falso
// no ambiente, que nunca pode aparecer em saída nem em registro.
func isolate(t *testing.T) {
	t.Helper()
	t.Setenv("GH_CONFIG_DIR", t.TempDir())
	t.Setenv("GH_TOKEN", fakeToken)
	t.Setenv("GH_ENTERPRISE_TOKEN", fakeToken)
}

func mustRun(t *testing.T, args ...string) string {
	t.Helper()
	out, err := run(t, args...)
	if err != nil {
		t.Fatalf("%v: %v\n%s", args, err, out)
	}
	noToken(t, out)
	return out
}

func noToken(t *testing.T, s string) {
	t.Helper()
	if strings.Contains(s, fakeToken) {
		t.Errorf("token na saída: %q", s)
	}
}

func regFile(t *testing.T, name string) []byte {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(registry.Dir(), name+".json"))
	return b
}

func TestApiAddMostraEGrava(t *testing.T) {
	isolate(t)
	f := newFakeAPI(t, apiSpec("2.0", "", 3))
	out := mustRun(t, "api", "add", "receitas", f.spec())
	for _, want := range []string{"receitas", f.spec(), "3.1.0", "Receitas", "2.0", "3", f.URL + " (from source)", "http:// (no TLS)"} {
		if !strings.Contains(out, want) {
			t.Errorf("faltou %q em %q", want, out)
		}
	}
	e, err := registry.Get("receitas")
	if err != nil || e.Base != f.URL || e.Operations != 3 {
		t.Fatalf("registro: %+v %v", e, err)
	}
	if f.auth {
		t.Error("leitura da spec com Authorization")
	}
	if b := regFile(t, "receitas"); strings.Contains(string(b), fakeToken) || strings.Contains(string(b), "Authorization") {
		t.Error("registro contém credencial")
	}
}

func TestApiAddFalhasNaoGravam(t *testing.T) {
	isolate(t)
	f := newFakeAPI(t, apiSpec("1", "", 1))
	closed := httptest.NewServer(nil)
	closed.Close()
	fails := map[string]string{
		"arquivo ausente": filepath.Join(t.TempDir(), "x.yaml"),
		"rede fora":       closed.URL + "/openapi.json",
		"404":             f.URL + "/nada.json",
	}
	for name, src := range fails {
		out, err := run(t, "api", "add", "a", src, "--server", "http://x")
		if err == nil || !strings.Contains(err.Error(), "could not open the spec") {
			t.Errorf("%s: %v", name, err)
		}
		noToken(t, out+fmt.Sprint(err))
	}
	if files, _ := os.ReadDir(registry.Dir()); len(files) != 0 {
		t.Fatalf("falha criou registro: %v", files)
	}

	mustRun(t, "api", "add", "a", f.spec())
	before := regFile(t, "a")
	for name, src := range fails {
		if _, err := run(t, "api", "add", "a", src, "--server", "http://x", "--force"); err == nil {
			t.Errorf("%s com --force: esperava erro", name)
		}
	}
	if string(regFile(t, "a")) != string(before) {
		t.Error("falha com --force alterou o registro")
	}
}

func TestApiAddNomeExistente(t *testing.T) {
	isolate(t)
	f := newFakeAPI(t, apiSpec("1", "", 1))
	mustRun(t, "api", "add", "a", f.spec())
	before := regFile(t, "a")
	f.set(apiSpec("2", "", 2), 0)
	if _, err := run(t, "api", "add", "a", f.spec()); err == nil || !strings.Contains(err.Error(), "--force") {
		t.Errorf("esperava recusa sem --force: %v", err)
	}
	if string(regFile(t, "a")) != string(before) {
		t.Error("registro mudou sem --force")
	}
	mustRun(t, "api", "add", "a", f.spec(), "--force")
	if e, _ := registry.Get("a"); e.APIVersion != "2" {
		t.Errorf("--force não substituiu: %+v", e)
	}
}

func TestApiNomeInvalido(t *testing.T) {
	isolate(t)
	for _, n := range []string{"Mealie", "list", "api"} {
		if _, err := run(t, "api", "add", n, openapi31, "--server", "http://x"); err == nil {
			t.Errorf("%q aceito", n)
		}
	}
}

func TestApiListShowRemove(t *testing.T) {
	isolate(t)
	f := newFakeAPI(t, apiSpec("1", "", 1))
	mustRun(t, "api", "add", "a", f.spec())
	mustRun(t, "api", "add", "b", openapi31, "--server", "https://b.example/api")

	out := mustRun(t, "api", "list")
	abs, _ := filepath.Abs(openapi31)
	for _, want := range []string{"a", "b", "Receitas", "Receitas 3.1", f.spec(), abs, f.URL, "https://b.example/api"} {
		if !strings.Contains(out, want) {
			t.Errorf("api list sem %q: %q", want, out)
		}
	}
	out = mustRun(t, "api", "show", "b")
	for _, want := range []string{"Name:", "Source:", "OpenAPI:", "3.1.0", "Title:", "API version:", "0.1.0", "Operations:", "2", "https://b.example/api (from --server)", "Updated at:"} {
		if !strings.Contains(out, want) {
			t.Errorf("api show sem %q: %q", want, out)
		}
	}
	if strings.Contains(out, "no TLS") {
		t.Error("aviso de http:// para origem em arquivo")
	}
	if out := mustRun(t, "api", "show", "a"); !strings.Contains(out, "no TLS") {
		t.Errorf("api show sem aviso de http://: %q", out)
	}

	mustRun(t, "api", "remove", "a")
	for _, args := range [][]string{{"list", "a"}, {"show", "a", "op0"}, {"call", "a", "op0", "--dry-run"}, {"api", "show", "a"}} {
		if _, err := run(t, args...); err == nil || !strings.Contains(err.Error(), "is not registered") || !strings.Contains(err.Error(), "gh openapi api list") {
			t.Errorf("%v depois de remover: %v", args, err)
		}
	}
	if out := mustRun(t, "list", "b"); !strings.Contains(out, "listRecipes") {
		t.Errorf("b deixou de funcionar: %q", out)
	}
}

func TestApiShowHTTPSSemAviso(t *testing.T) {
	isolate(t)
	// A leitura por https não é exercitada aqui (o cliente não confia no
	// certificado do httptest); o aviso depende só do esquema da origem.
	if err := registry.Save(&registry.Entry{Name: "s", Source: "https://h/openapi.json", Base: "https://h"}); err != nil {
		t.Fatal(err)
	}
	if out := mustRun(t, "api", "show", "s"); strings.Contains(out, "no TLS") {
		t.Errorf("aviso para https: %q", out)
	}
}

func TestApiAddAvisosDeValidacao(t *testing.T) {
	isolate(t)
	out := mustRun(t, "api", "add", "r31", openapi31, "--server", "http://x")
	if !strings.Contains(out, "Validation warnings") || !strings.Contains(out, "registered anyway") {
		t.Errorf("sem avisos: %q", out)
	}
	if _, err := registry.Get("r31"); err != nil {
		t.Error(err)
	}
}

func TestApiUsoEAjuda(t *testing.T) {
	if out := mustRun(t, "help"); !strings.Contains(out, "gh openapi api") {
		t.Errorf("ajuda sem api: %q", out)
	}
	for _, args := range [][]string{{"api"}, {"api", "xyz"}} {
		if _, err := run(t, args...); err == nil || !strings.Contains(err.Error(), "usage: gh openapi api") {
			t.Errorf("%v: %v", args, err)
		}
	}
}

func TestUsoPeloNome(t *testing.T) {
	isolate(t)
	mustRun(t, "api", "add", "r31", openapi31, "--server", "http://base.example")
	// Mesmo resultado por nome e por caminho (13), noutra pasta (11).
	cwd, _ := os.Getwd()
	path := filepath.Join(cwd, openapi31)
	t.Chdir(t.TempDir())
	pairs := [][2][]string{
		{{"list", "r31"}, {"list", path}},
		{{"show", "r31", "listRecipes"}, {"show", path, "listRecipes"}},
		{{"call", "r31", "getRecipe", "-p", "slug=x", "--dry-run"}, {"call", path, "getRecipe", "-p", "slug=x", "--server", "http://base.example", "--dry-run"}},
	}
	for _, p := range pairs {
		a, b := mustRun(t, p[0]...), mustRun(t, p[1]...)
		if p[0][0] == "show" {
			// Única diferença permitida (SPEC-001-13, SPEC-002-04): as linhas
			// do comando gerado e da tool MCP (SPEC-004-28), só por nome.
			cmd := "Command: gh openapi r31 recipes list\nMCP tool: recipes_list\n"
			if !strings.Contains(a, cmd) {
				t.Errorf("show por nome sem %q: %s", cmd, a)
			}
			a = strings.Replace(a, cmd, "", 1)
		}
		if a != b {
			t.Errorf("%v difere:\n%s\n%s", p[0], a, b)
		}
	}
	// Caminho e URL sem registro continuam funcionando (15).
	f := newFakeAPI(t, apiSpec("1", "http://srv.example", 1))
	if out := mustRun(t, "call", f.spec(), "op0", "--dry-run"); !strings.HasPrefix(out, "GET http://srv.example/recipes0") {
		t.Errorf("URL sem registro: %q", out)
	}
	if _, err := run(t, "list", "naoexiste"); err == nil || !strings.Contains(err.Error(), "is not registered") || !strings.Contains(err.Error(), "gh openapi api list") {
		t.Errorf("nome não registrado: %v", err)
	}
}

func TestUsoPeloNomeBaseDoRegistro(t *testing.T) {
	isolate(t)
	f := newFakeAPI(t, apiSpec("1", "", 1))
	mustRun(t, "api", "add", "rec", f.spec())
	// Base vem da origem (14); a spec não é relida (17).
	f.set("", 500)
	if out := mustRun(t, "call", "rec", "op0", "--dry-run"); !strings.HasPrefix(out, "GET "+f.URL+"/recipes0") {
		t.Errorf("dry-run: %q", out)
	}
	before := regFile(t, "rec")
	f.Close()
	for _, args := range [][]string{{"list", "rec"}, {"show", "rec", "op0"}} {
		mustRun(t, args...)
	}
	// --server vale só na chamada (30).
	if out := mustRun(t, "call", "rec", "op0", "--server", "http://outro", "--dry-run"); !strings.HasPrefix(out, "GET http://outro/recipes0") {
		t.Errorf("--server: %q", out)
	}
	if out := mustRun(t, "api", "show", "rec"); !strings.Contains(out, f.URL+" (from source)") {
		t.Errorf("base mudou: %q", out)
	}
	if string(regFile(t, "rec")) != string(before) {
		t.Error("registro alterado por uso")
	}
}

func TestBaseSoMudaComRefresh(t *testing.T) {
	isolate(t)
	f := newFakeAPI(t, apiSpec("1", "http://h1.example", 1))
	mustRun(t, "api", "add", "rec", f.spec())
	f.set(apiSpec("1", "http://h2.example", 1), 0)
	if out := mustRun(t, "call", "rec", "op0", "--dry-run"); !strings.HasPrefix(out, "GET http://h1.example/") {
		t.Errorf("base mudou sem refresh: %q", out)
	}
	before := regFile(t, "rec")
	out, err := run(t, "api", "refresh", "rec")
	if err == nil || !strings.Contains(err.Error(), "--yes") || !strings.Contains(out, "http://h1.example -> http://h2.example") {
		t.Errorf("refresh sem --yes: %q %v", out, err)
	}
	if string(regFile(t, "rec")) != string(before) {
		t.Error("refresh recusado gravou")
	}
	mustRun(t, "api", "refresh", "rec", "--yes")
	if out := mustRun(t, "call", "rec", "op0", "--dry-run"); !strings.HasPrefix(out, "GET http://h2.example/") {
		t.Errorf("base não mudou com --yes: %q", out)
	}
}

func TestApiRefresh(t *testing.T) {
	isolate(t)
	f := newFakeAPI(t, apiSpec("1.0", "", 1))
	mustRun(t, "api", "add", "rec", f.spec())

	body, _ := os.ReadFile(openapi31)
	f.set(string(body), 0)
	out := mustRun(t, "api", "refresh", "rec")
	for _, want := range []string{"Operations:", "1 -> 2", "1.0 -> 0.1.0", "(unchanged)", "Validation warnings"} {
		if !strings.Contains(out, want) {
			t.Errorf("refresh sem %q: %q", want, out)
		}
	}
	if e, _ := registry.Get("rec"); e.Operations != 2 || e.APIVersion != "0.1.0" {
		t.Errorf("refresh não gravou: %+v", e)
	}

	before := regFile(t, "rec")
	f.set("", 500)
	if _, err := run(t, "api", "refresh", "rec"); err == nil {
		t.Error("esperava erro com 500")
	}
	f.Close()
	if _, err := run(t, "api", "refresh", "rec"); err == nil {
		t.Error("esperava erro com servidor fechado")
	}
	if string(regFile(t, "rec")) != string(before) {
		t.Error("refresh com falha alterou o registro")
	}
}

func TestNomeRegistradoVenceArquivo(t *testing.T) {
	isolate(t)
	cwd, _ := os.Getwd()
	pet, _ := os.ReadFile(filepath.Join(cwd, petstore))
	mustRun(t, "api", "add", "receitas", filepath.Join(cwd, openapi31), "--server", "http://x")
	t.Chdir(t.TempDir())
	os.WriteFile("receitas", pet, 0o600)
	if out := mustRun(t, "list", "receitas"); !strings.Contains(out, "listRecipes") {
		t.Errorf("nome não venceu: %q", out)
	}
	if out := mustRun(t, "list", "./receitas"); !strings.Contains(out, "listPets") {
		t.Errorf("./receitas não usou o arquivo: %q", out)
	}
}

func TestUsoDiretoRecusaRefForaDaOrigem(t *testing.T) {
	isolate(t)
	outro := newFakeAPI(t, "Pet: {type: object}\n")
	ref := outro.URL + "/openapi.json#/Pet"
	f := newFakeAPI(t, `openapi: 3.1.0
info: {title: x, version: "1"}
paths:
  /pets:
    get:
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema: {$ref: '`+ref+`'}
`)
	_, err := run(t, "list", f.spec())
	if err == nil || !strings.Contains(err.Error(), "external reference refused: "+outro.URL) {
		t.Errorf("esperava recusa no uso direto: %v", err)
	}
}

func TestUsoDiretoNaoMostraSenha(t *testing.T) {
	isolate(t)
	f := newFakeAPI(t, "")
	f.set("", 500)
	u := strings.Replace(f.spec(), "http://", "http://user:s3gr3d0@", 1)
	out, err := run(t, "list", u)
	if err == nil || strings.Contains(out+err.Error(), "s3gr3d0") {
		t.Errorf("senha na saída: %q %v", out, err)
	}
}

// A base do registro passa pela mesma regra de token que --server.
func TestCallPorNomeNaoEnviaTokenForaDaRegra(t *testing.T) {
	cases := []struct {
		name, ghHost string
		tls          bool
		host         string // como a base é escrita no registro
		want         string
	}{
		{"http em host conhecido", "127.0.0.1", false, "127.0.0.1", ""},
		{"https em host desconhecido", "", true, "127.0.0.1", ""},
		{"controle: https em host conhecido", "localhost", true, "localhost", "token falso"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ambienteGh(t, c.ghHost)
			var got string
			srv := servidor(&got, c.tls)
			defer srv.Close()
			if c.tls {
				confiaEm(t, srv)
			}
			u, _ := url.Parse(srv.URL)
			base := u.Scheme + "://" + c.host + ":" + u.Port()
			if _, err := run(t, "api", "add", "rec", openapi31, "--server", base); err != nil {
				t.Fatal(err)
			}
			if _, err := run(t, "call", "rec", "getRecipe", "-p", "slug=x"); err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Errorf("Authorization %q, esperava %q", got, c.want)
			}
		})
	}
}

// URL que não é válida dá erro sem a senha e nunca é lida como arquivo
// (SPEC-001-56).
func TestURLInvalidaNaoMostraSenha(t *testing.T) {
	isolate(t)
	d := novoAlvo(t, 200)
	mustRun(t, "api", "add", "demo-x", petstore, "--server", d.URL)
	for _, esquema := range []string{"https://", "HTTPS://", "http://", " https://", "\x01https://", "\ufeffhttps://", "https:/"} {
		ruim := esquema + "ana:metadeum/metadedois@host.invalid/x"
		for _, args := range [][]string{
			{"api", "add", "demo-y", ruim},
			{"list", ruim},
			{"show", ruim, "listPets"},
			{"call", ruim, "listPets"},
			{"component:schemas", ruim},
			{"api", "add", "demo-y", petstore, "--server", ruim},
			{"call", petstore, "listPets", "--server", ruim},
			{"demo-x", "pets", "list", "--server", ruim},
			// no lugar de um nome
			{"api", "add", ruim, petstore},
			{"api", "show", ruim},
			{"api", "refresh", ruim},
			{"api", ruim},
			{"mcp", ruim},
			{ruim},
			// no lugar de um recurso, operação, schema, valor ou arquivo
			{"demo-x", "pets", "--server=" + ruim},
			{"demo-x", ruim},
			{"demo-x", "pets", "list", ruim},
			{"demo-x", "pets", "list", "--dry-run", "--", ruim},
			{"demo-x", "pets", "list", "--limit", ruim},
			{"demo-x", "pets", "list", "-p", ruim},
			{"demo-x", "pets", "list", "--yes=" + ruim},
			{"show", petstore, ruim},
			{"call", petstore, ruim},
			{"call", petstore, "listPets", "-p", ruim},
			{"call", petstore, "createPet", "--input", ruim},
			{"component:schemas", petstore, ruim},
			{"mcp", "demo-x", "--upload-dir", ruim},
			{"init", ruim + "/y.yaml"},
			{"init", "--server", ruim, filepath.Join(t.TempDir(), "z.yaml")},
			// senha com caractere que o %q escapa
			{"demo-x", strings.Replace(ruim, "um/", "um\"\\\x1b/", 1)},
			// URL válida com senha
			{"demo-x", "pets", "list", strings.Replace(ruim, "um/metadedois", "um", 1)},
		} {
			out, err := run(t, args...)
			if err == nil {
				t.Errorf("%q: esperava erro", args)
				continue
			}
			for _, nao := range []string{"metadeum", "metadedois", "no such file"} {
				if nao == "no such file" && (args[0] == "init" || slices.Contains(args, "--input")) {
					continue // ali é mesmo um caminho
				}
				if strings.Contains(out+err.Error(), nao) {
					t.Errorf("%q: %q em %q", args, nao, out+err.Error())
				}
			}
		}
	}
	// Sem host também não vira caminho de arquivo.
	for _, args := range [][]string{{"api", "add", "demo-y", "https:///x"}, {"list", "https:///x"}, {"list", "https:/x"}, {"list", " https://x"}} {
		if _, err := run(t, args...); err == nil || !strings.Contains(err.Error(), "not a valid URL") {
			t.Errorf("%q: %v", args, err)
		}
	}
	// URL válida com senha, com o schema inexistente.
	f := newFakeAPI(t, apiSpec("1.0", "", 1))
	com := strings.Replace(f.spec(), "://", "://ana:metadeum@", 1)
	if _, err := run(t, "component:schemas", com, "Nada"); err == nil || !strings.Contains(err.Error(), "not found") || strings.Contains(err.Error(), "metadeum") {
		t.Errorf("component:schemas: %v", err)
	}
}

// #68: todo --server (call, comando gerado, api add e init) segue a mesma
// regra, também com --dry-run, sem repetir a senha nem enviar nada.
func TestServerRecusadoEmCall(t *testing.T) {
	isolate(t)
	d := novoAlvo(t, 200)
	mustRun(t, "api", "add", "demo-x", petstore, "--server", d.URL)
	for ruim, want := range map[string]string{
		"http://ana:s3nh4@" + strings.TrimPrefix(d.URL, "http://"): "embedded credential",
		d.URL + "/v1?key=s3nh4":                   "query or a fragment",
		d.URL + "/v1#s3nh4":                       "query or a fragment",
		"ftp" + strings.TrimPrefix(d.URL, "http"): "must be an absolute http(s) URL",
	} {
		for _, args := range [][]string{
			{"call", petstore, "listPets", "--server", ruim},
			{"call", "demo-x", "listPets", "--server", ruim, "--dry-run"},
			{"demo-x", "pets", "list", "--server", ruim},
			{"demo-x", "pets", "list", "--server=" + ruim, "--dry-run"},
			{"api", "add", "demo-y", petstore, "--server", ruim},
			{"init", "--server", ruim, filepath.Join(t.TempDir(), "z.yaml")},
		} {
			out, err := run(t, args...)
			if err == nil || !strings.Contains(err.Error(), "--server") || !strings.Contains(err.Error(), want) {
				t.Errorf("%q: esperava recusa do --server: %v\n%s", args, err, out)
				continue
			}
			if strings.Contains(err.Error()+out, "s3nh4") || strings.Contains(err.Error()+out, "ana") {
				t.Errorf("%q: saída repete a credencial: %v\n%s", args, err, out)
			}
		}
	}
	if len(d.reqs) != 0 {
		t.Errorf("pedido enviado: %q", d.reqs)
	}
}

// O "@" no caminho de uma URL válida não é senha: o erro mostra o host.
func TestURLComArrobaNoCaminho(t *testing.T) {
	isolate(t)
	f := newFakeAPI(t, "")
	f.set("", 404)
	if _, err := run(t, "list", f.URL+"/@org/x.json"); err == nil || !strings.Contains(err.Error(), f.URL+"/@org/x.json") {
		t.Errorf("erro sem a URL: %v", err)
	}
}

// #68: base informada gravada antes da regra nova (com query) faz o refresh
// falhar com a dica de api add --force --server, sem mudar o registro.
func TestRefreshBaseInformadaForaDaRegra(t *testing.T) {
	isolate(t)
	d := novoAlvo(t, 200)
	mustRun(t, "api", "add", "demo-r", petstore, "--server", d.URL)
	f := filepath.Join(os.Getenv("GH_CONFIG_DIR"), "openapi", "apis", "demo-r.json")
	b, err := os.ReadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	velho := strings.Replace(string(b), `"`+d.URL+`"`, `"`+d.URL+`?k=1"`, 1)
	if velho == string(b) {
		t.Fatal("base não encontrada no registro")
	}
	if err := os.WriteFile(f, []byte(velho), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = run(t, "api", "refresh", "demo-r", "--yes")
	if err == nil || !strings.Contains(err.Error(), "api add --force --server") || !strings.Contains(err.Error(), "query or a fragment") {
		t.Errorf("refresh: %v", err)
	}
	if b2, _ := os.ReadFile(f); string(b2) != velho {
		t.Error("registro mudou")
	}
}

// #71: o esquema de servers não distingue maiúsculas de minúsculas.
// O arquivo e a API registrada devem usar a mesma base normalizada.
func TestServerEsquemaMaiusculo(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{"HTTP://api.example.com/V1", "http://api.example.com/V1"},
		{"Https://api.example.com/V1", "https://api.example.com/V1"},
	} {
		t.Run(tc.raw, func(t *testing.T) {
			isolate(t)
			file := filepath.Join(t.TempDir(), "spec.yaml")
			if err := os.WriteFile(file, []byte(apiSpec("1", tc.raw, 1)), 0600); err != nil {
				t.Fatal(err)
			}
			out := mustRun(t, "api", "add", "rec", file)
			if !strings.Contains(out, tc.want+" (servers)") {
				t.Errorf("base registrada: %q", out)
			}
			for _, source := range []string{file, "rec"} {
				if out := mustRun(t, "call", source, "op0", "--dry-run"); !strings.HasPrefix(out, "GET "+tc.want+"/recipes0") {
					t.Errorf("call %s: %q", source, out)
				}
			}
		})
	}
}

// #70: api add e call recusam o servers da spec sem repetir query nem
// fragmento.
func TestServersComQueryNaoRepete(t *testing.T) {
	isolate(t)
	for _, u := range []string{"http://127.0.0.1:8001/api?token=s3nh4", "http://127.0.0.1:8001/api#s3nh4"} {
		file := filepath.Join(t.TempDir(), "spec.yaml")
		doc := "openapi: 3.0.3\ninfo: {title: t, version: \"1\"}\nservers: [{url: \"" + u + "\"}]\n" +
			"paths:\n  /ping:\n    get:\n      operationId: ping\n      responses: {\"200\": {description: ok}}\n"
		if err := os.WriteFile(file, []byte(doc), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, args := range [][]string{{"api", "add", "t-query", file}, {"call", file, "ping"}} {
			out, err := run(t, args...)
			if err == nil || !strings.Contains(err.Error(), "spec servers: http://127.0.0.1:8001/api cannot be used") || strings.Contains(err.Error()+out, "s3nh4") {
				t.Errorf("%q: %v\n%s", args, err, out)
			}
		}
	}
}

// #72: o registro e a chamada direta recusam o mesmo server vazio com
// a mesma mensagem, inclusive se houver outro server util, sem perder a
// proteção de usuário/senha.
func TestServersComUserinfoVazio(t *testing.T) {
	isolate(t)
	for _, tc := range []struct{ raw, shown string }{
		{"http://@127.0.0.1:8001/api", "http://@127.0.0.1:8001/api"},
		{"http://@127.0.0.1:8001/api?token=s3nh4", "http://@127.0.0.1:8001/api"},
	} {
		file := filepath.Join(t.TempDir(), "spec.yaml")
		doc := "openapi: 3.0.3\ninfo: {title: t, version: \"1\"}\nservers: [{url: \"" + tc.raw + "\"}, {url: \"http://127.0.0.1:8002/api\"}]\n" +
			"paths:\n  /ping:\n    get:\n      operationId: ping\n      responses: {\"200\": {description: ok}}\n"
		if err := os.WriteFile(file, []byte(doc), 0600); err != nil {
			t.Fatal(err)
		}
		want := "spec servers: " + tc.shown + " cannot be used (it has empty userinfo); provide --server"
		for _, args := range [][]string{{"api", "add", "t-empty", file}, {"call", file, "ping", "--dry-run"}} {
			out, err := run(t, args...)
			if err == nil || err.Error() != want || strings.Contains(err.Error()+out, "s3nh4") {
				t.Errorf("%q: %v\n%s", args, err, out)
			}
		}
	}
	if out := mustRun(t, "api", "list"); strings.Contains(out, "t-empty") {
		t.Errorf("registro aceito: %s", out)
	}
}
