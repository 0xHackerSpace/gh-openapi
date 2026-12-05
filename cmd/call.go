package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"

	"github.com/IanOliv/gh-openapi/internal/registry"
	"github.com/IanOliv/gh-openapi/internal/spec"
	"github.com/cli/go-gh/v2/pkg/api"
	"github.com/cli/go-gh/v2/pkg/auth"
	"github.com/cli/go-gh/v2/pkg/config"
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
	// --server vale só nesta chamada; depois a base do registro; depois a spec.
	base := *server
	if base == "" {
		base = regBase
	}
	if base == "" && len(doc.Servers) > 0 {
		base = doc.Servers[0].URL
	}
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		return fmt.Errorf("a spec não declara um servidor absoluto; informe --server")
	}

	path := op.Path
	query := url.Values{}
	extra := http.Header{}
	used := map[string]bool{}
	for _, p := range op.Params {
		name, in := p.Value.Name, p.Value.In
		v, ok := values[name]
		if !ok {
			if p.Value.Required {
				return fmt.Errorf("parâmetro obrigatório %q (%s) ausente: use -p %s=valor", name, in, name)
			}
			continue
		}
		used[name] = true
		switch in {
		case "path":
			path = strings.ReplaceAll(path, "{"+name+"}", url.PathEscape(v))
		case "query":
			query.Add(name, v)
		case "header":
			extra.Set(name, v)
		}
	}
	for k := range values {
		if !used[k] {
			return fmt.Errorf("parâmetro %q não existe nesta operação (veja 'gh openapi show')", k)
		}
	}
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

	full := strings.TrimRight(base, "/") + path
	if len(query) > 0 {
		full += "?" + query.Encode()
	}
	req, err := http.NewRequest(op.Method, full, bytes.NewReader(body))
	if err != nil {
		return err
	}
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, vs := range extra {
		req.Header[k] = vs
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

	client, err := ghClient(req.URL)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	var pretty bytes.Buffer
	if json.Indent(&pretty, data, "", "  ") == nil {
		data = pretty.Bytes()
	}
	fmt.Fprintln(out, strings.TrimRight(string(data), "\n"))
	if resp.StatusCode >= 400 {
		return fmt.Errorf("HTTP %s", resp.Status)
	}
	return nil
}

// testTransport fica nil em produção (o go-gh resolve http_unix_socket);
// os testes o trocam para aceitar o certificado do servidor de teste.
var testTransport http.RoundTripper

// githubHosts são os únicos hosts do GitHub público que recebem o token de
// github.com; qualquer outro *.github.com fica sem ele.
var githubHosts = []string{"github.com", "api.github.com", "uploads.github.com", "codeload.github.com"}

// ghClient devolve o cliente do go-gh com o token do gh só quando a URL é
// https e o host é um de githubHosts (token de github.com) ou, exatamente, um
// host que o gh conhece (configurado ou GH_HOST), sem normalizar subdomínio.
// Para qualquer outro host não consulta o gh: com GH_ENTERPRISE_TOKEN o go-gh
// devolveria esse token para qualquer host.
func ghClient(u *url.URL) (*http.Client, error) {
	plain := &http.Client{Transport: testTransport}
	h := strings.ToLower(u.Hostname())
	key, hosts := h, []string{h}
	if slices.Contains(githubHosts, h) {
		key, hosts = "github.com", githubHosts
	} else if auth.NormalizeHostname(h) != h || !slices.ContainsFunc(auth.KnownHosts(), func(k string) bool {
		return strings.EqualFold(k, h)
	}) {
		return plain, nil
	}
	if u.Scheme != "https" {
		return plain, nil
	}
	token, _ := auth.TokenForHost(key)
	if token == "" {
		return plain, nil
	}
	return api.NewHTTPClient(api.ClientOptions{
		Host: key, AuthToken: token, Transport: testTransport,
		CheckRedirect: semTokenFora(key, hosts),
	})
}

// semTokenFora recusa o redirect que levaria o token para fora de hosts ou
// para http. O headerRoundTripper do go-gh recoloca o token a cada salto em
// todo host igual a key, subdomínio dele ou o api_host configurado.
func semTokenFora(key string, hosts []string) func(*http.Request, []*http.Request) error {
	apiHost := ""
	if cfg, _ := config.Read(nil); cfg != nil {
		apiHost, _ = cfg.Get([]string{"hosts", key, "api_host"})
	}
	return func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("parou após 10 redirects")
		}
		h := strings.ToLower(req.URL.Hostname())
		recebe := h == key || strings.HasSuffix(h, "."+key) || strings.EqualFold(h, apiHost)
		if recebe && (req.URL.Scheme != "https" || !slices.Contains(hosts, h)) {
			return fmt.Errorf("redirect para %s não seguido: levaria o token do gh", req.URL.Redacted())
		}
		return nil
	}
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
