//go:build e2e

// Package e2e testa a extensão contra um Mealie de teste (ver
// scripts/mealie-ci.sh).
package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/cmd"
	"github.com/0xHackerSpace/gh-openapi/internal/catalog"
	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/0xHackerSpace/gh-openapi/internal/registry"
	"github.com/0xHackerSpace/gh-openapi/internal/spec"
)

func TestChamadaAutenticadaNoMealie(t *testing.T) {
	url, token := os.Getenv("MEALIE_URL"), os.Getenv("MEALIE_TOKEN")
	if url == "" || token == "" {
		t.Fatal("defina MEALIE_URL e MEALIE_TOKEN")
	}
	// spec mínima: a do próprio Mealie é 3.1, que só abre a partir da fatia 1
	var out bytes.Buffer
	err := cmd.Run([]string{"call", "testdata/mealie-min.yaml", "whoami",
		"--server", url, "-H", "Authorization: Bearer " + token}, &out)
	if err != nil {
		t.Fatal(redact(err.Error()))
	}
	if !strings.Contains(out.String(), "changeme@example.com") {
		t.Error("resposta sem o usuário de teste")
	}
}

func runCmd(t *testing.T, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	if err := cmd.Run(args, &out); err != nil {
		t.Fatal(redact(fmt.Sprintf("%v: %v", args, err)))
	}
	return out.String()
}

// redact tira os tokens e a senha de teste (Mealie e Gitea) e os valores
// guardados por hide de mensagens que vão para o log (make e2e roda com -v;
// os argumentos podem ter -H "Authorization: Bearer ...").
func redact(s string) string {
	for _, env := range []string{"MEALIE_TOKEN", "GITEA_TOKEN", "MEALIE_PASSWORD"} {
		if tok := os.Getenv(env); tok != "" {
			s = strings.ReplaceAll(s, tok, "***")
		}
	}
	hidden.Lock()
	defer hidden.Unlock()
	for _, v := range hidden.vs {
		s = strings.ReplaceAll(s, v, "***")
	}
	return s
}

// hidden são os segredos obtidos durante o teste (ex.: o token de sessão
// do Mealie, SPEC-017-51), guardados por hide logo que lidos.
var hidden struct {
	sync.Mutex
	vs []string
}

func hide(v string) {
	if v == "" {
		return
	}
	hidden.Lock()
	defer hidden.Unlock()
	hidden.vs = append(hidden.vs, v)
}

// TestRegistroDoMealie confere SPEC-001-01, 02, 03, 13, 14 e 27 contra a
// spec publicada pelo Mealie de teste.
func TestRegistroDoMealie(t *testing.T) {
	base := strings.TrimRight(os.Getenv("MEALIE_URL"), "/")
	if base == "" {
		t.Fatal("defina MEALIE_URL")
	}
	t.Setenv("GH_CONFIG_DIR", t.TempDir())
	specURL := base + "/openapi.json"

	runCmd(t, "api", "add", "mealie", specURL)
	byName := runCmd(t, "list", "mealie")
	if n := len(strings.Split(strings.TrimSpace(byName), "\n")); n != 288 {
		t.Errorf("list mealie: %d operações, esperava 288", n)
	}
	if byURL := runCmd(t, "list", specURL); byURL != byName {
		t.Error("list por nome difere de list pela URL")
	}
	if out := runCmd(t, "call", "mealie", "get_app_info_api_app_about_get", "--dry-run"); !strings.HasPrefix(out, "GET "+base+"/api/app/about") {
		t.Errorf("dry-run pelo nome: %q", out)
	}

	doc, _, _, err := registry.Resolve("mealie")
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range spec.Operations(doc) {
		runCmd(t, "show", "mealie", o.ID)
		for _, p := range o.Params {
			if p.Value.Schema != nil && spec.TypeName(p.Value.Schema) == "" {
				t.Errorf("%s: parâmetro %s com tipo vazio", o.ID, p.Value.Name)
			}
		}
	}

	// Cópia local da spec: não tem servers, então call usa --server.
	resp, err := http.Get(specURL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	copia := filepath.Join(t.TempDir(), "mealie.json")
	if err := os.WriteFile(copia, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if runCmd(t, "list", copia) != byName {
		t.Error("list da cópia local difere")
	}
	runCmd(t, "show", copia, "get_app_info_api_app_about_get")
	if out := runCmd(t, "call", copia, "get_app_info_api_app_about_get", "--server", base, "--dry-run"); !strings.HasPrefix(out, "GET "+base+"/api/app/about") {
		t.Errorf("dry-run da cópia: %q", out)
	}
}

func runErr(args ...string) (string, error) {
	var out bytes.Buffer
	err := cmd.Run(args, &out)
	return out.String(), err
}

// TestComandosGeradosNoMealie confere SPEC-002-01, 07, 08, 11, 12, 15, 25,
// 39 a 44 contra a spec e o Mealie de teste. Se os nomes da v3.32.0
// divergirem da nightly medida na spec, corrigir as asserções, não a regra.
func TestComandosGeradosNoMealie(t *testing.T) {
	base, token := strings.TrimRight(os.Getenv("MEALIE_URL"), "/"), os.Getenv("MEALIE_TOKEN")
	if base == "" || token == "" {
		t.Fatal("defina MEALIE_URL e MEALIE_TOKEN")
	}
	t.Setenv("GH_CONFIG_DIR", t.TempDir())
	runCmd(t, "api", "add", "mealie", base+"/openapi.json")
	auth := []string{"-H", "Authorization: Bearer " + token}

	// 1. Nomes sobre a spec real.
	doc, _, _, err := registry.Resolve("mealie")
	if err != nil {
		t.Fatal(err)
	}
	c, _ := catalog.Build(doc, nil)
	if len(c.Entries) != 288 {
		t.Errorf("%d operações, esperava 288", len(c.Entries))
	}
	byKey := map[string]string{}
	tools := map[string]bool{}
	var bulk []string
	for _, e := range c.Entries {
		k := e.Op.Method + " " + e.Op.Path
		byKey[k] = e.Name()
		if tools[catalog.ToolName(e.Words)] {
			t.Errorf("forma MCP repetida: %s", e.Name())
		}
		tools[catalog.ToolName(e.Words)] = true
		if got, rest := c.Find(e.Words); got != e || len(rest) != 0 {
			t.Errorf("Find(%s) não devolve %s", e.Name(), k)
		}
		if e.Words[0] == "api" {
			t.Errorf("nome com o prefixo api: %s", e.Name())
		}
		if strings.HasPrefix(e.Words[len(e.Words)-1], "bulk-") {
			bulk = append(bulk, k)
		}
	}
	wantBulk := []string{"PUT /api/recipes", "PATCH /api/recipes", "PUT /api/households/cookbooks",
		"PUT /api/households/shopping/items", "DELETE /api/households/shopping/items"}
	if len(bulk) != len(wantBulk) {
		t.Errorf("bulk-*: %v, esperava %v", bulk, wantBulk)
	}
	for _, k := range wantBulk {
		if !strings.Contains(byKey[k], "bulk-") {
			t.Errorf("%s: %q, esperava bulk-*", k, byKey[k])
		}
	}
	for k, want := range map[string]string{
		"GET /api/app/about":              "app about get",
		"GET /api/recipes":                "recipes list",
		"POST /api/recipes":               "recipes create",
		"GET /api/recipes/exports":        "recipes exports get",
		"GET /api/recipes/{slug}/exports": "recipes exports get-by-slug",
	} {
		if byKey[k] != want {
			t.Errorf("%s: %q, esperava %q", k, byKey[k], want)
		}
	}
	for _, par := range [][2]string{
		{"POST /api/groups/ai-providers/providers/test", "POST /api/groups/ai-providers/providers/{provider_id}/test"},
		{"POST /api/households/shopping/lists/{item_id}/recipe", "POST /api/households/shopping/lists/{item_id}/recipe/{recipe_id}"},
		{"GET /api/recipes/exports", "GET /api/recipes/{slug}/exports"},
	} {
		if byKey[par[0]] == "" || byKey[par[1]] == "" || byKey[par[0]] == byKey[par[1]] {
			t.Errorf("par de colisão: %q e %q", byKey[par[0]], byKey[par[1]])
		}
	}
	if e, rest := c.Find([]string{"recipes", "create"}); e == nil || len(rest) != 0 {
		t.Error("recipes create não existe")
	}
	url := false
	for _, ch := range c.Children([]string{"recipes", "create"}) {
		url = url || ch.Word == "url"
	}
	if !url {
		t.Error("recipes create url não existe")
	}

	// 2. CLI.
	if out := runCmd(t, "mealie", "recipes", "list", "--dry-run"); !strings.HasPrefix(out, "GET "+base+"/api/recipes") {
		t.Errorf("recipes list --dry-run: %q", out)
	}
	if out := runCmd(t, "mealie", "recipes", "update", "--help"); !strings.Contains(out, "-f slug=VALUE") {
		t.Errorf("ajuda de recipes update sem slug por -f:\n%s", out)
	}

	// 3. Fluxo: criar, listar, ler, alterar e apagar só por comandos gerados.
	count := func() int {
		out := runCmd(t, append([]string{"mealie", "recipes", "list", "--per-page", "1"}, auth...)...)
		var page struct{ Total int }
		if err := json.Unmarshal([]byte(out), &page); err != nil {
			t.Fatalf("recipes list: %v\n%s", err, out)
		}
		return page.Total
	}
	antes := count()
	if out, err := runErr(append([]string{"mealie", "recipes", "create"}, auth...)...); err == nil {
		t.Errorf("create sem --name aceito: %q", out)
	}
	if count() != antes {
		t.Error("create recusado mudou a contagem")
	}
	name := fmt.Sprintf("e2e gh-openapi %d", os.Getpid())
	var slug string
	out := runCmd(t, append([]string{"mealie", "recipes", "create", "--name", name}, auth...)...)
	if err := json.Unmarshal([]byte(out), &slug); err != nil || slug == "" {
		t.Fatalf("create: %q %v", out, err)
	}
	if out := runCmd(t, append([]string{"mealie", "recipes", "list", "--search", name}, auth...)...); !strings.Contains(out, slug) {
		t.Errorf("list não achou %s", slug)
	}
	if out := runCmd(t, append([]string{"mealie", "recipes", "get", "--slug", slug}, auth...)...); !strings.Contains(out, name) {
		t.Errorf("get: %q", out)
	}
	runCmd(t, append([]string{"mealie", "recipes", "patch", "--slug", slug, "--description", "alterada pelo e2e"}, auth...)...)
	if out := runCmd(t, append([]string{"mealie", "recipes", "get", "--slug", slug}, auth...)...); !strings.Contains(out, "alterada pelo e2e") {
		t.Errorf("patch não alterou: %q", out)
	}
	if _, err := runErr(append([]string{"mealie", "recipes", "delete", "--slug", slug}, auth...)...); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Errorf("delete sem --yes: %v", err)
	}
	runCmd(t, append([]string{"mealie", "recipes", "get", "--slug", slug}, auth...)...)
	runCmd(t, append([]string{"mealie", "recipes", "delete", "--slug", slug, "--yes"}, auth...)...)
	if _, err := runErr(append([]string{"mealie", "recipes", "get", "--slug", slug}, auth...)...); err == nil || !strings.Contains(err.Error(), "HTTP 404") {
		t.Errorf("get depois do delete: %v", err)
	}
}

// TestLoginNoMealie confere SPEC-003-37 e 38: login pela entrada padrão e
// fluxo sem -H; depois a variável no lugar do chaveiro e 401 sem nenhum.
// Usa o nome e2e-login para não tocar credencial de outra API de quem roda.
func TestLoginNoMealie(t *testing.T) {
	base, token := strings.TrimRight(os.Getenv("MEALIE_URL"), "/"), os.Getenv("MEALIE_TOKEN")
	if base == "" || token == "" {
		t.Fatal("defina MEALIE_URL e MEALIE_TOKEN")
	}
	const api, env = "e2e-login", "GH_OPENAPI_TOKEN_E2E_LOGIN"
	t.Setenv("GH_CONFIG_DIR", t.TempDir())
	t.Setenv(env, "")
	chaveiroE2E(t)
	runCmd(t, "api", "add", api, base+"/openapi.json")
	t.Cleanup(func() { runErr("api", "logout", api) })

	// Primeira conferência do esquema do Mealie na v3.32.0 (SPEC-003-12).
	doc, _, _, err := registry.Resolve(api)
	if err != nil {
		t.Fatal(err)
	}
	sendable, refused := credential.Schemes(doc)
	if len(sendable) != 1 || sendable[0].Kind != credential.Bearer {
		t.Fatalf("esquemas do Mealie: %+v, recusados %v; revisar SPEC-003-12 e 37", sendable, refused)
	}
	op, err := spec.Find(doc, "GET /api/recipes")
	if err != nil {
		t.Fatal(err)
	}
	if !credential.Requires(doc, op.Op, sendable[0]) {
		t.Fatal("o Mealie não declara security em GET /api/recipes: parar e levar ao especialista-openapi (T15)")
	}

	// Login pela entrada padrão (o mesmo processo lê os.Stdin na hora).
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
	if strings.Contains(out, token) || !strings.Contains(out, "pinned to") {
		t.Errorf("saída do login: %q", redact(out))
	}

	// 37: criar, listar e apagar sem -H.
	name := fmt.Sprintf("e2e login gh-openapi %d", os.Getpid())
	var slug string
	out = runCmd(t, api, "recipes", "create", "--name", name)
	if err := json.Unmarshal([]byte(out), &slug); err != nil || slug == "" {
		t.Fatalf("create: %q %v", out, err)
	}
	if out := runCmd(t, api, "recipes", "list", "--search", name); !strings.Contains(out, slug) {
		t.Errorf("list não achou %s", slug)
	}
	runCmd(t, api, "recipes", "delete", "--slug", slug, "--yes")

	// 38: logout; a variável autentica; sem nenhum, 401.
	runCmd(t, "api", "logout", api)
	t.Setenv(env, token)
	runCmd(t, api, "recipes", "list", "--per-page", "1")
	t.Setenv(env, "")
	if _, err := runErr(api, "recipes", "list", "--per-page", "1"); err == nil || !strings.Contains(err.Error(), "HTTP 401") {
		t.Errorf("sem credencial: %v", err) // erro sem o token: só o status HTTP
	}
}
