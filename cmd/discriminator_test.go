package cmd

import (
	"regexp"
	"strings"
	"testing"
)

var flagHint = regexp.MustCompile(` \(-f [^)]*=\.\.\.\)`)

var discFiles = map[string]string{
	"30":   "../testdata/discriminator-30.yaml",
	"31":   "../testdata/discriminator-31.yaml",
	"2020": "../testdata/discriminator-31-2020.yaml",
}

// problemLines são as linhas de problema do erro de validação, sem a dica
// de flag, que cada forma da CLI escreve do seu jeito.
func problemLines(s string) string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if strings.HasPrefix(l, "  - ") {
			out = append(out, flagHint.ReplaceAllString(l, ""))
		}
	}
	return strings.Join(out, "\n")
}

// T05, SPEC-015-17, 18: comando gerado, call (por nome e por arquivo) e
// --dry-run trazem as mesmas linhas de problema, nada é enviado, e o aviso
// do discriminator defeituoso sai no stderr. O registro aceita mapping com
// destino inexistente.
func TestDiscriminatorNaCLI(t *testing.T) {
	for v, f := range discFiles {
		isolate(t)
		a := novoAlvo(t, 204)
		errOut := capturaStderr(t)
		mustRun(t, "api", "add", "disc", f)
		for _, c := range []struct {
			cmd, id, body, want, warn string
		}{
			{"anyof", "anyOf", `{"petType":"dog","bark":"woofwoof","name":"toolongname"}`, `  - field bark: `, ""},
			{"nested", "nested", `{"pets":[{"petType":"cat","name":"a"},{"bark":"x"}]}`, `  - field pets/1: discriminator property "petType" is missing; recognized values: "Cat", "Dog", "Lizard", "cat", "dog", "lizard"`, ""},
			{"bad-outside", "badOutside", `{"petType":"Cat","name":"toolongname"}`, `  - `, `warning: discriminator "petType" ignored: mapping "liz" points to "#/components/schemas/Lizard", which is not one of the variants`},
		} {
			corpo := arquivo(t, c.body)
			var first string
			for i, args := range [][]string{
				{"disc", c.cmd, "create", "--input", corpo, "--server", a.URL},
				{"disc", c.cmd, "create", "--input", corpo, "--server", a.URL, "--dry-run"},
				{"call", "disc", c.id, "--input", corpo, "--server", a.URL},
				{"call", f, c.id, "--input", corpo, "--server", a.URL, "--dry-run"},
			} {
				errOut.Reset()
				_, err := run(t, args...)
				if err == nil {
					t.Fatalf("%s %v: aceito", v, args)
				}
				lines := problemLines(err.Error())
				if i == 0 {
					first = lines
					if !strings.Contains(lines, c.want) {
						t.Errorf("%s %v: sem %q em\n%s", v, args, c.want, lines)
					}
				} else if lines != first {
					t.Errorf("%s %v: linhas diferentes\n%s\n---\n%s", v, args, lines, first)
				}
				if c.warn != "" && !strings.Contains(errOut.String(), c.warn) {
					t.Errorf("%s %v: sem aviso no stderr: %q", v, args, errOut.String())
				}
				if c.warn == "" && strings.Contains(errOut.String(), "discriminator") {
					t.Errorf("%s %v: aviso inesperado: %q", v, args, errOut.String())
				}
			}
		}
		// Aceita com o defeituoso: o aviso também sai.
		errOut.Reset()
		aceito := `{"petType":"ghost"}` // o embutido não confere o destino
		if v == "2020" {
			aceito = `{"petType":"Cat","name":"x"}` // o 2020-12 ignora o discriminator
		}
		if _, err := run(t, "call", "disc", "badMissing", "--input", arquivo(t, aceito), "--server", a.URL, "--dry-run"); err != nil {
			t.Errorf("%s: %v", v, err)
		}
		contem(t, errOut.String(), `warning: discriminator "petType" ignored: mapping "ghost" points to "#/components/schemas/Nope", which does not exist`)
		if a.n() != 0 {
			t.Errorf("%s: %d requisições", v, a.n())
		}
	}
}
