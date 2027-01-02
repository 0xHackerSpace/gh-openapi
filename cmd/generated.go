package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/0xHackerSpace/gh-openapi/internal/catalog"
	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/0xHackerSpace/gh-openapi/internal/files"
	"github.com/0xHackerSpace/gh-openapi/internal/invoke"
	"github.com/0xHackerSpace/gh-openapi/internal/registry"
	"github.com/0xHackerSpace/gh-openapi/internal/spec"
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
			// Grupo não executa: flag sem verbo é erro, não a ajuda com rc 0.
			for _, a := range rest {
				if a != "-h" && a != "--help" {
					p := prog(name, words)
					return fmt.Errorf("%s is a group, not a command: %q needs a verb; see %s --help", p, spec.Line(a), p)
				}
			}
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
		return fmt.Errorf("API %s has no operations", api)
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
	fmt.Fprintf(&b, "%q is neither a command nor a resource of %s; see %s --help", words[valid], p, p)
	writeProblems(&b, api, problems)
	return errors.New(b.String())
}

func writeProblems(w io.Writer, api string, problems []catalog.Problem) {
	if len(problems) == 0 {
		return
	}
	fmt.Fprintf(w, "\nAliases refused in %s (the generated names apply):", registry.AliasFile(api))
	for _, p := range problems {
		fmt.Fprintf(w, "\n  %s", p)
	}
}

// summary é o resumo limpo da operação, com a marca de deprecated
// (SPEC-014-01, 05).
func summary(op *openapi3.Operation) string {
	s := line(op.Summary)
	if op.Deprecated {
		s = strings.TrimSpace("[deprecated] " + s)
	}
	return s
}

func groupHelp(out io.Writer, api string, c *catalog.Catalog, prefix []string, problems []catalog.Problem) {
	p := prog(api, prefix)
	if len(prefix) == 0 {
		fmt.Fprintf(out, "Commands for API %s: %s <resource...> <verb> [flags]\n\n", api, p)
	} else {
		fmt.Fprintf(out, "Commands under %s:\n\n", p)
	}
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	for _, ch := range c.Children(prefix) {
		switch {
		case ch.Command != nil && ch.Group:
			fmt.Fprintf(w, "  %s\t%s %s\t%s (also a command group)\n", ch.Word, ch.Command.Op.Method, line(ch.Command.Op.Path), summary(ch.Command.Op.Op))
		case ch.Command != nil:
			fmt.Fprintf(w, "  %s\t%s %s\t%s\n", ch.Word, ch.Command.Op.Method, line(ch.Command.Op.Path), summary(ch.Command.Op.Op))
		default:
			fmt.Fprintf(w, "  %s\t(group)\t\n", ch.Word)
		}
	}
	w.Flush()
	fmt.Fprintf(out, "\nUse %s <word> --help to see each one.\n", p)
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
	sf                      serverFlags
	paging                  [3]string // nomes das flags de paginação
	maxUpload               string    // nome da flag do teto de upload; "" fora de upload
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
	g.sf = addServerFlags(fs)
	g.dry = fs.Bool("dry-run", false, "")
	g.yes = fs.Bool("yes", false, "")
	g.help = fs.BoolP("help", "h", false, "")
	add := func(name string, s *openapi3.SchemaRef, repeat bool) {
		types := typeSet(s)
		if types["array"] || repeat {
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
			// Objeto em query repetido é recusado, não o último (SPEC-018-14).
			add(p.Flag, p.Schema, queryObject(p.In, p.Schema))
			g.paramFlag[p.Flag] = p
		}
	}
	for _, f := range e.Fields {
		switch {
		case f.Flag == "":
			continue
		case f.File:
			// Sempre repetível: repetir campo de um arquivo só é erro, não
			// o último que vence (SPEC-006-05).
			fs.StringArray(f.Flag, nil, "")
		default:
			add(f.Flag, f.Schema, false)
		}
		g.fieldFlag[f.Flag] = f
	}
	// Em operação não paginável as flags existem só para recusar, fora da
	// ajuda (SPEC-005-03).
	g.paging = pagingNames(e)
	addPagingFlags(fs, g.paging)
	if e.Body.Upload() {
		g.maxUpload = freeFlag(e, "max-upload")
		fs.Int(g.maxUpload, int(invoke.CLIMaxUpload>>20), "")
	}
	return g
}

// pagingNames são os nomes das flags de paginação do comando: paginate,
// max-pages e max-items, ou openapi-<nome> (depois -2, -3...) quando um
// parâmetro ou campo já tem a flag com esse nome. Depende só das flags da
// operação: o mesmo em toda execução (SPEC-005-07).
func pagingNames(e *catalog.Entry) [3]string {
	var out [3]string
	for i, n := range callPaging {
		out[i] = freeFlag(e, n)
	}
	return out
}

// freeFlag é o nome de uma flag da extensão no comando: n, ou
// openapi-<n> (depois -2, -3...) quando um parâmetro ou campo já tem a
// flag n. Depende só das flags da operação.
func freeFlag(e *catalog.Entry, n string) string {
	taken := map[string]bool{}
	for _, p := range e.Params {
		taken[p.Flag] = true
	}
	for _, f := range e.Fields {
		taken[f.Flag] = true
	}
	name := n
	for k := 1; taken[name]; k++ {
		name = "openapi-" + n
		if k > 1 {
			name = fmt.Sprintf("openapi-%s-%d", n, k)
		}
	}
	return name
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
	hint := fmt.Sprintf("see %s --help", prog(api, e.Words))
	if err := g.fs.Parse(args); err != nil {
		return fmt.Errorf("%v; %s", err, hint)
	}
	if *g.help {
		commandHelp(out, api, doc, reg, c, e, problems)
		return nil
	}
	if g.fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q; %s", g.fs.Arg(0), hint)
	}
	pg, err := pagingFlags(g.fs, g.paging, e.Op)
	if err != nil {
		return err
	}
	// Antes do corpo, da credencial e da pergunta do DELETE (SPEC-001-54).
	choice, err := g.sf.serverChoice(*g.server)
	if err != nil {
		return err
	}
	base, _, err := invoke.Address(doc, e.Op, reg.Base, *g.server, invoke.Choice{Stored: reg.Choice(), Flags: choice})
	if err != nil {
		return err
	}

	// Flags e -p que apontam um lugar vão por ele; Params fica com o nome
	// ambíguo (recusado no envio) e o sem destino real (SPEC-026).
	params := map[string][]string{}
	byPlace := map[spec.Place][]string{}
	for flag, p := range g.paramFlag {
		if !g.fs.Changed(flag) {
			continue
		}
		pl := spec.Place{In: p.In, Name: p.Name}
		if typeSet(p.Schema)["array"] || queryObject(p.In, p.Schema) {
			byPlace[pl], _ = g.fs.GetStringArray(flag)
			if len(byPlace[pl]) == 0 && invoke.AllowsEmpty(p.Spec) {
				byPlace[pl] = []string{""} // --l= chega sem itens (SPEC-019-15)
			}
		} else {
			v, _ := g.fs.GetString(flag)
			byPlace[pl] = []string{v}
		}
	}
	creds := credential.Headers(doc)
	for _, it := range *g.params {
		k, v, ok := strings.Cut(it, "=")
		if !ok || k == "" {
			return fmt.Errorf("invalid argument %q, use -p name=value", argName(it)) // o erro não repete o valor
		}
		if n, ok := spec.IgnoredKey(e.Op, k); ok {
			return ignoredRefused(api, doc, k, n)
		}
		pl, qualified := spec.Qualified(e.Op, k)
		if !qualified {
			d := spec.Destinations(e.Op, creds, k)
			if len(d) != 1 {
				for _, p := range e.Params {
					if len(d) == 0 && p.Credential && strings.EqualFold(p.Name, k) {
						return fmt.Errorf("-p %s refused: %s", line(k), headerHint(api, doc, p.Name))
					}
				}
				params[k] = append(params[k], v)
				continue
			}
			pl = d[0]
		}
		for _, p := range e.Params {
			if p.Credential && p.In == pl.In && p.Name == pl.Name {
				return fmt.Errorf("-p %s refused: %s", line(k), headerHint(api, doc, p.Name))
			}
		}
		for flag, p := range g.paramFlag {
			if p.In == pl.In && p.Name == pl.Name && g.fs.Changed(flag) {
				return fmt.Errorf("parameter %s given by --%s and by -p; use only one", k, flag)
			}
		}
		byPlace[pl] = append(byPlace[pl], v)
	}

	body, upFiles, err := g.body(e)
	if err != nil {
		return err
	}
	maxUp, err := maxUploadFlag(g.fs, g.maxUpload, upFiles)
	if err != nil {
		return err
	}
	extra, err := parseHeaders(*g.headers)
	if err != nil {
		return err
	}
	set, err := credentials(reg, doc, *g.dry)
	if err != nil {
		return err
	}
	splitLists(e.Op, params, byPlace)
	in := invoke.Input{Params: params, ByPlace: byPlace, Body: body, Header: extra, Set: set,
		Files: upFiles, Open: files.Any(input()), MaxUpload: maxUp, LimitNote: "--" + g.maxUpload}
	return execute(out, doc, e.Op, base, in, *g.dry, *g.yes, pg, genLabel(e))
}

// maxUploadFlag lê o teto de upload em MiB (D1: de 1 a 1024); informado
// sem arquivo é recusado, igual no comando gerado e no call.
func maxUploadFlag(fs *pflag.FlagSet, name string, up []invoke.File) (int64, error) {
	if name == "" {
		return 0, nil
	}
	if fs.Changed(name) && len(up) == 0 {
		return 0, fmt.Errorf("--%s only works with a file; nothing was sent", name)
	}
	n, _ := fs.GetInt(name)
	if n < 1 || int64(n) > invoke.MaxUploadLimit>>20 {
		return 0, fmt.Errorf("--%s must be from 1 to %d (MiB); nothing was sent", name, invoke.MaxUploadLimit>>20)
	}
	return int64(n) << 20, nil
}

// fileFields separa de -f os arquivos (SPEC-006-08) numa operação com
// multipart: campo=@caminho é arquivo, campo=@@texto envia "@texto". Campo
// de arquivo sem @ e @ em campo de texto são recusados. fileFields nil
// (sem multipart): -f não muda.
func fileFields(items []string, ff map[string]bool) (rest []string, out []invoke.File, err error) {
	if ff == nil {
		return items, nil, nil
	}
	for _, it := range items {
		k, v, ok := strings.Cut(it, "=")
		if !ok || k == "" {
			return nil, nil, fmt.Errorf("invalid argument %q, use -f key=value", argName(it)) // o erro não repete o valor
		}
		_, isFile := ff[k]
		switch {
		case strings.HasPrefix(v, "@@"):
			if isFile {
				return nil, nil, fmt.Errorf("-f %s: file field; use -f %s=@PATH", line(k), line(k))
			}
			rest = append(rest, k+"="+v[1:])
		case strings.HasPrefix(v, "@"):
			if !isFile {
				return nil, nil, fmt.Errorf("-f %s: not a file field; to send a text that starts with @, use -f %s=@%s", line(k), line(k), line(v))
			}
			out = append(out, invoke.File{Field: k, Path: v[1:]})
		case isFile:
			return nil, nil, fmt.Errorf("-f %s: file field; use -f %s=@PATH", line(k), line(k))
		default:
			rest = append(rest, it)
		}
	}
	return rest, out, nil
}

// stdinOnce recusa "-" no --input e num arquivo da mesma chamada.
func stdinOnce(input string, fs []invoke.File) error {
	if input != "-" {
		return nil
	}
	for _, f := range fs {
		if f.Path == "-" {
			return fmt.Errorf("%v; nothing was sent", files.ErrStdinTwice)
		}
	}
	return nil
}

// body monta o corpo de --input, ou das flags de campo e de -f, e a lista
// dos arquivos indicados (flags de arquivo, -f campo=@caminho e, no corpo
// inteiro arquivo, --input).
func (g *genFlags) body(e *catalog.Entry) ([]byte, []invoke.File, error) {
	var changed, fileFlags []string
	for flag, f := range g.fieldFlag {
		switch {
		case !g.fs.Changed(flag):
		case f.File:
			fileFlags = append(fileFlags, flag)
		default:
			changed = append(changed, flag)
		}
	}
	sort.Strings(fileFlags)
	var up []invoke.File
	for _, flag := range fileFlags {
		vs, _ := g.fs.GetStringArray(flag)
		f := g.fieldFlag[flag]
		if len(vs) > 1 && !f.List {
			return nil, nil, fmt.Errorf("--%s takes a single file; nothing was sent", flag)
		}
		for _, v := range vs {
			up = append(up, invoke.File{Field: f.Name, Path: v})
		}
	}
	if e.Body.Kind == catalog.BodyFile && *g.input != "" {
		if len(changed)+len(up) > 0 || len(*g.fields) > 0 {
			return nil, nil, fmt.Errorf("the body of this operation is the whole file: use only --input PATH")
		}
		return nil, []invoke.File{{Path: *g.input}}, nil
	}
	items, fromF, err := fileFields(*g.fields, multipartFiles(e.Op))
	if err != nil {
		return nil, nil, err
	}
	up = append(up, fromF...)
	if err := stdinOnce(*g.input, up); err != nil {
		return nil, nil, err
	}
	if *g.input != "" {
		if len(changed) > 0 || len(items) > 0 {
			return nil, nil, fmt.Errorf("use --input or the fields (field flags and -f), not both")
		}
		body, err := buildBody(nil, *g.input)
		return body, up, err
	}
	obj := map[string]json.RawMessage{}
	for _, flag := range changed {
		f := g.fieldFlag[flag]
		v, _ := g.fs.GetString(flag)
		raw, err := invoke.FieldValue(f.Schema, v)
		if err != nil && f.Secret {
			// O erro de FieldValue repete o valor: a senha não sai (SPEC-017-46).
			return nil, nil, fmt.Errorf("--%s: not of type %s (password field, value hidden)", flag, spec.TypeName(f.Schema))
		}
		if err != nil {
			return nil, nil, fmt.Errorf("--%s: %w", flag, err)
		}
		obj[f.Name] = raw
	}
	for _, it := range items {
		k, v, ok := strings.Cut(it, "=")
		if !ok || k == "" {
			return nil, nil, fmt.Errorf("invalid argument %q, use -f key=value", argName(it)) // o erro não repete o valor
		}
		if _, dup := obj[k]; dup {
			return nil, nil, fmt.Errorf("field %s given twice", k)
		}
		raw := json.RawMessage(v)
		if !json.Valid(raw) {
			raw, _ = json.Marshal(v)
		}
		obj[k] = raw
	}
	if len(obj) == 0 {
		return nil, up, nil
	}
	body, err := json.Marshal(obj)
	return body, up, err
}

// multipartFiles são os campos de arquivo da operação quando ela aceita
// multipart; nil sem multipart (então -f não muda).
func multipartFiles(op spec.Operation) map[string]bool {
	if spec.MultipartSchema(op) == nil {
		return nil
	}
	ff := spec.FileFields(op)
	if ff == nil {
		ff = map[string]bool{}
	}
	return ff
}

// genLabel nomeia no erro de validação a flag do comando gerado.
func genLabel(e *catalog.Entry) func(invoke.Problem) string {
	return func(p invoke.Problem) string {
		if p.In != "body" {
			for _, q := range e.Params {
				switch {
				case q.Name != p.Name || q.In != p.In:
				case q.Flag != "":
					return "--" + q.Flag
				case q.Credential:
					return "credential " + p.Name
				default:
					return "-p " + q.Key()
				}
			}
			return "-p " + p.Name
		}
		if p.Name == "" {
			return "body"
		}
		top, _, _ := strings.Cut(p.Name, "/")
		for _, f := range e.Fields {
			if f.Name == top && f.Flag != "" && top == p.Name {
				return "--" + f.Flag
			}
		}
		return fmt.Sprintf("field %s (-f %s=...)", p.Name, top)
	}
}

func parseHeaders(items []string) (http.Header, error) {
	h := http.Header{}
	for i, it := range items {
		k, v, ok := strings.Cut(it, ":")
		if !ok {
			// Sem repetir o item: pode ser uma credencial sem o nome (SPEC-003-33).
			return nil, fmt.Errorf("-H #%d has no ':'; use -H \"Name: value\"", i+1)
		}
		h.Set(strings.TrimSpace(k), strings.TrimSpace(v))
	}
	return h, nil
}

// describe resume um parâmetro ou campo numa linha: tipo, obrigatório,
// restrições curtas, a primeira linha do description (cortada) e os valores
// do enum (SPEC-010). Sem description próprio, vale o do schema. marks vão ao
// fim das restrições, sem repetir as do schema (SPEC-014-07).
func describe(s *openapi3.SchemaRef, required bool, desc string, enum []any, marks ...string) string {
	return describeAs(spec.TypeName(s), s, required, desc, enum, marks...)
}

const deprecatedLine = "Deprecated: this operation is deprecated."

// paramMarks são as marcas do parâmetro em si, não do schema (SPEC-014-06).
func paramMarks(p *openapi3.Parameter) []string {
	if p != nil && p.Deprecated {
		return []string{"deprecated"}
	}
	return nil
}

// describeAs é describe com o texto do tipo dado (component:schemas mostra o
// nome do schema referenciado no lugar do tipo).
func describeAs(typ string, s *openapi3.SchemaRef, required bool, desc string, enum []any, marks ...string) string {
	var parts []string
	if typ != "" {
		parts = append(parts, typ)
	}
	if required {
		parts = append(parts, "required")
	}
	parts = append(parts, spec.Constraints(s)...)
	for _, m := range marks {
		if !slices.Contains(parts, m) {
			parts = append(parts, m)
		}
	}
	out := line(strings.Join(parts, ", "))
	if desc == "" && s != nil && s.Value != nil {
		desc = s.Value.Description
	}
	if d := spec.Summary(desc); d != "" {
		out += ". " + d
	}
	if len(enum) > 0 {
		vals := make([]string, len(enum))
		for i, v := range enum {
			vals[i] = line(fmt.Sprint(v))
		}
		out += " (values: " + strings.Join(vals, ", ") + ")"
	}
	return out
}

const fixedFlagsHelp = `Fixed flags:
  -p, --param name=value   set a parameter without its own flag (repeatable)
  -f, --field key=value    set a body field (repeatable; JSON value or text)
      --input file         read the body from a file ('-' = stdin); cannot be combined with fields
  -H, --header K:V         add a header (repeatable)
      --server URL         override the base URL for this call only; it also wins over
                           the servers of the operation or path
      --server-var name=value
                           set a variable of the servers list that applies (repeatable)
      --server-item N      use the item N (from 1) of the servers list that applies
      --dry-run            validate and show the request without sending it
      --yes                send DELETE without asking
  -h, --help               show this help

Boolean flag: --x sends true; --x=false sends false.

Values are validated against the spec before sending; validation cannot be skipped.
Each request times out after 30 s and reads at most 10 MiB of response;
nothing is resent.
The servers of the operation, or of its path, replace the base URL only in the
same origin (scheme, host and port); in another origin the call is refused.
--server-var and --server-item also stay in the origin of the base URL; for
another origin, use --server or register the API under another name.
`

func commandHelp(out io.Writer, api string, doc *openapi3.T, reg *registry.Entry, c *catalog.Catalog, e *catalog.Entry, problems []catalog.Problem) {
	fmt.Fprintf(out, "%s [flags]\n\n%s %s\n", prog(api, e.Words), e.Op.Method, line(e.Op.Path))
	if s := e.Op.Op.Summary; s != "" {
		fmt.Fprintln(out, line(s))
	}
	if e.Op.Op.Deprecated {
		fmt.Fprintln(out, deprecatedLine)
	}
	if e.Alias {
		fmt.Fprintf(out, "Alias (from %s); the generated name %q does not apply.\n", registry.AliasFile(api), strings.Join(e.Generated, " "))
	}
	fmt.Fprintln(out, toolLine(e))
	fmt.Fprintln(out, spec.PagingLine(e.Op))
	serverLine(out, doc, e.Op, reg.Base, reg.Choice())
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	if len(e.Params) > 0 || len(e.Op.Ignored) > 0 {
		fmt.Fprintln(w, "\nParameters:")
		for _, p := range e.Params {
			d := describe(p.Schema, p.Required, p.Description, p.Enum, paramMarks(p.Spec)...)
			if p.In == "path" || p.In == "query" { // SPEC-012-11, SPEC-018-13
				switch invoke.Shape(p.Schema) {
				case invoke.ShapeList:
					if p.In == "query" {
						break // como antes: a flag de lista em query já é repetível
					}
					how := "the flag"
					switch {
					case p.Flag != "":
					case p.Homonym:
						how = "-p " + line(p.Key())
					default:
						how = "-p"
					}
					d += "; list: repeat " + how + " for each item"
				case invoke.ShapeObject:
					d += `; object: give a JSON object, e.g. '{"a":1}'`
				}
			}
			if invoke.AllowsEmpty(p.Spec) { // SPEC-019-17
				how := "--" + p.Flag + "="
				if p.Flag == "" {
					how = "-p " + line(p.Key()) + "="
				}
				d += "; to send it empty: " + how
			}
			switch {
			case p.Flag != "":
				fmt.Fprintf(w, "  --%s\t%s %s: %s\n", flagForm(p.Flag, p.Schema), p.In, line(p.Name), d)
			case p.Credential:
				fmt.Fprintf(w, "  (no flag)\t%s %s: %s; %s\n", line(p.In), line(p.Name), d, line(headerHint(api, doc, p.Name)))
			default:
				fmt.Fprintf(w, "  -p %s=VALUE\t%s %s: %s; no flag: %s\n", line(p.Key()), line(p.In), line(p.Name), d, line(p.NoFlag))
			}
		}
		for _, p := range e.Op.Ignored { // SPEC-029-03
			fmt.Fprintf(w, "  (ignored)\theader %s: %s\n", line(p.Value.Name), ignoredLine(api, doc, p.Value.Name))
		}
	}
	switch e.Body.Kind {
	case catalog.BodyUnsupported:
		switch {
		case e.Body.Reason != "" && invoke.OptionalNonJSON(e.Op):
			fmt.Fprintf(w, "\nBody: %s; optional: the operation is sent without a body if none is given; refused with -f/--input.\n", line(e.Body.Reason))
		case e.Body.Reason != "":
			fmt.Fprintf(w, "\nBody: %s; the command refuses to send.\n", line(e.Body.Reason))
		case invoke.OptionalNonJSON(e.Op):
			fmt.Fprintf(w, "\nBody %s (optional): unsupported format; the operation is sent without a body if none is given; refused with -f/--input.\n", line(strings.Join(e.Body.MediaTypes, ", ")))
		default:
			fmt.Fprintf(w, "\nBody %s: unsupported format; the command refuses to send.\n", line(strings.Join(e.Body.MediaTypes, ", ")))
		}
	case catalog.BodyFile:
		req := ""
		if e.Body.Required {
			req = ", required"
		}
		fmt.Fprintf(w, "\nBody (%s%s): whole file, use --input PATH ('-' = standard input).\n", line(strings.Join(e.Body.Format.FileTypes, ", ")), req)
		if strings.Contains(strings.Join(e.Body.Format.FileTypes, ","), "*") {
			fmt.Fprintln(w, "  The type comes from the file extension and must fit the declared one; or give -H \"Content-Type: <type>\".")
		}
	case catalog.BodyJSON, catalog.BodyMultipart, catalog.BodyForm:
		req := ""
		if e.Body.Required {
			req = ", required"
		}
		fmt.Fprintf(w, "\nBody (%s%s):\n", line(e.Body.MediaType), req)
		if e.Body.Kind == catalog.BodyJSON && e.Body.Format.Multipart != "" {
			fmt.Fprintln(w, "  With a file given, the request is multipart/form-data with all fields; without a file, JSON.")
		}
		if e.Body.Kind != catalog.BodyForm && e.Body.Format.Form != "" && e.Body.Format.JSON != "" {
			fmt.Fprintf(w, "  Also accepts %s; JSON is sent.\n", line(e.Body.Format.Form)) // SPEC-017-38
		}
		if e.Body.Kind == catalog.BodyForm {
			fmt.Fprintln(w, "  The fields are sent form-encoded (give lists and objects with -f as JSON, or the whole body with --input as a JSON object).")
		}
		if len(e.Fields) == 0 {
			fmt.Fprintf(w, "  %s: use --input (or -f when it is an object)\n", spec.TypeName(e.Body.Schema))
		}
		for _, f := range e.Fields {
			switch {
			case f.Flag != "" && f.File:
				d := "file (path; '-' = standard input)"
				if f.List {
					d += ", repeatable"
				}
				if f.Required {
					d += ", required"
				}
				if sum := spec.Summary(f.Description); sum != "" {
					d += ". " + sum
				}
				fmt.Fprintf(w, "  --%s PATH\tfield %s: %s\n", f.Flag, line(f.Name), d)
			case f.Flag != "":
				fmt.Fprintf(w, "  --%s\tfield %s: %s%s\n", flagForm(f.Flag, f.Schema), line(f.Name), describe(f.Schema, f.Required, f.Description, f.Enum), secretMark(f))
			}
		}
		for _, f := range e.Fields {
			if f.Flag == "" {
				v := "VALUE"
				if f.File {
					v = "@PATH"
				}
				fmt.Fprintf(w, "  -f %s=%s\tfield %s: %s%s; no flag: %s\n", line(f.Name), v, line(f.Name), describe(f.Schema, f.Required, f.Description, f.Enum), secretMark(f), line(f.NoFlag))
			}
		}
	}
	w.Flush()
	if e.Body.Upload() {
		fmt.Fprintf(out, "\nUpload:\n")
		w = tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		fmt.Fprintf(w, "  --%s N\ttotal upload size limit per call, in MiB (default %d, from 1 to %d)\n", freeFlag(e, "max-upload"), invoke.CLIMaxUpload>>20, invoke.MaxUploadLimit>>20)
		if e.Body.Format.Multipart != "" {
			fmt.Fprintf(w, "  -f field=@PATH\tfile in a file field; -f field=@@text sends the text \"@text\"\n")
		}
		w.Flush()
		fmt.Fprintf(out, "With a file, the upload fails after %s without progress; after the upload, the response must arrive within %s after the upload finishes; the whole call, %s. Upload never follows a redirect; nothing is resent. '-' (standard input) counts once per call.\n",
			invoke.Seconds(invoke.UploadIdle), invoke.Seconds(invoke.Timeout), invoke.Minutes(invoke.UploadTotal))
	}
	if subs := c.Children(e.Words); len(subs) > 0 {
		fmt.Fprintln(out, "\nSubcommands:")
		for _, s := range subs {
			mark := ""
			if s.Command != nil && s.Command.Op.Op.Deprecated {
				mark = " [deprecated]"
			}
			fmt.Fprintf(out, "  %s (see %s --help)%s\n", s.Word, prog(api, append(append([]string{}, e.Words...), s.Word)), mark)
		}
	}
	authHelp(out, api, doc, e.Op.Op)
	if _, ok := spec.Pageable(e.Op); ok {
		n := pagingNames(e)
		fmt.Fprintf(out, "\nFetching all pages:\n")
		w = tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		fmt.Fprintf(w, "  --%s\tfollow the pages indicated by the API; the output is a JSON list with only the items, and the summary (pages, items, stop reason, how to continue) goes to stderr\n", n[0])
		fmt.Fprintf(w, "  --%s N\tpage limit (default %d; only works with --%s)\n", n[1], invoke.CLILimits.Pages, n[0])
		fmt.Fprintf(w, "  --%s N\titem limit (default %d; only works with --%s)\n", n[2], invoke.CLILimits.Items, n[0])
		w.Flush()
		fmt.Fprintln(out, "Reaching a limit is not an error: the summary says how to continue. A next-page link outside the API's origin stops the fetch with an error, without sending any request there.")
	}
	fmt.Fprintf(out, "\n%s", fixedFlagsHelp)
	writeProblems(out, api, problems)
	if len(problems) > 0 {
		fmt.Fprintln(out)
	}
}

// secretMark é a marca do campo de senha do urlencoded na ajuda (SPEC-017-46, 47).
func secretMark(f catalog.Field) string {
	if !f.Secret {
		return ""
	}
	return "; password: masked in --dry-run; not a tool input (prefer --input - to keep it off the command line)"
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
		return fmt.Sprintf("MCP tool: %s (shortened from %s)", e.Tool, full)
	}
	return "MCP tool: " + e.Tool
}

// queryObject diz se o parâmetro é objeto em query (SPEC-018).
func queryObject(in string, s *openapi3.SchemaRef) bool {
	return in == "query" && invoke.Shape(s) == invoke.ShapeObject
}

// splitLists divide pelo separador do estilo (vírgula, espaço, "|") os
// valores de lista em query da 3.x sem explode: pela CLI, -p csv=1,2 e
// -p "sp=1 2" são dois itens, como antes da SPEC-018 (SPEC-018-40). A tool
// recebe a lista como array e não passa por aqui; o separador dentro de um
// item só vai pela tool. O Swagger 2.0 é dividido no invoke.
func splitLists(op spec.Operation, params map[string][]string, byPlace map[spec.Place][]string) {
	for _, p := range op.Params {
		v := p.Value
		if v == nil || v.In != "query" || spec.Collection(v) != "" || !typeSet(v.Schema)["array"] {
			continue
		}
		sm, err := v.SerializationMethod()
		if err != nil || sm.Explode {
			continue
		}
		sep := map[string]string{openapi3.SerializationForm: ",", openapi3.SerializationSpaceDelimited: " ", openapi3.SerializationPipeDelimited: "|"}[sm.Style]
		if sep == "" {
			continue
		}
		if len(params[v.Name]) > 0 {
			params[v.Name] = strings.Split(strings.Join(params[v.Name], sep), sep)
		}
		// só a query: o header de mesmo nome não é partido (SPEC-026-09)
		if pl := (spec.Place{In: "query", Name: v.Name}); len(byPlace[pl]) > 0 {
			byPlace[pl] = strings.Split(strings.Join(byPlace[pl], sep), sep)
		}
	}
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
		fmt.Fprintln(stderr, "warning: "+line(m))
	}
}
