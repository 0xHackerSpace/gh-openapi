package invoke

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
)

// text/json é JSON (SPEC-006-33); o validador da kin-openapi não o conhece.
func init() { openapi3filter.RegisterBodyDecoder("text/json", openapi3filter.JSONBodyDecoder) }

// File é um arquivo indicado numa chamada (SPEC-006).
type File struct {
	Field string // campo do multipart; "" = corpo inteiro
	Path  string // como informado
}

// Tetos do total de arquivos de uma chamada (decisão 2, D1): na CLI o
// padrão, mudável por --max-upload até MaxUploadLimit; na tool, fixo.
var (
	CLIMaxUpload   int64 = 100 << 20
	MaxUploadLimit int64 = 1024 << 20
	ToolMaxUpload  int64 = 20 << 20
)

// Tempo do upload (decisão 3): o envio falha se ficar UploadIdle sem
// progresso; depois do envio a resposta tem Timeout; a chamada inteira,
// UploadTotal. Trocáveis em teste.
var (
	UploadIdle  = 30 * time.Second
	UploadTotal = 10 * time.Minute
)

// Part é uma parte do envio, para o --dry-run. Nunca traz o conteúdo do
// arquivo.
type Part struct {
	Field, Path, Filename, ContentType string
	Size                               int64  // arquivo
	Text                               string // campo de texto (valor como enviado)
	File                               bool
}

// Upload diz se a requisição de Prepare tem corpo multipart ou de arquivo
// inteiro (com ou sem arquivo) e devolve o formato do
// corpo (multipart/form-data ou o tipo do corpo inteiro) e as partes.
func Upload(req *http.Request) (format string, parts []Part, ok bool) {
	st := stateOf(req)
	if st == nil || !st.upload {
		return "", nil, false
	}
	return st.format, append([]Part(nil), st.parts...), true
}

// TooBigError é o total de arquivos acima do teto da chamada. Total -1:
// a leitura passou do teto (arquivo que cresceu, entrada padrão).
type TooBigError struct {
	Total, Limit int64
	Note         string // como mudar o teto ("--max-upload") ou "fixed"
}

func (e *TooBigError) Error() string {
	got := "the files total " + Size(e.Total)
	if e.Total < 0 {
		got = "the files exceeded the limit while being read"
	}
	limit := Size(e.Limit)
	if e.Note != "" {
		limit += " (" + e.Note + ")"
	}
	return fmt.Sprintf("%s; the per-call limit is %s; nothing was sent", got, limit)
}

// ErrNoUploadDir é a recusa de arquivo quando nenhum arquivo pode ser lido
// (servidor MCP sem pasta autorizada; SPEC-006-13).
var ErrNoUploadDir = errors.New("this tool does not read files: the MCP server was started without an authorized directory. Ask the person to restart it with gh openapi mcp <api> --upload-dir <directory>; nothing was sent")

// plan é o envio com arquivo decidido por Prepare, montado depois da
// validação.
type plan struct {
	multipart bool
	obj       map[string]json.RawMessage // campos de texto
	files     []File                     // por campo, na ordem informada
	enc       openapi3.Encodings
	props     openapi3.Schemas
	declared  []string // tipos do corpo inteiro
}

func hasFieldFile(fs []File) bool {
	for _, f := range fs {
		if f.Field != "" {
			return true
		}
	}
	return false
}

// bodyOnly devolve uma cópia da operação com o requestBody trocado (nil:
// sem corpo), para validar sem mexer na spec.
func bodyOnly(op spec.Operation, rb *openapi3.RequestBodyRef) spec.Operation {
	o := *op.Op
	o.RequestBody = rb
	op.Op = &o
	return op
}

// planMultipart confere arquivos e campos de texto e devolve o objeto que
// a validação usa: os campos de texto mais "" por arquivo indicado (nunca o
// conteúdo), sob application/json numa cópia da operação.
func planMultipart(op spec.Operation, f spec.BodyFormat, in Input) (*plan, spec.Operation, []byte, error) {
	rb := op.Op.RequestBody.Value
	mt := rb.Content[f.Multipart]
	if in.Header.Get("Content-Type") != "" {
		return nil, op, nil, errors.New("-H Content-Type does not apply to multipart/form-data: the boundary belongs to the extension; nothing was sent")
	}
	fileFields := spec.FileFields(op)
	obj := map[string]json.RawMessage{}
	if b := bytes.TrimSpace(in.Body); len(b) > 0 {
		if b[0] != '{' || json.Unmarshal(b, &obj) != nil {
			return nil, op, nil, errors.New("the body is multipart/form-data: text fields go as a JSON object; nothing was sent")
		}
	}
	for k := range obj {
		if _, ok := fileFields[k]; ok {
			return nil, op, nil, fmt.Errorf("field %s is a file: provide the file path; nothing was sent", spec.Line(k))
		}
	}
	count := map[string]int{}
	for _, fl := range in.Files {
		if fl.Field == "" {
			return nil, op, nil, errors.New("the body is multipart/form-data: give each file under its own field; nothing was sent")
		}
		list, ok := fileFields[fl.Field]
		if !ok {
			return nil, op, nil, fmt.Errorf("field %s is not a file field of this operation; nothing was sent", spec.Line(fl.Field))
		}
		if count[fl.Field]++; !list && count[fl.Field] > 1 {
			return nil, op, nil, fmt.Errorf("field %s takes a single file; nothing was sent", spec.Line(fl.Field))
		}
	}
	v := map[string]any{}
	for k, raw := range obj {
		v[k] = raw
	}
	for field, n := range count {
		if fileFields[field] {
			v[field] = make([]string, n)
		} else {
			v[field] = ""
		}
	}
	var vbody []byte
	if len(v) > 0 {
		vbody, _ = json.Marshal(v)
	}
	vop := bodyOnly(op, &openapi3.RequestBodyRef{Value: &openapi3.RequestBody{
		Required: rb.Required, Content: openapi3.Content{"application/json": &openapi3.MediaType{Schema: mt.Schema}}}})
	if len(obj) == 0 && len(in.Files) == 0 {
		return nil, vop, nil, nil // nada informado: vai sem corpo (ou recusa se obrigatório)
	}
	p := &plan{multipart: true, obj: obj, enc: mt.Encoding}
	if mt.Schema != nil && mt.Schema.Value != nil {
		p.props = mt.Schema.Value.Properties
	}
	p.files = append(p.files, in.Files...)
	sort.SliceStable(p.files, func(i, j int) bool { return p.files[i].Field < p.files[j].Field })
	return p, vop, vbody, nil
}

// planFile confere o corpo inteiro arquivo: um arquivo, sem campos.
func planFile(op spec.Operation, f spec.BodyFormat, in Input) (*plan, spec.Operation, error) {
	vop := bodyOnly(op, nil)
	what := strings.Join(f.FileTypes, ", ")
	if len(bytes.TrimSpace(in.Body)) > 0 {
		return nil, op, fmt.Errorf("the body of this operation is the whole file (%s): provide only the file path, without fields; nothing was sent", spec.Line(what))
	}
	for _, fl := range in.Files {
		if fl.Field != "" {
			return nil, op, fmt.Errorf("field %s: the body of this operation is the whole file (%s), without fields; nothing was sent", spec.Line(fl.Field), spec.Line(what))
		}
	}
	switch len(in.Files) {
	case 0:
		if op.Op.RequestBody.Value.Required {
			return nil, op, &ValidationError{Problems: []Problem{{In: "body", Reason: "required: provide the file path (" + spec.Line(what) + ")"}}}
		}
		return nil, vop, nil
	case 1:
	default:
		return nil, op, errors.New("the body of this operation is a single file; nothing was sent")
	}
	return &plan{files: in.Files, declared: f.FileTypes}, vop, nil
}

type opened struct {
	File
	r    io.ReadCloser
	name string
	size int64
}

// build abre os arquivos (com as conferências do Opener), confere o teto
// antes de ler e monta o corpo em memória (D1). Devolve o corpo, o
// Content-Type e as partes.
func (p *plan) build(in Input) ([]byte, string, []Part, error) {
	limit := in.MaxUpload
	if limit <= 0 {
		limit = CLIMaxUpload
	}
	tooBig := func(total int64) error { return &TooBigError{Total: total, Limit: limit, Note: in.LimitNote} }
	if in.Open == nil && len(p.files) > 0 {
		return nil, "", nil, ErrNoUploadDir
	}
	var fs []opened
	defer func() {
		for _, f := range fs {
			f.r.Close()
		}
	}()
	var total int64
	for _, fl := range p.files {
		r, name, size, err := in.Open.Open(fl.Path)
		if err != nil {
			where := "body file"
			if fl.Field != "" {
				where = "field " + spec.Line(fl.Field)
			}
			return nil, "", nil, fmt.Errorf("%s: %s; nothing was sent", where, spec.Line(err.Error()))
		}
		fs = append(fs, opened{fl, r, name, size})
		if size > 0 {
			total += size
		}
	}
	if total > limit {
		return nil, "", nil, tooBig(total)
	}
	remaining := limit
	var buf bytes.Buffer
	copyFile := func(w io.Writer, f opened) (int64, error) {
		n, err := io.Copy(w, io.LimitReader(f.r, remaining+1))
		if err != nil {
			return 0, fmt.Errorf("%s: read error (%s); nothing was sent", spec.Line(f.Path), spec.Line(err.Error()))
		}
		if n > remaining {
			return 0, tooBig(-1)
		}
		remaining -= n
		return n, nil
	}
	if !p.multipart {
		f := fs[0]
		ctype, err := bodyType(p.declared, in.Header.Get("Content-Type"), f.name)
		if err != nil {
			return nil, "", nil, err
		}
		n, err := copyFile(&buf, f)
		if err != nil {
			return nil, "", nil, err
		}
		return buf.Bytes(), ctype, []Part{{Path: f.Path, Filename: f.name, ContentType: ctype, Size: n, File: true}}, nil
	}
	w := multipart.NewWriter(&buf)
	var parts []Part
	keys := make([]string, 0, len(p.obj))
	for k := range p.obj {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		ps, err := writeText(w, k, p.obj[k], spec.Separator(spec.FieldCollection(p.props[k])))
		if err != nil {
			return nil, "", nil, err
		}
		parts = append(parts, ps...)
	}
	for _, f := range fs {
		ctype := partType(p.enc, p.props[f.Field], f.Field, f.name)
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", multipart.FileContentDisposition(f.Field, f.name))
		h.Set("Content-Type", ctype)
		pw, err := w.CreatePart(h)
		if err != nil {
			return nil, "", nil, err
		}
		n, err := copyFile(pw, f)
		if err != nil {
			return nil, "", nil, err
		}
		parts = append(parts, Part{Field: f.Field, Path: f.Path, Filename: f.name, ContentType: ctype, Size: n, File: true})
	}
	if err := w.Close(); err != nil {
		return nil, "", nil, err
	}
	return buf.Bytes(), w.FormDataContentType(), parts, nil
}

// quote escapa o nome do campo no Content-Disposition, como o
// mime/multipart faz (aspas, barra, CR e LF).
var quote = strings.NewReplacer("\\", "\\\\", `"`, "\\\"", "\r", "%0D", "\n", "%0A")

// writeText escreve um campo de texto: escalar como texto (string sem
// aspas; número e booleano com os dígitos como vieram), null omitido, lista
// de escalares uma parte por item, objeto ou lista com objeto uma parte JSON
// (SPEC-006-20). Com sep (collectionFormat de Swagger 2.0 que não é multi),
// a lista de escalares vai numa parte só, com os itens juntados
// (SPEC-007-26).
func writeText(w *multipart.Writer, k string, raw json.RawMessage, sep string) ([]Part, error) {
	raw = bytes.TrimSpace(raw)
	scalar := func(v json.RawMessage) (string, bool) {
		switch {
		case len(v) == 0 || v[0] == '{' || v[0] == '[':
			return "", false
		case v[0] == '"':
			var s string
			json.Unmarshal(v, &s)
			return s, true
		}
		return string(v), true
	}
	text := func(v string) (Part, error) {
		pw, err := w.CreateFormField(k)
		if err == nil {
			_, err = io.WriteString(pw, v)
		}
		return Part{Field: k, Text: v}, err
	}
	if bytes.Equal(raw, []byte("null")) {
		return nil, nil
	}
	if s, ok := scalar(raw); ok {
		p, err := text(s)
		return []Part{p}, err
	}
	if raw[0] == '[' {
		var items []json.RawMessage
		json.Unmarshal(raw, &items)
		all := true
		for _, it := range items {
			if _, ok := scalar(bytes.TrimSpace(it)); !ok {
				all = false
			}
		}
		if all {
			var out []Part
			var joined []string
			for _, it := range items {
				it = bytes.TrimSpace(it)
				if bytes.Equal(it, []byte("null")) {
					continue
				}
				s, _ := scalar(it)
				if sep != "" {
					joined = append(joined, s)
					continue
				}
				p, err := text(s)
				if err != nil {
					return nil, err
				}
				out = append(out, p)
			}
			if len(joined) > 0 {
				p, err := text(strings.Join(joined, sep))
				return []Part{p}, err
			}
			return out, nil
		}
	}
	var c bytes.Buffer
	json.Compact(&c, raw)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="`+quote.Replace(k)+`"`)
	h.Set("Content-Type", "application/json")
	pw, err := w.CreatePart(h)
	if err == nil {
		_, err = pw.Write(c.Bytes())
	}
	return []Part{{Field: k, Text: c.String(), ContentType: "application/json"}}, err
}

// mediaBase é o media type sem parâmetros, em minúsculas.
func mediaBase(t string) string {
	b, _, _ := strings.Cut(t, ";")
	return strings.ToLower(strings.TrimSpace(b))
}

// cleanType passa o tipo por ParseMediaType/FormatMediaType: texto da spec
// ou de -H não leva CR/LF ao header. "" quando vazio ou inválido.
func cleanType(t string) string {
	mt, params, err := mime.ParseMediaType(t)
	if err != nil {
		return ""
	}
	return mime.FormatMediaType(mt, params)
}

// extType é o tipo deduzido da extensão do nome, ou "".
func extType(name string) string {
	if ext := filepath.Ext(name); ext != "" {
		return cleanType(mime.TypeByExtension(ext))
	}
	return ""
}

// partType é o tipo de uma parte de arquivo: o declarado na spec quando é
// concreto e não o genérico octet-stream (encoding, depois
// contentMediaType), senão o da extensão, senão octet-stream (SPEC-006-19).
func partType(enc openapi3.Encodings, prop *openapi3.SchemaRef, field, filename string) string {
	specific := func(t string) string {
		if t == "" || strings.ContainsAny(t, "*,") || mediaBase(t) == "application/octet-stream" {
			return ""
		}
		return cleanType(t)
	}
	if e := enc[field]; e != nil {
		if t := specific(e.ContentType); t != "" {
			return t
		}
	}
	if t := specific(spec.FileMediaType(prop)); t != "" {
		return t
	}
	if t := extType(filename); t != "" {
		return t
	}
	return "application/octet-stream"
}

// fits diz se o tipo t cabe no declarado (concreto igual ou curinga).
func fits(declared, t string) bool {
	d, b := mediaBase(declared), mediaBase(t)
	return d == "*/*" || d == b || (strings.HasSuffix(d, "/*") && strings.HasPrefix(b, strings.TrimSuffix(d, "*")))
}

// bodyType é o tipo do corpo inteiro arquivo (SPEC-006-35): -H Content-Type
// que caiba num declarado; senão o declarado concreto (o que casa com a
// extensão, senão o primeiro); senão, com curinga, o da extensão que caiba.
func bodyType(declared []string, header, filename string) (string, error) {
	what := spec.Line(strings.Join(declared, ", "))
	if header != "" {
		h := cleanType(header)
		for _, d := range declared {
			if h != "" && fits(d, h) {
				return h, nil
			}
		}
		return "", fmt.Errorf("-H Content-Type %s does not fit the declared body (%s); nothing was sent", spec.Line(header), what)
	}
	ext := extType(filename)
	var concrete []string
	for _, d := range declared {
		if !strings.Contains(d, "*") {
			if mediaBase(d) == mediaBase(ext) {
				return cleanType(d), nil
			}
			concrete = append(concrete, d)
		}
	}
	if len(concrete) > 0 {
		if t := cleanType(concrete[0]); t != "" {
			return t, nil
		}
	}
	for _, d := range declared {
		if ext != "" && fits(d, ext) {
			return ext, nil
		}
	}
	return "", fmt.Errorf("the body is %s; the extension %q does not indicate a type that fits; use a file with the extension of the type (on the CLI, or provide -H \"Content-Type: <type>\"); nothing was sent", what, filepath.Ext(filename))
}

// uploadTimeoutError é a causa do cancelamento por tempo de um upload.
type uploadTimeoutError struct{ msg string }

func (e *uploadTimeoutError) Error() string { return e.msg }

// Minutes escreve um prazo como "10 min" quando é em minutos inteiros.
func Minutes(d time.Duration) string {
	if d >= time.Minute && d%time.Minute == 0 {
		return fmt.Sprintf("%d min", d/time.Minute)
	}
	return Seconds(d)
}

// uploadTimer aplica a regra de tempo do upload: reinicia UploadIdle a cada
// leitura do corpo com bytes; no fim do corpo (ou quando Do volta) troca
// para Timeout, que cobre a resposta.
type uploadTimer struct {
	mu     sync.Mutex
	t      *time.Timer
	sent   bool
	cancel context.CancelCauseFunc
	idle   time.Duration
}

func newUploadTimer(cancel context.CancelCauseFunc) *uploadTimer {
	u := &uploadTimer{cancel: cancel, idle: UploadIdle}
	idle := &uploadTimeoutError{fmt.Sprintf("the file upload made no progress for %s; nothing was resent; the API may have received part of it", Seconds(UploadIdle))}
	u.t = time.AfterFunc(u.idle, func() { cancel(idle) })
	return u
}

func (u *uploadTimer) progress() {
	u.mu.Lock()
	defer u.mu.Unlock()
	if !u.sent {
		u.t.Reset(u.idle)
	}
}

// done marca o fim do envio e começa o prazo da resposta.
func (u *uploadTimer) done() {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.sent {
		return
	}
	u.sent = true
	u.t.Stop()
	resp := &uploadTimeoutError{fmt.Sprintf("the API did not respond within %s after the upload; nothing was resent; the request may have reached the API", Seconds(Timeout))}
	u.t = time.AfterFunc(Timeout, func() { u.cancel(resp) })
}

func (u *uploadTimer) stop() {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.sent = true
	u.t.Stop()
}

// progressReader é o corpo do upload: avisa o timer a cada leitura.
type progressReader struct {
	r *bytes.Reader
	u *uploadTimer
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if n > 0 {
		p.u.progress()
	}
	if err == io.EOF {
		p.u.done()
	}
	return n, err
}

func (p *progressReader) Close() error { return nil }

// RedirectError é o redirect recusado de um upload (decisão 7): o arquivo
// não é enviado de novo, nem na mesma origem.
type RedirectError struct {
	Status int
	To     string // URL redigida e com a credencial mascarada
}

func (e *RedirectError) Error() string {
	return fmt.Sprintf("the API redirected the upload (HTTP %d) to %s; the file was not sent again", e.Status, e.To)
}

// noRedirect recusa todo redirect de um upload.
func noRedirect(orig *http.Request) func(*http.Request, []*http.Request) error {
	secrets := secretsOf(orig)
	return func(req *http.Request, _ []*http.Request) error {
		code := 0
		if req.Response != nil {
			code = req.Response.StatusCode
		}
		to := spec.Line(req.URL.Redacted())
		for _, v := range secrets {
			to = strings.ReplaceAll(to, v, "***")
		}
		return &RedirectError{Status: code, To: to}
	}
}
