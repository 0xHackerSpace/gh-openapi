package invoke

import (
	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
)

// jsonBinary devolve a operação da validação com o schema string binária
// das chaves JSON do corpo trocado por uma cópia sem o format (SPEC-028): a
// kin-openapi v0.154.0 lê esse schema como arquivo cru antes de olhar o
// Content-Type (decodeBody, req_resp_decoder.go:1461) e aceita qualquer
// corpo. Rever ao atualizar a kin-openapi. Nunca altera no lugar: o schema
// é compartilhado com a ajuda, o show, a tool e o corpo arquivo. Sem chave
// afetada, devolve a mesma operação.
func jsonBinary(o *openapi3.Operation) *openapi3.Operation {
	if o == nil || o.RequestBody == nil || o.RequestBody.Value == nil {
		return o
	}
	var content openapi3.Content
	for t, mt := range o.RequestBody.Value.Content {
		if mt == nil || mt.Schema == nil || mt.Schema.Value == nil || !spec.JSONType(t) ||
			!mt.Schema.Value.Type.Is("string") || mt.Schema.Value.Format != "binary" {
			continue
		}
		if content == nil {
			content = openapi3.Content{}
			for k, v := range o.RequestBody.Value.Content {
				content[k] = v
			}
		}
		v, m := *mt.Schema.Value, *mt
		v.Format = ""
		m.Schema = &openapi3.SchemaRef{Value: &v}
		content[t] = &m
	}
	if content == nil {
		return o
	}
	rb := *o.RequestBody.Value
	rb.Content = content
	c := *o
	c.RequestBody = &openapi3.RequestBodyRef{Value: &rb}
	return &c
}
