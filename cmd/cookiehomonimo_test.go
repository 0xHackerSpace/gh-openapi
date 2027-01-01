package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// SPEC-023: cookie com parâmetro de path, query ou header de mesmo nome. A
// API h declara o cookie sess; a de controle k, o cookie outro. Sempre com
// o chaveiro mock, GH_CONFIG_DIR temporário e destino httptest.

// varCookie é uma variante do molde.
type varCookie struct {
	ck     string // schema do cookie
	outro  string // schema do parâmetro de path, query ou header
	req    bool   // cookie required
	depois bool   // cookie declarado depois do outro
	item   string // "cookie" ou "outro": qual vai no path item
}

// opsCookie são as operações com homônimo: caminho, in do outro, palavra e
// verbo do comando gerado, prefixo da tool.
var opsCookie = []struct{ path, in, word, verb, tool string }{
	{"/cq", "query", "cq", "get", "cq_"},
	{"/cp/{sess}", "path", "cp", "get", "cp_"},
	{"/ch", "header", "ch", "get", "ch_"},
}

// moldeCookie é a spec 3.1 com o cookie chamado nome.
func moldeCookie(nome string, v varCookie) string {
	if v.ck == "" {
		v.ck = "{type: string}"
	}
	if v.outro == "" {
		v.outro = "{type: string}"
	}
	ck := "- {name: " + nome + ", in: cookie, required: " + map[bool]string{true: "true", false: "false"}[v.req] + ", schema: " + v.ck + "}"
	var b strings.Builder
	b.WriteString("openapi: 3.1.0\ninfo: {title: cookie, version: '1'}\nservers: [{url: 'https://cookie.example'}]\npaths:\n")
	for _, o := range opsCookie {
		req := ""
		if o.in == "path" {
			req = "required: true, "
		}
		ot := "- {name: sess, in: " + o.in + ", " + req + "schema: " + v.outro + "}"
		var item, op []string
		switch v.item {
		case "cookie":
			item, op = []string{ck}, []string{ot}
		case "outro":
			item, op = []string{ot}, []string{ck}
		default:
			op = []string{ck, ot}
			if v.depois {
				op = []string{ot, ck}
			}
		}
		b.WriteString("  " + o.path + ":\n")
		if len(item) > 0 {
			b.WriteString("    parameters:\n      " + strings.Join(item, "\n      ") + "\n")
		}
		b.WriteString("    get:\n      operationId: get" + o.word + "\n      security: []\n      parameters:\n        " + strings.Join(op, "\n        ") + "\n      responses: {'200': {description: ok}}\n")
	}
	b.WriteString("  /cookie:\n    get:\n      operationId: getcookie\n      security: []\n      parameters:\n        " + ck + "\n      responses: {'200': {description: ok}}\n")
	return b.String()
}

// registraCookie registra o molde como h (cookie sess) e k (cookie outro),
// com as chamadas indo para um destino que grava as requisições.
func registraCookie(t *testing.T, v varCookie) *destino {
	t.Helper()
	d := novoDestino(t)
	isolate(t)
	chaveiro(t)
	dir := t.TempDir()
	for api, nome := range map[string]string{"h": "sess", "k": "outro"} {
		f := filepath.Join(dir, api+".yaml")
		if err := os.WriteFile(f, []byte(moldeCookie(nome, v)), 0o600); err != nil {
			t.Fatal(err)
		}
		mustRun(t, "api", "add", api, f, "--server", d.URL)
	}
	return d
}

// argsCookie é o argumento de sess pela flag, pelo -p do gerado e pelo call.
func argsCookie(api, word, verb string, v ...string) map[string][]string {
	flag, p, call := []string{api, word, verb}, []string{api, word, verb}, []string{"call", api, "get" + word}
	for _, x := range v {
		flag = append(flag, "--sess", x)
		p = append(p, "-p", "sess="+x)
		call = append(call, "-p", "sess="+x)
	}
	return map[string][]string{"flag": flag, "-p": p, "call": call}
}

// enviado roda args e devolve a requisição recebida (visto{} sem envio).
func enviado(t *testing.T, d *destino, args []string) (visto, string, error) {
	t.Helper()
	antes := d.n()
	out, err := run(t, args...)
	if d.n() == antes {
		return visto{}, out, err
	}
	return d.last(), out, err
}

// schemasCookie é o InputSchema das tools com homônimo gravado na base
// (345ba73), antes da SPEC-023 (SPEC-023-11).
var schemasCookie = map[string]string{
	"cq_": `{"additionalProperties":false,"properties":{"sess":{"description":"Query parameter \"sess\".","type":"string"}},"type":"object"}`,
	"cp_": `{"additionalProperties":false,"properties":{"sess":{"description":"Path parameter \"sess\".","type":"string"}},"required":["sess"],"type":"object"}`,
	"ch_": `{"additionalProperties":false,"properties":{"sess":{"description":"Header parameter \"sess\".","type":"string"}},"type":"object"}`,
}

const requiredCookie = "invalid values for the spec; nothing was sent:\n  - "

// T01: caracterização pela operação de controle (k), rodada também na
// base: a requisição de referência, o erro do cookie required ausente e o
// -H "Cookie: ..." junto do parâmetro.
func TestCookieHomonimoCaracterizacao(t *testing.T) {
	d := registraCookie(t, varCookie{})
	want := map[string]string{"/cq": "/cq?sess=v", "/cp/{sess}": "/cp/v", "/ch": "/ch"}
	for _, o := range opsCookie {
		for como, args := range argsCookie("k", o.word, o.verb, "v") {
			r, _, err := enviado(t, d, args)
			if err != nil || r.URI != want[o.path] || r.Header.Get("Cookie") != "" || o.in == "header" && r.Header.Get("Sess") != "v" {
				t.Errorf("controle %s %s: %v %+v", o.path, como, err, r)
			}
		}
	}
	r, _, err := enviado(t, d, []string{"k", "cq", "get", "--sess", "v", "-H", "Cookie: outro=c"})
	if err != nil || r.Header.Get("Cookie") != "outro=c" || r.URI != "/cq?sess=v" {
		t.Errorf("-H Cookie com o parâmetro: %v %+v", err, r)
	}
	d = registraCookie(t, varCookie{req: true})
	for _, o := range opsCookie {
		for como, args := range argsCookie("k", o.word, o.verb, "v") {
			if _, _, err := enviado(t, d, args); err == nil || err.Error() != requiredCookie+"-p outro: required and missing" {
				t.Errorf("required ausente %s %s: %v", o.path, como, err)
			}
		}
	}
	if d.n() != 0 {
		t.Errorf("required: %d requisições", d.n())
	}
}

// variantesCookie são as ordens e os lugares da declaração (SPEC-023-12).
var variantesCookie = []varCookie{{}, {depois: true}, {item: "cookie"}, {item: "outro"}}

// T04: comando gerado (--sess, -p) e call -p: a requisição é a do controle,
// sem Cookie; --dry-run igual, sem envio (SPEC-023-01, 02, 03, 12).
func TestCookieHomonimoCLI(t *testing.T) {
	// o destino do homônimo na saída do --dry-run
	destinoDry := map[string]string{"query": "/cq?sess=v\n", "path": "/cp/v\n", "header": "\nSess: v\n"}
	for _, v := range variantesCookie {
		d := registraCookie(t, v)
		for _, o := range opsCookie {
			h, k := argsCookie("h", o.word, o.verb, "v"), argsCookie("k", o.word, o.verb, "v")
			for como := range h {
				rh, _, err := enviado(t, d, h[como])
				rk, _, _ := enviado(t, d, k[como])
				if err != nil || rh.Method == "" || rh.Header.Get("Cookie") != "" || !reflect.DeepEqual(rh, rk) {
					t.Errorf("%+v %s %s: %v\n%+v\n%+v", v, o.path, como, err, rh, rk)
				}
				antes := d.n()
				oh, err := run(t, append(h[como], "--dry-run")...)
				ok, _ := run(t, append(k[como], "--dry-run")...)
				if err != nil || oh != ok || strings.Contains(oh, "Cookie") || !strings.Contains(oh, destinoDry[o.in]) || !strings.HasPrefix(oh, "GET "+d.URL+rh.URI+"\n") || d.n() != antes {
					t.Errorf("--dry-run %+v %s %s: %v\n%s\n%s", v, o.path, como, err, oh, ok)
				}
			}
		}
	}
}

// T04: -H "Cookie: ..." junto do homônimo; validação só contra o
// homônimo, sem erro nem aviso do cookie (SPEC-023-04, 05).
func TestCookieHomonimoCLIValidacao(t *testing.T) {
	d := registraCookie(t, varCookie{})
	r, _, err := enviado(t, d, []string{"h", "cq", "get", "--sess", "v", "-H", "Cookie: sess=c"})
	if err != nil || r.Header.Get("Cookie") != "sess=c" || r.URI != "/cq?sess=v" {
		t.Errorf("04: %v %+v", err, r)
	}

	d = registraCookie(t, varCookie{ck: "{type: integer}"})
	rh, _, err := enviado(t, d, []string{"h", "cq", "get", "--sess", "v", "-H", "Cookie: sess=c"})
	rk, _, _ := enviado(t, d, []string{"k", "cq", "get", "--sess", "v", "-H", "Cookie: outro=c"})
	if err != nil || rh.Header.Get("Cookie") != "sess=c" || rk.Header.Get("Cookie") != "outro=c" || rh.URI != rk.URI {
		t.Errorf("04 cookie integer: %v %+v %+v", err, rh, rk)
	}
	for _, o := range opsCookie {
		for como, args := range argsCookie("h", o.word, o.verb, "v") {
			if r, _, err := enviado(t, d, args); err != nil || r.Method == "" {
				t.Errorf("05 cookie integer %s %s: %v", o.path, como, err)
			}
		}
	}

	d = registraCookie(t, varCookie{outro: "{type: integer}"})
	for _, o := range opsCookie {
		h, k := argsCookie("h", o.word, o.verb, "v"), argsCookie("k", o.word, o.verb, "v")
		for como := range h {
			_, _, eh := enviado(t, d, h[como])
			_, _, ek := enviado(t, d, k[como])
			if eh == nil || ek == nil || eh.Error() != ek.Error() || strings.Contains(eh.Error(), "cookie") {
				t.Errorf("05 %s %s: %v\ncontrole: %v", o.path, como, eh, ek)
			}
			if como == "flag" && (eh == nil || !strings.Contains(eh.Error(), "--sess")) {
				t.Errorf("05 sem --sess: %v", eh)
			}
		}
	}
	if d.n() != 0 {
		t.Errorf("05: %d requisições", d.n())
	}

	ruim := "{type: string, pattern: '^(?=x).*$'}"
	for _, c := range []struct {
		v     varCookie
		aviso bool
	}{{varCookie{ck: "{type: string, pattern: '^[0-9]+$'}"}, false}, {varCookie{ck: ruim}, false}, {varCookie{outro: ruim}, true}} {
		d := registraCookie(t, c.v)
		for _, o := range opsCookie {
			se := capturaStderr(t)
			if r, _, err := enviado(t, d, []string{"h", o.word, o.verb, "--sess", "xv"}); err != nil || r.Method == "" {
				t.Errorf("05 pattern %+v %s: %v", c.v, o.path, err)
			}
			if strings.Contains(se.String(), "pattern") != c.aviso {
				t.Errorf("05 aviso de pattern %+v %s: %q", c.v, o.path, se.String())
			}
		}
	}
}

// T04: cookie required ausente com o resultado do controle, rótulo -H
// "Cookie: sess=..."; sem homônimo segue -p sess; cookie só por -p segue
// recusado (SPEC-023-06, 07).
func TestCookieHomonimoCLIRequired(t *testing.T) {
	d := registraCookie(t, varCookie{req: true})
	for _, o := range opsCookie {
		h, k := argsCookie("h", o.word, o.verb, "v"), argsCookie("k", o.word, o.verb, "v")
		for como := range h {
			_, _, eh := enviado(t, d, h[como])
			_, _, ek := enviado(t, d, k[como])
			if eh == nil || ek == nil || eh.Error() != requiredCookie+`-H "Cookie: sess=...": required and missing` ||
				strings.Replace(ek.Error(), "-p outro", `-H "Cookie: sess=..."`, 1) != eh.Error() {
				t.Errorf("06 %s %s: %v\ncontrole: %v", o.path, como, eh, ek)
			}
		}
	}
	for _, args := range [][]string{{"call", "h", "getcookie"}, {"h", "cookie", "get"}} {
		if _, err := run(t, args...); err == nil || err.Error() != requiredCookie+"-p sess: required and missing" {
			t.Errorf("06 sem homônimo %v: %v", args, err)
		}
	}
	if d.n() != 0 {
		t.Errorf("06: %d requisições", d.n())
	}
	d = registraCookie(t, varCookie{})
	for _, args := range [][]string{{"call", "h", "getcookie", "-p", "sess=v"}, {"h", "cookie", "get", "-p", "sess=v"}} {
		if _, err := run(t, args...); err == nil || err.Error() != cliCookie {
			t.Errorf("07 %v: %v", args, err)
		}
	}
	if d.n() != 0 {
		t.Errorf("07: %d requisições", d.n())
	}
}

// T04: cookie array e query string: dois -p sess= no call vão como no
// controle (o último vence).
func TestCookieHomonimoCLIArray(t *testing.T) {
	d := registraCookie(t, varCookie{ck: "{type: array, items: {type: string}}"})
	for _, o := range opsCookie {
		h, k := argsCookie("h", o.word, o.verb, "a", "b"), argsCookie("k", o.word, o.verb, "a", "b")
		for como := range h {
			rh, _, eh := enviado(t, d, h[como])
			rk, _, ek := enviado(t, d, k[como])
			if !reflect.DeepEqual(rh, rk) || (eh == nil) != (ek == nil) || eh != nil && eh.Error() != ek.Error() {
				t.Errorf("%s %s: %v %+v\ncontrole: %v %+v", o.path, como, eh, rh, ek, rk)
			}
		}
	}
}

// T05: a tool envia ao homônimo como a do controle, sem Cookie; o schema
// de entrada é o de antes (SPEC-023-08, 11, 12).
func TestCookieHomonimoTool(t *testing.T) {
	for _, v := range variantesCookie {
		d := registraCookie(t, v)
		ch, _ := servir(t, "h")
		ck, _ := servir(t, "k")
		th, tk := nomesDasTools(t, ch), nomesDasTools(t, ck)
		for _, o := range opsCookie {
			nh := toolDe(t, th, o.tool)
			if b, _ := json.Marshal(th[nh].InputSchema); string(b) != schemasCookie[o.tool] {
				t.Errorf("11 %+v %s: %s", v, o.tool, b)
			}
			xh, eh := chamarTool(t, ch, nh, map[string]any{"sess": "v"})
			rh := d.last()
			xk, ek := chamarTool(t, ck, toolDe(t, tk, o.tool), map[string]any{"sess": "v"})
			if eh || ek || xh != xk || rh.Header.Get("Cookie") != "" || !reflect.DeepEqual(rh, d.last()) {
				t.Errorf("08 %+v %s: %q %q", v, o.path, xh, xk)
			}
		}
		if d.n() != 2*len(opsCookie) {
			t.Errorf("%+v: %d requisições", v, d.n())
		}
	}
}

// T05: SPEC-023-05, 06 e 10 pela tool (SPEC-023-09).
func TestCookieHomonimoToolValidacao(t *testing.T) {
	semCookie := func(what, text string) {
		t.Helper()
		semOpcao(t, what, text)
		if strings.Contains(text, "Cookie:") || strings.Contains(text, "cookie") {
			t.Errorf("%s cita o cookie: %s", what, text)
		}
	}
	casos := []struct {
		v    varCookie
		erro bool
	}{
		{varCookie{ck: "{type: integer}"}, false},
		{varCookie{ck: "{type: string, pattern: '^(?=x).*$'}"}, false},
		{varCookie{outro: "{type: integer}"}, true},
		{varCookie{req: true}, true},
	}
	for _, c := range casos {
		d := registraCookie(t, c.v)
		ch, _ := servir(t, "h")
		ck, _ := servir(t, "k")
		th, tk := nomesDasTools(t, ch), nomesDasTools(t, ck)
		for _, o := range opsCookie {
			xh, eh := chamarTool(t, ch, toolDe(t, th, o.tool), map[string]any{"sess": "xv"})
			xk, ek := chamarTool(t, ck, toolDe(t, tk, o.tool), map[string]any{"sess": "xv"})
			if eh != c.erro || ek != c.erro || xh != strings.ReplaceAll(xk, "outro", "sess") || strings.Contains(xh, "pattern") {
				t.Errorf("%+v %s: %v %q\ncontrole: %v %q", c.v, o.path, eh, xh, ek, xk)
			}
			semCookie(o.tool, xh)
			if c.erro && !strings.Contains(xh, "sess") {
				t.Errorf("%+v %s sem sess: %q", c.v, o.path, xh)
			}
		}
		if !c.erro && d.n() != 2*len(opsCookie) || c.erro && d.n() != 0 {
			t.Errorf("%+v: %d requisições", c.v, d.n())
		}
	}

	d := registraCookie(t, varCookie{})
	cs, _ := servir(t, "h")
	tools := nomesDasTools(t, cs)
	n := toolDe(t, tools, "cookie_")
	if b, _ := json.Marshal(tools[n].InputSchema); strings.Contains(string(b), "sess") {
		t.Errorf("10: cookie na entrada: %s", b)
	}
	text, isErr := chamarTool(t, cs, n, map[string]any{"sess": "v"})
	if !isErr || strings.Contains(text, "Cookie:") {
		t.Errorf("10: %v %q", isErr, text)
	}
	semOpcao(t, "10", text)
	if d.n() != 0 {
		t.Errorf("10: %d requisições", d.n())
	}
}
