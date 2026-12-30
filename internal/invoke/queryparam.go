package invoke

// Política da query (SPEC-018): recusas, colisões, vazios e null, sobre o
// mecanismo de style.go.

import (
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
)

// queryEscaper codifica toda a query: espaço sempre %20 (decisão D1).
var queryEscaper = Escaper{Space: "%20"}

// collectionSep é o separador codificado de cada collectionFormat do
// Swagger 2.0 (SPEC-018-35): a vírgula vai literal.
var collectionSep = map[string]string{",": ",", " ": "%20", "\t": "%09", "|": "%7C"}

// queryValue é um parâmetro de query montado.
type queryValue struct {
	pairs []Pair
	typed any      // objeto ou lista sem explode: validado com VisitJSON
	empty bool     // objeto {}: não informado (SPEC-018-23)
	keys  []string // nomes crus que o objeto põe na query (SPEC-018-27 a 30)
	check []string // com allowReserved: os valores como o servidor os lê, validados pela kin (SPEC-019-20)
}

// AllowsEmpty diz se o parâmetro aceita ir vazio (nome=) sem conferir o
// schema: query, com schema, allowEmptyValue e estilo form (ou ausente).
// Em spaceDelimited, pipeDelimited e deepObject, e fora da query, o campo é
// ignorado (SPEC-019-23 e 27, SPEC-018-39).
func AllowsEmpty(p *openapi3.Parameter) bool {
	return p != nil && p.In == "query" && p.Schema != nil && p.AllowEmptyValue &&
		(p.Style == "" || p.Style == openapi3.SerializationForm)
}

// served é o dado como o servidor o lê depois do envio com e: com
// allowReserved, o %XX válido já chega decodificado (SPEC-019-20).
func served(e Escaper, x string) string {
	if !e.Reserved {
		return x
	}
	d, _ := url.QueryUnescape(e.Data(x, "")) // Data só produz escapes válidos
	return d
}

// servedJSON aplica served às strings de um valor tipado, em qualquer nível.
func servedJSON(e Escaper, v any) any {
	switch t := v.(type) {
	case string:
		return served(e, t)
	case map[string]any:
		for k, x := range t {
			t[k] = servedJSON(e, x)
		}
	case []any:
		for i, x := range t {
			t[i] = servedJSON(e, x)
		}
	}
	return v
}

// typedQuery diz se o parâmetro de query da 3.x é validado pelo valor
// tipado, fora da rota da kin-openapi: objeto, e lista sem explode (o
// decoder da biblioteca dividiria a vírgula do dado).
func typedQuery(p *openapi3.Parameter) bool {
	if p == nil || p.In != "query" || spec.Separator(spec.Collection(p)) != "" {
		return false
	}
	return Shape(p.Schema) == ShapeObject || querySep(p) != ""
}

// buildQuery monta um parâmetro de query conforme style e explode (SPEC-018).
// sep é o separador do collectionFormat do Swagger 2.0 ("" na 3.x).
func buildQuery(p *openapi3.Parameter, vs []string, sep string) (queryValue, error) {
	refuse := func(format string, a ...any) (queryValue, error) {
		return queryValue{}, &ValidationError{Problems: []Problem{{In: "query", Name: p.Name, Reason: fmt.Sprintf(format, a...)}}}
	}
	e := queryEscaper
	if sep != "" {
		return queryValue{pairs: []Pair{Delimited(p.Name, vs, collectionSep[sep], e)}}, nil
	}
	switch p.Style {
	case "", openapi3.SerializationForm, openapi3.SerializationSpaceDelimited, openapi3.SerializationPipeDelimited, openapi3.SerializationDeepObject:
	default:
		return refuse("style %q is not valid for a query parameter (only form, spaceDelimited, pipeDelimited and deepObject)", spec.Line(p.Style))
	}
	sm, err := p.SerializationMethod()
	if err != nil {
		return refuse("%v", err)
	}
	style, explode := sm.Style, sm.Explode
	deep := style == openapi3.SerializationDeepObject
	e.Reserved = p.AllowReserved && p.Schema != nil // só na 3.x: o 2.0 não tem o campo

	switch {
	case Shape(p.Schema) == ShapeObject:
		if len(vs) > 1 {
			return refuse("given more than once; give a single JSON object") // SPEC-018-14
		}
		v, typed, err := ReadJSON(vs[0])
		if errors.Is(err, errNotJSON) || err == nil && v.Kind != KindObject {
			return refuse(`the value must be a JSON object, e.g. '{"a":1}'`)
		}
		if err != nil {
			return refuse("%v", err)
		}
		if len(v.Props) == 0 {
			return queryValue{empty: true}, nil
		}
		if err := queryPolicy(v, nil, deep); err != nil {
			return refuse("%v", err)
		}
		pairs, err := Serialize(p.Name, v, style, explode, e)
		if err != nil {
			return refuse("%v", err)
		}
		qv := queryValue{pairs: pairs, typed: servedJSON(e, typed)}
		switch {
		case deep:
			qv.keys = deepKeys(p.Name, v)
		case explode:
			for _, pr := range v.Props {
				qv.keys = append(qv.keys, pr.Name)
			}
		}
		return qv, nil
	case strings.Contains(spec.TypeName(p.Schema), "array"): // também a lista declarada por composição
		list, typed := Value{Kind: KindList}, make([]any, len(vs))
		items := itemsOf(p.Schema, map[*openapi3.Schema]bool{})
		for i, x := range vs {
			list.Items = append(list.Items, Value{Text: x})
			typed[i] = itemValue(items, served(e, x))
		}
		pairs, err := Serialize(p.Name, list, style, explode, e)
		if err != nil {
			return refuse("%v", err)
		}
		qv := queryValue{pairs: pairs}
		if !explode {
			qv.typed = typed
		} else if e.Reserved {
			qv.check = servedAll(e, vs)
		}
		return qv, nil
	}
	var pairs []Pair
	for _, x := range vs {
		ps, err := Serialize(p.Name, Value{Text: x}, style, explode, e)
		if err != nil {
			return refuse("%v", err)
		}
		pairs = append(pairs, ps...)
	}
	qv := queryValue{pairs: pairs}
	if e.Reserved {
		qv.check = servedAll(e, vs)
	}
	return qv, nil
}

func servedAll(e Escaper, vs []string) []string {
	out := make([]string, len(vs))
	for i, x := range vs {
		out[i] = served(e, x)
	}
	return out
}

// queryPolicy recusa o que a query não leva, em qualquer nível: propriedade
// null (SPEC-018-25) e, em deepObject, nome com '[' ou ']' (SPEC-018-33).
func queryPolicy(v Value, path []string, deep bool) error {
	for _, p := range v.Props {
		at := append(append([]string(nil), path...), p.Name)
		name := spec.Line(strings.Join(at, "/"))
		switch {
		case p.Value.Kind == KindNull:
			return fmt.Errorf("property %q is null; null cannot be sent in the query", name)
		case deep && strings.ContainsAny(p.Name, "[]"):
			return fmt.Errorf("property %q has '[' or ']' in its name, the delimiters of style deepObject", name)
		}
		if err := queryPolicy(p.Value, at, deep); err != nil {
			return err
		}
	}
	for _, it := range v.Items {
		if err := queryPolicy(it, path, deep); err != nil {
			return err
		}
	}
	return nil
}

// deepKeys são as chaves cruas de deepObject (color[a][b]), antes do escape.
func deepKeys(key string, v Value) []string {
	var out []string
	for _, p := range v.Props {
		k := key + "[" + p.Name + "]"
		if p.Value.Kind == KindObject {
			out = append(out, deepKeys(k, p.Value)...)
		} else {
			out = append(out, k)
		}
	}
	return out
}

// queryPart são os pares de um parâmetro, para montar a query em ordem.
type queryPart struct {
	name  string
	pairs []Pair
	keys  []string
}

// joinQuery monta a query: as partes em ordem (estável) do nome do
// parâmetro, como url.Values.Encode fazia; dentro de cada uma, a ordem
// informada (SPEC-018-11).
func joinQuery(parts []queryPart) string {
	sort.SliceStable(parts, func(i, j int) bool { return parts[i].name < parts[j].name })
	var all []Pair
	for _, p := range parts {
		all = append(all, p.pairs...)
	}
	return Join(all)
}

// collisions recusa a chave que um objeto põe na query com o nome de outro
// parâmetro de query declarado, informado ou não (SPEC-018-27, 29, 30), ou
// que outro objeto informado também põe (SPEC-018-28).
func collisions(op spec.Operation, parts []queryPart) error {
	declared := map[string]bool{}
	for _, p := range op.Params {
		if p.Value != nil && p.Value.In == "query" {
			declared[p.Value.Name] = true
		}
	}
	by := map[string]string{}
	for _, part := range parts {
		for _, k := range part.keys {
			reason := ""
			switch {
			case k != part.name && declared[k]:
				reason = fmt.Sprintf("property %q collides with the query parameter %q", spec.Line(k), spec.Line(k))
			case by[k] != "" && by[k] != part.name:
				reason = fmt.Sprintf("property %q is also given by the query parameter %q", spec.Line(k), spec.Line(by[k]))
			}
			if reason != "" {
				return &ValidationError{Problems: []Problem{{In: "query", Name: part.name, Reason: reason}}}
			}
			by[k] = part.name
		}
	}
	return nil
}
