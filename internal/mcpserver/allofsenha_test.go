package mcpserver

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// allofSenha é o sentinela de senha da SPEC-025.
const allofSenha = "SENHA-ALLOF-25"

// Componentes Creds dos casos: com a propriedade password, só com user, e
// com password obrigatória.
const (
	credsPw  = `    Creds: {"type":"object","properties":{"user":{"type":"string"},"password":{"type":"string"}}}`
	credsU   = `    Creds: {"type":"object","properties":{"user":{"type":"string"}}}`
	credsReq = `    Creds: {"type":"object","required":["password"],"properties":{"user":{"type":"string"},"password":{"type":"string"}}}`
	refCreds = `{"$ref":"#/components/schemas/Creds"}`
)

// Valores com a senha que os casos usam.
var (
	allofVal  = `{"user":"u","password":"` + allofSenha + `"}`
	allofVal2 = `{"user":"v","password":"` + allofSenha + `-2"}`
)

// allofSpec grava uma spec com o corpo urlencoded de POST /a com o schema
// dado (JSON) e creds explodido em form; comps vai em components.schemas.
func allofSpec(t *testing.T, version, schema, comps string) string {
	t.Helper()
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
            schema: `+schema+`
            encoding:
              creds: {style: form, explode: true}
      responses: {'200': {description: ok}}
components:
  schemas:
`+comps+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// campo é o corpo com nome e o campo creds dado, obrigatório quando req.
func campo(creds string, req bool) string {
	r := ""
	if req {
		r = `"required":["creds"],`
	}
	return `{"type":"object",` + r + `"properties":{"nome":{"type":"string"},"creds":` + creds + `}}`
}

// semAllofSenha confere que nenhum pedaço do sentinela aparece.
func semAllofSenha(t *testing.T, what string, ss ...string) {
	t.Helper()
	for _, s := range ss {
		if strings.Contains(s, "SENHA-ALLOF") || strings.Contains(s, "ALLOF-25") {
			t.Errorf("%s: senha em %q", what, s)
		}
	}
}

// T01 (SPEC-025-04, 10): caracterização escrita antes da mudança: $ref com
// const sem senha ao lado e allOf sem senha: o schema da tool é o da main
// em 345ba73, com creds obrigatório e opcional.
func TestAllofSenhaCaracterizacao(t *testing.T) {
	defs := `{"Creds":{"properties":{"user":{"type":"string"}},"type":"object"}}`
	for _, c := range []struct {
		nome, version, creds, comps, want, defs string
	}{
		{"04 senha declarada", "3.1.0", `{"$ref":"#/components/schemas/Creds","const":{"user":"u"}}`, credsPw,
			`{"allOf":[{"const":{"user":"u"}}],"properties":{"user":{"type":"string"}},"type":"object"}`, "null"},
		{"04 sem senha", "3.1.0", `{"$ref":"#/components/schemas/Creds","const":{"user":"u"}}`, credsU,
			`{"$ref":"#/$defs/Creds","const":{"user":"u"}}`, defs},
		{"10 3.0", "3.0.3", `{"allOf":[` + refCreds + `]}`, credsU, `{"allOf":[{"$ref":"#/$defs/Creds"}]}`, defs},
		{"10 3.1", "3.1.0", `{"allOf":[` + refCreds + `]}`, credsU, `{"allOf":[{"$ref":"#/$defs/Creds"}]}`, defs},
		{"10 const", "3.1.0", `{"allOf":[` + refCreds + `,{"const":{"user":"u"}}]}`, credsU,
			`{"allOf":[{"$ref":"#/$defs/Creds"},{"const":{"user":"u"}}]}`, defs},
	} {
		for _, req := range []bool{true, false} {
			_, s := toolJSON(t, allofSpec(t, c.version, campo(c.creds, req), c.comps))
			cr, breq := credsOf(s)
			got, _ := json.Marshal(cr)
			d, _ := json.Marshal(s["$defs"])
			if string(got) != c.want || string(d) != c.defs || req != (len(breq) == 1) {
				t.Errorf("%s (obrigatório %v): %s | %s | %v", c.nome, req, got, d, breq)
			}
		}
	}
}

// campoSenha são os casos em que creds exige a senha por um ramo allOf
// (SPEC-025-01, 02, 05, 07 com dois ramos, 08 com const): tratado como senha.
var campoSenha = []struct{ nome, version, creds, comps, key string }{
	{"01 ref const", "3.1.0", `{"$ref":"#/components/schemas/Creds","const":` + allofVal + `}`, credsPw, "password"},
	{"01 ref const sem senha declarada", "3.1.0", `{"$ref":"#/components/schemas/Creds","const":` + allofVal + `}`, credsU, "password"},
	{"02 ref enum", "3.1.0", `{"$ref":"#/components/schemas/Creds","enum":[` + allofVal + `,` + allofVal2 + `]}`, credsPw, "password"},
	{"02 ref enum sem senha declarada", "3.1.0", `{"$ref":"#/components/schemas/Creds","enum":[` + allofVal + `,` + allofVal2 + `]}`, credsU, "password"},
	{"05 allOf const", "3.1.0", `{"allOf":[` + refCreds + `,{"const":` + allofVal + `}]}`, credsPw, "password"},
	{"05 allOf enum 3.0", "3.0.3", `{"allOf":[` + refCreds + `,{"enum":[` + allofVal + `,` + allofVal2 + `]}]}`, credsPw, "password"},
	{"05 allOf enum 3.1", "3.1.0", `{"allOf":[` + refCreds + `,{"enum":[` + allofVal + `,` + allofVal2 + `]}]}`, credsU, "password"},
	{"07 dois ramos", "3.1.0", `{"allOf":[` + refCreds + `,{"oneOf":[{"const":` + allofVal + `},{"const":` + allofVal2 + `}]}]}`, credsPw, "password"},
	{"08 const caixa", "3.1.0", `{"allOf":[` + refCreds + `,{"const":{"user":"u","Client_Secret":"` + allofSenha + `"}}]}`, credsU, "Client_Secret"},
}

// T03 e T04 (SPEC-025-01, 02, 05, 07, 08, 15): ramo allOf que exige a senha:
// creds fica fora da tool; obrigatório, a operação só roda pela CLI;
// opcional, a tool envia sem ele e recusa a chamada que o traz.
func TestAllofSenhaCampoSenha(t *testing.T) {
	for _, c := range campoSenha {
		for _, req := range []bool{true, false} {
			a := novaAPI(t)
			cs, _ := conectar(t, allofSpec(t, c.version, campo(c.creds, req), c.comps), a.URL, nil, nil)
			tool := tools(t, cs)["a_create"]
			if tool == nil {
				t.Fatalf("%s: tool ausente", c.nome)
			}
			all, _ := json.Marshal(tool)
			semAllofSenha(t, c.nome+" tools/list", string(all))
			if creds, _ := credsOf(schemaOf(t, tool)); creds != nil {
				t.Errorf("%s (obrigatório %v): creds na tool: %v", c.nome, req, creds)
			}
			if b, _ := json.Marshal(tool.InputSchema); strings.Contains(strings.ToLower(string(b)), "password") || strings.Contains(strings.ToLower(string(b)), "secret") {
				t.Errorf("%s: chave de senha no schema: %s", c.nome, b)
			}
			key := "creds/" + c.key
			d := tool.Description
			if !strings.Contains(d, key) || req != strings.Contains(d, "This operation only runs on the CLI") || !strings.Contains(d, "gh openapi teste a create") ||
				req == strings.Contains(d, "Field creds: only the CLI sends it; the tool sends without it.") {
				t.Errorf("%s (obrigatório %v): descrição %q", c.nome, req, d)
			}
			for _, args := range []string{`{}`, `{"body":{"nome":"n"}}`, `{"body":{"creds":{"user":"u"}}}`, `{"body":{"creds":{"user":"x","password":"zz"}}}`,
				`{"body":{"creds":{}}}`, `{"body":{"creds":null}}`, `{"body":{"nome":"n","creds":` + allofVal + `}}`} {
				text, isErr := chamar(t, cs, "a_create", json.RawMessage(args))
				semAllofSenha(t, c.nome+" "+args, text)
				switch {
				case req:
					if !isErr || !strings.Contains(text, "This operation only runs on the CLI") || !strings.Contains(text, key) {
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

// campoParcial são os casos em que um ramo allOf traz a senha sem que o
// campo a exija (SPEC-025-03, 06, 07 com um ramo, 08): a chave sai e creds
// segue na tool. legado: 3.1 que cai no validador legado (decisão 4), cujo
// motivo cita o enum.
var campoParcial = []struct {
	nome, version, creds, comps string
	legado                      bool
	check                       func(map[string]any) bool
}{
	{"03 ref enum parcial", "3.1.0", `{"$ref":"#/components/schemas/Creds","enum":[` + allofVal + `,{"user":"z"}]}`, credsPw, true,
		igual(`{"allOf":[{"enum":[{"user":"u"},{"user":"z"}]}],"properties":{"user":{"type":"string"}},"type":"object"}`)},
	{"03 sem senha declarada", "3.1.0", `{"$ref":"#/components/schemas/Creds","enum":[` + allofVal + `,{"user":"z"}]}`, credsU, true,
		igual(`{"allOf":[{"enum":[{"user":"u"},{"user":"z"}]}],"properties":{"user":{"type":"string"}},"type":"object"}`)},
	{"06 nulável", "3.1.0", `{"anyOf":[{"type":"null"},{"type":"object","allOf":[` + refCreds + `,{"const":` + allofVal + `}]}]}`, credsPw, false,
		igual(`{"anyOf":[{"type":"null"},{"allOf":[{"properties":{"user":{"type":"string"}},"type":"object"},{"const":{"user":"u"}}],"type":"object"}]}`)},
	{"07 um ramo", "3.1.0", `{"allOf":[` + refCreds + `,{"oneOf":[{"const":` + allofVal + `},{"properties":{"user":{"type":"string"}},"required":["user"]}]}]}`, credsPw, false,
		igual(`{"allOf":[{"properties":{"user":{"type":"string"}},"type":"object"},{"oneOf":[{"const":{"user":"u"}},{"properties":{"user":{"type":"string"}},"required":["user"]}]}]}`)},
	{"08 caixa", "3.1.0", `{"allOf":[` + refCreds + `,{"example":{"user":"u","Password":"` + allofSenha + `"},"examples":[{"PASSWORD":"` + allofSenha + `"}],` +
		`"default":{"user":"u","client_SECRET":"` + allofSenha + `"},"enum":[{"user":"u","pAssword":"` + allofSenha + `"},{"user":"z"}]}]}`, credsU, true,
		igual(`{"allOf":[{"properties":{"user":{"type":"string"}},"type":"object"},{"default":{"user":"u"},"enum":[{"user":"u"},{"user":"z"}],"examples":[{}]}]}`)},
	{"08 caixa com senha declarada", "3.1.0", `{"allOf":[` + refCreds + `,{"example":{"user":"u","Password":"` + allofSenha + `"},"default":{"user":"u","client_SECRET":"` + allofSenha + `"},"enum":[{"user":"u","pAssword":"` + allofSenha + `"},{"user":"z"}]}]}`, credsPw, true,
		igual(`{"allOf":[{"properties":{"user":{"type":"string"}},"type":"object"},{"default":{"user":"u"},"enum":[{"user":"u"},{"user":"z"}],"examples":[{"user":"u"}]}]}`)},
}

// igual confere o schema de creds na tool.
func igual(want string) func(map[string]any) bool {
	return func(c map[string]any) bool {
		b, _ := json.Marshal(c)
		return string(b) == want
	}
}

// T03 e T04 (SPEC-025-03, 06, 07, 08): senha só em parte dos valores de um
// ramo allOf: a chave sai, creds segue na tool, a operação não fica só na
// CLI, e o erro de validação não traz o sentinela.
func TestAllofSenhaParcial(t *testing.T) {
	for _, c := range campoParcial {
		for _, req := range []bool{true, false} {
			a := novaAPI(t)
			cs, _ := conectar(t, allofSpec(t, c.version, campo(c.creds, req), c.comps), a.URL, nil, nil)
			tool := tools(t, cs)["a_create"]
			if tool == nil {
				t.Fatalf("%s: tool ausente", c.nome)
			}
			all, _ := json.Marshal(tool)
			semAllofSenha(t, c.nome+" tools/list", string(all))
			s := schemaOf(t, tool)
			if b, _ := json.Marshal(s); strings.Contains(strings.ToLower(string(b)), "password") || strings.Contains(strings.ToLower(string(b)), "secret") {
				t.Errorf("%s: chave de senha no schema: %s", c.nome, b)
			}
			creds, breq := credsOf(s)
			if creds == nil || !c.check(creds) || req != (len(breq) == 1 && breq[0] == "creds") {
				b, _ := json.Marshal(creds)
				t.Errorf("%s (obrigatório %v): creds %s, required %v", c.nome, req, b, breq)
			}
			if strings.Contains(tool.Description, "only runs on the CLI") || strings.Contains(tool.Description, "Field creds") {
				t.Errorf("%s: descrição %q", c.nome, tool.Description)
			}
			for _, args := range []string{`{"body":{"creds":{"user":"y"}}}`, `{"body":{"creds":{"user":"zz","x":1}}}`} {
				text, _ := chamar(t, cs, "a_create", json.RawMessage(args))
				semAllofSenha(t, c.nome+" "+args, text)
				// Validador legado: o motivo que citaria o enum com a senha some (decisão 4).
				if c.legado && !strings.Contains(text, "allowed values hidden: they carry a password") {
					t.Errorf("%s %s: %q", c.nome, args, text)
				}
			}
		}
	}
}

// T04 (SPEC-025-09, decisão 6): propriedade de senha declarada num ramo
// allOf de creds sai do schema da tool, também de $defs, e entra na
// descrição; obrigatória em qualquer ramo, com creds obrigatório, a
// operação só roda pela CLI.
func TestAllofSenhaPropriedade(t *testing.T) {
	for _, c := range []struct {
		nome, version, creds, comps string
		cli                         bool // com creds obrigatório
	}{
		{"ramo 3.0", "3.0.3", `{"allOf":[` + refCreds + `]}`, credsPw, false},
		{"ramo 3.1", "3.1.0", `{"allOf":[` + refCreds + `]}`, credsPw, false},
		{"obrigatória no componente", "3.1.0", `{"allOf":[` + refCreds + `]}`, credsReq, true},
		{"required ao lado do ref", "3.1.0", `{"$ref":"#/components/schemas/Creds","required":["password"]}`, credsPw, true},
		{"required em outro ramo", "3.0.3", `{"allOf":[` + refCreds + `,{"required":["password"]}]}`, credsPw, true},
	} {
		for _, req := range []bool{true, false} {
			a := novaAPI(t)
			cs, _ := conectar(t, allofSpec(t, c.version, campo(c.creds, req), c.comps), a.URL, nil, nil)
			tool := tools(t, cs)["a_create"]
			s := schemaOf(t, tool)
			if b, _ := json.Marshal(s); strings.Contains(string(b), "password") {
				t.Errorf("%s (obrigatório %v): password no schema: %s", c.nome, req, b)
			}
			if creds, _ := credsOf(s); creds == nil || s["$defs"] != nil {
				t.Errorf("%s (obrigatório %v): creds %v, $defs %v", c.nome, req, creds, s["$defs"])
			}
			d := tool.Description
			cli := req && c.cli
			if !strings.Contains(d, "creds/password") || cli != strings.Contains(d, "This operation only runs on the CLI") || !cli && !strings.Contains(d, "only the CLI sends it") {
				t.Errorf("%s (obrigatório %v): descrição %q", c.nome, req, d)
			}
			text, isErr := chamar(t, cs, "a_create", json.RawMessage(`{"body":{"creds":{"user":"u","password":"x"}}}`))
			if !isErr || !strings.Contains(text, "nothing was sent") || len(a.pedidos()) != 0 {
				t.Errorf("%s (obrigatório %v): %q", c.nome, req, text)
			}
		}
	}
}

// corpos são os corpos que declaram creds em mais de um lugar (SPEC-025-11,
// 12): dois ramos allOf, topo e ramo allOf, ramos anyOf e oneOf; só a
// segunda declaração tem a senha no enum. Na 3.1, $ref a componente e nada
// de const: cai no validador legado (decisão 4). cita: o validador cita o
// enum na main (o anyOf só diz que nenhum ramo bate: guarda).
func corpos(version string) []struct {
	nome, schema string
	topo, cita   bool
} {
	first, second := `{"type":"object","enum":[{"user":"z"}]}`, `{"type":"object","enum":[`+allofVal+`,`+allofVal2+`]}`
	if version != "3.0.3" {
		first, second = `{"$ref":"#/components/schemas/Creds","enum":[{"user":"z"}]}`, `{"$ref":"#/components/schemas/Creds","enum":[`+allofVal+`,`+allofVal2+`]}`
	}
	ramos := func(kw string) string {
		return `{"type":"object","` + kw + `":[{"properties":{"creds":` + first + `}},{"properties":{"creds":` + second + `}}]}`
	}
	return []struct {
		nome, schema string
		topo, cita   bool
	}{
		{"dois allOf", ramos("allOf"), false, true},
		{"topo e allOf", `{"type":"object","properties":{"creds":` + first + `},"allOf":[{"properties":{"creds":` + second + `}}]}`, true, true},
		{"anyOf", ramos("anyOf"), false, false},
		{"oneOf", ramos("oneOf"), false, true},
	}
}

// T05 (SPEC-025-11, 12, 13): a senha do enum de outra declaração de creds
// no corpo não aparece em nenhum resultado nem no tools/list, e creds não
// vira senha por ela.
func TestAllofSenhaCorpo(t *testing.T) {
	for _, v := range []string{"3.0.3", "3.1.0"} {
		for _, c := range corpos(v) {
			a := novaAPI(t)
			cs, _ := conectar(t, allofSpec(t, v, c.schema, credsU), a.URL, nil, nil)
			tool := tools(t, cs)["a_create"]
			all, _ := json.Marshal(tool)
			semAllofSenha(t, c.nome+" tools/list", string(all))
			if strings.Contains(tool.Description, "CLI") {
				t.Errorf("%s %s: descrição %q", v, c.nome, tool.Description)
			}
			if creds, _ := credsOf(schemaOf(t, tool)); c.topo != (creds != nil) {
				t.Errorf("%s %s: creds na tool %v", v, c.nome, creds)
			}
			for _, args := range []string{`{"body":{"creds":{"user":"z"}}}`, `{"body":{"creds":` + allofVal + `}}`, `{"body":{"creds":{"user":"y"}}}`,
				`{"body":{"creds":{}}}`, `{"body":{"creds":null}}`} {
				text, _ := chamar(t, cs, "a_create", json.RawMessage(args))
				semAllofSenha(t, v+" "+c.nome+" "+args, text)
				if strings.Contains(text, "only goes through the CLI") {
					t.Errorf("%s %s %s: %q", v, c.nome, args, text)
				}
				if c.cita && args == `{"body":{"creds":{"user":"y"}}}` && !strings.Contains(text, "allowed values hidden: they carry a password") {
					t.Errorf("%s %s %s: %q", v, c.nome, args, text)
				}
			}
		}
	}
}

// T06 (SPEC-025-15): em toda operação de 01 a 14, nenhum resultado da tool
// traz o sentinela, e toda recusa sai sem requisição.
func TestAllofSenhaVarredura(t *testing.T) {
	type op struct{ nome, version, schema, comps string }
	var ops []op
	for _, req := range []bool{true, false} {
		for _, c := range campoSenha {
			ops = append(ops, op{c.nome, c.version, campo(c.creds, req), c.comps})
		}
		for _, c := range campoParcial {
			ops = append(ops, op{c.nome, c.version, campo(c.creds, req), c.comps})
		}
		for _, cr := range []string{`{"$ref":"#/components/schemas/Creds","const":{"user":"u"}}`, `{"allOf":[` + refCreds + `]}`} {
			for _, comps := range []string{credsPw, credsU, credsReq} {
				ops = append(ops, op{"04 e 09", "3.1.0", campo(cr, req), comps})
			}
		}
	}
	for _, v := range []string{"3.0.3", "3.1.0"} {
		for _, c := range corpos(v) {
			ops = append(ops, op{c.nome, v, c.schema, credsU})
		}
		ops = append(ops, op{"14", v, corpo14, credsU})
	}
	for _, o := range ops {
		a := novaAPI(t)
		cs, _ := conectar(t, allofSpec(t, o.version, o.schema, o.comps), a.URL, nil, nil)
		all, _ := json.Marshal(tools(t, cs)["a_create"])
		semAllofSenha(t, o.nome+" tools/list", string(all))
		for _, args := range []string{`{"body":{"nome":"n"}}`, `{"body":{"creds":{"user":"u"}}}`, `{"body":{"creds":{"user":"u","password":"OUTRA"}}}`,
			`{"body":{"creds":` + allofVal + `}}`, `{"body":{"creds":` + allofVal2 + `,"n":"x"}}`} {
			n := len(a.pedidos())
			text, isErr := chamar(t, cs, "a_create", json.RawMessage(args))
			semAllofSenha(t, o.nome+" "+args, text)
			if isErr && len(a.pedidos()) != n {
				t.Errorf("%s %s: recusa enviou: %q", o.nome, args, text)
			}
		}
	}
}

// corpo14 declara creds no topo e num ramo allOf com a senha só em example e
// default (SPEC-025-14); n é outro campo.
const corpo14 = `{"type":"object","properties":{"creds":{"$ref":"#/components/schemas/Creds"},"n":{"type":"integer"}},` +
	`"allOf":[{"properties":{"creds":{"example":{"password":"integer"},"default":{"client_secret":"integer"}}}}]}`

// T05 (SPEC-025-14): senha só em example ou default do creds de um ramo do
// corpo não esconde o motivo do erro de outro campo.
func TestAllofSenhaExemploNoRamo(t *testing.T) {
	for _, v := range []string{"3.0.3", "3.1.0"} {
		a := novaAPI(t)
		cs, _ := conectar(t, allofSpec(t, v, corpo14, credsU), a.URL, nil, nil)
		text, isErr := chamar(t, cs, "a_create", json.RawMessage(`{"body":{"creds":{"user":"u"},"n":"abc"}}`))
		if !isErr || strings.Contains(text, "allowed values hidden") || !strings.Contains(text, "integer") {
			t.Errorf("%s: %q", v, text)
		}
	}
}

// T11 (retrabalho do PR #128, achado 1): a propriedade de senha pelo format
// (pin) é reconhecida no const/enum de um ramo allOf dentro de oneOf/anyOf
// do campo, e quando a declara outra declaração do campo no corpo.
func TestAllofSenhaPinEmRamos(t *testing.T) {
	pin := `{"type":"string","format":"password"}`
	for _, kw := range []string{"oneOf", "anyOf"} {
		creds := `{"` + kw + `":[{"allOf":[{"type":"object","properties":{"pin":` + pin + `}},{"const":{"user":"u","pin":"` + allofSenha + `"}}]},{"type":"object","properties":{"user":{"type":"string"}}}]}`
		a := novaAPI(t)
		cs, _ := conectar(t, allofSpec(t, "3.1.0", campo(creds, false), credsU), a.URL, nil, nil)
		tool := tools(t, cs)["a_create"]
		all, _ := json.Marshal(tool)
		semAllofSenha(t, kw+" tools/list", string(all))
		if c, _ := credsOf(schemaOf(t, tool)); c == nil {
			t.Errorf("%s: creds saiu da tool", kw)
		}
		text, _ := chamar(t, cs, "a_create", json.RawMessage(`{"body":{"creds":{"user":"y"}}}`))
		semAllofSenha(t, kw+" chamada", text)
	}
	// Ordem inversa: o enum no topo, o pin num ramo allOf do corpo.
	body := `{"type":"object","properties":{"creds":{"type":"object","enum":[{"pin":"` + allofSenha + `"},{"pin":"` + allofSenha + `-2"}]}},"allOf":[{"properties":{"creds":{"type":"object","properties":{"pin":` + pin + `}}}}]}`
	for _, v := range []string{"3.0.3", "3.1.0"} {
		a := novaAPI(t)
		cs, _ := conectar(t, allofSpec(t, v, body, credsU), a.URL, nil, nil)
		tool := tools(t, cs)["a_create"]
		all, _ := json.Marshal(tool)
		semAllofSenha(t, v+" inversa tools/list", string(all))
		// Todo item do enum traz pin: creds vira senha e só a CLI o envia.
		if c, _ := credsOf(schemaOf(t, tool)); c != nil {
			t.Errorf("%s inversa: creds na tool %v", v, c)
		}
		text, _ := chamar(t, cs, "a_create", json.RawMessage(`{"body":{"creds":{"user":"y"}}}`))
		semAllofSenha(t, v+" inversa chamada", text)
		if !strings.Contains(text, "body/creds: this field only goes through the CLI") || len(a.pedidos()) != 0 {
			t.Errorf("%s inversa: %q", v, text)
		}
		if len(a.pedidos()) != 0 {
			t.Errorf("%s inversa: requisição enviada", v)
		}
	}
}

// T11 (retrabalho do PR #128, ressalva 2 do especialista): com
// {$ref: Creds, properties: {token: {format: password}}} na 3.1, basta uma
// declaração de token ser de senha: sai da tool e a chamada que o traz é
// recusada.
func TestAllofSenhaTokenOu(t *testing.T) {
	comps := `    CredsT: {"type":"object","properties":{"user":{"type":"string"},"token":{"type":"string"}}}`
	creds := `{"$ref":"#/components/schemas/CredsT","properties":{"token":{"type":"string","format":"password"}}}`
	a := novaAPI(t)
	cs, _ := conectar(t, allofSpec(t, "3.1.0", campo(creds, false), comps), a.URL, nil, nil)
	tool := tools(t, cs)["a_create"]
	if b, _ := json.Marshal(schemaOf(t, tool)); strings.Contains(string(b), "token") {
		t.Errorf("token no schema: %s", b)
	}
	if !strings.Contains(tool.Description, "creds/token") {
		t.Errorf("descrição %q", tool.Description)
	}
	text, isErr := chamar(t, cs, "a_create", json.RawMessage(`{"body":{"creds":{"user":"u","token":"x"}}}`))
	if !isErr || !strings.Contains(text, "nothing was sent") || len(a.pedidos()) != 0 {
		t.Errorf("%q", text)
	}
}

// T11 (retrabalho do PR #128, ressalva 1 do especialista e 2 do revisor):
// em anyOf/oneOf, o ramo cujo required cita a senha sai inteiro (limpar o
// required faria {token: x} casar com os dois ramos do oneOf); sem ramo
// nenhum, fica [{not: {}}]. Topo e allOf seguem só sem o nome.
func TestAllofSenhaRamoRequired(t *testing.T) {
	props := `"type":"object","properties":{"user":{"type":"string"},"password":{"type":"string"},"token":{"type":"string"}}`
	for _, c := range []struct{ nome, creds, want string }{
		{"oneOf", `{` + props + `,"oneOf":[{"required":["password"]},{"required":["token"]}]}`,
			`{"oneOf":[{"required":["token"]}],"properties":{"token":{"type":"string"},"user":{"type":"string"}},"type":"object"}`},
		{"anyOf", `{` + props + `,"anyOf":[{"required":["password"]},{"required":["token"]}]}`,
			`{"anyOf":[{"required":["token"]}],"properties":{"token":{"type":"string"},"user":{"type":"string"}},"type":"object"}`},
		{"allOf dentro do ramo", `{` + props + `,"oneOf":[{"allOf":[{"required":["password"]}]},{"required":["token"]}]}`,
			`{"oneOf":[{"required":["token"]}],"properties":{"token":{"type":"string"},"user":{"type":"string"}},"type":"object"}`},
		{"nenhum ramo", `{` + props + `,"oneOf":[{"required":["password"]},{"required":["password","user"]}]}`,
			`{"oneOf":[{"not":{}}],"properties":{"token":{"type":"string"},"user":{"type":"string"}},"type":"object"}`},
		{"ou null", `{"anyOf":[{` + props + `,"required":["password"]},{"type":"null"}]}`, `{"anyOf":[{"type":"null"}]}`},
		{"allOf segue", `{` + props + `,"allOf":[{"required":["password","user"]}]}`,
			`{"allOf":[{"required":["user"]}],"properties":{"token":{"type":"string"},"user":{"type":"string"}},"type":"object"}`},
	} {
		for _, v := range []string{"3.0.3", "3.1.0"} {
			_, s := toolJSON(t, allofSpec(t, v, campo(c.creds, false), credsU))
			cr, _ := credsOf(s)
			if got, _ := json.Marshal(cr); string(got) != c.want {
				t.Errorf("%s %s: %s", v, c.nome, got)
			}
		}
	}
}

// T12 (retrabalho 2 do PR #128, decisão 10): creds obrigatório cujos ramos
// anyOf/oneOf todos exigem a senha (também o "ou null" da 3.1): a operação
// só roda pela CLI e nada é enviado. Só alguns ramos: a tool segue com o
// ramo que sobra.
func TestAllofSenhaTodosRamosExigem(t *testing.T) {
	props := `"properties":{"user":{"type":"string"},"password":{"type":"string"},"token":{"type":"string"}}`
	todos := []struct{ nome, creds string }{
		{"oneOf", `{"type":"object",` + props + `,"oneOf":[{"required":["password"]},{"required":["password","user"]}]}`},
		{"anyOf", `{"type":"object",` + props + `,"anyOf":[{"required":["password"]},{"required":["password","user"]}]}`},
		{"allOf no ramo", `{"type":"object",` + props + `,"oneOf":[{"allOf":[{"required":["password"]}]},{"required":["password","token"]}]}`},
		{"ou null", `{"anyOf":[{"type":"object",` + props + `,"required":["password"]},{"type":"null"}]}`},
	}
	for _, c := range todos {
		for _, v := range []string{"3.0.3", "3.1.0"} {
			todosExigem(t, v+" "+c.nome, v, c.creds)
		}
	}
	todosExigem(t, "3.1 ou null entre ramos", "3.1.0", `{"type":["object","null"],`+props+`,"anyOf":[{"required":["password"]},{"required":["password","user"]},{"type":"null"}]}`)

	for _, kw := range []string{"oneOf", "anyOf"} {
		for _, v := range []string{"3.0.3", "3.1.0"} {
			a := novaAPI(t)
			creds := `{"type":"object",` + props + `,"` + kw + `":[{"required":["password"]},{"required":["token"]}]}`
			cs, _ := conectar(t, allofSpec(t, v, campo(creds, true), credsU), a.URL, nil, nil)
			tool := tools(t, cs)["a_create"]
			cr, breq := credsOf(schemaOf(t, tool))
			want := `{"` + kw + `":[{"required":["token"]}],"properties":{"token":{"type":"string"},"user":{"type":"string"}},"type":"object"}`
			if got, _ := json.Marshal(cr); string(got) != want || len(breq) != 1 || strings.Contains(tool.Description, "only runs on the CLI") {
				t.Errorf("%s %s alguns: %s %v %q", v, kw, got, breq, tool.Description)
			}
			text, isErr := chamar(t, cs, "a_create", json.RawMessage(`{"body":{"creds":{"token":"t"}}}`))
			if isErr || len(a.pedidos()) != 1 {
				t.Errorf("%s %s alguns: %q", v, kw, text)
			}
		}
	}
}

// todosExigem confere que creds obrigatório com o schema dado deixa a
// operação só na CLI, sem enviar nada e sem a senha na resposta.
func todosExigem(t *testing.T, nome, version, creds string) {
	t.Helper()
	a := novaAPI(t)
	cs, _ := conectar(t, allofSpec(t, version, campo(creds, true), credsU), a.URL, nil, nil)
	tool := tools(t, cs)["a_create"]
	all, _ := json.Marshal(tool)
	semAllofSenha(t, nome+" tools/list", string(all))
	if d := tool.Description; !strings.Contains(d, "This operation only runs on the CLI: the password field creds/password is required") {
		t.Errorf("%s: descrição %q", nome, d)
	}
	for _, args := range []string{`{}`, `{"body":{"creds":{"user":"u"}}}`, `{"body":{"creds":{"token":"t"}}}`, `{"body":{"nome":"n","creds":` + allofVal + `}}`} {
		text, isErr := chamar(t, cs, "a_create", json.RawMessage(args))
		semAllofSenha(t, nome+" "+args, text)
		if !isErr || !strings.Contains(text, "This operation only runs on the CLI") || !strings.Contains(text, "creds/password") {
			t.Errorf("%s %s: %q", nome, args, text)
		}
	}
	if got := a.pedidos(); len(got) != 0 {
		t.Errorf("%s: requisições %+v", nome, got)
	}
}
