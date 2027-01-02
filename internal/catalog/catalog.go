// Package catalog dá a cada operação de uma spec o nome do comando (e da
// tool MCP da fatia 4) e as entradas dela: parâmetros, campos do corpo e o
// formato do corpo. Não fala com rede nem com terminal.
package catalog

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"sort"
	"strings"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
)

// Formatos de corpo.
const (
	BodyNone        = "none"
	BodyJSON        = "json"
	BodyMultipart   = "multipart" // multipart/form-data (SPEC-006)
	BodyFile        = "file"      // corpo inteiro é um arquivo (SPEC-006)
	BodyForm        = "form"      // application/x-www-form-urlencoded (SPEC-017)
	BodyUnsupported = "unsupported"
)

// fixedFlags são as flags fixas dos comandos gerados; nenhum parâmetro ou
// campo fica com o nome delas.
var fixedFlags = map[string]bool{
	"header": true, "input": true, "field": true, "param": true,
	"server": true, "dry-run": true, "yes": true, "help": true,
	"server-var": true, "server-item": true, // SPEC-011-26
}

// Param é um parâmetro de path, query ou header.
type Param struct {
	Name        string // nome original
	In          string
	Required    bool
	Description string
	Schema      *openapi3.SchemaRef
	Enum        []any
	Flag        string // nome da flag; vazio: só por -p nome=valor
	NoFlag      string // motivo de não ter flag
	// Credential: header no lugar da credencial de um esquema enviável da
	// spec; sem flag e sem -p, vem do login, da variável ou de -H (SPEC-003-36).
	Credential bool
	// Homonym: outro parâmetro de path, query ou header tem o mesmo nome
	// (SPEC-026). A flag é --<in>-<nome>, e o -p, <in>:<nome>.
	Homonym bool
	// Spec é o parâmetro da spec: exemplos e content (SPEC-013).
	Spec *openapi3.Parameter
}

// Key é como o -p informa o parâmetro: <in>:<nome> no homônimo, o nome nos
// demais (SPEC-026).
func (p Param) Key() string {
	if p.Homonym {
		return p.In + ":" + p.Name
	}
	return p.Name
}

// CredentialHint é o motivo de um parâmetro de credencial não ter flag.
const CredentialHint = "credential: use gh openapi api login, GH_OPENAPI_TOKEN_<API> or -H"

// Field é um campo de primeiro nível de corpo JSON objeto ou multipart.
type Field struct {
	Name        string
	Required    bool
	Description string
	Schema      *openapi3.SchemaRef
	Enum        []any
	Flag        string // vazio: só por -f ou --input
	NoFlag      string // motivo de não ter flag
	File        bool   // campo de arquivo do multipart: recebe caminho
	List        bool   // campo de arquivo que aceita vários
	Secret      bool   // campo de senha do corpo urlencoded (SPEC-017-62)
	// SecretProps e SecretRequired: propriedades de senha de objeto
	// explodido do urlencoded, que vão como campos de topo (D4), e as
	// obrigatórias delas.
	SecretProps, SecretRequired []string
	// ValueSecrets: chaves de senha no const, exemplos, default e enum do
	// objeto explodido do urlencoded (SPEC-022); a CLI não as usa.
	ValueSecrets spec.ValueSecrets
}

// Body descreve o corpo da operação. Operação que aceita JSON e multipart
// (NetBox) é BodyJSON com Format.Multipart preenchido: sem arquivo vai JSON.
type Body struct {
	Kind       string // BodyNone, BodyJSON, BodyMultipart, BodyFile, BodyForm ou BodyUnsupported
	MediaType  string // o JSON escolhido, o multipart, o de arquivo inteiro ou o urlencoded
	MediaTypes []string
	Required   bool
	Schema     *openapi3.SchemaRef // do JSON, do multipart em BodyMultipart ou do urlencoded em BodyForm
	Format     spec.BodyFormat
	Reason     string // BodyUnsupported: o motivo além do formato (urlencoded sem schema objeto)
}

// Upload diz se a operação pode enviar arquivo.
func (b Body) Upload() bool { return b.Format.Upload() }

// Entry é uma operação com o nome final.
type Entry struct {
	Op        spec.Operation
	Words     []string // nome final (o apelido, quando há)
	Generated []string // nome gerado
	Alias     bool
	// Tool é o nome da tool MCP: ToolName(Words), encurtado quando passa
	// de MaxTool caracteres (SPEC-004-28). O comando não encurta.
	Tool   string
	Params []Param
	Fields []Field
	Body   Body
}

// Name é o nome em palavras separadas por espaço.
func (e *Entry) Name() string { return strings.Join(e.Words, " ") }

// Catalog são as entradas de uma spec, em ordem de caminho e método.
type Catalog struct {
	Entries []*Entry
}

// Build monta o catálogo da spec. aliases é o conteúdo do arquivo de
// apelidos, ou nil. Entradas de apelido recusadas voltam em problems e não
// valem.
func Build(doc *openapi3.T, aliases []byte) (*Catalog, []Problem) {
	ops := spec.Operations(doc)
	names := generatedNames(ops)
	creds := credential.Headers(doc) // de todos os esquemas enviáveis (D1)
	c := &Catalog{}
	for i, o := range ops {
		e := &Entry{Op: o, Words: names[i], Generated: names[i]}
		e.Params = params(o, creds)
		e.Body = body(o.Op)
		e.Fields = fields(e.Body, spec.FileFields(o), e.Params)
		for i := range e.Params { // a flag do homônimo repete a de um campo: fica a do campo
			p := &e.Params[i]
			for _, f := range e.Fields {
				if p.Homonym && p.Flag != "" && f.Flag == p.Flag {
					p.Flag, p.NoFlag = "", "flag --"+f.Flag+" is taken by field "+f.Name
				}
			}
		}
		if e.Body.Kind == BodyForm {
			enc := o.Op.RequestBody.Value.Content[e.Body.MediaType].Encoding
			for i := range e.Fields {
				f := &e.Fields[i]
				f.SecretProps, f.SecretRequired = spec.FormSecretProps(doc, enc[f.Name], f.Schema)
				f.ValueSecrets = spec.FormValueSecrets(doc, enc[f.Name], f.Schema, spec.FormDeclarations(e.Body.Schema, f.Name)...)
			}
		}
		c.Entries = append(c.Entries, e)
	}
	problems := c.applyAliases(doc, aliases)
	c.toolNames()
	return c, problems
}

// MaxTool é o tamanho máximo do nome de uma tool MCP aceito pelos clientes.
const MaxTool = 64

// shortTool corta o nome em 55 caracteres e acrescenta "_" e n dígitos hex
// do sha256 do nome inteiro: estável e independente da ordem das operações.
func shortTool(full string, n int) string {
	sum := sha256.Sum256([]byte(full))
	return strings.TrimRight(full[:MaxTool-1-n], "_") + "_" + hex.EncodeToString(sum[:])[:n]
}

// toolNames preenche Entry.Tool depois dos apelidos. Os nomes inteiros já
// são únicos (desempate e apelidos conferem pela forma MCP); só um nome
// curto pode repetir outro.
func (c *Catalog) toolNames() {
	used := map[string]bool{}
	for _, e := range c.Entries {
		if e.Tool = ToolName(e.Words); len(e.Tool) <= MaxTool {
			used[e.Tool] = true
		}
	}
	for _, e := range c.Entries { // em ordem de caminho e método
		full := e.Tool
		if len(full) <= MaxTool {
			continue
		}
		e.Tool = shortTool(full, 8)
		if used[e.Tool] {
			// shortcut: nome curto repetido (colisão de 32 bits) usa 16
			// dígitos; se ainda repetir, a tool repete e o SDK fica com a
			// última. Rever só se acontecer.
			e.Tool = shortTool(full, 16)
		}
		used[e.Tool] = true
	}
}

func hasPrefix(words, prefix []string) bool {
	if len(prefix) > len(words) {
		return false
	}
	for i, w := range prefix {
		if words[i] != w {
			return false
		}
	}
	return true
}

// Find acha o comando de nome mais longo que é prefixo de words e devolve a
// sobra; nil quando nenhum é.
func (c *Catalog) Find(words []string) (*Entry, []string) {
	var best *Entry
	for _, e := range c.Entries {
		if hasPrefix(words, e.Words) && (best == nil || len(e.Words) > len(best.Words)) {
			best = e
		}
	}
	if best == nil {
		return nil, words
	}
	return best, words[len(best.Words):]
}

// Child é uma próxima palavra depois de um prefixo.
type Child struct {
	Word    string
	Command *Entry // o comando que a palavra fecha, se fecha
	Group   bool   // há comandos mais longos por ela
}

// Children lista as palavras que seguem prefix, em ordem alfabética.
func (c *Catalog) Children(prefix []string) []Child {
	by := map[string]*Child{}
	for _, e := range c.Entries {
		if len(e.Words) <= len(prefix) || !hasPrefix(e.Words, prefix) {
			continue
		}
		w := e.Words[len(prefix)]
		ch := by[w]
		if ch == nil {
			ch = &Child{Word: w}
			by[w] = ch
		}
		if len(e.Words) == len(prefix)+1 {
			ch.Command = e
		} else {
			ch.Group = true
		}
	}
	out := make([]Child, 0, len(by))
	for _, ch := range by {
		out = append(out, *ch)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Word < out[j].Word })
	return out
}

func params(o spec.Operation, creds []string) []Param {
	var out []Param
	count := map[string]int{}
	for _, p := range o.Params {
		if p.Value == nil || (p.Value.In != "path" && p.Value.In != "query" && p.Value.In != "header") {
			continue
		}
		v := p.Value
		d := spec.Destinations(o, creds, v.Name)
		pr := Param{Name: v.Name, In: v.In, Required: v.Required, Description: v.Description,
			Schema: v.Schema, Enum: spec.Enum(v.Schema), Flag: norm(v.Name), Spec: v,
			Credential: v.In == "header" && credential.HasFold(creds, v.Name),
			Homonym:    len(d) >= 2 && slices.Contains(d, spec.Place{In: v.In, Name: v.Name})}
		if pr.Homonym && pr.Flag != "" {
			pr.Flag = v.In + "-" + pr.Flag // --query-x (SPEC-026-02)
		}
		out = append(out, pr)
		if !pr.Credential { // a credencial não tira a flag do outro (SPEC-026-18)
			count[norm(v.Name)]++
		}
	}
	// O candidato do homônimo perde para a flag fixa, para o nome de um
	// parâmetro que não é homônimo e para o candidato de outro (SPEC-026-13).
	taken := map[string]int{}
	for _, p := range out {
		switch {
		case p.Homonym:
			taken[p.Flag]++
		case !p.Credential:
			taken[norm(p.Name)] += 2
		}
	}
	for i := range out {
		f := out[i].Flag
		switch {
		case out[i].Credential:
			out[i].Flag, out[i].NoFlag = "", CredentialHint
		case f == "":
			out[i].NoFlag = "name has no letters or digits"
		case fixedFlags[f]:
			out[i].Flag, out[i].NoFlag = "", "same as the fixed flag --"+f
		case out[i].Homonym && taken[f] > 1:
			out[i].Flag, out[i].NoFlag = "", "flag --"+f+" is taken by another parameter"
		case !out[i].Homonym && count[f] > 1:
			out[i].Flag, out[i].NoFlag = "", "flag name same as another parameter"
		}
	}
	return out
}

func body(op *openapi3.Operation) Body {
	rb := op.RequestBody
	if rb == nil || rb.Value == nil || len(rb.Value.Content) == 0 {
		return Body{Kind: BodyNone}
	}
	f := spec.Format(rb.Value.Content)
	b := Body{Kind: BodyUnsupported, MediaTypes: f.All, Required: rb.Value.Required, Format: f}
	switch {
	case f.JSON != "":
		b.Kind, b.MediaType, b.Schema = BodyJSON, f.JSON, rb.Value.Content[f.JSON].Schema
	case f.Multipart != "":
		b.Kind, b.MediaType, b.Schema = BodyMultipart, f.Multipart, rb.Value.Content[f.Multipart].Schema
	case f.File != "": // antes do urlencoded (D1 da SPEC-017)
		b.Kind, b.MediaType = BodyFile, f.File
	case f.Form != "":
		s := rb.Value.Content[f.Form].Schema
		if ok, typ := spec.FormObject(s); !ok {
			b.Reason = spec.FormNotObject(f.Form, typ)
			break
		}
		b.Kind, b.MediaType, b.Schema = BodyForm, f.Form, s
	}
	return b
}

var scalarTypes = map[string]bool{"string": true, "number": true, "integer": true, "boolean": true, "null": true}

// Scalar diz se o schema aceita só tipos escalares ou null: tipo direto, ou
// anyOf/oneOf só de tipos, todos escalares (D2).
func Scalar(s *openapi3.SchemaRef) bool {
	if s == nil || s.Value == nil {
		return false
	}
	v := s.Value
	only := func(t *openapi3.Types) bool {
		ts := t.Slice()
		if len(ts) == 0 {
			return false
		}
		for _, x := range ts {
			if !scalarTypes[x] {
				return false
			}
		}
		return true
	}
	if len(v.AllOf) > 0 || v.Not != nil {
		return false
	}
	if v.Type != nil && len(v.Type.Slice()) > 0 {
		return only(v.Type) && len(v.AnyOf) == 0 && len(v.OneOf) == 0
	}
	subs := append(append(openapi3.SchemaRefs{}, v.AnyOf...), v.OneOf...)
	if len(subs) == 0 {
		return false
	}
	for _, sub := range subs {
		if sub == nil || sub.Value == nil || len(sub.Value.AnyOf)+len(sub.Value.OneOf)+len(sub.Value.AllOf) > 0 || !only(sub.Value.Type) {
			return false
		}
	}
	return true
}

// fields são os campos do corpo objeto (JSON, multipart ou urlencoded).
// Campo de arquivo (files: só do multipart) ganha flag mesmo sendo lista;
// campo de senha do urlencoded também ganha flag (SPEC-017-46).
func fields(b Body, files map[string]bool, ps []Param) []Field {
	if (b.Kind != BodyJSON && b.Kind != BodyMultipart && b.Kind != BodyForm) || b.Schema == nil || b.Schema.Value == nil || len(b.Schema.Value.Properties) == 0 {
		return nil
	}
	s := b.Schema.Value
	paramFlag := map[string]string{}
	for _, p := range ps {
		paramFlag[norm(p.Name)] = p.Name
	}
	var names []string
	count := map[string]int{}
	for n := range s.Properties {
		names = append(names, n)
		count[norm(n)]++
	}
	sort.Strings(names)
	var out []Field
	for _, n := range names {
		ref := s.Properties[n]
		f := Field{Name: n, Schema: ref, Enum: spec.Enum(ref), Required: slices.Contains(s.Required, n)}
		f.List, f.File = files[n]
		f.Secret = b.Kind == BodyForm && spec.Secret(n, ref)
		if ref.Value != nil {
			f.Description = ref.Value.Description
		}
		flag := norm(n)
		switch {
		case ref.Value != nil && ref.Value.ReadOnly:
			// O servidor preenche; segue por -f para quem precisar (SPEC-010).
			f.NoFlag = "read-only"
		case !f.File && !Scalar(ref):
			f.NoFlag = "object, list or composition"
		case flag == "":
			f.NoFlag = "name has no letters or digits"
		case paramFlag[flag] != "":
			f.NoFlag = "same name as parameter " + paramFlag[flag]
		case fixedFlags[flag]:
			f.NoFlag = "same as the fixed flag --" + flag
		case count[flag] > 1:
			f.NoFlag = "flag name same as another field"
		default:
			f.Flag = flag
		}
		out = append(out, f)
	}
	return out
}
