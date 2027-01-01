package invoke

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
)

// SPEC-021: formData do Swagger 2.0 com consumes JSON vai como formulário.

const sw2Consumes = "../../testdata/swagger2-consumes.yaml"

// docDe grava a spec num arquivo temporário e a abre como a CLI abre.
func docDe(t *testing.T, body string) *openapi3.T {
	t.Helper()
	p := filepath.Join(t.TempDir(), "spec.yaml")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := spec.Load(p)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// visto é o que o recebido viu na última requisição: Content-Type sem o
// boundary e o corpo, ou as partes do multipart (nome|arquivo|tipo|dados).
func (r *recebido) visto() (int, string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	ct := r.ctype
	if strings.HasPrefix(ct, "multipart/form-data; boundary=") {
		ct = "multipart/form-data"
		var ps []string
		for _, p := range r.partes {
			ps = append(ps, p.name+"|"+p.filename+"|"+p.ctype+"|"+p.data)
		}
		return r.n, ct + "\n" + strings.Join(ps, "\n")
	}
	return r.n, ct + "\n" + string(r.body)
}

// naRede prepara e envia a operação ao recebido; devolve o que chegou, ou
// "!" e o erro, sem requisição.
func naRede(t *testing.T, r *recebido, doc *openapi3.T, id string, in Input) string {
	t.Helper()
	o, err := spec.Find(doc, id)
	if err != nil {
		t.Fatal(err)
	}
	n0, _ := r.visto()
	req, body, err := Prepare(doc, o, r.URL, in)
	if err == nil {
		_, _, _, err = Send(req, body)
	}
	n, got := r.visto()
	if err != nil {
		if n != n0 {
			t.Errorf("%s: %d requisições com erro %v", id, n-n0, err)
		}
		return "!" + err.Error()
	}
	if n != n0+1 {
		t.Errorf("%s: %d requisições", id, n-n0)
	}
	return got
}

func comArquivo(body string) Input {
	in := Input{Files: []File{{Field: "arquivo", Path: "/f/a.txt"}}, Open: &falsos{data: map[string]string{"/f/a.txt": "CONTEUDO"}}}
	if body != "" {
		in.Body = []byte(body)
	}
	return in
}

func soCorpo(body string) Input { return Input{Body: []byte(body)} }

// SPEC-021-12, 13 e 14 (T02): caracterização escrita e verde antes da
// mudança de fixBody; o que chega na rede não muda.
func TestFormDataConsumesCaracterizacao(t *testing.T) {
	r := novoRecebido(t)
	type caso struct {
		id   string
		in   Input
		want string
	}
	check := func(nome string, doc *openapi3.T, cs []caso) {
		t.Helper()
		for _, c := range cs {
			if got := naRede(t, r, doc, c.id, c.in); got != c.want {
				t.Errorf("%s, %s:\n%s\nesperava\n%s", nome, c.id, got, c.want)
			}
		}
	}

	// SPEC-021-12: in: body com consumes op, global, JSON, formulário e misto
	const corpo = `paths:
  /json: {post: {operationId: bJSON, consumes: [application/json], parameters: [{name: b, in: body, schema: {type: object, properties: {a: {type: string}}}}], responses: {200: {description: ok}}}}
  /form: {post: {operationId: bForm, consumes: [application/x-www-form-urlencoded], parameters: [{name: b, in: body, schema: {type: object, properties: {a: {type: string}}}}], responses: {200: {description: ok}}}}
  /misto: {post: {operationId: bMisto, consumes: [application/x-www-form-urlencoded, application/json], parameters: [{name: b, in: body, schema: {type: object, properties: {a: {type: string}}}}], responses: {200: {description: ok}}}}
  /sem: {post: {operationId: bSem, parameters: [{name: b, in: body, schema: {type: object, properties: {a: {type: string}}}}], responses: {200: {description: ok}}}}
  /vazio: {post: {operationId: bVazio, consumes: [], parameters: [{name: b, in: body, schema: {type: object, properties: {a: {type: string}}}}], responses: {200: {description: ok}}}}
`
	const jsonA, formA, mpA = "application/json\n{\"a\":\"x\"}", "application/x-www-form-urlencoded\na=x", "multipart/form-data\na|||x"
	for global, herda := range map[string]string{
		"":                               jsonA,
		"consumes: [application/json]\n": jsonA,
		"consumes: [application/x-www-form-urlencoded]\n":     formA,
		"consumes: [application/json, multipart/form-data]\n": jsonA,
		"consumes: [multipart/form-data]\n":                   mpA,
	} {
		doc := docDe(t, "swagger: \"2.0\"\ninfo: {title: x, version: \"1\"}\nhost: h\n"+global+corpo)
		b := soCorpo(`{"a":"x"}`)
		check("in: body, global "+global, doc, []caso{
			{"bJSON", b, jsonA}, {"bForm", b, formA}, {"bMisto", b, jsonA}, {"bSem", b, herda}, {"bVazio", b, herda},
		})
	}

	// SPEC-021-13: formData com consumes só de formulário, sem consumes e
	// com global só JSON
	form := docDe(t, mustRead(t, form2))
	check("swagger2-form", form, []caso{
		{"semConsumes", soCorpo(`{"nome":"x","pipes":["a","b"],"vazio":""}`), "application/x-www-form-urlencoded\nnome=x&pipes=a%7Cb&vazio="},
		{"soUrlencoded", soCorpo(`{"nome":"x"}`), "application/x-www-form-urlencoded\nnome=x"},
		{"misto", soCorpo(`{"nome":"x"}`), "multipart/form-data\nnome|||x"},
		{"mistoArquivo", soCorpo(`{"nome":"x"}`), "multipart/form-data\nnome|||x"},
		{"mistoArquivo", Input{Body: []byte(`{"nome":"x"}`), Files: []File{{Field: "foto", Path: "/f/a.txt"}}, Open: &falsos{data: map[string]string{"/f/a.txt": "CONTEUDO"}}},
			"multipart/form-data\nnome|||x\nfoto|a.txt|text/plain; charset=utf-8|CONTEUDO"},
	})
	sw := docDe(t, mustRead(t, sw2))
	check("swagger2", sw, []caso{
		{"enviarFormulario", soCorpo(`{"nome":"x"}`), "application/x-www-form-urlencoded\nnome=x"},
		{"enviarFormularioMultipart", soCorpo(`{"nome":"x"}`), "multipart/form-data\nnome|||x"},
		{"uploadAnexo", func() Input { in := comArquivo(`{"titulo":"t"}`); in.Params = params("petId", "1"); return in }(), "multipart/form-data\ntitulo|||t\narquivo|a.txt|text/plain; charset=utf-8|CONTEUDO"},
	})
	const fd = `paths:
  /txt: {post: {operationId: txt, parameters: [{name: nome, in: formData, type: string}], responses: {200: {description: ok}}}}
  /arq: {post: {operationId: arq, parameters: [{name: nome, in: formData, type: string}, {name: arquivo, in: formData, type: file}], responses: {200: {description: ok}}}}
`
	for global, want := range map[string][2]string{
		"consumes: [application/json]\n":                  {"application/x-www-form-urlencoded\nnome=x", "multipart/form-data\nnome|||x"},
		"consumes: [application/x-www-form-urlencoded]\n": {"application/x-www-form-urlencoded\nnome=x", "application/x-www-form-urlencoded\nnome=x"},
		"consumes: [multipart/form-data]\n":               {"multipart/form-data\nnome|||x", "multipart/form-data\nnome|||x"},
	} {
		doc := docDe(t, "swagger: \"2.0\"\ninfo: {title: x, version: \"1\"}\nhost: h\n"+global+fd)
		check("formData, global "+global, doc, []caso{{"txt", soCorpo(`{"nome":"x"}`), want[0]}, {"arq", soCorpo(`{"nome":"x"}`), want[1]}})
	}

	// Decisão 6 do plano (emenda de SPEC-021-13): consumes só urlencoded com
	// valor no campo type: file ia como texto ("arquivo=dados&nome=x", antes
	// desta spec) e passa a ser recusado; sem valor no campo, não muda.
	urlArq := docDe(t, "swagger: \"2.0\"\ninfo: {title: x, version: \"1\"}\nhost: h\npaths:\n  /u: {post: {operationId: urlArq, consumes: [application/x-www-form-urlencoded], parameters: [{name: nome, in: formData, type: string}, {name: arquivo, in: formData, type: file}], responses: {200: {description: ok}}}}\n")
	check("urlencoded com campo de arquivo", urlArq, []caso{{"urlArq", soCorpo(`{"nome":"x"}`), "application/x-www-form-urlencoded\nnome=x"}, {"urlArq", soCorpo(`{"nome":"x","arquivo":"dados"}`), "!arquivo: the file field requires multipart/form-data, which this operation does not accept; nothing was sent"}})

	// SPEC-021-14: 3.0 e 3.1 com JSON e urlencoded, campo binário com valor
	for _, v := range []string{"3.0.3", "3.1.0"} {
		doc := loadDoc(t, `openapi: `+v+`
info: {title: x, version: "1"}
paths:
  /x:
    post:
      operationId: x3
      requestBody:
        content:
          application/x-www-form-urlencoded: {schema: {type: object, properties: {nome: {type: string}, arquivo: {type: string, format: binary}}}}
          application/json: {schema: {type: object, properties: {nome: {type: string}, arquivo: {type: string, format: binary}}}}
      responses: {"200": {description: ok}}
`)
		check(v, doc, []caso{{"x3", soCorpo(`{"nome":"x","arquivo":"dados"}`), "application/json\n{\"nome\":\"x\",\"arquivo\":\"dados\"}"}})
	}
}

// mustRead devolve o texto de uma fixture.
func mustRead(t *testing.T, file string) string {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

const sw2ConsumesGlobal = "../../testdata/swagger2-consumes-global.yaml"

func comGlobal(t *testing.T, global string) *openapi3.T {
	t.Helper()
	return docDe(t, strings.Replace(mustRead(t, sw2ConsumesGlobal), "consumes: GLOBAL", "consumes: "+global, 1))
}

const (
	urlNome = "application/x-www-form-urlencoded\nnome=x"
	mpNome  = "multipart/form-data\nnome|||x"
	mpArq   = "multipart/form-data\nnome|||x\narquivo|a.txt|text/plain; charset=utf-8|CONTEUDO"
)

// SPEC-021-01 a 07, 16, 18 e 19 (T07): o que chega na rede, pela
// operação e pelo global. Nunca JSON.
func TestFormDataConsumesNaRede(t *testing.T) {
	r := novoRecebido(t)
	doc := docDe(t, mustRead(t, sw2Consumes))
	nome := soCorpo(`{"nome":"x"}`)
	cheio := soCorpo(`{"nome":"x","tags":["a","b"],"vazio":""}`)
	const urlCheio = "application/x-www-form-urlencoded\nnome=x&tags=a%7Cb&vazio="
	for _, c := range []struct {
		id   string
		in   Input
		want string
	}{
		{"jsonUrl", cheio, urlCheio}, {"urlJson", cheio, urlCheio}, // 01, 10
		{"semConsumes", cheio, urlCheio}, {"soJson", cheio, urlCheio}, // 05: igual a sem consumes
		{"soXml", nome, urlNome},
		{"jsonMp", nome, mpNome}, {"soMp", nome, mpNome}, // 02: igual a só multipart
		{"jsonMpArq", nome, mpNome}, {"jsonMpArq", comArquivo(`{"nome":"x"}`), mpArq}, // 03
		{"tres", nome, mpNome}, {"tresArq", nome, mpNome}, {"tresArq", comArquivo(`{"nome":"x"}`), mpArq}, // 04
		{"soJsonArq", nome, mpNome}, {"soJsonArq", comArquivo(`{"nome":"x"}`), mpArq}, // 05
		{"soXmlArq", comArquivo(`{"nome":"x"}`), mpArq}, {"semConsumesArq", comArquivo(`{"nome":"x"}`), mpArq},
		{"charset", nome, "application/x-www-form-urlencoded; charset=utf-8\nnome=x"}, // 06
		{"mpCharset", nome, mpNome},                              // 06: boundary, sem o charset declarado
		{"jsonUrlArq", nome, urlNome}, {"urlArq", nome, urlNome}, // 17 sem arquivo
		// null não conta como arquivo: segue para a validação do formulário
		{"jsonUrlArq", soCorpo(`{"nome":"x","arquivo":null}`), "!the request does not match the spec\n  - arquivo (body): Value is not nullable"},
		{"consumesVazio", nome, urlNome},                                                         // 18
		{"curinga", nome, urlNome}, {"jsonCuringa", nome, urlNome}, {"mpCuringa", nome, urlNome}, // 19
		{"curingaArq", comArquivo(`{"nome":"x"}`), mpArq}, {"mpCuringaArq", comArquivo(`{"nome":"x"}`), mpArq},
		{"refUrl", nome, urlNome}, {"itemUrl", nome, urlNome},
		{"corpoMisto", nome, "application/json\n{\"nome\":\"x\"}"}, // 12
		{"corpoUrl", soCorpo(`{"nome":"x","arquivo":"dados"}`), "application/x-www-form-urlencoded\narquivo=dados&nome=x"},
		// 11: validação do formulário, sem requisição
		{"jsonUrl", soCorpo(`{"tags":["a"]}`), "!the request does not match the spec\n  - nome (body): property \"nome\" is missing"},
		{"jsonMp", soCorpo(`{"nome":"x","tags":"a"}`), "!the request does not match the spec\n  - tags (body): value must be an array"},
	} {
		if got := naRede(t, r, doc, c.id, c.in); got != c.want {
			t.Errorf("%s %s:\n%s\nesperava\n%s", c.id, c.in.Body, got, c.want)
		}
	}
	// 10: string vazia segue allowEmptyValue (vazio aceito acima, nome não)
	for _, id := range []string{"jsonUrl", "soJson"} {
		if got := naRede(t, r, doc, id, soCorpo(`{"nome":""}`)); !strings.HasPrefix(got, "!") || !strings.Contains(got, "allowEmptyValue") {
			t.Errorf("%s nome vazio: %s", id, got)
		}
	}

	const semArq = "!this operation does not take a file; nothing was sent"
	for _, c := range []struct {
		global                    string
		txt, arq, arqF, url, json string
	}{
		{"[application/json, application/x-www-form-urlencoded]", urlNome, urlNome, semArq, urlNome, urlNome},                  // 01, 17
		{"[application/x-www-form-urlencoded, application/json]", urlNome, urlNome, semArq, urlNome, urlNome},                  // 01
		{"[application/json, multipart/form-data]", mpNome, mpNome, mpArq, urlNome, mpNome},                                    // 02, 03, 07, 16
		{"[application/json, multipart/form-data, application/x-www-form-urlencoded]", mpNome, mpNome, mpArq, urlNome, mpNome}, // 04
		{"[multipart/form-data]", mpNome, mpNome, mpArq, urlNome, mpNome},                                                      // 16
		{"[application/x-www-form-urlencoded]", urlNome, urlNome, semArq, urlNome, urlNome},                                    // 13, 16
		{"[application/json]", urlNome, mpNome, mpArq, urlNome, urlNome},                                                       // 13
		{`["*/*"]`, urlNome, mpNome, mpArq, urlNome, urlNome},                                                                  // 19
	} {
		g := comGlobal(t, c.global)
		for _, k := range []struct {
			id   string
			in   Input
			want string
		}{
			{"txt", nome, c.txt}, {"arq", nome, c.arq}, {"arq", comArquivo(`{"nome":"x"}`), c.arqF},
			{"opUrl", nome, c.url}, {"opJson", nome, c.json}, {"opCuringa", nome, c.json},
			{"opVazio", nome, urlNome}, {"opVazioArq", nome, mpNome}, {"opVazioArq", comArquivo(`{"nome":"x"}`), mpArq}, // 18
		} {
			if got := naRede(t, r, g, k.id, k.in); got != k.want {
				t.Errorf("global %s, %s:\n%s\nesperava\n%s", c.global, k.id, got, k.want)
			}
		}
	}
}

// SPEC-021-17 (T06): valor no campo de arquivo sem multipart é recusado
// sem requisição; a mensagem não repete o valor.
func TestFormDataArquivoSemMultipart(t *testing.T) {
	r := novoRecebido(t)
	doc := docDe(t, mustRead(t, sw2Consumes))
	const msg = "!arquivo: the file field requires multipart/form-data, which this operation does not accept; nothing was sent"
	for _, id := range []string{"jsonUrlArq", "urlArq"} {
		for _, body := range []string{`{"nome":"x","arquivo":"VALOR-SENTINELA"}`, `{"nome":"x","arquivo":""}`, `{"arquivo":"VALOR-SENTINELA"}`} {
			if got := naRede(t, r, doc, id, soCorpo(body)); got != msg {
				t.Errorf("%s %s: %s", id, body, got)
			}
		}
		// arquivo pela lista de arquivos (call -f campo=@x numa operação sem
		// multipart não chega aqui; a lista é recusada como antes)
		if got := naRede(t, r, doc, id, comArquivo(`{"nome":"x"}`)); !strings.HasPrefix(got, "!") || strings.Contains(got, "CONTEUDO") {
			t.Errorf("%s com Files: %s", id, got)
		}
	}
	for _, global := range []string{
		"[application/json, application/x-www-form-urlencoded]",
		"[application/x-www-form-urlencoded, application/json]",
		"[application/x-www-form-urlencoded]",
	} {
		g := comGlobal(t, global)
		if got := naRede(t, r, g, "arq", soCorpo(`{"nome":"x","arquivo":"VALOR-SENTINELA"}`)); got != msg {
			t.Errorf("global %s: %s", global, got)
		}
	}
	// 14: 3.x com JSON e urlencoded e campo binário vai JSON (caracterização)
	// e só urlencoded com campo binário, sem a marca, vai como antes
	d3 := loadDoc(t, `openapi: 3.0.3
info: {title: x, version: "1"}
paths:
  /x:
    post:
      operationId: x3
      requestBody:
        content:
          application/x-www-form-urlencoded: {schema: {type: object, properties: {nome: {type: string}, arquivo: {type: string, format: binary}}}}
      responses: {"200": {description: ok}}
`)
	if got := naRede(t, r, d3, "x3", soCorpo(`{"nome":"x","arquivo":"dados"}`)); got != "application/x-www-form-urlencoded\narquivo=dados&nome=x" {
		t.Errorf("3.0: %s", got)
	}
}
