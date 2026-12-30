package mcpserver

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const formFixture = "../../testdata/form-31.yaml"

// SPEC-017-03, 08, 47, 48: schema da tool do corpo urlencoded sem os campos
// de senha, descrição com o formato e a frase da senha.
func TestFormToolSchema(t *testing.T) {
	cs, _ := conectar(t, formFixture, "http://x", nil, nil)
	ts := tools(t, cs)
	tok := ts["token_create"]
	body, _ := props(t, tok)["body"].(map[string]any)
	bp, _ := body["properties"].(map[string]any)
	for _, n := range []string{"password", "client_secret", "Password"} {
		if _, ok := bp[n]; ok {
			t.Errorf("campo de senha %s na tool", n)
		}
	}
	for _, n := range []string{"username", "passwd", "scope", "creds", "hint"} {
		if _, ok := bp[n]; !ok {
			t.Errorf("sem o campo %s", n)
		}
	}
	if b, _ := json.Marshal(schemaOf(t, tok)); strings.Contains(string(b), `"client_secret"`) || strings.Contains(string(b), `"Password"`) {
		t.Errorf("senha no schema (inclusive $defs): %s", b)
	}
	// Senha de objeto explodido também fica fora, sem mexer no resto do objeto.
	creds, _ := bp["creds"].(map[string]any)
	cp, _ := creds["properties"].(map[string]any)
	if _, ok := cp["password"]; ok || cp["user"] == nil {
		t.Errorf("creds na tool: %v", creds)
	}
	if req, _ := body["required"].([]any); len(req) != 1 || req[0] != "username" {
		t.Errorf("required do body: %v", body["required"])
	}
	if req, _ := schemaOf(t, tok)["required"].([]any); len(req) != 1 || req[0] != "body" {
		t.Errorf("body obrigatório: %v", req)
	}
	for _, w := range []string{"Body application/x-www-form-urlencoded; charset=utf-8: give the fields as an object; sent form-encoded.",
		"Password field Password, client_secret, creds/password, password: it is not a tool input; only the CLI sends it (gh openapi teste token create)."} {
		if !strings.Contains(tok.Description, w) {
			t.Errorf("descrição sem %q: %s", w, tok.Description)
		}
	}
	for name, tool := range ts {
		if strings.Contains(tool.Description, "unsupported format") && name != "texto_create" {
			t.Errorf("%s: %s", name, tool.Description)
		}
	}
	if d := ts["texto_create"].Description; !strings.Contains(d, "schema is not an object (string)") {
		t.Errorf("texto: %s", d)
	}
	// Senha aninhada obrigatória (em campo obrigatório) só roda pela CLI.
	if d := ts["sessao_create"].Description; !strings.Contains(d, "the password field auth/pin is required") {
		t.Errorf("sessao: %s", d)
	}
	sb, _ := props(t, ts["sessao_create"])["body"].(map[string]any)
	if b, _ := json.Marshal(sb); strings.Contains(string(b), `"pin"`) {
		t.Errorf("pin na tool: %s", b)
	}
	if d := ts["login_create"].Description; !strings.Contains(d, "This operation only runs on the CLI") || !strings.Contains(d, "gh openapi teste login create") {
		t.Errorf("login: %s", d)
	}
}

// SPEC-017-47 e 48: chave de senha recusada sem eco nem envio; senha
// obrigatória recusa toda chamada com o comando; sem senha, envia.
func TestFormToolChamada(t *testing.T) {
	a := novaAPI(t)
	cs, _ := conectar(t, formFixture, a.URL, nil, nil)
	for _, c := range []struct {
		tool string
		args string
		want string
	}{
		{"token_create", `{"body":{"username":"u","password":"` + sentinela + `"}}`, "body/password: password fields are not tool inputs"},
		{"token_create", `{"body":{"username":"u","PASSWORD":"` + sentinela + `"}}`, "body/PASSWORD: password fields are not tool inputs"},
		{"token_create", `{"body":{"username":"u","creds":{"password":"` + sentinela + `"}}}`, "body/creds/password: password fields are not tool inputs"},
		{"login_create", `{"body":{"user":"u"}}`, "This operation only runs on the CLI"},
		{"login_create", `{}`, "gh openapi teste login create"},
		{"sessao_create", `{"body":{"auth":{"user":"u"}}}`, "the password field auth/pin is required"},
		{"texto_create", `{}`, "schema is not an object"},
		{"cores_create", `{"body":{"mx":"a"}}`, `style "matrix" is not valid`},
	} {
		text, isErr := chamar(t, cs, c.tool, json.RawMessage(c.args))
		if !isErr || !strings.Contains(text, c.want) || !strings.Contains(text, "nothing was sent") || strings.Contains(text, sentinela) {
			t.Errorf("%s %s: %q", c.tool, c.args, text)
		}
	}
	if n := len(a.pedidos()); n != 0 {
		t.Fatalf("%d requisições recusadas foram enviadas", n)
	}
	text, isErr := chamar(t, cs, "token_create", json.RawMessage(`{"body":{"username":"u v","passwd":"x","creds":{"user":"k"}}}`))
	got := a.pedidos()
	if isErr || len(got) != 1 || got[0].Body != "user=k&passwd=x&username=u+v" || got[0].Header.Get("Content-Type") != "application/x-www-form-urlencoded; charset=utf-8" {
		t.Errorf("envio: %q %+v", text, got)
	}
}

// Retrabalho 2: a senha de objeto explodido não volta ao schema da tool por
// example, examples, default ou enum do objeto, e um ciclo (anyOf com $ref
// ao próprio componente) não derruba o servidor.
func TestFormSenhaAninhadaExemploECiclo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "api.yaml")
	if err := os.WriteFile(path, []byte(`openapi: 3.1.0
info: {title: x, version: '1'}
paths:
  /a:
    post:
      operationId: a
      requestBody:
        content:
          application/x-www-form-urlencoded:
            schema:
              type: object
              properties:
                creds:
                  type: object
                  properties: {password: {type: string}, user: {type: string}}
                  example: {user: u, password: SEGREDO-EX}
                  examples: [{user: u, password: SEGREDO-EXS}]
                  default: {user: u, password: SEGREDO-DEF}
                  enum: [{user: u, password: SEGREDO-ENUM}]
                ciclo: {$ref: '#/components/schemas/Creds'}
            encoding:
              creds: {style: form, explode: true}
              ciclo: {style: form, explode: true}
      responses: {'200': {description: ok}}
components:
  schemas:
    Creds:
      type: object
      properties: {password: {type: string}, user: {type: string}}
      anyOf: [{$ref: '#/components/schemas/Creds'}, {type: object}]
`), 0o600); err != nil {
		t.Fatal(err)
	}
	cs, _ := conectar(t, path, "http://x", nil, nil)
	tok := tools(t, cs)["a_create"]
	if tok == nil {
		t.Fatal("tool a_create ausente")
	}
	body, _ := props(t, tok)["body"].(map[string]any)
	bp, _ := body["properties"].(map[string]any)
	b, _ := json.Marshal(bp)
	if strings.Contains(string(b), "SEGREDO") || strings.Contains(string(b), `"password"`) {
		t.Errorf("senha no schema do body: %s", b)
	}
	if !strings.Contains(string(b), `"user"`) {
		t.Errorf("user sumiu: %s", b)
	}
	if !strings.Contains(tok.Description, "ciclo/password") || !strings.Contains(tok.Description, "creds/password") {
		t.Errorf("descrição: %s", tok.Description)
	}
}
