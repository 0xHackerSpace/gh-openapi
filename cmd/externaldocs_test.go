package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// SPEC-014-16 a 19, 26.
func TestExternalDocs(t *testing.T) {
	const bloco = "\nExternal docs:\n" +
		"  operation: https://docs.example.com/list — Como listar\n" +
		"  tag itens: https://docs.example.com/tags/itens?v=1#topo\n" +
		"  tag antigos: https://docs.example.com/tags/antigos — Antigos\n" +
		"  API: https://docs.example.com/api — Guia da API\n\n"
	for _, fixture := range []string{depreciadas, depreciadasV2} {
		for _, src := range fontes(t, fixture, "http://dep.example.com") {
			contem(t, mustRun(t, "show", src, "listItens"), bloco)
			contem(t, mustRun(t, "show", src, "deleteItem"), "\nExternal docs:\n  API: https://docs.example.com/api — Guia da API\n\n")
			contem(t, mustRun(t, "component:schemas", src, "Cor"), "\nExternal docs: https://docs.example.com/cor — Cores\n\n")
			if out := mustRun(t, "component:schemas", src, "Pagina"); strings.Contains(out, "External") {
				t.Errorf("%s: %s", src, out)
			}
		}
	}
}

// SPEC-014-17, 22, 23, 26: item null em tags, links omitidos sem erro e senha
// ausente.
func TestExternalDocsOmitidoESenha(t *testing.T) {
	const (
		raiz = `"externalDocs":{"url":"/relativa","description":"SOME"},
	 "tags":[null,{"name":"a","externalDocs":{"url":"https://usuario:SENHA-falsa@docs.example.com/t"}}],
	 "paths":{"/a":{"get":{"operationId":"a","tags":["a"],"externalDocs":{"url":"ftp://x","description":"SOME"},"responses":{"200":{"description":"ok"}}}}}`
		schemas = `{"S":{"type":"string","externalDocs":{"url":"https://usuario:SENHA-falsa@docs.example.com/s"}},
	  "R":{"type":"string","externalDocs":{"url":"mailto:a@example.com"}}}`
	)
	for versao, body := range map[string]string{
		"3.1": `{"openapi":"3.1.0","info":{"title":"t","version":"1"},` + raiz + `,"components":{"schemas":` + schemas + `}}`,
		"2.0": `{"swagger":"2.0","info":{"title":"t","version":"1"},` + raiz + `,"definitions":` + schemas + `}`,
	} {
		isolate(t)
		p := arquivo(t, body)
		out := mustRun(t, "show", p, "a")
		contem(t, out, "\nExternal docs:\n  tag a: https://docs.example.com/t\n")
		out += mustRun(t, "component:schemas", p, "S")
		contem(t, out, "External docs: https://docs.example.com/s\n")
		r := mustRun(t, "component:schemas", p, "R")
		for _, nao := range []string{"SENHA", "usuario", "xxxxx", "SOME", "relativa"} {
			if strings.Contains(out+r, nao) {
				t.Errorf("%s: %q em:\n%s%s", versao, nao, out, r)
			}
		}
		if strings.Contains(r, "External") {
			t.Errorf("%s: %s", versao, r)
		}
	}
}

// SPEC-014-22: api add e api refresh não repetem a URL inválida com senha.
func TestApiAddNaoRepeteSenhaDeExternalDocs(t *testing.T) {
	ed := func(de string) string {
		return `"externalDocs":{"url":"https://u:SENHA-` + de + `@docs.example.com/%zz"}`
	}
	ok := `"responses":{"200":{"description":"ok"}}`
	for versao, body := range map[string]string{
		"3.1": `{"openapi":"3.1.0","info":{"title":"t","version":"1"},` + ed("raiz") + `,"tags":[{"name":"a",` + ed("tag") + `}],` +
			`"paths":{"/a":{"get":{"tags":["a"],` + ed("op") + `,` + ok + `}}},"components":{"schemas":{"S":{"type":"string",` + ed("schema") + `}}}}`,
		"3.0": `{"openapi":"3.0.3","info":{"title":"t","version":"1"},` + ed("raiz") + `,"paths":{}}`,
		"2.0": `{"swagger":"2.0","info":{"title":"t","version":"1"},` + ed("raiz") + `,"tags":[{"name":"a",` + ed("tag") + `}],` +
			`"paths":{"/a":{"get":{"tags":["a"],` + ed("op") + `,` + ok + `}}},"definitions":{"S":{"type":"string",` + ed("schema") + `}}}`,
	} {
		isolate(t)
		errw := capturaStderr(t)
		f := newFakeAPI(t, body)
		a := novoAlvo(t, 200)
		out := mustRun(t, "api", "add", "x", f.spec(), "--server", a.URL)
		out2 := mustRun(t, "api", "refresh", "x")
		for _, s := range []string{out, out2} {
			contem(t, s, "Validation warnings", "url is incorrect")
		}
		all := out + out2
		outras := [][]string{{"api", "show", "x"}, {"list", "x"}, {"x", "--help"}, {"component:schemas", "x"}}
		if versao != "3.0" {
			outras = append(outras, []string{"show", "x", "GET /a"}, []string{"component:schemas", "x", "S"},
				[]string{"x", "a", "get", "--help"}, []string{"x", "a", "get", "--dry-run"}, []string{"x", "a", "get"},
				[]string{"call", "x", "GET /a", "--dry-run"}, []string{"call", "x", "GET /a"}, []string{"call", "x", "GET /a", "-p", "nada=1"})
		}
		for _, args := range outras {
			o, err := run(t, args...)
			all += o + fmt.Sprint(err)
		}
		cs, mcpErr := servir(t, "x")
		for name := range nomesDasTools(t, cs) {
			b, _ := json.Marshal(nomesDasTools(t, cs)[name])
			text, _ := chamarTool(t, cs, name, map[string]any{})
			all += string(b) + text
		}
		all += mcpErr.String() + errw.String()
		if strings.Contains(all, "SENHA") {
			t.Errorf("%s: senha na saída:\n%s", versao, all)
		}
	}
}

// SPEC-014-24, 26: nada faz requisição ao endereço de um externalDocs.
func TestExternalDocsNuncaBuscado(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { n.Add(1) }))
	t.Cleanup(srv.Close)
	ed := `"externalDocs":{"url":"` + srv.URL + `/doc"}`
	raiz := ed + `,"tags":[{"name":"a",` + ed + `}],"paths":{"/a":{"get":{"operationId":"a","tags":["a"],` + ed + `,"responses":{"200":{"description":"ok"}}}}}`
	schemas := `{"S":{"type":"string",` + ed + `}}`
	for _, body := range []string{
		`{"openapi":"3.1.0","info":{"title":"t","version":"1"},` + raiz + `,"components":{"schemas":` + schemas + `}}`,
		`{"swagger":"2.0","info":{"title":"t","version":"1"},` + raiz + `,"definitions":` + schemas + `}`,
	} {
		isolate(t)
		alvo := novoAlvo(t, 200)
		p := arquivo(t, body)
		mustRun(t, "api", "add", "x", p, "--server", alvo.URL)
		mustRun(t, "api", "refresh", "x")
		mustRun(t, "list", "x")
		contem(t, mustRun(t, "show", "x", "a"), srv.URL+"/doc")
		contem(t, mustRun(t, "component:schemas", "x", "S"), srv.URL+"/doc")
		mustRun(t, "x", "--help")
		contem(t, mustRun(t, "x", "a", "get", "--help"), "gh openapi x a get [flags]")
		mustRun(t, "x", "a", "get")
		cs, _ := servir(t, "x")
		for name := range nomesDasTools(t, cs) {
			if text, isErr := chamarTool(t, cs, name, map[string]any{}); isErr {
				t.Error(text)
			}
		}
		if alvo.n() != 2 || n.Load() != 0 {
			t.Errorf("%d chamadas à API, %d ao externalDocs", alvo.n(), n.Load())
		}
	}
}
