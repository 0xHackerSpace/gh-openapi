package spec

import (
	"net/http"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
)

// ignoredHeaders são os headers que a OAS manda ignorar como parâmetro, na
// forma canônica: vêm do corpo, das respostas e dos esquemas de segurança.
var ignoredHeaders = map[string]bool{"Accept": true, "Content-Type": true, "Authorization": true}

// IgnoredHeader diz se p é um header que a OAS manda ignorar: in header e
// nome Accept, Content-Type ou Authorization, sem caixa, pela forma
// canônica, como o openapi3filter (SPEC-029, decisões 1 e 3). Vale com
// schema ou com content (SPEC-029-22).
func IgnoredHeader(p *openapi3.Parameter) bool {
	return p != nil && p.In == "header" && ignoredHeaders[http.CanonicalHeaderKey(p.Name)]
}

// Replaces diz se p, do path item, é substituído por um parâmetro de ops,
// da operação: mesmo in e mesmo nome, com caixa exata, e em header sem
// caixa (decisão 6).
func Replaces(ops openapi3.Parameters, p *openapi3.Parameter) bool {
	if p == nil {
		return false
	}
	for _, o := range ops {
		if v := o.Value; v != nil && v.In == p.In && (v.Name == p.Name || p.In == "header" && strings.EqualFold(v.Name, p.Name)) {
			return true
		}
	}
	return false
}

// IgnoredKey diz se a chave de -p aponta um header ignorado da operação:
// <nome> ou header:<nome>, nome sem caixa contra op.Ignored. A chave que é
// nome de parâmetro de op.Params não é (SPEC-029-12). Devolve o nome
// declarado.
func IgnoredKey(op Operation, key string) (string, bool) {
	for _, p := range op.Params {
		if p.Value != nil && p.Value.Name == key {
			return "", false
		}
	}
	name := strings.TrimPrefix(key, "header:")
	for _, p := range op.Ignored {
		if p.Value != nil && strings.EqualFold(p.Value.Name, name) {
			return p.Value.Name, true
		}
	}
	return "", false
}
