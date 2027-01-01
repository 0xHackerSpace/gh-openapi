package invoke

// Corpo application/x-www-form-urlencoded (SPEC-017): o objeto informado é
// validado como corpo JSON numa cópia da operação e só depois vira o texto
// nome=valor&..., pelo encoding da operação, sobre o mecanismo de style.go.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
)

// formEscaper codifica o corpo: espaço do dado vira "+" (SPEC-017-30).
var formEscaper = Escaper{Space: "+"}

// formType é o media type sem parâmetros do corpo urlencoded.
const formType = "application/x-www-form-urlencoded"

// errFormInput é a recusa do corpo que não é objeto JSON (SPEC-017-07).
var errFormInput = errors.New("the body is application/x-www-form-urlencoded: pass the fields as a JSON object; nothing was sent")

// formPlan é o corpo urlencoded decidido por Prepare, montado depois da
// validação.
type formPlan struct {
	mediaType string
	v31       bool                // 3.1: objeto sem encoding vai como JSON num par (decisão 5)
	swagger2  bool                // collectionFormat e allowEmptyValue do formData
	schema    *openapi3.SchemaRef // o do corpo; campos também dentro de allOf, anyOf e oneOf
	enc       openapi3.Encodings
	raw       map[string]json.RawMessage // os campos, como validados
	vals      map[string]Value           // os mesmos, lidos em ordem
	secret    map[string]bool            // caminhos de senha: campo de topo ou campo/propriedade explodida (D4)
	secrets   []string                   // valores de senha informados, para scrub
	// schemaSecrets: valores de senha dos itens do enum dos campos informados,
	// só na tool (SPEC-022): o problema que os cita perde o motivo.
	schemaSecrets []string
}

// formMode é a forma de um campo no corpo.
type formMode struct {
	json     bool // um par só com o texto JSON (SPEC-017-29, 57)
	style    string
	explode  bool
	reserved bool
	coll     string // Swagger 2.0, lista: o collectionFormat
}

// planForm confere a entrada do corpo urlencoded e devolve a cópia da
// operação e o objeto que a validação usa (sob application/json, como o
// multipart). Nada informado: vai sem corpo (ou recusa se obrigatório).
func planForm(doc *openapi3.T, op spec.Operation, f spec.BodyFormat, in Input) (*formPlan, spec.Operation, []byte, error) {
	rb := op.Op.RequestBody.Value
	mt := rb.Content[f.Form]
	vop := bodyOnly(op, &openapi3.RequestBodyRef{Value: &openapi3.RequestBody{
		Required: rb.Required, Content: openapi3.Content{"application/json": &openapi3.MediaType{Schema: mt.Schema}}}})
	b := bytes.TrimSpace(in.Body)
	if len(b) == 0 {
		return nil, vop, nil, nil // sem corpo, -H Content-Type segue como antes
	}
	if in.Header.Get("Content-Type") != "" {
		return nil, op, nil, errors.New("-H Content-Type does not apply to application/x-www-form-urlencoded: the extension sends the declared media type; nothing was sent")
	}
	obj := map[string]json.RawMessage{} // nome repetido no topo: vale o último, como no JSON
	if b[0] != '{' || json.Unmarshal(b, &obj) != nil {
		return nil, op, nil, errFormInput
	}
	p := &formPlan{mediaType: f.Form, v31: doc.IsOpenAPI31OrLater(), swagger2: spec.Version(doc) == "swagger 2.0",
		enc: mt.Encoding, raw: map[string]json.RawMessage{}, vals: map[string]Value{}, secret: map[string]bool{}}
	p.schema = mt.Schema
	cliOnly := map[string]bool{} // campos que só a CLI envia: o valor permitido traz a senha (SPEC-022)
	for _, k := range sortedKeys(obj) {
		if in.NoSecrets {
			if len(spec.FormValueSecrets(doc, p.encOf(k), p.prop(k)).Required) > 0 {
				cliOnly[k] = true // qualquer valor, também {}, [] e null
			}
			// O enum de toda declaração do campo no corpo esconde o motivo; só
			// a primeira manda o campo para a CLI (SPEC-025, decisões 3 e 5).
			for _, d := range declarations(p.schema, k, map[*openapi3.Schema]bool{}) {
				for _, x := range spec.FormValueSecrets(doc, p.encOf(k), d).Values {
					p.addSchemaSecret(x)
				}
			}
		}
		v, _, err := ReadJSON(string(obj[k]))
		if err != nil {
			return nil, op, nil, &ValidationError{Problems: []Problem{{In: "body", Name: k, Reason: err.Error()}}}
		}
		if (v.Kind == KindList && len(v.Items) == 0) || (v.Kind == KindObject && len(v.Props) == 0) {
			continue // lista e objeto vazios: não informados (SPEC-017-26)
		}
		p.raw[k], p.vals[k] = obj[k], v
		if spec.Secret(k, p.prop(k)) {
			p.secret[k] = true
			p.addSecret(obj[k], v)
		}
		if v.Kind == KindObject && spec.FormExploded(doc, p.encOf(k)) {
			// Propriedade de objeto explodido vai no fio como campo de topo (D4).
			for _, pr := range v.Props {
				if spec.Secret(pr.Name, subProp(p.prop(k), pr.Name)) {
					p.secret[k+"/"+pr.Name] = true
					p.addSecret(nil, pr.Value)
				}
			}
		}
	}
	if in.NoSecrets && len(p.secret)+len(cliOnly) > 0 {
		ks := append(sortedKeys(p.secret), sortedKeys(cliOnly)...)
		sort.Strings(ks)
		if cliOnly[ks[0]] {
			return nil, op, nil, fmt.Errorf("body/%s: this field only goes through the CLI (its allowed values carry a password); nothing was sent", spec.Line(ks[0]))
		}
		return nil, op, nil, fmt.Errorf("body/%s: password fields are not tool inputs; only the CLI sends them; nothing was sent", spec.Line(ks[0]))
	}
	if p.swagger2 {
		// allowEmptyValue do formData (SPEC-017-61): a conversão o copia para o schema do campo.
		var ps []Problem
		for _, k := range sortedKeys(p.raw) {
			if s := p.prop(k); s != nil && s.Value != nil && !s.Value.AllowEmptyValue && p.vals[k].Kind == KindScalar && p.vals[k].Text == "" && bytes.HasPrefix(bytes.TrimSpace(p.raw[k]), []byte(`"`)) {
				ps = append(ps, Problem{In: "body", Name: k, Reason: "empty value is not allowed (allowEmptyValue is not true)"})
			}
		}
		if len(ps) > 0 {
			return nil, op, nil, &ValidationError{Problems: ps}
		}
	}
	// Objeto informado, mesmo vazio, é validado como o JSON (SPEC-017-10);
	// sem par para enviar, vai sem corpo (apply).
	vbody, err := json.Marshal(p.raw)
	if err != nil {
		return nil, op, nil, errFormInput
	}
	return p, vop, vbody, nil
}

// encOf é o encoding do campo k: só de propriedade do schema (SPEC-017-22).
func (p *formPlan) encOf(k string) *openapi3.Encoding {
	if p.prop(k) == nil {
		return nil
	}
	return p.enc[k]
}

// prop é o schema do campo k do corpo, ou nil quando k não é campo.
func (p *formPlan) prop(k string) *openapi3.SchemaRef {
	return subProp(p.schema, k)
}

// declarations são as declarações do campo name no corpo s: no topo e nos
// ramos allOf, anyOf e oneOf, em qualquer profundidade, na ordem de property
// (a primeira é a dela).
func declarations(s *openapi3.SchemaRef, name string, seen map[*openapi3.Schema]bool) []*openapi3.SchemaRef {
	if s == nil || s.Value == nil || seen[s.Value] {
		return nil
	}
	seen[s.Value] = true
	var out []*openapi3.SchemaRef
	if prop, ok := s.Value.Properties[name]; ok {
		out = append(out, prop)
	}
	for _, subs := range []openapi3.SchemaRefs{s.Value.AllOf, s.Value.AnyOf, s.Value.OneOf} {
		for _, sub := range subs {
			out = append(out, declarations(sub, name, seen)...)
		}
	}
	return out
}

// subProp é o schema da propriedade name do objeto s, ou nil.
func subProp(s *openapi3.SchemaRef, name string) *openapi3.SchemaRef {
	return property(s, name, map[*openapi3.Schema]bool{})
}

// addSecret guarda o valor de senha nas formas em que um texto de erro pode
// trazê-lo: o JSON cru, cada texto, e cada texto escapado em JSON, por %q
// (também em ASCII) e como o validador 2020-12 cita ('...' com \" e \'
// trocados).
func (p *formPlan) addSecret(raw json.RawMessage, v Value) {
	add := func(s string) {
		if s != "" {
			p.secrets = append(p.secrets, s)
		}
	}
	if raw != nil {
		var c bytes.Buffer
		if json.Compact(&c, raw) == nil {
			add(c.String())
		}
	}
	var walk func(Value)
	walk = func(v Value) {
		if v.Kind == KindScalar {
			add(v.Text)
			q, _ := json.Marshal(v.Text)
			add(string(q[1 : len(q)-1]))
			gq := strconv.Quote(v.Text)
			add(gq[1 : len(gq)-1])
			add(strings.ReplaceAll(strings.ReplaceAll(gq[1:len(gq)-1], `\"`, `"`), `'`, `\'`))
			aq := strconv.QuoteToASCII(v.Text)
			add(aq[1 : len(aq)-1])
		}
		for _, it := range v.Items {
			walk(it)
		}
		for _, pr := range v.Props {
			walk(pr.Value)
		}
	}
	walk(v)
}

// addSchemaSecret guarda o valor de senha do schema como texto e escapado
// em JSON, como o validador 3.0 cita o enum (json.Marshal).
func (p *formPlan) addSchemaSecret(x any) {
	t, ok := x.(string)
	if !ok {
		b, _ := json.Marshal(x)
		t = string(b)
	}
	q, _ := json.Marshal(t)
	for _, s := range []string{t, string(q[1 : len(q)-1])} {
		if s != "" {
			p.schemaSecrets = append(p.schemaSecrets, s)
		}
	}
}

// scrub troca cada valor de senha informado por ***.
func (p *formPlan) scrub(s string) string {
	if p == nil {
		return s
	}
	vs := append([]string(nil), p.secrets...)
	sort.Slice(vs, func(i, j int) bool { return len(vs[i]) > len(vs[j]) }) // o mais longo antes
	for _, v := range vs {
		s = strings.ReplaceAll(s, v, "***")
	}
	return s
}

// sanitize tira o valor de senha do erro de validação: problema de campo de
// senha ganha motivo fixo, montado do schema (ausente fica como está, sem
// valor); o resto e os avisos passam por scrub (SPEC-017-46).
func (p *formPlan) sanitize(ve *ValidationError) {
	for i, pr := range ve.Problems {
		if pr.In == "body" && p.secretPath(pr.Name) && !strings.Contains(pr.Reason, "missing propert") {
			// Motivo fixo, sem valor: scrub aqui trocaria trechos do texto por *** (senha curta).
			ve.Problems[i].Reason = "the value does not match the schema (password field, value hidden): " + rules(p.schemaAt(pr.Name))
			continue
		}
		if slices.ContainsFunc(p.schemaSecrets, func(s string) bool { return strings.Contains(pr.Reason, s) }) {
			ve.Problems[i].Reason = "the value does not match the schema (allowed values hidden: they carry a password)"
			continue
		}
		ve.Problems[i].Reason = p.scrub(ve.Problems[i].Reason)
	}
	for i, w := range ve.Warnings {
		ve.Warnings[i] = p.scrub(w)
	}
}

// secretPath diz se o caminho do problema é de campo de senha ou fica dentro dele.
func (p *formPlan) secretPath(name string) bool {
	for s := range p.secret {
		if name == s || strings.HasPrefix(name, s+"/") {
			return true
		}
	}
	return false
}

func (p *formPlan) schemaAt(name string) *openapi3.SchemaRef {
	top, rest, _ := strings.Cut(name, "/")
	s := p.prop(top)
	if rest != "" {
		s = subProp(s, rest)
	}
	return s
}

// rules resume o tipo e as restrições declaradas do schema, como a ajuda,
// sem o valor informado.
func rules(s *openapi3.SchemaRef) string {
	var out []string
	if t := spec.TypeName(s); t != "" {
		out = append(out, t)
	}
	return strings.Join(append(out, spec.Constraints(s)...), ", ")
}

// mode decide a forma do campo k pelo encoding (só de propriedade do
// schema, SPEC-017-22), pela versão e pela forma do valor (plano, seção 5).
func (p *formPlan) mode(k string, kind Kind) formMode {
	enc := p.encOf(k)
	m := formMode{style: openapi3.SerializationForm, explode: true}
	// allowReserved false e ausente são iguais na kin-openapi (Lacunas do plano).
	bare := enc == nil || enc.Style == "" && enc.Explode == nil && !enc.AllowReserved
	if enc != nil {
		m.reserved = enc.AllowReserved
	}
	switch {
	case bare && enc != nil && spec.FormJSONMedia(enc.ContentType):
		m.json = true
		return m
	case p.swagger2:
		if kind == KindList {
			if m.coll = spec.FieldCollection(p.prop(k)); m.coll == "" {
				m.coll = "csv"
			}
		}
		return m
	case bare && (enc == nil || enc.ContentType == "") && p.v31 && kind == KindObject:
		m.json = true // 3.1: o contentType padrão de objeto é application/json (decisão 5)
		return m
	}
	if enc != nil && enc.Style != "" {
		m.style = enc.Style
	}
	m.explode = m.style == openapi3.SerializationForm || m.style == openapi3.SerializationDeepObject
	if enc != nil && enc.Explode != nil {
		m.explode = *enc.Explode
	}
	if kind == KindObject && m.explode && (m.style == openapi3.SerializationSpaceDelimited || m.style == openapi3.SerializationPipeDelimited) {
		m.style = openapi3.SerializationForm // objeto explodido (D2)
	}
	return m
}

// nulls recusa null dentro de lista ou de objeto (D3), em qualquer nível.
func nulls(v Value, path []string) error {
	check := func(at []string, x Value, what string) error {
		if x.Kind == KindNull {
			return fmt.Errorf("%s %q is null; null cannot be sent in a form-urlencoded body", what, spec.Line(strings.Join(at, "/")))
		}
		return nulls(x, at)
	}
	for i, it := range v.Items {
		if err := check(append(append([]string(nil), path...), strconv.Itoa(i+1)), it, "item"); err != nil {
			return err
		}
	}
	for _, pr := range v.Props {
		if err := check(append(append([]string(nil), path...), pr.Name), pr.Value, "property"); err != nil {
			return err
		}
	}
	return nil
}

// field monta os pares de um campo e os nomes crus que ele põe no corpo.
func (p *formPlan) field(k string) (pairs []Pair, keys []string, err error) {
	v := p.vals[k]
	m := p.mode(k, v.Kind)
	e := formEscaper
	e.Reserved = m.reserved
	keys = []string{k}
	if m.json {
		var c bytes.Buffer
		json.Compact(&c, p.raw[k])
		return []Pair{{e.Name(k), e.Data(c.String(), "")}}, keys, nil
	}
	if err := nulls(v, nil); err != nil {
		return nil, nil, err
	}
	if m.coll != "" {
		items := make([]string, len(v.Items))
		for i, it := range v.Items {
			if it.Kind != KindScalar {
				return nil, nil, &StyleError{Path: []string{strconv.Itoa(i + 1)}, Reason: "a list item can only be text, number or boolean"}
			}
			items[i] = it.Text
		}
		if sep := spec.Separator(m.coll); sep != "" {
			return []Pair{Delimited(k, items, collectionSep[sep], e)}, keys, nil
		}
		for _, it := range items {
			pairs = append(pairs, Pair{e.Name(k), e.Data(it, "")})
		}
		return pairs, keys, nil
	}
	switch m.style {
	case openapi3.SerializationForm, openapi3.SerializationSpaceDelimited, openapi3.SerializationPipeDelimited, openapi3.SerializationDeepObject:
	default:
		return nil, nil, fmt.Errorf("style %q is not valid for a form-urlencoded field (only form, spaceDelimited, pipeDelimited and deepObject)", spec.Line(m.style))
	}
	if pairs, err = Serialize(k, v, m.style, m.explode, e); err != nil {
		return nil, nil, err
	}
	if v.Kind == KindObject && m.style == openapi3.SerializationForm && m.explode {
		keys = nil
		for _, pr := range v.Props {
			keys = append(keys, pr.Name)
		}
	}
	return pairs, keys, nil
}

// build monta o corpo enviado e o mostrado (senha como ***), com os campos
// em ordem de nome e a ordem informada dentro de cada um (SPEC-017-24).
// Recusa forma que a tabela não define e nome repetido entre campos
// (SPEC-017-25), sem o valor.
func (p *formPlan) build() (data, shown []byte, err error) {
	refuse := func(k, reason string) error {
		return &ValidationError{Problems: []Problem{{In: "body", Name: k, Reason: reason}}}
	}
	by := map[string]string{}
	var sent, masked []Pair
	for _, k := range sortedKeys(p.raw) {
		if p.vals[k].Kind == KindNull {
			continue // null aceito pelo schema: não informado (SPEC-017-27)
		}
		pairs, keys, err := p.field(k)
		if err != nil {
			return nil, nil, refuse(k, err.Error())
		}
		for _, key := range keys {
			if prev, ok := by[key]; ok && prev != k {
				return nil, nil, refuse(k, fmt.Sprintf("the name %q is also sent by field %q", spec.Line(key), spec.Line(prev)))
			}
			by[key] = k
		}
		for i, pr := range pairs {
			sent = append(sent, pr)
			hide := p.secret[k]
			if len(keys) == len(pairs) { // objeto explodido: um par por propriedade
				hide = hide || p.secret[k+"/"+keys[i]]
			}
			if hide {
				pr.Val = "***"
			}
			masked = append(masked, pr)
		}
	}
	return []byte(Join(sent)), []byte(Join(masked)), nil
}

// apply põe o corpo montado na requisição. Corpo vazio (só null) vai sem
// corpo, como nada informado.
func (p *formPlan) apply(req *http.Request, st *callState) ([]byte, error) {
	data, shown, err := p.build()
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		req.Header.Del("Content-Type")
		req.Body, req.ContentLength, req.GetBody = http.NoBody, 0, nil
		return nil, nil
	}
	ct := cleanType(p.mediaType)
	if mediaBase(ct) != formType {
		ct = formType
	}
	req.Header.Set("Content-Type", ct)
	req.Body, req.ContentLength = io.NopCloser(bytes.NewReader(data)), int64(len(data))
	req.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(data)), nil }
	st.form, st.shown = true, shown
	return data, nil
}

// Shown é o corpo urlencoded da requisição de Prepare como o --dry-run o
// mostra: o enviado, com o valor de campo de senha trocado por ***
// (SPEC-017-44). ok falso fora do urlencoded.
func Shown(req *http.Request) ([]byte, bool) {
	st := stateOf(req)
	if st == nil || !st.form {
		return nil, false
	}
	return append([]byte(nil), st.shown...), true
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
