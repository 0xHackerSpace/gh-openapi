//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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

// slugs tira os slugs de uma lista JSON de receitas, ordenados.
func slugs(t *testing.T, list string) []string {
	t.Helper()
	var items []struct{ Slug string }
	if err := json.Unmarshal([]byte(list), &items); err != nil {
		t.Fatalf("lista: %v: %.300s", err, redact(list))
	}
	var out []string
	for _, it := range items {
		out = append(out, it.Slug)
	}
	sort.Strings(out)
	return out
}

// TestPaginacaoNoMealie confere SPEC-005-01, 35, 36 e 37 contra o Mealie de
// teste: as mesmas receitas pelo comando gerado, pelo call e pela tool, com
// página pequena e a busca de todas as páginas.
func TestPaginacaoNoMealie(t *testing.T) {
	base, token := strings.TrimRight(os.Getenv("MEALIE_URL"), "/"), os.Getenv("MEALIE_TOKEN")
	if base == "" || token == "" {
		t.Fatal("defina MEALIE_URL e MEALIE_TOKEN")
	}
	const api, env = "e2e-pag", "GH_OPENAPI_TOKEN_E2E_PAG"
	cfg := t.TempDir()
	t.Setenv("GH_CONFIG_DIR", cfg)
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

	// 01: recipes list é paginável.
	if out := runCmd(t, api, "recipes", "list", "--help"); !strings.Contains(out, "Paginável: sim, pela próxima página em campo next; itens em items") {
		t.Errorf("recipes list não é paginável: %.500s", out)
	}
	// Formato real do next (D1), redigido.
	var first struct {
		Next *string `json:"next"`
	}
	jsonTo(t, runCmd(t, api, "recipes", "list", "--per-page", "1"), &first)
	if first.Next != nil {
		t.Logf("next do Mealie com perPage=1: %s", redact(*first.Next))
	}

	// Receitas de teste, apagadas no fim.
	prefix := fmt.Sprintf("teste-gh-openapi-pag-%d", time.Now().UnixNano()%1_000_000)
	var created []string
	t.Cleanup(func() {
		for _, slug := range created {
			if _, err := runErr(api, "recipes", "delete", "--slug", slug, "--yes"); err != nil {
				t.Errorf("apagar %s: %s", slug, redact(err.Error()))
			}
		}
	})
	for i := range 7 {
		var slug string
		jsonTo(t, runCmd(t, api, "recipes", "create", "--name", fmt.Sprintf("%s-%d", prefix, i+1)), &slug)
		created = append(created, slug)
	}
	var page struct{ Total int }
	jsonTo(t, runCmd(t, api, "recipes", "list", "--search", prefix, "--per-page", "50"), &page)
	if page.Total < 7 {
		t.Fatalf("total com o filtro: %d", page.Total)
	}

	// Binário em processo separado, para ler stdout, stderr e o código de
	// saída; credencial pela variável.
	bin := filepath.Join(t.TempDir(), "gh-openapi")
	build := exec.Command("go", "build", "-o", bin, "..")
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		t.Fatal(err)
	}
	cli := func(args ...string) (string, string, error) {
		t.Helper()
		c := exec.Command(bin, args...)
		c.Env = append(os.Environ(), "GH_CONFIG_DIR="+cfg, env+"="+token)
		var out, errb bytes.Buffer
		c.Stdout, c.Stderr = &out, &errb
		err := c.Run()
		if strings.Contains(out.String()+errb.String(), token) {
			t.Error("token na saída do binário")
		}
		return out.String(), errb.String(), err
	}

	// 35: comando gerado, call e tool com perPage=2 e o filtro.
	gerado, gerr, err := cli(api, "recipes", "list", "--per-page", "2", "--search", prefix, "--paginate")
	if err != nil {
		t.Fatalf("gerado: %v %s", err, redact(gerr))
	}
	t.Logf("resumo do gerado: %s", redact(strings.TrimSpace(gerr)))
	wantPages := (page.Total + 1) / 2
	if !strings.Contains(gerr, fmt.Sprintf("páginas: %d; itens: %d", wantPages, page.Total)) {
		t.Errorf("resumo: %s", redact(gerr))
	}
	call, cerr, err := cli("call", api, "GET /api/recipes", "-p", "perPage=2", "-p", "search="+prefix, "--paginate")
	if err != nil {
		t.Fatalf("call: %v %s", err, redact(cerr))
	}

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
		if err := <-done; err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("ServeMCP: %v", err)
		}
	})
	s := novaSessao(t, cs, c)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: s.byKey["GET /api/recipes"], Arguments: map[string]any{
		"perPage": 2, "search": prefix, "paginate": true}})
	if err != nil {
		t.Fatal(redact(err.Error()))
	}
	var text string
	for _, rc := range res.Content {
		if tc, ok := rc.(*mcp.TextContent); ok {
			text += tc.Text
		}
	}
	lines := strings.Split(text, "\n")
	if res.IsError || len(lines) < 2 || !strings.HasPrefix(lines[0], fmt.Sprintf("páginas: %d; itens: %d", wantPages, page.Total)) {
		t.Fatalf("tool: %v %.500s", res.IsError, redact(text))
	}
	g, cl, tl := slugs(t, gerado), slugs(t, call), slugs(t, lines[1])
	if fmt.Sprint(g) != fmt.Sprint(cl) || fmt.Sprint(g) != fmt.Sprint(tl) || len(g) != page.Total {
		t.Errorf("listas diferentes ou fora do total %d:\n%v\n%v\n%v", page.Total, g, cl, tl)
	}
	for _, slug := range created {
		if !strings.Contains(" "+strings.Join(g, " ")+" ", " "+slug+" ") {
			t.Errorf("a receita %s não veio", slug)
		}
	}

	// 36: teto de páginas menor que o necessário.
	out, errOut, err := cli(api, "recipes", "list", "--per-page", "2", "--search", prefix, "--paginate", "--max-pages", "2")
	if err != nil || len(slugs(t, out)) != 4 || !strings.Contains(errOut, "teto de 2 páginas") ||
		!strings.Contains(errOut, "para continuar: ") || !strings.Contains(errOut, "page=3") {
		t.Errorf("teto: %v %s", err, redact(errOut))
	}
	t.Logf("resumo do teto: %s", redact(strings.TrimSpace(errOut)))

	// --dry-run --paginate: uma requisição mostrada, nada enviado.
	out, _, err = cli(api, "recipes", "list", "--per-page", "2", "--paginate", "--dry-run")
	if err != nil || strings.Count(out, "GET ") != 1 || !strings.Contains(out, "seguiria as páginas") {
		t.Errorf("--dry-run: %v %s", err, redact(out))
	}
}
