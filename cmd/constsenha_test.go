package cmd

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// constSenha é o sentinela de senha da SPEC-022, no const da spec; outra é
// a senha informada que não bate com ele.
const (
	constSenha = "SENHA-CONST-22"
	outraSenha = "OUTRA-SENHA-9f"
)

// T01 e T08 (SPEC-022-09): pela CLI, creds com a senha no const, em todo
// item do enum ou no const de todo ramo segue como na main em 3e5468d: igual
// ao const é enviado com a senha, diferente é recusado sem requisição, e a
// senha informada sai mascarada no --dry-run e no erro.
func TestConstSenhaCLI(t *testing.T) {
	val := `{"user":"u","password":"` + constSenha + `"}`
	type caso struct{ nome, creds string }
	casos := []caso{
		{"const", `{"type":"object","properties":{"user":{"type":"string"},"password":{"type":"string"}},"const":` + val + `}`},
		{"enum", `{"type":"object","properties":{"user":{"type":"string"},"password":{"type":"string"}},"enum":[` + val + `]}`},
		{"oneOf", `{"oneOf":[{"type":"object","const":` + val + `},{"type":"object","const":{"user":"v","password":"` + constSenha + `"}}]}`},
		{"anyOf", `{"anyOf":[{"type":"object","const":` + val + `},{"type":"object","const":{"user":"v","password":"` + constSenha + `"}}]}`},
	}
	// Cada caso com creds obrigatório e opcional.
	for _, c := range casos {
		for _, obrig := range []bool{true, false} {
			nome, required := c.nome+"/opcional", ""
			if obrig {
				nome, required = c.nome+"/obrigatorio", "\n              required: [creds]"
			}
			t.Run(nome, func(t *testing.T) {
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
				spec := `openapi: 3.1.0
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
              type: object` + required + `
              properties:
                creds: ` + c.creds + `
            encoding:
              creds: {style: form, explode: true}
      responses: {'200': {description: ok}}
`
				mustRun(t, "api", "add", "ct", newFakeAPI(t, spec).spec(), "--server", d.URL)
				t.Setenv("GH_OPENAPI_TOKEN_CT", "TOKEN-CT-1")
				errw := capturaStderr(t)
				for _, args := range [][]string{{"ct", "a", "create"}, {"call", "ct", "a"}} {
					ok := append(append([]string{}, args...), "-f", "creds="+val)
					out := mustRun(t, append(ok, "--dry-run")...)
					if !strings.HasSuffix(out, "\n\nuser=u&password=***\n") {
						t.Errorf("%v --dry-run: %q", ok, out)
					}
					if strings.Contains(out, constSenha) {
						t.Errorf("%v --dry-run com a senha: %q", ok, out)
					}
					n := d.n()
					mustRun(t, ok...)
					if d.n() != n+1 || d.last().Body != "user=u&password="+constSenha {
						t.Errorf("%v: %+v", ok, d.last())
					}
					n = d.n()
					for _, dry := range []bool{false, true} {
						bad := append(append([]string{}, args...), "-f", `creds={"user":"u","password":"`+outraSenha+`"}`)
						if dry {
							bad = append(bad, "--dry-run")
						}
						out, err := run(t, bad...)
						if err == nil {
							t.Errorf("%v: aceito", bad)
							continue
						}
						if !strings.Contains(err.Error(), "' failed") {
							t.Errorf("%v: não é a recusa do const/enum: %v", bad, err)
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
}
