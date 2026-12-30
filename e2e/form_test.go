//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/cmd"
	"github.com/0xHackerSpace/gh-openapi/internal/catalog"
	"github.com/0xHackerSpace/gh-openapi/internal/registry"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestFormNoMealie confere SPEC-017-04 e 49 a 51 contra o Mealie de teste:
// POST /api/auth/token (urlencoded) pelo comando gerado e pelo call, com o
// usuário de teste do CI; o token obtido numa listagem; senha errada, corpo
// inválido e a tool sem o campo password. Nada logado leva a senha nem os
// tokens (redact, com os tokens guardados por hide assim que lidos).
func TestFormNoMealie(t *testing.T) {
	base := strings.TrimRight(os.Getenv("MEALIE_URL"), "/")
	user, pass := os.Getenv("MEALIE_USER"), os.Getenv("MEALIE_PASSWORD")
	if base == "" || user == "" || pass == "" {
		t.Fatal("defina MEALIE_URL, MEALIE_USER e MEALIE_PASSWORD (scripts/mealie-ci.sh)")
	}
	const api = "e2e-form"
	t.Setenv("GH_CONFIG_DIR", t.TempDir())
	t.Setenv("GH_OPENAPI_TOKEN_E2E_FORM", "")
	chaveiroE2E(t)
	runCmd(t, "api", "add", api, base+"/openapi.json")
	doc, _, _, err := registry.Resolve(api)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := catalog.Build(doc, nil)

	// 04: o token é urlencoded; o que aceita JSON segue JSON, e o multipart
	// sem JSON segue multipart (nenhuma operação muda de formato).
	var tok *catalog.Entry
	for _, e := range c.Entries {
		f := e.Body.Format
		switch {
		case e.Op.Method+" "+e.Op.Path == "POST /api/auth/token":
			tok = e
		case f.JSON != "" && e.Body.Kind != catalog.BodyJSON, f.JSON == "" && f.Multipart != "" && e.Body.Kind != catalog.BodyMultipart:
			t.Errorf("%s %s: %s", e.Op.Method, e.Op.Path, e.Body.Kind)
		case e.Body.Kind == catalog.BodyForm:
			t.Logf("outra operação urlencoded: %s %s", e.Op.Method, e.Op.Path)
		}
	}
	if tok == nil || tok.Body.Kind != catalog.BodyForm {
		t.Fatalf("POST /api/auth/token não é urlencoded: %+v", tok)
	}
	var required []string
	for _, f := range tok.Fields {
		t.Logf("campo %s: obrigatório %v, senha %v", f.Name, f.Required, f.Secret)
		if f.Required {
			required = append(required, f.Name)
		}
	}

	// 49: token pelo comando gerado e pelo call, usado numa listagem.
	gen := append([]string{api}, tok.Words...)
	for _, args := range [][]string{
		append(append([]string{}, gen...), "-f", "username="+user, "-f", "password="+pass),
		{"call", api, "POST /api/auth/token", "-f", "username=" + user, "-f", "password=" + pass},
	} {
		dry := runCmd(t, append(args, "--dry-run")...)
		if strings.Contains(dry, pass) || !strings.Contains(dry, "password=***") {
			t.Errorf("%s: --dry-run sem a máscara", args[0])
		}
		var got struct {
			AccessToken string `json:"access_token"`
		}
		out := runCmd(t, args...)
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("%s: resposta do token não é JSON", args[0])
		}
		hide(got.AccessToken)
		if got.AccessToken == "" {
			t.Fatalf("%s: sem access_token", args[0])
		}
		if out := runCmd(t, "call", api, "GET /api/users/self", "-H", "Authorization: Bearer "+got.AccessToken); !strings.Contains(out, user) {
			t.Errorf("%s: listagem com o token sem o usuário", args[0])
		}
	}

	// 50: senha errada recebe o erro do Mealie; corpo inválido é recusado
	// sem requisição; a tool não tem password.
	if out, err := runErr(append(append([]string{}, gen...), "-f", "username="+user, "-f", "password=errada-"+pass)...); err == nil || !strings.Contains(err.Error(), "HTTP 4") {
		t.Errorf("senha errada: %v", redact(out))
	}
	invalid := append(append([]string{}, gen...), "-f", `username={"a":1}`) // tipo errado: o campo é texto
	if len(required) > 0 {
		invalid = append([]string{}, gen...) // obrigatório ausente
	}
	if _, err := runErr(invalid...); err == nil || !strings.Contains(err.Error(), "nothing was sent") {
		t.Errorf("corpo inválido: %v", err)
	}

	st, ct := mcp.NewInMemoryTransports()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- cmd.ServeMCP(ctx, api, st, os.Stderr, nil) }()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "e2e", Version: "1"}, nil).Connect(context.Background(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cs.Close()
		cancel()
		if err := <-done; err != nil {
			t.Errorf("ServeMCP: %v", err)
		}
	})
	found := false
	for tool, err := range cs.Tools(context.Background(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		if tool.Name != tok.Tool {
			continue
		}
		found = true
		raw, _ := json.Marshal(tool.InputSchema)
		var sch struct {
			Properties struct {
				Body struct {
					Properties map[string]any `json:"properties"`
				} `json:"body"`
			} `json:"properties"`
		}
		json.Unmarshal(raw, &sch)
		for k := range sch.Properties.Body.Properties {
			if strings.EqualFold(k, "password") {
				t.Error("schema da tool com password")
			}
		}
		if !strings.Contains(tool.Description, "only the CLI sends it") && !strings.Contains(tool.Description, "only runs on the CLI") {
			t.Errorf("descrição sem a frase da senha: %s", tool.Description)
		}
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool.Name, Arguments: map[string]any{"body": map[string]any{"username": user, "password": "x"}}})
		if err != nil || !res.IsError {
			t.Fatal("tool aceitou password")
		}
		text := ""
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				text += tc.Text
			}
		}
		if !strings.Contains(text, "password fields are not tool inputs") && !strings.Contains(text, "only runs on the CLI") {
			t.Errorf("recusa da tool: %s", redact(text))
		}
	}
	if !found {
		t.Errorf("tool %s não listada", tok.Tool)
	}
}
