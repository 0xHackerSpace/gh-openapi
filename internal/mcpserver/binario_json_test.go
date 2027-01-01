package mcpserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// SPEC-028-10 e 11: na tool da op com corpo JSON string binária, o schema e
// a descrição da entrada body são os de antes; o valor que não é string
// volta como erro da tool e não é enviado.
func TestBinarioJSONTool(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { n.Add(1) }))
	defer srv.Close()
	raw, err := os.ReadFile("../../testdata/swagger2-binario-json.yaml")
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "spec.yaml")
	if err := os.WriteFile(p, []byte(strings.Replace(string(raw), "consumes: GLOBALC\n", "", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	cs, _ := conectar(t, p, srv.URL, nil, nil)
	ts := tools(t, cs)
	for name, want := range map[string]string{
		"bin_sem_create": `{"additionalProperties":false,"properties":{"body":{"description":"JSON body (application/json).","format":"binary","type":"string"}},"required":["body"],"type":"object"}`,
		"bin_vnd_create": `{"additionalProperties":false,"properties":{"body":{"description":"JSON body (application/vnd.x+json).","format":"binary","type":"string"}},"required":["body"],"type":"object"}`,
	} {
		if b, _ := json.Marshal(ts[name].InputSchema); string(b) != want {
			t.Errorf("%s: %s", name, b)
		}
	}
	for _, c := range []struct {
		tool, motivo string
		body         any
	}{
		{"bin_sem_create", "body: value must be a string", 1},
		{"bin_sem_create", "body: value must be a string", map[string]any{"a": "x"}},
		{"bin_max_create", "body: maximum string length is 3", "abcd"},
	} {
		if text, isErr := chamar(t, cs, c.tool, map[string]any{"body": c.body}); !isErr || !strings.Contains(text, c.motivo) || !strings.Contains(text, "nothing was sent") {
			t.Errorf("%s %v: %v %q", c.tool, c.body, isErr, text)
		}
	}
	if n.Load() != 0 {
		t.Errorf("%d requisições", n.Load())
	}
	if text, isErr := chamar(t, cs, "bin_sem_create", map[string]any{"body": "abc"}); isErr || n.Load() != 1 {
		t.Errorf("\"abc\": %q", text)
	}
}
