package cmd

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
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
