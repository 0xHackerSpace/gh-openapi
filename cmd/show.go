package cmd

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/0xHackerSpace/gh-openapi/internal/registry"
	"github.com/0xHackerSpace/gh-openapi/internal/spec"
)

func show(args []string, out io.Writer) error {
	if len(args) != 2 {
		return fmt.Errorf(`uso: gh openapi show <spec> <operationId | "METHOD /path">`)
	}
	doc, _, entry, err := registry.Resolve(args[0])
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
	if entry != nil {
		if err := showCommand(out, entry.Name, o); err != nil {
			return err
		}
	}
	if o.Op.Description != "" {
		fmt.Fprintf(out, "\n%s\n", text(o.Op.Description))
	}
	if len(o.Params) > 0 {
		fmt.Fprintln(out, "\nParâmetros:")
		for _, p := range o.Params {
			req := ""
			if p.Value.Required {
				req = " (obrigatório)"
			}
			typ := spec.TypeName(p.Value.Schema)
			fmt.Fprintf(out, "  %-20s %-7s %-8s%s %s\n", line(p.Value.Name), line(p.Value.In), line(typ), req, line(p.Value.Description))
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
			fmt.Fprintf(out, "  %s\n", line(t))
			if s := rb.Value.Content[t].Schema; s != nil && s.Value != nil {
				var props []string
				for n := range s.Value.Properties {
					props = append(props, n)
				}
				sort.Strings(props)
				for _, n := range props {
					fmt.Fprintf(out, "    - %s\n", line(n))
				}
			}
		}
		if len(rb.Value.Content) > 0 {
			fmt.Fprintf(out, "  envio: %s\n", bodyFormatLine(o))
		}
	}
	return nil
}

// bodyFormatLine diz como o corpo é enviado e quais campos são arquivo
// (SPEC-006-03).
func bodyFormatLine(o spec.Operation) string {
	f := spec.Format(o.Op.RequestBody.Value.Content)
	var ff []string
	for n, list := range spec.FileFields(o) {
		d := line(n) + " (caminho)"
		if list {
			d = line(n) + " (vários caminhos)"
		}
		ff = append(ff, d)
	}
	sort.Strings(ff)
	switch {
	case f.Multipart != "" && f.JSON != "":
		return fmt.Sprintf("JSON (%s); com arquivo indicado, multipart/form-data; arquivos: %s", line(f.JSON), strings.Join(ff, ", "))
	case f.Multipart != "":
		if len(ff) == 0 {
			return "multipart/form-data, só campos de texto"
		}
		return "multipart/form-data; arquivos: " + strings.Join(ff, ", ")
	case f.JSON != "":
		return "JSON (" + line(f.JSON) + ")"
	case f.File != "":
		return "arquivo inteiro (" + line(strings.Join(f.FileTypes, ", ")) + "), por --input CAMINHO"
	}
	return "formato não suportado (" + line(strings.Join(f.All, ", ")) + ")"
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
			fmt.Fprintf(out, "Comando: %s", prog(api, e.Words))
			if e.Alias {
				fmt.Fprintf(out, " (apelido de %s)", strings.Join(e.Generated, " "))
			}
			fmt.Fprintln(out)
			fmt.Fprintln(out, toolLine(e))
		}
	}
	return nil
}
