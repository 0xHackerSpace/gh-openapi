package catalog

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
)

var nonWord = regexp.MustCompile(`[^a-z0-9]+`)

// norm leva um segmento de caminho ou um nome de parâmetro à forma de
// palavra: camelCase separado por hífen, minúsculas, qualquer sequência fora
// de [a-z0-9] vira "-", sem "-" nas pontas. Pode devolver "".
func norm(s string) string {
	var b strings.Builder
	r := []rune(s)
	for i, c := range r {
		if i > 0 && unicode.IsUpper(c) {
			prev := r[i-1]
			nextLower := i+1 < len(r) && unicode.IsLower(r[i+1])
			if unicode.IsLower(prev) || unicode.IsDigit(prev) || (unicode.IsUpper(prev) && nextLower) {
				b.WriteByte('-')
			}
		}
		b.WriteRune(unicode.ToLower(c))
	}
	return strings.Trim(nonWord.ReplaceAllString(b.String(), "-"), "-")
}

// ToolName é a forma MCP de um nome (fatia 4): palavras unidas por "_" e
// "-" trocado por "_". É também a chave de colisão entre nomes.
func ToolName(words []string) string {
	return strings.ReplaceAll(strings.Join(words, "_"), "-", "_")
}

func isParam(seg string) bool { return strings.Contains(seg, "{") }

var paramRe = regexp.MustCompile(`\{[^}]*\}`)

func segments(path string) []string {
	var out []string
	for _, s := range strings.Split(path, "/") {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// pathParams são os nomes dos parâmetros do caminho, na ordem do caminho.
func pathParams(path string) []string {
	var out []string
	for _, s := range segments(path) {
		if i, j := strings.Index(s, "{"), strings.Index(s, "}"); i >= 0 && j > i {
			out = append(out, s[i+1:j])
		}
	}
	return out
}

// shape é o caminho com cada parâmetro trocado por {}, para achar o item
// correspondente de uma coleção sem depender do nome do parâmetro.
func shape(path string) string {
	segs := segments(path)
	for i, s := range segs {
		if isParam(s) {
			segs[i] = "{}"
		}
	}
	return "/" + strings.Join(segs, "/")
}

func isItem(path string) bool {
	segs := segments(path)
	return len(segs) > 0 && isParam(segs[len(segs)-1])
}

func key(o spec.Operation) string { return o.Method + " " + o.Path }

// basicNames dá o nome da regra básica de cada operação (sem desempate),
// na ordem de ops.
func basicNames(ops []spec.Operation) [][]string {
	exists := map[string]bool{}
	for _, o := range ops {
		exists[o.Method+" "+shape(o.Path)] = true
	}
	hasItem := func(o spec.Operation) bool {
		return exists[o.Method+" "+strings.TrimSuffix(shape(o.Path), "/")+"/{}"]
	}

	// Prefixo comum: segmentos literais iniciais iguais em todos os caminhos,
	// recuando até toda operação ficar com uma palavra.
	var common []string
	for i, o := range ops {
		segs := segments(o.Path)
		if i == 0 {
			for _, s := range segs {
				if isParam(s) {
					break
				}
				common = append(common, s)
			}
			continue
		}
		n := 0
		for n < len(common) && n < len(segs) && segs[n] == common[n] {
			n++
		}
		common = common[:n]
	}
	words := func(path string, skip int) []string {
		var w []string
		for _, s := range segments(path)[skip:] {
			// Segmento misto (report-{year}, {name}.json): a parte literal
			// é a palavra (decisão 4 da SPEC-004); {id} sozinho não dá nada.
			if n := norm(paramRe.ReplaceAllString(s, "-")); n != "" {
				w = append(w, n)
			}
		}
		return w
	}
	skip := len(common)
	for ; skip > 0; skip-- {
		ok := true
		for _, o := range ops {
			if len(words(o.Path, skip)) == 0 {
				ok = false
				break
			}
		}
		if ok {
			break
		}
	}

	out := make([][]string, len(ops))
	for i, o := range ops {
		out[i] = append(words(o.Path, skip), verb(o, hasItem(o)))
	}
	return out
}

// verb segue a tabela de verbos da SPEC-002.
func verb(o spec.Operation, hasItem bool) string {
	item := isItem(o.Path)
	switch o.Method {
	case "GET":
		if !item && (hasItem || listResponse(o.Op)) {
			return "list"
		}
		return "get"
	case "POST":
		return "create"
	case "PUT", "PATCH", "DELETE":
		v := map[string]string{"PUT": "update", "PATCH": "patch", "DELETE": "delete"}[o.Method]
		if !item && hasItem {
			return "bulk-" + v
		}
		return v
	}
	// shortcut: HEAD, OPTIONS e TRACE não estão na tabela da spec; usam o
	// método como verbo. Rever se aparecer API real com eles.
	return strings.ToLower(o.Method)
}

// listResponse diz se a resposta 200 JSON é lista ou página (objeto com
// items do tipo array).
func listResponse(op *openapi3.Operation) bool {
	if op.Responses == nil {
		return false
	}
	r := op.Responses.Status(200)
	if r == nil || r.Value == nil {
		return false
	}
	mt, _ := spec.JSONMediaType(r.Value.Content)
	if mt == "" {
		return false
	}
	s := r.Value.Content[mt].Schema
	if s == nil || s.Value == nil {
		return false
	}
	if s.Value.Type.Includes("array") {
		return true
	}
	items := s.Value.Properties["items"]
	return items != nil && items.Value != nil && items.Value.Type.Includes("array")
}

// generatedNames aplica o desempate sobre a regra básica (passos 1 a 3 do
// plano). Tudo é ordenado antes de decidir: o resultado não depende da
// ordem de ops.
func generatedNames(ops []spec.Operation) [][]string {
	names := basicNames(ops)
	groups := func() [][]int {
		by := map[string][]int{}
		for i, n := range names {
			by[ToolName(n)] = append(by[ToolName(n)], i)
		}
		var out [][]int
		for _, g := range by {
			if len(g) > 1 {
				out = append(out, g)
			}
		}
		sort.Slice(out, func(a, b int) bool { return key(ops[out[a][0]]) < key(ops[out[b][0]]) })
		return out
	}
	byKey := func(g []int) {
		sort.Slice(g, func(a, b int) bool { return key(ops[g[a]]) < key(ops[g[b]]) })
	}
	setVerb := func(i int, suffix string) {
		n := append([]string{}, names[i]...)
		n[len(n)-1] += suffix
		names[i] = n
	}

	// Passos 1 e 2: o de menos parâmetros de caminho fica; os outros ganham
	// -by-<parâmetro>.
	for _, g := range groups() {
		byKey(g)
		sort.SliceStable(g, func(a, b int) bool {
			return len(pathParams(ops[g[a]].Path)) < len(pathParams(ops[g[b]].Path))
		})
		first := map[string]bool{}
		for _, p := range pathParams(ops[g[0]].Path) {
			first[p] = true
		}
		for _, i := range g[1:] {
			pp := pathParams(ops[i].Path)
			if len(pp) == 0 {
				continue
			}
			p := pp[len(pp)-1]
			for j := len(pp) - 1; j >= 0; j-- {
				if !first[pp[j]] {
					p = pp[j]
					break
				}
			}
			setVerb(i, "-by-"+norm(p))
		}
	}

	// Passo 3: sufixo numérico, em ordem de METHOD /path, até não colidir.
	for {
		gs := groups()
		if len(gs) == 0 {
			return names
		}
		used := map[string]bool{}
		for _, n := range names {
			used[ToolName(n)] = true
		}
		for _, g := range gs {
			byKey(g)
			for _, i := range g[1:] {
				for k := 2; ; k++ {
					n := append([]string{}, names[i]...)
					n[len(n)-1] += fmt.Sprintf("-%d", k)
					if !used[ToolName(n)] {
						names[i] = n
						used[ToolName(n)] = true
						break
					}
				}
			}
		}
	}
}
