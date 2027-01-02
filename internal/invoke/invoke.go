// Package invoke monta, valida e envia a requisição de uma operação. Não
// escreve em terminal nem lê flags: recebe valores e devolve valores e erros
// estruturados, para a CLI e (na fatia 4) o MCP.
package invoke

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/0xHackerSpace/gh-openapi/internal/files"
	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
)

// Input são os valores de uma chamada. Não há campo para pular a validação.
type Input struct {
	Params map[string][]string // nome original -> valores (array: repetidos)
	// ByPlace são os valores de um lugar exato (in + nome): flags do comando
	// gerado, -p qualificado e propriedades da tool (SPEC-026). Vence Params
	// no mesmo lugar; Params só vale para o parâmetro dono do nome.
	ByPlace map[spec.Place][]string
	Body    []byte      // JSON pronto, ou nil
	Header  http.Header // -H
	// Auth é a credencial da API registrada, preenchida pelo código da CLI
	// (e do servidor MCP), nunca por parâmetro de tool. Nil: sem credencial
	// própria, vale a regra do token do gh.
	Auth *credential.Credential
	// Set é o conjunto de credenciais da API registrada (SPEC-016), também
	// só do código da CLI e do servidor MCP; vence Auth, que fica como
	// atalho de uma credencial. Nil (e Auth nil): sem fonte própria.
	Set *credential.Set
	// Arquivos (SPEC-006): no multipart, Body é o objeto com os campos de
	// texto. Open diz de onde os arquivos podem ser lidos (nil: de lugar
	// nenhum); MaxUpload é o teto do total (0 = CLIMaxUpload) e LimitNote,
	// para a mensagem, como mudá-lo.
	Files     []File
	Open      files.Opener
	MaxUpload int64
	LimitNote string
	// NoSecrets recusa campo de senha no corpo urlencoded (SPEC-017-47):
	// a tool MCP nunca recebe senha. Só o código do servidor MCP o liga.
	NoSecrets bool
}

// Base escolhe o endereço base: server (--server, com spec.CheckServer; #68),
// senão o do registro, senão o primeiro servers da spec, com a regra de
// spec.Unusable (usuário e senha, query; #65). Precisa ser absoluto.
func Base(doc *openapi3.T, regBase, server string) (string, error) {
	if server != "" {
		if err := spec.CheckServer(server); err != nil {
			return "", err
		}
	}
	base := server
	if base == "" {
		base = regBase
	}
	if base == "" && len(doc.Servers) > 0 && doc.Servers[0] != nil {
		raw, u, err := spec.ServerURL(doc.Servers[0])
		if err == nil {
			if why := spec.Unusable(raw, u); why != "" {
				err = fmt.Errorf("spec servers: %s cannot be used (%s)", spec.Line(spec.Shown(doc.Servers[0].URL)), why)
			}
		}
		if err != nil {
			return "", fmt.Errorf("%w; provide --server", err)
		}
		base = raw
	}
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		return "", fmt.Errorf("the spec does not declare an absolute server; provide --server")
	}
	return base, nil
}

// Problem é uma regra do schema que um valor não cumpre.
type Problem struct {
	In     string // path, query, header ou body
	Name   string // parâmetro, ou campo do corpo ("" = o corpo inteiro)
	Reason string
}

// CookieError recusa parâmetro in: cookie informado: a extensão não o envia.
// A tool MCP mostra outro texto, sem -H (SPEC-020-14).
type CookieError struct{ Name string }

func (e *CookieError) Error() string {
	return fmt.Sprintf("parameter %q is a cookie and is not sent as a parameter; use -H \"Cookie: %s=...\"; nothing was sent", e.Name, e.Name)
}

// CookieHomonym diz se a operação tem, além do cookie name, um parâmetro de
// path, query ou header com o mesmo nome (SPEC-023). O valor informado por
// esse nome é do outro parâmetro; o cookie conta como não informado.
func CookieHomonym(op spec.Operation, name string) bool {
	cookie, other := false, false
	for _, p := range op.Params { // todos: não depende da ordem (SPEC-023-12)
		if p.Value == nil || p.Value.Name != name {
			continue
		}
		switch p.Value.In {
		case "cookie":
			cookie = true
		case "path", "query", "header":
			other = true
		}
	}
	return cookie && other
}

// AmbiguousError recusa valor informado pelo nome quando dois ou mais
// parâmetros de path, query ou header têm esse nome (SPEC-026-05).
type AmbiguousError struct {
	Name   string
	Places []spec.Place // em ordem: path, query, header
}

func (e *AmbiguousError) Error() string {
	var ins []string
	for _, p := range e.Places {
		ins = append(ins, p.In)
	}
	return fmt.Sprintf("parameter %q is ambiguous: this operation has more than one parameter with this name (%s); nothing was sent", e.Name, strings.Join(ins, ", "))
}

// safeKey é o trecho da chave informada que a mensagem pode citar: o nome
// até o primeiro espaço, e até o primeiro ":" que não é de <in>:<nome>
// (SPEC-026-12). O erro não repete o valor.
func safeKey(k string) string {
	if i := strings.IndexAny(k, " \t\r\n"); i >= 0 {
		k = k[:i]
	}
	switch in, _, ok := strings.Cut(k, ":"); {
	case !ok, in == "path", in == "query", in == "header", in == "cookie", in == "body":
	default:
		k = in
	}
	return k
}

// owner diz se o valor de Params pelo nome vai a p: quando p é o único
// destino real do nome, ou quando o nome não tem destino real (só cookie
// ou o header de credencial, como antes da SPEC-026).
func owner(d []spec.Place, p *openapi3.Parameter) bool {
	return len(d) == 0 || len(d) == 1 && d[0] == spec.Place{In: p.In, Name: p.Name}
}

// ValidationError lista o que não confere com o schema da operação.
type ValidationError struct {
	Problems []Problem
	// Warnings são os avisos da chamada recusada (ex.: pattern não
	// conferido), como Warnings(req) daria se ela seguisse.
	Warnings []string
}

func (e *ValidationError) Error() string {
	var b strings.Builder
	b.WriteString("the request does not match the spec")
	for _, p := range e.Problems {
		name := p.Name
		if name == "" {
			name = "body"
		}
		fmt.Fprintf(&b, "\n  - %s (%s): %s", name, p.In, p.Reason)
	}
	return b.String()
}

// UnsupportedBodyError recusa corpo que a operação só aceita em formato
// que a extensão não envia. Reason, quando há, é o motivo (urlencoded cujo
// schema não é objeto, SPEC-017-02).
type UnsupportedBodyError struct {
	MediaTypes []string
	Reason     string
}

func (e *UnsupportedBodyError) Error() string {
	if e.Reason != "" {
		return e.Reason + "; nothing was sent"
	}
	return fmt.Sprintf("the body of this operation is %s; only JSON is supported: nothing was sent", strings.Join(e.MediaTypes, ", "))
}

// fileWithoutMultipart recusa valor em campo de arquivo de operação
// formData do 2.0 que não aceita multipart: o arquivo nunca vai urlencoded
// (SPEC-021-17). null não conta; corpo que não é objeto fica para planForm.
func fileWithoutMultipart(op spec.Operation, body []byte) error {
	names := spec.FormDataFiles(op)
	if len(names) == 0 || len(body) == 0 {
		return nil
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(body, &obj) != nil {
		return nil
	}
	for _, n := range names {
		if v, ok := obj[n]; ok && string(bytes.TrimSpace(v)) != "null" {
			return fmt.Errorf("%s: the file field requires multipart/form-data, which this operation does not accept; nothing was sent", spec.Line(n))
		}
	}
	return nil
}

// OptionalNonJSON diz se a operação é GET ou DELETE com corpo não JSON
// opcional: sem corpo informado ela vai sem corpo; com corpo, é recusada.
func OptionalNonJSON(op spec.Operation) bool {
	rb := op.Op.RequestBody
	return rb != nil && rb.Value != nil && !rb.Value.Required &&
		(op.Method == http.MethodGet || op.Method == http.MethodDelete)
}

// Prepare monta a requisição e a valida contra o schema, sem rede. Devolve a
// requisição e os bytes originais do corpo, que são os enviados. base vem de
// Address: Prepare não olha o servers da operação nem o do caminho.
func Prepare(doc *openapi3.T, op spec.Operation, base string, in Input) (*http.Request, []byte, error) {
	mt := ""
	body := in.Body // o validado; no upload, os campos de texto com marcadores
	vop := op       // a operação da validação; no upload, uma cópia
	var up *plan
	var form *formPlan // corpo urlencoded (SPEC-017): validado como JSON, montado depois
	isForm := false
	if rb := op.Op.RequestBody; rb != nil && rb.Value != nil && len(rb.Value.Content) > 0 {
		f := spec.Format(rb.Value.Content)
		var err error
		switch {
		// Multipart quando há arquivo de campo ou não há JSON; com JSON e
		// multipart (NetBox), JSON sem arquivo (decisão 4).
		case f.Multipart != "" && (hasFieldFile(in.Files) || f.JSON == ""):
			if up, vop, body, err = planMultipart(op, f, in); err != nil {
				return nil, nil, err
			}
			mt = "application/json" // a validação dos campos de texto
		case f.JSON != "":
			mt = f.JSON
		case f.File != "":
			if up, vop, err = planFile(op, f, in); err != nil {
				return nil, nil, err
			}
			body = nil
		case f.Form != "": // depois do JSON e do arquivo inteiro (SPEC-017-38, D1)
			if ok, typ := spec.FormObject(rb.Value.Content[f.Form].Schema); !ok {
				if len(in.Body) > 0 || len(in.Files) > 0 || !OptionalNonJSON(op) { // como o formato não suportado
					return nil, nil, &UnsupportedBodyError{MediaTypes: f.All, Reason: spec.FormNotObject(f.Form, typ)}
				}
				break
			}
			if err := fileWithoutMultipart(op, in.Body); err != nil {
				return nil, nil, err
			}
			if form, vop, body, err = planForm(doc, op, f, in); err != nil {
				return nil, nil, err
			}
			mt, isForm = "application/json", true // a validação do objeto informado
		default:
			// Outro formato: recusado (SPEC-002-32, SPEC-006-04), salvo GET e
			// DELETE em que ele é opcional e nada foi informado; esses vão
			// sem corpo.
			if len(in.Body) > 0 || len(in.Files) > 0 || !OptionalNonJSON(op) {
				return nil, nil, &UnsupportedBodyError{MediaTypes: f.All}
			}
		}
	}
	if up == nil && len(in.Files) > 0 {
		return nil, nil, errors.New("this operation does not take a file; nothing was sent")
	}

	creds := credential.Headers(doc)
	if in.NoSecrets { // defesa em profundidade: a tool nunca informa o header da credencial (SPEC-026, decisão 10)
		for pl := range in.ByPlace {
			if pl.In == "header" && credential.HasFold(creds, pl.Name) {
				return nil, nil, fmt.Errorf("header %s: the credential header is not a tool input; nothing was sent", spec.Line(pl.Name))
			}
		}
	}
	names := make([]string, 0, len(in.Params))
	for k := range in.Params {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		if d := spec.Destinations(op, creds, k); len(d) >= 2 {
			return nil, nil, &AmbiguousError{Name: k, Places: d}
		}
	}

	path := op.Path
	var query []queryPart
	extra := http.Header{}
	pathParams := map[string]string{}
	used := map[place]bool{}   // informados
	known := map[string]bool{} // nomes que existem na operação
	declared := map[place]bool{}
	// Lista de Swagger 2.0 vai pelo collectionFormat; a validação vê os
	// itens juntados por vírgula (form/simple sem explode), a forma que o
	// validador conhece (SPEC-007-20). Lista e objeto de path da 3.x são
	// validados pelo valor tipado (SPEC-012-12), como objeto e lista sem
	// explode em query (SPEC-018).
	vfix := &fixes{query: url.Values{}, header: http.Header{}, typed: map[place]any{}, empty: map[string]bool{}}
	for _, p := range op.Params {
		name, where := p.Value.Name, p.Value.In
		pl := place{In: where, Name: name}
		known[name], declared[pl] = true, true
		vs, ok := in.ByPlace[pl]
		if !ok && owner(spec.Destinations(op, creds, name), p.Value) {
			vs, ok = in.Params[name]
		}
		if !ok || len(vs) == 0 {
			continue
		}
		if where == "cookie" && CookieHomonym(op, name) {
			continue // o valor é do homônimo; antes de used (SPEC-018-23)
		}
		used[pl] = true
		if AllowsEmpty(p.Value) && len(vs) == 1 && vs[0] == "" {
			// Informado vazio: nome=, sem interpretar nem validar (SPEC-019-10).
			query = append(query, queryPart{name, []Pair{{queryEscaper.Name(name), ""}}, nil})
			vfix.empty[name] = true
			continue
		}
		sep := spec.Separator(spec.Collection(p.Value))
		if sep != "" {
			// os itens que a API recebe: um valor já juntado (call -p
			// tags=a,b) conta como a lista
			vs = strings.Split(strings.Join(vs, sep), sep)
		}
		switch where {
		case "cookie":
			// Sem envio por parâmetro (limitação): recusar em vez de descartar calado.
			return nil, nil, &CookieError{Name: name}
		case "path":
			if sep == "" { // 3.x: style e explode (SPEC-012)
				pv, err := buildPath(p.Value, vs)
				if err != nil {
					return nil, nil, err
				}
				if pv.empty {
					delete(used, pl) // lista ou objeto vazios: não informado (SPEC-012-21)
					break
				}
				path = strings.ReplaceAll(path, "{"+name+"}", pv.seg)
				if pv.typed != nil {
					vfix.typed[place{In: where, Name: name}] = pv.typed
				} else {
					pathParams[name] = pv.check
				}
				break
			}
			v := vs[len(vs)-1]
			escaped := url.PathEscape(v)
			if sep != "" {
				items := make([]string, len(vs))
				for i, x := range vs {
					items[i] = url.PathEscape(x)
				}
				join := url.PathEscape(sep)
				if sep == "," {
					join = sep // vírgula é permitida no segmento: csv vai como a,b
				}
				v, escaped = strings.Join(vs, ","), strings.Join(items, join)
			}
			path = strings.ReplaceAll(path, "{"+name+"}", escaped)
			pathParams[name] = v
		case "query":
			qv, err := buildQuery(p.Value, vs, sep)
			if err != nil {
				return nil, nil, err
			}
			if qv.empty {
				delete(used, pl) // objeto vazio: não informado (SPEC-018-23)
				break
			}
			query = append(query, queryPart{name, qv.pairs, qv.keys})
			if sep != "" {
				vfix.query.Set(name, strings.Join(vs, ","))
			}
			if qv.typed != nil {
				vfix.typed[place{In: where, Name: name}] = qv.typed
			}
			if qv.check != nil {
				vfix.query[name] = qv.check // o ";" cru some em URL.Query()
			}
		case "header":
			switch {
			case sep != "":
				extra.Set(name, strings.Join(vs, sep))
				vfix.header.Set(name, strings.Join(vs, ","))
			case strings.Contains(spec.TypeName(p.Value.Schema), "array"):
				extra.Set(name, strings.Join(vs, ",")) // style simple
			default:
				extra.Set(name, vs[len(vs)-1])
			}
		}
	}
	if err := dotSegments(op.Path, path); err != nil {
		return nil, nil, err
	}
	if err := collisions(op, query); err != nil {
		return nil, nil, err
	}
	for k := range in.Params {
		if !known[k] {
			return nil, nil, fmt.Errorf("parameter %q does not exist in this operation (see 'gh openapi show')", safeKey(k))
		}
	}
	for pl := range in.ByPlace {
		if !declared[pl] {
			return nil, nil, fmt.Errorf("parameter %q does not exist in this operation (see 'gh openapi show')", pl.Name)
		}
	}
	for k, vs := range in.Header {
		extra[http.CanonicalHeaderKey(k)] = vs // o validador busca pela forma canônica
	}

	full := strings.TrimRight(base, "/") + path
	if len(query) > 0 {
		full += "?" + joinQuery(query)
	}
	req, err := http.NewRequest(op.Method, full, bytes.NewReader(body))
	if err != nil {
		var ue *url.Error
		switch {
		case !errors.As(err, &ue):
			return nil, nil, err
		case strings.Contains(full, "@"):
			return nil, nil, errors.New("the URL of the call is invalid; nothing was sent") // o detalhe pode repetir parte da senha
		}
		return nil, nil, fmt.Errorf("the URL of the call is invalid: %s; nothing was sent", spec.Line(ue.Error()))
	}
	// Caminho da spec sem "/" inicial (".x.com/y", "@x.com/y") emendaria no
	// host da base e mudaria o destino.
	if to, want := credential.Origin(req.URL), credential.OriginOf(base); to != want {
		return nil, nil, fmt.Errorf("call refused: the path %q in the spec leads to %s, outside the origin of the base URL (%s); nothing was sent", spec.Line(op.Path), spec.Line(to), spec.Line(want))
	}
	if len(body) > 0 {
		if mt == "" {
			mt = "application/json" // operação sem requestBody: como o call de antes
		}
		ct := mt
		if strings.Contains(ct, "*") {
			ct = "application/json" // */* ou application/* como JSON (SPEC-006-34)
		}
		req.Header.Set("Content-Type", ct)
	}
	for k, vs := range extra {
		req.Header[k] = vs
	}
	if req, err = attach(doc, op, req, in); err != nil {
		return nil, nil, err
	}

	// Header da spec enviado por -H também é informado: ele vai na
	// requisição, então é validado (nome comparado sem caixa). Só o header:
	// path e query de mesmo nome seguem não informados (SPEC-026-08).
	informed := map[place]bool{}
	for k := range used {
		informed[k] = true
	}
	var schemas []*openapi3.SchemaRef
	for _, p := range op.Params {
		if p.Value == nil {
			continue
		}
		if p.Value.In == "header" {
			for k := range in.Header {
				if strings.EqualFold(k, p.Value.Name) {
					informed[place{In: "header", Name: p.Value.Name}] = true
				}
			}
		}
		if informed[place{In: p.Value.In, Name: p.Value.Name}] && p.Value.In != "cookie" { // cookie não vai por parâmetro (SPEC-023)
			schemas = append(schemas, p.Value.Schema)
			if p.Value.In == "header" { // o valor também é conferido contra o do mesmo nível (SPEC-029-17)
				for _, f := range op.Folded {
					if f.Value != nil && strings.EqualFold(f.Value.Name, p.Value.Name) {
						schemas = append(schemas, f.Value.Schema)
					}
				}
			}
		}
	}
	var jsonBody *openapi3.SchemaRef // o schema do corpo JSON; nil no upload
	if len(body) > 0 && mt != "" {
		if rb := vop.Op.RequestBody; rb != nil && rb.Value != nil {
			if c := rb.Value.Content[mt]; c != nil {
				schemas = append(schemas, c.Schema)
				if up == nil {
					jsonBody = c.Schema
				}
			}
		}
	}
	st := stateOf(req)
	st.warnings = append(st.warnings, patternWarnings(schemas)...)
	if jsonBody != nil {
		st.warnings = append(st.warnings, discriminatorWarnings(jsonBody, components(doc))...)
	}
	if err := validate(doc, vop, req, pathParams, body, informed, vfix, jsonBody); err != nil {
		var ve *ValidationError
		if errors.As(err, &ve) {
			ve.Warnings = append([]string(nil), st.warnings...)
			if form != nil {
				form.sanitize(ve)
			}
		}
		return nil, nil, err
	}
	// Depois da validação: chamada recusada não leva o aviso (SPEC-014-15).
	if op.Op.Deprecated {
		st.warnings = append(st.warnings, "deprecated operation: "+op.Method+" "+op.Path)
	}
	if form != nil {
		data, err := form.apply(req, st)
		if err != nil {
			return nil, nil, err // erro de forma, sem valor (montado por nome)
		}
		return req, data, nil
	}
	if up == nil {
		if isForm {
			return req, nil, nil // urlencoded sem campo informado: vai sem corpo
		}
		return req, in.Body, nil
	}
	// Arquivos só são abertos e lidos depois da validação dos campos.
	data, ctype, parts, err := up.build(in)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Content-Type", ctype)
	req.Body, req.ContentLength = io.NopCloser(bytes.NewReader(data)), int64(len(data))
	req.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(data)), nil }
	st.upload, st.format, st.parts = true, ctype, parts
	for _, p := range parts {
		st.withFile = st.withFile || p.File
	}
	if up.multipart {
		st.format = "multipart/form-data" // sem o separador
	}
	return req, data, nil
}

// Warnings devolve os avisos da chamada preparada por Prepare (pattern não
// conferido, credencial não enviada). São só desta chamada: nada fica de
// uma chamada para outra.
func Warnings(req *http.Request) []string {
	if st := stateOf(req); st != nil {
		return append([]string(nil), st.warnings...)
	}
	return nil
}

// fixes são os valores de query e header que a cópia validada leva no
// lugar dos enviados (listas de Swagger 2.0 juntadas por vírgula; valores
// com allowReserved como o servidor os lê), os parâmetros validados pelo
// valor tipado e tirados da rota: lista ou objeto de path (SPEC-012-12),
// objeto e lista sem explode de query (SPEC-018), e os parâmetros de query
// informados vazios com allowEmptyValue, também fora da rota (SPEC-019).
type fixes struct {
	query  url.Values
	header http.Header
	typed  map[place]any
	empty  map[string]bool
}

// place é o lugar (in) e o nome de um parâmetro: path e query podem ter o
// mesmo nome.
type place = spec.Place

// validate confere a requisição contra o schema numa cópia dela: a
// validação lê o corpo, e o envio usa os bytes originais. jsonBody é o
// schema do corpo JSON (nil no upload): com ele, o erro de união
// discriminada é reescrito depois da decisão (SPEC-015).
func validate(doc *openapi3.T, op spec.Operation, req *http.Request, pathParams map[string]string, body []byte, informed map[place]bool, fix *fixes, jsonBody *openapi3.SchemaRef) error {
	clone := req.Clone(context.Background())
	clone.Body = io.NopCloser(bytes.NewReader(body))
	if len(body) == 0 {
		clone.Body = http.NoBody
	}
	if fix != nil {
		if len(fix.query) > 0 {
			q := clone.URL.Query()
			for k, vs := range fix.query {
				q[k] = vs
			}
			clone.URL.RawQuery = q.Encode()
		}
		for k, vs := range fix.header {
			clone.Header[k] = vs
		}
	}
	var typed map[place]any
	var empty map[string]bool
	if fix != nil {
		typed, empty = fix.typed, fix.empty
	}
	var extra []Problem
	for _, p := range op.Params {
		if p.Value == nil {
			continue
		}
		v, ok := typed[place{In: p.Value.In, Name: p.Value.Name}]
		if !ok && typedQuery(p.Value) && p.Value.Required && !informed[place{In: p.Value.In, Name: p.Value.Name}] {
			// Fora da rota: o obrigatório ausente é conferido aqui (SPEC-018-19).
			extra = append(extra, Problem{In: "query", Name: p.Value.Name, Reason: "required and missing"})
		}
		if !ok || p.Value.Schema == nil || p.Value.Schema.Value == nil {
			continue
		}
		// As opções de openapi3filter.ValidateParameter.
		opts := []openapi3.SchemaValidationOption{openapi3.MultiErrors(), openapi3.SetSchemaRegexCompiler(lenientRegex)}
		if doc.IsOpenAPI31OrLater() {
			opts = append(opts, openapi3.EnableJSONSchema2020())
		}
		if err := p.Value.Schema.Value.VisitJSON(v, opts...); err != nil {
			// O motivo diz o item (contado de 1) ou a propriedade.
			var reasons []string
			for _, sp := range schemaProblems(err, nil) {
				where, _, _ := strings.Cut(sp.Name, "/")
				switch n, aerr := strconv.Atoi(where); {
				case where == "":
				case aerr == nil && Shape(p.Value.Schema) == ShapeList:
					sp.Reason = fmt.Sprintf("item %d: %s", n+1, sp.Reason)
				default: // o caminho inteiro: propriedade aninhada de deepObject (SPEC-018-15)
					sp.Reason = fmt.Sprintf("property %s: %s", spec.Line(sp.Name), sp.Reason)
				}
				reasons = append(reasons, sp.Reason)
			}
			extra = append(extra, Problem{In: p.Value.In, Name: p.Value.Name, Reason: strings.Join(reasons, "; ")})
		}
	}
	input := &openapi3filter.RequestValidationInput{
		Request:    clone,
		PathParams: pathParams,
		Route:      route(doc, op, informed, typed, empty),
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
	if err == nil && len(extra) == 0 {
		return nil
	}
	keep := extra
	if err != nil {
		keep = append(keep, filtered(op, canonical(op, problems(err, nil)), informed)...)
	}
	if len(keep) == 0 {
		return nil
	}
	// Só a mensagem: a decisão acima é a da biblioteca (SPEC-015-05).
	if jsonBody != nil && err != nil {
		if ex := newExplainer(doc, op, jsonBody, body); ex != nil {
			if re := filtered(op, canonical(op, problems(err, ex)), informed); len(re) > 0 {
				keep = append(append([]Problem(nil), extra...), re...)
			}
		}
	}
	return &ValidationError{Problems: keep}
}

// canonical dá ao problema de header o nome do parâmetro de Params que casa
// sem caixa: o do mesmo nível que ficou de fora (Folded) sai com o nome do
// que ficou, com o Required juntado (SPEC-029-17).
func canonical(op spec.Operation, ps []Problem) []Problem {
	for i, p := range ps {
		if p.In != "header" {
			continue
		}
		for _, q := range op.Params {
			if q.Value != nil && q.Value.In == "header" && strings.EqualFold(q.Value.Name, p.Name) {
				ps[i].Name = q.Value.Name
				break
			}
		}
	}
	return ps
}

// filtered tira os problemas que não bloqueiam a chamada.
func filtered(op spec.Operation, ps []Problem, informed map[place]bool) []Problem {
	var out []Problem
	for _, p := range ps {
		if !readOnlyMissing(op, p) && !optionalAbsent(op, p, informed) {
			out = append(out, p)
		}
	}
	return out
}

// route é a rota da validação. shortcut: parâmetro de query informado com
// tipo ["array", "null"] (ex.: tagIds do Immich) vai numa cópia sem o
// "null", porque o decodificador de parâmetros da kin-openapi v0.153.0
// recusa o tipo com "null" ("schema has non primitive type null"); em query
// não há como mandar null. Rever ao atualizar a kin-openapi (SPEC-004-31).
// Os parâmetros de path em typed (lista e objeto informados) saem da rota: a
// validação deles é feita à parte, e o filtro os daria como ausentes. Em
// query, saem todo objeto e toda lista sem explode, informados ou não
// (SPEC-018): a biblioteca não os sabe ler. Os de query informados vazios
// com allowEmptyValue também saem (o vazio não é conferido), e nos demais o
// campo é zerado: o valor não vazio é validado como sem ele, e fora de query
// form ele é ignorado (SPEC-019-10 a 12, 23 e 27; SPEC-018-39).
func route(doc *openapi3.T, op spec.Operation, informed map[place]bool, typed map[place]any, empty map[string]bool) *routers.Route {
	item, o := doc.Paths.Value(op.Path), jsonBinary(op.Op)
	// over: os da operação, que substituem os do path item (em header, sem
	// caixa, como em spec.Operations; SPEC-029-16).
	fix := func(ps, over openapi3.Parameters) (openapi3.Parameters, bool) {
		var out openapi3.Parameters
		changed := false
		for _, p := range ps {
			if spec.Replaces(over, p.Value) {
				changed = true
				continue
			}
			if v := p.Value; v != nil && v.In == "path" {
				if _, ok := typed[place{In: v.In, Name: v.Name}]; ok {
					changed = true
					continue
				}
			}
			if typedQuery(p.Value) || p.Value != nil && p.Value.In == "query" && empty[p.Value.Name] {
				changed = true
				continue
			}
			if v := p.Value; v != nil && v.AllowEmptyValue && v.Schema != nil { // com content, como antes da SPEC-019
				pv := *v
				pv.AllowEmptyValue = false
				p = &openapi3.ParameterRef{Value: &pv}
				changed = true
			}
			if v := p.Value; v != nil && v.In == "query" && informed[place{In: v.In, Name: v.Name}] && v.Schema != nil && v.Schema.Value != nil &&
				v.Schema.Value.Type.Includes("array") && v.Schema.Value.Type.Includes("null") {
				var types openapi3.Types
				for _, t := range v.Schema.Value.Type.Slice() {
					if t != "null" {
						types = append(types, t)
					}
				}
				sv, pv := *v.Schema.Value, *v
				sv.Type = &types
				pv.Schema = &openapi3.SchemaRef{Value: &sv}
				p = &openapi3.ParameterRef{Value: &pv}
				changed = true
			}
			out = append(out, p)
		}
		return out, changed
	}
	if ps, ok := fix(o.Parameters, nil); ok {
		c := *o
		c.Parameters = ps
		o = &c
	}
	if item != nil {
		if ps, ok := fix(item.Parameters, op.Op.Parameters); ok {
			c := *item
			c.Parameters = ps
			item = &c
		}
	}
	return &routers.Route{Spec: doc, Path: op.Path, PathItem: item, Method: op.Method, Operation: o}
}

// querySep é o separador de uma lista em query da 3.x que vai num valor só:
// form sem explode (vírgula), spaceDelimited e pipeDelimited sem explode (o
// padrão deles). "" = um valor por item (form com explode, o padrão).
func querySep(p *openapi3.Parameter) string {
	if !strings.Contains(spec.TypeName(p.Schema), "array") { // também a lista declarada por composição
		return ""
	}
	sm, err := p.SerializationMethod()
	if err != nil || sm.Explode {
		return ""
	}
	return map[string]string{openapi3.SerializationForm: ",", openapi3.SerializationSpaceDelimited: " ", openapi3.SerializationPipeDelimited: "|"}[sm.Style]
}

// optionalAbsent diz se o problema é de um parâmetro opcional que não foi
// informado. Ele não vai na requisição, então não pode bloqueá-la; o filtro
// ainda reclama de alguns (ex.: style deepObject em array, o expand do
// Stripe). Obrigatório ausente e os informados seguem validados.
func optionalAbsent(op spec.Operation, p Problem, informed map[place]bool) bool {
	if p.In == "body" || p.In == "" || informed[place{In: p.In, Name: p.Name}] && p.In != "cookie" { // o cookie com homônimo não foi informado (SPEC-023)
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
	mt := spec.Format(rb.Value.Content).JSON
	if mt == "" {
		return false
	}
	s := rb.Value.Content[mt].Schema
	for _, seg := range strings.Split(p.Name, "/") {
		if s == nil || s.Value == nil {
			return false
		}
		if prop := property(s, seg, map[*openapi3.Schema]bool{}); prop != nil {
			s = prop
		} else if _, err := strconv.Atoi(seg); err == nil && s.Value.Items != nil {
			s = s.Value.Items
		} else {
			return false
		}
	}
	return s != nil && s.Value != nil && s.Value.ReadOnly
}

// property acha a propriedade name no schema ou, descendo, nos subschemas
// de allOf, anyOf e oneOf (SPEC-004-32); seen guarda contra ciclo.
func property(s *openapi3.SchemaRef, name string, seen map[*openapi3.Schema]bool) *openapi3.SchemaRef {
	if s == nil || s.Value == nil || seen[s.Value] {
		return nil
	}
	seen[s.Value] = true
	if prop, ok := s.Value.Properties[name]; ok {
		return prop
	}
	for _, subs := range []openapi3.SchemaRefs{s.Value.AllOf, s.Value.AnyOf, s.Value.OneOf} {
		for _, sub := range subs {
			if prop := property(sub, name, seen); prop != nil {
				return prop
			}
		}
	}
	return nil
}

// problems achata os erros da biblioteca em (in, nome, regra); ex, se não
// for nil, explica as uniões discriminadas do corpo.
func problems(err error, ex *explainer) []Problem {
	if me, ok := err.(openapi3.MultiError); ok {
		var out []Problem
		for _, e := range me {
			out = append(out, problems(e, ex)...)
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
		out := schemaProblems(re.Err, ex)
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
		p.Reason = "required and missing"
	case errors.Is(re.Err, openapi3filter.ErrInvalidEmptyValue) && sentNonEmpty(re):
		// A kin-openapi dá "empty value" quando nenhuma opção de anyOf/oneOf
		// decodifica o valor (ex.: abc em inteiro|booleano).
		p.Reason = fmt.Sprintf("does not match the schema (%s)", spec.TypeName(re.Parameter.Schema))
	case re.Err == nil:
		p.Reason = clean(re.Reason)
	default:
		var reasons []string
		for _, sp := range schemaProblems(re.Err, nil) {
			reasons = append(reasons, sp.Reason)
		}
		p.Reason = strings.Join(reasons, "; ")
	}
	if enum := spec.Enum(re.Parameter.Schema); len(enum) > 0 {
		p.Reason += fmt.Sprintf(" (allowed values: %s)", joinAny(enum))
	}
	return []Problem{p}
}

// sentNonEmpty diz se o parâmetro de query do erro, de schema com anyOf ou
// oneOf, foi enviado com algum valor não vazio.
func sentNonEmpty(re *openapi3filter.RequestError) bool {
	s := re.Parameter.Schema
	if re.Parameter.In != "query" || s == nil || s.Value == nil || len(s.Value.AnyOf)+len(s.Value.OneOf) == 0 ||
		re.Input == nil || re.Input.Request == nil {
		return false
	}
	for _, v := range re.Input.Request.URL.Query()[re.Parameter.Name] {
		if v != "" {
			return true
		}
	}
	return false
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
		return fmt.Sprintf("does not satisfy %s (type %s)", rule, typ)
	case errors.As(re.Err, &pe):
		if strings.HasPrefix(pe.Reason, "an invalid ") { // texto fixo da biblioteca, sem o valor
			return fmt.Sprintf("is not of type %s (%s)", typ, pe.Reason)
		}
		return "is not of type " + typ
	}
	return fmt.Sprintf("does not match the schema (%s)", typ)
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
// da origem; o antigo, em SchemaError com o ponteiro. Com ex, a subárvore
// de uma união discriminada vira a explicação dela (SPEC-015) e os nomes
// ganham o prefixo do valor validado.
func schemaProblems(err error, ex *explainer) []Problem {
	if me, ok := err.(openapi3.MultiError); ok {
		var out []Problem
		for _, e := range me {
			out = append(out, schemaProblems(e, ex)...)
		}
		return out
	}
	if se, ok := err.(*openapi3.SchemaError); ok {
		if out, ok := ex.explain(se); ok {
			return out
		}
		var inner openapi3.MultiError
		if se.Origin != nil && errors.As(se.Origin, &inner) {
			return schemaProblems(inner, ex)
		}
		name := strings.Join(se.JSONPointer(), "/")
		if name == "" {
			return ex.atAll(fromText(se.Reason))
		}
		return []Problem{{Name: ex.at(name), Reason: clean(se.Reason)}}
	}
	return ex.atAll(fromText(err.Error()))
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

// Timeout é o tempo máximo de cada requisição à API e MaxBody o teto de
// bytes lidos de cada resposta (SPEC-005-28, 31); trocáveis em teste.
var (
	Timeout       = 30 * time.Second
	MaxBody int64 = 10 << 20
)

// TooLargeError é a resposta que passou de MaxBody: a leitura parou ali.
type TooLargeError struct {
	Status string
	Limit  int64
}

func (e *TooLargeError) Error() string {
	return fmt.Sprintf("the response exceeded the limit of %s and the extension stopped reading it. The request was sent (HTTP %s)", Size(e.Limit), e.Status)
}

// Size escreve um tamanho em bytes como KiB ou MiB quando exato.
func Size(n int64) string {
	switch {
	case n >= 1<<20 && n%(1<<20) == 0:
		return fmt.Sprintf("%d MiB", n>>20)
	case n >= 1<<10 && n%(1<<10) == 0:
		return fmt.Sprintf("%d KiB", n>>10)
	}
	return fmt.Sprintf("%d bytes", n)
}

// Seconds escreve um prazo como "30 s" quando é em segundos inteiros.
func Seconds(d time.Duration) string {
	if d%time.Second == 0 {
		return fmt.Sprintf("%d s", d/time.Second)
	}
	return d.String()
}

// WithContext troca o contexto da requisição de Prepare mantendo o estado
// da chamada (credencial, origem presa, avisos); req.WithContext o perderia.
func WithContext(req *http.Request, ctx context.Context) *http.Request {
	if st := stateOf(req); st != nil {
		ctx = context.WithValue(ctx, stateKey{}, st)
	}
	return req.WithContext(ctx)
}

// Send envia a requisição de Prepare e devolve a resposta inteira. Com
// credencial própria da API o cliente nunca é o do gh; sem ela, vale a regra
// de token do gh. Cada envio tem prazo (Timeout), teto de leitura (MaxBody)
// e segue o contexto da requisição; nada é retentado.
func Send(req *http.Request, body []byte) (status string, code int, resp []byte, err error) {
	r, data, err := send(req, body)
	if err != nil {
		return "", 0, nil, err
	}
	return r.Status, r.StatusCode, data, nil
}

// send é Send com a resposta (status e headers; o corpo já lido em data).
func send(req *http.Request, body []byte) (*http.Response, []byte, error) {
	parent := req.Context()
	st := stateOf(req)
	upload := st != nil && st.withFile // multipart só com texto segue a regra comum
	var ctx context.Context
	var timer *uploadTimer
	if upload {
		// Com arquivo, regra de tempo própria (SPEC-006-24): sem progresso,
		// resposta e teto total cancelam com a causa.
		cctx, cancelCause := context.WithCancelCause(parent)
		defer cancelCause(nil)
		total := &uploadTimeoutError{fmt.Sprintf("the upload exceeded the limit of %s; nothing was resent; the request may have reached the API", Minutes(UploadTotal))}
		tctx, cancel := context.WithTimeoutCause(cctx, UploadTotal, total)
		defer cancel()
		ctx, timer = tctx, newUploadTimer(cancelCause)
		defer timer.stop()
	} else {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(parent, Timeout)
		defer cancel()
	}
	orig := req
	req = req.WithContext(ctx)      // ctx deriva do da requisição: o estado segue
	req.Header = req.Header.Clone() // o go-gh grava o token e os headers dele aqui
	req.Body = io.NopCloser(bytes.NewReader(body))
	if upload {
		req.Body, req.ContentLength = &progressReader{r: bytes.NewReader(body), u: timer}, int64(len(body))
		// GetBody definido: o net/http consulta CheckRedirect também em 307/308.
		req.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(body)), nil }
	}
	var c *http.Client
	if st != nil && st.own {
		c = &http.Client{Transport: Transport}
		if st.attached {
			c.CheckRedirect = sameOrigin(st.origin, st.api)
		}
	} else {
		var err error
		if c, err = client(req); err != nil {
			return nil, nil, err
		}
	}
	if st == nil || !st.attached {
		c.CheckRedirect = crossOrigin(c.CheckRedirect)
	}
	if upload {
		// Os dois clientes são novos por chamada: trocar a regra não vaza.
		c.CheckRedirect = noRedirect(orig) // decisão 7
	}
	r, err := c.Do(req)
	if timer != nil {
		timer.done()
	}
	if err != nil {
		var re *RedirectError
		if errors.As(err, &re) {
			return nil, nil, re
		}
		if e := ctxError(parent, ctx, req.Method); e != nil {
			return nil, nil, e
		}
		return nil, nil, spec.RedactURL(err)
	}
	defer r.Body.Close()
	data, err := io.ReadAll(io.LimitReader(r.Body, MaxBody+1))
	if err != nil {
		if e := ctxError(parent, ctx, req.Method); e != nil {
			return nil, nil, e
		}
		return nil, nil, err
	}
	if int64(len(data)) > MaxBody {
		return nil, nil, &TooLargeError{Status: r.Status, Limit: MaxBody}
	}
	return r, data, nil
}

// ErrCanceled é o erro de uma chamada cancelada por quem chama.
var ErrCanceled = errors.New("call canceled; nothing was resent")

// ctxError diz se o erro veio do prazo de send (não do de quem chama) ou do
// cancelamento de quem chama; nil quando não foi nenhum dos dois.
func ctxError(parent, ctx context.Context, method string) error {
	var ue *uploadTimeoutError
	switch {
	case parent.Err() != nil:
		return ErrCanceled
	case errors.As(context.Cause(ctx), &ue):
		return ue
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		msg := fmt.Sprintf("the API did not respond within %s (per-request limit); nothing was resent", Seconds(Timeout))
		if method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions {
			msg += "; the request may have reached the API"
		}
		return errors.New(msg)
	}
	return nil
}

var uEscapeRe = regexp.MustCompile(`\\u([0-9A-Fa-f]{4})`)

type matchAll struct{}

func (matchAll) MatchString(string) bool { return true }

// compiled guarda, por texto do pattern, o resultado de regexpCompile (só
// cache: o aviso é decidido a cada chamada por patternWarnings).
var compiled sync.Map

type compileResult struct {
	re  *regexp.Regexp
	err error
}

// regexpCompile compila o pattern com o regexp do Go (RE2); \uXXXX vira
// \x{XXXX}, como a kin-openapi faz com o compilador padrão.
func regexpCompile(expr string) (*regexp.Regexp, error) {
	if r, ok := compiled.Load(expr); ok {
		c := r.(compileResult)
		return c.re, c.err
	}
	re, err := regexp.Compile(uEscapeRe.ReplaceAllString(expr, `\x{$1}`))
	compiled.Store(expr, compileResult{re, err})
	return re, err
}

// shortcut: o pattern não conferido casa com tudo; sob not ou oneOf isso
// ainda pode recusar um valor válido. Rever se aparecer em API real.
//
// lenientRegex é o compilador da validação. Um pattern que o RE2 não aceita
// (ex.: lookahead) não pode recusar valor: fica sem conferência, e o aviso
// sai de patternWarnings; o resto da validação continua.
func lenientRegex(expr string) (openapi3.RegexMatcher, error) {
	re, err := regexpCompile(expr)
	if err != nil {
		return matchAll{}, nil
	}
	return re, nil
}

// patternWarnings percorre os schemas que a chamada usa (com composição,
// items, properties e guarda de ciclo) e avisa cada pattern que o RE2 não
// aceita. Não depende do cache de patterns da kin-openapi: o aviso sai em
// toda chamada que usa o pattern (SPEC-004-27).
func patternWarnings(schemas []*openapi3.SchemaRef) []string {
	var w warnings
	walkSchemas(schemas, func(v *openapi3.Schema) []*openapi3.SchemaRef {
		if v.Pattern != "" {
			if _, err := regexpCompile(v.Pattern); err != nil {
				w.add(fmt.Sprintf("pattern %q was not checked: Go regexp does not accept it (%v)", v.Pattern, err))
			}
		}
		var next []*openapi3.SchemaRef
		next = append(next, v.AllOf...)
		next = append(next, v.AnyOf...)
		next = append(next, v.OneOf...)
		next = append(next, v.Not, v.Items, v.AdditionalProperties.Schema)
		return append(next, sortedProps(v)...)
	})
	return w.out
}

// warnings junta avisos sem repetição, na ordem em que aparecem.
type warnings struct {
	said map[string]bool
	out  []string
}

func (w *warnings) add(msg string) {
	if w.said == nil {
		w.said = map[string]bool{}
	}
	if !w.said[msg] {
		w.said[msg] = true
		w.out = append(w.out, msg)
	}
}

// walkSchemas visita cada schema uma vez (guarda de ciclo), em
// profundidade; visit devolve os subschemas a descer.
func walkSchemas(roots []*openapi3.SchemaRef, visit func(*openapi3.Schema) []*openapi3.SchemaRef) {
	seen := map[*openapi3.Schema]bool{}
	var walk func(*openapi3.SchemaRef)
	walk = func(s *openapi3.SchemaRef) {
		if s == nil || s.Value == nil || seen[s.Value] {
			return
		}
		seen[s.Value] = true
		for _, sub := range visit(s.Value) {
			walk(sub)
		}
	}
	for _, s := range roots {
		walk(s)
	}
}

// sortedProps são as propriedades do schema, por nome.
func sortedProps(v *openapi3.Schema) []*openapi3.SchemaRef {
	names := make([]string, 0, len(v.Properties))
	for n := range v.Properties {
		names = append(names, n)
	}
	sort.Strings(names)
	out := make([]*openapi3.SchemaRef, len(names))
	for i, n := range names {
		out[i] = v.Properties[n]
	}
	return out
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
				Reason: fmt.Sprintf("the path segment %q is not accepted", b)}}}
		}
	}
	return nil
}
