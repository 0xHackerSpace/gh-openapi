package spec

import (
	"reflect"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// opDe carrega a spec 3.1 com os parâmetros do path item e da operação
// GET /{x} dados (linhas YAML de parâmetro) e devolve a operação.
func opDe(t *testing.T, item, op []string) Operation {
	t.Helper()
	var b strings.Builder
	b.WriteString("openapi: 3.1.0\ninfo: {title: x, version: '1'}\npaths:\n  /o/{x}:\n")
	if len(item) > 0 {
		b.WriteString("    parameters:\n      " + strings.Join(item, "\n      ") + "\n")
	}
	b.WriteString("    get:\n      parameters:\n        " + strings.Join(op, "\n        ") + "\n      responses: {'200': {description: ok}}\n")
	doc, err := openapi3.NewLoader().LoadFromData([]byte(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	return Operations(doc)[0]
}

const (
	pPath   = "- {name: x, in: path, required: true, schema: {type: string}}"
	pQuery  = "- {name: x, in: query, schema: {type: string}}"
	pHeader = "- {name: x, in: header, schema: {type: string}}"
	pCookie = "- {name: x, in: cookie, schema: {type: string}}"
)

// Destinations: ordem fixa, qualquer ordem de declaração e path item, sem
// cookie e sem o header de credencial (SPEC-026-18, 19, 20).
func TestDestinations(t *testing.T) {
	todos := []Place{{"path", "x"}, {"query", "x"}, {"header", "x"}}
	for _, c := range []struct{ item, op []string }{
		{nil, []string{pPath, pQuery, pHeader, pCookie}},
		{nil, []string{pCookie, pHeader, pQuery, pPath}},
		{[]string{pHeader, pCookie}, []string{pQuery, pPath}},
		{[]string{pPath, pQuery}, []string{pHeader, pCookie}},
	} {
		o := opDe(t, c.item, c.op)
		if got := Destinations(o, nil, "x"); !reflect.DeepEqual(got, todos) {
			t.Errorf("%v %v: %v", c.item, c.op, got)
		}
		if got := Destinations(o, []string{"X"}, "x"); !reflect.DeepEqual(got, todos[:2]) {
			t.Errorf("credencial X: %v", got)
		}
		if got := Destinations(o, nil, "y"); got != nil {
			t.Errorf("y: %v", got)
		}
	}
	o := opDe(t, nil, []string{pPath, "- {name: X-Key, in: header, schema: {type: string}}", "- {name: x-key, in: query, schema: {type: string}}"})
	if got := Destinations(o, []string{"X-Key"}, "X-Key"); got != nil {
		t.Errorf("X-Key: %v", got)
	}
	if got := Destinations(o, []string{"X-Key"}, "x-key"); !reflect.DeepEqual(got, []Place{{"query", "x-key"}}) {
		t.Errorf("x-key: %v", got)
	}
}

// Qualified: literal primeiro; header sem caixa; path e query com caixa
// exata; in fora de path, query e header recusado (SPEC-026-11, 12).
func TestQualified(t *testing.T) {
	o := opDe(t, nil, []string{pPath, pQuery, pHeader, pCookie, "- {name: 'query:id', in: query, schema: {type: string}}", "- {name: id, in: query, schema: {type: string}}"})
	for _, c := range []struct {
		key  string
		want Place
		ok   bool
	}{
		{"query:x", Place{"query", "x"}, true},
		{"header:x", Place{"header", "x"}, true},
		{"header:X", Place{"header", "x"}, true},
		{"path:x", Place{"path", "x"}, true},
		{"query:id", Place{}, false}, // o parâmetro literal
		{"query:X", Place{}, false},
		{"path:X", Place{}, false},
		{"cookie:x", Place{}, false},
		{"body:x", Place{}, false},
		{"query:z", Place{}, false},
		{"x", Place{}, false},
	} {
		if got, ok := Qualified(o, c.key); got != c.want || ok != c.ok {
			t.Errorf("%s: %v %v", c.key, got, ok)
		}
	}
	o = opDe(t, nil, []string{pPath, "- {name: X-A, in: header, schema: {type: string}}"})
	if got, ok := Qualified(o, "header:x-a"); !ok || got != (Place{"header", "X-A"}) {
		t.Errorf("header:x-a: %v %v", got, ok)
	}
}
