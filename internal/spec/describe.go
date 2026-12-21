package spec

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
)

// MaxSummary é o tamanho máximo, em caracteres, do resumo de um description
// no --help, no show e no component:schemas (SPEC-010).
const MaxSummary = 80

// Summary é a primeira linha não vazia de um texto da spec, limpa por Line e
// cortada em MaxSummary caracteres (com "…"). O texto inteiro fica para o
// MCP e para o detalhe do schema.
func Summary(s string) string {
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(Line(l))
		if l == "" {
			continue
		}
		if r := []rune(l); len(r) > MaxSummary {
			return strings.TrimSpace(string(r[:MaxSummary-1])) + "…"
		}
		return l
	}
	return ""
}

// Constraints são as restrições do schema em forma curta, na ordem em que
// aparecem: format, pattern, limites, tamanho, itens, default, const e as
// marcas readOnly, writeOnly e deprecated. Primeiro as do schema direto (com
// os irmãos de um $ref da 3.1 já aplicados), depois as das partes de allOf,
// sem repetir; vale só o primeiro default. enum fica com Enum.
func Constraints(s *openapi3.SchemaRef) []string {
	var out []string
	seen := map[*openapi3.Schema]bool{}
	var walk func(*openapi3.SchemaRef)
	walk = func(s *openapi3.SchemaRef) {
		if s == nil || s.Value == nil || seen[s.Value] {
			return
		}
		seen[s.Value] = true
		isDefault := func(c string) bool { return strings.HasPrefix(c, "default ") }
		for _, c := range ownConstraints(s.Value) {
			if !slices.Contains(out, c) && !(isDefault(c) && slices.ContainsFunc(out, isDefault)) {
				out = append(out, c)
			}
		}
		for _, sub := range s.Value.AllOf {
			walk(sub)
		}
	}
	walk(s)
	return out
}

// ownConstraints são as restrições só do próprio schema.
func ownConstraints(v *openapi3.Schema) []string {
	var out []string
	add := func(format string, a ...any) { out = append(out, Line(fmt.Sprintf(format, a...))) }
	if v.Format != "" {
		add("format %s", v.Format)
	}
	if v.Pattern != "" {
		add("pattern %s", v.Pattern)
	}
	if v.Min != nil {
		if v.ExclusiveMin.IsTrue() {
			add("exclusive minimum %s", num(*v.Min))
		} else {
			add("minimum %s", num(*v.Min))
		}
	}
	if v.ExclusiveMin.Value != nil {
		add("exclusive minimum %s", num(*v.ExclusiveMin.Value))
	}
	if v.Max != nil {
		if v.ExclusiveMax.IsTrue() {
			add("exclusive maximum %s", num(*v.Max))
		} else {
			add("maximum %s", num(*v.Max))
		}
	}
	if v.ExclusiveMax.Value != nil {
		add("exclusive maximum %s", num(*v.ExclusiveMax.Value))
	}
	if v.MultipleOf != nil {
		add("multiple of %s", num(*v.MultipleOf))
	}
	switch {
	case v.MinLength > 0 && v.MaxLength != nil:
		add("length %d..%d", v.MinLength, *v.MaxLength)
	case v.MinLength > 0:
		add("min length %d", v.MinLength)
	case v.MaxLength != nil:
		add("max length %d", *v.MaxLength)
	}
	switch {
	case v.MinItems > 0 && v.MaxItems != nil:
		add("items %d..%d", v.MinItems, *v.MaxItems)
	case v.MinItems > 0:
		add("min items %d", v.MinItems)
	case v.MaxItems != nil:
		add("max items %d", *v.MaxItems)
	}
	if v.UniqueItems {
		add("unique items")
	}
	if v.Default != nil {
		add("default %s", jsonText(v.Default))
	}
	if v.Const != nil {
		add("const %s", jsonText(v.Const))
	}
	if v.ReadOnly {
		add("read-only")
	}
	if v.WriteOnly {
		add("write-only")
	}
	if v.Deprecated {
		add("deprecated")
	}
	return out
}

// num escreve um número sem notação científica (1000000, não 1e+06).
func num(x float64) string { return strconv.FormatFloat(x, 'f', -1, 64) }

// jsonText escreve um valor da spec como JSON compacto (texto entre aspas).
func jsonText(x any) string {
	b, err := json.Marshal(x)
	if err != nil {
		return fmt.Sprint(x)
	}
	return string(b)
}
