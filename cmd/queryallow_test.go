package cmd

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// registraAllow registra testdata/query-allow.yaml como "qa" (3.1) e
// "qa30" (a mesma em 3.0.3), com as chamadas indo para um alvo que grava a
// URI crua de cada requisição.
func registraAllow(t *testing.T) *alvo {
	t.Helper()
	isolate(t)
	body, err := os.ReadFile("../testdata/query-allow.yaml")
	if err != nil {
		t.Fatal(err)
	}
	a := novoAlvo(t, 200)
	mustRun(t, "api", "add", "qa", newFakeAPI(t, string(body)).spec(), "--server", a.URL)
	b30 := strings.Replace(string(body), "openapi: 3.1.0", "openapi: 3.0.3", 1)
	mustRun(t, "api", "add", "qa30", newFakeAPI(t, b30).spec(), "--server", a.URL)
	return a
}

// SPEC-019-19 e 21: comando gerado (flag e -p), call, --dry-run e a tool
// levam à mesma query, conferida na rede e na linha do --dry-run, em 3.0 e
// 3.1. Também SPEC-019-15 e 16 pela CLI e pela tool.
func TestAllowMesmaURL(t *testing.T) {
	a := registraAllow(t)
	const res = "a:/?@!$'()*,;=b"
	for _, api := range []string{"qa", "qa30"} {
		cs, _ := servir(t, api)
		for _, c := range []struct {
			id    string
			flag  []string
			param []string
			tools []string // argumentos da tool
			want  string
		}{
			{"res", []string{"--q", res}, []string{"-p", "q=" + res}, []string{`{"q":"a:/?@!$'()*,;=b"}`}, "/res?q=" + res},
			{"res", []string{"--q", "a%2Fb 50%"}, []string{"-p", "q=a%2Fb 50%"}, []string{`{"q":"a%2Fb 50%"}`}, "/res?q=a%2Fb%2050%25"},
			{"res-list", []string{"--e", "a/b", "--e", "c;d"}, []string{"-p", "e=a/b", "-p", "e=c;d"}, []string{`{"e":["a/b","c;d"]}`}, "/res-list?e=a/b&e=c;d"},
			{"res-obj", []string{"--dp", `{"x":"a/b"}`}, []string{"-p", `dp={"x":"a/b"}`}, []string{`{"dp":{"x":"a/b"}}`}, "/res-obj?dp%5Bx%5D=a/b"},
			{"empty", []string{"--s="}, []string{"-p", "s="}, []string{`{"s":""}`}, "/empty?s="},
			{"empty", []string{"--s", ""}, []string{"-p", "s="}, []string{`{"s":""}`}, "/empty?s="},
			{"empty", []string{"--i="}, []string{"-p", "i="}, []string{`{"i":""}`}, "/empty?i="},
			{"empty", []string{"--b="}, []string{"-p", "b="}, []string{`{"b":""}`}, "/empty?b="},
			{"empty", []string{"--b"}, []string{"-p", "b=true"}, []string{`{"b":true}`}, "/empty?b=true"},
			{"empty", []string{"--l="}, []string{"-p", "l="}, []string{`{"l":""}`, `{"l":[""]}`}, "/empty?l="},
			{"empty", []string{"--ln="}, []string{"-p", "ln="}, []string{`{"ln":""}`, `{"ln":[""]}`}, "/empty?ln="},
			{"empty", []string{"--ob="}, []string{"-p", "ob="}, []string{`{"ob":""}`}, "/empty?ob="},
			{"empty", []string{"--l", "1"}, []string{"-p", "l=1"}, []string{`{"l":[],"s":null}`, `{"l":[1]}`}, "/empty?l=1"},
		} {
			for _, args := range [][]string{
				append([]string{api, c.id, "get"}, c.flag...),
				append([]string{api, c.id, "get"}, c.param...),
				append([]string{"call", api, c.id}, c.param...),
			} {
				contem(t, mustRun(t, append(args, "--dry-run")...), "GET "+a.URL+c.want+"\n")
				mustRun(t, args...)
				if got := a.last(); got != "GET "+c.want+" " {
					t.Errorf("%v: na rede %q, quer %q", args, got, c.want)
				}
			}
			tool := strings.ReplaceAll(c.id, "-", "_") + "_get"
			for _, args := range c.tools {
				want := c.want
				if strings.Contains(args, `"l":[]`) {
					want = "/empty" // [] e null: não informado (SPEC-019-14 e 15)
				}
				if text, isErr := chamarTool(t, cs, tool, json.RawMessage(args)); isErr || a.last() != "GET "+want+" " {
					t.Errorf("%s tool %s %s: %q, na rede %q", api, tool, args, text, a.last())
				}
			}
		}
	}
}

// SPEC-019-13, 16, 18 e 20: recusas sem envio, também em --dry-run.
func TestAllowRecusas(t *testing.T) {
	a := registraAllow(t)
	for _, api := range []string{"qa", "qa30"} {
		for _, c := range []struct {
			args []string
			want string
		}{
			// 13 e 16: sem allowEmptyValue, como antes
			{[]string{api, "empty", "get", "--i0="}, "--i0: empty value is not allowed"},
			{[]string{api, "empty", "get", "--b0="}, "--b0: empty value is not allowed"},
			{[]string{"call", api, "empty", "-p", "i0="}, "i0: empty value is not allowed"},
			// 18: flag não booleana sem valor no fim da linha
			{[]string{api, "empty", "get", "--s"}, "flag needs an argument"},
			{[]string{api, "empty", "get", "--i"}, "flag needs an argument"},
			{[]string{api, "empty", "get", "--l"}, "flag needs an argument"},
			// decisão 1 do plano: --b "" em booleano segue erro
			{[]string{api, "empty", "get", "--b", ""}, `unexpected argument ""`},
			// 20
			{[]string{api, "res-valid", "get", "--req", "x", "--en", "a%2Fc", "--dry-run"}, "--en"},
			{[]string{"call", api, "res-valid", "-p", "req=x", "-p", "ml=a;bc", "--dry-run"}, "ml"},
		} {
			_, err := run(t, c.args...)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%v: %v, quer %q", c.args, err, c.want)
			}
		}
	}
	if a.n() != 0 {
		t.Errorf("enviou %d", a.n())
	}
}

// SPEC-019-17 e 27: a ajuda diz como mandar vazio só onde o campo vale.
func TestAllowAjuda(t *testing.T) {
	registraAllow(t)
	for _, api := range []string{"qa", "qa30"} {
		out := mustRun(t, api, "empty", "get", "--help")
		contem(t, out, "query s: string; to send it empty: --s=", "to send it empty: --l=", "to send it empty: --b=",
			"query input: integer; to send it empty: -p input=; no flag:")
		if strings.Contains(out, "query s0: string;") {
			t.Errorf("%s s0 sem o campo: %s", api, out)
		}
		for _, id := range []string{"empty-styles", "res", "other"} {
			if out := mustRun(t, api, id, "get", "--help"); strings.Contains(out, "send it empty") {
				t.Errorf("%s %s (critérios 23 e 27): %s", api, id, out)
			}
		}
	}
	contem(t, mustRun(t, "call", "qa", "empty", "-p", "input=", "--dry-run"), "/empty?input=\n")
}

// SPEC-019-22: Swagger 2.0, pela CLI, call e tool.
func TestAllowEmptySwagger2CLI(t *testing.T) {
	isolate(t)
	body, err := os.ReadFile("../testdata/query-allow-swagger2.yaml")
	if err != nil {
		t.Fatal(err)
	}
	a := novoAlvo(t, 200)
	mustRun(t, "api", "add", "q2", newFakeAPI(t, string(body)).spec(), "--server", a.URL)
	contem(t, mustRun(t, "q2", "e", "get", "--help"), "to send it empty: --i=", "to send it empty: --csv=", "to send it empty: --ref=", "to send it empty: --item=")
	for _, args := range [][]string{
		{"q2", "e", "get", "--i=", "--csv=", "--multi=", "--ref=", "--item=", "--b="},
		{"call", "q2", "e", "-p", "i=", "-p", "csv=", "-p", "multi=", "-p", "ref=", "-p", "item=", "-p", "b="},
	} {
		// 19: a mesma query na linha do --dry-run e na rede
		contem(t, mustRun(t, append(args, "--dry-run")...), "/e?b=&csv=&i=&item=&multi=&ref=\n")
		mustRun(t, args...)
		if got := a.last(); got != "GET /e?b=&csv=&i=&item=&multi=&ref= " {
			t.Errorf("%v: na rede %q", args, got)
		}
	}
	// 11: o vazio satisfaz required; 16: --b sozinho é true
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"q2", "r", "get", "--r="}, "GET /r?r= "},
		{[]string{"call", "q2", "r", "-p", "r="}, "GET /r?r= "},
		{[]string{"q2", "e", "get", "--b"}, "GET /e?b=true "},
	} {
		mustRun(t, c.args...)
		if got := a.last(); got != c.want {
			t.Errorf("%v: na rede %q, quer %q", c.args, got, c.want)
		}
	}
	n := a.n()
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"q2", "e", "get", "--i0=", "--dry-run"}, "empty value is not allowed"},
		{[]string{"q2", "r", "get"}, "--r: required and missing"},
		{[]string{"q2", "e", "get", "--i"}, "flag needs an argument"}, // 18
	} {
		if _, err := run(t, c.args...); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: %v, quer %q", c.args, err, c.want)
		}
	}
	if a.n() != n {
		t.Errorf("recusa enviou")
	}
	cs, _ := servir(t, "q2")
	for _, c := range []struct{ args, want string }{
		{`{"i":"","csv":[""]}`, "GET /e?csv=&i= "},
		{`{"i":null,"b":true}`, "GET /e?b=true "}, // 14: null não vai
		{`{"r":""}`, "GET /r?r= "},
	} {
		tool := "e_get"
		if strings.Contains(c.args, `"r"`) {
			tool = "r_get"
		}
		if text, isErr := chamarTool(t, cs, tool, json.RawMessage(c.args)); isErr || a.last() != c.want {
			t.Errorf("tool %s: %q, na rede %q", c.args, text, a.last())
		}
	}
}

// SPEC-019-20 pela tool: o valor é validado como o servidor o lê, e o
// inválido é recusado sem requisição, com o nome do parâmetro.
func TestAllowReservedValidacaoTool(t *testing.T) {
	a := registraAllow(t)
	for _, api := range []string{"qa", "qa30"} {
		cs, _ := servir(t, api)
		if text, isErr := chamarTool(t, cs, "res_valid_get", json.RawMessage(`{"req":"a;b","en":"a%2Fb","li":["a%2Cb","c"]}`)); isErr || a.last() != "GET /res-valid?en=a%2Fb&li=a%2Cb,c&req=a;b " {
			t.Errorf("%s: %q, na rede %q", api, text, a.last())
		}
		n := a.n()
		for _, args := range []string{`{"req":"x","en":"a%2Fc"}`, `{"req":"x","ml":"a;bc"}`, `{"req":"x","ob":{"p":"a%2Fc"}}`} {
			text, isErr := chamarTool(t, cs, "res_valid_get", json.RawMessage(args))
			name := args[strings.Index(args, `","`)+3:]
			name = "  - " + name[:strings.Index(name, `"`)] + ": "
			if !isErr || !strings.Contains(text, name) || a.n() != n {
				t.Errorf("%s %s: %q", api, args, text)
			}
		}
	}
}
