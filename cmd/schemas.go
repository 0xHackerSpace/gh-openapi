package cmd

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/0xHackerSpace/gh-openapi/internal/registry"
	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
)

const schemasUsage = `Usage: gh openapi component:schemas <spec> [NAME]

Without NAME, lists the schemas in components.schemas with their title or the
first line of their description. With NAME, shows the schema: type,
composition (one of, any of, all of merged, discriminator), each field with
type, required, constraints and the first line of its description, and the
operations that use it (directly or through another schema; parameter,
request body or response; callbacks and webhooks are not followed). Response
schemas of each operation are not shown.`

const schemaPrefix = "#/components/schemas/"

// componentSchemas é gh openapi component:schemas <spec> [NAME] (SPEC-010).
func componentSchemas(args []string, out io.Writer) error {
	if err := helpFlag(args, out, schemasUsage); err != nil {
		return err
	}
	if len(args) < 1 || len(args) > 2 {
		return errors.New("usage: gh openapi component:schemas <spec> [NAME]")
	}
	doc, _, _, err := registry.Resolve(args[0])
	if err != nil {
		return err
	}
	var all openapi3.Schemas
	if doc.Components != nil {
		all = doc.Components.Schemas
	}
	names := make([]string, 0, len(all))
	for n := range all {
		names = append(names, n)
	}
	sort.Strings(names)
	if len(args) == 1 {
		if len(names) == 0 {
			_, err := fmt.Fprintln(out, "No schemas in components.schemas.")
			return err
		}
		w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		for _, n := range names {
			s := all[n]
			d := ""
			if s != nil && s.Value != nil {
				d = spec.Summary(s.Value.Title)
				if d == "" {
					d = spec.Summary(s.Value.Description)
				}
			}
			fmt.Fprintln(w, strings.TrimRight(fmt.Sprintf("%s\t%s\t%s", line(n), listType(s), d), "\t"))
		}
		return w.Flush()
	}
	s := all[args[1]]
	if s == nil || s.Value == nil {
		return fmt.Errorf("schema %q not found in components.schemas (see gh openapi component:schemas <spec>)", args[1])
	}
	showSchema(out, doc, args[1], s)
	return nil
}

func showSchema(out io.Writer, doc *openapi3.T, name string, s *openapi3.SchemaRef) {
	v := s.Value
	fmt.Fprintf(out, "Schema %s\n", line(name))
	if v.Title != "" {
		fmt.Fprintln(out, line(v.Title))
	}
	if v.Description != "" {
		fmt.Fprintf(out, "\n%s\n", strings.TrimSpace(text(v.Description)))
	}
	if l := spec.DocLink(v.ExternalDocs); l != "" {
		fmt.Fprintf(out, "\nExternal docs: %s\n", l)
	}
	fmt.Fprintln(out)
	// Só composição, sem tipo próprio: as linhas de composição abaixo dizem.
	switch t := listType(s); {
	case t == "none (false)":
		fmt.Fprintln(out, "Type: none (false schema: no value is valid)")
	case t == "any":
		fmt.Fprintln(out, "Type: any value")
	case len(v.Type.Slice()) > 0 || len(v.AllOf)+len(v.AnyOf)+len(v.OneOf) == 0:
		fmt.Fprintf(out, "Type: %s\n", t)
	}
	var rules []string
	rules = append(rules, spec.Constraints(s)...)
	if len(v.Enum)+len(v.AllOf) > 0 { // enum de anyOf/oneOf não é do próprio schema
		if enum := spec.Enum(s); len(enum) > 0 {
			rules = append(rules, "values: "+values(enum))
		}
	}
	if len(rules) > 0 {
		fmt.Fprintf(out, "Constraints: %s\n", line(strings.Join(rules, ", ")))
	}
	if len(v.AllOf) > 0 {
		fmt.Fprintf(out, "All of: %s (fields merged below)\n", refNames(v.AllOf))
	}
	if len(v.OneOf) > 0 {
		fmt.Fprintf(out, "One of: %s\n", refNames(v.OneOf))
	}
	if len(v.AnyOf) > 0 {
		fmt.Fprintf(out, "Any of: %s\n", refNames(v.AnyOf))
	}
	if d := v.Discriminator; d != nil {
		fmt.Fprintf(out, "Discriminator: %s", line(d.PropertyName))
		if len(d.Mapping) > 0 {
			var m []string
			for k, r := range d.Mapping {
				m = append(m, line(k)+" = "+line(strings.TrimPrefix(r.Ref, schemaPrefix)))
			}
			sort.Strings(m)
			fmt.Fprintf(out, " (%s)", strings.Join(m, ", "))
		}
		fmt.Fprintln(out)
	}
	if len(v.Defs) > 0 {
		var ds []string
		for n := range v.Defs {
			ds = append(ds, line(n))
		}
		sort.Strings(ds)
		fmt.Fprintf(out, "$defs: %s\n", strings.Join(ds, ", "))
	}
	if names, props, req := objectFields(s); len(names) > 0 {
		fmt.Fprintln(out, "\nFields:")
		w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		for _, n := range names {
			p := props[n]
			fmt.Fprintf(w, "  %s\t%s\n", line(n), describeAs(listType(p), p, req[n], "", spec.Enum(p)))
		}
		w.Flush()
	}
	fmt.Fprintln(out, "\nUsed by:")
	uses := usedBy(doc, name)
	if len(uses) == 0 {
		fmt.Fprintln(out, "  no operation")
	}
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	for _, u := range uses {
		fmt.Fprintf(w, "  %s\t%s %s\t%s\n", line(u.op.ID), u.op.Method, line(u.op.Path), strings.Join(u.where, ", "))
	}
	w.Flush()
}

// listType é o tipo na listagem: o de typeLabel, ou o dos schemas booleanos.
func listType(s *openapi3.SchemaRef) string {
	switch {
	case s == nil || s.Value == nil:
		return ""
	case s.Value.Always != nil && !*s.Value.Always:
		return "none (false)"
	case typeLabel(s) == "":
		return "any"
	}
	return typeLabel(s)
}

func values(enum []any) string {
	vals := make([]string, len(enum))
	for i, x := range enum {
		vals[i] = line(fmt.Sprint(x))
	}
	return strings.Join(vals, ", ")
}

// componentName é o nome do schema de components a que r aponta; "" quando
// r não é $ref para components.schemas (ou é para algo dentro dele).
func componentName(r *openapi3.SchemaRef) string {
	if r == nil {
		return ""
	}
	n, ok := strings.CutPrefix(r.Ref, schemaPrefix)
	if !ok || strings.Contains(n, "/") {
		return ""
	}
	return n
}

// typeLabel é o tipo para leitura: o nome do schema referenciado, "array of
// X", a composição ("one of: A | B") ou o tipo da spec.
func typeLabel(r *openapi3.SchemaRef) string {
	if n := componentName(r); n != "" {
		return line(n)
	}
	if r == nil || r.Value == nil {
		return ""
	}
	v := r.Value
	switch {
	case v.Type.Is("array") && v.Items != nil:
		if t := typeLabel(v.Items); t != "" {
			return "array of " + t
		}
	case v.Type == nil && len(v.OneOf) > 0:
		return "one of: " + refNames(v.OneOf)
	case v.Type == nil && len(v.AnyOf) > 0:
		return "any of: " + refNames(v.AnyOf)
	case v.Type == nil && len(v.AllOf) > 0:
		return "all of: " + refNames(v.AllOf)
	}
	return line(spec.TypeName(r))
}

// refNames junta as partes de uma composição por " | ": nome do schema
// referenciado, senão o tipo, senão "object".
func refNames(rs openapi3.SchemaRefs) string {
	out := make([]string, len(rs))
	for i, r := range rs {
		out[i] = componentName(r)
		if out[i] == "" {
			out[i] = spec.TypeName(r)
			if c := spec.Constraints(r); out[i] != "" && len(c) > 0 {
				out[i] += " (" + strings.Join(c, ", ") + ")"
			}
		}
		if out[i] == "" {
			out[i] = "object"
		}
		out[i] = line(out[i])
	}
	return strings.Join(out, " | ")
}

// objectFields são os campos do schema, com os de allOf mesclados: nomes em
// ordem, schema de cada um e obrigatórios. Um nome repetido fica com o
// primeiro schema achado (as duas restrições valem na validação).
func objectFields(r *openapi3.SchemaRef) ([]string, map[string]*openapi3.SchemaRef, map[string]bool) {
	props := map[string]*openapi3.SchemaRef{}
	req := map[string]bool{}
	seen := map[*openapi3.Schema]bool{}
	var walk func(*openapi3.SchemaRef)
	walk = func(r *openapi3.SchemaRef) {
		if r == nil || r.Value == nil || seen[r.Value] {
			return
		}
		seen[r.Value] = true
		for n, p := range r.Value.Properties {
			if props[n] == nil {
				props[n] = p
			}
		}
		for _, n := range r.Value.Required {
			req[n] = true
		}
		for _, sub := range r.Value.AllOf {
			walk(sub)
		}
	}
	walk(r)
	names := make([]string, 0, len(props))
	for n := range props {
		names = append(names, n)
	}
	sort.Strings(names)
	return names, props, req
}

type use struct {
	op    spec.Operation
	where []string
}

// usedBy são as operações que referenciam o schema, direto ou por outro
// schema, com onde (parâmetro, corpo da requisição, resposta). Compara o
// $ref, não o ponteiro: na 3.1 um $ref com irmãos é uma cópia do alvo.
func usedBy(doc *openapi3.T, name string) []use {
	var out []use
	for _, o := range spec.Operations(doc) {
		var where []string
		add := func(label string, r *openapi3.SchemaRef) {
			if refers(r, name, map[*openapi3.Schema]bool{}) && !slices.Contains(where, label) {
				where = append(where, label)
			}
		}
		for _, p := range append(append(openapi3.Parameters(nil), o.Params...), o.Folded...) { // o do mesmo nível que só difere na caixa também (SPEC-029)
			if p.Value != nil {
				add("parameter "+line(p.Value.Name), p.Value.Schema)
				for _, mt := range sortedContent(p.Value.Content) {
					add("parameter "+line(p.Value.Name), mt)
				}
			}
		}
		if rb := o.Op.RequestBody; rb != nil && rb.Value != nil {
			for _, mt := range sortedContent(rb.Value.Content) {
				add("request body", mt)
			}
		}
		if o.Op.Responses != nil {
			codes := make([]string, 0, o.Op.Responses.Len())
			for c := range o.Op.Responses.Map() {
				codes = append(codes, c)
			}
			sort.Strings(codes)
			for _, c := range codes {
				if r := o.Op.Responses.Value(c); r != nil && r.Value != nil {
					for _, mt := range sortedContent(r.Value.Content) {
						add("response "+line(c), mt)
					}
				}
			}
		}
		if len(where) > 0 {
			out = append(out, use{op: o, where: where})
		}
	}
	return out
}

func sortedContent(c openapi3.Content) []*openapi3.SchemaRef {
	keys := make([]string, 0, len(c))
	for k := range c {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []*openapi3.SchemaRef
	for _, k := range keys {
		if c[k] != nil {
			out = append(out, c[k].Schema)
		}
	}
	return out
}

// refers diz se r é o schema name ou o alcança por qualquer subschema
// (propriedades, itens, composição, condicionais, $defs...). seen cobre
// ciclos. Callbacks e webhooks não contam (SPEC-010, decisão 9).
func refers(r *openapi3.SchemaRef, name string, seen map[*openapi3.Schema]bool) bool {
	if r == nil {
		return false
	}
	if componentName(r) == name {
		return true
	}
	if r.Value == nil || seen[r.Value] {
		return false
	}
	seen[r.Value] = true
	v := r.Value
	subs := []*openapi3.SchemaRef{v.Items, v.Not, v.AdditionalProperties.Schema, v.Contains, v.PropertyNames,
		v.If, v.Then, v.Else, v.ContentSchema, v.UnevaluatedItems.Schema, v.UnevaluatedProperties.Schema}
	for _, m := range []openapi3.Schemas{v.Properties, v.PatternProperties, v.DependentSchemas, v.Defs} {
		for _, p := range m {
			subs = append(subs, p)
		}
	}
	subs = append(subs, v.AllOf...)
	subs = append(subs, v.AnyOf...)
	subs = append(subs, v.OneOf...)
	subs = append(subs, v.PrefixItems...)
	for _, s := range subs {
		if refers(s, name, seen) {
			return true
		}
	}
	return false
}
