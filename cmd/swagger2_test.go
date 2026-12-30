package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/files"
	"github.com/0xHackerSpace/gh-openapi/internal/keystore"
	"github.com/0xHackerSpace/gh-openapi/internal/registry"
)

const (
	sw2YAML  = "../testdata/swagger2.yaml"
	sw2JSON  = "../testdata/swagger2.json"
	sw2Split = "../testdata/swagger2-split"
	sw2Unico = "../testdata/swagger2-split-unico.yaml"
	sw2Ruim  = "../testdata/swagger2-ruim/"
	sentSw2  = "SENTINELA-sw2-91d4"
)

// registraSw2 registra a fixture 2.0 como api, com as chamadas indo para um
// alvo que grava as requisições.
func registraSw2(t *testing.T, api string) *upAlvo {
	t.Helper()
	isolate(t)
	a := novoUpAlvo(t)
	mustRun(t, "api", "add", api, sw2YAML, "--server", a.URL)
	return a
}

// SPEC-007-01, 02, 07, 08: registro, listagem e uso direto em YAML e JSON,
// por arquivo e por URL; a versão é a publicada; basePath em toda URL.
func TestSwagger2CLIRegistroEUso(t *testing.T) {
	isolate(t)
	out := mustRun(t, "api", "add", "loja", sw2YAML)
	contem(t, out, "OpenAPI:      swagger 2.0", "Loja 2.0", "1.2.3", "Operations:   21", "https://loja.example/api/v1 (servers)", "Validation warnings (1 of 1")
	for _, o := range []string{out, mustRun(t, "api", "list"), mustRun(t, "api", "show", "loja")} {
		if strings.Contains(o, "3.0.3") {
			t.Errorf("versão convertida na saída: %q", o)
		}
	}
	contem(t, mustRun(t, "api", "show", "loja"), "swagger 2.0")
	contem(t, mustRun(t, "call", "loja", "getPet", "-p", "petId=7", "--dry-run"), "GET https://loja.example/api/v1/pets/7")

	o := novaOrigem(t, sw2JSON)
	jsonURL := o.URL + "/spec/openapi.json"
	for _, src := range []string{sw2YAML, sw2JSON, jsonURL, "loja"} {
		list := mustRun(t, "list", src)
		contem(t, list, "listPets", "HEAD /pets", "OPTIONS /pets", "uploadFoto")
		contem(t, mustRun(t, "show", src, "createPet"), "POST /pets", "application/json")
	}
	// sem host: por URL, origem + basePath; por arquivo, pede --server
	contem(t, mustRun(t, "call", jsonURL, "getPet", "-p", "petId=7", "--dry-run"), "GET "+o.URL+"/api/v1/pets/7")
	if _, err := run(t, "call", sw2JSON, "getPet", "-p", "petId=7", "--dry-run"); err == nil || !strings.Contains(err.Error(), "--server") {
		t.Errorf("JSON por arquivo sem --server: %v", err)
	}
	if _, err := run(t, "api", "add", "semhost", sw2JSON); err == nil || !strings.Contains(err.Error(), "--server") {
		t.Errorf("api add sem host por arquivo: %v", err)
	}
	contem(t, mustRun(t, "api", "add", "porurl", jsonURL), "swagger 2.0", o.URL+"/api/v1 (from source)")
	// sem basePath, sem prefixo
	semBase := arquivo(t, "swagger: \"2.0\"\ninfo: {title: x, version: \"1\"}\nhost: h.example\nschemes: [https]\npaths:\n  /a:\n    get:\n      responses:\n        \"200\": {description: ok}\n")
	contem(t, mustRun(t, "call", semBase, "GET /a", "--dry-run"), "GET https://h.example/a")
	contem(t, mustRun(t, "help"), "Swagger 2.0, OpenAPI 3.0 or 3.1")
}

// SPEC-007-05: fixture ruim não cria nem altera registro.
func TestSwagger2CLIRuim(t *testing.T) {
	isolate(t)
	mustRun(t, "api", "add", "loja", sw2YAML)
	before := regFile(t, "loja")
	for _, f := range []string{"host-esquema.yaml", "dois-body.yaml", "body-formdata.yaml", "swagger12.yaml", "host-credencial.yaml"} {
		for _, args := range [][]string{{"api", "add", "nova", sw2Ruim + f}, {"api", "add", "loja", sw2Ruim + f, "--force", "--yes"}} {
			out, err := run(t, args...)
			if err == nil || strings.Contains(err.Error(), "goroutine") || strings.Contains(out+err.Error(), "senha-sentinela") {
				t.Errorf("%v: %q %v", args, out, err)
			}
		}
	}
	if _, err := registry.Get("nova"); err == nil {
		t.Error("registro criado")
	}
	if string(regFile(t, "loja")) != string(before) {
		t.Error("registro alterado")
	}
}

// SPEC-007-16, 34: nomes de comando e tool pela SPEC-002 e 004, apelido e
// anotações pelo método.
func TestSwagger2NomesEMCP(t *testing.T) {
	registraSw2(t, "loja")
	want := map[string]string{
		"listPets": "pets list", "createPet": "pets create", "HEAD /pets": "pets head", "OPTIONS /pets": "pets options",
		"getPet": "pets get", "updatePet": "pets update", "patchPet": "pets patch", "deletePet": "pets delete",
		"uploadFoto": "pets foto create", "uploadAnexo": "pets anexo create", "uploadMisto": "pets misto create",
		"enviarFormulario": "formulario create", "enviarFormularioMultipart": "formulario-multipart create",
		"listas": "listas get", "formListas": "formlistas create", "enviarBinario": "binario create",
		"enviarBinario2": "binario2 create", "enviarXML": "xml create", "paginaPets": "pagina list",
		"relatorio": "relatorio get", "listSegredos": "segredos get",
	}
	tools := map[string]bool{}
	for id, cmd := range want {
		tool := strings.NewReplacer(" ", "_", "-", "_").Replace(cmd)
		tools[tool] = true
		contem(t, mustRun(t, "show", "loja", id), "Command: gh openapi loja "+cmd, "MCP tool: "+tool)
	}
	os.WriteFile(registry.AliasFile("loja"), []byte("bichos = listPets\n"), 0o600)
	contem(t, mustRun(t, "show", "loja", "listPets"), "Command: gh openapi loja bichos", "MCP tool: bichos")
	os.Remove(registry.AliasFile("loja"))

	cs, _ := servir(t, "loja")
	ts := nomesDasTools(t, cs)
	if len(ts) != len(tools) {
		t.Errorf("%d tools, esperava %d", len(ts), len(tools))
	}
	for name := range tools {
		if ts[name] == nil {
			t.Errorf("sem a tool %s", name)
		}
	}
	for name, ro := range map[string]bool{"pets_list": true, "pets_head": true, "pets_options": true, "pets_create": false} {
		if a := ts[name].Annotations; a == nil || a.ReadOnlyHint != ro {
			t.Errorf("%s: readOnly %+v", name, a)
		}
	}
	for _, name := range []string{"pets_delete", "pets_update", "pets_patch"} {
		if a := ts[name].Annotations; a == nil || a.DestructiveHint == nil || !*a.DestructiveHint {
			t.Errorf("%s: destructive %+v", name, a)
		}
	}
}

// mesmo diz se duas requisições gravadas são equivalentes: método, URI,
// headers (fora o separador do multipart e o tamanho) e corpo ou partes.
func mesmo(t *testing.T, what string, a, b pedido) {
	t.Helper()
	ha, hb := a.Header.Clone(), b.Header.Clone()
	for _, h := range []http.Header{ha, hb} {
		if strings.HasPrefix(h.Get("Content-Type"), "multipart/form-data") {
			h.Set("Content-Type", "multipart/form-data")
		}
		h.Del("Content-Length")
	}
	if a.Method != b.Method || a.URI != b.URI || !reflect.DeepEqual(ha, hb) || !reflect.DeepEqual(a.Parts, b.Parts) || !jsonIgual(a.Body, b.Body) {
		t.Errorf("%s: requisições diferentes\n%+v\n%+v", what, a, b)
	}
}

// SPEC-007-18, 20, 23, 35: gerado, call e tool mandam requisições
// equivalentes: corpo JSON, upload formData e listas.
func TestSwagger2Equivalencia(t *testing.T) {
	a := registraSw2(t, "loja")
	dir := t.TempDir()
	foto := arq(t, dir, "foto.png", conteudo)
	d, err := files.NewDirs([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	cs, _ := servirUp(t, "loja", d)
	casos := []struct {
		what      string
		gen, call []string
		tool      string
		args      string
	}{
		{"corpo JSON",
			[]string{"loja", "pets", "create", "--nome", "rex", "--status", "vendido", "-f", "tag=null"},
			[]string{"call", "loja", "createPet", "-f", "nome=rex", "-f", "status=vendido", "-f", "tag=null"},
			"pets_create", `{"body":{"nome":"rex","status":"vendido","tag":null}}`},
		{"upload formData",
			[]string{"loja", "pets", "foto", "create", "--pet-id", "3", "--arquivo", foto, "--nota", "oi", "--apelido", "rex"},
			[]string{"call", "loja", "uploadFoto", "-p", "petId=3", "-f", "arquivo=@" + foto, "-f", "nota=oi", "-f", "apelido=rex"},
			"pets_foto_create", `{"petId":3,"body":{"arquivo":"foto.png","nota":"oi","apelido":"rex"}}`},
		{"listas",
			[]string{"loja", "listas", "get", "--ids", "1", "--ids", "2", "--csv", "a", "--csv", "b", "--ssv", "c", "--ssv", "d", "--tsv", "1", "--tsv", "2", "--pipes", "3", "--pipes", "4", "--x-ids", "p", "--x-ids", "q"},
			// call: -p repetido acumula; um valor já juntado também vale
			[]string{"call", "loja", "listas", "-p", "ids=1", "-p", "ids=2", "-p", "csv=a,b", "-p", "ssv=c d", "-p", "tsv=1\t2", "-p", "pipes=3", "-p", "pipes=4", "-p", "X-Ids=p|q"},
			"listas_get", `{"ids":[1,2],"csv":["a","b"],"ssv":["c","d"],"tsv":[1,2],"pipes":[3,4],"X-Ids":["p","q"]}`},
		{"multi",
			[]string{"loja", "listas", "get", "--ids", "1", "--multi", "a", "--multi", "b"},
			[]string{"call", "loja", "listas", "-p", "ids=1", "-p", "multi=a", "-p", "multi=b"},
			"listas_get", `{"ids":[1],"multi":["a","b"]}`},
		{"lista do path item",
			[]string{"loja", "listas", "get", "--ids", "1", "--nivel", "a", "--nivel", "b"},
			[]string{"call", "loja", "listas", "-p", "ids=1", "-p", "nivel=a", "-p", "nivel=b"},
			"listas_get", `{"ids":[1],"nivel":["a","b"]}`},
		{"formData listas",
			[]string{"loja", "formlistas", "create", "-f", `csv=["a","b"]`, "-f", `multi=["x","y"]`, "-f", `tsv=["c","d"]`},
			[]string{"call", "loja", "formListas", "-f", `csv=["a","b"]`, "-f", `multi=["x","y"]`, "-f", `tsv=["c","d"]`},
			"formlistas_create", `{"body":{"csv":["a","b"],"multi":["x","y"],"tsv":["c","d"]}}`},
	}
	for _, c := range casos {
		out := mustRun(t, c.gen...)
		semConteudo(t, c.what, out)
		gen := a.last()
		if c.call != nil {
			mustRun(t, c.call...)
			mesmo(t, c.what+" (call)", gen, a.last())
		}
		text, isErr := chamarTool(t, cs, c.tool, json.RawMessage(c.args))
		if isErr {
			t.Fatalf("%s: tool: %s", c.what, text)
		}
		semConteudo(t, c.what+" (tool)", text)
		mesmo(t, c.what+" (tool)", gen, a.last())
	}
	// escalar repetido no call: vale o último, como antes (38)
	mustRun(t, "call", "loja", "getPet", "-p", "petId=1", "-p", "petId=2")
	if u := a.last().URI; !strings.HasSuffix(u, "/pets/2") {
		t.Errorf("escalar repetido: %s", u)
	}
	mustRun(t, "call", "loja", "formListas", "-f", `csv=["a","b"]`, "-f", `multi=["x","y"]`, "-f", `tsv=["c","d"]`)
	if got := a.last().Parts; strings.Join(got, ",") != "csv|||a,b,multi|||x,multi|||y,tsv|||c\td" {
		t.Errorf("partes das listas: %v", got)
	}
	l := pedido{}
	mustRun(t, "loja", "listas", "get", "--ids", "1", "--ids", "2", "--csv", "a", "--csv", "b", "--ssv", "c", "--ssv", "d", "--tsv", "1", "--tsv", "2", "--pipes", "3", "--pipes", "4", "--x-ids", "p", "--x-ids", "q")
	l = a.last()
	if l.URI != "/listas/1,2?csv=a,b&pipes=3%7C4&ssv=c%20d&tsv=1%092" || l.Header.Get("X-Ids") != "p|q" {
		t.Errorf("URL das listas: %s %q", l.URI, l.Header.Get("X-Ids"))
	}
	// corpo inválido recusado nas três, sem envio
	n := a.n()
	if _, err := run(t, "loja", "pets", "create", "--nome", "rex", "--status", "perdido"); err == nil {
		t.Error("gerado aceitou enum inválido")
	}
	if _, err := run(t, "call", "loja", "createPet", "--input", arq(t, dir, "c.json", `{"status":"vendido"}`)); err == nil {
		t.Error("call aceitou corpo sem nome")
	}
	if text, isErr := chamarTool(t, cs, "pets_create", map[string]any{"body": map[string]any{"nome": 1}}); !isErr {
		t.Errorf("tool aceitou: %s", text)
	}
	if a.n() != n {
		t.Errorf("inválido enviado: %d", a.n()-n)
	}
}

// SPEC-007-23, 25, 27: upload pela SPEC-006 e formData sem arquivo recusado
// nas três interfaces, com o formato na ajuda e no show.
func TestSwagger2UploadERecusas(t *testing.T) {
	a := registraSw2(t, "loja")
	dir := t.TempDir()
	foto := arq(t, dir, "foto.png", conteudo)
	n := a.n()
	out := mustRun(t, "loja", "pets", "foto", "create", "--pet-id", "1", "--arquivo", foto, "--dry-run")
	contem(t, out, "Body: multipart/form-data", "field arquivo: file "+foto)
	semConteudo(t, "--dry-run", out)
	big := arq(t, dir, "big.bin", strings.Repeat("x", 2<<20))
	if _, err := run(t, "loja", "pets", "foto", "create", "--pet-id", "1", "--arquivo", big, "--max-upload", "1"); err == nil || !strings.Contains(err.Error(), "per-call limit is 1 MiB") {
		t.Errorf("teto: %v", err)
	}
	if _, err := run(t, "loja", "pets", "foto", "create", "--pet-id", "1", "--nota", "oi"); err == nil || !strings.Contains(err.Error(), "arquivo") {
		t.Errorf("arquivo obrigatório: %v", err)
	}
	if _, err := run(t, "loja", "pets", "foto", "create", "--pet-id", "1", "--arquivo", foto, "--apelido", "REX"); err == nil || !strings.Contains(err.Error(), "apelido") {
		t.Errorf("campo de texto inválido: %v", err)
	}
	if a.n() != n {
		t.Errorf("enviado: %d", a.n()-n)
	}
	a.mu.Lock()
	a.redir = a.URL + "/outro"
	a.mu.Unlock()
	_, err := run(t, "loja", "pets", "foto", "create", "--pet-id", "1", "--arquivo", foto)
	if err == nil || !strings.Contains(err.Error(), "redirected the upload") || a.n() != n+1 {
		t.Errorf("redirect: %v (%d)", err, a.n()-n)
	}
	a.mu.Lock()
	a.redir = ""
	a.mu.Unlock()

	// formData sem arquivo: urlencoded, enviado (SPEC-017-34)
	n = a.n()
	for _, args := range [][]string{
		{"loja", "formulario", "create", "-f", "nome=x"},
		{"call", "loja", "enviarFormulario", "-f", "nome=x"},
	} {
		if _, err := run(t, args...); err != nil {
			t.Errorf("%v: %v", args, err)
		}
	}
	cs, _ := servir(t, "loja")
	if text, isErr := chamarTool(t, cs, "formulario_create", map[string]any{"body": map[string]any{"nome": "x"}}); isErr {
		t.Errorf("tool: %s", text)
	}
	desc := nomesDasTools(t, cs)["formulario_create"].Description
	contem(t, desc, "Body application/x-www-form-urlencoded: give the fields as an object")
	if strings.Contains(desc, "unsupported format") {
		t.Errorf("descrição: %s", desc)
	}
	if a.n() != n+3 {
		t.Errorf("urlencoded: %d envios, esperava 3", a.n()-n)
	}
	contem(t, mustRun(t, "loja", "formulario", "create", "--help"), "Body (application/x-www-form-urlencoded")
	contem(t, mustRun(t, "show", "loja", "enviarFormulario"), "form-urlencoded (application/x-www-form-urlencoded)")
}

// SPEC-007-29 a 32: login por securityDefinitions, envio pelo security e
// sigilo da credencial.
func TestSwagger2Login(t *testing.T) {
	isolate(t)
	chaveiro(t)
	srv := novoGravado(t)
	errOut := capturaStderr(t)
	mustRun(t, "api", "add", "loja", sw2YAML, "--server", srv.URL)
	entrada(t, sentSw2)
	if _, err := run(t, "api", "login", "loja"); err == nil || !strings.Contains(err.Error(), "--scheme") {
		t.Errorf("vários esquemas sem --scheme: %v", err)
	}
	for _, s := range []string{"basico", "chave_query"} {
		entrada(t, sentSw2)
		out, err := run(t, "api", "login", "loja", "--scheme", s)
		if err == nil || !strings.Contains(err.Error(), "is not sent by this extension") {
			t.Errorf("%s: %v", s, err)
		}
		semSentinela(t, s, out)
	}
	// apiKey em header: valor puro (o prefixo é parte do valor)
	entrada(t, "token "+sentSw2)
	out := mustRun(t, "api", "login", "loja", "--scheme", "token")
	contem(t, out, "scheme token")
	contem(t, mustRun(t, "api", "status", "loja"), "Scheme:", "token (apikey in Authorization)")
	mustRun(t, "loja", "pets", "get", "--pet-id", "1")
	if got := srv.header("/pets/1", "Authorization"); got != "token "+sentSw2 {
		t.Errorf("apiKey: %q", got)
	}
	// security: [] e security da operação com outro esquema: sem credencial
	mustRun(t, "loja", "pets", "delete", "--pet-id", "1", "--yes")
	mustRun(t, "call", "loja", "listSegredos")
	if a, b := srv.header("/pets/1", "Authorization"), srv.header("/segredos", "Authorization"); a != "" || b != "" {
		t.Errorf("security []/da operação: %q %q", a, b)
	}
	// dry-run mascarado; --server de outra origem não recebe
	dry := mustRun(t, "loja", "pets", "get", "--pet-id", "1", "--dry-run")
	contem(t, dry, "Authorization:", "login")
	outro := novoGravado(t)
	mustRun(t, "loja", "pets", "get", "--pet-id", "1", "--server", outro.URL)
	if got := outro.header("/pets/1", "Authorization"); got != "" {
		t.Errorf("outra origem: %q", got)
	}
	// security da operação com o esquema do login: vai
	entrada(t, sentSw2)
	mustRun(t, "api", "login", "loja", "--scheme", "oauth_senha")
	mustRun(t, "call", "loja", "listSegredos")
	if got := srv.header("/segredos", "Authorization"); got != "Bearer "+sentSw2 {
		t.Errorf("security da operação: %q", got)
	}
	// oauth2, qualquer fluxo: Bearer
	oauth := arquivo(t, `swagger: "2.0"
info: {title: x, version: "1"}
securityDefinitions:
  a: {type: oauth2, flow: implicit, authorizationUrl: "https://auth.example/a", scopes: {}}
  b: {type: oauth2, flow: password, tokenUrl: "https://auth.example/t", scopes: {}}
  c: {type: oauth2, flow: application, tokenUrl: "https://auth.example/t", scopes: {}}
  d: {type: oauth2, flow: accessCode, authorizationUrl: "https://auth.example/a", tokenUrl: "https://auth.example/t", scopes: {}}
security: [{a: []}, {b: []}, {c: []}, {d: []}]
paths:
  /a:
    get:
      responses:
        "200": {description: ok}
`)
	mustRun(t, "api", "add", "oauth", oauth, "--server", srv.URL)
	for _, s := range []string{"a", "b", "c", "d"} {
		entrada(t, sentSw2)
		mustRun(t, "api", "login", "oauth", "--scheme", s)
		srv.reset()
		mustRun(t, "call", "oauth", "GET /a")
		if got := srv.header("/a", "Authorization"); got != "Bearer "+sentSw2 {
			t.Errorf("oauth2 %s: %q", s, got)
		}
	}
	// variável vale sobre o chaveiro, no esquema do security global (token)
	t.Setenv("GH_OPENAPI_TOKEN_LOJA", sentEnv)
	srv.reset()
	mustRun(t, "call", "loja", "listPets")
	if got := srv.header("/pets", "Authorization"); got != sentEnv {
		t.Errorf("variável: %q", got)
	}
	// http fora de loopback: não envia
	mustRun(t, "api", "add", "longe", sw2YAML, "--server", "http://loja.example")
	t.Setenv("GH_OPENAPI_TOKEN_LONGE", sentEnv)
	dry = mustRun(t, "call", "longe", "listPets", "--dry-run")
	if strings.Contains(dry, "Authorization") {
		t.Errorf("http fora de loopback: %q", dry)
	}
	semSentinela(t, "saídas", out, dry, errOut.String(), mustRun(t, "api", "status", "loja"))

	// sem securityDefinitions: bearer
	sem := arquivo(t, "swagger: \"2.0\"\ninfo: {title: x, version: \"1\"}\npaths:\n  /a:\n    get:\n      responses:\n        \"200\": {description: ok}\n")
	mustRun(t, "api", "add", "sem", sem, "--server", srv.URL)
	t.Setenv("GH_OPENAPI_TOKEN_SEM", sentEnv)
	srv.reset()
	mustRun(t, "call", "sem", "GET /a")
	if got := srv.header("/a", "Authorization"); got != "Bearer "+sentEnv {
		t.Errorf("sem securityDefinitions: %q", got)
	}
}

// paginas serve três páginas de /pets (Link) e de /pagina (next).
func paginas(t *testing.T) *httptest.Server {
	t.Helper()
	var mu sync.Mutex
	var s *httptest.Server
	s = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		p := r.URL.Query().Get("p")
		if p == "" {
			p = "1"
		}
		next := map[string]string{"1": "2", "2": "3"}[p]
		switch r.URL.Path {
		case "/pets":
			if next != "" {
				w.Header().Set("Link", fmt.Sprintf(`<%s/pets?p=%s>; rel="next"`, s.URL, next))
			}
			fmt.Fprintf(w, `[{"nome":"p%s"}]`, p)
		case "/pagina":
			nx := "null"
			if next != "" {
				nx = fmt.Sprintf("%q", s.URL+"/pagina?p="+next)
			}
			fmt.Fprintf(w, `{"next":%s,"items":[{"nome":"p%s"}]}`, nx, p)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

// SPEC-007-33: Link em headers e next com a lista: paginável, pelo gerado e
// pela tool.
func TestSwagger2Paginacao(t *testing.T) {
	isolate(t)
	s := paginas(t)
	mustRun(t, "api", "add", "loja", sw2YAML, "--server", s.URL)
	contem(t, mustRun(t, "show", "loja", "listPets"), "Pageable: yes (next page: Link header")
	contem(t, mustRun(t, "show", "loja", "paginaPets"), "Pageable: yes (next page: `next` field")
	capturaStderr(t)
	for _, cmd := range [][]string{{"loja", "pets", "list", "--paginate"}, {"loja", "pagina", "list", "--paginate"}} {
		out := mustRun(t, cmd...)
		contem(t, out, "p1", "p2", "p3")
	}
	cs, _ := servir(t, "loja")
	for _, tool := range []string{"pets_list", "pagina_list"} {
		text, isErr := chamarTool(t, cs, tool, map[string]any{"paginate": true})
		if isErr || !strings.Contains(text, "p3") {
			t.Errorf("%s: %s", tool, text)
		}
	}
}

// saidas junta list, show de cada operação e call --dry-run de uma spec.
func saidas(t *testing.T, src string, ops []string) string {
	t.Helper()
	var b strings.Builder
	b.WriteString(mustRun(t, "list", src))
	for _, id := range ops {
		b.WriteString(mustRun(t, "show", src, id))
	}
	b.WriteString(mustRun(t, "call", src, "createPet", "-f", "nome=rex", "--dry-run"))
	b.WriteString(mustRun(t, "call", src, "listPets", "-p", "limit=3", "--dry-run"))
	return b.String()
}

// SPEC-007-14, 15: a spec dividida tem as mesmas saídas que a num arquivo
// só; registrada, segue igual pelo nome com os arquivos apagados.
func TestSwagger2Dividida(t *testing.T) {
	isolate(t)
	dir := t.TempDir()
	for _, f := range []string{"api.yaml", "defs.yaml", "params.yaml", "responses.yaml"} {
		b, _ := os.ReadFile(filepath.Join(sw2Split, f))
		os.WriteFile(filepath.Join(dir, f), b, 0o600)
	}
	ops := []string{"listAnimais", "enviarBinario", "listNos", "listPets", "createPet", "uploadFoto"}
	split, unico := saidas(t, filepath.Join(dir, "api.yaml"), ops), saidas(t, sw2Unico, ops)
	if split != unico {
		t.Errorf("saídas diferentes:\n%s\n---\n%s", split, unico)
	}
	if _, err := run(t, "call", filepath.Join(dir, "api.yaml"), "createPet", "-f", "nome=muito-longo-demais", "--dry-run"); err == nil {
		t.Error("schema externo não validou o corpo")
	}
	mustRun(t, "api", "add", "div", filepath.Join(dir, "api.yaml"))
	before := saidas(t, "div", ops)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if after := saidas(t, "div", ops); after != before {
		t.Errorf("pelo nome, depois de apagar:\n%s\n---\n%s", before, after)
	}
	cs, _ := servir(t, "div")
	if len(nomesDasTools(t, cs)) != 6 {
		t.Error("tools pelo nome depois de apagar")
	}
	if text, isErr := chamarTool(t, cs, "pets_create", map[string]any{"body": map[string]any{"nome": "muito-longo-demais"}}); !isErr {
		t.Errorf("tool sem validação do schema externo: %s", text)
	}
}

// specSw2 é uma spec 2.0 mínima com host e schemes dados.
func specSw2(host, schemes string) string {
	return fmt.Sprintf("swagger: \"2.0\"\ninfo: {title: x, version: \"1\"}\nhost: %s\nschemes: [%s]\nsecurity: [{t: []}]\nsecurityDefinitions:\n  t: {type: apiKey, in: header, name: Authorization}\npaths:\n  /a:\n    get:\n      responses:\n        \"200\": {description: ok}\n", host, schemes)
}

// SPEC-007-11 (D1): api refresh que muda esquema, host ou porta pede
// confirmação, com ou sem credencial, e apaga a credencial confirmada.
func TestSwagger2RefreshPorOrigem(t *testing.T) {
	isolate(t)
	chaveiro(t)
	for _, c := range []struct{ what, host, schemes string }{
		{"esquema", "h.example", "http"},
		{"host", "outro.example", "https"},
		{"porta", "h.example:8443", "https"},
	} {
		f := newFakeAPI(t, specSw2("h.example", "https"))
		mustRun(t, "api", "add", "r", f.spec(), "--force", "--yes")
		entrada(t, sentSw2)
		mustRun(t, "api", "login", "r")
		f.set(specSw2(c.host, c.schemes), 0)
		before := regFile(t, "r")
		out, err := run(t, "api", "refresh", "r")
		if err == nil || !strings.Contains(err.Error(), "--yes") || !strings.Contains(out, "the base URL origin changes") && !strings.Contains(err.Error(), "the base URL origin changes") {
			t.Errorf("%s sem --yes: %q %v", c.what, out, err)
		}
		if string(regFile(t, "r")) != string(before) {
			t.Errorf("%s: refresh recusado gravou", c.what)
		}
		out = mustRun(t, "api", "refresh", "r", "--yes")
		contem(t, out, "Login credential for r deleted")
		if got, _ := keystore.Load("r"); got != nil {
			t.Errorf("%s: credencial ficou", c.what)
		}
		semSentinela(t, c.what, out)
	}
	// sem credencial e numa 3.x também pergunta (D1 A); sem mudança, não
	f := newFakeAPI(t, apiSpec("1", "https://h.example", 1))
	mustRun(t, "api", "add", "tres", f.spec())
	f.set(apiSpec("1", "http://h.example", 1), 0)
	if _, err := run(t, "api", "refresh", "tres"); err == nil || !strings.Contains(err.Error(), "https://h.example:443 to http://h.example:80") {
		t.Errorf("3.x esquema: %v", err)
	}
	f.set(apiSpec("2", "https://h.example", 1), 0)
	mustRun(t, "api", "refresh", "tres")
}

// Uma tool por operação da spec dividida também anota a versão no handshake
// sem mudar o servidor MCP (SPEC-007-34): as entradas seguem o schema.
func TestSwagger2ToolEntradas(t *testing.T) {
	registraSw2(t, "loja")
	cs, _ := servir(t, "loja")
	ts := nomesDasTools(t, cs)
	in := props(t, ts["listas_get"])
	var names []string
	for k := range in {
		names = append(names, k)
	}
	sort.Strings(names)
	if strings.Join(names, ",") != "X-Ids,ausente,csv,ids,multi,nivel,pipes,ssv,tsv" {
		t.Errorf("entradas: %v", names)
	}
	if fmt.Sprint(in["tsv"].(map[string]any)["type"]) != "array" {
		t.Errorf("tsv: %v", in["tsv"])
	}
}

// SPEC-007-20 e 38 numa 3.1: -p repetido acumula em lista, também com
// type [array, null]; em escalar vale o último.
func TestCallListaRepetida31(t *testing.T) {
	f := filepath.Join(t.TempDir(), "s.yaml")
	os.WriteFile(f, []byte(`openapi: 3.1.0
info: {title: x, version: "1"}
servers: [{url: "https://h.example"}]
paths:
  /x:
    get:
      operationId: x
      parameters:
        - {name: tags, in: query, schema: {type: [array, "null"], items: {type: string}}}
        - {name: n, in: query, schema: {type: string}}
      responses: {"200": {description: ok}}
`), 0o600)
	out := mustRun(t, "call", f, "x", "-p", "tags=a", "-p", "tags=b", "-p", "n=1", "-p", "n=2", "--dry-run")
	if !strings.HasPrefix(out, "GET https://h.example/x?n=2&tags=a&tags=b\n") {
		t.Errorf("dry-run: %s", out)
	}
}

// Lista declarada por allOf ou anyOf também acumula os -p repetidos do call,
// como a flag do comando gerado (SPEC-007-20, #10).
func TestCallListaPorComposicao(t *testing.T) {
	f := filepath.Join(t.TempDir(), "s.yaml")
	if err := os.WriteFile(f, []byte(`openapi: 3.0.3
info: {title: x, version: "1"}
servers: [{url: "https://h.example"}]
paths:
  /x:
    get:
      operationId: x
      parameters:
        - {name: X-All, in: header, schema: {allOf: [{$ref: "#/components/schemas/Tags"}]}}
        - {name: X-Any, in: header, schema: {nullable: true, anyOf: [{$ref: "#/components/schemas/Tags"}]}}
        - {name: X-One, in: header, schema: {allOf: [{type: string}]}}
        - {name: tags, in: query, schema: {allOf: [{$ref: "#/components/schemas/Tags"}]}}
      responses: {"200": {description: ok}}
components:
  schemas:
    Tags: {type: array, items: {type: string}}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{"call", f, "x", "--dry-run"}
	for _, n := range []string{"X-All", "X-Any", "X-One", "tags"} {
		args = append(args, "-p", n+"=a", "-p", n+"=b")
	}
	out := mustRun(t, args...)
	contem(t, out, "GET https://h.example/x?tags=a&tags=b\n", "X-All: a,b\n", "X-Any: a,b\n", "X-One: b\n")
}

// Com explode: false a lista por composição vai num valor só, como a lista
// direta, e todos os itens são validados.
func TestListaPorComposicaoSemExplode(t *testing.T) {
	f := filepath.Join(t.TempDir(), "s.yaml")
	if err := os.WriteFile(f, []byte(`openapi: 3.0.3
info: {title: x, version: "1"}
servers: [{url: "https://h.example"}]
paths:
  /x:
    get:
      operationId: x
      parameters:
        - {name: all, in: query, explode: false, schema: {allOf: [{$ref: "#/components/schemas/Ids"}]}}
        - {name: any, in: query, explode: false, schema: {anyOf: [{$ref: "#/components/schemas/Ids"}]}}
        - {name: ref, in: query, explode: false, schema: {$ref: "#/components/schemas/Ids"}}
      responses: {"200": {description: ok}}
components:
  schemas:
    Ids: {type: array, items: {type: integer}}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"all", "any", "ref"} {
		contem(t, mustRun(t, "call", f, "x", "--dry-run", "-p", n+"=1", "-p", n+"=2"), "/x?"+n+"=1,2\n")
		if out, err := run(t, "call", f, "x", "--dry-run", "-p", n+"=1", "-p", n+"=foo"); err == nil {
			t.Errorf("%s: item inválido aceito: %s", n, out)
		}
	}
}
