package registry

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/spec"
)

const specVars = `openapi: 3.0.3
info: {title: V, version: "1"}
servers:
  - url: "https://{region}.example.com/{v}"
    variables:
      region: {default: eu, enum: [eu, us]}
      v: {default: v1}
  - url: "https://b.example.com/{x}"
    variables:
      x: {default: ""}
  - url: "/rel/{x}"
    variables:
      x: {default: r}
paths: {}
`

func specFile(t *testing.T, body string) string {
	t.Helper()
	f := filepath.Join(t.TempDir(), "s.yaml")
	if err := os.WriteFile(f, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return f
}

// SPEC-011-02, 04, 05, 09, 13, 14: a escolha no registro.
func TestPrepareComEscolha(t *testing.T) {
	isolate(t)
	f := specFile(t, specVars)
	cases := []struct {
		c    spec.ServerChoice
		base string
		item int
		err  string
	}{
		{spec.ServerChoice{}, "https://eu.example.com/v1", 1, ""},
		{spec.ServerChoice{Vars: map[string]string{"region": "us"}}, "https://us.example.com/v1", 1, ""},
		{spec.ServerChoice{Item: 2, Vars: map[string]string{"x": "y"}}, "https://b.example.com/y", 2, ""},
		{spec.ServerChoice{Item: 2}, "", 0, "without a default"},
		{spec.ServerChoice{Item: 3}, "", 0, "does not declare an absolute server"},
		{spec.ServerChoice{Item: 4}, "", 0, "from 1 to 3"},
		{spec.ServerChoice{Vars: map[string]string{"region": "EU"}}, "", 0, "accepted values: eu, us"},
		{spec.ServerChoice{Vars: map[string]string{"x": "1"}}, "", 0, "use --server-item 2"},
	}
	for _, c := range cases {
		e, _, _, err := Prepare("v", f, "", c.c)
		if c.err != "" {
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("%+v: %v", c.c, err)
			}
			continue
		}
		if err != nil || e.Base != c.base || e.ServerItem != c.item || e.ServerChosen != !c.c.Empty() {
			t.Errorf("%+v: %+v %v", c.c, e, err)
		}
	}
	// --server junto da escolha (06).
	if _, _, _, err := Prepare("v", f, "https://x.example.com", spec.ServerChoice{Item: 1}); err == nil || !strings.Contains(err.Error(), "not both") {
		t.Errorf("--server junto: %v", err)
	}
	// Variável sem default só com valor (05): antes recusada.
	g := specFile(t, strings.Replace(specVars, "default: eu, enum", "default: \"\", enum", 1))
	if _, _, _, err := Prepare("v", g, ""); err == nil {
		t.Error("sem valor deveria recusar")
	}
	if e, _, _, err := Prepare("v", g, "", spec.ServerChoice{Vars: map[string]string{"region": "us"}}); err != nil || e.Base != "https://us.example.com/v1" {
		t.Errorf("com valor: %+v %v", e, err)
	}
}

// SPEC-011-14: sem escolha, o JSON só ganha server_item; registro antigo abre
// igual.
func TestRegistroSemEscolha(t *testing.T) {
	isolate(t)
	e, _, _, err := Prepare("v", specFile(t, specVars), "")
	if err != nil {
		t.Fatal(err)
	}
	if err := Save(e); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(file("v"))
	if !strings.Contains(string(data), `"server_item": 1`) || strings.Contains(string(data), "server_chosen") || strings.Contains(string(data), "server_vars") {
		t.Errorf("JSON: %s", data)
	}
	var m map[string]any
	json.Unmarshal(data, &m)
	delete(m, "server_item")
	old, _ := json.Marshal(m)
	os.WriteFile(file("v"), old, 0o600)
	got, err := Get("v")
	if err != nil || got.Base != e.Base || got.ServerItem != 0 || !got.Choice().Empty() {
		t.Errorf("registro antigo: %+v %v", got, err)
	}
	// Com --server, nenhum item.
	e, _, _, _ = Prepare("v", specFile(t, specVars), "https://x.example.com")
	if e.ServerItem != 0 {
		t.Errorf("--server: %d", e.ServerItem)
	}
}

// SPEC-011-28: no 2.0, sem flag, o https; --server-item 1, o http.
func TestPrepareSwagger2Item(t *testing.T) {
	isolate(t)
	f := specFile(t, "swagger: \"2.0\"\ninfo: {title: x, version: \"1\"}\nhost: h.example\nbasePath: /b\nschemes: [http, https]\npaths: {}\n")
	e, _, _, err := Prepare("s", f, "")
	if err != nil || e.Base != "https://h.example/b" || e.ServerItem != 2 {
		t.Errorf("sem flag: %+v %v", e, err)
	}
	e, _, _, err = Prepare("s", f, "", spec.ServerChoice{Item: 1})
	if err != nil || e.Base != "http://h.example/b" || e.ServerItem != 1 {
		t.Errorf("item 1: %+v %v", e, err)
	}
	if _, _, _, err := Prepare("s", f, "", spec.ServerChoice{Vars: map[string]string{"a": "1"}}); err == nil || !strings.Contains(err.Error(), "no variables") {
		t.Errorf("variável no 2.0: %v", err)
	}
}
