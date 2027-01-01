package cmd

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/catalog"
	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// SPEC-027: no Swagger 2.0, a resposta $ref para #/responses segue o
// produces da operação, como a mesma resposta inline.

const sw2ProducesRef = "../testdata/swagger2-produces-ref.yaml"

// registraProduces grava a fixture da SPEC-027 uma vez por produces
// global ("" tira a linha) e a registra como "p0", "p1"...; as chamadas
// vão para um alvo que grava as requisições. Devolve também os caminhos
// das specs gravadas.
func registraProduces(t *testing.T, globals ...string) (*upAlvo, []string) {
	t.Helper()
	isolate(t)
	a := novoUpAlvo(t)
	raw, err := os.ReadFile(sw2ProducesRef)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for i, g := range globals {
		p := filepath.Join(t.TempDir(), "spec.yaml")
		if err := os.WriteFile(p, []byte(strings.Replace(string(raw), "produces: GLOBALP\n", g+"\n", 1)), 0o600); err != nil {
			t.Fatal(err)
		}
		mustRun(t, "api", "add", "p"+string(rune('0'+i)), p, "--server", a.URL)
		paths = append(paths, p)
	}
	return a, paths
}

// entradaPorID acha a entrada do catálogo pelo operationId: o nome do
// comando e da tool troca entre antes e depois da correção.
func entradaPorID(t *testing.T, path, id string) *catalog.Entry {
	t.Helper()
	doc, err := spec.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := catalog.Build(doc, nil)
	for _, e := range c.Entries {
		if e.Op.ID == id {
			return e
		}
	}
	t.Fatalf("%s: sem a operação %s", path, id)
	return nil
}

// SPEC-027-11, 14 e 16 (T02): o que não muda, nos nomes e na rede. Verde
// antes e depois da correção.
func TestProducesRefBaseCLI(t *testing.T) {
	a, paths := registraProduces(t,
		"produces: [application/xml]", "produces: [application/json]", "produces: [text/plain]", "",
		"produces: [application/json, application/xml]",
	)
	// 11: sem a chave, pelo global
	for _, c := range []struct{ api, path, verb, pag string }{
		{"p0", "h-lista", "get", ""}, {"p0", "h-lista-ref", "get", ""}, {"p0", "h-next-ref", "get", "Pageable: no"},
		{"p1", "h-lista", "list", ""}, {"p1", "h-lista-ref", "list", ""}, {"p1", "h-next-ref", "list", "Pageable: yes"},
		{"p2", "h-lista-ref", "get", ""}, {"p2", "h-next-ref", "get", "Pageable: no"},
		{"p3", "h-lista-ref", "list", ""}, {"p3", "h-next-ref", "list", "Pageable: yes"},
		// 13: inline pelo produces da operação
		{"p0", "j-lista", "list", ""}, {"p0", "j-next", "list", "Pageable: yes"}, {"p1", "x-lista", "get", ""}, {"p1", "x-next", "get", "Pageable: no"},
		// 14: op com os tipos do global, em outra ordem
		{"p4", "xj-lista", "list", ""}, {"p4", "xj-lista-ref", "list", ""},
	} {
		out := mustRun(t, c.api, c.path, c.verb, "--help")
		contem(t, out, "MCP tool: "+strings.ReplaceAll(c.path, "-", "_")+"_"+c.verb)
		if c.pag != "" {
			contem(t, out, c.pag)
		}
	}
	// 16: casos de 01 (op JSON, global XML) e 03 (op XML, global JSON), na
	// rede: mesmo método e URL, sem corpo e sem Accept, pelas três
	// interfaces; o --dry-run não envia
	for _, c := range []struct {
		api, path, id string
		spec          int
	}{{"p0", "j-lista-ref", "jListaRef", 0}, {"p0", "j-next-ref", "jNextRef", 0}, {"p1", "x-lista-ref", "xListaRef", 1}, {"p1", "x-next-ref", "xNextRef", 1}} {
		e := entradaPorID(t, paths[c.spec], c.id)
		cs, _ := servirUp(t, c.api, nil)
		want := "GET /" + c.path + "\n\n"
		gen, call := append([]string{c.api}, e.Words...), []string{"call", c.api, c.id}
		for _, args := range [][]string{gen, call} {
			mustRun(t, args...)
			if p := a.last(); resumo(p) != want || p.Header.Get("Accept") != "" {
				t.Errorf("%v: %q %v", args, resumo(p), p.Header)
			}
		}
		if text, isErr := chamarTool(t, cs, e.Tool, map[string]any{}); isErr || resumo(a.last()) != want || a.last().Header.Get("Accept") != "" {
			t.Errorf("%s: %s %q %v", e.Tool, text, resumo(a.last()), a.last().Header)
		}
		n := a.n()
		for _, args := range [][]string{gen, call} {
			out := mustRun(t, append(args, "--dry-run")...)
			if !strings.HasPrefix(out, "GET "+a.URL+"/"+c.path+"\n") || strings.Contains(out, "Accept") {
				t.Errorf("%v --dry-run: %q", args, out)
			}
		}
		if a.n() != n {
			t.Errorf("%s: --dry-run enviou", c.id)
		}
	}
}

// SPEC-027 (T02, compatibilidade): component:schemas Item cita a resposta
// $ref da operação XML com global JSON pelo código, antes e depois.
func TestProducesRefSchemas(t *testing.T) {
	_, paths := registraProduces(t, "produces: [application/json]")
	out := mustRun(t, "component:schemas", paths[0], "Item")
	for _, id := range []string{"xListaRef", "xListaApelido", "jListaRef", "escritaRefXml", "hListaRef"} {
		e := entradaPorID(t, paths[0], id)
		line := ""
		for _, l := range strings.Split(out, "\n") {
			if strings.HasPrefix(strings.TrimSpace(l), id+" ") {
				line = l
			}
		}
		if !strings.Contains(line, e.Op.Method+" "+e.Op.Path) || !strings.HasSuffix(strings.TrimSpace(line), "response 200") && id != "escritaRefXml" {
			t.Errorf("%s: %q em\n%s", id, line, out)
		}
	}
	contem(t, out, "escritaRefXml", "response 200, response 404")
}

// SPEC-027-01 a 03 (T04): a ajuda do comando gerado segue o produces da
// operação: op JSON com global XML é list e igual à da gêmea, com as
// flags de paginação; op XML com global JSON é get, sem elas.
func TestProducesRefAjuda(t *testing.T) {
	registraProduces(t, "produces: [application/xml]", "produces: [application/json]", "")
	for _, api := range []string{"p0"} {
		for _, c := range [][2]string{{"j-lista-ref", "j-lista"}, {"j-lista-apelido", "j-lista"}} {
			r := strings.NewReplacer(c[0], c[1], strings.ReplaceAll(c[0], "-", "_"), strings.ReplaceAll(c[1], "-", "_"))
			ref := mustRun(t, api, c[0], "list", "--help")
			contem(t, ref, "MCP tool: "+strings.ReplaceAll(c[0], "-", "_")+"_list")
			in := mustRun(t, api, c[1], "list", "--help")
			// o operationId é a única outra diferença
			ref = strings.NewReplacer("jListaRef", "jLista", "jListaApelido", "jLista").Replace(r.Replace(ref))
			if ref != in {
				t.Errorf("%s %s: ajuda diferente da gêmea:\n%s\n---\n%s", api, c[0], ref, in)
			}
		}
		for _, path := range []string{"j-next-ref", "j-next-apelido", "j-link-ref"} {
			contem(t, mustRun(t, api, path, "list", "--help"), "MCP tool: "+strings.ReplaceAll(path, "-", "_")+"_list", "Pageable: yes", "Fetching all pages:")
		}
		for _, path := range []string{"cs-lista-ref", "vnd-lista-ref"} {
			contem(t, mustRun(t, api, path, "list", "--help"), "MCP tool: "+strings.ReplaceAll(path, "-", "_")+"_list")
		}
	}
	// 03 e 04: op XML com global JSON ou sem global
	for _, api := range []string{"p1", "p2"} {
		for _, path := range []string{"x-lista-ref", "x-lista-apelido", "x-next-ref", "x-next-apelido", "x-link-ref"} {
			out := mustRun(t, api, path, "get", "--help")
			contem(t, out, "MCP tool: "+strings.ReplaceAll(path, "-", "_")+"_get", "Pageable: no")
			if strings.Contains(out, "Fetching all pages:") {
				t.Errorf("%s %s: flags de paginação:\n%s", api, path, out)
			}
		}
	}
}

// SPEC-027-08 (T05): a spec com $ref externo registrada e reaberta pelo
// nome, sem os arquivos: 01 é list e paginável, 03 é get, pelo comando
// gerado e pela tool (o mesmo da spec aberta direto, conferido em
// internal/spec TestProducesRefInstantaneo).
func TestProducesRefRegistrada(t *testing.T) {
	isolate(t)
	a := novoUpAlvo(t)
	// o global da fixture em XML (01 e 02 mudam) e em JSON (03 muda)
	for i, g := range []string{"produces: [application/xml]", "produces: [application/json]"} {
		api := "pr" + string(rune('0'+i))
		dir := t.TempDir()
		for _, f := range []string{"api.yaml", "defs.yaml"} {
			b, err := os.ReadFile(filepath.Join("../testdata/swagger2-produces-ref-split", f))
			if err != nil {
				t.Fatal(err)
			}
			b = []byte(strings.Replace(string(b), "\nproduces: [application/xml]\n", "\n"+g+"\n", 1))
			if err := os.WriteFile(filepath.Join(dir, f), b, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		mustRun(t, "api", "add", api, filepath.Join(dir, "api.yaml"), "--server", a.URL)
		if err := os.RemoveAll(dir); err != nil {
			t.Fatal(err)
		}
	}
	for _, api := range []string{"pr0", "pr1"} {
		cs, _ := servirUp(t, api, nil)
		for _, c := range []struct{ path, verb, pag string }{
			{"j-lista", "list", "Pageable: no"}, {"j-lista-ref", "list", "Pageable: no"}, {"j-lista-apelido", "list", "Pageable: no"},
			{"j-next", "list", "Pageable: yes"}, {"j-next-ref", "list", "Pageable: yes"},
			{"x-lista", "get", "Pageable: no"}, {"x-lista-ref", "get", "Pageable: no"}, {"x-lista-apelido", "get", "Pageable: no"},
		} {
			tool := strings.ReplaceAll(c.path, "-", "_") + "_" + c.verb
			out, err := run(t, api, c.path, c.verb, "--help")
			if err != nil {
				t.Errorf("%s %s %s: %v", api, c.path, c.verb, err)
				continue
			}
			contem(t, out, "MCP tool: "+tool, c.pag)
			if text, isErr := chamarTool(t, cs, tool, map[string]any{}); isErr || a.last().URI != "/"+c.path {
				t.Errorf("%s %s: %s %s", api, tool, text, a.last().URI)
			}
		}
		pagTools(t, api, cs)
	}
}

// pagTools confere quais tools da spec split têm a linha de paginação.
func pagTools(t *testing.T, api string, cs *mcp.ClientSession) {
	t.Helper()
	paginaveis := map[string]bool{}
	for tool, err := range cs.Tools(context.Background(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(tool.Description, "Pageable") {
			paginaveis[tool.Name] = true
		}
	}
	if !paginaveis["j_next_list"] || !paginaveis["j_next_ref_list"] || paginaveis["j_lista_ref_list"] {
		t.Errorf("%s: tools pagináveis: %v", api, paginaveis)
	}
}
