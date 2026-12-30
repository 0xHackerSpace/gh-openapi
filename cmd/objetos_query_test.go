package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const objetosQuery = "../testdata/objetos-query.yaml"

// registraObjetos registra testdata/objetos-query.yaml como "oq", com as
// chamadas indo para um alvo que grava a URI crua de cada requisição.
func registraObjetos(t *testing.T) *alvo {
	t.Helper()
	isolate(t)
	body, err := os.ReadFile(objetosQuery)
	if err != nil {
		t.Fatal(err)
	}
	a := novoAlvo(t, 200)
	mustRun(t, "api", "add", "oq", newFakeAPI(t, string(body)).spec(), "--server", a.URL)
	return a
}

// SPEC-018-10 e 11: comando gerado (flag e -p), call, --dry-run e a tool
// MCP levam à mesma query, na rede e na linha do --dry-run, com as
// propriedades na ordem informada. O separador dentro de um item de lista só
// vai pela tool (SPEC-018-40), então as listas aqui não o têm.
func TestObjetosQueryMesmaURL(t *testing.T) {
	a := registraObjetos(t)
	cs, _ := servir(t, "oq")
	for _, c := range []struct {
		id    string
		flag  []string
		param []string
		tool  string // argumentos da tool
		want  string
	}{
		{"form-e-rgb", []string{"--color", `{"R":100,"G":200,"B":150}`}, []string{"-p", `color={"R":100,"G":200,"B":150}`}, `{"color":{"R":100,"G":200,"B":150}}`, "/form-e-rgb?R=100&G=200&B=150"},
		{"form-n-rgb", []string{"--color", `{"R":100,"G":200,"B":150}`}, []string{"-p", `color={"R":100,"G":200,"B":150}`}, `{"color":{"R":100,"G":200,"B":150}}`, "/form-n-rgb?color=R,100,G,200,B,150"},
		{"pipe-n-rgb", []string{"--color", `{"R":2,"B":1}`}, []string{"-p", `color={"R":2,"B":1}`}, `{"color":{"R":2,"B":1}}`, "/pipe-n-rgb?color=R%7C2%7CB%7C1"},
		{"space-n-rgb", []string{"--color", `{"R":2,"B":1}`}, []string{"-p", `color={"R":2,"B":1}`}, `{"color":{"R":2,"B":1}}`, "/space-n-rgb?color=R%202%20B%201"},
		{"deep-free", []string{"--color", `{"b":{"z":1,"a":"x y"}}`}, []string{"-p", `color={"b":{"z":1,"a":"x y"}}`}, `{"color":{"b":{"z":1,"a":"x y"}}}`, "/deep-free?color%5Bb%5D%5Bz%5D=1&color%5Bb%5D%5Ba%5D=x%20y"},
		{"form-n-cores", []string{"--color", "b", "--color", "a"}, []string{"-p", "color=b", "-p", "color=a"}, `{"color":["b","a"]}`, "/form-n-cores?color=b,a"},
	} {
		for _, args := range [][]string{
			append([]string{"oq", c.id, "get"}, c.flag...),
			append([]string{"oq", c.id, "get"}, c.param...),
			append([]string{"call", "oq", c.id}, c.param...),
		} {
			contem(t, mustRun(t, append(args, "--dry-run")...), "GET "+a.URL+c.want+"\n")
			mustRun(t, args...)
			if got := a.last(); got != "GET "+c.want+" " {
				t.Errorf("%v: na rede %q, quer %q", args, got, c.want)
			}
		}
		tool := strings.ReplaceAll(c.id, "-", "_") + "_get"
		if text, isErr := chamarTool(t, cs, tool, json.RawMessage(c.tool)); isErr || a.last() != "GET "+c.want+" " {
			t.Errorf("tool %s: %q, na rede %q", tool, text, a.last())
		}
	}
}

// SPEC-018-09, 13, 14, 19 e 29: ajuda, repetição, obrigatório ausente,
// estilo inválido e paginação, sem envio.
func TestObjetosQueryAjudaERecusa(t *testing.T) {
	a := registraObjetos(t)
	contem(t, mustRun(t, "oq", "form-e-rgb", "get", "--help"), "--color", `object: give a JSON object, e.g. '{"a":1}'`)
	contem(t, mustRun(t, "oq", "bad-matrix", "get", "--help"), "GET /bad-matrix")
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"oq", "form-e-rgb", "get", "--color", `{"R":1}`, "--color", `{"G":1}`}, "more than once"},
		{[]string{"oq", "form-e-rgb", "get", "-p", `color={"R":1}`, "-p", `color={"G":1}`}, "more than once"},
		{[]string{"call", "oq", "form-e-rgb", "-p", `color={"R":1}`, "-p", `color={"G":1}`}, "more than once"},
		{[]string{"oq", "req-form", "get"}, "--color: required and missing"},
		{[]string{"oq", "req-deep", "get", "--color", "{}"}, "--color: required and missing"},
		{[]string{"oq", "bad-matrix", "get", "--color", "x"}, `style "matrix" is not valid for a query parameter`},
		{[]string{"call", "oq", "bad-label", "-p", "color=x", "--dry-run"}, `style "label" is not valid for a query parameter`},
		{[]string{"oq", "form-e-rgb", "get", "--color", "abc", "--dry-run"}, "JSON object"},
		// SPEC-018-15 pelo --dry-run
		{[]string{"oq", "valid", "get", "--color", `{"R":"100"}`, "--dry-run"}, "property R"},
		{[]string{"call", "oq", "valid", "-p", `color={"R":1,"mode":"c"}`, "--dry-run"}, "property mode"},
		{[]string{"oq", "paged", "list", "--filter", `{"page":2}`, "--paginate"}, `property "page" collides with the query parameter "page"`},
		{[]string{"call", "oq", "paged", "-p", `filter={"page":2}`, "--paginate"}, `property "page" collides with the query parameter "page"`},
	} {
		_, err := run(t, c.args...)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: %v", c.args, err)
		}
	}
	if a.n() != 0 {
		t.Errorf("enviou %d", a.n())
	}
}

// SPEC-018-40 (decisões D5 e A): pela CLI, lista em query sem explode é
// dividida pelo separador do estilo, como antes: -p ids=1,2 e -p "sp=1 2"
// são dois itens inteiros.
func TestObjetosQueryListaJuntadaCLI(t *testing.T) {
	isolate(t)
	f := filepath.Join(t.TempDir(), "s.yaml")
	if err := os.WriteFile(f, []byte(`openapi: 3.1.0
info: {title: x, version: "1"}
servers: [{url: "https://h.example"}]
paths:
  /x:
    get:
      operationId: x
      parameters:
        - {name: ids, in: query, explode: false, schema: {type: array, maxItems: 3, items: {type: integer}}}
        - {name: sp, in: query, style: spaceDelimited, schema: {type: array, items: {type: integer}}}
        - {name: pp, in: query, style: pipeDelimited, schema: {type: array, items: {type: integer}}}
      responses: {"200": {description: ok}}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	mustRun(t, "api", "add", "lj", f)
	for _, args := range [][]string{
		{"call", f, "x", "-p", "ids=1,2", "-p", "ids=3"},
		{"lj", "x", "get", "--ids", "1,2", "--ids", "3"},
		{"lj", "x", "get", "-p", "ids=1,2", "-p", "ids=3"},
	} {
		contem(t, mustRun(t, append(args, "--dry-run")...), "GET https://h.example/x?ids=1,2,3\n")
	}
	// spaceDelimited e pipeDelimited: divididos pelo separador do estilo
	for _, args := range [][]string{
		{"call", f, "x", "-p", "sp=1 2", "-p", "pp=3|4"},
		{"lj", "x", "get", "--sp", "1 2", "--pp", "3|4"},
		{"lj", "x", "get", "-p", "sp=1 2", "-p", "pp=3|4"},
	} {
		contem(t, mustRun(t, append(args, "--dry-run")...), "GET https://h.example/x?pp=3%7C4&sp=1%202\n")
	}
	// flag de lista com "" segue sem itens: não informado (SPEC-012-21)
	contem(t, mustRun(t, "lj", "x", "get", "--ids", "", "--dry-run"), "GET https://h.example/x\n")
	// os itens são validados um a um: quatro passam de maxItems
	if _, err := run(t, "call", f, "x", "-p", "ids=1,2", "-p", "ids=3,4", "--dry-run"); err == nil {
		t.Error("quatro itens aceitos (maxItems 3)")
	}
}
