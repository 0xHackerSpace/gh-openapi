// Package spec carrega uma especificação OpenAPI e localiza suas operações.
package spec

import (
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
)

// Operation é uma operação da spec já com método e caminho resolvidos.
type Operation struct {
	ID     string // operationId, ou "METHOD /path" quando ausente
	Method string
	Path   string
	Op     *openapi3.Operation
	Params openapi3.Parameters // parâmetros do path item + da operação
}

// Load lê a spec de um arquivo local ou de uma URL http(s).
func Load(ref string) (*openapi3.T, error) {
	loader := openapi3.NewLoader()
	loader.IsExternalRefsAllowed = true
	if u, err := url.Parse(ref); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
		return loader.LoadFromURI(u)
	}
	return loader.LoadFromFile(ref)
}

// Operations devolve todas as operações, ordenadas por caminho e método.
func Operations(doc *openapi3.T) []Operation {
	var ops []Operation
	for path, item := range doc.Paths.Map() {
		for method, op := range item.Operations() {
			id := op.OperationID
			if id == "" {
				id = method + " " + path
			}
			params := append(openapi3.Parameters{}, item.Parameters...)
			params = append(params, op.Parameters...)
			ops = append(ops, Operation{ID: id, Method: method, Path: path, Op: op, Params: params})
		}
	}
	sort.Slice(ops, func(i, j int) bool {
		if ops[i].Path != ops[j].Path {
			return ops[i].Path < ops[j].Path
		}
		return ops[i].Method < ops[j].Method
	})
	return ops
}

// Find localiza uma operação por operationId ou por "METHOD /path".
func Find(doc *openapi3.T, key string) (Operation, error) {
	ops := Operations(doc)
	for _, o := range ops {
		if o.ID == key || strings.EqualFold(o.Method+" "+o.Path, key) {
			return o, nil
		}
	}
	return Operation{}, fmt.Errorf("operação %q não encontrada (use 'gh openapi list')", key)
}

// HasTag diz se a operação tem a tag.
func (o Operation) HasTag(tag string) bool {
	for _, t := range o.Op.Tags {
		if t == tag {
			return true
		}
	}
	return false
}
