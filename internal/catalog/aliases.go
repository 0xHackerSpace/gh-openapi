package catalog

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
)

// Problem é uma entrada recusada do arquivo de apelidos.
type Problem struct {
	Line   int    // número da linha, a partir de 1
	Text   string // a linha como está no arquivo
	Reason string
}

func (p Problem) String() string {
	return fmt.Sprintf("line %d: %q: %s", p.Line, p.Text, p.Reason)
}

// wordRe: começa por letra ou dígito, para a palavra não virar flag.
var wordRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// applyAliases lê o arquivo de apelidos: uma entrada por linha,
// "<apelido> = <operationId | METHOD /path>"; vazias e começadas por "#"
// são ignoradas. Entrada aceita substitui o nome gerado da operação.
func (c *Catalog) applyAliases(doc *openapi3.T, data []byte) []Problem {
	if data == nil {
		return nil
	}
	byKey := map[string]*Entry{}
	generated := map[string]*Entry{}
	for _, e := range c.Entries {
		byKey[key(e.Op)] = e
		generated[ToolName(e.Generated)] = e
	}
	accepted := map[string][]string{} // forma MCP -> apelido
	var problems []Problem
	for i, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		bad := func(format string, a ...any) {
			problems = append(problems, Problem{Line: i + 1, Text: line, Reason: fmt.Sprintf(format, a...)})
		}
		left, target, ok := strings.Cut(line, " = ")
		words := strings.Fields(left)
		target = strings.TrimSpace(target)
		if !ok || len(words) == 0 || target == "" {
			bad("invalid format: use <alias> = <operationId | METHOD /path>")
			continue
		}
		if w := firstBad(words); w != "" {
			bad("invalid word %q: use lowercase letters, digits and hyphens, starting with a letter or digit", w)
			continue
		}
		o, err := spec.Find(doc, target)
		if err != nil {
			bad("operation %q not found in the spec", target)
			continue
		}
		e := byKey[key(o)]
		tool := ToolName(words)
		if prev, ok := accepted[tool]; ok {
			if strings.Join(prev, " ") == strings.Join(words, " ") {
				bad("duplicate alias")
			} else {
				bad("same as alias %q in MCP form (%s)", strings.Join(prev, " "), tool)
			}
			continue
		}
		if e.Alias {
			bad("operation %s %s already has the alias %q", o.Method, o.Path, e.Name())
			continue
		}
		if g := generated[tool]; g != nil && g != e {
			bad("same as the generated name %q of %s %s", strings.Join(g.Generated, " "), g.Op.Method, g.Op.Path)
			continue
		}
		accepted[tool] = words
		e.Words, e.Alias = words, true
	}
	return problems
}

func firstBad(words []string) string {
	for _, w := range words {
		if !wordRe.MatchString(w) {
			return w
		}
	}
	return ""
}
