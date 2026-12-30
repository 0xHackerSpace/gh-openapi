package mcpserver

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Caractere invisível num valor do schema: o valor chega exato, a descrição
// da tool o mostra escapado e a chamada com ele passa (SPEC-004-41).
func TestValorComCaractereInvisivel(t *testing.T) {
	a := novaAPI(t)
	spec := `{"openapi":"3.1.0","info":{"title":"t","version":"1"},"paths":{
	"/a":{"post":{"parameters":[{"name":"k","in":"query","schema":{"type":"string","enum":["a\u202eb","limpo","e\u001b[1m"]}}],
	  "requestBody":{"content":{"application/json":{"schema":{"$ref":"#/components/schemas/C"}}}},"responses":{"200":{"description":"ok"}}}},
	"/b":{"get":{"parameters":[{"name":"k","in":"query","schema":{"type":"string","default":"x\ny","enum":["x\ny","ç"]}}],"responses":{"200":{"description":"ok"}}}}},
	"components":{"schemas":{"C":{"type":"object","required":["n\u200bm"],"properties":{
	  "n\u200bm":{"type":"string","pattern":"^\u2066z"},"o":{"type":"object","default":{"d":["\udb40\udc41"]}}}}}}}`
	path := filepath.Join(t.TempDir(), "s.json")
	if err := os.WriteFile(path, []byte(spec), 0o600); err != nil {
		t.Fatal(err)
	}
	cs, _ := conectar(t, path, a.URL, nil, nil)
	ts := tools(t, cs)
	d := ts["a_create"].Description
	for _, want := range []string{`"a\u202eb"`, `"n\u200bm"`, `"^\u2066z"`, `"\udb40\udc41"`, `"e\u001b[1m"`} {
		if strings.Count(d, want) != 1 {
			t.Errorf("descrição sem %s (ou repetido): %q", want, d)
		}
	}
	if strings.Contains(d, "limpo") || strings.ContainsAny(d, "\u202e\u200b\u2066\U000E0041") {
		t.Errorf("descrição: %q", d)
	}
	if d := ts["b_get"].Description; strings.Contains(d, "Invisible") {
		t.Errorf("aviso sem caractere invisível: %q", d)
	}
	enum := props(t, ts["a_create"])["k"].(map[string]any)["enum"].([]any)
	if enum[0] != "a\u202eb" {
		t.Errorf("valor mudou: %q", enum)
	}
	args := map[string]any{"k": "a\u202eb", "body": map[string]any{"n\u200bm": "\u2066z"}}
	if txt, isErr := chamar(t, cs, "a_create", args); isErr {
		t.Errorf("chamada com o valor exato recusada: %s", txt)
	}
	if n := len(a.pedidos()); n != 1 {
		t.Errorf("%d pedidos", n)
	}
}

// A nota tem teto de quantidade e de tamanho, e diz quantos ficaram de fora.
func TestNotaDeInvisiveisTemTeto(t *testing.T) {
	var vs []string
	for i := range maxInvisible + 7 {
		v := fmt.Sprintf("v%d\u200b", i)
		vs = append(vs, v, v)
	}
	b, _ := json.Marshal(vs)
	d := invisible(nil, b)
	if n := strings.Count(d, `\u200b`); n != maxInvisible || !strings.HasSuffix(d, "and 7 more not shown") {
		t.Errorf("%d valores: %q", n, d)
	}
	// Valor longo: mostra o trecho a partir do primeiro invisível.
	b, _ = json.Marshal([]string{strings.Repeat("a", 5000) + "\u202eFIM" + strings.Repeat("b", 5000)})
	if d := invisible(nil, b); !strings.Contains(d, `"\u202eFIMb`) || !strings.Contains(d, "(excerpt)") || len(d) > 500 {
		t.Errorf("%d bytes: %.300q", len(d), d)
	}
}
