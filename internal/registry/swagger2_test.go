package registry

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

const testdata = "../../testdata/"

// serveFile serve o conteúdo de um arquivo de fixture em /openapi.json.
func serveFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	srv, _ := serveSpec(t, string(b))
	return srv.URL + "/openapi.json"
}

// SPEC-007-02, 06, 07: versão publicada, base pela decisão 2 e avisos.
func TestPrepareSwagger2(t *testing.T) {
	isolate(t)
	e, warnings, total, err := Prepare("loja", testdata+"swagger2.yaml", "")
	if err != nil {
		t.Fatal(err)
	}
	if e.OpenAPI != "swagger 2.0" || e.Base != "https://loja.example/api/v1" || e.BaseFrom != BaseServers || e.Operations != 21 || e.Title != "Loja 2.0" || e.APIVersion != "1.2.3" {
		t.Errorf("registro: %+v", e)
	}
	if total != 1 || len(warnings) != 1 || !strings.Contains(warnings[0], "ordem") {
		t.Errorf("avisos: %d %v", total, warnings)
	}
	// sem host, por URL: origem + basePath
	u := serveFile(t, testdata+"swagger2.json")
	e, _, _, err = Prepare("loja", u, "")
	if err != nil || e.Base != strings.TrimSuffix(u, "/openapi.json")+"/api/v1" || e.BaseFrom != BaseOrigem || e.OpenAPI != "swagger 2.0" {
		t.Errorf("sem host por URL: %+v %v", e, err)
	}
	// sem host, por arquivo: recusada sem --server; com --server, aceita
	if _, _, _, err := Prepare("loja", testdata+"swagger2.json", ""); err == nil || !strings.Contains(err.Error(), "--server") {
		t.Errorf("sem host por arquivo: %v", err)
	}
	if e, _, _, err := Prepare("loja", testdata+"swagger2.json", "https://outra.example/v2"); err != nil || e.Base != "https://outra.example/v2" {
		t.Errorf("--server: %+v %v", e, err)
	}
}

// SPEC-007-09: só ws/wss não vira base, também por URL; host com
// credencial recusado sem a senha na mensagem.
func TestPrepareSwagger2SemBase(t *testing.T) {
	isolate(t)
	for _, src := range []string{testdata + "swagger2-ruim/ws.yaml", serveFile(t, testdata+"swagger2-ruim/ws.yaml")} {
		if _, _, _, err := Prepare("ruim", src, ""); err == nil || !strings.Contains(err.Error(), "ws/wss") || !strings.Contains(err.Error(), "--server") {
			t.Errorf("%s: %v", src, err)
		}
		if e, _, _, err := Prepare("ruim", src, "https://h.example"); err != nil || e.Base != "https://h.example" {
			t.Errorf("%s com --server: %v", src, err)
		}
	}
	_, _, _, err := Prepare("ruim", testdata+"swagger2-ruim/host-credencial.yaml", "")
	if err == nil || strings.Contains(err.Error(), "senha-sentinela") {
		t.Errorf("host com credencial: %v", err)
	}
	if entries, _ := List(); len(entries) != 0 {
		t.Errorf("Prepare gravou: %v", entries)
	}
}

// SPEC-007-07, 41: uso direto por URL tem a base que o registro pela mesma
// URL daria (2.0 sem host e 3.x com servers relativo).
func TestResolveBasePorURL(t *testing.T) {
	isolate(t)
	rel := `openapi: 3.0.3
info: {title: x, version: "1"}
servers: [{url: /api}]
paths: {}
`
	srv, _ := serveSpec(t, rel)
	for _, u := range []string{serveFile(t, testdata+"swagger2.json"), srv.URL + "/openapi.json"} {
		_, base, e, err := Resolve(u)
		if err != nil || e != nil {
			t.Fatal(err)
		}
		reg, _, _, err := Prepare("x", u, "")
		if err != nil || base == "" || base != reg.Base {
			t.Errorf("%s: direto %q, registro %q (%v)", u, base, reg.Base, err)
		}
	}
	// arquivo segue sem base própria: a do primeiro servers, como antes
	if _, base, _, err := Resolve(testdata + "swagger2.yaml"); err != nil || base != "" {
		t.Errorf("arquivo: %q %v", base, err)
	}
	// sem base possível, vazia: o call pede --server
	if _, base, _, err := Resolve(serveFile(t, testdata+"swagger2-ruim/ws.yaml")); err != nil || base != "" {
		t.Errorf("ws por URL: %q %v", base, err)
	}
}

// SPEC-007-44, 45: item de servers que não serve é pulado; sem nenhum
// utilizável, o erro nomeia o item e a variável, nunca a origem calada.
func TestBaseForItensQueNaoServem(t *testing.T) {
	server := func(u string, defaults map[string]string) *openapi3.Server {
		s := &openapi3.Server{URL: u, Variables: map[string]*openapi3.ServerVariable{}}
		for k, v := range defaults {
			s.Variables[k] = &openapi3.ServerVariable{Default: v}
		}
		return s
	}
	doc := func(ss ...*openapi3.Server) *openapi3.T { return &openapi3.T{Servers: ss} }
	src := "https://o.example/docs/openapi.json"

	base, from, err := baseFor(doc(server("/api", nil), server("https://{h}.example", nil)), src, "")
	if err != nil || base != "https://o.example/api" || from != BaseOrigem {
		t.Errorf("relativo e depois sem default: %q %q %v", base, from, err)
	}
	base, _, err = baseFor(doc(server("https://{h}.example", nil), server("https://ok.example/v1", nil)), src, "")
	if err != nil || base != "https://ok.example/v1" {
		t.Errorf("sem default e depois absoluto: %q %v", base, err)
	}
	if _, _, err := baseFor(doc(server("https://{h}.example", nil)), src, ""); err == nil || !strings.Contains(err.Error(), "{h}") {
		t.Errorf("só sem default: %v", err)
	}
	porta := server("https://h.example:{port}", map[string]string{"port": "abc"})
	_, _, err = baseFor(doc(porta), src, "")
	if err == nil || !strings.Contains(err.Error(), "https://h.example:{port}") || !strings.Contains(err.Error(), "--server") {
		t.Errorf("porta inválida única: %v", err)
	}
	base, _, err = baseFor(doc(porta, server("https://ok.example", nil)), src, "")
	if err != nil || base != "https://ok.example" {
		t.Errorf("porta inválida e outro: %q %v", base, err)
	}
	// com credencial no item inválido, a mensagem não traz a senha
	_, _, err = baseFor(doc(server("https://u:s3gr3d0@h.example:{p}", map[string]string{"p": "x"})), src, "")
	if err == nil || strings.Contains(err.Error(), "s3gr3d0") {
		t.Errorf("credencial no item: %v", err)
	}
}

// Issue #65: item que a CLI recusaria em servers de operação (usable,
// SPEC-001-44, 47) também não serve de base: é pulado se há outro
// utilizável; sem nenhum, o erro nomeia o item, diz o motivo e pede
// --server, nunca a origem calada.
func TestBaseForItemRecusadoPorUsable(t *testing.T) {
	doc := func(us ...string) *openapi3.T {
		d := &openapi3.T{}
		for _, u := range us {
			d.Servers = append(d.Servers, &openapi3.Server{URL: u})
		}
		return d
	}
	src := "https://o.example/docs/openapi.json"
	for _, c := range []struct{ url, why string }{
		{"ftp://x.example/api", "only http and https"},
		{"localhost:8080/api", "only http and https"},
		{"api.example.com/v1", "must start with /"},
		{"https://x.example/api?v=1", "query or a fragment"},
	} {
		_, _, err := baseFor(doc(c.url), src, "")
		if err == nil || !strings.Contains(err.Error(), strings.TrimSuffix(c.url, "?v=1")) || strings.Contains(err.Error(), "?v=1") || !strings.Contains(err.Error(), c.why) || !strings.Contains(err.Error(), "--server") {
			t.Errorf("%s sozinho: %v", c.url, err)
		}
		if base, from, err := baseFor(doc(c.url, "/api"), src, ""); err != nil || base != "https://o.example/api" || from != BaseOrigem {
			t.Errorf("%s e depois relativo: %q %q %v", c.url, base, from, err)
		}
		if base, from, err := baseFor(doc(c.url, "https://ok.example/v1"), src, ""); err != nil || base != "https://ok.example/v1" || from != BaseServers {
			t.Errorf("%s e depois absoluto: %q %q %v", c.url, base, from, err)
		}
		if base, from, err := baseFor(doc(c.url), src, "https://s.example"); err != nil || base != "https://s.example" || from != BaseInformado {
			t.Errorf("%s com --server: %q %q %v", c.url, base, from, err)
		}
	}
	// a senha do item recusado não aparece no erro; com outro, ele é pulado
	_, _, err := baseFor(doc("ftp://u:s3gr3d0@x.example/api"), src, "")
	if err == nil || strings.Contains(err.Error(), "s3gr3d0") {
		t.Errorf("credencial em ftp: %v", err)
	}
	if base, _, err := baseFor(doc("ftp://u:s3gr3d0@x.example/api", "https://ok.example/v1"), src, ""); err != nil || base != "https://ok.example/v1" {
		t.Errorf("credencial em ftp e depois absoluto: %q %v", base, err)
	}
}

// Fixture ruim não cria nem altera registro (SPEC-007-05).
func TestPrepareSwagger2RuimNaoGrava(t *testing.T) {
	isolate(t)
	dir := filepath.Join(testdata, "swagger2-ruim")
	for _, f := range []string{"host-esquema.yaml", "host-caminho.yaml", "dois-body.yaml", "body-formdata.yaml", "swagger12.yaml", "fora/api.yaml"} {
		if _, _, _, err := Prepare("ruim", filepath.Join(dir, f), ""); err == nil {
			t.Errorf("%s: aceita", f)
		}
	}
}

// Issue #65: basePath sem "/" inicial, sem host, vale a partir da raiz da
// origem, como com "/": não é relativo à pasta da spec (/docs) nem recusado.
func TestSwagger2BasePathSemBarra(t *testing.T) {
	isolate(t)
	for _, b := range []string{"api/v1", "/api/v1"} {
		body := "swagger: \"2.0\"\ninfo: {title: t, version: \"1\"}\nbasePath: " + b + "\npaths:\n  /x:\n    get:\n      responses: {\"200\": {description: ok}}\n"
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/docs/openapi.json" {
				http.NotFound(w, r)
				return
			}
			w.Write([]byte(body))
		}))
		t.Cleanup(srv.Close)
		e, _, _, err := Prepare("a", srv.URL+"/docs/openapi.json", "")
		if err != nil || e.Base != srv.URL+"/api/v1" {
			t.Errorf("basePath %s: %+v %v", b, e, err)
		}
	}
}
