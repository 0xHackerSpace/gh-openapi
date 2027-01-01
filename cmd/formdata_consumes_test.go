package cmd

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/files"
)

// SPEC-021: formData do Swagger 2.0 com consumes JSON vai como formulário,
// igual pelo comando gerado, pelo call, pela tool e no --dry-run.

const (
	sw2Consumes       = "../testdata/swagger2-consumes.yaml"
	sw2ConsumesGlobal = "../testdata/swagger2-consumes-global.yaml"
	arqConsumes       = "CONTEUDO-SPEC021"
)

// registraConsumes registra a fixture de consumes da operação como "c2" e a
// de consumes global com cada lista como "g0", "g1"...; as chamadas vão
// para um alvo que grava as requisições.
func registraConsumes(t *testing.T, globals ...string) *upAlvo {
	t.Helper()
	isolate(t)
	a := novoUpAlvo(t)
	mustRun(t, "api", "add", "c2", sw2Consumes, "--server", a.URL)
	raw, err := os.ReadFile(sw2ConsumesGlobal)
	if err != nil {
		t.Fatal(err)
	}
	for i, g := range globals {
		p := filepath.Join(t.TempDir(), "spec.yaml")
		os.WriteFile(p, []byte(strings.Replace(string(raw), "consumes: GLOBAL", "consumes: "+g, 1)), 0o600)
		mustRun(t, "api", "add", "g"+string(rune('0'+i)), p, "--server", a.URL)
	}
	return a
}

// resumo resume o pedido: linha, Content-Type sem o boundary e o corpo, ou
// as partes do multipart.
func resumo(p pedido) string {
	ct := p.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "multipart/form-data; boundary=") {
		return p.Method + " " + p.URI + "\nmultipart/form-data\n" + strings.Join(p.Parts, "\n")
	}
	return p.Method + " " + p.URI + "\n" + ct + "\n" + p.Body
}

// SPEC-021-08 (T08): para cada caso de 01 a 05, 16, 18 e 19, o comando
// gerado, o call e a tool enviam a mesma requisição, e o --dry-run mostra
// a mesma linha, o mesmo Content-Type e o mesmo corpo.
func TestFormDataConsumesTresInterfaces(t *testing.T) {
	globals := []string{
		"[application/json, application/x-www-form-urlencoded]",
		"[application/json, multipart/form-data]",
		"[application/json, multipart/form-data, application/x-www-form-urlencoded]",
		"[multipart/form-data]",
		"[application/x-www-form-urlencoded]",
		`["*/*"]`,
	}
	a := registraConsumes(t, globals...)
	dir := t.TempDir()
	arquivo := arq(t, dir, "a.txt", arqConsumes)
	d, err := files.NewDirs([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	const (
		url   = "application/x-www-form-urlencoded\nnome=x"
		mp    = "multipart/form-data\nnome|||x"
		mpArq = "multipart/form-data\nnome|||x\narquivo|a.txt|text/plain; charset=utf-8|" + arqConsumes
	)
	type caso struct {
		path, id string
		file     bool
		want     string
	}
	porAPI := map[string][]caso{
		"c2": {
			{"json-url", "jsonUrl", false, url}, {"url-json", "urlJson", false, url}, // 01
			{"json-mp", "jsonMp", false, mp}, {"so-mp", "soMp", false, mp}, // 02
			{"json-mp-arq", "jsonMpArq", false, mp}, {"json-mp-arq", "jsonMpArq", true, mpArq}, // 03
			{"tres", "tres", false, mp}, {"tres-arq", "tresArq", true, mpArq}, // 04
			{"so-json", "soJson", false, url}, {"so-xml", "soXml", false, url}, {"so-json-arq", "soJsonArq", true, mpArq}, // 05
			{"vazio", "consumesVazio", false, url},                                                                                   // 18
			{"curinga", "curinga", false, url}, {"json-curinga", "jsonCuringa", false, url}, {"mp-curinga", "mpCuringa", false, url}, // 19
			{"curinga-arq", "curingaArq", true, mpArq}, {"mp-curinga-arq", "mpCuringaArq", true, mpArq},
			{"ref", "refUrl", false, url}, {"item", "itemUrl", false, url},
		},
		"g0": {{"txt", "txt", false, url}, {"arq", "arq", false, url}, {"so-json", "opJson", false, url}},                                                                   // 01, 16
		"g1": {{"txt", "txt", false, mp}, {"arq", "arq", true, mpArq}, {"url", "opUrl", false, url}, {"so-json", "opJson", false, mp}, {"curinga", "opCuringa", false, mp}}, // 02, 03, 07, 16, 19
		"g2": {{"txt", "txt", false, mp}, {"arq", "arq", true, mpArq}},                                                                                                      // 04
		"g3": {{"so-json", "opJson", false, mp}, {"vazio", "opVazio", false, url}, {"vazio-arq", "opVazioArq", true, mpArq}},                                                // 16, 18
		"g4": {{"vazio-arq", "opVazioArq", true, mpArq}, {"so-json", "opJson", false, url}},                                                                                 // 18, 16
		"g5": {{"txt", "txt", false, url}, {"arq", "arq", true, mpArq}},                                                                                                     // 19
	}
	for api, cs := range porAPI {
		mcp, _ := servirUp(t, api, d)
		for _, c := range cs {
			gen := []string{api, c.path, "create", "-f", "nome=x"}
			call := []string{"call", api, c.id, "-f", "nome=x"}
			body := map[string]any{"nome": "x"}
			if c.file {
				gen = append(gen, "--arquivo", arquivo)
				call = append(call, "-f", "arquivo=@"+arquivo)
				body["arquivo"] = "a.txt"
			}
			want := "POST /" + c.path + "\n" + c.want
			for _, args := range [][]string{gen, call} {
				mustRun(t, args...)
				if got := resumo(a.last()); got != want {
					t.Errorf("%v:\n%s\nesperava\n%s", args, got, want)
				}
			}
			if text, isErr := chamarTool(t, mcp, strings.ReplaceAll(c.path, "-", "_")+"_create", map[string]any{"body": body}); isErr {
				t.Errorf("%s %s tool: %s", api, c.id, text)
			} else if got := resumo(a.last()); got != want {
				t.Errorf("%s %s tool:\n%s\nesperava\n%s", api, c.id, got, want)
			}
			n := a.n()
			for _, args := range [][]string{gen, call} {
				out := mustRun(t, append(args, "--dry-run")...)
				ct, rest, _ := strings.Cut(c.want, "\n")
				if !strings.HasPrefix(out, "POST "+a.URL+"/"+c.path+"\n") || !strings.Contains(out, "Content-Type: "+ct) || strings.Contains(out, "application/json") {
					t.Errorf("%v --dry-run: %s", args, out)
				}
				if ct == "multipart/form-data" {
					contem(t, out, "Body: multipart/form-data", `field nome: text "x"`)
					if c.file {
						contem(t, out, "field arquivo: file "+arquivo+", sent as a.txt, "+strconv.Itoa(len(arqConsumes))+" bytes, text/plain; charset=utf-8")
					}
				} else if !strings.HasSuffix(out, "\n\n"+rest+"\n") {
					t.Errorf("%v --dry-run: %q", args, out)
				}
			}
			if a.n() != n {
				t.Errorf("%s %s: --dry-run enviou", api, c.id)
			}
		}
	}
}

// SPEC-021-06: urlencoded com o charset declarado; multipart com o boundary
// gerado, sem o charset declarado.
func TestFormDataConsumesContentType(t *testing.T) {
	a := registraConsumes(t)
	mustRun(t, "c2", "charset", "create", "-f", "nome=x")
	if got := a.last().Header.Get("Content-Type"); got != "application/x-www-form-urlencoded; charset=utf-8" {
		t.Errorf("charset: %q", got)
	}
	mustRun(t, "c2", "mp-charset", "create", "-f", "nome=x")
	if got := a.last().Header.Get("Content-Type"); !strings.HasPrefix(got, "multipart/form-data; boundary=") || strings.Contains(got, "charset") {
		t.Errorf("mp-charset: %q", got)
	}
	mustRun(t, "c2", "so-json", "create", "-f", "nome=x")
	if got := a.last().Header.Get("Content-Type"); got != "application/x-www-form-urlencoded" {
		t.Errorf("padrão: %q", got)
	}
}

// SPEC-021-09: ajuda e show não citam JSON nem curinga e citam o formato
// enviado.
func TestFormDataConsumesAjudaEShow(t *testing.T) {
	registraConsumes(t, "[application/json, multipart/form-data]")
	for _, c := range []struct {
		api, path, id, want string
	}{
		{"c2", "json-url", "jsonUrl", "application/x-www-form-urlencoded"},
		{"c2", "json-mp", "jsonMp", "multipart/form-data"},
		{"c2", "json-mp-arq", "jsonMpArq", "multipart/form-data"},
		{"c2", "tres", "tres", "multipart/form-data"},
		{"c2", "so-json", "soJson", "application/x-www-form-urlencoded"},
		{"c2", "so-xml-arq", "soXmlArq", "multipart/form-data"},
		{"c2", "vazio", "consumesVazio", "application/x-www-form-urlencoded"},
		{"c2", "curinga", "curinga", "application/x-www-form-urlencoded"},
		{"c2", "json-curinga", "jsonCuringa", "application/x-www-form-urlencoded"},
		{"c2", "mp-curinga-arq", "mpCuringaArq", "multipart/form-data"},
		{"g0", "txt", "txt", "multipart/form-data"},
		{"g0", "so-json", "opJson", "multipart/form-data"},
	} {
		for _, out := range []string{mustRun(t, c.api, c.path, "create", "--help"), mustRun(t, "show", c.api, c.id)} {
			contem(t, out, c.want)
			for _, no := range []string{"application/json", "*/*", "multipart/*", "application/xml"} {
				if strings.Contains(out, no) {
					t.Errorf("%s %s cita %s:\n%s", c.api, c.id, no, out)
				}
			}
		}
	}
}

// SPEC-021-10 e 11: senha mascarada no --dry-run, lista pelo
// collectionFormat, allowEmptyValue e recusas da validação sem envio.
func TestFormDataConsumesSenhaEValidacao(t *testing.T) {
	a := registraConsumes(t)
	for _, path := range []string{"json-url", "so-json"} {
		out := mustRun(t, "c2", path, "create", "-f", "nome=x", "-f", `tags=["a","b"]`, "--vazio=", "--password", "SENHA-021", "--dry-run")
		if !strings.HasSuffix(out, "\n\nnome=x&password=***&tags=a%7Cb&vazio=\n") || strings.Contains(out, "SENHA-021") {
			t.Errorf("%s --dry-run: %q", path, out)
		}
		mustRun(t, "c2", path, "create", "-f", "nome=x", "--password", "SENHA-021")
		if got := a.last().Body; got != "nome=x&password=SENHA-021" {
			t.Errorf("%s: %q", path, got)
		}
	}
	// multipart: a senha vai como parte de texto, como hoje
	mustRun(t, "c2", "json-mp", "create", "-f", "nome=x", "--password", "SENHA-021")
	if got := strings.Join(a.last().Parts, ","); got != "nome|||x,password|||SENHA-021" {
		t.Errorf("multipart: %s", got)
	}
	n := a.n()
	const array = "field tags (-f tags=...): value must be an array"
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"c2", "json-url", "create", "-f", "tags=a"}, array},
		{[]string{"c2", "json-url", "create", "--nome="}, "--nome: empty value is not allowed (allowEmptyValue is not true)"},
		{[]string{"call", "c2", "jsonUrl", "-f", "nome=x", "-f", `tags={"a":1}`}, array},
		{[]string{"c2", "json-mp", "create", "-f", `tags={"a":1}`}, array},
	} {
		args := c.args
		for _, dry := range []bool{false, true} {
			if dry {
				args = append(args, "--dry-run")
			}
			if out, err := run(t, args...); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%v: %q %v", args, out, err)
			}
		}
	}
	if _, err := run(t, "c2", "json-url", "create", "--nome=", "--dry-run"); err == nil || !strings.Contains(err.Error(), "allowEmptyValue") {
		t.Errorf("nome vazio: %v", err)
	}
	if a.n() != n {
		t.Errorf("%d recusas enviadas", a.n()-n)
	}
}

// SPEC-021-17: arquivo sem multipart recusado pela flag do campo, -f no
// call, --input e --dry-run, sem requisição; sem arquivo, urlencoded.
func TestFormDataConsumesArquivoSemMultipart(t *testing.T) {
	a := registraConsumes(t, "[application/json, application/x-www-form-urlencoded]")
	arquivo := arq(t, t.TempDir(), "a.txt", arqConsumes)
	const msg = "arquivo: the file field requires multipart/form-data, which this operation does not accept; nothing was sent"
	in := filepath.Join(t.TempDir(), "in.json")
	os.WriteFile(in, []byte(`{"nome":"x","arquivo":"a.txt"}`), 0o600)
	for _, args := range [][]string{
		{"c2", "json-url-arq", "create", "--nome", "x", "--arquivo", arquivo},
		{"c2", "url-arq", "create", "--nome", "x", "--arquivo", arquivo},
		{"c2", "json-url-arq", "create", "--input", in},
		{"call", "c2", "jsonUrlArq", "-f", "nome=x", "-f", "arquivo=@" + arquivo},
		{"call", "c2", "urlArq", "-f", "nome=x", "-f", "arquivo=@" + arquivo},
		{"call", "c2", "jsonUrlArq", "--input", in},
		{"g0", "arq", "create", "--nome", "x", "--arquivo", arquivo},
	} {
		for _, dry := range []bool{false, true} {
			if dry {
				args = append(args, "--dry-run")
			}
			out, err := run(t, args...)
			if err == nil || err.Error() != msg || out != "" {
				t.Errorf("%v: %q %v", args, out, err)
			}
		}
	}
	if a.n() != 0 {
		t.Fatalf("%d requisições", a.n())
	}
	for _, args := range [][]string{
		{"c2", "json-url-arq", "create", "--nome", "x"},
		{"call", "c2", "urlArq", "-f", "nome=x"},
	} {
		mustRun(t, args...)
		if got := resumo(a.last()); !strings.HasSuffix(got, "\napplication/x-www-form-urlencoded\nnome=x") {
			t.Errorf("%v: %s", args, got)
		}
	}
}

// SPEC-021-18: a spec com $ref externo registrada (instantâneo regravado)
// mantém consumes: [] — a operação vai pelo padrão, não pelo global.
func TestFormDataConsumesVazioRegistrado(t *testing.T) {
	isolate(t)
	a := novoUpAlvo(t)
	dir := t.TempDir()
	for _, f := range []string{"api.yaml", "defs.yaml"} {
		b, err := os.ReadFile(filepath.Join("../testdata/swagger2-consumes-split", f))
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(dir, f), b, 0o600)
	}
	mustRun(t, "api", "add", "cv", filepath.Join(dir, "api.yaml"), "--server", a.URL)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	mustRun(t, "cv", "vazio", "create", "-f", "nome=x")
	if got := resumo(a.last()); got != "POST /vazio\napplication/x-www-form-urlencoded\nnome=x" {
		t.Errorf("vazio: %s", got)
	}
	mustRun(t, "cv", "herda", "create", "-f", "nome=x")
	if got := resumo(a.last()); got != "POST /herda\nmultipart/form-data\nnome|||x" {
		t.Errorf("herda: %s", got)
	}
}

// SPEC-021-09 e 17 pelo global: tool sem JSON na descrição; arquivo sem
// multipart recusado também pelo call e pela tool, sem requisição.
func TestFormDataConsumesGlobalToolECall(t *testing.T) {
	a := registraConsumes(t, "[application/json, application/x-www-form-urlencoded]", "[application/json, multipart/form-data]")
	dir := t.TempDir()
	arquivo := arq(t, dir, "a.txt", arqConsumes)
	d, err := files.NewDirs([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	const msg = "arquivo: the file field requires multipart/form-data, which this operation does not accept; nothing was sent"
	for _, dry := range []bool{false, true} {
		args := []string{"call", "g0", "arq", "-f", "nome=x", "-f", "arquivo=@" + arquivo}
		if dry {
			args = append(args, "--dry-run")
		}
		if out, err := run(t, args...); err == nil || err.Error() != msg || out != "" {
			t.Errorf("%v: %q %v", args, out, err)
		}
	}
	for api, want := range map[string]map[string]string{
		"g0": {"txt_create": "application/x-www-form-urlencoded", "so_json_create": "application/x-www-form-urlencoded", "arq_create": "application/x-www-form-urlencoded"},
		"g1": {"txt_create": "multipart/form-data", "so_json_create": "multipart/form-data", "arq_create": "multipart/form-data"},
	} {
		cs, _ := servirUp(t, api, d)
		ts := nomesDasTools(t, cs)
		for name, ct := range want {
			body, _ := props(t, ts[name])["body"].(map[string]any)
			bd, _ := body["description"].(string)
			desc := ts[name].Description + "\n" + bd
			if !strings.Contains(desc, ct) || strings.Contains(desc, "application/json") {
				t.Errorf("%s %s: %s", api, name, desc)
			}
		}
		if api == "g0" {
			if text, isErr := chamarTool(t, cs, "arq_create", map[string]any{"body": map[string]any{"nome": "x", "arquivo": "a.txt"}}); !isErr || !strings.Contains(text, msg) {
				t.Errorf("tool: %q", text)
			}
		}
	}
	if a.n() != 0 {
		t.Errorf("%d requisições", a.n())
	}
}
