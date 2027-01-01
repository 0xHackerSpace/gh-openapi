package cmd

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// allofSenha é o sentinela de senha da SPEC-025, nos valores da spec.
const allofSenha = "SENHA-ALLOF-25"

// T01 e T07 (SPEC-025-16): pela CLI, nas operações da SPEC-025, creds que
// satisfaz o schema é enviado, com a senha mascarada no --dry-run; o que não
// satisfaz é recusado sem requisição e sem a senha informada. Escrito antes
// da mudança e igual na main em 345ba73.
func TestAllofSenhaCLI(t *testing.T) {
	val := `{"user":"u","password":"` + allofSenha + `"}`
	val2 := `{"user":"v","password":"` + allofSenha + `-2"}`
	credsPw := `    Creds: {"type":"object","properties":{"user":{"type":"string"},"password":{"type":"string"}}}`
	credsU := `    Creds: {"type":"object","properties":{"user":{"type":"string"}}}`
	ref := `{"$ref":"#/components/schemas/Creds"}`
	campo := func(creds string) string {
		return `{"type":"object","properties":{"nome":{"type":"string"},"creds":` + creds + `}}`
	}
	ramos := func(v, kw string) string {
		first, second := `{"type":"object","enum":[{"user":"z"}]}`, `{"type":"object","enum":[`+val+`,`+val2+`]}`
		if v == "3.1.0" {
			first, second = `{"$ref":"#/components/schemas/Creds","enum":[{"user":"z"}]}`, `{"$ref":"#/components/schemas/Creds","enum":[`+val+`,`+val2+`]}`
		}
		if kw == "topo" {
			return `{"type":"object","properties":{"creds":` + first + `},"allOf":[{"properties":{"creds":` + second + `}}]}`
		}
		return `{"type":"object","` + kw + `":[{"properties":{"creds":` + first + `}},{"properties":{"creds":` + second + `}}]}`
	}
	outra := `{"user":"q","password":"OUTRA-SENHA-9f"}`
	type caso struct {
		nome, version, schema, comps string
		valido, enviado, mostrado    string // valido vazio: nenhum valor satisfaz
		invalido                     string
	}
	casos := []caso{
		{"01", "3.1.0", campo(`{"$ref":"#/components/schemas/Creds","const":` + val + `}`), credsPw, val, "user=u&password=" + allofSenha, "user=u&password=***", outra},
		{"01 sem senha declarada", "3.1.0", campo(`{"$ref":"#/components/schemas/Creds","const":` + val + `}`), credsU, val, "user=u&password=" + allofSenha, "user=u&password=***", outra},
		{"02", "3.1.0", campo(`{"$ref":"#/components/schemas/Creds","enum":[` + val + `,` + val2 + `]}`), credsPw, val, "user=u&password=" + allofSenha, "user=u&password=***", outra},
		{"03", "3.1.0", campo(`{"$ref":"#/components/schemas/Creds","enum":[` + val + `,{"user":"z"}]}`), credsPw, val, "user=u&password=" + allofSenha, "user=u&password=***", outra},
		{"04", "3.1.0", campo(`{"$ref":"#/components/schemas/Creds","const":{"user":"u"}}`), credsPw, `{"user":"u"}`, "user=u", "user=u", outra},
		{"05 const", "3.1.0", campo(`{"allOf":[` + ref + `,{"const":` + val + `}]}`), credsPw, val, "user=u&password=" + allofSenha, "user=u&password=***", outra},
		{"05 enum 3.0", "3.0.3", campo(`{"allOf":[` + ref + `,{"enum":[` + val + `,` + val2 + `]}]}`), credsPw, val, "user=u&password=" + allofSenha, "user=u&password=***", outra},
		{"05 enum 3.1", "3.1.0", campo(`{"allOf":[` + ref + `,{"enum":[` + val + `,` + val2 + `]}]}`), credsU, val, "user=u&password=" + allofSenha, "user=u&password=***", outra},
		{"06", "3.1.0", campo(`{"anyOf":[{"type":"null"},{"type":"object","allOf":[` + ref + `,{"const":` + val + `}]}]}`), credsPw, val, "user=u&password=" + allofSenha, "user=u&password=***", outra},
		{"07 um ramo", "3.1.0", campo(`{"allOf":[` + ref + `,{"oneOf":[{"const":` + val + `},{"properties":{"user":{"type":"string"}},"required":["user"]}]}]}`), credsPw,
			`{"user":"y","password":"OUTRA-SENHA-9f"}`, "user=y&password=OUTRA-SENHA-9f", "user=y&password=***", `{"password":"OUTRA-SENHA-9f"}`},
		{"07 dois ramos", "3.1.0", campo(`{"allOf":[` + ref + `,{"oneOf":[{"const":` + val + `},{"const":` + val2 + `}]}]}`), credsPw, val, "user=u&password=" + allofSenha, "user=u&password=***", outra},
		{"08", "3.1.0", campo(`{"allOf":[` + ref + `,{"example":{"user":"u","Password":"` + allofSenha + `"},"default":{"user":"u","client_SECRET":"` + allofSenha + `"},` +
			`"enum":[{"user":"u","pAssword":"` + allofSenha + `"},{"user":"z"}]}]}`), credsU, `{"user":"u","pAssword":"` + allofSenha + `"}`, "user=u&pAssword=" + allofSenha, "user=u&pAssword=***", outra},
		{"09", "3.1.0", campo(`{"allOf":[` + ref + `]}`), credsPw, `{"user":"y","password":"OUTRA-SENHA-9f"}`, "user=y&password=OUTRA-SENHA-9f", "user=y&password=***", `{"user":1,"password":"OUTRA-SENHA-9f"}`},
	}
	casos = append(casos, caso{"10", "3.1.0", campo(`{"allOf":[` + ref + `]}`), credsU, `{"user":"u"}`, "user=u", "user=u", `{"user":1,"password":"OUTRA-SENHA-9f"}`})
	// T11 (retrabalho do PR #128): token é de senha só na declaração ao lado do $ref.
	casos = append(casos, caso{"token ou", "3.1.0", campo(`{"$ref":"#/components/schemas/CredsT","properties":{"token":{"type":"string","format":"password"}}}`),
		`    CredsT: {"type":"object","properties":{"user":{"type":"string"},"token":{"type":"string"}}}`,
		`{"user":"u","token":"OUTRA-SENHA-9f"}`, "user=u&token=OUTRA-SENHA-9f", "user=u&token=***", `{"user":1,"token":"OUTRA-SENHA-9f"}`})
	for _, v := range []string{"3.0.3", "3.1.0"} {
		corpo14 := `{"type":"object","properties":{"creds":` + ref + `,"n":{"type":"integer"}},"allOf":[{"properties":{"creds":{"example":{"password":"integer"},"default":{"client_secret":"integer"}}}}]}`
		casos = append(casos,
			caso{"14 " + v, v, corpo14, credsU, `{"user":"u"}`, "user=u", "user=u", `{"user":1,"password":"OUTRA-SENHA-9f"}`},
			caso{"11 " + v, v, ramos(v, "allOf"), credsU, "", "", "", outra},
			caso{"12 topo " + v, v, ramos(v, "topo"), credsU, "", "", "", outra},
			caso{"12 anyOf " + v, v, ramos(v, "anyOf"), credsU, val, "user=u&password=" + allofSenha, "user=u&password=***", outra},
			caso{"12 oneOf " + v, v, ramos(v, "oneOf"), credsU, `{"user":"z"}`, "user=z", "user=z", outra},
		)
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			isolate(t)
			d := &formDestino{}
			d.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				b, _ := io.ReadAll(r.Body)
				d.mu.Lock()
				d.reqs = append(d.reqs, formReq{r.Method + " " + r.URL.RequestURI(), r.Header.Get("Content-Type"), r.Header.Get("Authorization"), string(b)})
				d.mu.Unlock()
				w.Write([]byte(`{"ok":true}`))
			}))
			t.Cleanup(d.Close)
			spec := `openapi: ` + c.version + `
info: {title: x, version: '1'}
paths:
  /a:
    post:
      operationId: a
      requestBody:
        required: true
        content:
          application/x-www-form-urlencoded:
            schema: ` + c.schema + `
            encoding:
              creds: {style: form, explode: true}
      responses: {'200': {description: ok}}
components:
  schemas:
` + c.comps + "\n"
			mustRun(t, "api", "add", "as", newFakeAPI(t, spec).spec(), "--server", d.URL)
			t.Setenv("GH_OPENAPI_TOKEN_AS", "TOKEN-AS-1")
			errw := capturaStderr(t)
			for _, args := range [][]string{{"as", "a", "create"}, {"call", "as", "a"}} {
				if c.valido != "" {
					ok := append(append([]string{}, args...), "-f", "creds="+c.valido)
					out := mustRun(t, append(ok, "--dry-run")...)
					if !strings.HasSuffix(out, "\n\n"+c.mostrado+"\n") || strings.Contains(out, allofSenha) || strings.Contains(out, "OUTRA-SENHA") {
						t.Errorf("%v --dry-run: %q", ok, out)
					}
					n := d.n()
					mustRun(t, ok...)
					if d.n() != n+1 || d.last().Body != c.enviado {
						t.Errorf("%v: %+v", ok, d.last())
					}
				}
				n := d.n()
				for _, dry := range []bool{false, true} {
					bad := append(append([]string{}, args...), "-f", "creds="+c.invalido)
					if dry {
						bad = append(bad, "--dry-run")
					}
					out, err := run(t, bad...)
					if err == nil {
						t.Errorf("%v: aceito", bad)
						continue
					}
					if s := out + err.Error() + errw.String(); strings.Contains(s, "OUTRA-SENHA") || strings.Contains(s, "9f\"") {
						t.Errorf("%v: senha informada em %q", bad, s)
					}
				}
				if d.n() != n {
					t.Errorf("%v: recusa enviou", args)
				}
			}
		})
	}
}
