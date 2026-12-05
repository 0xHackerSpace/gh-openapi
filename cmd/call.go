package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/IanOliv/gh-openapi/internal/invoke"
	"github.com/IanOliv/gh-openapi/internal/registry"
	"github.com/IanOliv/gh-openapi/internal/spec"
	"github.com/spf13/pflag"
)

func call(args []string, out io.Writer) error {
	fs := pflag.NewFlagSet("call", pflag.ContinueOnError)
	params := fs.StringArrayP("param", "p", nil, "parâmetro nome=valor")
	fields := fs.StringArrayP("field", "f", nil, "campo do corpo chave=valor")
	input := fs.String("input", "", "arquivo com o corpo ('-' = stdin)")
	headers := fs.StringArrayP("header", "H", nil, "header K:V")
	server := fs.String("server", "", "sobrescreve o servidor da spec")
	dry := fs.Bool("dry-run", false, "mostra a requisição sem enviar")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 2 {
		return fmt.Errorf(`uso: gh openapi call <spec> <operationId | "METHOD /path"> [flags]`)
	}
	doc, regBase, _, err := registry.Resolve(fs.Arg(0))
	if err != nil {
		return err
	}
	op, err := spec.Find(doc, fs.Arg(1))
	if err != nil {
		return err
	}

	values, err := parsePairs(*params, "=")
	if err != nil {
		return err
	}
	base, err := invoke.Base(doc, regBase, *server)
	if err != nil {
		return err
	}
	extra := http.Header{}
	for _, h := range *headers {
		k, v, ok := strings.Cut(h, ":")
		if !ok {
			return fmt.Errorf("header inválido %q, use K:V", h)
		}
		extra.Set(strings.TrimSpace(k), strings.TrimSpace(v))
	}
	body, err := buildBody(*fields, *input)
	if err != nil {
		return err
	}
	in := invoke.Input{Params: map[string][]string{}, Body: body, Header: extra}
	for k, v := range values {
		in.Params[k] = []string{v}
	}

	req, body, err := invoke.Prepare(doc, op, base, in)
	if err != nil {
		return err
	}
	if *dry {
		fmt.Fprintf(out, "%s %s\n", req.Method, req.URL)
		for k, vs := range req.Header {
			fmt.Fprintf(out, "%s: %s\n", k, strings.Join(vs, ", "))
		}
		if len(body) > 0 {
			fmt.Fprintf(out, "\n%s\n", body)
		}
		return nil
	}

	status, code, data, err := invoke.Send(req, body)
	if err != nil {
		return err
	}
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

func parsePairs(items []string, sep string) (map[string]string, error) {
	m := map[string]string{}
	for _, it := range items {
		k, v, ok := strings.Cut(it, sep)
		if !ok || k == "" {
			return nil, fmt.Errorf("argumento inválido %q, use chave%svalor", it, sep)
		}
		m[k] = v
	}
	return m, nil
}

// buildBody monta o corpo JSON de --input ou de -f. Cada valor de -f é
// interpretado como JSON quando válido (números, booleanos, objetos);
// caso contrário vira string.
func buildBody(fields []string, input string) ([]byte, error) {
	if input != "" && len(fields) > 0 {
		return nil, fmt.Errorf("use --input ou -f, não os dois")
	}
	if input == "-" {
		return io.ReadAll(os.Stdin)
	}
	if input != "" {
		return os.ReadFile(input)
	}
	if len(fields) == 0 {
		return nil, nil
	}
	pairs, err := parsePairs(fields, "=")
	if err != nil {
		return nil, err
	}
	obj := map[string]any{}
	for k, v := range pairs {
		var parsed any
		if json.Unmarshal([]byte(v), &parsed) == nil {
			obj[k] = parsed
		} else {
			obj[k] = v
		}
	}
	return json.Marshal(obj)
}
