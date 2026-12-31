package invoke

import (
	"strings"
	"testing"
)

// T06 e T07 (SPEC-022-08, 11, 13): sob NoSecrets, campo cujo const exige a
// senha é recusado com qualquer valor, na ordem das chaves com a recusa de
// SPEC-017-47; o motivo que cita a senha do enum (3.0) some. Sem NoSecrets
// (a CLI), nada muda.
func TestConstSenhaNoSecrets(t *testing.T) {
	spec := func(v string) string {
		return `openapi: ` + v + `
info: {title: x, version: '1'}
paths:
  /a:
    post:
      requestBody:
        content:
          application/x-www-form-urlencoded:
            schema:
              type: object
              properties:
                creds: {type: object, properties: {user: {type: string}, password: {type: string}}, const: {user: u, password: SENHA-CONST-22}}
                parte: {type: object, properties: {user: {type: string}}, enum: [{user: u, password: 'SENHA-CONST-22"&<'}, {user: z}]}
                password: {type: string}
                client_secret: {type: string}
            encoding:
              creds: {style: form, explode: true}
              parte: {style: form, explode: true}
      responses: {'200': {description: ok}}
`
	}
	doc := loadDoc(t, spec("3.1.0"))
	o := mustFind(t, doc, "POST /a")
	for body, want := range map[string]string{
		`{"creds":{}}`:           "body/creds: this field only goes through the CLI (its allowed values carry a password); nothing was sent",
		`{"creds":[]}`:           "body/creds: this field only goes",
		`{"creds":null}`:         "body/creds: this field only goes",
		`{"creds":{"user":"u"}}`: "body/creds: this field only goes",
		`{"creds":{"user":"u","password":"SENHA-CONST-22"}}`: "body/creds: this field only goes",
		`{"creds":{"user":"u"},"password":"x"}`:              "body/creds: this field only goes",
		`{"creds":{"user":"u"},"client_secret":"x"}`:         "body/client_secret: password fields are not tool inputs",
	} {
		_, _, err := Prepare(doc, o, "http://x", Input{Body: []byte(body), NoSecrets: true})
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "SENHA-CONST") {
			t.Errorf("%s: %v", body, err)
		}
	}
	// A CLI envia o const com a senha, mascarada no que se mostra, e recusa o resto.
	req, sent, err := Prepare(doc, o, "http://x", Input{Body: []byte(`{"creds":{"user":"u","password":"SENHA-CONST-22"}}`)})
	if err != nil || string(sent) != "user=u&password=SENHA-CONST-22" {
		t.Fatalf("CLI: %q %v", sent, err)
	}
	if shown, _ := Shown(req); string(shown) != "user=u&password=***" {
		t.Errorf("mostrado: %q", shown)
	}
	if _, _, err := Prepare(doc, o, "http://x", Input{Body: []byte(`{"creds":{"user":"u"}}`)}); err == nil || !strings.Contains(err.Error(), "'const' failed") {
		t.Errorf("CLI diferente: %v", err)
	}
	// 3.0: o enum de objeto vai inteiro na mensagem do validador.
	doc = loadDoc(t, spec("3.0.3"))
	o = mustFind(t, doc, "POST /a")
	_, _, err = Prepare(doc, o, "http://x", Input{Body: []byte(`{"parte":{"user":"y"}}`), NoSecrets: true})
	if err == nil || strings.Contains(err.Error(), "SENHA-CONST") || !strings.Contains(err.Error(), "parte (body): the value does not match the schema (allowed values hidden: they carry a password)") {
		t.Errorf("tool 3.0: %v", err)
	}
	if _, _, err = Prepare(doc, o, "http://x", Input{Body: []byte(`{"parte":{"user":"y"}}`)}); err == nil || !strings.Contains(err.Error(), "value is not one of the allowed values") {
		t.Errorf("CLI 3.0: %v", err)
	}
}

// Issue #118, retrabalho 1: senha só em example ou default do objeto não
// entra no erro de validação, então não esconde o motivo de outro campo,
// mesmo quando o valor dela é trecho desse motivo ("integer").
func TestConstSenhaExemploNaoEscondeMotivo(t *testing.T) {
	for _, v := range []string{"3.0.3", "3.1.0"} {
		doc := loadDoc(t, `openapi: `+v+`
info: {title: x, version: '1'}
paths:
  /a:
    post:
      requestBody:
        content:
          application/x-www-form-urlencoded:
            schema:
              type: object
              properties:
                creds: {type: object, properties: {user: {type: string}}, example: {password: integer}, default: {client_secret: integer}}
                n: {type: integer}
            encoding:
              creds: {style: form, explode: true}
      responses: {'200': {description: ok}}
`)
		o := mustFind(t, doc, "POST /a")
		_, _, err := Prepare(doc, o, "http://x", Input{Body: []byte(`{"creds":{"user":"u"},"n":"abc"}`), NoSecrets: true})
		if err == nil || strings.Contains(err.Error(), "allowed values hidden") || !strings.Contains(err.Error(), "integer") {
			t.Errorf("%s: %v", v, err)
		}
	}
}
