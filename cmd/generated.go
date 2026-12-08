package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/IanOliv/gh-openapi/internal/catalog"
	"github.com/IanOliv/gh-openapi/internal/invoke"
	"github.com/IanOliv/gh-openapi/internal/registry"
	"github.com/IanOliv/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/spf13/pflag"
)

// apiCatalog abre o instantâneo de uma API registrada e monta o catálogo
// com o arquivo de apelidos dela.
func apiCatalog(name string) (*openapi3.T, *registry.Entry, *catalog.Catalog, []catalog.Problem, error) {
	doc, _, reg, err := registry.Resolve(name)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	aliases, err := registry.Aliases(name)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	c, problems := catalog.Build(doc, aliases)
	return doc, reg, c, problems, nil
}

// runAPI executa gh openapi <api> <recurso...> <verbo> [flags].
func runAPI(name string, args []string, out io.Writer) error {
	doc, reg, c, problems, err := apiCatalog(name)
	if err != nil {
		return err
	}
	n := 0
	for n < len(args) && !strings.HasPrefix(args[n], "-") {
		n++
	}
	words, rest := args[:n], args[n:]
	e, extra := c.Find(words)
	if e == nil || len(extra) > 0 {
		if len(c.Children(words)) > 0 {
			groupHelp(out, name, c, words, problems)
			return nil
		}
		return notFound(name, c, words, problems)
	}
	return runEntry(out, name, doc, reg, c, e, rest, problems)
}

func prog(api string, words []string) string {
	return strings.TrimSpace("gh openapi " + api + " " + strings.Join(words, " "))
}

// notFound é o erro de comando ou recurso inexistente (SPEC-002-05).
func notFound(api string, c *catalog.Catalog, words []string, problems []catalog.Problem) error {
	if len(words) == 0 {
		return fmt.Errorf("a API %s não tem operações", api)
	}
	valid := 0
	for i := 1; i < len(words); i++ {
		e, rest := c.Find(words[:i])
		if len(c.Children(words[:i])) > 0 || (e != nil && len(rest) == 0) {
			valid = i
		}
	}
	p := prog(api, words[:valid])
	var b strings.Builder
	fmt.Fprintf(&b, "%q não é comando nem recurso de %s; veja %s --help", words[valid], p, p)
	writeProblems(&b, api, problems)
	return errors.New(b.String())
}

func writeProblems(w io.Writer, api string, problems []catalog.Problem) {
	if len(problems) == 0 {
		return
	}
	fmt.Fprintf(w, "\nApelidos recusados em %s (valem os nomes gerados):", registry.AliasFile(api))
	for _, p := range problems {
		fmt.Fprintf(w, "\n  %s", p)
	}
}

func groupHelp(out io.Writer, api string, c *catalog.Catalog, prefix []string, problems []catalog.Problem) {
	p := prog(api, prefix)
	if len(prefix) == 0 {
		fmt.Fprintf(out, "Comandos da API %s: %s <recurso...> <verbo> [flags]\n\n", api, p)
	} else {
		fmt.Fprintf(out, "Comandos de %s:\n\n", p)
	}
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	for _, ch := range c.Children(prefix) {
		switch {
		case ch.Command != nil && ch.Group:
			fmt.Fprintf(w, "  %s\t%s %s\t%s (também grupo de comandos)\n", ch.Word, ch.Command.Op.Method, line(ch.Command.Op.Path), line(ch.Command.Op.Op.Summary))
		case ch.Command != nil:
			fmt.Fprintf(w, "  %s\t%s %s\t%s\n", ch.Word, ch.Command.Op.Method, line(ch.Command.Op.Path), line(ch.Command.Op.Op.Summary))
		default:
			fmt.Fprintf(w, "  %s\t(grupo)\t\n", ch.Word)
		}
	}
	w.Flush()
	fmt.Fprintf(out, "\nUse %s <palavra> --help para ver cada um.\n", p)
	writeProblems(out, api, problems)
	if len(problems) > 0 {
		fmt.Fprintln(out)
	}
}

// genFlags são as flags de um comando gerado.
type genFlags struct {
	fs                      *pflag.FlagSet
	headers, fields, params *[]string
	input, server           *string
	dry, yes, help          *bool
	paramFlag               map[string]catalog.Param
	fieldFlag               map[string]catalog.Field
	paging                  [3]string // nomes das flags de paginação
}

func newFlags(e *catalog.Entry) *genFlags {
	fs := pflag.NewFlagSet(e.Name(), pflag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	g := &genFlags{fs: fs, paramFlag: map[string]catalog.Param{}, fieldFlag: map[string]catalog.Field{}}
	g.params = fs.StringArrayP("param", "p", nil, "")
	g.fields = fs.StringArrayP("field", "f", nil, "")
	g.input = fs.String("input", "", "")
	g.headers = fs.StringArrayP("header", "H", nil, "")
	g.server = fs.String("server", "", "")
	g.dry = fs.Bool("dry-run", false, "")
	g.yes = fs.Bool("yes", false, "")
	g.help = fs.BoolP("help", "h", false, "")
	add := func(name string, s *openapi3.SchemaRef) {
		types := typeSet(s)
		if types["array"] {
			fs.StringArray(name, nil, "")
		} else {
			fs.String(name, "", "")
		}
		if types["boolean"] {
			fs.Lookup(name).NoOptDefVal = "true"
		}
	}
	for _, p := range e.Params {
		if p.Flag != "" {
			add(p.Flag, p.Schema)
			g.paramFlag[p.Flag] = p
		}
	}
	for _, f := range e.Fields {
		if f.Flag != "" {
			add(f.Flag, f.Schema)
			g.fieldFlag[f.Flag] = f
		}
	}
	// Em operação não paginável as flags existem só para recusar, fora da
	// ajuda (SPEC-005-03).
	g.paging = pagingNames(e)
	addPagingFlags(fs, g.paging)
	return g
}

// pagingNames são os nomes das flags de paginação do comando: paginate,
// max-pages e max-items, ou openapi-<nome> (depois -2, -3...) quando um
// parâmetro ou campo já tem a flag com esse nome. Depende só das flags da
// operação: o mesmo em toda execução (SPEC-005-07).
func pagingNames(e *catalog.Entry) [3]string {
	taken := map[string]bool{}
	for _, p := range e.Params {
		taken[p.Flag] = true
	}
	for _, f := range e.Fields {
		taken[f.Flag] = true
	}
	var out [3]string
	for i, n := range callPaging {
		name := n
		for k := 1; taken[name]; k++ {
			name = "openapi-" + n
			if k > 1 {
				name = fmt.Sprintf("openapi-%s-%d", n, k)
			}
		}
		taken[name] = true
		out[i] = name
	}
	return out
}

func typeSet(s *openapi3.SchemaRef) map[string]bool {
	m := map[string]bool{}
	for _, t := range strings.Split(spec.TypeName(s), "|") {
		if t != "" {
			m[t] = true
		}
	}
	return m
}

func runEntry(out io.Writer, api string, doc *openapi3.T, reg *registry.Entry, c *catalog.Catalog, e *catalog.Entry, args []string, problems []catalog.Problem) error {
	g := newFlags(e)
	hint := fmt.Sprintf("veja %s --help", prog(api, e.Words))
	if err := g.fs.Parse(args); err != nil {
		return fmt.Errorf("%v; %s", err, hint)
	}
	if *g.help {
		commandHelp(out, api, doc, c, e, problems)
		return nil
	}
	if g.fs.NArg() > 0 {
		return fmt.Errorf("argumento inesperado %q; %s", g.fs.Arg(0), hint)
	}
	pg, err := pagingFlags(g.fs, g.paging, e.Op)
	if err != nil {
		return err
	}

	params := map[string][]string{}
	for flag, p := range g.paramFlag {
		if !g.fs.Changed(flag) {
			continue
		}
		if typeSet(p.Schema)["array"] {
			params[p.Name], _ = g.fs.GetStringArray(flag)
		} else {
			v, _ := g.fs.GetString(flag)
			params[p.Name] = []string{v}
		}
	}
	for _, it := range *g.params {
		k, v, ok := strings.Cut(it, "=")
		if !ok || k == "" {
			return fmt.Errorf("argumento inválido %q, use -p nome=valor", it)
		}
		for _, p := range e.Params {
			if p.Credential && strings.EqualFold(p.Name, k) {
				return fmt.Errorf("-p %s recusado: %s", line(k), authHint(api, p.Name))
			}
		}
		for flag, p := range g.paramFlag {
			if p.Name == k && g.fs.Changed(flag) {
				return fmt.Errorf("parâmetro %s informado por --%s e por -p; use um só", k, flag)
			}
		}
		params[k] = append(params[k], v)
	}

	body, err := g.body()
	if err != nil {
		return err
	}
	extra, err := parseHeaders(*g.headers)
	if err != nil {
		return err
	}
	base, err := invoke.Base(doc, reg.Base, *g.server)
	if err != nil {
		return err
	}
	auth, err := effective(reg, doc)
	if err != nil {
		return err
	}
	in := invoke.Input{Params: params, Body: body, Header: extra, Auth: auth}
	return execute(out, doc, e.Op, base, in, *g.dry, *g.yes, pg, genLabel(e))
}

// body monta o corpo de --input, ou das flags de campo e de -f.
func (g *genFlags) body() ([]byte, error) {
	var changed []string
	for flag := range g.fieldFlag {
		if g.fs.Changed(flag) {
			changed = append(changed, flag)
		}
	}
	if *g.input != "" {
		if len(changed) > 0 || len(*g.fields) > 0 {
			return nil, fmt.Errorf("use --input ou os campos (flags de campo e -f), não os dois")
		}
		return buildBody(nil, *g.input)
	}
	obj := map[string]json.RawMessage{}
	for _, flag := range changed {
		f := g.fieldFlag[flag]
		v, _ := g.fs.GetString(flag)
		raw, err := fieldValue(f.Schema, v)
		if err != nil {
			return nil, fmt.Errorf("--%s: %w", flag, err)
		}
		obj[f.Name] = raw
	}
	for _, it := range *g.fields {
		k, v, ok := strings.Cut(it, "=")
		if !ok || k == "" {
			return nil, fmt.Errorf("argumento inválido %q, use -f chave=valor", it)
		}
		if _, dup := obj[k]; dup {
			return nil, fmt.Errorf("campo %s informado duas vezes", k)
		}
		raw := json.RawMessage(v)
		if !json.Valid(raw) {
			raw, _ = json.Marshal(v)
		}
		obj[k] = raw
	}
	if len(obj) == 0 {
		return nil, nil
	}
	return json.Marshal(obj)
}

// fieldValue converte o texto de uma flag de campo em JSON pelo tipo do
// schema: null literal se aceita null; texto se aceita string; senão
// número ou booleano.
func fieldValue(s *openapi3.SchemaRef, v string) (json.RawMessage, error) {
	t := typeSet(s)
	switch {
	case v == "null" && t["null"]:
		return json.RawMessage("null"), nil
	case t["string"]:
		return json.Marshal(v)
	}
	// json.Valid recusa "+5" e "007", que ParseInt aceitaria.
	if t["integer"] && json.Valid([]byte(v)) {
		if _, err := strconv.ParseInt(v, 10, 64); err == nil {
			return json.RawMessage(v), nil
		}
	}
	if t["number"] && json.Valid([]byte(v)) {
		if _, err := strconv.ParseFloat(v, 64); err == nil {
			return json.RawMessage(v), nil
		}
	}
	if t["boolean"] && (v == "true" || v == "false") {
		return json.RawMessage(v), nil
	}
	return nil, fmt.Errorf("%q não é %s", v, spec.TypeName(s))
}

// genLabel nomeia no erro de validação a flag do comando gerado.
func genLabel(e *catalog.Entry) func(invoke.Problem) string {
	return func(p invoke.Problem) string {
		if p.In != "body" {
			for _, q := range e.Params {
				if q.Name == p.Name && q.In == p.In && q.Flag != "" {
					return "--" + q.Flag
				}
				if q.Name == p.Name && q.Credential {
					return "credencial " + p.Name
				}
			}
			return "-p " + p.Name
		}
		if p.Name == "" {
			return "corpo"
		}
		top, _, _ := strings.Cut(p.Name, "/")
		for _, f := range e.Fields {
			if f.Name == top && f.Flag != "" && top == p.Name {
				return "--" + f.Flag
			}
		}
		return fmt.Sprintf("campo %s (-f %s=...)", p.Name, top)
	}
}

func parseHeaders(items []string) (http.Header, error) {
	h := http.Header{}
	for i, it := range items {
		k, v, ok := strings.Cut(it, ":")
		if !ok {
			// Sem repetir o item: pode ser uma credencial sem o nome (SPEC-003-33).
			return nil, fmt.Errorf("-H nº %d sem ':'; use -H \"Nome: valor\"", i+1)
		}
		h.Set(strings.TrimSpace(k), strings.TrimSpace(v))
	}
	return h, nil
}

func describe(typ string, required bool, desc string, enum []any) string {
	var parts []string
	if typ != "" {
		parts = append(parts, typ)
	}
	if required {
		parts = append(parts, "obrigatório")
	}
	s := line(strings.Join(parts, ", "))
	if desc != "" {
		s += ". " + line(strings.TrimSpace(desc))
	}
	if len(enum) > 0 {
		vals := make([]string, len(enum))
		for i, v := range enum {
			vals[i] = line(fmt.Sprint(v))
		}
		s += " (valores: " + strings.Join(vals, ", ") + ")"
	}
	return s
}

const fixedFlagsHelp = `Flags fixas:
  -p, --param nome=valor   parâmetro sem flag própria (repetível)
  -f, --field chave=valor  campo do corpo (repetível; valor JSON ou texto)
      --input arquivo      corpo de um arquivo ('-' = stdin); não se mistura com campos
  -H, --header K:V         header extra (repetível)
      --server URL         sobrescreve o endereço base só nesta chamada
      --dry-run            valida e mostra a requisição sem enviar
      --yes                envia DELETE sem perguntar
  -h, --help               esta ajuda

Flag booleana: --x envia true; --x=false envia false.

Os valores são validados contra a spec antes do envio; não há como pular.
Cada requisição tem tempo máximo de 30 s, e cada resposta, teto de 10 MiB
lidos; nada é reenviado.
`

func commandHelp(out io.Writer, api string, doc *openapi3.T, c *catalog.Catalog, e *catalog.Entry, problems []catalog.Problem) {
	fmt.Fprintf(out, "%s [flags]\n\n%s %s\n", prog(api, e.Words), e.Op.Method, line(e.Op.Path))
	if s := e.Op.Op.Summary; s != "" {
		fmt.Fprintln(out, line(s))
	}
	if e.Alias {
		fmt.Fprintf(out, "Apelido (de %s); o nome gerado %q não vale.\n", registry.AliasFile(api), strings.Join(e.Generated, " "))
	}
	fmt.Fprintln(out, toolLine(e))
	fmt.Fprintln(out, spec.PagingLine(e.Op))
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	if len(e.Params) > 0 {
		fmt.Fprintln(w, "\nParâmetros:")
		for _, p := range e.Params {
			d := describe(spec.TypeName(p.Schema), p.Required, p.Description, p.Enum)
			switch {
			case p.Flag != "":
				fmt.Fprintf(w, "  --%s\t%s %s: %s\n", flagForm(p.Flag, p.Schema), p.In, line(p.Name), d)
			case p.Credential:
				fmt.Fprintf(w, "  (sem flag)\t%s %s: %s; %s\n", line(p.In), line(p.Name), d, line(authHint(api, p.Name)))
			default:
				fmt.Fprintf(w, "  -p %s=VALOR\t%s %s: %s; sem flag: %s\n", line(p.Name), line(p.In), line(p.Name), d, line(p.NoFlag))
			}
		}
	}
	switch e.Body.Kind {
	case catalog.BodyUnsupported:
		if invoke.OptionalNonJSON(e.Op) {
			fmt.Fprintf(w, "\nCorpo %s (opcional): formato não suportado; sem corpo informado a operação vai sem corpo, com corpo (-f, --input) é recusada.\n", line(strings.Join(e.Body.MediaTypes, ", ")))
		} else {
			fmt.Fprintf(w, "\nCorpo %s: formato não suportado; o comando recusa o envio.\n", line(strings.Join(e.Body.MediaTypes, ", ")))
		}
	case catalog.BodyJSON:
		req := ""
		if e.Body.Required {
			req = ", obrigatório"
		}
		fmt.Fprintf(w, "\nCorpo (%s%s):\n", line(e.Body.MediaType), req)
		if len(e.Fields) == 0 {
			fmt.Fprintf(w, "  %s: use --input (ou -f quando for objeto)\n", spec.TypeName(e.Body.Schema))
		}
		for _, f := range e.Fields {
			if f.Flag != "" {
				fmt.Fprintf(w, "  --%s\tcampo %s: %s\n", flagForm(f.Flag, f.Schema), line(f.Name), describe(spec.TypeName(f.Schema), f.Required, f.Description, f.Enum))
			}
		}
		for _, f := range e.Fields {
			if f.Flag == "" {
				fmt.Fprintf(w, "  -f %s=VALOR\tcampo %s: %s; sem flag: %s\n", line(f.Name), line(f.Name), describe(spec.TypeName(f.Schema), f.Required, f.Description, f.Enum), line(f.NoFlag))
			}
		}
	}
	w.Flush()
	if subs := c.Children(e.Words); len(subs) > 0 {
		fmt.Fprintln(out, "\nSubcomandos:")
		for _, s := range subs {
			fmt.Fprintf(out, "  %s (veja %s --help)\n", s.Word, prog(api, append(append([]string{}, e.Words...), s.Word)))
		}
	}
	if s, ok := requiredScheme(doc, e.Op.Op); ok {
		fmt.Fprintf(out, "\nAutenticação: %s.\n", authHint(api, s.Header))
	}
	if _, ok := spec.Pageable(e.Op); ok {
		n := pagingNames(e)
		fmt.Fprintf(out, "\nBusca de todas as páginas:\n")
		w = tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		fmt.Fprintf(w, "  --%s\tsegue as páginas indicadas pela API; a saída é uma lista JSON só com os itens, e o resumo (páginas, itens, motivo de parada, como continuar) vai para o stderr\n", n[0])
		fmt.Fprintf(w, "  --%s N\tteto de páginas (padrão %d; só com --%s)\n", n[1], invoke.CLILimits.Pages, n[0])
		fmt.Fprintf(w, "  --%s N\tteto de itens (padrão %d; só com --%s)\n", n[2], invoke.CLILimits.Items, n[0])
		w.Flush()
		fmt.Fprintln(out, "Teto não é erro: o resumo diz como continuar. Link de próxima página fora da origem da API para a busca com erro, sem pedir nada lá.")
	}
	fmt.Fprintf(out, "\n%s", fixedFlagsHelp)
	writeProblems(out, api, problems)
	if len(problems) > 0 {
		fmt.Fprintln(out)
	}
}

// line e text limpam texto vindo da spec (mesma regra do servidor MCP).
var (
	line = spec.Line
	text = spec.Text
)

// toolLine diz o nome da tool MCP da operação, e o inteiro quando ele foi
// encurtado (SPEC-004-28).
func toolLine(e *catalog.Entry) string {
	if full := catalog.ToolName(e.Words); full != e.Tool {
		return fmt.Sprintf("Tool MCP: %s (encurtado de %s)", e.Tool, full)
	}
	return "Tool MCP: " + e.Tool
}

// flagForm mostra a flag booleana com a forma que desliga (--x=false).
func flagForm(flag string, s *openapi3.SchemaRef) string {
	if typeSet(s)["boolean"] {
		return flag + "[=false]"
	}
	return flag
}

// stderr recebe os avisos da chamada; trocável em teste.
var stderr io.Writer = os.Stderr

// warnAll imprime os avisos de uma chamada (pattern não conferido,
// credencial não enviada). Cada processo da CLI faz uma chamada, então não
// há o que deduplicar entre chamadas.
func warnAll(msgs []string) {
	for _, m := range msgs {
		fmt.Fprintln(stderr, "aviso: "+line(m))
	}
}
