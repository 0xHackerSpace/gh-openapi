package invoke

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/spec"
)

// T03: Prepare com os headers ignorados e o header repetido só na caixa
// (SPEC-029-05, 07, 16, 17).
func TestPrepareIgnorados(t *testing.T) {
	doc := docDe(t, `openapi: 3.1.0
info: {title: x, version: '1'}
paths:
  /h:
    post:
      operationId: posth
      parameters:
        - {name: Accept, in: header, required: true, schema: {type: string, enum: [application/xml]}}
        - {name: Content-Type, in: header, required: true, schema: {type: string, enum: [text/plain]}}
        - {name: Authorization, in: header, required: true, schema: {type: string, pattern: '^Basic '}}
      requestBody: {content: {application/json: {schema: {type: object}}, text/plain: {schema: {type: string}}}}
      responses: {'200': {description: ok}}
  /p:
    parameters:
      - {name: X-A, in: header, schema: {type: string, enum: [a]}}
    get:
      operationId: getp
      parameters:
        - {name: x-a, in: header, schema: {type: integer}}
      responses: {'200': {description: ok}}
  /m:
    get:
      operationId: getm
      parameters:
        - {name: X-A, in: header, schema: {type: string, enum: ['1', '2']}}
        - {name: x-a, in: header, required: true, schema: {type: integer}}
      responses: {'200': {description: ok}}
`)
	op := func(id string) spec.Operation {
		o, err := spec.Find(doc, id)
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	// Content-Type do corpo; os três required ausentes não recusam.
	req, _, err := Prepare(doc, op("posth"), "http://x", Input{Body: []byte(`{}`)})
	if err != nil || req.Header.Get("Content-Type") != "application/json" || req.Header.Get("Accept") != "" || req.Header.Get("Authorization") != "" {
		t.Fatalf("posth: %v %v", err, req)
	}
	// O valor pelo nome do header ignorado não existe na operação.
	if _, _, err := Prepare(doc, op("posth"), "http://x", Input{Body: []byte(`{}`), Params: map[string][]string{"Content-Type": {"text/plain"}}}); err == nil {
		t.Error("posth com Content-Type por nome enviado")
	}
	// 16: só o x-a da operação, conferido só contra o integer.
	for v, ok := range map[string]bool{"7": true, "a": false} {
		for _, in := range []Input{{Params: map[string][]string{"x-a": {v}}}, {Header: http.Header{"X-A": {v}}}} {
			req, _, err := Prepare(doc, op("getp"), "http://x", in)
			if ok != (err == nil) || ok && req.Header.Get("X-A") != v {
				t.Errorf("getp %s %+v: %v", v, in, err)
			}
		}
	}
	// 17: um só, X-A, conferido contra os dois, required juntado.
	for v, ok := range map[string]bool{"1": true, "3": false, "a": false} {
		_, _, err := Prepare(doc, op("getm"), "http://x", Input{Params: map[string][]string{"X-A": {v}}})
		if ok != (err == nil) {
			t.Errorf("getm %s: %v", v, err)
		}
	}
	_, _, err = Prepare(doc, op("getm"), "http://x", Input{})
	var ve *ValidationError
	if !errors.As(err, &ve) || len(ve.Problems) != 1 || ve.Problems[0].Name != "X-A" || ve.Problems[0].Reason != "required and missing" {
		t.Errorf("getm sem o header: %v", err)
	}
}

// T03: o pattern que a extensão não confere, no segundo do mesmo nível,
// também avisa (SPEC-029-17).
func TestPatternDoMesmoNivel(t *testing.T) {
	doc := docDe(t, `openapi: 3.1.0
info: {title: x, version: '1'}
paths:
  /m:
    get:
      operationId: getm
      parameters:
        - {name: X-A, in: header, schema: {type: string}}
        - {name: x-a, in: header, schema: {type: string, pattern: '^(?!z)'}}
      responses: {'200': {description: ok}}
`)
	op, _ := spec.Find(doc, "getm")
	req, _, err := Prepare(doc, op, "http://x", Input{Params: map[string][]string{"X-A": {"a"}}})
	if err != nil || len(Warnings(req)) != 1 || !strings.Contains(Warnings(req)[0], "was not checked") {
		t.Errorf("%v %v", err, Warnings(req))
	}
}
