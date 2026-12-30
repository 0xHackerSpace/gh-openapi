package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/catalog"
	"github.com/0xHackerSpace/gh-openapi/internal/registry"
	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/spf13/pflag"
)

const (
	depreciadas   = "../testdata/deprecated.yaml"
	depreciadasV2 = "../testdata/deprecated-swagger2.yaml"
)

const linhaDeprecated = "Deprecated: this operation is deprecated."

// fontes registra a fixture como "dep" (chamando base) e devolve as três
// formas de apontar para ela: arquivo, URL e nome.
func fontes(t *testing.T, fixture, base string) []string {
	t.Helper()
	isolate(t)
	body, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	f := newFakeAPI(t, string(body))
	mustRun(t, "api", "add", "dep", f.spec(), "--server", base)
	return []string{fixture, f.spec(), "dep"}
}

// SPEC-014-01, 02, 03, 26.
func TestDeprecatedListEShow(t *testing.T) {
	for _, fixture := range []string{depreciadas, depreciadasV2} {
		for _, src := range fontes(t, fixture, "http://dep.example.com") {
			out := mustRun(t, "list", src)
			contem(t, out, "/itens       ", "[deprecated] Lista itens", "[deprecated]\n")
			for _, l := range strings.Split(out, "\n") {
				if strings.HasPrefix(l, "listVivos") && strings.Contains(l, "deprecated") {
					t.Errorf("%s: marca em %q", src, l)
				}
			}
			if out := mustRun(t, "list", src, "--filter", "deprecated"); out != "" {
				t.Errorf("%s: --filter achou a marca: %q", src, out)
			}
			contem(t, mustRun(t, "list", src, "--tag", "antigos"), "listItens")
			out = mustRun(t, "show", src, "listItens")
			contem(t, out, "Lista itens\n"+linhaDeprecated+"\n")
			if strings.Index(out, "Descricao longa") < strings.Index(out, linhaDeprecated) {
				t.Errorf("%s: marca depois da descrição:\n%s", src, out)
			}
			contem(t, mustRun(t, "show", src, "deleteItem"), "DELETE /itens/{id}\n"+linhaDeprecated+"\n")
			if out := mustRun(t, "show", src, "listVivos"); strings.Contains(out, "deprecated") {
				t.Errorf("%s: %s", src, out)
			}
		}
	}
}

// SPEC-014-04 a 07, 26.
func TestDeprecatedAjuda(t *testing.T) {
	for _, fixture := range []string{depreciadas, depreciadasV2} {
		fontes(t, fixture, "http://dep.example.com")
		contem(t, mustRun(t, "dep", "itens", "list", "--help"), "Lista itens\n"+linhaDeprecated+"\n")
		contem(t, mustRun(t, "dep", "itens", "delete", "--help"), linhaDeprecated)
		if out := mustRun(t, "dep", "vivos", "list", "--help"); strings.Contains(out, "deprecated") {
			t.Errorf("sem a marca:\n%s", out)
		}
		out := mustRun(t, "dep", "itens")
		contem(t, out, "[deprecated] Lista itens", "[deprecated]\n")
		if err := os.WriteFile(aliasDep(), []byte("velhos listar = GET /itens\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		contem(t, mustRun(t, "dep", "velhos", "listar", "--help"), linhaDeprecated, "Alias")
		contem(t, mustRun(t, "dep", "velhos"), "[deprecated] Lista itens")
	}
	for _, fixture := range []string{depreciadas, depreciadasV2} {
		subcomandoDeprecated(t, fixture)
	}
	fontes(t, depreciadas, "http://dep.example.com")
	// Parâmetros: com flag, sem flag, de credencial, com content e marca
	// também no schema; a marca sai uma vez.
	help := mustRun(t, "dep", "itens", "list", "--help")
	contem(t, help,
		"query q: string, deprecated. Busca", "query antigo: string, deprecated\n", "query input: string, deprecated; no flag",
		"header X-Api-Key: string, deprecated; ", "query filtro: deprecated", "query cor: string, deprecated\n", "query cor2: string\n")
	contem(t, mustRun(t, "show", depreciadas, "listItens"),
		"string, deprecated. Busca\n", "antigo               query   string, deprecated\n",
		"X-Api-Key            header  string, deprecated\n", "sess                 cookie  string, deprecated\n",
		"filtro               query   object, deprecated\n", "cor2                 query   string\n")
	if strings.Contains(help, "deprecated, deprecated") {
		t.Errorf("marca repetida:\n%s", help)
	}
}

// subcomandoDeprecated: a marca em Subcommands:, com um apelido sob outro
// comando (o DELETE, que existe nas duas fixtures).
func subcomandoDeprecated(t *testing.T, fixture string) {
	fontes(t, fixture, "http://dep.example.com")
	if err := os.WriteFile(aliasDep(), []byte("vivos list velho = DELETE /itens/{id}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	contem(t, mustRun(t, "dep", "vivos", "list", "--help"), "Subcommands:", "velho (see gh openapi dep vivos list velho --help) [deprecated]\n")
}

func aliasDep() string { return registry.AliasFile("dep") }

// SPEC-014-10: nomes, flags e requisição iguais com e sem a marca.
func TestDeprecatedMesmaRequisicao(t *testing.T) {
	fontes(t, depreciadas, "http://dep.example.com")
	capturaStderr(t)
	com := mustRun(t, "dep", "itens", "list", "--q", "x", "--dry-run")
	sem := mustRun(t, "dep", "vivos", "list", "--q", "x", "--dry-run")
	if com != strings.Replace(sem, "/vivos", "/itens", 1) {
		t.Errorf("dry-run:\n%s\n%s", com, sem)
	}
}

// SPEC-014-11, 13, 15.
func TestDeprecatedAviso(t *testing.T) {
	for _, status := range []int{200, 404} {
		for _, fixture := range []string{depreciadas, depreciadasV2} {
			a := novoAlvo(t, status)
			url := fontes(t, fixture, a.URL)[1]
			errw := capturaStderr(t)
			chama := func(args ...string) (string, string, string) {
				errw.Reset()
				out, err := run(t, args...)
				return out, fmt.Sprint(err), errw.String()
			}
			const aviso = "warning: deprecated operation: GET /itens\n"
			for _, args := range [][]string{
				{"dep", "itens", "list"}, {"dep", "itens", "list", "--dry-run"},
				{"call", "dep", "listItens"}, {"call", "dep", "listItens", "--dry-run"},
				{"call", fixture, "listItens", "--server", a.URL},
				{"call", url, "listItens", "--server", a.URL},
			} {
				out, err, w := chama(args...)
				if w != aviso {
					t.Errorf("%v: stderr %q", args, w)
				}
				sem := append([]string(nil), args...)
				for i := range sem {
					switch sem[i] {
					case "itens":
						sem[i] = "vivos"
					case "listItens":
						sem[i] = "listVivos"
					}
				}
				out2, err2, w2 := chama(sem...)
				if w2 != "" || err != err2 || out != strings.Replace(out2, "/vivos", "/itens", 1) {
					t.Errorf("%v (%d): %q %q / %q %q %q", args, status, out, err, out2, err2, w2)
				}
			}
			// Recusada na validação: sem aviso.
			if _, err, w := chama("dep", "itens", "delete", "--id", "x", "--yes"); !strings.Contains(err, "nothing was sent") || strings.Contains(w, "deprecated") {
				t.Errorf("recusada: %q %q", err, w)
			}
		}
	}
}

// SPEC-014-12 e a decisão 1: o aviso vem antes da pergunta, e continua no
// DELETE recusado sem terminal ou cancelado.
func TestDeprecatedDelete(t *testing.T) {
	for _, fixture := range []string{depreciadas, depreciadasV2} {
		deleteDeprecated(t, fixture)
	}
}

func deleteDeprecated(t *testing.T, fixture string) {
	a := novoAlvo(t, 200)
	fontes(t, fixture, a.URL)
	const aviso = "warning: deprecated operation: DELETE /itens/{id}\n"
	del := []string{"dep", "itens", "delete", "--id", "1"}

	errw := capturaStderr(t)
	isTerminal = func() bool { return false }
	if _, err := run(t, del...); err == nil || !strings.Contains(err.Error(), "was not sent") || errw.String() != aviso {
		t.Errorf("sem terminal: %v %q", err, errw)
	}
	terminal(t, "n\n")
	var tudo bytes.Buffer // stderr e stdout juntos, para a ordem
	stderr = &tudo
	if err := Run(del, &tudo); err == nil || !strings.Contains(err.Error(), "canceled") {
		t.Errorf("n: %v", err)
	}
	if w, q := strings.Index(tudo.String(), aviso), strings.Index(tudo.String(), "[y/N]"); w < 0 || q < w {
		t.Errorf("ordem: %q", tudo.String())
	}
	if a.n() != 0 {
		t.Error("DELETE enviado")
	}
}

// SPEC-014-14: um aviso por chamada, não por página.
func TestDeprecatedPaginado(t *testing.T) {
	for _, fixture := range []string{depreciadas, depreciadasV2} {
		paginadoDeprecated(t, fixture)
	}
}

func paginadoDeprecated(t *testing.T, fixture string) {
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		next := "null"
		if n < 3 {
			next = fmt.Sprintf(`"http://%s/itens?page=%d"`, r.Host, n+1)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"items":[%d],"next":%s}`, n, next)
	}))
	t.Cleanup(srv.Close)
	fontes(t, fixture, srv.URL)
	errw := capturaStderr(t)
	out := mustRun(t, "dep", "itens", "list", "--paginate")
	if n != 3 || strings.Count(errw.String(), "deprecated") != 1 {
		t.Errorf("%d páginas: %q %q", n, out, errw)
	}
}

// SPEC-014-02: a operação com a palavra no id, caminho ou resumo é achada.
func TestDeprecatedFiltroAchaPalavra(t *testing.T) {
	isolate(t)
	ok := `"responses":{"200":{"description":"ok"}}`
	p := arquivo(t, `{"openapi":"3.1.0","info":{"title":"t","version":"1"},"paths":{
	 "/a":{"get":{"operationId":"listDeprecated",`+ok+`}},
	 "/deprecated":{"get":{"operationId":"b",`+ok+`}},
	 "/c":{"get":{"operationId":"c","summary":"Itens deprecated","deprecated":true,`+ok+`}},
	 "/d":{"get":{"operationId":"marcada","deprecated":true,`+ok+`}}}}`)
	out := mustRun(t, "list", p, "--filter", "deprecated")
	contem(t, out, "listDeprecated", "/deprecated", "[deprecated] Itens deprecated")
	if strings.Contains(out, "marcada") {
		t.Errorf("achou só pela marca:\n%s", out)
	}
}

// SPEC-014-10: a mesma spec com e sem a marca tem os mesmos comandos, tools e
// flags.
func TestDeprecatedMesmasFlags(t *testing.T) {
	comandos := func(path string) []string {
		doc, err := spec.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		c, _ := catalog.Build(doc, nil)
		var out []string
		for _, e := range c.Entries {
			s := strings.Join(e.Words, " ") + " " + e.Tool + ":"
			newFlags(e).fs.VisitAll(func(f *pflag.Flag) { s += " " + f.Name + "=" + f.Value.Type() })
			out = append(out, s)
		}
		return out
	}
	for _, fixture := range []string{depreciadas, depreciadasV2} {
		body, err := os.ReadFile(fixture)
		if err != nil {
			t.Fatal(err)
		}
		sem := regexp.MustCompile(`(?m)^ *deprecated: true\n|, deprecated: true`).ReplaceAllString(string(body), "")
		if strings.Contains(sem, "deprecated: true") {
			t.Fatalf("%s: sobrou marca", fixture)
		}
		if com, got := comandos(fixture), comandos(arquivo(t, sem)); !slices.Equal(com, got) {
			t.Errorf("%s:\n%q\n%q", fixture, com, got)
		}
	}
}

// SPEC-014-25: spec sem deprecated nem externalDocs não ganha marca, bloco
// nem aviso em list, show, ajuda, component:schemas, chamadas e tools.
func TestSemCamposSaidaSemMarcas(t *testing.T) {
	for _, fixture := range []string{nomes, "../testdata/paginacao.yaml", "../testdata/swagger2.yaml"} {
		isolate(t)
		a := novoAlvo(t, 200)
		errw := capturaStderr(t)
		mustRun(t, "api", "add", "x", fixture, "--server", a.URL)
		doc, c := func() (*openapi3.T, *catalog.Catalog) {
			doc, _, c, _, err := apiCatalog("x")
			if err != nil {
				t.Fatal(err)
			}
			return doc, c
		}()
		all := mustRun(t, "list", "x") + mustRun(t, "x", "--help")
		for _, o := range spec.Operations(doc) {
			all += mustRun(t, "show", "x", o.Method+" "+o.Path)
		}
		for _, e := range c.Entries {
			args := append([]string{"x"}, e.Words...)
			all += mustRun(t, append(args, "--help")...)
			// Sem os valores obrigatórios algumas são recusadas; importa a saída.
			out, _ := run(t, append(args, "--dry-run")...)
			all += out
		}
		if doc.Components != nil {
			for n := range doc.Components.Schemas {
				all += mustRun(t, "component:schemas", "x", n)
			}
		}
		cs, mcpErr := servir(t, "x")
		for name, tool := range nomesDasTools(t, cs) {
			b, _ := json.Marshal(tool)
			text, _ := chamarTool(t, cs, name, map[string]any{})
			all += string(b) + text
		}
		all += errw.String() + mcpErr.String()
		for _, nao := range []string{"deprecated", "Deprecated", "External docs"} {
			if strings.Contains(all, nao) {
				t.Errorf("%s: %q na saída", fixture, nao)
			}
		}
	}
}
