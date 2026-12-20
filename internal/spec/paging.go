package spec

import (
	"net/http"
	"sort"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
)

// Onde está a próxima página (Paging.Next).
const (
	NextBody = "body" // next field do objeto da resposta
	NextLink = "link" // header Link com rel="next"
)

// Paging diz como seguir as páginas de uma operação (SPEC-005-01).
type Paging struct {
	Next  string // NextBody ou NextLink
	Items string // propriedade lista do objeto; "" quando a resposta é a lista
}

// Pageable diz se a operação é paginável: GET cuja resposta de sucesso JSON
// declara um next field no objeto ou o header Link, com os itens
// identificáveis (a própria lista, ou a única propriedade lista do objeto).
func Pageable(op Operation) (Paging, bool) {
	if op.Method != http.MethodGet || op.Op == nil || op.Op.Responses == nil {
		return Paging{}, false
	}
	resp := success(op.Op.Responses)
	if resp == nil {
		return Paging{}, false
	}
	mt, _ := JSONMediaType(resp.Content)
	if mt == "" || resp.Content[mt].Schema == nil || resp.Content[mt].Schema.Value == nil {
		return Paging{}, false
	}
	s := resp.Content[mt].Schema
	link := false
	for name := range resp.Headers {
		if strings.EqualFold(name, "Link") {
			link = true
		}
	}
	if s.Value.Type.Includes("array") {
		if link {
			return Paging{Next: NextLink}, true
		}
		return Paging{}, false
	}
	props := map[string]*openapi3.SchemaRef{}
	collect(s, props, map[*openapi3.Schema]bool{})
	var p Paging
	switch {
	case acceptsString(props["next"], map[*openapi3.Schema]bool{}):
		p.Next = NextBody
	case link:
		p.Next = NextLink
	default:
		return Paging{}, false
	}
	var lists []string
	for name, ps := range props {
		if ps != nil && ps.Value != nil && ps.Value.Type.Includes("array") {
			lists = append(lists, name)
		}
	}
	if len(lists) != 1 {
		return Paging{}, false
	}
	p.Items = lists[0]
	return p, true
}

// success é a resposta de sucesso: o menor código 2xx declarado, senão 2XX.
func success(rs *openapi3.Responses) *openapi3.Response {
	var codes []string
	for code := range rs.Map() {
		if len(code) == 3 && code[0] == '2' && code[1] >= '0' && code[1] <= '9' && code[2] >= '0' && code[2] <= '9' {
			codes = append(codes, code)
		}
	}
	sort.Strings(codes)
	for _, code := range append(codes, "2XX", "2xx") {
		if r := rs.Value(code); r != nil && r.Value != nil {
			return r.Value
		}
	}
	return nil
}

// collect junta as propriedades de primeiro nível do schema, inclusive as
// de allOf; seen guarda contra ciclo. A primeira encontrada vence.
func collect(s *openapi3.SchemaRef, out map[string]*openapi3.SchemaRef, seen map[*openapi3.Schema]bool) {
	if s == nil || s.Value == nil || seen[s.Value] {
		return
	}
	seen[s.Value] = true
	for name, p := range s.Value.Properties {
		if _, ok := out[name]; !ok {
			out[name] = p
		}
	}
	for _, sub := range s.Value.AllOf {
		collect(sub, out, seen)
	}
}

// acceptsString diz se o schema aceita texto: tipo string, sem tipo nem
// composição, ou anyOf/oneOf com uma opção que aceita, ou allOf em que
// todas aceitam. Um next que não é texto (objeto, número) não é link.
func acceptsString(s *openapi3.SchemaRef, seen map[*openapi3.Schema]bool) bool {
	if s == nil || s.Value == nil || seen[s.Value] {
		return false
	}
	seen[s.Value] = true
	v := s.Value
	if v.Type.Includes("string") {
		return true
	}
	if len(v.Type.Slice()) > 0 {
		return false
	}
	for _, subs := range []openapi3.SchemaRefs{v.AnyOf, v.OneOf} {
		for _, sub := range subs {
			if acceptsString(sub, seen) {
				return true
			}
		}
	}
	if len(v.AllOf) > 0 {
		for _, sub := range v.AllOf {
			if !acceptsString(sub, seen) {
				return false
			}
		}
		return true
	}
	return len(v.AnyOf) == 0 && len(v.OneOf) == 0
}

// PagingLine descreve se a operação é paginável, para a ajuda e o show.
func PagingLine(op Operation) string {
	p, ok := Pageable(op)
	if !ok {
		return "Pageable: no"
	}
	next := "`next` field"
	if p.Next == NextLink {
		next = "Link header"
	}
	items := "the list itself"
	if p.Items != "" {
		items = "`" + Line(p.Items) + "`"
	}
	return "Pageable: yes (next page: " + next + "; items: " + items + ")"
}
