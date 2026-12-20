//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/cmd"
	"github.com/0xHackerSpace/gh-openapi/internal/catalog"
	"github.com/0xHackerSpace/gh-openapi/internal/files"
	"github.com/0xHackerSpace/gh-openapi/internal/registry"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/zalando/go-keyring"
)

// pngAleatorio grava uma PNG 64x64 de cor aleatória.
func pngAleatorio(t *testing.T, path string) {
	t.Helper()
	var c [3]byte
	rand.Read(c[:])
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for x := range 64 {
		for y := range 64 {
			img.Set(x, y, color.RGBA{c[0], c[1], c[2], 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestUploadNoMealie confere SPEC-006-01 e 36 a 38 contra o Mealie de
// teste: troca a foto de uma receita e anexa um arquivo pelo comando
// gerado, pelo call e pela tool; a tool recusa caminho fora da pasta
// autorizada. Credencial só pela variável; nenhum chaveiro (mock).
func TestUploadNoMealie(t *testing.T) {
	base, token := strings.TrimRight(os.Getenv("MEALIE_URL"), "/"), os.Getenv("MEALIE_TOKEN")
	if base == "" || token == "" {
		t.Fatal("defina MEALIE_URL e MEALIE_TOKEN")
	}
	keyring.MockInit()
	const api, env = "e2e-up", "GH_OPENAPI_TOKEN_E2E_UP"
	t.Setenv("GH_CONFIG_DIR", t.TempDir())
	t.Setenv(env, token)
	runCmd(t, "api", "add", api, base+"/openapi.json")
	doc, _, _, err := registry.Resolve(api)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := catalog.Build(doc, nil)

	// 01: exatamente as 10 operações multipart da spec, nenhuma outra de upload.
	want := []string{
		"POST /api/admin/backups/upload", "POST /api/admin/debug/openai/{provider_id}", "POST /api/groups/migrations",
		"POST /api/recipes/create/ai", "POST /api/recipes/create/ai/stream", "POST /api/recipes/create/zip",
		"POST /api/recipes/{slug}/assets", "POST /api/users/{id}/image",
		"PUT /api/recipes/timeline/events/{item_id}/image", "PUT /api/recipes/{slug}/image",
	}
	var got []string
	words := map[string][]string{}
	for _, e := range c.Entries {
		key := e.Op.Method + " " + e.Op.Path
		words[key] = e.Words
		if e.Body.Upload() {
			got = append(got, key)
			if e.Body.Kind != catalog.BodyMultipart {
				t.Errorf("%s: %s, esperava multipart", key, e.Body.Kind)
			}
		}
	}
	sort.Strings(got)
	sort.Strings(want)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("operações de upload:\n%s\nesperava:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	gen := func(key string, args ...string) string {
		t.Helper()
		return runCmd(t, append(append([]string{api}, words[key]...), args...)...)
	}

	// Pasta autorizada com a foto e o anexo (com sentinela); fora dela,
	// outro arquivo e um link de dentro para ele.
	var r [6]byte
	rand.Read(r[:])
	sentinela := "SENTINELA-UP-" + hex.EncodeToString(r[:])
	base2 := t.TempDir()
	dir := filepath.Join(base2, "autorizada")
	os.MkdirAll(dir, 0o700)
	foto := filepath.Join(dir, "foto.png")
	pngAleatorio(t, foto)
	anexo := filepath.Join(dir, "anexo.txt")
	os.WriteFile(anexo, []byte(sentinela+"\n"), 0o600)
	fora := filepath.Join(base2, "fora.png")
	pngAleatorio(t, fora)
	os.Symlink(fora, filepath.Join(dir, "link.png"))

	// Receita de teste, apagada no fim.
	var slug string
	jsonTo(t, gen("POST /api/recipes", "--name", "teste-gh-openapi-up-"+hex.EncodeToString(r[:3])), &slug)
	t.Cleanup(func() {
		runErr(append(append([]string{api}, words["DELETE /api/recipes/{slug}"]...), "--slug", slug, "--yes")...)
	})
	type receita struct {
		Image  any
		Assets []struct{ Name, Icon, FileName string }
	}
	ler := func() receita {
		t.Helper()
		var rc receita
		jsonTo(t, gen("GET /api/recipes/{slug}", "--slug", slug), &rc)
		return rc
	}

	// Tool por ServeMCP em memória, com a pasta autorizada.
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
	var logged []string // tudo que o teste vê, para 38
	logged = append(logged, errw.String())

	// 36: troca a foto e anexa pelo gerado, pelo call e pela tool.
	const imgKey, assetKey = "PUT /api/recipes/{slug}/image", "POST /api/recipes/{slug}/assets"
	marca := ler().Image
	for _, via := range []string{"cli", "call", "tool"} {
		nome := "anexo-" + via
		switch via {
		case "cli":
			logged = append(logged, gen(imgKey, "--slug", slug, "--image", foto, "--extension", "png"))
			logged = append(logged, gen(assetKey, "--slug", slug, "--file", anexo, "--name", nome, "--icon", "mdi-file", "--extension", "txt"))
		case "call":
			logged = append(logged, runCmd(t, "call", api, imgKey, "-p", "slug="+slug, "-f", "image=@"+foto, "-f", "extension=png"))
			logged = append(logged, runCmd(t, "call", api, assetKey, "-p", "slug="+slug, "-f", "file=@"+anexo, "-f", "name="+nome, "-f", "icon=mdi-file", "-f", "extension=txt"))
		case "tool":
			logged = append(logged, s.must(imgKey, map[string]any{"slug": slug, "body": map[string]any{"image": "foto.png", "extension": "png"}}))
			logged = append(logged, s.must(assetKey, map[string]any{"slug": slug, "body": map[string]any{"file": "anexo.txt", "name": nome, "icon": "mdi-file", "extension": "txt"}}))
		}
		rc := ler()
		if fmt.Sprint(rc.Image) == fmt.Sprint(marca) {
			t.Errorf("%s: a marca da foto não mudou (%v)", via, rc.Image)
		}
		marca = rc.Image
		achou := false
		for _, a := range rc.Assets {
			if a.Name == nome && a.FileName == nome+".txt" {
				achou = true
			}
		}
		if !achou {
			t.Errorf("%s: anexo %s não aparece: %+v", via, nome, rc.Assets)
		}
	}

	// --dry-run do gerado: partes listadas, nada enviado, sem o conteúdo.
	out := gen(assetKey, "--slug", slug, "--file", anexo, "--name", "dry", "--icon", "mdi-file", "--extension", "txt", "--dry-run")
	logged = append(logged, out)
	if !strings.Contains(out, "campo file: arquivo "+anexo+", enviado como anexo.txt") || !strings.Contains(out, `campo name: texto "dry"`) {
		t.Errorf("--dry-run: %s", redact(out))
	}

	// 37: tool com caminho fora da pasta (absoluto e por link): mesmo erro,
	// nenhuma requisição (a marca da foto não muda).
	var first string
	for _, p := range []string{fora, "link.png"} {
		_, body, isErr := s.call(imgKey, map[string]any{"slug": slug, "body": map[string]any{"image": p, "extension": "png"}})
		logged = append(logged, body)
		if first == "" {
			first = body
		}
		if !isErr || body != first || !strings.Contains(body, "fora da pasta autorizada") {
			t.Errorf("%s: %v %s", p, isErr, redact(body))
		}
	}
	if fmt.Sprint(ler().Image) != fmt.Sprint(marca) {
		t.Error("caminho fora da pasta mudou a foto")
	}

	// 38: nada do que o teste viu tem o token ou o conteúdo do anexo.
	for _, l := range logged {
		if strings.Contains(l, token) || strings.Contains(l, sentinela) {
			t.Error("token ou conteúdo do anexo numa saída")
		}
	}
}
