package spec

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/getkin/kin-openapi/openapi2"
	"github.com/getkin/kin-openapi/openapi3"
)

const (
	sw2YAML  = "../../testdata/swagger2.yaml"
	sw2JSON  = "../../testdata/swagger2.json"
	sw2Split = "../../testdata/swagger2-split/api.yaml"
	sw2Unico = "../../testdata/swagger2-split-unico.yaml"
	sw2Ruim  = "../../testdata/swagger2-ruim/"
)

func mustRead(t *testing.T, ref string) (*openapi3.T, []byte) {
	t.Helper()
	doc, data, _, err := Read(ref)
	if err != nil {
		t.Fatalf("%s: %v", ref, err)
	}
	return doc, data
}

func mustFind(t *testing.T, doc *openapi3.T, id string) Operation {
	t.Helper()
	o, err := Find(doc, id)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// servir serve uma pasta por httptest, contando as requisições.
func servir(t *testing.T, dir string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var n atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		http.FileServer(http.Dir(dir)).ServeHTTP(w, r)
	}))
	t.Cleanup(s.Close)
	return s, &n
}

// SPEC-007-01, 02, 03: YAML e JSON abrem, a versão é a publicada, as sete
// operações de paths e "METHOD /path" sem operationId.
func TestSwagger2Abre(t *testing.T) {
	for _, f := range []string{sw2YAML, sw2JSON} {
		doc, data := mustRead(t, f)
		if Version(doc) != "swagger 2.0" || doc.Info.Title != "Loja 2.0" {
			t.Errorf("%s: versão %q título %q", f, Version(doc), doc.Info.Title)
		}
		ops := Operations(doc)
		if len(ops) != 21 {
			t.Errorf("%s: %d operações", f, len(ops))
		}
		var methods []string
		for _, o := range ops {
			if !slices.Contains(methods, o.Method) {
				methods = append(methods, o.Method)
			}
		}
		slices.Sort(methods)
		if strings.Join(methods, " ") != "DELETE GET HEAD OPTIONS PATCH POST PUT" {
			t.Errorf("%s: métodos %v", f, methods)
		}
		for _, id := range []string{"HEAD /pets", "OPTIONS /pets", "listPets", "getPet"} {
			mustFind(t, doc, id)
		}
		// o instantâneo sem referência externa são os bytes originais
		orig, _ := os.ReadFile(f)
		if string(data) != string(orig) {
			t.Errorf("%s: instantâneo diferente dos bytes originais", f)
		}
		snap, err := LoadSnapshot(data)
		if err != nil || Version(snap) != "swagger 2.0" || len(Operations(snap)) != len(ops) {
			t.Errorf("%s: instantâneo: %v", f, err)
		}
	}
}

// SPEC-007-04: swagger diferente de 2.0 e openapi 3.2.0 recusados, com a
// versão na mensagem.
func TestSwagger2OutraVersao(t *testing.T) {
	_, err := Load(sw2Ruim + "swagger12.yaml")
	if err == nil || !strings.Contains(err.Error(), "swagger 1.2") || !strings.Contains(err.Error(), "Swagger 2.0") {
		t.Errorf("1.2: %v", err)
	}
	_, err = Load(writeSpec(t, "openapi: 3.2.0\ninfo: {title: x, version: \"1\"}\npaths: {}\n"))
	if err == nil || !strings.Contains(err.Error(), "3.2.0") {
		t.Errorf("3.2.0: %v", err)
	}
	// 2.0 que não lê: o erro de leitura do 2.0, não o de versão nem o da 3.x
	for _, src := range []string{
		"swagger: 2.0\ninfo: {title: x, version: \"1\"}\npaths: {}\n",
		"swagger: \"2.0\"\ninfo: {title: x, version: \"1\"}\npaths: {/x: {get: {responses: {200: [1]}}}}\n",
		`{"swagger": "2.0", "info": [], "paths": {}}`,
	} {
		_, err = Load(writeSpec(t, src))
		if err == nil || !strings.Contains(err.Error(), "Swagger 2.0 spec unreadable") || strings.Contains(err.Error(), "unsupported") {
			t.Errorf("%q: %v", src, err)
		}
	}
}

// SPEC-007-05: spec inutilizável recusada com o problema e a operação,
// sem stack trace, com a mesma mensagem em toda execução.
func TestSwagger2Ruim(t *testing.T) {
	cases := map[string]string{
		"host-esquema.yaml":    `invalid host "https://ruim.example"`,
		"host-caminho.yaml":    `invalid host "ruim.example/api"`,
		"host-credencial.yaml": "embedded credential",
		"dois-body.yaml":       "POST /pets: two parameters with in: body",
		"body-formdata.yaml":   "POST /pets: body and formData in the same operation",
		"fora/api.yaml":        "external reference refused",
	}
	for f, want := range cases {
		var first string
		for i := 0; i < 20; i++ {
			_, err := Load(sw2Ruim + f)
			if err == nil {
				t.Fatalf("%s: esperava erro", f)
			}
			msg := err.Error()
			if i == 0 {
				first = msg
			}
			if msg != first || !strings.Contains(msg, want) || strings.Contains(msg, "goroutine") || strings.Contains(msg, "panic") || strings.Contains(msg, "senha-sentinela") {
				t.Fatalf("%s: %q", f, msg)
			}
		}
	}
	doc := `swagger: "2.0"
info: {title: x, version: "1"}
securityDefinitions:
  o: {type: oauth2, flow: outro}
paths: {}
`
	if _, err := Load(writeSpec(t, doc)); err == nil || !strings.Contains(err.Error(), `unknown oauth2 flow "outro"`) {
		t.Errorf("fluxo: %v", err)
	}
}

func serverURL(t *testing.T, doc *openapi3.T) string {
	t.Helper()
	if len(doc.Servers) != 1 {
		t.Fatalf("servers: %d", len(doc.Servers))
	}
	return doc.Servers[0].URL
}

// SPEC-007-07, 08, 09, 10: um server, pela decisão 2; ws/wss sem base.
func TestSwagger2Servers(t *testing.T) {
	doc, _ := mustRead(t, sw2YAML)
	if got := serverURL(t, doc); got != "https://loja.example/api/v1" {
		t.Errorf("[http, https]: %s", got)
	}
	// schemes da operação não muda nada: não há servers por operação
	if o := mustFind(t, doc, "getPet"); o.Op.Servers != nil {
		t.Errorf("getPet tem servers: %v", o.Op.Servers)
	}
	base := "swagger: \"2.0\"\ninfo: {title: x, version: \"1\"}\npaths: {}\n"
	cases := []struct{ extra, want string }{
		{"host: h.example\nschemes: [http]\n", "http://h.example"},
		{"host: h.example:8080\nschemes: [ws, https]\nbasePath: /b\n", "https://h.example:8080/b"},
		{"host: h.example\n", "https://h.example"},
		{"basePath: /api/v1\n", "/api/v1"},
	}
	for _, c := range cases {
		d, err := Load(writeSpec(t, base+c.extra))
		if err != nil {
			t.Fatal(err)
		}
		if got := serverURL(t, d); got != c.want || NoBase(d) != "" {
			t.Errorf("%q: %s %q", c.extra, got, NoBase(d))
		}
	}
	d, err := Load(writeSpec(t, base+"basePath: /\n"+"schemes: [wss]\n"))
	if err != nil || len(d.Servers) != 0 || NoBase(d) == "" {
		t.Errorf("ws: %v %v %q", err, d.Servers, NoBase(d))
	}
	d, _ = Load(writeSpec(t, base))
	if len(d.Servers) != 0 {
		t.Errorf("sem host nem basePath: %v", d.Servers)
	}
	// sem schemes, por URL http: o esquema de onde foi lida
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "s.yaml"), []byte(base+"host: h.example\n"), 0o600)
	s, _ := servir(t, dir)
	d, _ = mustRead(t, s.URL+"/s.yaml")
	if got := serverURL(t, d); got != "http://h.example" {
		t.Errorf("sem schemes por http: %s", got)
	}
}

// SPEC-007-19, 22, 24, 27: corpo e resposta pelo consumes e produces.
func TestSwagger2Formatos(t *testing.T) {
	doc, _ := mustRead(t, sw2YAML)
	types := func(id string) string {
		rb := mustFind(t, doc, id).Op.RequestBody
		if rb == nil || rb.Value == nil {
			return ""
		}
		return strings.Join(sortedKeys(rb.Value.Content), " ")
	}
	for id, want := range map[string]string{
		"createPet":                 "application/json",
		"updatePet":                 "application/json",
		"patchPet":                  "application/merge-patch+json",
		"uploadFoto":                "multipart/form-data",
		"uploadAnexo":               "multipart/form-data",
		"uploadMisto":               "application/x-www-form-urlencoded multipart/form-data",
		"enviarFormulario":          "application/x-www-form-urlencoded",
		"enviarFormularioMultipart": "multipart/form-data",
		"enviarBinario":             "application/octet-stream",
		"enviarXML":                 "application/xml",
	} {
		if got := types(id); got != want {
			t.Errorf("%s: %q, esperava %q", id, got, want)
		}
	}
	for id, want := range map[string]string{"uploadFoto": "", "uploadAnexo": "", "uploadMisto": ""} {
		f := Format(mustFind(t, doc, id).Op.RequestBody.Value.Content)
		if f.Multipart == "" || f.JSON != want {
			t.Errorf("%s: %+v", id, f)
		}
	}
	if f := Format(mustFind(t, doc, "enviarBinario").Op.RequestBody.Value.Content); f.File != "application/octet-stream" {
		t.Errorf("binário: %+v", f)
	}
	if f := Format(mustFind(t, doc, "enviarBinario2").Op.RequestBody.Value.Content); f.File != "application/octet-stream" {
		t.Errorf("binário 2: %+v", f)
	}
	resp := func(d *openapi3.T, id string) []string {
		_, all := JSONMediaType(mustFind(t, d, id).Op.Responses.Value("200").Value.Content)
		return all
	}
	if got := resp(doc, "relatorio"); !slices.Equal(got, []string{"text/csv"}) {
		t.Errorf("produces da operação: %v", got)
	}
	if got := resp(doc, "listPets"); !slices.Equal(got, []string{"application/json"}) {
		t.Errorf("produces global JSON: %v", got)
	}
	xml := `swagger: "2.0"
info: {title: x, version: "1"}
consumes: [application/xml]
produces: [application/xml]
paths:
  /a:
    get:
      responses:
        "200": {description: ok, schema: {type: object}}
    post:
      consumes: [application/json]
      parameters:
        - {name: b, in: body, schema: {type: object}}
      responses:
        "200": {description: ok, schema: {type: object}}
  /b:
    get:
      produces: [application/json]
      responses:
        "200": {description: ok, schema: {type: object}}
    post:
      parameters:
        - {name: b, in: body, schema: {type: object}}
      responses:
        "200": {description: ok}
`
	d, err := Load(writeSpec(t, xml))
	if err != nil {
		t.Fatal(err)
	}
	if mt, all := JSONMediaType(mustFind(t, d, "GET /a").Op.Responses.Value("200").Value.Content); mt != "" || !slices.Equal(all, []string{"application/xml"}) {
		t.Errorf("produces global XML: %q %v", mt, all)
	}
	if mt, _ := JSONMediaType(mustFind(t, d, "GET /b").Op.Responses.Value("200").Value.Content); mt != "application/json" {
		t.Errorf("produces da operação: %q", mt)
	}
	if got := strings.Join(sortedKeys(mustFind(t, d, "POST /b").Op.RequestBody.Value.Content), " "); got != "application/xml" {
		t.Errorf("consumes global: %q", got)
	}
	if got := strings.Join(sortedKeys(mustFind(t, d, "POST /a").Op.RequestBody.Value.Content), " "); got != "application/json" {
		t.Errorf("consumes da operação: %q", got)
	}
}

// SPEC-007-12, 20, 26: refs locais resolvidas, sem tipo vazio; marcas de
// collectionFormat; campo formData com nome de definition.
func TestSwagger2RefsEListas(t *testing.T) {
	doc, _ := mustRead(t, sw2YAML)
	for _, o := range Operations(doc) {
		for _, p := range o.Params {
			if TypeName(p.Value.Schema) == "" {
				t.Errorf("%s: parâmetro %s sem tipo", o.ID, p.Value.Name)
			}
		}
		if rb := o.Op.RequestBody; rb != nil {
			for mt, c := range rb.Value.Content {
				if c.Schema == nil || c.Schema.Value == nil || (TypeName(c.Schema) == "" && !strings.HasPrefix(mt, "application/octet")) {
					t.Errorf("%s: corpo %s sem tipo", o.ID, mt)
				}
				if c.Schema != nil && c.Schema.Value != nil {
					for n, f := range c.Schema.Value.Properties {
						if TypeName(f) == "" {
							t.Errorf("%s: campo %s sem tipo", o.ID, n)
						}
					}
				}
			}
		}
	}
	if s := mustFind(t, doc, "getPet").Op.Responses.Value("404"); s == nil || s.Value == nil || TypeName(s.Value.Content["application/json"].Schema) != "object" {
		t.Errorf("resposta por #/responses: %v", s)
	}
	foto := MultipartSchema(mustFind(t, doc, "uploadFoto")).Value
	if a := foto.Properties["apelido"]; a == nil || TypeName(a) != "string" || a.Value.Pattern != "^[a-z]+$" {
		t.Errorf("campo apelido (parâmetro global com nome de definition): %+v", a)
	}
	if _, ok := foto.Properties["Pet"]; ok {
		t.Error("campo Pet: o parâmetro virou a definition")
	}
	if !slices.Equal(foto.Required, []string{"arquivo"}) {
		t.Errorf("required: %v", foto.Required)
	}
	if ff := FileFields(mustFind(t, doc, "uploadFoto")); len(ff) != 1 {
		t.Errorf("campos de arquivo: %v", ff)
	}

	o := mustFind(t, doc, "listas")
	want := map[string]string{"ids": "csv", "csv": "csv", "ssv": "ssv", "tsv": "tsv", "pipes": "pipes", "multi": "multi", "ausente": "csv", "X-Ids": "pipes", "nivel": "multi"}
	for _, p := range o.Params {
		if got := Collection(p.Value); got != want[p.Value.Name] {
			t.Errorf("%s: %q", p.Value.Name, got)
		}
		if p.Value.In == "query" && (p.Value.Style != "form" || p.Value.Explode == nil || *p.Value.Explode != (want[p.Value.Name] == "multi")) {
			t.Errorf("%s: estilo %q %v", p.Value.Name, p.Value.Style, p.Value.Explode)
		}
	}
	if Collection(mustFind(t, doc, "listPets").Params[1].Value) != "csv" || Collection(mustFind(t, doc, "listPets").Params[0].Value) != "" {
		t.Error("listPets: tags csv, limit sem marca")
	}
	props := MultipartSchema(mustFind(t, doc, "formListas")).Value.Properties
	for n, w := range map[string]string{"csv": "csv", "ssv": "ssv", "tsv": "tsv", "pipes": "pipes", "multi": "multi", "ausente": "csv", "arquivo": ""} {
		if got := FieldCollection(props[n]); got != w {
			t.Errorf("formData %s: %q", n, got)
		}
	}
}

// Marcas de tipo próprio: a chave escrita na spec não liga nada.
func TestSwagger2MarcaNaoFalsificavel(t *testing.T) {
	d3 := `openapi: 3.0.3
info: {title: x, version: "1"}
x-gh-openapi-swagger2: {noBase: forjado}
paths:
  /a:
    get:
      parameters:
        - {name: l, in: query, schema: {type: array, items: {type: string}}, x-gh-openapi-collection: pipes}
      responses:
        "200": {description: ok}
`
	d2 := `swagger: "2.0"
info: {title: x, version: "1"}
host: h.example
x-gh-openapi-swagger2: {noBase: forjado}
paths:
  /a:
    get:
      parameters:
        - {name: l, in: query, type: string, x-gh-openapi-collection: pipes}
      responses:
        "200": {description: ok}
`
	doc, err := Load(writeSpec(t, d3))
	if err != nil {
		t.Fatal(err)
	}
	if Version(doc) != "3.0.3" || NoBase(doc) != "" || Collection(mustFind(t, doc, "GET /a").Params[0].Value) != "" {
		t.Error("3.x com a chave escrita ligou uma marca")
	}
	doc, err = Load(writeSpec(t, d2))
	if err != nil {
		t.Fatal(err)
	}
	if Version(doc) != "swagger 2.0" || NoBase(doc) != "" || Collection(mustFind(t, doc, "GET /a").Params[0].Value) != "" {
		t.Errorf("2.0 com a chave escrita: %q %q", Version(doc), NoBase(doc))
	}
}

// Uma 3.x sem a chave swagger não é lida como 2.0.
func TestSwagger2SoComAChave(t *testing.T) {
	n := 0
	orig := unmarshal2
	unmarshal2 = func(data []byte, d *openapi2.T) error { n++; return orig(data, d) }
	t.Cleanup(func() { unmarshal2 = orig })
	if _, err := Load("../../testdata/petstore.yaml"); err != nil || n != 0 {
		t.Errorf("3.x: %v, %d leituras 2.0", err, n)
	}
	// 2: a leitura e a conferência de que o instantâneo reabre.
	if _, err := Load(sw2YAML); err != nil || n != 2 {
		t.Errorf("2.0: %v, %d leituras 2.0", err, n)
	}
}

// copiar copia uma pasta de fixtures para uma pasta temporária.
func copiar(t *testing.T, from string) string {
	t.Helper()
	dir := t.TempDir()
	entries, err := os.ReadDir(from)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		b, _ := os.ReadFile(filepath.Join(from, e.Name()))
		os.WriteFile(filepath.Join(dir, e.Name()), b, 0o600)
	}
	return dir
}

// SPEC-007-14, 15: a spec dividida junta as referências externas no 2.0;
// dois Pet ficam; discriminator, type file e ciclo; o instantâneo abre sem
// ler nada, mesmo com os arquivos apagados.
func TestSwagger2Dividida(t *testing.T) {
	dir := copiar(t, filepath.Dir(sw2Split))
	doc, snap := mustRead(t, filepath.Join(dir, "api.yaml"))
	unico, _ := mustRead(t, sw2Unico)
	s := doc.Components.Schemas
	if s["Pet"] == nil || s["Pet_2"] == nil || s["Pet"].Value.Properties["apelido"] == nil || s["Pet_2"].Value.Properties["nome"] == nil {
		t.Fatalf("dois Pet: %v", sortedKeys(s))
	}
	if !slices.Equal(sortedKeys(s), sortedKeys(unico.Components.Schemas)) {
		t.Errorf("schemas %v, num arquivo só %v", sortedKeys(s), sortedKeys(unico.Components.Schemas))
	}
	if a := s["Animal"].Value; a.Discriminator == nil || a.Discriminator.PropertyName != "tipo" {
		t.Errorf("discriminator: %+v", a.Discriminator)
	}
	if f := Format(mustFind(t, doc, "enviarBinario").Op.RequestBody.Value.Content); f.File == "" {
		t.Errorf("type file externo: %+v", f)
	}
	if ff := FileFields(mustFind(t, doc, "uploadFoto")); len(ff) != 1 {
		t.Errorf("formData externo: %v", ff)
	}
	if p := mustFind(t, doc, "listPets").Params; len(p) != 1 || p[0].Value.Name != "limit" || TypeName(p[0].Value.Schema) != "integer" {
		t.Errorf("parâmetro externo: %+v", p)
	}
	if r := mustFind(t, doc, "listPets").Op.Responses.Value("404"); TypeName(r.Value.Content["application/json"].Schema) != "object" {
		t.Error("resposta externa sem tipo")
	}
	if no := s["No"].Value.Properties["filhos"].Value.Items; no.Value != s["No"].Value {
		t.Error("ciclo não fechou no próprio No")
	}
	if !strings.Contains(string(snap), `"Pet_2"`) || strings.Contains(string(snap), "defs.yaml") {
		t.Errorf("instantâneo não juntou as referências")
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	reads := 0
	d, _, err := load(snap, nil, func(*url.URL) ([]byte, *url.URL, error) { reads++; return nil, nil, os.ErrNotExist })
	if err != nil || reads != 0 || len(Operations(d)) != len(Operations(doc)) || Version(d) != "swagger 2.0" {
		t.Errorf("instantâneo: %v, %d leituras", err, reads)
	}
	if _, err := LoadSnapshot(snap); err != nil {
		t.Error(err)
	}
}

// SPEC-007-13: $ref externo fora da origem recusado com a referência, por
// arquivo e por URL; nada lido no outro host.
func TestSwagger2RefForaDaOrigem(t *testing.T) {
	other, n := servir(t, t.TempDir())
	body := func(ref string) string {
		return `swagger: "2.0"
info: {title: x, version: "1"}
paths:
  /a:
    get:
      responses:
        "200": {description: ok, schema: {$ref: '` + ref + `'}}
`
	}
	for _, ref := range []string{other.URL + "/x.yaml#/X", "file:///etc/passwd#/X", "/etc/passwd#/X", "../fora.yaml#/X"} {
		_, err := Load(writeSpec(t, body(ref)))
		if err == nil || !strings.Contains(err.Error(), "external reference refused") {
			t.Errorf("%s por arquivo: %v", ref, err)
		}
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "api.yaml"), []byte(body(other.URL+"/x.yaml#/X")), 0o600)
	s, _ := servir(t, dir)
	_, err := Load(s.URL + "/api.yaml")
	if err == nil || !strings.Contains(err.Error(), other.URL+"/x.yaml") {
		t.Errorf("por URL: %v", err)
	}
	if n.Load() != 0 {
		t.Errorf("o outro host recebeu %d requisições", n.Load())
	}
	pi := `swagger: "2.0"
info: {title: x, version: "1"}
paths:
  /a: {$ref: 'outro.yaml#/a'}
`
	if _, err := Load(writeSpec(t, pi)); err == nil || !strings.Contains(err.Error(), "outro.yaml#/a") {
		t.Errorf("path item externo: %v", err)
	}
}

// redirecionar serve api.yaml e x.yaml; /a/x.yaml redireciona para to.
func redirecionar(t *testing.T, api, to string) *httptest.Server {
	t.Helper()
	x := "X: {type: string}\ncomponents: {schemas: {X: {type: string}}}\n"
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/a/api.yaml":
			w.Write([]byte(api))
		case "/a/x.yaml":
			http.Redirect(w, r, to, http.StatusFound)
		case "/a/y.yaml", "/b/x.yaml":
			w.Write([]byte(x))
		default:
			http.NotFound(w, r)
		}
	}))
}

// SPEC-007-42: $ref redirecionado para outra pasta recusado, com a
// referência e o destino; para a mesma pasta, aceito. Na 3.x e no 2.0.
func TestRefRedirecionado(t *testing.T) {
	apis := map[string]string{
		"3.x": "openapi: 3.0.3\ninfo: {title: x, version: \"1\"}\npaths:\n  /a:\n    get:\n      responses:\n        \"200\": {description: ok, content: {application/json: {schema: {$ref: 'x.yaml#/components/schemas/X'}}}}\n",
		"2.0": "swagger: \"2.0\"\ninfo: {title: x, version: \"1\"}\npaths:\n  /a:\n    get:\n      responses:\n        \"200\": {description: ok, schema: {$ref: 'x.yaml#/X'}}\n",
	}
	for v, api := range apis {
		s := redirecionar(t, api, "/b/x.yaml")
		_, err := Load(s.URL + "/a/api.yaml")
		if err == nil || !strings.Contains(err.Error(), "/a/x.yaml") || !strings.Contains(err.Error(), "/b/x.yaml") || !strings.Contains(err.Error(), "another directory") {
			t.Errorf("%s outra pasta: %v", v, err)
		}
		s.Close()
		s = redirecionar(t, api, "/a/y.yaml")
		if _, err := Load(s.URL + "/a/api.yaml"); err != nil {
			t.Errorf("%s mesma pasta: %v", v, err)
		}
		s.Close()
	}
}

// SPEC-007-40: referências externas com o mesmo nome internalizado ficam
// todas, e nenhuma operação muda de schema.
func TestInternalizeSemColisao(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "defs.yaml"), []byte(`Pet: {type: object, properties: {a: {type: string}}}
components:
  schemas:
    Pet: {type: object, properties: {b: {type: string}}}
`), 0o600)
	api := `openapi: 3.0.3
info: {title: x, version: "1"}
components:
  schemas:
    defs_Pet: {type: object, properties: {raiz: {type: string}}}
paths:
  /a:
    get:
      responses:
        "200": {description: ok, content: {application/json: {schema: {$ref: 'defs.yaml#/Pet'}}}}
  /b:
    get:
      responses:
        "200": {description: ok, content: {application/json: {schema: {$ref: 'defs.yaml#/components/schemas/Pet'}}}}
  /c:
    get:
      responses:
        "200": {description: ok, content: {application/json: {schema: {$ref: '#/components/schemas/defs_Pet'}}}}
  /d:
    get:
      responses:
        "200": {description: ok, content: {application/json: {schema: {$ref: 'defs.yaml#/Pet'}}}}
`
	p := filepath.Join(dir, "api.yaml")
	os.WriteFile(p, []byte(api), 0o600)
	_, snap := mustRead(t, p)
	doc, err := LoadSnapshot(snap)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(doc.Components.Schemas); n != 3 {
		t.Errorf("%d schemas: %v", n, sortedKeys(doc.Components.Schemas))
	}
	prop := func(path string) string {
		s := mustFind(t, doc, "GET "+path).Op.Responses.Value("200").Value.Content["application/json"].Schema.Value
		return strings.Join(sortedKeys(s.Properties), ",")
	}
	for path, want := range map[string]string{"/a": "a", "/b": "b", "/c": "raiz", "/d": "a"} {
		if got := prop(path); got != want {
			t.Errorf("%s: %q, esperava %q", path, got, want)
		}
	}
}

// SPEC-007-24 e 27: formData não herda um consumes global sem tipo de
// formulário; com tipo de formulário, herda.
func TestSwagger2FormDataConsumesGlobal(t *testing.T) {
	const ops = `paths:
  /arq: {post: {parameters: [{name: a, in: formData, type: file}], responses: {200: {description: ok}}}}
  /txt: {post: {parameters: [{name: a, in: formData, type: string}], responses: {200: {description: ok}}}}
  /json: {post: {parameters: [{name: b, in: body, schema: {type: object}}], responses: {200: {description: ok}}}}
`
	casos := []struct {
		consumes        string
		arq, txt, jsonT string
	}{
		{"[application/json]", "multipart/form-data", "application/x-www-form-urlencoded", "application/json"},
		{"[application/json, multipart/form-data]", "application/json,multipart/form-data", "application/json,multipart/form-data", "application/json,multipart/form-data"},
	}
	for _, c := range casos {
		doc, err := Load(writeSpec(t, "swagger: \"2.0\"\ninfo: {title: x, version: \"1\"}\nhost: h\nconsumes: "+c.consumes+"\n"+ops))
		if err != nil {
			t.Fatal(err)
		}
		for path, want := range map[string]string{"/arq": c.arq, "/txt": c.txt, "/json": c.jsonT} {
			op, err := Find(doc, "POST "+path)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(sortedKeys(op.Op.RequestBody.Value.Content), ","); got != want {
				t.Errorf("consumes %s, %s: %s, esperava %s", c.consumes, path, got, want)
			}
		}
	}
}

// SPEC-007-14: $ref externo dentro de additionalProperties (direto, nos
// itens e nas propriedades de um schema inline) e nos headers de resposta
// também é juntado; o $ref local ali também resolve.
func TestSwagger2JuntaAdditionalEHeaders(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "x.yaml"), []byte(`definitions:
  Item: {type: object, properties: {n: {type: integer}}}
  Nota: {type: string}
  Id: {type: integer}
`), 0o600)
	api := filepath.Join(dir, "api.yaml")
	os.WriteFile(api, []byte(`swagger: "2.0"
info: {title: x, version: "1"}
host: h
definitions:
  Mapa: {type: object, additionalProperties: {$ref: 'x.yaml#/definitions/Item'}}
  Fundo: {type: object, additionalProperties: {type: array, items: {$ref: 'x.yaml#/definitions/Nota'}}}
  Fundo2: {type: object, additionalProperties: {type: object, properties: {a: {$ref: 'x.yaml#/definitions/Nota'}, b: {$ref: '#/definitions/Mapa'}}}}
paths:
  /m:
    get:
      responses:
        200:
          description: ok
          schema: {$ref: '#/definitions/Mapa'}
          headers:
            X-Ids: {type: array, items: {$ref: 'x.yaml#/definitions/Id'}}
`), 0o600)
	doc, snap := mustRead(t, api)
	if strings.Contains(string(snap), "x.yaml") {
		t.Errorf("instantâneo com referência externa: %s", snap)
	}
	s := doc.Components.Schemas
	for _, n := range []string{"Item", "Nota", "Id"} {
		if s[n] == nil {
			t.Errorf("%s não foi juntado: %v", n, sortedKeys(s))
		}
	}
	if ap := s["Mapa"].Value.AdditionalProperties.Schema; ap == nil || ap.Value == nil || ap.Value.Properties["n"] == nil {
		t.Errorf("additionalProperties: %+v", ap)
	}
	props := s["Fundo2"].Value.AdditionalProperties.Schema.Value.Properties
	if props["a"].Value != s["Nota"].Value || props["b"].Value != s["Mapa"].Value {
		t.Errorf("propriedades dentro de additionalProperties: %+v", props)
	}
	if strings.Contains(string(snap), "components") {
		t.Error("instantâneo 2.0 com ref da 3.x")
	}
	if _, err := LoadSnapshot(snap); err != nil {
		t.Errorf("instantâneo não abre: %v", err)
	}
}

// SPEC-019-22: o allowEmptyValue de in: query vai para o parâmetro
// convertido (inline, $ref de #/parameters e path item), não só o schema.
func TestSwagger2AllowEmptyValue(t *testing.T) {
	doc, _ := mustRead(t, "../../testdata/query-allow-swagger2.yaml")
	o := mustFind(t, doc, "e")
	for _, p := range o.Params {
		if want := p.Value.Name != "i0"; p.Value.AllowEmptyValue != want {
			t.Errorf("%s: allowEmptyValue %v, quer %v", p.Value.Name, p.Value.AllowEmptyValue, want)
		}
	}
	if len(o.Params) != 8 {
		t.Errorf("parâmetros: %d", len(o.Params))
	}
}
