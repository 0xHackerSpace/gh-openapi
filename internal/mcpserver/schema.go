package mcpserver

import (
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/0xHackerSpace/gh-openapi/internal/catalog"
	"github.com/0xHackerSpace/gh-openapi/internal/invoke"
	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
)

// bodyProp é a propriedade do corpo JSON na entrada da tool.
const bodyProp = "body"

// input é a entrada de uma tool: o schema e, para cada propriedade, o
// parâmetro da operação que ela informa (body fica fora do mapa).
type input struct {
	schema map[string]any
	params map[string]catalog.Param
	paging string      // propriedade que pede todas as páginas; "" = não paginável
	pg     spec.Paging // como seguir as páginas
	// Upload (SPEC-006): campos de arquivo de body (campo -> lista), e se
	// body é o caminho do arquivo inteiro.
	files     map[string]bool
	wholeFile bool
}

// pagingProp é a entrada que pede todas as páginas (SPEC-005-06).
const pagingProp = "paginate"

// pagingDesc descreve a entrada de paginação e os tetos fixos da tool.
func pagingDesc() string {
	l := invoke.ToolLimits
	return fmt.Sprintf("true: follows the pages indicated by the API (up to %d pages, %s items and %s of list) and returns only the list of items, with a summary (pages, items, stop reason and how to continue). Absent or false: a single request.",
		l.Pages, thousands(l.Items), invoke.Size(int64(l.Bytes)))
}

// thousands escreve n com ponto de milhar (1.000).
func thousands(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	return s
}

// propNameRe é o nome de propriedade aceito por clientes MCP.
var propNameRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

var nonProp = regexp.MustCompile(`[^A-Za-z0-9_.-]+`)

// propNames dá o nome da propriedade de cada parâmetro (decisão D1 do
// plano): o nome original quando seguro, não é body e não se repete entre
// path, query e header; senão <in>_<nome limpo>, com sufixo se ainda repetir.
func propNames(ps []catalog.Param) []string {
	count := map[string]int{}
	for _, p := range ps {
		count[p.Name]++
	}
	used := map[string]bool{bodyProp: true}
	out := make([]string, len(ps))
	for i, p := range ps {
		if propNameRe.MatchString(p.Name) && p.Name != bodyProp && count[p.Name] == 1 {
			out[i] = p.Name
			used[p.Name] = true
		}
	}
	for i, p := range ps {
		if out[i] != "" {
			continue
		}
		base := p.In + "_" + strings.Trim(nonProp.ReplaceAllString(p.Name, "_"), "_")
		if len(base) > 60 {
			base = base[:60]
		}
		name := base
		for k := 2; used[name]; k++ {
			name = fmt.Sprintf("%s_%d", base, k)
		}
		out[i] = name
		used[name] = true
	}
	return out
}

// buildInput monta a entrada da tool de uma entrada do catálogo: uma
// propriedade por parâmetro (menos o de credencial, SPEC-003-36) e body
// quando o corpo é JSON. Nada além do que a operação aceita (SPEC-004-14).
func buildInput(e *catalog.Entry, comps openapi3.Schemas) input {
	return build(e, comps, true)
}

// build é buildInput com ou sem os exemplos (SPEC-013); sem eles, só para
// a nota de invisible.
func build(e *catalog.Entry, comps openapi3.Schemas, examples bool) input {
	c := &converter{defs: map[string]any{}, comps: comps, examples: examples}
	props := map[string]any{}
	var required []string
	in := input{params: map[string]catalog.Param{}}
	var ps []catalog.Param
	for _, p := range e.Params {
		if !p.Credential {
			ps = append(ps, p)
		}
	}
	for i, name := range propNames(ps) {
		p := ps[i]
		s := c.convert(p.Schema)
		// Exemplo do parâmetro ou do content substitui o do schema; em
		// parâmetro com content a propriedade é {} e leva qualquer nível.
		if ex := spec.ParamExamples(p.Spec, comps); c.examples && (!ex.Schema || p.Schema == nil) {
			setExamples(s, ex.Values)
		}
		desc := fmt.Sprintf("%s parameter %q.", strings.ToUpper(p.In[:1])+p.In[1:], p.Name)
		if d := strings.TrimSpace(spec.Text(p.Description)); d != "" {
			desc += " " + d
		}
		if invoke.AllowsEmpty(p.Spec) {
			s = orEmpty(s, invoke.Shape(p.Schema) == invoke.ShapeList)
			desc += ` May be sent empty ("").`
		}
		s["description"] = desc
		if p.Spec != nil && p.Spec.Deprecated {
			s["deprecated"] = true
		}
		props[name] = s
		in.params[name] = p
		if p.Required {
			required = append(required, name)
		}
	}
	if pg, ok := spec.Pageable(e.Op); ok {
		// Nunca colide com parâmetro: o parâmetro fica com o nome e a
		// entrada usa openapi_paginate (depois _2, _3...) (SPEC-005-07).
		name := pagingProp
		for k := 1; props[name] != nil; k++ {
			name = "openapi_" + pagingProp
			if k > 1 {
				name = fmt.Sprintf("openapi_%s_%d", pagingProp, k)
			}
		}
		props[name] = map[string]any{"type": "boolean", "description": pagingDesc()}
		in.paging, in.pg = name, pg
	}
	switch {
	case e.Body.Kind == catalog.BodyFile:
		// O nome body já é reservado contra parâmetros: nunca colide e é o
		// mesmo em toda execução (SPEC-006-10).
		props[bodyProp] = map[string]any{"type": "string", "description": "Path of the file sent as the whole body (" +
			spec.Line(strings.Join(e.Body.Format.FileTypes, ", ")) + "), inside the server's authorized directory."}
		in.wholeFile = true
	case (e.Body.Kind == catalog.BodyMultipart || e.Body.Kind == catalog.BodyJSON && e.Body.Format.Multipart != "") && hasFile(e.Fields):
		props[bodyProp] = multipartBody(c, e, &in)
	case e.Body.Kind == catalog.BodyForm:
		props[bodyProp] = formBody(c, e)
	case e.Body.Kind == catalog.BodyJSON || e.Body.Kind == catalog.BodyMultipart:
		s := c.convert(e.Body.Schema)
		if c.examples {
			if ex := spec.MediaExamples(e.Op.Op.RequestBody.Value.Content[e.Body.MediaType], comps); !ex.Schema {
				setExamples(s, ex.Values)
			}
		}
		desc := "JSON body (" + spec.Line(e.Body.MediaType) + ")."
		if e.Body.Kind == catalog.BodyMultipart {
			desc = "multipart/form-data body, text fields only."
		}
		if d, ok := s["description"].(string); ok && d != "" {
			desc += " " + d
		}
		s["description"] = desc
		props[bodyProp] = s
	}
	if props[bodyProp] != nil && e.Body.Required {
		required = append(required, bodyProp)
	}
	in.schema = map[string]any{
		"type":                 "object",
		"properties":           props,
		"additionalProperties": false,
	}
	if len(required) > 0 {
		sort.Strings(required)
		in.schema["required"] = required
	}
	if len(c.defs) > 0 {
		in.schema["$defs"] = c.defs
	}
	return in
}

// orEmpty aceita também "" (e [""] em lista) no parâmetro com
// allowEmptyValue (SPEC-019-25). As anotações ficam no nível de fora, como
// no orNull de value.
func orEmpty(s map[string]any, list bool) map[string]any {
	alts := []any{s, map[string]any{"const": ""}}
	if list {
		alts = append(alts, map[string]any{"type": "array", "items": map[string]any{"const": ""}, "minItems": 1, "maxItems": 1})
	}
	out := map[string]any{"anyOf": alts}
	for _, k := range []string{"title", "description", "default", "deprecated", "examples"} {
		if x, ok := s[k]; ok {
			out[k] = x
			delete(s, k)
		}
	}
	return out
}

// toolExamples aplica os tetos da tool: sem os de mais de MaxExampleLen
// caracteres (nunca cortados), depois os MaxExamples primeiros (SPEC-013-20).
func toolExamples(vs []any) []any {
	var out []any
	for _, v := range vs {
		if len(out) < spec.MaxExamples && utf8.RuneCountInString(spec.ExampleJSON(v)) <= spec.MaxExampleLen {
			out = append(out, v)
		}
	}
	return out
}

// setExamples põe na propriedade os exemplos escolhidos acima do schema, ou
// tira os do schema quando nenhum cabe: níveis não se misturam.
func setExamples(s map[string]any, ex []spec.Example) {
	vs := make([]any, len(ex))
	for i, e := range ex {
		vs[i] = e.Value
	}
	if xs := toolExamples(vs); len(xs) > 0 {
		s["examples"] = xs
	} else {
		delete(s, "examples")
	}
}

func hasFile(fs []catalog.Field) bool {
	for _, f := range fs {
		if f.File {
			return true
		}
	}
	return false
}

// pathDesc descreve a entrada de caminho de um campo de arquivo.
const pathDesc = "File path, inside the server's authorized directory (relative: to the first directory)."

// multipartBody monta body campo a campo: campo de arquivo é o caminho
// (lista: lista de caminhos), campo de texto o schema dele (SPEC-006-10).
// Vale para multipart e para JSON + multipart (NetBox).
func multipartBody(c *converter, e *catalog.Entry, in *input) map[string]any {
	in.files = map[string]bool{}
	props := map[string]any{}
	var req []string
	for _, f := range e.Fields {
		if f.File {
			in.files[f.Name] = f.List
			var s map[string]any
			if f.List {
				s = map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "List of file paths, inside the server's authorized directory (relative: to the first directory)."}
			} else {
				s = map[string]any{"type": "string", "description": pathDesc}
			}
			if strings.Contains(spec.TypeName(f.Schema), "null") {
				s["type"] = []any{s["type"], "null"}
			}
			props[f.Name] = s
		} else {
			props[f.Name] = c.convert(f.Schema)
		}
		if f.Required && (f.Schema == nil || f.Schema.Value == nil || !f.Schema.Value.ReadOnly) {
			req = append(req, f.Name)
		}
	}
	desc := "multipart/form-data body: file fields take the file path."
	if e.Body.Kind == catalog.BodyJSON {
		desc = "JSON body (" + spec.Line(e.Body.MediaType) + "); with a path in a file field, it is sent as multipart/form-data with all fields."
	}
	s := map[string]any{"type": "object", "properties": props, "description": desc}
	if len(req) > 0 {
		sort.Strings(req)
		s["required"] = req
	}
	return s
}

// formBody monta body do urlencoded campo a campo, sem os campos de senha
// (SPEC-017-08, 47): converter o schema inteiro levaria o campo para $defs
// quando o corpo é $ref. Os exemplos de corpo inteiro não entram (podem
// trazer a senha); os de cada campo seguem pelo convert.
func formBody(c *converter, e *catalog.Entry) map[string]any {
	props := map[string]any{}
	var req []string
	for _, f := range e.Fields {
		// Campo cujo const, enum ou ramos exigem a senha é senha (SPEC-022).
		if f.Secret || len(f.ValueSecrets.Required) > 0 {
			continue
		}
		props[f.Name] = c.convert(dropProps(f.Schema, append(slices.Clone(f.SecretProps), f.ValueSecrets.Keys...)))
		if f.Required && (f.Schema == nil || f.Schema.Value == nil || !f.Schema.Value.ReadOnly) {
			req = append(req, f.Name)
		}
	}
	s := map[string]any{"type": "object", "description": "Body " + spec.Line(e.Body.MediaType) + ": give the fields as an object; sent form-encoded."}
	if len(props) > 0 {
		s["properties"] = props
	}
	if len(req) > 0 {
		sort.Strings(req)
		s["required"] = req
	}
	return s
}

// dropProps é uma cópia de r sem as propriedades names (senha de objeto
// explodido, D4), também nos ramos de anyOf/oneOf (o "ou null") e allOf
// (SPEC-025), e nas chaves de const, example, examples, default e enum; o
// ramo anyOf/oneOf que exige um desses nomes sai inteiro. A
// cópia sai do $ref: o $defs do componente segue inteiro para quem mais o usa.
func dropProps(r *openapi3.SchemaRef, names []string) *openapi3.SchemaRef {
	if len(names) == 0 {
		return r
	}
	return dropPropsIn(r, names, map[*openapi3.Schema]*openapi3.SchemaRef{})
}

// dropPropsIn é dropProps com as cópias já feitas: um ciclo (anyOf com $ref
// ao próprio schema) aponta para a cópia, sem descer de novo.
func dropPropsIn(r *openapi3.SchemaRef, names []string, done map[*openapi3.Schema]*openapi3.SchemaRef) *openapi3.SchemaRef {
	if r == nil || r.Value == nil {
		return r
	}
	if c, ok := done[r.Value]; ok {
		return c
	}
	v := *r.Value
	out := &openapi3.SchemaRef{Value: &v}
	done[r.Value] = out
	if len(v.Properties) > 0 {
		v.Properties = openapi3.Schemas{}
		for n, p := range r.Value.Properties {
			if !slices.Contains(names, n) {
				v.Properties[n] = p
			}
		}
	}
	// Também em ramo sem properties, como o {required: [password]} da 3.1 (SPEC-025, decisão 6).
	v.Required = slices.DeleteFunc(slices.Clone(v.Required), func(n string) bool { return slices.Contains(names, n) })
	// Um exemplo ou default de objeto com a chave de senha a poria de volta na tool.
	strip := func(x any) any {
		m, ok := x.(map[string]any)
		if !ok {
			return x
		}
		c := map[string]any{}
		for k, val := range m {
			if !slices.Contains(names, k) {
				c[k] = val
			}
		}
		return c
	}
	stripAll := func(xs []any) []any {
		if xs == nil {
			return nil
		}
		out := make([]any, len(xs))
		for i, x := range xs {
			out[i] = strip(x)
		}
		return out
	}
	v.Example, v.Default, v.Const = strip(v.Example), strip(v.Default), strip(v.Const)
	v.Examples, v.Enum = stripAll(v.Examples), stripAll(v.Enum)
	branches := func(rs openapi3.SchemaRefs, alt bool) openapi3.SchemaRefs {
		var out openapi3.SchemaRefs
		for _, b := range rs {
			// Alternativa que exige a senha sai inteira: sem o required, casaria
			// com valores que a spec recusa, e o oneOf com dois ramos (PR #128).
			if alt && requiresAny(b, names, map[*openapi3.Schema]bool{}) {
				continue
			}
			out = append(out, dropPropsIn(b, names, done))
		}
		if alt && len(rs) > 0 && len(out) == 0 {
			out = openapi3.SchemaRefs{{Value: &openapi3.Schema{Not: &openapi3.SchemaRef{Value: &openapi3.Schema{}}}}} // nenhum valor sem a senha
		}
		return out
	}
	v.AnyOf, v.OneOf, v.AllOf = branches(v.AnyOf, true), branches(v.OneOf, true), branches(v.AllOf, false)
	return out
}

// requiresAny diz se o required de r, ou de um ramo allOf dele, cita um dos
// nomes.
func requiresAny(r *openapi3.SchemaRef, names []string, seen map[*openapi3.Schema]bool) bool {
	if r == nil || r.Value == nil || seen[r.Value] {
		return false
	}
	seen[r.Value] = true
	if slices.ContainsFunc(r.Value.Required, func(n string) bool { return slices.Contains(names, n) }) {
		return true
	}
	return slices.ContainsFunc(r.Value.AllOf, func(b *openapi3.SchemaRef) bool { return requiresAny(b, names, seen) })
}

const componentPrefix = "#/components/schemas/"

// converter leva um schema da spec ao JSON Schema 2020-12 da tool,
// percorrendo o openapi3.Schema (não o JSON dele): $ref de componente vira
// #/$defs/X (só os usados, ciclo coberto), nullable e exclusive* booleanos
// da 3.0 viram a forma 2020-12, e palavras só do OpenAPI saem.
type converter struct {
	defs     map[string]any
	comps    openapi3.Schemas // components.schemas da spec: fonte dos $defs
	visiting map[*openapi3.Schema]bool
	examples bool // false: sem examples (nota de invisible)
}

func (c *converter) convert(r *openapi3.SchemaRef) map[string]any {
	if r == nil || r.Value == nil {
		return map[string]any{}
	}
	if name, ok := strings.CutPrefix(r.Ref, componentPrefix); ok && name != "" && !strings.Contains(name, "/") {
		key := strings.Trim(nonProp.ReplaceAllString(name, "_"), "_")
		// Na 3.1 um $ref com irmãos (description, restrições) chega como
		// cópia do alvo com os irmãos aplicados: o $defs vem do componente,
		// e o description de quem usa vai ao lado do $ref (SPEC-010).
		target := r.Value
		if t := c.comps[name]; t != nil && t.Value != nil {
			target = t.Value
		}
		if _, done := c.defs[key]; !done {
			c.defs[key] = map[string]any{} // reserva antes: cobre o ciclo
			c.defs[key] = c.value(target)
		}
		out := map[string]any{"$ref": "#/$defs/" + key}
		if r.Value != target {
			c.siblings(out, r.Value, target)
		}
		return out
	}
	if c.visiting == nil {
		c.visiting = map[*openapi3.Schema]bool{}
	}
	if c.visiting[r.Value] {
		return map[string]any{} // ciclo sem $ref de componente: aceita qualquer valor
	}
	c.visiting[r.Value] = true
	defer delete(c.visiting, r.Value)
	return c.value(r.Value)
}

// siblings põe ao lado do $ref o que os irmãos dele mudaram no alvo (#40).
// O kin-openapi aplica as anotações (description, default, readOnly...) na
// cópia e junta as restrições (maximum, pattern...) num allOf ao fim do do
// alvo: as anotações saem pela diferença, as restrições soltas.
func (c *converter) siblings(out map[string]any, v, target *openapi3.Schema) {
	got, base := c.value(v), c.value(target)
	// A nota do discriminator já está no $defs: ao lado do $ref, só o
	// description do irmão.
	if n := c.note(v); n != "" {
		for _, m := range []map[string]any{got, base} {
			switch d, ok := m["description"].(string); {
			case d == n:
				delete(m, "description")
			case ok:
				m["description"] = strings.TrimSuffix(d, " "+n)
			}
		}
	}
	for k, x := range got {
		if k != "allOf" && k != "examples" && !reflect.DeepEqual(x, base[k]) {
			out[k] = x
		}
	}
	// O example ao lado vale sobre o examples do componente, que a cópia
	// também traz: a diferença genérica o perderia (SPEC-013-15).
	if xs := toolExamples(spec.SiblingExamples(v, target)); c.examples && len(xs) > 0 {
		out["examples"] = xs
	}
	if n := len(target.AllOf); len(v.AllOf) > n {
		var rest []any
		for _, conj := range c.list(v.AllOf[n:]) {
			m := conj.(map[string]any)
			clash := false
			for k := range m {
				if _, ok := out[k]; ok {
					clash = true
				}
			}
			if clash {
				rest = append(rest, m)
				continue
			}
			for k, x := range m {
				out[k] = x
			}
		}
		if len(rest) > 0 {
			out["allOf"] = rest
		}
	}
}

// boolSchema põe k (additionalProperties, unevaluated*) como schema ou booleano.
func (c *converter) boolSchema(m map[string]any, k string, b openapi3.BoolSchema) {
	if b.Schema != nil {
		m[k] = c.convert(b.Schema)
	} else if b.Has != nil {
		m[k] = *b.Has
	}
}

// schemas converte um mapa de subschemas (patternProperties, dependentSchemas).
func (c *converter) schemas(ss openapi3.Schemas) map[string]any {
	out := map[string]any{}
	for n, r := range ss {
		out[n] = c.convert(r)
	}
	return out
}

func (c *converter) list(rs openapi3.SchemaRefs) []any {
	out := make([]any, len(rs))
	for i, r := range rs {
		out[i] = c.convert(r)
	}
	return out
}

func (c *converter) value(v *openapi3.Schema) map[string]any {
	// Schema booleano (3.1): false não aceita nada, e {} aceitaria tudo (#39).
	if v.Always != nil && !*v.Always {
		return map[string]any{"not": map[string]any{}}
	}
	m := map[string]any{}
	// Com composição, null no type não basta: cada parte também teria de
	// aceitá-lo. O schema inteiro vira uma das opções (SPEC-004-30, #51).
	orNull := v.Nullable && (len(v.AllOf)+len(v.AnyOf)+len(v.OneOf) > 0 || v.Not != nil)
	nullable := v.Nullable && !orNull
	types := v.Type.Slice()
	if nullable && len(types) > 0 && !v.Type.Includes("null") {
		types = append(types[:len(types):len(types)], "null")
	}
	switch len(types) {
	case 0:
	case 1:
		m["type"] = types[0]
	default:
		m["type"] = types
	}
	set := func(k string, x any, ok bool) {
		if ok {
			m[k] = x
		}
	}
	set("title", spec.Line(v.Title), v.Title != "")
	set("description", spec.Text(v.Description), v.Description != "")
	if n := c.note(v); n != "" {
		if d, ok := m["description"].(string); ok && d != "" {
			n = d + " " + n
		}
		m["description"] = n
	}
	set("format", v.Format, v.Format != "")
	if len(v.Enum) > 0 {
		enum := append([]any{}, v.Enum...)
		if nullable && !containsNil(enum) {
			enum = append(enum, nil)
		}
		m["enum"] = enum
	}
	set("const", v.Const, v.Const != nil)
	set("default", v.Default, v.Default != nil)
	set("pattern", v.Pattern, v.Pattern != "")
	set("minLength", v.MinLength, v.MinLength > 0)
	if v.MaxLength != nil {
		m["maxLength"] = *v.MaxLength
	}
	if v.Min != nil {
		if v.ExclusiveMin.IsTrue() {
			m["exclusiveMinimum"] = *v.Min
		} else {
			m["minimum"] = *v.Min
		}
	}
	if v.Max != nil {
		if v.ExclusiveMax.IsTrue() {
			m["exclusiveMaximum"] = *v.Max
		} else {
			m["maximum"] = *v.Max
		}
	}
	if v.ExclusiveMin.Value != nil {
		m["exclusiveMinimum"] = *v.ExclusiveMin.Value
	}
	if v.ExclusiveMax.Value != nil {
		m["exclusiveMaximum"] = *v.ExclusiveMax.Value
	}
	if v.MultipleOf != nil {
		m["multipleOf"] = *v.MultipleOf
	}
	set("minItems", v.MinItems, v.MinItems > 0)
	if v.MaxItems != nil {
		m["maxItems"] = *v.MaxItems
	}
	set("uniqueItems", true, v.UniqueItems)
	set("minProperties", v.MinProps, v.MinProps > 0)
	if v.MaxProps != nil {
		m["maxProperties"] = *v.MaxProps
	}
	set("readOnly", true, v.ReadOnly)
	set("writeOnly", true, v.WriteOnly)
	set("deprecated", true, v.Deprecated)
	if xs := toolExamples(spec.SchemaValues(v)); c.examples && len(xs) > 0 {
		m["examples"] = xs
	}
	if v.Items != nil {
		m["items"] = c.convert(v.Items)
	}
	if len(v.PrefixItems) > 0 {
		m["prefixItems"] = c.list(v.PrefixItems)
	}
	if len(v.Properties) > 0 {
		props := map[string]any{}
		for n, p := range v.Properties {
			props[n] = c.convert(p)
		}
		m["properties"] = props
	}
	// Campo readOnly obrigatório não é exigido na requisição, como na
	// validação (SPEC-004-32).
	var req []string
	for _, n := range v.Required {
		if p := v.Properties[n]; p == nil || p.Value == nil || !p.Value.ReadOnly {
			req = append(req, n)
		}
	}
	set("required", req, len(req) > 0)
	c.boolSchema(m, "additionalProperties", v.AdditionalProperties)
	c.boolSchema(m, "unevaluatedProperties", v.UnevaluatedProperties)
	c.boolSchema(m, "unevaluatedItems", v.UnevaluatedItems)
	set("patternProperties", c.schemas(v.PatternProperties), len(v.PatternProperties) > 0)
	set("dependentSchemas", c.schemas(v.DependentSchemas), len(v.DependentSchemas) > 0)
	set("dependentRequired", v.DependentRequired, len(v.DependentRequired) > 0)
	if v.Contains != nil {
		m["contains"] = c.convert(v.Contains)
	}
	if v.MinContains != nil {
		m["minContains"] = *v.MinContains
	}
	if v.MaxContains != nil {
		m["maxContains"] = *v.MaxContains
	}
	// Palavras de subschema da 3.1 que a validação aplica (#42).
	for k, r := range map[string]*openapi3.SchemaRef{"propertyNames": v.PropertyNames, "if": v.If, "then": v.Then, "else": v.Else} {
		if r != nil {
			m[k] = c.convert(r)
		}
	}
	set("allOf", c.list(v.AllOf), len(v.AllOf) > 0)
	set("anyOf", c.list(v.AnyOf), len(v.AnyOf) > 0)
	set("oneOf", c.list(v.OneOf), len(v.OneOf) > 0)
	if v.Not != nil {
		m["not"] = c.convert(v.Not)
	}
	if orNull {
		out := map[string]any{"anyOf": []any{m, map[string]any{"type": "null"}}}
		// As anotações são do campo, não só da opção que não é null.
		for _, k := range []string{"title", "description", "default", "readOnly", "writeOnly", "deprecated", "examples"} {
			if x, ok := m[k]; ok {
				out[k] = x
				delete(m, k)
			}
		}
		return out
	}
	return m
}

// note descreve a união discriminada válida: a propriedade e a variante que
// cada valor indica, sem restringir o schema (SPEC-015-19 a 21). União com
// discriminator defeituoso fica sem nota (decidido pelo Ian em 2026-12-30).
func (c *converter) note(v *openapi3.Schema) string {
	u, _ := spec.Discriminated(v, c.comps)
	if u == nil {
		return ""
	}
	var pairs []string
	for _, val := range u.Values() {
		x, _ := u.Variant(val)
		pairs = append(pairs, spec.Quote(val)+" = "+spec.Escape(x.Name))
	}
	return "Discriminator: property " + spec.Quote(u.Property) + "; " + strings.Join(pairs, ", ") + "."
}

func containsNil(vs []any) bool {
	for _, v := range vs {
		if v == nil {
			return true
		}
	}
	return false
}
