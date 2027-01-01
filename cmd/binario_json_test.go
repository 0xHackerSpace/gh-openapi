package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/0xHackerSpace/gh-openapi/internal/files"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// SPEC-028: corpo JSON com schema string binária na raiz é validado como
// string JSON, igual pelo comando gerado, pelo call, pela tool e no
// --dry-run.

const (
	sw2BinJSON = "../testdata/swagger2-binario-json.yaml"
	bin30JSON  = "../testdata/binario-json-30.yaml"
	bin31JSON  = "../testdata/binario-json-31.yaml"
	// pngBin é a assinatura do PNG e o começo de um bloco: bytes que não
	// são JSON.
	pngBin = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"
)

// registraBinJSON registra a fixture 2.0 uma vez por consumes global (""
// tira a linha), como "b0", "b1"..., e as fixtures 3.0 e 3.1 como "b30" e
// "b31"; as chamadas vão para um alvo que grava as requisições.
func registraBinJSON(t *testing.T, globals ...string) *upAlvo {
	t.Helper()
	isolate(t)
	a := novoUpAlvo(t)
	raw, err := os.ReadFile(sw2BinJSON)
	if err != nil {
		t.Fatal(err)
	}
	for i, g := range globals {
		p := filepath.Join(t.TempDir(), "spec.yaml")
		if err := os.WriteFile(p, []byte(strings.Replace(string(raw), "consumes: GLOBALC\n", g+"\n", 1)), 0o600); err != nil {
			t.Fatal(err)
		}
		mustRun(t, "api", "add", "b"+string(rune('0'+i)), p, "--server", a.URL)
	}
	mustRun(t, "api", "add", "b30", bin30JSON, "--server", a.URL)
	mustRun(t, "api", "add", "b31", bin31JSON, "--server", a.URL)
	return a
}

// binCaso é uma chamada de op binária: o corpo em JSON (ou bytes que não
// são JSON, só na CLI) e o resultado esperado: "" é recusa sem envio.
type binCaso struct {
	api, path, id, ctype string
	corpo, want          string
}

// tresBin confere o caso pelo comando gerado, pelo call, pela tool (quando
// o corpo é JSON) e no --dry-run dos dois: a mesma requisição, ou a recusa
// sem envio, com o motivo da CLI na tool. Devolve o erro da CLI na recusa.
func tresBin(t *testing.T, a *upAlvo, cs *mcp.ClientSession, c binCaso) string {
	t.Helper()
	in := corpoArq(t, c.corpo)
	gen, call := []string{c.api, c.path, "create", "--input", in}, []string{"call", c.api, c.id, "--input", in}
	var tool any
	isJSON := json.Unmarshal([]byte(c.corpo), &tool) == nil
	name := strings.ReplaceAll(c.path, "-", "_") + "_create"
	n := a.n()
	if c.want == "" {
		var msg string
		for _, args := range [][]string{gen, call, append(gen, "--dry-run"), append(call, "--dry-run")} {
			out, err := run(t, args...)
			if err == nil {
				t.Errorf("%v: %q aceito: %q", args, c.corpo, out)
				continue
			}
			msg = err.Error()
			if !utf8.ValidString(msg) || strings.ContainsAny(msg, "\x00\x1a\r") {
				t.Errorf("%v: controle no erro: %q", args, msg)
			}
		}
		if isJSON && tool != nil { // body: null na tool é corpo não informado (decisão 1A do plano)
			text, isErr := chamarTool(t, cs, name, map[string]any{"body": tool})
			if _, motivo, _ := strings.Cut(msg, "\n"); !isErr || !strings.Contains(text, motivo) {
				t.Errorf("%s %s %q: tool %v %q, CLI %q", c.api, name, c.corpo, isErr, text, msg)
			}
		}
		if a.n() != n {
			t.Errorf("%s %s %q: enviou na recusa", c.api, c.id, c.corpo)
		}
		return msg
	}
	want := "POST /" + c.path + "\n" + c.ctype + "\n" + c.want
	for _, args := range [][]string{gen, call} {
		if out, err := run(t, args...); err != nil || resumo(a.last()) != want {
			t.Errorf("%v: %v %q %q", args, err, out, resumo(a.last()))
		}
	}
	if isJSON && tool != nil {
		if text, isErr := chamarTool(t, cs, name, map[string]any{"body": tool}); isErr || resumo(a.last()) != want {
			t.Errorf("%s %s: %s %q", c.api, name, text, resumo(a.last()))
		}
	}
	n = a.n()
	for _, args := range [][]string{gen, call} {
		out, err := run(t, append(args, "--dry-run")...)
		if err != nil || !strings.HasPrefix(out, "POST "+a.URL+"/"+c.path+"\n") || !strings.Contains(out, "Content-Type: "+c.ctype+"\n") || !strings.HasSuffix(out, "\n\n"+c.want+"\n") {
			t.Errorf("%v --dry-run: %v %q", args, err, out)
		}
	}
	if a.n() != n {
		t.Errorf("%s %s: --dry-run enviou", c.api, c.id)
	}
	return ""
}

// SPEC-028-06, 08 (3.1), 11 a 14 e 16 a 18 (T02): caracterização, verde
// antes e depois da mudança.
func TestBinarioJSONBase(t *testing.T) {
	a := registraBinJSON(t, "")
	dir := t.TempDir()
	png, pdf := arq(t, dir, "f.png", pngBin), arq(t, dir, "f.pdf", pngBin)
	d, err := files.NewDirs([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	const octet = "Content-Type: application/octet-stream"

	// 06: a base do aceite
	mustRun(t, "b0", "bin-sem", "create", "--input", corpoArq(t, `"abc"`))
	if got := resumo(a.last()); got != "POST /bin-sem\napplication/json\n\"abc\"" {
		t.Errorf("06: %q", got)
	}
	for _, api := range []string{"b0", "b30"} {
		// 16: o misto sem -H sai JSON
		mustRun(t, api, "misto", "create", "--input", corpoArq(t, `"abc"`))
		if got := resumo(a.last()); got != "POST /misto\napplication/json\n\"abc\"" {
			t.Fatalf("16 %s: %q (parar: plano diverge)", api, got)
		}
		// 17: com -H octet-stream, o PNG vai byte a byte
		gen, call := []string{api, "misto", "create", "--input", png, "-H", octet}, []string{"call", api, "misto", "--input", png, "-H", octet}
		for _, args := range [][]string{gen, call} {
			mustRun(t, args...)
			if got := resumo(a.last()); got != "POST /misto\napplication/octet-stream\n"+pngBin {
				t.Fatalf("17 %v: %q (parar: plano diverge)", args, got)
			}
			n := a.n()
			out := mustRun(t, append(args, "--dry-run")...)
			if !strings.HasPrefix(out, "POST "+a.URL+"/misto\n") || !strings.Contains(out, octet+"\n") || !strings.HasSuffix(out, "\n\n"+pngBin+"\n") || a.n() != n {
				t.Fatalf("17 %v --dry-run: %q (parar: plano diverge)", args, out)
			}
		}
	}
	// 18: tipo não declarado é recusado sem envio
	n := a.n()
	for _, args := range [][]string{{"b0", "bin-sem", "create", "--input", png, "-H", octet}, {"call", "b0", "binSem", "--input", png, "-H", octet}} {
		if _, err := run(t, args...); err == nil || !strings.Contains(err.Error(), `Content-Type has unexpected value "application/octet-stream"`) {
			t.Fatalf("18 %v: %v (parar: plano diverge)", args, err)
		}
	}
	if a.n() != n {
		t.Fatal("18: enviou (parar: plano diverge)")
	}

	cs30, _ := servirUp(t, "b30", d)
	cs31, _ := servirUp(t, "b31", d)
	cs0, _ := servirUp(t, "b0", d)
	// 08 na 3.1 e 14: fora do desvio de binário
	for _, c := range []binCaso{
		{api: "b31", path: "nulo", id: "nulo", corpo: `1`},
		{api: "b31", path: "nulo", id: "nulo", ctype: "application/json", corpo: `"abc"`, want: `"abc"`},
		{api: "b31", path: "nulo", id: "nulo", ctype: "application/json", corpo: `null`, want: `null`},
		{api: "b0", path: "objeto", id: "objeto", ctype: "application/json", corpo: `{"a":"x"}`, want: `{"a":"x"}`},
		{api: "b0", path: "objeto", id: "objeto", corpo: `1`},
		{api: "b0", path: "str", id: "str", ctype: "application/json", corpo: `"abc"`, want: `"abc"`},
		{api: "b0", path: "str", id: "str", corpo: `1`},
		{api: "b30", path: "anyof", id: "anyof", ctype: "application/json", corpo: `"abc"`, want: `"abc"`},
		{api: "b30", path: "anyof", id: "anyof", ctype: "application/json", corpo: `null`, want: `null`},
		{api: "b30", path: "anyof", id: "anyof", corpo: `1`},
		{api: "b31", path: "cmt", id: "cmt", ctype: "application/json", corpo: `"abc"`, want: `"abc"`},
		{api: "b31", path: "cmt", id: "cmt", corpo: `1`},
		{api: "b0", path: "byte", id: "byte", ctype: "application/json", corpo: `"abc"`, want: `"abc"`},
		{api: "b0", path: "byte", id: "byte", corpo: `1`},
		{api: "b30", path: "vnd-obj", id: "vndObj", ctype: "application/vnd.x+json", corpo: `{"a":"x"}`, want: `{"a":"x"}`},
		{api: "b30", path: "vnd-obj", id: "vndObj", corpo: `1`},
		{api: "b30", path: "vnd-obj", id: "vndObj", corpo: `"abc"`},
	} {
		cs := map[string]*mcp.ClientSession{"b0": cs0, "b30": cs30, "b31": cs31}[c.api]
		tresBin(t, a, cs, c)
	}
	// base do motivo de null sem nulo num corpo JSON string
	if msg := tresBin(t, a, cs0, binCaso{api: "b0", path: "str", id: "str", corpo: `null`}); !strings.Contains(msg, "body: Value is not nullable") {
		t.Errorf("str null: %q", msg)
	}
	// base de texto de 03: abc sem aspas no objeto
	if msg := tresBin(t, a, cs0, binCaso{api: "b0", path: "objeto", id: "objeto", corpo: "abc"}); !strings.Contains(msg, "body: invalid character 'a' looking for beginning of value") {
		t.Errorf("03 base: %q", msg)
	}
	// base da tool: body null é corpo não informado
	if text, isErr := chamarTool(t, cs0, "bin_sem_create", map[string]any{"body": nil}); !isErr || !strings.Contains(text, "body: value is required but missing") {
		t.Errorf("tool null: %v %q", isErr, text)
	}

	// 12: corpo inteiro arquivo, pela CLI e pela tool
	for _, c := range []struct{ api, path, id, file, ctype string }{
		{"b0", "octet", "octet", png, "application/octet-stream"},
		{"b0", "bin-def-octet", "binDefOctet", png, "application/octet-stream"},
		{"b30", "octet", "octet", png, "application/octet-stream"},
		{"b30", "qualquer", "qualquer", png, "image/png"},
		{"b30", "app", "app", pdf, "application/pdf"},
	} {
		want := "POST /" + c.path + "\n" + c.ctype + "\n" + pngBin
		for _, args := range [][]string{{c.api, c.path, "create", "--input", c.file}, {"call", c.api, c.id, "--input", c.file}} {
			mustRun(t, args...)
			if got := resumo(a.last()); got != want {
				t.Errorf("12 %v: %q", args, got)
			}
		}
		cs := map[string]*mcp.ClientSession{"b0": cs0, "b30": cs30}[c.api]
		if text, isErr := chamarTool(t, cs, strings.ReplaceAll(c.path, "-", "_")+"_create", map[string]any{"body": c.file}); isErr || resumo(a.last()) != want {
			t.Errorf("12 tool %s %s: %s %q", c.api, c.path, text, resumo(a.last()))
		}
	}
	// 12, decisão 7: só */* ou application/* binário, com -H JSON, segue
	// mandando o arquivo cru
	for _, path := range []string{"qualquer", "app"} {
		for _, args := range [][]string{{"b30", path, "create", "--input", png, "-H", "Content-Type: application/json"}, {"call", "b30", path, "--input", png, "-H", "Content-Type: application/json"}} {
			mustRun(t, args...)
			if got := resumo(a.last()); got != "POST /"+path+"\napplication/json\n"+pngBin {
				t.Errorf("12 %v: %q", args, got)
			}
		}
	}
	// 12 na mesma sessão e no mesmo documento: a validação em JSON não muda
	// o schema compartilhado (#/definitions/Bin) do octet-stream irmão
	if _, isErr := chamarTool(t, cs0, "bin_def_create", map[string]any{"body": "abc"}); isErr || resumo(a.last()) != "POST /bin-def\napplication/json\n\"abc\"" {
		t.Errorf("bin_def_create: %q", resumo(a.last()))
	}
	if text, isErr := chamarTool(t, cs0, "bin_def_octet_create", map[string]any{"body": png}); isErr || resumo(a.last()) != "POST /bin-def-octet\napplication/octet-stream\n"+pngBin {
		t.Errorf("bin_def_octet_create: %s %q", text, resumo(a.last()))
	}

	// 13: multipart, urlencoded, formData e propriedade binária
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"call", "b30", "multi", "-f", "f=@" + png}, "POST /multi\nmultipart/form-data\nf|f.png|image/png|" + pngBin},
		{[]string{"call", "b30", "url", "-f", "f=abc"}, "POST /url\napplication/x-www-form-urlencoded\nf=abc"},
		{[]string{"call", "b0", "form", "-f", "f=@" + png}, "POST /form\nmultipart/form-data\nf|f.png|image/png|" + pngBin},
		{[]string{"call", "b0", "binProp", "-f", "f=abc"}, "POST /bin-prop\napplication/json\n{\"f\":\"abc\"}"},
	} {
		mustRun(t, c.args...)
		if got := resumo(a.last()); got != c.want {
			t.Errorf("13 %v: %q", c.args, got)
		}
	}
	if _, err := run(t, "call", "b0", "binProp", "--input", corpoArq(t, `{"f":1}`)); err == nil || !strings.Contains(err.Error(), "value must be a string") {
		t.Errorf("13 bin-prop {\"f\":1}: %v", err)
	}

	// 11: ajuda, show e schema da tool de antes
	for _, c := range []struct{ api, path, id, ctype string }{
		{"b0", "bin-sem", "binSem", "application/json"}, {"b0", "bin-vnd", "binVnd", "application/vnd.x+json"},
		{"b30", "json", "json", "application/json"}, {"b31", "json", "json", "application/json"},
	} {
		contem(t, mustRun(t, c.api, c.path, "create", "--help"), "Body ("+c.ctype+", required):\n  string: use --input (or -f when it is an object)\n")
		contem(t, mustRun(t, "show", c.api, c.id), "Body:\n  "+c.ctype+"\n  sent as: JSON ("+c.ctype+")\n")
	}
	for _, c := range []struct {
		cs         *mcp.ClientSession
		tool, want string
	}{
		{cs0, "bin_sem_create", `{"additionalProperties":false,"properties":{"body":{"description":"JSON body (application/json).","format":"binary","type":"string"}},"required":["body"],"type":"object"}`},
		{cs0, "bin_vnd_create", `{"additionalProperties":false,"properties":{"body":{"description":"JSON body (application/vnd.x+json).","format":"binary","type":"string"}},"required":["body"],"type":"object"}`},
		{cs0, "bin_def_create", `{"$defs":{"Bin":{"format":"binary","type":"string"}},"additionalProperties":false,"properties":{"body":{"$ref":"#/$defs/Bin","description":"JSON body (application/json)."}},"required":["body"],"type":"object"}`},
		{cs30, "json_create", `{"$defs":{"Bin":{"format":"binary","type":"string"}},"additionalProperties":false,"properties":{"body":{"$ref":"#/$defs/Bin","description":"JSON body (application/json)."}},"required":["body"],"type":"object"}`},
		{cs31, "json_create", `{"$defs":{"Bin":{"format":"binary","type":"string"}},"additionalProperties":false,"properties":{"body":{"$ref":"#/$defs/Bin","description":"JSON body (application/json)."}},"required":["body"],"type":"object"}`},
	} {
		b, _ := json.Marshal(nomesDasTools(t, c.cs)[c.tool].InputSchema)
		if string(b) != c.want {
			t.Errorf("11 %s: %s", c.tool, b)
		}
	}
}

// SPEC-028-01 a 05, 07, 08, 09, 10 e 16 (T03, T05): o valor que não é
// string JSON é recusado sem envio pelas três interfaces e no --dry-run;
// a string JSON sai como antes. Vermelho antes da mudança.
func TestBinarioJSONTresInterfaces(t *testing.T) {
	globals := []string{"", "consumes: [application/json]", "consumes: [application/vnd.x+json]", "consumes: [text/json]", "consumes: [application/octet-stream]"}
	a := registraBinJSON(t, globals...)
	sess := map[string]*mcp.ClientSession{}
	for i := range globals {
		api := "b" + string(rune('0'+i))
		sess[api], _ = servirUp(t, api, nil)
	}
	sess["b30"], _ = servirUp(t, "b30", nil)
	sess["b31"], _ = servirUp(t, "b31", nil)
	type op struct{ api, path, id, ctype string }
	var ops []op
	for _, c := range []struct{ path, id string }{{"bin-sem", "binSem"}, {"file-sem", "fileSem"}, {"bin-ref-sem", "binRefSem"}, {"bin-item-sem", "binItemSem"}} {
		ops = append(ops, op{"b0", c.path, c.id, "application/json"}, op{"b1", c.path, c.id, "application/json"},
			op{"b2", c.path, c.id, "application/vnd.x+json"}, op{"b3", c.path, c.id, "text/json"})
	}
	for _, c := range []struct{ path, id string }{{"bin-vazio", "binVazio"}, {"file-vazio", "fileVazio"}, {"bin-ref", "binRef"}, {"bin-item", "binItem"}} {
		ops = append(ops, op{"b0", c.path, c.id, "application/json"}, op{"b4", c.path, c.id, "application/json"})
	}
	ops = append(ops,
		op{"b0", "bin-json", "binJson", "application/json"}, op{"b0", "bin-vnd", "binVnd", "application/vnd.x+json"},
		op{"b0", "bin-textjson", "binTextjson", "text/json"}, op{"b0", "bin-def", "binDef", "application/json"},
		op{"b0", "misto", "misto", "application/json"}, op{"b30", "misto", "misto", "application/json"},
	)
	ops = append(ops, op{"b31", "cmt-bin", "cmtBin", "application/json"})
	for _, v := range []string{"b30", "b31"} {
		ops = append(ops, op{v, "json", "json", "application/json"}, op{v, "vnd", "vnd", "application/vnd.x+json"}, op{v, "textjson", "textjson", "text/json"})
	}
	for _, o := range ops {
		c := binCaso{api: o.api, path: o.path, id: o.id, ctype: o.ctype}
		// 06: a string JSON sai como antes
		c.corpo, c.want = `"abc"`, `"abc"`
		tresBin(t, a, sess[o.api], c)
		// 01, 02, 05, 16: valor JSON que não é string
		c.want = ""
		for _, v := range []string{`1`, `true`, `{"a":"x"}`, `["a"]`, `null`} {
			c.corpo = v
			// null sem nulo no schema dá o motivo de qualquer corpo JSON
			// (o mesmo do str, na base), que não cita string
			want := "string"
			if v == `null` {
				want = "body: Value is not nullable"
				if o.api == "b31" {
					want = "body: got null, want string"
				}
			}
			if msg := tresBin(t, a, sess[o.api], c); !strings.Contains(msg, "body") || !strings.Contains(msg, want) {
				t.Errorf("%s %s %s: motivo %q", o.api, o.id, v, msg)
			}
		}
		// 03: texto que não é JSON, só na CLI
		for _, v := range []string{"abc", pngBin} {
			c.corpo = v
			if msg := tresBin(t, a, sess[o.api], c); !strings.Contains(msg, "body: invalid character") {
				t.Errorf("%s %s %q: motivo %q", o.api, o.id, v, msg)
			}
		}
		// 04: -f monta um objeto, recusado pelo tipo
		n := a.n()
		for _, args := range [][]string{
			{o.api, o.path, "create", "-f", "a=x"}, {"call", o.api, o.id, "-f", "a=x"},
			{o.api, o.path, "create", "-f", "a=x", "--dry-run"}, {"call", o.api, o.id, "-f", "a=x", "--dry-run"},
		} {
			if _, err := run(t, args...); err == nil || !strings.Contains(err.Error(), "string") {
				t.Errorf("%v: %v", args, err)
			}
		}
		if a.n() != n {
			t.Errorf("%s %s -f: enviou", o.api, o.id)
		}
	}
	// 07: restrições sobre a string decodificada, sem as aspas
	for _, c := range []struct{ path, id, corpo string }{
		{"bin-max", "binMax", `"abc"`}, {"bin-max", "binMax", `"abcd"`},
		{"bin-min", "binMin", `"abc"`}, {"bin-min", "binMin", `"ab"`},
		{"bin-pattern", "binPattern", `"ab"`}, {"bin-pattern", "binPattern", `"ba"`},
		{"bin-enum", "binEnum", `"x"`}, {"bin-enum", "binEnum", `"y"`},
	} {
		want := c.corpo
		if c.corpo == `"abcd"` || c.corpo == `"ab"` && c.path == "bin-min" || c.corpo == `"ba"` || c.corpo == `"y"` {
			want = ""
		}
		tresBin(t, a, sess["b0"], binCaso{api: "b0", path: c.path, id: c.id, ctype: "application/json", corpo: c.corpo, want: want})
	}
	// 08: null só com nulo no schema; na tool, body null é corpo não
	// informado e o corpo é obrigatório (decisão 1A do plano)
	for _, c := range []binCaso{
		{api: "b0", path: "bin-nulo", id: "binNulo", ctype: "application/json", corpo: `null`, want: `null`},
		{api: "b30", path: "nulo", id: "nulo", ctype: "application/json", corpo: `null`, want: `null`},
		{api: "b0", path: "bin-nulo", id: "binNulo", corpo: `1`},
		{api: "b30", path: "nulo", id: "nulo", corpo: `1`},
		{api: "b0", path: "bin-nulo", id: "binNulo", ctype: "application/json", corpo: `"abc"`, want: `"abc"`},
	} {
		tresBin(t, a, sess[c.api], c)
		if c.corpo == `null` {
			if text, isErr := chamarTool(t, sess[c.api], strings.ReplaceAll(c.path, "-", "_")+"_create", map[string]any{"body": nil}); !isErr || !strings.Contains(text, "body: value is required but missing") {
				t.Errorf("08 tool %s null: %v %q", c.path, isErr, text)
			}
		}
	}
	// 16: o PNG no misto sem -H é recusado
	for _, api := range []string{"b0", "b30"} {
		tresBin(t, a, sess[api], binCaso{api: api, path: "misto", id: "misto", corpo: pngBin})
	}
}
