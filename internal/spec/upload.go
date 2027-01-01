package spec

import (
	"sort"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
)

// BodyFormat diz em que formatos o corpo de uma operação pode ser enviado
// (SPEC-006): JSON, multipart/form-data, ou o corpo inteiro como arquivo.
type BodyFormat struct {
	JSON      string   // media type JSON escolhido, ou ""
	Multipart string   // "multipart/form-data" (como declarado) quando aceito, ou ""
	File      string   // media type de corpo inteiro arquivo (pode ser curinga), ou ""
	FileTypes []string // todos os de corpo inteiro arquivo, em ordem alfabética (File é o primeiro)
	// Form é o primeiro application/x-www-form-urlencoded (alfabético), como
	// declarado, com os parâmetros; preenchido qualquer que seja o schema e
	// junto dos outros formatos (SPEC-017).
	Form string
	All  []string // todos, em ordem alfabética
}

// Upload diz se o corpo leva arquivo (multipart ou corpo inteiro).
func (f BodyFormat) Upload() bool { return f.Multipart != "" || f.File != "" }

// baseType é o media type sem parâmetros, em minúsculas.
func baseType(t string) string {
	b, _, _ := strings.Cut(t, ";")
	return strings.ToLower(strings.TrimSpace(b))
}

// JSONType diz se o media type é JSON: application/json, +json ou
// text/json, sem parâmetros e sem caixa.
func JSONType(t string) bool {
	b := baseType(t)
	return b == "application/json" || strings.HasSuffix(b, "+json") || b == "text/json"
}

// Format escolhe os formatos do corpo. JSON, nesta ordem: application/json,
// o primeiro +json, text/json e, por último, */* ou application/* quando o
// schema não é string binária. Multipart: multipart/form-data. Form: o
// urlencoded, sempre que declarado. Arquivo
// inteiro, só sem JSON nem multipart: media type que não é JSON, multipart
// nem urlencoded, com schema string binária ou ausente (*/* e application/*
// só com schema binário).
func Format(content openapi3.Content) BodyFormat {
	var f BodyFormat
	for t := range content {
		f.All = append(f.All, t)
	}
	sort.Strings(f.All)
	schema := func(t string) *openapi3.SchemaRef {
		if mt := content[t]; mt != nil {
			return mt.Schema
		}
		return nil
	}
	anyType := func(b string) bool { return b == "*/*" || b == "application/*" }
	for _, pick := range []func(string) bool{
		func(b string) bool { return b == "application/json" },
		func(b string) bool { return strings.HasSuffix(b, "+json") },
		func(b string) bool { return b == "text/json" },
	} {
		for _, t := range f.All {
			if f.JSON == "" && pick(baseType(t)) {
				f.JSON = t
			}
		}
	}
	if f.JSON == "" {
		for _, t := range f.All {
			if anyType(baseType(t)) && !binaryString(schema(t)) {
				f.JSON = t
				break
			}
		}
	}
	for _, t := range f.All {
		if baseType(t) == "multipart/form-data" {
			f.Multipart = t
			break
		}
	}
	for _, t := range f.All {
		if baseType(t) == "application/x-www-form-urlencoded" {
			f.Form = t
			break
		}
	}
	if f.JSON != "" || f.Multipart != "" {
		return f
	}
	for _, t := range f.All {
		b := baseType(t)
		if b == "application/x-www-form-urlencoded" || strings.HasPrefix(b, "multipart/") {
			continue
		}
		s := schema(t)
		if binaryString(s) || (!anyType(b) && (s == nil || s.Value == nil)) {
			f.FileTypes = append(f.FileTypes, t)
		}
	}
	if len(f.FileTypes) > 0 {
		f.File = f.FileTypes[0]
	}
	return f
}

// binaryString diz se o schema é string binária: type inclui string e
// format binary (3.0) ou contentMediaType (3.1).
func binaryString(s *openapi3.SchemaRef) bool {
	if s == nil || s.Value == nil {
		return false
	}
	v := s.Value
	return v.Type.Includes("string") && (v.Format == "binary" || v.ContentMediaType != "")
}

// withoutNull tira de anyOf/oneOf o "ou null": devolve o único outro
// subschema quando o resto é só null; senão o próprio schema.
func withoutNull(s *openapi3.SchemaRef) *openapi3.SchemaRef {
	if s == nil || s.Value == nil {
		return s
	}
	for _, subs := range []openapi3.SchemaRefs{s.Value.AnyOf, s.Value.OneOf} {
		if len(subs) == 0 {
			continue
		}
		var other *openapi3.SchemaRef
		for _, sub := range subs {
			if sub == nil || sub.Value == nil {
				return s
			}
			if ts := sub.Value.Type.Slice(); len(ts) == 1 && ts[0] == "null" {
				continue
			}
			if other != nil {
				return s
			}
			other = sub
		}
		if other != nil {
			return other
		}
	}
	return s
}

// fileSchema devolve o schema string binário do campo: ele mesmo, junto de
// null em anyOf/oneOf, ou como item de lista (list).
func fileSchema(s *openapi3.SchemaRef) (file *openapi3.SchemaRef, list bool) {
	s = withoutNull(s)
	if binaryString(s) {
		return s, false
	}
	if s != nil && s.Value != nil && s.Value.Type.Includes("array") {
		if it := withoutNull(s.Value.Items); binaryString(it) {
			return it, true
		}
	}
	return nil, false
}

// FileField diz se o campo é de arquivo e se aceita vários (lista).
func FileField(s *openapi3.SchemaRef) (file, list bool) {
	f, list := fileSchema(s)
	return f != nil, list
}

// FileMediaType é o contentMediaType do campo de arquivo, ou "".
func FileMediaType(s *openapi3.SchemaRef) string {
	if f, _ := fileSchema(s); f != nil {
		return f.Value.ContentMediaType
	}
	return ""
}

// MultipartSchema é o schema do multipart da operação, ou nil.
func MultipartSchema(op Operation) *openapi3.SchemaRef {
	rb := op.Op.RequestBody
	if rb == nil || rb.Value == nil {
		return nil
	}
	f := Format(rb.Value.Content)
	if f.Multipart == "" {
		return nil
	}
	return rb.Value.Content[f.Multipart].Schema
}

// FileFields são os campos de arquivo de primeiro nível do multipart da
// operação (campo -> aceita vários); nil sem multipart. allOf não é seguido.
func FileFields(op Operation) map[string]bool {
	s := MultipartSchema(op)
	if s == nil || s.Value == nil {
		return nil
	}
	out := map[string]bool{}
	for n, p := range s.Value.Properties {
		if file, list := FileField(p); file {
			out[n] = list
		}
	}
	return out
}
