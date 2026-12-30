package mcpserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

// SPEC-014-08, 09, 10, 26.
func TestDeprecatedTools(t *testing.T) {
	for _, fixture := range []string{"../../testdata/deprecated.yaml", "../../testdata/deprecated-swagger2.yaml"} {
		cs, _ := conectar(t, fixture, novaAPI(t).URL, nil, nil)
		ts := tools(t, cs)
		for name, marca := range map[string]bool{"itens_list": true, "itens_delete": true, "vivos_list": false} {
			tool := ts[name]
			if tool == nil {
				t.Fatalf("%s: sem a tool %s", fixture, name)
			}
			parts := strings.Split(tool.Description, "\n\n")
			if got := len(parts) > 1 && parts[1] == "Deprecated"; got != marca {
				t.Errorf("%s: %q", name, tool.Description)
			}
			b, _ := json.Marshal(tool.InputSchema)
			if strings.Contains(string(b)+tool.Description, "docs.example.com") {
				t.Errorf("%s: externalDocs na tool", name)
			}
		}
		if !reflect.DeepEqual(ts["itens_list"].Annotations, ts["vivos_list"].Annotations) {
			t.Errorf("anotações: %+v %+v", ts["itens_list"].Annotations, ts["vivos_list"].Annotations)
		}
	}
	cs, _ := conectar(t, "../../testdata/deprecated.yaml", novaAPI(t).URL, nil, nil)
	ps := props(t, tools(t, cs)["itens_list"])
	// Schema inline, $ref compartilhado e content.
	for name, want := range map[string]any{"q": true, "antigo": true, "cor": true, "filtro": true, "cor2": nil} {
		if got := ps[name].(map[string]any)["deprecated"]; got != want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// SPEC-014-15.
func TestDeprecatedResultado(t *testing.T) {
	for _, fixture := range []string{"../../testdata/deprecated.yaml", "../../testdata/deprecated-swagger2.yaml"} {
		resultadoDeprecated(t, fixture)
	}
}

func resultadoDeprecated(t *testing.T, fixture string) {
	const aviso = "\nwarning: deprecated operation: "
	a := novaAPI(t)
	cs, _ := conectar(t, fixture, a.URL, nil, nil)
	for range 2 {
		text, isErr := chamar(t, cs, "itens_delete", map[string]any{"id": 1})
		if isErr || strings.Count(text, aviso+"DELETE /itens/{id}") != 1 {
			t.Errorf("%v %q", isErr, text)
		}
	}
	a.set("/itens/1", 404)
	if text, isErr := chamar(t, cs, "itens_delete", map[string]any{"id": 1}); !isErr || !strings.HasPrefix(text, "HTTP 404") || !strings.Contains(text, aviso) {
		t.Errorf("404: %v %q", isErr, text)
	}
	if text, isErr := chamar(t, cs, "itens_delete", map[string]any{"id": "x"}); !isErr || strings.Contains(text, "deprecated") {
		t.Errorf("recusada: %v %q", isErr, text)
	}
	if text, _ := chamar(t, cs, "vivos_list", nil); strings.Contains(text, "deprecated") {
		t.Errorf("sem a marca: %q", text)
	}

	big := strings.Repeat("a", 300<<10)
	corpo := `{"items":[1],"next":null}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("q") == "grande" {
			w.Write([]byte(big))
			return
		}
		w.Write([]byte(corpo))
	}))
	t.Cleanup(srv.Close)
	cs, _ = conectar(t, fixture, srv.URL, nil, nil)
	for _, args := range []map[string]any{{"paginate": true}, {"q": "grande"}} {
		text, isErr := chamar(t, cs, "itens_list", args)
		if strings.Count(text, aviso+"GET /itens") != 1 || isErr != (args["q"] != nil) {
			t.Errorf("%v: %v %.200q", args, isErr, text)
		}
	}
}
