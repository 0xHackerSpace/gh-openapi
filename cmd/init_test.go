package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/registry"
)

func TestInitCaminhoInformadoPassaPeloRegistroEList(t *testing.T) {
	isolate(t)
	p := filepath.Join(t.TempDir(), "api.yaml")
	out := mustRun(t, "init", p, "--title", "Minha API", "--server", "https://x.test/v1")
	if !strings.Contains(out, "gh openapi list "+p) || !strings.Contains(out, "api add <name> "+p) {
		t.Errorf("próximo passo ausente: %q", out)
	}
	// mesma leitura e validação do api add: sem avisos e uma operação
	e, warnings, total, err := registry.Prepare("minha", p, "")
	if err != nil || len(warnings) != 0 || total != 0 || e.Operations != 1 {
		t.Fatalf("Prepare: %v %v %d", err, warnings, total)
	}
	if e.OpenAPI != "3.1.0" || e.Title != "Minha API" || e.APIVersion != "0.1.0" || e.Base != "https://x.test/v1" {
		t.Errorf("entry = %+v", e)
	}
	if l := mustRun(t, "list", p); !strings.Contains(l, "listItems") || !strings.Contains(l, "/items") {
		t.Errorf("list = %q", l)
	}
	mustRun(t, "api", "add", "minha", p)
	if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o644 {
		t.Errorf("perm = %v", fi.Mode().Perm())
	}
}

func TestInitCaminhoPadrao(t *testing.T) {
	isolate(t)
	t.Chdir(t.TempDir())
	out := mustRun(t, "init")
	if !strings.Contains(out, "gh openapi list ./openapi.yaml") || !strings.Contains(out, "api add <name> ./openapi.yaml") {
		t.Errorf("saída = %q", out)
	}
	e, _, _, err := registry.Prepare("padrao", "openapi.yaml", "")
	if err != nil || e.Title != "My API" || e.Base != "https://api.example.com" {
		t.Fatalf("%+v %v", e, err)
	}
}

func TestInitNaoSobrescreveSemForce(t *testing.T) {
	isolate(t)
	p := filepath.Join(t.TempDir(), "openapi.yaml")
	os.WriteFile(p, []byte("meu"), 0o644)
	out, err := run(t, "init", p)
	if err == nil || !strings.Contains(err.Error(), "already exists") || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("err = %v\n%s", err, out)
	}
	if b, _ := os.ReadFile(p); string(b) != "meu" {
		t.Errorf("arquivo alterado: %q", b)
	}
	mustRun(t, "init", p, "--force", "--title", "Nova")
	if _, _, _, err := registry.Prepare("x", p, ""); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); !strings.Contains(string(b), "Nova") {
		t.Errorf("não sobrescreveu: %q", b)
	}
	if m, _ := filepath.Glob(filepath.Join(filepath.Dir(p), ".*.tmp")); len(m) != 0 {
		t.Errorf("temporário sobrou: %v", m)
	}
}

func TestInitServerInvalido(t *testing.T) {
	isolate(t)
	for _, s := range []string{"api.example.com", "/relativo", "ftp://x.test", "https://u:p@x.test"} {
		p := filepath.Join(t.TempDir(), "o.yaml")
		_, err := run(t, "init", p, "--server", s)
		if err == nil || !strings.Contains(err.Error(), "--server") {
			t.Errorf("%q: err = %v", s, err)
		}
		if _, e := os.Stat(p); e == nil {
			t.Errorf("%q: arquivo criado", s)
		}
	}
}

func TestInitTituloComCaracteresEspeciais(t *testing.T) {
	isolate(t)
	for _, title := range []string{`Say "hi": ok`, "a: b # c", "- x", "'q'", "123", "yes", "multi\nlinha"} {
		p := filepath.Join(t.TempDir(), "o.yaml")
		mustRun(t, "init", p, "--title", title)
		e, _, _, err := registry.Prepare("t", p, "")
		if err != nil || e.Title != title {
			t.Errorf("%q: %+v %v", title, e, err)
		}
	}
	if _, err := run(t, "init", filepath.Join(t.TempDir(), "o.yaml"), "--title", " "); err == nil {
		t.Error("título vazio aceito")
	}
}

func TestInitNomeReservado(t *testing.T) {
	isolate(t)
	if _, err := run(t, "api", "add", "init", "../testdata/petstore.yaml"); err == nil || !strings.Contains(err.Error(), "reserved") {
		t.Errorf("err = %v", err)
	}
}

func TestInitHelp(t *testing.T) {
	out := mustRun(t, "init", "--help")
	if !strings.Contains(out, "--force") || !strings.Contains(out, "openapi.yaml") {
		t.Errorf("help = %q", out)
	}
}

func TestInitArgumentosDemais(t *testing.T) {
	isolate(t)
	if _, err := run(t, "init", "a.yaml", "b.yaml"); err == nil || !strings.Contains(err.Error(), "usage") {
		t.Errorf("err = %v", err)
	}
}
