package spec

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/getkin/kin-openapi/openapi3"
)

// Resumo: primeira linha não vazia, sem controle, cortada por caractere
// (SPEC-010-01).
func TestSummary(t *testing.T) {
	longo := strings.Repeat("ação ", 30)
	for in, want := range map[string]string{
		"":                          "",
		"\n\n  Primeira.\nSegunda.": "Primeira.",
		"cor\x1b[31m vermelha":      "cor [31m vermelha",
		"curto":                     "curto",
	} {
		if got := Summary(in); got != want {
			t.Errorf("Summary(%q) = %q, want %q", in, got, want)
		}
	}
	got := Summary(longo)
	if n := utf8.RuneCountInString(got); n > MaxSummary || !strings.HasSuffix(got, "…") || !utf8.ValidString(got) {
		t.Errorf("corte: %d runas, %q", n, got)
	}
}

// Restrições em forma curta, 3.0 e 3.1 (SPEC-010-02).
func TestConstraints(t *testing.T) {
	five, ten, zero := uint64(5), uint64(10), 0.0
	s := &openapi3.Schema{Format: "email", Pattern: "^a$", MinLength: 2, MaxLength: &ten,
		MinItems: 1, MaxItems: &five, UniqueItems: true, Default: "x", Const: 3.0, ReadOnly: true, Deprecated: true}
	s.Min = &zero
	s.WithExclusiveMin(true)                                          // 3.0
	s.ExclusiveMax = openapi3.ExclusiveBound{Value: &[]float64{9}[0]} // 3.1
	got := strings.Join(Constraints(openapi3.NewSchemaRef("", s)), ", ")
	want := `format email, pattern ^a$, exclusive minimum 0, exclusive maximum 9, length 2..10, items 1..5, unique items, default "x", const 3, read-only, deprecated`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	one := 1e6
	got = strings.Join(Constraints(openapi3.NewSchemaRef("", &openapi3.Schema{Min: &zero, Max: &one, MaxLength: &ten, WriteOnly: true})), ", ")
	if got != "minimum 0, maximum 1000000, max length 10, write-only" {
		t.Errorf("got %s", got)
	}
	if Constraints(nil) != nil || Constraints(&openapi3.SchemaRef{}) != nil {
		t.Error("nil")
	}
}

// Restrições das partes de allOf: as do schema direto primeiro, sem repetir,
// com um default só, e ciclo (SPEC-010-18).
func TestConstraintsAllOf(t *testing.T) {
	ten, one := uint64(10), 1.0
	part := openapi3.NewSchemaRef("", &openapi3.Schema{Pattern: "^a$", MaxLength: &ten, Default: "a"})
	s := &openapi3.Schema{MaxLength: &ten, Default: "b"}
	s.AllOf = openapi3.SchemaRefs{{Value: s}, part, nil,
		{Value: &openapi3.Schema{AllOf: openapi3.SchemaRefs{part, {Value: &openapi3.Schema{Min: &one}}}}}}
	if got := strings.Join(Constraints(openapi3.NewSchemaRef("", s)), ", "); got != `max length 10, default "b", pattern ^a$, minimum 1` {
		t.Errorf("got %s", got)
	}
	if got := strings.Join(Constraints(&openapi3.SchemaRef{Value: &openapi3.Schema{AllOf: openapi3.SchemaRefs{part}}}), ", "); got != `pattern ^a$, max length 10, default "a"` {
		t.Errorf("só a parte: %s", got)
	}
}
