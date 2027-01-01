package invoke

import (
	"os"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/spec"
)

// As duas versões da fixture da SPEC-018: as regras valem igual na 3.0 e na
// 3.1 (SPEC-018-06).
var objetosQuery = []string{"../../testdata/objetos-query.yaml", "../../testdata/objetos-query-30.yaml"}

// qp monta Input com pares nome, valor (repetir o nome acumula).
func qp(kv ...string) Input {
	m := map[string][]string{}
	for i := 0; i < len(kv); i += 2 {
		m[kv[i]] = append(m[kv[i]], kv[i+1])
	}
	return Input{Params: m}
}

func TestQueryObjetoAceito(t *testing.T) {
	for _, f := range objetosQuery {
		for _, c := range []struct {
			id   string
			in   Input
			want string
		}{
			// SPEC-018-11: ordem informada, fora da alfabética
			{"form-e-rgb", qp("color", `{"R":1,"G":2,"B":3}`), "R=1&G=2&B=3"},
			{"deep-e-rgb", qp("color", `{"B":1,"A":2}`), "color%5BB%5D=1&color%5BA%5D=2"},
			// SPEC-018-07, decisão B: deepObject sem explode declarado vale true
			{"deep-default-rgb", qp("color", `{"R":1,"B":2}`), "color%5BR%5D=1&color%5BB%5D=2"},
			// SPEC-018-16: chave não declarada aceita e validada pelo schema dela
			{"free", qp("color", `{"z":"1","a":2}`), "z=1&a=2"},
			{"extra-int", qp("color", `{"R":"a","x":1}`), "R=a&x=1"},
			// SPEC-018-17
			{"big", qp("color", `{"n":9223372036854775807,"ok":false}`), "n=9223372036854775807&ok=false"},
			// SPEC-018-21
			{"deep-free", qp("color", `{"a":{"b":{"c":1}}}`), "color%5Ba%5D%5Bb%5D%5Bc%5D=1"},
			// SPEC-018-23: {} opcional some da query
			{"form-e-rgb", qp("color", `{}`), ""},
			// SPEC-018-30: chave de deepObject sem declarado igual
			{"collide-deep", qp("color", `{"G":"x"}`), "color%5BG%5D=x"},
			// SPEC-018-32: lista a,b e c (a vírgula do dado só vai pela tool)
			{"form-n-cores", qp("color", "a,b", "color", "c"), "color=a%2Cb,c"},
			// SPEC-018-33: colchete no valor
			{"deep-free", qp("color", `{"v":"[x]"}`), "color%5Bv%5D=%5Bx%5D"},
			// SPEC-018-36 e D1: escalar como antes, salvo o espaço (%20)
			{"bad-matrix", qp("q", "a b+c"), "q=a%20b%2Bc"},
			// SPEC-018-09: estilo inválido não informado não bloqueia
			{"bad-inventado", qp("q", "x"), "q=x"},
			// SPEC-018-31, também com reservados no nome
			{"free", qp("color", `{"a&b":"c=d e+f"}`), "a%26b=c%3Dd%20e%2Bf"},
			{"free", qp("color", `{"a=b&c#d?e/f%g+h i":"1"}`), "a%3Db%26c%23d%3Fe%2Ff%25g%2Bh%20i=1"},
			// SPEC-018-24: vazio aceito pelo schema
			{"free", qp("color", `{"R":"","G":"200"}`), "R=&G=200"},
			{"deep-free", qp("color", `{"R":""}`), "color%5BR%5D="},
			{"form-n-free", qp("color", `{"R":"","G":200}`), "color=R,,G,200"},
			// SPEC-018-32: espaço e | do dado em lista sem explode
			{"space-n-cores", qp("color", "a b", "color", "c"), "color=a%20b%20c"},
			{"pipe-n-cores", qp("color", "a|b", "color", "c"), "color=a%7Cb%7Cc"},
			// SPEC-018-36: lista com explode e espaço (D1)
			{"form-e-cores", qp("color", "a b", "color", "c"), "color=a%20b&color=c"},
			{"space-e-cores", qp("color", "a b", "color", "c"), "color=a%20b&color=c"},
			// SPEC-018-39: mesma query com e sem allowEmptyValue
			{"aev", qp("sp", "a", "spn", "a", "pp", "b", "ppn", "b"), "pp=b&ppn=b&sp=a&spn=a"},
			{"aev", qp("dp", `{"a":"x"}`, "dpn", `{"a":"x"}`), "dp%5Ba%5D=x&dpn%5Ba%5D=x"},
			{"aev", qp("de", `{"a":""}`, "den", `{"a":""}`), "de%5Ba%5D=&den%5Ba%5D="},
		} {
			doc, o := op(t, f, c.id)
			req, _, err := Prepare(doc, o, "http://x", c.in)
			if err != nil || req.URL.RawQuery != c.want {
				t.Errorf("%s %s %v: %v %v, quer %q", f, c.id, c.in.Params, req, err, c.want)
			}
		}
	}
}

func TestQueryObjetoRecusado(t *testing.T) {
	for _, f := range objetosQuery {
		for _, c := range []struct {
			id   string
			in   Input
			name string
			want []string // trechos do motivo
		}{
			// SPEC-018-07
			{"deep-e-cor", qp("color", "x"), "color", []string{"deepObject", "scalar"}},
			{"deep-e-cores", qp("color", "x"), "color", []string{"deepObject", "list"}},
			{"deep-n-rgb", qp("color", `{"R":1}`), "color", []string{"deepObject", "explode"}},
			{"space-e-rgb", qp("color", `{"R":1}`), "color", []string{"spaceDelimited", "explode true", "object"}},
			{"pipe-e-rgb", qp("color", `{"R":1}`), "color", []string{"pipeDelimited", "explode true", "object"}},
			// escalar em spaceDelimited e pipeDelimited: recusado, como antes
			{"space-n-cor", qp("color", "x"), "color", []string{"spaceDelimited"}},
			{"pipe-n-cor", qp("color", "x"), "color", []string{"pipeDelimited"}},
			// SPEC-018-09
			{"bad-matrix", qp("color", "x"), "color", []string{`style "matrix" is not valid for a query parameter`}},
			{"bad-label", qp("color", "x"), "color", []string{`"label"`}},
			{"bad-simple", qp("color", "x"), "color", []string{`"simple"`}},
			{"bad-inventado", qp("color", "x"), "color", []string{`"inventado"`}},
			// SPEC-018-14
			{"form-e-rgb", qp("color", `{"R":1}`, "color", `{"G":2}`), "color", []string{"more than once"}},
			// SPEC-018-15
			{"valid", qp("color", `{"G":1}`), "color", []string{"R"}},
			{"valid", qp("color", `{"R":"100"}`), "color", []string{"property R"}},
			{"valid", qp("color", `{"R":1,"mode":"c"}`), "color", []string{"property mode"}},
			{"valid", qp("color", `{"R":300}`), "color", []string{"property R"}},
			{"valid", qp("color", `{"R":1,"zzz":1}`), "color", []string{"zzz"}},
			{"extra-int", qp("color", `{"x":"a"}`), "color", []string{"property x"}},
			// SPEC-018-18
			{"form-e-rgb", qp("color", `abc`), "color", []string{"JSON object"}},
			{"form-e-rgb", qp("color", `[1]`), "color", []string{"JSON object"}},
			{"form-e-rgb", qp("color", `"x"`), "color", []string{"JSON object"}},
			{"form-e-rgb", qp("color", `{"R":1} x`), "color", []string{"JSON object"}},
			{"form-e-rgb", qp("color", `{"R":1,"R":2}`), "color", []string{`"R" is repeated`}},
			// SPEC-018-19 e 23
			{"req-deep", Input{}, "color", []string{"required and missing"}},
			{"req-form", Input{}, "color", []string{"required and missing"}},
			{"req-form", qp("color", `{}`), "color", []string{"required and missing"}},
			// SPEC-018-20 e 22
			{"form-e-rgb", qp("color", `{"R":{"a":1}}`), "color", []string{`property "R"`, "form"}},
			{"form-n-rgb", qp("color", `{"R":[1]}`), "color", []string{`property "R"`}},
			{"space-n-rgb", qp("color", `{"R":{"a":1}}`), "color", []string{`property "R"`, "spaceDelimited"}},
			{"pipe-n-rgb", qp("color", `{"R":[1]}`), "color", []string{`property "R"`, "pipeDelimited"}},
			{"deep-free", qp("color", `{"a":[1]}`), "color", []string{`property "a"`, "list"}},
			{"deep-free", qp("color", `{"a":{"b":[1]}}`), "color", []string{`property "a/b"`, "list"}},
			// SPEC-018-24: vazio recusado pelo schema
			{"big", qp("color", `{"s":""}`), "color", []string{"property s"}},
			// SPEC-018-25, também aninhado (o schema livre aceita null)
			{"free", qp("color", `{"a":null}`), "color", []string{`property "a" is null`}},
			{"deep-free", qp("color", `{"a":{"b":null}}`), "color", []string{`property "a/b" is null`}},
			// SPEC-018-27 e 28
			{"collide", qp("color", `{"limit":1}`), "color", []string{`"limit"`, "collides"}},
			{"collide", qp("color", `{"limit":1}`, "limit", "5"), "color", []string{`"limit"`, "collides"}},
			{"collide", qp("color", `{"a":1}`, "other", `{"a":2}`), "other", []string{`"a"`, `"color"`}},
			// SPEC-018-30
			{"collide-deep", qp("color", `{"R":"x"}`), "color", []string{`"color[R]"`, "collides"}},
			// SPEC-018-33
			{"deep-free", qp("color", `{"a[":1}`), "color", []string{`"a["`, "deepObject"}},
			{"deep-free", qp("color", `{"a":{"]b":1}}`), "color", []string{`"a/]b"`}},
			// SPEC-018-39: com e sem allowEmptyValue, a mesma recusa (sem zerar o
			// campo, sp e pp vazios passariam)
			{"aev", qp("sp", ""), "sp", []string{"empty value is not allowed"}},
			{"aev", qp("spn", ""), "spn", []string{"empty value is not allowed"}},
			{"aev", qp("pp", ""), "pp", []string{"empty value is not allowed"}},
			{"aev", qp("ppn", ""), "ppn", []string{"empty value is not allowed"}},
			{"aev", qp("dp", `{"a":""}`), "dp", []string{"property a"}},
			{"aev", qp("dpn", `{"a":""}`), "dpn", []string{"property a"}},
		} {
			doc, o := op(t, f, c.id)
			req, _, err := Prepare(doc, o, "http://x", c.in)
			if req != nil {
				t.Errorf("%s %s %v: aceito %s", f, c.id, c.in.Params, req.URL)
				continue
			}
			for _, w := range c.want {
				problema(t, err, "query", c.name, w)
			}
		}
	}
}

// SPEC-018-25 com schema que aceita null (nullable na 3.0, tipo com "null"
// na 3.1) e SPEC-018-34: nome com controle sai sem controle cru.
func TestQueryObjetoNullEControle(t *testing.T) {
	for v, typ := range map[string]string{"3.0.3": "{type: integer, nullable: true}", "3.1.0": "{type: [integer, 'null']}"} {
		doc := loadDoc(t, `openapi: `+v+`
info: {title: x, version: '1'}
paths:
  /x:
    get:
      parameters:
        - {name: c, in: query, schema: {type: object, properties: {R: `+typ+`}, additionalProperties: true}}
      responses: {'200': {description: ok}}
`)
		o := spec.Operations(doc)[0]
		_, _, err := Prepare(doc, o, "http://x", qp("c", `{"R":null}`))
		problema(t, err, "query", "c", `property "R" is null`)
		_, _, err = Prepare(doc, o, "http://x", qp("c", "{\"a\\u001b\\nb\":null}"))
		if err == nil || strings.ContainsAny(err.Error(), "\x1b") || strings.Count(err.Error(), "\n") != 1 {
			t.Errorf("%s: controle cru: %q", v, err)
		}
	}
	// estilo com controle (SPEC-018-34)
	doc := loadDoc(t, `openapi: 3.1.0
info: {title: x, version: '1'}
paths:
  /x:
    get:
      parameters:
        - {name: c, in: query, style: "ma\etrix\n", schema: {type: string}}
      responses: {'200': {description: ok}}
`)
	_, _, err := Prepare(doc, spec.Operations(doc)[0], "http://x", qp("c", "1"))
	if err == nil || strings.ContainsAny(err.Error(), "\x1b") || strings.Count(err.Error(), "\n") != 1 {
		t.Errorf("estilo com controle: %q", err)
	}
}

// Mesmo nome em path e em query, os dois pelo valor tipado: cada um
// validado pelo seu schema (fixes chaveado por lugar). Cada valor vai pelo
// lugar: pelo nome, id é ambíguo (SPEC-026, decisão 1 do plano).
func TestQueryMesmoNomeQuePath(t *testing.T) {
	doc := loadDoc(t, `openapi: 3.1.0
info: {title: x, version: '1'}
paths:
  /x/{id}:
    get:
      parameters:
        - {name: id, in: path, required: true, schema: {type: array, items: {type: integer}}}
        - {name: id, in: query, explode: false, schema: {type: array, items: {type: string, maxLength: 1}}}
      responses: {'200': {description: ok}}
`)
	o := spec.Operations(doc)[0]
	in := Input{ByPlace: map[spec.Place][]string{{In: "path", Name: "id"}: {"1", "2"}, {In: "query", Name: "id"}: {"1", "2"}}}
	req, _, err := Prepare(doc, o, "http://x", in)
	if err != nil || req.URL.String() != "http://x/x/1,2?id=1,2" {
		t.Fatalf("path e query: %v %v", req, err)
	}
}

// As duas versões da fixture só diferem na linha openapi, e todas as
// operações carregam, inclusive as de estilo inválido (SPEC-018-06, 09).
func TestObjetosQueryFixture(t *testing.T) {
	a, err := os.ReadFile(objetosQuery[0])
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(objetosQuery[1])
	if err != nil {
		t.Fatal(err)
	}
	la, lb := strings.Split(string(a), "\n"), strings.Split(string(b), "\n")
	if len(la) != len(lb) || la[0] != "openapi: 3.1.0" || lb[0] != "openapi: 3.0.3" {
		t.Fatalf("cabeçalho: %q %q", la[0], lb[0])
	}
	for i := 1; i < len(la); i++ {
		if la[i] != lb[i] {
			t.Errorf("linha %d difere: %q %q", i+1, la[i], lb[i])
		}
	}
	for _, f := range objetosQuery {
		doc, err := spec.Load(f)
		if err != nil {
			t.Fatal(err)
		}
		if n := len(spec.Operations(doc)); n != 39 {
			t.Errorf("%s: %d operações", f, n)
		}
	}
}

// SPEC-018-19: objeto obrigatório declarado no path item, fora da rota, segue
// conferido como ausente.
func TestQueryObjetoObrigatorioNoPathItem(t *testing.T) {
	for _, v := range []string{"3.0.3", "3.1.0"} {
		doc := loadDoc(t, `openapi: `+v+`
info: {title: x, version: '1'}
paths:
  /x:
    parameters:
      - {name: f, in: query, required: true, style: deepObject, explode: true, schema: {type: object, properties: {a: {type: integer}}}}
      - {name: l, in: query, required: true, explode: false, schema: {type: array, items: {type: integer}}}
    get:
      responses: {'200': {description: ok}}
`)
		o := spec.Operations(doc)[0]
		_, _, err := Prepare(doc, o, "http://x", Input{})
		problema(t, err, "query", "f", "required and missing")
		problema(t, err, "query", "l", "required and missing")
		req, _, err := Prepare(doc, o, "http://x", qp("f", `{"a":1}`, "l", "1", "l", "2"))
		if err != nil || req.URL.RawQuery != "f%5Ba%5D=1&l=1,2" {
			t.Errorf("%s: %v %v", v, req, err)
		}
	}
}

// SPEC-018-15: erro de schema em propriedade aninhada de deepObject nomeia o
// caminho inteiro.
func TestQueryDeepObjectAninhadoInvalido(t *testing.T) {
	for _, v := range []string{"3.0.3", "3.1.0"} {
		doc := loadDoc(t, `openapi: `+v+`
info: {title: x, version: '1'}
paths:
  /x:
    get:
      parameters:
        - {name: f, in: query, style: deepObject, explode: true, schema: {type: object, properties: {a: {type: object, properties: {b: {type: integer}}}}}}
      responses: {'200': {description: ok}}
`)
		_, _, err := Prepare(doc, spec.Operations(doc)[0], "http://x", qp("f", `{"a":{"b":"x"}}`))
		problema(t, err, "query", "f", "property a/b")
	}
}
