package cmd

import (
	"fmt"
	"io"
	"sort"

	"github.com/IanOliv/gh-openapi/internal/spec"
)

func show(args []string, out io.Writer) error {
	if len(args) != 2 {
		return fmt.Errorf(`uso: gh openapi show <spec> <operationId | "METHOD /path">`)
	}
	doc, err := spec.Load(args[0])
	if err != nil {
		return err
	}
	o, err := spec.Find(doc, args[1])
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "%s %s\n", o.Method, o.Path)
	if o.Op.Summary != "" {
		fmt.Fprintf(out, "%s\n", o.Op.Summary)
	}
	if o.Op.Description != "" {
		fmt.Fprintf(out, "\n%s\n", o.Op.Description)
	}
	if len(o.Params) > 0 {
		fmt.Fprintln(out, "\nParâmetros:")
		for _, p := range o.Params {
			req := ""
			if p.Value.Required {
				req = " (obrigatório)"
			}
			typ := ""
			if p.Value.Schema != nil && p.Value.Schema.Value != nil {
				if s := p.Value.Schema.Value.Type.Slice(); len(s) > 0 {
					typ = s[0]
				}
			}
			fmt.Fprintf(out, "  %-20s %-7s %-8s%s %s\n", p.Value.Name, p.Value.In, typ, req, p.Value.Description)
		}
	}
	if rb := o.Op.RequestBody; rb != nil && rb.Value != nil {
		fmt.Fprintln(out, "\nCorpo:")
		var types []string
		for t := range rb.Value.Content {
			types = append(types, t)
		}
		sort.Strings(types)
		for _, t := range types {
			fmt.Fprintf(out, "  %s\n", t)
			if s := rb.Value.Content[t].Schema; s != nil && s.Value != nil {
				var props []string
				for n := range s.Value.Properties {
					props = append(props, n)
				}
				sort.Strings(props)
				for _, n := range props {
					fmt.Fprintf(out, "    - %s\n", n)
				}
			}
		}
	}
	return nil
}
