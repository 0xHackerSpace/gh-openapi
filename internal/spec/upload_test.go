package spec

import (
	"fmt"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

func loadOp(t *testing.T, file, id string) Operation {
	t.Helper()
	doc, err := Load(file)
	if err != nil {
		t.Fatal(err)
	}
	op, err := Find(doc, id)
	if err != nil {
		t.Fatal(err)
	}
	return op
}

// SPEC-006-01, 33, 34: formato do corpo nas fixtures.
func TestFormatNasFixtures(t *testing.T) {
	for _, c := range []struct {
		path, id              string
		json, multipart, file string
	}{
		{"../../testdata/upload.yaml", "updateRecipeImage", "", "multipart/form-data", ""},
		{"../../testdata/upload.yaml", "uploadRaw", "", "", "application/octet-stream"},
		{"../../testdata/upload.yaml", "uploadSplash", "", "", "image/*"},
		{"../../testdata/upload.yaml", "uploadLog", "", "", "text/plain"},
		{"../../testdata/upload.yaml", "createTextJSON", "text/json", "", ""},
		{"../../testdata/upload.yaml", "createAnyJSON", "*/*", "", ""},
		{"../../testdata/upload.yaml", "uploadAnyFile", "", "", "*/*"},
		{"../../testdata/upload.yaml", "uploadAppFile", "", "", "application/*"},
		{"../../testdata/upload.yaml", "getToken", "", "", ""},
		{"../../testdata/upload-30.yaml", "createImageAttachment", "application/json", "multipart/form-data", ""},
		{"../../testdata/upload-30.yaml", "uploadFile", "", "", "application/octet-stream"},
	} {
		op := loadOp(t, c.path, c.id)
		f := Format(op.Op.RequestBody.Value.Content)
		if f.JSON != c.json || f.Multipart != c.multipart || f.File != c.file {
			t.Errorf("%s: %+v", c.id, f)
		}
	}
}

func TestFormatOrdemJSON(t *testing.T) {
	str := &openapi3.SchemaRef{Value: &openapi3.Schema{Type: &openapi3.Types{"string"}, Format: "binary"}}
	for want, types := range map[string][]string{
		"application/json":       {"application/json", "application/vnd.x+json", "text/json", "*/*"},
		"application/vnd.x+json": {"application/vnd.x+json", "text/json", "*/*"},
		"text/json":              {"text/json", "*/*"},
		"application/*":          {"application/*"},
	} {
		c := openapi3.Content{}
		for _, ty := range types {
			c[ty] = &openapi3.MediaType{}
		}
		if got := Format(c).JSON; got != want {
			t.Errorf("%v: %q, esperava %q", types, got, want)
		}
	}
	// curinga com schema binário não é JSON; JSON + arquivo: vale JSON.
	c := openapi3.Content{"*/*": &openapi3.MediaType{Schema: str}, "application/json": &openapi3.MediaType{}}
	if f := Format(c); f.JSON != "application/json" || f.File != "" {
		t.Errorf("JSON + binário: %+v", f)
	}
}

// SPEC-006-02: as formas de campo de arquivo.
func TestFileField(t *testing.T) {
	ff := FileFields(loadOp(t, "../../testdata/upload.yaml", "createWithAI"))
	want := map[string]bool{"images": true, "documents": true, "cover": false, "thumb": false}
	if fmt.Sprint(ff) != fmt.Sprint(want) {
		t.Errorf("3.1: %v", ff)
	}
	ff = FileFields(loadOp(t, "../../testdata/upload-30.yaml", "uploadAsset"))
	if fmt.Sprint(ff) != fmt.Sprint(map[string]bool{"assetData": false, "sidecarData": false}) {
		t.Errorf("3.0: %v", ff)
	}
	if ff := FileFields(loadOp(t, "../../testdata/upload-30.yaml", "createImageAttachment")); fmt.Sprint(ff) != "map[image:false]" {
		t.Errorf("NetBox: %v", ff)
	}
	if ff := FileFields(loadOp(t, "../../testdata/upload.yaml", "uploadRaw")); ff != nil {
		t.Errorf("corpo inteiro não tem campos: %v", ff)
	}
	op := loadOp(t, "../../testdata/upload.yaml", "createWithAI")
	props := MultipartSchema(op).Value.Properties
	if FileMediaType(props["thumb"]) != "image/png" || FileMediaType(props["images"]) != "application/octet-stream" || FileMediaType(props["kind"]) != "" {
		t.Error("FileMediaType")
	}
}

// SPEC-028: tipo-base JSON, sem parâmetros e sem caixa.
func TestJSONType(t *testing.T) {
	for typ, want := range map[string]bool{
		"application/json": true, "application/json; charset=utf-8": true, "Application/JSON": true,
		"application/vnd.x+json": true, "text/json": true,
		"*/*": false, "application/*": false, "application/octet-stream": false, "text/plain": false,
	} {
		if JSONType(typ) != want {
			t.Errorf("%s: %v", typ, !want)
		}
	}
}
