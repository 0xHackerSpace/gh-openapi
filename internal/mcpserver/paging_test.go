package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/0xHackerSpace/gh-openapi/internal/catalog"
	"github.com/0xHackerSpace/gh-openapi/internal/invoke"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const pagFixture = "../../testdata/paginacao.yaml"

// paginas é um servidor de páginas no molde do Mealie: 5 receitas, perPage
// padrão 2, next relativo sem /api. hook, se não nil, responde no lugar
// da página n (1, 2...) quando devolve true.
type paginas struct {
	*httptest.Server
	mu   sync.Mutex
	uris []string
	hook func(w http.ResponseWriter, r *http.Request, page int) bool
}

func novasPaginas(t *testing.T) *paginas {
	t.Helper()
	p := &paginas{}
	p.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		p.uris = append(p.uris, r.URL.RequestURI())
		hook := p.hook
		p.mu.Unlock()
		q := r.URL.Query()
		page, _ := strconv.Atoi(q.Get("page"))
		if page == 0 {
			page = 1
		}
		if hook != nil && hook(w, r, page) {
			return
		}
		if r.URL.Path != "/api/recipes" {
			io.WriteString(w, `{"items":["x"]}`)
			return
		}
		per, _ := strconv.Atoi(q.Get("perPage"))
		if per == 0 {
			per = 2
		}
		var items []string
		for i := (page-1)*per + 1; i <= 5 && i <= page*per; i++ {
			items = append(items, fmt.Sprintf(`{"slug":"r%d"}`, i))
		}
		next := "null"
		if page*per < 5 {
			next = fmt.Sprintf(`"/recipes?page=%d&perPage=%d`, page+1, per)
			if s := q.Get("search"); s != "" {
				next += "&search=" + s
			}
			next += `"`
		}
		fmt.Fprintf(w, `{"total":5,"items":[%s],"next":%s}`, strings.Join(items, ","), next)
	}))
	t.Cleanup(p.Close)
	return p
}

func (p *paginas) set(hook func(w http.ResponseWriter, r *http.Request, page int) bool) {
	p.mu.Lock()
	p.hook = hook
	p.mu.Unlock()
}

func (p *paginas) pedidos() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.uris...)
}

// T07: entrada booleana só na tool paginável, nome sem colisão, descrição
// e Instructions com os tetos (SPEC-005-02, 03, 06, 07, 18, 29).
func TestToolPaginavelSchema(t *testing.T) {
	p := novasPaginas(t)
	cs, _ := conectar(t, pagFixture, p.URL, nil, nil)
	ts := tools(t, cs)
	pr := props(t, ts["api_recipes_list"])
	pag, _ := pr["paginate"].(map[string]any)
	desc, _ := pag["description"].(string)
	if pag["type"] != "boolean" || !strings.Contains(desc, "20 páginas, 1.000 itens e 256 KiB") {
		t.Errorf("entrada paginate: %v", pag)
	}
	if !strings.Contains(ts["api_recipes_list"].Description, "Paginável: com paginate=true") {
		t.Errorf("descrição: %q", ts["api_recipes_list"].Description)
	}
	for _, name := range []string{"simples_list", "api_recipes_create"} {
		if _, ok := props(t, ts[name])["paginate"]; ok || strings.Contains(ts[name].Description, "Paginável") {
			t.Errorf("%s: entrada ou linha de paginação", name)
		}
	}
	col := props(t, ts["colisao_list"])
	if p, _ := col["paginate"].(map[string]any); !strings.Contains(fmt.Sprint(p["description"]), "Parâmetro query") {
		t.Errorf("o parâmetro paginate perdeu o nome: %v", col["paginate"])
	}
	if p, _ := col["openapi_paginate"].(map[string]any); p["type"] != "boolean" || !strings.Contains(ts["colisao_list"].Description, "openapi_paginate=true") {
		t.Errorf("entrada alternativa: %v", col)
	}
	ins := cs.InitializeResult().Instructions
	for _, w := range []string{"256 KiB", "30 s", "10 MiB", "Paginável"} {
		if !strings.Contains(ins, w) {
			t.Errorf("Instructions sem %q: %q", w, ins)
		}
	}
	// Duas montagens dão o mesmo schema.
	cs2, _ := conectar(t, pagFixture, p.URL, nil, nil)
	a, _ := json.Marshal(schemaOf(t, ts["colisao_list"]))
	b, _ := json.Marshal(schemaOf(t, tools(t, cs2)["colisao_list"]))
	if string(a) != string(b) {
		t.Error("schema muda entre montagens")
	}
}

// T07: resultado paginado, sem paginar, recusa e erro no meio (SPEC-005-03,
// 06, 23, 26, 27).
func TestToolPaginacao(t *testing.T) {
	p := novasPaginas(t)
	cs, _ := conectar(t, pagFixture, p.URL, nil, nil)
	text, isErr := chamar(t, cs, "api_recipes_list", map[string]any{"paginate": true})
	lines := strings.Split(text, "\n")
	if isErr || lines[0] != "páginas: 3; itens: 5; parou: fim (a API não indicou próxima página)" ||
		lines[1] != `[{"slug":"r1"},{"slug":"r2"},{"slug":"r3"},{"slug":"r4"},{"slug":"r5"}]` {
		t.Fatalf("%v %q", isErr, text)
	}
	if got := p.pedidos(); len(got) != 3 || got[1] != "/api/recipes?page=2&perPage=2" {
		t.Errorf("pedidos %v", got)
	}
	for _, args := range []map[string]any{{}, {"paginate": false}, {"paginate": nil}} {
		n := len(p.pedidos())
		if text, isErr := chamar(t, cs, "api_recipes_list", args); isErr || !strings.HasPrefix(text, "HTTP 200 OK\n{") || len(p.pedidos()) != n+1 {
			t.Errorf("%v: %q", args, text)
		}
	}
	n := len(p.pedidos())
	for tool, args := range map[string]map[string]any{
		"simples_list":     {"paginate": true},
		"api_recipes_list": {"paginate": "sim"},
	} {
		text, isErr := chamar(t, cs, tool, args)
		if !isErr || !strings.Contains(text, "nada foi enviado") {
			t.Errorf("%s %v: %q", tool, args, text)
		}
	}
	if text, _ := chamar(t, cs, "simples_list", map[string]any{"paginate": true}); !strings.Contains(text, "não é paginável") {
		t.Errorf("%q", text)
	}
	if len(p.pedidos()) != n {
		t.Error("recusa enviou")
	}
	// Erro no meio: itens já obtidos, a página e o motivo; o servidor segue.
	p.set(func(w http.ResponseWriter, r *http.Request, page int) bool {
		if page == 2 {
			http.Error(w, "quebrou", 500)
			return true
		}
		return false
	})
	text, isErr = chamar(t, cs, "api_recipes_list", map[string]any{"paginate": true})
	if !isErr || !strings.Contains(text, `[{"slug":"r1"},{"slug":"r2"}]`) || !strings.Contains(text, "falhou: página 2 ("+p.URL+"/api/recipes?page=2&perPage=2): HTTP 500") {
		t.Errorf("erro no meio: %q", text)
	}
	// Falha na primeira página: igual a sem paginar.
	p.set(func(w http.ResponseWriter, r *http.Request, page int) bool {
		http.Error(w, "nada", 404)
		return true
	})
	a, errA := chamar(t, cs, "api_recipes_list", map[string]any{"paginate": true})
	b, errB := chamar(t, cs, "api_recipes_list", nil)
	if a != b || !errA || !errB || !strings.HasPrefix(a, "HTTP 404") {
		t.Errorf("primeira página: %q x %q", a, b)
	}
	p.set(nil)
	if _, isErr := chamar(t, cs, "api_recipes_list", map[string]any{"paginate": true}); isErr {
		t.Error("chamada seguinte não atendida")
	}
}

// T07: teto de 256 KiB do resultado: corte com continuação paginando, erro
// sem paginar; teto de 10 MiB e prazo pela tool (SPEC-005-28 a 31).
func TestToolTetos(t *testing.T) {
	p := novasPaginas(t)
	cs, _ := conectar(t, pagFixture, p.URL, nil, nil)
	grande := `"` + strings.Repeat("a", 100<<10) + `"`
	p.set(func(w http.ResponseWriter, r *http.Request, page int) bool {
		fmt.Fprintf(w, `{"items":[%s,%s,%s],"next":"/recipes?page=%d"}`, grande, grande, grande, page+1)
		return true
	})
	text, isErr := chamar(t, cs, "api_recipes_list", map[string]any{"paginate": true})
	lines := strings.Split(text, "\n")
	var list []string
	if isErr || len(lines) < 3 || json.Unmarshal([]byte(lines[2]), &list) != nil || len(list) != 2 ||
		!strings.Contains(lines[0], "teto de 256 KiB da lista") || !strings.Contains(lines[1], "para continuar: "+p.URL+"/api/recipes; descarte os primeiros 2 itens") {
		t.Errorf("corte: %v %d %.300q", isErr, len(list), text)
	}
	if len(lines[2]) > 256<<10 {
		t.Error("lista acima do teto")
	}
	// Sem paginar, corpo acima de 256 KiB: erro com status e tamanho.
	text, isErr = chamar(t, cs, "api_recipes_list", nil)
	if !isErr || !strings.HasPrefix(text, "HTTP 200 OK\na requisição foi enviada; o corpo tem ") || !strings.Contains(text, "256 KiB") || len(text) > 1000 {
		t.Errorf("sem paginar: %.300q", text)
	}
	// Acima do teto por resposta.
	old := invoke.MaxBody
	invoke.MaxBody = 1000
	text, isErr = chamar(t, cs, "api_recipes_list", map[string]any{"paginate": true})
	invoke.MaxBody = old
	if !isErr || !strings.Contains(text, "teto por resposta") {
		t.Errorf("MaxBody: %.300q", text)
	}
	p.set(nil)
	if _, isErr := chamar(t, cs, "api_recipes_list", nil); isErr {
		t.Error("chamada seguinte não atendida")
	}
	// Prazo.
	oldT := invoke.Timeout
	invoke.Timeout = 200 * time.Millisecond
	t.Cleanup(func() { invoke.Timeout = oldT })
	p.set(func(w http.ResponseWriter, r *http.Request, page int) bool { <-r.Context().Done(); return true })
	if text, isErr := chamar(t, cs, "api_recipes_list", nil); !isErr || !strings.Contains(text, "não respondeu em 200ms") {
		t.Errorf("prazo: %q", text)
	}
}

// segura faz o servidor segurar a página 2 (ou todas, com todas) até a
// conexão fechar e avisar em chegou e fechou.
func segura(p *paginas, todas bool) (chegou, fechou chan struct{}) {
	chegou, fechou = make(chan struct{}, 10), make(chan struct{}, 10)
	p.set(func(w http.ResponseWriter, r *http.Request, page int) bool {
		if !todas && page != 2 || r.URL.Query().Get("search") == "rapida" {
			return false
		}
		chegou <- struct{}{}
		<-r.Context().Done()
		fechou <- struct{}{}
		return true
	})
	return chegou, fechou
}

func espera(t *testing.T, c chan struct{}, what string) {
	t.Helper()
	select {
	case <-c:
	case <-time.After(time.Second):
		t.Fatalf("%s: passou de 1 s", what)
	}
}

// T07: cancelar a chamada interrompe a requisição e não pede página
// seguinte (SPEC-005-32).
func TestToolCancelamento(t *testing.T) {
	p := novasPaginas(t)
	cs, _ := conectar(t, pagFixture, p.URL, nil, nil)
	chegou, fechou := segura(p, false)
	ctx, cancel := context.WithCancel(context.Background())
	errc := make(chan error, 1)
	go func() {
		_, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "api_recipes_list", Arguments: map[string]any{"paginate": true}})
		errc <- err
	}()
	espera(t, chegou, "página 2")
	cancel()
	espera(t, fechou, "conexão da página 2 depois do cancelamento")
	<-errc
	time.Sleep(100 * time.Millisecond)
	if got := p.pedidos(); len(got) != 2 {
		t.Errorf("pedidos depois do cancelamento: %v", got)
	}
	p.set(nil)
	if _, isErr := chamar(t, cs, "api_recipes_list", nil); isErr {
		t.Error("chamada seguinte não atendida")
	}
}

// cru guarda a conexão do transporte do cliente, para fechá-la sem o Close
// gracioso da sessão (que espera as chamadas em andamento).
type cru struct {
	mcp.Transport
	conn mcp.Connection
}

func (c *cru) Connect(ctx context.Context) (mcp.Connection, error) {
	conn, err := c.Transport.Connect(ctx)
	c.conn = conn
	return conn, err
}

// T07: o cliente cai (a conexão fecha) com chamada em andamento: a
// requisição é interrompida (SPEC-005-33).
func TestToolConexaoFechada(t *testing.T) {
	p := novasPaginas(t)
	doc := load(t, pagFixture)
	c, _ := catalog.Build(doc, nil)
	st, ct := mcp.NewInMemoryTransports()
	ss, err := New(Options{API: "teste", Doc: doc, Base: p.URL, Catalog: c}).Connect(context.Background(), st, nil)
	if err != nil {
		t.Fatal(err)
	}
	raw := &cru{Transport: ct}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "teste", Version: "1"}, nil).Connect(context.Background(), raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	chegou, fechou := segura(p, true)
	go cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "api_recipes_list", Arguments: map[string]any{}})
	espera(t, chegou, "requisição")
	raw.conn.Close()
	espera(t, fechou, "conexão HTTP depois de a conexão MCP cair")
	done := make(chan struct{})
	go func() { ss.Wait(); close(done) }()
	espera(t, done, "fim da sessão do servidor")
}

// T07: cancelar uma chamada não afeta outra simultânea (SPEC-005-34).
func TestToolCancelamentoConcorrente(t *testing.T) {
	p := novasPaginas(t)
	cs, _ := conectar(t, pagFixture, p.URL, nil, nil)
	chegou, fechou := segura(p, true)
	ctx, cancel := context.WithCancel(context.Background())
	lenta := make(chan error, 1)
	go func() {
		_, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "api_recipes_list", Arguments: map[string]any{"paginate": true}})
		lenta <- err
	}()
	espera(t, chegou, "chamada lenta")
	var wg sync.WaitGroup
	var text string
	var isErr bool
	wg.Add(1)
	go func() {
		defer wg.Done()
		text, isErr = chamar(t, cs, "api_recipes_list", map[string]any{"paginate": true, "search": "rapida"})
	}()
	cancel()
	espera(t, fechou, "chamada cancelada")
	wg.Wait()
	<-lenta
	if isErr || !strings.HasPrefix(text, "páginas: 3; itens: 5") {
		t.Errorf("a outra chamada: %v %q", isErr, text)
	}
	p.set(nil)
	if _, isErr := chamar(t, cs, "api_recipes_list", nil); isErr {
		t.Error("chamada seguinte não atendida")
	}
}
