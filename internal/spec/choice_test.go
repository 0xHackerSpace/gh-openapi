package spec

import (
	"net/url"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

func srv(u string, vars map[string]*openapi3.ServerVariable) *openapi3.Server {
	return &openapi3.Server{URL: u, Variables: vars}
}

func sv(def string, enum ...string) *openapi3.ServerVariable {
	return &openapi3.ServerVariable{Default: def, Enum: enum}
}

// SPEC-011-01, 05: valor dado vence o default, em todas as ocorrências; sem
// default, o valor torna o item utilizável; variável não declarada é
// ignorada; uma passada só.
func TestServerURLComValores(t *testing.T) {
	s := srv("https://{r}.example.com/{r}/{v}", map[string]*openapi3.ServerVariable{"r": sv("eu"), "v": sv("")})
	if _, _, err := ServerURL(s); err == nil {
		t.Fatal("sem valor, v sem default deveria recusar")
	}
	raw, _, err := ServerURL(s, map[string]string{"r": "us", "v": "x", "z": "nao"})
	if err != nil || raw != "https://us.example.com/us/x" {
		t.Errorf("%q %v", raw, err)
	}
	raw, _, err = ServerURL(s, map[string]string{"v": "{r}"})
	if err != nil || raw != "https://eu.example.com/eu/{r}" {
		t.Errorf("segunda passada: %q %v", raw, err)
	}
	// Valor com controle: erro sem o texto do net/url nem o valor.
	_, _, err = ServerURL(s, map[string]string{"v": "a\x01s3gr3d0"})
	if err == nil || strings.Contains(err.Error(), "s3gr3d0") || !strings.Contains(err.Error(), "invalid URL") {
		t.Errorf("controle: %v", err)
	}
}

// SPEC-011-02, 04, 07, 08, 09, 10, 11: a escolha.
func TestPickServer(t *testing.T) {
	enumR := map[string]*openapi3.ServerVariable{"region": sv("eu", "eu", "us")}
	list := openapi3.Servers{
		srv("https://{region}.example.com", enumR),
		srv("https://b.example.com/{x}", map[string]*openapi3.ServerVariable{"x": sv("")}),
		srv("/rel", nil),
	}
	pick := func(c ServerChoice, stored map[string]string, def int, keep func(*url.URL) bool) (int, string, error) {
		i, raw, _, err := PickServer(list, c, stored, def, keep)
		return i, raw, err
	}
	// Sem escolha: primeiro absoluto.
	if i, raw, err := pick(ServerChoice{}, nil, -1, nil); i != 0 || raw != "https://eu.example.com" || err != nil {
		t.Errorf("auto: %d %q %v", i, raw, err)
	}
	// Item N, mesmo com variável sem default (05).
	if i, raw, err := pick(ServerChoice{Item: 2, Vars: map[string]string{"x": "v2"}}, nil, -1, nil); i != 1 || raw != "https://b.example.com/v2" || err != nil {
		t.Errorf("item 2: %d %q %v", i, raw, err)
	}
	// Item N que não serve não passa a outro.
	if _, _, err := pick(ServerChoice{Item: 2}, nil, -1, nil); err == nil || !strings.Contains(err.Error(), "without a default") {
		t.Errorf("item 2 sem valor: %v", err)
	}
	// Fora de 1..N (09).
	for _, n := range []int{-1, 4} {
		if _, _, err := pick(ServerChoice{Item: n}, nil, -1, nil); err == nil || !strings.Contains(err.Error(), "from 1 to 3") {
			t.Errorf("item %d: %v", n, err)
		}
	}
	// enum exato (07), sem repetir o valor.
	_, _, err := pick(ServerChoice{Vars: map[string]string{"region": "EU"}}, nil, -1, nil)
	if err == nil || !strings.Contains(err.Error(), "region") || !strings.Contains(err.Error(), "eu, us") || strings.Contains(err.Error(), "EU") {
		t.Errorf("enum: %v", err)
	}
	// Decisão 4: [A{enum}, B{region sem enum}]: recusa, não passa ao B.
	l2 := openapi3.Servers{list[0], srv("https://{region}.b.example.com", map[string]*openapi3.ServerVariable{"region": sv("x")})}
	if _, _, _, err := PickServer(l2, ServerChoice{Vars: map[string]string{"region": "zz"}}, nil, -1, nil); err == nil || !strings.Contains(err.Error(), "accepted values") {
		t.Errorf("decisão 4: %v", err)
	}
	// Não declarada (08): [B, A{x}] indica o item 2.
	l3 := openapi3.Servers{srv("https://b.example.com", nil), srv("https://a.example.com/{x}", map[string]*openapi3.ServerVariable{"x": sv("1")})}
	if _, _, _, err := PickServer(l3, ServerChoice{Vars: map[string]string{"x": "2"}}, nil, -1, nil); err == nil || !strings.Contains(err.Error(), "--server-item 2") || !strings.Contains(err.Error(), "no variables") {
		t.Errorf("não declarada: %v", err)
	}
	if _, _, err := pick(ServerChoice{Vars: map[string]string{"nada": "1"}}, nil, -1, nil); err == nil || strings.Contains(err.Error(), "--server-item") || !strings.Contains(err.Error(), "its variables: region") {
		t.Errorf("não declarada em nenhum: %v", err)
	}
	// Valor do registro: aceito vale, fora do enum cai no default (18).
	if _, raw, _ := pick(ServerChoice{}, map[string]string{"region": "us"}, -1, nil); raw != "https://us.example.com" {
		t.Errorf("registro aceito: %q", raw)
	}
	if _, raw, _ := pick(ServerChoice{}, map[string]string{"region": "xx"}, -1, nil); raw != "https://eu.example.com" {
		t.Errorf("registro fora do enum: %q", raw)
	}
	// def: só ele.
	if i, raw, _ := pick(ServerChoice{Vars: map[string]string{}}, nil, 2, nil); i != 2 || raw != "/rel" {
		t.Errorf("def: %d %q", i, raw)
	}
	// keep: primeiro aceito; nenhum aceito, o primeiro que serve.
	host := func(h string) func(*url.URL) bool { return func(u *url.URL) bool { return u.Host == h } }
	if i, raw, err := pick(ServerChoice{Vars: map[string]string{"x": "1"}}, nil, -1, host("b.example.com")); i != 1 || raw != "https://b.example.com/1" || err != nil {
		t.Errorf("keep: %d %q %v", i, raw, err)
	}
	if i, _, err := pick(ServerChoice{}, nil, -1, host("nenhum")); i != 0 || err != nil {
		t.Errorf("keep sem aceito: %d %v", i, err)
	}
	// Valores que mudam a URL para algo inutilizável (10, 11).
	o := openapi3.Servers{srv("https://{h}.example.com/{p}", map[string]*openapi3.ServerVariable{"h": sv("a"), "p": sv("b")})}
	for _, v := range []map[string]string{{"h": "u:s3gr3d0@x"}, {"p": "x?t=s3gr3d0"}, {"p": "x#s3gr3d0"}, {"h": "s3gr3d0\x7f"}} {
		_, _, _, err := PickServer(o, ServerChoice{Vars: v}, nil, -1, nil)
		if err == nil || strings.Contains(err.Error(), "s3gr3d0") {
			t.Errorf("%v: %v", v, err)
		}
	}
	e := openapi3.Servers{srv("{s}://h.example.com", map[string]*openapi3.ServerVariable{"s": sv("https")})}
	if _, _, _, err := PickServer(e, ServerChoice{Vars: map[string]string{"s": "ftp"}}, nil, -1, nil); err == nil || !strings.Contains(err.Error(), "only http and https") {
		t.Errorf("outro esquema: %v", err)
	}
	// SPEC-011-10: valor que inutiliza o item recusa, sem passar ao seguinte;
	// item já inutilizável sem o valor segue pulado.
	dois := openapi3.Servers{
		srv("{s}://a.example", map[string]*openapi3.ServerVariable{"s": sv("https")}),
		srv("https://b.example/{s}", map[string]*openapi3.ServerVariable{"s": sv("x")}),
	}
	for _, v := range []string{"ftp", "x?y", "a:b"} {
		if _, _, _, err := PickServer(dois, ServerChoice{Vars: map[string]string{"s": v}}, nil, -1, nil); err == nil {
			t.Errorf("s=%s passou ao item 2", v)
		}
	}
	pula := openapi3.Servers{srv("ftp://a.example/{s}", map[string]*openapi3.ServerVariable{"s": sv("x")}), dois[1]}
	if i, raw, _, err := PickServer(pula, ServerChoice{Vars: map[string]string{"s": "y"}}, nil, -1, nil); err != nil || i != 1 || raw != "https://b.example/y" {
		t.Errorf("item já inutilizável: %d %q %v", i, raw, err)
	}
	// /x e //host seguem relativos, como hoje.
	r := openapi3.Servers{srv("{p}", map[string]*openapi3.ServerVariable{"p": sv("/a")})}
	for _, p := range []string{"/x", "//h.example.com/x"} {
		if _, raw, _, err := PickServer(r, ServerChoice{Vars: map[string]string{"p": p}}, nil, -1, nil); err != nil || raw != p {
			t.Errorf("%s: %q %v", p, raw, err)
		}
	}
	if _, _, _, err := PickServer(r, ServerChoice{Vars: map[string]string{"p": "x"}}, nil, -1, nil); err == nil || !strings.Contains(err.Error(), "must start with /") {
		t.Errorf("relativo sem /: %v", err)
	}
	// Lista vazia.
	if _, _, _, err := PickServer(nil, ServerChoice{Vars: map[string]string{"a": "1"}}, nil, -1, nil); err == nil || !strings.Contains(err.Error(), "--server") {
		t.Errorf("lista vazia: %v", err)
	}
}

// SPEC-011-28: a lista numerada do 2.0; doc.Servers não muda.
func TestRootServersSwagger2(t *testing.T) {
	base := "swagger: \"2.0\"\ninfo: {title: x, version: \"1\"}\npaths: {}\n"
	cases := []struct {
		extra string
		want  []string
		def   int
	}{
		{"host: h.example\nschemes: [http, https]\n", []string{"http://h.example", "https://h.example"}, 1},
		{"host: h.example\nschemes: [HTTPS, http]\nbasePath: /b\n", []string{"https://h.example/b", "http://h.example/b"}, 0},
		{"host: h.example\nschemes: [ws, http]\n", []string{"ws://h.example", "http://h.example"}, 1},
		{"basePath: /api\n", []string{"/api"}, 0},
		{"host: h.example\n", []string{"https://h.example"}, 0},
	}
	for _, c := range cases {
		d, err := Load(writeSpec(t, base+c.extra))
		if err != nil {
			t.Fatal(err)
		}
		list, def := RootServers(d)
		var got []string
		for _, s := range list {
			got = append(got, s.URL)
		}
		if strings.Join(got, " ") != strings.Join(c.want, " ") || def != c.def || len(d.Servers) != 1 {
			t.Errorf("%q: %v %d %d", c.extra, got, def, len(d.Servers))
		}
	}
	d, _ := Load(writeSpec(t, base+"host: h.example\nschemes: [ws, http]\n"))
	list, _ := RootServers(d)
	if _, _, _, err := PickServer(list, ServerChoice{Item: 1}, nil, -1, nil); err == nil || !strings.Contains(err.Error(), "only http and https") {
		t.Errorf("ws numerado: %v", err)
	}
	d3, _ := LoadSnapshot([]byte("openapi: 3.0.3\ninfo: {title: x, version: \"1\"}\nservers: [{url: \"https://a\"}]\npaths: {}\n"))
	if l, def := RootServers(d3); len(l) != 1 || def != -1 {
		t.Errorf("3.x: %v %d", l, def)
	}
}
