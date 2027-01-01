package invoke

import (
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
)

const (
	nomes    = "../../testdata/nomes.yaml"
	petstore = "../../testdata/petstore.yaml"
)

func op(t *testing.T, file, id string) (*openapi3.T, spec.Operation) {
	t.Helper()
	doc, err := spec.Load(file)
	if err != nil {
		t.Fatal(err)
	}
	o, err := spec.Find(doc, id)
	if err != nil {
		t.Fatal(err)
	}
	return doc, o
}

func prepare(t *testing.T, file, id string, in Input) (*http.Request, []byte, error) {
	t.Helper()
	doc, o := op(t, file, id)
	return Prepare(doc, o, "http://x/base/", in)
}

func TestBase(t *testing.T) {
	doc, _ := op(t, petstore, "listPets")
	for _, c := range []struct{ reg, server, want string }{
		{"", "", "http://localhost/v1"},
		{"https://reg", "", "https://reg"},
		{"https://reg", "http://srv", "http://srv"},
	} {
		if got, err := Base(doc, c.reg, c.server); err != nil || got != c.want {
			t.Errorf("%+v: %q %v", c, got, err)
		}
	}
	rel := &openapi3.T{Servers: openapi3.Servers{{URL: "/v1"}}}
	if _, err := Base(rel, "", ""); err == nil || !strings.Contains(err.Error(), "--server") {
		t.Errorf("relativo: %v", err)
	}
	// servers[0] passa por spec.Unusable: nem a senha vai, nem aparece (#65).
	for raw, why := range map[string]string{
		"https://u:segredo@api.example.com/v1": "user or password",
		"HTTPS://u:segredo@api.example.com/v1": "user or password",
		"https://api.example.com/v1?k=1":       "query or a fragment",
		"https://api.example.com/v1#f":         "query or a fragment",
		"https://u:segredo@{h}.example.com/v1": "without a default",
	} {
		d := &openapi3.T{Servers: openapi3.Servers{{URL: raw}}}
		got, err := Base(d, "", "")
		if err == nil || !strings.Contains(err.Error(), why) || !strings.Contains(err.Error(), "--server") || strings.Contains(err.Error(), "segredo") {
			t.Errorf("%s: %q %v", raw, got, err)
		}
	}
	vars := &openapi3.T{Servers: openapi3.Servers{{URL: "https://{host}/v1", Variables: map[string]*openapi3.ServerVariable{"host": {Default: "api.example.com"}}}}}
	if got, err := Base(vars, "", ""); err != nil || got != "https://api.example.com/v1" {
		t.Errorf("variável: %q %v", got, err)
	}
}

func TestPrepareMonta(t *testing.T) {
	req, _, err := prepare(t, nomes, "getRecipe", Input{Params: map[string][]string{"slug": {"a b/c"}}})
	if err != nil || req.URL.String() != "http://x/base/api/recipes/a%20b%2Fc" || req.Method != "GET" {
		t.Fatalf("path: %v %v", req, err)
	}
	req, _, err = prepare(t, nomes, "listRecipes", Input{
		Params: map[string][]string{"tags": {"a", "b"}, "accept-language": {"pt"}, "perPage": {"2"}},
		Header: http.Header{"Accept-Language": {"en"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if q := req.URL.Query(); !reflect.DeepEqual(q["tags"], []string{"a", "b"}) || q.Get("perPage") != "2" || len(q) != 2 {
		t.Errorf("query: %v", q)
	}
	if req.Header.Get("Accept-Language") != "en" {
		t.Errorf("-H deveria vencer o header do parâmetro: %v", req.Header)
	}
	body := []byte(`{"name":"bolo"}`)
	req, got, err := prepare(t, nomes, "createRecipe", Input{Body: body})
	if err != nil || req.Header.Get("Content-Type") != "application/json" || string(got) != string(body) {
		t.Errorf("corpo: %v %q %v", req.Header, got, err)
	}
	if _, _, err := prepare(t, nomes, "getRecipe", Input{Params: map[string][]string{"slug": {"x"}, "nope": {"1"}}}); err == nil || !strings.Contains(err.Error(), `"nope"`) {
		t.Errorf("parâmetro inexistente: %v", err)
	}
}

func TestPrepareRecusaCorpoNaoJSON(t *testing.T) {
	// SPEC-006-04: multipart deixou de ser recusado por formato; urlencoded
	// também (SPEC-017-01). A recusa por formato segue para application/xml.
	doc := loadDoc(t, `openapi: 3.1.0
info: {title: x, version: '1'}
paths:
  /x:
    post:
      requestBody: {required: true, content: {application/xml: {schema: {type: object}}}}
      responses: {'200': {description: ok}}
`)
	o, err := spec.Find(doc, "POST /x")
	if err != nil {
		t.Fatal(err)
	}
	req, _, err := Prepare(doc, o, "http://x", Input{Body: []byte(`{}`)})
	var ue *UnsupportedBodyError
	if req != nil || !errors.As(err, &ue) || !strings.Contains(err.Error(), "application/xml") {
		t.Errorf("xml: %v %v", req, err)
	}
	if req, _, err := prepare(t, nomes, "getToken", Input{Body: []byte(`{"username":"a"}`)}); err != nil || req.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
		t.Errorf("urlencoded: %v", err)
	}
}

// problema exige um Problem com In e Name e a regra no texto.
func problema(t *testing.T, err error, in, name, regra string) {
	t.Helper()
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("esperava ValidationError (%s %s), veio %v", in, name, err)
	}
	for _, p := range ve.Problems {
		if p.In == in && p.Name == name && strings.Contains(p.Reason, regra) {
			if strings.Contains(p.Reason, "Schema:") || strings.Contains(p.Reason, "Value:") || strings.Contains(p.Reason, "example.com") {
				t.Errorf("mensagem suja: %q", p.Reason)
			}
			return
		}
	}
	t.Errorf("sem problema %s %s %q em %+v", in, name, regra, ve.Problems)
}

func TestValidacaoParametros(t *testing.T) {
	p := func(kv ...string) Input {
		m := map[string][]string{}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i]] = append(m[kv[i]], kv[i+1])
		}
		return Input{Params: m}
	}
	cases := []struct {
		file, id string
		in       Input
		where    string
		name     string
		regra    string
	}{
		{petstore, "listPets", p("limit", "abc"), "query", "limit", "invalid integer"},
		{petstore, "getPet", p(), "path", "petId", "required and missing"},
		{nomes, "listRecipes", p("perPage", "abc"), "query", "perPage", "invalid integer"},
		{nomes, "listRecipes", p("perPage", "0"), "query", "perPage", "minimum"},
		{nomes, "listRecipes", p("orderDirection", "up"), "query", "orderDirection", "asc, desc"},
		{nomes, "getRecipe", p(), "path", "slug", "required and missing"},
	}
	for _, c := range cases {
		req, _, err := prepare(t, c.file, c.id, c.in)
		if req != nil {
			t.Errorf("%s: devolveu requisição", c.id)
		}
		problema(t, err, c.where, c.name, c.regra)
	}
	// Obrigatório de query ausente.
	doc, err := openapi3.NewLoader().LoadFromData([]byte(`openapi: 3.1.0
info: {title: x, version: '1'}
paths:
  /x:
    get:
      parameters:
        - {name: q, in: query, required: true, schema: {type: string, enum: [a, b]}}
      responses: {'200': {description: ok}}
`))
	if err != nil {
		t.Fatal(err)
	}
	o := spec.Operations(doc)[0]
	_, _, err = Prepare(doc, o, "http://x", Input{})
	problema(t, err, "query", "q", "required and missing")
	_, _, err = Prepare(doc, o, "http://x", p("q", "c"))
	problema(t, err, "query", "q", "a, b")
	if _, _, err := prepare(t, nomes, "listRecipes", p("orderDirection", "asc", "tags", "a", "tags", "b")); err != nil {
		t.Errorf("válido recusado: %v", err)
	}
}

func TestValidacaoCorpo(t *testing.T) {
	body := func(file, id, b string) error {
		_, _, err := prepare(t, file, id, Input{Body: []byte(b)})
		return err
	}
	// 3.0 (validador antigo)
	problema(t, body(petstore, "createPet", `{"name":1}`), "body", "name", "string")
	if _, _, err := prepare(t, petstore, "createPet", Input{}); err == nil {
		t.Error("corpo obrigatório ausente aceito (3.0)")
	}
	// 3.1 (validador 2020-12)
	problema(t, body(nomes, "createRecipe", `{}`), "body", "name", "missing property")
	problema(t, body(nomes, "createRecipe", `{"name":1}`), "body", "name", "want string")
	problema(t, body(nomes, "createRecipe", `{"name":"a","status":"x"}`), "body", "status", "draft")
	problema(t, body(nomes, "createRecipe", `{"name":"a","servings":0}`), "body", "servings", "minimum")
	problema(t, body(nomes, "createRecipe", `{"name":"a","scale":0}`), "body", "scale", "exclusiveMinimum")
	problema(t, body(nomes, "updateManyRecipes", `{}`), "body", "", "array")
	if _, _, err := prepare(t, nomes, "createRecipe", Input{}); err == nil {
		t.Error("corpo obrigatório ausente aceito (3.1)")
	}
	err := body(nomes, "createRecipe", `{"name":1,"servings":0}`)
	var ve *ValidationError
	if !errors.As(err, &ve) || len(ve.Problems) != 2 {
		t.Errorf("esperava os dois problemas: %v", err)
	}
}

func TestCorpoValidoSaiIgual(t *testing.T) {
	b := []byte("{ \"scale\" : 1.50,\n  \"name\":\"bolo\" }")
	req, got, err := prepare(t, nomes, "createRecipe", Input{Body: b})
	if err != nil || string(got) != string(b) {
		t.Fatalf("%q %v", got, err)
	}
	sent, _ := io.ReadAll(req.Body)
	if string(sent) != string(b) {
		t.Errorf("corpo da requisição mudou: %q", sent)
	}
	// SkipSettingDefaults: nada é acrescentado à query.
	doc, err := openapi3.NewLoader().LoadFromData([]byte(`openapi: 3.0.3
info: {title: x, version: '1'}
paths:
  /x:
    get:
      parameters:
        - {name: n, in: query, schema: {type: integer, default: 10}}
      responses: {'200': {description: ok}}
`))
	if err != nil {
		t.Fatal(err)
	}
	req, _, err = Prepare(doc, spec.Operations(doc)[0], "http://x", Input{})
	if err != nil || req.URL.RawQuery != "" {
		t.Errorf("default acrescentado: %q %v", req.URL.RawQuery, err)
	}
}

// Input não tem como pular a validação (SPEC-002-49).
func TestInputSemPular(t *testing.T) {
	ty := reflect.TypeOf(Input{})
	var got []string
	for i := 0; i < ty.NumField(); i++ {
		got = append(got, ty.Field(i).Name)
	}
	// Auth: SPEC-003, e Set: SPEC-016, preenchidos pelo código, nunca por
	// tool. Files, Open, MaxUpload e LimitNote: SPEC-006; NoSecrets
	// (SPEC-017-47) só recusa mais; ByPlace (SPEC-026) é Params por lugar;
	// nenhum pula a validação.
	if strings.Join(got, ",") != "Params,ByPlace,Body,Header,Auth,Set,Files,Open,MaxUpload,LimitNote,NoSecrets" {
		t.Errorf("campos de Input mudaram: %v", got)
	}
}

func TestSend(t *testing.T) {
	var gotBody string
	f := roundTrip(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		return &http.Response{StatusCode: 404, Status: "404 Not Found", Body: io.NopCloser(strings.NewReader(`{"x":1}`)), Header: http.Header{}, Request: r}, nil
	})
	Transport = f
	t.Cleanup(func() { Transport = nil })
	b := []byte(`{"name":"a"}`)
	req, body, err := prepare(t, nomes, "createRecipe", Input{Body: b})
	if err != nil {
		t.Fatal(err)
	}
	status, code, resp, err := Send(req, body)
	if err != nil || code != 404 || status != "404 Not Found" || string(resp) != `{"x":1}` || gotBody != string(b) {
		t.Errorf("%q %d %q %v %q", status, code, resp, err, gotBody)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func loadDoc(t *testing.T, body string) *openapi3.T {
	t.Helper()
	doc, err := openapi3.NewLoader().LoadFromData([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// Pattern que o RE2 não compila não recusa valor; avisa e o resto valida.
// Cada versão usa um pattern próprio, como antes do aviso por chamada.
func TestPatternForaDoRE2(t *testing.T) {
	var avisos []string
	for _, v := range []string{"3.0.3", "3.1.0"} {
		doc := loadDoc(t, `openapi: `+v+`
info: {title: x, version: '1'}
paths:
  /x:
    post:
      parameters:
        - {name: q, in: query, schema: {type: string, maxLength: 3, pattern: '^(?!abc`+v+`).*$'}}
      requestBody:
        content:
          application/json:
            schema:
              type: object
              properties:
                n: {type: string, pattern: '^(?=a`+v+`)', maxLength: 2}
      responses: {'200': {description: ok}}
`)
		o := spec.Operations(doc)[0]
		req, _, err := Prepare(doc, o, "http://x", Input{Params: map[string][]string{"q": {"abc"}}, Body: []byte(`{"n":"zz"}`)})
		if err != nil {
			t.Fatalf("%s: pattern fora do RE2 recusou: %v", v, err)
		}
		avisos = Warnings(req)
		if len(avisos) == 0 || !strings.Contains(strings.Join(avisos, "\n"), "was not checked") {
			t.Errorf("%s: sem aviso: %v", v, avisos)
		}
		_, _, err = Prepare(doc, o, "http://x", Input{Params: map[string][]string{"q": {"abcd"}}, Body: []byte(`{"n":"zzz"}`)})
		problema(t, err, "query", "q", "")
		problema(t, err, "body", "n", "")
	}
}

// readOnly obrigatório e omitido não bloqueia, em 3.0 e em 3.1.
func TestReadOnlyObrigatorio(t *testing.T) {
	for _, v := range []string{"3.0.3", "3.1.0"} {
		typ := "{type: string, readOnly: true}"
		if v == "3.1.0" {
			typ = "{type: [string, 'null'], readOnly: true}"
		}
		doc := loadDoc(t, `openapi: `+v+`
info: {title: x, version: '1'}
paths:
  /x:
    post:
      requestBody:
        content:
          application/json:
            schema:
              type: object
              required: [id, name]
              properties:
                id: `+typ+`
                name: {type: string}
      responses: {'200': {description: ok}}
`)
		o := spec.Operations(doc)[0]
		if _, _, err := Prepare(doc, o, "http://x", Input{Body: []byte(`{"name":"a"}`)}); err != nil {
			t.Errorf("%s: readOnly ausente recusado: %v", v, err)
		}
		_, _, err := Prepare(doc, o, "http://x", Input{Body: []byte(`{}`)})
		problema(t, err, "body", "name", "missing")
	}
}

func TestHeaderArrayEPontos(t *testing.T) {
	doc := loadDoc(t, `openapi: 3.1.0
info: {title: x, version: '1'}
paths:
  /x/{id}:
    parameters:
      - {name: q, in: query, schema: {type: string}}
      - {name: id, in: path, required: true, schema: {type: integer}}
    get:
      parameters:
        - {name: h, in: header, schema: {type: array, items: {type: string}}}
        - {name: id, in: path, required: true, schema: {type: string}}
      responses: {'200': {description: ok}}
`)
	o := spec.Operations(doc)[0]
	if len(o.Params) != 3 {
		t.Errorf("parâmetro repetido entre path item e operação: %d", len(o.Params))
	}
	req, _, err := Prepare(doc, o, "http://x", Input{Params: map[string][]string{"h": {"a", "b"}, "id": {"abc"}, "q": {"1"}}})
	if err != nil || req.Header.Get("h") != "a,b" || req.URL.RawQuery != "q=1" {
		t.Fatalf("header array: %v %v", req, err)
	}
	for _, v := range []string{".", ".."} {
		req, _, err := Prepare(doc, o, "http://x", Input{Params: map[string][]string{"id": {v}}})
		if req != nil {
			t.Errorf("%q aceito", v)
		}
		problema(t, err, "path", "id", "is not accepted")
	}
	if _, _, err := Prepare(doc, o, "http://x", Input{Params: map[string][]string{"id": {".a"}}}); err != nil {
		t.Errorf(".a recusado: %v", err)
	}
}

// GET e DELETE com corpo não JSON opcional vão sem corpo; o resto recusa
// (SPEC-002-32, decisão do dono).
func TestCorpoNaoJSONOpcional(t *testing.T) {
	doc := loadDoc(t, `openapi: 3.1.0
info: {title: x, version: '1'}
paths:
  /opt:
    get:
      requestBody: {content: {text/plain: {schema: {type: string}}}}
      responses: {'200': {description: ok}}
    delete:
      requestBody: {content: {multipart/form-data: {schema: {type: object}}}}
      responses: {'200': {description: ok}}
    post:
      requestBody: {content: {application/xml: {schema: {type: object}}}}
      responses: {'200': {description: ok}}
  /req:
    get:
      requestBody: {required: true, content: {text/plain: {schema: {type: string}}}}
      responses: {'200': {description: ok}}
`)
	for _, c := range []struct {
		key  string
		body string
		ok   bool
	}{
		{"GET /opt", "", true},
		{"DELETE /opt", "", true},
		{"GET /opt", "x", false},
		{"DELETE /opt", "{}", true}, // SPEC-006: multipart sem campo nem arquivo vai sem corpo
		{"POST /opt", "", false},
		{"GET /req", "", false},
	} {
		o, err := spec.Find(doc, c.key)
		if err != nil {
			t.Fatal(err)
		}
		var b []byte
		if c.body != "" {
			b = []byte(c.body)
		}
		req, _, err := Prepare(doc, o, "http://x", Input{Body: b})
		var ue *UnsupportedBodyError
		if c.ok && (err != nil || req.Header.Get("Content-Type") != "") {
			t.Errorf("%s sem corpo: %v", c.key, err)
		}
		if !c.ok && !errors.As(err, &ue) {
			t.Errorf("%s corpo %q: esperava recusa, veio %v", c.key, c.body, err)
		}
	}
}

func TestSegmentoMontado(t *testing.T) {
	doc := loadDoc(t, `openapi: 3.1.0
info: {title: x, version: '1'}
paths:
  /x/{a}{b}/y:
    get:
      parameters:
        - {name: a, in: path, required: true, schema: {type: string}}
        - {name: b, in: path, required: true, schema: {type: string}}
      responses: {'200': {description: ok}}
`)
	o := spec.Operations(doc)[0]
	for _, ab := range [][2]string{{".", ""}, {".", "."}, {"", ".."}} {
		req, _, err := Prepare(doc, o, "http://x", Input{Params: map[string][]string{"a": {ab[0]}, "b": {ab[1]}}})
		if req != nil {
			t.Errorf("%v aceito: %s", ab, req.URL)
		}
		problema(t, err, "path", "a", "is not accepted")
	}
	if _, _, err := Prepare(doc, o, "http://x", Input{Params: map[string][]string{"a": {"."}, "b": {"x"}}}); err != nil {
		t.Errorf(".x recusado: %v", err)
	}
}

// Parâmetro opcional não informado não bloqueia, mesmo com style que a
// biblioteca não decodifica (deepObject em array, o expand do Stripe).
func TestOpcionalNaoInformado(t *testing.T) {
	const f = "../../testdata/deepobject.yaml"
	req, _, err := prepare(t, f, "GetCustomers", Input{Params: map[string][]string{"limit": {"3"}}})
	if err != nil || req.URL.String() != "http://x/base/v1/customers?limit=3" {
		t.Fatalf("limit=3: %v %v", req, err)
	}
	_, _, err = prepare(t, f, "GetCustomers", Input{Params: map[string][]string{"limit": {"x"}}})
	problema(t, err, "query", "limit", "invalid integer")
	_, _, err = prepare(t, f, "GetCustomers", Input{Params: map[string][]string{"expand": {"a"}}})
	problema(t, err, "query", "expand", "deepObject")
	_, _, err = prepare(t, f, "GetCustomersCustomer", Input{})
	problema(t, err, "path", "customer", "required and missing")
	var ve *ValidationError
	if errors.As(err, &ve) && len(ve.Problems) != 1 {
		t.Errorf("só o obrigatório deveria aparecer: %+v", ve.Problems)
	}
}

// Header da spec enviado por -H (Input.Header) é informado e validado.
func TestHeaderPorH(t *testing.T) {
	doc := loadDoc(t, `openapi: 3.0.3
info: {title: x, version: '1'}
paths:
  /q:
    get:
      parameters:
        - {name: X-N, in: header, schema: {type: integer}}
        - {name: x-mode, in: header, schema: {type: string, enum: [a, b]}}
        - {name: X-Req, in: header, required: true, schema: {type: integer}}
      responses: {'200': {description: ok}}
`)
	o := spec.Operations(doc)[0]
	h := func(kv ...string) Input {
		in := Input{Header: http.Header{}}
		for i := 0; i < len(kv); i += 2 {
			in.Header[kv[i]] = []string{kv[i+1]} // como chegar, sem canonizar
		}
		return in
	}
	_, _, err := Prepare(doc, o, "http://x", h("X-N", "banana", "X-Req", "1"))
	problema(t, err, "header", "X-N", "invalid integer")
	_, _, err = Prepare(doc, o, "http://x", h("X-Mode", "zzz", "X-Req", "1"))
	problema(t, err, "header", "x-mode", "a, b")
	_, _, err = Prepare(doc, o, "http://x", h("x-req", "abc"))
	problema(t, err, "header", "X-Req", "invalid integer")
	_, _, err = Prepare(doc, o, "http://x", h())
	problema(t, err, "header", "X-Req", "required and missing")
	for _, in := range []Input{h("X-Req", "1"), h("X-N", "2", "X-Mode", "a", "X-Req", "1")} {
		if _, _, err := Prepare(doc, o, "http://x", in); err != nil {
			t.Errorf("%v: %v", in.Header, err)
		}
	}
}

// Parâmetro cookie não é enviado: informado, recusa em vez de sumir calado.
func TestCookieRecusado(t *testing.T) {
	doc := loadDoc(t, `openapi: 3.0.3
info: {title: x, version: '1'}
paths:
  /x:
    get:
      parameters:
        - {name: sess, in: cookie, schema: {type: string}}
      responses: {'200': {description: ok}}
`)
	o := spec.Operations(doc)[0]
	_, _, err := Prepare(doc, o, "http://x", Input{Params: map[string][]string{"sess": {"v"}}})
	if err == nil || !strings.Contains(err.Error(), `"sess" is a cookie`) || !strings.Contains(err.Error(), `-H "Cookie: sess=..."`) {
		t.Fatalf("esperava recusa: %v", err)
	}
	// SPEC-020: erro com tipo, para a tool trocar o texto; a CLI segue igual.
	var ce *CookieError
	if !errors.As(err, &ce) || ce.Name != "sess" || err.Error() != `parameter "sess" is a cookie and is not sent as a parameter; use -H "Cookie: sess=..."; nothing was sent` {
		t.Errorf("CookieError: %v", err)
	}
	if _, _, err := Prepare(doc, o, "http://x", Input{}); err != nil {
		t.Fatalf("sem o cookie, segue: %v", err)
	}
}

// Lista em query da 3.x sem explode vai num valor só, pelo style
// declarado, e a validação confere os itens (issue #10).
// spaceDelimited e pipeDelimited sem explode declarado valem explode false.
func TestQueryListaPorStyle(t *testing.T) {
	for _, v := range []string{"3.0.3", "3.1.0"} {
		doc := loadDoc(t, `openapi: `+v+`
info: {title: x, version: '1'}
paths:
  /x:
    get:
      parameters:
        - {name: csv, in: query, explode: false, schema: {type: array, maxItems: 2, items: {type: integer}}}
        - {name: sp, in: query, style: spaceDelimited, explode: false, schema: {type: array, items: {type: integer}}}
        - {name: pp, in: query, style: pipeDelimited, schema: {type: array, items: {type: integer}}}
        - {name: ex, in: query, schema: {type: array, items: {type: integer}}}
        - {name: spx, in: query, style: spaceDelimited, explode: true, schema: {type: array, items: {type: integer}}}
      responses: {'200': {description: ok}}
`)
		o := spec.Operations(doc)[0]
		two := []string{"1", "2"}
		req, _, err := Prepare(doc, o, "http://x", Input{Params: map[string][]string{"csv": two, "sp": two, "pp": two, "ex": two, "spx": two}})
		if err != nil {
			t.Fatal(v, err)
		}
		if got := req.URL.RawQuery; got != "csv=1,2&ex=1&ex=2&pp=1%7C2&sp=1%202&spx=1&spx=2" {
			t.Errorf("%s query: %s", v, got)
		}
		for name, vs := range map[string][]string{"csv": {"1", "x"}, "sp": {"y"}, "pp": {"1", "z"}} {
			if _, _, err := Prepare(doc, o, "http://x", Input{Params: map[string][]string{name: vs}}); err == nil {
				t.Errorf("%s %s=%v: esperava recusa do item", v, name, vs)
			}
		}
		if _, _, err := Prepare(doc, o, "http://x", Input{Params: map[string][]string{"csv": {"1", "2", "3"}}}); err == nil {
			t.Errorf("%s csv com 3 itens: esperava recusa (maxItems 2)", v)
		}
	}
}
