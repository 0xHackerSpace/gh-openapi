package mcpserver

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/catalog"
	"github.com/getkin/kin-openapi/openapi3"
)

// SPEC-019-25 e 27: o parâmetro de query com allowEmptyValue aceita "" (e
// [""] em lista), com as anotações no nível de fora; sem o campo, ou nos
// estilos do critério 27, o schema não muda.
func TestAllowEmptySchemaTool(t *testing.T) {
	b, err := os.ReadFile("../../testdata/query-allow.yaml")
	if err != nil {
		t.Fatal(err)
	}
	f30 := filepath.Join(t.TempDir(), "query-allow-30.yaml")
	if err := os.WriteFile(f30, []byte(strings.Replace(string(b), "openapi: 3.1.0", "openapi: 3.0.3", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"../../testdata/query-allow.yaml", f30} {
		allowEmptySchema(t, f)
	}
}

// toolProps dá as propriedades do schema de entrada de cada operação, pelo
// operationId.
func toolProps(t *testing.T, file string) map[string]map[string]any {
	t.Helper()
	doc := load(t, file)
	c, _ := catalog.Build(doc, nil)
	out := map[string]map[string]any{}
	for _, e := range c.Entries {
		var m map[string]any
		b, _ := json.Marshal(buildInput(e, nil).schema)
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		out[e.Op.Op.OperationID] = m["properties"].(map[string]any)
	}
	return out
}

// acceptsEmpty diz se o schema da propriedade aceita "" e, se list, [""].
func acceptsEmpty(t *testing.T, p map[string]any, list bool) bool {
	t.Helper()
	b, _ := json.Marshal(p)
	var s openapi3.Schema
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	ok := s.VisitJSON("", openapi3.EnableJSONSchema2020()) == nil
	return ok && (!list || s.VisitJSON([]any{""}, openapi3.EnableJSONSchema2020()) == nil)
}

func allowEmptySchema(t *testing.T, file string) {
	t.Helper()
	all := toolProps(t, file)
	props := func(id string) map[string]any { return all[id] }
	empty := props("empty")
	for _, name := range []string{"s", "i", "nb", "b", "l", "ln", "ml", "en", "ao", "oo", "ob", "ex"} {
		p := empty[name].(map[string]any)
		alts, ok := p["anyOf"].([]any)
		if !ok || !strings.Contains(p["description"].(string), `May be sent empty ("").`) {
			t.Errorf("%s: %v", name, p)
			continue
		}
		// O schema aceita "" e, em lista, [""]; recusa "x" onde o tipo não é texto.
		list := name == "l" || name == "ln"
		if !acceptsEmpty(t, p, list) || list != (len(alts) == 3) || name == "i" && acceptsEmpty(t, map[string]any{"anyOf": alts[:1]}, false) {
			t.Errorf("%s %s: %v", file, name, p)
		}
	}
	ex := empty["ex"].(map[string]any)
	if ex["deprecated"] != true || ex["examples"] == nil {
		t.Errorf("ex: anotações fora do anyOf: %v", ex)
	}
	for _, name := range []string{"s0", "i0", "b0"} {
		if p := empty[name].(map[string]any); p["anyOf"] != nil || strings.Contains(p["description"].(string), "empty") {
			t.Errorf("%s sem o campo: %v", name, p)
		}
	}
	for name, p := range props("empty-styles") {
		if p.(map[string]any)["anyOf"] != nil {
			t.Errorf("%s (critério 27): %v", name, p)
		}
	}
	for name, p := range props("other") {
		if p.(map[string]any)["anyOf"] != nil {
			t.Errorf("%s (critério 23): %v", name, p)
		}
	}
}

// SPEC-019-22 com 25: no Swagger 2.0, o parâmetro in: query com
// allowEmptyValue também aceita "" na tool.
func TestAllowEmptySchemaSwagger2(t *testing.T) {
	props := toolProps(t, "../../testdata/query-allow-swagger2.yaml")["e"]
	for _, name := range []string{"i", "b", "s", "csv", "multi", "ref", "item"} {
		p := props[name].(map[string]any)
		if p["anyOf"] == nil || !acceptsEmpty(t, p, name == "csv" || name == "multi") {
			t.Errorf("%s: %v", name, p)
		}
	}
	if p := props["i0"].(map[string]any); p["anyOf"] != nil {
		t.Errorf("i0: %v", p)
	}
}
