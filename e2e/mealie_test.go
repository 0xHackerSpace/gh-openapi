//go:build e2e

// Package e2e testa a extensão contra um Mealie de teste (ver
// scripts/mealie-ci.sh).
package e2e

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/IanOliv/gh-openapi/cmd"
	"github.com/IanOliv/gh-openapi/internal/registry"
	"github.com/IanOliv/gh-openapi/internal/spec"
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
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "changeme@example.com") {
		t.Error("resposta sem o usuário de teste")
	}
}

func runCmd(t *testing.T, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	if err := cmd.Run(args, &out); err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	return out.String()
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
