//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/IanOliv/gh-openapi/cmd"
	"github.com/IanOliv/gh-openapi/internal/catalog"
	"github.com/IanOliv/gh-openapi/internal/keystore"
	"github.com/IanOliv/gh-openapi/internal/registry"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/zalando/go-keyring"
)

// loginPelaEntrada faz api login com o token pela entrada padrão do
// próprio processo.
func loginPelaEntrada(t *testing.T, api, token string) {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "token")
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString(token + "\n")
	f.Seek(0, io.SeekStart)
	old := os.Stdin
	os.Stdin = f
	out := runCmd(t, "api", "login", api)
	os.Stdin = old
	f.Close()
	if strings.Contains(out, token) {
		t.Error("token na saída do login")
	}
}

// sessao é um cliente MCP ligado a gh openapi mcp, com as tools achadas
// por METHOD /path (não por nome fixo).
type sessao struct {
	t     *testing.T
	cs    *mcp.ClientSession
	tools map[string]*mcp.Tool
	byKey map[string]string
}

func novaSessao(t *testing.T, cs *mcp.ClientSession, c *catalog.Catalog) *sessao {
	t.Helper()
	s := &sessao{t: t, cs: cs, tools: map[string]*mcp.Tool{}, byKey: map[string]string{}}
	for tool, err := range cs.Tools(context.Background(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		s.tools[tool.Name] = tool
	}
	for _, e := range c.Entries {
		s.byKey[e.Op.Method+" "+e.Op.Path] = e.Tool
	}
	return s
}

// call chama a tool da operação e devolve o status, o corpo e se é erro.
func (s *sessao) call(key string, args any) (int, string, bool) {
	s.t.Helper()
	name := s.byKey[key]
	if name == "" {
		s.t.Fatalf("operação %s não existe na spec do Mealie", key)
	}
	res, err := s.cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		s.t.Fatalf("%s: %v", name, redact(err.Error()))
	}
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	text := b.String()
	first, body, _ := strings.Cut(text, "\n")
	code := 0
	if _, err := fmt.Sscanf(first, "HTTP %d", &code); err != nil {
		// Erro local (validação, caminho recusado): não há linha de status,
		// e a mensagem pode ser uma linha só.
		return 0, text, res.IsError
	}
	return code, body, res.IsError
}

func (s *sessao) must(key string, args any) string {
	s.t.Helper()
	code, body, isErr := s.call(key, args)
	if isErr {
		s.t.Fatalf("%s: HTTP %d %s", key, code, redact(body))
	}
	return body
}

func jsonTo(t *testing.T, body string, v any) {
	t.Helper()
	// O corpo pode terminar com linhas "aviso: ..." depois do JSON.
	if err := json.NewDecoder(strings.NewReader(body)).Decode(v); err != nil {
		t.Fatalf("JSON: %v: %.300s", err, redact(body))
	}
}

var verbRe = regexp.MustCompile(`^(bulk-)?(list|get|create|update|patch|delete)`)

// TestMCPNoMealie confere SPEC-004-01, 03, 08, 09, 15, 23, 24 e 34 a 38
// contra o Mealie de teste: servidor MCP em processo e em processo
// separado, fluxo do cardápio da semana e amostra de cada verbo.
func TestMCPNoMealie(t *testing.T) {
	base, token := strings.TrimRight(os.Getenv("MEALIE_URL"), "/"), os.Getenv("MEALIE_TOKEN")
	if base == "" || token == "" {
		t.Fatal("defina MEALIE_URL e MEALIE_TOKEN")
	}
	const api, env = "e2e-mcp", "GH_OPENAPI_TOKEN_E2E_MCP"
	t.Setenv("GH_CONFIG_DIR", t.TempDir())
	t.Setenv(env, "")
	if err := keystore.Probe(); err != nil {
		// shortcut: como em TestLoginNoMealie, sem chaveiro no runner o
		// fluxo roda com o mock.
		t.Logf("chaveiro: MOCK (o do sistema está indisponível: %v)", err)
		keyring.MockInit()
	} else {
		t.Log("chaveiro: REAL (Secret Service do sistema)")
	}
	runCmd(t, "api", "add", api, base+"/openapi.json")
	t.Cleanup(func() { runErr("api", "logout", api) })
	loginPelaEntrada(t, api, token)
	doc, _, _, err := registry.Resolve(api)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := catalog.Build(doc, nil)

	st, ct := mcp.NewInMemoryTransports()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- cmd.ServeMCP(ctx, api, st, os.Stderr, nil) }()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "e2e", Version: "1"}, nil).Connect(context.Background(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cs.Close()
		cancel()
		if err := <-done; err != nil {
			t.Errorf("ServeMCP: %v", err)
		}
	})
	s := novaSessao(t, cs, c)

	// 34: 288 tools, anotações, nenhuma entrada de credencial.
	if len(s.tools) != 288 {
		t.Errorf("%d tools, esperava 288", len(s.tools))
	}
	list, _ := cs.ListTools(context.Background(), nil)
	raw, _ := json.Marshal(list)
	t.Logf("tools/list: %d bytes", len(raw))
	for key, want := range map[string][2]bool{
		"GET /api/recipes":                      {true, false},
		"DELETE /api/recipes/{slug}":            {false, true},
		"PUT /api/recipes/{slug}":               {false, true},
		"PATCH /api/recipes/{slug}":             {false, true},
		"POST /api/recipes":                     {false, false},
		"DELETE /api/households/shopping/items": {false, true},
	} {
		a := s.tools[s.byKey[key]].Annotations
		if a == nil || a.ReadOnlyHint != want[0] || a.DestructiveHint == nil || *a.DestructiveHint != want[1] {
			t.Errorf("%s: anotações %+v", key, a)
		}
	}
	if s.byKey["GET /api/recipes"] != "recipes_list" || s.byKey["GET /api/recipes/{slug}/exports"] != "recipes_exports_get_by_slug" {
		t.Errorf("nomes: %s %s", s.byKey["GET /api/recipes"], s.byKey["GET /api/recipes/{slug}/exports"])
	}
	// Parâmetro de path ou query que a spec declara (ex.: o token de
	// compartilhamento do ical do Mealie) é entrada legítima (SPEC-004-12);
	// fora disso, nenhuma entrada de credencial, servidor, header livre,
	// simulação ou confirmação (SPEC-004-14).
	declared := map[string]map[string]bool{}
	for _, e := range c.Entries {
		declared[e.Tool] = map[string]bool{}
		for _, p := range e.Params {
			if !p.Credential && (p.In == "path" || p.In == "query") {
				declared[e.Tool][p.Name] = true
			}
		}
	}
	for name, tool := range s.tools {
		b, _ := json.Marshal(tool.InputSchema)
		var sch struct {
			Properties map[string]any `json:"properties"`
		}
		json.Unmarshal(b, &sch)
		for k := range sch.Properties {
			switch strings.ToLower(k) {
			case "authorization", "token", "server", "header", "headers", "dry_run", "yes":
				if !declared[name][k] {
					t.Errorf("%s: entrada %s", name, k)
				}
			}
		}
	}

	// Limpeza pelas tools, com a credencial pela variável (o teste faz
	// logout no meio).
	var recipes []string // slugs
	var plans []int
	var listID string
	t.Cleanup(func() {
		os.Setenv(env, token)
		for _, id := range plans {
			s.call("DELETE /api/households/mealplans/{item_id}", map[string]any{"item_id": id})
		}
		for _, slug := range recipes {
			s.call("DELETE /api/recipes/{slug}", map[string]any{"slug": slug})
		}
		if listID != "" {
			s.call("DELETE /api/households/shopping/lists/{item_id}", map[string]any{"item_id": listID})
		}
	})

	count := func() int {
		var page struct{ Total int }
		jsonTo(t, s.must("GET /api/recipes", map[string]any{"perPage": 1}), &page)
		return page.Total
	}
	antes := count()

	// 35: sete receitas, cardápio de uma semana fixa no futuro distante.
	tag := fmt.Sprintf("e2e mcp gh-openapi %d", os.Getpid())
	ids := map[string]string{}
	for i := range 7 {
		var slug string
		jsonTo(t, s.must("POST /api/recipes", map[string]any{"body": map[string]any{"name": fmt.Sprintf("%s dia %d", tag, i+1)}}), &slug)
		recipes = append(recipes, slug)
		var r struct{ ID string }
		jsonTo(t, s.must("GET /api/recipes/{slug}", map[string]any{"slug": slug}), &r)
		ids[slug] = r.ID
	}
	if out := s.must("GET /api/recipes", map[string]any{"search": tag, "perPage": 50}); strings.Count(out, `"slug"`) < 7 {
		t.Errorf("list não achou as 7 receitas")
	}
	week := time.Date(2099, 1, 5, 0, 0, 0, 0, time.UTC) // segunda-feira
	wantDay := map[string]string{}
	for i, slug := range recipes {
		day := week.AddDate(0, 0, i).Format("2006-01-02")
		var p struct{ ID int }
		jsonTo(t, s.must("POST /api/households/mealplans", map[string]any{"body": map[string]any{
			"date": day, "entryType": "dinner", "recipeId": ids[slug]}}), &p)
		plans = append(plans, p.ID)
		wantDay[day] = ids[slug]
	}
	var page struct {
		Items []struct {
			Date     string
			RecipeID string `json:"recipeId"`
		}
	}
	jsonTo(t, s.must("GET /api/households/mealplans", map[string]any{
		"start_date": week.Format("2006-01-02"), "end_date": week.AddDate(0, 0, 6).Format("2006-01-02"), "perPage": 50}), &page)
	gotDay := map[string]string{}
	for _, it := range page.Items {
		gotDay[it.Date] = it.RecipeID
	}
	if fmt.Sprint(gotDay) != fmt.Sprint(wantDay) {
		t.Errorf("plano da semana: %v, esperava %v", gotDay, wantDay)
	}

	// 37: cada verbo da spec, pelo comando gerado e pela tool.
	verbs := map[string]bool{}
	for _, e := range c.Entries {
		if m := verbRe.FindString(e.Words[len(e.Words)-1]); m != "" {
			verbs[m] = true
		}
	}
	done37 := map[string]int{}
	cli := func(verb string, args ...string) string {
		t.Helper()
		out := runCmd(t, append([]string{api}, args...)...)
		done37[verb]++
		return out
	}
	tool := func(verb, key string, a any) string {
		t.Helper()
		out := s.must(key, a)
		done37[verb] += 10
		return out
	}
	var cliSlug string
	jsonTo(t, cli("create", "recipes", "create", "--name", tag+" cli"), &cliSlug)
	recipes = append(recipes, cliSlug)
	cli("list", "recipes", "list", "--search", tag)
	tool("list", "GET /api/recipes", map[string]any{"search": tag})
	cli("get", "recipes", "get", "--slug", cliSlug)
	tool("get", "GET /api/recipes/{slug}", map[string]any{"slug": cliSlug})
	var toolSlug string
	jsonTo(t, tool("create", "POST /api/recipes", map[string]any{"body": map[string]any{"name": tag + " tool"}}), &toolSlug)
	recipes = append(recipes, toolSlug)
	cli("patch", "recipes", "patch", "--slug", cliSlug, "--description", "patch cli")
	tool("patch", "PATCH /api/recipes/{slug}", map[string]any{"slug": cliSlug, "body": map[string]any{"description": "patch tool"}})
	cli("update", "recipes", "update", "--slug", cliSlug, "--name", tag+" cli", "--description", "update cli")
	tool("update", "PUT /api/recipes/{slug}", map[string]any{"slug": cliSlug, "body": map[string]any{"name": tag + " cli", "description": "update tool"}})
	bulk := func(desc string) string {
		b, _ := json.Marshal([]map[string]any{{"id": ids[recipes[0]], "slug": recipes[0], "name": tag + " dia 1", "description": desc}})
		return string(b)
	}
	cli("bulk-update", "recipes", "bulk-update", "--input", arquivo(t, bulk("bulk-update cli")))
	tool("bulk-update", "PUT /api/recipes", map[string]any{"body": json.RawMessage(bulk("bulk-update tool"))})
	cli("bulk-patch", "recipes", "bulk-patch", "--input", arquivo(t, bulk("bulk-patch cli")))
	tool("bulk-patch", "PATCH /api/recipes", map[string]any{"body": json.RawMessage(bulk("bulk-patch tool"))})
	if out := s.must("GET /api/recipes/{slug}", map[string]any{"slug": recipes[0]}); !strings.Contains(out, "bulk-patch tool") {
		t.Errorf("bulk-patch não alterou: %.200s", redact(out))
	}
	var sl struct{ ID string }
	jsonTo(t, s.must("POST /api/households/shopping/lists", map[string]any{"body": map[string]any{"name": tag}}), &sl)
	listID = sl.ID
	item := func(note string) string {
		var col struct {
			CreatedItems []struct{ ID string } `json:"createdItems"`
		}
		jsonTo(t, s.must("POST /api/households/shopping/items", map[string]any{"body": map[string]any{"shoppingListId": listID, "note": note}}), &col)
		if len(col.CreatedItems) != 1 {
			t.Fatalf("item de compra: %+v", col)
		}
		return col.CreatedItems[0].ID
	}
	cli("bulk-delete", "households", "shopping", "items", "bulk-delete", "--ids", item("cli"), "--yes")
	tool("bulk-delete", "DELETE /api/households/shopping/items", map[string]any{"ids": []string{item("tool")}})
	n := len(recipes)
	cli("delete", "recipes", "delete", "--slug", recipes[n-1], "--yes")
	tool("delete", "DELETE /api/recipes/{slug}", map[string]any{"slug": recipes[n-2]})
	recipes = recipes[:n-2]
	var vs []string
	for v := range verbs {
		vs = append(vs, v)
		if done37[v] != 11 {
			t.Errorf("verbo %s: amostra %d (esperava 1 pelo comando e 1 pela tool)", v, done37[v])
		}
	}
	sort.Strings(vs)
	t.Logf("verbos da spec: %v", vs)

	// 36: corpo inválido recusado sem requisição; logout com o servidor no
	// ar e sem variável: 401 do Mealie como erro.
	meio := count()
	_, body, isErr := s.call("POST /api/recipes", map[string]any{"body": map[string]any{"name": 5}})
	if !isErr || !strings.Contains(body, "body/name") {
		t.Errorf("corpo inválido: %v %.200s", isErr, redact(body))
	}
	if count() != meio {
		t.Error("corpo inválido mudou a contagem")
	}
	if meio != antes+7 {
		t.Errorf("contagem: %d antes, %d depois das 7 receitas", antes, meio)
	}
	runCmd(t, "api", "logout", api)
	if code, _, isErr := s.call("GET /api/recipes", map[string]any{"perPage": 1}); !isErr || code != 401 {
		t.Errorf("sem credencial: HTTP %d, erro %v", code, isErr)
	}

	// 01 e 03 no binário real: processo separado, credencial pela variável.
	bin := filepath.Join(t.TempDir(), "gh-openapi")
	build := exec.Command("go", "build", "-o", bin, "..")
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		t.Fatal(err)
	}
	proc := exec.Command(bin, "mcp", api)
	proc.Env = append(os.Environ(), env+"="+token)
	proc.Stderr = os.Stderr
	pcs, err := mcp.NewClient(&mcp.Implementation{Name: "e2e", Version: "1"}, nil).Connect(context.Background(), &mcp.CommandTransport{Command: proc}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer pcs.Close()
	ps := novaSessao(t, pcs, c)
	if len(ps.tools) != 288 {
		t.Errorf("processo separado: %d tools", len(ps.tools))
	}
	if code, _, isErr := ps.call("GET /api/recipes", map[string]any{"perPage": 1}); isErr || code != 200 {
		t.Errorf("processo separado: HTTP %d", code)
	}
}

func arquivo(t *testing.T, conteudo string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "corpo.json")
	if err := os.WriteFile(p, []byte(conteudo), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}
