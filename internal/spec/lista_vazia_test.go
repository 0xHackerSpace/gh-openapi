package spec

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi2"
	"github.com/getkin/kin-openapi/openapi3"
)

// SPEC-024: consumes: [] e produces: [] na operação do Swagger 2.0 limpam o
// global.

const sw2ListaVaziaSplit = "../../testdata/swagger2-lista-vazia-split/api.yaml"

// SPEC-024-16 (T01): produces: [] e consumes: [] (in: body) chegam como
// lista vazia, não nil, em YAML e em JSON; a chave ausente chega nil.
func TestListaVaziaLida(t *testing.T) {
	for name, raw := range map[string]string{
		"yaml": "swagger: \"2.0\"\ninfo: {title: x, version: \"1\"}\npaths:\n  /a: {post: {consumes: [], produces: [], parameters: [{name: b, in: body, schema: {type: object}}], responses: {200: {description: ok}}}}\n  /b: {post: {parameters: [{name: b, in: body, schema: {type: object}}], responses: {200: {description: ok}}}}\n",
		"json": `{"swagger":"2.0","info":{"title":"x","version":"1"},"paths":{"/a":{"post":{"consumes":[],"produces":[],"parameters":[{"name":"b","in":"body","schema":{"type":"object"}}],"responses":{"200":{"description":"ok"}}}},"/b":{"post":{"parameters":[{"name":"b","in":"body","schema":{"type":"object"}}],"responses":{"200":{"description":"ok"}}}}}}`,
	} {
		var d openapi2.T
		if err := openapi2.UnmarshalFromData([]byte(raw), &d); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		a, b := d.Paths["/a"].Post, d.Paths["/b"].Post
		if a.Consumes == nil || len(a.Consumes) != 0 || a.Produces == nil || len(a.Produces) != 0 {
			t.Errorf("%s: lista vazia lida como %#v %#v", name, a.Consumes, a.Produces)
		}
		if b.Consumes != nil || b.Produces != nil {
			t.Errorf("%s: chave ausente lida como %#v %#v", name, b.Consumes, b.Produces)
		}
	}
}

// SPEC-024-16 (T01, T06, T09): na spec com $ref externo o instantâneo é
// regravado e mantém consumes: [] e produces: []; reaberto sem os arquivos,
// o resultado é o da spec aberta direto.
func TestListaVaziaInstantaneo(t *testing.T) {
	dir := copiar(t, filepath.Dir(sw2ListaVaziaSplit))
	doc, snap := mustRead(t, filepath.Join(dir, "api.yaml"))
	if strings.Contains(string(snap), "defs.yaml") {
		t.Fatalf("instantâneo não juntou as referências")
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	var d2 openapi2.T
	if err := openapi2.UnmarshalFromData(snap, &d2); err != nil {
		t.Fatal(err)
	}
	if c := d2.Paths["/corpo"].Post.Consumes; c == nil || len(c) != 0 {
		t.Errorf("instantâneo: consumes %#v", c)
	}
	if !strings.Contains(string(snap), "Lista_2") {
		t.Errorf("instantâneo sem a resposta externa juntada como Lista_2")
	}
	for _, p := range []string{"/itens", "/itens-ref", "/itens-apelido", "/pagina", "/pagina-ref"} {
		if c := d2.Paths[p].Get.Produces; c == nil || len(c) != 0 {
			t.Errorf("instantâneo %s: produces %#v", p, c)
		}
	}
	if c := d2.Paths["/itens-herda"].Get.Produces; c != nil {
		t.Errorf("instantâneo: produces ausente virou %#v", c)
	}
	if _, has := d2.Paths["/itens"].Get.Extensions["produces"]; has {
		t.Errorf("instantâneo: produces ficou nas extensões")
	}
	re, err := LoadSnapshot(snap)
	if err != nil {
		t.Fatal(err)
	}
	for nome, d := range map[string]*openapi3.T{"lido": doc, "reaberto": re} {
		for id, want := range map[string]string{
			"corpoVazio": "application/json", "corpoHerda": "application/xml",
		} {
			if got := conteudo(t, d, id); got != want {
				t.Errorf("%s, %s: %s, esperava %s", nome, id, got, want)
			}
		}
		for id, want := range map[string]string{
			"itensVazio": "application/json", "itensRefVazio": "application/json", "itensHerda": "application/xml",
			"itensApelidoVazio": "application/json", "itensApelidoHerda": "application/xml",
			"paginaVazio": "application/json", "paginaRefVazio": "application/json",
		} {
			if got := resposta(t, d, id); got != want {
				t.Errorf("%s, %s: resposta %s, esperava %s", nome, id, got, want)
			}
		}
		for id, want := range map[string]bool{"paginaVazio": true, "paginaRefVazio": true, "itensVazio": false} {
			if _, ok := Pageable(mustFind(t, d, id)); ok != want {
				t.Errorf("%s, %s: Pageable %v", nome, id, ok)
			}
		}
	}
}

// mesmoSchema: os dois schemas são o mesmo (mesmo ref e mesmo conteúdo).
func mesmoSchema(a, b *openapi3.SchemaRef) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Ref == b.Ref && reflect.DeepEqual(a.Value, b.Value)
}

// resposta são os media types da resposta 200 da operação.
func resposta(t *testing.T, doc *openapi3.T, id string) string {
	t.Helper()
	r := mustFind(t, doc, id).Op.Responses.Status(200)
	if r == nil || r.Value == nil {
		t.Fatalf("%s: sem resposta 200", id)
	}
	return strings.Join(sortedKeys(r.Value.Content), ",")
}

const sw2ListaVaziaGlobal = "../../testdata/swagger2-lista-vazia-global.yaml"

// comListas abre a fixture de lista vazia com as linhas do consumes e do
// produces globais trocadas por c e p ("" tira a linha).
func comListas(t *testing.T, c, p string) *openapi3.T {
	t.Helper()
	raw, err := os.ReadFile(sw2ListaVaziaGlobal)
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Replace(string(raw), "consumes: GLOBALC\n", c+"\n", 1)
	doc, err := Load(writeSpec(t, strings.Replace(s, "produces: GLOBALP\n", p+"\n", 1)))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// SPEC-024-03, 05, 10, 11, 17 e 18 (T02): o que não muda. Verde antes e
// depois da mudança.
func TestListaVaziaBase(t *testing.T) {
	const js, xml, oct = "application/json", "application/xml", "application/octet-stream"
	for _, c := range []struct {
		c, p       string
		corpo      map[string]string // id -> media types do corpo
		resp       map[string]string // id -> media types da resposta 200
		paginaveis map[string]bool
	}{
		// sem nenhum: a base de 03 é JSON
		{"", "", map[string]string{"binSem": js, "fileSem": js, "corpoSem": js, "corpoJson": js},
			map[string]string{"itensSem": js, "itensHerda": js + ",text/plain"}, map[string]bool{"nextSem": true}},
		// 05: com itens e sem a chave
		{"consumes: [application/xml]", "", map[string]string{"corpoSem": xml, "corpoRefHerda": xml, "corpoJson": js}, nil, nil},
		{"consumes: [application/octet-stream]", "", map[string]string{"binSem": oct, "fileSem": oct}, nil, nil},
		// 10 e 11
		{"", "produces: [application/json]", nil,
			map[string]string{"itensVazio": js + ",text/plain", "itensRefVazio": js + ",text/plain", "itensSem": js, "itensXml": xml, "itensHerda": js + ",text/plain"},
			map[string]bool{"nextVazio": true, "nextRefVazio": true, "linkVazio": true, "linkRefVazio": true, "nextSem": true}},
		{"", "produces: [application/xml]", nil,
			map[string]string{"itensSem": xml, "itensXml": xml, "itensHerda": xml + ",text/plain"}, map[string]bool{"nextSem": false}},
		// 17: lista vazia no topo vale como ausente
		{"consumes: []", "produces: []", map[string]string{"corpoSem": js, "binSem": js},
			map[string]string{"itensSem": js, "itensHerda": js + ",text/plain"}, map[string]bool{"nextSem": true}},
	} {
		doc := comListas(t, c.c, c.p)
		for id, want := range c.corpo {
			if got := conteudo(t, doc, id); got != want {
				t.Errorf("%q %q, %s: corpo %s, esperava %s", c.c, c.p, id, got, want)
			}
		}
		for id, want := range c.resp {
			if got := resposta(t, doc, id); got != want {
				t.Errorf("%q %q, %s: resposta %s, esperava %s", c.c, c.p, id, got, want)
			}
		}
		for id, want := range c.paginaveis {
			if _, ok := Pageable(mustFind(t, doc, id)); ok != want {
				t.Errorf("%q %q, %s: Pageable %v", c.c, c.p, id, ok)
			}
		}
	}
	// 11: produces da operação com itens, em testdata/swagger2.yaml
	doc, _ := mustRead(t, sw2YAML)
	if got := resposta(t, doc, "relatorio"); got != "text/csv" {
		t.Errorf("relatorio: %s", got)
	}
	// 18: 3.0 e 3.1 não passam pela regra do 2.0
	for _, v := range []string{"3.0.3", "3.1.0"} {
		doc, err := Load(writeSpec(t, "openapi: "+v+`
info: {title: x, version: "1"}
paths:
  /itens:
    get:
      operationId: itens
      responses:
        "200":
          description: ok
          headers: {Link: {schema: {type: string}}}
          content: {application/xml: {schema: {type: array, items: {type: string}}}}
    post:
      operationId: criar
      requestBody: {content: {application/xml: {schema: {type: object}}}}
      responses: {"200": {description: ok}}
`))
		if err != nil {
			t.Fatal(err)
		}
		if got := resposta(t, doc, "itens"); got != xml {
			t.Errorf("%s: resposta %s", v, got)
		}
		if _, ok := Pageable(mustFind(t, doc, "itens")); ok {
			t.Errorf("%s: paginável", v)
		}
		if got := conteudo(t, doc, "criar"); got != xml {
			t.Errorf("%s: corpo %s", v, got)
		}
	}
}

// SPEC-024-01 a 04 e 06 (T04): in: body com consumes: [] (inline, por
// #/parameters e no path item) vira application/json em todo global; a
// operação irmã do mesmo #/parameters segue o global; formData igual.
func TestListaVaziaCorpo(t *testing.T) {
	for g, herda := range map[string]string{
		"consumes: [application/xml]":                   "application/xml",
		"consumes: [application/json; charset=utf-8]":   "application/json; charset=utf-8",
		"consumes: [application/xml, application/json]": "application/json,application/xml",
		`consumes: ["*/*"]`:                             "*/*",
		"consumes: [application/octet-stream]":          "application/octet-stream",
	} {
		doc := comListas(t, g, "")
		for _, id := range []string{"corpoVazio", "corpoRefVazio", "corpoItemVazio", "binVazio", "fileVazio"} {
			if got := conteudo(t, doc, id); got != "application/json" {
				t.Errorf("%s, %s: %s", g, id, got)
			}
		}
		if got := conteudo(t, doc, "corpoRefHerda"); got != herda {
			t.Errorf("%s, corpoRefHerda: %s, esperava %s", g, got, herda)
		}
		if got := conteudo(t, doc, "formVazio"); got != "application/x-www-form-urlencoded" {
			t.Errorf("%s, formVazio: %s", g, got)
		}
	}
}

// SPEC-024-07 a 09 (T05): produces: [] trata a resposta como JSON, inline e
// por #/responses, em todo global; a cópia da resposta de #/responses é
// igual à mesma resposta inline; o componente e o GET que herda ficam com
// o global.
func TestListaVaziaResposta(t *testing.T) {
	const js = "application/json"
	for _, g := range []string{"produces: [application/xml]", "produces: [text/plain]", `produces: ["*/*"]`, "produces: [application/json]", ""} {
		doc := comListas(t, "", g)
		for id, want := range map[string]string{
			"itensVazio": js + ",text/plain", "itensRefVazio": js + ",text/plain", "itensApelidoVazio": js + ",text/plain",
			"nextVazio": js, "nextRefVazio": js, "nextApelidoVazio": js, "linkVazio": js, "linkRefVazio": js,
		} {
			if got := resposta(t, doc, id); got != want {
				t.Errorf("%q, %s: %s, esperava %s", g, id, got, want)
			}
		}
		for _, id := range []string{"nextVazio", "nextRefVazio", "nextApelidoVazio", "linkVazio", "linkRefVazio"} {
			if _, ok := Pageable(mustFind(t, doc, id)); !ok {
				t.Errorf("%q, %s: não paginável", g, id)
			}
		}
		// a cópia é a resposta inline: mesmos tipos, schema e exemplo
		in := mustFind(t, doc, "itensVazio").Op.Responses.Status(200)
		for _, id := range []string{"itensRefVazio", "itensApelidoVazio"} {
			ref := mustFind(t, doc, id).Op.Responses.Status(200)
			if ref.Ref != "" {
				t.Errorf("%q: %s com Ref %s", g, id, ref.Ref)
			}
			for mt, a := range in.Value.Content {
				b := ref.Value.Content[mt]
				if b == nil || !mesmoSchema(a.Schema, b.Schema) || a.Example != b.Example {
					t.Errorf("%q, %s, %s: inline %+v, cópia %+v", g, id, mt, a, b)
				}
			}
		}
		if h := mustFind(t, doc, "linkRefVazio").Op.Responses.Status(200).Value.Headers["Link"]; h == nil {
			t.Errorf("%q: linkRefVazio sem o header Link", g)
		}
	}
	// o componente e o GET que herda seguem o global
	doc := comListas(t, "", "produces: [application/xml]")
	if got := strings.Join(sortedKeys(doc.Components.Responses["Lista"].Value.Content), ","); got != "application/xml,text/plain" {
		t.Errorf("componente Lista: %s", got)
	}
	for _, id := range []string{"itensHerda", "itensApelidoHerda"} {
		if got := resposta(t, doc, id); got != "application/xml,text/plain" {
			t.Errorf("%s: %s", id, got)
		}
	}
	for _, n := range []string{"Lista", "ListaApelido", "ListaApelido2"} {
		if got := strings.Join(sortedKeys(doc.Components.Responses[n].Value.Content), ","); got != "application/xml,text/plain" {
			t.Errorf("componente %s: %s", n, got)
		}
	}
	if _, ok := Pageable(mustFind(t, doc, "nextSem")); ok {
		t.Errorf("nextSem paginável")
	}
	// 09: spec só com GETs
	doc, err := Load(writeSpec(t, `swagger: "2.0"
info: {title: x, version: "1"}
produces: [application/xml]
responses:
  P: {description: ok, schema: {type: object, properties: {next: {type: string}, items: {type: array, items: {type: string}}}}}
paths:
  /a: {get: {operationId: a, produces: [], responses: {"200": {description: ok, schema: {type: array, items: {type: string}}}}}}
  /b: {get: {operationId: b, produces: [], responses: {"200": {$ref: '#/responses/P'}}}}
`))
	if err != nil {
		t.Fatal(err)
	}
	if got := resposta(t, doc, "a"); got != js {
		t.Errorf("09 a: %s", got)
	}
	if _, ok := Pageable(mustFind(t, doc, "b")); !ok {
		t.Errorf("09 b: não paginável")
	}
}

// localResponse segue a cadeia de apelidos e para em ciclo ou alvo que não
// existe.
func TestListaVaziaApelidoCiclo(t *testing.T) {
	d := &openapi2.T{Responses: map[string]*openapi2.Response{
		"A": {Ref: "#/responses/B"}, "B": {Ref: "#/responses/A"},
		"C": {Ref: "#/responses/D"}, "D": {Description: "d"},
		"E": {Ref: "#/responses/X"},
	}}
	for ref, want := range map[string]bool{"#/responses/A": false, "#/responses/C": true, "#/responses/E": false, "defs.yaml#/responses/D": false} {
		r, ok := localResponse(d, ref)
		if ok != want || (ok && r != d.Responses["D"]) {
			t.Errorf("%s: %v %v", ref, r, ok)
		}
	}
}
