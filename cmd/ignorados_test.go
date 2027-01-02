package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// SPEC-029: headers que a OAS manda ignorar (Accept, Content-Type,
// Authorization) e header repetido só na caixa. A API h tem POST /h, com os
// três headers e o X-Outro, e POST /c, a operação de controle, só com o
// X-Outro. Sempre com o chaveiro mock, GH_CONFIG_DIR temporário e destino
// httptest.

const sentinela = "SENTINELA-029"

// varI é uma variante do molde.
type varI struct {
	comps   string    // "", "xkey" (apiKey em X-Key, security []) ou "bearer"
	names   [3]string // nomes de Accept, Content-Type e Authorization ("" = os da OAS)
	req     bool      // os três required
	pattern string    // pattern do Authorization ("" = ^Basic )
	content bool      // os três declarados com content em vez de schema
	swagger bool      // Swagger 2.0, consumes application/json (SPEC-029-15)
}

func moldeI(v varI) string {
	if v.swagger {
		return moldeI2(v)
	}
	n := v.names
	for i, d := range []string{"Accept", "Content-Type", "Authorization"} {
		if n[i] == "" {
			n[i] = d
		}
	}
	pat := v.pattern
	if pat == "" {
		pat = "^Basic "
	}
	req := map[bool]string{true: "true", false: "false"}[v.req]
	decl := func(nome, schema string) string {
		if v.content {
			schema = "content: {text/plain: {schema: " + schema + "}}"
		} else {
			schema = "schema: " + schema
		}
		return "        - {name: " + nome + ", in: header, required: " + req + ", " + schema + "}\n"
	}
	var b strings.Builder
	b.WriteString("openapi: 3.1.0\ninfo: {title: ignorados, version: '1'}\nservers: [{url: 'https://ignorados.example'}]\n")
	switch v.comps {
	case "xkey":
		b.WriteString("components: {securitySchemes: {k: {type: apiKey, in: header, name: X-Key}}}\nsecurity: []\n")
	case "bearer":
		b.WriteString("components: {securitySchemes: {bearerAuth: {type: http, scheme: bearer}}}\nsecurity: [{bearerAuth: []}]\n")
	}
	b.WriteString("paths:\n")
	for _, o := range []string{"h", "c"} {
		b.WriteString("  /" + o + ":\n    post:\n      operationId: post" + o + "\n      parameters:\n")
		if o == "h" {
			b.WriteString(decl(n[0], "{type: string, enum: [application/xml]}"))
			b.WriteString(decl(n[1], "{type: string, enum: [text/plain]}"))
			b.WriteString(decl(n[2], "{type: string, pattern: '"+pat+"'}"))
		}
		b.WriteString("        - {name: X-Outro, in: header, schema: {type: string}}\n")
		b.WriteString("      requestBody: {content: {application/json: {schema: {type: object}}}}\n      responses: {'200': {description: ok}}\n")
	}
	return b.String()
}

// registraI grava a spec e a registra como api, com as chamadas indo
// para um destino que grava as requisições. Devolve o destino e o caminho.
func registraI(t *testing.T, api, texto string) (*destino, string) {
	t.Helper()
	d := novoDestino(t)
	isolate(t)
	chaveiro(t)
	f := filepath.Join(t.TempDir(), api+".yaml")
	if err := os.WriteFile(f, []byte(texto), 0o600); err != nil {
		t.Fatal(err)
	}
	mustRun(t, "api", "add", api, f, "--server", d.URL)
	return d, f
}

// schemasI é o InputSchema das tools: /c (igual ao da base 0ebeb9a e, depois
// da SPEC-029, também o de /h) e o de (e), com o X-A do path item e o x-a
// da operação, depois da SPEC-029.
var schemasI = map[string]string{
	"c":   `{"additionalProperties":false,"properties":{"X-Outro":{"description":"Header parameter \"X-Outro\".","type":"string"},"body":{"description":"JSON body (application/json).","type":"object"}},"type":"object"}`,
	"e29": `{"additionalProperties":false,"properties":{"x-a":{"description":"Header parameter \"x-a\".","type":"integer"}},"type":"object"}`,
}

// schemaDe devolve o InputSchema da tool em JSON.
func schemaDe(t *testing.T, api, tool string) string {
	t.Helper()
	cs, _ := servir(t, api)
	ts := nomesDasTools(t, cs)
	if ts[tool] == nil {
		t.Fatalf("sem tool %s", tool)
	}
	b, _ := json.Marshal(ts[tool].InputSchema)
	return string(b)
}

// temFlag diz se a ajuda lista a flag.
func temFlag(help, flag string) bool { return strings.Contains(help, "  --"+flag+" ") }

// moldeE tem o header X-A no path item e o x-a na operação (SPEC-029-01 (e)).
const moldeE = `openapi: 3.1.0
info: {title: e, version: '1'}
paths:
  /e:
    parameters:
      - {name: X-A, in: header, schema: {type: string, enum: [a]}}
    get:
      operationId: gete
      parameters:
        - {name: x-a, in: header, schema: {type: integer}}
      responses: {'200': {description: ok}}
`

// moldeS é Swagger 2.0 com os três headers required (SPEC-029-01 (f)).
const moldeS = `swagger: '2.0'
info: {title: s, version: '1'}
host: s.example
paths:
  /s:
    post:
      operationId: posts
      consumes: [application/json]
      parameters:
        - {name: Accept, in: header, required: true, type: string}
        - {name: Content-Type, in: header, required: true, type: string}
        - {name: Authorization, in: header, required: true, type: string}
        - {name: b, in: body, schema: {type: object}}
      responses: {'200': {description: ok}}
`

// T01: caracterização gravada na base 0ebeb9a (SPEC-029-01, 09, 14). Os
// itens (a), (b), (c) e (e) estão invertidos para o comportamento da
// SPEC-029 (T03); os outros seguem como na base.
func TestIgnoradosCaracterizacao(t *testing.T) {
	for _, c := range []string{"", "xkey"} {
		t.Run("variante "+c, func(t *testing.T) {
			d, f := registraI(t, "h", moldeI(varI{comps: c}))
			help := mustRun(t, "h", "h", "create", "--help")
			// (a) Na base: --accept e --content-type existiam (e
			// --authorization na "xkey"), com as propriedades na tool.
			for flag, want := range map[string]bool{"accept": false, "content-type": false, "authorization": false, "x-outro": true} {
				if temFlag(help, flag) != want {
					t.Errorf("(a) --%s: %v\n%s", flag, !want, help)
				}
			}
			if got := schemaDe(t, "h", "h_create"); got != schemasI["c"] {
				t.Errorf("(a) InputSchema de /h:\n%s", got)
			}
			if got := schemaDe(t, "h", "c_create"); got != schemasI["c"] {
				t.Errorf("InputSchema de /c:\n%s", got)
			}
			// (b) Na base, o Content-Type do parâmetro ia à validação do
			// corpo, e o corpo JSON era recusado (header Content-Type has
			// unexpected value "text/plain"), sem envio. Agora a flag não
			// existe e o -p é recusado; nos dois casos, sem envio.
			for _, args := range [][]string{
				{"h", "h", "create", "--content-type", "text/plain", "--input", arquivo(t, "{}")},
				{"call", f, "posth", "--server", d.URL, "-p", "Content-Type=text/plain", "--input", arquivo(t, "{}")},
			} {
				if r, _, err := enviado(t, d, args); err == nil || r.Method != "" || strings.Contains(err.Error(), "unexpected value") {
					t.Errorf("(b) %v: %v %+v", args, err, r)
				}
			}
			// (c) Na base, o valor do Authorization ia no header (na
			// "sem", só pelo call -p). Agora nenhuma entrada o aceita.
			for _, args := range [][]string{
				{"h", "h", "create", "--authorization", sentinela, "--input", arquivo(t, "{}")},
				{"call", f, "posth", "--server", d.URL, "-p", "Authorization=" + sentinela, "--input", arquivo(t, "{}")},
			} {
				if r, _, err := enviado(t, d, args); err == nil || r.Method != "" || strings.Contains(err.Error(), sentinela) {
					t.Errorf("(c) %v: %v %+v", args, err, r)
				}
			}
			cs, _ := servir(t, "h")
			antes := d.n()
			if text, isErr := chamarTool(t, cs, "h_create", map[string]any{"Authorization": sentinela, "body": map[string]any{}}); !isErr || !strings.Contains(text, "unknown parameter") || strings.Contains(text, sentinela) || d.n() != antes {
				t.Errorf("(c) tool: %v %q", isErr, text)
			}
		})
	}
	// (b) O envio errado da base só acontecia quando o corpo também declara
	// text/plain: o corpo JSON ia com Content-Type: text/plain. Agora a
	// flag não existe, o -p é recusado, e o corpo vai como JSON.
	d, f := registraI(t, "p", `openapi: 3.1.0
info: {title: p, version: '1'}
paths:
  /h:
    post:
      operationId: posth
      parameters:
        - {name: Content-Type, in: header, schema: {type: string}}
      requestBody: {content: {application/json: {schema: {type: object}}, text/plain: {schema: {type: string}}}}
      responses: {'200': {description: ok}}
`)
	for _, args := range [][]string{
		{"p", "h", "create", "--content-type", "text/plain", "--input", arquivo(t, "{}")},
		{"p", "h", "create", "-p", "Content-Type=text/plain", "--input", arquivo(t, "{}")},
		{"call", f, "posth", "--server", d.URL, "-p", "content-type=text/plain", "--input", arquivo(t, "{}")},
	} {
		if r, _, err := enviado(t, d, args); err == nil || r.Method != "" {
			t.Errorf("(b) corpo com text/plain %v: %v %+v", args, err, r)
		}
	}
	if r, _, err := enviado(t, d, []string{"p", "h", "create", "--input", arquivo(t, "{}")}); err != nil || r.Header.Get("Content-Type") != "application/json" || r.Body != "{}" {
		t.Errorf("(b) corpo com text/plain, sem -H: %v %+v", err, r)
	}
	// (d) Content-Type required ausente, com corpo: enviado.
	d, _ = registraI(t, "h", moldeI(varI{req: true}))
	if r, _, err := enviado(t, d, []string{"h", "h", "create", "--input", arquivo(t, "{}")}); err != nil || r.Header.Get("Content-Type") != "application/json" {
		t.Errorf("(d): %v %+v", err, r)
	}
	// (e) Na base: X-A do path item e x-a da operação sem flag, duas
	// propriedades, um valor; com um só informado, o schema do outro não
	// bloqueava. Agora vale só o x-a da operação (SPEC-029-16).
	d, _ = registraI(t, "e", moldeE)
	eh := mustRun(t, "e", "e", "get", "--help")
	if !temFlag(eh, "x-a") || strings.Contains(eh, "X-A") || strings.Contains(eh, "same as another parameter") {
		t.Errorf("(e) ajuda:\n%s", eh)
	}
	if got := schemaDe(t, "e", "e_get"); got != schemasI["e29"] {
		t.Errorf("(e) InputSchema:\n%s", got)
	}
	if r, _, err := enviado(t, d, []string{"e", "e", "get", "-p", "x-a=7"}); err != nil || len(r.Header["X-A"]) != 1 || r.Header.Get("X-A") != "7" {
		t.Errorf("(e) -p x-a=7: %v %+v", err, r)
	}
	if r, _, err := enviado(t, d, []string{"e", "e", "get", "-p", "X-A=a"}); err == nil || r.Method != "" {
		t.Errorf("(e) -p X-A=a: %v %+v", err, r)
	}
	// (f) Swagger 2.0 com os três required ausentes: enviado.
	d, _ = registraI(t, "s", moldeS)
	if r, _, err := enviado(t, d, []string{"s", "s", "create", "--input", arquivo(t, "{}")}); err != nil || r.Method != "POST" {
		t.Errorf("(f): %v %+v", err, r)
	}
	// SPEC-029-14: nomes que só contêm um dos três seguem parâmetros.
	d, _ = registraI(t, "n", `openapi: 3.1.0
info: {title: n, version: '1'}
paths:
  /n:
    get:
      operationId: getn
      parameters:
        - {name: Accept-Language, in: header, schema: {type: string, enum: [pt]}}
        - {name: X-Accept, in: header, schema: {type: string, enum: [pt]}}
        - {name: Content-Type-Options, in: header, schema: {type: string, enum: [pt]}}
      responses: {'200': {description: ok}}
`)
	help := mustRun(t, "n", "n", "get", "--help")
	tool := schemaDe(t, "n", "n_get")
	for _, n := range []string{"Accept-Language", "X-Accept", "Content-Type-Options"} {
		if !temFlag(help, strings.ToLower(n)) || !strings.Contains(tool, `"`+n+`":`) {
			t.Errorf("14 %s sem flag ou propriedade:\n%s\n%s", n, help, tool)
		}
		if r, _, err := enviado(t, d, []string{"n", "n", "get", "-p", n + "=pt"}); err != nil || r.Header.Get(n) != "pt" {
			t.Errorf("14 -p %s: %v %+v", n, err, r)
		}
		if r, _, err := enviado(t, d, []string{"n", "n", "get", "--" + strings.ToLower(n), "en"}); err == nil || r.Method != "" {
			t.Errorf("14 --%s fora do enum: %v %+v", n, err, r)
		}
	}
	// SPEC-029-09: o header do apiKey declarado como parâmetro.
	d = novoDestino(t)
	mustRun(t, "api", "add", "a", authVarios, "--server", d.URL)
	contem(t, mustRun(t, "a", "itens", "get", "--help"), `(no flag)    header X-API-Key: string; use gh openapi api login a --scheme chaveApi, the GH_OPENAPI_TOKEN__A__CHAVEAPI variable or -H "X-API-Key: ..."`)
	if r, _, err := enviado(t, d, []string{"a", "itens", "get", "-p", "X-API-Key=" + sentinela}); err == nil || r.Method != "" || strings.Contains(err.Error(), sentinela) || !strings.Contains(err.Error(), "api login a --scheme chaveApi") {
		t.Errorf("09 -p do gerado: %v %+v", err, r)
	}
	if r, _, err := enviado(t, d, []string{"call", authVarios, "listItens", "--server", d.URL, "-p", "X-API-Key=v"}); err != nil || r.Header.Get("X-API-Key") != "v" {
		t.Errorf("09 call -p: %v %+v", err, r)
	}
	if got := schemaDe(t, "a", "itens_get"); strings.Contains(got, "X-API-Key") || strings.Contains(got, "Authorization") {
		t.Errorf("09 tool:\n%s", got)
	}
}

// moldeI2 é o molde em Swagger 2.0 (SPEC-029-15).
func moldeI2(v varI) string {
	req := map[bool]string{true: "true", false: "false"}[v.req]
	pat := v.pattern
	if pat == "" {
		pat = "^Basic "
	}
	var b strings.Builder
	b.WriteString("swagger: '2.0'\ninfo: {title: ignorados, version: '1'}\nhost: ignorados.example\npaths:\n")
	for _, o := range []string{"h", "c"} {
		b.WriteString("  /" + o + ":\n    post:\n      operationId: post" + o + "\n      consumes: [application/json]\n      parameters:\n")
		if o == "h" {
			b.WriteString("        - {name: Accept, in: header, required: " + req + ", type: string, enum: [application/xml]}\n")
			b.WriteString("        - {name: Content-Type, in: header, required: " + req + ", type: string, enum: [text/plain]}\n")
			b.WriteString("        - {name: Authorization, in: header, required: " + req + ", type: string, pattern: '" + pat + "'}\n")
		}
		b.WriteString("        - {name: X-Outro, in: header, type: string}\n        - {name: b, in: body, schema: {type: object}}\n      responses: {'200': {description: ok}}\n")
	}
	return b.String()
}

// casoI é uma variante de /h com o nome da variante.
type casoI struct {
	nome string
	v    varI
}

// casosI são as variantes de /h em que valem 02, 04, 05, 07 e 10
// (SPEC-029-13, 15, 22).
var casosI = []casoI{
	{"sem", varI{}},
	{"xkey", varI{comps: "xkey"}},
	{"caixa", varI{comps: "xkey", names: [3]string{"accept", "CONTENT-TYPE", "authorization"}}},
	{"content", varI{comps: "xkey", content: true}},
	{"swagger", varI{swagger: true}},
}

// nomesI são os nomes declarados dos três headers da variante.
func nomesI(v varI) [3]string {
	n := v.names
	for i, d := range []string{"Accept", "Content-Type", "Authorization"} {
		if n[i] == "" {
			n[i] = d
		}
	}
	return n
}

// igualVisto compara método, headers e corpo (o caminho muda entre /h e /c).
func igualVisto(a, b visto) bool {
	return a.Method == b.Method && a.Body == b.Body && fmt.Sprint(a.Header) == fmt.Sprint(b.Header)
}

// T04, T05, T06, T07 e T10 pela CLI: flags, ajuda, -p, envio contra o
// controle, -H, required e pattern, e --dry-run (SPEC-029-02 a 07, 13,
// 15, 20, 22).
func TestIgnoradosCLI(t *testing.T) {
	for _, c := range casosI {
		t.Run(c.nome, func(t *testing.T) {
			d, f := registraI(t, "h", moldeI(c.v))
			n := nomesI(c.v)
			// 02: flags desconhecidas, sem requisição; --x-outro segue.
			help := mustRun(t, "h", "h", "create", "--help")
			if !temFlag(help, "x-outro") {
				t.Errorf("02 sem --x-outro:\n%s", help)
			}
			for _, nm := range n {
				if r, _, err := enviado(t, d, []string{"h", "h", "create", "--" + strings.ToLower(nm), "v", "--input", arquivo(t, "{}")}); err == nil || !strings.Contains(err.Error(), "unknown flag") || r.Method != "" {
					t.Errorf("02 --%s: %v %+v", nm, err, r)
				}
			}
			// 03 e 22: ajuda e show com uma linha por header ignorado; a do
			// X-Outro igual à do controle.
			show := mustRun(t, "show", "h", "posth")
			ctl := mustRun(t, "h", "c", "create", "--help")
			for _, nm := range n {
				hint := `-H "` + http.CanonicalHeaderKey(nm) + `: ..."`
				contem(t, help, "(ignored)  header "+nm+": ignored by the spec", hint)
				contem(t, show, nm+strings.Repeat(" ", 21-len(nm))+"header  ignored by the spec", hint)
			}
			if linha(help, "--x-outro") != linha(ctl, "--x-outro") {
				t.Errorf("03 X-Outro: %q %q", linha(help, "--x-outro"), linha(ctl, "--x-outro"))
			}
			if sc := mustRun(t, "show", "h", "postc"); linha(show, "X-Outro ") == "" || linha(show, "X-Outro ") != linha(sc, "X-Outro ") {
				t.Errorf("03 show X-Outro: %q %q", linha(show, "X-Outro "), linha(sc, "X-Outro "))
			}
			// 04: -p recusado, com e sem --dry-run, no gerado e no call,
			// sem o valor e sem requisição.
			for _, nm := range []string{n[0], n[1], n[2], "header:" + n[2], strings.ToLower(n[1]), "header:" + strings.ToUpper(n[0])} {
				for _, dry := range []bool{false, true} {
					for _, args := range [][]string{
						{"h", "h", "create", "-p", nm + "=" + sentinela, "--input", arquivo(t, "{}")},
						{"call", f, "posth", "--server", d.URL, "-p", nm + "=" + sentinela, "--input", arquivo(t, "{}")},
						{"call", "h", "posth", "-p", nm + "=" + sentinela, "--input", arquivo(t, "{}")},
					} {
						if dry {
							args = append(args, "--dry-run")
						}
						r, out, err := enviado(t, d, args)
						if err == nil || r.Method != "" || !strings.Contains(err.Error(), "ignore") || !strings.Contains(err.Error(), "-H") || strings.Contains(err.Error()+out, sentinela) {
							t.Errorf("04 %v: %v %q", args, err, out)
						}
					}
				}
			}
			// 05: igual ao controle; Content-Type do corpo; corpo inválido
			// recusado como no controle.
			for _, pre := range [][]string{{"h", "%s", "create"}, {"call", f, "post%s", "--server", d.URL}} {
				at := func(o string) []string {
					var a []string
					for _, x := range pre {
						a = append(a, strings.ReplaceAll(x, "%s", o))
					}
					return a
				}
				rh, _, err1 := enviado(t, d, append(at("h"), "--input", arquivo(t, "{}")))
				rc, _, err2 := enviado(t, d, append(at("c"), "--input", arquivo(t, "{}")))
				if err1 != nil || err2 != nil || !igualVisto(rh, rc) || rh.Header.Get("Content-Type") != "application/json" || rh.Header.Get("Accept") != "" || rh.Header.Get("Authorization") != "" {
					t.Errorf("05 %v: %v %v\n%+v\n%+v", pre, err1, err2, rh, rc)
				}
				_, _, e1 := enviado(t, d, append(at("h"), "--input", arquivo(t, "[1]")))
				_, _, e2 := enviado(t, d, append(at("c"), "--input", arquivo(t, "[1]")))
				if e1 == nil || e2 == nil || e1.Error() != e2.Error() {
					t.Errorf("05 [1] %v: %v / %v", pre, e1, e2)
				}
				// 06: os três -H, fora do enum e do pattern.
				hs := []string{"-H", "Accept: text/html", "-H", "Authorization: Bearer x", "-H", "Content-Type: application/json"}
				rh, _, err1 = enviado(t, d, append(append(at("h"), hs...), "--input", arquivo(t, "{}")))
				rc, _, err2 = enviado(t, d, append(append(at("c"), hs...), "--input", arquivo(t, "{}")))
				if err1 != nil || err2 != nil || !igualVisto(rh, rc) || rh.Header.Get("Accept") != "text/html" || rh.Header.Get("Authorization") != "Bearer x" {
					t.Errorf("06 %v: %v %v\n%+v\n%+v", pre, err1, err2, rh, rc)
				}
				// 20: --dry-run de 05 e 06, igual ao do controle, sem envio,
				// Authorization mascarado.
				antes := d.n()
				oh, err1 := run(t, append(append(at("h"), hs...), "--input", arquivo(t, "{}"), "--dry-run")...)
				oc, err2 := run(t, append(append(at("c"), hs...), "--input", arquivo(t, "{}"), "--dry-run")...)
				if err1 != nil || err2 != nil || d.n() != antes || strings.Replace(oh, "/h\n", "/c\n", 1) != oc || !strings.Contains(oh, "Authorization: *** (-H)") || strings.Contains(oh, "Bearer x") {
					t.Errorf("20 %v: %v %v\n%s\n%s", pre, err1, err2, oh, oc)
				}
				bateDry(t, oh, rh) // o recebido pelo destino no 06
				oh, _ = run(t, append(at("h"), "--input", arquivo(t, "{}"), "--dry-run")...)
				oc, _ = run(t, append(at("c"), "--input", arquivo(t, "{}"), "--dry-run")...)
				if strings.Replace(oh, "/h\n", "/c\n", 1) != oc || d.n() != antes {
					t.Errorf("20 sem -H %v:\n%s\n%s", pre, oh, oc)
				}
				r, _, _ := enviado(t, d, append(at("h"), "--input", arquivo(t, "{}")))
				bateDry(t, oh, r)
			}
		})
	}
}

// bateDry confere a saída do --dry-run contra a requisição que o destino
// recebeu sem ele (SPEC-029-20): método e caminho, os mesmos headers (os
// do cliente HTTP à parte; o mascarado só existe) e o corpo.
func bateDry(t *testing.T, dry string, r visto) {
	t.Helper()
	head, body, _ := strings.Cut(dry, "\n\n")
	ls := strings.Split(head, "\n")
	if u, err := url.Parse(strings.TrimPrefix(ls[0], r.Method+" ")); err != nil || u.RequestURI() != r.URI {
		t.Errorf("20 linha %q, recebido %s %s", ls[0], r.Method, r.URI)
	}
	shown := map[string]bool{}
	for _, l := range ls[1:] {
		k, v, _ := strings.Cut(l, ": ")
		shown[k] = true
		if got := strings.Join(r.Header[k], ", "); strings.HasPrefix(v, "*** (") && got == "" || !strings.HasPrefix(v, "*** (") && got != v {
			t.Errorf("20 %s: dry %q, recebido %q", k, v, got)
		}
	}
	for k := range r.Header {
		if !shown[k] && k != "Accept-Encoding" && k != "User-Agent" && k != "Content-Length" {
			t.Errorf("20 %s recebido e fora do dry-run:\n%s", k, dry)
		}
	}
	if strings.TrimSpace(body) != r.Body {
		t.Errorf("20 corpo: dry %q, recebido %q", body, r.Body)
	}
}

// linha devolve a linha de out que contém s.
func linha(out, s string) string {
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, s) {
			return strings.TrimSpace(l)
		}
	}
	return ""
}

// T06 (07): os três required ausentes vão como o controle; o pattern do
// Authorization que a extensão não confere não avisa (SPEC-029-07, 11, 13).
func TestIgnoradosRequiredEPattern(t *testing.T) {
	var buf strings.Builder
	stderr = &buf
	t.Cleanup(func() { stderr = os.Stderr })
	for _, c := range casosI {
		t.Run(c.nome, func(t *testing.T) {
			v := c.v
			v.req, v.pattern = true, "^(?!z).*$"
			d, _ := registraI(t, "h", moldeI(v))
			buf.Reset()
			rh, _, err1 := enviado(t, d, []string{"h", "h", "create", "--input", arquivo(t, "{}")})
			rc, _, err2 := enviado(t, d, []string{"h", "c", "create", "--input", arquivo(t, "{}")})
			if err1 != nil || err2 != nil || !igualVisto(rh, rc) || strings.Contains(buf.String(), "pattern") {
				t.Errorf("07: %v %v\n%+v\n%+v", err1, err2, rh, rc)
			}
			buf.Reset()
			if _, _, err := enviado(t, d, []string{"h", "h", "create", "-H", "Authorization: Basic x", "--input", arquivo(t, "{}")}); err != nil || strings.Contains(buf.String(), "pattern") {
				t.Errorf("07 pattern com -H: %v %q", err, buf.String())
			}
			// 11: pela tool, igual à tool do controle, sem aviso.
			cs, _ := servir(t, "h")
			th, e1 := chamarTool(t, cs, "h_create", map[string]any{"body": map[string]any{}})
			rh = d.last()
			tc, e2 := chamarTool(t, cs, "c_create", map[string]any{"body": map[string]any{}})
			if e1 || e2 || !igualVisto(rh, d.last()) || strings.Contains(th, "pattern") || th != tc && strings.Replace(th, "/h", "/c", 1) != tc {
				t.Errorf("11: %v %v %q %q", e1, e2, th, tc)
			}
		})
	}
}

// T07: tool sem os três headers; a chave é recusada como desconhecida, sem
// o valor e sem requisição (SPEC-029-10, 11, 13, 15, 22).
func TestIgnoradosTool(t *testing.T) {
	for _, c := range casosI {
		t.Run(c.nome, func(t *testing.T) {
			d, _ := registraI(t, "h", moldeI(c.v))
			got := schemaDe(t, "h", "h_create")
			var sc struct{ Properties map[string]any }
			json.Unmarshal([]byte(got), &sc)
			for k := range sc.Properties {
				for _, nm := range []string{"accept", "content-type", "authorization"} {
					if strings.Contains(strings.ToLower(k), nm) || strings.HasPrefix(k, "header_") {
						t.Errorf("10 propriedade %s:\n%s", k, got)
					}
				}
			}
			if ctl := schemaDe(t, "h", "c_create"); got != ctl {
				t.Errorf("10 schema diferente do controle:\n%s\n%s", got, ctl)
			}
			cs, _ := servir(t, "h")
			n := nomesI(c.v)
			for _, k := range []string{n[2], n[1], "Authorization", "Content-Type", "accept"} {
				antes := d.n()
				text, isErr := chamarTool(t, cs, "h_create", map[string]any{k: sentinela, "body": map[string]any{}})
				if !isErr || !strings.Contains(text, "unknown parameter") || strings.Contains(text, sentinela) || d.n() != antes {
					t.Errorf("10 %s: %v %q", k, isErr, text)
				}
			}
		})
	}
}

// T04 e T07 (12): com o query Accept ao lado do header Accept, o nome é do
// query; header:Accept é recusado (SPEC-029-12).
func TestIgnoradosQueryAccept(t *testing.T) {
	d, f := registraI(t, "q", `openapi: 3.1.0
info: {title: q, version: '1'}
paths:
  /q:
    get:
      operationId: getq
      parameters:
        - {name: Accept, in: query, schema: {type: string}}
        - {name: Accept, in: header, schema: {type: string}}
      responses: {'200': {description: ok}}
`)
	for _, args := range [][]string{{"q", "q", "get", "--accept", "v"}, {"q", "q", "get", "-p", "Accept=v"}, {"call", f, "getq", "--server", d.URL, "-p", "Accept=v"}} {
		if r, _, err := enviado(t, d, args); err != nil || r.URI != "/q?Accept=v" || r.Header.Get("Accept") != "" {
			t.Errorf("12 %v: %v %+v", args, err, r)
		}
	}
	for _, args := range [][]string{{"q", "q", "get", "-p", "header:Accept=" + sentinela}, {"call", f, "getq", "--server", d.URL, "-p", "header:accept=" + sentinela}} {
		if r, _, err := enviado(t, d, args); err == nil || r.Method != "" || !strings.Contains(err.Error(), "ignore") || strings.Contains(err.Error(), sentinela) {
			t.Errorf("12 %v: %v %+v", args, err, r)
		}
	}
	cs, _ := servir(t, "q")
	if text, isErr := chamarTool(t, cs, "q_get", map[string]any{"Accept": "v"}); isErr || d.last().URI != "/q?Accept=v" || d.last().Header.Get("Accept") != "" {
		t.Errorf("12 tool: %v %q %+v", isErr, text, d.last())
	}
}

// T08: credencial bearer com o Authorization declarado; e testdata/auth.yaml
// (SPEC-029-08).
func TestIgnoradosCredencial(t *testing.T) {
	d, _ := registraI(t, "h", moldeI(varI{comps: "bearer"}))
	entrada(t, sentLogin)
	mustRun(t, "api", "login", "h")
	if r, _, err := enviado(t, d, []string{"h", "h", "create", "--input", arquivo(t, "{}")}); err != nil || r.Header.Get("Authorization") != "Bearer "+sentLogin {
		t.Errorf("08 login: %v %+v", err, r.Method)
	}
	if r, _, err := enviado(t, d, []string{"h", "h", "create", "-H", "Authorization: Basic x", "--input", arquivo(t, "{}")}); err != nil || r.Header.Get("Authorization") != "Basic x" {
		t.Errorf("08 -H: %v", err)
	}
	help, ctl := mustRun(t, "h", "h", "create", "--help"), mustRun(t, "h", "c", "create", "--help")
	if a := linha(help, "Authentication:"); a == "" || a != linha(ctl, "Authentication:") {
		t.Errorf("08 Authentication: %q %q", a, linha(ctl, "Authentication:"))
	}
	hint := `use gh openapi api login h, the GH_OPENAPI_TOKEN_H variable or -H "Authorization: ..."`
	contem(t, linha(help, "(ignored)  header Authorization"), hint)
	contem(t, linha(mustRun(t, "show", "h", "posth"), "Authorization  "), hint)
	for _, args := range [][]string{{"h", "h", "create", "-p", "Authorization=" + sentinela}, {"call", "h", "posth", "-p", "authorization=" + sentinela}} {
		if r, out, err := enviado(t, d, args); err == nil || r.Method != "" || !strings.Contains(err.Error(), hint) || strings.Contains(err.Error()+out, sentinela) || strings.Contains(err.Error()+out, sentLogin) {
			t.Errorf("08 %v: %v", args, err)
		}
	}
	if got := schemaDe(t, "h", "h_create"); strings.Contains(got, "Authorization") {
		t.Errorf("08 tool:\n%s", got)
	}
	// auth.yaml, listItens: o Authorization declarado é ignorado, com o
	// texto de credencial; o X-API-Key segue (SPEC-029-09, na T01).
	d = novoDestino(t)
	mustRun(t, "api", "add", "a", authVarios, "--server", d.URL)
	help = mustRun(t, "a", "itens", "get", "--help")
	contem(t, linha(help, "header Authorization"), "(ignored)", "api login a")
	contem(t, linha(mustRun(t, "show", "a", "listItens"), "Authorization  "), "ignored by the spec", "api login a")
	if r, _, err := enviado(t, d, []string{"call", "a", "listItens", "-p", "Authorization=" + sentinela}); err == nil || r.Method != "" || !strings.Contains(err.Error(), "api login a") || strings.Contains(err.Error(), sentinela) {
		t.Errorf("08 call -p em auth.yaml: %v", err)
	}
}

// moldeCaixa tem o header X-A (enum) e o x-a (integer): item diz quais vão
// no path item (0: nenhum, 1: o primeiro, 2: os dois); extra é mais um
// parâmetro da operação.
func moldeCaixa(a, b string, item int, extra string) string {
	var it, op []string
	for i, p := range []string{a, b} {
		if i < item {
			it = append(it, p)
		} else {
			op = append(op, p)
		}
	}
	if extra != "" {
		op = append(op, extra)
	}
	var s strings.Builder
	s.WriteString("openapi: 3.1.0\ninfo: {title: x, version: '1'}\npaths:\n  /x:\n")
	if len(it) > 0 {
		s.WriteString("    parameters:\n      " + strings.Join(it, "\n      ") + "\n")
	}
	s.WriteString("    get:\n      operationId: getx\n      parameters:\n        " + strings.Join(op, "\n        ") + "\n      responses: {'200': {description: ok}}\n")
	return s.String()
}

// T09 (16): X-A no path item e x-a na operação, nas duas caixas: vale só o
// da operação (SPEC-029-16, 20).
func TestIgnoradosCaixaPathItem(t *testing.T) {
	for _, c := range []struct{ item, own string }{{"X-A", "x-a"}, {"x-a", "X-A"}} {
		t.Run(c.own, func(t *testing.T) {
			d, _ := registraI(t, "x", moldeCaixa(
				"- {name: "+c.item+", in: header, schema: {type: string, enum: [a]}}",
				"- {name: "+c.own+", in: header, schema: {type: integer}}", 1, ""))
			help, show := mustRun(t, "x", "x", "get", "--help"), mustRun(t, "show", "x", "getx")
			if !temFlag(help, "x-a") || strings.Contains(help, "header "+c.item+":") || !strings.Contains(help, "header "+c.own+": integer") || strings.Contains(show, "  "+c.item+" ") || !strings.Contains(show, "  "+c.own+" ") {
				t.Errorf("16 ajuda ou show:\n%s\n%s", help, show)
			}
			if got := schemaDe(t, "x", "x_get"); strings.Contains(got, `"`+c.item+`"`) || !strings.Contains(got, `"`+c.own+`":{`) || strings.Contains(got, "enum") {
				t.Errorf("16 schema:\n%s", got)
			}
			for _, args := range [][]string{{"--x-a", "7"}, {"-p", c.own + "=7"}, {"-H", "X-A: 7"}} {
				if r, _, err := enviado(t, d, append([]string{"x", "x", "get"}, args...)); err != nil || len(r.Header["X-A"]) != 1 || r.Header.Get("X-A") != "7" {
					t.Errorf("16 %v: %v %+v", args, err, r)
				}
			}
			if r, _, err := enviado(t, d, []string{"x", "x", "get", "--x-a", "a"}); err == nil || r.Method != "" || !strings.Contains(err.Error(), "--x-a") {
				t.Errorf("16 --x-a a: %v", err)
			}
			// 20: o --dry-run mostra o que seria enviado, sem envio.
			antes := d.n()
			if out, err := run(t, "x", "x", "get", "--x-a", "7", "--dry-run"); err != nil || !strings.Contains(out, "X-A: 7\n") || d.n() != antes {
				t.Errorf("20: %v %q", err, out)
			}
		})
	}
}

// T09 (17): X-A e x-a no mesmo nível, na operação e no path item: um
// header só, com o nome do primeiro, conferido contra os dois e required
// (SPEC-029-17).
func TestIgnoradosCaixaMesmoNivel(t *testing.T) {
	for _, item := range []int{0, 2} {
		t.Run(fmt.Sprint(item), func(t *testing.T) {
			d, _ := registraI(t, "x", moldeCaixa(
				"- {name: X-A, in: header, schema: {type: string, enum: ['1', '2']}}",
				"- {name: x-a, in: header, required: true, schema: {type: integer}}", item, ""))
			help, show := mustRun(t, "x", "x", "get", "--help"), mustRun(t, "show", "x", "getx")
			if strings.Count(help, "header X-A") != 1 || strings.Contains(help, "x-a:") || !temFlag(help, "x-a") || strings.Count(show, "X-A") != 1 || strings.Contains(show, "x-a ") {
				t.Errorf("17 ajuda ou show:\n%s\n%s", help, show)
			}
			if got := schemaDe(t, "x", "x_get"); strings.Contains(got, `"x-a"`) || !strings.Contains(got, `"required":["X-A"]`) {
				t.Errorf("17 schema:\n%s", got)
			}
			for _, args := range [][]string{{"--x-a", "1"}, {"-p", "X-A=1"}, {"-p", "header:x-a=1"}} {
				if r, _, err := enviado(t, d, append([]string{"x", "x", "get"}, args...)); err != nil || len(r.Header["X-A"]) != 1 || r.Header.Get("X-A") != "1" {
					t.Errorf("17 %v: %v %+v", args, err, r)
				}
			}
			for _, args := range [][]string{{"--x-a", "3"}, {"--x-a", "a"}, {}} {
				if r, _, err := enviado(t, d, append([]string{"x", "x", "get"}, args...)); err == nil || r.Method != "" || !strings.Contains(err.Error(), "--x-a") {
					t.Errorf("17 %v: %v", args, err)
				}
			}
			if _, err := run(t, "x", "x", "get"); err == nil || !strings.Contains(err.Error(), "required") {
				t.Errorf("17 sem o header: %v", err)
			}
			cs, _ := servir(t, "x")
			for v, ok := range map[string]bool{"1": true, "3": false, "": false} {
				args := map[string]any{}
				if v != "" {
					args["X-A"] = v
				}
				antes := d.n()
				text, isErr := chamarTool(t, cs, "x_get", args)
				if isErr == ok || ok && d.last().Header.Get("X-A") != v || !ok && d.n() != antes {
					t.Errorf("17 tool %q: %v %q", v, isErr, text)
				}
			}
		})
	}
}

// T09 (18): com X-A no path item, x-a e o query x-a na operação, tudo igual
// à mesma operação sem o X-A no path item (SPEC-029-18).
func TestIgnoradosCaixaHomonimo(t *testing.T) {
	xa := "- {name: X-A, in: header, schema: {type: string, enum: [a]}}"
	own := "- {name: x-a, in: header, schema: {type: integer}}"
	q := "- {name: x-a, in: query, schema: {type: string}}"
	type res struct {
		help, schema string
		reqs         []visto
	}
	ver := func(texto string) res {
		d, _ := registraI(t, "x", texto)
		r := res{help: mustRun(t, "x", "x", "get", "--help"), schema: schemaDe(t, "x", "x_get")}
		for _, args := range [][]string{{"--header-x-a", "7", "--query-x-a", "b"}, {"-p", "header:x-a=7"}, {"-p", "query:x-a=b"}} {
			v, _, err := enviado(t, d, append([]string{"x", "x", "get"}, args...))
			if err != nil {
				t.Errorf("18 %v: %v", args, err)
			}
			v.Header.Del("Accept-Encoding")
			r.reqs = append(r.reqs, v)
		}
		if _, _, err := enviado(t, d, []string{"x", "x", "get", "-p", "x-a=7"}); err == nil || !strings.Contains(err.Error(), "ambiguous") {
			t.Errorf("18 -p x-a: %v", err)
		}
		return r
	}
	com, sem := ver(moldeCaixa(xa, own, 1, q)), ver(moldeCaixa(own, q, 0, ""))
	if com.help != sem.help || com.schema != sem.schema || fmt.Sprint(com.reqs) != fmt.Sprint(sem.reqs) {
		t.Errorf("18:\n%s\n%s\n%s\n%s\n%v\n%v", com.help, sem.help, com.schema, sem.schema, com.reqs, sem.reqs)
	}
}

// T09 (19): Content-Type e content-type, no path item e na operação ou os
// dois na operação: nenhum é parâmetro, uma linha (ignored) (SPEC-029-19).
func TestIgnoradosCaixaIgnorado(t *testing.T) {
	a := "- {name: Content-Type, in: header, schema: {type: string}}"
	b := "- {name: content-type, in: header, required: true, schema: {type: string}}"
	for _, item := range []int{0, 1, 2} { // 2: os dois no path item
		d, _ := registraI(t, "x", moldeCaixa(a, b, item, "- {name: X-Outro, in: header, schema: {type: string}}"))
		help := mustRun(t, "x", "x", "get", "--help")
		if strings.Count(help, "(ignored)") != 1 || temFlag(help, "content-type") {
			t.Errorf("19 %d ajuda:\n%s", item, help)
		}
		if got := schemaDe(t, "x", "x_get"); strings.Contains(strings.ToLower(got), "content-type") {
			t.Errorf("19 %d schema:\n%s", item, got)
		}
		if r, _, err := enviado(t, d, []string{"x", "x", "get"}); err != nil || r.Header.Get("Content-Type") != "" {
			t.Errorf("19 %d required ignorado recusou: %v", item, err)
		}
	}
}

// A: argumento de -p ou -f sem "=", ou com o valor antes do "=", nunca
// aparece no erro, no gerado, no call e no Prepare.
func TestIgnoradosArgumentoSemIgual(t *testing.T) {
	d, f := registraI(t, "h", moldeI(varI{comps: "xkey"}))
	tok := "SENTINELA-tok-029"
	for _, it := range []string{"Authorization: Bearer " + tok, "Authorization:" + tok, "Authorization: Bearer " + tok + "==", "X-Outro:" + tok + "=", "header:X-Outro: " + tok + "=a"} {
		for _, pre := range [][]string{{"h", "h", "create"}, {"call", f, "posth", "--server", d.URL}, {"call", "h", "posth"}} {
			for _, flag := range []string{"-p", "-f"} {
				if flag == "-f" && strings.Contains(it, "=") {
					continue // com "=" é um campo do corpo, enviado
				}
				args := append(append([]string{}, pre...), flag, it)
				if r, out, err := enviado(t, d, args); err == nil || r.Method != "" || strings.Contains(err.Error()+out, tok) {
					t.Errorf("%v: %v %q", args, err, out)
				}
			}
		}
	}
}

// B1: o header do apiKey declarado duas vezes, só com caixa diferente: um
// header só, sem flag, sem -p no gerado e fora da tool; vai o login.
func TestIgnoradosApiKeyCaixa(t *testing.T) {
	d, _ := registraI(t, "k", `openapi: 3.1.0
info: {title: k, version: '1'}
components: {securitySchemes: {k: {type: apiKey, in: header, name: X-Key}}}
security: [{k: []}]
paths:
  /k:
    get:
      operationId: getk
      parameters:
        - {name: X-Key, in: header, schema: {type: string}}
        - {name: x-key, in: header, schema: {type: string}}
      responses: {'200': {description: ok}}
`)
	entrada(t, sentLogin)
	mustRun(t, "api", "login", "k")
	help := mustRun(t, "k", "k", "get", "--help")
	if temFlag(help, "x-key") || strings.Count(help, "header X-Key") != 1 || strings.Contains(help, "header x-key") {
		t.Errorf("ajuda:\n%s", help)
	}
	if got := schemaDe(t, "k", "k_get"); strings.Contains(strings.ToLower(got), "x-key") {
		t.Errorf("tool:\n%s", got)
	}
	for _, kv := range []string{"X-Key=" + sentinela, "x-key=" + sentinela, "header:x-key=" + sentinela} {
		if r, _, err := enviado(t, d, []string{"k", "k", "get", "-p", kv}); err == nil || r.Method != "" || strings.Contains(err.Error(), sentinela) {
			t.Errorf("-p %s: %v", kv, err)
		}
	}
	if r, out, err := enviado(t, d, []string{"k", "k", "get"}); err != nil || len(r.Header["X-Key"]) != 1 || r.Header.Get("X-Key") != sentLogin || strings.Contains(out, sentLogin) {
		t.Errorf("login: %v %+v", err, r.Header)
	}
}

// B2: --dry-run com o login numa operação que declara o Authorization: o
// token não aparece, e o header declarado segue ignorado.
func TestIgnoradosDryRunLogin(t *testing.T) {
	d, _ := registraI(t, "h", moldeI(varI{comps: "bearer", req: true}))
	entrada(t, sentLogin)
	mustRun(t, "api", "login", "h")
	for _, args := range [][]string{{"h", "h", "create"}, {"call", "h", "posth"}} {
		out, err := run(t, append(args, "--input", arquivo(t, "{}"), "--dry-run")...)
		if err != nil || strings.Contains(out, sentLogin) || !strings.Contains(out, "Authorization: *** (login)") || strings.Count(out, "Authorization") != 1 || d.n() != 0 {
			t.Errorf("%v: %v\n%s", args, err, out)
		}
		for _, extra := range [][]string{{"--authorization", sentinela}, {"-p", "Authorization=" + sentinela}} {
			if _, err := run(t, append(append(args, extra...), "--input", arquivo(t, "{}"), "--dry-run")...); err == nil || strings.Contains(err.Error(), sentinela) || strings.Contains(err.Error(), sentLogin) || d.n() != 0 {
				t.Errorf("%v %v: %v", args, extra, err)
			}
		}
	}
}

// C3: o "Used by" cita também o header do mesmo nível que só difere na
// caixa (Operation.Folded).
func TestIgnoradosUsedByFolded(t *testing.T) {
	f := filepath.Join(t.TempDir(), "s.yaml")
	if err := os.WriteFile(f, []byte(`openapi: 3.1.0
info: {title: s, version: '1'}
components: {schemas: {Num: {type: integer}}}
paths:
  /u:
    get:
      operationId: getu
      parameters:
        - {name: X-A, in: header, schema: {type: string}}
        - {name: x-a, in: header, schema: {$ref: '#/components/schemas/Num'}}
      responses: {'200': {description: ok}}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	contem(t, mustRun(t, "component:schemas", f, "Num"), "Used by:", "getu  GET /u  parameter x-a")
}
