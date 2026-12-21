package invoke

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
)

const valor = "SENTINELA-3f9c"

// gravador guarda os headers recebidos por caminho.
type gravador struct {
	*httptest.Server
	mu   sync.Mutex
	seen map[string]http.Header
	// redir, se não vazio, responde 'code' com Location redir em /itens.
	redir string
	code  int
}

func novoGravador(t *testing.T, comTLS bool) *gravador {
	t.Helper()
	g := &gravador{seen: map[string]http.Header{}}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		g.seen[r.URL.Path] = r.Header.Clone()
		redir, code := g.redir, g.code
		g.mu.Unlock()
		if redir != "" && r.URL.Path == "/itens" {
			http.Redirect(w, r, redir, code)
			return
		}
		w.Write([]byte(`{}`))
	})
	if comTLS {
		g.Server = httptest.NewTLSServer(h)
	} else {
		g.Server = httptest.NewServer(h)
	}
	t.Cleanup(g.Close)
	return g
}

func (g *gravador) got(path, h string) (string, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	hs, ok := g.seen[path]
	if !ok {
		return "", false
	}
	return hs.Get(h), true
}

func loadFile(t *testing.T, path string) *openapi3.T {
	t.Helper()
	d, err := spec.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func origem(t *testing.T, raw string) string {
	t.Helper()
	return credential.OriginOf(raw)
}

// gotWarnings recebe os avisos (Warnings) das chamadas feitas por chamar.
var gotWarnings *[]string

// avisos captura os avisos das próximas chamadas no teste.
func avisos(t *testing.T) *[]string {
	t.Helper()
	var got []string
	gotWarnings = &got
	t.Cleanup(func() { gotWarnings = nil })
	return &got
}

func chamar(t *testing.T, doc *openapi3.T, id, base string, in Input) error {
	t.Helper()
	op, err := spec.Find(doc, id)
	if err != nil {
		t.Fatal(err)
	}
	req, body, err := Prepare(doc, op, base, in)
	if err != nil {
		t.Fatal(err)
	}
	if gotWarnings != nil {
		*gotWarnings = append(*gotWarnings, Warnings(req)...)
	}
	_, _, _, err = Send(req, body)
	return err
}

func esquema(t *testing.T, doc *openapi3.T, name string) credential.Scheme {
	t.Helper()
	s, _ := credential.Schemes(doc)
	for _, x := range s {
		if x.Name == name {
			return x
		}
	}
	t.Fatalf("esquema %s does not exist", name)
	return credential.Scheme{}
}

func cred(doc *openapi3.T, t *testing.T, scheme, base string) *credential.Credential {
	return &credential.Credential{API: "minha", Value: valor, Source: "login", Scheme: esquema(t, doc, scheme), Origin: origem(t, base)}
}

func TestCredencialPorEsquema(t *testing.T) {
	auth := loadFile(t, "../../testdata/auth.yaml")
	g := novoGravador(t, false)
	for _, c := range []struct{ id, path, scheme, header, want string }{
		{"listItens", "/itens", "bearerAuth", "Authorization", "Bearer " + valor},
		{"getOauth", "/oauth", "oauth", "Authorization", "Bearer " + valor},
		{"getOidc", "/oidc", "oidc", "Authorization", "Bearer " + valor},
		{"getChave", "/chave", "chaveApi", "X-API-Key", valor},
	} {
		if err := chamar(t, auth, c.id, g.URL, Input{Auth: cred(auth, t, c.scheme, g.URL)}); err != nil {
			t.Fatal(err)
		}
		if got, _ := g.got(c.path, c.header); got != c.want {
			t.Errorf("%s: %s=%q", c.id, c.header, got)
		}
		if c.header != "Authorization" {
			if got, _ := g.got(c.path, "Authorization"); got != "" {
				t.Errorf("%s: Authorization junto do apiKey", c.id)
			}
		}
	}
	// security: [] e operação de outro esquema saem sem credencial.
	for _, c := range []struct{ id, path, scheme string }{{"getPublico", "/publico", "bearerAuth"}, {"listItens", "/itens", "chaveApi"}} {
		chamar(t, auth, c.id, g.URL, Input{Auth: cred(auth, t, c.scheme, g.URL)})
		h := esquema(t, auth, c.scheme).Header
		if got, _ := g.got(c.path, h); got != "" {
			t.Errorf("%s com %s: credencial enviada", c.id, c.scheme)
		}
	}
	// servers da operação em outra origem: recusada, sem envio (SPEC-001-37).
	g.seen = map[string]http.Header{}
	op, err := spec.Find(auth, "getOutro")
	if err != nil {
		t.Fatal(err)
	}
	var se *ServerError
	if addr, own, err := Address(auth, op, g.URL, ""); !errors.As(err, &se) || !own || addr != "" || se.Addr != "http://outro.example" {
		t.Errorf("servers em outra origem: %q %v %v", addr, own, err)
	}
	if len(g.seen) != 0 {
		t.Errorf("o servidor recebeu %v", g.seen)
	}

	// Spec sem securitySchemes: bearer em toda operação.
	pet := loadFile(t, "../../testdata/petstore.yaml")
	padrao := &credential.Credential{API: "pet", Value: valor, Source: "env", Scheme: credential.Scheme{Kind: credential.Bearer, Header: "Authorization"}, Origin: origem(t, g.URL)}
	for _, c := range []struct {
		id, path string
		in       Input
	}{
		{"listPets", "/pets", Input{}},
		{"getPet", "/pets/1", Input{Params: map[string][]string{"petId": {"1"}}}},
		{"createPet", "/pets", Input{Body: []byte(`{"name":"rex"}`)}},
	} {
		c.in.Auth = padrao
		if err := chamar(t, pet, c.id, g.URL, c.in); err != nil {
			t.Fatal(err)
		}
		if got, _ := g.got(c.path, "Authorization"); got != "Bearer "+valor {
			t.Errorf("petstore %s: %q", c.id, got)
		}
	}
}

func TestCredencialSoNaOrigemPresa(t *testing.T) {
	auth := loadFile(t, "../../testdata/auth.yaml")
	g := novoGravador(t, false)
	u, _ := url.Parse(g.URL)
	comLocalhost := "http://localhost:" + u.Port()
	for _, c := range []struct{ name, presa, chamada string }{
		{"127.0.0.1 x localhost", comLocalhost, g.URL},
		{"localhost x 127.0.0.1", g.URL, comLocalhost},
		{"outra porta", "http://127.0.0.1:1", g.URL},
		{"outro esquema", "https://127.0.0.1:" + u.Port(), g.URL},
	} {
		w := avisos(t)
		g.seen = map[string]http.Header{}
		a := cred(auth, t, "bearerAuth", c.presa)
		if err := chamar(t, auth, "listItens", c.chamada, Input{Auth: a}); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got, ok := g.got("/itens", "Authorization"); !ok || got != "" {
			t.Errorf("%s: credencial enviada (%v)", c.name, ok)
		}
		if len(*w) != 1 || !strings.Contains((*w)[0], "differs") || strings.Contains((*w)[0], valor) {
			t.Errorf("%s: aviso %v", c.name, *w)
		}
	}
}

// discaLocal faz qualquer host cair no servidor de teste, para exercitar
// http fora de loopback.
func discaLocal(t *testing.T, addr string) {
	t.Helper()
	Transport = &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, addr)
	}}
	t.Cleanup(func() { Transport = nil })
}

func TestCredencialHTTPForaDeLoopback(t *testing.T) {
	auth := loadFile(t, "../../testdata/auth.yaml")
	g := novoGravador(t, false)
	discaLocal(t, g.Listener.Addr().String())
	base := "http://api.exemplo.test"

	w := avisos(t)
	a := cred(auth, t, "bearerAuth", base)
	chamar(t, auth, "listItens", base, Input{Auth: a})
	if got, ok := g.got("/itens", "Authorization"); !ok || got != "" {
		t.Errorf("http sem confirmação recebeu (%v)", ok)
	}
	if len(*w) != 1 || !strings.Contains((*w)[0], "http outside loopback") {
		t.Errorf("aviso: %v", *w)
	}
	a.AllowHTTP = true
	chamar(t, auth, "listItens", base, Input{Auth: a})
	if got, _ := g.got("/itens", "Authorization"); got != "Bearer "+valor {
		t.Errorf("http confirmado não recebeu: %q", got)
	}
	// A variável nunca tem AllowHTTP.
	e := cred(auth, t, "bearerAuth", base)
	e.Source = "env"
	g.seen = map[string]http.Header{}
	chamar(t, auth, "listItens", base, Input{Auth: e})
	if got, _ := g.got("/itens", "Authorization"); got != "" {
		t.Error("variável foi por http fora de loopback")
	}
}

func TestCredencialRedirect(t *testing.T) {
	auth := loadFile(t, "../../testdata/auth.yaml")
	origemSrv := novoGravador(t, true)
	outro := novoGravador(t, true)
	semTLS := novoGravador(t, false)
	Transport = &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	t.Cleanup(func() { Transport = nil })
	a := cred(auth, t, "bearerAuth", origemSrv.URL)

	ou, _ := url.Parse(outro.URL)
	su, _ := url.Parse(semTLS.URL)
	destinos := map[string]*gravador{
		"https://user:s3nha@" + ou.Host + "/x": outro,
		// https para http na mesma máquina
		"http://" + su.Host + "/x": semTLS,
	}
	for _, code := range []int{301, 302, 303, 307, 308} {
		for dest, srv := range destinos {
			origemSrv.redir, origemSrv.code = dest, code
			srv.seen = map[string]http.Header{}
			err := chamar(t, auth, "listItens", origemSrv.URL, Input{Auth: a})
			if err == nil || !strings.Contains(err.Error(), "not followed") || strings.Contains(err.Error(), "s3nha") || strings.Contains(err.Error(), valor) {
				t.Errorf("%d %s: %v", code, dest, err)
			}
			if _, ok := srv.got("/x", "Authorization"); ok {
				t.Errorf("%d %s: destino recebeu requisição", code, dest)
			}
		}
	}
	// Mesma origem: segue, com Authorization e com X-API-Key.
	origemSrv.redir, origemSrv.code = "/oauth", 302
	if err := chamar(t, auth, "listItens", origemSrv.URL, Input{Auth: a}); err != nil {
		t.Fatal(err)
	}
	if got, _ := origemSrv.got("/oauth", "Authorization"); got != "Bearer "+valor {
		t.Errorf("redirect na mesma origem sem Authorization: %q", got)
	}
	origemSrv.redir = ""
	k := cred(auth, t, "chaveApi", origemSrv.URL)
	// O apiKey só vale em /chave; a requisição preparada vai para /itens,
	// que o servidor redireciona, para provar que X-API-Key segue o redirect.
	op, _ := spec.Find(auth, "getChave")
	req, body, err := Prepare(auth, op, origemSrv.URL, Input{Auth: k})
	if err != nil {
		t.Fatal(err)
	}
	req.URL.Path = "/itens" // o servidor redireciona /itens; o header anexado é o do apiKey
	origemSrv.redir, origemSrv.code = "/fim", 307
	if _, _, _, err := Send(req, body); err != nil {
		t.Fatal(err)
	}
	if got, _ := origemSrv.got("/fim", "X-API-Key"); got != valor {
		t.Errorf("redirect na mesma origem sem X-API-Key: %q", got)
	}
}

func TestCredencialEHeaderDaPessoa(t *testing.T) {
	auth := loadFile(t, "../../testdata/auth.yaml")
	g := novoGravador(t, false)
	h := http.Header{}
	h.Set("Authorization", "Bearer da-pessoa")
	chamar(t, auth, "listItens", g.URL, Input{Header: h, Auth: cred(auth, t, "bearerAuth", g.URL)})
	if got, _ := g.got("/itens", "Authorization"); got != "Bearer da-pessoa" {
		t.Errorf("-H Authorization: %q", got)
	}
	h = http.Header{}
	h.Set("x-api-key", "da-pessoa")
	chamar(t, auth, "getChave", g.URL, Input{Header: h, Auth: cred(auth, t, "chaveApi", g.URL)})
	if got, _ := g.got("/chave", "X-API-Key"); got != "da-pessoa" {
		t.Errorf("-H x-api-key: %q", got)
	}
	if got, _ := g.got("/chave", "Authorization"); got != "" {
		t.Error("credencial foi em outro header")
	}
	h = http.Header{}
	h.Set("X-Outro", "1")
	chamar(t, auth, "listItens", g.URL, Input{Header: h, Auth: cred(auth, t, "bearerAuth", g.URL)})
	if got, _ := g.got("/itens", "Authorization"); got != "Bearer "+valor {
		t.Errorf("-H em outro header impediu a credencial: %q", got)
	}
}

// Uma API com credencial própria nunca manda o token do gh, mesmo em host
// que o gh conhece.
func TestCredencialNuncaComTokenDoGh(t *testing.T) {
	ambienteGh(t, "127.0.0.1")
	auth := loadFile(t, "../../testdata/auth.yaml")
	g := novoGravador(t, true)
	Transport = &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	t.Cleanup(func() { Transport = nil })

	// Controle: sem Auth, o gh manda o token (regra do PR #7).
	chamar(t, auth, "listItens", g.URL, Input{})
	if got, _ := g.got("/itens", "Authorization"); got != "token falso" {
		t.Fatalf("controle: %q", got)
	}
	chamar(t, auth, "listItens", g.URL, Input{Auth: cred(auth, t, "bearerAuth", g.URL)})
	if got, _ := g.got("/itens", "Authorization"); got != "Bearer "+valor {
		t.Errorf("anexada: %q", got)
	}
	chamar(t, auth, "listItens", g.URL, Input{Auth: cred(auth, t, "bearerAuth", "https://outro.example")})
	if got, _ := g.got("/itens", "Authorization"); got != "" {
		t.Errorf("de outra origem: %q", got)
	}
	// security: [] com credencial própria: nem ela nem o gh.
	chamar(t, auth, "getPublico", g.URL, Input{Auth: cred(auth, t, "bearerAuth", g.URL)})
	if got, _ := g.got("/publico", "Authorization"); got != "" {
		t.Errorf("security [] com gh: %q", got)
	}
}

// Caminho da spec que emenda no host da base não leva a chamada a outra
// origem (SPEC-001-55).
func TestCaminhoNaoMudaAOrigem(t *testing.T) {
	const base = "https://api.example.com"
	doc := func(path string) *openapi3.T {
		f := filepath.Join(t.TempDir(), "s.yaml")
		s := fmt.Sprintf("openapi: 3.0.3\ninfo: {title: x, version: '1'}\npaths:\n  %q:\n    post:\n      operationId: op\n      requestBody: {content: {application/octet-stream: {schema: {type: string, format: binary}}}}\n      responses: {'200': {description: ok}}\n", path)
		if err := os.WriteFile(f, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
		return loadFile(t, f)
	}
	for _, path := range []string{".outro.example/x", "@outro.example/x", ":pw@outro.example/x", "-x.example/x", ":8443/x", "@api.example.com:80/x", "@apİ.example.com/x"} {
		d := doc(path)
		op, err := spec.Find(d, "op")
		if err != nil {
			t.Fatal(err)
		}
		// Arquivo inexistente: a recusa vem antes de abrir.
		_, _, err = Prepare(d, op, base, Input{Files: []File{{Path: "/nao/existe"}}})
		if err == nil || !strings.Contains(err.Error(), "call refused") {
			t.Errorf("%s: %v", path, err)
		}
	}
	d := doc("/x")
	op, err := spec.Find(d, "op")
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range []string{base, "https://API.example.com:443/v1/"} {
		if req, _, err := Prepare(d, op, b, Input{}); err != nil || !strings.HasSuffix(req.URL.Path, "/x") {
			t.Errorf("%s: %v", b, err)
		}
	}
}

// SPEC-003-40: sem credencial anexada, só GET e HEAD seguem para outra origem.
func TestRedirectSemCredencialNaoRepeteEscrita(t *testing.T) {
	ambienteGh(t, "")
	doc := loadDoc(t, `{"openapi":"3.0.3","info":{"title":"t","version":"1"},"paths":{"/itens":{
		"get":{"responses":{"200":{"description":"ok"}}},
		"post":{"requestBody":{"content":{"application/json":{"schema":{"type":"object"}}}},"responses":{"200":{"description":"ok"}}},
		"delete":{"responses":{"200":{"description":"ok"}}}}}}`)
	src, outro := novoGravador(t, false), novoGravador(t, false)
	ou, _ := url.Parse(outro.URL)
	fora := "http://user:s3nha@" + ou.Host + "/x"
	for _, own := range []bool{false, true} { // true: API com login que não vale aqui
		for _, c := range []struct {
			method string
			code   int
			to     string
			segue  bool
		}{
			{"DELETE", 307, fora, false}, {"DELETE", 308, fora, false},
			{"POST", 307, fora, false}, {"POST", 308, fora, false},
			{"GET", 307, fora, true}, {"POST", 303, fora, true}, // vira GET, sem corpo
			{"DELETE", 307, "/x", true}, {"POST", 308, "/x", true},
		} {
			src.redir, src.code = c.to, c.code
			src.seen, outro.seen = map[string]http.Header{}, map[string]http.Header{}
			in := Input{}
			if c.method == "POST" {
				in.Body = []byte(`{"a":1}`)
			}
			if own {
				in.Auth = &credential.Credential{API: "minha", Value: valor, Origin: "https://outra.example:443", Scheme: credential.Scheme{Kind: credential.Bearer, Header: "Authorization"}}
			}
			op, err := spec.Find(doc, c.method+" /itens")
			if err != nil {
				t.Fatal(err)
			}
			req, body, err := Prepare(doc, op, src.URL, in)
			if err != nil {
				t.Fatal(err)
			}
			_, _, _, err = Send(req, body)
			destino := src
			if c.to == fora {
				destino = outro
			}
			if (err == nil) != c.segue || (destino.seen["/x"] != nil) != c.segue {
				t.Errorf("own=%v %s %d %s: erro %v, destino %v", own, c.method, c.code, c.to, err, destino.seen["/x"])
			}
			if err != nil && (!strings.Contains(err.Error(), "not followed") || strings.Contains(err.Error(), "s3nha")) {
				t.Errorf("mensagem: %v", err)
			}
		}
	}
}

func TestURLInvalidaNaoMostraSenha(t *testing.T) {
	op := spec.Operation{Method: "GET", Path: ":x/y", Op: &openapi3.Operation{}}
	for _, base := range []string{"https://u53r:s3nha@h.example.com", "https://h.example.com"} {
		_, _, err := Prepare(&openapi3.T{}, op, base, Input{})
		if err == nil || !strings.Contains(err.Error(), "the URL of the call is invalid") || strings.Contains(err.Error(), "s3nha") || strings.Contains(err.Error(), "u53r") {
			t.Errorf("%s: %v", base, err)
		}
	}
}

func TestRedirectParaOutraOrigemNaoLevaHeaders(t *testing.T) {
	ambienteGh(t, "")
	doc := loadDoc(t, `{"openapi":"3.0.3","info":{"title":"t","version":"1"},"paths":{"/itens":{
		"get":{"parameters":[{"name":"X-Chave","in":"header","schema":{"type":"string"}}],"responses":{"200":{"description":"ok"}}},
		"post":{"responses":{"200":{"description":"ok"}}}}}}`)
	for _, c := range []struct {
		nome, method string
		code         int
		cadeia       bool // A manda a B, e B a outro caminho de B
		mesma        bool
	}{
		{"GET", "GET", 302, false, false},
		{"dois saltos", "GET", 307, true, false},
		{"POST que vira GET", "POST", 303, false, false},
		{"mesma origem", "GET", 302, false, true},
	} {
		src, outro := novoGravador(t, false), novoGravador(t, false)
		src.code, src.redir = c.code, outro.URL+"/x"
		destino, caminho := outro, "/x"
		if c.mesma {
			src.redir, destino = "/x", src
		}
		if c.cadeia {
			src.redir, caminho = outro.URL+"/itens", "/x"
			outro.code, outro.redir = 302, "/x"
		}
		in := Input{Header: http.Header{"X-Api-Key": {valor}, "Authorization": {valor}, "Accept": {"text/csv"}}}
		if c.method == "GET" {
			in.Params = map[string][]string{"X-Chave": {valor}}
		}
		op, err := spec.Find(doc, c.method+" /itens")
		if err != nil {
			t.Fatal(err)
		}
		req, body, err := Prepare(doc, op, src.URL, in)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, _, err := Send(req, body); err != nil {
			t.Fatalf("%s: %v", c.nome, err)
		}
		h := destino.seen[caminho]
		if h == nil || h.Get("Accept") != "text/csv" {
			t.Fatalf("%s: destino recebeu %v", c.nome, h)
		}
		for _, k := range []string{"X-Api-Key", "Authorization", "Referer"} {
			if (h.Get(k) != "") != c.mesma {
				t.Errorf("%s: %s = %q", c.nome, k, h.Get(k))
			}
		}
		if c.method == "GET" && (h.Get("X-Chave") != "") != c.mesma {
			t.Errorf("%s: header de -p = %q", c.nome, h.Get("X-Chave"))
		}
	}
}

func TestRedirectParaOutraOrigemNaoLevaCorpo(t *testing.T) {
	ambienteGh(t, "")
	var corpo []byte
	destino := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		corpo, _ = io.ReadAll(r.Body)
		w.Write([]byte(`{}`))
	}))
	defer destino.Close()
	para := ""
	src := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/itens" {
			http.Redirect(w, r, para, http.StatusTemporaryRedirect)
			return
		}
		corpo, _ = io.ReadAll(r.Body)
		w.Write([]byte(`{}`))
	}))
	defer src.Close()
	for to, want := range map[string]string{destino.URL + "/x": "", "/x": `{"a":1}`} {
		para, corpo = to, nil
		req, err := http.NewRequest("GET", src.URL+"/itens", strings.NewReader(`{"a":1}`))
		if err != nil {
			t.Fatal(err)
		}
		if _, _, _, err := Send(req, []byte(`{"a":1}`)); err != nil {
			t.Fatal(err)
		}
		if string(corpo) != want {
			t.Errorf("%s: corpo %q, queria %q", to, corpo, want)
		}
	}
}
