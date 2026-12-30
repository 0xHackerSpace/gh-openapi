package spec

import (
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// T02, SPEC-015-01 a 04, 12, 17, 22, 23: valores reconhecidos, precedência
// do mapping, defeitos e escapes, em 3.0 e 3.1.
func TestDiscriminated(t *testing.T) {
	for _, f := range []string{"../../testdata/discriminator-30.yaml", "../../testdata/discriminator-31.yaml"} {
		doc, err := Load(f)
		if err != nil {
			t.Fatal(err)
		}
		comps := doc.Components.Schemas
		for _, c := range []struct {
			name, prop, want, why string
		}{
			// $ref e nome no mapping (01).
			{"PetOneOf", "petType", "Cat=Cat Dog=Dog Lizard=Lizard cat=Cat dog=Dog lizard=Lizard", ""},
			// Sem mapping (02) e mapping parcial (03).
			{"PetNoMapping", "petType", "Cat=Cat Dog=Dog", ""},
			{"PetPartial", "petType", "Cat=Cat Dog=Dog doggo=Dog", ""},
			// Nome que é chave de outro destino: vale o mapping (04).
			{"PetSwap", "petType", "Cat=Dog Dog=Dog kitty=Cat", ""},
			// Variante só null fora dos valores.
			{"PetNullable", "petType", "Cat=Cat Dog=Dog", ""},
			// Escapes (12).
			{"PetInvisible", "petType", `Cat=Cat Dog=Dog "ca\u200bt"=Cat "do\u202eg"=Dog`, ""},
			// Defeitos (17).
			{"PetBadOutside", "", "", `mapping "liz" points to "#/components/schemas/Lizard", which is not one of the variants`},
			{"PetBadMissing", "", "", `mapping "ghost" points to "#/components/schemas/Nope", which does not exist`},
			{"PetBadInline", "", "", "a variant is not a reference to #/components/schemas"},
			// Sem discriminator (22) e base de herança (23).
			{"PetPlain", "", "", ""},
			{"Animal", "", "", ""},
			{"Bird", "", "", ""},
		} {
			u, why := Discriminated(comps[c.name].Value, comps)
			if why != c.why {
				t.Errorf("%s %s: motivo %q, quer %q", f, c.name, why, c.why)
			}
			if c.want == "" {
				if u != nil {
					t.Errorf("%s %s: união %v", f, c.name, u)
				}
				continue
			}
			if u == nil {
				t.Fatalf("%s %s: sem união (%s)", f, c.name, why)
			}
			var got []string
			for _, v := range u.Values() {
				x, _ := u.Variant(v)
				k := v
				if strings.ContainsAny(v, "\u200b\u202e") {
					k = Quote(v)
				}
				got = append(got, k+"="+x.Name)
				if x.Schema == nil || x.Schema.Value != comps[x.Name].Value {
					t.Errorf("%s %s: schema de %q", f, c.name, v)
				}
			}
			if s := strings.Join(got, " "); u.Property != c.prop || s != c.want {
				t.Errorf("%s %s: %s %s, quer %s %s", f, c.name, u.Property, s, c.prop, c.want)
			}
		}
	}
}

// T02: propertyName vazio, destino com outra forma e destino como nome.
func TestDiscriminatedDefeitos(t *testing.T) {
	cat := &openapi3.SchemaRef{Ref: "#/components/schemas/Cat", Value: &openapi3.Schema{}}
	comps := openapi3.Schemas{"Cat": cat}
	for _, c := range []struct {
		d   openapi3.Discriminator
		why string
	}{
		{openapi3.Discriminator{}, "propertyName is empty"},
		{openapi3.Discriminator{PropertyName: "t", Mapping: map[string]openapi3.MappingRef{"x": {Ref: "other.yaml#/Cat"}}},
			`mapping "x" points to "other.yaml#/Cat", which is not in #/components/schemas`},
		{openapi3.Discriminator{PropertyName: "t", Mapping: map[string]openapi3.MappingRef{"x": {Ref: "Nope"}}},
			`mapping "x" points to "Nope", which does not exist`},
		{openapi3.Discriminator{PropertyName: "t", Mapping: map[string]openapi3.MappingRef{"x": {Ref: "Cat"}}}, ""},
	} {
		d := c.d
		u, why := Discriminated(&openapi3.Schema{OneOf: openapi3.SchemaRefs{cat}, Discriminator: &d}, comps)
		if why != c.why || (why == "") != (u != nil) {
			t.Errorf("%+v: %v %q", c.d, u, why)
		}
	}
}

// Quote nunca deixa controle ou formato cru (SPEC-015-12, 20).
func TestQuote(t *testing.T) {
	for in, want := range map[string]string{
		"a\u200bb":     `"a\u200bb"`,
		"x\u202e\x1b":  `"x\u202e\u001b"`,
		`a"b\c`:        `"a\"b\\c"`,
		"ção<&>":       `"ção<&>"`,
		"\U000E0041\n": `"\udb40\udc41\n"`,
	} {
		if got := Quote(in); got != want {
			t.Errorf("Quote(%q) = %s, quer %s", in, got, want)
		}
	}
}
