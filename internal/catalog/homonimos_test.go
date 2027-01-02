package catalog

import (
	"strings"
	"testing"
)

// flagsDe monta o catálogo de uma operação GET /o/{x} com os parâmetros
// dados (linhas YAML), o corpo (propriedades YAML, ou "") e a segurança
// (esquema apiKey no header dado, ou ""), e devolve in:nome -> flag e as
// flags dos campos.
func flagsDe(t *testing.T, params []string, props, apiKey string) (map[string]string, map[string]string) {
	t.Helper()
	var b strings.Builder
	b.WriteString("openapi: 3.1.0\ninfo: {title: x, version: '1'}\n")
	if apiKey != "" {
		b.WriteString("components:\n  securitySchemes:\n    k: {type: apiKey, in: header, name: " + apiKey + "}\nsecurity: [{k: []}]\n")
	}
	b.WriteString("paths:\n  /o/{x}:\n    post:\n      parameters:\n        " + strings.Join(params, "\n        ") + "\n")
	if props != "" {
		b.WriteString("      requestBody:\n        content:\n          application/json:\n            schema:\n              type: object\n              properties: {" + props + "}\n")
	}
	b.WriteString("      responses: {'200': {description: ok}}\n")
	c, _ := Build(loadText(t, b.String()), nil)
	ps, fs := map[string]string{}, map[string]string{}
	seen := map[string]bool{}
	for _, p := range c.Entries[0].Params {
		ps[p.In+":"+p.Name] = p.Flag
		if p.Flag != "" && seen[p.Flag] {
			t.Errorf("flag repetida: %s", p.Flag)
		}
		seen[p.Flag] = true
	}
	for _, f := range c.Entries[0].Fields {
		fs[f.Name] = f.Flag
		if f.Flag != "" && seen[f.Flag] {
			t.Errorf("flag de campo repetida: %s", f.Flag)
		}
		seen[f.Flag] = true
	}
	return ps, fs
}

const (
	hPath   = "- {name: x, in: path, required: true, schema: {type: string}}"
	hQuery  = "- {name: x, in: query, schema: {type: string}}"
	hHeader = "- {name: x, in: header, schema: {type: string}}"
)

// Cada homônimo ganha --<in>-<nome> (SPEC-026-02).
func TestFlagsHomonimos(t *testing.T) {
	ps, _ := flagsDe(t, []string{hPath, hQuery, hHeader, "- {name: X-Trace-Id, in: header, schema: {type: string}}", "- {name: X-Trace-Id, in: query, schema: {type: string}}"}, "", "")
	for k, want := range map[string]string{"path:x": "path-x", "query:x": "query-x", "header:x": "header-x", "header:X-Trace-Id": "header-x-trace-id", "query:X-Trace-Id": "query-x-trace-id"} {
		if ps[k] != want {
			t.Errorf("%s: %q", k, ps[k])
		}
	}
	// Só a caixa diferente: fora de escopo, seguem sem flag; e não tiram a dos homônimos.
	ps, _ = flagsDe(t, []string{hPath, hQuery, "- {name: X, in: query, schema: {type: string}}"}, "", "")
	if ps["query:X"] != "" || ps["path:x"] != "path-x" || ps["query:x"] != "query-x" {
		t.Errorf("query X: %v", ps)
	}
}

// O parâmetro query-x fica com --query-x, em qualquer ordem (SPEC-026-13, 20).
func TestFlagHomonimoTomada(t *testing.T) {
	ds := []string{hQuery, hHeader, "- {name: query-x, in: query, schema: {type: string}}"}
	for _, o := range [][3]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
		ps, _ := flagsDe(t, []string{hPath, ds[o[0]], ds[o[1]], ds[o[2]]}, "", "")
		// path x também é homônimo aqui: --path-x
		if ps["query:query-x"] != "query-x" || ps["query:x"] != "" || ps["header:x"] != "header-x" || ps["path:x"] != "path-x" {
			t.Errorf("%v: %v", o, ps)
		}
	}
}

// Campo do corpo: o campo x segue sem flag (SPEC-002-25); o campo query-x
// fica com a flag, e o homônimo, sem ela (sem flag repetida).
func TestFlagHomonimoCampo(t *testing.T) {
	ps, fs := flagsDe(t, []string{hPath, hQuery}, "x: {type: string}, query-x: {type: string}", "")
	if fs["x"] != "" || fs["query-x"] != "query-x" || ps["query:x"] != "" || ps["path:x"] != "path-x" {
		t.Errorf("%v %v", ps, fs)
	}
}

// O header de credencial não tira a flag do parâmetro de mesmo nome
// (SPEC-026-18).
func TestFlagAoLadoDaCredencial(t *testing.T) {
	ps, _ := flagsDe(t, []string{hPath, hHeader}, "", "x")
	if ps["path:x"] != "x" || ps["header:x"] != "" {
		t.Errorf("x: %v", ps)
	}
	ps, _ = flagsDe(t, []string{hPath, "- {name: X-Key, in: header, schema: {type: string}}", "- {name: x-key, in: query, schema: {type: string}}"}, "", "X-Key")
	if ps["query:x-key"] != "x-key" || ps["header:X-Key"] != "" || ps["path:x"] != "x" {
		t.Errorf("x-key: %v", ps)
	}
}
