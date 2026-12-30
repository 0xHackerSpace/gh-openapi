package invoke

import (
	"errors"
	"strings"
	"testing"
)

const estilos = "../../testdata/estilos.yaml"

// pathOf prepara a operação de estilos.yaml e devolve o caminho como vai na
// rede (EscapedPath, nunca URL.Path).
func pathOf(t *testing.T, id string, params map[string][]string) (string, error) {
	t.Helper()
	doc, o := op(t, estilos, id)
	req, _, err := Prepare(doc, o, "http://x", Input{Params: params})
	if err != nil {
		return "", err
	}
	return req.URL.EscapedPath(), nil
}

var (
	scalar = []string{"blue"}
	list   = []string{"blue", "black", "brown"}
	object = []string{`{"R":100,"G":200,"B":150}`} // fora da ordem alfabética
)

// SPEC-012-01 a 07: as 18 células da tabela "Style Examples", com o
// caminho inteiro.
func TestPathStyleTable(t *testing.T) {
	for _, c := range []struct {
		id   string
		in   []string
		want string
	}{
		{"simple-n-scalar", scalar, "blue"},
		{"simple-n-list", list, "blue,black,brown"},
		{"simple-n-object", object, "R,100,G,200,B,150"},
		{"simple-e-scalar", scalar, "blue"},
		{"simple-e-list", list, "blue,black,brown"},
		{"simple-e-object", object, "R=100,G=200,B=150"},
		{"label-n-scalar", scalar, ".blue"},
		{"label-n-list", list, ".blue,black,brown"},
		{"label-n-object", object, ".R,100,G,200,B,150"},
		{"label-e-scalar", scalar, ".blue"},
		{"label-e-list", list, ".blue.black.brown"},
		{"label-e-object", object, ".R=100.G=200.B=150"},
		{"matrix-n-scalar", scalar, ";color=blue"},
		{"matrix-n-list", list, ";color=blue,black,brown"},
		{"matrix-n-object", object, ";color=R,100,G,200,B,150"},
		{"matrix-e-scalar", scalar, ";color=blue"},
		{"matrix-e-list", list, ";color=blue;color=black;color=brown"},
		{"matrix-e-object", object, ";R=100;G=200;B=150"},
	} {
		got, err := pathOf(t, c.id, map[string][]string{"color": c.in})
		if want := "/" + c.id + "/" + c.want; err != nil || got != want {
			t.Errorf("%s: %q %v, quer %q", c.id, got, err, want)
		}
	}
}

// SPEC-012-14 a 20 e 25: escape, ponto em label com explode, vazios e
// prefixo tratado como dado.
func TestPathStyleValues(t *testing.T) {
	for _, c := range []struct {
		id   string
		in   []string
		want string
	}{
		{"matrix-n-scalar", []string{"a;b,c/d e%f?g#h"}, ";color=a%3Bb%2Cc%2Fd%20e%25f%3Fg%23h"}, // 14
		{"matrix-n-list", []string{"a,b", "c"}, ";color=a%2Cb,c"},                                // 15
		{"matrix-e-list", []string{"x;color=y", "z"}, ";color=x%3Bcolor=y;color=z"},              // 15
		{"matrix-e-object", []string{`{"a=b":"c;d"}`}, ";a%3Db=c%3Bd"},                           // 16
		{"simple-e-object", []string{`{"a=b":"c;d"}`}, "a%3Db=c%3Bd"},                            // 16
		{"label-e-object", []string{`{"a=b":"c;d"}`}, ".a%3Db=c%3Bd"},                            // 16
		{"matrix-n-object", []string{`{"a=b":"c;d"}`}, ";color=a=b,c%3Bd"},                       // sem explode, = é dado literal
		{"label-e-scalar", []string{"1.5"}, ".1.5"},                                              // 17
		{"v-num", []string{"1.5"}, ".1.5"},                                                       // 17, número
		{"simple-n-scalar", []string{"a b/c"}, "a%20b%2Fc"},                                      // 18
		{"matrix-n-scalar", []string{""}, ";color"},                                              // 19
		{"matrix-e-list", []string{"blue", ""}, ";color=blue;color"},                             // 19
		{"matrix-e-object", []string{`{"R":100,"x":""}`}, ";R=100;x"},                            // 19
		{"matrix-n-list", []string{""}, ";color"},                                                // [""] em matrix (decisão do Ian)
		{"matrix-e-list", []string{""}, ";color"},
		{"label-n-scalar", []string{".blue"}, "..blue"},                      // 25
		{"matrix-n-scalar", []string{";color=blue"}, ";color=%3Bcolor=blue"}, // 25
		{"simple-n-list", []string{"b", "a"}, "b,a"},                         // ordem informada
	} {
		name := "color"
		if c.id == "v-num" {
			name = "n"
		}
		got, err := pathOf(t, c.id, map[string][]string{name: c.in})
		prefix := "/" + c.id + "/"
		if err != nil || got != prefix+c.want {
			t.Errorf("%s %q: %q %v, quer %q", c.id, c.in, got, err, prefix+c.want)
		}
	}
}

// refused confere que a chamada foi recusada com um problema do parâmetro
// de path e o texto esperado.
func refused(t *testing.T, id, name string, in []string, want string) {
	t.Helper()
	_, err := pathOf(t, id, map[string][]string{name: in})
	var ve *ValidationError
	if !errors.As(err, &ve) || len(ve.Problems) == 0 || ve.Problems[0].In != "path" || ve.Problems[0].Name != name ||
		!strings.Contains(err.Error(), want) {
		t.Errorf("%s %q: %v, quer recusa de %s com %q", id, in, err, name, want)
	}
}

func TestPathStyleRefused(t *testing.T) {
	// SPEC-012-17: ponto no dado em label com explode.
	refused(t, "label-e-list", "color", []string{"blue", "1.5"}, `"1.5" contains '.'`)
	refused(t, "label-e-object", "color", []string{`{"a.b":"c"}`}, "contains '.'")
	refused(t, "label-e-object", "color", []string{`{"a":"b.c"}`}, "contains '.'")
	// SPEC-012-20: segmento "." ou "..".
	refused(t, "label-n-scalar", "color", []string{""}, `segment "."`)
	refused(t, "label-n-scalar", "color", []string{"."}, `segment ".."`)
	refused(t, "label-n-list", "color", []string{""}, `segment "."`)
	refused(t, "label-e-list", "color", []string{""}, `segment "."`)
	// SPEC-012-21: lista e objeto vazios, e [""] em simple (decisão do Ian).
	refused(t, "matrix-n-list", "color", []string{}, "required and missing")
	refused(t, "matrix-n-object", "color", []string{"{}"}, "required and missing")
	refused(t, "simple-n-list", "color", []string{""}, "required and missing")
	refused(t, "simple-e-list", "color", []string{""}, "required and missing")
	// SPEC-012-22: estilo que não vale para path.
	for _, st := range []string{"form", "deepObject", "spaceDelimited", "weird"} {
		refused(t, "bad-"+st, "color", []string{"blue"}, `style "`+st+`" is not valid for a path parameter`)
	}
	// SPEC-012-23: objeto malformado ou aninhado; null (decisão do Ian).
	for _, v := range []string{"blue", "[1]", `{"a":1}x`, `{"a":1`, `{"a":1}{}`} {
		refused(t, "matrix-n-object", "color", []string{v}, "JSON object with scalar properties")
	}
	refused(t, "matrix-n-object", "color", []string{`{"a":{"b":1}}`}, "is an object or a list")
	refused(t, "matrix-e-object", "color", []string{`{"a":1,"a":2}`}, `property "a" is repeated`)
	refused(t, "matrix-e-object", "color", []string{`{"R":null}`}, `property "R" is null`)
	refused(t, "matrix-e-object", "color", []string{`{"a":[1]}`}, "is an object or a list")
}

// SPEC-012-12, 13, 19 e 21: validação de lista e objeto contra o schema.
func TestPathStyleValidation(t *testing.T) {
	refused(t, "v-enum", "color", []string{"blue", "red"}, "must be one of 'blue', 'black'")
	refused(t, "v-enum", "color", []string{"blackish"}, "")
	refused(t, "v-int", "ids", []string{"1", "x"}, "")
	refused(t, "v-obj", "rgb", []string{`{"R":"x"}`}, "")
	refused(t, "v-obj", "rgb", []string{`{"N":"abcd"}`}, "")
	refused(t, "v-min", "color", []string{""}, "minLength")
	refused(t, "pi", "color", []string{"a", "toolong"}, "")
	_, err := pathOf(t, "v-enum", nil)
	if err == nil || !strings.Contains(err.Error(), "required and missing") {
		t.Errorf("v-enum sem valor: %v", err)
	}
	for _, c := range []struct {
		id, name string
		in       []string
		want     string
	}{
		{"v-enum", "color", []string{"a,b", "blue"}, ";color=a%2Cb,blue"}, // item com o delimitador é um item só
		{"v-int", "ids", []string{"9007199254740993", "9223372036854775807"}, ".9007199254740993,9223372036854775807"},
		{"v-obj", "rgb", []string{`{"R":9223372036854775807,"N":"a"}`}, ";R=9223372036854775807;N=a"},
		{"v-obj", "rgb", []string{`{"N":""}`}, ";N"},
		{"pi", "color", []string{"b", "a"}, ".b.a"}, // declarado no path item
	} {
		got, err := pathOf(t, c.id, map[string][]string{c.name: c.in})
		if want := "/" + c.id + "/" + c.want; err != nil || got != want {
			t.Errorf("%s %q: %q %v, quer %q", c.id, c.in, got, err, want)
		}
	}
	// Um problema por parâmetro, com o item (contado de 1) ou a propriedade.
	_, err = pathOf(t, "v-int", map[string][]string{"ids": {"1", "y"}})
	var ve *ValidationError
	if !errors.As(err, &ve) || len(ve.Problems) != 1 || !strings.Contains(err.Error(), "item 2: got string, want integer") {
		t.Errorf("v-int 1 y: %v", err)
	}
	refused(t, "v-obj", "rgb", []string{`{"R":"x"}`}, "property R: got string, want integer")
}

// Params com chave e sem valores (flag de lista com "") não é parâmetro
// desconhecido.
func TestPathStyleKnownWithoutValue(t *testing.T) {
	_, err := pathOf(t, "simple-n-list", map[string][]string{"color": nil})
	if err == nil || strings.Contains(err.Error(), "does not exist") || !strings.Contains(err.Error(), "required and missing") {
		t.Errorf("lista sem valores: %v", err)
	}
	_, err = pathOf(t, "simple-n-list", map[string][]string{"color": {"a"}, "nope": nil})
	if err == nil || !strings.Contains(err.Error(), `"nope" does not exist`) {
		t.Errorf("desconhecido: %v", err)
	}
}

func TestShape(t *testing.T) {
	for id, want := range map[string]string{"simple-n-list": ShapeList, "simple-n-object": ShapeObject, "simple-n-scalar": ShapeScalar, "v-num": ShapeScalar} {
		_, o := op(t, estilos, id)
		if got := Shape(o.Params[0].Value.Schema); got != want {
			t.Errorf("%s: %q", id, got)
		}
	}
}

// A validação de lista e objeto também na 3.0 (sem JSON Schema 2020-12).
func TestPathStyleValidation30(t *testing.T) {
	for _, c := range []struct {
		id, name, in, want string
		ok                 bool
	}{
		{"v-int", "ids", "9223372036854775807", "/v-int/.9223372036854775807", true},
		{"v-int", "ids", "x", "item 1:", false},
		{"v-obj", "rgb", `{"R":9223372036854775807}`, "/v-obj/;R=9223372036854775807", true},
		{"v-obj", "rgb", `{"R":"x"}`, "property R:", false},
	} {
		doc, o := op(t, estilos, c.id)
		doc.OpenAPI = "3.0.3"
		req, _, err := Prepare(doc, o, "http://x", Input{Params: map[string][]string{c.name: {c.in}}})
		switch {
		case c.ok && (err != nil || req.URL.EscapedPath() != c.want):
			t.Errorf("%s %s: %v", c.id, c.in, err)
		case !c.ok && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s %s: %v, quer %q", c.id, c.in, err, c.want)
		}
	}
}

// Lista declarada por composição: os itens vêm do schema da composição
// (anyOf com null, allOf com $ref), como na main.
func TestPathStyleComposedList(t *testing.T) {
	for _, c := range []struct{ id, want string }{
		{"v-anyof", "/v-anyof/.1,2"},
		{"v-allof", "/v-allof/1,2"},
	} {
		got, err := pathOf(t, c.id, map[string][]string{"ids": {"1", "2"}})
		if err != nil || got != c.want {
			t.Errorf("%s: %q %v, quer %q", c.id, got, err, c.want)
		}
		refused(t, c.id, "ids", []string{"1", "x"}, "item 2:")
	}
}
