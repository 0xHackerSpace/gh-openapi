package mcpserver

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/catalog"
	"github.com/getkin/kin-openapi/openapi3"
)

var discFiles = map[string]string{
	"30":   "../../testdata/discriminator-30.yaml",
	"31":   "../../testdata/discriminator-31.yaml",
	"2020": "../../testdata/discriminator-31-2020.yaml",
}

// discInputs dá o schema de entrada (JSON decodificado) de cada operação,
// pelo operationId, e a nota de invisible da tool.
func discInputs(t *testing.T, doc *openapi3.T) (map[string]map[string]any, map[string]string) {
	t.Helper()
	c, _ := catalog.Build(doc, nil)
	out, inv := map[string]map[string]any{}, map[string]string{}
	for _, e := range c.Entries {
		schema, _ := json.Marshal(buildInput(e, doc.Components.Schemas).schema)
		plain, _ := json.Marshal(build(e, doc.Components.Schemas, false).schema)
		var m map[string]any
		if err := json.Unmarshal(schema, &m); err != nil {
			t.Fatal(err)
		}
		out[e.Op.Op.OperationID], inv[e.Op.Op.OperationID] = m, invisible(plain, schema)
	}
	return out, inv
}

// semDescricao tira as chaves description, em qualquer nível.
func semDescricao(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, y := range x {
			if k != "description" {
				out[k] = semDescricao(y)
			}
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, y := range x {
			out[i] = semDescricao(y)
		}
		return out
	}
	return v
}

func defOf(t *testing.T, s map[string]any, name string) map[string]any {
	t.Helper()
	d, _ := s["$defs"].(map[string]any)[name].(map[string]any)
	if d == nil {
		t.Fatalf("sem $defs/%s: %v", name, s["$defs"])
	}
	return d
}

const notaPet = `Discriminator: property "petType"; "Cat" = Cat, "Dog" = Dog, "Lizard" = Lizard, "cat" = Cat, "dog" = Dog, "lizard" = Lizard.`

// T06, SPEC-015-19 a 23: a nota na descrição da união discriminada, na raiz
// do body, aninhada e em $defs, depois da descrição da spec; o resto do
// schema igual ao de antes (o da mesma spec sem discriminator).
func TestDiscriminatorNaTool(t *testing.T) {
	for v, f := range discFiles {
		got, inv := discInputs(t, load(t, f))
		semDisc := load(t, f)
		if err := semDisc.WalkSchemas(func(_ string, s *openapi3.SchemaRef) error {
			s.Value.Discriminator = nil
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		antes, invAntes := discInputs(t, semDisc)

		desc := func(m map[string]any) string { d, _ := m["description"].(string); return d }
		if d := desc(defOf(t, got["oneOf"], "PetOneOf")); d != "A pet. "+notaPet {
			t.Errorf("%s PetOneOf: %q", v, d)
		}
		body := got["inline"]["properties"].(map[string]any)["body"].(map[string]any)
		if d := desc(body); d != `JSON body (application/json). Inline pet. Discriminator: property "petType"; "Cat" = Cat, "Dog" = Dog.` {
			t.Errorf("%s inline: %q", v, d)
		}
		for name, want := range map[string]string{
			"Toy":          `Discriminator: property "kind"; "Ball" = Ball, "Bone" = Bone.`,
			"PetNoMapping": `Discriminator: property "petType"; "Cat" = Cat, "Dog" = Dog.`,
		} {
			if d := desc(defOf(t, got["nested"], name)); d != want {
				t.Errorf("%s %s: %q", v, name, d)
			}
		}
		// Campo de texto do multipart: o mesmo conversor, a mesma nota
		// (decidido pelo Ian em 2026-12-30).
		if d := desc(defOf(t, got["upload"], "Toy")); !strings.HasPrefix(d, `Discriminator: property "kind"`) {
			t.Errorf("%s upload Toy: %q", v, d)
		}
		for op, want := range map[string]string{
			"partial":   `Discriminator: property "petType"; "Cat" = Cat, "Dog" = Dog, "doggo" = Dog.`,
			"swap":      `Discriminator: property "petType"; "Cat" = Dog, "Dog" = Dog, "kitty" = Cat.`,
			"nullable":  `Discriminator: property "petType"; "Cat" = Cat, "Dog" = Dog.`,
			"invisible": `Discriminator: property "petType"; "Cat" = Cat, "Dog" = Dog, "ca\u200bt" = Cat, "do\u202eg" = Dog.`,
		} {
			name := map[string]string{"partial": "PetPartial", "swap": "PetSwap", "nullable": "PetNullable", "invisible": "PetInvisible"}[op]
			if d := desc(defOf(t, got[op], name)); d != want {
				t.Errorf("%s %s: %q", v, op, d)
			}
		}
		// Irmão description ao lado do $ref (3.1): sem repetir a nota.
		if v != "30" {
			d := got["nested"]["properties"].(map[string]any)["body"].(map[string]any)["properties"].(map[string]any)["described"].(map[string]any)
			if d["description"] != "Sibling text." {
				t.Errorf("%s irmão: %v", v, d)
			}
		}
		for op := range got {
			// Só a descrição muda (21); a nota de invisible é a mesma (20).
			if !reflect.DeepEqual(semDescricao(got[op]), semDescricao(antes[op])) {
				t.Errorf("%s %s: schema mudou além da descrição", v, op)
			}
			if inv[op] != invAntes[op] {
				t.Errorf("%s %s: invisible mudou:\n%q\n%q", v, op, inv[op], invAntes[op])
			}
			// Sem discriminator, base de herança e defeituosa: nada muda (22,
			// 23). O $defs pode ter outra união válida (Toy, de Dog).
			if name, ok := map[string]string{"plain": "PetPlain", "base": "Animal", "badOutside": "PetBadOutside",
				"badMissing": "PetBadMissing", "badInline": "PetBadInline", "upload": "PetBadOutside"}[op]; ok {
				if !reflect.DeepEqual(defOf(t, got[op], name), defOf(t, antes[op], name)) {
					t.Errorf("%s %s: schema mudou", v, op)
				}
			}
			if op == "base" && !reflect.DeepEqual(got[op], antes[op]) {
				t.Errorf("%s base: schema mudou", v)
			}
			b, _ := json.Marshal(got[op])
			if strings.ContainsAny(string(b), "\u200b\u202e") {
				t.Errorf("%s %s: caractere invisível cru", v, op)
			}
		}
	}
}

// T05, SPEC-015-17, 18: o resultado de erro da tool traz os problemas da
// variante e o aviso do discriminator defeituoso; nada é enviado. A
// comparação linha a linha com o call da CLI fica em
// cmd/discriminator_test.go (este pacote não importa cmd).
func TestDiscriminatorResultadoDaTool(t *testing.T) {
	for v, f := range discFiles {
		a := novaAPI(t)
		cs, c := conectar(t, f, a.URL, nil, nil)
		tool := map[string]string{}
		for _, e := range c.Entries {
			tool[e.Op.Op.OperationID] = e.Tool
		}
		for _, x := range []struct {
			op   string
			body map[string]any
			want []string
		}{
			{"anyOf", map[string]any{"petType": "dog", "bark": "woofwoof", "name": "toolongname"}, []string{"  - body/bark: ", ` ("petType": "dog" indicates Dog)`}},
			{"nested", map[string]any{"pets": []any{map[string]any{"bark": "x"}}}, []string{`  - body/pets/0: discriminator property "petType" is missing; recognized values: "Cat", "Dog", "Lizard", "cat", "dog", "lizard"`}},
			{"badOutside", map[string]any{"petType": "Cat", "name": "toolongname", "bark": "woofwoof"}, []string{
				`warning: discriminator "petType" ignored: mapping "liz" points to "#/components/schemas/Lizard", which is not one of the variants`}},
		} {
			text, isErr := chamar(t, cs, tool[x.op], map[string]any{"body": x.body})
			if !isErr || !strings.Contains(text, "nothing was sent") {
				t.Errorf("%s %s: %q", v, x.op, text)
			}
			for _, w := range x.want {
				if !strings.Contains(text, w) {
					t.Errorf("%s %s: sem %q em\n%s", v, x.op, w, text)
				}
			}
			if strings.Contains(text, "name: ") && x.op == "anyOf" {
				t.Errorf("%s: problema de outra variante:\n%s", v, text)
			}
		}
		if n := len(a.pedidos()); n != 0 {
			t.Errorf("%s: %d pedidos", v, n)
		}
	}
}
