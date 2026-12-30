package invoke

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
)

// O discriminator só escreve a mensagem: o aceitar ou recusar segue com a
// kin-openapi (SPEC-015-05).

// components é o components.schemas da spec, ou nil.
func components(doc *openapi3.T) openapi3.Schemas {
	if doc == nil || doc.Components == nil {
		return nil
	}
	return doc.Components.Schemas
}

// discriminatorWarnings avisa cada discriminator defeituoso do corpo JSON,
// nas posições em que ele valeria: raiz, properties, items, partes de allOf
// e variantes de uniões discriminadas válidas. Sob not, if/then/else,
// additionalProperties e união sem discriminator ele não vale e não é
// avisado (SPEC-015-17; decidido pelo Ian em 2026-12-30).
func discriminatorWarnings(body *openapi3.SchemaRef, comps openapi3.Schemas) []string {
	var w warnings
	walkSchemas([]*openapi3.SchemaRef{body}, func(v *openapi3.Schema) []*openapi3.SchemaRef {
		next := append([]*openapi3.SchemaRef{v.Items}, v.AllOf...)
		next = append(next, sortedProps(v)...)
		u, why := spec.Discriminated(v, comps)
		if why != "" {
			w.add(fmt.Sprintf("discriminator %s ignored: %s", spec.Quote(v.Discriminator.PropertyName), why))
		}
		if u != nil {
			next = append(append(next, v.OneOf...), v.AnyOf...)
		}
		return next
	})
	return w.out
}

// explainer reescreve, num corpo JSON já recusado, o erro de cada união
// discriminada (sítio) com a variante que o valor indica.
type explainer struct {
	opts   []openapi3.SchemaValidationOption // as do corpo no openapi3filter
	sites  map[string][]site                 // caminho absoluto -> uniões ali
	prefix string                            // caminho do valor validado
	drop   func(Problem) bool                // readOnly obrigatório ausente
	busy   map[*site]bool                    // em explicação: não casa de novo
}

// site é uma união discriminada válida no corpo, com o valor nela.
type site struct {
	d     *openapi3.Discriminator
	u     *spec.Union
	value any
}

type siteKey struct {
	s    *openapi3.Schema
	path string
}

// newExplainer monta o explainer do corpo; nil se o corpo não decodifica.
func newExplainer(doc *openapi3.T, op spec.Operation, schema *openapi3.SchemaRef, body []byte) *explainer {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber() // como o openapi3filter
	var v any
	if dec.Decode(&v) != nil {
		return nil
	}
	opts := []openapi3.SchemaValidationOption{openapi3.VisitAsRequest(), openapi3.MultiErrors(), openapi3.SetSchemaRegexCompiler(lenientRegex)}
	if doc.IsOpenAPI31OrLater() {
		opts = append(opts, openapi3.EnableJSONSchema2020())
	}
	ex := &explainer{opts: opts, sites: map[string][]site{}, busy: map[*site]bool{}, drop: func(p Problem) bool {
		p.In = "body"
		return readOnlyMissing(op, p)
	}}
	ex.collect(schema, v, "", components(doc), map[siteKey]bool{})
	return ex
}

// collect acha os sítios descendo pelo schema junto com o valor: properties
// presentes, cada item, partes de allOf e a variante indicada de uma união
// discriminada válida (SPEC-015-13). Não desce em not, additionalProperties
// nem em união sem discriminator.
func (ex *explainer) collect(s *openapi3.SchemaRef, v any, path string, comps openapi3.Schemas, seen map[siteKey]bool) {
	if s == nil || s.Value == nil || seen[siteKey{s.Value, path}] {
		return
	}
	seen[siteKey{s.Value, path}] = true
	sv := s.Value
	if u, _ := spec.Discriminated(sv, comps); u != nil {
		ex.sites[path] = append(ex.sites[path], site{sv.Discriminator, u, v})
		if obj, ok := v.(map[string]any); ok {
			if val, ok := obj[u.Property].(string); ok {
				if x, ok := u.Variant(val); ok {
					ex.collect(x.Schema, v, path, comps, seen)
				}
			}
		}
	}
	for _, p := range sv.AllOf {
		ex.collect(p, v, path, comps, seen)
	}
	switch x := v.(type) {
	case map[string]any:
		for n, p := range sv.Properties {
			if xv, ok := x[n]; ok {
				ex.collect(p, xv, joinPath(path, n), comps, seen)
			}
		}
	case []any:
		for i, it := range x {
			ex.collect(sv.Items, it, joinPath(path, strconv.Itoa(i)), comps, seen)
		}
	}
}

func joinPath(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	}
	return a + "/" + b
}

// at é o caminho absoluto de um caminho relativo ao valor validado.
func (ex *explainer) at(name string) string {
	if ex == nil {
		return name
	}
	return joinPath(ex.prefix, name)
}

// atAll põe o prefixo nos nomes dos problemas.
func (ex *explainer) atAll(ps []Problem) []Problem {
	for i := range ps {
		ps[i].Name = ex.at(ps[i].Name)
	}
	return ps
}

// blocks diz se algum problema sobra depois do filtro de readOnly.
func (ex *explainer) blocks(ps []Problem) bool {
	for _, q := range ps {
		if !ex.drop(q) {
			return true
		}
	}
	return false
}

// maxShown é o teto, em caracteres, do valor não reconhecido na mensagem.
const maxShown = 100

// explain troca a subárvore de erro de uma união discriminada pela
// explicação do sítio: a propriedade ausente, que não é string ou com valor
// não reconhecido lista os valores reconhecidos; com valor reconhecido, os
// problemas da variante indicada, validada sozinha com o subvalor
// (SPEC-015-06 a 14). Valor que não é objeto fica como antes (SPEC-015-08).
func (ex *explainer) explain(se *openapi3.SchemaError) ([]Problem, bool) {
	if ex == nil || len(ex.sites) == 0 {
		return nil, false
	}
	switch se.SchemaField {
	case "oneOf", "anyOf", "discriminator":
	default:
		return nil, false
	}
	path := ex.at(strings.Join(se.JSONPointer(), "/"))
	here := ex.sites[path]
	var s *site
	for i := range here {
		// Sem o schema do erro não dá para saber se é esta união ou outro
		// oneOf/anyOf no mesmo caminho: fica o erro de antes.
		if se.Schema != nil && se.Schema.Discriminator == here[i].d {
			s = &here[i]
			break
		}
	}
	if s == nil || ex.busy[s] {
		return nil, false // a variante que contém a própria união: erro como antes
	}
	obj, ok := s.value.(map[string]any)
	if !ok {
		return nil, false
	}
	p := spec.Quote(s.u.Property)
	vals := s.u.Values()
	for i, v := range vals {
		vals[i] = spec.Quote(v)
	}
	known := "; recognized values: " + strings.Join(vals, ", ")
	raw, present := obj[s.u.Property]
	val, isStr := raw.(string)
	x, found := s.u.Variant(val)
	// O motivo de antes, nomes com o prefixo; sem nada que bloqueie (só
	// readOnly obrigatório ausente), a união não é o que recusou o corpo.
	before := schemaProblems(se, &explainer{prefix: ex.prefix})
	if !ex.blocks(before) {
		return before, true
	}
	switch {
	case !present:
		return []Problem{{Name: path, Reason: "discriminator property " + p + " is missing" + known}}, true
	case !isStr:
		return []Problem{{Name: path, Reason: "discriminator property " + p + " is not a string" + known}}, true
	case !found:
		shown := val
		if r := []rune(val); len(r) > maxShown {
			shown = string(r[:maxShown]) + "…"
		}
		return []Problem{{Name: path, Reason: "discriminator property " + p + " has the unrecognized value " + spec.Quote(shown) + known}}, true
	}
	var out []Problem
	if err := x.Schema.Value.VisitJSON(s.value, ex.opts...); err != nil {
		ex.busy[s] = true
		out = schemaProblems(err, &explainer{opts: ex.opts, sites: ex.sites, prefix: path, drop: ex.drop, busy: ex.busy})
		delete(ex.busy, s)
	}
	if !ex.blocks(out) {
		out = before // a variante passa sozinha: o motivo de antes, com a variante
	}
	suffix := fmt.Sprintf(" (%s: %s indicates %s)", p, spec.Quote(val), spec.Escape(x.Name))
	for i := range out {
		out[i].Reason += suffix
	}
	return out, true
}
