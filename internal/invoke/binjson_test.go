package invoke

import (
	"bytes"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
)

// SPEC-028: corpo JSON com schema string binária na raiz é validado como
// string JSON; a cópia da validação não muda o documento.

const pngBin = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"

// docBin abre a fixture 2.0 da SPEC-028 com o consumes global dado ("" tira
// a linha).
func docBin(t *testing.T, global string) *openapi3.T {
	t.Helper()
	raw, err := os.ReadFile("../../testdata/swagger2-binario-json.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return docDe(t, strings.Replace(string(raw), "consumes: GLOBALC\n", global+"\n", 1))
}

// prepBin prepara a operação com o corpo e os headers; devolve o erro, ou
// "" e confere que o corpo e o Content-Type são os de entrada.
func prepBin(t *testing.T, doc *openapi3.T, id, corpo string, h http.Header) string {
	t.Helper()
	o, err := spec.Find(doc, id)
	if err != nil {
		t.Fatal(err)
	}
	req, body, err := Prepare(doc, o, "http://api.example", Input{Body: []byte(corpo), Header: h})
	if err != nil {
		return err.Error()
	}
	if !bytes.Equal(body, []byte(corpo)) || req.Method != http.MethodPost || req.Header.Get("Content-Type") == "" {
		t.Errorf("%s %q: %s %q %q", id, corpo, req.Method, req.Header.Get("Content-Type"), body)
	}
	return ""
}

// SPEC-028-01 a 03, 05, 07, 08 e 16 (T03): vermelho antes da mudança.
func TestBinJSONPrepare(t *testing.T) {
	d31, err := spec.Load("../../testdata/binario-json-31.yaml")
	if err != nil {
		t.Fatal(err)
	}
	d30, err := spec.Load("../../testdata/binario-json-30.yaml")
	if err != nil {
		t.Fatal(err)
	}
	docs := map[string]*openapi3.T{
		"": docBin(t, ""), "json": docBin(t, "consumes: [application/json]"), "vnd": docBin(t, "consumes: [application/vnd.x+json]"),
		"textjson": docBin(t, "consumes: [text/json]"), "octet": docBin(t, "consumes: [application/octet-stream]"), "30": d30, "31": d31,
	}
	type op struct{ doc, id string }
	ops := []op{{"30", "json"}, {"30", "vnd"}, {"30", "textjson"}, {"30", "misto"}, {"31", "json"}, {"31", "vnd"}, {"31", "textjson"}, {"31", "cmtBin"}}
	for _, g := range []string{"", "json", "vnd", "textjson"} {
		ops = append(ops, op{g, "binSem"}, op{g, "fileSem"}, op{g, "binRefSem"}, op{g, "binItemSem"})
	}
	for _, g := range []string{"", "octet"} {
		for _, id := range []string{"binVazio", "fileVazio", "binRef", "binItem"} {
			ops = append(ops, op{g, id})
		}
	}
	for _, id := range []string{"binJson", "binVnd", "binTextjson", "binDef", "misto"} {
		ops = append(ops, op{"", id})
	}
	for _, o := range ops {
		if msg := prepBin(t, docs[o.doc], o.id, `"abc"`, nil); msg != "" {
			t.Errorf("%s %s \"abc\": %s", o.doc, o.id, msg)
		}
		for _, v := range []string{`1`, `true`, `{"a":"x"}`, `["a"]`, `null`, `abc`, pngBin} {
			msg := prepBin(t, docs[o.doc], o.id, v, nil)
			if !strings.Contains(msg, "- body (body): ") || strings.ContainsAny(msg, "\x00\x1a\r") {
				t.Errorf("%s %s %q: %q", o.doc, o.id, v, msg)
			}
			if v != `null` && v != `abc` && v != pngBin && !strings.Contains(msg, "string") {
				t.Errorf("%s %s %q: sem o tipo: %q", o.doc, o.id, v, msg)
			}
		}
	}
	// 07: sem as aspas
	for _, c := range []struct {
		id, corpo string
		ok        bool
	}{
		{"binMax", `"abc"`, true}, {"binMax", `"abcd"`, false},
		{"binMin", `"abc"`, true}, {"binMin", `"ab"`, false},
		{"binPattern", `"ab"`, true}, {"binPattern", `"ba"`, false},
		{"binEnum", `"x"`, true}, {"binEnum", `"y"`, false},
		// 08: null só com nulo no schema
		{"binNulo", `null`, true}, {"binNulo", `1`, false},
	} {
		if msg := prepBin(t, docs[""], c.id, c.corpo, nil); (msg == "") != c.ok {
			t.Errorf("%s %s: %q", c.id, c.corpo, msg)
		}
	}
	for _, c := range []struct {
		doc, corpo string
		ok         bool
	}{{"30", `null`, true}, {"30", `1`, false}, {"31", `null`, true}, {"31", `"abc"`, true}, {"31", `1`, false}} {
		if msg := prepBin(t, docs[c.doc], "nulo", c.corpo, nil); (msg == "") != c.ok {
			t.Errorf("%s nulo %s: %q", c.doc, c.corpo, msg)
		}
	}
	// 17 e 18: o Content-Type enviado de fato escolhe o schema
	octet := http.Header{"Content-Type": {"application/octet-stream"}}
	for _, d := range []string{"", "30"} {
		if msg := prepBin(t, docs[d], "misto", pngBin, octet); msg != "" {
			t.Errorf("%s misto -H octet: %s", d, msg)
		}
	}
	if msg := prepBin(t, docs[""], "binSem", pngBin, octet); !strings.Contains(msg, `Content-Type has unexpected value "application/octet-stream"`) {
		t.Errorf("binSem -H octet: %q", msg)
	}
}

// SPEC-028-11 e 12 (T03): no mesmo documento, a validação do binário em
// JSON não muda o schema compartilhado: o octet-stream irmão segue
// aceitando o arquivo, e o schema segue com format: binary.
func TestBinJSONSchemaCompartilhado(t *testing.T) {
	doc := docBin(t, "")
	if msg := prepBin(t, doc, "binDef", `1`, nil); msg == "" {
		t.Error("binDef 1 aceito")
	}
	prepBin(t, doc, "binDef", `"abc"`, nil)
	prepBin(t, doc, "misto", `"abc"`, nil)
	o, err := spec.Find(doc, "binDefOctet")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := Prepare(doc, o, "http://api.example", Input{Files: []File{{Path: "/f/a.png"}}, Open: &falsos{data: map[string]string{"/f/a.png": pngBin}}}); err != nil {
		t.Errorf("binDefOctet: %v", err)
	}
	if s := doc.Components.Schemas["Bin"]; s == nil || s.Value.Format != "binary" {
		t.Errorf("#/definitions/Bin: %+v", s)
	}
	for _, id := range []string{"binDef", "binDefOctet", "misto", "binSem"} {
		o, _ := spec.Find(doc, id)
		for mt, c := range o.Op.RequestBody.Value.Content {
			if c.Schema.Value.Format != "binary" {
				t.Errorf("%s %s: format %q", id, mt, c.Schema.Value.Format)
			}
		}
	}
}

// jsonBinary só copia as chaves JSON com schema string binária; sem elas,
// devolve a mesma operação.
func TestJSONBinaryCopia(t *testing.T) {
	doc := docBin(t, "")
	for _, id := range []string{"octet", "objeto", "str", "binProp", "form", "byte"} {
		o, _ := spec.Find(doc, id)
		if jsonBinary(o.Op) != o.Op {
			t.Errorf("%s: copiada", id)
		}
	}
	o, _ := spec.Find(doc, "misto")
	c := jsonBinary(o.Op)
	if c == o.Op || c.RequestBody.Value.Content["application/json"].Schema.Value.Format != "" ||
		c.RequestBody.Value.Content["application/octet-stream"] != o.Op.RequestBody.Value.Content["application/octet-stream"] {
		t.Errorf("misto: %+v", c.RequestBody.Value.Content)
	}
}
