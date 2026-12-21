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
	own        bool   // a API tem credencial própria (login ou variável)
	attached   bool   // e ela foi anexada
	api        string // nome da API, para mensagens
	origin     string // origem presa
	header     string // header anexado
	source     string // "login" ou "env"
	hNames     []string
	docHeaders []string
	warnings   []string // avisos desta chamada (Warnings)
	upload     bool     // corpo multipart ou arquivo inteiro (SPEC-006), para o --dry-run
	withFile   bool     // leva arquivo: tempo e redirect próprios (SPEC-006-24/28)
	format     string   // formato do corpo do upload
	parts      []Part
}

type stateKey struct{}

func stateOf(req *http.Request) *callState {
	st, _ := req.Context().Value(stateKey{}).(*callState)
	return st
}

// attach anexa a credencial da API quando, ao mesmo tempo: a requisição não
// traz já o header do esquema (-H vence); a operação exige o esquema; a
// origem é a presa; e é https, ou http em loopback ou confirmado no login.
// Fora disso avisa (sem o valor) e não anexa.
func attach(doc *openapi3.T, op spec.Operation, req *http.Request, in Input) *http.Request {
	st := &callState{docHeaders: credential.Headers(doc)}
	for k := range in.Header {
		st.hNames = append(st.hNames, k)
	}
	if a := in.Auth; a != nil {
		st.own, st.api, st.origin = true, a.API, a.Origin
		h := a.Scheme.Header
		switch o := credential.Origin(req.URL); {
		case req.Header.Get(h) != "":
		case !credential.Requires(doc, op.Op, a.Scheme):
		case o != a.Origin:
			st.warnings = append(st.warnings, fmt.Sprintf("the credential for %s was not sent: %s differs from the origin pinned at login (%s)", a.API, o, a.Origin))
		case req.URL.Scheme != "https" && !credential.Loopback(req.URL.Hostname()) && !a.AllowHTTP:
			st.warnings = append(st.warnings, fmt.Sprintf("the credential for %s was not sent: %s is http outside loopback (unencrypted)", a.API, o))
		default:
			v := a.Value
			if a.Scheme.Kind == credential.Bearer {
				v = "Bearer " + v
			}
			req.Header.Set(h, v)
			st.attached, st.header, st.source = true, h, a.Source
		}
	}
	return req.WithContext(context.WithValue(req.Context(), stateKey{}, st))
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
		switch {
		case st.attached && http.CanonicalHeaderKey(k) == http.CanonicalHeaderKey(st.header):
			out = append(out, AuthHeader{k, st.source})
		case credential.HasFold([]string{"Authorization", "Proxy-Authorization"}, k) || credential.HasFold(st.docHeaders, k):
			src := "-p"
			if credential.HasFold(st.hNames, k) {
				src = "-H"
			}
			out = append(out, AuthHeader{k, src})
		}
	}
	if !st.own && req.Header.Get("Authorization") == "" {
		if _, _, token := ghToken(req.URL); token != "" {
			out = append(out, AuthHeader{"Authorization", "gh"})
		}
	}
	return out
}
