package mcpserver

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// constSenha é o sentinela de senha da SPEC-022.
const constSenha = "SENHA-CONST-22"

// constSpec grava uma spec com o corpo urlencoded de POST /a: o campo nome e
// o campo creds com o schema dado (JSON), explodido em form quando explode;
// creds é obrigatório quando req. comps vai em components.schemas.
func constSpec(t *testing.T, version, creds string, req, explode bool, comps string) string {
	t.Helper()
	r, enc := "", ""
	if req {
		r = "\n              required: [creds]"
	}
	if explode {
		enc = "\n            encoding:\n              creds: {style: form, explode: true}"
	}
	c := ""
	if comps != "" {
		c = "\ncomponents:\n  schemas:\n" + comps
	}
	path := filepath.Join(t.TempDir(), "api.yaml")
	if err := os.WriteFile(path, []byte(`openapi: `+version+`
info: {title: x, version: '1'}
paths:
  /a:
    post:
      operationId: a
      requestBody:
        required: true
        content:
          application/x-www-form-urlencoded:
            schema:
              type: object`+r+`
              properties:
                nome: {type: string}
                creds: `+creds+enc+`
      responses: {'200': {description: ok}}`+c+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// semConstSenha confere que nenhum pedaço do sentinela aparece.
func semConstSenha(t *testing.T, what string, ss ...string) {
	t.Helper()
	for _, s := range ss {
		if strings.Contains(s, "SENHA-CONST") || strings.Contains(s, "CONST-22") {
			t.Errorf("%s: senha em %q", what, s)
		}
	}
}

// toolJSON é o JSON inteiro da tool a_create em tools/list (schema com
// $defs e descrição).
func toolJSON(t *testing.T, path string) (string, map[string]any) {
	t.Helper()
	cs, _ := conectar(t, path, "http://x", nil, nil)
	tool := tools(t, cs)["a_create"]
	if tool == nil {
		t.Fatal("tool a_create ausente")
	}
	b, _ := json.Marshal(tool)
	return string(b), schemaOf(t, tool)
}

// T01 (SPEC-022-05): caracterização escrita antes da mudança. const sem
// chave de senha, com e sem propriedade de senha declarada, inline e por
// $ref, e campo não explodido com a senha no const: o schema da tool é o da
// main em 3e5468d.
func TestConstSenhaCaracterizacao(t *testing.T) {
	for _, c := range []struct {
		nome, creds, comps string
		explode            bool
		want               string
	}{
		{"com senha declarada", `{"type":"object","properties":{"user":{"type":"string"},"password":{"type":"string"}},"const":{"user":"u","x":1}}`, "", true,
			`{"const":{"user":"u","x":1},"properties":{"user":{"type":"string"}},"type":"object"}`},
		{"sem senha declarada", `{"type":"object","properties":{"user":{"type":"string"}},"const":{"user":"u","x":1}}`, "", true,
			`{"const":{"user":"u","x":1},"properties":{"user":{"type":"string"}},"type":"object"}`},
		{"ref com senha declarada", `{"$ref":"#/components/schemas/Creds"}`,
			`    Creds: {"type":"object","properties":{"user":{"type":"string"},"password":{"type":"string"}},"const":{"user":"u","x":1}}`, true,
			`{"const":{"user":"u","x":1},"properties":{"user":{"type":"string"}},"type":"object"}`},
		{"ref sem senha declarada", `{"$ref":"#/components/schemas/Creds"}`,
			`    Creds: {"type":"object","properties":{"user":{"type":"string"}},"const":{"user":"u","x":1}}`, true,
			`{"$ref":"#/$defs/Creds"}`},
		{"não explodido", `{"type":"object","properties":{"user":{"type":"string"},"password":{"type":"string"}},"const":{"user":"u","password":"` + constSenha + `"}}`, "", false,
			`{"const":{"password":"` + constSenha + `","user":"u"},"properties":{"password":{"type":"string"},"user":{"type":"string"}},"type":"object"}`},
	} {
		for _, req := range []bool{true, false} {
			_, s := toolJSON(t, constSpec(t, "3.1.0", c.creds, req, c.explode, c.comps))
			body, _ := s["properties"].(map[string]any)["body"].(map[string]any)
			bp, _ := body["properties"].(map[string]any)
			got, _ := json.Marshal(bp["creds"])
			if string(got) != c.want {
				t.Errorf("%s (obrigatório %v): %s", c.nome, req, got)
			}
			if c.nome == "ref sem senha declarada" {
				if d, _ := json.Marshal(s["$defs"]); string(d) != `{"Creds":{"const":{"user":"u","x":1},"properties":{"user":{"type":"string"}},"type":"object"}}` {
					t.Errorf("$defs: %s", d)
				}
			}
			if d := s["$defs"]; d != nil && c.nome != "ref sem senha declarada" {
				t.Errorf("%s: $defs inesperado %v", c.nome, d)
			}
		}
	}
}

// credsOf é o schema de creds no body da tool, ou nil, e o required do body.
func credsOf(s map[string]any) (map[string]any, []any) {
	body, _ := s["properties"].(map[string]any)["body"].(map[string]any)
	bp, _ := body["properties"].(map[string]any)
	c, _ := bp["creds"].(map[string]any)
	req, _ := body["required"].([]any)
	return c, req
}

// Valores com a senha que os casos usam.
var (
	comSenha  = `{"user":"u","password":"` + constSenha + `"}`
	comSenha2 = `{"user":"v","password":"` + constSenha + `-2"}`
	objeto    = `"type":"object","properties":{"user":{"type":"string"},"password":{"type":"string"}}`
)

// T04, T05 e T06 (SPEC-022-01, 03, 04, 06, 07, 08, 11, 12, 15): const, enum
// em todo item ou const em todo ramo com a senha: creds fica fora da tool;
// obrigatório, a operação só roda pela CLI; opcional, a tool envia sem ele e
// recusa a chamada que o traz. Nenhum resultado traz o sentinela.
func TestConstSenhaCampoSenha(t *testing.T) {
	for _, c := range []struct{ nome, creds, comps string }{
		{"const", `{` + objeto + `,"const":` + comSenha + `}`, ""},
		{"enum", `{` + objeto + `,"enum":[` + comSenha + `,` + comSenha2 + `]}`, ""},
		{"oneOf", `{"oneOf":[{"type":"object","const":` + comSenha + `},{"type":"object","const":` + comSenha2 + `}]}`, ""},
		{"anyOf", `{"anyOf":[{"type":"object","const":` + comSenha + `},{"type":"object","const":` + comSenha2 + `}]}`, ""},
		{"ref", `{"$ref":"#/components/schemas/Creds"}`, `    Creds: {` + objeto + `,"const":` + comSenha + `}`},
		{"caixa", `{"type":"object","properties":{"user":{"type":"string"}},"additionalProperties":true,"const":{"user":"u","PASSWORD":"` + constSenha + `"}}`, ""},
	} {
		for _, req := range []bool{true, false} {
			a := novaAPI(t)
			path := constSpec(t, "3.1.0", c.creds, req, true, c.comps)
			cs, _ := conectar(t, path, a.URL, nil, nil)
			tool := tools(t, cs)["a_create"]
			if tool == nil {
				t.Fatalf("%s: tool ausente em tools/list", c.nome)
			}
			all, _ := json.Marshal(tool)
			semConstSenha(t, c.nome+" tools/list", string(all))
			if creds, _ := credsOf(schemaOf(t, tool)); creds != nil {
				t.Errorf("%s (obrigatório %v): creds na tool: %v", c.nome, req, creds)
			}
			if b, _ := json.Marshal(tool.InputSchema); strings.Contains(strings.ToLower(string(b)), "password") {
				t.Errorf("%s: chave de senha no schema: %s", c.nome, b)
			}
			key := "creds/password"
			if c.nome == "caixa" {
				key = "creds/PASSWORD"
			}
			d := tool.Description
			if !strings.Contains(d, key) || req != strings.Contains(d, "This operation only runs on the CLI") || !strings.Contains(d, "gh openapi teste a create") ||
				req == strings.Contains(d, "Field creds: only the CLI sends it; the tool sends without it.") || strings.Count(d, key) != 1 {
				t.Errorf("%s (obrigatório %v): descrição %q", c.nome, req, d)
			}
			for _, args := range []string{`{}`, `{"body":{"nome":"n"}}`, `{"body":{"creds":{"user":"u"}}}`, `{"body":{"creds":{"user":"x","password":"zz"}}}`,
				`{"body":{"creds":{}}}`, `{"body":{"creds":[]}}`, `{"body":{"creds":null}}`, `{"body":{"nome":"n","creds":` + comSenha + `}}`} {
				text, isErr := chamar(t, cs, "a_create", json.RawMessage(args))
				semConstSenha(t, c.nome+" "+args, text)
				switch {
				case req:
					if !isErr || !strings.Contains(text, "This operation only runs on the CLI") || !strings.Contains(text, key) || !strings.Contains(text, "gh openapi teste a create") {
						t.Errorf("%s obrigatório %s: %q", c.nome, args, text)
					}
				case strings.Contains(args, "creds"):
					if !isErr || !strings.Contains(text, "body/creds: this field only goes through the CLI") || !strings.Contains(text, "nothing was sent") {
						t.Errorf("%s opcional %s: %q", c.nome, args, text)
					}
				}
			}
			got := a.pedidos()
			if req && len(got) != 0 || !req && (len(got) != 1 || got[0].Body != "nome=n") {
				t.Errorf("%s (obrigatório %v): requisições %+v", c.nome, req, got)
			}
		}
	}
}

// T04 e T06 (SPEC-022-02, 03, 04, 08, 13, 14): senha só em parte dos
// valores: a chave sai deles, creds segue na tool, a operação não fica só
// na CLI, e o erro de validação não traz o sentinela.
func TestConstSenhaParcial(t *testing.T) {
	for _, c := range []struct {
		nome, creds, comps, version string
		check                       func(creds map[string]any) bool
	}{
		{"nulável anyOf", `{"anyOf":[{"type":"null"},{` + objeto + `,"const":` + comSenha + `}]}`, "", "3.1.0", ramoConst(1, "anyOf")},
		{"nulável oneOf", `{"oneOf":[{` + objeto + `,"const":` + comSenha + `},{"type":"null"}]}`, "", "3.1.0", ramoConst(0, "oneOf")},
		{"nulável ref", `{"$ref":"#/components/schemas/Creds"}`, `    Creds: {"anyOf":[{"type":"null"},{` + objeto + `,"const":` + comSenha + `}]}`, "3.1.0", ramoConst(1, "anyOf")},
		{"enum parcial", `{` + objeto + `,"enum":[` + comSenha + `,{"user":"z"}]}`, "", "3.1.0", enumParcial},
		{"enum parcial 3.0", `{` + objeto + `,"enum":[{"user":"u","password":"` + constSenha + `\"&<"},{"user":"z"}]}`, "", "3.0.3", enumParcial},
		{"um ramo oneOf", `{"oneOf":[{"type":"object","const":` + comSenha + `},{"type":"object","properties":{"user":{"type":"string"}},"required":["user"]}]}`, "", "3.1.0", umRamo("oneOf")},
		{"um ramo anyOf", `{"anyOf":[{"type":"object","const":` + comSenha + `},{"type":"object","properties":{"user":{"type":"string"}},"required":["user"]}]}`, "", "3.1.0", umRamo("anyOf")},
		{"caixa sem const", `{"type":"object","properties":{"user":{"type":"string"}},"additionalProperties":true,` +
			`"example":{"user":"u","Password":"` + constSenha + `"},"examples":[{"user":"u","PASSWORD":"` + constSenha + `"}],` +
			`"default":{"user":"u","Client_Secret":"` + constSenha + `"},"enum":[{"user":"u","pAssword":"` + constSenha + `"},{"user":"z"}]}`, "", "3.1.0", enumParcial},
	} {
		for _, req := range []bool{true, false} {
			a := novaAPI(t)
			cs, _ := conectar(t, constSpec(t, c.version, c.creds, req, true, c.comps), a.URL, nil, nil)
			tool := tools(t, cs)["a_create"]
			if tool == nil {
				t.Fatalf("%s: tool ausente", c.nome)
			}
			all, _ := json.Marshal(tool)
			semConstSenha(t, c.nome+" tools/list", string(all))
			s := schemaOf(t, tool)
			if b, _ := json.Marshal(s); strings.Contains(strings.ToLower(string(b)), "password") || strings.Contains(strings.ToLower(string(b)), "secret") {
				t.Errorf("%s: chave de senha no schema: %s", c.nome, b)
			}
			creds, breq := credsOf(s)
			if creds == nil || !c.check(creds) || req != (len(breq) == 1 && breq[0] == "creds") {
				t.Errorf("%s (obrigatório %v): creds %v, required %v", c.nome, req, creds, breq)
			}
			if strings.Contains(tool.Description, "only runs on the CLI") || strings.Contains(tool.Description, "Field creds") {
				t.Errorf("%s: descrição %q", c.nome, tool.Description)
			}
			// Valores que não batem com o schema: o erro de validação não traz o
			// sentinela. No caso de um ramo, os dois primeiros batem com o ramo sem senha.
			for _, args := range []string{`{"body":{"creds":{"user":"u"}}}`, `{"body":{"creds":{"user":"zz","x":1}}}`, `{"body":{"creds":{"x":1}}}`} {
				text, isErr := chamar(t, cs, "a_create", json.RawMessage(args))
				semConstSenha(t, c.nome+" "+args, text)
				if !isErr && (!strings.HasPrefix(c.nome, "um ramo") || args == `{"body":{"creds":{"x":1}}}`) {
					t.Errorf("%s %s: aceito: %q", c.nome, args, text)
				}
				if c.version == "3.0.3" && isErr && !strings.Contains(text, "allowed values hidden: they carry a password") {
					t.Errorf("%s %s: %q", c.nome, args, text)
				}
			}
		}
	}
}

// ramoConst confere que o ramo i de kw (o objeto) mostra o const sem a senha.
func ramoConst(i int, kw string) func(map[string]any) bool {
	return func(c map[string]any) bool {
		bs, _ := c[kw].([]any)
		if len(bs) != 2 {
			return false
		}
		b, _ := json.Marshal(bs[i].(map[string]any)["const"])
		return string(b) == `{"user":"u"}`
	}
}

// enumParcial confere o enum com o item sem senha igual e o outro sem a chave.
func enumParcial(c map[string]any) bool {
	b, _ := json.Marshal(c["enum"])
	return string(b) == `[{"user":"u"},{"user":"z"}]`
}

// umRamo confere o ramo com a senha sem a chave e o outro como na spec.
func umRamo(kw string) func(map[string]any) bool {
	return func(c map[string]any) bool {
		b, _ := json.Marshal(c[kw])
		return string(b) == `[{"const":{"user":"u"},"type":"object"},{"properties":{"user":{"type":"string"}},"required":["user"],"type":"object"}]`
	}
}
