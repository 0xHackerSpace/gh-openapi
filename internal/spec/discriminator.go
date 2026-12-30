package spec

import (
	"fmt"
	"sort"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
)

// Variant é a variante de uma união discriminada: o schema e o nome do
// componente.
type Variant struct {
	Schema *openapi3.SchemaRef
	Name   string
}

// Union é uma união discriminada (oneOf ou anyOf com discriminator) já
// resolvida: a propriedade e a variante que cada valor reconhecido indica.
type Union struct {
	Property string
	to       map[string]Variant
}

// Values devolve os valores reconhecidos, sem repetição, em ordem de bytes.
func (u *Union) Values() []string {
	out := make([]string, 0, len(u.to))
	for v := range u.to {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// Variant devolve a variante que o valor indica.
func (u *Union) Variant(value string) (Variant, bool) {
	v, ok := u.to[value]
	return v, ok
}

// Discriminated resolve o discriminator de uma união (SPEC-015-01 a 04).
// Devolve nil e "" quando v não tem discriminator ou não tem oneOf nem
// anyOf (a base de herança por allOf fica fora, SPEC-015-23), e nil e o
// motivo, em inglês, quando o discriminator é defeituoso (SPEC-015-17).
// Valores reconhecidos: as chaves do mapping e o nome de componente de cada
// variante que não é chave do mapping (aí vale o mapping).
func Discriminated(v *openapi3.Schema, comps openapi3.Schemas) (*Union, string) {
	if v == nil || v.Discriminator == nil || len(v.OneOf)+len(v.AnyOf) == 0 {
		return nil, ""
	}
	d := v.Discriminator
	if d.PropertyName == "" {
		return nil, "propertyName is empty"
	}
	byName := map[string]*openapi3.SchemaRef{}
	var names []string
	for _, r := range append(append(openapi3.SchemaRefs{}, v.OneOf...), v.AnyOf...) {
		name, ok := componentName(r.Ref)
		switch {
		case ok:
			if byName[name] == nil {
				names = append(names, name)
			}
			byName[name] = r
		case onlyNull(r):
		default:
			return nil, "a variant is not a reference to #/components/schemas"
		}
	}
	u := &Union{Property: d.PropertyName, to: map[string]Variant{}}
	keys := make([]string, 0, len(d.Mapping))
	for k := range d.Mapping {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		target := d.Mapping[k].Ref
		name, ok := target, !strings.Contains(target, "/")
		if !ok {
			name, ok = componentName(target)
		}
		switch {
		case !ok:
			return nil, fmt.Sprintf("mapping %s points to %s, which is not in #/components/schemas", Quote(k), Quote(target))
		case comps[name] == nil:
			return nil, fmt.Sprintf("mapping %s points to %s, which does not exist", Quote(k), Quote(target))
		case byName[name] == nil:
			return nil, fmt.Sprintf("mapping %s points to %s, which is not one of the variants", Quote(k), Quote(target))
		}
		u.to[k] = Variant{byName[name], name}
	}
	for _, n := range names {
		if _, taken := u.to[n]; !taken {
			u.to[n] = Variant{byName[n], n}
		}
	}
	return u, ""
}

// componentName é o nome em "#/components/schemas/<Nome>", sem outra "/".
func componentName(ref string) (string, bool) {
	name, ok := strings.CutPrefix(ref, "#/components/schemas/")
	return name, ok && name != "" && !strings.Contains(name, "/")
}

// onlyNull diz se a variante só aceita null: type null (3.1) ou nullable
// com enum [null] (3.0). Ela não entra nos valores reconhecidos.
func onlyNull(r *openapi3.SchemaRef) bool {
	if r == nil || r.Value == nil {
		return false
	}
	v := r.Value
	if t := v.Type.Slice(); len(t) == 1 && t[0] == "null" {
		return true
	}
	return v.Nullable && len(v.Enum) == 1 && v.Enum[0] == nil && len(v.Type.Slice()) == 0
}

// Quote é o texto como string JSON, com os caracteres de formato (bidi,
// largura zero) também em escape \u: nada sai cru, e o valor escrito no
// JSON da chamada é o mesmo (SPEC-015-12, 20; SPEC-004-41).
func Quote(s string) string { return Escape(ExampleJSON(s)) }
