package invoke

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
)

const pagFixture = "../../testdata/paginacao.yaml"

// paginador é um servidor de páginas: responde cada requisição com a
// função dada e grava as URIs pedidas.
type paginador struct {
	*httptest.Server
	mu   sync.Mutex
	uris []string
	auth []string
}

func novoPaginador(t *testing.T, tls bool, h func(w http.ResponseWriter, r *http.Request, n int)) *paginador {
	t.Helper()
	p := &paginador{}
	f := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		p.uris = append(p.uris, r.URL.RequestURI())
		p.auth = append(p.auth, r.Header.Get("Authorization"))
		n := len(p.uris)
		p.mu.Unlock()
		h(w, r, n)
	})
	if tls {
		p.Server = httptest.NewTLSServer(f)
	} else {
		p.Server = httptest.NewServer(f)
	}
	t.Cleanup(p.Close)
	return p
}

func (p *paginador) pedidos() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.uris...)
}

// mealie responde uma página no molde do Mealie.
func mealie(w http.ResponseWriter, items string, next any) {
	b, _ := json.Marshal(next)
	fmt.Fprintf(w, `{"page":1,"total":99,"items":%s,"next":%s}`, items, b)
}

func paginar(t *testing.T, ctx context.Context, id, base string, in Input, lim Limits) *Pages {
	t.Helper()
	doc := loadFile(t, pagFixture)
	o := mustFind(t, doc, id)
	req, _, err := Prepare(doc, o, base, in)
	if err != nil {
		t.Fatal(err)
	}
	pg, ok := spec.Pageable(o)
	if !ok {
		t.Fatalf("%s não é paginável", id)
	}
	return Paginate(ctx, req, nil, pg, lim)
}

var semTeto = Limits{Pages: 100, Items: 10000}

// T04: next absoluto, relativo com "/" (completado, D1) e só query;
// ordem, inteiro grande e envelope fora (SPEC-005-10, 11, 21).
func TestPaginasSegue(t *testing.T) {
	var srv *paginador
	srv = novoPaginador(t, false, func(w http.ResponseWriter, r *http.Request, n int) {
		switch n {
		case 1:
			mealie(w, `[{"slug":"a","n":9007199254740993},{"slug":"b"}]`, "/recipes?page=2&perPage=2&search=x")
		case 2:
			mealie(w, `[ {"slug" : "c"} ]`, srv.URL+"/api/recipes?page=3&perPage=2&search=x")
		case 3:
			mealie(w, `[{"slug":"d"}]`, "?page=4&perPage=2&search=x")
		default:
			mealie(w, `[{"slug":"e"}]`, nil)
		}
	})
	p := paginar(t, context.Background(), "listRecipes", srv.URL, Input{Params: map[string][]string{"perPage": {"2"}, "search": {"x"}}}, semTeto)
	if !p.OK() || p.Count != 4 || p.Stop != "end (the API did not indicate a next page)" {
		t.Fatalf("%+v", p)
	}
	want := []string{
		"/api/recipes?perPage=2&search=x",
		"/api/recipes?page=2&perPage=2&search=x",
		"/api/recipes?page=3&perPage=2&search=x",
		"/api/recipes?page=4&perPage=2&search=x",
	}
	if got := srv.pedidos(); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("pedidos %v", got)
	}
	if got := string(p.List()); got != `[{"slug":"a","n":9007199254740993},{"slug":"b"},{"slug":"c"},{"slug":"d"},{"slug":"e"}]` {
		t.Errorf("lista %s", got)
	}
	if s := strings.Join(p.Summary(), "\n"); s != "pages: 4; items: 5; stopped: end (the API did not indicate a next page)" || p.Failure() != "" {
		t.Errorf("resumo %q %q", s, p.Failure())
	}
}

// D1: a completação só vale para link relativo com "/" que é o fim do
// caminho pedido; nunca muda a origem.
func TestFollowCompletacao(t *testing.T) {
	base, _ := url.Parse("http://h:8/api/recipes?perPage=1")
	for _, c := range []struct{ raw, want string }{
		{"/recipes?page=2", "http://h:8/api/recipes?page=2"},
		{"/api/recipes?page=2", "http://h:8/api/recipes?page=2"},
		{"/outra?page=2", "http://h:8/outra?page=2"},
		{"/cipes?page=2", "http://h:8/cipes?page=2"}, // não é segmento inteiro
		{"?page=2", "http://h:8/api/recipes?page=2"},
		{"recipes?page=2", "http://h:8/api/recipes?page=2"},
		{"//outro/recipes?page=2", "http://outro/recipes?page=2"},
		{"http://h:8/recipes?page=2", "http://h:8/recipes?page=2"}, // absoluto não muda
		{"/recipes?page=2#x", "http://h:8/api/recipes?page=2"},
	} {
		u, err := follow(base, "/api/recipes", c.raw)
		if err != nil || u.String() != c.want {
			t.Errorf("%s: %v %v", c.raw, u, err)
		}
	}
	for _, raw := range []string{"file:///etc/passwd", "https://u:p@h:8/api/recipes", "javascript:x", "ftp://h/x"} {
		if _, err := follow(base, "/api/recipes", raw); err == nil || strings.Contains(err.Error(), "u:p") {
			t.Errorf("%s: %v", raw, err)
		}
	}
}

// T04: fim por next nulo, ausente, vazio e página vazia; Link sem next.
func TestPaginasFim(t *testing.T) {
	for name, c := range map[string]struct {
		page string
		stop string
	}{
		"nulo":    {`{"items":[1],"next":null}`, "end (the API did not indicate a next page)"},
		"ausente": {`{"items":[1]}`, "end (the API did not indicate a next page)"},
		"vazio":   {`{"items":[1],"next":""}`, "end (the API did not indicate a next page)"},
		"sem":     {`{"items":[],"next":"/api/recipes?page=9"}`, "end (page without items)"},
	} {
		srv := novoPaginador(t, false, func(w http.ResponseWriter, r *http.Request, n int) { io.WriteString(w, c.page) })
		p := paginar(t, context.Background(), "listRecipes", srv.URL, Input{}, semTeto)
		if !p.OK() || p.Stop != c.stop || len(srv.pedidos()) != 1 {
			t.Errorf("%s: %+v %v", name, p, srv.pedidos())
		}
	}
	srv := novoPaginador(t, false, func(w http.ResponseWriter, r *http.Request, n int) {
		w.Header().Add("Link", `<`+"/lista?page=9"+`>; rel="last"`)
		io.WriteString(w, `[1,2]`)
	})
	p := paginar(t, context.Background(), "listLista", srv.URL, Input{}, semTeto)
	if !p.OK() || p.Stop != "end (the API did not indicate a next page)" || string(p.List()) != "[1,2]" {
		t.Errorf("Link sem next: %+v", p)
	}
	srv = novoPaginador(t, false, func(w http.ResponseWriter, r *http.Request, n int) { io.WriteString(w, `{"items":{}}`) })
	if p := paginar(t, context.Background(), "listRecipes", srv.URL, Input{}, semTeto); p.OK() || p.FailedFirst() || !strings.Contains(p.Failure(), "format of the spec") {
		t.Errorf("items não lista: %+v", p)
	}
	srv = novoPaginador(t, false, func(w http.ResponseWriter, r *http.Request, n int) { io.WriteString(w, `<html>`) })
	if p := paginar(t, context.Background(), "listRecipes", srv.URL, Input{}, semTeto); p.OK() || !strings.Contains(p.Failure(), "is not a JSON object") {
		t.Errorf("HTML: %+v", p)
	}
	srv = novoPaginador(t, false, func(w http.ResponseWriter, r *http.Request, n int) { io.WriteString(w, `{"items":[1],"next":5}`) })
	if p := paginar(t, context.Background(), "listRecipes", srv.URL, Input{}, semTeto); p.OK() || !strings.Contains(p.Failure(), "next is not text") {
		t.Errorf("next número: %+v", p)
	}
}

// T04: Link com vários headers, vários valores e rel múltiplo.
func TestPaginasLink(t *testing.T) {
	srv := novoPaginador(t, false, func(w http.ResponseWriter, r *http.Request, n int) {
		switch n {
		case 1:
			w.Header().Add("Link", `<https://x.example/a,b>; rel="prev"; title="a, b; c"`)
			w.Header().Add("Link", `</lista?page=2>; rel="next last", </lista?page=1>; rel=first`)
		case 2:
			w.Header().Add("Link", `<?page=3>;REL=NEXT`)
		}
		fmt.Fprintf(w, `[%d]`, n)
	})
	p := paginar(t, context.Background(), "listLista", srv.URL, Input{}, semTeto)
	if !p.OK() || p.Count != 3 || string(p.List()) != "[1,2,3]" {
		t.Fatalf("%+v %v", p, srv.pedidos())
	}
	if got := srv.pedidos(); got[1] != "/lista?page=2" || got[2] != "/lista?page=3" {
		t.Errorf("%v", got)
	}
	for v, want := range map[string]string{
		`<a>; rel=next`:                       "a",
		`<a>; rel="last", <b>; rel="next"`:    "b",
		`<a>; title="rel=next"; rel=prev`:     "",
		`garbage, <c>; rel=next`:              "c",
		`<sem-fim; rel=next`:                  "",
		`<d>; rel="next`:                      "d",
		``:                                    "",
		`<e>;rel="prefetch next"`:             "e",
		`<f>; rel=nextpage`:                   "",
		`<g>; rel="x"; foo="a,<h>; rel=next"`: "",
	} {
		if got := nextLink([]string{v}); got != want {
			t.Errorf("%q: %q, esperava %q", v, got, want)
		}
	}
}

func FuzzNextLink(f *testing.F) {
	for _, s := range []string{`<a>; rel=next`, `<a,b>; rel="x, y"; t="\"", <c>`, `<<>>;;,,"`, `"`} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) { nextLink([]string{s, s}) })
}

// T04: página repetida é erro, sem nova requisição (SPEC-005-13).
func TestPaginasRepetida(t *testing.T) {
	srv := novoPaginador(t, false, func(w http.ResponseWriter, r *http.Request, n int) {
		if n == 1 {
			mealie(w, `[1]`, "/recipes?page=2")
			return
		}
		mealie(w, `[2]`, "/api/recipes")
	})
	p := paginar(t, context.Background(), "listRecipes", srv.URL, Input{}, semTeto)
	if p.OK() || p.Count != 2 || len(srv.pedidos()) != 2 || !strings.Contains(p.Failure(), "indicated page "+srv.URL+"/api/recipes") {
		t.Errorf("%+v %v %q", p, srv.pedidos(), p.Failure())
	}
}

// T04: next fora da origem é recusado antes de pedir, com só a origem no
// texto (SPEC-005-15, 16).
func TestPaginasForaDaOrigem(t *testing.T) {
	outro := novoPaginador(t, false, func(w http.ResponseWriter, r *http.Request, n int) { mealie(w, `[9]`, nil) })
	Transport = &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	t.Cleanup(func() { Transport = nil })
	var next string
	srv := novoPaginador(t, true, func(w http.ResponseWriter, r *http.Request, n int) { mealie(w, `[1]`, next) })
	su, _ := url.Parse(srv.URL)
	for _, c := range []struct{ next, want string }{
		{outro.URL + "/api/recipes?page=2&k=segredo", "outside the origin"},               // outra porta
		{"http://" + su.Host + "/api/recipes?page=2&k=segredo", "outside the origin"},     // https para http
		{"https://user:s3nha@" + su.Host + "/api/recipes?page=2", "username or password"}, // credencial na URL
		{"file:///etc/passwd", "scheme \"file\""},
	} {
		next = c.next
		p := paginar(t, context.Background(), "listRecipes", srv.URL, Input{}, semTeto)
		f := p.Failure()
		if p.OK() || p.Count != 1 || !strings.Contains(f, c.want) || strings.Contains(f, "segredo") || strings.Contains(f, "s3nha") || strings.Contains(f, "/api/recipes?page=2") {
			t.Errorf("%s: %q", c.next, f)
		}
		if strings.Contains(c.want, "origem") && !strings.Contains(f, "nothing was requested there") {
			t.Errorf("%s: %q", c.next, f)
		}
	}
	if n := len(outro.pedidos()); n != 0 {
		t.Errorf("o outro servidor recebeu %d requisições", n)
	}
	if n := len(srv.pedidos()); n != 4 {
		t.Errorf("a origem recebeu %d requisições, esperava 4", n)
	}
}

// infinito responde páginas sem fim.
func infinito(w http.ResponseWriter, r *http.Request, n int) {
	mealie(w, fmt.Sprintf(`[%d,%d]`, 2*n-1, 2*n), fmt.Sprintf("/recipes?page=%d", n+1))
}

// T04: teto de páginas e de itens; nenhuma busca pede mais que o teto
// (SPEC-005-19, 20).
func TestPaginasTetos(t *testing.T) {
	for _, pages := range []int{1, 3, 100} {
		srv := novoPaginador(t, false, infinito)
		p := paginar(t, context.Background(), "listRecipes", srv.URL, Input{}, Limits{Pages: pages, Items: 10000})
		if !p.OK() || len(srv.pedidos()) != pages || p.Count != pages || len(p.Items) != 2*pages || p.Stop != fmt.Sprintf("limit of %d pages", pages) {
			t.Errorf("teto %d: %d requisições, %+v", pages, len(srv.pedidos()), p.Stop)
		}
		if want := fmt.Sprintf("%s/api/recipes?page=%d", srv.URL, pages+1); p.Next != want || p.Skip != 0 {
			t.Errorf("teto %d: continuar %q %d", pages, p.Next, p.Skip)
		}
	}
	// Itens no fim da página: continua na próxima.
	srv := novoPaginador(t, false, infinito)
	p := paginar(t, context.Background(), "listRecipes", srv.URL, Input{}, Limits{Pages: 100, Items: 4})
	if !p.OK() || len(srv.pedidos()) != 2 || string(p.List()) != "[1,2,3,4]" || p.Next != srv.URL+"/api/recipes?page=3" || p.Skip != 0 || p.Stop != "limit of 4 items" {
		t.Errorf("itens no fim: %+v %v", p, srv.pedidos())
	}
	sum := strings.Join(p.Summary(), "\n")
	if !strings.Contains(sum, "to continue: "+srv.URL+"/api/recipes?page=3 (query: page=3)") {
		t.Errorf("resumo %q", sum)
	}
	// Itens no meio da página: continua nela, descartando os que vieram.
	srv = novoPaginador(t, false, infinito)
	p = paginar(t, context.Background(), "listRecipes", srv.URL, Input{}, Limits{Pages: 100, Items: 3})
	if !p.OK() || len(srv.pedidos()) != 2 || string(p.List()) != "[1,2,3]" || p.Next != srv.URL+"/api/recipes?page=2" || p.Skip != 1 {
		t.Errorf("itens no meio: %+v", p)
	}
	if sum := strings.Join(p.Summary(), "\n"); !strings.Contains(sum, "discard the first item of that page") {
		t.Errorf("resumo %q", sum)
	}
}

// T04: teto de bytes corta no último item que cabe; primeiro item grande
// é erro (SPEC-005-29).
func TestPaginasTetoDeBytes(t *testing.T) {
	srv := novoPaginador(t, false, func(w http.ResponseWriter, r *http.Request, n int) {
		mealie(w, `["aaaa","bbbb","cccc"]`, fmt.Sprintf("/recipes?page=%d", n+1))
	})
	// cada item tem 6 bytes; "[" + 6 + "," + 6 + "]" = 15
	p := paginar(t, context.Background(), "listRecipes", srv.URL, Input{}, Limits{Pages: 100, Items: 100, Bytes: 16})
	if !p.OK() || string(p.List()) != `["aaaa","bbbb"]` || p.Skip != 2 || p.Next != srv.URL+"/api/recipes" || !strings.Contains(p.Stop, "16 bytes for the list") {
		t.Errorf("%+v %s", p, p.List())
	}
	if len(p.List()) > 16 {
		t.Error("lista acima do teto")
	}
	p = paginar(t, context.Background(), "listRecipes", srv.URL, Input{}, Limits{Pages: 100, Items: 100, Bytes: 7})
	if p.OK() || p.FailedFirst() || !strings.Contains(p.Failure(), "the first item is 6 bytes, above the list limit of 7 bytes") {
		t.Errorf("%+v %q", p, p.Failure())
	}
}

// T04: falha na página 2 para a busca, sem pedir a 3 (SPEC-005-24); a da
// página 1 é FailedFirst (SPEC-005-27).
func TestPaginasErroNoMeio(t *testing.T) {
	tetos(t, 300*time.Millisecond, 200)
	outro := novoPaginador(t, false, func(w http.ResponseWriter, r *http.Request, n int) { mealie(w, `[9]`, nil) })
	for name, falha := range map[string]func(w http.ResponseWriter, r *http.Request){
		"500": func(w http.ResponseWriter, r *http.Request) { http.Error(w, "quebrou", 500) },
		"rede": func(w http.ResponseWriter, r *http.Request) {
			c, _, _ := w.(http.Hijacker).Hijack()
			c.Close()
		},
		"prazo": func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() },
		"tamanho": func(w http.ResponseWriter, r *http.Request) {
			mealie(w, `["`+strings.Repeat("a", 300)+`"]`, "/recipes?page=3")
		},
		"redirect": func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, outro.URL+"/x", 302) },
	} {
		srv := novoPaginador(t, false, func(w http.ResponseWriter, r *http.Request, n int) {
			// n >= 2: o net/http repete uma vez o GET cuja conexão
			// reusada caiu antes da resposta; a repetição também falha.
			if n >= 2 {
				falha(w, r)
				return
			}
			mealie(w, `[1]`, fmt.Sprintf("/recipes?page=%d", n+1))
		})
		doc := loadFile(t, pagFixture)
		a := cred(doc, t, "bearer", srv.URL)
		p := paginar(t, context.Background(), "listRecipes", srv.URL, Input{Auth: a}, semTeto)
		f := p.Failure()
		if p.OK() || p.FailedFirst() || p.Count != 1 || strings.Contains(fmt.Sprint(srv.pedidos()), "page=3") || string(p.List()) != "[1]" || !strings.Contains(f, "failed: page 2 ("+srv.URL+"/api/recipes?page=2)") || strings.Contains(f, valor) {
			t.Errorf("%s: %+v %q %v", name, p, f, srv.pedidos())
		}
		if strings.Join(p.Summary(), "") == "" || !strings.Contains(p.Summary()[0], "stopped: error") {
			t.Errorf("%s: %v", name, p.Summary())
		}
	}
	if len(outro.pedidos()) != 0 {
		t.Error("redirect seguido para outra origem")
	}
	// Na página 1: FailedFirst.
	srv := novoPaginador(t, false, func(w http.ResponseWriter, r *http.Request, n int) { http.Error(w, "nada", 404) })
	if p := paginar(t, context.Background(), "listRecipes", srv.URL, Input{}, semTeto); !p.FailedFirst() || p.Failed.Code != 404 {
		t.Errorf("404 na primeira: %+v", p)
	}
}

// fechaCancela cancela o contexto quando a resposta é fechada (depois de
// lida): a busca não pode pedir a página seguinte.
type fechaCancela struct {
	io.ReadCloser
	cancel func()
}

func (f fechaCancela) Close() error { f.cancel(); return f.ReadCloser.Close() }

// T04: contexto cancelado entre páginas: nenhuma página seguinte.
func TestPaginasCanceladaEntrePaginas(t *testing.T) {
	srv := novoPaginador(t, false, infinito)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		resp, err := http.DefaultTransport.RoundTrip(r)
		if err == nil {
			resp.Body = fechaCancela{resp.Body, cancel}
		}
		return resp, err
	})
	t.Cleanup(func() { Transport = nil })
	p := paginar(t, ctx, "listRecipes", srv.URL, Input{}, semTeto)
	if p.OK() || p.Count != 1 || len(srv.pedidos()) != 1 || !strings.Contains(p.Failure(), "canceled") {
		t.Errorf("%+v %v", p, srv.pedidos())
	}
}

// T04/T09: o valor da credencial ecoado pela API sai mascarado no resumo e
// na falha (SPEC-005-17); a credencial vai em toda página da origem.
func TestPaginasMascaraCredencial(t *testing.T) {
	srv := novoPaginador(t, false, func(w http.ResponseWriter, r *http.Request, n int) {
		if n == 1 {
			mealie(w, `[1]`, "/recipes?page=2&tok="+valor)
			return
		}
		http.Error(w, "token "+valor+" recusado", 500)
	})
	doc := loadFile(t, pagFixture)
	p := paginar(t, context.Background(), "listRecipes", srv.URL, Input{Auth: cred(doc, t, "bearer", srv.URL)}, semTeto)
	all := strings.Join(append(p.Summary(), p.Failure()), "\n")
	if strings.Contains(all, valor) || !strings.Contains(all, "***") {
		t.Errorf("%q", all)
	}
	for i, a := range srv.auth {
		if a != "Bearer "+valor {
			t.Errorf("página %d sem a credencial: %q", i+1, a)
		}
	}
}

// Retrabalho: o mesmo corpo em toda página; máscara antes do corte do
// corpo de erro; teto antes de conferir o link; contagem quando o corte
// por bytes cai no primeiro item de uma página.
func TestPaginasRetrabalho(t *testing.T) {
	var corpos []string
	var mu sync.Mutex
	srv := novoPaginador(t, false, func(w http.ResponseWriter, r *http.Request, n int) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		corpos = append(corpos, string(b))
		mu.Unlock()
		if n < 3 {
			mealie(w, fmt.Sprintf(`[%d]`, n), fmt.Sprintf("/colisao?page=%d", n+1))
			return
		}
		mealie(w, `[3]`, nil)
	})
	doc := loadFile(t, pagFixture)
	o := mustFind(t, doc, "getColisao")
	req, body, err := Prepare(doc, o, srv.URL, Input{Body: []byte(`{"maxItems":5}`)})
	if err != nil {
		t.Fatal(err)
	}
	pg, _ := spec.Pageable(o)
	p := Paginate(context.Background(), req, body, pg, semTeto)
	if !p.OK() || p.Count != 3 || fmt.Sprint(corpos) != `[{"maxItems":5} {"maxItems":5} {"maxItems":5}]` {
		t.Errorf("corpo por página: %+v %v", p, corpos)
	}

	// Valor partido no limite de 1024 bytes do corpo de erro.
	srv = novoPaginador(t, false, func(w http.ResponseWriter, r *http.Request, n int) {
		if n == 1 {
			mealie(w, `[1]`, "/recipes?page=2")
			return
		}
		w.WriteHeader(500)
		io.WriteString(w, strings.Repeat("a", 1020)+valor)
	})
	p = paginar(t, context.Background(), "listRecipes", srv.URL, Input{Auth: cred(doc, t, "bearer", srv.URL)}, semTeto)
	if f := p.Failure(); strings.Contains(f, valor[:4]) || !strings.Contains(f, "***") {
		t.Errorf("máscara antes do corte: %q", f[len(f)-20:])
	}

	// Teto de páginas antes de conferir o link: fora da origem não é erro
	// e não vira continuação; na origem vira.
	for next, want := range map[string]string{"http://outro.example:1/api/recipes?page=2": "", "/recipes?page=2": "/api/recipes?page=2"} {
		srv = novoPaginador(t, false, func(w http.ResponseWriter, r *http.Request, n int) { mealie(w, `[1]`, next) })
		p = paginar(t, context.Background(), "listRecipes", srv.URL, Input{}, Limits{Pages: 1, Items: 100})
		if want != "" {
			want = srv.URL + want
		}
		if !p.OK() || p.Stop != "limit of 1 pages" || p.Next != want {
			t.Errorf("%s: %+v", next, p)
		}
	}

	// Corte por bytes no primeiro item da página 2: só 1 página na lista.
	srv = novoPaginador(t, false, func(w http.ResponseWriter, r *http.Request, n int) {
		mealie(w, `["aaaa","bbbb"]`, fmt.Sprintf("/recipes?page=%d", n+1))
	})
	p = paginar(t, context.Background(), "listRecipes", srv.URL, Input{}, Limits{Pages: 100, Items: 100, Bytes: 16})
	if !p.OK() || p.Count != 1 || len(p.Items) != 2 || p.Next != srv.URL+"/api/recipes?page=2" || p.Skip != 0 {
		t.Errorf("corte no primeiro item: %+v", p)
	}
}

// SPEC-016 (seguranca, PR #112): requisito com dois esquemas juntos; as
// duas credenciais vão em toda página da origem e os dois valores ecoados
// pela API saem mascarados no resumo e na falha.
func TestPaginasDoisSegredos(t *testing.T) {
	const chave = "SENTINELA-CHAVE-9d1"
	var mu sync.Mutex
	var chaves []string
	srv := novoPaginador(t, false, func(w http.ResponseWriter, r *http.Request, n int) {
		mu.Lock()
		chaves = append(chaves, r.Header.Get("X-Chave"))
		mu.Unlock()
		if n == 1 {
			mealie(w, `[1]`, "/api/recipes?page=2&tok="+valor+"&k="+chave)
			return
		}
		http.Error(w, "token "+valor+" e chave "+chave+" recusados", 500)
	})
	doc := loadFile(t, pagFixture)
	doc.Components.SecuritySchemes["chave"] = &openapi3.SecuritySchemeRef{Value: &openapi3.SecurityScheme{Type: "apiKey", In: "header", Name: "X-Chave"}}
	o := mustFind(t, doc, "listRecipes")
	o.Op.Security = &openapi3.SecurityRequirements{{"bearer": {}, "chave": {}}}
	k := cred(doc, t, "chave", srv.URL)
	k.Value = chave
	set := &credential.Set{API: "minha", Creds: []*credential.Credential{cred(doc, t, "bearer", srv.URL), k}}
	req, _, err := Prepare(doc, o, srv.URL, Input{Set: set})
	if err != nil {
		t.Fatal(err)
	}
	pg, _ := spec.Pageable(o)
	p := Paginate(context.Background(), req, nil, pg, semTeto)
	all := strings.Join(append(p.Summary(), p.Failure()), "\n")
	if strings.Contains(all, valor) || strings.Contains(all, chave) || !strings.Contains(all, "***") {
		t.Errorf("%q", all)
	}
	if len(srv.auth) != 2 || len(chaves) != 2 {
		t.Fatalf("páginas: %d", len(srv.auth))
	}
	for i := range srv.auth {
		if srv.auth[i] != "Bearer "+valor || chaves[i] != chave {
			t.Errorf("página %d sem as duas credenciais", i+1)
		}
	}
}
