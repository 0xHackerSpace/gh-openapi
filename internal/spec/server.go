package spec

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
)

var varRe = regexp.MustCompile(`\{([^}]*)\}`)

// userRe vai até o último "@": a senha pode ter "/", "?" ou "#".
var userRe = regexp.MustCompile(`(?s)^([^/]*//)?.*@`)

// NoUser tira usuário e senha de um item de servers, ou de um argumento, para
// a mensagem (pode não ser URL válida, então não passa por url.Parse). O "@"
// sem usuário fica como está, sem fingir um usuário (#72).
func NoUser(s string) string {
	return userRe.ReplaceAllStringFunc(s, func(m string) string {
		prefix := userRe.FindStringSubmatch(m)[1]
		if m == prefix+"@" {
			return m
		}
		return prefix + "xxxxx@"
	})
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

// ServerURL lê um item de servers: troca as variáveis pelo valor dado em
// vars (só as que o item declara; SPEC-011-01), senão pelo default, e trata
// vazio (ex.: NetBox) como "/", a raiz da origem. A troca é uma passada só:
// um valor com "{outra}" não é expandido de novo. O erro não repete usuário,
// senha, query, fragmento nem o valor dado.
func ServerURL(s *openapi3.Server, vars ...map[string]string) (string, *url.URL, error) {
	if s == nil {
		return "", nil, errors.New("a spec server is null")
	}
	given := map[string]string{}
	for _, m := range vars {
		for k, v := range m {
			given[k] = v
		}
	}
	var missing string
	raw := varRe.ReplaceAllStringFunc(s.URL, func(m string) string {
		name := m[1 : len(m)-1]
		if v, ok := s.Variables[name]; ok && v != nil {
			if g, ok := given[name]; ok && g != "" {
				return g
			}
			if v.Default != "" {
				return v.Default
			}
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
		// Com "@", o texto do net/url pode repetir parte da senha; com valor
		// dado, o próprio valor (SPEC-011-11).
		if len(given) == 0 && !strings.Contains(raw, "@") && errors.As(err, &ue) && ue.Err != nil {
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
		return `it has "@" with no user or password`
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

// ServerChoice é a escolha de item e de valores de servers (SPEC-011): por
// flag (--server-item, --server-var) ou a gravada no registro. Item 0 = não
// escolhido; a partir de 1, a posição na lista.
type ServerChoice struct {
	Item int
	Vars map[string]string
}

// Empty diz se não há escolha.
func (c ServerChoice) Empty() bool { return c.Item == 0 && len(c.Vars) == 0 }

// StoredVars são os valores do registro que o item declara e aceita
// (SPEC-011-18); os demais ficam no default, sem erro.
func StoredVars(s *openapi3.Server, vars map[string]string) map[string]string {
	out := map[string]string{}
	if s == nil {
		return out
	}
	for k, v := range vars {
		if d, ok := s.Variables[k]; ok && d != nil && accepts(d, v) {
			out[k] = v
		}
	}
	return out
}

// accepts diz se o enum da variável aceita v: comparação exata, enum vazio
// aceita qualquer valor (SPEC-011-07).
func accepts(d *openapi3.ServerVariable, v string) bool {
	if len(d.Enum) == 0 {
		return true
	}
	for _, e := range d.Enum {
		if e == v {
			return true
		}
	}
	return false
}

// enumError recusa valor de flag fora do enum de um item: nomeia a variável
// e os valores aceitos, sem repetir o valor dado (SPEC-011-07, 11).
func enumError(s *openapi3.Server, vars map[string]string) error {
	for _, k := range sortedKeys(vars) {
		if d, ok := s.Variables[k]; ok && d != nil && !accepts(d, vars[k]) {
			vals := make([]string, len(d.Enum))
			for i, e := range d.Enum {
				vals[i] = Line(Shown(e))
			}
			return fmt.Errorf("--server-var %s: value not accepted by the spec; accepted values: %s", Line(k), strings.Join(vals, ", "))
		}
	}
	return nil
}

// undeclared recusa a variável das flags que o item i não declara
// (SPEC-011-08): lista as do item e indica o item que a declara.
func undeclared(list openapi3.Servers, i int, vars map[string]string) error {
	for _, k := range sortedKeys(vars) {
		if _, ok := list[i].Variables[k]; ok {
			continue
		}
		var has []string
		for n := range list[i].Variables {
			has = append(has, Line(n))
		}
		sort.Strings(has)
		msg := fmt.Sprintf("--server-var %s: the servers item %d does not declare this variable", Line(k), i+1)
		if len(has) == 0 {
			msg += " (it has no variables)"
		} else {
			msg += " (its variables: " + strings.Join(has, ", ") + ")"
		}
		for j, s := range list {
			if s == nil || j == i {
				continue
			}
			if _, ok := s.Variables[k]; ok {
				msg += fmt.Sprintf("; the item %d declares it: use --server-item %d", j+1, j+1)
				break
			}
		}
		return errors.New(msg)
	}
	return nil
}

// PickServer escolhe o item de list com a escolha c (SPEC-011-02, 04): o de
// c.Item, sem passar a outro; senão, com def >= 0, o item def (Swagger 2.0,
// uso direto por arquivo); senão o primeiro que serve e que keep aceita, ou
// o primeiro que serve, quando keep não aceita nenhum (quem chama recusa a
// outra origem); sem keep, o primeiro absoluto, senão o primeiro relativo.
// Os valores de cada item são os de stored que ele aceita e, por cima, os
// de c.Vars. Item cujo enum recusa um valor de c.Vars encerra a escolha com
// erro, sem passar ao seguinte (decisão 4 do plano da SPEC-011). Devolve -1
// sem erro quando a lista não tem item que sirva nem erro a dar.
func PickServer(list openapi3.Servers, c ServerChoice, stored map[string]string, def int, keep func(*url.URL) bool) (int, string, *url.URL, error) {
	try := func(i int) (string, *url.URL, error) {
		s := list[i]
		if s == nil {
			return "", nil, errors.New("a spec server is null")
		}
		if err := enumError(s, c.Vars); err != nil {
			return "", nil, err
		}
		raw, u, err := ServerURL(s, StoredVars(s, stored), c.Vars)
		if err != nil {
			return "", nil, err
		}
		if why := Unusable(raw, u); why != "" {
			if c.Item > 0 {
				return "", nil, fmt.Errorf("spec servers: item %d (%s) cannot be used (%s)", i+1, Line(Shown(s.URL)), why)
			}
			return "", nil, fmt.Errorf("spec servers: %s cannot be used (%s)", Line(Shown(s.URL)), why)
		}
		return raw, u, nil
	}
	done := func(i int, raw string, u *url.URL) (int, string, *url.URL, error) {
		if err := undeclared(list, i, c.Vars); err != nil {
			return -1, "", nil, err
		}
		return i, raw, u, nil
	}
	if c.Item != 0 {
		if c.Item < 1 || c.Item > len(list) {
			if len(list) == 0 {
				return -1, "", nil, errors.New("--server-item: the spec declares no servers here; use --server")
			}
			return -1, "", nil, fmt.Errorf("--server-item must be an integer from 1 to %d", len(list))
		}
		raw, u, err := try(c.Item - 1)
		if err != nil {
			return -1, "", nil, err
		}
		return done(c.Item-1, raw, u)
	}
	if len(list) == 0 && len(c.Vars) > 0 {
		return -1, "", nil, errors.New("--server-var: the spec declares no servers here; use --server")
	}
	if def >= 0 && def < len(list) {
		raw, u, err := try(def)
		if err != nil {
			return -1, "", nil, err
		}
		return done(def, raw, u)
	}
	first, rel := -1, -1
	var firstRaw, relRaw string
	var firstU, relU *url.URL
	var failed error
	for i := range list {
		if list[i] != nil {
			if err := enumError(list[i], c.Vars); err != nil {
				return -1, "", nil, err
			}
		}
		raw, u, err := try(i)
		if err != nil {
			// Item que serve sem os valores das flags e deixa de servir com
			// eles: o problema vem do valor, e a escolha é recusada, sem
			// passar ao seguinte (SPEC-011-10; decisão 4).
			if s := list[i]; s != nil && declaresAny(s, c.Vars) {
				if r0, u0, e0 := ServerURL(s, StoredVars(s, stored)); e0 == nil && Unusable(r0, u0) == "" {
					return -1, "", nil, err
				}
			}
			if failed == nil {
				failed = err
			}
			// Usuário e senha em item absoluto param a escolha (SPEC-001-28).
			if keep == nil && list[i] != nil && userInAbsolute(list[i], StoredVars(list[i], stored), c.Vars) {
				return -1, "", nil, err
			}
			continue
		}
		switch {
		case keep != nil && keep(u):
			return done(i, raw, u)
		case keep != nil:
			if first < 0 {
				first, firstRaw, firstU = i, raw, u
			}
		case u.Scheme != "":
			return done(i, raw, u)
		case rel < 0:
			rel, relRaw, relU = i, raw, u
		}
	}
	switch {
	case first >= 0:
		return done(first, firstRaw, firstU)
	case rel >= 0:
		return done(rel, relRaw, relU)
	case failed != nil:
		return -1, "", nil, failed
	}
	return -1, "", nil, nil
}

// declaresAny diz se o item declara alguma das variáveis.
func declaresAny(s *openapi3.Server, vars map[string]string) bool {
	for k := range vars {
		if _, ok := s.Variables[k]; ok {
			return true
		}
	}
	return false
}

// userInAbsolute diz se o item, já trocado, é URL http(s) absoluta com
// usuário ou senha.
func userInAbsolute(s *openapi3.Server, vars ...map[string]string) bool {
	raw, u, err := ServerURL(s, vars...)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.User != nil && raw != ""
}
