package registry

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

const specOK = `openapi: 3.1.0
info: {title: Receitas, version: "2.0"}
paths:
  /recipes:
    get:
      operationId: listRecipes
      responses: {"200": {description: ok}}
`

func isolate(t *testing.T) {
	t.Helper()
	t.Setenv("GH_CONFIG_DIR", t.TempDir())
}

// serveSpec serve body em /openapi.json e conta as requisições.
func serveSpec(t *testing.T, body string) (*httptest.Server, *int) {
	t.Helper()
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		if r.URL.Path != "/openapi.json" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, &n
}

func TestValidName(t *testing.T) {
	for _, n := range []string{"mealie", "a1-b", "a"} {
		if err := ValidName(n); err != nil {
			t.Errorf("%q recusado: %v", n, err)
		}
	}
	for _, n := range []string{"Mealie", "1a", "-a", "a_b", "a.b", "./a", "", "../x"} {
		err := ValidName(n)
		if err == nil || !strings.Contains(err.Error(), "lowercase letters, digits and hyphens") {
			t.Errorf("%q: esperava recusa com o formato, veio %v", n, err)
		}
	}
	for _, n := range []string{"list", "show", "call", "help", "api"} {
		if err := ValidName(n); err == nil {
			t.Errorf("reservado %q aceito", n)
		}
	}
}

func TestSaveGetListRemove(t *testing.T) {
	isolate(t)
	if l, err := List(); err != nil || len(l) != 0 {
		t.Fatalf("lista inicial: %v %v", l, err)
	}
	a := &Entry{Name: "a", Source: "https://x/openapi.json", Base: "https://x", Spec: specOK}
	b := &Entry{Name: "b", Source: "/tmp/b.yaml", Base: "https://y"}
	for _, e := range []*Entry{b, a} {
		if err := Save(e); err != nil {
			t.Fatal(err)
		}
	}
	if st, _ := os.Stat(Dir()); st.Mode().Perm() != 0o700 {
		t.Errorf("pasta com permissão %o", st.Mode().Perm())
	}
	if st, _ := os.Stat(file("a")); st.Mode().Perm() != 0o600 {
		t.Errorf("arquivo com permissão %o", st.Mode().Perm())
	}

	// Vale em outra pasta de trabalho: nada depende do diretório atual.
	t.Chdir(t.TempDir())
	got, err := Get("a")
	if err != nil || !reflect.DeepEqual(got, a) {
		t.Fatalf("ida e volta: %+v %v", got, err)
	}
	l, err := List()
	if err != nil || len(l) != 2 || l[0].Name != "a" || l[1].Name != "b" {
		t.Fatalf("lista: %v %v", l, err)
	}
	if err := Remove("a"); err != nil {
		t.Fatal(err)
	}
	if _, err := Get("a"); !errors.Is(err, ErrNotRegistered) || !strings.Contains(err.Error(), "gh openapi api list") {
		t.Errorf("depois de remover: %v", err)
	}
	if _, err := Get("b"); err != nil {
		t.Errorf("remover a afetou b: %v", err)
	}
	if err := Remove("a"); !errors.Is(err, ErrNotRegistered) {
		t.Errorf("remover de novo: %v", err)
	}
}

func TestSaveFalhaAntesDoRenameNaoAlteraNada(t *testing.T) {
	isolate(t)
	if err := Save(&Entry{Name: "a", Title: "velho"}); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(file("a"))
	rename = func(string, string) error { return errors.New("falha simulada") }
	t.Cleanup(func() { rename = os.Rename })

	if err := Save(&Entry{Name: "a", Title: "novo"}); err == nil {
		t.Fatal("esperava a falha simulada")
	}
	if err := Save(&Entry{Name: "c"}); err == nil {
		t.Fatal("esperava a falha simulada")
	}
	after, _ := os.ReadFile(file("a"))
	if string(after) != string(before) {
		t.Error("registro anterior alterado")
	}
	files, _ := os.ReadDir(Dir())
	if len(files) != 1 {
		t.Errorf("sobrou arquivo: %v", files)
	}
}

func TestBaseFor(t *testing.T) {
	srv := func(urls ...string) *openapi3.T {
		doc := &openapi3.T{}
		for _, u := range urls {
			doc.Servers = append(doc.Servers, &openapi3.Server{URL: u})
		}
		return doc
	}
	vars := func(u string, defaults map[string]string) *openapi3.T {
		s := &openapi3.Server{URL: u, Variables: map[string]*openapi3.ServerVariable{}}
		for k, v := range defaults {
			s.Variables[k] = &openapi3.ServerVariable{Default: v}
		}
		return &openapi3.T{Servers: openapi3.Servers{s}}
	}
	cases := []struct {
		name, source, server string
		doc                  *openapi3.T
		base, from           string
	}{
		{"informado", "https://o/api/openapi.json", "https://s/v1/", srv("https://x"), "https://s/v1", BaseInformado},
		{"servers absoluto", "https://o/openapi.json", "", srv("/rel", "https://x/api/"), "https://x/api", BaseServers},
		{"servers relativo", "https://o:8443/docs/openapi.json", "", srv("/api"), "https://o:8443/api", BaseOrigem},
		{"sem servers", "http://o:9000/openapi.json", "", srv(), "http://o:9000", BaseOrigem},
		{"servers vazio (NetBox)", "https://o:8443/api/schema/?format=json", "", srv(""), "https://o:8443", BaseOrigem},
		{"servers //host", "https://o/openapi.json", "", srv("//api.x/v1"), "https://api.x/v1", BaseServers},
		{"servers relativo e depois //host", "https://o/openapi.json", "", srv("/api", "//api.x/v1"), "https://o/api", BaseOrigem},
		{"servers //host e depois relativo", "https://o/openapi.json", "", srv("//api.x/v1", "/api"), "https://api.x/v1", BaseServers},
		{"variável com default", "https://o/openapi.json", "", vars("https://{region}.x/{base}", map[string]string{"region": "sa", "base": "v2"}), "https://sa.x/v2", BaseServers},
		{"variável relativa", "https://o/docs/openapi.json", "", vars("/{base}", map[string]string{"base": "api"}), "https://o/api", BaseOrigem},
		{"arquivo com servers", "/tmp/s.yaml", "", srv("https://x"), "https://x", BaseServers},
	}
	for _, c := range cases {
		base, from, err := baseFor(c.doc, c.source, c.server)
		if err != nil || base != c.base || from != c.from {
			t.Errorf("%s: %q %q %v, esperava %q %q", c.name, base, from, err, c.base, c.from)
		}
	}
	if _, _, err := baseFor(srv("/api"), "/tmp/s.yaml", ""); err == nil || !strings.Contains(err.Error(), "--server") {
		t.Errorf("arquivo sem base absoluta: %v", err)
	}
	for _, u := range []string{"https://{host}/v1", "/{base}"} {
		if _, _, err := baseFor(srv(u), "https://o/openapi.json", ""); err == nil || !strings.Contains(err.Error(), "without a default") || !strings.Contains(err.Error(), "--server") {
			t.Errorf("%s sem default: %v", u, err)
		}
	}
	if _, _, err := baseFor(srv(""), "/tmp/s.yaml", ""); err == nil {
		t.Error("arquivo com servers vazio: esperava erro")
	}
	if _, _, err := baseFor(srv(), "/tmp/s.yaml", "https://u:s3gr3d0@h"); err == nil || strings.Contains(err.Error(), "s3gr3d0") {
		t.Errorf("--server com credencial: %v", err)
	}
}

func TestInsecure(t *testing.T) {
	if !Insecure("http://h/x") || Insecure("https://h/x") || Insecure("/tmp/x.yaml") {
		t.Error("Insecure errado")
	}
}

func TestPrepareRecusaCredencialSemLer(t *testing.T) {
	isolate(t)
	srv, n := serveSpec(t, specOK)
	src := strings.Replace(srv.URL, "http://", "http://user:s3gr3d0@", 1) + "/openapi.json"
	_, _, _, err := Prepare("a", src, "")
	if err == nil || strings.Contains(err.Error(), "s3gr3d0") {
		t.Errorf("esperava recusa sem mostrar a senha: %v", err)
	}
	if *n != 0 {
		t.Errorf("servidor recebeu %d requisições", *n)
	}
}

func TestPrepare(t *testing.T) {
	isolate(t)
	srv, _ := serveSpec(t, specOK)
	e, _, _, err := Prepare("receitas", srv.URL+"/openapi.json", "")
	if err != nil {
		t.Fatal(err)
	}
	want := Entry{Name: "receitas", Source: srv.URL + "/openapi.json", Base: srv.URL, BaseFrom: BaseOrigem,
		OpenAPI: "3.1.0", Title: "Receitas", APIVersion: "2.0", Operations: 1, UpdatedAt: e.UpdatedAt, Spec: specOK}
	if !reflect.DeepEqual(*e, want) || e.UpdatedAt.IsZero() {
		t.Errorf("entrada %+v", e)
	}

	ws, total, err := func() ([]string, int, error) {
		_, ws, total, err := Prepare("r31", "../../testdata/openapi31.yaml", "http://x")
		return ws, total, err
	}()
	if err != nil || len(ws) == 0 || total == 0 {
		t.Errorf("avisos de openapi31.yaml: %v %d %v", ws, total, err)
	}

	closed := httptest.NewServer(nil)
	closed.Close()
	dir := t.TempDir()
	invalid := filepath.Join(dir, "x.yaml")
	os.WriteFile(invalid, []byte("openapi: [3.1\n  ::"), 0o600)
	for name, src := range map[string]string{
		"arquivo ausente": filepath.Join(dir, "nao-existe.yaml"),
		"rede fora":       closed.URL + "/openapi.json",
		"404":             srv.URL + "/nada.json",
		"yaml inválido":   invalid,
	} {
		if _, _, _, err := Prepare("x", src, "http://x"); err == nil || !strings.Contains(err.Error(), "could not open the spec") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := os.Stat(Dir()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Prepare gravou algo: %v", err)
	}
}

func TestResolve(t *testing.T) {
	isolate(t)
	srv, _ := serveSpec(t, specOK)
	e, _, _, err := Prepare("receitas", srv.URL+"/openapi.json", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := Save(e); err != nil {
		t.Fatal(err)
	}

	// Registro: abre pelo instantâneo, mesmo com a origem fora do ar.
	srv.Close()
	doc, base, got, err := Resolve("receitas")
	if err != nil || got == nil || base != e.Base || doc.Info.Title != "Receitas" {
		t.Fatalf("registro: %v %q %v", got, base, err)
	}

	// Arquivo com o mesmo nome do registro: vale o registro; ./nome usa o arquivo.
	dir := t.TempDir()
	t.Chdir(dir)
	os.WriteFile("receitas", []byte(strings.Replace(specOK, "Receitas", "Arquivo", 1)), 0o600)
	if doc, _, got, _ := Resolve("receitas"); got == nil || doc.Info.Title != "Receitas" {
		t.Error("nome registrado deveria vencer o arquivo")
	}
	if doc, base, got, err := Resolve("./receitas"); err != nil || got != nil || base != "" || doc.Info.Title != "Arquivo" {
		t.Errorf("./receitas: %v %v", got, err)
	}

	// Nome válido sem registro, mas com arquivo: usa o arquivo.
	os.WriteFile("solto", []byte(specOK), 0o600)
	if _, _, got, err := Resolve("solto"); err != nil || got != nil {
		t.Errorf("arquivo solto: %v %v", got, err)
	}

	// Nome válido sem registro nem arquivo.
	if _, _, _, err := Resolve("naoexiste"); !errors.Is(err, ErrNotRegistered) || !strings.Contains(err.Error(), "gh openapi api list") {
		t.Errorf("não registrado: %v", err)
	}
	// O resto: erro de leitura de arquivo.
	if _, _, _, err := Resolve("nao/existe.yaml"); err == nil || errors.Is(err, ErrNotRegistered) {
		t.Errorf("caminho inexistente: %v", err)
	}

	// URL não registrada.
	srv2, _ := serveSpec(t, specOK)
	if doc, _, got, err := Resolve(srv2.URL + "/openapi.json"); err != nil || got != nil || doc == nil {
		t.Errorf("URL: %v %v", got, err)
	}
}

func TestPrepareBaseRelativaAposRedirecionamento(t *testing.T) {
	isolate(t)
	// Relativo sem "/" (v2) deixou de servir de base (#65): antes resolvia
	// contra a pasta final (/docs/v2); agora é recusado, sem gravar.
	body := strings.Replace(specOK, "paths:", "servers: [{url: v2}]\npaths:", 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/openapi.json" {
			http.Redirect(w, r, "/docs/openapi.json", http.StatusFound)
			return
		}
		w.Write([]byte(body))
	}))
	defer srv.Close()
	e, _, _, err := Prepare("a", srv.URL+"/openapi.json", "")
	if err == nil || !strings.Contains(err.Error(), "v2") || !strings.Contains(err.Error(), "--server") {
		t.Fatalf("esperava recusa de v2: %+v %v", e, err)
	}
	if _, err := Get("a"); err == nil {
		t.Error("recusa gravou registro")
	}
}

func TestAliases(t *testing.T) {
	isolate(t)
	if b, err := Aliases("a"); b != nil || err != nil {
		t.Fatalf("sem arquivo: %q %v", b, err)
	}
	if err := Save(&Entry{Name: "a", Spec: specOK}); err != nil {
		t.Fatal(err)
	}
	if AliasFile("a") != filepath.Join(Dir(), "a.aliases") {
		t.Errorf("AliasFile: %s", AliasFile("a"))
	}
	if err := os.WriteFile(AliasFile("a"), []byte("x = listRecipes\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if b, err := Aliases("a"); string(b) != "x = listRecipes\n" || err != nil {
		t.Errorf("com arquivo: %q %v", b, err)
	}
	if l, err := List(); err != nil || len(l) != 1 {
		t.Errorf("List contou o .aliases: %v %v", l, err)
	}
	if err := Remove("a"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(AliasFile("a")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Remove deixou o .aliases: %v", err)
	}
	if err := Save(&Entry{Name: "b"}); err != nil {
		t.Fatal(err)
	}
	if err := Remove("b"); err != nil {
		t.Errorf("Remove sem .aliases: %v", err)
	}
	if _, err := Aliases("A"); err == nil {
		t.Error("nome inválido aceito")
	}
}

// mcp é recusado só em registro novo; ValidName segue aceitando para o
// registro antigo (SPEC-004-04).
func TestValidNewName(t *testing.T) {
	if ValidNewName("mcp") == nil || ValidName("mcp") != nil {
		t.Error("mcp")
	}
	if ValidNewName("mealie") != nil || ValidNewName("list") == nil || ValidNewName("./x") == nil {
		t.Error("demais nomes")
	}
}
