package invoke

import (
	"strings"
	"testing"
)

// allofCorpo é a spec de POST /a com o corpo urlencoded dado (YAML) e creds
// explodido em form.
func allofCorpo(version, schema string) string {
	return `openapi: ` + version + `
info: {title: x, version: '1'}
paths:
  /a:
    post:
      requestBody:
        content:
          application/x-www-form-urlencoded:
            schema:
` + schema + `
            encoding:
              creds: {style: form, explode: true}
      responses: {'200': {description: ok}}
components:
  schemas:
    Creds: {type: object, properties: {user: {type: string}}}
`
}

// T05 (SPEC-025-11, 12, 13): sob NoSecrets, a senha do enum de toda
// declaração de creds no corpo esconde o motivo, na 3.0 e na 3.1 que cai no
// validador legado ($ref e enum, sem const: decisão 4); creds não vira
// senha pelo ramo (decisão 3). Sem NoSecrets (a CLI), nada muda.
func TestAllofSenhaCorpoNoSecrets(t *testing.T) {
	for _, v := range []string{"3.0.3", "3.1.0"} {
		first, second := `{type: object, enum: [{user: z}]}`, `{type: object, enum: [{user: u, password: SENHA-ALLOF-25}, {user: v, password: 'SENHA-ALLOF-25"&<'}]}`
		if v == "3.1.0" {
			first, second = `{$ref: '#/components/schemas/Creds', enum: [{user: z}]}`, `{$ref: '#/components/schemas/Creds', enum: [{user: u, password: SENHA-ALLOF-25}, {user: v, password: 'SENHA-ALLOF-25"&<'}]}`
		}
		for nome, schema := range map[string]string{
			"dois allOf":   "              type: object\n              allOf: [{properties: {creds: " + first + "}}, {properties: {creds: " + second + "}}]",
			"topo e allOf": "              type: object\n              properties: {creds: " + first + "}\n              allOf: [{properties: {creds: " + second + "}}]",
			"anyOf":        "              type: object\n              anyOf: [{properties: {creds: " + first + "}}, {properties: {creds: " + second + "}}]",
			"oneOf":        "              type: object\n              oneOf: [{properties: {creds: " + first + "}}, {properties: {creds: " + second + "}}]",
			"fundo":        "              type: object\n              allOf: [{properties: {creds: " + first + "}}, {allOf: [{oneOf: [{properties: {creds: " + second + "}}]}]}]",
		} {
			doc := loadDoc(t, allofCorpo(v, schema))
			o := mustFind(t, doc, "POST /a")
			for _, body := range []string{`{"creds":{"user":"y"}}`, `{"creds":{"user":"z"}}`, `{"creds":null}`} {
				_, _, err := Prepare(doc, o, "http://x", Input{Body: []byte(body), NoSecrets: true})
				if err == nil && body != `{"creds":{"user":"y"}}` {
					continue // o valor bate com um ramo oneOf
				}
				if err == nil || strings.Contains(err.Error(), "SENHA-ALLOF") || strings.Contains(err.Error(), "only goes through the CLI") {
					t.Errorf("%s %s %s: %v", v, nome, body, err)
					continue
				}
				// anyOf: o validador só diz que nenhum ramo bate, sem o enum (guarda).
				if body == `{"creds":{"user":"y"}}` && nome != "anyOf" && !strings.Contains(err.Error(), "creds (body): the value does not match the schema (allowed values hidden: they carry a password)") {
					t.Errorf("%s %s: motivo %v", v, nome, err)
				}
			}
			// A CLI segue citando o enum inteiro (SPEC-025, fora de escopo).
			if nome == "anyOf" {
				continue
			}
			if _, _, err := Prepare(doc, o, "http://x", Input{Body: []byte(`{"creds":{"user":"y"}}`)}); err == nil || !strings.Contains(err.Error(), "SENHA-ALLOF-25") {
				t.Errorf("%s %s CLI: %v", v, nome, err)
			}
		}
	}
}

// T05 (decisão 5): a primeira declaração de creds, num ramo do corpo, exige
// a senha: a recusa "só CLI" de hoje continua.
func TestAllofSenhaPrimeiraDeclaracao(t *testing.T) {
	doc := loadDoc(t, allofCorpo("3.0.3", "              type: object\n              allOf: [{properties: {creds: {type: object, enum: [{user: u, password: SENHA-ALLOF-25}]}}}, {properties: {creds: {type: object, enum: [{user: z}]}}}]"))
	o := mustFind(t, doc, "POST /a")
	_, _, err := Prepare(doc, o, "http://x", Input{Body: []byte(`{"creds":{"user":"z"}}`), NoSecrets: true})
	if err == nil || !strings.Contains(err.Error(), "body/creds: this field only goes through the CLI") || strings.Contains(err.Error(), "SENHA-ALLOF") {
		t.Errorf("%v", err)
	}
}

// T05 (SPEC-025-14): senha só em example ou default do creds de um ramo do
// corpo não esconde o motivo do erro de outro campo que contém esse texto.
func TestAllofSenhaExemploNoRamoNaoEscondeMotivo(t *testing.T) {
	for _, v := range []string{"3.0.3", "3.1.0"} {
		doc := loadDoc(t, allofCorpo(v, "              type: object\n              properties: {creds: {$ref: '#/components/schemas/Creds'}, n: {type: integer}}\n"+
			"              allOf: [{properties: {creds: {example: {password: integer}, default: {client_secret: integer}}}}]"))
		o := mustFind(t, doc, "POST /a")
		_, _, err := Prepare(doc, o, "http://x", Input{Body: []byte(`{"creds":{"user":"u"},"n":"abc"}`), NoSecrets: true})
		if err == nil || strings.Contains(err.Error(), "allowed values hidden") || !strings.Contains(err.Error(), "integer") {
			t.Errorf("%s: %v", v, err)
		}
	}
}

// T11 (retrabalho do PR #128, achado 1): pin é de senha pelo format numa
// declaração de creds e o enum com ele está em outra, sem properties: o
// motivo do erro da tool é o de valores escondidos, sem a senha. Com o enum
// num ramo allOf dentro de oneOf do campo, todo item traz pin: só CLI.
func TestAllofSenhaPinOutraDeclaracao(t *testing.T) {
	pin := `{properties: {pin: {type: string, format: password}}}`
	hidden, cli := "allowed values hidden: they carry a password", "this field only goes through the CLI"
	for nome, c := range map[string]struct{ version, schema, want string }{
		"3.0 declarações": {"3.0.3", "              type: object\n              allOf: [{properties: {creds: {type: object, properties: {pin: {type: string, format: password}}}}}, {properties: {creds: {type: object, enum: [{pin: SENHA-ALLOF-25}]}}}]", hidden},
		"3.1 declarações": {"3.1.0", "              type: object\n              allOf: [{properties: {creds: {type: object, properties: {pin: {type: string, format: password}}}}}, {properties: {creds: {$ref: '#/components/schemas/Creds', enum: [{pin: SENHA-ALLOF-25}]}}}]", hidden},
		"3.0 ramo":        {"3.0.3", "              type: object\n              properties: {creds: {allOf: [{oneOf: [{allOf: [" + pin + ", {enum: [{pin: SENHA-ALLOF-25}]}]}]}]}}", cli},
	} {
		doc := loadDoc(t, allofCorpo(c.version, c.schema))
		o := mustFind(t, doc, "POST /a")
		_, _, err := Prepare(doc, o, "http://x", Input{Body: []byte(`{"creds":{"user":"y"}}`), NoSecrets: true})
		if err == nil || strings.Contains(err.Error(), "SENHA-ALLOF") || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", nome, err)
		}
	}
}

// T11 (retrabalho do PR #128, ressalva 2 do especialista): token de senha
// só na declaração ao lado do $ref (3.1): a tool recusa (a máscara da CLI
// está em cmd, TestAllofSenhaCLI).
func TestAllofSenhaTokenOuInvoke(t *testing.T) {
	spec := strings.Replace(allofCorpo("3.1.0", "              type: object\n              properties: {creds: {$ref: '#/components/schemas/CredsT', properties: {token: {type: string, format: password}}}}"),
		"components:\n  schemas:\n", "components:\n  schemas:\n    CredsT: {type: object, properties: {user: {type: string}, token: {type: string}}}\n", 1)
	doc := loadDoc(t, spec)
	o := mustFind(t, doc, "POST /a")
	if _, _, err := Prepare(doc, o, "http://x", Input{Body: []byte(`{"creds":{"token":"TOKEN-T11"}}`), NoSecrets: true}); err == nil || !strings.Contains(err.Error(), "body/creds/token: password fields are not tool inputs") {
		t.Errorf("tool: %v", err)
	}
}
