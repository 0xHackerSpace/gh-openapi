package cmd

import (
	"errors"
	"fmt"
	"io"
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
	fmt.Fprintln(out, spec.PagingLine(o))
	serverLine(out, doc, o, base)
	if entry != nil {
		if err := showCommand(out, entry.Name, o); err != nil {
			return err
		}
	}
	if o.Op.Description != "" {
		fmt.Fprintf(out, "\n%s\n", text(o.Op.Description))
	}
	var comps openapi3.Schemas
	if doc.Components != nil {
		comps = doc.Components.Schemas
	}
	creds := credential.Headers(doc)
	if len(o.Params) > 0 {
		fmt.Fprintln(out, "\nParameters:")
		for _, p := range o.Params {
			s := p.Value.Schema
			for _, mt := range p.Value.Content { // content no lugar de schema: uma entrada só
				if s == nil && mt != nil {
					s = mt.Schema
				}
			}
			d := describe(s, p.Value.Required, p.Value.Description, spec.Enum(s))
			fmt.Fprintf(out, "  %-20s %-7s %s\n", line(p.Value.Name), line(p.Value.In), d)
			// O header da credencial não mostra exemplo (SPEC-013-25).
			if !(p.Value.In == "header" && credential.HasFold(creds, p.Value.Name)) {
				showExamples(out, 6, spec.ParamExamples(p.Value, comps))
			}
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
func serverLine(out io.Writer, doc *openapi3.T, o spec.Operation, base string) {
	addr, own, err := invoke.Address(doc, o, base, "")
	if err != nil {
		addr = err.Error()
	}
	if own {
		fmt.Fprintf(out, "Server: %s\n", line(addr))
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
	switch {
	case f.Multipart != "" && f.JSON != "":
		return fmt.Sprintf("JSON (%s); with a file given, multipart/form-data; files: %s", line(f.JSON), strings.Join(ff, ", "))
	case f.Multipart != "":
		if len(ff) == 0 {
			return "multipart/form-data, text fields only"
		}
		return "multipart/form-data; files: " + strings.Join(ff, ", ")
	case f.JSON != "":
		return "JSON (" + line(f.JSON) + ")"
	case f.File != "":
		return "whole file (" + line(strings.Join(f.FileTypes, ", ")) + "), via --input PATH"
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
