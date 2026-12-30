package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	exemplos   = "../testdata/exemplos.yaml"
	exemplos30 = "../testdata/exemplos-30.yaml"
	exemplosV2 = "../testdata/exemplos-swagger2.yaml"
)

// SPEC-013-09 a 11, 16, 18, 22, 23, 25: linhas, recuo, tetos, externos,
// escapes e o header da credencial, por arquivo e por API registrada.
func TestShowExemplos(t *testing.T) {
	isolate(t)
	mustRun(t, "api", "add", "ex", exemplos)
	for _, src := range []string{exemplos, "ex"} {
		out := mustRun(t, "show", src, "listReceitas")
		contem(t, out,
			"  perPage              query   integer, default 50\n      example: 10\n  filter ",
			"      example byName: \"name=soup&x<y\"\n      example byTag: \"tag=a\"\n  flag",
			"      example: false\n", "      example: 0\n", "      example: \"\"\n",
			"  semExemplo           query   string, default \"x\" (values: x, y)\n  cinco",
			"      example c: \"c\"\n      (2 more examples not shown)\n",
			"      example: \"veiodoschema\"\n      example a: external value https://xxxxx@ext.invalid/a.json (not fetched)\n",
			"      example c: external value https://ext.invalid/c.json (not fetched)\n      (1 more external example not shown)\n  conteudo",
			"      example: {\"a\":1}\n", "      example: {\"doschema\":2}\n",
			`      example: "a\u202eb\u200bc\udb40\udc41d\u007f"`,
			"      example: \"irmao\"\n", "      example: \"doparam\"\n",
		)
		for _, nao := range []string{"chave-de-exemplo", "ignorado", "example: \"doschema\"", "example: 99", "usr", "pw@", "token=t", "frag", "RESUMO", "\u202e", "\x7f", "example d:"} {
			if strings.Contains(out, nao) {
				t.Errorf("%s: %q no show:\n%s", src, nao, out)
			}
		}
	}
	contem(t, mustRun(t, "show", exemplos, "createReceita"),
		"  application/json\n      example full: {\"nome\":\"sopa\"}\n      example ext: external value https://ext.invalid/corpo.json (not fetched)\n    - autor",
		"    - autor: object\n        example: {\"n\":\"a\"}\n",
		"    - id: integer\n        example: 7\n",
		"    - nome: string, required\n        example: \"bolo\"\n        example: \"torta\"\n",
		"    - tags: array\n  sent as")
	contem(t, mustRun(t, "show", exemplos, "uploadFoto"),
		"  multipart/form-data\n      example: {\"arquivo\":\"conteudo-do-corpo\",\"titulo\":\"y\"}\n",
		"        example: \"conteudo-do-campo\"\n", "        example: \"titulo-ex\"\n")
	contem(t, mustRun(t, "show", exemplos30, "createItem"),
		"      example: \"a\"\n      example: \"b\"\n  so", "        example: \"azul\"\n", "        example: {\"k\":1}\n")
	// SPEC-013-06: Swagger 2.0, definição do corpo e campo.
	contem(t, mustRun(t, "show", exemplosV2, "createPet"), "  application/json\n      example: {\"nome\":\"rex\"}\n", "        example: \"nome-ex\"\n")
	contem(t, mustRun(t, "show", exemplosV2, "createTag"), "        example: \"rot-ex\"\n")
	// SPEC-013-26: sem exemplo, nenhuma linha.
	if out := mustRun(t, "show", exemplos, "semExemplos"); strings.Contains(out, "example") {
		t.Errorf("sem exemplos:\n%s", out)
	}
}

// SPEC-013-19: corte em 2.000 caracteres (runas do JSON compacto).
func TestShowExemploCortado(t *testing.T) {
	isolate(t)
	cabe, passa := strings.Repeat("é", 1998), strings.Repeat("é", 1999)
	esc, u := strings.Repeat("a", 1998)+"\nz", strings.Repeat("a", 1996)+"\x01z" // escape cruzaria o corte
	p := arquivo(t, fmt.Sprintf(`{"openapi":"3.1.0","info":{"title":"t","version":"1"},"paths":{"/a":{"get":{"operationId":"a","parameters":[
	 {"name":"cabe","in":"query","schema":{"type":"string","example":%q}},
	 {"name":"passa","in":"query","schema":{"type":"string","example":%q}},
	 {"name":"esc","in":"query","schema":{"type":"string","example":%q}},
	 {"name":"u","in":"query","schema":{"type":"string","example":%q}}],"responses":{"200":{"description":"ok"}}}}}}`, cabe, passa, esc, u))
	out := mustRun(t, "show", p, "a")
	contem(t, out, "      example: \""+cabe+"\"\n  passa", "      example: \""+passa+"… (truncated)\n",
		"      example: \""+strings.Repeat("a", 1998)+"… (truncated)\n", "      example: \""+strings.Repeat("a", 1996)+"… (truncated)\n")
}

// SPEC-013-12: --help e component:schemas não mostram exemplos.
func TestExemplosForaDaAjuda(t *testing.T) {
	isolate(t)
	mustRun(t, "api", "add", "ex", exemplos)
	outs := []string{
		mustRun(t, "ex", "receitas", "get", "--help"),
		mustRun(t, "ex", "receitas", "create", "--help"),
		mustRun(t, "component:schemas", "ex"),
		mustRun(t, "component:schemas", "ex", "Receita"),
		mustRun(t, "component:schemas", "ex", "Id"),
	}
	for _, out := range outs {
		for _, nao := range []string{"example:", "example ", "tag=a", "bolo", "comp1", "doschema", "irmao"} {
			if strings.Contains(out, nao) {
				t.Errorf("%q na ajuda:\n%s", nao, out)
			}
		}
	}
}

// semExemplos tira example e examples de todo objeto do JSON.
func semExemplos(v any) any {
	switch x := v.(type) {
	case map[string]any:
		delete(x, "example")
		delete(x, "examples")
		for _, y := range x {
			semExemplos(y)
		}
	case []any:
		for _, y := range x {
			semExemplos(y)
		}
	}
	return v
}

// SPEC-013-17: com e sem exemplos, a mesma requisição e a mesma recusa,
// por comando gerado, call e tool.
func TestExemplosNaoMudamEnvio(t *testing.T) {
	isolate(t)
	a := novoUpAlvo(t)
	com := `{"openapi":"3.1.0","info":{"title":"t","version":"1"},"paths":{"/r":{"post":{"operationId":"criar",
	 "parameters":[{"name":"q","in":"query","example":5,"schema":{"type":"integer","examples":[6]}}],
	 "requestBody":{"required":true,"content":{"application/json":{"example":{"nome":"e","n":9},
	   "schema":{"type":"object","required":["nome"],"properties":{"nome":{"type":"string","example":"x"},"n":{"type":"integer","minimum":1,"examples":[3]}}}}}},
	 "responses":{"200":{"description":"ok"}}}}}}`
	var v any
	if err := json.Unmarshal([]byte(com), &v); err != nil {
		t.Fatal(err)
	}
	sem, _ := json.Marshal(semExemplos(v))
	dir := t.TempDir()
	for name, s := range map[string]string{"com": com, "sem": string(sem)} {
		mustRun(t, "api", "add", name, arq(t, dir, name+".json", s), "--server", a.URL)
	}
	if strings.Contains(string(sem), "example") {
		t.Fatalf("sem exemplos: %s", sem)
	}
	csCom, _ := servirUp(t, "com", nil)
	csSem, _ := servirUp(t, "sem", nil)
	cs := map[string]*mcp.ClientSession{"com": csCom, "sem": csSem}
	envio := func(api string) []pedido {
		mustRun(t, api, "r", "create", "--q", "7", "--nome", "y", "--n", "2")
		g := a.last()
		mustRun(t, "call", api, "criar", "-p", "q=7", "-f", "nome=y", "-f", "n=2")
		c := a.last()
		if txt, isErr := chamarTool(t, cs[api], "r_create", map[string]any{"q": 7, "body": map[string]any{"nome": "y", "n": 2}}); isErr {
			t.Fatalf("%s: tool: %s", api, txt)
		}
		return []pedido{g, c, a.last()}
	}
	pc, ps := envio("com"), envio("sem")
	for i := range pc {
		mesmo(t, fmt.Sprintf("requisição %d", i), pc[i], ps[i])
		mesmo(t, fmt.Sprintf("interfaces %d", i), pc[0], pc[i])
	}
	n := a.n()
	for _, api := range []string{"com", "sem"} {
		if _, err := run(t, api, "r", "create", "--q", "7", "--nome", "y", "--n", "0"); err == nil {
			t.Errorf("%s: comando aceitou n=0", api)
		}
		if _, isErr := chamarTool(t, cs[api], "r_create", map[string]any{"body": map[string]any{"n": 2}}); !isErr {
			t.Errorf("%s: tool aceitou corpo sem nome", api)
		}
	}
	if a.n() != n {
		t.Errorf("inválido enviado: %d", a.n()-n)
	}
}

// SPEC-013-21: externalValue (URL e arquivo) nunca é buscado nem lido, no
// registro, no show e no servidor MCP.
func TestExternalValueNaoBuscado(t *testing.T) {
	isolate(t)
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Write([]byte(`"CONTEUDO-REMOTO"`))
	}))
	defer srv.Close()
	dir := t.TempDir()
	sent := arq(t, dir, "sentinela.json", `"CONTEUDO-SENTINELA"`)
	s := fmt.Sprintf(`{"openapi":"3.1.0","info":{"title":"t","version":"1"},"paths":{"/a":{"post":{"operationId":"a",
	 "parameters":[{"name":"q","in":"query","examples":{"r":{"externalValue":%q},"f":{"externalValue":%q},"rel":{"externalValue":"sentinela.json"}},"schema":{"type":"string"}}],
	 "requestBody":{"content":{"application/json":{"examples":{"r":{"externalValue":%q}},"schema":{"type":"object"}}}},
	 "responses":{"200":{"description":"ok"}}}}}}`, srv.URL+"/x.json", "file://"+filepath.ToSlash(sent), srv.URL+"/corpo.json")
	p := arq(t, dir, "s.json", s)
	mustRun(t, "api", "add", "ext", p, "--server", "http://127.0.0.1:9")
	outs := []string{mustRun(t, "show", p, "a"), mustRun(t, "show", "ext", "a")}
	contem(t, outs[0], "      example r: external value "+srv.URL+"/x.json (not fetched)", "      example rel: external value sentinela.json (not fetched)")
	cs, _ := servirUp(t, "ext", nil)
	for tool, err := range cs.Tools(t.Context(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(tool)
		outs = append(outs, string(b))
		if strings.Contains(string(b), "external") || strings.Contains(string(b), srv.URL) {
			t.Errorf("externo na tool: %s", b)
		}
	}
	for _, out := range outs {
		if strings.Contains(out, "CONTEUDO-") {
			t.Errorf("conteúdo externo lido: %s", out)
		}
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("%d requisições ao externalValue", n)
	}
	if _, err := os.Stat(sent); err != nil {
		t.Fatal(err)
	}
}

// SPEC-013-23: nome de exemplo e URL com caractere invisível saem limpos.
// SPEC-013-13: $ref da 3.1 com irmão que não é exemplo mantém só o exemplo
// do componente (uma linha no show, nada ao lado do $ref na tool).
func TestShowExemploNomeInvisivelERefComIrmao(t *testing.T) {
	isolate(t)
	p := arquivo(t, `{"openapi":"3.1.0","info":{"title":"t","version":"1"},"paths":{"/a":{"post":{"operationId":"a","parameters":[
	 {"name":"q","in":"query","examples":{"n\u202ex\u200b":{"value":1},"u":{"externalValue":"https://h.invalid/a\u202eb\u200b.json"}},"schema":{"type":"integer"}},
	 {"name":"r","in":"query","schema":{"$ref":"#/components/schemas/N","description":"irmão"}}],
	 "requestBody":{"content":{"application/json":{"schema":{"type":"object","properties":{"o":{"$ref":"#/components/schemas/O","description":"irmão"}}}}}},
	 "responses":{"200":{"description":"ok"}}}}},
	 "components":{"schemas":{"N":{"type":"integer","example":42},"O":{"type":"object","example":{"k":1}}}}}`)
	out := mustRun(t, "show", p, "a")
	if strings.ContainsAny(out, "\u202e\u200b") {
		t.Errorf("invisível cru:\n%q", out)
	}
	contem(t, out, "      example n x : 1\n", "      example u: external value https://h.invalid/a b .json (not fetched)\n",
		"  r                    query   integer. irmão\n      example: 42\n", "    - o: object. irmão\n        example: {\"k\":1}\n  sent")
	if strings.Count(out, "example: 42") != 1 || strings.Count(out, `example: {"k":1}`) != 1 {
		t.Errorf("exemplo repetido:\n%s", out)
	}
	mustRun(t, "api", "add", "irmao", p, "--server", "http://127.0.0.1:9")
	cs, _ := servirUp(t, "irmao", nil)
	for tool, err := range cs.Tools(t.Context(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(tool.InputSchema)
		var s struct {
			Properties map[string]map[string]any
			Defs       map[string]map[string]any `json:"$defs"`
		}
		json.Unmarshal(b, &s)
		o := s.Properties["body"]["properties"].(map[string]any)["o"].(map[string]any)
		if s.Properties["r"]["examples"] != nil || o["examples"] != nil || o["$ref"] != "#/$defs/O" {
			t.Errorf("exemplo ao lado do $ref: %s", b)
		}
		if fmt.Sprint(s.Defs["N"]["examples"]) != "[42]" || fmt.Sprint(s.Defs["O"]["examples"]) != "[map[k:1]]" {
			t.Errorf("$defs: %s", b)
		}
	}
}
