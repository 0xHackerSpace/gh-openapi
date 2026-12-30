package mcpserver

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const exemplosFile = "../../testdata/exemplos.yaml"

// semPalavraExample percorre o schema da tool: nenhum mapa tem example
// (SPEC-013-14).
func semPalavraExample(t *testing.T, name string, v any) {
	t.Helper()
	switch x := v.(type) {
	case map[string]any:
		for k, y := range x {
			if k == "example" {
				t.Errorf("%s: palavra example no schema", name)
			}
			semPalavraExample(t, name, y)
		}
	case []any:
		for _, y := range x {
			semPalavraExample(t, name, y)
		}
	}
}

func exemplosDe(m any) any { return m.(map[string]any)["examples"] }

// SPEC-013-01 a 03, 07, 08, 13 a 16, 18, 22, 25.
func TestExemplosNasTools(t *testing.T) {
	cs, _ := conectar(t, exemplosFile, novaAPI(t).URL, nil, nil)
	ts := tools(t, cs)
	for name, tool := range ts {
		b, _ := json.Marshal(tool.InputSchema)
		for _, nao := range []string{"RESUMO-SECRETO", "DESCRICAO-SECRETA", "byName", "ext.invalid", "chave-de-exemplo"} {
			if strings.Contains(string(b), nao) {
				t.Errorf("%s: %s no schema", name, nao)
			}
		}
		semPalavraExample(t, name, schemaOf(t, tool))
	}
	ps := props(t, ts["receitas_get"])
	casos := map[string]any{
		"perPage":    []any{10.0},
		"filter":     []any{"name=soup&x<y", "tag=a"},
		"flag":       []any{false},
		"zero":       []any{0.0},
		"vazio":      []any{""},
		"semExemplo": nil,
		"cinco":      []any{"a", "b", "c"},
		"ext":        []any{"veiodoschema"},
		"conteudo":   []any{map[string]any{"a": 1.0}},
		"conteudo2":  []any{map[string]any{"doschema": 2.0}},
		"inv":        []any{"a\u202eb\u200bc\U000E0041d\x7f"}, // 24: exato
		"id":         []any{"irmao"},
		"idp":        []any{"doparam"},
	}
	for name, want := range casos {
		if got := exemplosDe(ps[name]); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %#v", name, got)
		}
	}
	if ps["X-Api-Key"] != nil {
		t.Error("credencial virou entrada")
	}
	for _, n := range []string{"id", "idp"} {
		if ps[n].(map[string]any)["$ref"] != "#/$defs/Id" {
			t.Errorf("%s: %v", n, ps[n])
		}
	}
	defs := schemaOf(t, ts["receitas_get"])["$defs"].(map[string]any)
	if got := exemplosDe(defs["Id"]); !reflect.DeepEqual(got, []any{"comp1", "comp2"}) {
		t.Errorf("$defs Id: %#v", got)
	}

	// Corpo: o do media type na propriedade; o do schema fica no $defs.
	s := schemaOf(t, ts["receitas_create"])
	if got := exemplosDe(s["properties"].(map[string]any)["body"]); !reflect.DeepEqual(got, []any{map[string]any{"nome": "sopa"}}) {
		t.Errorf("body: %#v", got)
	}
	defs = s["$defs"].(map[string]any)
	if got := exemplosDe(defs["Receita"]); !reflect.DeepEqual(got, []any{map[string]any{"nome": "doschema"}}) {
		t.Errorf("$defs Receita: %#v", got)
	}
	if got := exemplosDe(defs["Base"].(map[string]any)["properties"].(map[string]any)["id"]); !reflect.DeepEqual(got, []any{7.0}) {
		t.Errorf("campo id: %#v", got)
	}

	// 16: entradas de caminho e body com arquivo sem exemplo; texto mantém.
	body := props(t, ts["fotos_create"])["body"].(map[string]any)
	if body["examples"] != nil || exemplosDe(body["properties"].(map[string]any)["arquivo"]) != nil {
		t.Errorf("multipart: %v", body)
	}
	if got := exemplosDe(body["properties"].(map[string]any)["titulo"]); !reflect.DeepEqual(got, []any{"titulo-ex"}) {
		t.Errorf("titulo: %#v", got)
	}
	if got := exemplosDe(props(t, ts["bruto_update"])["body"]); got != nil {
		t.Errorf("corpo-arquivo: %#v", got)
	}
}

// SPEC-013-05, 06, 14: 3.0 (examples e example de schema, nullable com
// composição) e Swagger 2.0 (campo e definição).
func TestExemplosNasTools30ESwagger2(t *testing.T) {
	cs, _ := conectar(t, "../../testdata/exemplos-30.yaml", novaAPI(t).URL, nil, nil)
	ps := props(t, tools(t, cs)["itens_create"])
	if got := exemplosDe(ps["ambos"]); !reflect.DeepEqual(got, []any{"a", "b"}) {
		t.Errorf("ambos: %#v", got)
	}
	if got := exemplosDe(ps["so"]); !reflect.DeepEqual(got, []any{"c"}) {
		t.Errorf("so: %#v", got)
	}
	nulo := ps["body"].(map[string]any)["properties"].(map[string]any)["nulo"].(map[string]any)
	if got := exemplosDe(nulo); !reflect.DeepEqual(got, []any{map[string]any{"k": 1.0}}) || exemplosDe(nulo["anyOf"].([]any)[0]) != nil {
		t.Errorf("nullable: %v", nulo)
	}

	cs, _ = conectar(t, "../../testdata/exemplos-swagger2.yaml", novaAPI(t).URL, nil, nil)
	ts := tools(t, cs)
	pet := schemaOf(t, ts["pets_create"])["$defs"].(map[string]any)["Pet"].(map[string]any)
	if got := exemplosDe(pet); !reflect.DeepEqual(got, []any{map[string]any{"nome": "rex"}}) {
		t.Errorf("definição: %#v", got)
	}
	if got := exemplosDe(pet["properties"].(map[string]any)["nome"]); !reflect.DeepEqual(got, []any{"nome-ex"}) {
		t.Errorf("campo da definição: %#v", got)
	}
	rot := props(t, ts["tags_create"])["body"].(map[string]any)["properties"].(map[string]any)["rotulo"]
	if got := exemplosDe(rot); !reflect.DeepEqual(got, []any{"rot-ex"}) {
		t.Errorf("campo: %#v", got)
	}
}

func specTemp(t *testing.T, s string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "s.json")
	if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// SPEC-013-15, 18, 20 e decisões do Ian: tetos e $ref com irmão sobre
// componente com example.
func TestExemplosTetosNaTool(t *testing.T) {
	g, g2 := `"`+strings.Repeat("g", 1999)+`"`, `"`+strings.Repeat("h", 1998)+`"` // 2001 e 2000 caracteres em JSON
	path := specTemp(t, fmt.Sprintf(`{"openapi":"3.1.0","info":{"title":"t","version":"1"},"paths":{"/a":{"get":{"parameters":[
	 {"name":"mistos","in":"query","examples":{"a":{"value":%[1]s},"b":{"value":"p1"},"c":{"value":"p2"},"d":{"value":"p3"},"e":{"value":"p4"}},"schema":{"type":"string"}},
	 {"name":"grandes","in":"query","examples":{"a":{"value":%[1]s}},"schema":{"type":"string","example":"doschema"}},
	 {"name":"limite","in":"query","schema":{"type":"string","examples":[%[1]s,%[2]s]}},
	 {"name":"e","in":"query","schema":{"$ref":"#/components/schemas/E","example":"irmaoE"}}],
	 "responses":{"200":{"description":"ok"}}}}},
	 "components":{"schemas":{"E":{"type":"string","example":"compE"}}}}`, g, g2))
	cs, _ := conectar(t, path, novaAPI(t).URL, nil, nil)
	ts := tools(t, cs)
	ps := props(t, ts["a_get"])
	if got := exemplosDe(ps["mistos"]); !reflect.DeepEqual(got, []any{"p1", "p2", "p3"}) {
		t.Errorf("mistos: %#v", got)
	}
	if got := exemplosDe(ps["grandes"]); got != nil {
		t.Errorf("grandes (sem cair no schema): %#v", got)
	}
	if got := exemplosDe(ps["limite"]).([]any); len(got) != 1 || len(got[0].(string)) != 1998 {
		t.Errorf("limite: %d", len(got))
	}
	if got := exemplosDe(ps["e"]); !reflect.DeepEqual(got, []any{"irmaoE"}) {
		t.Errorf("irmão: %#v", got)
	}
	if got := exemplosDe(schemaOf(t, ts["a_get"])["$defs"].(map[string]any)["E"]); !reflect.DeepEqual(got, []any{"compE"}) {
		t.Errorf("$defs E: %#v", got)
	}
}

// SPEC-013-24: o exemplo invisível aparece escapado na descrição, depois
// dos textos que ela já listava; com 20 antigos, só conta como não mostrado.
func TestExemploInvisivelNaDescricao(t *testing.T) {
	a := novaAPI(t)
	var enum []string
	for i := range maxInvisible {
		enum = append(enum, fmt.Sprintf(`"v%d\u200b"`, i))
	}
	path := specTemp(t, `{"openapi":"3.1.0","info":{"title":"t","version":"1"},"paths":{
	"/a":{"get":{"parameters":[{"name":"k","in":"query","schema":{"type":"string","pattern":"^\u2066z","example":"y\u202e"}}],"responses":{"200":{"description":"ok"}}}},
	"/b":{"get":{"parameters":[{"name":"k","in":"query","schema":{"type":"string","enum":[`+strings.Join(enum, ",")+`],"example":"y\u202e"}}],"responses":{"200":{"description":"ok"}}}}}}`)
	cs, _ := conectar(t, path, a.URL, nil, nil)
	ts := tools(t, cs)
	d := ts["a_get"].Description
	i, j := strings.Index(d, `"^\u2066z"`), strings.Index(d, `"y\u202e"`)
	if i < 0 || j < i {
		t.Errorf("ordem: %q", d)
	}
	if d := ts["b_get"].Description; strings.Contains(d, `"y\u202e"`) || !strings.HasSuffix(d, "and 1 more not shown") {
		t.Errorf("teto: %q", d)
	}
	if got := exemplosDe(props(t, ts["a_get"])["k"]); !reflect.DeepEqual(got, []any{"y\u202e"}) {
		t.Errorf("valor: %#v", got)
	}
	if txt, isErr := chamar(t, cs, "a_get", map[string]any{"k": "\u2066z"}); isErr {
		t.Errorf("chamada: %s", txt)
	}
}
