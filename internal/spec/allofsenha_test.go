package spec

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// allofDoc carrega uma spec com os componentes dados e o campo de cada
// caso como propriedade de Holder (o $ref com irmãos da 3.1 só vira allOf
// fora de components.schemas de topo).
func allofDoc(t *testing.T, version, holder string) *openapi3.T {
	t.Helper()
	path := filepath.Join(t.TempDir(), "api.yaml")
	if err := os.WriteFile(path, []byte(`openapi: `+version+`
info: {title: x, version: '1'}
paths: {}
components:
  schemas:
    Creds: {type: object, properties: {user: {type: string}, password: {type: string}}}
    CredsU: {type: object, properties: {user: {type: string}}}
    CredsReq: {type: object, required: [password], properties: {user: {type: string}, password: {type: string}}}
    CicloA:
      allOf: [{$ref: '#/components/schemas/CicloA'}, {const: {password: S1}}]
    CicloO:
      type: object
      properties: {password: {type: string}}
      oneOf: [{$ref: '#/components/schemas/CicloO'}, {required: [password]}]
    Holder:
      type: object
      properties:
`+holder), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// T02 (SPEC-025-01 a 10): chaves de senha nos ramos allOf do campo, em
// qualquer profundidade, e basta um ramo allOf exigir a senha.
func TestFormValueSecretsAllOf(t *testing.T) {
	doc := allofDoc(t, "3.1.0", `        refConst: {$ref: '#/components/schemas/Creds', const: {user: u, password: S1}}
        refConstU: {$ref: '#/components/schemas/CredsU', const: {user: u, password: S1}}
        refEnumTodo: {$ref: '#/components/schemas/Creds', enum: [{user: u, password: S1}, {user: v, password: S2}]}
        refEnumParte: {$ref: '#/components/schemas/Creds', enum: [{user: u, password: S1}, {user: z}]}
        refSemSenha: {$ref: '#/components/schemas/Creds', const: {user: u}}
        allOfConst: {allOf: [{$ref: '#/components/schemas/CredsU'}, {const: {user: u, password: S1}}]}
        allOfEnum: {allOf: [{$ref: '#/components/schemas/Creds'}, {enum: [{user: u, password: S1}]}]}
        nulavel: {anyOf: [{type: 'null'}, {type: object, allOf: [{$ref: '#/components/schemas/Creds'}, {const: {user: u, password: S1}}]}]}
        oneOfUm: {allOf: [{$ref: '#/components/schemas/Creds'}, {oneOf: [{const: {user: u, password: S1}}, {properties: {user: {type: string}}}]}]}
        oneOfDois: {allOf: [{$ref: '#/components/schemas/Creds'}, {oneOf: [{const: {user: u, password: S1}}, {const: {user: v, password: S2}}]}]}
        anyOfSobreAllOf: {anyOf: [{allOf: [{const: {user: u, password: S1}}]}, {allOf: [{enum: [{user: v, password: S2}]}]}]}
        caixa:
          allOf:
            - {$ref: '#/components/schemas/CredsU'}
            - example: {user: u, Password: S2}
              examples: [{PASSWORD: S3}]
              default: {Client_Secret: S4}
              enum: [{user: u, pAssword: S1}, {user: z}]
        caixaConst: {allOf: [{$ref: '#/components/schemas/CredsU'}, {const: {user: u, client_SECRET: S1}}]}
        pinIrmao: {allOf: [{properties: {user: {type: string}, pin: {type: string, format: password}}}, {const: {user: u, pin: S1}}]}
        ciclo: {$ref: '#/components/schemas/CicloA'}
        semAllOf: {type: object, properties: {user: {type: string}}, const: {user: u, password: S1}}
`)
	yes := true
	enc := &openapi3.Encoding{Style: "form", Explode: &yes}
	props := doc.Components.Schemas["Holder"].Value.Properties
	for _, c := range []struct {
		name           string
		keys, required []string
		vals           int
	}{
		{"refConst", []string{"password"}, []string{"password"}, 0},
		{"refConstU", []string{"password"}, []string{"password"}, 0},
		{"refEnumTodo", []string{"password"}, []string{"password"}, 2},
		{"refEnumParte", []string{"password"}, nil, 1},
		{"refSemSenha", nil, nil, 0},
		{"allOfConst", []string{"password"}, []string{"password"}, 0},
		{"allOfEnum", []string{"password"}, []string{"password"}, 1},
		{"nulavel", []string{"password"}, nil, 0},
		{"oneOfUm", []string{"password"}, nil, 0},
		{"oneOfDois", []string{"password"}, []string{"password"}, 0},
		{"anyOfSobreAllOf", []string{"password"}, []string{"password"}, 1},
		{"caixa", []string{"Client_Secret", "PASSWORD", "Password", "pAssword"}, nil, 1},
		{"caixaConst", []string{"client_SECRET"}, []string{"client_SECRET"}, 0},
		{"pinIrmao", []string{"pin"}, []string{"pin"}, 0},
		{"ciclo", []string{"password"}, []string{"password"}, 0},
		{"semAllOf", []string{"password"}, []string{"password"}, 0},
	} {
		s := props[c.name]
		if s == nil {
			t.Fatalf("%s ausente", c.name)
		}
		got := FormValueSecrets(doc, enc, s)
		if !slices.Equal(got.Keys, c.keys) || !slices.Equal(got.Required, c.required) || len(got.Values) != c.vals {
			t.Errorf("%s: %+v", c.name, got)
		}
		if got := FormValueSecrets(doc, nil, s); got.Keys != nil || got.Required != nil || got.Values != nil {
			t.Errorf("%s sem encoding: %+v", c.name, got)
		}
	}
	// 3.0: allOf escrito à mão com o enum (SPEC-025-05); o $ref com irmãos
	// não se aplica.
	doc = allofDoc(t, "3.0.3", `        allOfEnum: {allOf: [{$ref: '#/components/schemas/Creds'}, {enum: [{user: u, password: S1}, {user: v, password: S2}]}]}
        refConst: {$ref: '#/components/schemas/Creds'}
`)
	props = doc.Components.Schemas["Holder"].Value.Properties
	if got := FormValueSecrets(doc, enc, props["allOfEnum"]); !slices.Equal(got.Required, []string{"password"}) || len(got.Values) != 2 {
		t.Errorf("3.0 allOfEnum: %+v", got)
	}
	if got := FormValueSecrets(doc, enc, props["refConst"]); got.Keys != nil || got.Required != nil {
		t.Errorf("3.0 ref: %+v", got)
	}
}

// T02 (SPEC-025-09, 10, decisão 6): propriedade de senha declarada num ramo
// allOf do campo, e o required de qualquer ramo.
func TestFormSecretPropsAllOf(t *testing.T) {
	doc := allofDoc(t, "3.1.0", `        ramo: {allOf: [{$ref: '#/components/schemas/Creds'}]}
        ramoReq: {allOf: [{$ref: '#/components/schemas/CredsReq'}]}
        refRequired: {$ref: '#/components/schemas/Creds', required: [password]}
        fundo: {allOf: [{allOf: [{$ref: '#/components/schemas/Creds'}]}, {required: [password]}]}
        semSenha: {allOf: [{$ref: '#/components/schemas/CredsU'}]}
        nulavel: {anyOf: [{type: 'null'}, {allOf: [{$ref: '#/components/schemas/CredsReq'}]}]}
        topo: {type: object, required: [password], properties: {password: {type: string}}, allOf: [{properties: {password: {type: integer}, client_secret: {type: string}}}]}
        ciclo: {$ref: '#/components/schemas/CicloA'}
`)
	yes := true
	enc := &openapi3.Encoding{Style: "form", Explode: &yes}
	props := doc.Components.Schemas["Holder"].Value.Properties
	for _, c := range []struct {
		name          string
		all, required []string
	}{
		{"ramo", []string{"password"}, nil},
		{"ramoReq", []string{"password"}, []string{"password"}},
		{"refRequired", []string{"password"}, []string{"password"}},
		{"fundo", []string{"password"}, []string{"password"}},
		{"semSenha", nil, nil},
		{"nulavel", []string{"password"}, []string{"password"}},
		{"topo", []string{"client_secret", "password"}, []string{"password"}},
		{"ciclo", nil, nil},
	} {
		all, req := FormSecretProps(doc, enc, props[c.name])
		if !slices.Equal(all, c.all) || !slices.Equal(req, c.required) {
			t.Errorf("%s: %v %v", c.name, all, req)
		}
		if all, req := FormSecretProps(doc, nil, props[c.name]); all != nil || req != nil {
			t.Errorf("%s sem encoding: %v %v", c.name, all, req)
		}
	}
}

// T12 (retrabalho 2 do PR #128, decisão 10): todo ramo anyOf/oneOf exige a
// senha (também por allOf dentro do ramo, fora o ramo null): é exigida;
// só alguns ramos, não; ciclo por oneOf termina sem exigir.
func TestFormSecretPropsTodosRamos(t *testing.T) {
	doc := allofDoc(t, "3.1.0", `        todosOneOf: {$ref: '#/components/schemas/Creds', oneOf: [{required: [password]}, {required: [password, user]}]}
        todosAnyOf: {$ref: '#/components/schemas/Creds', anyOf: [{required: [password]}, {required: [password, user]}]}
        allOfNoRamo: {$ref: '#/components/schemas/Creds', oneOf: [{allOf: [{required: [password]}]}, {required: [password]}]}
        aninhado: {$ref: '#/components/schemas/Creds', oneOf: [{anyOf: [{required: [password]}, {required: [password, user]}]}, {required: [password]}]}
        ouNull: {type: [object, 'null'], properties: {password: {type: string}}, anyOf: [{required: [password]}, {required: [password, user]}, {type: 'null'}]}
        alguns: {$ref: '#/components/schemas/Creds', oneOf: [{required: [password]}, {required: [user]}]}
        soNull: {type: [object, 'null'], properties: {password: {type: string}}, anyOf: [{type: 'null'}]}
        ciclo: {$ref: '#/components/schemas/CicloO'}
`)
	yes := true
	enc := &openapi3.Encoding{Style: "form", Explode: &yes}
	props := doc.Components.Schemas["Holder"].Value.Properties
	for _, c := range []struct {
		name string
		req  []string
	}{
		{"todosOneOf", []string{"password"}},
		{"todosAnyOf", []string{"password"}},
		{"allOfNoRamo", []string{"password"}},
		{"aninhado", []string{"password"}},
		{"ouNull", []string{"password"}},
		{"alguns", nil},
		{"soNull", nil},
		{"ciclo", nil},
	} {
		all, req := FormSecretProps(doc, enc, props[c.name])
		if !slices.Equal(all, []string{"password"}) || !slices.Equal(req, c.req) {
			t.Errorf("%s: %v %v", c.name, all, req)
		}
	}
}
