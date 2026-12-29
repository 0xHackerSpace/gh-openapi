package spec

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
)

var varRe = regexp.MustCompile(`\{([^}]*)\}`)

// userRe vai até o último "@": a senha pode ter "/", "?" ou "#".
var userRe = regexp.MustCompile(`(?s)^([^/]*//)?.*@`)

// NoUser tira usuário e senha de um item de servers, ou de um argumento, para
// a mensagem (pode não ser URL válida, então não passa por url.Parse).
func NoUser(s string) string {
	// O único @ logo depois de // é userinfo vazio: não há credencial
	// para mascarar. Se houver outro @, mantém a máscara conservadora.
	if prefix := schemeRe.FindString(s); prefix != "" && strings.LastIndexByte(s, '@') == len(prefix) {
		return s
	}
	return userRe.ReplaceAllString(s, "${1}xxxxx@")
}

var schemeRe = regexp.MustCompile(`^([a-zA-Z][a-zA-Z0-9+.-]*:)?//`)

// Shown é o item de servers como pode ir para uma mensagem: sem usuário e
// senha e sem query nem fragmento, onde pode haver um token (#70). Com "@"
// depois do "?" ou "#" não dá para separar senha de query, então sobra só o
// esquema.
func Shown(s string) string {
	i := strings.IndexAny(s, "?#")
	if i < 0 {
		return NoUser(s)
	}
	if strings.LastIndex(s, "@") > i {
		return schemeRe.FindString(s) + "xxxxx"
	}
	return NoUser(s[:i])
}

// ServerURL lê um item de servers: troca as variáveis pelo default e trata
// vazio (ex.: NetBox) como "/", a raiz da origem. O erro não repete usuário,
// senha, query nem fragmento.
func ServerURL(s *openapi3.Server) (string, *url.URL, error) {
	if s == nil {
		return "", nil, errors.New("a spec server is null")
	}
	var missing string
	raw := varRe.ReplaceAllStringFunc(s.URL, func(m string) string {
		name := m[1 : len(m)-1]
		if v, ok := s.Variables[name]; ok && v != nil && v.Default != "" {
			return v.Default
		}
		if missing == "" {
			missing = m
		}
		return m
	})
	if missing != "" {
		// O nome pode conter parte da senha, ou do token da query (#70).
		if i := strings.IndexAny(s.URL, "?#"); strings.Contains(s.URL, "@") || i >= 0 && strings.Index(s.URL, missing) > i {
			missing = "in its URL"
		}
		return "", nil, fmt.Errorf("a spec server uses the variable %s without a default (%s)", Line(missing), Line(Shown(s.URL)))
	}
	if raw == "" {
		raw = "/"
	}
	u, err := url.Parse(raw)
	if err != nil {
		why := "invalid URL"
		var ue *url.Error
		// Com "@", o texto do net/url pode repetir parte da senha.
		if !strings.Contains(raw, "@") && errors.As(err, &ue) && ue.Err != nil {
			why = ue.Err.Error() // sem a URL inteira
		}
		return "", nil, fmt.Errorf("spec servers: %s does not resolve to a valid URL (%s)", Line(Shown(s.URL)), Line(why))
	}
	// net/url normaliza o esquema, mas o registro e a chamada também
	// usam o texto cru. Normalize só o esquema HTTP(S), preservando
	// o restante da URL (inclusive maiúsculas e escapes no caminho).
	if u.Scheme == "http" || u.Scheme == "https" {
		raw = u.Scheme + raw[len(u.Scheme):]
	}
	return raw, u, nil
}

// Unusable diz por que um item de servers, já lido por ServerURL, não serve
// de endereço; "" quando serve (SPEC-001-44, 47). A mesma regra vale para a
// base registrada e para o servers da operação ou do caminho (#65). Query ou
// fragmento também: o caminho da operação cairia dentro deles.
func Unusable(raw string, u *url.URL) string {
	switch {
	case u.User != nil && u.User.String() == "":
		return "it has empty userinfo"
	case u.User != nil:
		return "it has a user or password"
	case strings.ContainsAny(raw, "?#"):
		return "it has a query or a fragment"
	case u.Scheme != "" && u.Scheme != "http" && u.Scheme != "https":
		return "only http and https are supported"
	case (u.Scheme != "" || strings.HasPrefix(raw, "//")) && u.Hostname() == "":
		return "it has no host"
	case u.Scheme == "" && !strings.HasPrefix(raw, "/"):
		return "a relative address must start with /"
	}
	return ""
}

// CheckServer vale para todo --server (api add, init, call e comandos
// gerados; #68): URL http(s) absoluta que Unusable aceita. A mensagem não
// repete a URL, para não imprimir a senha.
func CheckServer(server string) error {
	u, err := url.Parse(server)
	// O texto cru também: url.Parse aceita HTTPS://, que a base não reconhece.
	if err != nil || (!strings.HasPrefix(server, "http://") && !strings.HasPrefix(server, "https://")) || u.Host == "" {
		return errors.New("--server must be an absolute http(s) URL")
	}
	if u.User != nil {
		return errors.New("--server with embedded credential (user:password@) is refused")
	}
	if why := Unusable(server, u); why != "" {
		return fmt.Errorf("--server cannot be used: %s", why)
	}
	return nil
}
