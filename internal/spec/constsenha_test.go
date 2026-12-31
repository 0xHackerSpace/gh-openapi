package spec

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// T02 (SPEC-022-02, 04, 12, 13, 14, 15): chaves de senha nos valores do
// schema de campo objeto explodido, e quando o campo exige a senha.
func TestFormValueSecrets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "api.yaml")
	if err := os.WriteFile(path, []byte(`openapi: 3.1.0
info: {title: x, version: '1'}
paths: {}
components:
  schemas:
    Const: {type: object, properties: {user: {type: string}, password: {type: string}}, const: {user: u, password: S1}}
    SemSenha: {type: object, properties: {user: {type: string}, password: {type: string}}, const: {user: u, x: 1}}
    EnumTodo: {type: object, enum: [{user: u, password: S1}, {user: v, password: S2}]}
    EnumParte: {type: object, enum: [{user: u, password: S1}, {user: v}]}
    Caixa:
      type: object
      properties: {user: {type: string}}
      additionalProperties: true
      const: {user: u, Password: S1}
      example: {PASSWORD: S2}
      examples: [{Client_Secret: S3}]
      default: {client_SECRET: S4}
      enum: [{user: u, Password: S1}, {user: z}]
    Pin: {type: object, properties: {user: {type: string}, pin: {type: string, format: password}}, const: {user: u, pin: S1}}
    Nulavel: {anyOf: [{type: 'null'}, {type: object, const: {user: u, password: S1}}]}
    UmRamo: {oneOf: [{type: object, const: {user: u, password: S1}}, {type: object, properties: {user: {type: string}}}]}
    DoisRamos: {anyOf: [{type: object, const: {user: u, password: S1}}, {type: object, const: {user: v, password: S2}}]}
    Ciclo:
      type: object
      properties: {password: {type: string}}
      anyOf: [{$ref: '#/components/schemas/Ciclo'}, {type: object, const: {password: S1}}]
`), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	yes := true
	enc := &openapi3.Encoding{Style: "form", Explode: &yes}
	for _, c := range []struct {
		name           string
		keys, required []string
		vals           int
	}{
		{"Const", []string{"password"}, []string{"password"}, 0},
		{"SemSenha", nil, nil, 0},
		{"EnumTodo", []string{"password"}, []string{"password"}, 2},
		{"EnumParte", []string{"password"}, nil, 1},
		{"Caixa", []string{"Client_Secret", "PASSWORD", "Password", "client_SECRET"}, []string{"Password"}, 1},
		{"Pin", []string{"pin"}, []string{"pin"}, 0},
		{"Nulavel", []string{"password"}, nil, 0},
		{"UmRamo", []string{"password"}, nil, 0},
		{"DoisRamos", []string{"password"}, []string{"password"}, 0},
		{"Ciclo", []string{"password"}, nil, 0},
	} {
		got := FormValueSecrets(doc, enc, doc.Components.Schemas[c.name])
		if !slices.Equal(got.Keys, c.keys) || !slices.Equal(got.Required, c.required) || len(got.Values) != c.vals {
			t.Errorf("%s: %+v", c.name, got)
		}
		// Campo não explodido (3.1 sem encoding: vai como JSON num par) não muda.
		if got := FormValueSecrets(doc, nil, doc.Components.Schemas[c.name]); got.Keys != nil || got.Required != nil || got.Values != nil {
			t.Errorf("%s sem encoding: %+v", c.name, got)
		}
	}
	// Values: só os itens do enum (o que o validador 3.0 cita); const,
	// example, examples e default ficam de fora, para não esconder o motivo
	// de outro campo (issue #118).
	if got := FormValueSecrets(doc, enc, doc.Components.Schemas["Caixa"]); !slices.Equal(got.Values, []any{"S1"}) {
		t.Errorf("valores: %v", got.Values)
	}
}
