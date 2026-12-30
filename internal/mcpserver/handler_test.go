package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
)

// bearer é a credencial de teste presa à origem do servidor de teste.
func bearer(base string) func() (*credential.Credential, error) {
	return func() (*credential.Credential, error) {
		return &credential.Credential{API: "teste", Value: sentinela, Source: "login",
			Scheme: credential.Scheme{Name: "bearer", Kind: credential.Bearer, Header: "Authorization"},
			Origin: credential.OriginOf(base)}, nil
	}
}

// T06: validação recusa sem enviar, nomeando a propriedade e a regra
// (SPEC-004-18, 26).
func TestChamadaValidacao(t *testing.T) {
	a := novaAPI(t)
	cs, _ := conectar(t, mcpFixture, a.URL, nil, nil)
	for _, c := range []struct {
		tool string
		args map[string]any
		want []string
	}{
		{"items_get", map[string]any{}, []string{"slug", "required and missing"}},
		{"items_list", map[string]any{"n": "abc"}, []string{"- n:"}},
		{"items_list", map[string]any{"kind": "c"}, []string{"- kind:", "allowed values: a, b"}},
		{"items_list", map[string]any{"q": "longo demais"}, []string{"- q:"}},
		{"items_create", map[string]any{"body": map[string]any{"name": "nome longo demais"}}, []string{"body/name"}},
		{"items_create", map[string]any{}, []string{"body"}},
		{"items_list", map[string]any{"X-Mode": sentinela}, []string{"- X-Mode:", "enum"}},
		{"items_list", map[string]any{"X-Code": sentinela}, []string{"- X-Code:", "pattern"}},
	} {
		text, isErr := chamar(t, cs, c.tool, c.args)
		if !isErr || !strings.Contains(text, "nothing was sent") {
			t.Errorf("%s %v: %q", c.tool, c.args, text)
		}
		for _, w := range c.want {
			if !strings.Contains(text, w) {
				t.Errorf("%s %v: sem %q em %q", c.tool, c.args, w, text)
			}
		}
		if strings.Contains(text, sentinela) {
			t.Errorf("%s: o valor do header voltou: %q", c.tool, text)
		}
	}
	if n := len(a.pedidos()); n != 0 {
		t.Errorf("%d requisições com valor inválido", n)
	}
}

// T06: resultado com status e corpo, IsError >= 400, DELETE sem pergunta,
// corpo não JSON, entradas recusadas e o servidor seguindo depois de cada
// erro (SPEC-004-07, 14, 16, 19, 20).
func TestChamadaResultado(t *testing.T) {
	a := novaAPI(t)
	cs, _ := conectar(t, mcpFixture, a.URL, nil, nil)
	ok := func() {
		t.Helper()
		if text, isErr := chamar(t, cs, "public_get", nil); isErr || !strings.HasPrefix(text, "HTTP 200 OK\n") {
			t.Fatalf("chamada válida depois do erro: %q", text)
		}
	}
	a.set("/items/x", 404)
	text, isErr := chamar(t, cs, "items_get", map[string]any{"slug": "x"})
	if !isErr || !strings.HasPrefix(text, "HTTP 404 Not Found\n") || !strings.Contains(text, `"uri":"/items/x"`) {
		t.Errorf("404: %v %q", isErr, text)
	}
	ok()
	a.set("/public", 500)
	if text, isErr := chamar(t, cs, "public_get", nil); !isErr || !strings.HasPrefix(text, "HTTP 500") {
		t.Errorf("500: %q", text)
	}
	a.set("/public", 0)
	a.set("/items/y", 204)
	if text, isErr := chamar(t, cs, "items_delete", map[string]any{"slug": "y"}); isErr || text != "HTTP 204 No Content\n" {
		t.Errorf("DELETE: %v %q", isErr, text)
	}
	if p := a.pedidos(); p[len(p)-1].Method != "DELETE" {
		t.Errorf("DELETE não enviado: %+v", p[len(p)-1])
	}
	n := len(a.pedidos())
	for _, c := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"upload_create", nil, "body: value is required"}, // SPEC-006-04: multipart aceito; corpo obrigatório
		{"items_list", map[string]any{"Authorization": "x"}, "unknown parameter: Authorization"},
		{"items_list", map[string]any{"server": "http://outro"}, "unknown parameter: server"},
		{"items_list", map[string]any{"body": "x"}, "unknown parameter: body"},
		{"items_list", map[string]any{"q": map[string]any{"a": 1}}, "object is not accepted"},
	} {
		text, isErr := chamar(t, cs, c.tool, c.args)
		if !isErr || !strings.Contains(text, c.want) {
			t.Errorf("%s %v: %q", c.tool, c.args, text)
		}
		ok()
		n++ // a chamada válida
	}
	if got := len(a.pedidos()); got != n {
		t.Errorf("%d requisições, esperava %d (recusas não enviam)", got, n)
	}
	if text, isErr := chamar(t, cs, "search_get", nil); isErr || !strings.HasPrefix(text, "HTTP 200") {
		t.Errorf("GET com corpo não JSON opcional: %q", text)
	}
	// Parâmetro e campo slug, query array, parâmetro chamado body, inteiro
	// grande com os mesmos dígitos.
	body := `{"slug":"no-corpo","name":"a","n":9223372036854775807}`
	if _, isErr := chamar(t, cs, "items_update", json.RawMessage(`{"slug":"no-caminho","body":`+body+`}`)); isErr {
		t.Fatal("update")
	}
	p := a.pedidos()[len(a.pedidos())-1]
	if p.URL != "/items/no-caminho" || p.Body != body || p.Header.Get("Content-Type") != "application/json" {
		t.Errorf("update: %+v", p)
	}
	args := json.RawMessage(`{"tagIds":[1,2],"query_body":"b","query_filter_name":"f","n":9007199254740993,"q":null}`)
	if text, isErr := chamar(t, cs, "items_list", args); isErr {
		t.Fatalf("list: %q", text)
	}
	p = a.pedidos()[len(a.pedidos())-1]
	if p.URL != "/items?body=b&filter%5Bname%5D=f&n=9007199254740993&tagIds=1&tagIds=2" {
		t.Errorf("query: %s", p.URL)
	}
	if text, isErr := chamar(t, cs, "items_list", map[string]any{"tagIds": []any{"x"}}); !isErr || !strings.Contains(text, "tagIds") {
		t.Errorf("tagIds inválido: %q", text)
	}
}

// T06: erro de rede e redirect recusado viram resultado de erro e o
// servidor segue (SPEC-004-07).
func TestChamadaRedeERedirect(t *testing.T) {
	// Porta 1 é privilegiada: nenhum teste consegue escutar nela, ao contrário
	// da porta de um servidor fechado, que outro teste pode reaproveitar (#108).
	cs, _ := conectar(t, mcpFixture, "http://127.0.0.1:1", nil, nil)
	if text, isErr := chamar(t, cs, "public_get", nil); !isErr || !strings.Contains(text, "connect") {
		t.Errorf("rede: %q", text)
	}
	if text, isErr := chamar(t, cs, "public_get", nil); !isErr || text == "" {
		t.Errorf("segunda chamada: %q", text)
	}

	a := novaAPI(t)
	outra := novaAPI(t)
	a.redir = outra.URL + "/items"
	cs, _ = conectar(t, mcpFixture, a.URL, bearer(a.URL), nil)
	text, isErr := chamar(t, cs, "items_list", nil)
	if !isErr || !strings.Contains(text, "not followed") || strings.Contains(text, sentinela) {
		t.Errorf("redirect: %q", text)
	}
	if len(outra.pedidos()) != 0 {
		t.Error("o redirect foi seguido")
	}
	a.mu.Lock()
	a.redir = ""
	a.mu.Unlock()
	if _, isErr := chamar(t, cs, "items_list", nil); isErr {
		t.Error("chamada depois do redirect")
	}
}

// T07: chamadas simultâneas devolvem cada uma o próprio resultado e só os
// próprios avisos; o aviso de pattern sai em toda chamada que o usa
// (SPEC-004-21, 27).
func TestChamadasSimultaneas(t *testing.T) {
	a := novaAPI(t)
	cs, _ := conectar(t, mcpFixture, a.URL, nil, nil)
	type res struct {
		text  string
		isErr bool
	}
	out := make([]res, 20)
	var wg sync.WaitGroup
	for i := range out {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if i%2 == 0 {
				out[i].text, out[i].isErr = chamar(t, cs, "items_list", map[string]any{"code": fmt.Sprintf("c%d", i)})
			} else {
				out[i].text, out[i].isErr = chamar(t, cs, "items_get", map[string]any{"slug": fmt.Sprintf("s%d", i)})
			}
		}()
	}
	wg.Wait()
	for i, r := range out {
		want, aviso := fmt.Sprintf(`/items/s%d"`, i), false
		if i%2 == 0 {
			want, aviso = fmt.Sprintf(`/items?code=c%d"`, i), true
		}
		if r.isErr || !strings.Contains(r.text, want) || strings.Count(r.text, `"uri"`) != 1 {
			t.Errorf("%d: %q", i, r.text)
		}
		if got := strings.Count(r.text, "warning: pattern"); (got == 1) != aviso || got > 1 {
			t.Errorf("%d: avisos %d em %q", i, got, r.text)
		}
	}
}

// T13: pânico no handler vira resultado de erro sem o valor dele, e o
// servidor segue (SPEC-004-07, 25).
func TestPanicoSemSegredo(t *testing.T) {
	a := novaAPI(t)
	var mu sync.Mutex
	panico := true
	auth := func() (*credential.Credential, error) {
		mu.Lock()
		defer mu.Unlock()
		if panico {
			panic("credencial " + sentinela)
		}
		return bearer(a.URL)()
	}
	cs, _ := conectar(t, mcpFixture, a.URL, auth, nil)
	text, isErr := chamar(t, cs, "items_list", nil)
	if !isErr || strings.Contains(text, sentinela) || !strings.Contains(text, "internal error") {
		t.Errorf("pânico: %q", text)
	}
	mu.Lock()
	panico = false
	mu.Unlock()
	if text, isErr := chamar(t, cs, "items_list", nil); isErr || strings.Contains(text, sentinela) {
		t.Errorf("depois do pânico: %q", text)
	}
	list, _ := cs.ListTools(context.Background(), nil)
	if b, _ := json.Marshal(list); strings.Contains(string(b), sentinela) {
		t.Error("sentinela na lista de tools")
	}
}

// SPEC-012-08, 09, 10, 21 e 22: lista e objeto em parâmetro de path, na
// ordem informada (o objeto vai como json.RawMessage: um map seria
// reordenado pelo cliente), com o mesmo caminho da CLI (cmd/estilos_test.go).
func TestEstilosDePath(t *testing.T) {
	a := novaAPI(t)
	cs, _ := conectar(t, "../../testdata/estilos.yaml", a.URL, nil, nil)
	ts := tools(t, cs)
	for _, name := range []string{"bad_form_get", "bad_deep_object_get", "bad_space_delimited_get", "bad_weird_get"} {
		if ts[name] == nil {
			t.Errorf("a tool %s sumiu de tools/list", name)
		}
	}
	for _, c := range []struct {
		tool string
		args string
		want string
	}{
		{"matrix_e_list_get", `{"color":["brown","a,b","black"]}`, "/matrix-e-list/;color=brown;color=a%2Cb;color=black"},
		{"label_n_list_get", `{"color":["z","a"]}`, "/label-n-list/.z,a"},
		{"matrix_e_object_get", `{"color":{"R":100,"G":200,"B":150}}`, "/matrix-e-object/;R=100;G=200;B=150"},
		{"simple_n_object_get", `{"color":{"B":1,"A":2}}`, "/simple-n-object/B,1,A,2"},
		{"matrix_n_list_get", `{"color":[""]}`, "/matrix-n-list/;color"},
		{"v_int_get", `{"ids":[9007199254740993,"9223372036854775807"]}`, "/v-int/.9007199254740993,9223372036854775807"},
		{"v_obj_get", `{"rgb":{"R":9223372036854775807}}`, "/v-obj/;R=9223372036854775807"},
		{"v_anyof_get", `{"ids":[1,2]}`, "/v-anyof/.1,2"},
		{"v_allof_get", `{"ids":[1,2]}`, "/v-allof/1,2"},
		// objeto em query passou a ser aceito (SPEC-018); em header segue recusado
		{"v_obj_get", `{"rgb":{"R":1},"q":{"a":"b"}}`, "/v-obj/;R=1?a=b"},
	} {
		if ts[c.tool] == nil {
			t.Fatalf("sem a tool %s", c.tool)
		}
		n := len(a.pedidos())
		text, isErr := chamar(t, cs, c.tool, json.RawMessage(c.args))
		got := a.pedidos()
		if isErr || len(got) != n+1 || got[n].URL != c.want {
			t.Errorf("%s %s: %q %v, quer %q", c.tool, c.args, text, isErr, c.want)
		}
	}
	n := len(a.pedidos())
	for _, c := range []struct{ tool, args, want string }{
		{"matrix_n_list_get", `{"color":[]}`, "required and missing"},
		{"matrix_n_object_get", `{"color":{}}`, "required and missing"},
		{"bad_form_get", `{"color":"x"}`, `style "form" is not valid for a path parameter`},
		{"v_obj_get", `{"rgb":{"R":null}}`, `property "R" is null`},
	} {
		text, isErr := chamar(t, cs, c.tool, json.RawMessage(c.args))
		if !isErr || !strings.Contains(text, c.want) {
			t.Errorf("%s %s: %q", c.tool, c.args, text)
		}
	}
	if got := len(a.pedidos()); got != n {
		t.Errorf("recusa enviou %d", got-n)
	}
}
