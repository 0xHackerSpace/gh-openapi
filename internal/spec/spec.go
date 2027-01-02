// Package spec carrega uma especificação OpenAPI e localiza suas operações.
package spec

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/getkin/kin-openapi/openapi3"
)

// Operation é uma operação da spec já com método e caminho resolvidos.
type Operation struct {
	ID     string // operationId, ou "METHOD /path" quando ausente
	Method string
	Path   string
	Op     *openapi3.Operation
	Params openapi3.Parameters // parâmetros do path item (sem os que a operação redefine) + da operação
	// Ignored são os headers que a OAS manda ignorar (SPEC-029): um por
	// nome sem caixa, o da operação antes do do path item.
	Ignored openapi3.Parameters
	// Folded são os headers do mesmo nível que repetem, só na caixa, um de
	// Params (SPEC-029, decisão 7): o valor de Params também é conferido
	// contra eles.
	Folded openapi3.Parameters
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
	if err := CheckURL(ref); err != nil {
		return nil, nil, "", err
	}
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

// CheckURL recusa a origem que começa com http:/ ou https:/, também depois de
// espaço ou caractere invisível, e não é URL válida, que senão passaria por
// caminho de arquivo. O erro não repete nada
// dela: pode ter a senha (SPEC-001-56).
func CheckURL(ref string) error {
	l := strings.ToLower(strings.TrimLeft(Line(ref), " "))
	if !strings.HasPrefix(l, "http:/") && !strings.HasPrefix(l, "https:/") {
		return nil
	}
	if u, err := url.Parse(ref); err != nil || u.Host == "" {
		return errors.New("the source is not a valid URL: check the host and port, and percent-encode special characters")
	}
	return nil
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
	// readRef lê toda referência externa, da 3.x e do 2.0, com a mesma
	// política de origem.
	readRef := func(loc *url.URL) ([]byte, *url.URL, error) {
		if !allowed(loc) {
			return nil, nil, fmt.Errorf("external reference refused: %s (outside the origin %s)", loc.Redacted(), origin)
		}
		if loc.Scheme == "http" || loc.Scheme == "https" {
			b, final, err := fetch(loc)
			if err != nil {
				return nil, nil, err
			}
			// O Loader resolve os relativos do arquivo contra a URL pedida:
			// redirecionado para outra pasta, eles resolveriam errado
			// (SPEC-007-42).
			if path.Dir(final.Path) != path.Dir(loc.Path) {
				return nil, nil, fmt.Errorf("external reference %s redirected to another directory (%s): its relative references would resolve wrongly", loc.Redacted(), final.Redacted())
			}
			return b, final, nil
		}
		b, err := openapi3.ReadFromFile(nil, loc)
		return b, loc, err
	}
	doc, data, err := load(raw, root, readRef)
	if err != nil {
		return nil, nil, "", err
	}
	// O registro só aceita o que reabre pelo mesmo caminho de LoadSnapshot.
	if _, err := LoadSnapshot(data); err != nil {
		return nil, nil, "", fmt.Errorf("spec unusable: its snapshot does not reopen: %w", err)
	}
	final := root.String()
	if root.Scheme == "" {
		final = filepath.FromSlash(root.Path)
	}
	return doc, data, final, nil
}

// readFunc lê uma referência externa e devolve os bytes e o endereço final.
type readFunc func(*url.URL) ([]byte, *url.URL, error)

// load é o ponto único que abre bytes de spec, de Read e de LoadSnapshot:
// descobre a versão, converte um Swagger 2.0 e devolve o documento e o
// instantâneo. read == nil: referências externas proibidas (instantâneo);
// loc é o endereço final da spec (nil no instantâneo).
func load(raw []byte, loc *url.URL, read readFunc) (*openapi3.T, []byte, error) {
	doc2, err := swagger2Of(raw)
	if err != nil {
		return nil, nil, err
	}
	if doc2 != nil {
		return fromSwagger2(doc2, raw, loc, read)
	}
	if read == nil {
		// O instantâneo também abre com endereço: quando um $ref interno não
		// resolve no documento tipado (ex.: $defs ao lado de $ref), o Loader
		// relê o próprio documento pelo endereço; sem ele, falharia (issue
		// #35). Só o próprio instantâneo é servido.
		loc = &url.URL{Path: "/snapshot"}
		read = func(l *url.URL) ([]byte, *url.URL, error) {
			if l.String() != loc.String() {
				return nil, nil, fmt.Errorf("external reference refused: %s (snapshot)", l.Redacted())
			}
			return raw, l, nil
		}
	}
	external := false
	loader := openapi3.NewLoader()
	loader.ReadFromURIFunc = func(_ *openapi3.Loader, l *url.URL) ([]byte, error) {
		b, _, err := read(l)
		if err == nil && l.String() != loc.String() {
			external = true
		}
		return b, err
	}
	doc, err := loader.LoadFromDataWithPath(raw, loc)
	if err != nil {
		return nil, nil, err
	}
	if err := checkVersion(doc); err != nil {
		return nil, nil, err
	}
	data := raw
	if external {
		doc.InternalizeRefs(context.Background(), uniqueNames())
		if data, err = json.Marshal(doc); err != nil {
			return nil, nil, err
		}
	}
	// nullable é palavra da 3.0: na 3.1 a validação o ignora, e tirá-lo aqui
	// faz a tool, o show e a ajuda dizerem o mesmo (SPEC-004-30, #62). Não é
	// is31: um patch que a biblioteca não lista (3.1.9) é validado como 3.0,
	// com nullable (#61).
	if doc.IsOpenAPI31OrLater() {
		if err := doc.WalkSchemas(func(_ string, s *openapi3.SchemaRef) error {
			s.Value.Nullable = false
			return nil
		}); err != nil {
			return nil, nil, err
		}
	}
	return doc, data, nil
}

// uniqueNames é o resolvedor de nomes do InternalizeRefs: o da biblioteca,
// mas um nome já usado no mesmo tipo de componente por outro alvo ganha
// _2, _3... (a biblioteca reusaria o componente existente e a operação
// mudaria de schema sem erro; SPEC-007-40).
func uniqueNames() openapi3.RefNameResolver {
	owner := map[string]string{} // tipo/nome -> alvo
	return func(doc *openapi3.T, ref openapi3.ComponentRef) string {
		name := openapi3.DefaultRefNameResolver(doc, ref)
		if _, root := openapi3.ReferencesComponentInRootDocument(doc, ref); root {
			return name
		}
		target, coll := ref.RefPath().String(), ref.CollectionName()
		for i, base := 2, name; ; i++ {
			o, mine := owner[coll+"/"+name]
			if mine && o == target {
				return name
			}
			if !mine && !componentExists(doc, coll, name) {
				owner[coll+"/"+name] = target
				return name
			}
			name = fmt.Sprintf("%s_%d", base, i)
		}
	}
}

// componentExists diz se o documento já tem o componente.
func componentExists(doc *openapi3.T, coll, name string) bool {
	c := doc.Components
	if c == nil {
		return false
	}
	switch coll {
	case "schemas":
		return c.Schemas[name] != nil
	case "parameters":
		return c.Parameters[name] != nil
	case "headers":
		return c.Headers[name] != nil
	case "requestBodies":
		return c.RequestBodies[name] != nil
	case "responses":
		return c.Responses[name] != nil
	case "securitySchemes":
		return c.SecuritySchemes[name] != nil
	case "examples":
		return c.Examples[name] != nil
	case "links":
		return c.Links[name] != nil
	case "callbacks":
		return c.Callbacks[name] != nil
	}
	return false
}

// MaxSpec é o teto de cada leitura remota (a spec e cada referência
// externa): a leitura para ali e dá erro.
var MaxSpec int64 = 64 << 20

// RedactURL esconde a senha no erro de um http.Client, que repete o Location
// de um redirect como veio.
func RedactURL(err error) error {
	var ue *url.Error
	if !errors.As(err, &ue) {
		return err
	}
	if u, perr := url.Parse(ue.URL); perr == nil {
		ue.URL = u.Redacted()
	} else {
		ue.URL = "(invalid URL)"
	}
	if strings.HasPrefix(ue.Err.Error(), "failed to parse Location header") {
		ue.Err = errors.New("the redirect has an invalid Location")
	}
	return err
}

// fetch lê uma URL com httpClient e devolve o corpo e a URL final.
func fetch(u *url.URL) ([]byte, *url.URL, error) {
	resp, err := httpClient.Get(u.String())
	if err != nil {
		return nil, nil, RedactURL(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode > 399 {
		return nil, nil, fmt.Errorf("error reading %s: HTTP %s", u.Redacted(), resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, MaxSpec+1))
	if err != nil {
		return nil, nil, err
	}
	if int64(len(b)) > MaxSpec {
		return nil, nil, fmt.Errorf("error reading %s: larger than the limit of %d MiB", u.Redacted(), MaxSpec>>20)
	}
	return b, resp.Request.URL, nil
}

// LoadSnapshot abre um instantâneo devolvido por Read. Referências externas
// são proibidas: abrir o instantâneo nunca lê disco nem rede.
func LoadSnapshot(data []byte) (*openapi3.T, error) {
	doc, _, err := load(data, nil, nil)
	return doc, err
}

// httpClient lê specs remotas: sem autenticação, com timeout e só com
// redirecionamento para a mesma origem.
var httpClient = &http.Client{
	Timeout: 30 * time.Second,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if !sameOrigin(req.URL, via[0].URL) {
			return fmt.Errorf("redirect refused: %s (outside the origin %s://%s)", req.URL.Redacted(), via[0].URL.Scheme, via[0].URL.Host)
		}
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		return nil
	},
}

// sameOrigin compara esquema, host e porta.
func sameOrigin(a, b *url.URL) bool {
	return credential.Origin(a) == credential.Origin(b)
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
// shortcut: patch 3.1 que o kin-openapi não lista (a v0.154.0 vai até 3.1.2)
// carrega os $ref e valida a chamada com as regras da 3.0 (só os avisos da
// spec usam a 3.1); tratar todo 3.1.x como 3.1 se sair um patch novo.
var versionRe = regexp.MustCompile(`^3\.[01](\.\d+)?$`)

// is31 diz se a versão é 3.1.x.
func is31(doc *openapi3.T) bool { return strings.HasPrefix(doc.OpenAPI, "3.1") }

// accepted são as versões aceitas, para as mensagens.
const accepted = "accepted: Swagger 2.0, OpenAPI 3.0 and 3.1"

// checkVersion confere a versão de um documento lido como 3.x: só 3.0 e
// 3.1 (o 2.0 vem convertido de load). A biblioteca carrega um swagger que
// não leu como 2.0 (ex.: versão como número) e deixa o campo em Extensions.
func checkVersion(doc *openapi3.T) error {
	if versionRe.MatchString(doc.OpenAPI) {
		return nil
	}
	if v, ok := doc.Extensions["swagger"]; ok {
		return fmt.Errorf("unsupported version: swagger %s (%s)", Line(fmt.Sprint(v)), accepted)
	}
	if doc.OpenAPI == "" {
		return errors.New("version not found: the document has neither an openapi nor a swagger field (" + accepted + ")")
	}
	return fmt.Errorf("unsupported version: openapi %s (%s)", Line(doc.OpenAPI), accepted)
}

// TypeName devolve o tipo do schema de forma legível: os tipos juntados por
// "|" (ex.: "string|null"); sem tipo direto, os de anyOf/oneOf;
// sem eles, os que todas as partes de allOf aceitam.
func TypeName(s *openapi3.SchemaRef) string {
	return typeName(s, map[*openapi3.Schema]string{})
}

// typeName guarda em done o tipo dos schemas já vistos: um deles pode se
// repetir na composição, ou ser cíclico (vazio enquanto não termina).
func typeName(s *openapi3.SchemaRef, done map[*openapi3.Schema]string) string {
	if s == nil || s.Value == nil {
		return ""
	}
	if t, ok := done[s.Value]; ok {
		return t
	}
	done[s.Value] = ""
	names := s.Value.Type.Slice()
	if len(names) == 0 {
		for _, sub := range append(append(openapi3.SchemaRefs{}, s.Value.AnyOf...), s.Value.OneOf...) {
			if n := typeName(sub, done); n != "" {
				names = append(names, n)
			}
		}
	}
	if len(names) == 0 {
		for _, sub := range s.Value.AllOf {
			if n := typeName(sub, done); n != "" {
				names = bothTypes(names, strings.Split(n, "|"))
			}
		}
	}
	// nullable da 3.0 tem o mesmo resultado que null no tipo da 3.1
	// (SPEC-004-30).
	if s.Value.Nullable && len(names) > 0 && !slices.Contains(strings.Split(strings.Join(names, "|"), "|"), "null") {
		names = append(names[:len(names):len(names)], "null")
	}
	// sem repetir: anyOf [string, string|null] dá string|null
	var out []string
	for _, n := range strings.Split(strings.Join(names, "|"), "|") {
		if n != "" && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	done[s.Value] = strings.Join(out, "|")
	return done[s.Value]
}

// bothTypes são os tipos aceitos por a e por b (integer é um number). Sem
// nenhum em comum (nenhum valor serve), fica a.
func bothTypes(a, b []string) []string {
	if len(a) == 0 {
		return b
	}
	var out []string
	for _, t := range a {
		switch {
		case slices.Contains(b, t), t == "integer" && slices.Contains(b, "number"):
			out = append(out, t)
		case t == "number" && slices.Contains(b, "integer"):
			out = append(out, "integer")
		}
	}
	if len(out) == 0 {
		return a
	}
	return out
}

// Line tira de um texto vindo da spec os caracteres de controle (inclusive
// quebras de linha e ESC) e os de formato (bidi, largura zero, tags), para
// ele não mexer no terminal nem no layout nem esconder texto do leitor.
func Line(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, s)
}

// Text é Line para texto de várias linhas: mantém só as quebras de linha.
func Text(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
}

// Enum devolve os valores permitidos do schema: o enum direto (já com $ref
// resolvido) ou, sem ele, os de anyOf/oneOf juntados; deles, só os que os
// enums de allOf também aceitam; nil sem enum.
func Enum(s *openapi3.SchemaRef) []any {
	return enum(s, map[*openapi3.Schema][]any{})
}

// enum guarda em done os valores dos schemas já vistos, como typeName.
func enum(s *openapi3.SchemaRef, done map[*openapi3.Schema][]any) []any {
	if s == nil || s.Value == nil {
		return nil
	}
	if vals, ok := done[s.Value]; ok {
		return vals
	}
	done[s.Value] = nil
	vals := s.Value.Enum
	if len(vals) == 0 {
		for _, sub := range append(append(openapi3.SchemaRefs{}, s.Value.AnyOf...), s.Value.OneOf...) {
			for _, v := range enum(sub, done) {
				if !hasValue(vals, v) {
					vals = append(vals, v)
				}
			}
		}
	}
	for _, sub := range s.Value.AllOf {
		vals = bothEnums(vals, enum(sub, done))
	}
	done[s.Value] = vals
	return vals
}

// bothEnums são os valores aceitos por a e por b; vazio não restringe. Sem
// nenhum em comum (nenhum valor serve), fica a, como em bothTypes.
func bothEnums(a, b []any) []any {
	if len(a) == 0 {
		return b
	}
	var out []any
	for _, v := range a {
		if hasValue(b, v) {
			out = append(out, v)
		}
	}
	if len(out) == 0 {
		return a
	}
	return out
}

func hasValue(vals []any, v any) bool {
	return slices.ContainsFunc(vals, func(x any) bool { return reflect.DeepEqual(x, v) })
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
		msg := strings.SplitN(err.Error(), "\n", 2)[0]
		// Depois disto vem o erro do url.Parse, que repete a URL inteira,
		// com a senha (SPEC-014-22).
		if before, _, ok := strings.Cut(msg, "url is incorrect"); ok {
			msg = before + "url is incorrect"
		}
		all = append(all, msg)
	}
	opts := []openapi3.ValidationOption{openapi3.EnableMultiError()}
	if is31(doc) {
		// a biblioteca só reconhece os patches 3.1 que lista
		opts = append(opts, openapi3.IsOpenAPI31OrLater())
		doc = withoutPathItems(doc)
	}
	if err := doc.Validate(ctx, opts...); err != nil {
		collect(err)
	}
	if len(all) > maxWarnings {
		return all[:maxWarnings], len(all)
	}
	return all, len(all)
}

// withoutPathItems devolve uma cópia rasa da spec sem components.pathItems
// (3.1): o kin-openapi não conhece o campo e o acusa como extra, mas os
// $ref para ele já foram resolvidos na carga (#43). A spec não muda.
func withoutPathItems(doc *openapi3.T) *openapi3.T {
	if doc.Components == nil || doc.Components.Extensions["pathItems"] == nil {
		return doc
	}
	d, c := *doc, *doc.Components
	c.Extensions = maps.Clone(c.Extensions)
	delete(c.Extensions, "pathItems")
	d.Components = &c
	return &d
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
			params, ignored, folded := opParams(item.Parameters, op.Parameters)
			ops = append(ops, Operation{ID: id, Method: method, Path: path, Op: op, Params: params, Ignored: ignored, Folded: folded})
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

// opParams junta os parâmetros do path item e da operação (SPEC-029). O da
// operação substitui o do path item de mesmo in e nome (em header, sem
// caixa). O header ignorado sai de params e vai a ignored, um por nome sem
// caixa, o da operação primeiro. Entre os headers que restam, o primeiro
// de cada nome sem caixa fica, numa cópia com Required se um dos outros
// for; os outros vão a folded. O documento não muda.
func opParams(item, own openapi3.Parameters) (params, ignored, folded openapi3.Parameters) {
	seen := map[string]bool{}
	for _, list := range []openapi3.Parameters{own, item} {
		for _, p := range list {
			if p.Value != nil && IgnoredHeader(p.Value) && !seen[strings.ToLower(p.Value.Name)] {
				seen[strings.ToLower(p.Value.Name)] = true
				ignored = append(ignored, p)
			}
		}
	}
	var all openapi3.Parameters
	for _, p := range item {
		if p.Value == nil || !Replaces(own, p.Value) {
			all = append(all, p)
		}
	}
	all = append(all, own...)
	first := map[string]int{} // header por nome sem caixa: índice em params
	for _, p := range all {
		v := p.Value
		switch {
		case v == nil:
		case IgnoredHeader(v):
			continue
		case v.In == "header":
			k := strings.ToLower(v.Name)
			i, ok := first[k]
			if !ok {
				first[k] = len(params)
				break
			}
			folded = append(folded, p)
			if v.Required && !params[i].Value.Required {
				r, pv := *params[i], *params[i].Value
				pv.Required = true
				r.Value = &pv
				params[i] = &r
			}
			continue
		}
		params = append(params, p)
	}
	return params, ignored, folded
}

// Find localiza uma operação por operationId ou por "METHOD /path".
func Find(doc *openapi3.T, key string) (Operation, error) {
	ops := Operations(doc)
	for _, o := range ops {
		if o.ID == key || strings.EqualFold(o.Method+" "+o.Path, key) {
			return o, nil
		}
	}
	return Operation{}, fmt.Errorf("operation %q not found (use 'gh openapi list')", key)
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
