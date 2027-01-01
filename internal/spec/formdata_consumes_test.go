package spec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi2"
	"github.com/getkin/kin-openapi/openapi3"
)

const sw2ConsumesSplit = "../../testdata/swagger2-consumes-split/api.yaml"

// SPEC-021-18 (T01): consumes: [] chega como lista vazia, não nil, em YAML
// e em JSON.
func TestSwagger2ConsumesVazioLido(t *testing.T) {
	for name, raw := range map[string]string{
		"yaml": "swagger: \"2.0\"\ninfo: {title: x, version: \"1\"}\npaths:\n  /a: {post: {consumes: [], responses: {200: {description: ok}}}}\n  /b: {post: {responses: {200: {description: ok}}}}\n",
		"json": `{"swagger":"2.0","info":{"title":"x","version":"1"},"paths":{"/a":{"post":{"consumes":[],"responses":{"200":{"description":"ok"}}}},"/b":{"post":{"responses":{"200":{"description":"ok"}}}}}}`,
	} {
		var d openapi2.T
		if err := openapi2.UnmarshalFromData([]byte(raw), &d); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if c := d.Paths["/a"].Post.Consumes; c == nil || len(c) != 0 {
			t.Errorf("%s: consumes: [] lido como %#v", name, c)
		}
		if c := d.Paths["/b"].Post.Consumes; c != nil {
			t.Errorf("%s: consumes ausente lido como %#v", name, c)
		}
	}
}

// SPEC-021-18 (T01, T05): na spec com $ref externo, o instantâneo é
// regravado; consumes: [] continua limpando o global depois de reaberto.
func TestSwagger2ConsumesVazioInstantaneo(t *testing.T) {
	dir := copiar(t, filepath.Dir(sw2ConsumesSplit))
	doc, snap := mustRead(t, filepath.Join(dir, "api.yaml"))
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
	var d2 openapi2.T
	if err := openapi2.UnmarshalFromData(snap, &d2); err != nil {
		t.Fatal(err)
	}
	if c := d2.Paths["/vazio"].Post.Consumes; c == nil || len(c) != 0 {
		t.Errorf("instantâneo: consumes %#v", c)
	}
	if c := d2.Paths["/herda"].Post.Consumes; c != nil {
		t.Errorf("instantâneo: consumes ausente virou %#v", c)
	}
	// sem arquivo: o padrão (urlencoded), não o global multipart
	for nome, d := range map[string]*openapi3.T{"lido": doc, "reaberto": re} {
		for id, want := range map[string]string{"vazio": "application/x-www-form-urlencoded", "herda": "multipart/form-data"} {
			if got := strings.Join(sortedKeys(mustFind(t, d, id).Op.RequestBody.Value.Content), ","); got != want {
				t.Errorf("%s, %s: %s, esperava %s", nome, id, got, want)
			}
		}
	}
}

const (
	sw2Consumes       = "../../testdata/swagger2-consumes.yaml"
	sw2ConsumesGlobal = "../../testdata/swagger2-consumes-global.yaml"
)

// comGlobal abre a fixture de consumes global com a lista dada.
func comGlobal(t *testing.T, global string) *openapi3.T {
	t.Helper()
	raw, err := os.ReadFile(sw2ConsumesGlobal)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := Load(writeSpec(t, strings.Replace(string(raw), "consumes: GLOBAL", "consumes: "+global, 1)))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func conteudo(t *testing.T, doc *openapi3.T, id string) string {
	t.Helper()
	return strings.Join(sortedKeys(mustFind(t, doc, id).Op.RequestBody.Value.Content), ",")
}

// SPEC-021-01 a 05, 07, 12, 16, 18 e 19 (T04): numa operação formData só
// os tipos de formulário do consumes contam.
func TestSwagger2FormDataSoTiposDeFormulario(t *testing.T) {
	const url, mp = "application/x-www-form-urlencoded", "multipart/form-data"
	doc, _ := mustRead(t, sw2Consumes)
	for id, want := range map[string]string{
		"jsonUrl": url, "urlJson": url, // 01
		"jsonMp": mp, "jsonMpArq": mp, // 02, 03
		"tres": url + "," + mp, "tresArq": url + "," + mp, // 04
		"soJson": url, "soJsonArq": mp, "soXml": url, "soXmlArq": mp, // 05
		"semConsumes": url, "semConsumesArq": mp,
		"charset": url + "; charset=utf-8", "mpCharset": mp + "; charset=utf-8", // 06
		"jsonUrlArq": url, "urlArq": url, // 17
		"consumesVazio": url,                                                                             // 18
		"curinga":       url, "curingaArq": mp, "jsonCuringa": url, "mpCuringa": url, "mpCuringaArq": mp, // 19
		"refUrl": url, "itemUrl": url, // #/parameters e path item
		"corpoMisto": "application/json," + url, "corpoUrl": url, // 12
	} {
		if got := conteudo(t, doc, id); got != want {
			t.Errorf("%s: %s, esperava %s", id, got, want)
		}
	}
	for _, c := range []struct {
		global                                      string
		txt, arq, opUrl, opJson, opCuringa, opVazio string
	}{
		{"[application/json, application/x-www-form-urlencoded]", url, url, url, url, url, url},
		{"[application/x-www-form-urlencoded, application/json]", url, url, url, url, url, url},
		{"[application/json, multipart/form-data]", mp, mp, url, mp, mp, url},
		{"[application/json, multipart/form-data, application/x-www-form-urlencoded]", url + "," + mp, url + "," + mp, url, url + "," + mp, url + "," + mp, url},
		{"[multipart/form-data]", mp, mp, url, mp, mp, url},
		{"[application/x-www-form-urlencoded]", url, url, url, url, url, url},
		{"[application/json]", url, mp, url, url, url, url},
		{`["*/*"]`, url, mp, url, url, url, url},
	} {
		doc := comGlobal(t, c.global)
		for id, want := range map[string]string{"txt": c.txt, "arq": c.arq, "opUrl": c.opUrl, "opJson": c.opJson, "opCuringa": c.opCuringa, "opVazio": c.opVazio} {
			if got := conteudo(t, doc, id); got != want {
				t.Errorf("global %s, %s: %s, esperava %s", c.global, id, got, want)
			}
		}
		if got := conteudo(t, doc, "opVazioArq"); got != mp {
			t.Errorf("global %s, opVazioArq: %s", c.global, got)
		}
	}
}

// SPEC-021-17: só a operação formData sem multipart lista campos de
// arquivo para a recusa; in: body com campo binário, não.
func TestSwagger2FormDataFiles(t *testing.T) {
	doc, _ := mustRead(t, sw2Consumes)
	for id, want := range map[string]string{
		"jsonUrlArq": "arquivo", "urlArq": "arquivo",
		"jsonMpArq": "", "tresArq": "", "soJsonArq": "", "semConsumesArq": "", "jsonUrl": "",
		"corpoUrl": "", "corpoMisto": "",
	} {
		if got := strings.Join(FormDataFiles(mustFind(t, doc, id)), ","); got != want {
			t.Errorf("%s: %q, esperava %q", id, got, want)
		}
	}
	if got := FormDataFiles(mustFind(t, comGlobal(t, "[application/x-www-form-urlencoded]"), "opVazioArq")); got != nil {
		t.Errorf("consumes [] com arquivo: %v", got)
	}
}
