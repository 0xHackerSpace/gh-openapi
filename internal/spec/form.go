package spec

import (
	"slices"
	"sort"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
)

// FormObject diz se o schema do corpo urlencoded é objeto (SPEC-017-01, 02):
// ausente, type object, sem type com properties, ou composição allOf só de
// objetos. Senão devolve o tipo, para a mensagem.
func FormObject(s *openapi3.SchemaRef) (bool, string) {
	if formObject(s, map[*openapi3.Schema]bool{}) {
		return true, ""
	}
	return false, TypeName(s)
}

func formObject(s *openapi3.SchemaRef, seen map[*openapi3.Schema]bool) bool {
	if s == nil || s.Value == nil {
		return true
	}
	v := s.Value
	if seen[v] {
		return true
	}
	seen[v] = true
	if ts := v.Type.Slice(); len(ts) > 0 {
		for _, t := range ts {
			if t != "object" && t != "null" {
				return false
			}
		}
		return v.Type.Includes("object")
	}
	if len(v.Properties) > 0 {
		return true
	}
	if len(v.AllOf) == 0 {
		return len(v.AnyOf)+len(v.OneOf) == 0 && v.Not == nil // {} aceita objeto
	}
	for _, sub := range v.AllOf {
		if sub == nil || sub.Value == nil || !formObject(sub, seen) {
			return false
		}
	}
	return true
}

// SecretName diz se o nome é de campo de senha (SPEC-017-62): password ou
// client_secret, sem diferenciar maiúsculas.
func SecretName(name string) bool {
	return strings.EqualFold(name, "password") || strings.EqualFold(name, "client_secret")
}

// Secret diz se o campo do corpo urlencoded é de senha: pelo nome, ou pelo
// format password do schema (também com o "ou null" de anyOf/oneOf).
func Secret(name string, s *openapi3.SchemaRef) bool {
	if SecretName(name) {
		return true
	}
	s = withoutNull(s)
	return s != nil && s.Value != nil && s.Value.Format == "password"
}

// FormNotObject é o motivo da recusa do corpo urlencoded cujo schema não é
// objeto (SPEC-017-02).
func FormNotObject(mediaType, typ string) string {
	if typ == "" {
		typ = "not an object"
	}
	return "the body of this operation is " + Line(mediaType) + " and its schema is not an object (" + Line(typ) + ")"
}

// FormJSONMedia diz se o contentType de um encoding é JSON (application/json
// ou +json), também numa lista separada por vírgula que tenha um
// (SPEC-017-29).
func FormJSONMedia(t string) bool {
	for _, part := range strings.Split(t, ",") {
		b, _, _ := strings.Cut(part, ";")
		if b = strings.ToLower(strings.TrimSpace(b)); b == "application/json" || strings.HasSuffix(b, "+json") {
			return true
		}
	}
	return false
}

// FormExploded diz se um campo objeto do corpo urlencoded vai explodido em
// form, com as propriedades como campos de topo (decisão 5, D2 e D4). enc é
// o encoding do campo, ou nil. É a mesma escolha do invoke para objeto: a CLI
// mascara e a tool deixa de fora as senhas dessas propriedades.
func FormExploded(doc *openapi3.T, enc *openapi3.Encoding) bool {
	bare := enc == nil || enc.Style == "" && enc.Explode == nil && !enc.AllowReserved
	switch {
	case bare && enc != nil && FormJSONMedia(enc.ContentType):
		return false
	case Version(doc) == "swagger 2.0":
		return true
	case bare && (enc == nil || enc.ContentType == "") && doc.IsOpenAPI31OrLater():
		return false // 3.1: objeto sem encoding vai como JSON num par
	}
	style := openapi3.SerializationForm
	if enc != nil && enc.Style != "" {
		style = enc.Style
	}
	explode := style == openapi3.SerializationForm || style == openapi3.SerializationDeepObject
	if enc != nil && enc.Explode != nil {
		explode = *enc.Explode
	}
	return explode && (style == openapi3.SerializationForm || style == openapi3.SerializationSpaceDelimited || style == openapi3.SerializationPipeDelimited)
}

// FormSecretProps são as propriedades de senha do campo objeto s que vão no
// fio como campos de topo (FormExploded), e quais delas o objeto exige.
func FormSecretProps(doc *openapi3.T, enc *openapi3.Encoding, s *openapi3.SchemaRef) (all, required []string) {
	s = withoutNull(s)
	if s == nil || s.Value == nil || len(s.Value.Properties) == 0 || !FormExploded(doc, enc) {
		return nil, nil
	}
	for _, n := range sortedProps(s.Value.Properties) {
		if Secret(n, s.Value.Properties[n]) {
			all = append(all, n)
			if slices.Contains(s.Value.Required, n) {
				required = append(required, n)
			}
		}
	}
	return all, required
}

func sortedProps(ps openapi3.Schemas) []string {
	out := make([]string, 0, len(ps))
	for n := range ps {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}
