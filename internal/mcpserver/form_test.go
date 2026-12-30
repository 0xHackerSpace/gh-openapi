package mcpserver

import (
	"encoding/json"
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
	if req, _ := body["required"].([]any); len(req) != 1 || req[0] != "username" {
		t.Errorf("required do body: %v", body["required"])
	}
	if req, _ := schemaOf(t, tok)["required"].([]any); len(req) != 1 || req[0] != "body" {
		t.Errorf("body obrigatório: %v", req)
	}
	for _, w := range []string{"Body application/x-www-form-urlencoded; charset=utf-8: give the fields as an object; sent form-encoded.",
		"Password field Password, client_secret, password: it is not a tool input; only the CLI sends it (gh openapi teste token create)."} {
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
