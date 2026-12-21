package spec

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

func writeSpec(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "spec.yaml")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadAbre31(t *testing.T) {
	doc, err := Load("../../testdata/openapi31.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if doc.OpenAPIMajorMinor() != "3.1" || len(Operations(doc)) != 2 {
		t.Errorf("versão %q, %d operações", doc.OpenAPI, len(Operations(doc)))
	}
}

func TestLoadRecusaVersao(t *testing.T) {
	cases := map[string]string{
		// SPEC-007-04: 2.0 passou a ser aceito; outro swagger segue recusado
		"swagger 1.2": "swagger: \"1.2\"\ninfo: {title: x, version: \"1\"}\npaths: {}\n",
		"3.2.0":       "openapi: 3.2.0\ninfo: {title: x, version: \"1\"}\npaths: {}\n",
	}
	for want, body := range cases {
		_, err := Load(writeSpec(t, body))
		if err == nil {
			t.Errorf("%s: esperava erro", want)
			continue
		}
		msg := err.Error()
		if !strings.Contains(msg, want) || strings.Contains(msg, "goroutine") || strings.Contains(msg, "panic") {
			t.Errorf("%s: mensagem %q", want, msg)
		}
	}
	if _, err := Load(writeSpec(t, "openapi: 3.0.3\ninfo: {title: x, version: \"1\"}\npaths: {}\n")); err != nil {
		t.Errorf("3.0.3 recusada: %v", err)
	}
}

func TestTypeName(t *testing.T) {
	typed := func(ts ...string) *openapi3.SchemaRef {
		return &openapi3.SchemaRef{Value: &openapi3.Schema{Type: (*openapi3.Types)(&ts)}}
	}
	allOf := func(rs ...*openapi3.SchemaRef) *openapi3.SchemaRef {
		return &openapi3.SchemaRef{Value: &openapi3.Schema{AllOf: rs}}
	}
	str := &openapi3.SchemaRef{Value: &openapi3.Schema{Type: &openapi3.Types{"string"}}}
	null := &openapi3.SchemaRef{Value: &openapi3.Schema{Type: &openapi3.Types{"null"}}}
	two := typed("string", "integer")
	cases := []struct {
		name string
		in   *openapi3.SchemaRef
		want string
	}{
		{"nil", nil, ""},
		{"simples", str, "string"},
		{"lista", &openapi3.SchemaRef{Value: &openapi3.Schema{Type: &openapi3.Types{"string", "null"}}}, "string|null"},
		{"anyOf", &openapi3.SchemaRef{Value: &openapi3.Schema{AnyOf: openapi3.SchemaRefs{str, null}}}, "string|null"},
		{"oneOf", &openapi3.SchemaRef{Value: &openapi3.Schema{OneOf: openapi3.SchemaRefs{null, str}}}, "null|string"},
		{"aninhado", &openapi3.SchemaRef{Value: &openapi3.Schema{AnyOf: openapi3.SchemaRefs{
			{Value: &openapi3.Schema{OneOf: openapi3.SchemaRefs{str}}}, null}}}, "string|null"},
		{"sem tipo", &openapi3.SchemaRef{Value: &openapi3.Schema{}}, ""},
		{"allOf", allOf(str), "string"},
		{"allOf com parte sem tipo", allOf(&openapi3.SchemaRef{Value: &openapi3.Schema{Description: "x"}}, str), "string"},
		{"allOf cruza os tipos", allOf(typed("string", "null"), typed("string", "integer")), "string"},
		{"allOf integer e number", allOf(typed("number", "null"), typed("integer", "null")), "integer|null"},
		{"allOf nullable", &openapi3.SchemaRef{Value: &openapi3.Schema{Nullable: true, AllOf: openapi3.SchemaRefs{str}}}, "string|null"},
		{"schema repetido em anyOf e allOf", &openapi3.SchemaRef{Value: &openapi3.Schema{AnyOf: openapi3.SchemaRefs{allOf(two, str), two}}}, "string|integer"},
		{"allOf com parte repetida depois", allOf(&openapi3.SchemaRef{Value: &openapi3.Schema{AnyOf: openapi3.SchemaRefs{str, null}}}, str), "string"},
		{"allOf com parte repetida", allOf(str, &openapi3.SchemaRef{Value: &openapi3.Schema{AnyOf: openapi3.SchemaRefs{str, null}}}), "string"},
	}
	for _, c := range cases {
		if got := TypeName(c.in); got != c.want {
			t.Errorf("%s: %q, esperava %q", c.name, got, c.want)
		}
	}
}

func TestWarnings(t *testing.T) {
	ctx := context.Background()
	doc, err := Load("../../testdata/openapi31.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if ws, total := Warnings(ctx, doc); len(ws) == 0 || total != len(ws) {
		t.Errorf("esperava ao menos um aviso: %q %d", ws, total)
	}

	// 7 caminhos, cada um com um exemplo inválido (a biblioteca junta erros por caminho).
	var b strings.Builder
	b.WriteString("openapi: 3.0.3\ninfo: {title: x, version: \"1\"}\npaths:\n")
	for i := range 7 {
		fmt.Fprintf(&b, "  /x%d:\n    get:\n      parameters:\n        - {name: p, in: query, schema: {type: integer}, example: abc}\n      responses: {\"200\": {description: ok}}\n", i)
	}
	doc, err = Load(writeSpec(t, b.String()))
	if err != nil {
		t.Fatal(err)
	}
	ws, total := Warnings(ctx, doc)
	if len(ws) != 5 || total != 7 {
		t.Fatalf("esperava 5 de 7, veio %d de %d: %q", len(ws), total, ws)
	}
	for _, w := range ws {
		if strings.Contains(w, "\n") {
			t.Errorf("aviso com mais de uma linha: %q", w)
		}
	}
}

// refSpec é uma spec com uma operação cuja resposta aponta para ref.
func refSpec(ref string) string {
	return `openapi: 3.1.0
info: {title: x, version: "1"}
paths:
  /pets:
    get:
      operationId: listPets
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema:
                $ref: '` + ref + `'
`
}

const petSchema = "Pet:\n  type: object\n  properties:\n    name: {type: string}\n"

// serve publica arquivos em memória e registra os caminhos pedidos e se
// algum pedido chegou com Authorization.
type serve struct {
	*httptest.Server
	files map[string]string
	paths []string
	auth  bool
}

func newServe(t *testing.T, files map[string]string) *serve {
	s := &serve{files: files}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.paths = append(s.paths, r.URL.Path)
		if r.Header.Get("Authorization") != "" {
			s.auth = true
		}
		body, ok := s.files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(body))
	}))
	t.Cleanup(s.Close)
	return s
}

func TestReadRemotaRecusaForaDaOrigem(t *testing.T) {
	t.Setenv("GH_TOKEN", "tok-falso")
	sentinela := filepath.Join(t.TempDir(), "sentinela.yaml")
	os.WriteFile(sentinela, []byte(petSchema), 0o600)
	outro := newServe(t, map[string]string{"/pet.yaml": petSchema})

	for name, ref := range map[string]string{
		"file":       "file://" + sentinela + "#/Pet",
		"outro host": outro.URL + "/pet.yaml#/Pet",
	} {
		src := newServe(t, map[string]string{"/spec.yaml": refSpec(ref)})
		_, _, _, err := Read(src.URL + "/spec.yaml")
		if err == nil || !strings.Contains(err.Error(), "external reference refused") || !strings.Contains(err.Error(), strings.TrimSuffix(ref, "#/Pet")) {
			t.Errorf("%s: esperava recusa com a referência, veio %v", name, err)
		}
		if src.auth {
			t.Errorf("%s: leitura com Authorization", name)
		}
	}
	if len(outro.paths) != 0 {
		t.Errorf("outro host recebeu %v", outro.paths)
	}

	// Caminho absoluto numa spec remota: a biblioteca o trata como arquivo, e
	// a política recusa antes de ler o disco, apontando a referência.
	src := newServe(t, map[string]string{"/spec.yaml": refSpec(sentinela + "#/Pet")})
	_, _, _, err := Read(src.URL + "/spec.yaml")
	if err == nil || !strings.Contains(err.Error(), "external reference refused: "+sentinela) {
		t.Errorf("caminho absoluto: esperava recusa com a referência, veio %v", err)
	}
	if len(src.paths) != 1 {
		t.Errorf("caminho absoluto: requisições inesperadas %v", src.paths)
	}
}

func TestReadRemotaMesmaOrigemEInstantaneo(t *testing.T) {
	src := newServe(t, map[string]string{
		"/api/spec.yaml":        refSpec("schemas/pet.yaml#/Pet"),
		"/api/schemas/pet.yaml": petSchema,
	})
	doc, data, _, err := Read(src.URL + "/api/spec.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if src.auth {
		t.Error("leitura com Authorization")
	}
	src.Close()
	snap, err := LoadSnapshot(data)
	if err != nil {
		t.Fatalf("instantâneo não abre com a origem fechada: %v", err)
	}
	if len(Operations(snap)) != len(Operations(doc)) {
		t.Errorf("operações: %d, esperava %d", len(Operations(snap)), len(Operations(doc)))
	}
}

func TestSameOrigin(t *testing.T) {
	a, _ := url.Parse("https://api.σ.example/spec.yaml")
	for u, want := range map[string]bool{
		"https://API.σ.example:443/x": true,
		"https://api.ς.example/x":     false, // outro nome IDNA; EqualFold os iguala
		"http://api.σ.example/x":      false,
	} {
		if b, _ := url.Parse(u); sameOrigin(a, b) != want {
			t.Errorf("%s: queria %v", u, want)
		}
	}
}

func TestReadRecusaRedirecionamentoParaOutraOrigem(t *testing.T) {
	outro := newServe(t, map[string]string{"/spec.yaml": refSpec("#/x")})
	src := httptest.NewServer(http.RedirectHandler(outro.URL+"/spec.yaml", http.StatusFound))
	defer src.Close()
	if _, _, _, err := Read(src.URL + "/spec.yaml"); err == nil || !strings.Contains(err.Error(), "redirect refused") {
		t.Errorf("esperava recusa do redirecionamento: %v", err)
	}
	if len(outro.paths) != 0 {
		t.Errorf("outra origem recebeu %v", outro.paths)
	}
}

func TestReadLocal(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "api", "sub"), 0o700)
	os.WriteFile(filepath.Join(dir, "api", "pet.yaml"), []byte(petSchema), 0o600)
	os.WriteFile(filepath.Join(dir, "api", "sub", "pet.yaml"), []byte(petSchema), 0o600)
	os.WriteFile(filepath.Join(dir, "fora.yaml"), []byte(petSchema), 0o600)
	srv := newServe(t, map[string]string{"/pet.yaml": petSchema})

	write := func(ref string) string {
		p := filepath.Join(dir, "api", "spec.yaml")
		os.WriteFile(p, []byte(refSpec(ref)), 0o600)
		return p
	}
	for _, ref := range []string{"pet.yaml#/Pet", "sub/pet.yaml#/Pet"} {
		p := write(ref)
		doc, data, _, err := Read(p)
		if err != nil {
			t.Fatalf("%s: %v", ref, err)
		}
		alvo := filepath.Join(dir, "api", strings.TrimSuffix(ref, "#/Pet"))
		os.Remove(alvo)
		snap, err := LoadSnapshot(data)
		if err != nil || len(Operations(snap)) != len(Operations(doc)) {
			t.Errorf("%s: instantâneo sem o arquivo referenciado: %v", ref, err)
		}
		os.WriteFile(alvo, []byte(petSchema), 0o600)
	}
	for _, ref := range []string{"../fora.yaml#/Pet", srv.URL + "/pet.yaml#/Pet", "file://" + filepath.Join(dir, "fora.yaml") + "#/Pet"} {
		if _, _, _, err := Read(write(ref)); err == nil || !strings.Contains(err.Error(), "external reference refused") {
			t.Errorf("%s: esperava recusa, veio %v", ref, err)
		}
	}
	if len(srv.paths) != 0 {
		t.Errorf("spec local fez requisição: %v", srv.paths)
	}
}

func TestReadSemRefExternaGuardaBytesOriginais(t *testing.T) {
	raw, _ := os.ReadFile("../../testdata/openapi31.yaml")
	_, data, _, err := Read("../../testdata/openapi31.yaml")
	if err != nil || string(data) != string(raw) {
		t.Fatalf("instantâneo difere do original: %v", err)
	}
}

func TestLoadSnapshotRecusaRefExterna(t *testing.T) {
	p := filepath.Join(t.TempDir(), "pet.yaml")
	os.WriteFile(p, []byte(petSchema), 0o600)
	if _, err := LoadSnapshot([]byte(refSpec(p + "#/Pet"))); err == nil {
		t.Error("instantâneo com $ref externo deveria ser recusado")
	}
}

func TestTypeNameCiclico(t *testing.T) {
	s := &openapi3.Schema{}
	s.AnyOf = openapi3.SchemaRefs{{Value: s}, {Value: &openapi3.Schema{Type: &openapi3.Types{"string"}}}}
	s.OneOf = openapi3.SchemaRefs{{Value: &openapi3.Schema{AnyOf: openapi3.SchemaRefs{{Value: s}}}}}
	if got := TypeName(&openapi3.SchemaRef{Value: s}); got != "string" {
		t.Errorf("ciclo: %q", got)
	}
	a := &openapi3.Schema{}
	a.AllOf = openapi3.SchemaRefs{{Value: a}, {Value: &openapi3.Schema{Type: &openapi3.Types{"string"}}}}
	if got := TypeName(&openapi3.SchemaRef{Value: a}); got != "string" {
		t.Errorf("ciclo por allOf: %q", got)
	}
}

func TestReadNaoMostraSenha(t *testing.T) {
	for _, status := range []int{401, 404, 500} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "x", status)
		}))
		u := strings.Replace(srv.URL, "http://", "http://user:s3gr3d0@", 1) + "/spec.json"
		_, _, _, err := Read(u)
		srv.Close()
		if err == nil || strings.Contains(err.Error(), "s3gr3d0") || !strings.Contains(err.Error(), "user:xxxxx@") {
			t.Errorf("%d: %v", status, err)
		}
	}
}

func TestReadResolveContraURLFinal(t *testing.T) {
	src := newServe(t, map[string]string{
		"/novo/spec.yaml": refSpec("pet.yaml#/Pet"),
		"/novo/pet.yaml":  petSchema,
	})
	src.Config.Handler = func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/velho/spec.yaml" {
				http.Redirect(w, r, "/novo/spec.yaml", http.StatusFound)
				return
			}
			next.ServeHTTP(w, r)
		})
	}(src.Config.Handler)
	// /velho/pet.yaml não existe: abrir prova que o $ref resolveu contra /novo.
	_, _, final, err := Read(src.URL + "/velho/spec.yaml")
	if err != nil || final != src.URL+"/novo/spec.yaml" {
		t.Fatalf("redirecionamento na mesma origem: %q %v", final, err)
	}
}

func TestVersaoPatchNaoListado(t *testing.T) {
	raw, _ := os.ReadFile("../../testdata/openapi31.yaml")
	doc, _ := Load("../../testdata/openapi31.yaml")
	_, want := Warnings(context.Background(), doc)
	for _, v := range []string{"3.1.9", "3.0.9"} {
		doc, err := Load(writeSpec(t, strings.Replace(string(raw), "openapi: 3.1.0", "openapi: "+v, 1)))
		if err != nil {
			t.Errorf("%s recusada: %v", v, err)
			continue
		}
		if _, got := Warnings(context.Background(), doc); v == "3.1.9" && got != want {
			t.Errorf("%s: %d avisos, esperava %d como em 3.1.0", v, got, want)
		}
	}
	if _, err := Load(writeSpec(t, "openapi: 3.10.0\ninfo: {title: x, version: \"1\"}\npaths: {}\n")); err == nil {
		t.Error("3.10.0 aceita")
	}
}

func TestEnum(t *testing.T) {
	doc, err := openapi3.NewLoader().LoadFromData([]byte(`openapi: 3.1.0
info: {title: x, version: "1"}
paths: {}
components:
  schemas:
    Dir: {type: string, enum: [asc, desc]}
    Direto: {type: string, enum: [a, b]}
    PorRef: {$ref: '#/components/schemas/Dir'}
    AnyOf:
      anyOf:
        - {$ref: '#/components/schemas/Dir'}
        - {type: "null"}
    OneOf:
      oneOf:
        - {type: integer, enum: [1, 2]}
        - {type: "null"}
    Sem: {type: string}
    AllOf: {allOf: [{$ref: '#/components/schemas/Dir'}]}
    AllOfComum: {allOf: [{enum: [a, b, c]}, {type: string}, {enum: [c, b, d]}]}
    AllOfComDireto: {enum: [a, b], allOf: [{enum: [b, c]}]}
    AllOfSemComum: {allOf: [{enum: [a]}, {enum: [b]}]}
    AllOfRepetido:
      allOf:
        - {$ref: '#/components/schemas/Dir'}
        - anyOf: [{$ref: '#/components/schemas/Dir'}, {enum: [desc, random]}]
`))
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"Direto": "[a b]", "PorRef": "[asc desc]", "AnyOf": "[asc desc]", "OneOf": "[1 2]", "Sem": "[]",
		"AllOf": "[asc desc]", "AllOfComum": "[b c]", "AllOfComDireto": "[b]", "AllOfSemComum": "[a]", "AllOfRepetido": "[asc desc]",
	} {
		if got := fmt.Sprint(Enum(doc.Components.Schemas[name])); got != want {
			t.Errorf("%s: %s, esperava %s", name, got, want)
		}
	}
	if Enum(doc.Components.Schemas["Sem"]) != nil || Enum(nil) != nil {
		t.Error("sem enum deveria dar nil")
	}
	s := &openapi3.Schema{}
	s.AnyOf = openapi3.SchemaRefs{{Value: s}, {Value: &openapi3.Schema{Enum: []any{"x"}}}}
	if got := fmt.Sprint(Enum(&openapi3.SchemaRef{Value: s})); got != "[x]" {
		t.Errorf("ciclo: %s", got)
	}
	s.AnyOf, s.AllOf = nil, s.AnyOf
	if got := fmt.Sprint(Enum(&openapi3.SchemaRef{Value: s})); got != "[x]" {
		t.Errorf("ciclo por allOf: %s", got)
	}
}

func TestJSONMediaType(t *testing.T) {
	for want, types := range map[string][]string{
		"application/json; charset=utf-8": {"application/json; charset=utf-8", "text/plain"},
		"Application/JSON":                {"Application/JSON"},
		"application/vnd.x+json":          {"application/vnd.x+json", "multipart/form-data"},
		"":                                {"multipart/form-data"},
		"x":                               {"*/*", "application/*", "text/json"}, // SPEC-006-39: só no corpo
	} {
		c := openapi3.Content{}
		for _, ty := range types {
			c[ty] = &openapi3.MediaType{}
		}
		if want == "x" {
			want = ""
		}
		if got, _ := JSONMediaType(c); got != want {
			t.Errorf("%v: %q, esperava %q", types, got, want)
		}
	}
}

// nullable da 3.0 aparece como |null no tipo legível (SPEC-004-30).
func TestTypeNameNullable(t *testing.T) {
	doc, err := Load("../../testdata/mcp-30.yaml")
	if err != nil {
		t.Fatal(err)
	}
	s := doc.Components.Schemas["Thing"].Value.Properties
	for k, want := range map[string]string{"note": "string|null", "meta": "object|null", "size": "integer"} {
		if got := TypeName(s[k]); got != want {
			t.Errorf("%s: %q, esperava %q", k, got, want)
		}
	}
	if Line("a\x1b[31m\r\nb") != "a [31m  b" || Text("a\x1b\r\nb") != "a\nb" {
		t.Errorf("Line/Text: %q %q", Line("a\x1b[31m\r\nb"), Text("a\x1b\r\nb"))
	}
	// Bidi, largura zero e tags escondem texto da pessoa e não do agente.
	if s := "a\u202e\u200b\U000e0041\nção"; Line(s) != "a    ção" || Text(s) != "a\nção" {
		t.Errorf("formato em Line/Text: %q %q", Line(s), Text(s))
	}
}

// $defs aninhado ao lado de $ref (issue #35) e $defs direto no componente:
// o que Read aceita reabre por LoadSnapshot com o mesmo schema.
func TestReadDefsReabreDoInstantaneo(t *testing.T) {
	casos := map[string]string{
		"aninhado": `
    C:
      type: object
      properties:
        extra:
          $defs:
            Flag: {type: boolean}
          $ref: '#/components/schemas/C/properties/extra/$defs/Flag'`,
		"direto": `
    C:
      type: object
      $defs:
        Flag: {type: boolean}
      properties:
        extra:
          $ref: '#/components/schemas/C/$defs/Flag'`,
	}
	for nome, schemas := range casos {
		t.Run(nome, func(t *testing.T) {
			p := writeSpec(t, `openapi: 3.1.0
info: {title: t, version: "1"}
servers: [{url: "https://x.example.com"}]
paths:
  /a:
    get:
      operationId: getA
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema: {$ref: '#/components/schemas/C'}
components:
  schemas:`+schemas+"\n")
			_, data, _, err := Read(p)
			if err != nil {
				t.Fatal(err)
			}
			doc, err := LoadSnapshot(data)
			if err != nil {
				t.Fatalf("instantâneo não reabre: %v", err)
			}
			extra := doc.Components.Schemas["C"].Value.Properties["extra"]
			if extra == nil || extra.Value == nil || !extra.Value.Type.Is("boolean") {
				t.Fatalf("extra não resolveu para boolean: %+v", extra)
			}
		})
	}
}

func TestReadLimiteDeTamanho(t *testing.T) {
	old := MaxSpec
	MaxSpec = 1 << 20
	t.Cleanup(func() { MaxSpec = old })
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("openapi: 3.0.3\n" + strings.Repeat("#", int(MaxSpec))))
	}))
	defer srv.Close()
	_, _, _, err := Read(srv.URL + "/spec.yaml")
	if err == nil || !strings.Contains(err.Error(), "larger than the limit of 1 MiB") {
		t.Fatalf("esperava erro de tamanho: %v", err)
	}
}

// components.pathItems (3.1) não gera aviso; outro campo desconhecido em
// components segue acusado, e a spec não muda (#43).
func TestWarningsPathItems31(t *testing.T) {
	src := `openapi: 3.1.0
info: {title: x, version: "1"}
paths:
  /a:
    $ref: '#/components/pathItems/A'
components:
  pathItems:
    A:
      get:
        responses: {"200": {description: ok}}
`
	doc, err := Load(writeSpec(t, src))
	if err != nil {
		t.Fatal(err)
	}
	if ws, _ := Warnings(context.Background(), doc); len(ws) != 0 {
		t.Errorf("aviso falso: %q", ws)
	}
	if doc.Components.Extensions["pathItems"] == nil {
		t.Error("Warnings mudou a spec")
	}
	doc, err = Load(writeSpec(t, src+"  bogus: {}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if ws, _ := Warnings(context.Background(), doc); len(ws) != 1 || !strings.Contains(ws[0], "[bogus]") {
		t.Errorf("esperava só o aviso de bogus: %q", ws)
	}
}

func TestReadErroDeRedirectNaoMostraSenha(t *testing.T) {
	for _, to := range []string{"http://u:s3nha@h.example/x", "http://u:s3nha@h.example:x/"} {
		src := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", to)
			w.WriteHeader(http.StatusFound)
		}))
		_, _, _, err := Read(src.URL + "/spec.yaml")
		src.Close()
		if err == nil || !strings.Contains(err.Error(), "redirect") || strings.Contains(err.Error(), "s3nha") {
			t.Errorf("%s: %v", to, err)
		}
	}
}
