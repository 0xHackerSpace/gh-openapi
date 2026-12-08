package mcpserver

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/IanOliv/gh-openapi/internal/catalog"
	"github.com/IanOliv/gh-openapi/internal/credential"
	"github.com/IanOliv/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	mcpFixture = "../../testdata/mcp.yaml"
	mcp30      = "../../testdata/mcp-30.yaml"
	nomes      = "../../testdata/nomes.yaml"
	authFile   = "../../testdata/auth.yaml"
	sentinela  = "SENTINELA-7a1d"
)

// TestMain isola os testes da configuração real do gh (o token do gh nunca
// é lido daqui).
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "gh-openapi-test-")
	if err != nil {
		panic(err)
	}
	os.Setenv("GH_CONFIG_DIR", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// pedido é uma requisição que o servidor de teste recebeu.
type pedido struct {
	Method, URL string
	Header      http.Header
	Body        string
}

// api é o servidor HTTP de teste: grava cada requisição e responde com
// status e corpo configuráveis por caminho (padrão 200 e o eco da URL).
type api struct {
	*httptest.Server
	mu     sync.Mutex
	got    []pedido
	status map[string]int
	redir  string
}

func novaAPI(t *testing.T) *api {
	t.Helper()
	a := &api{status: map[string]int{}}
	a.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		a.mu.Lock()
		a.got = append(a.got, pedido{r.Method, r.URL.RequestURI(), r.Header.Clone(), string(b)})
		code, redir := a.status[r.URL.Path], a.redir
		a.mu.Unlock()
		if redir != "" {
			http.Redirect(w, r, redir, http.StatusFound)
			return
		}
		if code == 0 {
			code = 200
		}
		w.WriteHeader(code)
		if code != http.StatusNoContent {
			json.NewEncoder(w).Encode(map[string]string{"uri": r.URL.RequestURI(), "body": string(b)})
		}
	}))
	t.Cleanup(a.Close)
	return a
}

func (a *api) pedidos() []pedido {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]pedido(nil), a.got...)
}

func load(t *testing.T, path string) *openapi3.T {
	t.Helper()
	doc, err := spec.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// conectar sobe o servidor da spec com base e auth e devolve um cliente MCP
// do SDK ligado a ele por transporte em memória.
func conectar(t *testing.T, path, base string, auth func() (*credential.Credential, error), aliases []byte) (*mcp.ClientSession, *catalog.Catalog) {
	t.Helper()
	doc := load(t, path)
	c, _ := catalog.Build(doc, aliases)
	srv := New(Options{API: "teste", Doc: doc, Base: base, Catalog: c, Auth: auth})
	st, ct := mcp.NewInMemoryTransports()
	ctx := context.Background()
	ss, err := srv.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "teste", Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close(); ss.Wait() })
	return cs, c
}

func tools(t *testing.T, cs *mcp.ClientSession) map[string]*mcp.Tool {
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

// chamar chama a tool e devolve o texto e se é erro.
func chamar(t *testing.T, cs *mcp.ClientSession, name string, args any) (string, bool) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: erro de protocolo: %v", name, err)
	}
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String(), res.IsError
}

func schemaOf(t *testing.T, tool *mcp.Tool) map[string]any {
	t.Helper()
	b, err := json.Marshal(tool.InputSchema)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func props(t *testing.T, tool *mcp.Tool) map[string]any {
	t.Helper()
	p, _ := schemaOf(t, tool)["properties"].(map[string]any)
	return p
}

// T03: a API de baixo nível do SDK entrega os argumentos crus ao handler,
// sem validar contra o schema, e as anotações saem explícitas.
func TestSDKBaixoNivel(t *testing.T) {
	a := novaAPI(t)
	cs, _ := conectar(t, mcpFixture, a.URL, nil, nil)
	// additionalProperties: false no schema, mas quem recusa é o handler.
	text, isErr := chamar(t, cs, "items_list", map[string]any{"desconhecido": 1})
	if !isErr || !strings.Contains(text, "parâmetro desconhecido: desconhecido") {
		t.Errorf("o SDK validou ou o handler não recusou: %q", text)
	}
	ts := tools(t, cs)
	b, _ := json.Marshal(ts["items_create"].Annotations)
	if !strings.Contains(string(b), `"readOnlyHint":false`) || !strings.Contains(string(b), `"destructiveHint":false`) {
		t.Errorf("anotações de POST não explícitas: %s", b)
	}
}
