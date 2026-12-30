package spec

import (
	"net/url"
	"strings"
	"unicode"

	"github.com/getkin/kin-openapi/openapi3"
)

// DocLink é o link de um externalDocs como pode ser mostrado: a URL inteira,
// sem usuário e senha, e " — " com a primeira linha da descrição. Vazio
// (omitir) quando não há externalDocs ou a URL não é http(s) absoluta com
// host ou traz espaço, caractere de controle ou de formato (SPEC-014-20 a 23).
// Nada é buscado.
func DocLink(d *openapi3.ExternalDocs) string {
	hidden := func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
	}
	if d == nil || strings.IndexFunc(d.URL, hidden) >= 0 {
		return ""
	}
	u, err := url.Parse(d.URL) // o erro repete a URL: nunca sai
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return ""
	}
	out := d.URL
	if u.User != nil {
		u.User = nil
		out = u.String()
	}
	if s := Summary(d.Description); s != "" {
		out += " — " + s
	}
	return out
}
