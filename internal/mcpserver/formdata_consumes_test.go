package mcpserver

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/catalog"
	"github.com/0xHackerSpace/gh-openapi/internal/files"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// SPEC-021: formData do Swagger 2.0 com consumes JSON vai como formulário.

const sw2ConsumesFixture = "../../testdata/swagger2-consumes.yaml"

// SPEC-021-09 e 10 (T09): descrição da tool e do body sem JSON nem curinga
// e com o formato enviado; senha fora do schema quando o corpo sai
// urlencoded, e no schema quando sai multipart.
func TestFormDataConsumesToolSchema(t *testing.T) {
	cs, _ := conectar(t, sw2ConsumesFixture, "http://x", nil, nil)
	ts := tools(t, cs)
	for tool, want := range map[string]string{
		"json_url_create": "application/x-www-form-urlencoded", "url_json_create": "application/x-www-form-urlencoded",
		"json_mp_create": "multipart/form-data", "json_mp_arq_create": "multipart/form-data",
		"tres_create": "multipart/form-data", "tres_arq_create": "multipart/form-data",
		"so_json_create": "application/x-www-form-urlencoded", "so_json_arq_create": "multipart/form-data",
		"so_xml_create": "application/x-www-form-urlencoded", "so_xml_arq_create": "multipart/form-data",
		"vazio_create":   "application/x-www-form-urlencoded",
		"curinga_create": "application/x-www-form-urlencoded", "curinga_arq_create": "multipart/form-data",
		"json_curinga_create": "application/x-www-form-urlencoded", "mp_curinga_create": "application/x-www-form-urlencoded",
		"mp_curinga_arq_create": "multipart/form-data",
	} {
		tool := ts[tool]
		if tool == nil {
			t.Fatalf("sem a tool")
		}
		body, _ := props(t, tool)["body"].(map[string]any)
		bd, _ := body["description"].(string)
		// decisão 4 do plano: a descrição do body conta como parte da
		// descrição da tool (multipart só de texto não tem linha própria)
		desc := tool.Description + "\n" + bd
		if !strings.Contains(desc, want) {
			t.Errorf("%s sem %s: %s", tool.Name, want, desc)
		}
		for _, no := range []string{"application/json", "*/*", "multipart/*", "application/xml"} {
			if strings.Contains(desc, no) {
				t.Errorf("%s cita %s: %s", tool.Name, no, desc)
			}
		}
	}
	for tool, senha := range map[string]bool{"json_url_create": false, "so_json_create": false, "json_mp_create": true} {
		bp, _ := props(t, ts[tool])["body"].(map[string]any)["properties"].(map[string]any)
		if _, ok := bp["password"]; ok != senha || bp["nome"] == nil {
			t.Errorf("%s: password no schema = %v", tool, ok)
		}
	}
}

// SPEC-021-08, 11 e 17 (T09): a tool envia urlencoded nos casos de JSON e
// formulário; valor no campo de arquivo sem multipart e recusas da
// validação não enviam nada, com e sem pasta de upload.
func TestFormDataConsumesToolChamada(t *testing.T) {
	a := novaAPI(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("CONTEUDO"), 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := files.NewDirs([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	semPasta, _ := conectar(t, sw2ConsumesFixture, a.URL, nil, nil)
	comPasta := conectarComPasta(t, a.URL, d)
	const msg = "arquivo: the file field requires multipart/form-data, which this operation does not accept; nothing was sent"
	for nome, cs := range map[string]*mcp.ClientSession{"sem pasta": semPasta, "com pasta": comPasta} {
		for _, c := range []struct{ tool, args, want string }{
			{"json_url_arq_create", `{"body":{"nome":"x","arquivo":"a.txt"}}`, msg},
			{"url_arq_create", `{"body":{"nome":"x","arquivo":"a.txt"}}`, msg},
			{"json_url_create", `{"body":{"tags":["a"]}}`, "nome"},
			{"json_url_create", `{"body":{"nome":"x","password":"SENHA-021"}}`, "body/password: password fields are not tool inputs"},
		} {
			text, isErr := chamar(t, cs, c.tool, json.RawMessage(c.args))
			if !isErr || !strings.Contains(text, c.want) || !strings.Contains(text, "nothing was sent") || strings.Contains(text, "SENHA-021") {
				t.Errorf("%s, %s %s: %q", nome, c.tool, c.args, text)
			}
		}
	}
	if n := len(a.pedidos()); n != 0 {
		t.Fatalf("%d requisições recusadas foram enviadas", n)
	}
	for _, c := range []struct{ tool, args, ctype, body string }{
		{"json_url_create", `{"body":{"nome":"x","tags":["a","b"],"vazio":""}}`, "application/x-www-form-urlencoded", "nome=x&tags=a%7Cb&vazio="},
		{"so_json_create", `{"body":{"nome":"x"}}`, "application/x-www-form-urlencoded", "nome=x"},
		{"json_url_arq_create", `{"body":{"nome":"x"}}`, "application/x-www-form-urlencoded", "nome=x"},
		{"charset_create", `{"body":{"nome":"x"}}`, "application/x-www-form-urlencoded; charset=utf-8", "nome=x"},
	} {
		text, isErr := chamar(t, comPasta, c.tool, json.RawMessage(c.args))
		got := a.pedidos()
		if isErr || len(got) == 0 || got[len(got)-1].Header.Get("Content-Type") != c.ctype || got[len(got)-1].Body != c.body {
			t.Errorf("%s: %q %+v", c.tool, text, got)
		}
	}
	text, isErr := chamar(t, comPasta, "json_mp_create", json.RawMessage(`{"body":{"nome":"x"}}`))
	got := a.pedidos()
	if isErr || !strings.HasPrefix(got[len(got)-1].Header.Get("Content-Type"), "multipart/form-data; boundary=") {
		t.Errorf("json_mp: %q %+v", text, got[len(got)-1].Header)
	}
}

// conectarComPasta é conectar com upload pela pasta dada.
func conectarComPasta(t *testing.T, base string, d *files.Dirs) *mcp.ClientSession {
	t.Helper()
	doc := load(t, sw2ConsumesFixture)
	c, _ := catalog.Build(doc, nil)
	srv := New(Options{API: "teste", Doc: doc, Base: base, Catalog: c, Files: d, Dirs: d.Paths()})
	st, ct := mcp.NewInMemoryTransports()
	ctx := context.Background()
	ss, err := srv.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "teste", Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close(); ss.Wait() })
	return cs
}
