package mcpserver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// SPEC-024: consumes: [] e produces: [] na operação do Swagger 2.0 limpam o
// global.

// SPEC-024-07, 08 e 14 (T08): com global XML, a tool da operação com
// produces: [] tem o nome _list e a entrada e a linha de paginação; a do
// in: body com consumes: [] cita application/json e nenhum tipo do global.
func TestListaVaziaTool(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/swagger2-lista-vazia-global.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range []string{
		"consumes: [application/xml]", "consumes: [application/json; charset=utf-8]",
		"consumes: [application/xml, application/json]", `consumes: ["*/*"]`, "consumes: [application/octet-stream]",
	} {
		s := strings.Replace(string(raw), "consumes: GLOBALC\n", g+"\n", 1)
		s = strings.Replace(s, "produces: GLOBALP\n", "produces: [application/xml]\n", 1)
		p := filepath.Join(t.TempDir(), "spec.yaml")
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
		cs, _ := conectar(t, p, "http://x", nil, nil)
		ts := tools(t, cs)
		for _, name := range []string{"corpo_create", "corpo_ref_create", "corpo_item_create", "bin_create", "file_create"} {
			tool := ts[name]
			if tool == nil {
				t.Fatalf("%s: sem a tool %s", g, name)
			}
			bd, _ := props(t, tool)["body"].(map[string]any)["description"].(string)
			// decisão 1 do plano: a descrição do body conta como parte da
			// descrição da tool
			desc := tool.Description + "\n" + bd
			if !strings.Contains(desc, "application/json") {
				t.Errorf("%s, %s sem application/json: %s", g, name, desc)
			}
			for _, no := range []string{"xml", "charset", "octet-stream", "*/*"} {
				if strings.Contains(desc, no) {
					t.Errorf("%s, %s cita %s: %s", g, name, no, desc)
				}
			}
		}
		for _, name := range []string{"itens_list", "itens_ref_list", "next_list", "next_ref_list", "link_list", "link_ref_list", "itens_herda_get"} {
			if ts[name] == nil {
				t.Errorf("%s: sem a tool %s", g, name)
			}
		}
		for _, name := range []string{"next_list", "next_ref_list", "link_list", "link_ref_list"} {
			if tool := ts[name]; tool != nil && (props(t, tool)[pagingProp] == nil || !strings.Contains(tool.Description, "Pageable")) {
				t.Errorf("%s: %s sem paginação: %s", g, name, tool.Description)
			}
		}
		if tool := ts["next_sem_get"]; tool == nil || props(t, tool)[pagingProp] != nil {
			t.Errorf("%s: next_sem_get paginável ou ausente", g)
		}
	}
}
