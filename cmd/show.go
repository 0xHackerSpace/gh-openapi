package cmd

import (
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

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
			names, props, req := objectFields(rb.Value.Content[t].Schema)
			for _, n := range names {
				p := props[n]
				fmt.Fprintf(out, "    - %s: %s\n", line(n), describe(p, req[n], "", spec.Enum(p)))
			}
		}
		if len(rb.Value.Content) > 0 {
			fmt.Fprintf(out, "  sent as: %s\n", bodyFormatLine(o))
		}
	}
	return nil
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
