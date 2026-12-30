package invoke

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const queryAllow = "../../testdata/query-allow.yaml"

// queryAllowFiles são a fixture da SPEC-019 em 3.1 e a mesma em 3.0.3
// (troca só a linha openapi): os critérios valem nas duas (SPEC-019-21).
func queryAllowFiles(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile(queryAllow)
	if err != nil {
		t.Fatal(err)
	}
	f30 := filepath.Join(t.TempDir(), "query-allow-30.yaml")
	if err := os.WriteFile(f30, []byte(strings.Replace(string(b), "openapi: 3.1.0", "openapi: 3.0.3", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	return []string{queryAllow, f30}
}

// rawQuery prepara e devolve a query crua, ou o erro.
func rawQuery(t *testing.T, file, id string, in Input) (string, error) {
	t.Helper()
	doc, o := op(t, file, id)
	req, _, err := Prepare(doc, o, "http://x", in)
	if err != nil {
		return "", err
	}
	return req.URL.RawQuery, nil
}

// SPEC-019-01 a 09 e 26 (e SPEC-018-38): a query crua com e sem
// allowReserved.
func TestAllowReservedQuery(t *testing.T) {
	const res = "a:/?@!$'()*,;=b"
	for _, f := range queryAllowFiles(t) {
		for _, c := range []struct {
			id   string
			in   Input
			want string
		}{
			// 01: sem o campo (false ou ausente), os bytes da SPEC-018
			{"res", qp("n", res, "z", res), "n=a%3A%2F%3F%40%21%24%27%28%29%2A%2C%3B%3Db&z=a%3A%2F%3F%40%21%24%27%28%29%2A%2C%3B%3Db"},
			{"res-list", qp("f0", "a,b", "f0", "c/d"), "f0=a%2Cb,c%2Fd"},
			// 02
			{"res", qp("q", res), "q=" + res},
			// 03: & # + [ ] codificados, espaço %20
			{"res", qp("q", "a[0]&x=1#f+g h"), "q=a%5B0%5D%26x=1%23f%2Bg%20h"},
			// 05
			{"res", qp("q", "a%2Fb"), "q=a%2Fb"},
			{"res", qp("q", "50%"), "q=50%25"},
			{"res", qp("q", "%zz"), "q=%25zz"},
			{"res", qp("q", "%"), "q=%25"},
			{"res", qp("q", "%4"), "q=%254"},
			{"res", qp("q", "%%41"), "q=%25%41"},
			// 06: fora dos conjuntos, como sem o campo
			{"res", qp("q", "é\"<>|{}\x01 ~"), "q=%C3%A9%22%3C%3E%7C%7B%7D%01%20~"},
			// 07: o nome nunca recebe o campo
			{"res", qp("a:b[c]", "a/b"), "a%3Ab%5Bc%5D=a/b"},
			// 08: item a item
			{"res-list", qp("e", "a/b", "e", "c;d&e", "e", "50%"), "e=a/b&e=c;d%26e&e=50%25"},
			// 09: vírgula separadora literal, a do dado %2C; %20 e %7C
			{"res-list", qp("f", "a,b", "f", "c"), "f=a%2Cb,c"},
			{"res-list", qp("f", "x/y", "f", "z:w"), "f=x/y,z:w"},
			{"res-list", qp("sp", "a,b c", "sp", "d"), "sp=a,b%20c%20d"},
			{"res-list", qp("pp", "a|b,c", "pp", "d/e"), "pp=a%7Cb,c%7Cd/e"},
			// 26 e SPEC-018-38: valores de propriedade; nomes codificados
			{"res-obj", qp("fe", `{"p":"a:/?@!$'()*;=b"}`), "p=a:/?@!$'()*;=b"},
			{"res-obj", qp("fe", `{"a/b":"c/d"}`), "a%2Fb=c/d"},
			{"res-obj", qp("fn", `{"p":"a,b/c","k":"&#+[]"}`), "fn=p,a%2Cb/c,k,%26%23%2B%5B%5D"},
			{"res-obj", qp("dp", `{"x:y":{"z":"a/b%2F50%"}}`), "dp%5Bx%3Ay%5D%5Bz%5D=a/b%2F50%25"},
		} {
			got, err := rawQuery(t, f, c.id, c.in)
			if err != nil || got != c.want {
				t.Errorf("%s %s %v: %q %v, quer %q", f, c.id, c.in.Params, got, err, c.want)
			}
		}
	}
}

// SPEC-019-04: com qualquer byte, o servidor recebe os mesmos parâmetros
// com e sem allowReserved, e nunca um fragmento.
func TestAllowReservedEstrutura(t *testing.T) {
	var all []byte
	for b := 0; b < 256; b++ {
		all = append(all, byte(b))
	}
	for _, f := range queryAllowFiles(t) {
		for _, v := range []string{string(all), "a&b=c#d", "&&==##", "%26%23"} {
			got, err := rawQuery(t, f, "res", qp("q", v, "z", v))
			if err != nil {
				t.Fatalf("%s %q: %v", f, v, err)
			}
			if strings.Contains(got, "#") {
				t.Errorf("%s %q: fragmento em %q", f, v, got)
			}
			var names []string
			for _, kv := range strings.Split(got, "&") {
				k, _, _ := strings.Cut(kv, "=")
				names = append(names, k)
			}
			if strings.Join(names, ",") != "q,z" {
				t.Errorf("%s %q: parâmetros %v em %q", f, v, names, got)
			}
		}
	}
}

// SPEC-019-20 e 26: valida o valor como o servidor o lê; inválido é
// recusado com o nome do parâmetro.
func TestAllowReservedValidacao(t *testing.T) {
	for _, f := range queryAllowFiles(t) {
		for _, in := range []Input{
			qp("req", "a;b"),
			qp("req", "x", "en", "a%2Fb"),
			qp("req", "x", "en", "a/b"),
			qp("req", "x", "ml", "a;b"),
			qp("req", "x", "li", "a%2Cb", "li", "c", "li", "d%2Fe"),
			qp("req", "x", "le", "x%2Fy", "le", "x/y"),
			qp("req", "x", "ob", `{"p":"a%2Fb"}`),
		} {
			if _, err := rawQuery(t, f, "res-valid", in); err != nil {
				t.Errorf("%s %v: %v", f, in.Params, err)
			}
		}
		for _, c := range []struct {
			in   Input
			want string
		}{
			{qp("req", "x", "en", "a%2Fc"), "en (query)"},
			{qp("req", "x", "ml", "a;bc"), "ml (query): m"},
			{qp("req", "x", "li", "a", "li", "c"), "li (query): item 1"},
			{qp("req", "x", "le", "x%2Fz"), "le (query)"},
			{qp("req", "x", "ob", `{"p":"a%2Fc"}`), "ob (query): property p"},
			{qp("en", "a/b"), "req (query): required and missing"},
		} {
			_, err := rawQuery(t, f, "res-valid", c.in)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%s %v: %v, quer %q", f, c.in.Params, err, c.want)
			}
		}
	}
}

// SPEC-019-10 a 14 e 27: vazio com e sem allowEmptyValue.
func TestAllowEmptyValue(t *testing.T) {
	for _, f := range queryAllowFiles(t) {
		for _, c := range []struct {
			id   string
			in   Input
			want string // "!texto" = recusa com o texto
		}{
			// 10: o vazio vai nome= sem conferir o schema
			{"empty", qp("s", ""), "s="},
			{"empty", qp("i", ""), "i="},
			{"empty", qp("nb", ""), "nb="},
			{"empty", qp("b", ""), "b="},
			{"empty", qp("l", ""), "l="},
			{"empty", qp("ln", ""), "ln="},
			{"empty", qp("ml", ""), "ml="},
			{"empty", qp("en", ""), "en="},
			{"empty", qp("pt", ""), "pt="},
			{"empty", qp("dt", ""), "dt="},
			{"empty", qp("ao", ""), "ao="},
			{"empty", qp("oo", ""), "oo="},
			{"empty", qp("ob", ""), "ob="}, // decisão 2 do plano
			{"empty", qp("ob", "{}"), ""},  // SPEC-018-23: {} segue não informado
			// 11
			{"empty-req", qp("r", ""), "r="},
			{"empty-req", qp(), "!r (query): required and missing"},
			// 12: o não vazio é validado como sem o campo
			{"empty", qp("i", "x"), "!i (query)"},
			{"empty", qp("ml", "a"), "!ml (query): m"},
			{"empty", qp("en", "c"), "!en (query)"},
			{"empty", qp("l", "", "l", "abc"), "!l (query)"},
			{"empty", qp("l", "1", "l", "2"), "l=1&l=2"},
			{"empty", qp("l", "", "l", ""), "!l (query): empty value is not allowed"},
			{"empty", qp("l", "1", "l", ""), "!l (query): empty value is not allowed"},
			{"empty", qp("l0", "1", "l0", ""), "!l0 (query): empty value is not allowed"},
			// content: como antes da SPEC-019 (allowEmptyValue da kin-openapi)
			{"content", qp("c", ""), "c="},
			{"content", qp("c", "null"), "c=null"},
			{"content", qp("c", "5"), "c=5"},
			{"content", qp("c", "x"), "!c (query)"},
			// anyOf/oneOf com valor que não decodifica: o motivo real
			{"empty", qp("ao", "abc"), "!ao (query): does not match the schema (integer|boolean)"},
			{"empty", qp("oo", "abc"), "!oo (query): does not match the schema (integer|boolean)"},
			// 13: sem o campo, como antes desta spec
			{"empty", qp("s0", ""), "s0="},
			{"empty", qp("i0", ""), "!i0 (query): empty value is not allowed"},
			{"empty", qp("b0", ""), "!b0 (query): empty value is not allowed"},
			// 14: não informado não vai
			{"empty", Input{Params: map[string][]string{"s": nil}}, ""},
			// 27: ignorado em spaceDelimited, pipeDelimited e deepObject
			{"empty-styles", qp("sp", ""), "!sp (query): item 1"},
			{"empty-styles", qp("sp0", ""), "!sp0 (query): item 1"},
			{"empty-styles", qp("pp", ""), "!pp (query): item 1"},
			{"empty-styles", qp("pp0", ""), "!pp0 (query): item 1"},
			{"empty-styles", qp("dp", ""), "!dp (query): the value must be a JSON object"},
			{"empty-styles", qp("dp0", ""), "!dp0 (query): the value must be a JSON object"},
			{"empty-styles", qp("sp", "1", "sp", "2", "dp", `{"a":""}`), "dp%5Ba%5D=&sp=1%202"},
		} {
			got, err := rawQuery(t, f, c.id, c.in)
			if want, ok := strings.CutPrefix(c.want, "!"); ok {
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Errorf("%s %s %v: %q %v, quer recusa %q", f, c.id, c.in.Params, got, err, want)
				}
				continue
			}
			if err != nil || got != c.want {
				t.Errorf("%s %s %v: %q %v, quer %q", f, c.id, c.in.Params, got, err, c.want)
			}
		}
	}
}

// SPEC-019-23: em path, header e cookie os dois campos são ignorados
// (decisão 3 do plano): o header vazio não texto é recusado como sem o
// campo, e o path codifica os reservados como sempre.
func TestAllowFieldsForaDaQuery(t *testing.T) {
	for _, f := range queryAllowFiles(t) {
		doc, o := op(t, f, "other")
		req, _, err := Prepare(doc, o, "http://x", qp("p", "a/b:c"))
		if err != nil || req.URL.EscapedPath() != "/other/a%2Fb:c" {
			t.Errorf("%s path: %v %v", f, req, err)
		}
		for _, h := range []string{"h", "h0"} {
			_, _, err := Prepare(doc, o, "http://x", qp("p", "x", h, ""))
			if err == nil || !strings.Contains(err.Error(), h+" (header)") {
				t.Errorf("%s %s vazio: %v", f, h, err)
			}
		}
		// path vazio: recusado como sem os campos
		if _, _, err := Prepare(doc, o, "http://x", qp("p", "")); err == nil || !strings.Contains(err.Error(), "p (path): required and missing") {
			t.Errorf("%s path vazio: %v", f, err)
		}
		if _, _, err := Prepare(doc, o, "http://x", qp("p", "x", "c", "")); err == nil || !strings.Contains(err.Error(), "cookie") {
			t.Errorf("%s cookie: %v", f, err)
		}
	}
}

// SPEC-019-22: Swagger 2.0, allowEmptyValue de in: query (inline, $ref de
// #/parameters e path item).
func TestAllowEmptySwagger2(t *testing.T) {
	const f = "../../testdata/query-allow-swagger2.yaml"
	for _, c := range []struct {
		in   Input
		want string
	}{
		{qp("i", ""), "i="},
		{qp("b", ""), "b="},
		{qp("s", ""), "s="},
		{qp("csv", ""), "csv="},
		{qp("multi", ""), "multi="},
		{qp("ref", ""), "ref="},
		{qp("item", ""), "item="},
		{qp("i0", ""), "!i0 (query): empty value is not allowed"},
		{qp("i", "x"), "!i (query)"},
		{qp("csv", "1", "csv", "2"), "csv=1,2"},
		{qp("csv", "1", "csv", "x"), "!csv (query)"},
		{qp("csv", "", "csv", ""), "!csv (query): empty value is not allowed"},
	} {
		got, err := rawQuery(t, f, "e", c.in)
		if want, ok := strings.CutPrefix(c.want, "!"); ok {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%v: %q %v, quer recusa %q", c.in.Params, got, err, want)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%v: %q %v, quer %q", c.in.Params, got, err, c.want)
		}
	}
}

// SPEC-019-22 com 11: no 2.0, o vazio satisfaz required.
func TestAllowEmptySwagger2Required(t *testing.T) {
	const f = "../../testdata/query-allow-swagger2.yaml"
	if got, err := rawQuery(t, f, "r", qp("r", "")); err != nil || got != "r=" {
		t.Errorf("%q %v", got, err)
	}
	if _, err := rawQuery(t, f, "r", qp()); err == nil || !strings.Contains(err.Error(), "r (query): required and missing") {
		t.Errorf("ausente: %v", err)
	}
}

// SPEC-019-24: o resumo da paginação não some com o par que tem ";".
func TestPagesQueryPontoEVirgula(t *testing.T) {
	if got := query("http://x/l?q=a;b&page=2"); got != "page=2, q=a;b" {
		t.Errorf("%q", got)
	}
}

// SPEC-019, "Compatibilidade" e critério 13 (notas do revisor no PR #115):
// lista de texto com allowEmptyValue e dois vazios segue aceita (ls=&ls=);
// anyOf/oneOf com valor que não decodifica diz "does not match the schema"
// também sem allowEmptyValue.
func TestAllowEmptyListaDeTextoEAnyOf(t *testing.T) {
	for _, v := range []string{"3.0.3", "3.1.0"} {
		doc := loadDoc(t, `openapi: `+v+`
info: {title: x, version: '1'}
paths:
  /e:
    get:
      parameters:
        - {name: ls, in: query, allowEmptyValue: true, schema: {type: array, items: {type: string}}}
        - {name: ao0, in: query, schema: {anyOf: [{type: integer}, {type: boolean}]}}
        - {name: oo0, in: query, schema: {oneOf: [{type: integer}, {type: boolean}]}}
      responses: {'200': {description: ok}}
`)
		o := mustFind(t, doc, "GET /e")
		for _, c := range []struct {
			in   Input
			want string
		}{
			{qp("ls", "", "ls", ""), "ls=&ls="},
			{qp("ls", "a", "ls", ""), "ls=a&ls="},
			{qp("ao0", "abc"), "!ao0 (query): does not match the schema (integer|boolean)"},
			{qp("oo0", "abc"), "!oo0 (query): does not match the schema (integer|boolean)"},
		} {
			req, _, err := Prepare(doc, o, "http://x", c.in)
			if want, ok := strings.CutPrefix(c.want, "!"); ok {
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Errorf("%s %v: %v, quer %q", v, c.in.Params, err, want)
				}
				continue
			}
			if err != nil || req.URL.RawQuery != c.want {
				t.Errorf("%s %v: %v, quer %q", v, c.in.Params, err, c.want)
			}
		}
	}
}
