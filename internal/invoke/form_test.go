package invoke

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
)

const (
	form31  = "../../testdata/form-31.yaml"
	form2   = "../../testdata/swagger2-form.yaml"
	formSen = "SENHA-SENTINELA \"\\ ç 9f3a" // com aspas, barra, espaço e ç
)

// formDocs são a fixture em 3.1 e a mesma em 3.0.3.
func formDocs(t *testing.T) map[string]*openapi3.T {
	t.Helper()
	raw, err := os.ReadFile(form31)
	if err != nil {
		t.Fatal(err)
	}
	return map[string]*openapi3.T{
		"3.1": loadDoc(t, string(raw)),
		"3.0": loadDoc(t, strings.Replace(string(raw), "openapi: 3.1.0", "openapi: 3.0.3", 1)),
	}
}

// formAlvo grava o corpo e o Content-Type de cada requisição.
type formAlvo struct {
	*httptest.Server
	mu    sync.Mutex
	n     int
	body  string
	ctype string
}

func novoFormAlvo(t *testing.T) *formAlvo {
	t.Helper()
	a := &formAlvo{}
	a.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		a.mu.Lock()
		a.n++
		a.body, a.ctype = string(b), r.Header.Get("Content-Type")
		a.mu.Unlock()
	}))
	t.Cleanup(a.Close)
	return a
}

func (a *formAlvo) last() (int, string, string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.n, a.body, a.ctype
}

// formEnvia prepara e envia; devolve o erro de Prepare ou de Send.
func formEnvia(t *testing.T, doc *openapi3.T, id, base, body string) error {
	t.Helper()
	o, err := spec.Find(doc, id)
	if err != nil {
		t.Fatal(err)
	}
	in := Input{}
	if body != "" {
		in.Body = []byte(body)
	}
	req, sent, err := Prepare(doc, o, base, in)
	if err != nil {
		return err
	}
	_, _, _, err = Send(req, sent)
	return err
}

// SPEC-017-12, 14 a 22, 24 a 33, 55 a 60: o corpo recebido por um httptest,
// em 3.0 e em 3.1 (SPEC-017-23). want30 vazio: igual a want31. "!" no
// começo: recusa sem envio, com o texto depois do "!" no erro.
func TestFormSerializacao(t *testing.T) {
	const (
		s = `"blue"`
		l = `["blue","black","brown"]`
		o = `{"R":100,"G":200,"B":150}`
	)
	a := novoFormAlvo(t)
	for _, c := range []struct {
		body, want31, want30 string
	}{
		// 14 e 57: sem encoding
		{`{"color":` + s + `}`, "color=blue", ""},
		{`{"color":` + l + `}`, "color=blue&color=black&color=brown", ""},
		{`{"color":` + o + `}`, "color=%7B%22R%22%3A100%2C%22G%22%3A200%2C%22B%22%3A150%7D", "R=100&G=200&B=150"},
		{`{"color":{"a":{"b":1},"c":[1,2]}}`, "color=%7B%22a%22%3A%7B%22b%22%3A1%7D%2C%22c%22%3A%5B1%2C2%5D%7D", "!only text, number or boolean"},
		// 15: form explode declarado
		{`{"fe":` + s + `}`, "fe=blue", ""},
		{`{"fe":` + l + `}`, "fe=blue&fe=black&fe=brown", ""},
		{`{"fe":` + o + `}`, "R=100&G=200&B=150", ""},
		// 16: form sem explode
		{`{"fn":` + s + `}`, "fn=blue", ""},
		{`{"fn":` + l + `}`, "fn=blue,black,brown", ""},
		{`{"fn":` + o + `}`, "fn=R,100,G,200,B,150", ""},
		// 17 e 18
		{`{"sd":` + l + `}`, "sd=blue%20black%20brown", ""},
		{`{"sd":` + o + `}`, "sd=R%20100%20G%20200%20B%20150", ""},
		{`{"pd":` + l + `}`, "pd=blue%7Cblack%7Cbrown", ""},
		{`{"pd":` + o + `}`, "pd=R%7C100%7CG%7C200%7CB%7C150", ""},
		// 19 e D2: com explode, como form explodido
		{`{"sde":` + l + `}`, "sde=blue&sde=black&sde=brown", ""},
		{`{"sde":` + s + `}`, "sde=blue", ""},
		{`{"sde":` + o + `}`, "R=100&G=200&B=150", ""},
		{`{"pde":` + l + `}`, "pde=blue&pde=black&pde=brown", ""},
		{`{"pde":` + s + `}`, "pde=blue", ""},
		{`{"pde":` + o + `}`, "R=100&G=200&B=150", ""},
		// 20, 58, 59
		{`{"deep":` + o + `}`, "deep%5BR%5D=100&deep%5BG%5D=200&deep%5BB%5D=150", ""},
		{`{"deep":` + s + `}`, "!deep (body): style deepObject only takes an object; this value is a scalar", ""},
		{`{"deep":` + l + `}`, "!deep (body): style deepObject only takes an object; this value is a list", ""},
		{`{"deep":{"a":{"b":1}}}`, "deep%5Ba%5D%5Bb%5D=1", ""},
		{`{"deep":{"a":{"b":[1]}}}`, `!deep (body): property "a/b": a list is not defined in style deepObject`, ""},
		{`{"deepn":` + o + `}`, "!deepn (body): style deepObject is only defined with explode true", ""},
		// 21: estilo que não vale
		{`{"mx":` + s + `}`, `!mx (body): style "matrix" is not valid for a form-urlencoded field`, ""},
		{`{"lb":` + s + `}`, `!lb (body): style "label" is not valid`, ""},
		{`{"bad":` + s + `}`, `!bad (body): style "inexistente" is not valid`, ""},
		{`{"sp":` + s + `}`, `!sp (body): style "simple" is not valid`, ""},
		// 22: encoding órfão (orfao não é campo)
		{`{"orfao":["a","b"]}`, "orfao=a&orfao=b", ""},
		// 29: contentType JSON; text/plain cai no estilo
		{`{"meta":{"a":1}}`, "meta=%7B%22a%22%3A1%7D", ""},
		{`{"meta":["a"]}`, "meta=%5B%22a%22%5D", ""},
		{`{"meta":"x"}`, "meta=%22x%22", ""},
		{`{"meta":[{"a":null}]}`, "meta=%5B%7B%22a%22%3Anull%7D%5D", ""},
		{`{"extra":{"a":1}}`, "a=1", ""},
		{`{"mj":{"a":1}}`, "mj=%7B%22a%22%3A1%7D", ""},
		{`{"ml":{"a":1}}`, "ml=%7B%22a%22%3A1%7D", ""}, // lista com um JSON vale como JSON
		// 12: inteiro acima de 2^53 em campo, item e propriedade
		{`{"color":9007199254740993}`, "color=9007199254740993", ""},
		{`{"color":[9007199254740993]}`, "color=9007199254740993", ""},
		{`{"fe":{"x":9007199254740993}}`, "x=9007199254740993", ""},
		// 24: vários campos por nome; propriedades na ordem informada
		{`{"name":"x","fe":{"z":1,"a":2},"color":"y"}`, "color=y&z=1&a=2&name=x", ""},
		// 25: colisão
		{`{"fe":{"name":"a"},"name":"b"}`, `!the name "name" is also sent by field`, ""},
		{`{"fe":{"q":1},"extra":{"q":2}}`, `!the name "q" is also sent by field "extra"`, ""},
		// 26 e 27: vazios e null
		{`{"color":""}`, "color=", ""},
		{`{"color":"","fe":[],"fn":{}}`, "color=", ""},
		{`{"color":null,"name":"x"}`, "name=x", "!not nullable"}, // 3.0: {} não aceita null
		{`{"color":[null]}`, `!color (body): item "1" is null; null cannot be sent`, ""},
		{`{"fe":{"a":null}}`, `!fe (body): property "a" is null; null cannot be sent`, ""},
		// 28
		{`{"color":[{"a":1}]}`, "!color (body)", ""},
		{`{"color":[[1]]}`, "!color (body)", ""},
		{`{"fe":{"a":{"b":1}}}`, `!fe (body): property "a": only text, number or boolean`, ""},
		{`{"fn":{"a":[1]}}`, `!fn (body): property "a"`, ""},
		// 30 a 33, 55, 56, 60: codificação
		{`{"color":"a b+c&d=e%f#g?h"}`, "color=a+b%2Bc%26d%3De%25f%23g%3Fh", ""},
		{`{"fn":["a,b","c"]}`, "fn=a%2Cb,c", ""},
		{`{"pd":["a|b","c"]}`, "pd=a%7Cb%7Cc", ""},
		{`{"deep":{"a]b":1}}`, "deep%5Ba%5Db%5D=1", ""},
		{`{"color":"ç"}`, "color=%C3%A7", ""},
		{`{"deep":{"ç":1}}`, "deep%5B%C3%A7%5D=1", ""},
		{`{"ç":"x"}`, "%C3%A7=x", ""},
		{`{"ar":"a:b/c?d@f!g$h'i(j)k*l,m;n=o"}`, "ar=a:b/c?d@f!g$h'i(j)k*l,m;n=o", ""},
		{`{"ar":"a&b#c+d[e]"}`, "ar=a%26b%23c%2Bd%5Be%5D", ""},
		{`{"ar":"50%25 e 100%"}`, "ar=50%25+e+100%25", ""},
		{`{"ar":"ç"}`, "ar=%C3%A7", ""},
		{`{"ar":{"a:b":"c:d"}}`, "a%3Ab=c:d", ""},
		{`{"arn":["a,b","c"]}`, "arn=a%2Cb,c", ""},
	} {
		for ver, doc := range formDocs(t) {
			want := c.want31
			if ver == "3.0" && c.want30 != "" {
				want = c.want30
			}
			n0, _, _ := a.last()
			err := formEnvia(t, doc, "cores", a.URL, c.body)
			n, got, ctype := a.last()
			if strings.HasPrefix(want, "!") {
				var ve *ValidationError
				if !errors.As(err, &ve) || !strings.Contains(err.Error(), want[1:]) || n != n0 {
					t.Errorf("%s %s: esperava recusa %q, veio %v (envios %d)", ver, c.body, want[1:], err, n-n0)
				}
				continue
			}
			if err != nil || got != want || ctype != "application/x-www-form-urlencoded" || n != n0+1 {
				t.Errorf("%s %s: %q (%s, %v), quer %q", ver, c.body, got, ctype, err, want)
			}
		}
	}
}

// SPEC-017-24: a mesma entrada dá sempre o mesmo corpo.
func TestFormOrdemEstavel(t *testing.T) {
	doc := formDocs(t)["3.0"]
	o, _ := spec.Find(doc, "cores")
	var first string
	for i := 0; i < 20; i++ {
		_, sent, err := Prepare(doc, o, "http://x", Input{Body: []byte(`{"name":"x","fe":{"z":1,"a":2,"m":3},"color":["c","a","b"],"deep":{"y":1,"b":2}}`)})
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = string(sent)
		} else if string(sent) != first {
			t.Fatalf("ordem mudou: %q e %q", first, sent)
		}
	}
	if first != "color=c&color=a&color=b&deep%5By%5D=1&deep%5Bb%5D=2&z=1&a=2&m=3&name=x" {
		t.Errorf("ordem: %q", first)
	}
}

// SPEC-017-01, 02, 07, 13, 26, 38, 41, 42: formato, entrada e recusas.
func TestFormEntradaEFormato(t *testing.T) {
	a := novoFormAlvo(t)
	doc := formDocs(t)["3.1"]
	n0, _, _ := a.last()
	for _, c := range []struct{ id, body, want string }{
		{"cores", `a=1&b=2`, "pass the fields as a JSON object"},
		{"cores", `[1]`, "pass the fields as a JSON object"},
		{"cores", `"x"`, "pass the fields as a JSON object"},
		{"texto", `{"a":"x"}`, "application/x-www-form-urlencoded and its schema is not an object (string); nothing was sent"},
		{"texto", ``, "its schema is not an object (string)"},
		{"getToken", `{"password":"x"}`, "missing property"}, // obrigatório ausente
		{"getToken", `{"username":[]}`, "missing property"},  // lista vazia: não informado
		{"getToken", ``, "required"},
		{"cores", `{"color":{"a":1,"a":2}}`, `property "a" is repeated`},
	} {
		err := formEnvia(t, doc, c.id, a.URL, c.body)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s %s: %v", c.id, c.body, err)
		}
	}
	o, _ := spec.Find(doc, "cores")
	if _, _, err := Prepare(doc, o, a.URL, Input{Body: []byte(`{"color":"x"}`), Header: http.Header{"Content-Type": {"application/json"}}}); err == nil || !strings.Contains(err.Error(), "-H Content-Type does not apply") {
		t.Errorf("-H Content-Type: %v", err)
	}
	if n, _, _ := a.last(); n != n0 {
		t.Errorf("recusas enviaram %d", n-n0)
	}
	for _, c := range []struct{ id, body, want, ctype string }{
		{"getToken", `{"username":"u","username":"v"}`, "username=v", "application/x-www-form-urlencoded; charset=utf-8"}, // nome repetido: vale o último
		{"semSchema", `{"x":[1,2],"y":"z"}`, "x=1&x=2&y=z", "application/x-www-form-urlencoded"},
		{"xml", `{"a":"b"}`, "a=b", "application/x-www-form-urlencoded"},
		{"mistoJSON", `{"a":"b"}`, `{"a":"b"}`, "application/json"},
	} {
		err := formEnvia(t, doc, c.id, a.URL, c.body)
		if _, got, ctype := a.last(); err != nil || got != c.want || ctype != c.ctype {
			t.Errorf("%s: %q %q %v", c.id, got, ctype, err)
		}
	}
	// Só campos vazios ou nulos: vai sem corpo nem Content-Type.
	if err := formEnvia(t, doc, "cores", a.URL, `{"color":null,"fe":[]}`); err != nil {
		t.Fatal(err)
	}
	if _, got, ctype := a.last(); got != "" || ctype != "" {
		t.Errorf("sem campos: %q %q", got, ctype)
	}
}

// SPEC-017-10, 11, 27: a mesma lista de problemas do corpo JSON da operação
// gêmea; validação não reescreve o valor.
func TestFormValidacaoComoJSON(t *testing.T) {
	for ver, doc := range formDocs(t) {
		form, _ := spec.Find(doc, "validar")
		js, _ := spec.Find(doc, "validarJSON")
		for _, body := range []string{
			`{"n":"x"}`, `{"n":1,"cor":"roxo"}`, `{"n":1,"nome":"abcd"}`, `{"n":1,"mail":"x","nome":"abcde"}`,
			`{}`, `{"qtd":7}`, `{"n":1.5}`, `{"n":1,"tags":[1]}`, `{"n":null}`,
		} {
			_, _, ef := Prepare(doc, form, "http://x", Input{Body: []byte(body)})
			_, _, ej := Prepare(doc, js, "http://x", Input{Body: []byte(body)})
			if ef == nil || ej == nil || ef.Error() != ej.Error() { // todos inválidos nas duas
				t.Errorf("%s %s: urlencoded %v; JSON %v", ver, body, ef, ej)
			}
		}
		_, sent, err := Prepare(doc, form, "http://x", Input{Body: []byte(`{"n":1,"qtd":"007"}`)})
		if err != nil || string(sent) != "n=1&qtd=007" {
			t.Errorf("%s 007: %q %v", ver, sent, err)
		}
	}
}

// SPEC-017-46: o valor de campo de senha não aparece em erro nem aviso,
// cru ou escapado em JSON; no corpo enviado, vai inteiro; o mostrado, ***.
func TestFormSenhaNaoVaza(t *testing.T) {
	a := novoFormAlvo(t)
	esc, _ := json.Marshal(formSen)
	sen := string(esc)
	semSenha := func(what, s string) {
		t.Helper()
		for _, v := range []string{"SENTINELA", "9f3a", "1234567"} { // qualquer pedaço, em qualquer forma
			if strings.Contains(s, v) {
				t.Errorf("%s: senha em %q", what, s)
			}
		}
	}
	for ver, doc := range formDocs(t) {
		tok, _ := spec.Find(doc, "getToken")
		login, _ := spec.Find(doc, "login")
		for _, c := range []struct {
			o    spec.Operation
			body string
		}{
			{tok, `{"username":"u","client_secret":"` + strings.Repeat("A", 70) + sen[1:len(sen)-1] + `"}`}, // maxLength
			{tok, `{"username":"u","Password":` + sen + `}`},                                                // enum
			{tok, `{"username":"u","password":1234567}`},                                                    // tipo, senha numérica
			{tok, `{"username":"u","password":` + sen + `,"hint":` + sen + `}`},                             // pattern de outro campo com o mesmo valor
			{tok, `{"username":"u","password":` + sen + `,"scope":` + sen + `}`},                            // enum de outro campo
			{tok, `{"username":"u","creds":{"password":1234567}}`},                                          // propriedade explodida (D4)
			{login, `{"user":"u","pin":` + sen + `}`},                                                       // pattern, format password
		} {
			_, _, err := Prepare(doc, c.o, a.URL, Input{Body: []byte(c.body)})
			var ve *ValidationError
			if !errors.As(err, &ve) {
				t.Errorf("%s %s: esperava recusa, veio %v", ver, c.body, err)
				continue
			}
			semSenha(ver+" erro", err.Error())
			for _, pr := range ve.Problems {
				if (pr.Name == "client_secret" || pr.Name == "Password" || pr.Name == "pin") && !strings.HasPrefix(pr.Reason, "the value does not match the schema (password field, value hidden): string") {
					t.Errorf("%s %s: motivo do campo de senha %q", ver, pr.Name, pr.Reason)
				}
			}
			for _, w := range ve.Warnings {
				semSenha(ver+" aviso", w)
			}
		}
		req, sent, err := Prepare(doc, tok, a.URL, Input{Body: []byte(`{"username":"u","client_secret":` + sen + `,"creds":{"password":"x y","user":"k"}}`)})
		if err != nil {
			t.Fatal(err)
		}
		shown, ok := Shown(req)
		if !ok || string(shown) != "client_secret=***&password=***&user=k&username=u" {
			t.Errorf("%s mostrado: %q", ver, shown)
		}
		if _, _, _, err := Send(req, sent); err != nil {
			t.Fatal(err)
		}
		if _, got, _ := a.last(); got != "client_secret=SENHA-SENTINELA+%22%5C+%C3%A7+9f3a&password=x+y&user=k&username=u" {
			t.Errorf("%s enviado: %q", ver, got)
		}
	}
	// Erro de forma (colisão) não leva o valor.
	_, _, err := Prepare(formDocs(t)["3.0"], mustFind(t, formDocs(t)["3.0"], "getToken"), a.URL,
		Input{Body: []byte(`{"username":"u","password":` + sen + `,"creds":{"password":` + sen + `}}`)})
	if err == nil {
		t.Fatal("colisão aceita")
	}
	semSenha("colisão", err.Error())
}

// SPEC-017-47: a tool (NoSecrets) recusa campo de senha, também pelo nome
// sem caixa e na propriedade de objeto explodido (D4), sem eco e sem envio.
func TestFormNoSecrets(t *testing.T) {
	a := novoFormAlvo(t)
	doc := formDocs(t)["3.1"]
	tok, _ := spec.Find(doc, "getToken")
	for _, body := range []string{
		`{"username":"u","password":"` + formSen[:10] + `"}`,
		`{"username":"u","PASSWORD":"` + formSen[:10] + `"}`,
		`{"username":"u","client_secret":"` + formSen[:10] + `"}`,
		`{"username":"u","creds":{"password":"` + formSen[:10] + `"}}`,
	} {
		_, _, err := Prepare(doc, tok, a.URL, Input{Body: []byte(body), NoSecrets: true})
		if err == nil || !strings.Contains(err.Error(), "password fields are not tool inputs") || strings.Contains(err.Error(), formSen[:10]) {
			t.Errorf("%s: %v", body, err)
		}
	}
	if n, _, _ := a.last(); n != 0 {
		t.Error("enviou")
	}
	if _, _, err := Prepare(doc, tok, a.URL, Input{Body: []byte(`{"username":"u","passwd":"x"}`), NoSecrets: true}); err != nil {
		t.Errorf("passwd é campo comum: %v", err)
	}
}

// SPEC-017-43: redirect 307 na mesma origem reenvia o corpo urlencoded
// (GetBody), não o JSON da validação.
func TestFormRedirect307(t *testing.T) {
	var mu sync.Mutex
	var got []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		got = append(got, r.URL.Path+" "+r.Header.Get("Content-Type")+" "+string(b))
		mu.Unlock()
		if r.URL.Path == "/cores" {
			http.Redirect(w, r, "/outro", http.StatusTemporaryRedirect)
		}
	}))
	defer s.Close()
	if err := formEnvia(t, formDocs(t)["3.1"], "cores", s.URL, `{"color":"a b"}`); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 2 || got[1] != "/outro application/x-www-form-urlencoded color=a+b" {
		t.Errorf("redirect: %q", got)
	}
}

// SPEC-017-34 a 36, 61: Swagger 2.0, consumes ausente e só urlencoded,
// collectionFormat, allowEmptyValue e validação dos campos.
func TestFormSwagger2(t *testing.T) {
	a := novoFormAlvo(t)
	doc, err := spec.Load(form2)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ id, body, want string }{
		{"semConsumes", `{"nome":"x","csv":["a","b"],"ssv":["a","b"],"tsv":["a","b"],"pipes":["a","b"],"multi":["a","b"],"explicito":["a","b"]}`,
			"csv=a,b&explicito=a,b&multi=a&multi=b&nome=x&pipes=a%7Cb&ssv=a%20b&tsv=a%09b"},
		{"semConsumes", `{"nome":"x","vazio":""}`, "nome=x&vazio="},
		{"semConsumes", `{"nome":"x y"}`, "nome=x+y"}, // default de cor não é preenchido
		{"soUrlencoded", `{"nome":"x"}`, "nome=x"},
	} {
		err := formEnvia(t, doc, c.id, a.URL, c.body)
		if _, got, ctype := a.last(); err != nil || got != c.want || ctype != "application/x-www-form-urlencoded" {
			t.Errorf("%s %s: %q %q %v", c.id, c.body, got, ctype, err)
		}
	}
	n0, _, _ := a.last()
	for _, c := range []struct{ body, want string }{
		{`{"nome":""}`, "nome (body): empty value is not allowed (allowEmptyValue is not true)"},
		{`{"nome":"x","qtd":0}`, "qtd (body)"},
		{`{"nome":"x","qtd":"1"}`, "qtd (body)"},
		{`{"nome":"x","cor":"roxo"}`, "cor (body)"},
		{`{"qtd":1}`, "nome"},
		{`{"nome":"x","csv":[{"a":1}]}`, "csv/0 (body)"},
	} {
		if err := formEnvia(t, doc, "semConsumes", a.URL, c.body); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", c.body, err)
		}
	}
	if n, _, _ := a.last(); n != n0 {
		t.Error("recusa enviou")
	}
}

// Corpo em allOf: o encoding e o campo de senha valem também para campos
// que só existem numa parte (SPEC-017-21, 46, 47); null em campo
// obrigatório que aceita null não vai (SPEC-017-27).
func TestFormAllOfENulo(t *testing.T) {
	doc := loadDoc(t, `openapi: 3.1.0
info: {title: x, version: '1'}
paths:
  /a:
    post:
      requestBody:
        content:
          application/x-www-form-urlencoded:
            schema:
              allOf:
                - {type: object, properties: {pd: {type: array, items: {type: string}}, mx: {type: string}}}
                - {type: object, required: [n], properties: {pin: {type: string, format: password}, n: {type: [string, "null"]}}}
            encoding:
              pd: {style: pipeDelimited}
              mx: {style: matrix}
      responses: {'200': {description: ok}}
`)
	o := mustFind(t, doc, "POST /a")
	req, sent, err := Prepare(doc, o, "http://x", Input{Body: []byte(`{"pd":["a","b"],"pin":"9f3a","n":null}`)})
	if err != nil || string(sent) != "pd=a%7Cb&pin=9f3a" {
		t.Fatalf("allOf: %q %v", sent, err)
	}
	if shown, _ := Shown(req); string(shown) != "pd=a%7Cb&pin=***" {
		t.Errorf("mostrado: %q", shown)
	}
	if _, _, err := Prepare(doc, o, "http://x", Input{Body: []byte(`{"mx":"a","n":"x"}`)}); err == nil || !strings.Contains(err.Error(), `style "matrix" is not valid`) {
		t.Errorf("matrix em allOf: %v", err)
	}
	if _, _, err := Prepare(doc, o, "http://x", Input{Body: []byte(`{"pin":"9f3a","n":"x"}`), NoSecrets: true}); err == nil || !strings.Contains(err.Error(), "body/pin: password fields are not tool inputs") {
		t.Errorf("tool com pin em allOf: %v", err)
	}
}

// SPEC-017-37 e 39: multipart e urlencoded com arquivo indicado segue
// multipart, em 3.1 e no 2.0.
func TestFormMultipartComArquivo(t *testing.T) {
	s := novoRecebido(t)
	doc2, err := spec.Load(form2)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		doc       *openapi3.T
		id, field string
	}{
		{formDocs(t)["3.1"], "mistoMultipart", "f"},
		{doc2, "mistoArquivo", "foto"},
	} {
		o := mustFind(t, c.doc, c.id)
		req, sent, err := Prepare(c.doc, o, s.URL, Input{Files: []File{{c.field, "x.png"}}, Open: &falsos{data: map[string]string{"x.png": "P"}}})
		if err != nil {
			t.Fatalf("%s: %v", c.id, err)
		}
		if _, _, _, err := Send(req, sent); err != nil || !strings.HasPrefix(s.ctype, "multipart/form-data") || len(s.partes) != 1 || s.partes[0].name != c.field {
			t.Errorf("%s: %v %q %+v", c.id, err, s.ctype, s.partes)
		}
	}
}

// Retrabalho 1: -H Content-Type só é recusado com corpo informado; GET com
// corpo urlencoded opcional envia o corpo informado e, sem ele, vai sem corpo
// e com o header da pessoa (como antes da SPEC-017).
func TestFormGetEHeader(t *testing.T) {
	a := novoFormAlvo(t)
	doc := formDocs(t)["3.1"]
	o := mustFind(t, doc, "busca")
	req, sent, err := Prepare(doc, o, a.URL, Input{Header: http.Header{"Content-Type": {"text/plain"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := Send(req, sent); err != nil {
		t.Fatal(err)
	}
	if _, got, ctype := a.last(); got != "" || ctype != "text/plain" {
		t.Errorf("GET sem corpo: %q %q", got, ctype)
	}
	if err := formEnvia(t, doc, "busca", a.URL, `{"q":"a b"}`); err != nil {
		t.Fatal(err)
	}
	if _, got, ctype := a.last(); got != "q=a+b" || ctype != "application/x-www-form-urlencoded" {
		t.Errorf("GET com corpo: %q %q", got, ctype)
	}
	if _, _, err := Prepare(doc, o, a.URL, Input{Body: []byte(`{"q":"x"}`), Header: http.Header{"Content-Type": {"text/plain"}}}); err == nil || !strings.Contains(err.Error(), "-H Content-Type does not apply") {
		t.Errorf("com corpo e -H: %v", err)
	}
}

// Retrabalho 1: senha curta não estraga o motivo fixo do campo de senha
// (o scrub não passa por ele) nem indica o valor.
func TestFormSenhaCurta(t *testing.T) {
	doc := formDocs(t)["3.1"]
	_, _, err := Prepare(doc, mustFind(t, doc, "login"), "http://x", Input{Body: []byte(`{"user":"u","pin":"a"}`)})
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatal(err)
	}
	pin := false
	for _, pr := range ve.Problems {
		if pr.Name == "pin" {
			pin = true
			if strings.Contains(pr.Reason, "***") || !strings.HasPrefix(pr.Reason, "the value does not match the schema (password field, value hidden): string") {
				t.Errorf("motivo: %q", pr.Reason)
			}
		}
	}
	if !pin {
		t.Errorf("sem problema em pin: %v", ve.Problems)
	}
}

// spec.FormExploded (catálogo e tool) e o mode da serialização escolhem o
// mesmo para objeto, em 3.0 e 3.1.
func TestFormExplodedIgualAoMode(t *testing.T) {
	for ver, doc := range formDocs(t) {
		for _, id := range []string{"cores", "getToken"} {
			o := mustFind(t, doc, id)
			mt := o.Op.RequestBody.Value.Content
			for _, m := range mt {
				p := &formPlan{v31: doc.IsOpenAPI31OrLater(), enc: m.Encoding, schema: m.Schema}
				for k := range m.Schema.Value.Properties {
					md := p.mode(k, KindObject)
					want := !md.json && md.style == openapi3.SerializationForm && md.explode
					if got := spec.FormExploded(doc, p.encOf(k)); got != want {
						t.Errorf("%s %s.%s: FormExploded %v, mode %v", ver, id, k, got, want)
					}
				}
			}
		}
	}
}
