package cmd

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
)

// formSenha é o sentinela de senha da SPEC-017 (aspas, barra, espaço e ç).
const formSenha = "SENHA-FORM \"\\ ç 7c1e"

// formReq é uma requisição recebida: método, URI, headers que importam e corpo.
type formReq struct{ Line, CType, Auth, Body string }

type formDestino struct {
	*httptest.Server
	mu   sync.Mutex
	reqs []formReq
}

func (d *formDestino) n() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.reqs)
}

func (d *formDestino) last() formReq {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.reqs) == 0 {
		return formReq{}
	}
	return d.reqs[len(d.reqs)-1]
}

// registraForm registra testdata/form-31.yaml como "fm" (3.1) e "fm30" (a
// mesma em 3.0.3), com as chamadas indo para um destino que grava cada uma.
func registraForm(t *testing.T) *formDestino {
	t.Helper()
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
	body, err := os.ReadFile("../testdata/form-31.yaml")
	if err != nil {
		t.Fatal(err)
	}
	mustRun(t, "api", "add", "fm", newFakeAPI(t, string(body)).spec(), "--server", d.URL)
	mustRun(t, "api", "add", "fm30", newFakeAPI(t, strings.Replace(string(body), "openapi: 3.1.0", "openapi: 3.0.3", 1)).spec(), "--server", d.URL)
	t.Setenv("GH_OPENAPI_TOKEN_FM", "TOKEN-FM-1")
	t.Setenv("GH_OPENAPI_TOKEN_FM30", "TOKEN-FM-1")
	return d
}

// semFormSenha confere que nenhum pedaço do sentinela aparece.
func semFormSenha(t *testing.T, what string, ss ...string) {
	t.Helper()
	for _, s := range ss {
		if strings.Contains(s, "SENHA-FORM") || strings.Contains(s, "7c1e") {
			t.Errorf("%s: senha em %q", what, s)
		}
	}
}

// SPEC-017-01, 05, 06, 07, 09, 24, 42, 43: comando gerado (flags e -f),
// call (-f e --input) e a tool enviam a mesma requisição, byte a byte.
func TestFormMesmaRequisicao(t *testing.T) {
	d := registraForm(t)
	input := arquivo(t, `{"username":"u v","passwd":"p&q","scope":"read","creds":{"user":"k"},"hint":"abc"}`)
	for _, api := range []string{"fm", "fm30"} {
		cs, _ := servir(t, api)
		want := formReq{"POST /token", "application/x-www-form-urlencoded; charset=utf-8", "Bearer TOKEN-FM-1", "user=k&hint=abc&passwd=p%26q&scope=read&username=u+v"}
		for _, args := range [][]string{
			{api, "token", "create", "--username", "u v", "--passwd", "p&q", "--scope", "read", "-f", `creds={"user":"k"}`, "--hint", "abc"},
			{api, "token", "create", "--input", input},
			{"call", api, "getToken", "-f", "username=u v", "-f", "passwd=p&q", "-f", "scope=read", "-f", `creds={"user":"k"}`, "-f", "hint=abc"},
			{"call", api, "getToken", "--input", input},
		} {
			mustRun(t, args...)
			if got := d.last(); got != want {
				t.Errorf("%v: %+v", args, got)
			}
		}
		if text, isErr := chamarTool(t, cs, "token_create", json.RawMessage(`{"body":{"username":"u v","passwd":"p&q","scope":"read","creds":{"user":"k"},"hint":"abc"}}`)); isErr || d.last() != want {
			t.Errorf("%s tool: %q %+v", api, text, d.last())
		}
		// Lista e texto por -f no gerado; ordem por campo e a informada dentro.
		mustRun(t, api, "cores", "create", "-f", `fn=["a,b","c"]`, "-f", "name=x y", "-f", `deep={"z":1,"a":2}`)
		if got := d.last().Body; got != "deep%5Bz%5D=1&deep%5Ba%5D=2&fn=a%2Cb,c&name=x+y" {
			t.Errorf("%s cores: %q", api, got)
		}
	}
}

// SPEC-017-07, 13, 21, 45, 61: recusas iguais com e sem --dry-run, nas três
// interfaces, sem envio.
func TestFormRecusas(t *testing.T) {
	d := registraForm(t)
	cs, _ := servir(t, "fm")
	in := arquivo(t, "a=1&b=2")
	for _, c := range []struct {
		args []string
		tool string
		want string
	}{
		{[]string{"fm", "token", "create", "--input", in}, "", "pass the fields as a JSON object"},
		{[]string{"call", "fm", "getToken", "--input", in}, "", "pass the fields as a JSON object"},
		{[]string{"call", "fm", "getToken", "--input", in, "-f", "x=1"}, "", "not both"},
		{[]string{"fm", "token", "create", "--input", arquivo(t, `{"username":"u"}`), "-f", "x=1"}, "", "not both"},
		{[]string{"fm", "token", "create", "--username", "u", "-H", "Content-Type: application/json"}, "", "-H Content-Type does not apply to application/x-www-form-urlencoded"},
		{[]string{"fm", "cores", "create", "-f", "mx=a"}, `{"body":{"mx":"a"}}`, `style "matrix" is not valid for a form-urlencoded field`},
		{[]string{"call", "fm", "cores", "-f", "bad=a"}, `{"body":{"bad":"a"}}`, `style "inexistente" is not valid`},
		{[]string{"fm", "cores", "create", "-f", `deepn={"a":1}`}, `{"body":{"deepn":{"a":1}}}`, "style deepObject is only defined with explode true"},
		{[]string{"fm", "cores", "create", "-f", `fe={"name":1}`, "-f", "name=x"}, `{"body":{"fe":{"name":1},"name":"x"}}`, `the name "name" is also sent by field`},
		{[]string{"fm", "validar", "create", "--n", "x"}, `{"body":{"n":"x"}}`, "n"},
		{[]string{"fm", "validar", "create", "-f", "n=1", "-f", "cor=roxo"}, `{"body":{"n":1,"cor":"roxo"}}`, "cor"},
		{[]string{"fm", "texto", "create", "-f", "a=1"}, `{}`, "schema is not an object (string)"},
	} {
		for _, dry := range []bool{false, true} {
			args := c.args
			if dry {
				args = append(append([]string{}, args...), "--dry-run")
			}
			out, err := run(t, args...)
			if err == nil || !strings.Contains(err.Error(), c.want) || out != "" {
				t.Errorf("%v: %q %v", args, out, err)
			}
		}
		if c.tool != "" {
			tool := map[string]string{"cores": "cores_create", "validar": "validar_create", "texto": "texto_create"}[c.args[1]]
			if c.args[0] == "call" {
				tool = "cores_create"
			}
			if text, isErr := chamarTool(t, cs, tool, json.RawMessage(c.tool)); !isErr || !strings.Contains(text, c.want) {
				t.Errorf("tool %s %s: %q", tool, c.tool, text)
			}
		}
	}
	if d.n() != 0 {
		t.Errorf("%d recusas enviadas", d.n())
	}
}

// SPEC-017-44 e 46: --dry-run com o corpo exato e a senha mascarada; a
// senha, por flag e por -f, chega à API e não aparece em saída, stderr nem
// erro, inclusive na recusa.
func TestFormSenhaCLI(t *testing.T) {
	d := registraForm(t)
	errw := capturaStderr(t)
	esc, _ := json.Marshal(formSenha)
	for _, args := range [][]string{
		{"fm", "token", "create", "--username", "u", "-f", "password=" + formSenha, "--client-secret", formSenha},
		{"call", "fm", "getToken", "-f", "username=u", "-f", "password=" + formSenha, "-f", "client_secret=" + formSenha},
		{"fm", "token", "create", "--input", arquivo(t, `{"username":"u","password":`+string(esc)+`,"client_secret":`+string(esc)+`}`)},
	} {
		out := mustRun(t, append(args, "--dry-run")...)
		want := "POST " + d.URL + "/token\nAuthorization: *** (env)\nContent-Type: application/x-www-form-urlencoded; charset=utf-8\n\nclient_secret=***&password=***&username=u\n"
		if out != want {
			t.Errorf("%v --dry-run: %q", args, out)
		}
		semFormSenha(t, "dry-run", out, errw.String())
		out = mustRun(t, args...)
		semFormSenha(t, "saída", out, errw.String())
		if got := d.last().Body; got != "client_secret=SENHA-FORM+%22%5C+%C3%A7+7c1e&password=SENHA-FORM+%22%5C+%C3%A7+7c1e&username=u" {
			t.Errorf("%v: corpo %q", args, got)
		}
	}
	n := d.n()
	long := strings.Repeat("A", 70) + formSenha
	for _, args := range [][]string{
		{"fm", "token", "create", "--username", "u", "--client-secret", long, "--hint", formSenha, "-f", "password=" + formSenha},
		{"call", "fm", "getToken", "-f", "username=u", "-f", "client_secret=" + long, "-f", "hint=" + formSenha, "-f", "password=" + formSenha},
		{"fm", "login", "create", "--user", "u", "--pin", formSenha},
		{"fm", "login", "create", "--user", "u", "--pin", "1", "--otp", formSenha}, // erro de FieldValue
		{"fm", "token", "create", "--username", "u", "-f", `creds={"password":7}`, "--client-secret", formSenha, "--scope", formSenha},
	} {
		for _, dry := range []bool{false, true} {
			if dry {
				args = append(args, "--dry-run")
			}
			out, err := run(t, args...)
			if err == nil {
				t.Errorf("%v: aceito", args)
				continue
			}
			semFormSenha(t, "recusa", out, err.Error(), errw.String())
		}
	}
	if d.n() != n {
		t.Error("recusa enviou")
	}
}

// SPEC-017-03, 38: ajuda e show dizem o formato; JSON + urlencoded diz os
// dois e qual vai.
func TestFormAjudaEShow(t *testing.T) {
	registraForm(t)
	for _, c := range []struct {
		args []string
		want []string
	}{
		{[]string{"fm", "token", "create", "--help"}, []string{"Body (application/x-www-form-urlencoded; charset=utf-8, required):", "--username", "--client-secret", "-f Password=VALUE", "password: masked in --dry-run; not a tool input"}},
		{[]string{"fm", "cores", "create", "--help"}, []string{"Body (application/x-www-form-urlencoded):", "sent form-encoded"}},
		{[]string{"fm", "misto-json", "create", "--help"}, []string{"Body (application/json):", "Also accepts application/x-www-form-urlencoded; JSON is sent."}},
		{[]string{"fm", "texto", "create", "--help"}, []string{"schema is not an object (string); the command refuses to send"}},
		{[]string{"show", "fm", "getToken"}, []string{"form-urlencoded (application/x-www-form-urlencoded; charset=utf-8)"}},
		{[]string{"show", "fm", "mistoJSON"}, []string{"JSON (application/json); also accepts application/x-www-form-urlencoded"}},
		{[]string{"show", "fm", "mistoMultipart"}, []string{"multipart/form-data; files: f (path); also accepts application/x-www-form-urlencoded"}},
	} {
		out := mustRun(t, c.args...)
		contem(t, out, c.want...)
		if c.args[1] != "texto" && strings.Contains(out, "unsupported format") {
			t.Errorf("%v: %s", c.args, out)
		}
	}
}

// SPEC-017-38, 40, 41: JSON + urlencoded envia JSON; multipart +
// urlencoded sem arquivo, multipart; urlencoded + xml, urlencoded.
func TestFormMaisDeUmFormato(t *testing.T) {
	d := registraForm(t)
	cs, _ := servir(t, "fm")
	for _, c := range []struct {
		args  []string
		tool  string
		ctype string
	}{
		{[]string{"fm", "misto-json", "create", "--a", "b"}, "misto_json_create", "application/json"},
		{[]string{"fm", "misto-json", "create", "-f", "a=b"}, "misto_json_create", "application/json"},
		{[]string{"fm", "misto-json", "create", "--input", arquivo(t, `{"a":"b"}`)}, "misto_json_create", "application/json"},
		{[]string{"call", "fm", "mistoJSON", "-f", "a=b"}, "misto_json_create", "application/json"},
		{[]string{"call", "fm", "mistoJSON", "--input", arquivo(t, `{"a":"b"}`)}, "misto_json_create", "application/json"},
		{[]string{"fm", "misto-multipart", "create", "--a", "b"}, "misto_multipart_create", "multipart/form-data"},
		{[]string{"call", "fm", "mistoMultipart", "-f", "a=b"}, "misto_multipart_create", "multipart/form-data"},
		{[]string{"fm", "xml", "create", "--a", "b"}, "xml_create", "application/x-www-form-urlencoded"},
	} {
		mustRun(t, c.args...)
		if got := d.last().CType; !strings.HasPrefix(got, c.ctype) {
			t.Errorf("%v: %q", c.args, got)
		}
		if text, isErr := chamarTool(t, cs, c.tool, map[string]any{"body": map[string]any{"a": "b"}}); isErr || !strings.HasPrefix(d.last().CType, c.ctype) {
			t.Errorf("tool %s: %q %q", c.tool, text, d.last().CType)
		}
	}
}

// SPEC-017-34, 40: Swagger 2.0 pelas três interfaces.
func TestFormSwagger2CLI(t *testing.T) {
	isolate(t)
	d := &formDestino{}
	d.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		d.mu.Lock()
		d.reqs = append(d.reqs, formReq{r.Method + " " + r.URL.RequestURI(), r.Header.Get("Content-Type"), "", string(b)})
		d.mu.Unlock()
	}))
	t.Cleanup(d.Close)
	body, err := os.ReadFile("../testdata/swagger2-form.yaml")
	if err != nil {
		t.Fatal(err)
	}
	mustRun(t, "api", "add", "f2", newFakeAPI(t, string(body)).spec(), "--server", d.URL)
	cs, _ := servir(t, "f2")
	want := formReq{"POST /ausente", "application/x-www-form-urlencoded", "", "multi=a&multi=b&nome=x&pipes=a%7Cb"}
	mustRun(t, "f2", "ausente", "create", "--nome", "x", "-f", `pipes=["a","b"]`, "-f", `multi=["a","b"]`)
	if d.last() != want {
		t.Errorf("gerado: %+v", d.last())
	}
	mustRun(t, "call", "f2", "semConsumes", "-f", "nome=x", "-f", `pipes=["a","b"]`, "-f", `multi=["a","b"]`)
	if d.last() != want {
		t.Errorf("call: %+v", d.last())
	}
	if text, isErr := chamarTool(t, cs, "ausente_create", map[string]any{"body": map[string]any{"nome": "x", "pipes": []string{"a", "b"}, "multi": []string{"a", "b"}}}); isErr || d.last() != want {
		t.Errorf("tool: %q %+v", text, d.last())
	}
	if _, err := run(t, "f2", "ausente", "create", "--nome=", "--dry-run"); err == nil || !strings.Contains(err.Error(), "allowEmptyValue") {
		t.Errorf("vazio sem allowEmptyValue: %v", err)
	}
	mustRun(t, "f2", "misto", "create", "--nome", "x")
	if !strings.HasPrefix(d.last().CType, "multipart/form-data") {
		t.Errorf("misto sem arquivo: %+v", d.last())
	}
	mustRun(t, "call", "f2", "misto", "-f", "nome=x")
	if !strings.HasPrefix(d.last().CType, "multipart/form-data") {
		t.Errorf("call misto sem arquivo: %+v", d.last())
	}
	if text, isErr := chamarTool(t, cs, "misto_create", map[string]any{"body": map[string]any{"nome": "x"}}); isErr || !strings.HasPrefix(d.last().CType, "multipart/form-data") {
		t.Errorf("tool misto sem arquivo: %q %+v", text, d.last())
	}
}
