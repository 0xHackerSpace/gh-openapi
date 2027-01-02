package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/0xHackerSpace/gh-openapi/internal/files"
	"github.com/0xHackerSpace/gh-openapi/internal/invoke"
	"github.com/0xHackerSpace/gh-openapi/internal/registry"
	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/cli/go-gh/v2/pkg/term"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/spf13/pflag"
)

func call(args []string, out io.Writer) error {
	fs := pflag.NewFlagSet("call", pflag.ContinueOnError)
	params := fs.StringArrayP("param", "p", nil, "set a parameter as name=value")
	fields := fs.StringArrayP("field", "f", nil, "set a body field as key=value")
	inputFile := fs.String("input", "", "read the request body from a file ('-' = stdin)")
	headers := fs.StringArrayP("header", "H", nil, "add a header as K:V")
	server := fs.String("server", "", "override the spec's server, also the servers of the operation or path")
	sf := addServerFlags(fs)
	dry := fs.Bool("dry-run", false, "show the request without sending it")
	yes := fs.Bool("yes", false, "send DELETE without asking")
	fs.Int("max-upload", int(invoke.CLIMaxUpload>>20), "total upload size limit per call, in MiB")
	addPagingFlags(fs, callPaging)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 2 {
		return fmt.Errorf(`usage: gh openapi call <spec> <operationId | "METHOD /path"> [flags]`)
	}
	doc, regBase, reg, err := registry.Resolve(fs.Arg(0))
	if err != nil {
		return err
	}
	op, err := spec.Find(doc, fs.Arg(1))
	if err != nil {
		return err
	}
	pg, err := pagingFlags(fs, callPaging, op)
	if err != nil {
		return err
	}

	if _, err := parsePairs(*params, "="); err != nil {
		return err
	}
	choice, err := sf.serverChoice(*server)
	if err != nil {
		return err
	}
	base, _, err := invoke.Address(doc, op, regBase, *server, invoke.Choice{Stored: stored(reg), Flags: choice})
	if err != nil {
		return err
	}
	extra, err := parseHeaders(*headers)
	if err != nil {
		return err
	}
	// Arquivos (SPEC-006): -f campo=@caminho no multipart, --input no corpo
	// inteiro arquivo; as mesmas regras do comando gerado.
	var up []invoke.File
	var body []byte
	if wholeFile(op) && *inputFile != "" {
		if len(*fields) > 0 {
			return fmt.Errorf("the body of this operation is the whole file: use only --input PATH")
		}
		up = []invoke.File{{Path: *inputFile}}
	} else {
		items, fromF, err := fileFields(*fields, multipartFiles(op))
		if err != nil {
			return err
		}
		if err := stdinOnce(*inputFile, fromF); err != nil {
			return err
		}
		up = fromF
		if body, err = buildBody(items, *inputFile); err != nil {
			return err
		}
	}
	maxUp, err := maxUploadFlag(fs, "max-upload", up)
	if err != nil {
		return err
	}
	// Credencial de login ou variável só para API registrada (SPEC-003-23).
	set, err := credentials(reg, doc, *dry)
	if err != nil {
		return err
	}
	in := invoke.Input{Params: map[string][]string{}, ByPlace: map[spec.Place][]string{}, Body: body, Header: extra, Set: set,
		Files: up, Open: files.Any(input()), MaxUpload: maxUp, LimitNote: "--max-upload"}
	// Parâmetro de lista acumula os -p repetidos, como a flag do comando
	// gerado (SPEC-007-20), também com a lista declarada por composição;
	// objeto em query também, para a repetição ser recusada (SPEC-018-14);
	// escalar fica com o último, como antes. O -p qualificado e o de um
	// destino só vão pelo lugar (SPEC-026).
	list := map[string]bool{}
	listAt := map[spec.Place]bool{}
	for _, p := range op.Params { // os do path item também (como no Prepare)
		// O cookie não recebe -p; com homônimo, o -p é do outro (SPEC-023).
		if p.Value != nil && p.Value.In != "cookie" && (typeSet(p.Value.Schema)["array"] || queryObject(p.Value.In, p.Value.Schema)) {
			list[p.Value.Name] = true
			listAt[spec.Place{In: p.Value.In, Name: p.Value.Name}] = true
		}
	}
	creds := credential.Headers(doc)
	for _, it := range *params {
		k, v, _ := strings.Cut(it, "=") // sem "=", já recusado por parsePairs
		if n, ok := spec.IgnoredKey(op, k); ok {
			api := ""
			if reg != nil {
				api = reg.Name
			}
			return ignoredRefused(api, doc, k, n)
		}
		pl, ok := spec.Qualified(op, k)
		if !ok {
			if d := spec.Destinations(op, creds, k); len(d) == 1 {
				pl, ok = d[0], true
			}
		}
		switch {
		case ok && listAt[pl]:
			in.ByPlace[pl] = append(in.ByPlace[pl], v)
		case ok:
			in.ByPlace[pl] = []string{v}
		case list[k]:
			in.Params[k] = append(in.Params[k], v)
		default:
			in.Params[k] = []string{v}
		}
	}

	splitLists(op, in.Params, in.ByPlace)
	return execute(out, doc, op, base, in, *dry, *yes, pg, callLabel(doc, op))
}

// stored é a escolha de servers gravada no registro; vazia no uso direto.
func stored(reg *registry.Entry) spec.ServerChoice {
	if reg == nil {
		return spec.ServerChoice{}
	}
	return reg.Choice()
}

// wholeFile diz se o corpo da operação é o arquivo inteiro (SPEC-006).
func wholeFile(op spec.Operation) bool {
	rb := op.Op.RequestBody
	if rb == nil || rb.Value == nil {
		return false
	}
	return spec.Format(rb.Value.Content).File != "" // só sem JSON nem multipart
}

// callLabel nomeia no erro de validação o que a pessoa usou em call: o -p
// qualificado quando o nome tem outro destino real (SPEC-026).
func callLabel(doc *openapi3.T, op spec.Operation) func(invoke.Problem) string {
	creds := credential.Headers(doc)
	return func(p invoke.Problem) string {
		switch {
		case p.In == "path" || p.In == "query" || p.In == "header":
			d := spec.Destinations(op, creds, p.Name)
			if len(d) >= 2 || len(d) == 1 && d[0] != (spec.Place{In: p.In, Name: p.Name}) {
				return "-p " + p.In + ":" + p.Name
			}
			return "-p " + p.Name
		case p.In != "body":
			return "-p " + p.Name
		case p.Name == "":
			return "body"
		default:
			return fmt.Sprintf("field %s (-f %s=...)", p.Name, p.Name)
		}
	}
}

// callPaging são os nomes das flags de paginação do call: fixos, porque
// os parâmetros vão por -p.
var callPaging = [3]string{"paginate", "max-pages", "max-items"}

// pageOpts é o pedido de todas as páginas; nil = uma requisição só.
type pageOpts struct {
	paging spec.Paging
	lim    invoke.Limits
	flag   string // nome da flag que pediu, para mensagens
}

// addPagingFlags põe as flags de paginação (paginate, max-pages,
// max-items, com os nomes dados) no conjunto de flags.
func addPagingFlags(fs *pflag.FlagSet, names [3]string) {
	fs.Bool(names[0], false, "follow the pages indicated by the API; the output is a JSON list with only the items, and the summary (pages, items, stop reason, how to continue) goes to stderr")
	fs.Int(names[1], invoke.CLILimits.Pages, "page limit (only works with --"+names[0]+")")
	fs.Int(names[2], invoke.CLILimits.Items, "item limit (only works with --"+names[0]+")")
}

// pagingFlags lê as flags de paginação. Recusa, sem enviar, os tetos sem
// o pedido, teto menor que 1 e o pedido em operação não paginável
// (SPEC-005-03, 05, 18).
func pagingFlags(fs *pflag.FlagSet, names [3]string, op spec.Operation) (*pageOpts, error) {
	on, _ := fs.GetBool(names[0])
	for _, n := range names[1:] {
		if fs.Changed(n) && !on {
			return nil, fmt.Errorf("--%s only works with --%s; nothing was sent", n, names[0])
		}
	}
	if !on {
		return nil, nil
	}
	pg, ok := spec.Pageable(op)
	if !ok {
		return nil, fmt.Errorf("operation %s %s is not pageable (the spec declares neither next nor Link); nothing was sent", op.Method, line(op.Path))
	}
	pages, _ := fs.GetInt(names[1])
	items, _ := fs.GetInt(names[2])
	if pages < 1 || items < 1 {
		return nil, fmt.Errorf("--%s and --%s must be at least 1; nothing was sent", names[1], names[2])
	}
	return &pageOpts{paging: pg, lim: invoke.Limits{Pages: pages, Items: items}, flag: names[0]}, nil
}

// execute é o envio comum a call e aos comandos gerados: valida (também em
// --dry-run), mostra ou pergunta antes do DELETE, envia e imprime a
// resposta, ou segue as páginas quando pg não é nil. label dá o nome que a
// pessoa usou para cada problema.
func execute(out io.Writer, doc *openapi3.T, op spec.Operation, base string, in invoke.Input, dry, yes bool, pg *pageOpts, label func(invoke.Problem) string) error {
	req, body, err := invoke.Prepare(doc, op, base, in)
	var ve *invoke.ValidationError
	if errors.As(err, &ve) {
		warnAll(ve.Warnings)
		var b strings.Builder
		b.WriteString("invalid values for the spec; nothing was sent:")
		for _, p := range ve.Problems {
			name := label(p)
			if p.In == "cookie" && invoke.CookieHomonym(op, p.Name) {
				name = `-H "Cookie: ` + p.Name + `=..."` // -p e a flag são do homônimo (SPEC-023)
			}
			if p.In == "header" && in.Header.Get(p.Name) != "" {
				name = "-H " + p.Name // o valor validado é o do -H, que vence
			}
			fmt.Fprintf(&b, "\n  - %s: %s", line(name), line(p.Reason))
		}
		return errors.New(b.String())
	}
	var am *invoke.AmbiguousError
	if errors.As(err, &am) {
		var b strings.Builder
		fmt.Fprintf(&b, "-p %s is ambiguous: this operation has more than one parameter named %s; nothing was sent:", line(am.Name), line(am.Name))
		for _, pl := range am.Places {
			how := "-p " + pl.In + ":" + pl.Name + "=VALUE"
			if l := label(invoke.Problem{In: pl.In, Name: pl.Name}); strings.HasPrefix(l, "--") {
				how = l + " or " + how
			}
			fmt.Fprintf(&b, "\n  - %s %s: %s", pl.In, line(pl.Name), line(how))
		}
		return errors.New(b.String())
	}
	var ae *invoke.AuthError
	if errors.As(err, &ae) {
		warnAll(ae.Warnings)
		return err
	}
	var ue *invoke.UnsupportedBodyError
	if errors.As(err, &ue) {
		return errors.New(line(err.Error()))
	}
	if err != nil {
		return err
	}
	warnAll(invoke.Warnings(req))
	if dry {
		fmt.Fprintf(out, "%s %s\n", req.Method, req.URL.Redacted())
		// Header de credencial sai mascarado, com a fonte (SPEC-003-34).
		lines := map[string]string{}
		for k, vs := range req.Header {
			lines[k] = line(strings.Join(vs, ", "))
		}
		for _, a := range invoke.AuthHeaders(req) {
			lines[a.Name] = "*** (" + a.Source + ")"
		}
		keys := make([]string, 0, len(lines))
		for k := range lines {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(out, "%s: %s\n", line(k), lines[k])
		}
		// O corpo de upload nunca é impresso: só as partes (SPEC-006-29, 30).
		if format, parts, ok := invoke.Upload(req); ok {
			fmt.Fprintf(out, "\nBody: %s\n", line(format))
			for _, p := range parts {
				what := "field " + line(p.Field) + ": "
				switch {
				case p.File && p.Field == "":
					what = ""
					fallthrough
				case p.File:
					fmt.Fprintf(out, "  %sfile %s, sent as %s, %d bytes, %s\n", what, line(p.Path), line(p.Filename), p.Size, line(p.ContentType))
				case p.ContentType != "":
					fmt.Fprintf(out, "  %sJSON %s\n", what, line(p.Text))
				default:
					fmt.Fprintf(out, "  %stext %q\n", what, p.Text)
				}
			}
		} else if shown, ok := invoke.Shown(req); ok {
			fmt.Fprintf(out, "\n%s\n", line(string(shown))) // senha como *** (SPEC-017-44)
		} else if len(body) > 0 {
			fmt.Fprintf(out, "\n%s\n", body)
		}
		if pg != nil {
			fmt.Fprintf(out, "\nwith --%s: would follow the pages indicated by the API (up to %d pages and %d items)\n", pg.flag, pg.lim.Pages, pg.lim.Items)
		}
		return nil
	}
	if req.Method == http.MethodDelete && !yes {
		target := "DELETE " + req.URL.Redacted()
		ok, err := confirm(out, "Send "+target+"?")
		if err != nil {
			return fmt.Errorf("%s was not sent: confirm with --yes (no terminal to ask)", target)
		}
		if !ok {
			return fmt.Errorf("%s canceled; nothing was sent", target)
		}
	}

	if pg != nil {
		return paginate(out, req, body, pg)
	}
	status, code, data, err := invoke.Send(req, body)
	if err != nil {
		return err
	}
	return printResponse(out, status, code, data)
}

// printResponse imprime o corpo (indentado quando JSON) e devolve erro com
// o status quando é >= 400.
func printResponse(out io.Writer, status string, code int, data []byte) error {
	var pretty bytes.Buffer
	if json.Indent(&pretty, data, "", "  ") == nil {
		data = pretty.Bytes()
	}
	fmt.Fprintln(out, strings.TrimRight(string(data), "\n"))
	if code >= 400 {
		return fmt.Errorf("HTTP %s", status)
	}
	return nil
}

// paginate segue as páginas: a lista vai para a saída (JSON válido sempre),
// o resumo para o stderr; teto não é erro, falha no meio é (SPEC-005-19,
// 22, 25). Falha na primeira página sai como sem paginar (SPEC-005-27).
// Ctrl-C encerra o processo pelo padrão do Go, sem pedir outra página.
func paginate(out io.Writer, req *http.Request, body []byte, pg *pageOpts) error {
	p := invoke.Paginate(context.Background(), req, body, pg.paging, pg.lim)
	if p.FailedFirst() {
		if p.Failed != nil {
			return printResponse(out, p.Failed.Status, p.Failed.Code, p.Failed.Body)
		}
		return p.Err
	}
	var pretty bytes.Buffer
	json.Indent(&pretty, p.List(), "", "  ")
	fmt.Fprintln(out, pretty.String())
	for _, l := range p.Summary() {
		fmt.Fprintln(stderr, l)
	}
	if f := p.Failure(); f != "" {
		return errors.New(f)
	}
	return nil
}

// isTerminal e stdin são trocáveis em teste, como invoke.Transport. stdin
// nil vale os.Stdin, resolvido na hora (o e2e troca os.Stdin).
var (
	isTerminal = func() bool { return term.IsTerminal(os.Stdin) && term.IsTerminal(os.Stdout) }
	stdin      io.Reader
)

func input() io.Reader {
	if stdin != nil {
		return stdin
	}
	return os.Stdin
}

// readLine lê uma linha byte a byte, para duas perguntas seguidas não
// perderem resposta num buffer.
func readLine(r io.Reader) string {
	var b strings.Builder
	buf := make([]byte, 1)
	for {
		n, err := r.Read(buf)
		if n == 1 {
			if buf[0] == '\n' {
				break
			}
			b.WriteByte(buf[0])
		}
		if err != nil {
			break
		}
	}
	return b.String()
}

var errNoTerminal = errors.New("no terminal")

// confirm pergunta msg com [y/N] e diz se a resposta foi sim (y ou yes). Sem terminal
// interativo não pergunta e devolve errNoTerminal.
func confirm(out io.Writer, msg string) (bool, error) {
	if !isTerminal() {
		return false, errNoTerminal
	}
	fmt.Fprintf(out, "%s [y/N] ", msg)
	a := strings.ToLower(strings.TrimSpace(readLine(input())))
	return a == "y" || a == "yes", nil
}

// argName é o trecho de um argumento sem "=" que a mensagem pode citar: até
// o primeiro ":" ou espaço. O erro não repete o valor.
func argName(it string) string {
	if i := strings.IndexAny(it, ": \t\r\n"); i >= 0 {
		return it[:i]
	}
	return it
}

func parsePairs(items []string, sep string) (map[string]string, error) {
	m := map[string]string{}
	for _, it := range items {
		k, v, ok := strings.Cut(it, sep)
		if !ok || k == "" {
			return nil, fmt.Errorf("invalid argument %q, use key%svalue", argName(it), sep) // o erro não repete o valor
		}
		m[k] = v
	}
	return m, nil
}

// buildBody monta o corpo JSON de --input ou de -f. Cada valor de -f é
// interpretado como JSON quando válido (números, booleanos, objetos);
// caso contrário vira string.
func buildBody(fields []string, file string) ([]byte, error) {
	if file != "" && len(fields) > 0 {
		return nil, fmt.Errorf("use --input or -f, not both")
	}
	if file == "-" {
		return io.ReadAll(input())
	}
	if file != "" {
		return os.ReadFile(file)
	}
	if len(fields) == 0 {
		return nil, nil
	}
	pairs, err := parsePairs(fields, "=")
	if err != nil {
		return nil, err
	}
	// Os bytes do valor JSON vão como vieram: inteiro acima de 2^53 não
	// passa por float64 (SPEC-004-33).
	obj := map[string]json.RawMessage{}
	for k, v := range pairs {
		if raw := json.RawMessage(v); json.Valid(raw) {
			obj[k] = raw
		} else {
			obj[k], _ = json.Marshal(v)
		}
	}
	return json.Marshal(obj)
}
