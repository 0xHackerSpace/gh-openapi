package cmd

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/0xHackerSpace/gh-openapi/internal/registry"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const mcpFixture = "../testdata/mcp.yaml"

// visto é uma requisição recebida pelo servidor de teste.
type visto struct {
	Method, URI string
	Header      http.Header
	Body        string
}

// destino grava cada requisição e responde com o status configurado (padrão
// 200) e o eco da URI; redir, se não vazio, responde 302 para ele.
type destino struct {
	*httptest.Server
	mu     sync.Mutex
	reqs   []visto
	status int
	redir  string
}

func novoDestino(t *testing.T) *destino {
	t.Helper()
	d := &destino{}
	d.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		d.mu.Lock()
		d.reqs = append(d.reqs, visto{r.Method, r.URL.RequestURI(), r.Header.Clone(), string(b)})
		status, redir := d.status, d.redir
		d.mu.Unlock()
		if redir != "" {
			http.Redirect(w, r, redir, http.StatusFound)
			return
		}
		if status == 0 {
			status = 200
		}
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(map[string]string{"uri": r.URL.RequestURI()})
	}))
	t.Cleanup(d.Close)
	return d
}

func (d *destino) set(status int, redir string) {
	d.mu.Lock()
	d.status, d.redir = status, redir
	d.mu.Unlock()
}

func (d *destino) last() visto {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.reqs) == 0 {
		return visto{}
	}
	return d.reqs[len(d.reqs)-1]
}

func (d *destino) n() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.reqs)
}

// origem serve a spec e conta as leituras.
type origem struct {
	*httptest.Server
	mu   sync.Mutex
	body string
	hits int
}

func novaOrigem(t *testing.T, path string) *origem {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	o := &origem{body: string(b)}
	o.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		o.mu.Lock()
		defer o.mu.Unlock()
		o.hits++
		w.Write([]byte(o.body))
	}))
	t.Cleanup(o.Close)
	return o
}

func (o *origem) count() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.hits
}

// registraMCP registra testdata/mcp.yaml como api, com as chamadas indo
// para um destino que grava as requisições.
func registraMCP(t *testing.T, api string) (*destino, *origem) {
	t.Helper()
	d := novoDestino(t)
	o := novaOrigem(t, mcpFixture)
	mustRun(t, "api", "add", api, o.URL+"/openapi.yaml", "--server", d.URL)
	return d, o
}

// servir sobe ServeMCP num transporte em memória e conecta o cliente do SDK.
// No fim, fecha o cliente e confere que o servidor voltou sem erro.
func servir(t *testing.T, api string) (*mcp.ClientSession, *bytes.Buffer) {
	t.Helper()
	var errw bytes.Buffer
	st, ct := mcp.NewInMemoryTransports()
	done := make(chan error, 1)
	go func() { done <- ServeMCP(context.Background(), api, st, &errw, nil) }()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "teste", Version: "1"}, nil).Connect(context.Background(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cs.Close()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("ServeMCP: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Error("ServeMCP não terminou depois do cliente fechar")
		}
	})
	return cs, &errw
}

func nomesDasTools(t *testing.T, cs *mcp.ClientSession) map[string]*mcp.Tool {
	t.Helper()
	out := map[string]*mcp.Tool{}
	for tool, err := range cs.Tools(context.Background(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		out[tool.Name] = tool
	}
	return out
}

func chamarTool(t *testing.T, cs *mcp.ClientSession, name string, args any) (string, bool) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String(), res.IsError
}

// T08: o comando serve a API registrada; recusa nome sem registro, caminho
// e URL; não lê a origem; mudança no registro vale ao reiniciar
// (SPEC-004-01, 02, 06).
func TestMCPServe(t *testing.T) {
	isolate(t)
	d, o := registraMCP(t, "loja")
	antes := o.count()
	cs, _ := servir(t, "loja")
	ts := nomesDasTools(t, cs)
	if len(ts) != 20 || ts["items_list"] == nil {
		t.Errorf("%d tools", len(ts))
	}
	if text, isErr := chamarTool(t, cs, "public_get", nil); isErr || !strings.HasPrefix(text, "HTTP 200") || d.last().URI != "/public" {
		t.Errorf("chamada: %q %+v", text, d.last())
	}
	if o.count() != antes {
		t.Error("o servidor leu a origem da spec")
	}

	for _, arg := range []string{"nada", "./x.yaml", "https://x.example/spec.yaml"} {
		out, err := run(t, "mcp", arg)
		if err == nil || out != "" {
			t.Errorf("%s: %v %q", arg, err, out)
			continue
		}
		want := "use the name of a registered API"
		if arg == "nada" {
			want = "is not registered"
		}
		contem(t, err.Error(), want)
	}
	if out, err := run(t, "mcp"); err == nil || out != "" {
		t.Errorf("sem argumento: %v %q", err, out)
	}

	// Mudança de spec (refresh) e de apelidos vale no servidor novo; o
	// antigo segue com o que leu ao iniciar.
	o.mu.Lock()
	o.body = strings.Replace(o.body, "  /public:\n", "  /novo:\n    get:\n      operationId: novo\n      responses:\n        \"200\": {description: ok}\n  /public:\n", 1)
	o.mu.Unlock()
	mustRun(t, "api", "refresh", "loja")
	if err := os.WriteFile(registry.AliasFile("loja"), []byte("publico ler = GET /public\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if ts := nomesDasTools(t, cs); ts["novo_get"] != nil || ts["publico_ler"] != nil || len(ts) != 20 {
		t.Error("o servidor antigo mudou sem reiniciar")
	}
	cs2, _ := servir(t, "loja")
	ts = nomesDasTools(t, cs2)
	if ts["novo_get"] == nil || ts["publico_ler"] == nil || ts["public_get"] != nil {
		t.Errorf("servidor novo sem a mudança: %d tools", len(ts))
	}
}

// recWriter grava o que o servidor escreve e repassa ao cliente.
type recWriter struct {
	io.WriteCloser
	mu  sync.Mutex
	buf bytes.Buffer
}

func (r *recWriter) Write(p []byte) (int, error) {
	r.mu.Lock()
	r.buf.Write(p)
	r.mu.Unlock()
	return r.WriteCloser.Write(p)
}

// T08: sobre pipes, tudo que o servidor escreve é JSON-RPC, também com
// apelido recusado e pattern não conferido; os avisos vão para o stderr
// (SPEC-004-03).
func TestMCPSaidaSoProtocolo(t *testing.T) {
	isolate(t)
	registraMCP(t, "loja")
	if err := os.WriteFile(registry.AliasFile("loja"), []byte("linha ruim\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cr, sw := io.Pipe() // servidor -> cliente
	sr, cw := io.Pipe() // cliente -> servidor
	rec := &recWriter{WriteCloser: sw}
	var errw bytes.Buffer
	done := make(chan error, 1)
	go func() {
		done <- ServeMCP(context.Background(), "loja", &mcp.IOTransport{Reader: sr, Writer: rec}, &errw, nil)
	}()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "teste", Version: "1"}, nil).Connect(context.Background(), &mcp.IOTransport{Reader: cr, Writer: cw}, nil)
	if err != nil {
		t.Fatal(err)
	}
	nomesDasTools(t, cs)
	if text, _ := chamarTool(t, cs, "items_list", map[string]any{"code": "abc"}); !strings.Contains(text, "warning: pattern") {
		t.Errorf("aviso de pattern fora do resultado: %q", text)
	}
	chamarTool(t, cs, "items_get", map[string]any{})
	cs.Close()
	if err := <-done; err != nil {
		t.Errorf("ServeMCP: %v", err)
	}
	rec.mu.Lock()
	written := rec.buf.String()
	rec.mu.Unlock()
	sc := bufio.NewScanner(strings.NewReader(written))
	sc.Buffer(nil, 16<<20)
	lines := 0
	for sc.Scan() {
		lines++
		var m map[string]any
		if json.Unmarshal(sc.Bytes(), &m) != nil || m["jsonrpc"] != "2.0" {
			t.Errorf("linha fora do protocolo: %.200q", sc.Text())
		}
	}
	if lines < 3 {
		t.Errorf("só %d linhas", lines)
	}
	contem(t, errw.String(), "warning:", "Aliases refused", "linha ruim")
	if strings.Contains(written, "Aliases refused") {
		t.Error("aviso na saída do protocolo")
	}
}

// T09: mcp é reserved name para registro novo; um registro antigo segue
// em list, show, call e api, com aviso, e gh openapi mcp mcp o serve
// (SPEC-004-04, D2).
func TestMCPNomeReservado(t *testing.T) {
	isolate(t)
	errb := capturaStderr(t)
	o := novaOrigem(t, mcpFixture)
	if _, err := run(t, "api", "add", "mcp", o.URL+"/s.yaml"); err == nil || !strings.Contains(err.Error(), "reserved name") {
		t.Fatalf("api add mcp: %v", err)
	}
	if regFile(t, "mcp") != nil {
		t.Fatal("api add mcp gravou")
	}
	if registry.ValidName("mcp") != nil {
		t.Error("ValidName(mcp) mudou")
	}
	// Registro antigo, gravado como uma versão anterior gravaria.
	d, _ := registraMCP(t, "velho")
	var e registry.Entry
	if err := json.Unmarshal(regFile(t, "velho"), &e); err != nil {
		t.Fatal(err)
	}
	e.Name = "mcp"
	b, _ := json.Marshal(e)
	if err := os.WriteFile(filepath.Join(registry.Dir(), "mcp.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	contem(t, mustRun(t, "list", "mcp"), "listItems")
	contem(t, mustRun(t, "show", "mcp", "getPublic"), "GET /public")
	contem(t, mustRun(t, "call", "mcp", "getPublic", "--dry-run"), "GET "+d.URL+"/public")
	errb.Reset()
	contem(t, mustRun(t, "api", "show", "mcp"), "Name:")
	contem(t, errb.String(), `"mcp" lost its generated commands`)
	errb.Reset()
	contem(t, mustRun(t, "api", "list"), "mcp")
	contem(t, errb.String(), `"mcp" lost its generated commands`)
	errb.Reset()
	if _, err := run(t, "mcp", "items", "list"); err == nil {
		t.Error("gh openapi mcp items list não deu erro")
	}
	contem(t, errb.String(), "register it under another name")
	cs, _ := servir(t, "mcp")
	if len(nomesDasTools(t, cs)) != 20 {
		t.Error("gh openapi mcp mcp não serviu o registro antigo")
	}
	contem(t, mustRun(t, "api", "remove", "mcp"), "removed")
}

// T11: para os mesmos valores, a tool envia a mesma requisição que o
// comando gerado (SPEC-004-17).
func TestMCPMesmaRequisicaoQueOComando(t *testing.T) {
	isolate(t)
	capturaStderr(t) // o pattern do corpo avisa no comando gerado
	d, _ := registraMCP(t, "loja")
	cs, _ := servir(t, "loja")
	casos := []struct {
		cmd  []string
		tool string
		args string
	}{
		{[]string{"loja", "items", "list", "--q", "ab", "--kind", "a", "--tag-ids", "1", "--tag-ids", "2", "--x-mode", "fast", "--body", "b", "-p", "filter[name]=f"},
			"items_list", `{"q":"ab","kind":"a","tagIds":[1,2],"X-Mode":"fast","query_body":"b","query_filter_name":"f"}`},
		{[]string{"loja", "items", "update", "--slug", "p", "--name", "a", "--n", "9223372036854775807", "-f", "slug=b"},
			"items_update", `{"slug":"p","body":{"slug":"b","name":"a","n":9223372036854775807}}`},
		{[]string{"loja", "items", "delete", "--slug", "z", "--yes"}, "items_delete", `{"slug":"z"}`},
	}
	for _, c := range casos {
		mustRun(t, c.cmd...)
		a := d.last()
		if _, isErr := chamarTool(t, cs, c.tool, json.RawMessage(c.args)); isErr {
			t.Fatalf("%s falhou", c.tool)
		}
		b := d.last()
		if a.Method != b.Method || a.URI != b.URI {
			t.Errorf("%s: %s %s x %s %s", c.tool, a.Method, a.URI, b.Method, b.URI)
		}
		if !reflect.DeepEqual(a.Header, b.Header) {
			t.Errorf("%s: headers\n%v\n%v", c.tool, a.Header, b.Header)
		}
		if !jsonIgual(a.Body, b.Body) {
			t.Errorf("%s: corpo %s x %s", c.tool, a.Body, b.Body)
		}
	}
}

func jsonIgual(a, b string) bool {
	if a == b {
		return true
	}
	dec := func(s string) any {
		d := json.NewDecoder(strings.NewReader(s))
		d.UseNumber()
		var v any
		if d.Decode(&v) != nil {
			return s
		}
		return v
	}
	return reflect.DeepEqual(dec(a), dec(b))
}

// T12: credencial pelo servidor, com as regras da SPEC-003; login e logout
// valem com o servidor no ar; sem credencial, a API responde (SPEC-004-22,
// 23, 24).
func TestMCPCredencial(t *testing.T) {
	isolate(t)
	chaveiro(t)
	d, _ := registraMCP(t, "loja")
	cs, _ := servir(t, "loja")
	auth := func() string { return d.last().Header.Get("Authorization") }

	// Sem credencial da API: sobe, lista, e o token do gh não vai por http.
	if len(nomesDasTools(t, cs)) != 20 {
		t.Error("sem credencial não listou")
	}
	d.set(401, "")
	text, isErr := chamarTool(t, cs, "items_list", nil)
	if !isErr || !strings.HasPrefix(text, "HTTP 401") || !strings.Contains(text, `"uri":"/items"`) || auth() != "" {
		t.Errorf("401: %v %q %q", isErr, text, auth())
	}
	d.set(0, "")

	// Login com o servidor no ar vale na chamada seguinte.
	entrada(t, sentLogin)
	mustRun(t, "api", "login", "loja")
	chamarTool(t, cs, "items_list", nil)
	if auth() != "Bearer "+sentLogin {
		t.Errorf("login: %q", auth())
	}
	chamarTool(t, cs, "public_get", nil)
	if auth() != "" {
		t.Error("credencial em operação com security: []")
	}
	// A variável vale sobre o chaveiro.
	t.Setenv("GH_OPENAPI_TOKEN_LOJA", sentEnv)
	chamarTool(t, cs, "items_list", nil)
	if auth() != "Bearer "+sentEnv {
		t.Errorf("variável: %q", auth())
	}
	t.Setenv("GH_OPENAPI_TOKEN_LOJA", "")
	// Logout com o servidor no ar vale na chamada seguinte.
	mustRun(t, "api", "logout", "loja")
	chamarTool(t, cs, "items_list", nil)
	if auth() != "" {
		t.Errorf("logout: %q", auth())
	}

	// Origem presa diferente do endereço base: não envia e avisa.
	entrada(t, sentLogin)
	mustRun(t, "api", "login", "loja")
	var e registry.Entry
	json.Unmarshal(regFile(t, "loja"), &e)
	e.Base = strings.Replace(d.URL, "127.0.0.1", "localhost", 1)
	b, _ := json.Marshal(e)
	os.WriteFile(filepath.Join(registry.Dir(), "loja.json"), b, 0o600)
	cs2, _ := servir(t, "loja")
	text, _ = chamarTool(t, cs2, "items_list", nil)
	if auth() != "" || !strings.Contains(text, "warning: the credential for loja was not sent") {
		t.Errorf("outra origem: %q %q", auth(), text)
	}
}

// T13: o valor da credencial (chaveiro, variável, token do gh) não aparece
// na lista de tools, em resultado, erro nem stderr (SPEC-004-25).
func TestMCPSigilo(t *testing.T) {
	isolate(t)
	chaveiro(t)
	errb := capturaStderr(t)
	d, _ := registraMCP(t, "loja")
	outra := novoDestino(t)
	entrada(t, sentLogin)
	mustRun(t, "api", "login", "loja")
	registraMCP(t, "loja2")
	t.Setenv("GH_OPENAPI_TOKEN_LOJA2", sentEnv)
	fechado := httptest.NewServer(http.NotFoundHandler())
	fechado.Close()
	mustRun(t, "api", "add", "rede", novaOrigem(t, mcpFixture).URL+"/s.yaml", "--server", fechado.URL)

	var all []string
	for _, api := range []string{"loja", "loja2", "rede"} {
		cs, errw := servir(t, api)
		list, err := cs.ListTools(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(list)
		all = append(all, string(b))
		for _, c := range []struct {
			tool string
			args any
		}{
			{"items_list", nil},                            // sucesso (ou rede)
			{"items_get", map[string]any{}},                // validação
			{"items_list", map[string]any{"X-Code": "A1"}}, // header inválido
		} {
			text, _ := chamarTool(t, cs, c.tool, c.args)
			all = append(all, text)
		}
		d.set(401, "")
		text, _ := chamarTool(t, cs, "items_list", nil)
		all = append(all, text)
		d.set(0, outra.URL+"/x")
		text, _ = chamarTool(t, cs, "items_list", nil)
		all = append(all, text)
		d.set(0, "")
		all = append(all, errw.String())
	}
	if outra.n() != 0 {
		t.Error("redirect com credencial foi seguido")
	}
	all = append(all, errb.String())
	semSentinela(t, "mcp", all...)
	if !strings.Contains(strings.Join(all, "\n"), "not followed") {
		t.Error("o caso de redirect não foi exercitado")
	}
}

// T10: na CLI, o nome da tool em show e --help, o aviso de pattern em toda
// chamada, inteiro grande com os mesmos dígitos, nullable da 3.0 e query
// ["array","null"] (SPEC-004-27, 28, 30, 31, 33).
func TestCLIItensDaIssue10(t *testing.T) {
	isolate(t)
	errb := capturaStderr(t)
	d, _ := registraMCP(t, "loja")
	full := "a_very_long_resource_name_for_testing_another_quite_long_segment_and_one_more_segment_here_get"
	contem(t, mustRun(t, "show", "loja", "longHere"), "MCP tool: a_very_long_resource_name_for_testing_another_quite_lon_", "(shortened from "+full+")")
	contem(t, mustRun(t, "loja", "a-very-long-resource-name-for-testing", "another-quite-long-segment", "and-one-more-segment-here", "get", "--help"),
		"MCP tool: a_very_long_resource_name_for_testing_another_quite_lon_", "(shortened from "+full+")")
	contem(t, mustRun(t, "loja", "items", "list", "--help"), "MCP tool: items_list\n")

	// Aviso de pattern nos dois comandos, um depois do outro.
	errb.Reset()
	mustRun(t, "loja", "items", "list", "--code", "abc")
	mustRun(t, "call", "loja", "listItems", "-p", "code=abc")
	if n := strings.Count(errb.String(), "warning: pattern"); n != 2 {
		t.Errorf("%d avisos em %q", n, errb.String())
	}

	// Inteiro acima de 2^53 com os mesmos dígitos.
	for _, n := range []string{"9007199254740993", "9223372036854775807"} {
		for _, args := range [][]string{
			{"call", "loja", "createItem", "-f", "name=a", "-f", "n=" + n},
			{"loja", "items", "create", "--name", "a", "--n", n},
			{"loja", "items", "create", "--name", "a", "-f", "n=" + n},
		} {
			mustRun(t, args...)
			if b := d.last().Body; !strings.Contains(b, `"n":`+n) {
				t.Errorf("%v: corpo %s", args, b)
			}
		}
		mustRun(t, "loja", "items", "list", "--n", n)
		if u := d.last().URI; u != "/items?n="+n {
			t.Errorf("query: %s", u)
		}
	}

	// Query ["array","null"] por flag repetida e por -p; inválido recusado.
	mustRun(t, "loja", "items", "list", "--tag-ids", "1", "--tag-ids", "2")
	if u := d.last().URI; u != "/items?tagIds=1&tagIds=2" {
		t.Errorf("tagIds: %s", u)
	}
	mustRun(t, "call", "loja", "listItems", "-p", "tagIds=3")
	if u := d.last().URI; u != "/items?tagIds=3" {
		t.Errorf("tagIds por -p: %s", u)
	}
	if _, err := run(t, "loja", "items", "list", "--tag-ids", "x"); err == nil || !strings.Contains(err.Error(), "--tag-ids") {
		t.Errorf("tagIds inválido: %v", err)
	}

	// nullable da 3.0: flag, null aceito e tipo legível.
	o := novaOrigem(t, "../testdata/mcp-30.yaml")
	mustRun(t, "api", "add", "t30", o.URL+"/s.yaml", "--server", d.URL)
	contem(t, mustRun(t, "t30", "things", "create", "--help"), "--note", "string|null")
	contem(t, mustRun(t, "t30", "things", "get", "--help"), "--label", "string|null")
	contem(t, mustRun(t, "show", "t30", "listThings"), "string|null")
	mustRun(t, "t30", "things", "create", "--note", "null")
	if b := d.last().Body; b != `{"note":null}` {
		t.Errorf("null no corpo: %s", b)
	}
	mustRun(t, "t30", "things", "create", "-f", `meta=null`)
	if b := d.last().Body; b != `{"meta":null}` {
		t.Errorf("objeto nullable: %s", b)
	}
}

// nullable da 3.0 vale nas flags de todo tipo escalar, direto ou por
// anyOf/oneOf; sem nullable, null é recusado (SPEC-004-30, #10).
func TestFlagsNullable30(t *testing.T) {
	isolate(t)
	f := filepath.Join(t.TempDir(), "s.yaml")
	if err := os.WriteFile(f, []byte(`openapi: 3.0.3
info: {title: x, version: "1"}
servers: [{url: "https://h.example"}]
paths:
  /pets:
    get:
      operationId: listPets
      parameters:
        - {name: ids, in: query, schema: {type: array, nullable: true, items: {type: integer}}}
        - {name: max, in: query, schema: {type: integer, nullable: true}}
      responses: {"200": {description: ok}}
    post:
      operationId: addPet
      requestBody:
        content:
          application/json:
            schema:
              type: object
              properties:
                int: {type: integer, nullable: true}
                num: {type: number, nullable: true}
                bool: {type: boolean, nullable: true}
                enum: {type: string, nullable: true, enum: [a, null]}
                one: {nullable: true, oneOf: [{$ref: "#/components/schemas/Size"}]}
                any: {anyOf: [{type: integer, nullable: true}]}
                all: {nullable: true, allOf: [{$ref: "#/components/schemas/Size"}]}
                strict: {type: integer}
      responses: {"200": {description: ok}}
components:
  schemas:
    Size: {type: integer}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	mustRun(t, "api", "add", "demo-nullable", f)
	create := []string{"demo-nullable", "pets", "create", "--dry-run"}
	for _, n := range []string{"int", "num", "bool", "enum", "one", "any"} {
		contem(t, mustRun(t, append(create, "--"+n+"=null")...), `{"`+n+`":null}`)
	}
	contem(t, mustRun(t, append(create, "--int", "7", "--bool")...), `{"bool":true,"int":7}`)
	// allOf não vira flag, com ou sem nullable (SPEC-002-47): vai por -f.
	contem(t, mustRun(t, append(create, "-f", "all=null")...), `{"all":null}`)
	if _, err := run(t, append(create, "--strict", "null")...); err == nil || !strings.Contains(err.Error(), "--strict") {
		t.Errorf("null sem nullable: %v", err)
	}
	contem(t, mustRun(t, "demo-nullable", "pets", "get", "--ids", "1", "--ids", "2", "--max", "3", "--dry-run"), "/pets?ids=1&ids=2&max=3\n")
}

// nullable não é palavra da 3.1: show, ajuda e component:schemas não mostram
// null por causa dele, as flags continuam, e o null do jeito da 3.1 segue
// aparecendo. A 3.0 não muda (SPEC-004-30, #62).
func TestNullablePorVersao(t *testing.T) {
	isolate(t)
	for _, c := range []struct{ versao, api, nulo string }{{"3.0.3", "demo30", "|null"}, {"3.1.0", "demo31", ""}} {
		novo := ""
		if c.versao == "3.1.0" {
			novo = `
        novo: {type: [string, "null"]}
        uniao: {anyOf: [{type: string}, {type: "null"}]}`
		}
		f := filepath.Join(t.TempDir(), "s.yaml")
		if err := os.WriteFile(f, []byte(`openapi: `+c.versao+`
info: {title: x, version: "1"}
servers: [{url: "https://h.example"}]
paths:
  /pets:
    post:
      operationId: addPet
      parameters:
        - {name: max, in: query, schema: {type: integer, nullable: true}}
      requestBody:
        content:
          application/json:
            schema: {$ref: "#/components/schemas/Pet"}
      responses: {"200": {description: ok}}
components:
  schemas:
    Size: {type: string}
    Velho: {type: string, nullable: true}
    Pet:
      type: object
      properties:
        texto: {type: string, nullable: true}
        num: {type: integer, nullable: true}
        opcao: {type: string, nullable: true, enum: [a, b]}
        todos: {nullable: true, allOf: [{$ref: "#/components/schemas/Size"}]}`+novo+`
`), 0o600); err != nil {
			t.Fatal(err)
		}
		mustRun(t, "api", "add", c.api, f)
		n := c.nulo
		show := mustRun(t, "show", c.api, "addPet")
		contem(t, show, "integer"+n+"\n", "- texto: string"+n+"\n", "- num: integer"+n+"\n", "- opcao: string"+n+" (values: a, b)\n", "- todos: string"+n+"\n")
		help := mustRun(t, c.api, "pets", "create", "--help")
		contem(t, help, "--max", "query max: integer"+n+"\n", "--texto", "field texto: string"+n+"\n", "--num", "field num: integer"+n+"\n",
			"--opcao", "field opcao: string"+n+" (values: a, b)\n", "field todos: string"+n+";")
		pet := mustRun(t, "component:schemas", c.api, "Pet")
		contem(t, pet, "  texto  string"+n+"\n", "  num    integer"+n+"\n")
		contem(t, mustRun(t, "component:schemas", c.api, "Velho"), "Type: string"+n+"\n")
		create := []string{c.api, "pets", "create", "--dry-run"}
		if c.versao == "3.0.3" {
			contem(t, mustRun(t, append(create, "--texto", "null", "--num", "null")...), `{"num":null,"texto":null}`)
			continue
		}
		contem(t, show, "- novo: string|null\n", "- uniao: string|null\n")
		contem(t, help, "field novo: string|null\n", "field uniao: string|null\n")
		contem(t, pet, "  novo   string|null\n")
		contem(t, mustRun(t, append(create, "--novo", "null", "--uniao", "null")...), `{"novo":null,"uniao":null}`)
		// O campo só aceita texto: null na flag é o texto "null".
		contem(t, mustRun(t, append(create, "--texto", "null")...), `{"texto":"null"}`)
		if _, err := run(t, append(create, "--num", "null")...); err == nil || !strings.Contains(err.Error(), "is not of type integer") {
			t.Errorf("--num null: %v", err)
		}
		if _, err := run(t, append(create, "-f", "texto=null")...); err == nil || !strings.Contains(err.Error(), "--texto") {
			t.Errorf("-f texto=null: %v", err)
		}
	}
}

// T14: a ajuda geral e a do comando mostram como iniciar o servidor e como
// configurá-lo num cliente MCP (SPEC-004-05).
func TestMCPAjuda(t *testing.T) {
	isolate(t)
	contem(t, mustRun(t, "help"), "gh openapi mcp <api>", "claude mcp add mealie -- gh openapi mcp mealie")
	for _, flag := range []string{"--help", "-h"} {
		contem(t, mustRun(t, "mcp", flag), "usage: gh openapi mcp <api>", "standard input", "recipes_list",
			"read-only", "destructive", "GH_OPENAPI_TOKEN_<NAME>", "claude mcp add mealie -- gh openapi mcp mealie")
	}
}
