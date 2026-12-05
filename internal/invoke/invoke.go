// Package invoke monta, valida e envia a requisição de uma operação. Não
// escreve em terminal nem lê flags: recebe valores e devolve valores e erros
// estruturados, para a CLI e (na fatia 4) o MCP.
package invoke

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/IanOliv/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
)

// Input são os valores de uma chamada. Não há campo para pular a validação.
type Input struct {
	Params map[string][]string // nome original -> valores (array: repetidos)
	Body   []byte              // JSON pronto, ou nil
	Header http.Header         // -H
}

// Base escolhe o endereço base: server (--server), senão o do registro,
// senão o primeiro servers da spec. Precisa ser absoluto.
func Base(doc *openapi3.T, regBase, server string) (string, error) {
	base := server
	if base == "" {
		base = regBase
	}
	if base == "" && len(doc.Servers) > 0 {
		base = doc.Servers[0].URL
	}
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		return "", fmt.Errorf("a spec não declara um servidor absoluto; informe --server")
	}
	return base, nil
}

// Problem é uma regra do schema que um valor não cumpre.
type Problem struct {
	In     string // path, query, header ou body
	Name   string // parâmetro, ou campo do corpo ("" = o corpo inteiro)
	Reason string
}

// ValidationError lista o que não confere com o schema da operação.
type ValidationError struct {
	Problems []Problem
}

func (e *ValidationError) Error() string {
	var b strings.Builder
	b.WriteString("a requisição não confere com a spec")
	for _, p := range e.Problems {
		name := p.Name
		if name == "" {
			name = "corpo"
		}
		fmt.Fprintf(&b, "\n  - %s (%s): %s", name, p.In, p.Reason)
	}
	return b.String()
}

// UnsupportedBodyError recusa corpo que a operação só aceita em formato
// diferente de JSON.
type UnsupportedBodyError struct {
	MediaTypes []string
}

func (e *UnsupportedBodyError) Error() string {
	return fmt.Sprintf("o corpo desta operação é %s; só JSON é suportado: nada foi enviado", strings.Join(e.MediaTypes, ", "))
}

// Prepare monta a requisição e a valida contra o schema, sem rede. Devolve a
// requisição e os bytes originais do corpo, que são os enviados.
func Prepare(doc *openapi3.T, op spec.Operation, base string, in Input) (*http.Request, []byte, error) {
	mt := ""
	if rb := op.Op.RequestBody; rb != nil && rb.Value != nil && len(rb.Value.Content) > 0 {
		var all []string
		if mt, all = spec.JSONMediaType(rb.Value.Content); mt == "" {
			return nil, nil, &UnsupportedBodyError{MediaTypes: all}
		}
	}

	path := op.Path
	query := url.Values{}
	extra := http.Header{}
	pathParams := map[string]string{}
	used := map[string]bool{}
	for _, p := range op.Params {
		name, where := p.Value.Name, p.Value.In
		vs, ok := in.Params[name]
		if !ok || len(vs) == 0 {
			continue
		}
		used[name] = true
		switch where {
		case "path":
			v := vs[len(vs)-1]
			path = strings.ReplaceAll(path, "{"+name+"}", url.PathEscape(v))
			pathParams[name] = v
		case "query":
			for _, v := range vs {
				query.Add(name, v)
			}
		case "header":
			extra.Set(name, vs[len(vs)-1])
		}
	}
	for k := range in.Params {
		if !used[k] {
			return nil, nil, fmt.Errorf("parâmetro %q não existe nesta operação (veja 'gh openapi show')", k)
		}
	}
	for k, vs := range in.Header {
		extra[k] = vs
	}

	full := strings.TrimRight(base, "/") + path
	if len(query) > 0 {
		full += "?" + query.Encode()
	}
	req, err := http.NewRequest(op.Method, full, bytes.NewReader(in.Body))
	if err != nil {
		return nil, nil, err
	}
	if len(in.Body) > 0 {
		if mt == "" {
			mt = "application/json" // operação sem requestBody: como o call de antes
		}
		req.Header.Set("Content-Type", mt)
	}
	for k, vs := range extra {
		req.Header[k] = vs
	}

	if err := validate(doc, op, req, pathParams, in.Body); err != nil {
		return nil, nil, err
	}
	return req, in.Body, nil
}

// validate confere a requisição contra o schema numa cópia dela: a
// validação lê o corpo, e o envio usa os bytes originais.
func validate(doc *openapi3.T, op spec.Operation, req *http.Request, pathParams map[string]string, body []byte) error {
	clone := req.Clone(context.Background())
	clone.Body = io.NopCloser(bytes.NewReader(body))
	if len(body) == 0 {
		clone.Body = http.NoBody
	}
	input := &openapi3filter.RequestValidationInput{
		Request:    clone,
		PathParams: pathParams,
		Route: &routers.Route{
			Spec: doc, Path: op.Path, PathItem: doc.Paths.Value(op.Path),
			Method: op.Method, Operation: op.Op,
		},
		Options: &openapi3filter.Options{
			MultiError:          true,
			SkipSettingDefaults: true,
			AuthenticationFunc:  openapi3filter.NoopAuthenticationFunc,
		},
	}
	err := openapi3filter.ValidateRequest(context.Background(), input)
	if err == nil {
		return nil
	}
	return &ValidationError{Problems: problems(err)}
}

// problems achata os erros da biblioteca em (in, nome, regra).
func problems(err error) []Problem {
	if me, ok := err.(openapi3.MultiError); ok {
		var out []Problem
		for _, e := range me {
			out = append(out, problems(e)...)
		}
		return out
	}
	var re *openapi3filter.RequestError
	if !errors.As(err, &re) {
		return []Problem{{Reason: clean(err.Error())}}
	}
	if re.Parameter == nil {
		if re.Err == nil {
			return []Problem{{In: "body", Reason: clean(re.Reason)}}
		}
		out := schemaProblems(re.Err)
		for i := range out {
			out[i].In = "body"
		}
		return out
	}
	p := Problem{In: re.Parameter.In, Name: re.Parameter.Name}
	switch {
	case errors.Is(re.Err, openapi3filter.ErrInvalidRequired):
		p.Reason = "obrigatório e ausente"
	case re.Err == nil:
		p.Reason = clean(re.Reason)
	default:
		var reasons []string
		for _, sp := range schemaProblems(re.Err) {
			reasons = append(reasons, sp.Reason)
		}
		p.Reason = strings.Join(reasons, "; ")
	}
	if enum := spec.Enum(re.Parameter.Schema); len(enum) > 0 {
		p.Reason += fmt.Sprintf(" (valores permitidos: %s)", joinAny(enum))
	}
	return []Problem{p}
}

func joinAny(vs []any) string {
	s := make([]string, len(vs))
	for i, v := range vs {
		s[i] = fmt.Sprint(v)
	}
	return strings.Join(s, ", ")
}

// schemaProblems tira de um erro de schema o campo (Name) e a regra de cada
// problema. O validador 2020-12 guarda os problemas num MultiError dentro
// da origem; o antigo, em SchemaError com o ponteiro.
func schemaProblems(err error) []Problem {
	if me, ok := err.(openapi3.MultiError); ok {
		var out []Problem
		for _, e := range me {
			out = append(out, schemaProblems(e)...)
		}
		return out
	}
	if se, ok := err.(*openapi3.SchemaError); ok {
		var inner openapi3.MultiError
		if se.Origin != nil && errors.As(se.Origin, &inner) {
			return schemaProblems(inner)
		}
		name := strings.Join(se.JSONPointer(), "/")
		reason := se.Reason
		if name == "" {
			name = fieldFrom(reason)
		}
		return []Problem{{Name: name, Reason: clean(reason)}}
	}
	msg := err.Error()
	return []Problem{{Name: fieldFrom(msg), Reason: clean(msg)}}
}

var (
	atRe      = regexp.MustCompile(`at '/([^']*)'`)
	missingRe = regexp.MustCompile(`missing propert(?:y|ies) '([^']*)'`)
	prefixRe  = regexp.MustCompile(`^(?:[Ee]rror at "[^"]*":\s*)?(?:at '[^']*':\s*)?`)
)

// fieldFrom acha o campo no texto do validador 2020-12 ("at '/x'" ou
// "missing property 'x'").
func fieldFrom(msg string) string {
	if m := atRe.FindStringSubmatch(msg); m != nil && m[1] != "" {
		return m[1]
	}
	if m := missingRe.FindStringSubmatch(msg); m != nil {
		return m[1]
	}
	return ""
}

var schemaURLRe = regexp.MustCompile(`jsonschema validation failed with '[^']*'\s*-?\s*`)

// clean tira do texto o dump de Schema:/Value: e a URL fictícia do
// validador 2020-12.
func clean(msg string) string {
	var keep []string
	for _, l := range strings.Split(msg, "\n") {
		t := strings.TrimSpace(l)
		if t == "" || strings.HasPrefix(t, "Schema:") || strings.HasPrefix(t, "Value:") {
			break
		}
		keep = append(keep, t)
	}
	s := strings.Join(keep, " ")
	s = schemaURLRe.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "https://example.com/schema.json#", "")
	return prefixRe.ReplaceAllString(strings.TrimSpace(s), "")
}

// Send envia a requisição de Prepare com a regra de token do gh e devolve a
// resposta inteira.
func Send(req *http.Request, body []byte) (status string, code int, resp []byte, err error) {
	req.Body = io.NopCloser(bytes.NewReader(body))
	c, err := client(req.URL)
	if err != nil {
		return "", 0, nil, err
	}
	r, err := c.Do(req)
	if err != nil {
		return "", 0, nil, err
	}
	defer r.Body.Close()
	data, err := io.ReadAll(r.Body)
	if err != nil {
		return "", 0, nil, err
	}
	return r.Status, r.StatusCode, data, nil
}
