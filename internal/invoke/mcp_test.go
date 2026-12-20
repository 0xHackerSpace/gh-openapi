package invoke

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/spec"
)

const mcpFixture = "../../testdata/mcp.yaml"

// O aviso de pattern é da chamada: sai em toda chamada que usa o pattern,
// também na segunda e quando a validação recusa outro campo (SPEC-004-27).
func TestAvisoDePatternPorChamada(t *testing.T) {
	doc, o := op(t, mcpFixture, "listItems")
	for i := 0; i < 2; i++ {
		req, _, err := Prepare(doc, o, "http://x", Input{Params: map[string][]string{"code": {"abc"}}})
		if err != nil {
			t.Fatal(err)
		}
		if w := Warnings(req); len(w) != 1 || !strings.Contains(w[0], "não foi conferido") {
			t.Errorf("chamada %d: avisos %v", i+1, w)
		}
	}
	_, _, err := Prepare(doc, o, "http://x", Input{Params: map[string][]string{"code": {"abc"}, "q": {"longo demais"}}})
	var ve *ValidationError
	if !errors.As(err, &ve) || len(ve.Warnings) != 1 || !strings.Contains(ve.Warnings[0], "não foi conferido") {
		t.Errorf("recusa sem o aviso: %v", err)
	}
	// Sem usar o parâmetro com o pattern, sem aviso.
	req, _, err := Prepare(doc, o, "http://x", Input{Params: map[string][]string{"q": {"a"}}})
	if err != nil || len(Warnings(req)) != 0 {
		t.Errorf("aviso sem o pattern: %v %v", err, Warnings(req))
	}
	// No corpo, o pattern do schema também avisa a cada chamada.
	doc, c := op(t, mcpFixture, "createItem")
	for i := 0; i < 2; i++ {
		req, _, err := Prepare(doc, c, "http://x", Input{Body: []byte(`{"name":"a"}`)})
		if err != nil || len(Warnings(req)) != 1 {
			t.Errorf("corpo, chamada %d: %v %v", i+1, err, Warnings(req))
		}
	}
}

// readOnly obrigatório sob allOf, anyOf e oneOf não bloqueia; o comum
// segue exigido (SPEC-004-32). O tipo com null leva ao validador 2020-12.
func TestReadOnlySobComposicao(t *testing.T) {
	for _, comp := range []string{"allOf", "anyOf", "oneOf"} {
		doc := loadDoc(t, `openapi: 3.1.0
info: {title: x, version: '1'}
paths:
  /x:
    post:
      requestBody:
        content:
          application/json:
            schema:
              `+comp+`:
                - type: object
                  required: [id, name]
                  properties:
                    id: {type: [integer, 'null'], readOnly: true}
                    name: {type: string}
      responses: {'200': {description: ok}}
`)
		so := spec.Operations(doc)[0]
		if _, _, err := Prepare(doc, so, "http://x", Input{Body: []byte(`{"name":"a"}`)}); err != nil {
			t.Errorf("%s: readOnly ausente recusado: %v", comp, err)
		}
		_, _, err := Prepare(doc, so, "http://x", Input{Body: []byte(`{"id":1}`)})
		problema(t, err, "body", "name", "missing")
	}
}

// Query ["array", "null"] aceita valor válido e recusa inválido
// (SPEC-004-31).
func TestQueryArrayOuNull(t *testing.T) {
	doc, o := op(t, mcpFixture, "listItems")
	req, _, err := Prepare(doc, o, "http://x", Input{Params: map[string][]string{"tagIds": {"1", "2"}}})
	if err != nil {
		t.Fatal(err)
	}
	if req.URL.RawQuery != "tagIds=1&tagIds=2" {
		t.Errorf("query: %s", req.URL.RawQuery)
	}
	_, _, err = Prepare(doc, o, "http://x", Input{Params: map[string][]string{"tagIds": {"x"}}})
	problema(t, err, "query", "tagIds", "")
	// A spec não é alterada pela cópia.
	if p := o.Params.GetByInAndName("query", "tagIds"); !p.Schema.Value.Type.Includes("null") {
		t.Error("o tipo da spec perdeu o null")
	}
}

// Inteiro acima de 2^53 vai com os mesmos dígitos (SPEC-004-33).
func TestInteiroGrande(t *testing.T) {
	doc, o := op(t, mcpFixture, "listItems")
	_, c := op(t, mcpFixture, "createItem")
	for _, n := range []string{"9007199254740993", "9223372036854775807"} {
		req, _, err := Prepare(doc, o, "http://x", Input{Params: map[string][]string{"n": {n}}})
		if err != nil || req.URL.RawQuery != "n="+n {
			t.Errorf("query %s: %v %v", n, err, req)
		}
		body := `{"name":"a","n":` + n + `}`
		req, sent, err := Prepare(doc, c, "http://x", Input{Body: []byte(body)})
		if err != nil || string(sent) != body {
			t.Fatalf("corpo %s: %v %s", n, err, sent)
		}
		if b, _ := io.ReadAll(req.Body); string(b) != body {
			t.Errorf("corpo da requisição: %s", b)
		}
	}
}
