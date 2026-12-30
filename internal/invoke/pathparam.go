package invoke

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"

	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
)

// Formas de um parâmetro de path (SPEC-012).
const (
	ShapeScalar = ""
	ShapeList   = "array"
	ShapeObject = "object"
)

// Shape diz a forma do valor pelo tipo do schema, sem "null": só array é
// lista, só object é objeto; o resto (uniões incluídas) é escalar.
func Shape(s *openapi3.SchemaRef) string {
	var ts []string
	for _, t := range strings.Split(spec.TypeName(s), "|") {
		if t != "" && t != "null" {
			ts = append(ts, t)
		}
	}
	if len(ts) == 1 && (ts[0] == ShapeList || ts[0] == ShapeObject) {
		return ts[0]
	}
	return ShapeScalar
}

// pathValue é um parâmetro de path da 3.x montado no estilo declarado.
type pathValue struct {
	seg   string // o que substitui {nome} na URL
	check string // escalar: o texto que o decoder da kin-openapi valida
	typed any    // lista ou objeto: o valor validado com VisitJSON
	empty bool   // conta como não informado (SPEC-012-21)
}

// buildPath monta o valor de um parâmetro de path conforme style e explode
// (SPEC-012). O que é dado vai escapado; os delimitadores, literais.
func buildPath(p *openapi3.Parameter, vs []string) (pathValue, error) {
	refuse := func(format string, a ...any) error {
		return &ValidationError{Problems: []Problem{{In: "path", Name: p.Name, Reason: fmt.Sprintf(format, a...)}}}
	}
	switch p.Style {
	case "", openapi3.SerializationSimple, openapi3.SerializationMatrix, openapi3.SerializationLabel:
	default:
		return pathValue{}, refuse("style %q is not valid for a path parameter (only simple, matrix and label)", spec.Line(p.Style))
	}
	sm, err := p.SerializationMethod()
	if err != nil {
		return pathValue{}, refuse("%v", err)
	}
	style, explode := sm.Style, sm.Explode
	name := url.PathEscape(p.Name)
	esc := url.PathEscape
	dotted := func(s string) bool {
		return style == openapi3.SerializationLabel && explode && strings.Contains(s, ".")
	}

	switch Shape(p.Schema) {
	case ShapeList:
		if len(vs) == 0 {
			return pathValue{empty: true}, nil
		}
		items, typed := make([]string, len(vs)), make([]any, len(vs))
		for i, v := range vs {
			if dotted(v) {
				return pathValue{}, refuse("item %q contains '.', the item separator of style label with explode", spec.Line(v))
			}
			typed[i] = itemValue(itemsOf(p.Schema, map[*openapi3.Schema]bool{}), v)
			items[i] = esc(v)
		}
		var seg string
		switch {
		case style == openapi3.SerializationLabel && explode:
			seg = "." + strings.Join(items, ".")
		case style == openapi3.SerializationLabel:
			seg = "." + strings.Join(items, ",")
		case style == openapi3.SerializationMatrix && explode:
			for _, it := range items {
				seg += matrix(name, it)
			}
		case style == openapi3.SerializationMatrix:
			seg = matrix(name, strings.Join(items, ","))
		default:
			seg = strings.Join(items, ",")
		}
		// [""] em simple: segmento vazio, como o escalar "" (decisão do Ian).
		return pathValue{seg: seg, typed: typed, empty: seg == ""}, nil
	case ShapeObject:
		raw := ""
		if len(vs) > 0 {
			raw = vs[len(vs)-1]
		}
		props, obj, err := readObject(raw)
		if err != nil {
			return pathValue{}, refuse("%v", err)
		}
		if len(props) == 0 {
			return pathValue{empty: true}, nil
		}
		var parts []string
		for _, kv := range props {
			if dotted(kv[0]) || dotted(kv[1]) {
				return pathValue{}, refuse("property %q contains '.' in its name or value, the separator of style label with explode", spec.Line(kv[0]))
			}
			k, v := esc(kv[0]), esc(kv[1])
			if !explode {
				parts = append(parts, k, v)
				continue
			}
			k, v = strings.ReplaceAll(k, "=", "%3D"), strings.ReplaceAll(v, "=", "%3D")
			if style == openapi3.SerializationMatrix {
				parts = append(parts, matrix(k, v))
			} else {
				parts = append(parts, k+"="+v)
			}
		}
		var seg string
		switch {
		case style == openapi3.SerializationMatrix && explode:
			seg = strings.Join(parts, "")
		case style == openapi3.SerializationMatrix:
			seg = matrix(name, strings.Join(parts, ","))
		case style == openapi3.SerializationLabel && explode:
			seg = "." + strings.Join(parts, ".")
		case style == openapi3.SerializationLabel:
			seg = "." + strings.Join(parts, ",")
		default:
			seg = strings.Join(parts, ",")
		}
		return pathValue{seg: seg, typed: obj}, nil
	}
	v := ""
	if len(vs) > 0 {
		v = vs[len(vs)-1]
	}
	switch style {
	case openapi3.SerializationLabel:
		return pathValue{seg: "." + esc(v), check: "." + v}, nil
	case openapi3.SerializationMatrix:
		return pathValue{seg: matrix(name, esc(v)), check: ";" + p.Name + "=" + v}, nil
	}
	return pathValue{seg: esc(v), check: v}, nil
}

// matrix é ";nome=valor", ou ";nome" com valor vazio (SPEC-012-19).
func matrix(name, v string) string {
	if v == "" {
		return ";" + name
	}
	return ";" + name + "=" + v
}

// itemsOf acha o schema dos itens de uma lista, também declarada por
// composição (anyOf, oneOf, allOf, o caminho de spec.TypeName); nil se não
// houver, e o item fica como texto.
func itemsOf(s *openapi3.SchemaRef, seen map[*openapi3.Schema]bool) *openapi3.SchemaRef {
	if s == nil || s.Value == nil || seen[s.Value] {
		return nil
	}
	seen[s.Value] = true
	if s.Value.Items != nil {
		return s.Value.Items
	}
	for _, subs := range []openapi3.SchemaRefs{s.Value.AnyOf, s.Value.OneOf, s.Value.AllOf} {
		for _, sub := range subs {
			if it := itemsOf(sub, seen); it != nil {
				return it
			}
		}
	}
	return nil
}

// itemValue converte o texto de um item de lista pelo schema de items; sem
// tipo declarado, ou sem conversão possível, fica o texto, e a validação
// acusa o tipo. O número fica com os dígitos (json.Number).
func itemValue(items *openapi3.SchemaRef, v string) any {
	raw, err := FieldValue(items, v)
	if spec.TypeName(items) == "" || err != nil {
		return v
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var out any
	if d.Decode(&out) != nil {
		return v
	}
	return out
}

// readObject lê um objeto JSON de propriedades escalares na ordem em que
// vieram (pares nome, texto), e o mesmo objeto com json.Number para validar.
// Recusa o que não é objeto, nome repetido, propriedade objeto, lista ou
// null (decisão do Ian) e sobra depois do '}'.
func readObject(raw string) ([][2]string, map[string]any, error) {
	bad := errors.New("the value must be a JSON object with scalar properties, e.g. {\"a\":1}")
	d := json.NewDecoder(strings.NewReader(raw))
	d.UseNumber()
	if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
		return nil, nil, bad
	}
	var props [][2]string
	obj := map[string]any{}
	for d.More() {
		tok, err := d.Token()
		if err != nil {
			return nil, nil, bad
		}
		k := tok.(string) // dentro de objeto, o Decoder só devolve nome como string
		if _, dup := obj[k]; dup {
			return nil, nil, fmt.Errorf("property %q is repeated", spec.Line(k))
		}
		tok, err = d.Token()
		if err != nil {
			return nil, nil, bad
		}
		var text string
		switch v := tok.(type) {
		case string:
			text = v
		case json.Number:
			text = v.String()
		case bool:
			text = strconv.FormatBool(v)
		case nil:
			return nil, nil, fmt.Errorf("property %q is null; only text, number or boolean is accepted", spec.Line(k))
		default:
			return nil, nil, fmt.Errorf("property %q is an object or a list; only text, number or boolean is accepted", spec.Line(k))
		}
		props = append(props, [2]string{k, text})
		obj[k] = tok
	}
	if _, err := d.Token(); err != nil {
		return nil, nil, bad
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, nil, bad
	}
	return props, obj, nil
}

// FieldValue converte o texto de uma flag de campo (ou de um item de lista
// de path) em JSON pelo tipo do schema: null literal se aceita null; texto
// se aceita string; senão número ou booleano.
func FieldValue(s *openapi3.SchemaRef, v string) (json.RawMessage, error) {
	t := map[string]bool{}
	for _, n := range strings.Split(spec.TypeName(s), "|") {
		t[n] = true
	}
	switch {
	case v == "null" && t["null"]:
		return json.RawMessage("null"), nil
	case t["string"]:
		return json.Marshal(v)
	}
	// json.Valid recusa "+5" e "007", que ParseInt aceitaria.
	if t["integer"] && json.Valid([]byte(v)) {
		if _, err := strconv.ParseInt(v, 10, 64); err == nil {
			return json.RawMessage(v), nil
		}
	}
	if t["number"] && json.Valid([]byte(v)) {
		if _, err := strconv.ParseFloat(v, 64); err == nil {
			return json.RawMessage(v), nil
		}
	}
	if t["boolean"] && (v == "true" || v == "false") {
		return json.RawMessage(v), nil
	}
	return nil, fmt.Errorf("%q is not of type %s", v, spec.TypeName(s))
}
