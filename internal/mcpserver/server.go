// Package mcpserver serve as operações de uma API registrada como tools MCP.
// Não tem regra própria de nome, validação, credencial nem envio: o nome vem
// do catálogo, a validação, a montagem e o envio vêm de invoke, e a
// credencial vem de quem chama (Options.Auth). O pacote só traduz entrada
// da tool em invoke.Input e o resultado de invoke em resultado da tool. Não
// lê chaveiro, terminal nem flags.
package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/0xHackerSpace/gh-openapi/internal/catalog"
	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/0xHackerSpace/gh-openapi/internal/files"
	"github.com/0xHackerSpace/gh-openapi/internal/invoke"
	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Options é o que o servidor precisa de uma API registrada.
type Options struct {
	API     string
	Version string // versão da extensão, para o handshake
	Doc     *openapi3.T
	Base    string // endereço base: invoke.Base(doc, reg.Base, "")
	Catalog *catalog.Catalog
	// Auth dá a credencial da API; é chamada a cada chamada de tool, para
	// login e logout valerem sem reiniciar (SPEC-004-23). Nil: sem
	// credencial própria.
	Auth func() (*credential.Credential, error)
	// Files abre os arquivos de upload, só das pastas autorizadas pela
	// pessoa ao iniciar (Dirs, para a descrição); nil: upload desligado
	// (SPEC-006-12, 13). Nenhuma entrada de tool muda isso.
	Files files.Opener
	Dirs  []string
}

// New monta o servidor com uma tool por entrada do catálogo, sem filtro
// (SPEC-004-08).
func New(o Options) *mcp.Server {
	version := o.Version
	if version == "" {
		version = "dev"
	}
	s := mcp.NewServer(&mcp.Implementation{Name: "gh-openapi " + o.API, Version: version}, &mcp.ServerOptions{Instructions: instructions(o)})
	for _, e := range o.Catalog.Entries {
		in := buildInput(e)
		schema, err := json.Marshal(in.schema)
		if err != nil {
			// shortcut: valor da spec que não vira JSON (não acontece com
			// spec lida de JSON ou YAML); a tool fica sem entrada própria.
			schema = []byte(`{"type":"object"}`)
		}
		s.AddTool(&mcp.Tool{
			Name:        e.Tool,
			Description: description(o, e, in),
			InputSchema: json.RawMessage(schema),
			Annotations: annotations(e.Op.Method),
		}, handler(o, e, in))
	}
	return s
}

// instructions diz uma vez, para o agente, os tetos de toda tool
// (SPEC-005-02, 29) e a regra do upload (SPEC-006-03).
func instructions(o Options) string {
	return fmt.Sprintf("Cada tool é uma operação da API. Toda requisição tem tempo máximo de %s e toda resposta, teto de %s lidos; nada é reenviado. "+
		"O corpo da resposta (ou, com %s=true, a lista de itens) tem teto de %s no resultado da tool; as linhas de status, resumo e avisos ficam fora dele. "+
		"Sem paginar, corpo acima do teto é erro: use filtros ou página menor. Só as tools com a linha \"Paginável\" na descrição buscam todas as páginas; as outras não têm a entrada %s. ",
		invoke.Seconds(invoke.Timeout), invoke.Size(invoke.MaxBody), pagingProp, invoke.Size(int64(invoke.ToolLimits.Bytes)), pagingProp) + uploadRule(o)
}

// uploadRule é a regra do upload pela tool, para Instructions e descrição.
func uploadRule(o Options) string {
	if o.Files == nil {
		return "Upload de arquivo desligado neste servidor (iniciado sem --upload-dir): as tools de upload recusam arquivo."
	}
	return fmt.Sprintf("Upload: os campos de arquivo recebem o caminho de um arquivo dentro de %s (caminho relativo: à primeira pasta); fora delas, a chamada é recusada. "+
		"Teto de %s por chamada, fixo; o envio falha se ficar %s sem progresso, a resposta tem %s e a chamada inteira, %s; upload nunca segue redirect.",
		spec.Line(strings.Join(o.Dirs, ", ")), invoke.Size(invoke.ToolMaxUpload), invoke.Seconds(invoke.UploadIdle), invoke.Seconds(invoke.Timeout), invoke.Minutes(invoke.UploadTotal))
}

// description traz METHOD /path, o resumo e a descrição da operação, sem
// caracteres de controle (SPEC-004-11), a linha Paginável (SPEC-005-02) e o
// formato do corpo não suportado.
func description(o Options, e *catalog.Entry, in input) string {
	parts := []string{e.Op.Method + " " + spec.Line(e.Op.Path)}
	if s := strings.TrimSpace(spec.Line(e.Op.Op.Summary)); s != "" {
		parts = append(parts, s)
	}
	if d := strings.TrimSpace(spec.Text(e.Op.Op.Description)); d != "" {
		parts = append(parts, d)
	}
	if in.paging != "" {
		parts = append(parts, "Paginável: com "+in.paging+"=true, "+pagingDesc())
	}
	if in.wholeFile || len(in.files) > 0 {
		line := "Corpo " + spec.Line(e.Body.MediaType) + ": body é o caminho do arquivo inteiro."
		if !in.wholeFile {
			var names []string
			for n, list := range in.files {
				d := spec.Line(n) + " recebe o caminho de um arquivo"
				if list {
					d = spec.Line(n) + " recebe uma lista de caminhos"
				}
				names = append(names, d)
			}
			sort.Strings(names)
			line = "Corpo multipart/form-data: " + strings.Join(names, "; ") + "."
			if e.Body.Kind == catalog.BodyJSON {
				line += " Sem caminho, o corpo vai JSON."
			}
		}
		parts = append(parts, line+" "+uploadRule(o))
	}
	if e.Body.Kind == catalog.BodyUnsupported {
		mts := spec.Line(strings.Join(e.Body.MediaTypes, ", "))
		if invoke.OptionalNonJSON(e.Op) {
			parts = append(parts, "Corpo "+mts+" (opcional): formato não suportado; a tool envia sem corpo.")
		} else {
			parts = append(parts, "Corpo "+mts+": formato não suportado; a chamada é recusada sem enviar.")
		}
	}
	return strings.Join(parts, "\n\n")
}

// annotations segue a decisão 2 da spec: GET, HEAD e OPTIONS só leitura;
// DELETE, PUT e PATCH destrutivos; POST não. destructiveHint sempre
// explícito.
func annotations(method string) *mcp.ToolAnnotations {
	readOnly, destructive := false, false
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		readOnly = true
	case http.MethodDelete, http.MethodPut, http.MethodPatch:
		destructive = true
	}
	// shortcut: TRACE e outros métodos ficam como POST (nem leitura nem
	// destrutivo); rever se aparecer API real com eles.
	return &mcp.ToolAnnotations{ReadOnlyHint: readOnly, DestructiveHint: &destructive}
}

func errorResult(lines ...string) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: strings.Join(lines, "\n")}}}
}

// withWarnings acrescenta os avisos da chamada no fim do texto.
func withWarnings(text string, warnings []string) string {
	for _, w := range warnings {
		text += "\naviso: " + spec.Line(w)
	}
	return text
}

// handler traduz a chamada da tool. Nunca devolve erro Go nem entra em
// pânico por entrada do agente: todo erro é resultado de erro, e o servidor
// segue atendendo (SPEC-004-07).
func handler(o Options, e *catalog.Entry, in input) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (res *mcp.CallToolResult, err error) {
		defer func() {
			if r := recover(); r != nil {
				// O valor do pânico não é mostrado: pode trazer a credencial.
				res, err = errorResult("erro interno ao chamar a tool; nada foi enviado ou o envio não terminou"), nil
			}
		}()
		values, body, upFiles, paginate, msg := arguments(req.Params.Arguments, in)
		if len(upFiles) > 0 && o.Files == nil {
			// Sem pasta, o que falta é autorizar: antes de qualquer outra validação.
			return errorResult(invoke.ErrNoUploadDir.Error()), nil
		}
		if msg != "" {
			return errorResult(msg + "; nada foi enviado"), nil
		}
		// O teto e as pastas são do servidor, nunca da entrada da tool.
		call := invoke.Input{Params: values, Body: body, Files: upFiles, Open: o.Files, MaxUpload: invoke.ToolMaxUpload, LimitNote: "fixo"}
		if o.Auth != nil {
			if call.Auth, err = o.Auth(); err != nil {
				return errorResult(err.Error()), nil
			}
		}
		r, sent, err := invoke.Prepare(o.Doc, e.Op, o.Base, call)
		var ve *invoke.ValidationError
		switch {
		case errors.As(err, &ve):
			lines := []string{"valores inválidos para a spec; nada foi enviado:"}
			for _, p := range ve.Problems {
				lines = append(lines, fmt.Sprintf("  - %s: %s", label(e, in, p), spec.Line(p.Reason)))
			}
			return errorResult(withWarnings(strings.Join(lines, "\n"), ve.Warnings)), nil
		case err != nil:
			return errorResult(spec.Line(err.Error())), nil
		}
		warnings := invoke.Warnings(r)
		// O contexto da chamada vai na requisição: cancelar a tool ou fechar
		// a conexão interrompe o envio (SPEC-005-32 a 34). WithContext mantém
		// a decisão da credencial (origem presa, redirect), que Send usa.
		r = invoke.WithContext(r, ctx)
		if paginate {
			p := invoke.Paginate(ctx, r, sent, in.pg, invoke.ToolLimits)
			switch {
			case p.FailedFirst() && p.Failed != nil:
				return single(p.Failed.Status, p.Failed.Code, p.Failed.Body, warnings), nil
			case p.FailedFirst():
				return errorResult(withWarnings(spec.Line(p.Err.Error()), warnings)), nil
			}
			lines := append(p.Summary(), string(p.List()))
			if f := p.Failure(); f != "" {
				lines = append(lines, f)
			}
			text := withWarnings(strings.Join(lines, "\n"), warnings)
			return &mcp.CallToolResult{IsError: !p.OK(), Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil
		}
		status, code, data, err := invoke.Send(r, sent)
		if err != nil {
			return errorResult(withWarnings(spec.Line(err.Error()), warnings)), nil
		}
		return single(status, code, data, warnings), nil
	}
}

// single é o resultado de uma resposta sem paginar: status e corpo, ou erro
// quando o corpo passa do teto do resultado da tool (SPEC-005-29). O status
// vai no erro para o agente não repetir um POST que deu certo.
func single(status string, code int, data []byte, warnings []string) *mcp.CallToolResult {
	if limit := invoke.ToolLimits.Bytes; len(data) > limit {
		return errorResult(withWarnings(fmt.Sprintf("HTTP %s\na requisição foi enviada; o corpo tem %d bytes e não cabe no teto de %s do resultado da tool. Use filtros ou página menor.",
			status, len(data), invoke.Size(int64(limit))), warnings))
	}
	text := withWarnings("HTTP "+status+"\n"+string(data), warnings)
	return &mcp.CallToolResult{IsError: code >= 400, Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}

// arguments lê os argumentos crus: parâmetro string vira texto, número os
// dígitos como vieram, booleano true/false, array de escalares um valor por
// elemento, null não informado; objeto é recusado. body vai com os bytes
// recebidos; a entrada de paginação (true, false ou null) vira paginate.
// Chave que não é propriedade da tool é recusada, sem o valor.
func arguments(raw json.RawMessage, in input) (values map[string][]string, body []byte, up []invoke.File, paginate bool, msg string) {
	values = map[string][]string{}
	if len(bytes.TrimSpace(raw)) == 0 {
		return values, nil, nil, false, ""
	}
	var args map[string]json.RawMessage
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, nil, nil, false, "os argumentos não são um objeto JSON"
	}
	keys := make([]string, 0, len(args))
	for k := range args {
		keys = append(keys, k)
	}
	// body primeiro: os arquivos que ele traz voltam mesmo com outro erro,
	// para a recusa por falta de pasta vir antes (SPEC-006-13).
	sort.Slice(keys, func(i, j int) bool { return keys[i] == bodyProp || keys[j] != bodyProp && keys[i] < keys[j] })
	for _, k := range keys {
		v := bytes.TrimSpace(args[k])
		if k == bodyProp && in.schema["properties"].(map[string]any)[bodyProp] != nil {
			if bytes.Equal(v, []byte("null")) {
				continue
			}
			var m string
			if body, up, m = bodyFiles(v, in); m != "" {
				return nil, nil, up, false, m
			}
			continue
		}
		if in.paging != "" && k == in.paging {
			switch string(v) {
			case "true":
				paginate = true
			case "false", "null":
			default:
				return nil, nil, up, false, k + ": use true ou false"
			}
			continue
		}
		p, ok := in.params[k]
		if !ok && in.paging == "" && k == pagingProp {
			return nil, nil, up, false, "a operação não é paginável (a spec não declara next nem Link)"
		}
		if !ok {
			return nil, nil, up, false, fmt.Sprintf("parâmetro desconhecido: %s", spec.Line(k))
		}
		vs, ok := scalars(v)
		if !ok {
			return nil, nil, up, false, fmt.Sprintf("%s: objeto não é aceito em parâmetro", k)
		}
		if len(vs) > 0 {
			values[p.Name] = vs
		}
	}
	return values, body, up, paginate, ""
}

// bodyFiles separa de body os caminhos de arquivo (SPEC-006-10): no corpo
// inteiro, body é o caminho; no multipart, cada campo de arquivo é um
// caminho ou uma lista deles, e o resto segue com os bytes recebidos.
func bodyFiles(v json.RawMessage, in input) ([]byte, []invoke.File, string) {
	path := func(r json.RawMessage) (string, bool) {
		var s string
		if len(r) == 0 || r[0] != '"' || json.Unmarshal(r, &s) != nil {
			return "", false
		}
		return s, true
	}
	if in.wholeFile {
		s, ok := path(v)
		if !ok {
			// O File vazio diz ao handler que a chamada pede arquivo.
			return nil, []invoke.File{{}}, bodyProp + ": informe o caminho do arquivo (texto)"
		}
		return nil, []invoke.File{{Path: s}}, ""
	}
	if len(in.files) == 0 || len(v) == 0 || v[0] != '{' {
		return v, nil, ""
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(v, &obj) != nil {
		return v, nil, "" // o validador diz o que está errado
	}
	keys := make([]string, 0, len(in.files))
	for k := range in.files {
		if _, ok := obj[k]; ok {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return v, nil, "" // sem arquivo: os bytes como vieram (NetBox vai JSON)
	}
	sort.Strings(keys)
	var up []invoke.File
	for _, k := range keys {
		r := bytes.TrimSpace(obj[k])
		delete(obj, k)
		bad := bodyProp + "/" + spec.Line(k) + ": informe o caminho do arquivo (texto)"
		switch {
		case bytes.Equal(r, []byte("null")):
		case len(r) > 0 && r[0] == '[':
			var items []json.RawMessage
			if !in.files[k] || json.Unmarshal(r, &items) != nil {
				return nil, append(up, invoke.File{Field: k}), bad
			}
			for _, it := range items {
				s, ok := path(bytes.TrimSpace(it))
				if !ok {
					return nil, append(up, invoke.File{Field: k}), bad
				}
				up = append(up, invoke.File{Field: k, Path: s})
			}
		default:
			s, ok := path(r)
			if !ok {
				return nil, append(up, invoke.File{Field: k}), bad
			}
			up = append(up, invoke.File{Field: k, Path: s})
		}
	}
	if len(obj) == 0 {
		return nil, up, ""
	}
	b, _ := json.Marshal(obj) // RawMessage: dígitos intactos (SPEC-004-33)
	return b, up, ""
}

// scalars converte um valor JSON de parâmetro em texto; false quando é
// objeto ou array com objeto ou array dentro.
func scalars(v json.RawMessage) ([]string, bool) {
	if len(v) > 0 && v[0] == '[' {
		var items []json.RawMessage
		if json.Unmarshal(v, &items) != nil {
			return nil, false
		}
		var out []string
		for _, it := range items {
			s, ok := scalar(bytes.TrimSpace(it))
			if !ok || s == nil {
				return nil, false
			}
			out = append(out, *s)
		}
		return out, true
	}
	s, ok := scalar(v)
	if !ok {
		return nil, false
	}
	if s == nil {
		return nil, true
	}
	return []string{*s}, true
}

// scalar: string vira o texto; número e booleano, o texto JSON como veio
// (sem passar por float64, SPEC-004-33); null, nil.
func scalar(v json.RawMessage) (*string, bool) {
	switch {
	case len(v) == 0 || v[0] == '{' || v[0] == '[':
		return nil, false
	case bytes.Equal(v, []byte("null")):
		return nil, true
	case v[0] == '"':
		var s string
		if json.Unmarshal(v, &s) != nil {
			return nil, false
		}
		return &s, true
	}
	s := string(v)
	return &s, true
}

// label nomeia o problema pela propriedade da tool: o parâmetro, ou
// body/<ponteiro> no corpo.
func label(e *catalog.Entry, in input, p invoke.Problem) string {
	if p.In == "body" {
		if p.Name == "" {
			return bodyProp
		}
		return bodyProp + "/" + spec.Line(p.Name)
	}
	for name, q := range in.params {
		if q.Name == p.Name && q.In == p.In {
			return name
		}
	}
	for _, q := range e.Params {
		if q.Credential && q.Name == p.Name {
			return "credencial " + spec.Line(p.Name)
		}
	}
	return spec.Line(p.Name)
}
