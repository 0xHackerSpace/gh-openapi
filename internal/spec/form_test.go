package spec

import (
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// SPEC-017-01, 34, 38, 40, 41: Form preenchido sempre que urlencoded é
// declarado, junto dos outros formatos; File como antes (D1).
func TestFormatForm(t *testing.T) {
	obj := &openapi3.SchemaRef{Value: &openapi3.Schema{Type: &openapi3.Types{"object"}}}
	bin := &openapi3.SchemaRef{Value: &openapi3.Schema{Type: &openapi3.Types{"string"}, Format: "binary"}}
	for _, c := range []struct {
		types                   map[string]*openapi3.SchemaRef
		form, json, multi, file string
	}{
		{map[string]*openapi3.SchemaRef{"application/x-www-form-urlencoded": obj}, "application/x-www-form-urlencoded", "", "", ""},
		{map[string]*openapi3.SchemaRef{"application/x-www-form-urlencoded; charset=utf-8": obj}, "application/x-www-form-urlencoded; charset=utf-8", "", "", ""},
		{map[string]*openapi3.SchemaRef{"application/x-www-form-urlencoded": obj, "application/json": obj}, "application/x-www-form-urlencoded", "application/json", "", ""},
		{map[string]*openapi3.SchemaRef{"application/x-www-form-urlencoded": obj, "multipart/form-data": obj}, "application/x-www-form-urlencoded", "", "multipart/form-data", ""},
		{map[string]*openapi3.SchemaRef{"application/x-www-form-urlencoded": obj, "application/xml": obj}, "application/x-www-form-urlencoded", "", "", ""},
		{map[string]*openapi3.SchemaRef{"application/x-www-form-urlencoded": obj, "application/octet-stream": bin}, "application/x-www-form-urlencoded", "", "", "application/octet-stream"},
	} {
		ct := openapi3.Content{}
		for k, s := range c.types {
			ct[k] = &openapi3.MediaType{Schema: s}
		}
		f := Format(ct)
		if f.Form != c.form || f.JSON != c.json || f.Multipart != c.multi || f.File != c.file {
			t.Errorf("%v: %+v", c.types, f)
		}
	}
	// 2.0: formData sem arquivo, consumes ausente e só urlencoded; com arquivo, multipart.
	for id, want := range map[string]string{"semConsumes": "application/x-www-form-urlencoded", "soUrlencoded": "application/x-www-form-urlencoded", "mistoArquivo": "application/x-www-form-urlencoded"} {
		f := Format(loadOp(t, "../../testdata/swagger2-form.yaml", id).Op.RequestBody.Value.Content)
		if f.Form != want || (id == "mistoArquivo") != (f.Multipart != "") {
			t.Errorf("%s: %+v", id, f)
		}
	}
	if f := Format(loadOp(t, "../../testdata/upload.yaml", "getToken").Op.RequestBody.Value.Content); f.Form == "" || f.File != "" {
		t.Errorf("getToken: %+v", f)
	}
}

// SPEC-017-02: schema objeto do corpo urlencoded.
func TestFormObject(t *testing.T) {
	ty := func(ts ...string) *openapi3.SchemaRef {
		v := openapi3.Types(ts)
		return &openapi3.SchemaRef{Value: &openapi3.Schema{Type: &v}}
	}
	props := &openapi3.SchemaRef{Value: &openapi3.Schema{Properties: openapi3.Schemas{"a": ty("string")}}}
	for _, c := range []struct {
		s   *openapi3.SchemaRef
		ok  bool
		typ string
	}{
		{nil, true, ""},
		{ty("object"), true, ""},
		{ty("object", "null"), true, ""},
		{props, true, ""},
		{&openapi3.SchemaRef{Ref: "#/components/schemas/X", Value: ty("object").Value}, true, ""},
		{&openapi3.SchemaRef{Value: &openapi3.Schema{AllOf: openapi3.SchemaRefs{ty("object"), props}}}, true, ""},
		{&openapi3.SchemaRef{Value: &openapi3.Schema{AllOf: openapi3.SchemaRefs{ty("object"), ty("string")}}}, false, ""},
		{ty("string"), false, "string"},
		{ty("array"), false, "array"},
	} {
		ok, typ := FormObject(c.s)
		if ok != c.ok || (c.typ != "" && typ != c.typ) {
			t.Errorf("%+v: %v %q", c.s, ok, typ)
		}
	}
}

// SPEC-017-62: campo de senha.
func TestSecret(t *testing.T) {
	pw := &openapi3.SchemaRef{Value: &openapi3.Schema{Type: &openapi3.Types{"string"}, Format: "password"}}
	null := &openapi3.SchemaRef{Value: &openapi3.Schema{Type: &openapi3.Types{"null"}}}
	orNull := &openapi3.SchemaRef{Value: &openapi3.Schema{AnyOf: openapi3.SchemaRefs{pw, null}}}
	str := &openapi3.SchemaRef{Value: &openapi3.Schema{Type: &openapi3.Types{"string"}}}
	for _, c := range []struct {
		name string
		s    *openapi3.SchemaRef
		want bool
	}{
		{"pin", pw, true}, {"pin", orNull, true}, {"password", str, true}, {"client_secret", nil, true},
		{"Password", str, true}, {"CLIENT_SECRET", str, true},
		{"passwd", str, false}, {"secret", str, false}, {"pin", str, false},
	} {
		if Secret(c.name, c.s) != c.want {
			t.Errorf("%s: %v", c.name, !c.want)
		}
	}
}
