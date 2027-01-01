package spec

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// SPEC-027: no Swagger 2.0, a resposta $ref para #/responses segue o
// produces da operação, como a mesma resposta inline.

const (
	sw2ProducesRef      = "../../testdata/swagger2-produces-ref.yaml"
	sw2ProducesRefSplit = "../../testdata/swagger2-produces-ref-split/api.yaml"
)

// comProduces abre a fixture da SPEC-027 com a linha do produces global
// trocada por p ("" tira a linha).
func comProduces(t *testing.T, p string) *openapi3.T {
	t.Helper()
	raw, err := os.ReadFile(sw2ProducesRef)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := Load(writeSpec(t, strings.Replace(string(raw), "produces: GLOBALP\n", p+"\n", 1)))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// tiposDe são os media types da resposta code da operação.
func tiposDe(t *testing.T, doc *openapi3.T, id, code string) string {
	t.Helper()
	r := mustFind(t, doc, id).Op.Responses.Value(code)
	if r == nil || r.Value == nil {
		t.Fatalf("%s: sem resposta %s", id, code)
	}
	return strings.Join(sortedKeys(r.Value.Content), ",")
}

// pagina diz se a operação é paginável.
func pagina(t *testing.T, doc *openapi3.T, id string) bool {
	t.Helper()
	_, ok := Pageable(mustFind(t, doc, id))
	return ok
}

// igualGemea confere que toda resposta da operação ref é igual à da gêmea
// inline: mesmos códigos, tipos, schema, exemplo, descrição e headers, e
// a mesma paginação.
func igualGemea(t *testing.T, doc *openapi3.T, g, ref, inline string) {
	t.Helper()
	a, b := mustFind(t, doc, ref).Op.Responses, mustFind(t, doc, inline).Op.Responses
	if a.Len() != b.Len() {
		t.Errorf("%s, %s: %d respostas, a gêmea tem %d", g, ref, a.Len(), b.Len())
	}
	for code, rb := range b.Map() {
		ra := a.Value(code)
		if ra == nil || ra.Value == nil || rb.Value == nil {
			t.Errorf("%s, %s: sem a resposta %s", g, ref, code)
			continue
		}
		if got, want := strings.Join(sortedKeys(ra.Value.Content), ","), strings.Join(sortedKeys(rb.Value.Content), ","); got != want {
			t.Errorf("%s, %s %s: tipos %s, a gêmea tem %s", g, ref, code, got, want)
		}
		for mt, mb := range rb.Value.Content {
			ma := ra.Value.Content[mt]
			if ma == nil || !mesmoSchema(ma.Schema, mb.Schema) || !reflect.DeepEqual(ma.Example, mb.Example) {
				t.Errorf("%s, %s %s %s: %+v, a gêmea tem %+v", g, ref, code, mt, ma, mb)
			}
		}
		if got, want := sortedKeys(ra.Value.Headers), sortedKeys(rb.Value.Headers); !reflect.DeepEqual(got, want) {
			t.Errorf("%s, %s %s: headers %v, a gêmea tem %v", g, ref, code, got, want)
		}
		for name, hb := range rb.Value.Headers {
			ha := ra.Value.Headers[name]
			if ha == nil || ha.Value == nil || hb.Value == nil || !mesmoSchema(ha.Value.Schema, hb.Value.Schema) || ha.Value.Description != hb.Value.Description {
				t.Errorf("%s, %s %s: header %s diferente da gêmea", g, ref, code, name)
			}
		}
		if ra.Value.Description == nil || rb.Value.Description == nil || *ra.Value.Description != *rb.Value.Description {
			t.Errorf("%s, %s %s: descrição diferente da gêmea", g, ref, code)
		}
	}
	if pa, pb := pagina(t, doc, ref), pagina(t, doc, inline); pa != pb {
		t.Errorf("%s, %s: Pageable %v, a gêmea %v", g, ref, pa, pb)
	}
}

// SPEC-027-11, 12, 13, 14 e 19 (T02): o que não muda. Verde antes e
// depois da correção.
func TestProducesRefBase(t *testing.T) {
	const js, xml, txt = "application/json", "application/xml", "text/plain"
	for _, c := range []struct {
		g, tipos string // global e os tipos que ele dá à resposta com schema
	}{
		{"produces: [application/xml]", xml},
		{"produces: [application/json]", js},
		{"produces: [text/plain]", ""},
		{"", js},
	} {
		doc := comProduces(t, c.g)
		proprio, lista := c.tipos, c.tipos+","+txt
		if proprio == "" {
			proprio, lista = txt, txt
		}
		pagJSON := c.tipos == js
		// 11: sem a chave, inline e $ref, pelo global
		for id, want := range map[string]string{"hLista": lista, "hListaRef": lista, "hNext": proprio, "hNextRef": proprio} {
			if got := tiposDe(t, doc, id, "200"); got != want {
				t.Errorf("%q, %s: %s, esperava %s", c.g, id, got, want)
			}
		}
		for _, id := range []string{"hNext", "hNextRef"} {
			if got := pagina(t, doc, id); got != pagJSON {
				t.Errorf("%q, %s: Pageable %v", c.g, id, got)
			}
		}
		// 13: as gêmeas inline seguem o produces da operação
		for id, want := range map[string]string{
			"jLista": js + "," + txt, "jNext": js, "jLink": js,
			"xLista": xml + "," + txt, "xNext": xml, "xLink": xml,
			"csLista": "application/json; charset=utf-8," + txt, "vndLista": "application/vnd.x+json," + txt,
			"xjLista": js + "," + xml + "," + txt,
		} {
			if got := tiposDe(t, doc, id, "200"); got != want {
				t.Errorf("%q, %s: %s, esperava %s", c.g, id, got, want)
			}
		}
		for id, want := range map[string]bool{"jNext": true, "jLink": true, "xNext": false, "xLink": false} {
			if got := pagina(t, doc, id); got != want {
				t.Errorf("%q, %s: Pageable %v", c.g, id, got)
			}
		}
		for _, id := range []string{"escritaJson", "escritaXml"} {
			for _, code := range []string{"200", "404"} {
				want := map[string]string{"escritaJson200": js + "," + txt, "escritaJson404": js, "escritaXml200": xml + "," + txt, "escritaXml404": xml}[id+code]
				if got := tiposDe(t, doc, id, code); got != want {
					t.Errorf("%q, %s %s: %s, esperava %s", c.g, id, code, got, want)
				}
			}
		}
		// 12: produces: [] é JSON (SPEC-024)
		for id, want := range map[string]string{"vLista": js + "," + txt, "vListaRef": js + "," + txt, "vNext": js, "vNextRef": js} {
			if got := tiposDe(t, doc, id, "200"); got != want {
				t.Errorf("%q, %s: %s, esperava %s", c.g, id, got, want)
			}
		}
		for _, id := range []string{"vNext", "vNextRef"} {
			if !pagina(t, doc, id) {
				t.Errorf("%q, %s: não paginável", c.g, id)
			}
		}
		// 19: o componente fica com o global
		for _, n := range []string{"Lista", "ListaApelido", "ListaApelido2"} {
			if got := strings.Join(sortedKeys(doc.Components.Responses[n].Value.Content), ","); got != lista {
				t.Errorf("%q, componente %s: %s, esperava %s", c.g, n, got, lista)
			}
		}
	}
	// bloco removido na T07: application/json só em examples, global não
	// JSON, operação sem a chave: o JSON fica só com o exemplo
	ex, err := Load(writeSpec(t, `swagger: "2.0"
info: {title: x, version: "1"}
host: api.example
produces: [application/xml]
paths:
  /e:
    get:
      operationId: e
      responses:
        "200":
          description: ok
          schema: {type: array, items: {type: string}}
          examples: {application/json: ["a"]}
`))
	if err != nil {
		t.Fatal(err)
	}
	if got := tiposDe(t, ex, "e", "200"); got != js+","+xml {
		t.Errorf("examples JSON: %s", got)
	}
	if c := mustFind(t, ex, "e").Op.Responses.Status(200).Value.Content; c[js].Schema != nil || c[js].Example == nil || c[xml].Schema == nil {
		t.Errorf("examples JSON: %+v %+v", c[js], c[xml])
	}
	if pagina(t, ex, "e") {
		t.Errorf("examples JSON: paginável")
	}
	// 14: op com os tipos do global, em outra ordem
	doc := comProduces(t, "produces: [application/json, application/xml]")
	for _, id := range []string{"xjLista", "xjListaRef"} {
		if got := tiposDe(t, doc, id, "200"); got != js+","+xml+","+txt {
			t.Errorf("14, %s: %s", id, got)
		}
	}
	if mt, _ := JSONMediaType(mustFind(t, doc, "xjListaRef").Op.Responses.Status(200).Value.Content); mt != js {
		t.Errorf("14: JSONMediaType %q", mt)
	}
}

// SPEC-027-15 (T02): resposta $ref que não chega a uma resposta com
// conteúdo (apelido em ciclo, alvo que não existe), em operação com
// produces com itens: o resultado de Load é o de antes da correção.
func TestProducesRefNaoResolve(t *testing.T) {
	const cabeca = "swagger: \"2.0\"\ninfo: {title: x, version: \"1\"}\nhost: api.example\nproduces: [application/xml]\n"
	ciclo := cabeca + `responses:
  A: {$ref: '#/responses/B'}
  B: {$ref: '#/responses/A'}
paths:
  /a: {get: {operationId: a, produces: [application/json], responses: {"200": {$ref: '#/responses/A'}}}}
`
	ausente := cabeca + `responses:
  A: {description: ok, schema: {type: array, items: {type: string}}}
paths:
  /a: {get: {operationId: a, produces: [application/json], responses: {"200": {$ref: '#/responses/X'}}}}
`
	// ciclo: a spec abre, e a resposta da operação fica sem valor (o Ref
	// do componente), sem paginação
	doc, err := Load(writeSpec(t, ciclo))
	if err != nil {
		t.Fatalf("ciclo: %v", err)
	}
	if r := mustFind(t, doc, "a").Op.Responses.Status(200); r.Ref != "#/components/responses/A" || r.Value != nil {
		t.Errorf("ciclo: Ref %q, Value %v", r.Ref, r.Value)
	}
	if pagina(t, doc, "a") {
		t.Errorf("ciclo: paginável")
	}
	// alvo que não existe: falha na resolução de referências, antes da
	// correção das respostas
	if _, err := Load(writeSpec(t, ausente)); err == nil || !strings.Contains(err.Error(), `Swagger 2.0 spec unusable: failed to resolve "X"`) {
		t.Errorf("ausente: %v", err)
	}
}

// SPEC-027-17 (T02): 3.0 e 3.1 com resposta application/xml por
// components/responses: get (não JSON) e não paginável.
func TestProducesRef3x(t *testing.T) {
	for _, v := range []string{"3.0.3", "3.1.0"} {
		doc, err := Load(writeSpec(t, "openapi: "+v+`
info: {title: x, version: "1"}
components:
  responses:
    Lista:
      description: ok
      headers: {Link: {schema: {type: string}}}
      content: {application/xml: {schema: {type: array, items: {type: string}}}}
paths:
  /itens:
    get:
      operationId: itens
      responses:
        "200": {$ref: '#/components/responses/Lista'}
`))
		if err != nil {
			t.Fatal(err)
		}
		if got := tiposDe(t, doc, "itens", "200"); got != "application/xml" {
			t.Errorf("%s: %s", v, got)
		}
		if pagina(t, doc, "itens") {
			t.Errorf("%s: paginável", v)
		}
	}
}

// SPEC-027-01 a 07 e 19 (T03): com produces com itens, a resposta $ref
// (direta, apelido e apelido de apelido) é igual à gêmea inline, em todo
// código e método, qualquer que seja o global; a resposta da operação é
// uma cópia sem Ref.
func TestProducesRefOperacao(t *testing.T) {
	const js, xml, txt = "application/json", "application/xml", "text/plain"
	pares := [][2]string{
		{"jListaRef", "jLista"}, {"jListaApelido", "jLista"}, {"jNextRef", "jNext"}, {"jNextApelido", "jNext"}, {"jLinkRef", "jLink"},
		{"xListaRef", "xLista"}, {"xListaApelido", "xLista"}, {"xNextRef", "xNext"}, {"xNextApelido", "xNext"}, {"xLinkRef", "xLink"},
		{"csListaRef", "csLista"}, {"vndListaRef", "vndLista"}, {"xjListaRef", "xjLista"},
		{"escritaRefJson", "escritaJson"}, {"escritaRefXml", "escritaXml"},
		{"sErroRef", "sErro"},
	}
	for _, g := range []string{"produces: [application/xml]", "produces: [application/json]", "produces: [text/plain]", "produces: []", ""} {
		doc := comProduces(t, g)
		for _, p := range pares {
			igualGemea(t, doc, g, p[0], p[1])
			for code, r := range mustFind(t, doc, p[0]).Op.Responses.Map() {
				if r.Ref != "" {
					t.Errorf("%q, %s %s: com Ref %s", g, p[0], code, r.Ref)
				}
			}
		}
		// 01, 03 a 05: o tipo esperado, não só igual à gêmea
		for id, want := range map[string]string{
			"jListaRef": js + "," + txt, "jListaApelido": js + "," + txt, "jNextRef": js, "jNextApelido": js, "jLinkRef": js,
			"xListaRef": xml + "," + txt, "xListaApelido": xml + "," + txt, "xNextRef": xml, "xNextApelido": xml, "xLinkRef": xml,
			"csListaRef": "application/json; charset=utf-8," + txt, "vndListaRef": "application/vnd.x+json," + txt,
		} {
			if got := tiposDe(t, doc, id, "200"); got != want {
				t.Errorf("%q, %s: %s, esperava %s", g, id, got, want)
			}
		}
		for _, id := range []string{"csListaRef", "vndListaRef"} {
			if mt, _ := JSONMediaType(mustFind(t, doc, id).Op.Responses.Status(200).Value.Content); mt == "" {
				t.Errorf("%q, %s: não JSON", g, id)
			}
		}
		// 02 e 03: paginação
		for id, want := range map[string]bool{"jNextRef": true, "jNextApelido": true, "jLinkRef": true, "xNextRef": false, "xNextApelido": false, "xLinkRef": false} {
			if got := pagina(t, doc, id); got != want {
				t.Errorf("%q, %s: Pageable %v", g, id, got)
			}
		}
		// 06: tipo só de examples continua, e o header Link vem junto
		if got := tiposDe(t, doc, "escritaRefXml", "200"); got != xml+","+txt {
			t.Errorf("%q, escritaRefXml 200: %s", g, got)
		}
		if mustFind(t, doc, "escritaRefJson").Op.Responses.Value("404").Value.Headers["Link"] == nil {
			t.Errorf("%q, escritaRefJson 404 sem o header Link", g)
		}
		// resposta $ref sem schema, só com headers: sem content, com os headers
		if r := mustFind(t, doc, "sErroRef").Op.Responses.Value("422"); len(r.Value.Content) != 0 || r.Value.Headers["X-Erro"] == nil {
			t.Errorf("%q, sErroRef 422: content %v, headers %v", g, r.Value.Content, sortedKeys(r.Value.Headers))
		}
	}
}

// SPEC-027-09, 10 e 19 (T03): a mesma entrada de #/responses em
// operações com produces diferentes: cada uma pelo seu produces, o
// componente pelo global, em qualquer path e método, direto ou por apelido.
func TestProducesRefCompartilhada(t *testing.T) {
	const cabeca = `swagger: "2.0"
info: {title: x, version: "1"}
host: api.example
produces: [text/plain]
responses:
  L: {description: ok, schema: {type: array, items: {type: string}}}
  A: {$ref: '#/responses/L'}
paths:
`
	const js, xml, txt = "application/json", "application/xml", "text/plain"
	for nome, c := range map[string]struct {
		paths string
		want  map[string]string
	}{
		"09": {`  /a: {get: {operationId: a, produces: [application/json], responses: {"200": {$ref: '#/responses/L'}}}}
  /b: {get: {operationId: b, produces: [application/xml], responses: {"200": {$ref: '#/responses/L'}}}}
  /c: {get: {operationId: c, responses: {"200": {$ref: '#/responses/L'}}}}
  /d: {get: {operationId: d, produces: [], responses: {"200": {$ref: '#/responses/L'}}}}
`, map[string]string{"a": js, "b": xml, "c": txt, "d": js}},
		"10": {`  /zz: {delete: {operationId: a, produces: [application/json], responses: {"200": {$ref: '#/responses/A'}}}}
  /aa: {put: {operationId: b, produces: [application/xml], responses: {"200": {$ref: '#/responses/L'}}}}
  /mm: {post: {operationId: c, responses: {"200": {$ref: '#/responses/A'}}}}
  /bb: {get: {operationId: d, produces: [], responses: {"200": {$ref: '#/responses/A'}}}}
`, map[string]string{"a": js, "b": xml, "c": txt, "d": js}},
	} {
		doc, err := Load(writeSpec(t, cabeca+c.paths))
		if err != nil {
			t.Fatal(err)
		}
		for id, want := range c.want {
			if got := tiposDe(t, doc, id, "200"); got != want {
				t.Errorf("%s, %s: %s, esperava %s", nome, id, got, want)
			}
		}
		for _, n := range []string{"L", "A"} {
			if got := strings.Join(sortedKeys(doc.Components.Responses[n].Value.Content), ","); got != txt {
				t.Errorf("%s, componente %s: %s", nome, n, got)
			}
		}
		for _, id := range []string{"a", "b"} {
			if r := mustFind(t, doc, id).Op.Responses.Status(200); r.Ref != "" {
				t.Errorf("%s, %s: com Ref %s", nome, id, r.Ref)
			}
		}
	}
}

// SPEC-027-08 (T05): $ref externo (direto e por apelido em #/responses),
// aberto direto e pelo instantâneo sem os arquivos: igual à gêmea inline.
func TestProducesRefInstantaneo(t *testing.T) {
	for _, g := range []string{"produces: [application/xml]", "produces: [application/json]"} {
		dir := copiar(t, filepath.Dir(sw2ProducesRefSplit))
		api := filepath.Join(dir, "api.yaml")
		raw, err := os.ReadFile(api)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(api, []byte(strings.Replace(string(raw), "\nproduces: [application/xml]\n", "\n"+g+"\n", 1)), 0o600); err != nil {
			t.Fatal(err)
		}
		doc, snap := mustRead(t, api)
		if strings.Contains(string(snap), "defs.yaml") {
			t.Fatalf("instantâneo não juntou as referências")
		}
		if err := os.RemoveAll(dir); err != nil {
			t.Fatal(err)
		}
		re, err := LoadSnapshot(snap)
		if err != nil {
			t.Fatal(err)
		}
		for nome, d := range map[string]*openapi3.T{g + ", lido": doc, g + ", reaberto": re} {
			for _, p := range [][2]string{{"jListaRef", "jLista"}, {"jListaApelido", "jLista"}, {"jNextRef", "jNext"}, {"xListaRef", "xLista"}, {"xListaApelido", "xLista"}} {
				igualGemea(t, d, nome, p[0], p[1])
			}
			for id, want := range map[string]string{"jListaRef": "application/json", "jListaApelido": "application/json", "jNextRef": "application/json", "xListaRef": "application/xml", "xListaApelido": "application/xml"} {
				if got := tiposDe(t, d, id, "200"); got != want {
					t.Errorf("%s, %s: %s, esperava %s", nome, id, got, want)
				}
			}
			if !pagina(t, d, "jNextRef") {
				t.Errorf("%s, jNextRef: não paginável", nome)
			}
		}
	}
}
