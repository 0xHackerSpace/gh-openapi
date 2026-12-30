package invoke

import (
	"errors"
	"strings"
	"testing"
)

// Mecanismo de style.go, sem spec nem rede: as células da tabela "Style
// Examples" (SPEC-018-01 a 05 e 07), o escape e a leitura em ordem. A
// SPEC-019 e a SPEC-017 reaproveitam estes casos.
func TestSerializeTabela(t *testing.T) {
	q := Escaper{Space: "%20"}
	cor := Value{Text: "blue"}
	cores := Value{Kind: KindList, Items: []Value{{Text: "blue"}, {Text: "black"}, {Text: "brown"}}}
	rgb, _, err := ReadJSON(`{"R":100,"G":200,"B":150}`)
	if err != nil {
		t.Fatal(err)
	}
	const undef = "!"
	for _, c := range []struct {
		style   string
		explode bool
		want    [3]string // escalar, lista, objeto
	}{
		{"form", true, [3]string{"color=blue", "color=blue&color=black&color=brown", "R=100&G=200&B=150"}},
		{"form", false, [3]string{"color=blue", "color=blue,black,brown", "color=R,100,G,200,B,150"}},
		{"spaceDelimited", false, [3]string{"color=blue", "color=blue%20black%20brown", "color=R%20100%20G%20200%20B%20150"}},
		{"pipeDelimited", false, [3]string{"color=blue", "color=blue%7Cblack%7Cbrown", "color=R%7C100%7CG%7C200%7CB%7C150"}},
		{"deepObject", true, [3]string{undef, undef, "color%5BR%5D=100&color%5BG%5D=200&color%5BB%5D=150"}},
		{"spaceDelimited", true, [3]string{"color=blue", "color=blue&color=black&color=brown", undef}},
		{"pipeDelimited", true, [3]string{"color=blue", "color=blue&color=black&color=brown", undef}},
		{"deepObject", false, [3]string{undef, undef, undef}},
		{"matrix", false, [3]string{undef, undef, undef}},
	} {
		for i, v := range []Value{cor, cores, rgb} {
			ps, err := Serialize("color", v, c.style, c.explode, q)
			var se *StyleError
			switch {
			case c.want[i] == undef && !errors.As(err, &se):
				t.Errorf("%s/%v forma %d: esperava StyleError, veio %v %v", c.style, c.explode, i, ps, err)
			case c.want[i] != undef && (err != nil || Join(ps) != c.want[i]):
				t.Errorf("%s/%v forma %d: %q %v, quer %q", c.style, c.explode, i, Join(ps), err, c.want[i])
			}
		}
	}
}

func TestSerializeAninhadoVazioEscape(t *testing.T) {
	q := Escaper{Space: "%20"}
	ser := func(raw, style string, explode bool) (string, error) {
		t.Helper()
		v, _, err := ReadJSON(raw)
		if err != nil {
			t.Fatal(raw, err)
		}
		ps, err := Serialize("color", v, style, explode, q)
		return Join(ps), err
	}
	for _, c := range []struct {
		raw, style string
		explode    bool
		want       string
	}{
		// SPEC-018-21: objeto dentro de objeto em deepObject, 3 níveis
		{`{"a":{"b":1}}`, "deepObject", true, "color%5Ba%5D%5Bb%5D=1"},
		{`{"a":{"b":{"c":"x"}},"d":2}`, "deepObject", true, "color%5Ba%5D%5Bb%5D%5Bc%5D=x&color%5Bd%5D=2"},
		// SPEC-018-24: vazio vai com o nome e sem valor
		{`{"R":"","G":200}`, "form", true, "R=&G=200"},
		{`{"R":""}`, "deepObject", true, "color%5BR%5D="},
		{`{"R":"","G":200}`, "form", false, "color=R,,G,200"},
		// SPEC-018-31: o dado não cria parâmetro nem corta a query
		{`{"a&b":"c=d e+f"}`, "form", true, "a%26b=c%3Dd%20e%2Bf"},
		{`{"k":"#%?/"}`, "form", true, "k=%23%25%3F%2F"},
		// SPEC-018-32: separador do estilo dentro do dado vai escapado
		{`{"x":"1,2"}`, "form", false, "color=x,1%2C2"},
		{`{"x":"a b"}`, "spaceDelimited", false, "color=x%20a%20b"},
		{`{"x":"a|b"}`, "pipeDelimited", false, "color=x%7Ca%7Cb"},
		// SPEC-018-33: o valor pode ter colchetes, escapados
		{`{"v":"[]"}`, "deepObject", true, "color%5Bv%5D=%5B%5D"},
		// SPEC-018-17: dígitos e booleano como vieram
		{`{"n":9007199254740993,"ok":true}`, "form", true, "n=9007199254740993&ok=true"},
	} {
		if got, err := ser(c.raw, c.style, c.explode); err != nil || got != c.want {
			t.Errorf("%s %s/%v: %q %v, quer %q", c.raw, c.style, c.explode, got, err, c.want)
		}
	}
	// SPEC-018-20 e 22: aninhamento fora de deepObject e lista em deepObject
	for _, c := range []struct{ raw, style, path string }{
		{`{"a":{"b":1}}`, "form", "a"},
		{`{"a":[1]}`, "form", "a"},
		{`{"a":{"b":1}}`, "spaceDelimited", "a"},
		{`{"a":[1]}`, "pipeDelimited", "a"},
		{`{"a":[1]}`, "deepObject", "a"},
		{`{"a":{"b":[1]}}`, "deepObject", "a/b"},
	} {
		explode := c.style == "form" || c.style == "deepObject"
		_, err := ser(c.raw, c.style, explode)
		var se *StyleError
		if !errors.As(err, &se) || strings.Join(se.Path, "/") != c.path {
			t.Errorf("%s %s: %v", c.raw, c.style, err)
		}
	}
	// SPEC-018-32: lista a,b e c em form sem explode
	if got := Join([]Pair{Delimited("color", []string{"a,b", "c"}, ",", q)}); got != "color=a%2Cb,c" {
		t.Errorf("Delimited: %q", got)
	}
	// SPEC-017: corpo form-urlencoded com espaço "+", separador %20 à parte
	if got := Join([]Pair{Delimited("a b", []string{"x y", "z"}, "%20", Escaper{Space: "+"})}); got != "a+b=x+y%20z" {
		t.Errorf("Space +: %q", got)
	}
}

func TestReadJSON(t *testing.T) {
	v, typed, err := ReadJSON(`{"R":9007199254740993,"G":{"x":[true,null]},"B":"s"}`)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, p := range v.Props {
		names = append(names, p.Name)
	}
	if strings.Join(names, ",") != "R,G,B" || v.Props[0].Value.Text != "9007199254740993" ||
		v.Props[1].Value.Props[0].Value.Items[1].Kind != KindNull {
		t.Errorf("ordem ou forma: %+v", v)
	}
	if m, ok := typed.(map[string]any); !ok || len(m) != 3 {
		t.Errorf("tipado: %#v", typed)
	}
	for _, raw := range []string{`abc`, `{"a":1} x`, `{"a":1`, `{"a":{"b":1,"b":2}}`, `{"a":1,"a":2}`, ``} {
		if _, _, err := ReadJSON(raw); err == nil {
			t.Errorf("%q aceito", raw)
		}
	}
}
