package catalog

import (
	"fmt"
	"math/rand"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
)

const nomes = "../../testdata/nomes.yaml"

// esperado é o nome final de cada operação de nomes.yaml.
var esperado = map[string]string{
	"GET /api/a-b/c":                       "a-b c get",
	"GET /api/a/b-c":                       "a b-c get-2",
	"GET /api/app/about":                   "app about get",
	"POST /api/auth/token":                 "auth token create",
	"GET /api/foods":                       "foods list",
	"PUT /api/foods/merge":                 "foods merge update",
	"PATCH /api/households/preferences":    "households preferences patch",
	"DELETE /api/mealplans/ical":           "mealplans ical delete",
	"GET /api/media/docker/validate.txt":   "media docker validate-txt get",
	"DELETE /api/recipes":                  "recipes bulk-delete",
	"GET /api/recipes":                     "recipes list",
	"PATCH /api/recipes":                   "recipes bulk-patch",
	"POST /api/recipes":                    "recipes create",
	"PUT /api/recipes":                     "recipes bulk-update",
	"POST /api/recipes/create/url":         "recipes create url create",
	"GET /api/recipes/exports":             "recipes exports get",
	"DELETE /api/recipes/{slug}":           "recipes delete",
	"GET /api/recipes/{slug}":              "recipes get",
	"PATCH /api/recipes/{slug}":            "recipes patch",
	"PUT /api/recipes/{slug}":              "recipes update",
	"GET /api/recipes/{slug}/exports":      "recipes exports get-by-slug",
	"POST /api/recipes/{slug}/image":       "recipes image create",
	"GET /api/shopping/items":              "shopping items list",
	"DELETE /api/shopping/items/{item_id}": "shopping items delete",
	"GET /api/shopping/items/{item_id}":    "shopping items get",
	"POST /api/tools/run":                  "tools run create",
	"POST /api/tools/{id}/run":             "tools run create-by-id",
	"GET /api/units":                       "units list",
	"POST /api/{id}/tools/run":             "tools run create-by-id-2",
}

// colisao são as operações que o desempate muda.
var colisao = map[string]string{
	"GET /api/a/b-c":                  "a b-c get",
	"GET /api/recipes/{slug}/exports": "recipes exports get",
	"POST /api/tools/{id}/run":        "tools run create",
	"POST /api/{id}/tools/run":        "tools run create",
}

func load(t *testing.T, path string) *openapi3.T {
	t.Helper()
	doc, err := spec.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func loadText(t *testing.T, body string) *openapi3.T {
	t.Helper()
	doc, err := openapi3.NewLoader().LoadFromData([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func mapa(c *Catalog) map[string]string {
	m := map[string]string{}
	for _, e := range c.Entries {
		m[key(e.Op)] = e.Name()
	}
	return m
}

func TestNorm(t *testing.T) {
	for in, want := range map[string]string{
		"perPage":             "per-page",
		"item_id":             "item-id",
		"orderByNullPosition": "order-by-null-position",
		"validate.txt":        "validate-txt",
		"ai-providers":        "ai-providers",
		"HTTPServer":          "http-server",
		"v2":                  "v2",
		"__x__":               "x",
		"{}":                  "",
		"Ação":                "a-o",
	} {
		if got := norm(in); got != want {
			t.Errorf("norm(%q) = %q, esperava %q", in, got, want)
		}
	}
}

func TestNomes(t *testing.T) {
	c, probs := Build(load(t, nomes), nil)
	if probs != nil {
		t.Fatal(probs)
	}
	got := mapa(c)
	if len(got) != len(esperado) {
		t.Errorf("%d operações, esperava %d", len(got), len(esperado))
	}
	for k, want := range esperado {
		if got[k] != want {
			t.Errorf("%s: %q, esperava %q", k, got[k], want)
		}
	}
	word := regexp.MustCompile(`^[a-z0-9-]+$`)
	tools := map[string]string{}
	for _, e := range c.Entries {
		for _, w := range e.Words {
			if !word.MatchString(w) {
				t.Errorf("%s: palavra %q fora de [a-z0-9-]", e.Name(), w)
			}
		}
		if e.Words[0] == "api" {
			t.Errorf("%s: prefixo comum não saiu", e.Name())
		}
		tool := ToolName(e.Words)
		if prev, ok := tools[tool]; ok {
			t.Errorf("forma MCP %s repetida: %s e %s", tool, prev, e.Name())
		}
		tools[tool] = e.Name()
	}
	if ToolName([]string{"recipes", "bulk-update"}) != "recipes_bulk_update" {
		t.Error("ToolName")
	}
}

// Só as operações em colisão mudam em relação à regra básica (SPEC-002-13).
func TestDesempateSoMudaColisao(t *testing.T) {
	ops := spec.Operations(load(t, nomes))
	basic := basicNames(ops)
	final := generatedNames(ops)
	for i, o := range ops {
		b, f := strings.Join(basic[i], " "), strings.Join(final[i], " ")
		if want, ok := colisao[key(o)]; ok {
			if b != want || b == f {
				t.Errorf("%s: básico %q, final %q", key(o), b, f)
			}
		} else if b != f {
			t.Errorf("%s fora de colisão mudou: %q -> %q", key(o), b, f)
		}
	}
}

// Prefixo que deixaria operação sem palavra fica (SPEC-002-42).
func TestPrefixo(t *testing.T) {
	for body, want := range map[string]map[string]string{
		"/api: {get: {responses: {'200': {description: ok}}}}\n  /api/x: {get: {responses: {'200': {description: ok}}}}": {
			"GET /api": "api get", "GET /api/x": "api x get"},
		"/api/{id}: {get: {responses: {'200': {description: ok}}}}\n  /api/x: {post: {responses: {'200': {description: ok}}}}": {
			"GET /api/{id}": "api get", "POST /api/x": "api x create"},
		"/api/v1/a: {get: {responses: {'200': {description: ok}}}}\n  /api/v1/b: {get: {responses: {'200': {description: ok}}}}": {
			"GET /api/v1/a": "a get", "GET /api/v1/b": "b get"},
	} {
		c, _ := Build(loadText(t, "openapi: 3.1.0\ninfo: {title: x, version: '1'}\npaths:\n  "+body+"\n"), nil)
		if got := mapa(c); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%v, esperava %v", got, want)
		}
	}
}

// reverso reescreve nomes.yaml com os caminhos em ordem inversa.
func reverso(t *testing.T) string { return reversoDe(t, nomes) }

func reversoDe(t *testing.T, path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	i, j := strings.Index(s, "\npaths:\n")+len("\npaths:\n"), strings.Index(s, "\ncomponents:\n")+1
	var blocks []string
	for _, l := range strings.SplitAfter(s[i:j], "\n") {
		if strings.HasPrefix(l, "  /") || len(blocks) == 0 {
			blocks = append(blocks, "")
		}
		blocks[len(blocks)-1] += l
	}
	var r strings.Builder
	for k := len(blocks) - 1; k >= 0; k-- {
		r.WriteString(blocks[k])
	}
	return s[:i] + r.String() + s[j:]
}

func TestDeterminismo(t *testing.T) {
	doc := load(t, nomes)
	c, _ := Build(doc, nil)
	want := fmt.Sprint(mapa(c))
	c2, _ := Build(loadText(t, reverso(t)), nil)
	if got := fmt.Sprint(mapa(c2)); got != want {
		t.Errorf("caminhos em outra ordem mudaram os nomes:\n%s\n%s", got, want)
	}
	ops := spec.Operations(doc)
	rng := rand.New(rand.NewSource(1))
	for n := 0; n < 20; n++ {
		perm := rng.Perm(len(ops))
		shuffled := make([]spec.Operation, len(ops))
		for i, p := range perm {
			shuffled[i] = ops[p]
		}
		names := generatedNames(shuffled)
		got := map[string]string{}
		for i, o := range shuffled {
			got[key(o)] = strings.Join(names[i], " ")
		}
		if fmt.Sprint(got) != want {
			t.Fatalf("construção %d com ordem embaralhada mudou os nomes", n)
		}
		if c3, _ := Build(doc, nil); fmt.Sprint(mapa(c3)) != want {
			t.Fatalf("construção %d mudou os nomes", n)
		}
	}
}

func TestFindEChildren(t *testing.T) {
	c, _ := Build(load(t, nomes), nil)
	for _, e := range c.Entries {
		got, rest := c.Find(e.Words)
		if got != e || len(rest) != 0 {
			t.Errorf("Find(%s) = %v %v", e.Name(), got, rest)
		}
	}
	e, rest := c.Find([]string{"recipes", "create", "url", "create"})
	if e == nil || e.Op.Path != "/api/recipes/create/url" || len(rest) != 0 {
		t.Errorf("folha e grupo: %v %v", e, rest)
	}
	e, rest = c.Find([]string{"recipes", "create", "url"})
	if e == nil || e.Op.Path != "/api/recipes" || fmt.Sprint(rest) != "[url]" {
		t.Errorf("prefixo: %v %v", e, rest)
	}
	var create *Child
	for _, ch := range c.Children([]string{"recipes"}) {
		if ch.Word == "create" {
			create = &ch
		}
	}
	if create == nil || create.Command == nil || !create.Group {
		t.Errorf("recipes create deveria ser comando e grupo: %+v", create)
	}
	if e, _ := c.Find([]string{"nada"}); e != nil {
		t.Error("palavra inexistente achou")
	}
	if len(c.Children([]string{"nada"})) != 0 {
		t.Error("filhos de palavra inexistente")
	}
	top := c.Children(nil)
	if len(top) == 0 || top[0].Word != "a" || top[0].Command != nil {
		t.Errorf("raiz: %+v", top)
	}
}

func TestApelidos(t *testing.T) {
	doc := load(t, nomes)
	sem, _ := Build(doc, nil)
	if c, p := Build(doc, []byte("# só comentário\n\n")); fmt.Sprint(mapa(c)) != fmt.Sprint(mapa(sem)) || len(p) != 0 {
		t.Error("arquivo sem entradas mudou o catálogo")
	}
	file := `# apelidos
receitas listar = GET /api/recipes
receitas nova = createRecipe
sem igual
Receitas x = getRecipe
receitas_y = getRecipe
-x y = getRecipe
r = naoExiste
receitas listar = getAbout
outro = GET /api/recipes
foods list = getAbout
receitas-listar = getItem
recipes get = getRecipe
x = GET  /api/units
`
	c, probs := Build(doc, []byte(file))
	want := map[int]string{
		4:  "invalid format",
		5:  `invalid word "Receitas"`,
		6:  `invalid word "receitas_y"`,
		7:  `invalid word "-x"`,
		8:  "not found",
		9:  "duplicate alias",
		10: "already has the alias",
		11: `same as the generated name "foods list"`,
		12: "in MCP form",
		14: "not found",
	}
	if len(probs) != len(want) {
		t.Errorf("%d problemas, esperava %d: %v", len(probs), len(want), probs)
	}
	for _, p := range probs {
		if !strings.Contains(p.Reason, want[p.Line]) || want[p.Line] == "" {
			t.Errorf("linha %d (%q): %s; esperava %q", p.Line, p.Text, p.Reason, want[p.Line])
		}
	}
	m := mapa(c)
	if m["GET /api/recipes"] != "receitas listar" || m["POST /api/recipes"] != "receitas nova" {
		t.Errorf("apelidos aceitos: %v", m)
	}
	// Recusados ficam no nome gerado; o apelido igual ao próprio nome vale.
	for _, k := range []string{"GET /api/app/about", "GET /api/shopping/items/{item_id}", "GET /api/units", "GET /api/recipes/{slug}"} {
		if m[k] != esperado[k] {
			t.Errorf("%s: %q, esperava o gerado %q", k, m[k], esperado[k])
		}
	}
	if e, _ := c.Find([]string{"recipes", "list"}); e != nil {
		t.Error("nome gerado substituído ainda acha")
	}
	if e, _ := c.Find([]string{"receitas", "listar"}); e == nil || key(e.Op) != "GET /api/recipes" || !e.Alias {
		t.Errorf("apelido não acha: %v", e)
	}
	// Nenhuma entrada aponta para operação diferente da do nome.
	for _, e := range c.Entries {
		if e.Alias {
			continue
		}
		if esperado[key(e.Op)] != e.Name() {
			t.Errorf("%s com nome %q", key(e.Op), e.Name())
		}
	}
	for nome, alvo := range map[string]string{"receitas listar": "GET /api/recipes", "receitas nova": "POST /api/recipes"} {
		if e, rest := c.Find(strings.Fields(nome)); e == nil || key(e.Op) != alvo || len(rest) != 0 {
			t.Errorf("%s aponta para %v", nome, e)
		}
	}
}

func entry(t *testing.T, c *Catalog, k string) *Entry {
	t.Helper()
	for _, e := range c.Entries {
		if key(e.Op) == k {
			return e
		}
	}
	t.Fatalf("%s does not exist", k)
	return nil
}

func TestEntradas(t *testing.T) {
	doc := load(t, nomes)
	c, _ := Build(doc, nil)
	for _, e := range c.Entries {
		n := 0
		for _, p := range e.Op.Params {
			if p.Value.In == "path" || p.Value.In == "query" || p.Value.In == "header" {
				n++
			}
		}
		if len(e.Params) != n {
			t.Errorf("%s: %d entradas para %d parâmetros", e.Name(), len(e.Params), n)
		}
		for _, p := range e.Params {
			if fixedFlags[p.Flag] {
				t.Errorf("%s: flag gerada %q é fixa", e.Name(), p.Flag)
			}
		}
	}

	list := entry(t, c, "GET /api/recipes")
	flags := map[string]Param{}
	for _, p := range list.Params {
		flags[p.Name] = p
	}
	if flags["perPage"].Flag != "per-page" || flags["accept-language"].Flag != "accept-language" || flags["accept-language"].In != "header" {
		t.Errorf("flags: %+v", flags)
	}
	if p := flags["input"]; p.Flag != "" || !strings.Contains(p.NoFlag, "--input") {
		t.Errorf("input: %+v", p)
	}
	if fmt.Sprint(flags["orderDirection"].Enum) != "[asc desc]" {
		t.Errorf("enum dentro de anyOf: %v", flags["orderDirection"].Enum)
	}
	if e := entry(t, c, "GET /api/shopping/items/{item_id}"); e.Params[0].Flag != "item-id" {
		t.Errorf("item_id: %+v", e.Params[0])
	}

	fieldMap := func(e *Entry) map[string]Field {
		m := map[string]Field{}
		for _, f := range e.Fields {
			m[f.Name] = f
		}
		return m
	}
	up := fieldMap(entry(t, c, "PUT /api/recipes/{slug}"))
	for name, want := range map[string]string{
		"name": "name", "description": "description", "servings": "servings", "scale": "scale", "status": "status",
	} {
		if up[name].Flag != want {
			t.Errorf("campo %s: flag %q", name, up[name].Flag)
		}
	}
	for name, motivo := range map[string]string{
		"slug": "parameter slug", "server": "--server", "settings": "object", "tags": "list", "extra": "composition",
	} {
		if f := up[name]; f.Flag != "" || !strings.Contains(f.NoFlag, motivo) {
			t.Errorf("campo %s: %+v", name, f)
		}
	}
	if !up["name"].Required || up["slug"].Required {
		t.Error("obrigatório do campo")
	}
	if fmt.Sprint(up["status"].Enum) != "[draft published]" {
		t.Errorf("enum do campo: %v", up["status"].Enum)
	}
	if post := fieldMap(entry(t, c, "POST /api/recipes")); post["slug"].Flag != "slug" {
		t.Errorf("slug sem parâmetro deveria ter flag: %+v", post["slug"])
	}
	if e := entry(t, c, "PUT /api/recipes"); e.Body.Kind != BodyJSON || len(e.Fields) != 0 {
		t.Errorf("corpo array: %+v %v", e.Body, e.Fields)
	}
	// SPEC-006: multipart passa a ser upload; SPEC-017: urlencoded é BodyForm.
	if e := entry(t, c, "POST /api/recipes/{slug}/image"); e.Body.Kind != BodyMultipart || e.Body.MediaType != "multipart/form-data" {
		t.Errorf("multipart: %+v", e.Body)
	}
	if e := entry(t, c, "POST /api/auth/token"); e.Body.Kind != BodyForm || e.Body.MediaType != "application/x-www-form-urlencoded" || len(e.Fields) != 2 || e.Fields[0].Name != "password" || !e.Fields[0].Secret || e.Fields[0].Flag != "password" || e.Fields[1].Secret {
		t.Errorf("urlencoded: %+v", e.Body)
	}
	if e := entry(t, c, "GET /api/recipes"); e.Body.Kind != BodyNone {
		t.Errorf("sem corpo: %+v", e.Body)
	}
	if e := entry(t, c, "POST /api/recipes"); e.Body.MediaType != "application/json" || !e.Body.Required {
		t.Errorf("corpo JSON: %+v", e.Body)
	}
}

// Parâmetros ou campos com o mesmo nome de flag perdem a flag os dois.
func TestFlagsQueColidem(t *testing.T) {
	c, _ := Build(loadText(t, `openapi: 3.1.0
info: {title: x, version: '1'}
paths:
  /x:
    post:
      parameters:
        - {name: perPage, in: query, schema: {type: integer}}
        - {name: per_page, in: query, schema: {type: integer}}
        - {name: q, in: query, schema: {type: string}}
      requestBody:
        content:
          application/vnd.x+json:
            schema:
              type: object
              properties:
                aB: {type: string}
                a_b: {type: string}
                yes: {type: boolean}
                n: {type: [integer, "null"]}
      responses: {'200': {description: ok}}
`), nil)
	e := c.Entries[0]
	for _, p := range e.Params {
		if (p.Flag == "") != (p.Name != "q") {
			t.Errorf("parâmetro %s: %+v", p.Name, p)
		}
	}
	for _, f := range e.Fields {
		if (f.Flag == "") != (f.Name != "n") {
			t.Errorf("campo %s: %+v", f.Name, f)
		}
	}
	if e.Body.MediaType != "application/vnd.x+json" {
		t.Errorf("media type +json: %+v", e.Body)
	}
}

// Header no lugar da credencial de qualquer esquema enviável não vira flag
// (SPEC-003-36, D1); os demais headers continuam com flag.
func TestParametroDeCredencialSemFlag(t *testing.T) {
	doc, err := spec.Load("../../testdata/auth.yaml")
	if err != nil {
		t.Fatal(err)
	}
	c, _ := Build(doc, nil)
	var e *Entry
	for _, x := range c.Entries {
		if x.Op.ID == "listItens" {
			e = x
		}
	}
	for _, p := range e.Params {
		cred := p.Name == "X-API-Key"
		if p.Name == "Authorization" || p.Credential != cred || (p.Flag == "") != cred || (cred && p.NoFlag != CredentialHint) {
			t.Errorf("%s: %+v", p.Name, p)
		}
	}
	// O Authorization declarado é header ignorado (SPEC-029), não Param.
	if len(e.Op.Ignored) != 1 || e.Op.Ignored[0].Value.Name != "Authorization" {
		t.Errorf("Ignored: %+v", e.Op.Ignored)
	}
	// Sem securitySchemes: o header authorization é ignorado; o query de
	// mesmo nome é parâmetro comum, com flag.
	c, _ = Build(loadText(t, `openapi: 3.1.0
info: {title: x, version: '1'}
paths:
  /x:
    get:
      parameters:
        - {name: authorization, in: header, schema: {type: string}}
        - {name: authorization, in: query, schema: {type: string}}
      responses: {'200': {description: ok}}
`), nil)
	e = c.Entries[0]
	if len(e.Params) != 1 || e.Params[0].In != "query" || e.Params[0].Credential || e.Params[0].Flag != "authorization" {
		t.Errorf("Params: %+v", e.Params)
	}
	if len(e.Op.Ignored) != 1 || e.Op.Ignored[0].Value.In != "header" {
		t.Errorf("Ignored: %+v", e.Op.Ignored)
	}
}

const mcpFixture = "../../testdata/mcp.yaml"

// Segmento misto: a parte literal vira palavra (SPEC-004-29).
func TestSegmentoMisto(t *testing.T) {
	c, _ := Build(load(t, mcpFixture), nil)
	got := mapa(c)
	for k, want := range map[string]string{
		"GET /report-{year}":     "report get",
		"GET /files/{name}.json": "files json get",
		"GET /items/{slug}":      "items get",
		"GET /items":             "items list",
	} {
		if got[k] != want {
			t.Errorf("%s: %q, esperava %q", k, got[k], want)
		}
	}
	if w := basicNames(spec.Operations(loadText(t, "openapi: 3.1.0\ninfo: {title: x, version: '1'}\npaths:\n  /a/{x}{y}: {get: {responses: {'200': {description: ok}}}}\n"))); fmt.Sprint(w) != "[[a get]]" {
		t.Errorf("{x}{y} sem literal deu palavra: %v", w)
	}
}

// Nome de tool: forma MCP, até 64 caracteres, encurtado de forma estável e
// sem colidir; o comando segue inteiro (SPEC-004-09, 10, 28).
func TestNomeDaTool(t *testing.T) {
	doc := load(t, mcpFixture)
	c, _ := Build(doc, nil)
	valid := regexp.MustCompile(`^[a-z0-9_]{1,64}$`)
	tools := map[string]string{}
	var longos []*Entry
	for _, e := range c.Entries {
		if !valid.MatchString(e.Tool) {
			t.Errorf("%s: tool %q fora de [a-z0-9_]{1,64}", e.Name(), e.Tool)
		}
		if prev, ok := tools[e.Tool]; ok {
			t.Errorf("tool %s repetida: %s e %s", e.Tool, prev, e.Name())
		}
		tools[e.Tool] = e.Name()
		if full := ToolName(e.Words); len(full) > MaxTool {
			longos = append(longos, e)
			if !strings.HasPrefix(e.Tool, full[:55]) || len(e.Tool) != 64 {
				t.Errorf("curto de %s: %q", full, e.Tool)
			}
			if len(e.Name()) < 80 {
				t.Errorf("comando encurtou: %q", e.Name())
			}
		} else if e.Tool != full {
			t.Errorf("%s: tool %q, esperava %q", e.Name(), e.Tool, full)
		}
	}
	if len(longos) != 2 || longos[0].Tool == longos[1].Tool {
		t.Fatalf("esperava dois nomes longos distintos: %v", longos)
	}
	// Estável entre montagens e com outra ordem de operações.
	for _, d := range []*openapi3.T{doc, loadText(t, reversoDe(t, mcpFixture))} {
		c2, _ := Build(d, nil)
		for _, e := range c2.Entries {
			if tools[e.Tool] != e.Name() {
				t.Errorf("outra montagem: %s -> %s", e.Name(), e.Tool)
			}
		}
	}
	// Apelido longo também encurta; o comando fica com o apelido inteiro.
	alias := strings.Repeat("palavra-longa ", 6) + "x = GET /public"
	c3, p := Build(doc, []byte(alias))
	if len(p) != 0 {
		t.Fatal(p)
	}
	for _, e := range c3.Entries {
		if e.Op.Path == "/public" && (len(e.Tool) != 64 || !e.Alias || len(e.Name()) < 80) {
			t.Errorf("apelido longo: %q / %q", e.Name(), e.Tool)
		}
	}
	// Nome curto igual a um nome inteiro de outra operação usa 16 dígitos.
	full := ToolName(longos[0].Words)
	clash := &Catalog{Entries: []*Entry{{Words: longos[0].Words}, {Words: []string{shortTool(full, 8)}}}}
	clash.toolNames()
	if a, b := clash.Entries[0].Tool, clash.Entries[1].Tool; a == b || a != shortTool(full, 16) || len(a) != 64 {
		t.Errorf("colisão: %q %q", a, b)
	}
}
