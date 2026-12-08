// Package spec carrega uma especificação OpenAPI e localiza suas operações.
package spec

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/getkin/kin-openapi/openapi3"
)

// Operation é uma operação da spec já com método e caminho resolvidos.
type Operation struct {
	ID     string // operationId, ou "METHOD /path" quando ausente
	Method string
	Path   string
	Op     *openapi3.Operation
	Params openapi3.Parameters // parâmetros do path item (sem os que a operação redefine) + da operação
}

// Load lê a spec de um arquivo local ou de uma URL http(s), com a política
// de referências externas de Read.
func Load(ref string) (*openapi3.T, error) {
	doc, _, _, err := Read(ref)
	return doc, err
}

// Read lê a spec como Load e devolve também o instantâneo a guardar e o
// endereço final de onde ela foi lida (a URL depois de redirecionamentos,
// ou o caminho absoluto). O instantâneo são os bytes originais quando
// nenhuma referência externa foi lida, ou a spec com as referências
// internalizadas, em JSON, quando houve.
//
// Referências externas só são seguidas dentro da origem: numa spec remota,
// URLs com o mesmo esquema, host e porta; numa local, arquivos sob a pasta
// da spec. A leitura remota não envia header de autenticação, e erros nunca
// mostram a senha de uma URL com credencial embutida.
func Read(ref string) (*openapi3.T, []byte, string, error) {
	doc, data, final, err := read(ref)
	if err != nil {
		if u, perr := url.Parse(ref); perr == nil && u.User != nil {
			err = errors.New(strings.ReplaceAll(err.Error(), u.String(), u.Redacted()))
			if pw, ok := u.User.Password(); ok && pw != "" {
				err = errors.New(strings.ReplaceAll(err.Error(), pw, "xxxxx"))
			}
		}
		return nil, nil, "", err
	}
	return doc, data, final, nil
}

func read(ref string) (*openapi3.T, []byte, string, error) {
	var (
		root    *url.URL
		raw     []byte
		origin  string
		allowed func(*url.URL) bool
	)
	if u, err := url.Parse(ref); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
		// A raiz é lida aqui para conhecer a URL final: referências e
		// servers relativos resolvem contra ela.
		if raw, root, err = fetch(u); err != nil {
			return nil, nil, "", err
		}
		origin = root.Scheme + "://" + root.Host
		allowed = func(l *url.URL) bool { return sameOrigin(l, root) }
	} else {
		abs, err := filepath.Abs(ref)
		if err != nil {
			return nil, nil, "", err
		}
		if raw, err = os.ReadFile(abs); err != nil {
			return nil, nil, "", err
		}
		dir := filepath.Dir(abs)
		root, origin = &url.URL{Path: filepath.ToSlash(abs)}, dir
		allowed = func(l *url.URL) bool {
			return l.Host == "" && (l.Scheme == "" || l.Scheme == "file") && under(dir, l.Path)
		}
	}
	external := false
	loader := openapi3.NewLoader()
	loader.ReadFromURIFunc = func(_ *openapi3.Loader, loc *url.URL) ([]byte, error) {
		if !allowed(loc) {
			return nil, fmt.Errorf("referência externa recusada: %s (fora da origem %s)", loc.Redacted(), origin)
		}
		external = true
		if loc.Scheme == "http" || loc.Scheme == "https" {
			b, _, err := fetch(loc)
			return b, err
		}
		return openapi3.ReadFromFile(nil, loc)
	}

	doc, err := loader.LoadFromDataWithPath(raw, root)
	if err != nil {
		return nil, nil, "", err
	}
	if err := checkVersion(doc); err != nil {
		return nil, nil, "", err
	}
	final := root.String()
	if root.Scheme == "" {
		final = filepath.FromSlash(root.Path)
	}
	if !external {
		return doc, raw, final, nil
	}
	doc.InternalizeRefs(context.Background(), nil)
	data, err := json.Marshal(doc)
	if err != nil {
		return nil, nil, "", err
	}
	return doc, data, final, nil
}

// fetch lê uma URL com httpClient e devolve o corpo e a URL final.
func fetch(u *url.URL) ([]byte, *url.URL, error) {
	resp, err := httpClient.Get(u.String())
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode > 399 {
		return nil, nil, fmt.Errorf("erro ao ler %s: HTTP %s", u.Redacted(), resp.Status)
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, nil, err
	}
	return b, resp.Request.URL, nil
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

// versionRe aceita qualquer 3.0.x e 3.1.x, inclusive patches que a
// biblioteca ainda não lista.
var versionRe = regexp.MustCompile(`^3\.[01](\.\d+)?$`)

// is31 diz se a versão é 3.1.x.
func is31(doc *openapi3.T) bool { return strings.HasPrefix(doc.OpenAPI, "3.1") }

// checkVersion aceita só OpenAPI 3.0 e 3.1. A biblioteca carrega Swagger 2.0
// sem erro e deixa o campo "swagger" em Extensions.
func checkVersion(doc *openapi3.T) error {
	if versionRe.MatchString(doc.OpenAPI) {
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
	return typeName(s, map[*openapi3.Schema]bool{})
}

// typeName guarda os schemas já visitados: anyOf/oneOf pode ser cíclico.
func typeName(s *openapi3.SchemaRef, seen map[*openapi3.Schema]bool) string {
	if s == nil || s.Value == nil || seen[s.Value] {
		return ""
	}
	seen[s.Value] = true
	names := s.Value.Type.Slice()
	if len(names) == 0 {
		for _, sub := range append(append(openapi3.SchemaRefs{}, s.Value.AnyOf...), s.Value.OneOf...) {
			if n := typeName(sub, seen); n != "" {
				names = append(names, n)
			}
		}
	}
	// nullable da 3.0 tem o mesmo resultado que null no tipo da 3.1
	// (SPEC-004-30).
	if s.Value.Nullable && len(names) > 0 && !slices.Contains(strings.Split(strings.Join(names, "|"), "|"), "null") {
		names = append(names[:len(names):len(names)], "null")
	}
	return strings.Join(names, "|")
}

// Line tira de um texto vindo da spec os caracteres de controle (inclusive
// quebras de linha e ESC), para ele não mexer no terminal nem no layout.
func Line(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}

// Text é Line para texto de várias linhas: mantém só as quebras de linha.
func Text(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

// Enum devolve os valores permitidos do schema: o enum direto (já com $ref
// resolvido) ou, sem ele, os de anyOf/oneOf juntados; nil sem enum.
func Enum(s *openapi3.SchemaRef) []any {
	return enum(s, map[*openapi3.Schema]bool{})
}

// enum guarda os schemas já visitados, como typeName.
func enum(s *openapi3.SchemaRef, seen map[*openapi3.Schema]bool) []any {
	if s == nil || s.Value == nil || seen[s.Value] {
		return nil
	}
	seen[s.Value] = true
	if len(s.Value.Enum) > 0 {
		return s.Value.Enum
	}
	var vals []any
	for _, sub := range append(append(openapi3.SchemaRefs{}, s.Value.AnyOf...), s.Value.OneOf...) {
		vals = append(vals, enum(sub, seen)...)
	}
	return vals
}

// JSONMediaType escolhe o media type JSON de uma resposta:
// application/json (com ou sem parâmetros, como charset), senão o primeiro
// (em ordem alfabética) terminado em +json. Devolve também todos os media
// types, ordenados; mt fica vazio quando nenhum é JSON. É a regra de antes
// da SPEC-006: corpo de requisição usa Format, que aceita também text/json,
// */* e application/*; respostas não (SPEC-006-39).
func JSONMediaType(content openapi3.Content) (mt string, all []string) {
	for t := range content {
		all = append(all, t)
	}
	sort.Strings(all)
	for _, t := range all {
		if baseType(t) == "application/json" {
			return t, all
		}
	}
	for _, t := range all {
		if strings.HasSuffix(baseType(t), "+json") {
			return t, all
		}
	}
	return "", all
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
	opts := []openapi3.ValidationOption{openapi3.EnableMultiError()}
	if is31(doc) {
		// a biblioteca só reconhece os patches 3.1 que lista
		opts = append(opts, openapi3.IsOpenAPI31OrLater())
	}
	if err := doc.Validate(ctx, opts...); err != nil {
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
			// O da operação substitui o do path item de mesmo nome e in.
			var params openapi3.Parameters
			for _, p := range item.Parameters {
				if p.Value == nil || op.Parameters.GetByInAndName(p.Value.In, p.Value.Name) == nil {
					params = append(params, p)
				}
			}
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
