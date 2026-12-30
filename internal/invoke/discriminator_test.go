package invoke

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
)

// A mesma API em 3.0, em 3.1 que cai no validador embutido e em 3.1 com
// const nas variantes (validador 2020-12) (SPEC-015).
var discFiles = map[string]string{
	"30":   "../../testdata/discriminator-30.yaml",
	"31":   "../../testdata/discriminator-31.yaml",
	"2020": "../../testdata/discriminator-31-2020.yaml",
}

func discDocs(t *testing.T) map[string]*openapi3.T {
	t.Helper()
	out := map[string]*openapi3.T{}
	for v, f := range discFiles {
		doc, err := spec.Load(f)
		if err != nil {
			t.Fatal(v, err)
		}
		out[v] = doc
	}
	return out
}

// discCall prepara a chamada e devolve o texto do erro ("" = aceita) e os
// avisos, de Warnings(req) ou de ValidationError.Warnings.
func discCall(t *testing.T, doc *openapi3.T, id, body string) (string, []string) {
	t.Helper()
	o, err := spec.Find(doc, id)
	if err != nil {
		t.Fatal(err)
	}
	req, _, err := Prepare(doc, o, "http://x/", Input{Body: []byte(body)})
	if err == nil {
		return "", Warnings(req)
	}
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("%s %s: %v", id, body, err)
	}
	return err.Error(), ve.Warnings
}

// discAntes é o resultado de cada corpo antes da SPEC-015, fixado pela T01
// com o código de antes. err "" = aceito. same: o texto do erro não muda
// (sem discriminator, base de herança, valor não objeto, discriminator
// defeituoso, união fora de escopo); os demais ganham a variante (T04).
var discAntes = []struct {
	ver, id, body, err string
	same               bool
}{
	{"30", "plain", `{"petType":"Cat","name":"toolongname"}`, "the request does not match the spec\n  - name (body): maximum string length is 5\n  - bark (body): property \"bark\" is missing", true},
	{"30", "base", `{"petType":"x","wings":5}`, "the request does not match the spec\n  - wings (body): number must be at most 2", true},
	{"30", "oneOf", `null`, "the request does not match the spec\n  - body (body): Value is not nullable\n  - body (body): Value is not nullable\n  - body (body): Value is not nullable", true},
	{"30", "oneOf", `3`, "the request does not match the spec\n  - body (body): value must be an object\n  - body (body): value must be an object\n  - body (body): value must be an object", true},
	{"30", "oneOf", `[1]`, "the request does not match the spec\n  - body (body): value must be an object\n  - body (body): value must be an object\n  - body (body): value must be an object", true},
	{"30", "badOutside", `{"petType":"liz"}`, "", true},
	{"30", "badMissing", `{"petType":"ghost"}`, "", true},
	{"30", "badMissing", `{"petType":"Cat","name":"x"}`, "the request does not match the spec\n  - body (body): discriminator property \"petType\" has invalid value", true},
	{"30", "badInline", `{"petType":"Cat","name":"toolongname","wings":"x"}`, "the request does not match the spec\n  - name (body): maximum string length is 5\n  - wings (body): value must be an integer", true},
	{"30", "hidden", `{"extra":{"a":{"petType":"liz"}},"plain":{"petType":"Cat","name":"toolongname","wings":"x"},"wrapped":{"petType":"dog","bark":"woofwoof"}}`, "the request does not match the spec\n  - plain/name (body): maximum string length is 5\n  - plain/wings (body): value must be an integer\n  - plain (body): value must be a string\n  - wrapped/bark (body): maximum string length is 3\n  - wrapped (body): value must be a string", true},
	{"30", "nested", `{"pet":null}`, "the request does not match the spec\n  - pet (body): Value is not nullable\n  - pet (body): Value is not nullable\n  - pet (body): Value is not nullable", true},
	{"30", "oneOf", `{"petType":"dog","bark":"wo"}`, "", true},
	{"30", "oneOf", `{"petType":"dog","name":"x"}`, "the request does not match the spec\n  - bark (body): property \"bark\" is missing", false},
	{"30", "oneOf", `{"petType":"dog","bark":"woofwoof","name":"toolongname"}`, "the request does not match the spec\n  - bark (body): maximum string length is 3", false},
	{"30", "anyOf", `{"petType":"dog","bark":"woofwoof","name":"toolongname"}`, "the request does not match the spec\n  - body (body): doesn't match any schema from \"anyOf\"", false},
	{"30", "oneOf", `{"bark":"wo"}`, "the request does not match the spec\n  - body (body): input does not contain the discriminator property \"petType\"", false},
	{"30", "oneOf", `{"petType":3}`, "the request does not match the spec\n  - body (body): value of discriminator property \"petType\" is not a string", false},
	{"30", "oneOf", `{"petType":"x"}`, "the request does not match the spec\n  - body (body): discriminator property \"petType\" has invalid value", false},
	{"30", "oneOf", `{"petType":"dog","bark":"wo","name":"x"}`, "", true},
	{"30", "oneOf", `{"petType":"lizard","scales":"a"}`, "", true},
	{"30", "partial", `{"petType":"Cat","name":"x"}`, "the request does not match the spec\n  - body (body): discriminator property \"petType\" has invalid value", false},
	{"30", "swap", `{"petType":"Cat","bark":"woofwoof"}`, "the request does not match the spec\n  - bark (body): maximum string length is 3", false},
	{"30", "nullable", `{"petType":"Dog","bark":"woofwoof"}`, "the request does not match the spec\n  - name (body): property \"name\" is missing\n  - bark (body): maximum string length is 3\n  - body (body): value is not one of the allowed values [null]", false},
	{"30", "pattern", `{"petType":"Gecko","scales":"xxxxxx"}`, "the request does not match the spec\n  - name (body): property \"name\" is missing\n  - scales (body): maximum string length is 4", false},
	{"30", "nested", `{"pet":{"petType":"dog","bark":"wo","toy":{"kind":"Ball","size":99}},"pets":[{"petType":"cat","name":"a"},{"bark":"x"}],"note":"long"}`, "the request does not match the spec\n  - note (body): maximum string length is 3\n  - pet/toy/size (body): number must be at most 10\n  - pet/toy/length (body): property \"length\" is missing\n  - pets/1 (body): input does not contain the discriminator property \"petType\"", false},
	{"30", "allOf", `{"petType":"dog","bark":"woofwoof","tag":"long"}`, "the request does not match the spec\n  - bark (body): maximum string length is 3\n  - tag (body): maximum string length is 3", false},
	{"30", "inline", `{"petType":"Dog","bark":"woofwoof"}`, "the request does not match the spec\n  - name (body): property \"name\" is missing\n  - bark (body): maximum string length is 3", false},
	{"31", "plain", `{"petType":"Cat","name":"toolongname"}`, "the request does not match the spec\n  - name (body): maximum string length is 5\n  - bark (body): property \"bark\" is missing", true},
	{"31", "base", `{"petType":"x","wings":5}`, "the request does not match the spec\n  - wings (body): number must be at most 2", true},
	{"31", "oneOf", `null`, "the request does not match the spec\n  - body (body): Value is not nullable\n  - body (body): Value is not nullable\n  - body (body): Value is not nullable", true},
	{"31", "oneOf", `3`, "the request does not match the spec\n  - body (body): value must be an object\n  - body (body): value must be an object\n  - body (body): value must be an object", true},
	{"31", "oneOf", `[1]`, "the request does not match the spec\n  - body (body): value must be an object\n  - body (body): value must be an object\n  - body (body): value must be an object", true},
	{"31", "badOutside", `{"petType":"liz"}`, "", true},
	{"31", "badMissing", `{"petType":"ghost"}`, "", true},
	{"31", "badMissing", `{"petType":"Cat","name":"x"}`, "the request does not match the spec\n  - body (body): discriminator property \"petType\" has invalid value", true},
	{"31", "badInline", `{"petType":"Cat","name":"toolongname","wings":"x"}`, "the request does not match the spec\n  - name (body): maximum string length is 5\n  - wings (body): value must be an integer", true},
	{"31", "hidden", `{"extra":{"a":{"petType":"liz"}},"plain":{"petType":"Cat","name":"toolongname","wings":"x"},"wrapped":{"petType":"dog","bark":"woofwoof"}}`, "the request does not match the spec\n  - plain/name (body): maximum string length is 5\n  - plain/wings (body): value must be an integer\n  - plain (body): value must be a string\n  - wrapped/bark (body): maximum string length is 3\n  - wrapped (body): value must be a string", true},
	{"31", "nested", `{"pet":null}`, "the request does not match the spec\n  - pet (body): Value is not nullable\n  - pet (body): Value is not nullable\n  - pet (body): Value is not nullable", true},
	{"31", "oneOf", `{"petType":"dog","bark":"wo"}`, "", true},
	{"31", "oneOf", `{"petType":"dog","name":"x"}`, "the request does not match the spec\n  - bark (body): property \"bark\" is missing", false},
	{"31", "oneOf", `{"petType":"dog","bark":"woofwoof","name":"toolongname"}`, "the request does not match the spec\n  - bark (body): maximum string length is 3", false},
	{"31", "anyOf", `{"petType":"dog","bark":"woofwoof","name":"toolongname"}`, "the request does not match the spec\n  - body (body): doesn't match any schema from \"anyOf\"", false},
	{"31", "oneOf", `{"bark":"wo"}`, "the request does not match the spec\n  - body (body): input does not contain the discriminator property \"petType\"", false},
	{"31", "oneOf", `{"petType":3}`, "the request does not match the spec\n  - body (body): value of discriminator property \"petType\" is not a string", false},
	{"31", "oneOf", `{"petType":"x"}`, "the request does not match the spec\n  - body (body): discriminator property \"petType\" has invalid value", false},
	{"31", "oneOf", `{"petType":"dog","bark":"wo","name":"x"}`, "", true},
	{"31", "oneOf", `{"petType":"lizard","scales":"a"}`, "", true},
	{"31", "partial", `{"petType":"Cat","name":"x"}`, "the request does not match the spec\n  - body (body): discriminator property \"petType\" has invalid value", false},
	{"31", "swap", `{"petType":"Cat","bark":"woofwoof"}`, "the request does not match the spec\n  - bark (body): maximum string length is 3", false},
	{"31", "nullable", `{"petType":"Dog","bark":"woofwoof"}`, "the request does not match the spec\n  - name (body): property \"name\" is missing\n  - bark (body): maximum string length is 3\n  - body (body): value must be a null", false},
	{"31", "pattern", `{"petType":"Gecko","scales":"xxxxxx"}`, "the request does not match the spec\n  - name (body): property \"name\" is missing\n  - scales (body): maximum string length is 4", false},
	{"31", "nested", `{"pet":{"petType":"dog","bark":"wo","toy":{"kind":"Ball","size":99}},"pets":[{"petType":"cat","name":"a"},{"bark":"x"}],"note":"long"}`, "the request does not match the spec\n  - note (body): maximum string length is 3\n  - pet/toy/size (body): number must be at most 10\n  - pet/toy/length (body): property \"length\" is missing\n  - pets/1 (body): input does not contain the discriminator property \"petType\"", false},
	{"31", "allOf", `{"petType":"dog","bark":"woofwoof","tag":"long"}`, "the request does not match the spec\n  - bark (body): maximum string length is 3\n  - tag (body): maximum string length is 3", false},
	{"31", "inline", `{"petType":"Dog","bark":"woofwoof"}`, "the request does not match the spec\n  - name (body): property \"name\" is missing\n  - bark (body): maximum string length is 3", false},
	{"2020", "plain", `{"petType":"Cat","name":"toolongname"}`, "the request does not match the spec\n  - bark (body): missing property 'bark'\n  - name (body): maxLength: got 11, want 5", true},
	{"2020", "base", `{"petType":"x","wings":5}`, "the request does not match the spec\n  - wings (body): maximum: got 5, want 2", true},
	{"2020", "oneOf", `null`, "the request does not match the spec\n  - body (body): got null, want object\n  - body (body): got null, want object\n  - body (body): got null, want object", true},
	{"2020", "oneOf", `3`, "the request does not match the spec\n  - body (body): got number, want object\n  - body (body): got number, want object\n  - body (body): got number, want object", true},
	{"2020", "oneOf", `[1]`, "the request does not match the spec\n  - body (body): got array, want object\n  - body (body): got array, want object\n  - body (body): got array, want object", true},
	{"2020", "badOutside", `{"petType":"liz"}`, "the request does not match the spec\n  - bark (body): missing property 'bark'\n  - name (body): missing property 'name'", true},
	{"2020", "badMissing", `{"petType":"ghost"}`, "the request does not match the spec\n  - bark (body): missing property 'bark'\n  - name (body): missing property 'name'", true},
	{"2020", "badMissing", `{"petType":"Cat","name":"x"}`, "", true},
	{"2020", "badInline", `{"petType":"Cat","name":"toolongname","wings":"x"}`, "the request does not match the spec\n  - name (body): maxLength: got 11, want 5\n  - wings (body): got string, want integer", true},
	{"2020", "hidden", `{"extra":{"a":{"petType":"liz"}},"plain":{"petType":"Cat","name":"toolongname","wings":"x"},"wrapped":{"petType":"dog","bark":"woofwoof"}}`, "the request does not match the spec\n  - extra/a (body): missing property 'bark'\n  - extra/a (body): missing property 'name'\n  - plain/name (body): maxLength: got 11, want 5\n  - plain/wings (body): got string, want integer\n  - plain (body): got object, want string\n  - wrapped (body): missing properties 'id', 'scales'\n  - wrapped (body): missing property 'name'\n  - wrapped/bark (body): maxLength: got 8, want 3\n  - wrapped (body): got object, want string", true},
	{"2020", "nested", `{"pet":null}`, "the request does not match the spec\n  - pet (body): got null, want object\n  - pet (body): got null, want object\n  - pet (body): got null, want object", true},
	{"2020", "oneOf", `{"petType":"dog","bark":"wo"}`, "", true},
	{"2020", "oneOf", `{"petType":"dog","name":"x"}`, "", true},
	{"2020", "oneOf", `{"petType":"dog","bark":"woofwoof","name":"toolongname"}`, "the request does not match the spec\n  - scales (body): missing property 'scales'\n  - bark (body): maxLength: got 8, want 3\n  - name (body): maxLength: got 11, want 5", false},
	{"2020", "anyOf", `{"petType":"dog","bark":"woofwoof","name":"toolongname"}`, "the request does not match the spec\n  - scales (body): missing property 'scales'\n  - bark (body): maxLength: got 8, want 3\n  - name (body): maxLength: got 11, want 5", false},
	{"2020", "oneOf", `{"bark":"wo"}`, "the request does not match the spec\n  - petType (body): missing property 'petType'\n  - scales (body): missing property 'scales'\n  - petType (body): missing property 'petType'\n  - name (body): missing property 'name'\n  - petType (body): missing property 'petType'", false},
	{"2020", "oneOf", `{"petType":3}`, "the request does not match the spec\n  - scales (body): missing property 'scales'\n  - petType (body): got number, want string\n  - bark (body): missing property 'bark'\n  - petType (body): got number, want string\n  - name (body): missing property 'name'\n  - petType (body): got number, want string", false},
	{"2020", "oneOf", `{"petType":"x"}`, "the request does not match the spec\n  - scales (body): missing property 'scales'\n  - bark (body): missing property 'bark'\n  - name (body): missing property 'name'", false},
	{"2020", "oneOf", `{"petType":"dog","bark":"wo","name":"x"}`, "the request does not match the spec\n  - body (body): 'oneOf' failed, subschemas 0, 1 matched", false},
	{"2020", "oneOf", `{"petType":"lizard","scales":"a"}`, "the request does not match the spec\n  - bark (body): missing property 'bark'\n  - name (body): missing property 'name'", false},
	{"2020", "partial", `{"petType":"Cat","name":"x"}`, "", true},
	{"2020", "swap", `{"petType":"Cat","bark":"woofwoof"}`, "the request does not match the spec\n  - name (body): missing property 'name'\n  - bark (body): maxLength: got 8, want 3", false},
	{"2020", "nullable", `{"petType":"Dog","bark":"woofwoof"}`, "the request does not match the spec\n  - body (body): got object, want null\n  - name (body): missing property 'name'\n  - bark (body): maxLength: got 8, want 3", false},
	{"2020", "pattern", `{"petType":"Gecko","scales":"xxxxxx"}`, "the request does not match the spec\n  - name (body): property \"name\" is missing\n  - scales (body): maximum string length is 4", false},
	{"2020", "nested", `{"pet":{"petType":"dog","bark":"wo","toy":{"kind":"Ball","size":99}},"pets":[{"petType":"cat","name":"a"},{"bark":"x"}],"note":"long"}`, "the request does not match the spec\n  - note (body): maxLength: got 4, want 3\n  - pet (body): missing properties 'id', 'scales'\n  - pet (body): missing property 'name'\n  - pet/toy (body): missing property 'length'\n  - pet/toy/size (body): maximum: got 99, want 10\n  - pets/1 (body): missing properties 'petType', 'id', 'scales'\n  - pets/1 (body): missing properties 'petType', 'name'\n  - pets/1 (body): missing property 'petType'", false},
	{"2020", "allOf", `{"petType":"dog","bark":"woofwoof","tag":"long"}`, "the request does not match the spec\n  - scales (body): missing property 'scales'\n  - name (body): missing property 'name'\n  - bark (body): maxLength: got 8, want 3\n  - tag (body): maxLength: got 4, want 3", false},
	{"2020", "inline", `{"petType":"Dog","bark":"woofwoof"}`, "the request does not match the spec\n  - name (body): missing property 'name'\n  - bark (body): maxLength: got 8, want 3", false},
}

// T01, SPEC-015-05, 08, 17, 22, 23: o aceitar ou recusar é o de antes em
// toda versão, e o texto dos casos fora da reescrita também.
func TestDiscriminatorComoAntes(t *testing.T) {
	docs := discDocs(t)
	for _, c := range discAntes {
		got, _ := discCall(t, docs[c.ver], c.id, c.body)
		if (got == "") != (c.err == "") {
			t.Errorf("%s %s %s: aceito=%v, antes aceito=%v\n%s", c.ver, c.id, c.body, got == "", c.err == "", got)
			continue
		}
		if c.same && got != c.err {
			t.Errorf("%s %s %s: texto mudou\n got: %q\nwant: %q", c.ver, c.id, c.body, got, c.err)
		}
	}
}

// discKeys resume os problemas da chamada recusada: o campo e, quando há,
// os sufixos da variante indicada, ou o motivo inteiro quando ele é da
// extensão (valores reconhecidos). Os textos das regras são de cada
// validador e não entram (SPEC-015-15).
func discKeys(t *testing.T, doc *openapi3.T, id, body string) []string {
	t.Helper()
	o, err := spec.Find(doc, id)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = Prepare(doc, o, "http://x/", Input{Body: []byte(body)})
	var ve *ValidationError
	if !errors.As(err, &ve) {
		return nil
	}
	var out []string
	for _, p := range ve.Problems {
		k := p.Name
		if strings.HasPrefix(p.Reason, "discriminator property ") && strings.Contains(p.Reason, "recognized values") {
			k += ": " + p.Reason
		}
		for _, s := range indicatesRe.FindAllString(p.Reason, -1) {
			k += s
		}
		out = append(out, k)
	}
	return out
}

var indicatesRe = regexp.MustCompile(` \("(?:[^"\\]|\\.)*": "(?:[^"\\]|\\.)*" indicates [^)]*\)`)

const allValues = `; recognized values: "Cat", "Dog", "Lizard", "cat", "dog", "lizard"`

// T04, SPEC-015-01 a 04, 07, 09 a 16: a mesma variante e os mesmos campos
// nas três versões, na raiz, numa propriedade, num item, numa parte de
// allOf e dentro da variante indicada de outra união.
func TestDiscriminatorVariante(t *testing.T) {
	docs := discDocs(t)
	for _, c := range []struct {
		id, body string
		want     []string
	}{
		// Destino como nome (01) e o mesmo corpo em oneOf e anyOf (07, 09).
		{"oneOf", `{"petType":"dog","bark":"woofwoof","name":"toolongname"}`, []string{`bark ("petType": "dog" indicates Dog)`}},
		{"anyOf", `{"petType":"dog","bark":"woofwoof","name":"toolongname"}`, []string{`bark ("petType": "dog" indicates Dog)`}},
		// Destino como $ref (01), num item de lista (13, 14).
		{"nested", `{"pets":[{"petType":"dog","bark":"wo"},{"petType":"cat","name":"toolongname","bark":"woofwoof"}]}`, []string{`pets/1/name ("petType": "cat" indicates Cat)`}},
		// Sem mapping (02), mapping parcial com o nome (03) e nome que é chave
		// de outro destino (04).
		{"inline", `{"petType":"Dog","bark":"woofwoof","name":"toolongname"}`, []string{`bark ("petType": "Dog" indicates Dog)`}},
		{"partial", `{"petType":"Dog","bark":"woofwoof"}`, []string{`bark ("petType": "Dog" indicates Dog)`}},
		{"swap", `{"petType":"Cat","bark":"woofwoof","name":"toolongname"}`, []string{`bark ("petType": "Cat" indicates Dog)`}},
		{"nullable", `{"petType":"Dog","bark":"woofwoof"}`, []string{`bark ("petType": "Dog" indicates Dog)`}},
		// Ausente, não string e não reconhecido (10, 11, 12).
		{"oneOf", `{"bark":"wo"}`, []string{`: discriminator property "petType" is missing` + allValues}},
		{"oneOf", `{"petType":3}`, []string{`: discriminator property "petType" is not a string` + allValues}},
		{"anyOf", `{"petType":"x"}`, []string{`: discriminator property "petType" has the unrecognized value "x"` + allValues}},
		{"invisible", `{"petType":"z` + "\u202e" + `z"}`, []string{`: discriminator property "petType" has the unrecognized value "z\u202ez"; recognized values: "Cat", "Dog", "ca\u200bt", "do\u202eg"`}},
		{"invisible", `{"petType":"ca` + "\u200b" + `t","name":"toolongname"}`, []string{`name ("petType": "ca\u200bt" indicates Cat)`}},
		// Propriedade, item, união dentro da variante e allOf com a outra
		// parte também falhando (13, 14).
		{"nested", `{"pet":{"petType":"dog","bark":"wo","toy":{"kind":"Ball","size":99}},"pets":[{"petType":"cat","name":"a"},{"bark":"x"}],"note":"long"}`, []string{
			"note",
			`pet/toy/size ("kind": "Ball" indicates Ball) ("petType": "dog" indicates Dog)`,
			`pets/1: discriminator property "petType" is missing` + allValues,
		}},
		{"allOf", `{"petType":"dog","bark":"woofwoof","tag":"long"}`, []string{`bark ("petType": "dog" indicates Dog)`, "tag"}},
		// $ref com irmão description (na 3.1, uma cópia do componente).
		{"nested", `{"described":{"petType":"Dog","bark":"woofwoof"}}`, []string{`described/bark ("petType": "Dog" indicates Dog)`}},
		// readOnly obrigatório não aparece e pattern fora do RE2 não recusa (16).
		{"oneOf", `{"petType":"lizard"}`, []string{`scales ("petType": "lizard" indicates Lizard)`}},
		{"pattern", `{"petType":"Gecko","scales":"xxxxxx"}`, []string{`scales ("petType": "Gecko" indicates Gecko)`}},
		{"pattern", `{"petType":"Gecko","scales":"xa"}`, nil},
	} {
		for _, v := range []string{"30", "31", "2020"} {
			got := discKeys(t, docs[v], c.id, c.body)
			if strings.Join(got, "\n") != strings.Join(c.want, "\n") {
				t.Errorf("%s %s %s:\n got: %q\nwant: %q", v, c.id, c.body, got, c.want)
			}
		}
	}
}

// T04, SPEC-015-09: o erro não traz problemas de outras variantes nem só a
// frase genérica; o valor longo é cortado.
func TestDiscriminatorSemOutrasVariantes(t *testing.T) {
	docs := discDocs(t)
	for v, doc := range docs {
		got, _ := discCall(t, doc, "anyOf", `{"petType":"dog","bark":"woofwoof","name":"toolongname"}`)
		for _, nao := range []string{"name", "scales", `"anyOf"`, "oneOf"} {
			if strings.Contains(got, nao) {
				t.Errorf("%s: %q em\n%s", v, nao, got)
			}
		}
		got, _ = discCall(t, doc, "oneOf", `{"petType":"`+strings.Repeat("é", 150)+`"}`)
		if !strings.Contains(got, `value "`+strings.Repeat("é", 100)+`…"; recognized`) {
			t.Errorf("%s: corte:\n%s", v, got)
		}
	}
}

// T04, SPEC-015-06: sem problema na variante indicada, o motivo de antes
// com a variante.
func TestDiscriminatorVarianteSemProblema(t *testing.T) {
	docs := discDocs(t)
	for _, c := range []struct{ ver, id, body, want string }{
		// Nome implícito com mapping parcial: o embutido recusa.
		{"30", "partial", `{"petType":"Cat","name":"x"}`, "\n  - body (body): discriminator property \"petType\" has invalid value (\"petType\": \"Cat\" indicates Cat)"},
		{"31", "partial", `{"petType":"Cat","name":"x"}`, "\n  - body (body): discriminator property \"petType\" has invalid value (\"petType\": \"Cat\" indicates Cat)"},
		{"2020", "partial", `{"petType":"Cat","name":"x"}`, ""},
		// oneOf que casa duas variantes: o 2020-12 recusa.
		{"2020", "oneOf", `{"petType":"dog","bark":"wo","name":"x"}`, "\n  - body (body): 'oneOf' failed, subschemas 0, 1 matched (\"petType\": \"dog\" indicates Dog)"},
		{"30", "oneOf", `{"petType":"dog","bark":"wo","name":"x"}`, ""},
		// Lizard sem o id readOnly: o 2020-12 já recusava pelas outras
		// variantes; o id não aparece.
		{"2020", "oneOf", `{"petType":"lizard","scales":"a"}`, "\n  - bark (body): missing property 'bark' (\"petType\": \"lizard\" indicates Lizard)\n  - name (body): missing property 'name' (\"petType\": \"lizard\" indicates Lizard)"},
		{"31", "oneOf", `{"petType":"lizard","scales":"a"}`, ""},
	} {
		got, _ := discCall(t, docs[c.ver], c.id, c.body)
		want := c.want
		if want != "" {
			want = "the request does not match the spec" + want
		}
		if got != want {
			t.Errorf("%s %s %s:\n got: %q\nwant: %q", c.ver, c.id, c.body, got, want)
		}
	}
}

const (
	avisoFora    = `discriminator "petType" ignored: mapping "liz" points to "#/components/schemas/Lizard", which is not one of the variants`
	avisoInexist = `discriminator "petType" ignored: mapping "ghost" points to "#/components/schemas/Nope", which does not exist`
	avisoInline  = `discriminator "petType" ignored: a variant is not a reference to #/components/schemas`
)

// T03, SPEC-015-17, 23: o aviso do discriminator defeituoso sai em toda
// chamada que usa o corpo, aceita ou recusada, sem repetição; nada para a
// base de herança, a união válida, a posição fora de escopo e o upload.
func TestDiscriminatorAviso(t *testing.T) {
	docs := discDocs(t)
	for v, doc := range docs {
		for _, c := range []struct {
			id, body string
			want     []string
		}{
			{"badOutside", `{"petType":"liz"}`, []string{avisoFora}},
			{"badMissing", `{"petType":"Cat","name":"x"}`, []string{avisoInexist}},
			{"badMissing", `{"petType":"ghost"}`, []string{avisoInexist}},
			{"badInline", `{"petType":"Cat","name":"toolongname","wings":"x"}`, []string{avisoInline}},
			{"base", `{"petType":"x","wings":5}`, nil},
			{"oneOf", `{"petType":"dog","bark":"wo"}`, nil},
			{"oneOf", `{"petType":"dog","bark":"woofwoof"}`, nil},
			{"plain", `{"petType":"Cat","name":"x"}`, nil},
			// Sob additionalProperties, not e oneOf sem discriminator: sem aviso
			// (decidido pelo Ian em 2026-12-30).
			{"hidden", `{"extra":{"a":{"petType":"liz"}}}`, nil},
			{"pattern", `{"petType":"Gecko","scales":"xa"}`, []string{"pattern \"^(?!x).*$\" was not checked: Go regexp does not accept it (error parsing regexp: invalid or unsupported Perl syntax: `(?!`)"}},
		} {
			for range 2 { // em toda chamada
				_, got := discCall(t, doc, c.id, c.body)
				if strings.Join(got, "\n") != strings.Join(c.want, "\n") {
					t.Errorf("%s %s %s: avisos %q, quer %q", v, c.id, c.body, got, c.want)
				}
			}
		}
		// Upload: o corpo é multipart, e o aviso não sai.
		o, _ := spec.Find(doc, "upload")
		_, _, err := Prepare(doc, o, "http://x/", Input{Body: []byte(`{"pet":5}`), Files: []File{{"file", "a"}}})
		var ve *ValidationError
		if !errors.As(err, &ve) || len(ve.Warnings) != 0 {
			t.Errorf("%s upload: %v %q", v, err, ve)
		}
	}
}

// T03: duas uniões com o mesmo defeito dão um aviso só.
func TestDiscriminatorAvisoSemRepeticao(t *testing.T) {
	doc := loadDoc(t, `openapi: 3.0.3
info: {title: x, version: '1'}
paths:
  /x:
    post:
      requestBody:
        content:
          application/json:
            schema:
              type: object
              properties:
                a: {oneOf: [{$ref: '#/components/schemas/C'}], discriminator: {propertyName: t, mapping: {z: Nope}}}
                b: {oneOf: [{$ref: '#/components/schemas/C'}], discriminator: {propertyName: t, mapping: {z: Nope}}}
      responses: {"204": {description: ok}}
components:
  schemas:
    C: {type: object}
`)
	o := spec.Operations(doc)[0]
	req, _, err := Prepare(doc, o, "http://x/", Input{Body: []byte(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	if w := Warnings(req); len(w) != 1 || w[0] != `discriminator "t" ignored: mapping "z" points to "Nope", which does not exist` {
		t.Errorf("%q", w)
	}
}

// Variante que contém a própria união (por allOf): a explicação não entra
// em laço.
func TestDiscriminatorVarianteRecursiva(t *testing.T) {
	doc := loadDoc(t, `openapi: 3.0.3
info: {title: x, version: '1'}
paths:
  /x:
    post:
      requestBody:
        content:
          application/json:
            schema: {$ref: '#/components/schemas/U'}
      responses: {"204": {description: ok}}
components:
  schemas:
    U:
      oneOf: [{$ref: '#/components/schemas/A'}]
      discriminator: {propertyName: t}
    A:
      type: object
      properties: {n: {type: string, maxLength: 1}}
      allOf: [{$ref: '#/components/schemas/U'}]
`)
	o := spec.Operations(doc)[0]
	_, _, err := Prepare(doc, o, "http://x/", Input{Body: []byte(`{"t":"A","n":"long"}`)})
	if err == nil || !strings.Contains(err.Error(), `n (body): `) {
		t.Errorf("%v", err)
	}
}

// Retrabalho 1 (#111): no 2020-12, variantes que só falham por readOnly
// obrigatório ausente não recusam o corpo; o valor não reconhecido não vira
// linha, e fica só o problema do outro campo.
func TestDiscriminatorSoReadOnlyNaoReescreve(t *testing.T) {
	doc := loadDoc(t, `openapi: 3.1.0
info: {title: x, version: '1'}
paths:
  /x:
    post:
      requestBody:
        content:
          application/json:
            schema:
              allOf:
                - {$ref: '#/components/schemas/U'}
                - {type: object, properties: {n: {type: string, maxLength: 1}}}
      responses: {"204": {description: ok}}
components:
  schemas:
    U:
      oneOf: [{$ref: '#/components/schemas/R1'}, {$ref: '#/components/schemas/R2'}]
      discriminator: {propertyName: kind}
    R1:
      type: object
      required: [kind, id]
      properties: {kind: {type: string}, id: {type: string, readOnly: true}, legs: {const: 1}}
    R2:
      type: object
      required: [kind, code]
      properties: {kind: {type: string}, code: {type: string, readOnly: true}}
`)
	o := spec.Operations(doc)[0]
	for body, want := range map[string]string{
		`{"kind":"x","n":"long"}`: "the request does not match the spec\n  - n (body): maxLength: got 4, want 1",
		`{"kind":"x"}`:            "",
	} {
		_, _, err := Prepare(doc, o, "http://x/", Input{Body: []byte(body)})
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != want {
			t.Errorf("%s:\n got: %q\nwant: %q", body, got, want)
		}
	}
}

// Retrabalho 1 (#111): um oneOf sem discriminator no mesmo caminho de uma
// união discriminada não é reescrito.
func TestDiscriminatorOutroOneOfNoMesmoCaminho(t *testing.T) {
	for _, v := range []string{"3.0.3", "3.1.0"} {
		doc := loadDoc(t, `openapi: `+v+`
info: {title: x, version: '1'}
paths:
  /x:
    post:
      requestBody:
        content:
          application/json:
            schema:
              allOf:
                - oneOf: [{type: object, required: [a]}, {type: object, required: [b]}]
                - $ref: '#/components/schemas/U'
      responses: {"204": {description: ok}}
components:
  schemas:
    U:
      oneOf: [{$ref: '#/components/schemas/C'}]
      discriminator: {propertyName: kind}
    C:
      type: object
      properties: {kind: {type: string}, legs: {const: 1}}
`)
		o := spec.Operations(doc)[0]
		_, _, err := Prepare(doc, o, "http://x/", Input{Body: []byte(`{"kind":"C"}`)})
		if err == nil || strings.Contains(err.Error(), "indicates") || strings.Contains(err.Error(), "recognized values") {
			t.Errorf("%s: %v", v, err)
		}
	}
}
