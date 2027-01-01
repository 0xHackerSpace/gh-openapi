package mcpserver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// SPEC-027: no Swagger 2.0, a resposta $ref para #/responses segue o
// produces da operação, como a mesma resposta inline.

// SPEC-027-01 a 03 (T04): a tool da operação com op JSON e global XML tem
// o nome _list e, paginável, a entrada de paginação; com op XML e global
// JSON (ou sem global), _get e sem a entrada.
func TestProducesRefTool(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/swagger2-produces-ref.yaml")
	if err != nil {
		t.Fatal(err)
	}
	conecta := func(g string) map[string]bool {
		p := filepath.Join(t.TempDir(), "spec.yaml")
		if err := os.WriteFile(p, []byte(strings.Replace(string(raw), "produces: GLOBALP\n", g+"\n", 1)), 0o600); err != nil {
			t.Fatal(err)
		}
		cs, _ := conectar(t, p, "http://x", nil, nil)
		pag := map[string]bool{}
		for name, tool := range tools(t, cs) {
			pag[name] = props(t, tool)[pagingProp] != nil && strings.Contains(tool.Description, "Pageable")
		}
		return pag
	}
	ts := conecta("produces: [application/xml]")
	for name, want := range map[string]bool{
		"j_lista_ref_list": false, "j_lista_apelido_list": false, "cs_lista_ref_list": false, "vnd_lista_ref_list": false,
		"j_next_ref_list": true, "j_next_apelido_list": true, "j_link_ref_list": true,
	} {
		if got, ok := ts[name]; !ok || got != want {
			t.Errorf("global XML, %s: existe %v, paginável %v", name, ok, got)
		}
	}
	for _, g := range []string{"produces: [application/json]", ""} {
		ts := conecta(g)
		for _, name := range []string{"x_lista_ref_get", "x_lista_apelido_get", "x_next_ref_get", "x_next_apelido_get", "x_link_ref_get"} {
			if got, ok := ts[name]; !ok || got {
				t.Errorf("%q, %s: existe %v, paginável %v", g, name, ok, got)
			}
		}
	}
}
