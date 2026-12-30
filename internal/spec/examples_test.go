package spec

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

func carregaExemplos(t *testing.T, name string) *openapi3.T {
	t.Helper()
	doc, err := Load(filepath.Join("..", "..", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func valores(ex Examples) []any {
	var out []any
	for _, e := range ex.Values {
		out = append(out, e.Value)
	}
	return out
}

func param(doc *openapi3.T, path, name string) *openapi3.Parameter {
	for _, p := range doc.Paths.Find(path).Get.Parameters {
		if p.Value.Name == name {
			return p.Value
		}
	}
	return nil
}

// SPEC-013-01 a 05, 07, 08: níveis, valores vazios, ordem e ausência.
func TestEscolhaDosExemplos(t *testing.T) {
	doc := carregaExemplos(t, "exemplos.yaml")
	comps := doc.Components.Schemas
	casos := []struct {
		name   string
		want   []any
		schema bool
	}{
		{"perPage", []any{10.0}, false},                             // 01: parâmetro sobre schema
		{"filter", []any{"name=soup&x<y", "tag=a"}, false},          // 02, 08: examples sobre example, por nome
		{"flag", []any{false}, false},                               // 07
		{"zero", []any{0.0}, true},                                  // 07
		{"vazio", []any{""}, true},                                  // 07
		{"semExemplo", nil, true},                                   // 07: nada de default nem enum
		{"cinco", []any{"a", "b", "c", "d", "e"}, false},            // lista completa: o teto é de quem mostra
		{"ext", []any{"veiodoschema"}, true},                        // 22: externo não conta no nível
		{"conteudo", []any{map[string]any{"a": 1.0}}, false},        // 03: media type do content
		{"conteudo2", []any{map[string]any{"doschema": 2.0}}, true}, // 03: schema do content
		{"id", []any{"irmao"}, true},                                // 15 e decisão: ao lado do $ref vale
		{"idp", []any{"doparam"}, false},
	}
	for _, c := range casos {
		for range 2 { // 08: igual em toda execução
			ex := ParamExamples(param(doc, "/receitas", c.name), comps)
			if !reflect.DeepEqual(valores(ex), c.want) || ex.Schema != c.schema {
				t.Errorf("%s: %#v schema=%v", c.name, valores(ex), ex.Schema)
			}
		}
	}
	ex := ParamExamples(param(doc, "/receitas", "filter"), comps)
	if ex.Values[0].Name != "byName" || ex.Values[1].Name != "byTag" {
		t.Errorf("nomes: %+v", ex.Values)
	}
	ex = ParamExamples(param(doc, "/receitas", "ext"), comps)
	if len(ex.External) != 4 || ex.External[0].Name != "a" || ex.External[0].URL != "https://usr:pw@ext.invalid/a.json?token=t#frag" {
		t.Errorf("externos: %+v", ex.External)
	}
	mt := doc.Paths.Find("/receitas").Post.RequestBody.Value.Content["application/json"]
	ex = MediaExamples(mt, comps)
	if !reflect.DeepEqual(valores(ex), []any{map[string]any{"nome": "sopa"}}) || len(ex.External) != 1 || ex.Schema {
		t.Errorf("corpo: %+v", ex)
	}
	// Sem exemplo do media type, o do schema (componente).
	mt.Examples = nil
	if got := valores(MediaExamples(mt, comps)); !reflect.DeepEqual(got, []any{map[string]any{"nome": "doschema"}}) {
		t.Errorf("corpo pelo schema: %#v", got)
	}

	d30 := carregaExemplos(t, "exemplos-30.yaml") // 05: 3.0 com examples de schema
	for name, want := range map[string][]any{"ambos": {"a", "b"}, "so": {"c"}} {
		var p *openapi3.Parameter
		for _, q := range d30.Paths.Find("/itens").Post.Parameters {
			if q.Value.Name == name {
				p = q.Value
			}
		}
		if got := valores(ParamExamples(p, nil)); !reflect.DeepEqual(got, want) {
			t.Errorf("3.0 %s: %#v", name, got)
		}
	}
}

// SPEC-013-04 e decisão do Ian: example ao lado do $ref vale sobre o
// examples do componente; irmão igual ao componente não se repete.
func TestExemploAoLadoDoRef(t *testing.T) {
	comp := &openapi3.Schema{Examples: []any{"c1", "c2"}}
	comps := openapi3.Schemas{"C": {Value: comp}}
	copia := &openapi3.Schema{Examples: []any{"c1", "c2"}, Example: "irmao"}
	if got := SchemaExamples(&openapi3.SchemaRef{Ref: "#/components/schemas/C", Value: copia}, comps); !reflect.DeepEqual(got, []any{"irmao"}) {
		t.Errorf("irmão: %#v", got)
	}
	if got := SchemaExamples(&openapi3.SchemaRef{Ref: "#/components/schemas/C", Value: comp}, comps); !reflect.DeepEqual(got, []any{"c1", "c2"}) {
		t.Errorf("sem irmão: %#v", got)
	}
	if got := SiblingExamples(&openapi3.Schema{Example: "x"}, &openapi3.Schema{Example: "x"}); got != nil {
		t.Errorf("irmão igual: %#v", got)
	}
	if got := SchemaValues(&openapi3.Schema{Examples: []any{"lista"}, Example: "so"}); !reflect.DeepEqual(got, []any{"lista"}) {
		t.Errorf("examples e example: %#v", got)
	}
	if got := SchemaValues(&openapi3.Schema{Example: "so"}); !reflect.DeepEqual(got, []any{"so"}) {
		t.Errorf("só example: %#v", got)
	}
}

// Valor que não vira JSON é descartado; HTML não é escapado; data e inteiro
// grande de YAML (o inteiro passa por float64: limite conhecido).
func TestValoresDosExemplos(t *testing.T) {
	if got := SchemaValues(&openapi3.Schema{Examples: []any{math.NaN(), "ok"}}); !reflect.DeepEqual(got, []any{"ok"}) {
		t.Errorf("NaN: %#v", got)
	}
	if got := ExampleJSON(map[string]any{"f": "a&b<c>"}); got != `{"f":"a&b<c>"}` {
		t.Errorf("JSON: %s", got)
	}
	y := `openapi: 3.1.0
info: {title: t, version: "1"}
paths:
  /a:
    get:
      parameters:
        - {name: d, in: query, schema: {type: string, example: 2024-01-31}}
        - {name: n, in: query, schema: {type: integer, example: 9007199254740993}}
      responses: {"200": {description: ok}}
`
	p := filepath.Join(t.TempDir(), "s.yaml")
	if err := os.WriteFile(p, []byte(y), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	ps := doc.Paths.Find("/a").Get.Parameters
	if got := ExampleJSON(SchemaValues(ps[0].Value.Schema.Value)[0]); got != `"2024-01-31"` {
		t.Errorf("data: %s", got)
	}
	// 2^53+1 sai como 2^53: o valor passa por float64 na carga.
	if got := ExampleJSON(SchemaValues(ps[1].Value.Schema.Value)[0]); got != "9007199254740992" {
		t.Errorf("inteiro grande: %s", got)
	}
}

// SPEC-013-08: parâmetro com duas entradas em content escolhe sempre a
// primeira por nome.
func TestContentComDuasEntradas(t *testing.T) {
	p := &openapi3.Parameter{Name: "q", In: "query", Content: openapi3.Content{
		"text/plain":       {Example: "texto"},
		"application/json": {Example: "json"},
	}}
	for range 50 {
		if got := valores(ParamExamples(p, nil)); !reflect.DeepEqual(got, []any{"json"}) {
			t.Fatalf("%#v", got)
		}
	}
}

func TestEscape(t *testing.T) {
	if got := Escape("a\u202eb\u200bc\U000E0041d\x7fé\n"); got != `a\u202eb\u200bc\udb40\udc41d\u007fé\u000a` {
		t.Errorf("%s", got)
	}
}
