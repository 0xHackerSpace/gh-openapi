package spec

import (
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

func par(in, name string) *openapi3.ParameterRef {
	return &openapi3.ParameterRef{Value: &openapi3.Parameter{In: in, Name: name, Schema: openapi3.NewStringSchema().NewRef()}}
}

// T02: os três nomes em qualquer caixa, com schema ou content; nomes
// parecidos e outro in não (SPEC-029-13, 14, 22).
func TestIgnoredHeader(t *testing.T) {
	for _, n := range []string{"Accept", "accept", "CONTENT-TYPE", "Content-Type", "authorization", "Authorization"} {
		if !IgnoredHeader(par("header", n).Value) {
			t.Errorf("%s não ignorado", n)
		}
	}
	c := &openapi3.Parameter{In: "header", Name: "Accept", Content: openapi3.NewContentWithSchema(openapi3.NewStringSchema(), []string{"text/plain"})}
	if !IgnoredHeader(c) {
		t.Error("com content não ignorado")
	}
	for _, n := range []string{"Accept-Language", "X-Accept", "Content-Type-Options", "Authorization2"} {
		if IgnoredHeader(par("header", n).Value) {
			t.Errorf("%s ignorado", n)
		}
	}
	for _, in := range []string{"query", "path", "cookie"} {
		if IgnoredHeader(par(in, "Accept").Value) {
			t.Errorf("%s Accept ignorado", in)
		}
	}
	if IgnoredHeader(nil) {
		t.Error("nil ignorado")
	}
}

// T02: em header o nome casa sem caixa; em path, query e cookie, exato
// (decisão 6).
func TestReplaces(t *testing.T) {
	ops := openapi3.Parameters{par("header", "x-a"), par("query", "q"), par("path", "id"), par("cookie", "c")}
	for _, c := range []struct {
		in, name string
		want     bool
	}{
		{"header", "X-A", true}, {"header", "x-a", true}, {"header", "X-B", false},
		{"query", "q", true}, {"query", "Q", false}, {"header", "q", false},
		{"path", "id", true}, {"path", "ID", false},
		{"cookie", "c", true}, {"cookie", "C", false},
	} {
		if got := Replaces(ops, par(c.in, c.name).Value); got != c.want {
			t.Errorf("%s %s: %v", c.in, c.name, got)
		}
	}
}

// T02: <nome> e header:<nome> sem caixa; a chave que é nome declarado não é
// (SPEC-029-12).
func TestIgnoredKey(t *testing.T) {
	op := Operation{Params: openapi3.Parameters{par("query", "Accept")}, Ignored: openapi3.Parameters{par("header", "Accept"), par("header", "content-type")}}
	for key, want := range map[string]string{"header:Accept": "Accept", "header:accept": "Accept", "Content-Type": "content-type", "header:CONTENT-TYPE": "content-type"} {
		if got, ok := IgnoredKey(op, key); !ok || got != want {
			t.Errorf("%s: %q %v", key, got, ok)
		}
	}
	for _, key := range []string{"Accept", "query:Accept", "Authorization", "X-Outro"} {
		if _, ok := IgnoredKey(op, key); ok {
			t.Errorf("%s ignorado", key)
		}
	}
	if _, ok := IgnoredKey(Operation{Params: openapi3.Parameters{par("header", "X")}}, "Accept"); ok {
		t.Error("sem Ignored")
	}
}

// nomes dá in:nome de cada parâmetro, com * no required.
func nomes(ps openapi3.Parameters) string {
	var out []string
	for _, p := range ps {
		s := p.Value.In + ":" + p.Value.Name
		if p.Value.Required {
			s += "*"
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

// T03: Operations com o header ignorado fora de Params, o path item
// substituído sem caixa em header e o mesmo nível juntado (SPEC-029-16 a 19).
func TestOperationsIgnorados(t *testing.T) {
	const (
		xa  = "- {name: X-A, in: header, schema: {type: string}}"
		xa2 = "- {name: x-a, in: header, required: true, schema: {type: integer}}"
		xq  = "- {name: x-a, in: query, schema: {type: string}}"
		ct  = "- {name: Content-Type, in: header, schema: {type: string}}"
		ct2 = "- {name: content-type, in: header, required: true, schema: {type: string}}"
		acc = "- {name: Accept, in: header, schema: {type: string}}"
	)
	for _, c := range []struct {
		item, op              []string
		params, ignored, fold string
	}{
		{[]string{pPath, xa}, []string{xa2}, "path:x* header:x-a*", "", ""},
		{[]string{pPath, xa2}, []string{xa}, "path:x* header:X-A", "", ""},
		{[]string{pPath, xa}, []string{xa2, xq}, "path:x* header:x-a* query:x-a", "", ""},
		{[]string{pPath}, []string{xa, xa2}, "path:x* header:X-A*", "", "header:x-a*"},
		{[]string{pPath, xa, xa2}, nil, "path:x* header:X-A*", "", "header:x-a*"},
		{[]string{pPath, ct}, []string{ct2}, "path:x*", "header:content-type*", ""},
		{[]string{pPath}, []string{ct, ct2, acc}, "path:x*", "header:Content-Type header:Accept", ""},
		{[]string{pPath, acc}, []string{pHeader}, "path:x* header:x", "header:Accept", ""},
	} {
		op := c.op
		if op == nil {
			op = []string{pQuery}
			c.params += " query:x"
		}
		o := opDe(t, c.item, op)
		if got := nomes(o.Params); got != c.params {
			t.Errorf("%v %v: Params %q", c.item, c.op, got)
		}
		if got := nomes(o.Ignored); got != c.ignored {
			t.Errorf("%v %v: Ignored %q", c.item, c.op, got)
		}
		if got := nomes(o.Folded); got != c.fold {
			t.Errorf("%v %v: Folded %q", c.item, c.op, got)
		}
	}
	// A cópia com Required não muda o documento.
	o := opDe(t, []string{pPath}, []string{xa, xa2})
	if o.Op.Parameters[0].Value.Required || o.Params[1].Value == o.Op.Parameters[0].Value {
		t.Error("o documento mudou ou a cópia é o mesmo ponteiro")
	}
}
