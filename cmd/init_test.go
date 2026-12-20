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
	// mesma leitura e validação do api add: sem avisos e duas operações
	e, warnings, total, err := registry.Prepare("minha", p, "")
	if err != nil || len(warnings) != 0 || total != 0 || e.Operations != 2 {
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

// SPEC-009-16 a 20: components de exemplo e --component.
func TestInitComponentPadraoEmDoisComponents(t *testing.T) {
	isolate(t)
	d := t.TempDir()
	p := filepath.Join(d, "o.yaml")
	mustRun(t, "init", p, "--component", "pet", "--component", "Owner")
	e, warnings, _, err := registry.Prepare("z", p, "")
	if err != nil || len(warnings) != 0 || e.Operations != 4 {
		t.Fatalf("Prepare: %+v %v %v", e, warnings, err)
	}
	l := mustRun(t, "list", p)
	for _, w := range []string{"listPets", "createPet", "/pets", "listOwners", "createOwner", "/owners"} {
		if !strings.Contains(l, w) {
			t.Errorf("list sem %q: %s", w, l)
		}
	}
	if strings.Contains(l, "Item") {
		t.Errorf("Item padrão sobrou: %s", l)
	}
	// $ref resolvido: campos do corpo viram flags e o obrigatório é validado
	mustRun(t, "api", "add", "z", p)
	if h := mustRun(t, "z", "pets", "create", "--help"); !strings.Contains(h, "--name") || !strings.Contains(h, "--price") {
		t.Errorf("help sem flags dos campos: %s", h)
	}
	if out := mustRun(t, "z", "pets", "create", "--name", "rex", "--price", "3", "--dry-run"); !strings.Contains(out, `"name"`) {
		t.Errorf("dry-run: %s", out)
	}
	if _, err := run(t, "z", "pets", "create", "--price", "3", "--dry-run"); err == nil || !strings.Contains(err.Error(), "name") {
		t.Errorf("obrigatório ausente aceito: %v", err)
	}
	if _, err := run(t, "z", "pets", "create", "--name", "a", "--price", "-1", "--dry-run"); err == nil {
		t.Error("minimum violado aceito")
	}
}

func TestInitTemplatePadraoTemItem(t *testing.T) {
	isolate(t)
	p := filepath.Join(t.TempDir(), "o.yaml")
	mustRun(t, "init", p)
	l := mustRun(t, "list", p)
	if !strings.Contains(l, "listItems") || !strings.Contains(l, "createItem") {
		t.Errorf("list = %s", l)
	}
	if b, _ := os.ReadFile(p); !strings.Contains(string(b), "$ref: '#/components/schemas/Item'") {
		t.Errorf("sem $ref:\n%s", b)
	}
}

func TestInitComponentInvalidoOuRepetido(t *testing.T) {
	isolate(t)
	for _, c := range [][]string{{"1a"}, {"a-b"}, {""}, {"a b"}, {"Pet", "pet"}, {"Pet", "Pet"}} {
		p := filepath.Join(t.TempDir(), "o.yaml")
		args := []string{"init", p}
		for _, n := range c {
			args = append(args, "--component", n)
		}
		if _, err := run(t, args...); err == nil || !strings.Contains(err.Error(), "--component") {
			t.Errorf("%q: err = %v", c, err)
		}
		if _, e := os.Stat(p); e == nil {
			t.Errorf("%q: arquivo criado", c)
		}
	}
}
