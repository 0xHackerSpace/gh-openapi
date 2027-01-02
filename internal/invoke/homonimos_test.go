package invoke

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
)

// SPEC-026: parâmetros com o mesmo nome e in diferente (homônimos).

// docH é /qh com query x e header x; q e h são os schemas, req os
// obrigatórios ("query", "header").
func docH(t *testing.T, q, h string, req ...string) (*openapi3.T, spec.Operation) {
	t.Helper()
	r := map[string]string{"query": "false", "header": "false"}
	for _, in := range req {
		r[in] = "true"
	}
	doc := loadDoc(t, `openapi: 3.1.0
info: {title: x, version: '1'}
paths:
  /qh:
    get:
      parameters:
        - {name: x, in: query, required: `+r["query"]+`, schema: `+q+`}
        - {name: x, in: header, required: `+r["header"]+`, schema: `+h+`}
      responses: {'200': {description: ok}}
`)
	return doc, spec.Operations(doc)[0]
}

// O valor pelo nome ambíguo é recusado sem requisição (SPEC-026-05).
func TestHomonimoPeloNome(t *testing.T) {
	doc, o := docH(t, "{type: string}", "{type: string}")
	req, _, err := Prepare(doc, o, "http://x", qp("x", "v"))
	if err == nil || req != nil {
		t.Fatalf("x ambíguo aceito: %v", req.URL)
	}
	var am *AmbiguousError
	if !errors.As(err, &am) || am.Name != "x" || len(am.Places) != 2 || am.Places[0] != (spec.Place{In: "query", Name: "x"}) || am.Places[1] != (spec.Place{In: "header", Name: "x"}) {
		t.Errorf("erro: %v", err)
	}
}

// -H do header homônimo não informa a query lista ou objeto obrigatória
// (SPEC-026-08).
func TestHomonimoHeaderPorH(t *testing.T) {
	for _, q := range []string{"{type: array, items: {type: string}}", "{type: array, items: {type: string}}, explode: false", "{type: object, properties: {a: {type: string}}}"} {
		doc, o := docH(t, q, "{type: string}", "query")
		_, _, err := Prepare(doc, o, "http://x", Input{Header: http.Header{"X": {"b"}}})
		if err == nil || !strings.Contains(err.Error(), "required and missing") {
			t.Errorf("%s: %v", q, err)
		}
	}
}

// at é ByPlace com um valor por lugar ("query", "a", "header", "b").
func at(kv ...string) Input {
	m := map[spec.Place][]string{}
	for i := 0; i < len(kv); i += 2 {
		m[spec.Place{In: kv[i], Name: "x"}] = append(m[spec.Place{In: kv[i], Name: "x"}], kv[i+1])
	}
	return Input{ByPlace: m}
}

// Cada valor vai só ao seu lugar; o não informado fica fora (SPEC-026-03).
func TestHomonimoPorLugar(t *testing.T) {
	doc, o := docH(t, "{type: string}", "{type: string}")
	for _, c := range []struct {
		in        Input
		uri, head string
	}{
		{at("query", "a", "header", "b"), "http://x/qh?x=a", "b"},
		{at("query", "a"), "http://x/qh?x=a", ""},
		{at("header", "b"), "http://x/qh", "b"},
	} {
		req, _, err := Prepare(doc, o, "http://x", c.in)
		if err != nil || req.URL.String() != c.uri || req.Header.Get("X") != c.head || len(req.Header.Values("X")) > 1 {
			t.Errorf("%v: %v %v", c.in.ByPlace, req, err)
		}
	}
}

// Cada valor validado só pelo próprio schema; o required de um não é
// satisfeito pelo outro; sem aviso do pattern do não informado
// (SPEC-026-06, 07).
func TestHomonimoValidacao(t *testing.T) {
	doc, o := docH(t, "{type: integer}", "{type: string, pattern: '^[a-z]+$'}")
	for _, in := range []Input{at("header", "abc"), at("query", "12")} {
		if _, _, err := Prepare(doc, o, "http://x", in); err != nil {
			t.Errorf("%v: %v", in.ByPlace, err)
		}
	}
	_, _, err := Prepare(doc, o, "http://x", at("query", "abc"))
	var ve *ValidationError
	if !errors.As(err, &ve) || len(ve.Problems) != 1 || ve.Problems[0].In != "query" {
		t.Errorf("query abc: %v", err)
	}
	doc, o = docH(t, "{type: string}", "{type: string}", "header")
	_, _, err = Prepare(doc, o, "http://x", at("query", "a"))
	if !errors.As(err, &ve) || len(ve.Problems) != 1 || ve.Problems[0] != (Problem{In: "header", Name: "x", Reason: "required and missing"}) {
		t.Errorf("header required: %v", err)
	}
	doc, o = docH(t, "{type: integer}", "{type: string, pattern: '^(?!z).*$'}")
	req, _, err := Prepare(doc, o, "http://x", at("query", "12"))
	if err != nil || len(Warnings(req)) != 0 {
		t.Errorf("aviso do header não informado: %v %v", err, Warnings(req))
	}
}

// Credencial no header x com query x: o valor pelo nome vai só à query, e
// o header leva o login; pelo lugar do header (call -p header:x), vai ao
// header e o login não vai (SPEC-026-18, SPEC-016-15).
func TestHomonimoCredencial(t *testing.T) {
	doc := loadDoc(t, `openapi: 3.1.0
info: {title: x, version: '1'}
components:
  securitySchemes:
    k: {type: apiKey, in: header, name: x}
security: [{k: []}]
paths:
  /c:
    get:
      parameters:
        - {name: x, in: header, schema: {type: string}}
        - {name: x, in: query, schema: {type: string}}
      responses: {'200': {description: ok}}
`)
	o, base := spec.Operations(doc)[0], "https://api.example"
	set := &credential.Set{API: "minha", Creds: []*credential.Credential{cred(doc, t, "k", base)}}
	in := qp("x", "v")
	in.Set = set
	req, _, err := Prepare(doc, o, base, in)
	if err != nil || req.URL.RawQuery != "x=v" || req.Header.Get("X") != valor {
		t.Errorf("-p x: %v (query %q, login no header: %v)", err, req.URL.RawQuery, req.Header.Get("X") == valor)
	}
	in = at("header", "v")
	in.Set = set
	req, _, err = Prepare(doc, o, base, in)
	if err != nil || req.URL.RawQuery != "" || req.Header.Get("X") != "v" {
		t.Errorf("-p header:x: %v (query %q, header %q)", err, req.URL.RawQuery, req.Header.Get("X"))
	}
}

// Com NoSecrets (a tool), valor pelo lugar do header da credencial é
// recusado, em qualquer caixa e sem ecoar o valor; sem NoSecrets (call -p
// header:), vai ao header (SPEC-026, decisão 10).
func TestHomonimoCredencialNoSecrets(t *testing.T) {
	doc := loadDoc(t, `openapi: 3.1.0
info: {title: x, version: '1'}
components:
  securitySchemes:
    k: {type: apiKey, in: header, name: X-Key}
security: [{k: []}]
paths:
  /c:
    get:
      parameters:
        - {name: x-key, in: header, schema: {type: string}}
        - {name: x-key, in: query, schema: {type: string}}
      responses: {'200': {description: ok}}
`)
	o, base := spec.Operations(doc)[0], "https://api.example"
	set := &credential.Set{API: "minha", Creds: []*credential.Credential{cred(doc, t, "k", base)}}
	in := Input{ByPlace: map[spec.Place][]string{{In: "header", Name: "x-key"}: {"VALOR-SECRETO"}}, Set: set, NoSecrets: true}
	req, _, err := Prepare(doc, o, base, in)
	if err == nil || req != nil || strings.Contains(err.Error(), "VALOR-SECRETO") || !strings.Contains(err.Error(), "credential header") {
		t.Errorf("NoSecrets: %v", err)
	}
	in.NoSecrets = false
	req, _, err = Prepare(doc, o, base, in)
	if err != nil || req.Header.Get("X-Key") != "VALOR-SECRETO" {
		t.Errorf("sem NoSecrets: %v", err)
	}
}
