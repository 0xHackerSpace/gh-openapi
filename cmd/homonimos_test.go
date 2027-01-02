package cmd

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/catalog"
	"github.com/0xHackerSpace/gh-openapi/internal/spec"
)

// SPEC-026: parâmetros com o mesmo nome e in diferente (homônimos). A API h
// declara os dois parâmetros com o nome x; a de controle k, o segundo com
// o nome y. Sempre com o chaveiro mock, GH_CONFIG_DIR temporário e destino
// httptest.

// varH é uma variante do molde.
type varH struct {
	q, h, p    string // schemas da query, do header e do path x
	qReq, hReq bool   // query e header required
	qx         string // acréscimo à declaração da query (ex.: explode)
	inverso    bool   // o segundo declarado antes do primeiro
	item       int    // 1 ou 2: qual vai no path item (0: os dois na operação)
	cookie     bool   // também um cookie x em cada operação (SPEC-026-19)
}

// opsH são as operações com homônimos: caminho, in do primeiro e do
// segundo parâmetro, palavra do comando gerado e prefixo da tool.
type opH struct{ path, a, b, word, tool string }

var opsH = []opH{
	{"/qh", "query", "header", "qh", "qh_"},
	{"/pq/{x}", "path", "query", "pq", "pq_"},
	{"/ph/{x}", "path", "header", "ph", "ph_"},
}

// moldeH é a spec 3.1 com o segundo parâmetro de cada operação chamado seg.
func moldeH(seg string, v varH) string {
	schema := map[string]string{"query": v.q, "header": v.h, "path": v.p}
	for k, s := range schema {
		if s == "" {
			schema[k] = "{type: string}"
		}
	}
	req := map[string]bool{"query": v.qReq, "header": v.hReq, "path": true}
	decl := func(nome, in string) string {
		extra := ""
		if in == "query" {
			extra = v.qx
		}
		return "- {name: " + nome + ", in: " + in + ", required: " + map[bool]string{true: "true", false: "false"}[req[in]] + ", schema: " + schema[in] + extra + "}"
	}
	var b strings.Builder
	b.WriteString("openapi: 3.1.0\ninfo: {title: homonimos, version: '1'}\nservers: [{url: 'https://homonimos.example'}]\npaths:\n")
	for _, o := range opsH {
		um, dois := decl("x", o.a), decl(seg, o.b)
		var item, op []string
		switch v.item {
		case 1:
			item, op = []string{um}, []string{dois}
		case 2:
			item, op = []string{dois}, []string{um}
		default:
			op = []string{um, dois}
			if v.inverso {
				op = []string{dois, um}
			}
		}
		if v.cookie {
			op = append(op, "- {name: x, in: cookie, schema: {type: string}}")
		}
		b.WriteString("  " + o.path + ":\n")
		if len(item) > 0 {
			b.WriteString("    parameters:\n      " + strings.Join(item, "\n      ") + "\n")
		}
		b.WriteString("    get:\n      operationId: get" + o.word + "\n      security: []\n      parameters:\n        " + strings.Join(op, "\n        ") + "\n      responses: {'200': {description: ok}}\n")
	}
	return b.String()
}

// registraH registra o molde como h (segundo parâmetro x) e k (y), com as
// chamadas indo para um destino que grava as requisições.
func registraH(t *testing.T, v varH) *destino {
	t.Helper()
	d := novoDestino(t)
	isolate(t)
	chaveiro(t)
	dir := t.TempDir()
	for api, seg := range map[string]string{"h": "x", "k": "y"} {
		f := filepath.Join(dir, api+".yaml")
		if err := os.WriteFile(f, []byte(moldeH(seg, v)), 0o600); err != nil {
			t.Fatal(err)
		}
		mustRun(t, "api", "add", api, f, "--server", d.URL)
	}
	return d
}

// schemasH é o InputSchema das tools com homônimos gravado na base
// (f3c3b08), antes da SPEC-026 (SPEC-026-01, 15).
var schemasH = map[string]string{
	"qh_": `{"additionalProperties":false,"properties":{"header_x":{"description":"Header parameter \"x\".","type":"string"},"query_x":{"description":"Query parameter \"x\".","type":"string"}},"type":"object"}`,
	"pq_": `{"additionalProperties":false,"properties":{"path_x":{"description":"Path parameter \"x\".","type":"string"},"query_x":{"description":"Query parameter \"x\".","type":"string"}},"required":["path_x"],"type":"object"}`,
	"ph_": `{"additionalProperties":false,"properties":{"header_x":{"description":"Header parameter \"x\".","type":"string"},"path_x":{"description":"Path parameter \"x\".","type":"string"}},"required":["path_x"],"type":"object"}`,
}

// hashesCompat é o sha256 da ajuda de todos os comandos e do JSON de todas
// as tools das fixtures sem homônimo, gravado na base (f3c3b08), antes da
// SPEC-026 (SPEC-026-22).
var hashesCompat = map[string]string{
	"../e2e/testdata/mealie-min.yaml": "b5ab3d74d7e82af719b6a472316d31ef675220d021f08b1d208b77a6f64e7db7",
	"../testdata/paginacao-30.yaml":   "ffdb989a04fe2a9da82e83dc59fca56e90952e23f933dcc4f2d3e22aa744011d",
	"../testdata/upload-30.yaml":      "cabb8eda37abc5de3a533872060b9df5ef87c402a0290bb8e0e6f7135fa7d2c6",
}

// compat é o sha256 da ajuda de cada comando e do JSON das tools de f,
// registrada com um --server fixo (a porta do httptest mudaria a ajuda).
func compat(t *testing.T, f string) string {
	t.Helper()
	isolate(t)
	chaveiro(t)
	mustRun(t, "api", "add", "c", f, "--server", "https://compat.example")
	doc, err := spec.Load(f)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := catalog.Build(doc, nil)
	sum := sha256.New()
	for _, e := range c.Entries {
		sum.Write([]byte(mustRun(t, append(append([]string{"c"}, e.Words...), "--help")...)))
	}
	cs, _ := servir(t, "c")
	tools := nomesDasTools(t, cs)
	names := make([]string, 0, len(tools))
	for n := range tools {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		b, _ := json.Marshal(tools[n])
		sum.Write(b)
	}
	return hex.EncodeToString(sum.Sum(nil))
}

// T01: caracterização, verde na base (f3c3b08) antes de qualquer mudança
// de código (SPEC-026-01, 08, 15, 22). Na base: (a) call -p x=v em /qh
// enviava ?x=v e X: v; (b) a tool de /qh com query_x a e header_x b
// enviava ?x=a e X: a (query_x gravado por último); (c) os homônimos não
// tinham flag, e --x e --<in>-x davam unknown flag. T03 e T04 inverteram
// (a), (b) e (c); o schema das tools, o 08 com query string e o 22 seguem.
func TestHomonimosCaracterizacao(t *testing.T) {
	d := registraH(t, varH{})
	// (a) call -p x=v em /qh: recusado, sem requisição.
	if r, _, err := enviado(t, d, []string{"call", "h", "getqh", "-p", "x=v"}); err == nil || r.Method != "" {
		t.Errorf("(a): %v %+v", err, r)
	}
	// (b) a tool de /qh com as duas propriedades: cada valor no seu lugar.
	cs, _ := servir(t, "h")
	tools := nomesDasTools(t, cs)
	if _, isErr := chamarTool(t, cs, toolDe(t, tools, "qh_"), map[string]any{"query_x": "a", "header_x": "b"}); isErr {
		t.Errorf("(b): erro")
	}
	if r := d.last(); r.URI != "/qh?x=a" || r.Header.Get("X") != "b" {
		t.Errorf("(b): %+v", r)
	}
	// (c) os homônimos têm --<in>-x, e --x segue sem existir.
	for _, o := range opsH {
		out := mustRun(t, "h", o.word, "get", "--help")
		for _, f := range []string{"--" + o.a + "-x", "--" + o.b + "-x"} {
			if !strings.Contains(out, "\n  "+f+" ") {
				t.Errorf("(c) %s sem %s:\n%s", o.path, f, out)
			}
		}
		if _, err := run(t, "h", o.word, "get", "--x", "v"); err == nil || !strings.Contains(err.Error(), "unknown flag: --x") {
			t.Errorf("(c) %s --x: %v", o.path, err)
		}
		if b, _ := json.Marshal(tools[toolDe(t, tools, o.tool)].InputSchema); string(b) != schemasH[o.tool] {
			t.Errorf("15 %s: %s", o.tool, b)
		}
	}
	// 08: query x string required e só -H "x: b": recusado, sem requisição.
	d = registraH(t, varH{qReq: true})
	if _, _, err := enviado(t, d, []string{"h", "qh", "get", "-H", "x: b"}); err == nil {
		t.Error("08: -H x com a query required ausente foi aceito")
	}
	if d.n() != 0 {
		t.Errorf("08: %d requisições", d.n())
	}
	// 22: ajuda e tools das fixtures sem homônimo.
	for f, want := range hashesCompat {
		if got := compat(t, f); got != want {
			t.Errorf("22 %s: %s", f, got)
		}
	}
}

// variantesH são as ordens e os lugares da declaração (SPEC-026-20) e o
// cookie de mesmo nome (SPEC-026-19).
var variantesH = []varH{{}, {inverso: true}, {item: 1}, {item: 2}, {cookie: true}}

// nomeK é o nome do parâmetro no lugar in na API de controle k.
func nomeK(o opH, in string) string {
	if in == o.b {
		return "y"
	}
	return "x"
}

// argsH é a chamada de o em api pela forma como ("flag", "-p" do gerado ou
// "call"), com um valor por lugar ({in, valor}).
func argsH(api string, o opH, como string, vals ...[2]string) []string {
	args := []string{api, o.word, "get"}
	if como == "call" {
		args = []string{"call", api, "get" + o.word}
	}
	for _, iv := range vals {
		in, v := iv[0], iv[1]
		switch {
		case como == "flag" && api == "h":
			args = append(args, "--"+in+"-x", v)
		case como == "flag":
			args = append(args, "--"+nomeK(o, in), v)
		case api == "h":
			args = append(args, "-p", in+":x="+v)
		default:
			args = append(args, "-p", nomeK(o, in)+"="+v)
		}
	}
	return args
}

// rotuloH é o nome do parâmetro do lugar in no erro de validação da CLI.
func rotuloH(api string, o opH, como, in string) string {
	switch {
	case api == "h" && como == "call":
		return "-p " + in + ":x"
	case api == "h":
		return "--" + in + "-x"
	case como == "call":
		return "-p " + nomeK(o, in)
	}
	return "--" + nomeK(o, in)
}

// troca é a requisição do controle com y trocado por x.
func troca(r visto) visto {
	r.URI = strings.Replace(r.URI, "y=", "x=", 1)
	if vs, ok := r.Header["Y"]; ok {
		r.Header = r.Header.Clone()
		delete(r.Header, "Y")
		r.Header["X"] = vs
	}
	return r
}

// casosH são os valores de 03: os dois, só o primeiro e só o segundo.
func casosH(o opH) [][][2]string {
	v := map[string]string{"path": "p", "query": "a", "header": "b"}
	return [][][2]string{{{o.a, v[o.a]}, {o.b, v[o.b]}}, {{o.a, v[o.a]}}, {{o.b, v[o.b]}}}
}

// checaEnvio: SPEC-026-03, 04 e 14 em o, pela flag, pelo -p do gerado e
// pelo call, contra o controle.
func checaEnvio(t *testing.T, d *destino, o opH, v any) {
	t.Helper()
	for i, vals := range casosH(o) {
		for _, como := range []string{"flag", "-p", "call"} {
			rh, _, eh := enviado(t, d, argsH("h", o, como, vals...))
			rk, _, ek := enviado(t, d, argsH("k", o, como, vals...))
			if o.a == "path" && i == 2 { // sem o path: recusado
				want := ""
				if ek != nil {
					want = strings.Replace(ek.Error(), "- "+rotuloH("k", o, como, "path")+":", "- "+rotuloH("h", o, como, "path")+":", 1)
				}
				if eh == nil || rh.Method != "" || eh.Error() != want || !strings.Contains(want, rotuloH("h", o, como, "path")) {
					t.Errorf("%+v %s %s %v: %v\ncontrole: %v", v, o.path, como, vals, eh, ek)
				}
				continue
			}
			if eh != nil || ek != nil || rh.Method == "" || rh.Header.Get("Cookie") != "" || !reflect.DeepEqual(rh, troca(rk)) {
				t.Errorf("%+v %s %s %v: %v %v\n%+v\n%+v", v, o.path, como, vals, eh, ek, rh, rk)
				continue
			}
			antes := d.n()
			out, err := run(t, append(argsH("h", o, como, vals...), "--dry-run")...)
			if err != nil || !strings.HasPrefix(out, "GET "+d.URL+rh.URI+"\n") || d.n() != antes ||
				(rh.Header.Get("X") != "") != strings.Contains(out, "\nX: "+rh.Header.Get("X")+"\n") {
				t.Errorf("14 %+v %s %s %v: %v\n%s", v, o.path, como, vals, err, out)
			}
		}
	}
}

// ambiguo é a recusa de -p x=v em o (SPEC-026-05).
func ambiguo(o opH, como string) string {
	s := "-p x is ambiguous: this operation has more than one parameter named x; nothing was sent:"
	for _, in := range []string{o.a, o.b} { // em ordem: path, query, header
		if como == "call" {
			s += "\n  - " + in + " x: -p " + in + ":x=VALUE"
		} else {
			s += "\n  - " + in + " x: --" + in + "-x or -p " + in + ":x=VALUE"
		}
	}
	return s
}

// checaAmbiguo: SPEC-026-05 em o, no gerado e no call, também em --dry-run.
func checaAmbiguo(t *testing.T, d *destino, o opH, v any) {
	t.Helper()
	antes := d.n()
	for _, como := range []string{"-p", "call"} {
		args := []string{"h", o.word, "get", "-p", "x=v"}
		if como == "call" {
			args = []string{"call", "h", "get" + o.word, "-p", "x=v"}
		}
		for _, dry := range []bool{false, true} {
			a := args
			if dry {
				a = append(append([]string{}, args...), "--dry-run")
			}
			if _, err := run(t, a...); err == nil || err.Error() != ambiguo(o, como) {
				t.Errorf("05 %+v %s %s dry=%v: %v", v, o.path, como, dry, err)
			}
		}
	}
	if d.n() != antes {
		t.Errorf("05 %+v %s: %d requisições", v, o.path, d.n()-antes)
	}
}

// argsToolH são os argumentos da tool de o em api.
func argsToolH(api string, o opH, vals [][2]string) map[string]any {
	m := map[string]any{}
	for _, iv := range vals {
		k := iv[0] + "_x"
		if api == "k" {
			k = nomeK(o, iv[0])
		}
		m[k] = iv[1]
	}
	return m
}

// checaTool: SPEC-026-16 em o, contra a tool do controle.
func checaTool(t *testing.T, d *destino, o opH, v any) {
	t.Helper()
	ch, _ := servir(t, "h")
	ck, _ := servir(t, "k")
	th, tk := nomesDasTools(t, ch), nomesDasTools(t, ck)
	nh, nk := toolDe(t, th, o.tool), toolDe(t, tk, o.tool)
	for i, vals := range casosH(o) {
		antes := d.n()
		xh, eh := chamarTool(t, ch, nh, argsToolH("h", o, vals))
		rh := d.last()
		enviou := d.n() != antes
		xk, ek := chamarTool(t, ck, nk, argsToolH("k", o, vals))
		rk := d.last()
		if o.a == "path" && i == 2 {
			if !eh || !ek || enviou || xh != strings.Replace(xk, "  - x:", "  - path_x:", 1) || !strings.Contains(xh, "path_x") {
				t.Errorf("16 %+v %s %v: %q\ncontrole: %q", v, o.path, vals, xh, xk)
			}
			continue
		}
		if eh || ek || !enviou || rh.Header.Get("Cookie") != "" || !reflect.DeepEqual(rh, troca(rk)) || xh != strings.Replace(xk, "y=", "x=", 1) {
			t.Errorf("16 %+v %s %v: %q %q\n%+v\n%+v", v, o.path, vals, xh, xk, rh, rk)
		}
	}
}

// T07, T10, T12: envio, recusa do ambíguo e tool nas três operações, em
// toda ordem e lugar, e com o cookie de mesmo nome (SPEC-026-03 a 05, 14,
// 16, 19, 20).
func TestHomonimosEnvio(t *testing.T) {
	for _, v := range variantesH {
		d := registraH(t, v)
		for _, o := range opsH {
			checaEnvio(t, d, o, v)
			checaAmbiguo(t, d, o, v)
			checaTool(t, d, o, v)
		}
	}
}

// T05: flags e ajuda dos homônimos (SPEC-026-02).
func TestHomonimosAjuda(t *testing.T) {
	registraH(t, varH{})
	for _, o := range opsH {
		out := mustRun(t, "h", o.word, "get", "--help")
		for _, in := range []string{o.a, o.b} {
			if !temLinhaCom(out, "  --"+in+"-x ", in+" x: ") {
				t.Errorf("02 %s sem --%s-x:\n%s", o.path, in, out)
			}
		}
	}
}

// temLinhaCom diz se alguma linha de out começa com prefix e contém sub.
func temLinhaCom(out, prefix, sub string) bool {
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, prefix) && strings.Contains(l, sub) {
			return true
		}
	}
	return false
}

// T07 e T10: cada valor validado só pelo próprio schema; erro nomeia o
// homônimo que falhou, sem citar o outro; sem aviso do pattern do não
// informado (SPEC-026-06, 17).
func TestHomonimosValidacao(t *testing.T) {
	qh := opsH[0]
	d := registraH(t, varH{q: "{type: integer}", h: "{type: string, pattern: '^[a-z]+$'}"})
	for _, como := range []string{"flag", "-p", "call"} {
		if r, _, err := enviado(t, d, argsH("h", qh, como, [2]string{"header", "abc"})); err != nil || r.Header.Get("X") != "abc" {
			t.Errorf("06 %s header abc: %v %+v", como, err, r)
		}
		if r, _, err := enviado(t, d, argsH("h", qh, como, [2]string{"query", "12"})); err != nil || r.URI != "/qh?x=12" {
			t.Errorf("06 %s query 12: %v %+v", como, err, r)
		}
		antes := d.n()
		_, _, eh := enviado(t, d, argsH("h", qh, como, [2]string{"query", "abc"}))
		_, _, ek := enviado(t, d, argsH("k", qh, como, [2]string{"query", "abc"}))
		if eh == nil || ek == nil || d.n() != antes || strings.Contains(eh.Error(), "header") ||
			eh.Error() != strings.Replace(ek.Error(), "- "+rotuloH("k", qh, como, "query")+":", "- "+rotuloH("h", qh, como, "query")+":", 1) {
			t.Errorf("06 %s query abc: %v\ncontrole: %v", como, eh, ek)
		}
	}
	ch, _ := servir(t, "h")
	n := toolDe(t, nomesDasTools(t, ch), qh.tool)
	if x, isErr := chamarTool(t, ch, n, map[string]any{"header_x": "abc"}); isErr || d.last().Header.Get("X") != "abc" {
		t.Errorf("17 header abc: %q", x)
	}
	if x, isErr := chamarTool(t, ch, n, map[string]any{"query_x": 12}); isErr || d.last().URI != "/qh?x=12" {
		t.Errorf("17 query 12: %q", x)
	}
	if x, isErr := chamarTool(t, ch, n, map[string]any{"query_x": "abc"}); !isErr || !strings.Contains(x, "query_x") || strings.Contains(x, "header") {
		t.Errorf("17 query abc: %q", x)
	}

	d = registraH(t, varH{q: "{type: integer}", h: "{type: string, pattern: '^(?!z).*$'}"})
	for _, como := range []string{"flag", "-p", "call"} {
		se := capturaStderr(t)
		if _, _, err := enviado(t, d, argsH("h", qh, como, [2]string{"query", "12"})); err != nil || strings.Contains(se.String(), "pattern") {
			t.Errorf("06 aviso de pattern %s: %v %q", como, err, se.String())
		}
		se = capturaStderr(t)
		if _, _, err := enviado(t, d, argsH("h", qh, como, [2]string{"header", "abc"})); err != nil || !strings.Contains(se.String(), "pattern") {
			t.Errorf("06 sem aviso de pattern no header %s: %v %q", como, err, se.String())
		}
	}
	ch, _ = servir(t, "h")
	n = toolDe(t, nomesDasTools(t, ch), qh.tool)
	if x, isErr := chamarTool(t, ch, n, map[string]any{"query_x": 12}); isErr || strings.Contains(x, "pattern") {
		t.Errorf("17 aviso de pattern: %q", x)
	}
}

// T07 e T10: o required de um homônimo não é satisfeito pelo outro; o
// resultado é o do controle salvo o rótulo (SPEC-026-07, 17).
func TestHomonimosRequired(t *testing.T) {
	qh := opsH[0]
	for _, c := range []struct {
		v           varH
		dado, falta [2]string
	}{
		{varH{hReq: true}, [2]string{"query", "a"}, [2]string{"header", ""}},
		{varH{qReq: true}, [2]string{"header", "b"}, [2]string{"query", ""}},
	} {
		d := registraH(t, c.v)
		for _, como := range []string{"flag", "-p", "call"} {
			_, _, eh := enviado(t, d, argsH("h", qh, como, c.dado))
			_, _, ek := enviado(t, d, argsH("k", qh, como, c.dado))
			rh, rk := rotuloH("h", qh, como, c.falta[0]), rotuloH("k", qh, como, c.falta[0])
			if eh == nil || ek == nil || !strings.Contains(eh.Error(), rh+": required and missing") || eh.Error() != strings.Replace(ek.Error(), "- "+rk+":", "- "+rh+":", 1) {
				t.Errorf("07 %+v %s: %v\ncontrole: %v", c.v, como, eh, ek)
			}
		}
		ch, _ := servir(t, "h")
		ck, _ := servir(t, "k")
		xh, eh := chamarTool(t, ch, toolDe(t, nomesDasTools(t, ch), qh.tool), argsToolH("h", qh, [][2]string{c.dado}))
		xk, ek := chamarTool(t, ck, toolDe(t, nomesDasTools(t, ck), qh.tool), argsToolH("k", qh, [][2]string{c.dado}))
		ph, pk := c.falta[0]+"_x", nomeK(qh, c.falta[0])
		if !eh || !ek || !strings.Contains(xh, ph+": required and missing") || xh != strings.Replace(xk, "  - "+pk+":", "  - "+ph+":", 1) {
			t.Errorf("17 %+v: %q\ncontrole: %q", c.v, xh, xk)
		}
		if d.n() != 0 {
			t.Errorf("07 %+v: %d requisições", c.v, d.n())
		}
	}
}

// T07: -H do header homônimo informa só o header (SPEC-026-08).
func TestHomonimosHeaderH(t *testing.T) {
	for _, q := range []string{"{type: array, items: {type: string}}", "{type: array, items: {type: string}}, explode: false", "{type: object, properties: {a: {type: string}}}"} {
		d := registraH(t, varH{qReq: true, q: q})
		if _, _, err := enviado(t, d, []string{"h", "qh", "get", "-H", "x: b"}); err == nil || !strings.Contains(err.Error(), "--query-x: required and missing") {
			t.Errorf("08 %s: %v", q, err)
		}
		if d.n() != 0 {
			t.Errorf("08 %s: %d requisições", q, d.n())
		}
	}
	d := registraH(t, varH{})
	if r, _, err := enviado(t, d, []string{"h", "qh", "get", "-H", "x: b", "--header-x", "c"}); err != nil || r.Header.Get("X") != "b" || r.URI != "/qh" {
		t.Errorf("08 -H e --header-x: %v %+v", err, r)
	}
}

// T08 e T10: lista na query e texto com vírgula no header (SPEC-026-09, 14, 17).
func TestHomonimosLista(t *testing.T) {
	qh := opsH[0]
	d := registraH(t, varH{q: "{type: array, items: {type: string}}", qx: ", style: form, explode: false"})
	for como, args := range map[string][]string{
		"flag": {"h", "qh", "get", "--query-x", "a", "--query-x", "b", "--header-x", "c,d"},
		"-p":   {"h", "qh", "get", "-p", "query:x=a", "-p", "query:x=b", "-p", "header:x=c,d"},
		"call": {"call", "h", "getqh", "-p", "query:x=a", "-p", "query:x=b", "-p", "header:x=c,d"},
	} {
		r, _, err := enviado(t, d, args)
		if err != nil || r.URI != "/qh?x=a,b" || r.Header.Get("X") != "c,d" {
			t.Errorf("09 %s: %v %+v", como, err, r)
		}
		antes := d.n()
		out, err := run(t, append(args, "--dry-run")...)
		if err != nil || !strings.HasPrefix(out, "GET "+d.URL+"/qh?x=a,b\n") || !strings.Contains(out, "\nX: c,d\n") || d.n() != antes {
			t.Errorf("14 %s: %v\n%s", como, err, out)
		}
	}
	ch, _ := servir(t, "h")
	x, isErr := chamarTool(t, ch, toolDe(t, nomesDasTools(t, ch), qh.tool), map[string]any{"query_x": []string{"a", "b"}, "header_x": "c,d"})
	if r := d.last(); isErr || r.URI != "/qh?x=a,b" || r.Header.Get("X") != "c,d" {
		t.Errorf("17 lista: %q %+v", x, r)
	}
}

// T06: flag e -p do mesmo lugar são conflito; de lugares diferentes, não
// (SPEC-026-10).
func TestHomonimosConflito(t *testing.T) {
	d := registraH(t, varH{})
	if _, err := run(t, "h", "qh", "get", "--query-x", "a", "-p", "query:x=b"); err == nil || !strings.Contains(err.Error(), "given by --query-x and by -p") {
		t.Errorf("10 mesmo lugar: %v", err)
	}
	if _, err := run(t, "k", "qh", "get", "--x", "a", "-p", "x=b"); err == nil || !strings.Contains(err.Error(), "given by --x and by -p") {
		t.Errorf("10 controle: %v", err)
	}
	if d.n() != 0 {
		t.Errorf("10: %d requisições", d.n())
	}
	if r, _, err := enviado(t, d, []string{"h", "qh", "get", "--query-x", "a", "-p", "header:x=b"}); err != nil || r.URI != "/qh?x=a" || r.Header.Get("X") != "b" {
		t.Errorf("10 lugares diferentes: %v %+v", err, r)
	}
}

// registraTexto registra a spec texto como api, indo para d.
func registraTexto(t *testing.T, d *destino, api, texto string) {
	t.Helper()
	f := filepath.Join(t.TempDir(), api+".yaml")
	if err := os.WriteFile(f, []byte(texto), 0o600); err != nil {
		t.Fatal(err)
	}
	mustRun(t, "api", "add", api, f, "--server", d.URL)
}

// T06 e T09: -p qualificado sem homônimo e parâmetro literal "query:id"
// (SPEC-026-11).
func TestHomonimosQualificado(t *testing.T) {
	isolate(t)
	chaveiro(t)
	d := novoDestino(t)
	registraTexto(t, d, "l", `openapi: 3.1.0
info: {title: l, version: '1'}
paths:
  /id:
    get:
      operationId: getid
      security: []
      parameters:
        - {name: id, in: query, schema: {type: string}}
      responses: {'200': {description: ok}}
  /lit:
    get:
      operationId: getlit
      security: []
      parameters:
        - {name: 'query:id', in: query, schema: {type: string}}
      responses: {'200': {description: ok}}
`)
	for _, pre := range [][]string{{"l", "id", "get"}, {"call", "l", "getid"}} {
		rq, _, eq := enviado(t, d, append(append([]string{}, pre...), "-p", "query:id=1"))
		rs, _, es := enviado(t, d, append(append([]string{}, pre...), "-p", "id=1"))
		if eq != nil || es != nil || rq.URI != "/id?id=1" || !reflect.DeepEqual(rq, rs) {
			t.Errorf("11 %v: %v %v %+v %+v", pre, eq, es, rq, rs)
		}
	}
	for _, pre := range [][]string{{"l", "lit", "get"}, {"call", "l", "getlit"}} {
		r, _, err := enviado(t, d, append(append([]string{}, pre...), "-p", "query:id=1"))
		u, _ := url.ParseRequestURI(r.URI)
		if err != nil || u == nil || u.Query().Get("query:id") != "1" {
			t.Errorf("11 literal %v: %v %+v", pre, err, r)
		}
	}
}

// T06 e T09: formas qualificadas que não apontam para um parâmetro; caixa
// do nome (SPEC-026-12).
func TestHomonimosQualificadoRecusado(t *testing.T) {
	d := registraH(t, varH{})
	for _, pre := range [][]string{{"h", "qh", "get"}, {"call", "h", "getqh"}} {
		antes := d.n()
		for _, kv := range []string{"cookie:x=v", "body:x=v", "query:z=v", "query:X=a"} {
			k, _, _ := strings.Cut(kv, "=")
			if _, err := run(t, append(append([]string{}, pre...), "-p", kv)...); err == nil || err.Error() != `parameter "`+k+`" does not exist in this operation (see 'gh openapi show')` {
				t.Errorf("12 %v %s: %v", pre, kv, err)
			}
		}
		if d.n() != antes {
			t.Errorf("12 %v: %d requisições", pre, d.n()-antes)
		}
		rX, _, eX := enviado(t, d, append(append([]string{}, pre...), "-p", "header:X=b"))
		rx, _, ex := enviado(t, d, append(append([]string{}, pre...), "-p", "header:x=b"))
		if eX != nil || ex != nil || rx.Header.Get("X") != "b" || rx.URI != "/qh" || !reflect.DeepEqual(rX, rx) {
			t.Errorf("12 header:X %v: %v %v %+v %+v", pre, eX, ex, rX, rx)
		}
	}
}

// T05 e T06: a flag --query-x do parâmetro query-x vence a do homônimo
// query x, em qualquer ordem (SPEC-026-13, 20).
func TestHomonimosFlagTomada(t *testing.T) {
	decls := []string{
		"- {name: x, in: query, schema: {type: string}}",
		"- {name: x, in: header, schema: {type: string}}",
		"- {name: query-x, in: query, schema: {type: string}}",
	}
	// as 6 ordens na operação; depois, cada um no path item (-1 - i)
	for _, ordem := range [][3]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}, {-1, 1, 2}, {-2, 0, 2}, {-3, 0, 1}} {
		isolate(t)
		chaveiro(t)
		d := novoDestino(t)
		item, ps := "", decls[ordem[1]]+"\n        "+decls[ordem[2]]
		if ordem[0] < 0 {
			item = "    parameters:\n      " + decls[-1-ordem[0]] + "\n"
		} else {
			ps = decls[ordem[0]] + "\n        " + ps
		}
		registraTexto(t, d, "o", "openapi: 3.1.0\ninfo: {title: o, version: '1'}\npaths:\n  /o:\n"+item+"    get:\n      security: []\n      parameters:\n        "+ps+"\n      responses: {'200': {description: ok}}\n")
		out := mustRun(t, "o", "o", "get", "--help")
		if !temLinhaCom(out, "  --query-x ", "query query-x: ") || !temLinhaCom(out, "  -p query:x=VALUE ", "query x: ") || !temLinhaCom(out, "  --header-x ", "header x: ") {
			t.Errorf("13 %v:\n%s", ordem, out)
		}
		if r, _, err := enviado(t, d, []string{"o", "o", "get", "--query-x", "v"}); err != nil || r.URI != "/o?query-x=v" {
			t.Errorf("13 %v --query-x: %v %+v", ordem, err, r)
		}
		if r, _, err := enviado(t, d, []string{"o", "o", "get", "-p", "query:x=v", "--header-x", "w"}); err != nil || r.URI != "/o?x=v" || r.Header.Get("X") != "w" {
			t.Errorf("13 %v -p query:x: %v %+v", ordem, err, r)
		}
	}
}

// T11: credencial apiKey no header declarado como parâmetro, com query de
// mesmo nome (SPEC-026-18). As mensagens de falha nunca mostram a
// requisição: ela leva o login.
func TestHomonimosCredencial(t *testing.T) {
	for _, c := range []struct{ header, query string }{{"x", "x"}, {"X-Key", "x-key"}} {
		isolate(t)
		chaveiro(t)
		d := novoDestino(t)
		f := filepath.Join(t.TempDir(), "c.yaml")
		texto := "openapi: 3.1.0\ninfo: {title: c, version: '1'}\ncomponents:\n  securitySchemes:\n    k: {type: apiKey, in: header, name: " + c.header + "}\nsecurity: [{k: []}]\npaths:\n  /c:\n    get:\n      operationId: getc\n      parameters:\n        - {name: " + c.header + ", in: header, schema: {type: string}}\n        - {name: " + c.query + ", in: query, schema: {type: string}}\n      responses: {'200': {description: ok}}\n"
		if err := os.WriteFile(f, []byte(texto), 0o600); err != nil {
			t.Fatal(err)
		}
		login(t, "c", f, d.URL, sentLogin)
		semLogin := func(what string, r visto) {
			t.Helper()
			b, _ := json.Marshal(r)
			if strings.Contains(string(b), sentLogin) {
				t.Errorf("%s %s: o login foi na requisição", c.header, what)
			}
		}
		// (a), (b), (c): o valor vai só à query; o header leva o login.
		out := mustRun(t, "c", "c", "get", "--help")
		if !temLinhaCom(out, "  --"+c.query+" ", "query "+c.query+": ") {
			t.Errorf("18(a) %s sem --%s:\n%s", c.header, c.query, out)
		}
		for _, args := range [][]string{
			{"c", "c", "get", "--" + c.query, "v"},
			{"c", "c", "get", "-p", c.query + "=v"},
			{"call", "c", "getc", "-p", c.query + "=v"},
		} {
			r, o, err := enviado(t, d, args)
			semSentinela(t, "18", o)
			if err != nil || r.URI != "/c?"+c.query+"=v" || r.Header.Get(c.header) != sentLogin {
				t.Errorf("18 %s %v: %v (URI %q, header com o login: %v)", c.header, args, err, r.URI, r.Header.Get(c.header) == sentLogin)
			}
		}
		antes := d.n()
		if _, err := run(t, "c", "c", "get", "-p", "header:"+c.header+"=v"); err == nil || !strings.Contains(err.Error(), "api login c") {
			t.Errorf("18(a) %s -p header: %v", c.header, err)
		}
		if d.n() != antes {
			t.Errorf("18(a) %s: requisição enviada", c.header)
		}
		// (b) call -p header: vai ao header, e o login não vai (SPEC-016-15).
		for _, h := range []string{c.header, strings.ToLower(c.header)} {
			r, o, err := enviado(t, d, []string{"call", "c", "getc", "-p", "header:" + h + "=v"})
			semSentinela(t, "18(b)", o)
			semLogin("18(b) call -p header:"+h, r)
			if err != nil || r.Header.Get(c.header) != "v" || r.URI != "/c" {
				t.Errorf("18(b) %s: %v (URI %q)", h, err, r.URI)
			}
		}
		out, err := run(t, "call", "c", "getc", "-p", "header:"+c.header+"=v", "--dry-run")
		semSentinela(t, "18(b) --dry-run", out)
		if err != nil || !strings.Contains(out, "\n"+http.CanonicalHeaderKey(c.header)+": *** (-p)\n") {
			t.Errorf("18(b) %s --dry-run: %v\n%s", c.header, err, out)
		}
		// (c) a tool.
		cs, _ := servir(t, "c")
		tools := nomesDasTools(t, cs)
		n := toolDe(t, tools, "c_")
		if b, _ := json.Marshal(tools[n].InputSchema); strings.Contains(string(b), "Header parameter") || !strings.Contains(string(b), `"`+c.query+`"`) {
			t.Errorf("18(c) %s schema: %s", c.header, b)
		}
		x, isErr := chamarTool(t, cs, n, map[string]any{c.query: "v"})
		semSentinela(t, "18(c)", x)
		if r := d.last(); isErr || r.URI != "/c?"+c.query+"=v" || r.Header.Get(c.header) != sentLogin {
			t.Errorf("18(c) %s: erro=%v (URI %q, header com o login: %v)", c.header, isErr, r.URI, r.Header.Get(c.header) == sentLogin)
		}
	}
}

// molde2 é a spec Swagger 2.0 com query x e header seg em /qh.
func molde2(seg string) string {
	return "swagger: '2.0'\ninfo: {title: s, version: '1'}\nhost: s.example\nschemes: [https]\npaths:\n  /qh:\n    get:\n      operationId: getqh\n      parameters:\n        - {name: x, in: query, type: string}\n        - {name: " + seg + ", in: header, type: string}\n      responses: {'200': {description: ok}}\n"
}

// T12: Swagger 2.0 com query x e header x (SPEC-026-21).
func TestHomonimosSwagger2(t *testing.T) {
	isolate(t)
	chaveiro(t)
	d := novoDestino(t)
	registraTexto(t, d, "h", molde2("x"))
	registraTexto(t, d, "k", molde2("y"))
	checaEnvio(t, d, opsH[0], "2.0")
	checaAmbiguo(t, d, opsH[0], "2.0")
	checaTool(t, d, opsH[0], "2.0")
}

// Variantes da credencial pedidas pelo `seguranca` (SPEC-026-18): (a) path
// de mesmo nome; (b) cookie, query e header; (c) header declarado com caixa
// diferente da do esquema; (d) -p header: em outra caixa no gerado. As
// mensagens nunca mostram a requisição: ela leva o login.
func TestHomonimosCredencialVariantes(t *testing.T) {
	for _, c := range []struct {
		nome, esquema, path string
		params              []string
		valor               []string // argumentos que informam o outro parâmetro
		uri, prop, pheader  string   // URI esperada, propriedade da tool e -p header: do call
	}{
		{"a", "x", "/c/{x}", []string{"{name: x, in: path, required: true, schema: {type: string}}", "{name: x, in: header, schema: {type: string}}"},
			[]string{"x", "v"}, "/c/v", "x", "header:x"},
		{"b", "x", "/c", []string{"{name: x, in: cookie, schema: {type: string}}", "{name: x, in: query, schema: {type: string}}", "{name: x, in: header, schema: {type: string}}"},
			[]string{"x", "v"}, "/c?x=v", "x", "header:x"},
		{"c", "X-Key", "/c", []string{"{name: x-key, in: header, schema: {type: string}}", "{name: x-key, in: query, schema: {type: string}}"},
			[]string{"x-key", "v"}, "/c?x-key=v", "x-key", "header:X-KEY"},
	} {
		isolate(t)
		chaveiro(t)
		d := novoDestino(t)
		f := filepath.Join(t.TempDir(), "c.yaml")
		texto := "openapi: 3.1.0\ninfo: {title: c, version: '1'}\ncomponents:\n  securitySchemes:\n    k: {type: apiKey, in: header, name: " + c.esquema + "}\nsecurity: [{k: []}]\npaths:\n  " + c.path + ":\n    get:\n      operationId: getc\n      parameters:\n        - " + strings.Join(c.params, "\n        - ") + "\n      responses: {'200': {description: ok}}\n"
		if err := os.WriteFile(f, []byte(texto), 0o600); err != nil {
			t.Fatal(err)
		}
		login(t, "c", f, d.URL, sentLogin)
		k, v := c.valor[0], c.valor[1]
		for _, args := range [][]string{
			{"c", "c", "get", "--" + k, v},
			{"c", "c", "get", "-p", k + "=" + v},
			{"call", "c", "getc", "-p", k + "=" + v},
		} {
			r, o, err := enviado(t, d, args)
			semSentinela(t, c.nome, o)
			if err != nil || r.URI != c.uri || r.Header.Get(c.esquema) != sentLogin || r.Header.Get("Cookie") != "" {
				t.Errorf("(%s) %v: %v (URI %q, header com o login: %v)", c.nome, args, err, r.URI, r.Header.Get(c.esquema) == sentLogin)
			}
		}
		// call -p header: vai ao header, e o login não vai (SPEC-016-15).
		args := []string{"call", "c", "getc", "-p", c.pheader + "=w"}
		if c.path != "/c" {
			args = append(args, "-p", k+"="+v)
		}
		r, o, err := enviado(t, d, args)
		semSentinela(t, c.nome, o)
		if b, _ := json.Marshal(r); err != nil || r.Header.Get(c.esquema) != "w" || strings.Contains(string(b), sentLogin) {
			t.Errorf("(%s) call -p %s: %v (header com o login: %v)", c.nome, c.pheader, err, strings.Contains(string(b), sentLogin))
		}
		// (d) no gerado, o header da credencial não recebe -p em caixa nenhuma.
		antes := d.n()
		for _, h := range []string{c.pheader, "header:" + strings.ToUpper(c.esquema)} {
			if _, err := run(t, "c", "c", "get", "-p", h+"=w", "-p", k+"="+v); err == nil || !strings.Contains(err.Error(), "api login c") {
				t.Errorf("(%s) gerado -p %s: %v", c.nome, h, err)
			}
		}
		if d.n() != antes {
			t.Errorf("(%s) gerado -p header: requisição enviada", c.nome)
		}
		// a tool: sem entrada para o header; o valor vai ao outro parâmetro.
		cs, _ := servir(t, "c")
		tools := nomesDasTools(t, cs)
		n := toolDe(t, tools, "c_")
		if b, _ := json.Marshal(tools[n].InputSchema); strings.Contains(string(b), "Header parameter") {
			t.Errorf("(%s) schema com o header: %s", c.nome, b)
		}
		x, isErr := chamarTool(t, cs, n, map[string]any{c.prop: v})
		semSentinela(t, c.nome, x)
		if r := d.last(); isErr || r.URI != c.uri || r.Header.Get(c.esquema) != sentLogin {
			t.Errorf("(%s) tool: erro=%v (URI %q, header com o login: %v)", c.nome, isErr, r.URI, r.Header.Get(c.esquema) == sentLogin)
		}
	}
}

// Query x, header x e um query chamado literalmente "query:x": pela decisão
// 2, o literal vence em -p query:x, e a flag --query-x é dele; o query x
// fica sem entrada na CLI (fora de escopo, SPEC-026).
func TestHomonimosLiteralVence(t *testing.T) {
	isolate(t)
	chaveiro(t)
	d := novoDestino(t)
	registraTexto(t, d, "l", `openapi: 3.1.0
info: {title: l, version: '1'}
paths:
  /l:
    get:
      operationId: getl
      security: []
      parameters:
        - {name: x, in: query, schema: {type: string}}
        - {name: x, in: header, schema: {type: string}}
        - {name: 'query:x', in: query, schema: {type: string}}
      responses: {'200': {description: ok}}
`)
	for _, args := range [][]string{
		{"l", "l", "get", "-p", "query:x=v"},
		{"l", "l", "get", "--query-x", "v"},
		{"call", "l", "getl", "-p", "query:x=v"},
	} {
		r, _, err := enviado(t, d, args)
		u, _ := url.ParseRequestURI(r.URI)
		if err != nil || u == nil || u.Query().Get("query:x") != "v" || u.Query().Has("x") || r.Header.Get("X") != "" {
			t.Errorf("%v: %v %+v", args, err, r)
		}
	}
	if r, _, err := enviado(t, d, []string{"l", "l", "get", "--header-x", "w"}); err != nil || r.Header.Get("X") != "w" {
		t.Errorf("--header-x: %v %+v", err, r)
	}
}
