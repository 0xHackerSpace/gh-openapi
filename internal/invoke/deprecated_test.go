package invoke

import (
	"errors"
	"slices"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/spec"
)

// SPEC-014-11, 15: o aviso nasce em Prepare, só depois de validar.
func TestPrepareAvisaDeprecated(t *testing.T) {
	doc, err := spec.Load("../../testdata/deprecated.yaml")
	if err != nil {
		t.Fatal(err)
	}
	prepare := func(key string, in Input) ([]string, error) {
		o, err := spec.Find(doc, key)
		if err != nil {
			t.Fatal(err)
		}
		req, _, err := Prepare(doc, o, "http://dep.example.com", in)
		if err != nil {
			return nil, err
		}
		return Warnings(req), nil
	}
	want := "deprecated operation: DELETE /itens/{id}"
	if w, err := prepare("deleteItem", Input{Params: map[string][]string{"id": {"1"}}}); err != nil || !slices.Contains(w, want) {
		t.Errorf("com a marca: %q %v", w, err)
	}
	if w, err := prepare("deleteVivo", Input{Params: map[string][]string{"id": {"1"}}}); err != nil || len(w) != 0 {
		t.Errorf("sem a marca: %q %v", w, err)
	}
	var ve *ValidationError
	if _, err := prepare("deleteItem", Input{Params: map[string][]string{"id": {"x"}}}); !errors.As(err, &ve) || len(ve.Warnings) != 0 {
		t.Errorf("recusada: %v", err)
	}
}
