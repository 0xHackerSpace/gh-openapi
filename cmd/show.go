package cmd

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"sort"
	"strings"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/0xHackerSpace/gh-openapi/internal/invoke"
	"github.com/0xHackerSpace/gh-openapi/internal/registry"
	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
)

func show(args []string, out io.Writer) error {
	const usage = `usage: gh openapi show <spec> <operationId | "METHOD /path">`
	if err := helpFlag(args, out, usage); err != nil {
		return err
	}
	if len(args) != 2 {
		return errors.New(usage)
	}
	doc, base, entry, err := registry.Resolve(args[0])
	if err != nil {
		return err
	}
	o, err := spec.Find(doc, args[1])
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "%s %s\n", o.Method, line(o.Path))
	if o.Op.Summary != "" {
		fmt.Fprintf(out, "%s\n", line(o.Op.Summary))
	}
	if o.Op.Deprecated {
		fmt.Fprintln(out, deprecatedLine)
	}
	fmt.Fprintln(out, spec.PagingLine(o))
	serverLine(out, doc, o, base, stored(entry))
	if entry != nil {
		if err := showCommand(out, entry.Name, o); err != nil {
			return err
		}
	}
	if o.Op.Description != "" {
		fmt.Fprintf(out, "\n%s\n", text(o.Op.Description))
	}
	externalDocs(out, doc, o)
	var comps openapi3.Schemas
	if doc.Components != nil {
		comps = doc.Components.Schemas
	}
	creds := credential.Headers(doc)
	if len(o.Params) > 0 || len(o.Ignored) > 0 {
		fmt.Fprintln(out, "\nParameters:")
		for _, p := range o.Params {
			s := p.Value.Schema
			for _, mt := range p.Value.Content { // content no lugar de schema: uma entrada só
				if s == nil && mt != nil {
					s = mt.Schema
				}
			}
			d := describe(s, p.Value.Required, p.Value.Description, spec.Enum(s), paramMarks(p.Value)...)
			fmt.Fprintf(out, "  %-20s %-7s %s\n", line(p.Value.Name), line(p.Value.In), d)
			// O header da credencial não mostra exemplo (SPEC-013-25).
			if !(p.Value.In == "header" && credential.HasFold(creds, p.Value.Name)) {
				showExamples(out, 6, spec.ParamExamples(p.Value, comps))
			}
		}
		api := ""
		if entry != nil {
			api = entry.Name
		}
		for _, p := range o.Ignored { // SPEC-029-03
			fmt.Fprintf(out, "  %-20s %-7s %s\n", line(p.Value.Name), "header", ignoredLine(api, doc, p.Value.Name))
		}
	}
	if rb := o.Op.RequestBody; rb != nil && rb.Value != nil {
		fmt.Fprintln(out, "\nBody:")
		var types []string
		for t := range rb.Value.Content {
			types = append(types, t)
		}
		sort.Strings(types)
		for _, t := range types {
			fmt.Fprintf(out, "  %s\n", line(t))
			showExamples(out, 6, spec.MediaExamples(rb.Value.Content[t], comps))
			names, props, req := objectFields(rb.Value.Content[t].Schema)
			for _, n := range names {
				p := props[n]
				fmt.Fprintf(out, "    - %s: %s\n", line(n), describe(p, req[n], "", spec.Enum(p)))
				showExamples(out, 8, schemaExamples(p, comps))
			}
		}
		if len(rb.Value.Content) > 0 {
			fmt.Fprintf(out, "  sent as: %s\n", bodyFormatLine(o))
		}
	}
	return nil
}

// externalDocs mostra os links que valem para a operação: o dela, o das tags
// dela e o da raiz (SPEC-014-16 a 18). Sem link válido, nada.
func externalDocs(out io.Writer, doc *openapi3.T, o spec.Operation) {
	var lines []string
	add := func(from string, d *openapi3.ExternalDocs) {
		if l := spec.DocLink(d); l != "" {
			lines = append(lines, "  "+from+": "+l)
		}
	}
	add("operation", o.Op.ExternalDocs)
	// Laço próprio: doc.Tags.Get quebra com item null.
	seen := map[string]bool{}
	for _, name := range o.Op.Tags {
		for _, t := range doc.Tags {
			if t != nil && t.Name == name && !seen[name] {
				seen[name] = true
				add("tag "+line(name), t.ExternalDocs)
			}
		}
	}
	add("API", doc.ExternalDocs)
	if len(lines) > 0 {
		fmt.Fprintf(out, "\nExternal docs:\n%s\n", strings.Join(lines, "\n"))
	}
}

// schemaExamples são os exemplos de um schema de campo, sem externos.
func schemaExamples(r *openapi3.SchemaRef, comps openapi3.Schemas) spec.Examples {
	var ex spec.Examples
	for _, v := range spec.SchemaExamples(r, comps) {
		ex.Values = append(ex.Values, spec.Example{Value: v})
	}
	return ex
}

// cut corta o JSON em n runas sem deixar um escape (\n, \uXXXX) pela metade.
func cut(j []rune, n int) []rune {
	if len(j) <= n {
		return j
	}
	for i := 0; i < n; i++ {
		if j[i] == '\\' {
			size := 2
			if j[i+1] == 'u' {
				size = 6
			}
			if i+size > n {
				return j[:i]
			}
			i += size - 1
		}
	}
	return j[:n]
}

// showExamples escreve os exemplos de um item, cada um numa linha com o
// recuo dado: até MaxExamples valores em JSON compacto (escapado, cortado em
// MaxExampleLen caracteres) e até MaxExamples externos, nunca buscados, cada
// teto dizendo quantos ficaram de fora (SPEC-013-09 a 11, 18, 19, 22, 23).
func showExamples(out io.Writer, indent int, ex spec.Examples) {
	pad := strings.Repeat(" ", indent)
	label := func(name string) string {
		if name == "" {
			return "example"
		}
		return "example " + line(name)
	}
	more := func(n int, what string) {
		if n > 0 {
			fmt.Fprintf(out, "%s(%d more %s%s not shown)\n", pad, n, what, map[bool]string{true: "s"}[n > 1])
		}
	}
	for _, e := range ex.Values[:min(len(ex.Values), spec.MaxExamples)] {
		j := []rune(spec.ExampleJSON(e.Value))
		v := spec.Escape(string(cut(j, spec.MaxExampleLen)))
		if len(j) > spec.MaxExampleLen {
			v += "… (truncated)"
		}
		fmt.Fprintf(out, "%s%s: %s\n", pad, label(e.Name), v)
	}
	more(len(ex.Values)-spec.MaxExamples, "example")
	for _, e := range ex.External[:min(len(ex.External), spec.MaxExamples)] {
		fmt.Fprintf(out, "%s%s: external value %s (not fetched)\n", pad, label(e.Name), line(spec.Shown(e.URL)))
	}
	more(len(ex.External)-spec.MaxExamples, "external example")
}

// serverLine mostra, para operação com servers próprio ou do caminho, o
// endereço que a chamada usaria ou a recusa (SPEC-001-52).
func serverLine(out io.Writer, doc *openapi3.T, o spec.Operation, base string, st spec.ServerChoice) {
	addr, own, err := invoke.Address(doc, o, base, "", invoke.Choice{Stored: st})
	if err != nil {
		addr = err.Error()
	}
	if own {
		fmt.Fprintf(out, "Server: %s\n", line(addr))
	}
	in := addr
	if err != nil {
		in = ""
	}
	serversBlock(out, doc, o, base, st, in, own)
}

// serversBlock lista, numerados, os itens da lista que vale quando ela tem
// mais de um item ou alguma variável (SPEC-011-24): o endereço de cada um
// com os valores em vigor (os do registro que o item aceita, senão o
// default) e, por variável, default, enum e a primeira linha da descrição.
// Marca o item em vigor numa chamada sem flags: o gravado no registro, ou
// o primeiro cujo endereço é addr (a lista da raiz compara com a base).
// Item que não serve sai com o motivo, sem erro (SPEC-011-25).
func serversBlock(out io.Writer, doc *openapi3.T, o spec.Operation, base string, st spec.ServerChoice, addr string, own bool) {
	var list openapi3.Servers
	if own {
		if o.Op.Servers != nil {
			list = *o.Op.Servers
		}
		if item := doc.Paths.Value(o.Path); len(list) == 0 && item != nil {
			list = item.Servers
		}
	} else {
		list, _ = spec.RootServers(doc)
		addr = base
	}
	vars := false
	for _, s := range list {
		vars = vars || s != nil && len(s.Variables) > 0
	}
	if len(list) < 2 && !vars {
		return
	}
	if full, err := invoke.Base(doc, base, ""); err == nil {
		base = full // uso direto por arquivo: a base do item 1
		if !own {
			addr = base
		}
	}
	b, _ := url.Parse(base)
	mark := -1
	if !own && st.Item > 0 && st.Item <= len(list) {
		mark = st.Item - 1
	}
	fmt.Fprintln(out, "Servers (choose with --server-item N and --server-var name=value; * = in use):")
	for i, s := range list {
		if s == nil {
			fmt.Fprintf(out, "    %d. null (cannot be used)\n", i+1)
			continue
		}
		vals := spec.StoredVars(s, st.Vars)
		raw, u, err := spec.ServerURL(s, vals)
		shown := line(spec.Shown(s.URL))
		if err == nil {
			if why := spec.Unusable(raw, u); why != "" {
				err = errors.New(why)
			}
		}
		if err != nil {
			fmt.Fprintf(out, "    %d. %s (cannot be used: %s)\n", i+1, shown, line(err.Error()))
		} else {
			full := raw
			if b != nil && b.Host != "" {
				to := b.ResolveReference(u)
				to.User = nil
				if credential.Origin(to) == credential.Origin(b) {
					to.Scheme, to.Host = b.Scheme, b.Host
				}
				full = strings.TrimRight(to.String(), "/")
			}
			if mark < 0 && (own || st.Item == 0) && addr != "" && full == strings.TrimRight(addr, "/") {
				mark = i
			}
			star := " "
			if mark == i {
				star = "*"
			}
			fmt.Fprintf(out, "  %s %d. %s\n", star, i+1, line(full))
		}
		names := make([]string, 0, len(s.Variables))
		for n := range s.Variables {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			v := s.Variables[n]
			if v == nil {
				continue
			}
			d := "--server-var " + line(spec.Shown(n)) + `: default "` + line(spec.Shown(v.Default)) + `"`
			if len(v.Enum) > 0 {
				e := make([]string, len(v.Enum))
				for k, x := range v.Enum {
					e[k] = line(spec.Shown(x))
				}
				d += "; values: " + strings.Join(e, ", ")
			}
			inUse := v.Default
			if g, ok := vals[n]; ok {
				inUse = g // escolhido no registro
			}
			d += "; in use: " + line(spec.Shown(inUse))
			if v.Description != "" {
				d += "; " + line(spec.Summary(v.Description))
			}
			fmt.Fprintf(out, "       %s\n", d)
		}
	}
	if mark < 0 && !own && base != "" {
		fmt.Fprintf(out, "  (no item marked: the base URL %s applies)\n", line(spec.NoUser(base)))
	}
}

// bodyFormatLine diz como o corpo é enviado e quais campos são arquivo
// (SPEC-006-03).
func bodyFormatLine(o spec.Operation) string {
	f := spec.Format(o.Op.RequestBody.Value.Content)
	var ff []string
	for n, list := range spec.FileFields(o) {
		d := line(n) + " (path)"
		if list {
			d = line(n) + " (several paths)"
		}
		ff = append(ff, d)
	}
	sort.Strings(ff)
	also := ""
	if f.Form != "" {
		also = "; also accepts " + line(f.Form)
	}
	switch {
	case f.Multipart != "" && f.JSON != "":
		return fmt.Sprintf("JSON (%s); with a file given, multipart/form-data; files: %s%s", line(f.JSON), strings.Join(ff, ", "), also)
	case f.Multipart != "":
		if len(ff) == 0 {
			return "multipart/form-data, text fields only" + also
		}
		return "multipart/form-data; files: " + strings.Join(ff, ", ") + also
	case f.JSON != "":
		return "JSON (" + line(f.JSON) + ")" + also
	case f.File != "":
		return "whole file (" + line(strings.Join(f.FileTypes, ", ")) + "), via --input PATH" + also
	case f.Form != "":
		if ok, typ := spec.FormObject(o.Op.RequestBody.Value.Content[f.Form].Schema); !ok {
			return "unsupported format (" + line(strings.Join(f.All, ", ")) + "): " + spec.FormNotObject(f.Form, typ)
		}
		return "form-urlencoded (" + line(f.Form) + ")"
	}
	return "unsupported format (" + line(strings.Join(f.All, ", ")) + ")"
}

// showCommand mostra o comando gerado da operação numa API registrada
// (SPEC-002-04); é a única diferença entre show por nome e por caminho.
func showCommand(out io.Writer, api string, o spec.Operation) error {
	_, _, c, _, err := apiCatalog(api)
	if err != nil {
		return err
	}
	for _, e := range c.Entries {
		if e.Op.Method == o.Method && e.Op.Path == o.Path {
			fmt.Fprintf(out, "Command: %s", prog(api, e.Words))
			if e.Alias {
				fmt.Fprintf(out, " (alias of %s)", strings.Join(e.Generated, " "))
			}
			fmt.Fprintln(out)
			fmt.Fprintln(out, toolLine(e))
		}
	}
	return nil
}
