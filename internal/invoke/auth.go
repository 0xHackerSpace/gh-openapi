package invoke

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strings"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
)

// callState é o que Prepare decidiu sobre a credencial; vai no contexto da
// requisição para Send e o --dry-run saberem sem mudar assinatura.
type callState struct {
	own        bool         // a API tem alguma fonte de credencial (SPEC-016-21)
	attached   bool         // alguma credencial da API foi anexada
	sent       []AuthHeader // as anexadas, com a fonte de cada
	api        string       // nome da API, para mensagens
	origin     string       // origem da requisição: todas as anexadas são presas a ela
	hNames     []string
	docHeaders []string
	warnings   []string // avisos desta chamada (Warnings)
	upload     bool     // corpo multipart ou arquivo inteiro (SPEC-006), para o --dry-run
	withFile   bool     // leva arquivo: tempo e redirect próprios (SPEC-006-24/28)
	format     string   // formato do corpo do upload
	parts      []Part
	form       bool   // corpo application/x-www-form-urlencoded (SPEC-017)
	shown      []byte // o corpo urlencoded com a senha mascarada, para o --dry-run
}

type stateKey struct{}

func stateOf(req *http.Request) *callState {
	st, _ := req.Context().Value(stateKey{}).(*callState)
	return st
}

// AuthError recusa a chamada antes do envio: nenhum requisito de segurança
// da operação está completo e algum tem parte das credenciais
// (SPEC-016-18), ou a renovação de um login pelo navegador falhou
// (SPEC-008-27). Warnings são os avisos da chamada até ali.
type AuthError struct {
	Err      error
	Warnings []string
}

func (e *AuthError) Error() string { return e.Err.Error() }
func (e *AuthError) Unwrap() error { return e.Err }

// attach escolhe o primeiro requisito de segurança completo da operação e
// anexa todas as credenciais dele (credential.Choose): cada uma só na origem
// presa, com https, ou http em loopback ou confirmado no login; o header que
// a requisição já traz (-H ou -p) vence. Fora disso avisa (sem o valor) e
// não anexa; requisito incompleto recusa a chamada.
func attach(doc *openapi3.T, op spec.Operation, req *http.Request, in Input) (*http.Request, error) {
	st := &callState{docHeaders: credential.Headers(doc)}
	for k := range in.Header {
		st.hNames = append(st.hNames, k)
	}
	set := in.Set
	if set == nil && in.Auth != nil {
		set = &credential.Set{API: in.Auth.API, Creds: []*credential.Credential{in.Auth}}
	}
	if set != nil {
		st.own, st.api, st.origin = true, set.API, credential.Origin(req.URL)
		sendable, _ := credential.Schemes(doc)
		ch := credential.Choose(credential.OpRequirements(doc, op.Op), sendable, set, req.URL, func(h string) bool { return req.Header.Get(h) != "" })
		st.warnings = append(st.warnings, ch.Warnings...)
		if ch.Err != nil {
			return nil, &AuthError{Err: ch.Err, Warnings: st.warnings}
		}
		for _, c := range ch.Send {
			v := c.Value
			if c.Scheme.Kind == credential.Bearer {
				v = "Bearer " + v
			}
			req.Header.Set(c.Scheme.Header, v)
			st.sent = append(st.sent, AuthHeader{c.Scheme.Header, c.Source})
			st.attached = true
		}
	}
	return req.WithContext(context.WithValue(req.Context(), stateKey{}, st)), nil
}

// sameOrigin recusa redirect para fora da origem presa (inclui https para
// http) numa requisição que levou a credencial, com o limite de 10 saltos.
func sameOrigin(origin, api string) func(*http.Request, []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		if credential.Origin(req.URL) != origin {
			return fmt.Errorf("redirect to %s not followed: it would carry the credential for %s", req.URL.Redacted(), api)
		}
		return nil
	}
}

// crossOrigin é a regra de redirect sem a credencial da API. Para outra origem,
// recusa repetir um método que não é GET nem HEAD (307 e 308): a pessoa só
// confirmou o primeiro destino (SPEC-003-40). Nos demais, tira o corpo e todos os
// headers menos Accept: podem levar chave da pessoa, e o Referer leva a query
// (SPEC-003-41). Compara com a primeira requisição, porque o net/http copia os
// headers dela a cada salto. O resto segue next.
func crossOrigin(next func(*http.Request, []*http.Request) error) func(*http.Request, []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		if credential.Origin(req.URL) != credential.Origin(via[0].URL) {
			if req.Method != http.MethodGet && req.Method != http.MethodHead {
				return fmt.Errorf("redirect to %s not followed: it would repeat the %s in another origin", req.URL.Redacted(), req.Method)
			}
			maps.DeleteFunc(req.Header, func(k string, _ []string) bool { return !strings.EqualFold(k, "Accept") })
			req.Body, req.GetBody, req.ContentLength = nil, nil, 0
		}
		if next != nil {
			return next(req, via)
		}
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		return nil
	}
}

// AuthHeader é um header que autentica a chamada e de onde ele vem:
// "login", "env", "-H", "-p" ou "gh".
type AuthHeader struct {
	Name, Source string
}

// AuthHeaders diz quais headers da requisição de Prepare são de credencial
// e a fonte de cada um, para o --dry-run mascarar. Inclui o Authorization
// que o gh poria, que não está na requisição.
func AuthHeaders(req *http.Request) []AuthHeader {
	st := stateOf(req)
	if st == nil {
		st = &callState{}
	}
	var out []AuthHeader
	for k := range req.Header {
		src := ""
		for _, a := range st.sent {
			if strings.EqualFold(a.Name, k) {
				src = a.Source
			}
		}
		switch {
		case src != "":
			out = append(out, AuthHeader{k, src})
		case credential.HasFold([]string{"Authorization", "Proxy-Authorization"}, k) || credential.HasFold(st.docHeaders, k):
			src := "-p"
			if credential.HasFold(st.hNames, k) {
				src = "-H"
			}
			out = append(out, AuthHeader{k, src})
		}
	}
	if !st.own && !hasAuthorization(req) {
		if _, _, token := ghToken(req.URL); token != "" {
			out = append(out, AuthHeader{"Authorization", "gh"})
		}
	}
	return out
}
