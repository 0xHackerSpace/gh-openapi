// Package credential sabe, sem I/O, como a credencial de uma API registrada
// é enviada: os esquemas da spec que a extensão envia, o header de cada um,
// se uma operação exige o esquema e a origem a que a credencial fica presa.
// Não lê chaveiro, ambiente, terminal nem rede.
package credential

import (
	"fmt"
	"net"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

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

// SchemeEnvName é a variável de um esquema da API (SPEC-016-07, decisão 2):
// GH_OPENAPI_TOKEN__<NOME>__<ESQUEMA>, com o nome da API como em EnvName e o
// esquema por um mapa só ASCII (a-z vira A-Z; A-Z e 0-9 ficam; cada runa
// restante vira "_"). O bearer padrão (Name "") não tem variável própria: só
// a da API (D3).
func SchemeEnvName(api, scheme string) string {
	if scheme == "" {
		return ""
	}
	s := strings.Map(func(r rune) rune {
		switch {
		case 'a' <= r && r <= 'z':
			return r + 'A' - 'a'
		case 'A' <= r && r <= 'Z', '0' <= r && r <= '9':
			return r
		}
		return '_'
	}, scheme)
	return "GH_OPENAPI_TOKEN__" + strings.TrimPrefix(EnvName(api), "GH_OPENAPI_TOKEN_") + "__" + s
}

// Requirement é um item do security: esquemas que vão juntos (AND).
type Requirement struct {
	Schemes []string // enviáveis, por nome e ordenados; vazio com Unsent vazio = {} (anônimo)
	Unsent  []string // citados que a extensão não envia, como "nome (tipo)"
}

// Label é o requisito para mensagens: "a + b", com os não enviáveis
// marcados, ou "(anonymous)". Nomes passam por Clean.
func (r Requirement) Label() string {
	var parts []string
	for _, n := range r.Schemes {
		parts = append(parts, Clean(Scheme{Name: n}.Label()))
	}
	for _, u := range r.Unsent {
		parts = append(parts, Clean(strings.TrimSuffix(u, ")"))+", not sent)")
	}
	if len(parts) == 0 {
		return "(anonymous)"
	}
	return strings.Join(parts, " + ")
}

func noSchemes(doc *openapi3.T) bool {
	return doc.Components == nil || len(doc.Components.SecuritySchemes) == 0
}

// OpRequirements são os requisitos da operação, na ordem declarada: o
// security dela, senão o global. Spec sem securitySchemes tem um só, o
// bearer padrão, mesmo com security: [] (como Requires).
func OpRequirements(doc *openapi3.T, op *openapi3.Operation) []Requirement {
	if noSchemes(doc) {
		return []Requirement{{Schemes: []string{""}}}
	}
	reqs := doc.Security
	if op != nil && op.Security != nil {
		reqs = *op.Security
	}
	return toRequirements(doc, reqs)
}

func toRequirements(doc *openapi3.T, reqs openapi3.SecurityRequirements) []Requirement {
	sendable, refused := Schemes(doc)
	ok := map[string]bool{}
	for _, s := range sendable {
		ok[s.Name] = true
	}
	var out []Requirement
	for _, r := range reqs {
		var req Requirement
		for n := range r {
			if ok[n] {
				req.Schemes = append(req.Schemes, n)
				continue
			}
			u := n + " (no definition)"
			for _, x := range refused {
				if strings.HasPrefix(x, n+" (") {
					u = x
				}
			}
			req.Unsent = append(req.Unsent, u)
		}
		sort.Strings(req.Schemes)
		sort.Strings(req.Unsent)
		out = append(out, req)
	}
	return out
}

// AllRequirements são os requisitos distintos da spec: o global e os de
// cada operação (caminhos por nome, métodos em ordem fixa), sem repetir.
// security: [] não gera requisito.
func AllRequirements(doc *openapi3.T) []Requirement {
	if noSchemes(doc) {
		return []Requirement{{Schemes: []string{""}}}
	}
	all := toRequirements(doc, doc.Security)
	if doc.Paths != nil {
		paths := doc.Paths.Map()
		keys := make([]string, 0, len(paths))
		for k := range paths {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			ops := paths[k].Operations()
			for _, m := range []string{"GET", "PUT", "POST", "DELETE", "OPTIONS", "HEAD", "PATCH", "TRACE"} {
				if op := ops[m]; op != nil && op.Security != nil {
					all = append(all, toRequirements(doc, *op.Security)...)
				}
			}
		}
	}
	var out []Requirement
	seen := map[string]bool{}
	for _, r := range all {
		key := strings.Join(r.Schemes, "\x00") + "\x01" + strings.Join(r.Unsent, "\x00")
		if !seen[key] {
			seen[key] = true
			out = append(out, r)
		}
	}
	return out
}

// Together são os esquemas enviáveis que aparecem num mesmo requisito com
// scheme, em qualquer lugar da spec (decisão 5).
func Together(doc *openapi3.T, scheme string) []string {
	var out []string
	for _, r := range AllRequirements(doc) {
		for _, n := range r.Schemes {
			if n == scheme {
				for _, m := range r.Schemes {
					if m != scheme && !slices.Contains(out, m) {
						out = append(out, m)
					}
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

// Set é o conjunto de credenciais de uma API registrada que tem alguma
// fonte (login, variável, item órfão ou variável em colisão): com ele, o
// token do gh nunca vai (SPEC-016-21).
type Set struct {
	API   string
	Creds []*Credential // uma por esquema, com o Scheme da spec atual
	// Renew renova uma credencial do navegador antes do envio; nil não
	// renova (--dry-run). Erro com ErrRefused é recusa definitiva (D1).
	Renew    func(*Credential) (*Credential, error)
	Warnings []string // colisão de variável (SPEC-016-10)
}

// Safe diz se s pode entrar sem aspas num comando pronto para colar
// (ressalva 2 do seguranca): só [A-Za-z0-9._-].
func Safe(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !('a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || '0' <= r && r <= '9' || r == '.' || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

// Clean tira de um texto vindo da spec os caracteres de controle e de
// formato, como spec.Line (que importa este pacote).
func Clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, s)
}

// Hint diz como dar a credencial do esquema s da API: o login, a variável
// e o -H de exemplo. withScheme põe --scheme no login; apiVar cita a
// variável da API (o primeiro esquema enviável). Nome de esquema ou de
// header fora de [A-Za-z0-9._-] não entra em comando (ressalva 2).
func Hint(api string, s Scheme, withScheme, apiVar bool) string {
	text := LoginHint(api, s, withScheme, apiVar)
	if Safe(s.Header) {
		return text + fmt.Sprintf(" or -H \"%s: ...\"", s.Header)
	}
	return text
}

// LoginHint é Hint sem o -H de exemplo: o que a tool MCP mostra (SPEC-020).
func LoginHint(api string, s Scheme, withScheme, apiVar bool) string {
	login := "gh openapi api login " + api
	if withScheme && s.Name != "" {
		if Safe(s.Name) {
			login += " --scheme " + s.Name
		} else {
			login += " (choose the scheme in the terminal)"
		}
	}
	var vars []string
	if apiVar || s.Name == "" {
		vars = append(vars, EnvName(api))
	}
	if v := SchemeEnvName(api, s.Name); v != "" {
		vars = append(vars, v)
	}
	return "use " + login + ", the " + strings.Join(vars, " or ") + " variable"
}
