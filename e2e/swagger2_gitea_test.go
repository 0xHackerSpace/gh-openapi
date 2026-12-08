//go:build e2e

package e2e

// Swagger 2.0 contra o Gitea descartável do CI (SPEC-007, decisão 1; ver
// scripts/gitea-ci.sh). O arquivo tem este nome para rodar depois dos
// testes do Mealie que usam o chaveiro real: keyring.MockInit troca o
// chaveiro do processo inteiro, e aqui ele é sempre o mock.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/IanOliv/gh-openapi/cmd"
	"github.com/IanOliv/gh-openapi/internal/catalog"
	"github.com/IanOliv/gh-openapi/internal/files"
	"github.com/IanOliv/gh-openapi/internal/registry"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/zalando/go-keyring"
)

const giteaUser = "gh-openapi-ci"

// gitea devolve a URL e o token do Gitea de teste.
func gitea(t *testing.T) (string, string) {
	t.Helper()
	base, token := strings.TrimRight(os.Getenv("GITEA_URL"), "/"), os.Getenv("GITEA_TOKEN")
	if base == "" || token == "" {
		t.Fatal("defina GITEA_URL e GITEA_TOKEN (scripts/gitea-ci.sh)")
	}
	return base, token
}

// redactGitea tira do texto o token do Gitea (puro e com o prefixo) antes
// de qualquer log.
func redactGitea(s string) string {
	if tok := os.Getenv("GITEA_TOKEN"); tok != "" {
		s = strings.ReplaceAll(s, tok, "***")
	}
	return redact(s)
}

// giteaHTTP faz uma requisição direta à API (limpeza e conferência), com o
// token no header.
func giteaHTTP(t *testing.T, method, url, header string) (int, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	if header != "" {
		req.Header.Set("Authorization", header)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(redactGitea(err.Error()))
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, b
}

// TestSondaGitea registra no log o que o plano da SPEC-007 precisa saber
// da spec e da API do Gitea (T01). Nunca o token nem a senha.
// Temporário: sai antes do merge.
func TestSondaGitea(t *testing.T) {
	base, token := gitea(t)
	t.Logf("sonda: imagem %s", os.Getenv("GITEA_IMAGE"))
	_, ver := giteaHTTP(t, "GET", base+"/api/v1/version", "")
	t.Logf("sonda: /api/v1/version = %s", strings.TrimSpace(string(ver)))
	code, raw := giteaHTTP(t, "GET", base+"/swagger.v1.json", "")
	t.Logf("sonda: GET /swagger.v1.json -> HTTP %d, %d bytes", code, len(raw))
	var d map[string]any
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatalf("sonda: spec não é JSON: %v", err)
	}
	for _, k := range []string{"swagger", "openapi", "host", "basePath", "schemes", "consumes", "produces", "security"} {
		t.Logf("sonda: %s = %v", k, d[k])
	}
	defs, _ := d["securityDefinitions"].(map[string]any)
	names := make([]string, 0, len(defs))
	for n := range defs {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		s, _ := defs[n].(map[string]any)
		t.Logf("sonda: securityDefinitions %s: type=%v in=%v name=%v", n, s["type"], s["in"], s["name"])
	}
	paths, _ := d["paths"].(map[string]any)
	responses, _ := d["responses"].(map[string]any)
	op := func(path, method string) map[string]any {
		p, _ := paths[path].(map[string]any)
		o, _ := p[method].(map[string]any)
		return o
	}
	resolve := func(r any) map[string]any {
		m, _ := r.(map[string]any)
		if ref, ok := m["$ref"].(string); ok {
			m, _ = responses[strings.TrimPrefix(ref, "#/responses/")].(map[string]any)
		}
		return m
	}
	list := op("/user/repos", "get")
	r200 := resolve(list["responses"].(map[string]any)["200"])
	headers, _ := r200["headers"].(map[string]any)
	_, link := headers["Link"]
	t.Logf("sonda: GET /user/repos 200 declara Link em headers: %v (headers: %v); schema: %v", link, headers, r200["schema"])
	t.Logf("sonda: GET /user/repos parâmetros: %v", list["parameters"])
	assets := op("/repos/{owner}/{repo}/releases/{id}/assets", "post")
	t.Logf("sonda: POST .../assets consumes=%v", assets["consumes"])
	for _, p := range assets["parameters"].([]any) {
		m := p.(map[string]any)
		t.Logf("sonda: POST .../assets parâmetro name=%v in=%v type=%v required=%v", m["name"], m["in"], m["type"], m["required"])
	}
	for _, h := range []string{"token " + token, "Bearer " + token} {
		code, _ := giteaHTTP(t, "GET", base+"/api/v1/user", h)
		t.Logf("sonda: GET /api/v1/user com Authorization: %s *** -> HTTP %d", strings.Fields(h)[0], code)
	}
	code, _ = giteaHTTP(t, "GET", base+"/api/v1/user/repos?limit=1", "token "+token)
	t.Logf("sonda: GET /api/v1/user/repos?limit=1 -> HTTP %d", code)

	// Como a extensão lê a spec.
	t.Setenv("GH_CONFIG_DIR", t.TempDir())
	keyring.MockInit()
	out := runCmd(t, "api", "add", "sonda", base+"/swagger.v1.json")
	t.Logf("sonda: api add:\n%s", redactGitea(out))
	for _, id := range []string{"GET /user/repos", "POST /repos/{owner}/{repo}/releases/{id}/assets", "POST /user/repos"} {
		t.Logf("sonda: show %s:\n%s", id, redactGitea(runCmd(t, "show", "sonda", id)))
	}
}

// TestSwagger2NoGitea confere SPEC-007-01, 02, 07, 36 e 37 contra o Gitea
// de teste: registra pela URL da spec, faz login pela entrada padrão e,
// pelo comando gerado, pelo call e pela tool, cria um repositório, uma
// release, envia um anexo formData e apaga o que criou.
//
// A listagem com --paginate (36) não está aqui: a spec do Gitea não declara
// o header Link na resposta de GET /user/repos, então a regra da SPEC-005
// não a vê como paginável (T01 bloqueada; decisão do dono pendente).
func TestSwagger2NoGitea(t *testing.T) {
	base, token := gitea(t)
	keyring.MockInit() // nunca o chaveiro real, nem o do runner
	const api, env = "e2e-gitea", "GH_OPENAPI_TOKEN_E2E_GITEA"
	t.Setenv("GH_CONFIG_DIR", t.TempDir())
	t.Setenv(env, "")
	var r [6]byte
	rand.Read(r[:])
	suf := hex.EncodeToString(r[:])
	sentinela := "SENTINELA-GITEA-" + suf
	var logged []string
	check := func(s string) string {
		logged = append(logged, s)
		return s
	}

	// 01, 02, 07: pela URL, versão publicada, base da origem + basePath.
	out := check(runCmd(t, "api", "add", api, base+"/swagger.v1.json"))
	if !strings.Contains(out, "swagger 2.0") || !strings.Contains(out, base+"/api/v1 (origem)") || strings.Contains(out, "3.0.3") {
		t.Fatalf("api add: %s", redactGitea(out))
	}
	// Login pela entrada padrão: o header Authorization do Gitea leva o
	// prefixo "token" no valor (apiKey em header, valor puro).
	f, err := os.CreateTemp(t.TempDir(), "token")
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("token " + token + "\n")
	f.Seek(0, io.SeekStart)
	old := os.Stdin
	os.Stdin = f
	out = runCmd(t, "api", "login", api, "--scheme", "AuthorizationHeaderToken")
	os.Stdin = old
	f.Close()
	check(out)
	t.Cleanup(func() { runErr("api", "logout", api) })

	doc, _, _, err := registry.Resolve(api)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := catalog.Build(doc, nil)
	words := map[string][]string{}
	for _, e := range c.Entries {
		words[e.Op.Method+" "+e.Op.Path] = e.Words
	}
	gen := func(key string, args ...string) string {
		t.Helper()
		if words[key] == nil {
			t.Fatalf("operação %s não existe na spec do Gitea", key)
		}
		return check(runCmd(t, append(append([]string{api}, words[key]...), args...)...))
	}

	dir := t.TempDir()
	dirs, err := files.NewDirs([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	defer dirs.Close()
	st, ct := mcp.NewInMemoryTransports()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	var errw bytes.Buffer
	go func() { done <- cmd.ServeMCP(ctx, api, st, &errw, dirs) }()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "e2e", Version: "1"}, nil).Connect(context.Background(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cs.Close()
		cancel()
		<-done
	})
	s := novaSessao(t, cs, c)

	const (
		createRepo   = "POST /user/repos"
		createRel    = "POST /repos/{owner}/{repo}/releases"
		createAsset  = "POST /repos/{owner}/{repo}/releases/{id}/assets"
		listAssets   = "GET /repos/{owner}/{repo}/releases/{id}/assets"
		listRepos    = "GET /user/repos"
		deleteRepo   = "DELETE /repos/{owner}/{repo}"
		repoPrefixo  = "teste-gh-openapi-"
		releaseTagV1 = "v1.0.0"
	)
	var repos []string
	t.Cleanup(func() {
		for _, name := range repos {
			giteaHTTP(t, "DELETE", base+"/api/v1/repos/"+giteaUser+"/"+name, "token "+token)
		}
	})

	type objeto struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	for _, via := range []string{"cli", "call", "tool"} {
		repo := repoPrefixo + via + "-" + suf
		anexo := "anexo-" + via + ".txt"
		if err := os.WriteFile(filepath.Join(dir, anexo), []byte(sentinela+"-"+via), 0o600); err != nil {
			t.Fatal(err)
		}
		repos = append(repos, repo)
		var rp, rel objeto
		var assets []objeto
		switch via {
		case "cli":
			jsonTo(t, gen(createRepo, "--name", repo, "--auto-init"), &rp)
			jsonTo(t, gen(createRel, "--owner", giteaUser, "--repo", repo, "--tag-name", releaseTagV1, "--name", releaseTagV1), &rel)
			gen(createAsset, "--owner", giteaUser, "--repo", repo, "--id", fmt.Sprint(rel.ID), "--attachment", filepath.Join(dir, anexo))
			jsonTo(t, gen(listAssets, "--owner", giteaUser, "--repo", repo, "--id", fmt.Sprint(rel.ID)), &assets)
		case "call":
			jsonTo(t, check(runCmd(t, "call", api, createRepo, "-f", "name="+repo, "-f", "auto_init=true")), &rp)
			jsonTo(t, check(runCmd(t, "call", api, createRel, "-p", "owner="+giteaUser, "-p", "repo="+repo, "-f", "tag_name="+releaseTagV1, "-f", "name="+releaseTagV1)), &rel)
			check(runCmd(t, "call", api, createAsset, "-p", "owner="+giteaUser, "-p", "repo="+repo, "-p", fmt.Sprintf("id=%d", rel.ID), "-f", "attachment=@"+filepath.Join(dir, anexo)))
			jsonTo(t, check(runCmd(t, "call", api, listAssets, "-p", "owner="+giteaUser, "-p", "repo="+repo, "-p", fmt.Sprintf("id=%d", rel.ID))), &assets)
		case "tool":
			jsonTo(t, check(s.must(createRepo, map[string]any{"body": map[string]any{"name": repo, "auto_init": true}})), &rp)
			jsonTo(t, check(s.must(createRel, map[string]any{"owner": giteaUser, "repo": repo, "body": map[string]any{"tag_name": releaseTagV1, "name": releaseTagV1}})), &rel)
			check(s.must(createAsset, map[string]any{"owner": giteaUser, "repo": repo, "id": rel.ID, "body": map[string]any{"attachment": anexo}}))
			jsonTo(t, check(s.must(listAssets, map[string]any{"owner": giteaUser, "repo": repo, "id": rel.ID})), &assets)
		}
		if rp.Name != repo || rel.ID == 0 {
			t.Fatalf("%s: repositório %q, release %d", via, rp.Name, rel.ID)
		}
		if len(assets) != 1 || assets[0].Name != anexo {
			t.Errorf("%s: anexos %+v, esperava %s", via, assets, anexo)
		}
	}

	// Listagem (sem --paginate; ver o comentário do teste): os três aparecem.
	var all []objeto
	jsonTo(t, gen(listRepos, "--limit", "50"), &all)
	achou := 0
	for _, r := range all {
		for _, name := range repos {
			if r.Name == name {
				achou++
			}
		}
	}
	if achou != len(repos) {
		t.Errorf("listagem: %d de %d repositórios", achou, len(repos))
	}

	// Apaga cada um pela interface que o criou; depois, 404.
	for i, via := range []string{"cli", "call", "tool"} {
		repo := repos[i]
		switch via {
		case "cli":
			gen(deleteRepo, "--owner", giteaUser, "--repo", repo, "--yes")
		case "call":
			check(runCmd(t, "call", api, deleteRepo, "-p", "owner="+giteaUser, "-p", "repo="+repo, "--yes"))
		case "tool":
			check(s.must(deleteRepo, map[string]any{"owner": giteaUser, "repo": repo}))
		}
		if code, _ := giteaHTTP(t, "GET", base+"/api/v1/repos/"+giteaUser+"/"+repo, "token "+token); code != http.StatusNotFound {
			t.Errorf("%s: %s depois de apagar: HTTP %d", via, repo, code)
		}
	}

	// 37: nada do que o teste viu tem o token ou o conteúdo dos anexos.
	logged = append(logged, errw.String())
	for _, l := range logged {
		if strings.Contains(l, token) || strings.Contains(l, sentinela) {
			t.Error("token ou conteúdo de anexo numa saída")
		}
	}
}
