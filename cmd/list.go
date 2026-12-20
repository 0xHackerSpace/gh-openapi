package cmd

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/0xHackerSpace/gh-openapi/internal/registry"
	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/spf13/pflag"
)

func list(args []string, out io.Writer) error {
	fs := pflag.NewFlagSet("list", pflag.ContinueOnError)
	tag := fs.String("tag", "", "filtra por tag")
	filter := fs.String("filter", "", "filtra por texto no id, caminho ou resumo")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("uso: gh openapi list <spec> [--tag T] [--filter TEXTO]")
	}
	doc, _, _, err := registry.Resolve(fs.Arg(0))
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	for _, o := range spec.Operations(doc) {
		if *tag != "" && !o.HasTag(*tag) {
			continue
		}
		hay := strings.ToLower(o.ID + " " + o.Path + " " + o.Op.Summary)
		if *filter != "" && !strings.Contains(hay, strings.ToLower(*filter)) {
			continue
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", line(o.ID), o.Method, line(o.Path), line(o.Op.Summary))
	}
	return w.Flush()
}
