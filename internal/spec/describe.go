package spec

import (
	"encoding/json"
	"fmt"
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
// marcas readOnly, writeOnly e deprecated. Só o schema direto (com os
// irmãos de um $ref da 3.1 já aplicados); enum fica com Enum.
func Constraints(s *openapi3.SchemaRef) []string {
	if s == nil || s.Value == nil {
		return nil
	}
	v := s.Value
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
			add("exclusive minimum %v", *v.Min)
		} else {
			add("minimum %v", *v.Min)
		}
	}
	if v.ExclusiveMin.Value != nil {
		add("exclusive minimum %v", *v.ExclusiveMin.Value)
	}
	if v.Max != nil {
		if v.ExclusiveMax.IsTrue() {
			add("exclusive maximum %v", *v.Max)
		} else {
			add("maximum %v", *v.Max)
		}
	}
	if v.ExclusiveMax.Value != nil {
		add("exclusive maximum %v", *v.ExclusiveMax.Value)
	}
	if v.MultipleOf != nil {
		add("multiple of %v", *v.MultipleOf)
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

// jsonText escreve um valor da spec como JSON compacto (texto entre aspas).
func jsonText(x any) string {
	b, err := json.Marshal(x)
	if err != nil {
		return fmt.Sprint(x)
	}
	return string(b)
}
