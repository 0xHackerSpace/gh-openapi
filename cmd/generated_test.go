package cmd

import (
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/catalog"
	"github.com/0xHackerSpace/gh-openapi/internal/registry"
	"github.com/0xHackerSpace/gh-openapi/internal/spec"
)

// registra registra testdata/nomes.yaml como "nm", lido de um httptest, com
// as chamadas indo para um alvo que grava as requisições.
func registra(t *testing.T) (*alvo, *fakeAPI) {
	t.Helper()
	isolate(t)
	body, err := os.ReadFile(nomes)
	if err != nil {
		t.Fatal(err)
	}
	a := novoAlvo(t, 200)
	f := newFakeAPI(t, string(body))
	mustRun(t, "api", "add", "nm", f.spec(), "--server", a.URL)
	return a, f
}

func contem(t *testing.T, out string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(out, w) {
			t.Errorf("faltou %q em:\n%s", w, out)
		}
	}
}

func arquivo(t *testing.T, conteudo string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "corpo.json")
	if err := os.WriteFile(p, []byte(conteudo), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestGeradoAjuda(t *testing.T) {
	a, _ := registra(t)
	for _, args := range [][]string{{"nm"}, {"nm", "--help"}} {
		contem(t, mustRun(t, args...), "Commands for API nm", "recipes", "(group)", "gh openapi nm <word> --help")
	}
	contem(t, mustRun(t, "nm", "recipes"), "Commands under gh openapi nm recipes", "list", "GET /api/recipes", "bulk-update",
		"create", "also a command group", "exports")
	out := mustRun(t, "nm", "recipes", "list", "--help")
	contem(t, out, "gh openapi nm recipes list [flags]", "GET /api/recipes", "Lista receitas",
		"--per-page", "query perPage: integer, minimum 1. itens por página",
		"--order-direction", "(values: asc, desc)", "--tags", "--accept-language", "header accept-language",
		"-p input=VALUE", "no flag: same as the fixed flag --input", "Fixed flags", "validation cannot be skipped")
	out = mustRun(t, "nm", "recipes", "update", "--help")
	contem(t, out, "PUT /api/recipes/{slug}", "--slug", "path slug: string, required. identificador da receita",
		"--name", "field name: string, required. nome da receita", "--description", "string|null",
		"--status", "(values: draft, published)",
		"-f slug=VALUE", "no flag: same name as parameter slug", "-f server=VALUE", "fixed flag --server",
		"-f settings=VALUE", "object, list or composition")
	contem(t, mustRun(t, "nm", "recipes", "create", "--help"), "POST /api/recipes", "Subcommands:", "url")
	contem(t, mustRun(t, "nm", "recipes", "image", "create", "--help"), "Body (multipart/form-data, required)", "--image PATH", "--max-upload N")
	contem(t, mustRun(t, "nm", "recipes", "bulk-update", "--help"), "array: use --input")
	for _, h := range []string{"--skip", "--no-valid", "--sem-valid"} {
		if strings.Contains(out, h) {
			t.Errorf("ajuda com flag de pular validação %q", h)
		}
	}
	if a.n() != 0 {
		t.Error("ajuda fez requisição")
	}
}

func TestGeradoInexistente(t *testing.T) {
	a, _ := registra(t)
	for _, c := range []struct {
		args       []string
		word, help string
	}{
		{[]string{"nm", "nada"}, `"nada"`, "see gh openapi nm --help"},
		{[]string{"nm", "recipes", "nada"}, `"nada"`, "see gh openapi nm recipes --help"},
		{[]string{"nm", "recipes", "list", "mais", "--dry-run"}, `"mais"`, "see gh openapi nm recipes list --help"},
		{[]string{"nm", "recipes", "create", "url", "x"}, `"x"`, "see gh openapi nm recipes create url --help"},
	} {
		_, err := run(t, c.args...)
		if err == nil || !strings.Contains(err.Error(), c.word) || !strings.Contains(err.Error(), c.help) {
			t.Errorf("%v: %v", c.args, err)
		}
	}
	for _, spec := range []string{"./nm.yaml", nomes, "https://h/x.yaml"} {
		if _, err := run(t, spec, "recipes", "list"); err == nil || !strings.Contains(err.Error(), "unknown command") {
			t.Errorf("%s: %v", spec, err)
		}
	}
	if a.n() != 0 {
		t.Error("erro fez requisição")
	}
}

// corpos válidos das operações de nomes.yaml com corpo obrigatório.
var corpos = map[string]string{
	"createRecipe":        `{"name":"a"}`,
	"updateRecipe":        `{"name":"a"}`,
	"updateManyRecipes":   `[]`,
	"createRecipeFromUrl": `{"url":"u"}`,
	"getToken":            `{"username":"a"}`, // urlencoded (SPEC-017)
}

// Toda operação de nomes.yaml roda pelo comando gerado (SPEC-002-01).
func TestGeradoTodasAsOperacoes(t *testing.T) {
	a, _ := registra(t)
	doc, err := spec.Load(nomes)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := catalog.Build(doc, nil)
	for _, e := range c.Entries {
		args := append([]string{"nm"}, e.Words...)
		path := e.Op.Path
		for _, p := range e.Params {
			if p.In == "path" {
				args = append(args, "-p", p.Name+"=x")
				path = strings.ReplaceAll(path, "{"+p.Name+"}", "x")
			}
		}
		switch {
		case e.Body.Kind == catalog.BodyMultipart: // SPEC-006: um arquivo por campo de arquivo
			for _, f := range e.Fields {
				if f.File && f.Flag != "" {
					args = append(args, "--"+f.Flag, arquivo(t, "x"))
				}
			}
		case e.Body.Required:
			b, ok := corpos[e.Op.ID]
			if !ok {
				b = `{}`
			}
			args = append(args, "--input", arquivo(t, b))
		}
		out, err := run(t, append(args, "--dry-run")...)
		if e.Body.Kind == catalog.BodyUnsupported {
			if err == nil || !strings.Contains(err.Error(), e.Body.MediaTypes[0]) || out != "" {
				t.Errorf("%s: corpo não JSON: %q %v", e.Name(), out, err)
			}
			continue
		}
		if want := e.Op.Method + " " + a.URL + path + "\n"; err != nil || !strings.HasPrefix(out, want) {
			t.Errorf("%s: %q %v, esperava %q", e.Name(), out, err, want)
		}
	}
	if a.n() != 0 {
		t.Error("--dry-run enviou")
	}
	out, err := run(t, "nm", "recipes", "list", "--dry-run")
	if err != nil || !strings.HasPrefix(out, "GET "+a.URL+"/api/recipes\n") {
		t.Errorf("recipes list: %q %v", out, err)
	}
	mustRun(t, "nm", "recipes", "create", "--name", "a")
	if a.last() != `POST /api/recipes {"name":"a"}` {
		t.Errorf("recipes create: %q", a.last())
	}
	mustRun(t, "nm", "recipes", "create", "url", "create", "--url", "u")
	if a.last() != `POST /api/recipes/create/url {"url":"u"}` {
		t.Errorf("recipes create url create: %q", a.last())
	}
	files, _ := os.ReadDir(registry.Dir())
	if len(files) != 1 || files[0].Name() != "nm.json" {
		t.Errorf("pasta de registros: %v", files)
	}
}

func TestGeradoApelidos(t *testing.T) {
	a, _ := registra(t)
	mustRun(t, "nm", "recipes", "list", "--dry-run") // sem arquivo, vale o gerado
	os.WriteFile(registry.AliasFile("nm"), []byte("receitas listar = GET /api/recipes\nruim = naoExiste\n"), 0o600)
	out := mustRun(t, "nm", "receitas", "listar", "--dry-run")
	if !strings.HasPrefix(out, "GET "+a.URL+"/api/recipes\n") {
		t.Errorf("pelo apelido: %q", out)
	}
	_, err := run(t, "nm", "recipes", "list", "--dry-run")
	if err == nil || !strings.Contains(err.Error(), `"list"`) || !strings.Contains(err.Error(), "line 2") {
		t.Errorf("nome gerado substituído: %v", err)
	}
	contem(t, mustRun(t, "nm", "receitas", "listar", "--help"), "GET /api/recipes", "Alias", `"recipes list" does not apply`, "line 2")
	contem(t, mustRun(t, "nm"), "receitas", "line 2", "naoExiste")
	var names []string
	files, _ := os.ReadDir(registry.Dir())
	for _, f := range files {
		names = append(names, f.Name())
	}
	sort.Strings(names)
	if strings.Join(names, ",") != "nm.aliases,nm.json" {
		t.Errorf("pasta de registros: %v", names)
	}
}

func TestGeradoFlags(t *testing.T) {
	a, _ := registra(t)
	out := mustRun(t, "nm", "recipes", "list", "--per-page", "2", "--tags", "a", "--tags", "b",
		"--order-direction", "asc", "--accept-language", "pt", "-p", "input=x", "--dry-run")
	u, _ := url.Parse(strings.Fields(out)[1])
	q := u.Query()
	if q.Get("perPage") != "2" || strings.Join(q["tags"], ",") != "a,b" || q.Get("orderDirection") != "asc" || q.Get("input") != "x" {
		t.Errorf("query: %v", q)
	}
	contem(t, out, "Accept-Language: pt")
	if out := mustRun(t, "nm", "shopping", "items", "get", "--item-id", "7", "--dry-run"); !strings.HasPrefix(out, "GET "+a.URL+"/api/shopping/items/7\n") {
		t.Errorf("--item-id: %q", out)
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"recipes", "get"}, "--slug"},
		{[]string{"recipes", "list", "--nao-existe"}, "see gh openapi nm recipes list --help"},
		{[]string{"recipes", "list", "--per-page", "abc"}, "--per-page"},
		{[]string{"recipes", "list", "--order-direction", "up"}, "asc, desc"},
		{[]string{"recipes", "get", "--slug", "x", "-p", "slug=y"}, "use only one"},
		{[]string{"recipes", "create", "--servings", "abc", "--name", "a"}, "--servings"},
		{[]string{"recipes", "create", "--name", "a", "-f", "name=b"}, "twice"},
		{[]string{"recipes", "create", "--name", "a", "--input", arquivo(t, `{}`)}, "not both"},
		{[]string{"recipes", "create", "--servings", "0", "--name", "a"}, "--servings"},
		{[]string{"recipes", "create", "--status", "x", "--name", "a"}, "--status"},
		{[]string{"recipes", "create", "-f", "name=1"}, "--name"},
		{[]string{"recipes", "create", "-f", "settings=[]", "--name", "a"}, "field settings (-f settings=...)"},
		{[]string{"recipes", "create", "--input", arquivo(t, `{"servings":1}`)}, "--name"},
		{[]string{"recipes", "update", "--slug", "x", "-f", "slug=1", "--name", "a"}, "field slug (-f slug=...)"},
	} {
		for _, dry := range []bool{false, true} {
			args := append([]string{"nm"}, c.args...)
			if dry {
				args = append(args, "--dry-run")
			}
			out, err := run(t, args...)
			if err == nil || !strings.Contains(err.Error(), c.want) || out != "" {
				t.Errorf("%v: %q %v", args, out, err)
			}
		}
	}
	if a.n() != 0 {
		t.Fatalf("recusa enviou: %v", a.reqs)
	}

	out = mustRun(t, "nm", "recipes", "create", "--name", "a", "--description", "null", "--servings", "2", "--scale", "1.50",
		"--slug", "s", "-f", `settings={"public":true}`, "-f", "server=srv", "--dry-run")
	contem(t, out, "POST "+a.URL+"/api/recipes\n", `"description":null`, `"servings":2`, `"scale":1.50`, `"slug":"s"`,
		`"settings":{"public":true}`, `"server":"srv"`, `"name":"a"`)
	contem(t, mustRun(t, "nm", "recipes", "patch", "--slug", "x", "--description", "texto", "--dry-run"), `{"description":"texto"}`)
	out = mustRun(t, "nm", "recipes", "update", "--slug", "x", "-f", "slug=y", "--name", "a", "--dry-run")
	contem(t, out, "PUT "+a.URL+"/api/recipes/x\n", `"slug":"y"`)
	corpo := arquivo(t, `{"name":"a","settings":{"public":false}}`)
	contem(t, mustRun(t, "nm", "recipes", "create", "--input", corpo, "--dry-run"), `"settings":{"public":false}`)
}

func TestGeradoEnvia(t *testing.T) {
	a, _ := registra(t)
	same := [][2][]string{
		{{"nm", "recipes", "list", "--per-page", "2", "--tags", "a", "--dry-run"}, {"call", "nm", "listRecipes", "-p", "perPage=2", "-p", "tags=a", "--dry-run"}},
		{{"nm", "recipes", "create", "--name", "a", "--servings", "2", "--dry-run"}, {"call", "nm", "createRecipe", "-f", "name=a", "-f", "servings=2", "--dry-run"}},
		{{"nm", "recipes", "delete", "--slug", "x", "--dry-run"}, {"call", "nm", "deleteRecipe", "-p", "slug=x", "--dry-run"}},
		{{"nm", "recipes", "get", "--slug", "x", "-H", "X-A: 1", "--dry-run"}, {"call", "nm", "getRecipe", "-p", "slug=x", "-H", "X-A: 1", "--dry-run"}},
	}
	for _, p := range same {
		if g, c := mustRun(t, p[0]...), mustRun(t, p[1]...); g != c {
			t.Errorf("%v difere de call:\n%s\n%s", p[0], g, c)
		}
	}
	for _, args := range [][]string{
		{"nm", "recipes", "list", "--per-page", "abc"},
		{"call", "nm", "listRecipes", "-p", "perPage=abc"},
	} {
		if _, err := run(t, args...); err == nil || !strings.Contains(err.Error(), "perPage") && !strings.Contains(err.Error(), "per-page") {
			t.Errorf("%v: %v", args, err)
		}
	}
	if a.n() != 0 {
		t.Fatal("enviou")
	}

	out := mustRun(t, "nm", "app", "about", "get")
	if !strings.Contains(out, "\"ok\": true") || !strings.Contains(out, "\n  \"n\": [") {
		t.Errorf("resposta não indentada: %q", out)
	}
	raw := "{ \"name\" : \"a\" ,\n \"scale\": 1.50 }"
	mustRun(t, "nm", "recipes", "create", "--input", arquivo(t, raw))
	if a.last() != "POST /api/recipes "+raw {
		t.Errorf("--input não chegou igual: %q", a.last())
	}

	erro := novoAlvo(t, 404)
	out, err := run(t, "nm", "recipes", "get", "--slug", "x", "--server", erro.URL)
	if err == nil || !strings.Contains(err.Error(), "HTTP 404") || !strings.Contains(out, "\"ok\": true") {
		t.Errorf("404: %q %v", out, err)
	}
}

func TestGeradoDeleteConfirma(t *testing.T) {
	a, _ := registra(t)
	del := []string{"nm", "recipes", "delete", "--slug", "bolo"}
	if _, err := run(t, del...); err == nil || !strings.Contains(err.Error(), "--yes") || a.n() != 0 {
		t.Fatalf("sem terminal: %v", err)
	}
	terminal(t, "n\n")
	out, err := run(t, del...)
	if err == nil || a.n() != 0 || !strings.Contains(out, "DELETE "+a.URL+"/api/recipes/bolo") || !strings.Contains(out, "[y/N]") {
		t.Errorf("resposta n: %q %v", out, err)
	}
	terminal(t, "y\n")
	if _, err := run(t, append(del, "--dry-run")...); err != nil || a.n() != 0 {
		t.Errorf("--dry-run: %v", err)
	}
	if _, err := run(t, "nm", "recipes", "bulk-delete"); err != nil || a.last() != "DELETE /api/recipes " {
		t.Errorf("bulk-delete com s: %v %q", err, a.last())
	}
	isTerminal = func() bool { return false }
	if out, err := run(t, append(del, "--yes")...); err != nil || a.last() != "DELETE /api/recipes/bolo " || strings.Contains(out, "[y/N]") {
		t.Errorf("--yes: %q %v", out, err)
	}
	for _, args := range [][]string{
		{"recipes", "get", "--slug", "x"},
		{"recipes", "create", "--name", "a"},
		{"recipes", "update", "--slug", "x", "--name", "a"},
		{"recipes", "patch", "--slug", "x", "--name", "a"},
	} {
		n := a.n()
		if _, err := run(t, append([]string{"nm"}, args...)...); err != nil || a.n() != n+1 {
			t.Errorf("%v sem terminal: %v", args, err)
		}
	}
}

// A regra de token do call vale para o comando gerado (SPEC-002-27).
func TestGeradoToken(t *testing.T) {
	for _, c := range []struct {
		ghHost string
		want   string
	}{{"", ""}, {"127.0.0.1", "token falso"}} {
		ambienteGh(t, c.ghHost)
		var got string
		srv := servidor(&got, true)
		confiaEm(t, srv)
		mustRun(t, "api", "add", "rec", openapi31, "--server", srv.URL)
		mustRun(t, "rec", "recipes", "get", "--slug", "x")
		if got != c.want {
			t.Errorf("GH_HOST=%q: Authorization %q, esperava %q", c.ghHost, got, c.want)
		}
		srv.Close()
	}
}

func TestApiApelidos(t *testing.T) {
	_, f := registra(t)
	file := registry.AliasFile("nm")
	contem(t, mustRun(t, "api", "show", "nm"), "Aliases:", "none (create "+file+")")
	os.WriteFile(file, []byte("receitas listar = GET /api/recipes\nruim = naoExiste\n"), 0o600)
	contem(t, mustRun(t, "api", "show", "nm"), file+" (1 valid)", "line 2", "naoExiste")

	// refresh com a operação sumida: mantém o arquivo e avisa a linha.
	f.set(apiSpec("2", "", 1), 0)
	contem(t, mustRun(t, "api", "refresh", "nm"), "updated", "Warning:", "line 1", "GET /api/recipes")
	if _, err := os.Stat(file); err != nil {
		t.Errorf("refresh apagou o arquivo: %v", err)
	}
	contem(t, mustRun(t, "api", "add", "nm", f.spec(), "--force"), "registered", "line 1")

	contem(t, mustRun(t, "api", "remove", "nm"), "removed", "Alias file "+file+" deleted")
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("remove deixou o arquivo: %v", err)
	}
	mustRun(t, "api", "add", "nm", f.spec())
	contem(t, mustRun(t, "api", "show", "nm"), "none")
	if out := mustRun(t, "api", "remove", "nm"); strings.Contains(out, "apelidos") {
		t.Errorf("remove sem arquivo citou apelidos: %q", out)
	}
}

func TestGeradoInteiroEBooleano(t *testing.T) {
	a, _ := registra(t)
	for _, v := range []string{"+5", "007", "1.0", "x"} {
		_, err := run(t, "nm", "recipes", "create", "--name", "a", "--servings", v, "--dry-run")
		if err == nil || !strings.Contains(err.Error(), "--servings") {
			t.Errorf("--servings %s: %v", v, err)
		}
	}
	contem(t, mustRun(t, "nm", "recipes", "create", "--name", "a", "--servings", "12", "--public", "--dry-run"), `"public":true`)
	contem(t, mustRun(t, "nm", "recipes", "create", "--name", "a", "--public=false", "--dry-run"), `"public":false`)
	contem(t, mustRun(t, "nm", "recipes", "create", "--help"), "--public[=false]", "--x=false sends false")
	if a.n() != 0 {
		t.Error("enviou")
	}
}

func TestGeradoShow(t *testing.T) {
	registra(t)
	contem(t, mustRun(t, "show", "nm", "createRecipe"), "Command: gh openapi nm recipes create\n")
	if out := mustRun(t, "show", nomes, "createRecipe"); strings.Contains(out, "Command:") {
		t.Errorf("show por caminho com Comando: %q", out)
	}
	os.WriteFile(registry.AliasFile("nm"), []byte("receitas listar = GET /api/recipes\n"), 0o600)
	contem(t, mustRun(t, "show", "nm", "listRecipes"), "Command: gh openapi nm receitas listar (alias of recipes list)\n")
}

// Texto da spec não leva caracteres de controle ao terminal.
func TestSemCaracteresDeControle(t *testing.T) {
	isolate(t)
	f := newFakeAPI(t, "openapi: 3.1.0\ninfo: {title: x, version: '1'}\nservers: [{url: 'http://x'}]\npaths:\n"+
		"  /a:\n    get:\n      operationId: op\n      summary: \"resumo\\e[31m vermelho\\r\"\n"+
		"      description: \"linha1\\nlinha2\\e]0;titulo\\a\"\n"+
		"      parameters:\n        - {name: q, in: query, description: \"d\\e[2J\", schema: {type: string, enum: [\"v\\e[1m\"]}}\n"+
		"      responses: {'200': {description: ok}}\n")
	mustRun(t, "api", "add", "ctl", f.spec())
	for _, args := range [][]string{{"ctl"}, {"ctl", "a", "get", "--help"}, {"show", "ctl", "op"}, {"list", "ctl"}} {
		out := mustRun(t, args...)
		if strings.ContainsAny(out, "\x1b\r\a") {
			t.Errorf("%v com caractere de controle: %q", args, out)
		}
	}
	contem(t, mustRun(t, "show", "ctl", "op"), "linha1\nlinha2")
}

func TestAvisoDePatternNoStderr(t *testing.T) {
	isolate(t)
	var buf strings.Builder
	stderr = &buf
	t.Cleanup(func() { stderr = os.Stderr })
	f := newFakeAPI(t, "openapi: 3.1.0\ninfo: {title: x, version: '1'}\nservers: [{url: 'http://x'}]\npaths:\n"+
		"  /a:\n    get:\n      parameters:\n        - {name: q, in: query, schema: {type: string, pattern: '^(?!cmdteste)'}}\n"+
		"      responses: {'200': {description: ok}}\n")
	mustRun(t, "api", "add", "pat", f.spec())
	if out := mustRun(t, "pat", "a", "get", "--q", "cmdteste", "--dry-run"); !strings.HasPrefix(out, "GET http://x/a?q=cmdteste") {
		t.Errorf("pattern fora do RE2 recusou: %q", out)
	}
	contem(t, buf.String(), "warning: pattern", "was not checked")
}

// Pelo call e pelo comando gerado: GET opcional sem corpo vai; POST só
// não JSON recusa (SPEC-002-32).
func TestCorpoNaoJSONOpcionalCLI(t *testing.T) {
	isolate(t)
	a := novoAlvo(t, 200)
	f := newFakeAPI(t, `openapi: 3.1.0
info: {title: x, version: '1'}
paths:
  /busca:
    get:
      operationId: busca
      requestBody: {content: {text/plain: {schema: {type: string}}}}
      responses: {'200': {description: ok}}
    post:
      operationId: envia
      requestBody: {content: {multipart/form-data: {schema: {type: object}}}}
      responses: {'200': {description: ok}}
`)
	mustRun(t, "api", "add", "nj", f.spec(), "--server", a.URL)
	mustRun(t, "call", "nj", "busca")
	mustRun(t, "nj", "busca", "get")
	if a.n() != 2 || a.last() != "GET /busca " {
		t.Errorf("GET opcional: %d %q", a.n(), a.last())
	}
	// SPEC-006-04: multipart opcional sem nada informado vai sem corpo.
	mustRun(t, "call", "nj", "envia")
	mustRun(t, "nj", "busca", "create")
	if a.n() != 4 || a.last() != "POST /busca " {
		t.Errorf("multipart opcional: %d %q", a.n(), a.last())
	}
	for _, args := range [][]string{{"call", "nj", "busca", "-f", "x=1"}} {
		if _, err := run(t, args...); err == nil || !strings.Contains(err.Error(), "is not supported") && !strings.Contains(err.Error(), "only JSON is supported") {
			t.Errorf("%v: %v", args, err)
		}
	}
	if a.n() != 4 {
		t.Error("recusa enviou")
	}
}

func TestSemControleEmErroEApi(t *testing.T) {
	isolate(t)
	f := newFakeAPI(t, "openapi: 3.1.0\ninfo: {title: \"t\\e[31m\", version: \"v\\e[1m\"}\nservers: [{url: 'http://x'}]\npaths:\n"+
		"  /a:\n    get:\n      operationId: op\n      parameters:\n"+
		"        - {name: \"q\\e[2J\", in: query, schema: {type: string, enum: [\"v\\e[1m\"]}}\n"+
		"        - {name: \"h\\e[2J\", in: header, schema: {type: string}}\n"+
		"      responses: {'200': {description: ok}}\n")
	for _, args := range [][]string{{"api", "add", "ctl", f.spec()}, {"api", "list"}, {"api", "show", "ctl"},
		{"call", "ctl", "op", "-p", "h\x1b[2J=1", "--dry-run"}} {
		out := mustRun(t, args...)
		if strings.ContainsAny(out, "\x1b") {
			t.Errorf("%v com ESC: %q", args, out)
		}
	}
	_, err := run(t, "call", "ctl", "op", "-p", "q\x1b[2J=z", "--dry-run")
	if err == nil || strings.ContainsAny(err.Error(), "\x1b") {
		t.Errorf("erro de validação com ESC: %v", err)
	}
}

// SPEC-002-22, retrabalho: opcional não informado não bloqueia (deepObject).
func TestOpcionalNaoInformadoCLI(t *testing.T) {
	isolate(t)
	const f = "../testdata/deepobject.yaml"
	want := "GET https://api.stripe.example/v1/customers?limit=3\n"
	if out := mustRun(t, "call", f, "GET /v1/customers", "-p", "limit=3", "--dry-run"); out != want {
		t.Errorf("call: %q", out)
	}
	cwd, _ := os.Getwd()
	mustRun(t, "api", "add", "stripe", filepath.Join(cwd, f))
	if out := mustRun(t, "stripe", "customers", "list", "--limit", "3", "--dry-run"); out != want {
		t.Errorf("gerado: %q", out)
	}
	for _, args := range [][]string{
		{"call", f, "GetCustomersCustomer", "--dry-run"},
		{"stripe", "customers", "get", "--dry-run"},
	} {
		if _, err := run(t, args...); err == nil || !strings.Contains(err.Error(), "customer") {
			t.Errorf("%v: obrigatório ausente aceito: %v", args, err)
		}
	}
	if _, err := run(t, "stripe", "customers", "list", "--limit", "x", "--dry-run"); err == nil || !strings.Contains(err.Error(), "--limit") {
		t.Errorf("informado inválido aceito: %v", err)
	}
	// Ajuda do corpo urlencoded opcional (GET) não diz que recusa
	// (SPEC-017-03: deixou de ser formato não suportado).
	out := mustRun(t, "stripe", "customers", "list", "--help")
	contem(t, out, "Body (application/x-www-form-urlencoded):")
	if strings.Contains(out, "refuses to send") || strings.Contains(out, "unsupported format") {
		t.Errorf("ajuda de GET opcional diz que recusa: %s", out)
	}
}

func TestAjudaCorpoNaoJSONQueRecusa(t *testing.T) {
	registra(t)
	// SPEC-006-04: o multipart (recipes image create) deixou de ser recusado.
	if out := mustRun(t, "nm", "recipes", "image", "create", "--help"); strings.Contains(out, "refuses to send") {
		t.Errorf("multipart recusado na ajuda: %s", out)
	}
	// SPEC-017-03: o urlencoded (auth token create) também deixou.
	out := mustRun(t, "nm", "auth", "token", "create", "--help")
	contem(t, out, "Body (application/x-www-form-urlencoded, required):", "--password", "password: masked in --dry-run; not a tool input")
	if strings.Contains(out, "refuses to send") || strings.Contains(out, "unsupported format") {
		t.Errorf("urlencoded recusado na ajuda: %s", out)
	}
}

// -H com header da spec é validado pelo call e pelo comando gerado.
func TestHeaderPorHCLI(t *testing.T) {
	isolate(t)
	f := arquivo(t, `{"openapi": "3.0.3", "info": {"title": "x", "version": "1"}, "servers": [{"url": "http://x"}],
"paths": {"/q": {"get": {"operationId": "q", "parameters": [
  {"name": "X-N", "in": "header", "schema": {"type": "integer"}},
  {"name": "x-mode", "in": "header", "schema": {"type": "string", "enum": ["a", "b"]}},
  {"name": "X-Req", "in": "header", "required": true, "schema": {"type": "integer"}}],
 "responses": {"200": {"description": "ok"}}}}}}`)
	mustRun(t, "api", "add", "hd", f)
	for _, pre := range [][]string{{"call", "hd", "q"}, {"hd", "q", "get"}} {
		cmd := func(a ...string) []string { return append(append(append([]string{}, pre...), a...), "--dry-run") }
		for _, c := range []struct {
			args []string
			want string
		}{
			{cmd("-H", "X-N: banana", "-H", "X-Req: 1"), "-H X-N"},
			{cmd("-H", "x-mode: zzz", "-H", "X-Req: 1"), "a, b"},
			{cmd("-H", "x-req: abc"), "-H X-Req"},
			{cmd("-H", "X-Req: 1", "-H", "X-Req: abc"), "-H X-Req"},
			{cmd(), "x-req"},
		} {
			if out, err := run(t, c.args...); err == nil || !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(c.want)) || out != "" {
				t.Errorf("%v: %q %v", c.args, out, err)
			}
		}
		out := mustRun(t, cmd("-H", "x-req: 1", "-H", "X-N: 2", "-H", "X-Mode: a")...)
		contem(t, out, "X-Req: 1", "X-N: 2", "X-Mode: a")
	}
	// Query embutida no caminho não acha operação: não há como contornar.
	if _, err := run(t, "call", "hd", "GET /q?x=1", "--dry-run"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("query no caminho: %v", err)
	}
}

func TestGrupoSemVerboComFlag(t *testing.T) {
	registra(t)
	for _, args := range [][]string{{"nm", "recipes", "--per-page", "1"}, {"nm", "--dry-run"}, {"nm", "recipes", "--help", "-x"}} {
		out, err := run(t, args...)
		if err == nil || !strings.Contains(err.Error(), "is a group, not a command") || strings.Contains(out, "Commands under") {
			t.Errorf("%v: err=%v out=%q", args, err, out)
		}
	}
	for _, args := range [][]string{{"nm", "recipes"}, {"nm", "recipes", "-h"}, {"nm", "recipes", "--help"}} {
		contem(t, mustRun(t, args...), "Commands under gh openapi nm recipes")
	}
}
