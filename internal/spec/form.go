package spec

import (
	"slices"
	"sort"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
)

// FormObject diz se o schema do corpo urlencoded é objeto (SPEC-017-01, 02):
// ausente, type object, sem type com properties, ou composição allOf só de
// objetos. Senão devolve o tipo, para a mensagem.
func FormObject(s *openapi3.SchemaRef) (bool, string) {
	if formObject(s, map[*openapi3.Schema]bool{}) {
		return true, ""
	}
	return false, TypeName(s)
}

func formObject(s *openapi3.SchemaRef, seen map[*openapi3.Schema]bool) bool {
	if s == nil || s.Value == nil {
		return true
	}
	v := s.Value
	if seen[v] {
		return true
	}
	seen[v] = true
	if ts := v.Type.Slice(); len(ts) > 0 {
		for _, t := range ts {
			if t != "object" && t != "null" {
				return false
			}
		}
		return v.Type.Includes("object")
	}
	if len(v.Properties) > 0 {
		return true
	}
	if len(v.AllOf) == 0 {
		return len(v.AnyOf)+len(v.OneOf) == 0 && v.Not == nil // {} aceita objeto
	}
	for _, sub := range v.AllOf {
		if sub == nil || sub.Value == nil || !formObject(sub, seen) {
			return false
		}
	}
	return true
}

// SecretName diz se o nome é de campo de senha (SPEC-017-62): password ou
// client_secret, sem diferenciar maiúsculas.
func SecretName(name string) bool {
	return strings.EqualFold(name, "password") || strings.EqualFold(name, "client_secret")
}

// Secret diz se o campo do corpo urlencoded é de senha: pelo nome, ou pelo
// format password do schema (também com o "ou null" de anyOf/oneOf).
func Secret(name string, s *openapi3.SchemaRef) bool {
	if SecretName(name) {
		return true
	}
	s = withoutNull(s)
	return s != nil && s.Value != nil && s.Value.Format == "password"
}

// FormNotObject é o motivo da recusa do corpo urlencoded cujo schema não é
// objeto (SPEC-017-02).
func FormNotObject(mediaType, typ string) string {
	if typ == "" {
		typ = "not an object"
	}
	return "the body of this operation is " + Line(mediaType) + " and its schema is not an object (" + Line(typ) + ")"
}

// FormJSONMedia diz se o contentType de um encoding é JSON (application/json
// ou +json), também numa lista separada por vírgula que tenha um
// (SPEC-017-29).
func FormJSONMedia(t string) bool {
	for _, part := range strings.Split(t, ",") {
		b, _, _ := strings.Cut(part, ";")
		if b = strings.ToLower(strings.TrimSpace(b)); b == "application/json" || strings.HasSuffix(b, "+json") {
			return true
		}
	}
	return false
}

// FormExploded diz se um campo objeto do corpo urlencoded vai explodido em
// form, com as propriedades como campos de topo (decisão 5, D2 e D4). enc é
// o encoding do campo, ou nil. É a mesma escolha do invoke para objeto: a CLI
// mascara e a tool deixa de fora as senhas dessas propriedades.
func FormExploded(doc *openapi3.T, enc *openapi3.Encoding) bool {
	bare := enc == nil || enc.Style == "" && enc.Explode == nil && !enc.AllowReserved
	switch {
	case bare && enc != nil && FormJSONMedia(enc.ContentType):
		return false
	case Version(doc) == "swagger 2.0":
		return true
	case bare && (enc == nil || enc.ContentType == "") && doc.IsOpenAPI31OrLater():
		return false // 3.1: objeto sem encoding vai como JSON num par
	}
	style := openapi3.SerializationForm
	if enc != nil && enc.Style != "" {
		style = enc.Style
	}
	explode := style == openapi3.SerializationForm || style == openapi3.SerializationDeepObject
	if enc != nil && enc.Explode != nil {
		explode = *enc.Explode
	}
	return explode && (style == openapi3.SerializationForm || style == openapi3.SerializationSpaceDelimited || style == openapi3.SerializationPipeDelimited)
}

// FormSecretProps são as propriedades de senha do campo objeto s que vão no
// fio como campos de topo (FormExploded), e quais delas o objeto exige.
// Contam também as dos ramos allOf do campo (SPEC-025, decisões 2 e 6);
// basta uma declaração do nome ser de senha. É exigida a que o required do
// campo ou de um ramo allOf cita, ou que todo ramo anyOf (ou todo oneOf)
// exige, fora o ramo null (SPEC-025, decisão 10).
func FormSecretProps(doc *openapi3.T, enc *openapi3.Encoding, s *openapi3.SchemaRef) (all, required []string) {
	s = withoutNull(s)
	if s == nil || s.Value == nil || !FormExploded(doc, enc) {
		return nil, nil
	}
	secret, req := secretProps(false, s)
	for _, n := range sortedSet(secret) {
		all = append(all, n)
		if req[n] {
			required = append(required, n)
		}
	}
	return all, required
}

// secretProps junta os nomes das propriedades de senha declaradas nos
// schemas ss e nos ramos allOf deles (branches: também anyOf e oneOf), em
// qualquer profundidade, e os nomes exigidos: o required desses nós e o que
// todo ramo anyOf (ou todo oneOf) exige (everyRequires). Um nome é de senha
// quando qualquer declaração dele é (Secret).
func secretProps(branches bool, ss ...*openapi3.SchemaRef) (map[string]bool, map[string]bool) {
	secret, req, seen := map[string]bool{}, map[string]bool{}, map[*openapi3.Schema]bool{}
	var walk func(*openapi3.SchemaRef)
	walk = func(r *openapi3.SchemaRef) {
		if r == nil || r.Value == nil || seen[r.Value] {
			return
		}
		seen[r.Value] = true
		for n, p := range r.Value.Properties {
			if Secret(n, p) {
				secret[n] = true
			}
		}
		for _, n := range r.Value.Required {
			req[n] = true
		}
		for _, alt := range []openapi3.SchemaRefs{r.Value.AnyOf, r.Value.OneOf} {
			for n := range everyRequires(alt, map[*openapi3.Schema]bool{r.Value: true}) {
				req[n] = true
			}
		}
		subs := r.Value.AllOf
		if branches {
			subs = slices.Concat(r.Value.AllOf, r.Value.AnyOf, r.Value.OneOf)
		}
		for _, b := range subs {
			walk(b)
		}
	}
	for _, s := range ss {
		walk(s)
	}
	return secret, req
}

// everyRequires são os nomes que todo ramo não null de alt exige: pelo
// required dele, de um ramo allOf dele, ou de todo ramo anyOf/oneOf dele.
// Ramo já no caminho (ciclo) não exige nada.
func everyRequires(alt openapi3.SchemaRefs, path map[*openapi3.Schema]bool) map[string]bool {
	var out map[string]bool
	for _, b := range alt {
		if b != nil && b.Value != nil && slices.Equal(b.Value.Type.Slice(), []string{"null"}) {
			continue
		}
		got := requiredBy(b, path)
		if out == nil {
			out = got
			continue
		}
		for n := range out {
			if !got[n] {
				delete(out, n)
			}
		}
	}
	return out
}

// requiredBy são os nomes que todo valor aceito por r traz (everyRequires).
func requiredBy(r *openapi3.SchemaRef, path map[*openapi3.Schema]bool) map[string]bool {
	out := map[string]bool{}
	if r == nil || r.Value == nil || path[r.Value] {
		return out
	}
	path[r.Value] = true
	defer delete(path, r.Value)
	for _, n := range r.Value.Required {
		out[n] = true
	}
	for _, b := range r.Value.AllOf {
		for n := range requiredBy(b, path) {
			out[n] = true
		}
	}
	for _, alt := range []openapi3.SchemaRefs{r.Value.AnyOf, r.Value.OneOf} {
		for n := range everyRequires(alt, path) {
			out[n] = true
		}
	}
	return out
}

// ValueSecrets são as chaves de senha nos valores do schema de um campo
// objeto explodido do corpo urlencoded (SPEC-022).
type ValueSecrets struct {
	Keys     []string // toda chave de senha achada, com a grafia da spec: sai do schema da tool
	Required []string // as que o const, todo item do enum ou todo ramo exigem; vazio: o campo não é senha
	Values   []any    // os valores dessas chaves nos itens do enum, os que o validador 3.0 cita: tirados do erro de validação da tool (plano, decisão 1)
}

// FormValueSecrets acha as chaves de senha no const, example, examples,
// default e itens do enum do campo s, também nos ramos anyOf, oneOf e allOf
// (SPEC-025). A chave é de senha pelo nome (SecretName, em qualquer caixa)
// ou por ser propriedade de senha declarada (Secret); só a chave de topo do
// valor conta. A propriedade declarada vale em qualquer ramo de s e das
// outras declarações do campo no corpo (decls: FormDeclarations). Vazio
// quando o campo não vai explodido (FormExploded).
func FormValueSecrets(doc *openapi3.T, enc *openapi3.Encoding, s *openapi3.SchemaRef, decls ...*openapi3.SchemaRef) ValueSecrets {
	if s == nil || s.Value == nil || !FormExploded(doc, enc) {
		return ValueSecrets{}
	}
	secret, _ := secretProps(true, append([]*openapi3.SchemaRef{s}, decls...)...)
	w := &valueWalk{secret: secret, keys: map[string]bool{}}
	w.collect(s, map[*openapi3.Schema]bool{})
	out := ValueSecrets{Keys: sortedSet(w.keys), Values: w.vals}
	if ok, ks := w.requires(s, map[*openapi3.Schema]bool{}); ok {
		set := map[string]bool{}
		for _, k := range ks {
			set[k] = true
		}
		out.Required = sortedSet(set)
	}
	return out
}

type valueWalk struct {
	secret map[string]bool // as propriedades de senha declaradas no campo, em todo ramo e declaração
	keys   map[string]bool
	vals   []any
}

// keysOf são as chaves de senha do valor x, quando objeto.
func (w *valueWalk) keysOf(x any) []string {
	m, _ := x.(map[string]any)
	var out []string
	for k := range m {
		if SecretName(k) || w.secret[k] {
			out = append(out, k)
		}
	}
	return out
}

// collect junta as chaves de senha de r e dos seus ramos, e os valores delas
// nos itens do enum.
func (w *valueWalk) collect(r *openapi3.SchemaRef, seen map[*openapi3.Schema]bool) {
	if r == nil || r.Value == nil || seen[r.Value] {
		return
	}
	v := r.Value
	seen[v] = true
	for _, x := range append([]any{v.Const, v.Example, v.Default}, append(slices.Clone(v.Examples), v.Enum...)...) {
		for _, k := range w.keysOf(x) {
			w.keys[k] = true
		}
	}
	// Só o enum: é o único valor que o validador cita (o legado; o 2020-12 diz
	// só "'enum' failed" e "'const' failed", e o legado ignora const).
	// Exemplo e default esconderiam o motivo de outro campo (issue #118).
	for _, x := range v.Enum {
		m, _ := x.(map[string]any)
		for _, k := range w.keysOf(x) {
			w.vals = append(w.vals, m[k])
		}
	}
	for _, b := range slices.Concat(v.AnyOf, v.OneOf, v.AllOf) {
		w.collect(b, seen)
	}
}

// requires diz se todo valor que r aceita traz a senha (decisões 1, 3 e 4):
// const com a chave, enum com a chave em todo item, anyOf/oneOf com todo
// ramo assim, ou algum ramo allOf assim (SPEC-025, decisão 1). Ramo null,
// sem const/enum ou já no caminho (ciclo) não exige.
func (w *valueWalk) requires(r *openapi3.SchemaRef, path map[*openapi3.Schema]bool) (bool, []string) {
	if r == nil || r.Value == nil || path[r.Value] {
		return false, nil
	}
	v := r.Value
	path[v] = true
	defer delete(path, v)
	ok, out := false, []string(nil)
	if ks := w.keysOf(v.Const); len(ks) > 0 {
		ok, out = true, append(out, ks...)
	}
	all := func(n int, at func(int) (bool, []string)) {
		var ks []string
		for i := range n {
			b, k := at(i)
			if !b {
				return
			}
			ks = append(ks, k...)
		}
		if n > 0 {
			ok, out = true, append(out, ks...)
		}
	}
	all(len(v.Enum), func(i int) (bool, []string) { k := w.keysOf(v.Enum[i]); return len(k) > 0, k })
	for _, bs := range []openapi3.SchemaRefs{v.AnyOf, v.OneOf} {
		all(len(bs), func(i int) (bool, []string) { return w.requires(bs[i], path) })
	}
	for _, b := range v.AllOf {
		if req, ks := w.requires(b, path); req {
			ok, out = true, append(out, ks...)
		}
	}
	return ok, out
}

func sortedSet(m map[string]bool) []string {
	if len(m) == 0 {
		return nil
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// FormDeclarations são as declarações do campo name no corpo s: no topo e
// nos ramos allOf, anyOf e oneOf, em qualquer profundidade, na ordem de
// busca da propriedade (a primeira é a que vale para o campo).
func FormDeclarations(s *openapi3.SchemaRef, name string) []*openapi3.SchemaRef {
	var out []*openapi3.SchemaRef
	seen := map[*openapi3.Schema]bool{}
	var walk func(*openapi3.SchemaRef)
	walk = func(r *openapi3.SchemaRef) {
		if r == nil || r.Value == nil || seen[r.Value] {
			return
		}
		seen[r.Value] = true
		if p, ok := r.Value.Properties[name]; ok {
			out = append(out, p)
		}
		for _, b := range slices.Concat(r.Value.AllOf, r.Value.AnyOf, r.Value.OneOf) {
			walk(b)
		}
	}
	walk(s)
	return out
}
