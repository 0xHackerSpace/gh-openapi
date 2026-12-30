package spec

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/getkin/kin-openapi/openapi3"
)

// Tetos dos exemplos (SPEC-013-18 a 20): por lugar e, em caracteres (runas
// do JSON compacto, antes dos escapes), por exemplo.
const MaxExamples, MaxExampleLen = 3, 2000

// Example é um exemplo com valor; Name vazio quando não é nomeado.
type Example struct {
	Name  string
	Value any
}

// External é um exemplo nomeado com externalValue, nunca buscado
// (SPEC-013-21, 22).
type External struct{ Name, URL string }

// Examples é a escolha para um parâmetro ou corpo: os valores do primeiro
// nível com valor, os externos do próprio objeto e se o nível escolhido foi
// o do schema (ou nenhum).
type Examples struct {
	Values   []Example
	External []External
	Schema   bool
}

// SchemaValues são os exemplos do próprio schema: examples na ordem da
// lista; sem eles, example como lista de um item.
func SchemaValues(v *openapi3.Schema) []any {
	if v == nil {
		return nil
	}
	if out := jsonable(v.Examples); len(out) > 0 {
		return out
	}
	return jsonable([]any{v.Example})
}

// SiblingExamples é o que um $ref da 3.1 declarou ao lado: a biblioteca
// entrega a cópia do alvo com os irmãos aplicados, e o irmão é a diferença.
// O example ao lado vale sobre o examples do componente (decisão do Ian).
func SiblingExamples(v, target *openapi3.Schema) []any {
	if v == nil || target == nil || v == target {
		return nil
	}
	if !reflect.DeepEqual(v.Examples, target.Examples) {
		if out := jsonable(v.Examples); len(out) > 0 {
			return out
		}
	}
	if !reflect.DeepEqual(v.Example, target.Example) {
		return jsonable([]any{v.Example})
	}
	return nil
}

// SchemaExamples são os exemplos de um schema: os declarados ao lado do
// $ref, quando há; senão os do próprio schema.
func SchemaExamples(r *openapi3.SchemaRef, comps openapi3.Schemas) []any {
	if r == nil || r.Value == nil {
		return nil
	}
	if name, ok := strings.CutPrefix(r.Ref, "#/components/schemas/"); ok {
		if t := comps[name]; t != nil {
			if out := SiblingExamples(r.Value, t.Value); len(out) > 0 {
				return out
			}
		}
	}
	return SchemaValues(r.Value)
}

// ParamExamples escolhe os exemplos de um parâmetro (SPEC-013, níveis 1 a 5):
// os do parâmetro; em parâmetro com content, os do media type dele; e os do
// schema. Os externos são os do parâmetro e os do media type.
func ParamExamples(p *openapi3.Parameter, comps openapi3.Schemas) Examples {
	if p == nil {
		return Examples{Schema: true}
	}
	named, ext := namedExamples(p.Examples)
	ex := Examples{External: ext}
	schema := p.Schema
	keys := make([]string, 0, len(p.Content))
	for k, mt := range p.Content {
		if mt != nil && p.Schema == nil {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	// content no lugar de schema: uma entrada só; com mais, a primeira por
	// nome, para a escolha ser a mesma em toda execução (SPEC-013-08).
	for _, k := range keys[:min(len(keys), 1)] {
		mt := p.Content[k]
		mNamed, mExt := namedExamples(mt.Examples)
		ex.External = append(ex.External, mExt...)
		if len(named) == 0 && !valued(p.Example) {
			return pick(ex, mNamed, mt.Example, mt.Schema, comps)
		}
		schema = mt.Schema
	}
	return pick(ex, named, p.Example, schema, comps)
}

// MediaExamples escolhe os exemplos de um corpo pelo media type.
func MediaExamples(mt *openapi3.MediaType, comps openapi3.Schemas) Examples {
	if mt == nil {
		return Examples{Schema: true}
	}
	named, ext := namedExamples(mt.Examples)
	return pick(Examples{External: ext}, named, mt.Example, mt.Schema, comps)
}

// pick aplica os níveis examples, example e schema; níveis não se misturam.
func pick(ex Examples, named []Example, one any, schema *openapi3.SchemaRef, comps openapi3.Schemas) Examples {
	switch {
	case len(named) > 0:
		ex.Values = named
	case valued(one):
		ex.Values = []Example{{Value: one}}
	default:
		ex.Schema = true
		for _, v := range SchemaExamples(schema, comps) {
			ex.Values = append(ex.Values, Example{Value: v})
		}
	}
	return ex
}

// namedExamples lê examples em ordem alfabética de nome: com value entra
// nos valores, com externalValue nos externos (os dois, se tiver os dois).
func namedExamples(m openapi3.Examples) (vals []Example, ext []External) {
	names := make([]string, 0, len(m))
	for n := range m {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		r := m[n]
		if r == nil || r.Value == nil {
			continue
		}
		if valued(r.Value.Value) {
			vals = append(vals, Example{Name: n, Value: r.Value.Value})
		}
		if r.Value.ExternalValue != "" {
			ext = append(ext, External{Name: n, URL: r.Value.ExternalValue})
		}
	}
	return vals, ext
}

// valued diz se v é um exemplo com valor: false, 0 e "" valem.
func valued(v any) bool { return len(jsonable([]any{v})) > 0 }

// jsonable tira nil e o que não vira JSON (não derruba o schema da tool).
func jsonable(vs []any) []any {
	var out []any
	for _, v := range vs {
		if v == nil {
			continue
		}
		if _, err := json.Marshal(v); err == nil {
			out = append(out, v)
		}
	}
	return out
}

// ExampleJSON é o valor em JSON compacto, sem o escape HTML (&, < e >
// aparecem como são, comuns em filtros).
func ExampleJSON(v any) string {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		return fmt.Sprint(v)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// Escape troca caracteres de controle e de formato (bidi, largura zero,
// tags) por escapes \u (par UTF-16 acima de U+FFFF); o resto fica igual.
func Escape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case !unicode.IsControl(r) && !unicode.Is(unicode.Cf, r):
			b.WriteRune(r)
		case r > 0xFFFF:
			hi, lo := utf16.EncodeRune(r)
			fmt.Fprintf(&b, `\u%04x\u%04x`, hi, lo)
		default:
			fmt.Fprintf(&b, `\u%04x`, r)
		}
	}
	return b.String()
}
