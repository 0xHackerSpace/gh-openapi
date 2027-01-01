package invoke

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
)

// SPEC-023: cookie com parâmetro de path, query ou header de mesmo nome.

// homonimos são as operações do molde: caminho e in do outro parâmetro.
var homonimos = []struct{ path, in string }{{"/cq", "query"}, {"/cp/{sess}", "path"}, {"/ch", "header"}}

// docHomonimo monta a spec com o cookie (ck) e o outro parâmetro (outro)
// chamados sess; onde: "" os dois na operação com o cookie antes, "depois"
// com o cookie depois, "cookie" ou "outro" no path item.
func docHomonimo(t *testing.T, ck, outro, onde string) *openapi3.T {
	t.Helper()
	var b strings.Builder
	b.WriteString("openapi: 3.1.0\ninfo: {title: x, version: '1'}\npaths:\n")
	for _, h := range homonimos {
		req := ""
		if h.in == "path" {
			req = "required: true, "
		}
		c := "- {name: sess, in: cookie, " + ck + "}"
		o := "- {name: sess, in: " + h.in + ", " + req + outro + "}"
		b.WriteString("  " + h.path + ":\n")
		switch onde {
		case "cookie":
			b.WriteString("    parameters:\n      " + c + "\n    get:\n      parameters:\n        " + o + "\n")
		case "outro":
			b.WriteString("    parameters:\n      " + o + "\n    get:\n      parameters:\n        " + c + "\n")
		case "depois":
			b.WriteString("    get:\n      parameters:\n        " + o + "\n        " + c + "\n")
		default:
			b.WriteString("    get:\n      parameters:\n        " + c + "\n        " + o + "\n")
		}
		b.WriteString("      responses: {'200': {description: ok}}\n")
	}
	return loadDoc(t, b.String())
}

func opDe(t *testing.T, doc *openapi3.T, path string) spec.Operation {
	t.Helper()
	for _, o := range spec.Operations(doc) {
		if o.Path == path {
			return o
		}
	}
	t.Fatalf("sem %s", path)
	return spec.Operation{}
}

const str = "schema: {type: string}"

// T02: CookieHomonym olha a operação inteira (SPEC-023-12).
func TestCookieHomonym(t *testing.T) {
	for _, onde := range []string{"", "depois", "cookie", "outro"} {
		doc := docHomonimo(t, str, str, onde)
		for _, h := range homonimos {
			o := opDe(t, doc, h.path)
			if !CookieHomonym(o, "sess") || CookieHomonym(o, "x") {
				t.Errorf("%q %s: %v", onde, h.path, CookieHomonym(o, "sess"))
			}
		}
	}
	doc := loadDoc(t, `openapi: 3.1.0
info: {title: x, version: '1'}
paths:
  /so:
    get:
      parameters:
        - {name: sess, in: cookie, schema: {type: string}}
      responses: {'200': {description: ok}}
  /sem:
    get:
      parameters:
        - {name: x, in: query, schema: {type: string}}
        - {name: x, in: header, schema: {type: string}}
      responses: {'200': {description: ok}}
`)
	if CookieHomonym(opDe(t, doc, "/so"), "sess") || CookieHomonym(opDe(t, doc, "/sem"), "x") {
		t.Error("homônimo sem cookie ou cookie sem homônimo")
	}
}

func sessV(v string, h ...string) Input {
	in := Input{Params: map[string][]string{"sess": {v}}}
	if len(h) > 0 {
		in.Header = http.Header{"Cookie": h}
	}
	return in
}

// T03: o valor vai ao homônimo, nas três operações e nas ordens, sem
// Cookie (SPEC-023-01, 12).
func TestCookieHomonimoEnvia(t *testing.T) {
	for _, onde := range []string{"", "depois", "cookie", "outro"} {
		doc := docHomonimo(t, str, str, onde)
		for _, h := range homonimos {
			req, _, err := Prepare(doc, opDe(t, doc, h.path), "http://x", sessV("v"))
			if err != nil {
				t.Errorf("%q %s: %v", onde, h.path, err)
				continue
			}
			got := map[string]string{"query": req.URL.Query().Get("sess"), "path": req.URL.Path, "header": req.Header.Get("Sess")}[h.in]
			want := map[string]string{"query": "v", "path": "/cp/v", "header": "v"}[h.in]
			if got != want || req.Header.Get("Cookie") != "" {
				t.Errorf("%q %s: %q %v", onde, h.path, got, req.Header)
			}
		}
	}
}

// T03: validação só contra o homônimo; o cookie não dá erro nem aviso
// (SPEC-023-04, 05, decisões 3 e 4).
func TestCookieHomonimoValidacao(t *testing.T) {
	doc := docHomonimo(t, "schema: {type: integer}", str, "")
	for _, h := range homonimos {
		if _, _, err := Prepare(doc, opDe(t, doc, h.path), "http://x", sessV("v")); err != nil {
			t.Errorf("cookie integer %s: %v", h.path, err)
		}
	}
	// -H "Cookie: ..." inválido no cookie opcional: filtrado, como sem homônimo.
	req, _, err := Prepare(doc, opDe(t, doc, "/cq"), "http://x", sessV("v", "sess=c"))
	if err != nil || req.Header.Get("Cookie") != "sess=c" || req.URL.RawQuery != "sess=v" {
		t.Errorf("-H Cookie: %v", err)
	}

	doc = docHomonimo(t, str, "schema: {type: integer}", "")
	for _, h := range homonimos {
		_, _, err := Prepare(doc, opDe(t, doc, h.path), "http://x", sessV("v"))
		problema(t, err, h.in, "sess", "integer")
		if err != nil && strings.Contains(err.Error(), "cookie") {
			t.Errorf("%s cita o cookie: %v", h.path, err)
		}
	}

	doc = docHomonimo(t, "schema: {type: string, pattern: '^[0-9]+$'}", str, "")
	if _, _, err := Prepare(doc, opDe(t, doc, "/cq"), "http://x", sessV("v")); err != nil {
		t.Errorf("pattern do cookie: %v", err)
	}
	ruim := "schema: {type: string, pattern: '^(?=x).*$'}"
	doc = docHomonimo(t, ruim, str, "")
	req, _, err = Prepare(doc, opDe(t, doc, "/cq"), "http://x", sessV("v"))
	if err != nil || len(Warnings(req)) != 0 {
		t.Errorf("aviso do pattern do cookie: %v %v", err, Warnings(req))
	}
	// Controle positivo: o mesmo pattern no query dá o aviso.
	doc = docHomonimo(t, str, ruim, "")
	req, _, err = Prepare(doc, opDe(t, doc, "/cq"), "http://x", sessV("xv"))
	if err != nil || len(Warnings(req)) != 1 || !strings.Contains(Warnings(req)[0], "was not checked") {
		t.Errorf("sem o aviso no query: %v %v", err, req)
	}
}

// T03: cookie required ausente segue bloqueando; sem homônimo segue o
// CookieError (SPEC-023-06, 07).
func TestCookieHomonimoRequired(t *testing.T) {
	doc := docHomonimo(t, "required: true, "+str, str, "")
	for _, h := range homonimos {
		_, _, err := Prepare(doc, opDe(t, doc, h.path), "http://x", sessV("v"))
		problema(t, err, "cookie", "sess", "required and missing")
		if _, _, err := Prepare(doc, opDe(t, doc, h.path), "http://x", sessV("v", "sess=c")); err != nil {
			t.Errorf("required com -H %s: %v", h.path, err)
		}
	}
	doc = loadDoc(t, `openapi: 3.1.0
info: {title: x, version: '1'}
paths:
  /so:
    get:
      parameters:
        - {name: sess, in: cookie, schema: {type: string}}
      responses: {'200': {description: ok}}
`)
	var ce *CookieError
	if _, _, err := Prepare(doc, opDe(t, doc, "/so"), "http://x", sessV("v")); !errors.As(err, &ce) {
		t.Errorf("sem homônimo: %v", err)
	}
}

// T03: o cookie homônimo declarado depois de um objeto de query {} não
// volta a dar o objeto como informado: o continue vem antes de used
// (SPEC-018-23, invoke.go).
func TestCookieHomonimoObjetoVazio(t *testing.T) {
	for _, req := range []string{"", "required: true, "} {
		doc := loadDoc(t, `openapi: 3.1.0
info: {title: x, version: '1'}
paths:
  /q:
    get:
      parameters:
        - {name: sess, in: query, `+req+`schema: {type: object, properties: {a: {type: string}}}}
        - {name: sess, in: cookie, schema: {type: string}}
      responses: {'200': {description: ok}}
`)
		r, _, err := Prepare(doc, opDe(t, doc, "/q"), "http://x", sessV("{}"))
		if req == "" {
			if err != nil || r.URL.RawQuery != "" || r.Header.Get("Cookie") != "" {
				t.Errorf("opcional: %v %v", err, r)
			}
			continue
		}
		problema(t, err, "query", "sess", "required and missing")
	}
}
