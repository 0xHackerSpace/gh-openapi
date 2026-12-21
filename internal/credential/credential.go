// Package credential sabe, sem I/O, como a credencial de uma API registrada
// é enviada: os esquemas da spec que a extensão envia, o header de cada um,
// se uma operação exige o esquema e a origem a que a credencial fica presa.
// Não lê chaveiro, ambiente, terminal nem rede.
package credential

import (
	"fmt"
	"net"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
)

// Tipos de envio.
const (
	Bearer = "bearer" // Authorization: Bearer <valor>
	APIKey = "apikey" // header declarado, valor puro
)

// Scheme é um esquema que a extensão envia.
type Scheme struct {
	Name   string // nome em securitySchemes; "" = bearer padrão (spec sem securitySchemes)
	Kind   string // Bearer ou APIKey
	Header string // "Authorization" ou o header do apiKey
}

// Label é o nome do esquema para mensagens.
func (s Scheme) Label() string {
	if s.Name == "" {
		return "bearer (default)"
	}
	return s.Name
}

// Credential é a credencial efetiva de uma API registrada. Value nunca vai
// para saída, erro nem arquivo.
type Credential struct {
	API       string
	Value     string
	Source    string // "login" ou "env"
	Scheme    Scheme
	Origin    string // origem presa
	AllowHTTP bool   // http fora de loopback confirmado no login (nunca na variável)
	OAuth     *OAuth // login pelo navegador (SPEC-008); nil = token colado ou variável
}

// OAuth são os dados do login pelo navegador gravados com a credencial.
// Refresh nunca vai para saída, erro nem arquivo, como Value.
type OAuth struct {
	ClientID          string
	AuthURL, TokenURL string    // confirmados no login; a renovação usa estes (SPEC-008-26)
	Issuer            string    // "" quando não houve descoberta
	Scopes            []string  // pedidos (reenviados na renovação)
	Granted           []string  // "scope" da resposta; sem ele, os pedidos
	Refresh           string    // token de renovação; "" = não veio
	Expiry            time.Time // zero = validade desconhecida (SPEC-008-28)
	Refused           bool      // a última renovação foi recusada pelo provedor
}

// Expiring diz se o token de acesso venceu ou vence em até 60 s. Sem
// validade informada nunca vence.
func (o *OAuth) Expiring(now time.Time) bool {
	return !o.Expiry.IsZero() && !now.Add(60*time.Second).Before(o.Expiry)
}

// Schemes devolve os esquemas que a extensão envia, em ordem estável
// (primeiro os citados pelo security global, na ordem dele, depois os
// demais por nome), e os recusados, cada um como "nome (tipo)". Spec sem
// securitySchemes vale bearer em Authorization.
func Schemes(doc *openapi3.T) (sendable []Scheme, refused []string) {
	if doc.Components == nil || len(doc.Components.SecuritySchemes) == 0 {
		return []Scheme{{Kind: Bearer, Header: "Authorization"}}, nil
	}
	all := doc.Components.SecuritySchemes
	var order []string
	seen := map[string]bool{}
	for _, req := range doc.Security {
		names := make([]string, 0, len(req))
		for n := range req {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			if _, ok := all[n]; ok && !seen[n] {
				seen[n] = true
				order = append(order, n)
			}
		}
	}
	var rest []string
	for n := range all {
		if !seen[n] {
			rest = append(rest, n)
		}
	}
	sort.Strings(rest)
	for _, n := range append(order, rest...) {
		ref := all[n]
		if ref == nil || ref.Value == nil {
			refused = append(refused, n+" (no definition)")
			continue
		}
		v := ref.Value
		switch {
		case v.Type == "http" && strings.EqualFold(v.Scheme, "bearer"),
			v.Type == "oauth2", v.Type == "openIdConnect":
			sendable = append(sendable, Scheme{Name: n, Kind: Bearer, Header: "Authorization"})
		case v.Type == "apiKey" && v.In == "header" && v.Name != "":
			sendable = append(sendable, Scheme{Name: n, Kind: APIKey, Header: v.Name})
		default:
			refused = append(refused, fmt.Sprintf("%s (%s)", n, describe(v)))
		}
	}
	return sendable, refused
}

func describe(v *openapi3.SecurityScheme) string {
	switch v.Type {
	case "http":
		return "http " + v.Scheme
	case "apiKey":
		return "apiKey in " + v.In
	case "":
		return "type missing"
	}
	return v.Type
}

// Requires diz se a operação exige o esquema s: pelo security dela, senão
// pelo global. security: [] não exige. Spec sem securitySchemes exige
// sempre. Requisito com dois esquemas juntos conta se cita s.
func Requires(doc *openapi3.T, op *openapi3.Operation, s Scheme) bool {
	if doc.Components == nil || len(doc.Components.SecuritySchemes) == 0 {
		return true
	}
	reqs := doc.Security
	if op != nil && op.Security != nil {
		reqs = *op.Security
	}
	for _, r := range reqs {
		if _, ok := r[s.Name]; ok {
			return true
		}
	}
	return false
}

// Headers são os headers de todos os esquemas enviáveis da spec, sem
// repetição (comparados sem caixa).
func Headers(doc *openapi3.T) []string {
	sendable, _ := Schemes(doc)
	var out []string
	for _, s := range sendable {
		if !HasFold(out, s.Header) {
			out = append(out, s.Header)
		}
	}
	return out
}

// HasFold diz se name está em list, sem caixa.
func HasFold(list []string, name string) bool {
	for _, x := range list {
		if strings.EqualFold(x, name) {
			return true
		}
	}
	return false
}

// Origin é "esquema://host:porta", com a porta padrão explícita e o host em
// minúsculas. Não normaliza subdomínio.
func Origin(u *url.URL) string {
	scheme := strings.ToLower(u.Scheme)
	port := u.Port()
	if port == "" {
		switch scheme {
		case "https":
			port = "443"
		case "http":
			port = "80"
		}
	}
	return scheme + "://" + net.JoinHostPort(Host(u), port)
}

// Host é o host de u com minúsculas só em ASCII. strings.ToLower trocaria "İ"
// por "i", igualando o host a outro, e o net/http conecta no nome IDNA.
func Host(u *url.URL) string {
	return strings.Map(func(r rune) rune {
		if 'A' <= r && r <= 'Z' {
			return r + 'a' - 'A'
		}
		return r
	}, u.Hostname())
}

// OriginOf é Origin de um endereço em texto; "" se não for URL.
func OriginOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	return Origin(u)
}

// Loopback diz se o host é localhost, 127.0.0.0/8 ou ::1.
func Loopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

// EnvName é a variável de ambiente da API: GH_OPENAPI_TOKEN_<NOME>, em
// maiúsculas e com "-" trocado por "_".
func EnvName(api string) string {
	return "GH_OPENAPI_TOKEN_" + strings.ToUpper(strings.ReplaceAll(api, "-", "_"))
}
