package spec

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

func writeSpec(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "spec.yaml")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadAbre31(t *testing.T) {
	doc, err := Load("../../testdata/openapi31.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if doc.OpenAPIMajorMinor() != "3.1" || len(Operations(doc)) != 2 {
		t.Errorf("versão %q, %d operações", doc.OpenAPI, len(Operations(doc)))
	}
}

func TestLoadRecusaVersao(t *testing.T) {
	cases := map[string]string{
		"2.0":   "swagger: \"2.0\"\ninfo: {title: x, version: \"1\"}\npaths: {}\n",
		"3.2.0": "openapi: 3.2.0\ninfo: {title: x, version: \"1\"}\npaths: {}\n",
	}
	for want, body := range cases {
		_, err := Load(writeSpec(t, body))
		if err == nil {
			t.Errorf("%s: esperava erro", want)
			continue
		}
		msg := err.Error()
		if !strings.Contains(msg, want) || strings.Contains(msg, "goroutine") || strings.Contains(msg, "panic") {
			t.Errorf("%s: mensagem %q", want, msg)
		}
	}
	if _, err := Load(writeSpec(t, "openapi: 3.0.3\ninfo: {title: x, version: \"1\"}\npaths: {}\n")); err != nil {
		t.Errorf("3.0.3 recusada: %v", err)
	}
}

func TestTypeName(t *testing.T) {
	str := &openapi3.SchemaRef{Value: &openapi3.Schema{Type: &openapi3.Types{"string"}}}
	null := &openapi3.SchemaRef{Value: &openapi3.Schema{Type: &openapi3.Types{"null"}}}
	cases := []struct {
		name string
		in   *openapi3.SchemaRef
		want string
	}{
		{"nil", nil, ""},
		{"simples", str, "string"},
		{"lista", &openapi3.SchemaRef{Value: &openapi3.Schema{Type: &openapi3.Types{"string", "null"}}}, "string|null"},
		{"anyOf", &openapi3.SchemaRef{Value: &openapi3.Schema{AnyOf: openapi3.SchemaRefs{str, null}}}, "string|null"},
		{"oneOf", &openapi3.SchemaRef{Value: &openapi3.Schema{OneOf: openapi3.SchemaRefs{null, str}}}, "null|string"},
		{"aninhado", &openapi3.SchemaRef{Value: &openapi3.Schema{AnyOf: openapi3.SchemaRefs{
			{Value: &openapi3.Schema{OneOf: openapi3.SchemaRefs{str}}}, null}}}, "string|null"},
		{"sem tipo", &openapi3.SchemaRef{Value: &openapi3.Schema{}}, ""},
	}
	for _, c := range cases {
		if got := TypeName(c.in); got != c.want {
			t.Errorf("%s: %q, esperava %q", c.name, got, c.want)
		}
	}
}

func TestWarnings(t *testing.T) {
	ctx := context.Background()
	doc, err := Load("../../testdata/openapi31.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if ws, total := Warnings(ctx, doc); len(ws) == 0 || total != len(ws) {
		t.Errorf("esperava ao menos um aviso: %q %d", ws, total)
	}

	// 7 caminhos, cada um com um exemplo inválido (a biblioteca junta erros por caminho).
	var b strings.Builder
	b.WriteString("openapi: 3.0.3\ninfo: {title: x, version: \"1\"}\npaths:\n")
	for i := range 7 {
		fmt.Fprintf(&b, "  /x%d:\n    get:\n      parameters:\n        - {name: p, in: query, schema: {type: integer}, example: abc}\n      responses: {\"200\": {description: ok}}\n", i)
	}
	doc, err = Load(writeSpec(t, b.String()))
	if err != nil {
		t.Fatal(err)
	}
	ws, total := Warnings(ctx, doc)
	if len(ws) != 5 || total != 7 {
		t.Fatalf("esperava 5 de 7, veio %d de %d: %q", len(ws), total, ws)
	}
	for _, w := range ws {
		if strings.Contains(w, "\n") {
			t.Errorf("aviso com mais de uma linha: %q", w)
		}
	}
}
