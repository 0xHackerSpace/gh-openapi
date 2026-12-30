package catalog

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/spec"
)

// SPEC-006-01, 06: corpo multipart e arquivo inteiro no catálogo; campos de
// arquivo com flag (lista inclusive); campos de texto pelas regras de hoje.
func TestCatalogoUpload(t *testing.T) {
	c, _ := Build(load(t, "../../testdata/upload.yaml"), nil)
	for k, kind := range map[string]string{
		"PUT /recipes/{slug}/image": BodyMultipart,
		"POST /raw":                 BodyFile,
		"POST /splash":              BodyFile,
		"POST /textjson":            BodyJSON,
		"POST /any-json":            BodyJSON,
		"POST /any-file":            BodyFile,
		"POST /token":               BodyForm, // SPEC-017
	} {
		if e := entry(t, c, k); e.Body.Kind != kind {
			t.Errorf("%s: %+v", k, e.Body)
		}
	}
	fs := map[string]Field{}
	for _, f := range entry(t, c, "POST /ai").Fields {
		fs[f.Name] = f
	}
	for name, want := range map[string]struct {
		flag       string
		file, list bool
	}{
		"images":     {"images", true, true},
		"documents":  {"documents", true, true},
		"cover":      {"cover", true, false},
		"thumb":      {"thumb", true, false},
		"kind":       {"kind", false, false},
		"tagged":     {"tagged", false, false},
		"count":      {"count", false, false},
		"note":       {"note", false, false},
		"max-upload": {"max-upload", false, false},
		"tags":       {"", false, false},
		"meta":       {"", false, false},
		"metas":      {"", false, false},
		"not-file":   {"not-file", false, false},
		"input":      {"", false, false},
	} {
		f := fs[name]
		if f.Flag != want.flag || f.File != want.file || f.List != want.list {
			t.Errorf("%s: %+v", name, f)
		}
	}
	if fs["input"].NoFlag != "same as the fixed flag --input" || !fs["kind"].Required {
		t.Errorf("input/kind: %+v %+v", fs["input"], fs["kind"])
	}

	// NetBox: JSON por padrão, com o multipart conhecido; image é arquivo.
	c30, _ := Build(load(t, "../../testdata/upload-30.yaml"), nil)
	e := entry(t, c30, "POST /image-attachments")
	if e.Body.Kind != BodyJSON || e.Body.Format.Multipart == "" || !e.Body.Upload() {
		t.Errorf("NetBox: %+v", e.Body)
	}
	for _, f := range e.Fields {
		if f.File != (f.Name == "image") || f.Flag == "" {
			t.Errorf("NetBox %s: %+v", f.Name, f)
		}
	}
	if entry(t, c30, "POST /pet/{petId}/uploadImage").Body.Kind != BodyFile {
		t.Error("Petstore")
	}
}

// SPEC-006-39: a regra nova de JSON é só do corpo da requisição. Resposta
// */*, application/* ou text/json não vira lista nem página: nome e
// paginação seguem a regra de antes.
func TestRespostaJSONRegraAntiga(t *testing.T) {
	var y strings.Builder
	y.WriteString("openapi: 3.1.0\ninfo: {title: t, version: '1'}\npaths:\n")
	tipos := map[string]string{"/a": "application/json", "/b": "*/*", "/c": "application/*", "/d": "text/json"}
	for p, mt := range tipos {
		fmt.Fprintf(&y, "  %s:\n    get:\n      responses:\n        '200':\n          description: ok\n          headers: {Link: {schema: {type: string}}}\n          content:\n            %q: {schema: {type: array, items: {type: object}}}\n", p, mt)
	}
	path := filepath.Join(t.TempDir(), "r.yaml")
	if err := os.WriteFile(path, []byte(y.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	c, _ := Build(load(t, path), nil)
	for p, mt := range tipos {
		e := entry(t, c, "GET "+p)
		_, paged := spec.Pageable(e.Op)
		lista := e.Words[len(e.Words)-1] == "list"
		if json := mt == "application/json"; lista != json || paged != json {
			t.Errorf("%s (%s): %v, paginável %v", p, mt, e.Words, paged)
		}
	}
}
