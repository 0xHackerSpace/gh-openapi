package invoke

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/files"
)

const sw2 = "../../testdata/swagger2.yaml"

func params(kv ...string) map[string][]string {
	m := map[string][]string{}
	for i := 0; i < len(kv); i += 2 {
		m[kv[i]] = append(m[kv[i]], kv[i+1])
	}
	return m
}

// SPEC-007-20: lista em query, header e path pelo collectionFormat, contra
// o servidor; a validação confere os itens.
func TestSwagger2Listas(t *testing.T) {
	var got *http.Request
	s := novoRecebido(t)
	s.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = r })
	in := Input{Params: params(
		"ids", "1", "ids", "2",
		"csv", "a", "csv", "b",
		"ssv", "a", "ssv", "b",
		"tsv", "1", "tsv", "2",
		"pipes", "3", "pipes", "4",
		"multi", "a", "multi", "b",
		"ausente", "x", "ausente", "y",
		"X-Ids", "p", "X-Ids", "q",
	)}
	if _, err := enviar(t, sw2, "listas", in, s.URL); err != nil {
		t.Fatal(err)
	}
	if got.URL.EscapedPath() != "/listas/1,2" {
		t.Errorf("path: %s", got.URL.EscapedPath())
	}
	q := got.URL.Query()
	for name, want := range map[string]string{"csv": "a,b", "ssv": "a b", "tsv": "1\t2", "pipes": "3|4", "ausente": "x,y"} {
		if vs := q[name]; len(vs) != 1 || vs[0] != want {
			t.Errorf("%s: %q, esperava %q", name, vs, want)
		}
	}
	if vs := q["multi"]; strings.Join(vs, "&") != "a&b" {
		t.Errorf("multi: %q", vs)
	}
	if h := got.Header.Get("X-Ids"); h != "p|q" {
		t.Errorf("header: %q", h)
	}
	// path com separador que precisa de escape
	doc, o := op(t, sw2, "listas")
	req, _, err := Prepare(doc, o, "http://x", Input{Params: params("ids", "1", "ids", "2", "ssv", "a b", "ssv", "c")})
	if err != nil || req.URL.Query().Get("ssv") != "a b c" {
		t.Errorf("ssv com espaço no item: %v %v", req, err)
	}
	// item inteiro inválido é recusado nas listas juntadas, sem enviar
	n := s.count()
	for name, vs := range map[string][]string{"tsv": {"1", "x"}, "pipes": {"y", "2"}, "ids": {"1", "z"}} {
		in := Input{Params: params("ids", "1")}
		in.Params[name] = vs
		_, err := enviar(t, sw2, "listas", in, s.URL)
		problema(t, err, map[string]string{"ids": "path"}[name]+map[bool]string{true: "", false: "query"}[name == "ids"], name, "")
	}
	if s.count() != n {
		t.Errorf("inválido enviado: %d", s.count()-n)
	}
}

// Para 3.x nada muda: query repetida, header com vírgula, path com o
// último valor (SPEC-007-38).
func TestListas3xSemMudanca(t *testing.T) {
	req, _, err := prepare(t, nomes, "listRecipes", Input{Params: params("tags", "a", "tags", "b")})
	if err != nil || strings.Join(req.URL.Query()["tags"], "&") != "a&b" {
		t.Errorf("query 3.x: %v %v", req, err)
	}
}

// SPEC-007-17, 21: tipo, enum, limites e pattern do 2.0 recusados também
// no dry-run (Prepare não envia); x-nullable aceita null.
func TestSwagger2Validacao(t *testing.T) {
	doc, o := op(t, sw2, "listPets")
	for name, v := range map[string]string{"limit": "0", "status": "perdido", "busca": "abcdefg"} {
		_, _, err := Prepare(doc, o, "http://x", Input{Params: params(name, v)})
		problema(t, err, "query", name, "")
	}
	_, _, err := Prepare(doc, o, "http://x", Input{Params: params("busca", "ABC")})
	problema(t, err, "query", "busca", "")
	if _, _, err := Prepare(doc, o, "http://x", Input{Params: params("limit", "5", "status", "vendido")}); err != nil {
		t.Errorf("válido: %v", err)
	}
	doc, o = op(t, sw2, "createPet")
	if _, _, err := Prepare(doc, o, "http://x", Input{Body: []byte(`{"nome":"rex","tag":null}`)}); err != nil {
		t.Errorf("x-nullable: %v", err)
	}
	_, _, err = Prepare(doc, o, "http://x", Input{Body: []byte(`{"nome":"rex","dono":null}`)})
	problema(t, err, "body", "dono", "")
	_, _, err = Prepare(doc, o, "http://x", Input{Body: []byte(`{"tag":"x"}`)})
	problema(t, err, "body", "nome", "")
	req, _, err := Prepare(doc, o, "http://x", Input{Body: []byte(`{"nome":"rex"}`)})
	if err != nil || req.Header.Get("Content-Type") != "application/json" || req.URL.String() != "http://x/pets" {
		t.Errorf("corpo sem consumes: %v %v", req, err)
	}
	doc, o = op(t, sw2, "patchPet")
	req, _, err = Prepare(doc, o, "http://x", Input{Params: params("petId", "1"), Body: []byte(`{"nome":"rex"}`)})
	if err != nil || req.Header.Get("Content-Type") != "application/merge-patch+json" {
		t.Errorf("consumes da operação: %v %v", req, err)
	}
	// SPEC-007-19: consumes só XML segue a recusa da SPEC-002-32
	doc, o = op(t, sw2, "enviarXML")
	var ue *UnsupportedBodyError
	if _, _, err := Prepare(doc, o, "http://x", Input{Body: []byte(`{"nome":"rex"}`)}); !errors.As(err, &ue) {
		t.Errorf("xml: %v", err)
	}
}

// SPEC-007-23 a 28: formData pela SPEC-006.
func TestSwagger2FormData(t *testing.T) {
	s := novoRecebido(t)
	fs := &falsos{data: map[string]string{"/f/foto.png": "CONTEUDO-SENTINELA"}}
	partes := func() map[string][]string {
		s.mu.Lock()
		defer s.mu.Unlock()
		m := map[string][]string{}
		for _, p := range s.partes {
			m[p.name] = append(m[p.name], p.data)
		}
		return m
	}
	// os três casos de consumes do critério 24
	for _, id := range []string{"uploadFoto", "uploadAnexo", "uploadMisto"} {
		_, err := enviar(t, sw2, id, Input{Params: params("petId", "1"), Files: []File{{Field: "arquivo", Path: "/f/foto.png"}}, Open: fs}, s.URL)
		if err != nil || !strings.HasPrefix(s.ctype, "multipart/form-data; boundary=") || partes()["arquivo"][0] != "CONTEUDO-SENTINELA" {
			t.Errorf("%s: %v %q %v", id, err, s.ctype, partes())
		}
	}
	// campos de texto, inclusive o de parâmetro global com nome de definition
	_, err := enviar(t, sw2, "uploadFoto", Input{Params: params("petId", "1"), Body: []byte(`{"nota":"oi","apelido":"rex","tamanho":3}`),
		Files: []File{{Field: "arquivo", Path: "/f/foto.png"}}, Open: fs}, s.URL)
	if p := partes(); err != nil || p["nota"][0] != "oi" || p["apelido"][0] != "rex" || p["tamanho"][0] != "3" {
		t.Errorf("texto: %v %v", err, p)
	}
	// SPEC-007-25: texto inválido e arquivo obrigatório ausente, antes de abrir
	n, opens := s.count(), fs.opens
	for _, in := range []Input{
		{Params: params("petId", "1"), Body: []byte(`{"apelido":"REX"}`), Files: []File{{Field: "arquivo", Path: "/f/foto.png"}}, Open: fs},
		{Params: params("petId", "1"), Body: []byte(`{"tamanho":11}`), Files: []File{{Field: "arquivo", Path: "/f/foto.png"}}, Open: fs},
		{Params: params("petId", "1"), Body: []byte(`{"nota":"oi"}`), Open: fs},
	} {
		if _, err := enviar(t, sw2, "uploadFoto", in, s.URL); err == nil {
			t.Errorf("aceito: %s", in.Body)
		}
	}
	if s.count() != n || fs.opens != opens {
		t.Errorf("enviado ou aberto: %d %d", s.count()-n, fs.opens-opens)
	}
	// SPEC-007-26: listas de formData
	_, err = enviar(t, sw2, "formListas", Input{Body: []byte(`{"csv":["a","b"],"ssv":["a","b"],"tsv":["a","b"],"pipes":["a","b"],"multi":["a","b"],"ausente":["a","b"]}`)}, s.URL)
	p := partes()
	for name, want := range map[string]string{"csv": "a,b", "ssv": "a b", "tsv": "a\tb", "pipes": "a|b", "ausente": "a,b"} {
		if len(p[name]) != 1 || p[name][0] != want {
			t.Errorf("%s: %q", name, p[name])
		}
	}
	if err != nil || strings.Join(p["multi"], "&") != "a&b" {
		t.Errorf("multi: %v %q", err, p["multi"])
	}
	// SPEC-007-27: formData sem arquivo (urlencoded) recusado sem enviar;
	// com consumes multipart, multipart de texto
	n = s.count()
	var ue *UnsupportedBodyError
	if _, err := enviar(t, sw2, "enviarFormulario", Input{Body: []byte(`{"nome":"x"}`)}, s.URL); !errors.As(err, &ue) || !strings.Contains(err.Error(), "application/x-www-form-urlencoded") {
		t.Errorf("urlencoded: %v", err)
	}
	if s.count() != n {
		t.Error("urlencoded enviado")
	}
	if _, err := enviar(t, sw2, "enviarFormularioMultipart", Input{Body: []byte(`{"nome":"x"}`)}, s.URL); err != nil || partes()["nome"][0] != "x" {
		t.Errorf("multipart de texto: %v", err)
	}
}

// SPEC-007-28: corpo inteiro arquivo, com type file e com string binary.
func TestSwagger2CorpoArquivo(t *testing.T) {
	s := novoRecebido(t)
	dir := t.TempDir()
	f := filepath.Join(dir, "dados.bin")
	orig := aleatorio(t, 4096)
	os.WriteFile(f, orig, 0o600)
	for _, id := range []string{"enviarBinario", "enviarBinario2"} {
		_, err := enviar(t, sw2, id, Input{Files: []File{{Path: f}}, Open: files.Any(nil)}, s.URL)
		if err != nil || s.ctype != "application/octet-stream" || string(s.body) != string(orig) {
			t.Errorf("%s: %v %q %d bytes", id, err, s.ctype, len(s.body))
		}
	}
}
