package invoke

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
)

// ServerError é a recusa de uma chamada pelo servers da operação ou do
// caminho. Addr é o endereço em outra origem ("" quando nenhum item serve);
// Why é o motivo sem a dica, que no MCP é outra (SPEC-001-51).
type ServerError struct{ Why, Addr string }

func (e *ServerError) Error() string {
	if e.Addr == "" {
		return "call refused: " + e.Why + "; provide --server"
	}
	return "call refused: " + e.Why + "; to call it, repeat with --server and that full address (check the address first: the request data goes there, the API credential does not)"
}

// Address é o endereço da chamada: server (--server), senão o servers da
// operação, senão o do caminho, senão a base (SPEC-001-34 a 49). O endereço
// declarado só vale na origem da base: a spec não escolhe outro host. own
// diz se a operação ou o caminho declara servers, também com erro.
func Address(doc *openapi3.T, op spec.Operation, regBase, server string) (addr string, own bool, err error) {
	var list openapi3.Servers
	if op.Op.Servers != nil {
		list = *op.Op.Servers
	}
	if item := doc.Paths.Value(op.Path); len(list) == 0 && item != nil {
		list = item.Servers
	}
	own = len(list) > 0
	base, err := Base(doc, regBase, server)
	if server != "" || !own {
		return base, own, err
	}
	if err != nil {
		return "", own, &ServerError{Why: fmt.Sprintf("the spec declares the server %s for this operation, but there is no absolute base URL to compare it with", declared(list[0]))}
	}
	b, err := url.Parse(base)
	want := credential.OriginOf(base)
	if err != nil || want == "" {
		return "", own, &ServerError{Why: fmt.Sprintf("the spec declares the server %s for this operation, but the base URL %s is not a valid URL", declared(list[0]), spec.Line(spec.NoUser(base)))}
	}
	other, why := "", ""
	for _, s := range list {
		raw, u, err := spec.ServerURL(s)
		if err == nil {
			err = usable(s, raw, u)
		}
		if err != nil {
			if why == "" {
				why = err.Error()
			}
			continue
		}
		to := b.ResolveReference(u)
		to.User = nil
		if credential.Origin(to) == want {
			to.Scheme, to.Host = b.Scheme, b.Host // a mesma origem, escrita como na base
			return strings.TrimRight(to.String(), "/"), own, nil
		}
		if other == "" {
			other = to.String()
		}
	}
	if other != "" {
		return "", own, &ServerError{Addr: other, Why: fmt.Sprintf("the spec declares the server %s for this operation, outside the origin of the base URL (%s)", spec.Line(other), spec.Line(want))}
	}
	return "", own, &ServerError{Why: why}
}

// declared é o item como está na spec, para mensagens.
func declared(s *openapi3.Server) string {
	if s == nil {
		return "null"
	}
	return spec.Line(spec.NoUser(s.URL))
}

// usable recusa o item que não serve de endereço (SPEC-001-44, 47). Query ou
// fragmento também: o caminho da operação cairia dentro deles.
func usable(s *openapi3.Server, raw string, u *url.URL) error {
	why := ""
	switch {
	case u.User != nil:
		why = "it has a user or password"
	case strings.ContainsAny(raw, "?#"):
		why = "it has a query or a fragment"
	case u.Scheme != "" && u.Scheme != "http" && u.Scheme != "https":
		why = "only http and https are supported"
	case (u.Scheme != "" || strings.HasPrefix(raw, "//")) && u.Hostname() == "":
		why = "it has no host"
	case u.Scheme == "" && !strings.HasPrefix(raw, "/"):
		why = "a relative address must start with /"
	default:
		return nil
	}
	return fmt.Errorf("the spec declares the server %s for this operation, which cannot be used: %s", declared(s), why)
}
