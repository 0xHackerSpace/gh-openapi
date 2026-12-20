package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/0xHackerSpace/gh-openapi/internal/catalog"
	"github.com/0xHackerSpace/gh-openapi/internal/invoke"
	"github.com/0xHackerSpace/gh-openapi/internal/spec"
)

const pagFixture = "../testdata/paginacao.yaml"

// receitas é a API de teste no molde do Mealie: 5 receitas, perPage padrão
// 2, next relativo sem /api, com search. hook responde no lugar da página
// quando devolve true.
type receitas struct {
	*httptest.Server
	mu   sync.Mutex
	reqs []visto
	hook func(w http.ResponseWriter, r *http.Request, page int) bool
}

func novasReceitas(t *testing.T, comTLS bool) *receitas {
	t.Helper()
	a := &receitas{}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		a.mu.Lock()
		a.reqs = append(a.reqs, visto{r.Method, r.URL.RequestURI(), r.Header.Clone(), string(b)})
		hook := a.hook
		a.mu.Unlock()
		q := r.URL.Query()
		page, _ := strconv.Atoi(q.Get("page"))
		if page == 0 {
			page = 1
		}
		if hook != nil && hook(w, r, page) {
			return
		}
		switch r.URL.Path {
		case "/lista":
			if page < 3 {
				w.Header().Set("Link", fmt.Sprintf(`</lista?page=%d>; rel="next"`, page+1))
			}
			fmt.Fprintf(w, `[{"n":%d}]`, page)
			return
		case "/colisao":
			q.Set("page", strconv.Itoa(page+1))
			next := `"/colisao?` + q.Encode() + `"`
			if page >= 3 {
				next = "null"
			}
			fmt.Fprintf(w, `{"items":[%d],"next":%s}`, page, next)
			return
		case "/api/recipes":
		default:
			io.WriteString(w, `{"items":["x"],"next":null}`)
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
			v := url_(q, page+1, per)
			next = `"/recipes?` + v + `"`
		}
		fmt.Fprintf(w, `{"page":%d,"total":5,"items":[%s],"next":%s}`, page, strings.Join(items, ","), next)
	})
	if comTLS {
		a.Server = httptest.NewTLSServer(h)
	} else {
		a.Server = httptest.NewServer(h)
	}
	t.Cleanup(a.Close)
	return a
}

// url_ monta a query da próxima página, levando search como o Mealie.
func url_(q map[string][]string, page, per int) string {
	v := fmt.Sprintf("page=%d&perPage=%d", page, per)
	if s := q["search"]; len(s) > 0 {
		v += "&search=" + s[0]
	}
	return v
}

func (a *receitas) set(hook func(w http.ResponseWriter, r *http.Request, page int) bool) {
	a.mu.Lock()
	a.hook = hook
	a.mu.Unlock()
}

func (a *receitas) vistos() []visto {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]visto(nil), a.reqs...)
}

func (a *receitas) uris() []string {
	var out []string
	for _, v := range a.vistos() {
		out = append(out, v.URI)
	}
	return out
}

// registraPag registra testdata/paginacao.yaml como "pag", com as chamadas
// indo para a.
func registraPag(t *testing.T, a *receitas) {
	t.Helper()
	isolate(t)
	o := novaOrigem(t, pagFixture)
	mustRun(t, "api", "add", "pag", o.URL+"/openapi.yaml", "--server", a.URL)
}

const cinco = `[{"slug":"r1"},{"slug":"r2"},{"slug":"r3"},{"slug":"r4"},{"slug":"r5"}]`

// compacta devolve o JSON da saída sem espaços; falha se não for válido.
func compacta(t *testing.T, out string) string {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("saída não é JSON válido: %v: %q", err, out)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// T05: ajuda e show dizem se é paginável; flags com os tetos (SPEC-005-02,
// 04, 18).
func TestPaginacaoAjudaEShow(t *testing.T) {
	a := novasReceitas(t, false)
	registraPag(t, a)
	contem(t, mustRun(t, "pag", "api", "recipes", "list", "--help"),
		"Pageable: yes, via the next page in next field; items in items",
		"--paginate", "--max-pages N", "default 100", "--max-items N", "default 10000", "30 s", "10 MiB")
	contem(t, mustRun(t, "pag", "lista", "list", "--help"), "Pageable: yes, via the next page in header Link; items in the list itself")
	out := mustRun(t, "pag", "simples", "list", "--help")
	contem(t, out, "Pageable: no")
	if strings.Contains(out, "--paginate") || strings.Contains(out, "--max-pages") {
		t.Errorf("flags de paginação em operação não paginável:\n%s", out)
	}
	contem(t, mustRun(t, "show", "pag", "listRecipes"), "Pageable: yes")
	contem(t, mustRun(t, "show", pagFixture, "listSimples"), "Pageable: no")
	contem(t, mustRun(t, "show", pagFixture, "createRecipe"), "Pageable: no")
	contem(t, mustRun(t, "help"), "--paginate", "--max-pages N", "--max-items N")
	if len(a.vistos()) != 0 {
		t.Error("ajuda fez requisição")
	}
}

// T05: comando gerado com e sem --paginate, tetos, recusas e --dry-run
// (SPEC-005-03, 04, 09, 18, 19, 22).
func TestPaginacaoGerado(t *testing.T) {
	a := novasReceitas(t, false)
	registraPag(t, a)
	errw := capturaStderr(t)

	// Sem a flag: uma requisição, saída de hoje.
	out := mustRun(t, "pag", "api", "recipes", "list")
	if len(a.vistos()) != 1 || !strings.Contains(out, `"total": 5`) || errw.Len() != 0 {
		t.Fatalf("sem --paginate: %q %v", out, a.uris())
	}
	// Com a flag: a lista no stdout, o resumo no stderr.
	out = mustRun(t, "pag", "api", "recipes", "list", "--paginate")
	if compacta(t, out) != cinco || errw.String() != "pages: 3; items: 5; stopped: end (the API did not indicate a next page)\n" {
		t.Errorf("--paginate: %q %q", out, errw)
	}
	// Teto de páginas: código 0, como continuar.
	errw.Reset()
	out = mustRun(t, "pag", "api", "recipes", "list", "--paginate", "--max-pages", "2", "--search", "r")
	contem(t, errw.String(), "pages: 2; items: 4; stopped: limit of 2 pages",
		"to continue: "+a.URL+"/api/recipes?page=3&perPage=2&search=r (query: page=3, perPage=2, search=r)")
	if compacta(t, out) != `[{"slug":"r1"},{"slug":"r2"},{"slug":"r3"},{"slug":"r4"}]` {
		t.Errorf("teto: %q", out)
	}
	// Teto de itens no meio da página.
	errw.Reset()
	out = mustRun(t, "pag", "api", "recipes", "list", "--paginate", "--max-items", "3")
	contem(t, errw.String(), "limit of 3 items", "/api/recipes?page=2&perPage=2", "discard the first item of that page")
	if compacta(t, out) != `[{"slug":"r1"},{"slug":"r2"},{"slug":"r3"}]` {
		t.Errorf("teto de itens: %q", out)
	}
	// Recusas sem enviar.
	n := len(a.vistos())
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"api", "recipes", "list", "--max-pages", "2"}, "--max-pages only works with --paginate"},
		{[]string{"api", "recipes", "list", "--paginate", "--max-pages", "0"}, "at least 1"},
		{[]string{"api", "recipes", "list", "--paginate", "--max-items", "-1"}, "at least 1"},
		{[]string{"simples", "list", "--paginate"}, "operation GET /simples is not pageable"},
		{[]string{"api", "recipes", "create", "--paginate", "--slug", "x"}, "is not pageable"},
	} {
		out, err := run(t, append([]string{"pag"}, c.args...)...)
		if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "nothing was sent") || out != "" {
			t.Errorf("%v: %q %v", c.args, out, err)
		}
	}
	// --dry-run: só a primeira requisição e a linha de que seguiria.
	out = mustRun(t, "pag", "api", "recipes", "list", "--paginate", "--per-page", "2", "--dry-run")
	if !strings.HasPrefix(out, "GET "+a.URL+"/api/recipes?perPage=2\n") || !strings.Contains(out, "with --paginate: would follow the pages indicated by the API (up to 100 pages and 10000 items)") ||
		strings.Count(out, "GET ") != 1 {
		t.Errorf("--dry-run: %q", out)
	}
	if len(a.vistos()) != n {
		t.Errorf("recusa ou --dry-run enviou: %v", a.uris()[n:])
	}
	// Header Link.
	if out := mustRun(t, "pag", "lista", "list", "--paginate"); compacta(t, out) != `[{"n":1},{"n":2},{"n":3}]` {
		t.Errorf("Link: %q", out)
	}
}

// T05: parâmetro e campo com os nomes das flags mantêm a flag; a paginação
// usa openapi-<nome>, igual em duas montagens (SPEC-005-07).
func TestPaginacaoColisao(t *testing.T) {
	a := novasReceitas(t, false)
	registraPag(t, a)
	help := mustRun(t, "pag", "colisao", "list", "--help")
	contem(t, help, "--paginate[=false]  query paginate", "--max-pages         query max-pages", "--max-items  field maxItems",
		"--openapi-paginate", "--openapi-max-pages N", "--openapi-max-items N")
	out := mustRun(t, "pag", "colisao", "list", "--paginate", "--max-pages", "7", "--openapi-paginate", "--openapi-max-pages", "3", "--dry-run")
	contem(t, out, "GET "+a.URL+"/colisao?max-pages=7&paginate=true", "with --openapi-paginate: would follow the pages indicated by the API (up to 3 pages")
	doc, err := spec.Load(pagFixture)
	if err != nil {
		t.Fatal(err)
	}
	var names [][3]string
	for range 2 {
		c, _ := catalog.Build(doc, nil)
		e, _ := c.Find([]string{"colisao", "list"})
		names = append(names, pagingNames(e))
	}
	if names[0] != names[1] || names[0] != [3]string{"openapi-paginate", "openapi-max-pages", "openapi-max-items"} {
		t.Errorf("nomes: %v", names)
	}
	e := &catalog.Entry{Params: []catalog.Param{{Flag: "paginate"}, {Flag: "openapi-paginate"}}}
	if n := pagingNames(e); n[0] != "openapi-paginate-2" || n[1] != "max-pages" {
		t.Errorf("segunda colisão: %v", n)
	}
}

// T05: erro no meio, falha na primeira página, teto de bytes e prazo
// (SPEC-005-25, 27, 28, 31).
func TestPaginacaoErros(t *testing.T) {
	a := novasReceitas(t, false)
	registraPag(t, a)
	errw := capturaStderr(t)
	a.set(func(w http.ResponseWriter, r *http.Request, page int) bool {
		if page == 2 {
			http.Error(w, "quebrou", 500)
			return true
		}
		return false
	})
	out, err := run(t, "pag", "api", "recipes", "list", "--paginate")
	if compacta(t, out) != `[{"slug":"r1"},{"slug":"r2"}]` || err == nil ||
		!strings.Contains(err.Error(), "failed: page 2 ("+a.URL+"/api/recipes?page=2&perPage=2): HTTP 500 Internal Server Error: quebrou") ||
		!strings.Contains(errw.String(), "pages: 1; items: 2; stopped: error") {
		t.Errorf("erro no meio: %q %v %q", out, err, errw)
	}
	for _, uri := range a.uris() {
		if strings.Contains(uri, "page=3") {
			t.Error("pediu a página 3")
		}
	}
	// Falha na primeira: igual a sem a flag.
	a.set(func(w http.ResponseWriter, r *http.Request, page int) bool {
		w.WriteHeader(404)
		io.WriteString(w, `{"detail":"nada"}`)
		return true
	})
	errw.Reset()
	o1, e1 := run(t, "pag", "api", "recipes", "list", "--paginate")
	o2, e2 := run(t, "pag", "api", "recipes", "list")
	if o1 != o2 || e1 == nil || e2 == nil || e1.Error() != e2.Error() || !strings.Contains(o1, `"detail": "nada"`) || errw.Len() != 0 {
		t.Errorf("404 na primeira: %q %v x %q %v", o1, e1, o2, e2)
	}
	// Rede na primeira.
	_, e1 = run(t, "pag", "api", "recipes", "list", "--paginate", "--server", "http://127.0.0.1:1")
	_, e2 = run(t, "pag", "api", "recipes", "list", "--server", "http://127.0.0.1:1")
	if e1 == nil || e2 == nil || e1.Error() != e2.Error() {
		t.Errorf("rede na primeira: %v x %v", e1, e2)
	}
	a.set(nil)
	// Teto de bytes por resposta, pelo gerado e pelo call.
	old := invoke.MaxBody
	invoke.MaxBody = 50
	for _, args := range [][]string{{"pag", "api", "recipes", "list"}, {"pag", "api", "recipes", "list", "--paginate"}, {"call", "pag", "listRecipes"}} {
		if _, err := run(t, args...); err == nil || !strings.Contains(err.Error(), "exceeded 50 bytes (per-response limit)") {
			t.Errorf("%v: %v", args, err)
		}
	}
	invoke.MaxBody = old
	// Prazo pelo gerado.
	oldT := invoke.Timeout
	invoke.Timeout = 200 * time.Millisecond
	t.Cleanup(func() { invoke.Timeout = oldT })
	a.set(func(w http.ResponseWriter, r *http.Request, page int) bool { <-r.Context().Done(); return true })
	start := time.Now()
	if _, err := run(t, "pag", "api", "recipes", "list", "--paginate"); err == nil || !strings.Contains(err.Error(), "did not respond within 200ms") || time.Since(start) > time.Second {
		t.Errorf("prazo: %v", err)
	}
	a.set(nil)
}

// T06: call com as mesmas flags (SPEC-005-05).
func TestPaginacaoCall(t *testing.T) {
	a := novasReceitas(t, false)
	registraPag(t, a)
	errw := capturaStderr(t)
	out := mustRun(t, "call", "pag", "listRecipes", "--paginate")
	if compacta(t, out) != cinco || !strings.Contains(errw.String(), "pages: 3; items: 5") {
		t.Errorf("call --paginate: %q %q", out, errw)
	}
	// Pelo arquivo, sem registro, com --server.
	errw.Reset()
	out = mustRun(t, "call", pagFixture, "listRecipes", "--server", a.URL, "--paginate", "--max-pages", "1")
	if compacta(t, out) != `[{"slug":"r1"},{"slug":"r2"}]` || !strings.Contains(errw.String(), "limit of 1 pages") {
		t.Errorf("call pelo arquivo: %q %q", out, errw)
	}
	n := len(a.vistos())
	for _, args := range [][]string{
		{"call", "pag", "createRecipe", "-f", "slug=x", "--paginate"},
		{"call", "pag", "listSimples", "--paginate"},
		{"call", "pag", "listRecipes", "--max-items", "3"},
	} {
		if _, err := run(t, args...); err == nil || !strings.Contains(err.Error(), "nothing was sent") {
			t.Errorf("%v: %v", args, err)
		}
	}
	if len(a.vistos()) != n {
		t.Error("recusa enviou")
	}
}

// T08: comando gerado, call e tool fazem a mesma sequência de requisições
// e chegam à mesma lista (SPEC-005-08, 10).
func TestPaginacaoEquivalencia(t *testing.T) {
	a := novasReceitas(t, false)
	registraPag(t, a)
	capturaStderr(t)
	t.Setenv("GH_OPENAPI_TOKEN_PAG", sentEnv)
	cs, _ := servir(t, "pag")

	gerado := mustRun(t, "pag", "api", "recipes", "list", "--per-page", "2", "--search", "r", "--page", "1", "--paginate")
	g := a.vistos()
	call := mustRun(t, "call", "pag", "listRecipes", "-p", "perPage=2", "-p", "search=r", "-p", "page=1", "--paginate")
	c := a.vistos()[len(g):]
	text, isErr := chamarTool(t, cs, "api_recipes_list", map[string]any{"perPage": 2, "search": "r", "page": 1, "paginate": true})
	tl := a.vistos()[len(g)+len(c):]
	if isErr {
		t.Fatalf("tool: %q", text)
	}
	lines := strings.Split(text, "\n")
	if len(g) != 3 || !reflect.DeepEqual(g, c) || !reflect.DeepEqual(g, tl) {
		t.Errorf("sequências diferentes:\n%v\n%v\n%v", g, c, tl)
	}
	if compacta(t, gerado) != cinco || compacta(t, call) != cinco || compacta(t, lines[1]) != cinco {
		t.Errorf("listas: %q %q %q", gerado, call, lines[1])
	}
	if g[0].Header.Get("Authorization") != "Bearer "+sentEnv {
		t.Error("sem a credencial")
	}
	// A primeira requisição é a mesma da chamada sem paginar.
	mustRun(t, "pag", "api", "recipes", "list", "--per-page", "2", "--search", "r", "--page", "1")
	if last := a.vistos()[len(a.vistos())-1]; !reflect.DeepEqual(last, g[0]) {
		t.Errorf("primeira requisição difere:\n%v\n%v", last, g[0])
	}
}

// T09: credencial em toda página da origem presa; nada fora dela; nenhum
// sentinela em saída, resumo, erro ou resultado (SPEC-005-14 a 17).
func TestPaginacaoCredencial(t *testing.T) {
	isolate(t)
	chaveiro(t)
	errw := capturaStderr(t)
	a := novasReceitas(t, false)
	o := novaOrigem(t, pagFixture)
	login(t, "pag", o.URL+"/openapi.yaml", a.URL, sentLogin+"\n")
	cs, _ := servir(t, "pag")
	todas := func(want string) {
		t.Helper()
		for _, v := range a.vistos() {
			if got := v.Header.Get("Authorization"); got != want {
				t.Errorf("%s: Authorization %q", v.URI, got)
			}
		}
	}
	mustRun(t, "pag", "api", "recipes", "list", "--paginate")
	if len(a.vistos()) != 3 {
		t.Fatal(a.uris())
	}
	todas("Bearer " + sentLogin)

	// next para outro host (outra porta): 0 requisições lá, nada de
	// credencial, o erro diz só a origem.
	outro := novasReceitas(t, false)
	a.set(func(w http.ResponseWriter, r *http.Request, page int) bool {
		fmt.Fprintf(w, `{"items":[1],"next":%q}`, outro.URL+"/api/recipes?page=2&tok=x")
		return true
	})
	errw.Reset()
	out, err := run(t, "pag", "api", "recipes", "list", "--paginate")
	text, isErr := chamarTool(t, cs, "api_recipes_list", map[string]any{"paginate": true})
	if err == nil || !strings.Contains(err.Error(), "outside the origin") || !strings.Contains(err.Error(), "nothing was requested there") || strings.Contains(err.Error(), "tok=x") ||
		!isErr || !strings.Contains(text, "outside the origin") || compacta(t, out) != "[1]" {
		t.Errorf("outro host: %q %v %q", out, err, text)
	}
	if len(outro.vistos()) != 0 {
		t.Errorf("o outro host recebeu %d requisições", len(outro.vistos()))
	}
	// Redirect de uma página para outra origem: recusado.
	a.set(func(w http.ResponseWriter, r *http.Request, page int) bool {
		if page == 2 {
			http.Redirect(w, r, outro.URL+"/x", 302)
			return true
		}
		return false
	})
	if _, err := run(t, "pag", "api", "recipes", "list", "--paginate"); err == nil || !strings.Contains(err.Error(), "not followed") {
		t.Errorf("redirect: %v", err)
	}
	if len(outro.vistos()) != 0 {
		t.Error("redirect seguido")
	}
	// API que ecoa o token no next e no corpo de erro.
	a.set(func(w http.ResponseWriter, r *http.Request, page int) bool {
		if page == 1 {
			fmt.Fprintf(w, `{"items":[1],"next":"/recipes?page=2&t=%s"}`, sentLogin)
			return true
		}
		http.Error(w, "token "+r.Header.Get("Authorization")+" recusado", 500)
		return true
	})
	errw.Reset()
	out, err = run(t, "pag", "api", "recipes", "list", "--paginate", "--max-pages", "1")
	semSentinela(t, "teto com eco", out, errw.String(), fmt.Sprint(err))
	contem(t, errw.String(), "t=***")
	errw.Reset()
	out, err = run(t, "pag", "api", "recipes", "list", "--paginate")
	text, _ = chamarTool(t, cs, "api_recipes_list", map[string]any{"paginate": true})
	semSentinela(t, "erro com eco", out, errw.String(), fmt.Sprint(err), text)
	if err == nil || !strings.Contains(err.Error(), "***") {
		t.Errorf("eco: %v", err)
	}
	a.set(nil)

	// Credencial não anexada na primeira (outra origem por --server): nem
	// nas outras.
	b := novasReceitas(t, false)
	out, err = run(t, "pag", "api", "recipes", "list", "--paginate", "--server", b.URL)
	if err != nil || compacta(t, out) != cinco || len(b.vistos()) != 3 {
		t.Fatalf("--server: %v %v", err, b.uris())
	}
	for _, v := range b.vistos() {
		if v.Header.Get("Authorization") != "" {
			t.Errorf("%s com credencial", v.URI)
		}
	}
}

// T09: https da origem para http no next, com a credencial do login.
func TestPaginacaoHTTPSParaHTTP(t *testing.T) {
	isolate(t)
	chaveiro(t)
	capturaStderr(t)
	a := novasReceitas(t, true)
	confiaEm(t, a.Server)
	semTLS := novasReceitas(t, false)
	o := novaOrigem(t, pagFixture)
	login(t, "pag", o.URL+"/openapi.yaml", a.URL, sentLogin+"\n")
	host := strings.TrimPrefix(a.URL, "https://")
	a.set(func(w http.ResponseWriter, r *http.Request, page int) bool {
		fmt.Fprintf(w, `{"items":[1],"next":"http://%s/api/recipes?page=2"}`, host)
		return true
	})
	_, err := run(t, "pag", "api", "recipes", "list", "--paginate")
	if err == nil || !strings.Contains(err.Error(), "at http://"+host+", outside the origin https://"+host) {
		t.Errorf("%v", err)
	}
	if len(a.vistos()) != 1 || len(semTLS.vistos()) != 0 {
		t.Errorf("pedidos: %v %v", a.uris(), semTLS.uris())
	}
}

// T09: sem credencial da API, o token do gh segue a regra do PR #7 em cada
// página (host conhecido, https).
func TestPaginacaoTokenDoGh(t *testing.T) {
	ambienteGh(t, "127.0.0.1")
	capturaStderr(t)
	a := novasReceitas(t, true)
	confiaEm(t, a.Server)
	if _, err := run(t, "call", pagFixture, "listRecipes", "--server", a.URL, "--paginate"); err != nil {
		t.Fatal(err)
	}
	if len(a.vistos()) != 3 {
		t.Fatal(a.uris())
	}
	for _, v := range a.vistos() {
		if v.Header.Get("Authorization") != "token falso" {
			t.Errorf("%s: %q", v.URI, v.Header.Get("Authorization"))
		}
	}
}

// Retrabalho: GET paginável com corpo manda o mesmo corpo em cada página,
// pelo gerado, pelo call e pela tool; a primeira igual à sem paginar
// (SPEC-005-08, 10).
func TestPaginacaoComCorpo(t *testing.T) {
	a := novasReceitas(t, false)
	registraPag(t, a)
	capturaStderr(t)
	cs, _ := servir(t, "pag")
	mustRun(t, "pag", "colisao", "list", "--max-items", "5")
	sem := a.vistos()[0]
	if sem.Body != `{"maxItems":5}` {
		t.Fatalf("sem paginar: %+v", sem)
	}
	gerado := mustRun(t, "pag", "colisao", "list", "--max-items", "5", "--openapi-paginate")
	g := a.vistos()[1:]
	call := mustRun(t, "call", "pag", "getColisao", "-f", "maxItems=5", "--paginate")
	c := a.vistos()[1+len(g):]
	text, isErr := chamarTool(t, cs, "colisao_list", map[string]any{"body": map[string]any{"maxItems": 5}, "openapi_paginate": true})
	tl := a.vistos()[1+len(g)+len(c):]
	if isErr || len(g) != 3 || !reflect.DeepEqual(g, c) || !reflect.DeepEqual(g, tl) || !reflect.DeepEqual(g[0], sem) {
		t.Fatalf("sequências:\n%v\n%v\n%v\n%v %q", sem, g, c, tl, text)
	}
	for _, v := range g {
		if v.Method != "GET" || v.Body != `{"maxItems":5}` {
			t.Errorf("%s sem o corpo: %q", v.URI, v.Body)
		}
	}
	if compacta(t, gerado) != "[1,2,3]" || compacta(t, call) != "[1,2,3]" || compacta(t, strings.Split(text, "\n")[1]) != "[1,2,3]" {
		t.Errorf("listas: %q %q %q", gerado, call, text)
	}
}
