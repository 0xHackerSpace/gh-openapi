package invoke

import (
	"errors"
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

// Choice é a escolha de servers de uma chamada (SPEC-011): Stored, a do
// registro; Flags, a de --server-item e --server-var.
type Choice struct{ Stored, Flags spec.ServerChoice }

// Address é o endereço da chamada: server (--server), senão o servers da
// operação, senão o do caminho, senão a base (SPEC-001-34 a 49). O endereço
// declarado só vale na origem da base: a spec não escolhe outro host. own
// diz se a operação ou o caminho declara servers, também com erro. choice
// é a escolha do registro e das flags (SPEC-011): as flags nunca levam a
// chamada a outra origem.
func Address(doc *openapi3.T, op spec.Operation, regBase, server string, choice ...Choice) (addr string, own bool, err error) {
	var ch Choice
	if len(choice) > 0 {
		ch = choice[0]
	}
	var list openapi3.Servers
	if op.Op.Servers != nil {
		list = *op.Op.Servers
	}
	if item := doc.Paths.Value(op.Path); len(list) == 0 && item != nil {
		list = item.Servers
	}
	own = len(list) > 0
	if !ch.Flags.Empty() {
		addr, err := chosen(doc, list, regBase, server, ch)
		return addr, own, err
	}
	base, err := Base(doc, regBase, server)
	if server != "" || !own {
		return base, own, err
	}
	if err != nil {
		return "", own, &ServerError{Why: fmt.Sprintf("the spec declares the server %s for this operation, but there is no absolute base URL to compare it with (%s)", declared(list[0]), strings.TrimSuffix(err.Error(), "; provide --server"))}
	}
	b, err := url.Parse(base)
	want := credential.OriginOf(base)
	if err != nil || want == "" {
		return "", own, &ServerError{Why: fmt.Sprintf("the spec declares the server %s for this operation, but the base URL %s is not a valid URL", declared(list[0]), spec.Line(spec.NoUser(base)))}
	}
	other, why := "", ""
	for _, s := range list {
		raw, u, err := spec.ServerURL(s, spec.StoredVars(s, ch.Stored.Vars))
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

// chosen é o endereço com a escolha das flags (SPEC-011-02 a 08, 20, 21):
// o item da lista que vale (list, a da operação ou do caminho; vazia, a da
// raiz) com os valores do registro e das flags, resolvido contra a base sem
// as flags e só na origem dela. Outra origem é recusada, com ou sem
// credencial, antes de qualquer envio.
func chosen(doc *openapi3.T, list openapi3.Servers, regBase, server string, ch Choice) (string, error) {
	if server != "" {
		return "", errors.New("use --server or --server-var/--server-item, not both")
	}
	base, err := Base(doc, regBase, "")
	if err != nil {
		return "", &ServerError{Why: fmt.Sprintf("--server-var/--server-item need a base URL to compare the origin with (%s)", strings.TrimSuffix(err.Error(), "; provide --server"))}
	}
	b, err := url.Parse(base)
	want := credential.OriginOf(base)
	if err != nil || want == "" {
		return "", &ServerError{Why: fmt.Sprintf("the base URL %s is not a valid URL", spec.Line(spec.NoUser(base)))}
	}
	c, def := ch.Flags, -1
	var keep func(*url.URL) bool
	if len(list) > 0 {
		keep = func(u *url.URL) bool { return credential.Origin(b.ResolveReference(u)) == want }
	} else {
		list, def = spec.RootServers(doc)
		if c.Item == 0 && ch.Stored.Item > 0 {
			c.Item = ch.Stored.Item // o item gravado no registro (SPEC-011-04)
		}
		if def < 0 && regBase == "" {
			def = 0 // uso direto por arquivo: só o item 1, como hoje (SPEC-001-43)
		}
	}
	_, _, u, err := spec.PickServer(list, c, ch.Stored.Vars, def, keep)
	if err != nil {
		return "", err
	}
	if u == nil {
		return "", errors.New("--server-var/--server-item: no servers item can be used; provide --server")
	}
	to := b.ResolveReference(u)
	to.User = nil
	if credential.Origin(to) != want {
		return "", &ServerError{Addr: to.String(), Why: fmt.Sprintf("--server-var/--server-item lead to %s, outside the origin of the base URL (%s), the only one the API credential is tied to; register the API under another name with that choice (gh openapi api add <name> <source> --server-var/--server-item)", spec.Line(to.String()), spec.Line(want))}
	}
	// Origem já conferida acima; reescrever esquema e host pelos da base
	// garante que o envio vai à origem a que a credencial está presa.
	to.Scheme, to.Host = b.Scheme, b.Host
	return strings.TrimRight(to.String(), "/"), nil
}

// declared é o item como está na spec, para mensagens.
func declared(s *openapi3.Server) string {
	if s == nil {
		return "null"
	}
	return spec.Line(spec.Shown(s.URL))
}

// usable recusa o item que não serve de endereço (SPEC-001-44, 47).
func usable(s *openapi3.Server, raw string, u *url.URL) error {
	why := spec.Unusable(raw, u)
	if why == "" {
		return nil
	}
	return fmt.Errorf("the spec declares the server %s for this operation, which cannot be used: %s", declared(s), why)
}
