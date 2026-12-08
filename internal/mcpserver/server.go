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

	"github.com/IanOliv/gh-openapi/internal/catalog"
	"github.com/IanOliv/gh-openapi/internal/credential"
	"github.com/IanOliv/gh-openapi/internal/invoke"
	"github.com/IanOliv/gh-openapi/internal/spec"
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
}

// New monta o servidor com uma tool por entrada do catálogo, sem filtro
// (SPEC-004-08).
func New(o Options) *mcp.Server {
	version := o.Version
	if version == "" {
		version = "dev"
	}
	s := mcp.NewServer(&mcp.Implementation{Name: "gh-openapi " + o.API, Version: version}, nil)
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
			Description: description(e),
			InputSchema: json.RawMessage(schema),
			Annotations: annotations(e.Op.Method),
		}, handler(o, e, in))
	}
	return s
}

// description traz METHOD /path, o resumo e a descrição da operação, sem
// caracteres de controle (SPEC-004-11), e o formato do corpo não suportado.
func description(e *catalog.Entry) string {
	parts := []string{e.Op.Method + " " + spec.Line(e.Op.Path)}
	if s := strings.TrimSpace(spec.Line(e.Op.Op.Summary)); s != "" {
		parts = append(parts, s)
	}
	if d := strings.TrimSpace(spec.Text(e.Op.Op.Description)); d != "" {
		parts = append(parts, d)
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
		values, body, msg := arguments(req.Params.Arguments, in)
		if msg != "" {
			return errorResult(msg + "; nada foi enviado"), nil
		}
		call := invoke.Input{Params: values, Body: body}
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
		// r vai como Prepare devolveu: o contexto dele leva a decisão da
		// credencial (origem presa, redirect), que Send usa.
		status, code, data, err := invoke.Send(r, sent)
		if err != nil {
			return errorResult(withWarnings(spec.Line(err.Error()), warnings)), nil
		}
		text := withWarnings("HTTP "+status+"\n"+string(data), warnings)
		return &mcp.CallToolResult{IsError: code >= 400, Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil
	}
}

// arguments lê os argumentos crus: parâmetro string vira texto, número os
// dígitos como vieram, booleano true/false, array de escalares um valor por
// elemento, null não informado; objeto é recusado. body vai com os bytes
// recebidos. Chave que não é propriedade da tool é recusada, sem o valor.
func arguments(raw json.RawMessage, in input) (map[string][]string, []byte, string) {
	values := map[string][]string{}
	if len(bytes.TrimSpace(raw)) == 0 {
		return values, nil, ""
	}
	var args map[string]json.RawMessage
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, nil, "os argumentos não são um objeto JSON"
	}
	keys := make([]string, 0, len(args))
	for k := range args {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var body []byte
	for _, k := range keys {
		v := bytes.TrimSpace(args[k])
		if k == bodyProp && in.schema["properties"].(map[string]any)[bodyProp] != nil {
			if !bytes.Equal(v, []byte("null")) {
				body = v
			}
			continue
		}
		p, ok := in.params[k]
		if !ok {
			return nil, nil, fmt.Sprintf("parâmetro desconhecido: %s", spec.Line(k))
		}
		vs, ok := scalars(v)
		if !ok {
			return nil, nil, fmt.Sprintf("%s: objeto não é aceito em parâmetro", k)
		}
		if len(vs) > 0 {
			values[p.Name] = vs
		}
	}
	return values, body, ""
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
