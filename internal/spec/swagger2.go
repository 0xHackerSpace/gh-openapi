package spec

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/getkin/kin-openapi/openapi2"
	"github.com/getkin/kin-openapi/openapi2conv"
	"github.com/getkin/kin-openapi/openapi3"
)

// Swagger 2.0 (SPEC-007): a spec 2.0 é convertida em memória para o
// documento 3.0 que o resto do código usa, a cada abertura. O instantâneo é
// sempre o 2.0 (os bytes originais, ou com as referências externas
// juntadas), para a versão mostrada e as regras próprias do 2.0
// (collectionFormat, consumes e produces globais) não se perderem.

// swagger2Mark marca o documento convertido de um 2.0. As marcas são de
// tipo Go próprio: um YAML ou JSON nunca as produz, então uma spec que
// escreva a mesma chave não liga nada.
type swagger2Mark struct {
	noBase string
	// servers é a lista numerada da raiz, um item por esquema de schemes
	// com host (SPEC-011-28); def, a posição do item de doc.Servers.
	servers openapi3.Servers
	def     int
}

// collection é o collectionFormat de um parâmetro ou campo formData de
// lista no documento convertido.
type collection string

// formDataMark marca o corpo de uma operação com formData (SPEC-021-17).
type formDataMark struct{}

const (
	swagger2Key   = "x-gh-openapi-swagger2"
	collectionKey = "x-gh-openapi-collection"
	formDataKey   = "x-gh-openapi-formdata"
)

// Version é a versão como a API publica: "swagger 2.0" para um documento
// convertido de 2.0, senão o campo openapi.
func Version(doc *openapi3.T) string {
	if _, ok := doc.Extensions[swagger2Key].(*swagger2Mark); ok {
		return "swagger 2.0"
	}
	return doc.OpenAPI
}

// NoBase diz por que um documento convertido de 2.0 não tem endereço base
// (ex.: schemes só ws/wss); "" quando tem, ou quando não é 2.0.
func NoBase(doc *openapi3.T) string {
	if m, ok := doc.Extensions[swagger2Key].(*swagger2Mark); ok {
		return m.noBase
	}
	return ""
}

// RootServers é a lista da raiz que --server-item numera e a posição do
// item que vale sem escolha (SPEC-011-28). Na 3.x, doc.Servers e -1 (a
// seleção automática). No 2.0 com host e schemes, um item por esquema, na
// ordem da spec, e o padrão é o de hoje (https quando listado); sem host ou
// sem schemes, o item único de doc.Servers.
func RootServers(doc *openapi3.T) (openapi3.Servers, int) {
	m, ok := doc.Extensions[swagger2Key].(*swagger2Mark)
	if !ok {
		return doc.Servers, -1
	}
	if m.servers != nil {
		return m.servers, m.def
	}
	return doc.Servers, 0
}

// Collection é o collectionFormat de um parâmetro de lista de um 2.0 (csv,
// ssv, tsv, pipes ou multi; csv quando a spec não declara); "" fora do 2.0.
func Collection(p *openapi3.Parameter) string {
	if p == nil {
		return ""
	}
	c, _ := p.Extensions[collectionKey].(collection)
	return string(c)
}

// FieldCollection é Collection para um campo formData de lista.
func FieldCollection(s *openapi3.SchemaRef) string {
	if s == nil || s.Value == nil {
		return ""
	}
	c, _ := s.Value.Extensions[collectionKey].(collection)
	return string(c)
}

// Separator é o separador de um collectionFormat que junta os itens num
// valor só; "" para multi (um valor por item) e para "".
func Separator(format string) string {
	switch format {
	case "csv":
		return ","
	case "ssv":
		return " "
	case "tsv":
		return "\t"
	case "pipes":
		return "|"
	}
	return ""
}

// swaggerKey acha uma chave swagger de primeiro nível (YAML ou JSON) sem
// ler o documento: só então ele é lido como 2.0. Falso positivo (a palavra
// numa 3.x) só custa a leitura extra.
var swaggerKey = regexp.MustCompile(`(?m)^["']?swagger["']?\s*:|"swagger"\s*:`)

// swagger20 acha `swagger: 2.0` (texto ou número) de primeiro nível.
var swagger20 = regexp.MustCompile(`(?m)^["']?swagger["']?\s*:\s*["']?2(\.0)?["']?\s*(#.*)?$|"swagger"\s*:\s*"?2(\.0)?"?\s*[,}]`)

// unmarshal2 lê um documento 2.0; trocável em teste para contar leituras.
var unmarshal2 = openapi2.UnmarshalFromData

// swagger2Of devolve o documento quando os bytes são um Swagger 2.0. Outra
// versão swagger sem openapi é recusada com a versão na mensagem; o que não
// for 2.0 segue o caminho da 3.x.
func swagger2Of(raw []byte) (*openapi2.T, error) {
	if !swaggerKey.Match(raw) {
		return nil, nil
	}
	var d openapi2.T
	if err := unmarshal2(raw, &d); err != nil {
		if swagger20.Match(raw) {
			// o erro de leitura do 2.0, não o da 3.x nem o de versão
			return nil, fmt.Errorf("Swagger 2.0 spec unreadable: %w", err)
		}
		return nil, nil
	}
	if _, has := d.Extensions["openapi"]; has || d.Swagger == "" {
		return nil, nil
	}
	if d.Swagger != "2.0" {
		return nil, fmt.Errorf("unsupported version: swagger %s (%s)", Line(d.Swagger), accepted)
	}
	return &d, nil
}

// fromSwagger2 confere, junta as referências externas, converte e corrige
// o que a conversão da biblioteca não cobre. Devolve o documento e o
// instantâneo 2.0.
func fromSwagger2(doc2 *openapi2.T, raw []byte, loc *url.URL, read readFunc) (doc3 *openapi3.T, snapshot []byte, err error) {
	// A biblioteca tem panic em documento inconsistente: vira erro, sem
	// stack trace.
	defer func() {
		if r := recover(); r != nil {
			doc3, snapshot, err = nil, nil, fmt.Errorf("Swagger 2.0 spec unusable: %v", r)
		}
	}()
	if err := checkHeader2(doc2); err != nil {
		return nil, nil, err
	}
	snapshot = raw
	changed, err := bundle(doc2, loc, read)
	if err != nil {
		return nil, nil, err
	}
	if changed {
		restore := keepEmptyLists(doc2)
		snapshot, err = json.Marshal(doc2)
		restore()
		if err != nil {
			return nil, nil, err
		}
	}
	if err := checkOperations2(doc2); err != nil {
		return nil, nil, err
	}
	renameFormData(doc2)
	fixAdditional(doc2)
	loader := openapi3.NewLoader()
	loader.IsExternalRefsAllowed = false
	doc3, err = openapi2conv.ToV3WithLoader(doc2, loader, loc)
	if err != nil {
		return nil, nil, fmt.Errorf("Swagger 2.0 spec unusable: %s", Line(strings.SplitN(err.Error(), "\n", 2)[0]))
	}
	fix2(doc2, doc3, loc)
	return doc3, snapshot, nil
}

// keepEmptyLists faz o json.Marshal manter consumes: [] e produces: [] da
// operação (o MarshalJSON da biblioteca só grava a lista com itens), que
// limpam o global (SPEC-021-18, SPEC-024-16): a lista vai como extensão,
// que a leitura devolve ao campo. restore tira as chaves.
func keepEmptyLists(doc *openapi2.T) (restore func()) {
	var undo []func()
	for _, item := range doc.Paths {
		if item == nil {
			continue
		}
		for _, op := range item.Operations() {
			if op == nil {
				continue
			}
			var keys []string
			if op.Consumes != nil && len(op.Consumes) == 0 {
				keys = append(keys, "consumes")
			}
			if op.Produces != nil && len(op.Produces) == 0 {
				keys = append(keys, "produces")
			}
			if keys == nil {
				continue
			}
			ext := op.Extensions
			if ext == nil {
				op.Extensions = map[string]any{}
			}
			for _, k := range keys {
				op.Extensions[k] = []any{}
			}
			undo = append(undo, func() {
				for _, k := range keys {
					delete(op.Extensions, k)
				}
				if ext == nil {
					op.Extensions = nil
				}
			})
		}
	}
	return func() {
		for _, u := range undo {
			u()
		}
	}
}

// methods2 é a ordem fixa dos métodos nas conferências (mensagem
// determinística; a biblioteca percorre mapas).
var methods2 = []string{"GET", "PUT", "POST", "DELETE", "OPTIONS", "HEAD", "PATCH"}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// checkHeader2 confere host e fluxos oauth2 antes de qualquer leitura de
// referência.
func checkHeader2(doc *openapi2.T) error {
	if err := checkHost(doc.Host); err != nil {
		return err
	}
	for _, name := range sortedKeys(doc.SecurityDefinitions) {
		s := doc.SecurityDefinitions[name]
		if s == nil || s.Type != "oauth2" {
			continue
		}
		switch s.Flow {
		case "implicit", "password", "application", "accessCode":
		default:
			return fmt.Errorf("securityDefinitions %s: unknown oauth2 flow %q", Line(name), Line(s.Flow))
		}
	}
	return nil
}

// checkHost aceita só nome e porta. Com credencial (usuário:senha@), a
// mensagem não repete o host, para não imprimir a senha.
func checkHost(h string) error {
	if h == "" {
		return nil
	}
	if strings.Contains(h, "@") {
		return errors.New("invalid host: embedded credential (user:password@) is refused")
	}
	bad := strings.ContainsAny(h, "/?#\\ ") || strings.IndexFunc(h, unicode.IsControl) >= 0
	if !bad {
		u, err := url.Parse("http://" + h)
		bad = err != nil || u.Host != h || u.Hostname() == ""
		if !bad && u.Port() != "" {
			_, perr := strconv.ParseUint(u.Port(), 10, 16)
			bad = perr != nil
		}
	}
	if bad {
		return fmt.Errorf("invalid host %q: name and port only, without scheme or path", h)
	}
	return nil
}

// resolve2 segue um $ref local para #/parameters; nil se não achar.
func resolve2(doc *openapi2.T, p *openapi2.Parameter) *openapi2.Parameter {
	if p == nil || p.Ref == "" {
		return p
	}
	name, ok := strings.CutPrefix(p.Ref, "#/parameters/")
	if !ok {
		return nil
	}
	return doc.Parameters[unescapePointer(name)]
}

// identity2 é como a biblioteca identifica um parâmetro dentro do path
// item: o $ref, ou in e nome.
func identity2(p *openapi2.Parameter) string {
	if p == nil {
		return ""
	}
	if p.Ref != "" {
		return p.Ref
	}
	return p.In + " " + p.Name
}

// effective2 são os parâmetros da operação (os do path item que ela não
// redefine, depois os dela), com $ref local resolvido.
func effective2(doc *openapi2.T, item *openapi2.PathItem, op *openapi2.Operation) []*openapi2.Parameter {
	over := map[string]bool{}
	for _, p := range op.Parameters {
		over[identity2(p)] = true
	}
	var out []*openapi2.Parameter
	for _, p := range item.Parameters {
		if !over[identity2(p)] {
			if r := resolve2(doc, p); r != nil {
				out = append(out, r)
			}
		}
	}
	for _, p := range op.Parameters {
		if r := resolve2(doc, p); r != nil {
			out = append(out, r)
		}
	}
	return out
}

// checkOperations2 recusa operação com dois corpos ou com corpo e
// formulário, nomeando a operação.
func checkOperations2(doc *openapi2.T) error {
	for _, p := range sortedKeys(doc.Paths) {
		item := doc.Paths[p]
		if item == nil {
			continue
		}
		if item.Ref != "" {
			return fmt.Errorf("%s: path item $ref refused: %s", Line(p), Line(item.Ref))
		}
		for _, m := range methods2 {
			op := item.GetOperation(m)
			if op == nil {
				continue
			}
			body, form := 0, 0
			for _, q := range effective2(doc, item, op) {
				switch q.In {
				case "body":
					body++
				case "formData":
					form++
				}
			}
			switch {
			case body > 1:
				return fmt.Errorf("%s %s: two parameters with in: body", m, Line(p))
			case body > 0 && form > 0:
				return fmt.Errorf("%s %s: body and formData in the same operation", m, Line(p))
			}
		}
	}
	return nil
}

// renameFormData: a biblioteca grava o parâmetro global formData em
// components.schemas com o nome dele e depois copia definitions por cima;
// com o mesmo nome, o campo apontaria para o schema errado, sem erro. O
// parâmetro ganha outro nome e as referências a ele são reescritas.
func renameFormData(doc *openapi2.T) {
	renamed := map[string]string{}
	for _, name := range sortedKeys(doc.Parameters) {
		p := doc.Parameters[name]
		if p == nil || p.In != "formData" || doc.Definitions[name] == nil {
			continue
		}
		to := name + "_formData"
		for i := 2; doc.Parameters[to] != nil || doc.Definitions[to] != nil; i++ {
			to = fmt.Sprintf("%s_formData_%d", name, i)
		}
		doc.Parameters[to] = p
		delete(doc.Parameters, name)
		renamed["#/parameters/"+escapePointer(name)] = "#/parameters/" + escapePointer(to)
	}
	if len(renamed) == 0 {
		return
	}
	fix := func(ps openapi2.Parameters) {
		for _, p := range ps {
			if p != nil {
				if to, ok := renamed[p.Ref]; ok {
					p.Ref = to
				}
			}
		}
	}
	for _, item := range doc.Paths {
		if item == nil {
			continue
		}
		fix(item.Parameters)
		for _, op := range item.Operations() {
			fix(op.Parameters)
		}
	}
}

// fix2 corrige o documento convertido onde a conversão da biblioteca
// difere da regra do 2.0 (plano da SPEC-007, tabela de lacunas) e marca o
// documento e as listas.
func fix2(doc2 *openapi2.T, doc3 *openapi3.T, loc *url.URL) {
	mark := &swagger2Mark{}
	doc3.Servers = servers2(doc2, loc, mark)
	if doc3.Extensions == nil {
		doc3.Extensions = map[string]any{}
	}
	doc3.Extensions[swagger2Key] = mark

	if doc3.Components != nil {
		for _, k := range sortedKeys(doc2.Parameters) {
			if v := doc3.Components.Parameters[k]; v != nil {
				markParam(v.Value, doc2.Parameters[k])
			}
		}
	}
	for _, p := range sortedKeys(doc2.Paths) {
		item2, item3 := doc2.Paths[p], doc3.Paths.Value(p)
		if item2 == nil || item3 == nil {
			continue
		}
		for _, q := range item2.Parameters {
			if q != nil && q.Ref == "" {
				if v := item3.Parameters.GetByInAndName(q.In, q.Name); v != nil {
					markParam(v, q)
				}
			}
		}
		for _, m := range methods2 {
			op2, op3 := item2.GetOperation(m), item3.GetOperation(m)
			if op2 == nil || op3 == nil {
				continue
			}
			for _, q := range op2.Parameters {
				if q != nil && q.Ref == "" {
					if v := op3.Parameters.GetByInAndName(q.In, q.Name); v != nil {
						markParam(v, q)
					}
				}
			}
			params := effective2(doc2, item2, op2)
			fixBody(doc2, op2, op3, params)
			fixResponses(doc2, op2, op3)
		}
	}
}

// servers2 monta o endereço base (decisão 2 da SPEC-007): com host, https
// se listado, senão http; sem schemes, o esquema de onde a spec foi lida
// (https quando lida de arquivo ou do instantâneo). Sem host, o basePath
// relativo, resolvido depois contra a origem. ws e wss nunca viram base.
func servers2(doc *openapi2.T, loc *url.URL, mark *swagger2Mark) openapi3.Servers {
	var http, https bool
	for _, s := range doc.Schemes {
		switch strings.ToLower(s) {
		case "http":
			http = true
		case "https":
			https = true
		}
	}
	if doc.Host != "" {
		// ws e wss também têm número, e Unusable os recusa.
		for _, sc := range doc.Schemes {
			u := url.URL{Scheme: strings.ToLower(sc), Host: doc.Host, Path: doc.BasePath}
			mark.servers = append(mark.servers, &openapi3.Server{URL: u.String()})
		}
	}
	if len(doc.Schemes) > 0 && !http && !https {
		mark.noBase = "the spec declares only ws/wss schemes"
		return nil
	}
	if doc.Host == "" {
		if doc.BasePath == "" {
			return nil
		}
		// basePath é sempre a partir da raiz (o 2.0 exige a "/" inicial).
		return openapi3.Servers{{URL: (&url.URL{Path: "/" + strings.TrimPrefix(doc.BasePath, "/")}).String()}}
	}
	scheme := "https"
	switch {
	case https:
	case http:
		scheme = "http"
	case len(doc.Schemes) == 0 && loc != nil && (loc.Scheme == "http" || loc.Scheme == "https"):
		scheme = loc.Scheme
	}
	u := url.URL{Scheme: scheme, Host: doc.Host, Path: doc.BasePath}
	for i, sc := range doc.Schemes {
		if strings.ToLower(sc) == scheme {
			mark.def = i
			break
		}
	}
	return openapi3.Servers{{URL: u.String()}}
}

// markParam marca o collectionFormat de um parâmetro de lista de query,
// header ou path (ausente = csv). Em query, a validação vê sempre a forma
// form: o envio junta pelo separador e a cópia validada, por vírgula. O
// allowEmptyValue de query vai para o parâmetro, que é onde a 3.x o tem (a
// conversão da biblioteca o põe só no schema) (SPEC-019-22).
func markParam(v *openapi3.Parameter, p *openapi2.Parameter) {
	if v != nil && p != nil && p.In == "query" && p.AllowEmptyValue {
		v.AllowEmptyValue = true
	}
	if v == nil || p == nil || !p.Type.Is("array") {
		return
	}
	switch p.In {
	case "query", "header", "path":
	default:
		return
	}
	cf := p.CollectionFormat
	if cf == "" {
		cf = "csv"
	}
	if v.Extensions == nil {
		v.Extensions = map[string]any{}
	}
	v.Extensions[collectionKey] = collection(cf)
	if v.In == "query" {
		v.Style, v.Explode = openapi3.SerializationForm, new(cf == "multi")
	}
}

// fixBody refaz o conteúdo do corpo pelo consumes da operação, senão o
// global; consumes: [] na operação limpa o global (SPEC-021-18,
// SPEC-024-01). Sem nenhum, application/json para in: body e, para
// formData, multipart com campo de arquivo ou urlencoded sem (a biblioteca
// põe */*). Corpo de #/parameters ganha os media types da operação. Marca
// as listas de formData.
func fixBody(doc2 *openapi2.T, op2 *openapi2.Operation, op3 *openapi3.Operation, params []*openapi2.Parameter) {
	rb := op3.RequestBody
	if rb == nil || rb.Value == nil || len(rb.Value.Content) == 0 {
		return
	}
	var schema *openapi3.SchemaRef
	for _, t := range sortedKeys(rb.Value.Content) {
		if mt := rb.Value.Content[t]; mt != nil && mt.Schema != nil {
			schema = mt.Schema
			break
		}
	}
	form := false
	for _, p := range params {
		form = form || p.In == "formData"
	}
	types := op2.Consumes
	switch {
	case !form:
		if types == nil {
			types = doc2.Consumes
		}
	case types != nil && len(types) == 0:
		// consumes: [] limpa o global: vale o padrão (SPEC-021-18)
	default:
		// Só os tipos de formulário contam (SPEC-021): JSON, XML e curinga
		// são ignorados; a operação sem nenhum vale como sem consumes, e o
		// global também só com os de formulário (ex.: só JSON, como no Gitea).
		if types = formTypes(types); len(types) == 0 {
			types = formTypes(doc2.Consumes)
		}
	}
	if len(types) == 0 {
		switch {
		case !form:
			types = []string{"application/json"}
		case hasFileField(schema):
			types = []string{"multipart/form-data"}
		default:
			types = []string{"application/x-www-form-urlencoded"}
		}
	}
	content := openapi3.Content{}
	for _, t := range types {
		content[t] = &openapi3.MediaType{Schema: schema}
	}
	v := *rb.Value
	v.Content = content
	if form {
		// mapa novo: o da cópia rasa é o do corpo de origem
		v.Extensions = maps.Clone(v.Extensions)
		if v.Extensions == nil {
			v.Extensions = map[string]any{}
		}
		v.Extensions[formDataKey] = formDataMark{}
	}
	op3.RequestBody = &openapi3.RequestBodyRef{Value: &v}

	if !form || schema == nil || schema.Value == nil {
		return
	}
	for _, p := range params {
		if p.In != "formData" || !p.Type.Is("array") {
			continue
		}
		prop := schema.Value.Properties[p.Name]
		if prop == nil || prop.Value == nil {
			continue
		}
		cf := p.CollectionFormat
		if cf == "" {
			cf = "csv"
		}
		if prop.Value.Extensions == nil {
			prop.Value.Extensions = map[string]any{}
		}
		prop.Value.Extensions[collectionKey] = collection(cf)
	}
}

// formTypes são os tipos de formulário da lista, como declarados.
func formTypes(list []string) []string {
	var out []string
	for _, t := range list {
		if formType(t) {
			out = append(out, t)
		}
	}
	return out
}

// FormDataFiles são os campos de arquivo, em ordem alfabética, de uma
// operação formData do 2.0 cujo corpo não aceita multipart: o arquivo não
// vai urlencoded, e a chamada com valor num deles é recusada (SPEC-021-17).
// nil fora desse caso (3.x, in: body, ou com multipart).
func FormDataFiles(op Operation) []string {
	rb := op.Op.RequestBody
	if rb == nil || rb.Value == nil {
		return nil
	}
	if _, ok := rb.Value.Extensions[formDataKey].(formDataMark); !ok {
		return nil
	}
	f := Format(rb.Value.Content)
	if f.Multipart != "" || f.Form == "" {
		return nil
	}
	s := rb.Value.Content[f.Form].Schema
	if s == nil || s.Value == nil {
		return nil
	}
	var out []string
	for n, p := range s.Value.Properties {
		if file, _ := FileField(p); file {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

// formType diz se o tipo de mídia é de formulário.
func formType(t string) bool {
	t, _, _ = strings.Cut(strings.ToLower(t), ";")
	t = strings.TrimSpace(t)
	return t == "multipart/form-data" || t == "application/x-www-form-urlencoded"
}

func hasFileField(s *openapi3.SchemaRef) bool {
	if s == nil || s.Value == nil {
		return false
	}
	for _, p := range s.Value.Properties {
		if f, _ := FileField(p); f {
			return true
		}
	}
	return false
}

// fixResponses: resposta de operação sem produces usa o produces global
// (a biblioteca põe application/json). produces: [] na operação limpa o
// global (SPEC-024-07): vale também para a resposta de #/responses, que a
// biblioteca converte com o global.
func fixResponses(doc2 *openapi2.T, op2 *openapi2.Operation, op3 *openapi3.Operation) {
	if op2.Responses == nil || op3.Responses == nil {
		return
	}
	if op2.Produces != nil && len(op2.Produces) == 0 {
		emptyProduces(doc2, op2, op3)
		return
	}
	if op2.Produces != nil || len(doc2.Produces) == 0 {
		return
	}
	for code, r2 := range op2.Responses.Map() {
		r3 := op3.Responses.Value(code)
		if r2 == nil || r2.Ref != "" || r2.Schema == nil || r3 == nil || r3.Value == nil {
			continue
		}
		c := r3.Value.Content
		old := c["application/json"]
		if old == nil {
			continue
		}
		if _, example := r2.Examples["application/json"]; !example && !slices.Contains(doc2.Produces, "application/json") {
			delete(c, "application/json")
		}
		for _, t := range doc2.Produces {
			if c[t] == nil {
				c[t] = &openapi3.MediaType{Schema: old.Schema}
			} else if c[t].Schema == nil {
				c[t].Schema = old.Schema
			}
		}
	}
}

// emptyProduces troca cada resposta $ref para #/responses da operação com
// produces: [] por uma cópia sem Ref, com o conteúdo da mesma resposta
// inline sem produces nenhum: application/json com o schema, mais os tipos
// dos examples (como a biblioteca faz). O componente não muda: é
// compartilhado com as operações que herdam o global.
func emptyProduces(doc2 *openapi2.T, op2 *openapi2.Operation, op3 *openapi3.Operation) {
	for code, r2 := range op2.Responses.Map() {
		if r2 == nil {
			continue
		}
		src, ok := localResponse(doc2, r2.Ref)
		r3 := op3.Responses.Value(code)
		if !ok || src == nil || r3 == nil || r3.Value == nil {
			continue
		}
		v := *r3.Value
		v.Content = nil
		if src.Schema != nil {
			for _, t := range sortedKeys(r3.Value.Content) {
				if mt := r3.Value.Content[t]; mt != nil && mt.Schema != nil {
					v.Content = openapi3.Content{"application/json": openapi3.NewMediaType().WithSchemaRef(mt.Schema)}
					break
				}
			}
		}
		for t, ex := range src.Examples {
			if v.Content == nil {
				v.Content = openapi3.Content{}
			}
			if v.Content[t] == nil {
				v.Content[t] = openapi3.NewMediaType()
			}
			v.Content[t].Example = ex
		}
		op3.Responses.Set(code, &openapi3.ResponseRef{Value: &v})
	}
}

// localResponse segue ref em #/responses até a resposta com conteúdo: a
// entrada pode ser apelido de outra (inclusive a que o bundle juntou de um
// $ref externo). Ciclo ou alvo fora de #/responses: ok falso.
func localResponse(doc2 *openapi2.T, ref string) (*openapi2.Response, bool) {
	for seen := map[string]bool{}; !seen[ref]; {
		seen[ref] = true
		name, ok := strings.CutPrefix(ref, "#/responses/")
		r := doc2.Responses[unescapePointer(name)]
		if !ok || r == nil {
			return nil, false
		}
		if r.Ref == "" {
			return r, true
		}
		ref = r.Ref
	}
	return nil, false
}

// escapePointer e unescapePointer tratam um segmento de ponteiro JSON.
func escapePointer(s string) string {
	return strings.NewReplacer("~", "~0", "/", "~1").Replace(s)
}

func unescapePointer(s string) string {
	return strings.NewReplacer("~1", "/", "~0", "~").Replace(s)
}

// bundler junta no próprio 2.0 o que os $ref externos apontam (schema,
// parâmetro, resposta), antes da conversão: a biblioteca resolveria depois,
// já como objeto 3.x, e parâmetro ou resposta 2.0 externos não seriam
// convertidos. Lê só por read (a política de origem de Read).
type bundler struct {
	doc     *openapi2.T
	root    *url.URL
	read    readFunc
	files   map[string]*bundled // URL pedida, sem fragmento
	names   map[string]string   // tipo + alvo -> nome local
	changed bool
	// ap3: em vez de juntar, troca #/definitions/ por #/components/schemas/
	// dentro de additionalProperties, que a openapi2conv não converte.
	ap3 bool
}

type bundled struct {
	value any      // conteúdo genérico (JSON)
	final *url.URL // de onde foi lido de fato
}

// bundle troca cada $ref externo por um local para uma cópia do alvo, com
// nome sem colisão; devolve se mudou algo.
func bundle(doc *openapi2.T, loc *url.URL, read readFunc) (bool, error) {
	b := &bundler{doc: doc, root: loc, read: read, files: map[string]*bundled{}, names: map[string]string{}}
	return b.changed, b.walk()
}

// fixAdditional troca, dentro de additionalProperties, os $ref locais pela
// forma da 3.x (a openapi2conv só converte o próprio $ref, items e allOf
// dali). Roda depois do instantâneo, que fica 2.0.
func fixAdditional(doc *openapi2.T) {
	b := &bundler{doc: doc, ap3: true}
	b.walk() // sem leitura: não há erro
}

func (b *bundler) walk() error {
	doc, loc := b.doc, b.root
	for _, k := range sortedKeys(doc.Definitions) {
		if err := b.schema(doc.Definitions[k], loc); err != nil {
			return err
		}
	}
	for _, k := range sortedKeys(doc.Parameters) {
		if err := b.param(doc.Parameters[k], loc); err != nil {
			return err
		}
	}
	for _, k := range sortedKeys(doc.Responses) {
		if err := b.response(doc.Responses[k], loc); err != nil {
			return err
		}
	}
	for _, p := range sortedKeys(doc.Paths) {
		item := doc.Paths[p]
		if item == nil {
			continue
		}
		if item.Ref != "" {
			return fmt.Errorf("%s: path item $ref refused: %s", Line(p), Line(item.Ref))
		}
		for _, q := range item.Parameters {
			if err := b.param(q, loc); err != nil {
				return err
			}
		}
		for _, m := range methods2 {
			op := item.GetOperation(m)
			if op == nil {
				continue
			}
			for _, q := range op.Parameters {
				if err := b.param(q, loc); err != nil {
					return err
				}
			}
			if op.Responses != nil {
				rs := op.Responses.Map()
				for _, code := range sortedKeys(rs) {
					if err := b.response(rs[code], loc); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

func (b *bundler) schema(s *openapi2.SchemaRef, base *url.URL) error {
	if s == nil {
		return nil
	}
	if s.Ref != "" {
		return b.ref(&s.Ref, "definitions", base)
	}
	v := s.Value
	if v == nil {
		return nil
	}
	for _, sub := range v.AllOf {
		if err := b.schema(sub, base); err != nil {
			return err
		}
	}
	for _, sub := range []*openapi2.SchemaRef{v.Not, v.Items} {
		if err := b.schema(sub, base); err != nil {
			return err
		}
	}
	for _, k := range sortedKeys(v.Properties) {
		if err := b.schema(v.Properties[k], base); err != nil {
			return err
		}
	}
	return b.schema3(v.AdditionalProperties.Schema, base)
}

// schema3 percorre um schema que o openapi2 guarda com o tipo da 3.x
// (additionalProperties).
func (b *bundler) schema3(s *openapi3.SchemaRef, base *url.URL) error {
	if s == nil {
		return nil
	}
	if s.Ref != "" {
		if b.ap3 {
			if name, ok := strings.CutPrefix(s.Ref, "#/definitions/"); ok {
				s.Ref = "#/components/schemas/" + name
			}
			return nil
		}
		return b.ref(&s.Ref, "definitions", base)
	}
	v := s.Value
	if v == nil {
		return nil
	}
	subs := []*openapi3.SchemaRef{v.Not, v.Items, v.AdditionalProperties.Schema}
	subs = append(append(append(subs, v.AllOf...), v.OneOf...), v.AnyOf...)
	for _, k := range sortedKeys(v.Properties) {
		subs = append(subs, v.Properties[k])
	}
	for _, sub := range subs {
		if err := b.schema3(sub, base); err != nil {
			return err
		}
	}
	return nil
}

func (b *bundler) param(p *openapi2.Parameter, base *url.URL) error {
	if p == nil {
		return nil
	}
	if p.Ref != "" {
		return b.ref(&p.Ref, "parameters", base)
	}
	if err := b.schema(p.Schema, base); err != nil {
		return err
	}
	return b.schema(p.Items, base)
}

func (b *bundler) response(r *openapi2.Response, base *url.URL) error {
	if r == nil {
		return nil
	}
	if r.Ref != "" {
		return b.ref(&r.Ref, "responses", base)
	}
	for _, k := range sortedKeys(r.Headers) {
		if h := r.Headers[k]; h != nil {
			if err := b.schema(h.Schema, base); err != nil {
				return err
			}
			if err := b.schema(h.Items, base); err != nil {
				return err
			}
		}
	}
	return b.schema(r.Schema, base)
}

// ref torna local o $ref *r, lido de um documento em base. Ref local da
// raiz fica como está; ref local dentro de um arquivo externo é relativo a
// ele.
func (b *bundler) ref(r *string, kind string, base *url.URL) error {
	if strings.HasPrefix(*r, "#") && base == b.root {
		return nil
	}
	if b.read == nil || base == nil {
		return fmt.Errorf("external reference %s: not read when opening by name", Line(*r))
	}
	u, err := url.Parse(*r)
	if err != nil {
		return fmt.Errorf("invalid external reference %s: %v", Line(*r), err)
	}
	target := base.ResolveReference(u)
	if sameDocument(target, b.root) {
		*r = "#" + target.Fragment
		b.changed = true
		return nil
	}
	name, err := b.load(kind, target)
	if err != nil {
		return err
	}
	*r = "#/" + kind + "/" + escapePointer(name)
	b.changed = true
	return nil
}

func sameDocument(a, b *url.URL) bool {
	x, y := *a, *b
	x.Fragment, y.Fragment = "", ""
	x.RawFragment, y.RawFragment = "", ""
	return x.String() == y.String()
}

var nameChars = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// load copia o alvo para definitions, parameters ou responses da raiz e
// devolve o nome. O mesmo alvo reusa o nome; o nome é reservado antes de
// descer, o que termina os ciclos.
func (b *bundler) load(kind string, target *url.URL) (string, error) {
	key := kind + " " + target.String()
	if n, ok := b.names[key]; ok {
		return n, nil
	}
	file := *target
	file.Fragment, file.RawFragment = "", ""
	f, err := b.file(&file)
	if err != nil {
		return "", err
	}
	v, err := pointer(f.value, target.Fragment)
	if err != nil {
		return "", fmt.Errorf("external reference %s: %v", Line(target.Redacted()), err)
	}
	name := ""
	if segs := strings.Split(strings.Trim(target.Fragment, "/"), "/"); target.Fragment != "" && segs[len(segs)-1] != "" {
		name = unescapePointer(segs[len(segs)-1])
	} else {
		name = strings.TrimSuffix(path.Base(file.Path), path.Ext(file.Path))
	}
	name = strings.Trim(nameChars.ReplaceAllString(name, "_"), "_")
	if name == "" {
		name = kind
	}
	taken := func(n string) bool {
		switch kind {
		case "definitions":
			return b.doc.Definitions[n] != nil
		case "parameters":
			return b.doc.Parameters[n] != nil
		}
		return b.doc.Responses[n] != nil
	}
	for i, base := 2, name; taken(name); i++ {
		name = fmt.Sprintf("%s_%d", base, i)
	}
	b.names[key] = name
	raw, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	bad := func(err error) error {
		return fmt.Errorf("external reference %s: not a Swagger 2.0 %s (%v)", Line(target.Redacted()), kinds[kind], err)
	}
	switch kind {
	case "definitions":
		s := &openapi2.SchemaRef{}
		if err := json.Unmarshal(raw, s); err != nil {
			return "", bad(err)
		}
		if b.doc.Definitions == nil {
			b.doc.Definitions = map[string]*openapi2.SchemaRef{}
		}
		b.doc.Definitions[name] = s
		return name, b.schema(s, f.final)
	case "parameters":
		p := &openapi2.Parameter{}
		if err := json.Unmarshal(raw, p); err != nil {
			return "", bad(err)
		}
		if b.doc.Parameters == nil {
			b.doc.Parameters = map[string]*openapi2.Parameter{}
		}
		b.doc.Parameters[name] = p
		return name, b.param(p, f.final)
	}
	r := &openapi2.Response{}
	if err := json.Unmarshal(raw, r); err != nil {
		return "", bad(err)
	}
	if b.doc.Responses == nil {
		b.doc.Responses = map[string]*openapi2.Response{}
	}
	b.doc.Responses[name] = r
	return name, b.response(r, f.final)
}

var kinds = map[string]string{"definitions": "schema", "parameters": "parameter", "responses": "response"}

// file lê um arquivo referenciado uma vez. YAML ou JSON são lidos pela
// openapi2 (chaves desconhecidas ficam em Extensions) e voltam a JSON
// genérico, para navegar pelo fragmento sem outro pacote de YAML.
func (b *bundler) file(u *url.URL) (*bundled, error) {
	if f, ok := b.files[u.String()]; ok {
		return f, nil
	}
	data, final, err := b.read(u)
	if err != nil {
		return nil, err
	}
	var t openapi2.T
	if err := openapi2.UnmarshalFromData(data, &t); err != nil {
		return nil, fmt.Errorf("external reference %s: %s", Line(u.Redacted()), Line(strings.SplitN(err.Error(), "\n", 2)[0]))
	}
	j, err := json.Marshal(t)
	if err != nil {
		return nil, err
	}
	f := &bundled{final: final}
	if err := json.Unmarshal(j, &f.value); err != nil {
		return nil, err
	}
	if f.final == nil {
		f.final = u
	}
	b.files[u.String()] = f
	return f, nil
}

// pointer navega um ponteiro JSON ("" ou "/" = o documento inteiro).
func pointer(v any, frag string) (any, error) {
	if frag == "" || frag == "/" {
		return v, nil
	}
	if !strings.HasPrefix(frag, "/") {
		return nil, fmt.Errorf("fragment %q is not a JSON pointer", Line(frag))
	}
	for _, seg := range strings.Split(frag[1:], "/") {
		seg = unescapePointer(seg)
		switch x := v.(type) {
		case map[string]any:
			next, ok := x[seg]
			if !ok {
				return nil, fmt.Errorf("%q does not exist in the file", Line(frag))
			}
			v = next
		case []any:
			i, err := strconv.Atoi(seg)
			if err != nil || i < 0 || i >= len(x) {
				return nil, fmt.Errorf("%q does not exist in the file", Line(frag))
			}
			v = x[i]
		default:
			return nil, fmt.Errorf("%q does not exist in the file", Line(frag))
		}
	}
	return v, nil
}
