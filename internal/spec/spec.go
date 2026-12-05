// Package spec carrega uma especificação OpenAPI e localiza suas operações.
package spec

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
)

// Operation é uma operação da spec já com método e caminho resolvidos.
type Operation struct {
	ID     string // operationId, ou "METHOD /path" quando ausente
	Method string
	Path   string
	Op     *openapi3.Operation
	Params openapi3.Parameters // parâmetros do path item + da operação
}

// Load lê a spec de um arquivo local ou de uma URL http(s), com a política
// de referências externas de Read.
func Load(ref string) (*openapi3.T, error) {
	doc, _, err := Read(ref)
	return doc, err
}

// Read lê a spec como Load e devolve também o instantâneo a guardar: os
// bytes originais quando nenhuma referência externa foi lida, ou a spec com
// as referências internalizadas, em JSON, quando houve.
//
// Referências externas só são seguidas dentro da origem: numa spec remota,
// URLs com o mesmo esquema, host e porta; numa local, arquivos sob a pasta
// da spec. A leitura remota não envia header de autenticação.
func Read(ref string) (*openapi3.T, []byte, error) {
	loader := openapi3.NewLoader()
	var (
		root    *url.URL
		origin  string
		allowed func(*url.URL) bool
		reads   int
		raw     []byte
	)
	if u, err := url.Parse(ref); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
		root, origin = u, u.Scheme+"://"+u.Host
		allowed = func(l *url.URL) bool { return sameOrigin(l, u) }
	} else {
		dir, err := filepath.Abs(filepath.Dir(ref))
		if err != nil {
			return nil, nil, err
		}
		root, origin = &url.URL{Path: filepath.ToSlash(ref)}, dir
		allowed = func(l *url.URL) bool {
			return l.Host == "" && (l.Scheme == "" || l.Scheme == "file") && under(dir, l.Path)
		}
	}
	read := openapi3.ReadFromURIs(openapi3.ReadFromHTTP(httpClient), openapi3.ReadFromFile)
	loader.ReadFromURIFunc = func(l *openapi3.Loader, loc *url.URL) ([]byte, error) {
		if !allowed(loc) {
			return nil, fmt.Errorf("referência externa recusada: %s (fora da origem %s)", loc, origin)
		}
		b, err := read(l, loc)
		if err == nil {
			if reads++; reads == 1 {
				raw = b
			}
		}
		return b, err
	}

	doc, err := loader.LoadFromURI(root)
	if err != nil {
		return nil, nil, err
	}
	if err := checkVersion(doc); err != nil {
		return nil, nil, err
	}
	if reads == 1 {
		return doc, raw, nil
	}
	doc.InternalizeRefs(context.Background(), nil)
	data, err := json.Marshal(doc)
	if err != nil {
		return nil, nil, err
	}
	return doc, data, nil
}

// LoadSnapshot abre um instantâneo devolvido por Read. Referências externas
// são proibidas: abrir o instantâneo nunca lê disco nem rede.
func LoadSnapshot(data []byte) (*openapi3.T, error) {
	loader := openapi3.NewLoader()
	loader.IsExternalRefsAllowed = false
	doc, err := loader.LoadFromData(data)
	if err != nil {
		return nil, err
	}
	if err := checkVersion(doc); err != nil {
		return nil, err
	}
	return doc, nil
}

// httpClient lê specs remotas: sem autenticação, com timeout e só com
// redirecionamento para a mesma origem.
var httpClient = &http.Client{
	Timeout: 30 * time.Second,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if !sameOrigin(req.URL, via[0].URL) {
			return fmt.Errorf("redirecionamento recusado: %s (fora da origem %s://%s)", req.URL, via[0].URL.Scheme, via[0].URL.Host)
		}
		if len(via) >= 10 {
			return errors.New("redirecionamentos demais")
		}
		return nil
	},
}

// sameOrigin compara esquema, host e porta.
func sameOrigin(a, b *url.URL) bool {
	return strings.EqualFold(a.Scheme, b.Scheme) && strings.EqualFold(a.Host, b.Host)
}

// under diz se o caminho p fica dentro de dir (ou é o próprio dir).
// shortcut: compara caminhos, sem resolver links simbólicos; usar
// filepath.EvalSymlinks se um link sob a pasta virar risco real.
func under(dir, p string) bool {
	abs, err := filepath.Abs(filepath.FromSlash(p))
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(dir, abs)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// checkVersion aceita só OpenAPI 3.0 e 3.1. A biblioteca carrega Swagger 2.0
// sem erro e deixa o campo "swagger" em Extensions.
func checkVersion(doc *openapi3.T) error {
	switch doc.OpenAPIMajorMinor() {
	case "3.0", "3.1":
		return nil
	}
	if v, ok := doc.Extensions["swagger"]; ok {
		return fmt.Errorf("versão não suportada: swagger %v (aceitas: OpenAPI 3.0 e 3.1)", v)
	}
	if doc.OpenAPI == "" {
		return errors.New("versão não encontrada: o documento não tem o campo openapi (aceitas: OpenAPI 3.0 e 3.1)")
	}
	return fmt.Errorf("versão não suportada: openapi %s (aceitas: OpenAPI 3.0 e 3.1)", doc.OpenAPI)
}

// TypeName devolve o tipo do schema de forma legível: os tipos juntados por
// "|" (ex.: "string|null"); sem tipo direto, os de anyOf/oneOf.
func TypeName(s *openapi3.SchemaRef) string {
	if s == nil || s.Value == nil {
		return ""
	}
	if t := s.Value.Type.Slice(); len(t) > 0 {
		return strings.Join(t, "|")
	}
	var names []string
	for _, sub := range append(append(openapi3.SchemaRefs{}, s.Value.AnyOf...), s.Value.OneOf...) {
		if n := TypeName(sub); n != "" {
			names = append(names, n)
		}
	}
	return strings.Join(names, "|")
}

// maxWarnings é quantos avisos de validação Warnings devolve.
const maxWarnings = 5

// Warnings valida a spec e devolve a primeira linha de até maxWarnings
// desvios e o total deles. Validação nunca impede o uso da spec.
func Warnings(ctx context.Context, doc *openapi3.T) ([]string, int) {
	var all []string
	var collect func(error)
	collect = func(err error) {
		var me openapi3.MultiError
		if errors.As(err, &me) {
			for _, e := range me {
				collect(e)
			}
			return
		}
		all = append(all, strings.SplitN(err.Error(), "\n", 2)[0])
	}
	if err := doc.Validate(ctx, openapi3.EnableMultiError()); err != nil {
		collect(err)
	}
	if len(all) > maxWarnings {
		return all[:maxWarnings], len(all)
	}
	return all, len(all)
}

// Operations devolve todas as operações, ordenadas por caminho e método.
func Operations(doc *openapi3.T) []Operation {
	var ops []Operation
	for path, item := range doc.Paths.Map() {
		for method, op := range item.Operations() {
			id := op.OperationID
			if id == "" {
				id = method + " " + path
			}
			params := append(openapi3.Parameters{}, item.Parameters...)
			params = append(params, op.Parameters...)
			ops = append(ops, Operation{ID: id, Method: method, Path: path, Op: op, Params: params})
		}
	}
	sort.Slice(ops, func(i, j int) bool {
		if ops[i].Path != ops[j].Path {
			return ops[i].Path < ops[j].Path
		}
		return ops[i].Method < ops[j].Method
	})
	return ops
}

// Find localiza uma operação por operationId ou por "METHOD /path".
func Find(doc *openapi3.T, key string) (Operation, error) {
	ops := Operations(doc)
	for _, o := range ops {
		if o.ID == key || strings.EqualFold(o.Method+" "+o.Path, key) {
			return o, nil
		}
	}
	return Operation{}, fmt.Errorf("operação %q não encontrada (use 'gh openapi list')", key)
}

// HasTag diz se a operação tem a tag.
func (o Operation) HasTag(tag string) bool {
	for _, t := range o.Op.Tags {
		if t == tag {
			return true
		}
	}
	return false
}
