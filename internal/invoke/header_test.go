package invoke

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/spec"
)

// Erro de validação de header nomeia o header e a regra, sem repetir o
// valor (SPEC-003-35), na 3.0 e na 3.1.
func TestErroDeHeaderSemValor(t *testing.T) {
	for _, f := range []string{"../../testdata/auth-um.yaml", "../../testdata/auth.yaml"} {
		doc := loadFile(t, f)
		op, _ := spec.Find(doc, "listItens")
		for _, c := range []struct{ header, value, rule string }{
			{"X-Trace", "SENTINELA-enum", "enum"},
			{"X-Pattern", "SENTINELA-1", "pattern ^[a-z]+$"},
			{"X-Curto", "SENTINELA", "maxLength 3"},
			{"X-Num", "SENTINELA", "is not of type integer"},
		} {
			for _, by := range []string{"-p", "-H"} {
				in := Input{}
				if by == "-p" {
					in.Params = map[string][]string{c.header: {c.value}}
				} else {
					in.Header = http.Header{}
					in.Header.Set(c.header, c.value)
				}
				_, _, err := Prepare(doc, op, "http://x", in)
				var ve *ValidationError
				if !errors.As(err, &ve) {
					t.Fatalf("%s %s %s: %v", f, c.header, by, err)
				}
				if strings.Contains(err.Error(), "SENTINELA") {
					t.Errorf("%s %s %s: valor no erro: %s", f, c.header, by, err)
				}
				for _, p := range ve.Problems {
					if strings.Contains(p.Reason, "SENTINELA") || strings.Contains(p.Name, "SENTINELA") {
						t.Errorf("%s %s: valor no Problem %+v", f, c.header, p)
					}
				}
				if len(ve.Problems) != 1 || ve.Problems[0].Name != c.header || !strings.Contains(ve.Problems[0].Reason, c.rule) {
					t.Errorf("%s %s %s: %+v", f, c.header, by, ve.Problems)
				}
			}
		}
	}
}
