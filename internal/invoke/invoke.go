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
	"strconv"
	"strings"

	"github.com/IanOliv/gh-openapi/internal/credential"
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
	// Auth é a credencial da API registrada, preenchida pelo código da CLI
	// (e do servidor MCP), nunca por parâmetro de tool. Nil: sem credencial
	// própria, vale a regra do token do gh.
	Auth *credential.Credential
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

// OptionalNonJSON diz se a operação é GET ou DELETE com corpo não JSON
// opcional: sem corpo informado ela vai sem corpo; com corpo, é recusada.
func OptionalNonJSON(op spec.Operation) bool {
	rb := op.Op.RequestBody
	return rb != nil && rb.Value != nil && !rb.Value.Required &&
		(op.Method == http.MethodGet || op.Method == http.MethodDelete)
}

// Prepare monta a requisição e a valida contra o schema, sem rede. Devolve a
// requisição e os bytes originais do corpo, que são os enviados.
func Prepare(doc *openapi3.T, op spec.Operation, base string, in Input) (*http.Request, []byte, error) {
	mt := ""
	if rb := op.Op.RequestBody; rb != nil && rb.Value != nil && len(rb.Value.Content) > 0 {
		var all []string
		// Corpo só não JSON: recusado (SPEC-002-32), salvo GET e DELETE em
		// que ele é opcional e nada foi informado; esses vão sem corpo.
		if mt, all = spec.JSONMediaType(rb.Value.Content); mt == "" {
			if len(in.Body) > 0 || !OptionalNonJSON(op) {
				return nil, nil, &UnsupportedBodyError{MediaTypes: all}
			}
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
			if strings.Contains(spec.TypeName(p.Value.Schema), "array") {
				extra.Set(name, strings.Join(vs, ",")) // style simple
			} else {
				extra.Set(name, vs[len(vs)-1])
			}
		}
	}
	if err := dotSegments(op.Path, path); err != nil {
		return nil, nil, err
	}
	for k := range in.Params {
		if !used[k] {
			return nil, nil, fmt.Errorf("parâmetro %q não existe nesta operação (veja 'gh openapi show')", k)
		}
	}
	for k, vs := range in.Header {
		extra[http.CanonicalHeaderKey(k)] = vs // o validador busca pela forma canônica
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
	req = attach(doc, op, req, in)

	// Header da spec enviado por -H também é informado: ele vai na
	// requisição, então é validado (nome comparado sem caixa).
	informed := map[string]bool{}
	for k := range used {
		informed[k] = true
	}
	for _, p := range op.Params {
		if p.Value == nil || p.Value.In != "header" {
			continue
		}
		for k := range in.Header {
			if strings.EqualFold(k, p.Value.Name) {
				informed[p.Value.Name] = true
			}
		}
	}
	if err := validate(doc, op, req, pathParams, in.Body, informed); err != nil {
		return nil, nil, err
	}
	return req, in.Body, nil
}

// validate confere a requisição contra o schema numa cópia dela: a
// validação lê o corpo, e o envio usa os bytes originais.
func validate(doc *openapi3.T, op spec.Operation, req *http.Request, pathParams map[string]string, body []byte, informed map[string]bool) error {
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
			RegexCompiler:       lenientRegex, // corpo
			// parâmetros: o filtro só repassa estas opções
			SchemaValidationOptions: []openapi3.SchemaValidationOption{openapi3.SetSchemaRegexCompiler(lenientRegex)},
		},
	}
	err := openapi3filter.ValidateRequest(context.Background(), input)
	if err == nil {
		return nil
	}
	var keep []Problem
	for _, p := range problems(err) {
		if !readOnlyMissing(op, p) && !optionalAbsent(op, p, informed) {
			keep = append(keep, p)
		}
	}
	if len(keep) == 0 {
		return nil
	}
	return &ValidationError{Problems: keep}
}

// optionalAbsent diz se o problema é de um parâmetro opcional que não foi
// informado. Ele não vai na requisição, então não pode bloqueá-la; o filtro
// ainda reclama de alguns (ex.: style deepObject em array, o expand do
// Stripe). Obrigatório ausente e os informados seguem validados.
func optionalAbsent(op spec.Operation, p Problem, informed map[string]bool) bool {
	if p.In == "body" || p.In == "" || informed[p.Name] {
		return false
	}
	for _, q := range op.Params {
		if q.Value != nil && q.Value.In == p.In && q.Value.Name == p.Name {
			return !q.Value.Required
		}
	}
	return false
}

// readOnlyMissing diz se o problema é um campo readOnly obrigatório ausente
// no corpo. Na requisição ele não é exigido: o validador 3.0 já o ignora; o
// 2020-12 (3.1) não, e este filtro iguala os dois.
func readOnlyMissing(op spec.Operation, p Problem) bool {
	if p.In != "body" || p.Name == "" || !strings.Contains(p.Reason, "missing propert") {
		return false
	}
	rb := op.Op.RequestBody
	if rb == nil || rb.Value == nil {
		return false
	}
	mt, _ := spec.JSONMediaType(rb.Value.Content)
	if mt == "" {
		return false
	}
	s := rb.Value.Content[mt].Schema
	for _, seg := range strings.Split(p.Name, "/") {
		if s == nil || s.Value == nil {
			return false
		}
		if prop, ok := s.Value.Properties[seg]; ok {
			s = prop
		} else if _, err := strconv.Atoi(seg); err == nil && s.Value.Items != nil {
			s = s.Value.Items
		} else {
			return false
		}
	}
	return s != nil && s.Value != nil && s.Value.ReadOnly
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
	case re.Parameter.In == "header" && !errors.Is(re.Err, openapi3filter.ErrInvalidRequired):
		p.Reason = headerReason(re)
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

// headerReason monta o motivo do erro de um header pela estrutura do erro e
// pelo schema, nunca pelo texto da biblioteca, que pode repetir o valor (um
// header pode levar credencial; SPEC-003-35).
func headerReason(re *openapi3filter.RequestError) string {
	typ := spec.TypeName(re.Parameter.Schema)
	var se *openapi3.SchemaError
	var pe *openapi3filter.ParseError
	switch {
	case errors.As(re.Err, &se) && se.SchemaField != "":
		rule := se.SchemaField
		if s := re.Parameter.Schema; s != nil && s.Value != nil {
			switch v := s.Value; rule {
			case "pattern":
				rule += " " + v.Pattern
			case "maxLength":
				if v.MaxLength != nil {
					rule += fmt.Sprintf(" %d", *v.MaxLength)
				}
			case "minLength":
				rule += fmt.Sprintf(" %d", v.MinLength)
			}
		}
		return fmt.Sprintf("não cumpre %s (tipo %s)", rule, typ)
	case errors.As(re.Err, &pe):
		if strings.HasPrefix(pe.Reason, "an invalid ") { // texto fixo da biblioteca, sem o valor
			return fmt.Sprintf("não é %s (%s)", typ, pe.Reason)
		}
		return "não é " + typ
	}
	return fmt.Sprintf("não confere com o schema (%s)", typ)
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
		if name == "" {
			return fromText(se.Reason)
		}
		return []Problem{{Name: name, Reason: clean(se.Reason)}}
	}
	return fromText(err.Error())
}

// fromText tira o campo do texto do validador 2020-12: "at '/x'", e cada
// propriedade de "missing properties 'a', 'b'" vira um problema.
func fromText(msg string) []Problem {
	reason := clean(msg)
	parent := ""
	if m := atRe.FindStringSubmatch(msg); m != nil {
		parent = m[1]
	}
	if m := missingRe.FindStringSubmatch(msg); m != nil {
		var out []Problem
		for _, q := range quotedRe.FindAllStringSubmatch(m[0], -1) {
			name := q[1]
			if parent != "" {
				name = parent + "/" + name
			}
			out = append(out, Problem{Name: name, Reason: "missing property '" + q[1] + "'"})
		}
		return out
	}
	return []Problem{{Name: parent, Reason: reason}}
}

var (
	atRe      = regexp.MustCompile(`at '/([^']*)'`)
	missingRe = regexp.MustCompile(`missing propert(?:y|ies) ('[^']*'(?:, '[^']*')*)`)
	quotedRe  = regexp.MustCompile(`'([^']*)'`)
	prefixRe  = regexp.MustCompile(`^(?:[Ee]rror at "[^"]*":\s*)?(?:at '[^']*':\s*)?`)
)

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

// Send envia a requisição de Prepare e devolve a resposta inteira. Com
// credencial própria da API o cliente nunca é o do gh; sem ela, vale a regra
// de token do gh.
func Send(req *http.Request, body []byte) (status string, code int, resp []byte, err error) {
	req.Body = io.NopCloser(bytes.NewReader(body))
	var c *http.Client
	if st := stateOf(req); st != nil && st.own {
		c = &http.Client{Transport: Transport}
		if st.attached {
			c.CheckRedirect = sameOrigin(st.origin, st.api)
		}
	} else if c, err = client(req.URL); err != nil {
		return "", 0, nil, err
	}
	r, err := c.Do(req)
	if err != nil {
		// O net/http põe no erro a URL do redirect como veio, com senha.
		var ue *url.Error
		if errors.As(err, &ue) {
			if u, perr := url.Parse(ue.URL); perr == nil {
				ue.URL = u.Redacted()
			}
		}
		return "", 0, nil, err
	}
	defer r.Body.Close()
	data, err := io.ReadAll(r.Body)
	if err != nil {
		return "", 0, nil, err
	}
	return r.Status, r.StatusCode, data, nil
}

// Warn recebe os avisos da validação (ex.: pattern não conferido). Nil em
// produção do pacote: quem chama decide onde mostrar.
var Warn func(msg string)

var uEscapeRe = regexp.MustCompile(`\\u([0-9A-Fa-f]{4})`)

type matchAll struct{}

func (matchAll) MatchString(string) bool { return true }

// shortcut: o pattern não conferido casa com tudo; sob not ou oneOf isso
// ainda pode recusar um valor válido. Rever se aparecer em API real.
//
// lenientRegex compila o pattern com o regexp do Go (RE2). Um pattern que o
// RE2 não aceita (ex.: lookahead) não pode recusar valor: fica sem
// conferência e gera aviso; o resto da validação continua.
func lenientRegex(expr string) (openapi3.RegexMatcher, error) {
	// \uXXXX vira \x{XXXX}, como a kin-openapi faz com o compilador padrão.
	re, err := regexp.Compile(uEscapeRe.ReplaceAllString(expr, `\x{$1}`))
	if err != nil {
		if Warn != nil {
			Warn(fmt.Sprintf("pattern %q não foi conferido: o regexp do Go não o aceita (%v)", expr, err))
		}
		return matchAll{}, nil
	}
	return re, nil
}

// dotSegments recusa segmento "." ou ".." no caminho montado que veio de um
// parâmetro: url.PathEscape não os escapa e eles viram outro caminho. O
// segmento é conferido já montado (ex.: "{a}{b}" com "." e "").
func dotSegments(template, built string) error {
	tsegs, bsegs := strings.Split(template, "/"), strings.Split(built, "/")
	if len(tsegs) != len(bsegs) {
		return nil // não acontece: PathEscape escapa "/"
	}
	for i, b := range bsegs {
		if (b == "." || b == "..") && strings.Contains(tsegs[i], "{") {
			name := tsegs[i][strings.Index(tsegs[i], "{")+1:]
			name, _, _ = strings.Cut(name, "}")
			return &ValidationError{Problems: []Problem{{In: "path", Name: name,
				Reason: fmt.Sprintf("o segmento de caminho %q não é aceito", b)}}}
		}
	}
	return nil
}
