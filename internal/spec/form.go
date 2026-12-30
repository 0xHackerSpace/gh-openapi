package spec

import (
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
