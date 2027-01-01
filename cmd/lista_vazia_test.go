package cmd

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// SPEC-024: consumes: [] e produces: [] na operação do Swagger 2.0 limpam o
// global, igual pelo comando gerado, pelo call, pela tool e no --dry-run.

const sw2ListaVazia = "../testdata/swagger2-lista-vazia-global.yaml"

// registraListas registra a fixture de lista vazia uma vez por par de
// linhas globais (consumes, produces; "" tira a linha), como "v0", "v1"...;
// as chamadas vão para um alvo que grava as requisições.
func registraListas(t *testing.T, globals ...[2]string) *upAlvo {
	t.Helper()
	isolate(t)
	a := novoUpAlvo(t)
	raw, err := os.ReadFile(sw2ListaVazia)
	if err != nil {
		t.Fatal(err)
	}
	for i, g := range globals {
		s := strings.Replace(string(raw), "consumes: GLOBALC\n", g[0]+"\n", 1)
		s = strings.Replace(s, "produces: GLOBALP\n", g[1]+"\n", 1)
		p := filepath.Join(t.TempDir(), "spec.yaml")
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
		mustRun(t, "api", "add", "v"+string(rune('0'+i)), p, "--server", a.URL)
	}
	return a
}

// corpoArq grava o corpo num arquivo para --input.
func corpoArq(t *testing.T, corpo string) string {
	t.Helper()
	return arq(t, t.TempDir(), "in.json", corpo)
}

// binJSON confere o in: body binário que sai JSON: "abc" e 1 (que hoje
// passa, issue #129) chegam iguais pelo comando gerado, pelo call e pela
// tool; o --dry-run mostra o mesmo e não envia.
func binJSON(t *testing.T, a *upAlvo, cs *mcp.ClientSession, api, path, id string) {
	t.Helper()
	for _, v := range []struct {
		json string
		tool any
	}{{`"abc"`, "abc"}, {`1`, 1}} {
		in := corpoArq(t, v.json)
		want := "POST /" + path + "\napplication/json\n" + v.json
		gen, call := []string{api, path, "create", "--input", in}, []string{"call", api, id, "--input", in}
		for _, args := range [][]string{gen, call} {
			mustRun(t, args...)
			if got := resumo(a.last()); got != want {
				t.Errorf("%v: %s", args, got)
			}
		}
		tool := strings.ReplaceAll(path, "-", "_") + "_create"
		if text, isErr := chamarTool(t, cs, tool, map[string]any{"body": v.tool}); isErr || resumo(a.last()) != want {
			t.Errorf("%s %s: %s %s", api, tool, text, resumo(a.last()))
		}
		n := a.n()
		for _, args := range [][]string{gen, call} {
			out := mustRun(t, append(args, "--dry-run")...)
			if !strings.HasPrefix(out, "POST "+a.URL+"/"+path+"\n") || !strings.Contains(out, "Content-Type: application/json\n") || !strings.HasSuffix(out, "\n\n"+v.json+"\n") {
				t.Errorf("%v --dry-run: %q", args, out)
			}
		}
		if a.n() != n {
			t.Errorf("%s %s: --dry-run enviou", api, id)
		}
	}
}

// SPEC-024-03, 05, 11, 12, 14 e 18 (T02): o que não muda, na rede e nos
// textos. Verde antes e depois da mudança.
func TestListaVaziaBaseCLI(t *testing.T) {
	a := registraListas(t,
		[2]string{"", ""},
		[2]string{"consumes: [application/xml]", "produces: [application/xml]"},
		[2]string{"consumes: [application/octet-stream]", "produces: [application/json]"},
		[2]string{"consumes: []", "produces: []"},
	)
	// base de 03: binário sem consumes nenhum sai JSON; hoje o valor não
	// string (1) também passa (issue #129), e 03 segue esta base
	mcp, _ := servirUp(t, "v0", nil)
	for _, c := range []struct{ path, id string }{{"bin-sem", "binSem"}, {"file-sem", "fileSem"}, {"bin", "binVazio"}, {"file", "fileVazio"}} {
		binJSON(t, a, mcp, "v0", c.path, c.id)
	}
	// base de texto de 14 (caso 03)
	contem(t, mustRun(t, "v0", "bin-sem", "create", "--help"), "Body (application/json, required):")
	contem(t, mustRun(t, "show", "v0", "binSem"), "sent as: JSON (application/json)")
	// 12: sem Accept na rede pelas três interfaces
	for _, args := range [][]string{{"v0", "corpo-sem", "create", "-f", "a=x"}, {"call", "v0", "corpoSem", "-f", "a=x"}} {
		mustRun(t, args...)
		if h := a.last().Header; h.Get("Accept") != "" || h.Get("Content-Type") != "application/json" {
			t.Errorf("%v: %v", args, h)
		}
	}
	if text, isErr := chamarTool(t, mcp, "corpo_sem_create", map[string]any{"body": map[string]any{"a": "x"}}); isErr || a.last().Header.Get("Accept") != "" {
		t.Errorf("tool: %s %v", text, a.last().Header)
	}
	// 05: com global XML, sem a chave é recusado; com itens, JSON
	n := a.n()
	for _, args := range [][]string{{"v1", "corpo-sem", "create", "-f", "a=x"}, {"v1", "corpo-ref-herda", "create", "-f", "a=x"}} {
		if _, err := run(t, args...); err == nil {
			t.Errorf("%v: XML aceito", args)
		}
	}
	if a.n() != n {
		t.Errorf("XML enviado")
	}
	mustRun(t, "v1", "corpo-json", "create", "-f", "a=x")
	if got := resumo(a.last()); got != "POST /corpo-json\napplication/json\n{\"a\":\"x\"}" {
		t.Errorf("corpo-json: %s", got)
	}
	// 05: octet-stream com binário sem a chave é o corpo arquivo
	mustRun(t, "v2", "bin-sem", "create", "--input", corpoArq(t, `"abc"`))
	if got := resumo(a.last()); got != "POST /bin-sem\napplication/octet-stream\n\"abc\"" {
		t.Errorf("v2 bin-sem: %s", got)
	}
	// 11: nomes pela resposta; com global XML, get e não paginável
	for _, c := range []struct{ api, path, verb string }{
		{"v0", "itens-sem", "list"}, {"v0", "itens-herda", "list"},
		{"v1", "itens-sem", "get"}, {"v1", "itens-herda", "get"}, {"v1", "itens-xml", "get"},
		{"v2", "itens-sem", "list"}, {"v2", "itens-xml", "get"},
		// 10: produces: [] com global JSON
		{"v2", "itens", "list"}, {"v2", "itens-ref", "list"}, {"v2", "next", "list"}, {"v2", "next-ref", "list"},
		// 17: lista vazia no topo, sem a chave na operação
		{"v3", "itens-sem", "list"}, {"v3", "itens-herda", "list"}, {"v3", "next-sem", "list"},
	} {
		out := mustRun(t, c.api, c.path, c.verb, "--help")
		contem(t, out, "MCP tool: "+strings.ReplaceAll(c.path, "-", "_")+"_"+c.verb)
	}
	contem(t, mustRun(t, "v1", "next-sem", "get", "--help"), "Pageable: no")
	contem(t, mustRun(t, "v2", "next-sem", "list", "--help"), "Pageable: yes")
	for _, path := range []string{"next", "next-ref", "link", "link-ref"} {
		contem(t, mustRun(t, "v2", path, "list", "--help"), "Pageable: yes")
	}
	contem(t, mustRun(t, "v3", "next-sem", "list", "--help"), "Pageable: yes")
	// 10 e 17: na rede, JSON e sem Accept
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"v2", "itens", "list"}, "GET /itens"},
		{[]string{"v3", "itens-sem", "list"}, "GET /itens-sem"},
		{[]string{"v3", "corpo-sem", "create", "-f", "a=x"}, "POST /corpo-sem\napplication/json\n{\"a\":\"x\"}"},
	} {
		mustRun(t, c.args...)
		p := a.last()
		got := p.Method + " " + p.URI
		if p.Method == "POST" {
			got = resumo(p)
		}
		if got != c.want || p.Header.Get("Accept") != "" {
			t.Errorf("%v: %s %v", c.args, got, p.Header)
		}
	}
}

// SPEC-024-18 (T02): 3.0 e 3.1 com requestBody e resposta XML: recusa,
// get e não paginável, antes e depois.
func TestListaVazia3x(t *testing.T) {
	isolate(t)
	a := novoUpAlvo(t)
	for _, v := range []string{"3.0.3", "3.1.0"} {
		p := filepath.Join(t.TempDir(), "spec.yaml")
		if err := os.WriteFile(p, []byte("openapi: "+v+`
info: {title: x, version: "1"}
paths:
  /itens:
    get:
      operationId: itens
      responses:
        "200":
          description: ok
          headers: {Link: {schema: {type: string}}}
          content: {application/xml: {schema: {type: array, items: {type: string}}}}
    post:
      operationId: criar
      requestBody: {required: true, content: {application/xml: {schema: {type: object}}}}
      responses: {"200": {description: ok}}
`), 0o600); err != nil {
			t.Fatal(err)
		}
		api := "x" + strings.ReplaceAll(v, ".", "")
		mustRun(t, "api", "add", api, p, "--server", a.URL)
		contem(t, mustRun(t, api, "itens", "get", "--help"), "Pageable: no")
		if _, err := run(t, api, "itens", "create", "-f", "a=x"); err == nil {
			t.Errorf("%s: XML aceito", v)
		}
	}
	if a.n() != 0 {
		t.Errorf("%d requisições", a.n())
	}
}

// SPEC-024-01 a 04, 12, 13 e 15 (T07): in: body com consumes: [] sai
// application/json igual pelo comando gerado, pelo call, pela tool e no
// --dry-run, em todo global e forma de parâmetro; sem Accept que a pessoa
// não deu; a recusa da validação não envia nada.
func TestListaVaziaTresInterfaces(t *testing.T) {
	globals := []string{
		"", "consumes: [application/xml]", "consumes: [application/json; charset=utf-8]",
		"consumes: [application/xml, application/json]", `consumes: ["*/*"]`, "consumes: [application/octet-stream]",
	}
	var pares [][2]string
	for _, g := range globals {
		pares = append(pares, [2]string{g, "produces: [application/xml]"})
	}
	a := registraListas(t, pares...)
	in, ruim := corpoArq(t, `{"a":"x"}`), corpoArq(t, `{"a":1}`)
	for i := range globals {
		api := "v" + string(rune('0'+i))
		cs, _ := servirUp(t, api, nil)
		casos := []struct{ path, id string }{{"corpo", "corpoVazio"}, {"corpo-ref", "corpoRefVazio"}, {"corpo-item", "corpoItemVazio"}}
		if i == 0 {
			casos = append(casos, struct{ path, id string }{"corpo-sem", "corpoSem"}) // a base
		}
		for _, c := range casos {
			want := "POST /" + c.path + "\napplication/json\n{\"a\":\"x\"}"
			gen, call := []string{api, c.path, "create", "--input", in}, []string{"call", api, c.id, "--input", in}
			for _, args := range [][]string{gen, call} {
				mustRun(t, args...)
				if p := a.last(); resumo(p) != want || p.Header.Get("Accept") != "" {
					t.Errorf("%v: %s %v", args, resumo(p), p.Header)
				}
			}
			tool := strings.ReplaceAll(c.path, "-", "_") + "_create"
			if text, isErr := chamarTool(t, cs, tool, map[string]any{"body": map[string]any{"a": "x"}}); isErr || resumo(a.last()) != want || a.last().Header.Get("Accept") != "" {
				t.Errorf("%s %s: %s %s %v", api, tool, text, resumo(a.last()), a.last().Header)
			}
			n := a.n()
			for _, args := range [][]string{gen, call} {
				out := mustRun(t, append(args, "--dry-run")...)
				if !strings.HasPrefix(out, "POST "+a.URL+"/"+c.path+"\n") || !strings.Contains(out, "Content-Type: application/json\n") || !strings.HasSuffix(out, "\n\n{\"a\":\"x\"}\n") {
					t.Errorf("%v --dry-run: %q", args, out)
				}
			}
			// 15: {"a":1} recusado sem envio, também no --dry-run
			for _, args := range [][]string{
				{api, c.path, "create", "--input", ruim}, {"call", api, c.id, "--input", ruim},
				{api, c.path, "create", "--input", ruim, "--dry-run"}, {"call", api, c.id, "--input", ruim, "--dry-run"},
			} {
				if _, err := run(t, args...); err == nil {
					t.Errorf("%v: {\"a\":1} aceito", args)
				}
			}
			if text, isErr := chamarTool(t, cs, tool, map[string]any{"body": map[string]any{"a": 1}}); !isErr {
				t.Errorf("%s %s: {\"a\":1} aceito: %s", api, tool, text)
			}
			if a.n() != n {
				t.Errorf("%s %s: enviou no --dry-run ou na recusa", api, c.id)
			}
		}
		// 03: binário igual à base (binSem sem global), inclusive o 1 (#129)
		for _, c := range []struct{ path, id string }{{"bin", "binVazio"}, {"file", "fileVazio"}} {
			binJSON(t, a, cs, api, c.path, c.id)
		}
	}
	// 12: o Accept dado em -H vai como dado
	for _, args := range [][]string{{"v1", "corpo", "create", "--input", in}, {"call", "v1", "corpoVazio", "--input", in}, {"v1", "itens", "list"}, {"call", "v1", "itensVazio"}} {
		mustRun(t, append(args, "-H", "Accept: text/plain")...)
		if got := a.last().Header.Get("Accept"); got != "text/plain" {
			t.Errorf("%v -H Accept: %q", args, got)
		}
	}
}

// SPEC-024-07, 08 e 12 (T05, T07): o GET com produces: [] e global XML tem o
// nome e a paginação da base, sem Accept na rede pelas três interfaces; o
// GET que herda a mesma resposta segue get.
func TestListaVaziaGET(t *testing.T) {
	a := registraListas(t, [2]string{"", ""}, [2]string{"", "produces: [application/xml]"})
	cs, _ := servirUp(t, "v1", nil)
	for _, c := range []struct{ path, id, verb string }{
		{"itens", "itensVazio", "list"}, {"itens-ref", "itensRefVazio", "list"},
		{"next", "nextVazio", "list"}, {"next-ref", "nextRefVazio", "list"},
		{"link", "linkVazio", "list"}, {"link-ref", "linkRefVazio", "list"},
		{"itens-apelido", "itensApelidoVazio", "list"}, {"next-apelido", "nextApelidoVazio", "list"},
	} {
		tool := strings.ReplaceAll(c.path, "-", "_") + "_" + c.verb
		for _, api := range []string{"v0", "v1"} {
			contem(t, mustRun(t, api, c.path, c.verb, "--help"), "MCP tool: "+tool)
		}
		for _, args := range [][]string{{"v1", c.path, c.verb}, {"call", "v1", c.id}} {
			mustRun(t, args...)
			if p := a.last(); p.Method+" "+p.URI != "GET /"+c.path || p.Header.Get("Accept") != "" {
				t.Errorf("%v: %s %s %v", args, p.Method, p.URI, p.Header)
			}
		}
		if text, isErr := chamarTool(t, cs, tool, map[string]any{}); isErr || a.last().URI != "/"+c.path || a.last().Header.Get("Accept") != "" {
			t.Errorf("%s: %s %v", tool, text, a.last().Header)
		}
	}
	contem(t, mustRun(t, "v1", "itens-herda", "get", "--help"), "MCP tool: itens_herda_get")
	contem(t, mustRun(t, "v1", "itens-apelido-herda", "get", "--help"), "MCP tool: itens_apelido_herda_get")
	contem(t, mustRun(t, "v1", "next-sem", "get", "--help"), "Pageable: no")
	contem(t, mustRun(t, "v1", "next-apelido", "list", "--help"), "Pageable: yes")
}

// SPEC-024-07, 08 e 14 (T08): ajuda e show do in: body com consumes: []
// citam application/json e nenhum tipo do global; o GET com produces: []
// é list e o paginável mostra as flags de paginação.
func TestListaVaziaAjudaEShow(t *testing.T) {
	registraListas(t,
		[2]string{"consumes: [application/xml]", "produces: [application/xml]"},
		[2]string{"consumes: [application/json; charset=utf-8]", "produces: [application/xml]"},
		[2]string{"consumes: [application/xml, application/json]", "produces: [application/xml]"},
		[2]string{`consumes: ["*/*"]`, "produces: [application/xml]"},
		[2]string{"consumes: [application/octet-stream]", "produces: [application/xml]"},
	)
	for i := range 5 {
		api := "v" + string(rune('0'+i))
		for _, c := range []struct{ path, id string }{
			{"corpo", "corpoVazio"}, {"corpo-ref", "corpoRefVazio"}, {"corpo-item", "corpoItemVazio"},
			{"bin", "binVazio"}, {"file", "fileVazio"},
		} {
			help := mustRun(t, api, c.path, "create", "--help")
			contem(t, help, "Body (application/json")
			show := mustRun(t, "show", api, c.id)
			contem(t, show, "sent as: JSON (application/json)")
			for _, out := range []string{help, show} {
				for _, no := range []string{"xml", "charset", "octet-stream", "*/*"} {
					if strings.Contains(out, no) {
						t.Errorf("%s %s cita %s:\n%s", api, c.id, no, out)
					}
				}
			}
		}
		for _, path := range []string{"next", "next-ref", "link", "link-ref"} {
			contem(t, mustRun(t, api, path, "list", "--help"), "Pageable: yes", "Fetching all pages:")
		}
		contem(t, mustRun(t, api, "itens", "list", "--help"), "MCP tool: itens_list")
		contem(t, mustRun(t, api, "itens-ref", "list", "--help"), "MCP tool: itens_ref_list")
	}
}

// SPEC-024-16 (T09): a spec com $ref externo registrada e reaberta pelo
// nome, sem os arquivos, mantém as listas vazias: 01 sai JSON, 07 é list e
// 08 é paginável, pelo comando gerado e pela tool (o mesmo da spec aberta
// direto, conferido em internal/spec TestListaVaziaInstantaneo).
func TestListaVaziaRegistrada(t *testing.T) {
	isolate(t)
	a := novoUpAlvo(t)
	dir := t.TempDir()
	for _, f := range []string{"api.yaml", "defs.yaml"} {
		b, err := os.ReadFile(filepath.Join("../testdata/swagger2-lista-vazia-split", f))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	mustRun(t, "api", "add", "lv", filepath.Join(dir, "api.yaml"), "--server", a.URL)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	cs, _ := servirUp(t, "lv", nil)
	const want = "POST /corpo\napplication/json\n{\"a\":\"x\"}"
	mustRun(t, "lv", "corpo", "create", "-f", "a=x")
	if got := resumo(a.last()); got != want {
		t.Errorf("corpo: %s", got)
	}
	if text, isErr := chamarTool(t, cs, "corpo_create", map[string]any{"body": map[string]any{"a": "x"}}); isErr || resumo(a.last()) != want {
		t.Errorf("corpo_create: %s %s", text, resumo(a.last()))
	}
	if _, err := run(t, "lv", "corpo-herda", "create", "-f", "a=x"); err == nil {
		t.Errorf("corpo-herda: XML aceito")
	}
	contem(t, mustRun(t, "lv", "itens", "list", "--help"), "MCP tool: itens_list")
	contem(t, mustRun(t, "lv", "itens-ref", "list", "--help"), "MCP tool: itens_ref_list")
	contem(t, mustRun(t, "lv", "itens-herda", "get", "--help"), "MCP tool: itens_herda_get")
	contem(t, mustRun(t, "lv", "itens-apelido", "list", "--help"), "MCP tool: itens_apelido_list")
	contem(t, mustRun(t, "lv", "itens-apelido-herda", "get", "--help"), "MCP tool: itens_apelido_herda_get")
	for _, p := range []string{"pagina", "pagina-ref"} {
		contem(t, mustRun(t, "lv", p, "list", "--help"), "Pageable: yes")
	}
	for _, name := range []string{"itens_list", "itens_ref_list", "pagina_list", "pagina_ref_list"} {
		if text, isErr := chamarTool(t, cs, name, map[string]any{}); isErr {
			t.Errorf("%s: %s", name, text)
		}
	}
	paginaveis := map[string]bool{}
	for tool, err := range cs.Tools(context.Background(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(tool.Description, "Pageable") {
			paginaveis[tool.Name] = true
		}
	}
	if !paginaveis["pagina_list"] || !paginaveis["pagina_ref_list"] || paginaveis["itens_list"] {
		t.Errorf("tools pagináveis: %v", paginaveis)
	}
}

// SPEC-024-09 (T05): numa spec só com GETs, sem in: body nem formData,
// produces: [] com global XML dá o nome list e a paginação.
func TestListaVaziaSoGET(t *testing.T) {
	isolate(t)
	a := novoUpAlvo(t)
	p := filepath.Join(t.TempDir(), "spec.yaml")
	if err := os.WriteFile(p, []byte(`swagger: "2.0"
info: {title: x, version: "1"}
host: api.example
produces: [application/xml]
responses:
  P: {description: ok, schema: {type: object, properties: {next: {type: string}, items: {type: array, items: {type: string}}}}}
paths:
  /a: {get: {operationId: a, produces: [], responses: {"200": {description: ok, schema: {type: array, items: {type: string}}}}}}
  /b: {get: {operationId: b, produces: [], responses: {"200": {$ref: '#/responses/P'}}}}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	mustRun(t, "api", "add", "sg", p, "--server", a.URL)
	contem(t, mustRun(t, "sg", "a", "list", "--help"), "MCP tool: a_list")
	contem(t, mustRun(t, "sg", "b", "list", "--help"), "Pageable: yes")
}
