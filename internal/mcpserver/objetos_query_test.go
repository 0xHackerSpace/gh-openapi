package mcpserver

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
)

var objetosQuery = []string{"../../testdata/objetos-query.yaml", "../../testdata/objetos-query-30.yaml"}

// SPEC-018-01 a 08 e 06: as células da tabela "Style Examples" na 3.0 e na
// 3.1, conferindo a query crua recebida pela API; as não definidas são
// recusadas sem envio. O objeto vai como json.RawMessage, na ordem dada.
func TestObjetosQueryTabela(t *testing.T) {
	const undef = "!"
	cor, cores, rgb := `{"color":"blue"}`, `{"color":["blue","black","brown"]}`, `{"color":{"R":100,"G":200,"B":150}}`
	for _, f := range objetosQuery {
		a := novaAPI(t)
		cs, _ := conectar(t, f, a.URL, nil, nil)
		for _, c := range []struct {
			key  string
			want [3]string // escalar, lista, objeto; "" = sem operação
		}{
			{"form-e", [3]string{"color=blue", "color=blue&color=black&color=brown", "R=100&G=200&B=150"}},
			{"form-n", [3]string{"color=blue", "color=blue,black,brown", "color=R,100,G,200,B,150"}},
			// escalar em spaceDelimited e pipeDelimited: recusado, como antes
			{"space-n", [3]string{undef, "color=blue%20black%20brown", "color=R%20100%20G%20200%20B%20150"}},
			{"pipe-n", [3]string{undef, "color=blue%7Cblack%7Cbrown", "color=R%7C100%7CG%7C200%7CB%7C150"}},
			{"deep-e", [3]string{undef, undef, "color%5BR%5D=100&color%5BG%5D=200&color%5BB%5D=150"}},
			{"space-e", [3]string{"", "color=blue&color=black&color=brown", undef}},
			{"pipe-e", [3]string{"", "color=blue&color=black&color=brown", undef}},
			{"deep-n", [3]string{"", undef, undef}},
		} {
			for i, shape := range []string{"cor", "cores", "rgb"} {
				if c.want[i] == "" {
					continue
				}
				tool := strings.ReplaceAll(c.key+"-"+shape, "-", "_") + "_get"
				n := len(a.pedidos())
				text, isErr := chamar(t, cs, tool, json.RawMessage([]string{cor, cores, rgb}[i]))
				got := a.pedidos()
				if c.want[i] == undef {
					if !isErr || len(got) != n || !strings.Contains(text, "color") {
						t.Errorf("%s %s: esperava recusa sem envio: %q", f, tool, text)
					}
					continue
				}
				if isErr || len(got) != n+1 || got[n].URL != "/"+c.key+"-"+shape+"?"+c.want[i] {
					t.Errorf("%s %s: %q, quer %q", f, tool, text, c.want[i])
				}
			}
		}
	}
}

// SPEC-018-09, 12, 19, 23, 26, 29 e 37 pela tool.
func TestObjetosQueryTool(t *testing.T) {
	a := novaAPI(t)
	cs, _ := conectar(t, objetosQuery[0], a.URL, nil, nil)
	ts := tools(t, cs)
	// SPEC-018-12: o parâmetro objeto é objeto no schema da tool
	sch := schemaOf(t, ts["valid_get"])
	color, _ := sch["properties"].(map[string]any)["color"].(map[string]any)
	if ref, ok := color["$ref"].(string); ok { // o schema nomeado vai em $defs
		color, _ = sch["$defs"].(map[string]any)[strings.TrimPrefix(ref, "#/$defs/")].(map[string]any)
	}
	if color["type"] != "object" || color["additionalProperties"] != false {
		t.Errorf("schema de color: %v", color)
	}
	if p, _ := color["properties"].(map[string]any); p == nil || p["R"].(map[string]any)["type"] != "integer" {
		t.Errorf("propriedades: %v", color)
	}
	if r, _ := json.Marshal(color["required"]); string(r) != `["R"]` {
		t.Errorf("required: %s", r)
	}
	// SPEC-018-09: a operação de estilo inválido segue em tools/list
	for _, n := range []string{"bad_matrix_get", "bad_label_get", "bad_simple_get", "bad_inventado_get"} {
		if ts[n] == nil {
			t.Errorf("a tool %s sumiu", n)
		}
	}
	for _, c := range []struct{ tool, args, want string }{
		{"valid_get", `{"color":{"R":1,"G":2}}`, "/valid?R=1&G=2"},
		{"form_e_rgb_get", `{"color":null}`, "/form-e-rgb"}, // SPEC-018-26
		{"form_e_rgb_get", `{"color":{}}`, "/form-e-rgb"},   // SPEC-018-23
		{"bad_matrix_get", `{"q":"x"}`, "/bad-matrix?q=x"},
		{"deep_free_get", `{"color":{"a":{"b":1}}}`, "/deep-free?color%5Ba%5D%5Bb%5D=1"},
		{"form_n_cores_get", `{"color":["a,b","c"]}`, "/form-n-cores?color=a%2Cb,c"}, // SPEC-018-32
		{"space_n_cores_get", `{"color":["a b","c"]}`, "/space-n-cores?color=a%20b%20c"},
		{"pipe_n_cores_get", `{"color":["a|b","c"]}`, "/pipe-n-cores?color=a%7Cb%7Cc"},
		{"form_e_cores_get", `{"color":["a b","c"]}`, "/form-e-cores?color=a%20b&color=c"}, // SPEC-018-36
	} {
		n := len(a.pedidos())
		text, isErr := chamar(t, cs, c.tool, json.RawMessage(c.args))
		got := a.pedidos()
		if isErr || len(got) != n+1 || got[n].URL != c.want {
			t.Errorf("%s %s: %q, quer %q", c.tool, c.args, text, c.want)
		}
	}
	n := len(a.pedidos())
	for _, c := range []struct{ tool, args, want string }{
		{"bad_matrix_get", `{"color":"x"}`, `style "matrix" is not valid for a query parameter`},
		{"req_deep_get", `{}`, "color: required and missing"},
		{"req_form_get", `{"color":null}`, "color: required and missing"},
		{"req_form_get", `{"color":{}}`, "color: required and missing"},
		{"hdr_get", `{"h":{"R":1}}`, "h: object is not accepted as a parameter"}, // SPEC-018-37
		{"collide_get", `{"color":{"limit":1}}`, `"limit"`},
		// SPEC-018-29: a regra de 27 vale também com paginate
		{"paged_list", `{"filter":{"page":2},"paginate":true}`, `property "page" collides with the query parameter "page"`},
		{"free_get", `{"color":{"a":null}}`, `property "a" is null`},
		{"form_e_rgb_get", `{"color":[{"R":1},{"G":2}]}`, "color: the parameter takes a JSON object, not a list"},
	} {
		text, isErr := chamar(t, cs, c.tool, json.RawMessage(c.args))
		if !isErr || !strings.Contains(text, c.want) {
			t.Errorf("%s %s: %q", c.tool, c.args, text)
		}
	}
	if got := len(a.pedidos()); got != n {
		t.Errorf("recusa enviou %d", got-n)
	}
}

// SPEC-018-31: reservados no nome e no valor chegam à API como uma chave só,
// com o texto informado.
func TestObjetosQueryUmaChave(t *testing.T) {
	a := novaAPI(t)
	cs, _ := conectar(t, objetosQuery[0], a.URL, nil, nil)
	const name, val = "a=b&c#d?e/f%g+h i", "x&y=z#w+v %"
	args, _ := json.Marshal(map[string]any{"color": map[string]string{name: val}})
	if text, isErr := chamar(t, cs, "free_get", json.RawMessage(args)); isErr {
		t.Fatal(text)
	}
	got := a.pedidos()
	u, err := url.Parse(got[len(got)-1].URL)
	if err != nil {
		t.Fatal(err)
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(q) != 1 || len(q[name]) != 1 || q[name][0] != val {
		t.Errorf("query %q: %v %v", u.RawQuery, q, err)
	}
}
