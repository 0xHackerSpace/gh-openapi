package invoke

import (
	"errors"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
)

const (
	baseV1    = "https://api.example.com/v1"
	origemV1  = "https://api.example.com:443"
	outroHost = "https://outro.example.com/v2"
)

// comServers monta uma spec com GET e POST em /itens e os servers da raiz,
// do caminho e do GET.
func comServers(raiz, caminho, operacao openapi3.Servers) (*openapi3.T, spec.Operation, spec.Operation) {
	get, post := &openapi3.Operation{}, &openapi3.Operation{}
	if operacao != nil {
		get.Servers = &operacao
	}
	doc := &openapi3.T{Servers: raiz, Paths: openapi3.NewPaths(openapi3.WithPath("/itens", &openapi3.PathItem{Get: get, Post: post, Servers: caminho}))}
	ops := spec.Operations(doc)
	return doc, ops[0], ops[1]
}

func servers(urls ...string) openapi3.Servers {
	out := openapi3.Servers{}
	for _, u := range urls {
		out = append(out, &openapi3.Server{URL: u})
	}
	return out
}

func comVar(u, name, def string) openapi3.Servers {
	return openapi3.Servers{{URL: u, Variables: map[string]*openapi3.ServerVariable{name: {Default: def}}}}
}

// SPEC-001-34: a lista que vale.
func TestAddressLista(t *testing.T) {
	const v2, v3 = "https://api.example.com/v2", "https://api.example.com/v3"
	for _, c := range []struct {
		name              string
		caminho, operacao openapi3.Servers
		get, post         string
	}{
		{"só operação", nil, servers(v2), v2, baseV1},
		{"só caminho", servers(v2), nil, v2, v2},
		{"os dois", servers(v2), servers(v3), v3, v2},
		{"nenhum", nil, nil, baseV1, baseV1},
		{"operação vazia, com caminho", servers(v2), servers(), v2, v2},
		{"operação vazia, sem caminho", nil, servers(), baseV1, baseV1},
	} {
		doc, get, post := comServers(nil, c.caminho, c.operacao)
		for op, want := range map[*spec.Operation]string{&get: c.get, &post: c.post} {
			addr, own, err := Address(doc, *op, baseV1, "")
			if err != nil || addr != want || own != (want != baseV1) {
				t.Errorf("%s, %s: %q %v %v", c.name, op.Method, addr, own, err)
			}
		}
	}
}

// SPEC-001-35, 36, 44 a 46, 48: endereços que valem.
func TestAddressVale(t *testing.T) {
	const v2 = "https://api.example.com/v2"
	for _, c := range []struct {
		list openapi3.Servers
		want string
	}{
		{servers(v2), v2},
		{servers(v2 + "/"), v2},
		{servers("https://api.example.com:443/v2"), v2},
		{servers("HTTPS://API.example.com/v2"), v2},
		{servers("/v2"), v2},
		{servers("//api.example.com/v2"), v2},
		{servers("//api.example.com:443/v2"), v2},
		{servers(""), "https://api.example.com"},
		{servers("/"), "https://api.example.com"},
		{servers("https://api.example.com"), "https://api.example.com"},
		{comVar("https://{h}.example.com/v2", "h", "api"), v2},
		{comVar("{p}", "p", "/v2"), v2},
		{servers(outroHost, v2), v2},
		{servers(v2, "https://api.example.com/v3"), v2},
	} {
		doc, op, _ := comServers(nil, nil, c.list)
		if addr, own, err := Address(doc, op, baseV1, ""); err != nil || !own || addr != c.want {
			t.Errorf("%s: %q %v %v", c.list[0].URL, addr, own, err)
		}
	}
	// A base pode ter a porta explícita (uso direto por arquivo).
	doc, op, _ := comServers(servers("https://api.example.com:443/v1"), nil, servers("/v2"))
	if addr, _, err := Address(doc, op, "", ""); err != nil || addr != "https://api.example.com:443/v2" {
		t.Errorf("base com porta: %q %v", addr, err)
	}
	// Com usuário e senha, não é base (spec.Unusable, #65): recusa sem a senha.
	doc, op, _ = comServers(servers("https://u:s3gr3d0@api.example.com:443/v1"), nil, servers("/v2"))
	if msg := recusa(t, doc, op, "", ""); strings.Contains(msg, "s3gr3d0") || strings.Count(msg, "--server") != 1 || !strings.Contains(msg, "user or password") {
		t.Errorf("base com usuário: %q", msg)
	}
}

// recusa confere o ServerError e devolve a mensagem.
func recusa(t *testing.T, doc *openapi3.T, op spec.Operation, base, wantAddr string) string {
	t.Helper()
	addr, own, err := Address(doc, op, base, "")
	var se *ServerError
	if !errors.As(err, &se) || !own || addr != "" || se.Addr != wantAddr {
		t.Errorf("%v: %q %v %v", declaredAll(doc, op), addr, own, err)
		return ""
	}
	if !strings.HasPrefix(err.Error(), "call refused:") || !strings.Contains(err.Error(), "--server") {
		t.Errorf("mensagem: %v", err)
	}
	return err.Error()
}

func declaredAll(doc *openapi3.T, op spec.Operation) (out []string) {
	if op.Op.Servers != nil {
		for _, s := range *op.Op.Servers {
			out = append(out, declared(s))
		}
	}
	return out
}

// SPEC-001-36 a 38, 45, 46: outra origem é recusada, com o endereço, a
// origem da base, --server e a credencial na mensagem.
func TestAddressOutraOrigem(t *testing.T) {
	for _, c := range []struct {
		list openapi3.Servers
		addr string
	}{
		{servers(outroHost), outroHost},
		{servers("https://x.api.example.com/v2"), "https://x.api.example.com/v2"},
		{servers("https://api.example.com:8443"), "https://api.example.com:8443"},
		{servers("http://api.example.com/v2"), "http://api.example.com/v2"},
		{servers("//outro.example.com/v2"), outroHost},
		{servers("//api.example.com:80/v2"), "https://api.example.com:80/v2"},
		{comVar("https://{h}.example.com/v2", "h", "outro"), outroHost},
		{servers("https://apİ.example.com/v2"), "https://ap%C4%B0.example.com/v2"},
		{servers(outroHost, "https://terceiro.example.com"), outroHost},
		{servers("v2", outroHost), outroHost}, // SPEC-001-49
	} {
		// O caminho na mesma origem não salva a operação.
		doc, op, _ := comServers(nil, servers("/v3"), c.list)
		msg := recusa(t, doc, op, baseV1, c.addr)
		for _, want := range []string{c.addr, origemV1, "--server", "request data goes there, the API credential does not"} {
			if !strings.Contains(msg, want) {
				t.Errorf("%s: faltou %q em %q", c.addr, want, msg)
			}
		}
	}
	doc, op, _ := comServers(nil, nil, servers("https://api.example.com/v2"))
	recusa(t, doc, op, "https://apİ.example.com", "https://api.example.com/v2")
}

// SPEC-001-44, 47, 49: item que não serve é pulado; sozinho, recusa com o
// motivo e sem usuário nem senha.
func TestAddressNaoUtilizavel(t *testing.T) {
	for _, c := range []struct {
		list openapi3.Servers
		why  string
	}{
		{servers("https://{h}.example.com"), "{h}"},
		{comVar("https://api.example.com/{v}", "v", ""), "{v}"},
		{servers("https://api.example.com:x"), "valid URL"},
		{servers("ws://api.example.com/v2"), "http and https"},
		{servers("file:///v2"), "http and https"},
		{servers("https://u53r:s3gr3d0@api.example.com/v2"), "user or password"},
		{servers("//u53r:s3gr3d0@api.example.com/v2"), "user or password"},
		{servers("https://u53r:s3gr3d0/x@api.example.com"), "valid URL"},
		{servers("v2"), "start with /"},
		{servers("../v2"), "start with /"},
		{servers("https:v2"), "no host"},
		{servers("https:/v2"), "no host"},
		{servers("https://:443/v2"), "no host"},
		{servers("///v2"), "no host"},
		{servers("https://api.example.com/v2?x=1"), "query or a fragment"},
		{servers("https://api.example.com/v2?"), "query or a fragment"},
		{servers("https://api.example.com/v2#a"), "query or a fragment"},
		{servers("/v2#"), "query or a fragment"},
		{openapi3.Servers{nil}, "null"},
	} {
		doc, op, _ := comServers(nil, nil, c.list)
		msg := recusa(t, doc, op, baseV1, "")
		if !strings.Contains(msg, c.why) || strings.Contains(msg, "s3gr3d0") || strings.Contains(msg, "u53r") {
			t.Errorf("%v: %q", declaredAll(doc, op), msg)
		}
		doc, op, _ = comServers(nil, nil, append(c.list, servers("/v3")...))
		if addr, _, err := Address(doc, op, baseV1, ""); err != nil || addr != "https://api.example.com/v3" {
			t.Errorf("%v: %q %v", declaredAll(doc, op), addr, err)
		}
	}
	// Dois que não servem: vale o motivo do primeiro.
	doc, op, _ := comServers(nil, nil, servers("https://{h}.example.com", "v2"))
	if msg := recusa(t, doc, op, baseV1, ""); !strings.Contains(msg, "{h}") {
		t.Errorf("primeiro motivo: %q", msg)
	}
}

// SPEC-001-39: --server vence tudo e segue a regra de antes.
func TestAddressComServer(t *testing.T) {
	doc, op, _ := comServers(nil, servers("/v2"), servers(outroHost))
	for _, s := range []string{"https://api.example.com/v9", "https://terceiro.example.com/v9/"} {
		if addr, _, err := Address(doc, op, baseV1, s); err != nil || addr != s {
			t.Errorf("%s: %q %v", s, addr, err)
		}
	}
	if _, _, err := Address(doc, op, baseV1, "v9"); err == nil {
		t.Error("--server relativo aceito")
	}
}

// #68: --server segue a regra do api add em call e nos comandos gerados
// (os dois passam por Address), com e sem servers próprio, sem repetir a senha.
func TestAddressServerRecusado(t *testing.T) {
	semServers, get, _ := comServers(nil, nil, nil)
	comProprio, getProprio, _ := comServers(nil, nil, servers("/v2"))
	casos := map[string]string{
		"https://usuario:s3nh4-sentinela@api.example.com/v1": "embedded credential",
		"https://api.example.com/v1?key=x":                   "query or a fragment",
		"https://api.example.com/v1#frag":                    "query or a fragment",
		"ftp://api.example.com/v1":                           "absolute http(s)",
		"//api.example.com/v1":                               "absolute http(s)",
		"/v1":                                                "absolute http(s)",
	}
	for s, want := range casos {
		for _, c := range []struct {
			doc *openapi3.T
			op  spec.Operation
		}{{semServers, get}, {comProprio, getProprio}} {
			addr, _, err := Address(c.doc, c.op, baseV1, s)
			if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "--server") {
				t.Errorf("%s: %q %v", s, addr, err)
				continue
			}
			if strings.Contains(err.Error(), "s3nh4") || strings.Contains(err.Error(), "usuario") {
				t.Errorf("%s: mensagem repete a credencial: %v", s, err)
			}
		}
	}
}

// SPEC-001-43: a base do uso direto, sem base e com base que não é URL.
func TestAddressUsoDireto(t *testing.T) {
	doc, op, _ := comServers(servers(baseV1), nil, servers("/v2"))
	if addr, _, err := Address(doc, op, "", ""); err != nil || addr != "https://api.example.com/v2" {
		t.Errorf("base da raiz: %q %v", addr, err)
	}
	doc, op, post := comServers(nil, nil, servers(outroHost))
	if msg := recusa(t, doc, op, "", ""); !strings.Contains(msg, outroHost) || !strings.Contains(msg, "no absolute base URL") {
		t.Errorf("sem base: %q", msg)
	}
	doc.Servers = openapi3.Servers{nil} // servers: [null] na raiz: sem base, sem pânico
	recusa(t, doc, op, "", "")
	var se *ServerError
	if _, own, err := Address(doc, post, "", ""); err == nil || own || errors.As(err, &se) {
		t.Errorf("sem base e sem servers próprio: %v", err)
	}
	doc, op, _ = comServers(servers("https://{h}.example.com"), nil, servers("https://{h}.example.com/v2"))
	if msg := recusa(t, doc, op, "", ""); !strings.Contains(msg, "no absolute base URL") {
		t.Errorf("variável no host da base: %q", msg)
	}
}

// #70: nenhuma recusa pelo servers repete a query ou o fragmento.
func TestRecusaNaoRepeteQuery(t *testing.T) {
	for _, u := range []string{"http://127.0.0.1:8001/api?token=s3nh4", "http://127.0.0.1:8001/api#s3nh4"} {
		const want = "http://127.0.0.1:8001/api"
		doc, op, _ := comServers(servers(u), nil, nil)
		if _, err := Base(doc, "", ""); err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "s3nh4") {
			t.Errorf("Base(%q): %v", u, err)
		}
		// servers da operação, com e sem base para comparar.
		doc, op, _ = comServers(nil, nil, servers(u))
		for _, base := range []string{baseV1, ""} {
			if _, _, err := Address(doc, op, base, ""); err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "s3nh4") {
				t.Errorf("Address(%q, base %q): %v", u, base, err)
			}
		}
	}
}
