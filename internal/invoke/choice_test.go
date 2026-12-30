package invoke

import (
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
)

func varServer(u string, vars map[string]*openapi3.ServerVariable) *openapi3.Server {
	return &openapi3.Server{URL: u, Variables: vars}
}

func flags(item int, kv ...string) Choice {
	c := Choice{Flags: spec.ServerChoice{Item: item, Vars: map[string]string{}}}
	for i := 0; i+1 < len(kv); i += 2 {
		c.Flags.Vars[kv[i]] = kv[i+1]
	}
	return c
}

// raizVars: item 1 com variáveis de caminho e de porta; item 2 em outro host.
var raizVars = openapi3.Servers{
	varServer("https://api.example.com:{port}/{v}", map[string]*openapi3.ServerVariable{
		"port": {Default: "443"}, "v": {Default: "v1", Enum: []string{"v1", "v2"}}}),
	varServer("https://outro.example.com/{x}", map[string]*openapi3.ServerVariable{"x": {Default: "a"}}),
	servers("/rel")[0],
}

// SPEC-011-02, 03, 04, 20: as regras da escolha numa chamada registrada.
func TestAddressEscolhaRegras(t *testing.T) {
	doc, get, _ := comServers(raizVars, nil, nil)
	stored := spec.ServerChoice{Item: 1, Vars: map[string]string{"v": "v2"}}
	for _, c := range []struct {
		name   string
		ch     Choice
		want   string
		refuse string
	}{
		{"valor na mesma origem", flags(0, "v", "v1"), "https://api.example.com/v1", ""},
		{"porta 443 explícita = mesma origem", flags(0, "port", "443"), "https://api.example.com/v1", ""},
		{"registro + flag", Choice{Stored: stored, Flags: spec.ServerChoice{Vars: map[string]string{"port": "443"}}}, "https://api.example.com/v2", ""},
		{"item gravado", Choice{Stored: spec.ServerChoice{Item: 3}, Flags: spec.ServerChoice{Item: 0, Vars: map[string]string{}}}, baseV1, ""},
		{"item 3 relativo", flags(3), "https://api.example.com/rel", ""},
		{"item 2 outra origem", flags(2), "", "https://outro.example.com/a"},
		{"porta diferente", flags(0, "port", "8443"), "", "https://api.example.com:8443/v1"},
		{"enum", flags(0, "v", "V1"), "", "accepted values: v1, v2"},
		{"não declarada", flags(0, "x", "b"), "", "--server-item 2"},
		{"fora de 1..N", flags(4), "", "from 1 to 3"},
	} {
		addr, _, err := Address(doc, get, baseV1, "", c.ch)
		if c.refuse != "" {
			if err == nil || !strings.Contains(err.Error(), c.refuse) || addr != "" {
				t.Errorf("%s: %q %v", c.name, addr, err)
			}
			continue
		}
		if err != nil || addr != c.want {
			t.Errorf("%s: %q %v", c.name, addr, err)
		}
	}
	// A mensagem de outra origem: endereço, origem da base, --server e outro registro.
	_, _, err := Address(doc, get, baseV1, "", flags(2))
	var se *ServerError
	if !errors.As(err, &se) || se.Addr != "https://outro.example.com/a" {
		t.Fatalf("%v", err)
	}
	for _, w := range []string{origemV1, "--server", "another name"} {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("sem %q: %v", w, err)
		}
	}
	// --server junto (06).
	if _, _, err := Address(doc, get, baseV1, "https://api.example.com", flags(1)); err == nil || !strings.Contains(err.Error(), "not both") {
		t.Errorf("--server junto: %v", err)
	}
	// Sem flags: a base, como hoje, mesmo com escolha gravada.
	if addr, _, err := Address(doc, get, baseV1, "", Choice{Stored: stored}); err != nil || addr != baseV1 {
		t.Errorf("sem flags: %q %v", addr, err)
	}
}

// SPEC-011-20: valor que mexe no host, porta ou esquema, ou com @ / ? # e
// {outra}, nunca devolve endereço em outra origem.
func TestAddressEscolhaNuncaOutraOrigem(t *testing.T) {
	host := openapi3.Servers{varServer("{s}://{h}.example.com:{p}/{c}", map[string]*openapi3.ServerVariable{
		"s": {Default: "https"}, "h": {Default: "api"}, "p": {Default: "443"}, "c": {Default: "v1"}})}
	doc, get, _ := comServers(host, nil, nil)
	// Valores que mudam host, porta ou esquema: sempre recusa, sem endereço.
	for _, kv := range [][]string{
		{"h", "outro"}, {"h", "api.example.com.evil.com/x"}, {"h", "evil.com@api"}, {"h", "evil.com/"},
		{"h", "evil.com?"}, {"h", "evil.com#"}, {"h", "{s}"}, {"p", "444"}, {"s", "http"}, {"s", "ftp"},
		{"h", `evil.com\x`}, {"h", "evil.com%40api"}, {"h", "evil.com%2Fx"}, {"h", "ev il"}, {"h", "ev\x00il"},
		{"h", "ev\til"}, {"h", "аpi"}, {"h", "xn--pi-7kc"}, {"h", "api.example.com:444/x"},
	} {
		addr, _, err := Address(doc, get, baseV1, "", flags(0, kv...))
		if err == nil || addr != "" {
			t.Errorf("%v: %q %v", kv, addr, err)
		}
	}
	// Valores no caminho: ficam na origem, ou recusam.
	for _, kv := range [][]string{
		{"c", "@evil.com"}, {"c", "/evil.com"}, {"c", "//evil.com"}, {"c", "x?y"}, {"c", "x#y"}, {"c", `\\evil.com`}, {"c", "%2F%2Fevil.com"},
	} {
		addr, _, err := Address(doc, get, baseV1, "", flags(0, kv...))
		if err == nil {
			u, perr := url.Parse(addr)
			if perr != nil || credential.Origin(u) != origemV1 {
				t.Errorf("%v: %q", kv, addr)
			}
		} else if addr != "" {
			t.Errorf("%v: %q com erro %v", kv, addr, err)
		}
	}
	// Item inteiro vindo de variável: //host recusa por outra origem.
	rel := openapi3.Servers{varServer("{p}", map[string]*openapi3.ServerVariable{"p": {Default: "/v1"}})}
	doc2, get2, _ := comServers(rel, nil, nil)
	if addr, _, err := Address(doc2, get2, baseV1, "", flags(0, "p", "//evil.com/x")); err == nil || addr != "" || !strings.Contains(err.Error(), "evil.com") {
		t.Errorf("//host por variável: %q %v", addr, err)
	}
	// c=@evil.com fica no caminho, na mesma origem.
	if addr, _, err := Address(doc, get, baseV1, "", flags(0, "c", "@evil.com")); err != nil || addr != "https://api.example.com/@evil.com" {
		t.Errorf("@ no caminho: %q %v", addr, err)
	}
}

// SPEC-011-21: uso direto (sem registro): base do item 1 sem as flags; sem
// base, recusa pedindo --server.
func TestAddressEscolhaUsoDireto(t *testing.T) {
	doc, get, _ := comServers(raizVars, nil, nil)
	if addr, _, err := Address(doc, get, "", "", flags(0, "v", "v2")); err != nil || addr != "https://api.example.com:443/v2" {
		t.Errorf("arquivo: %q %v", addr, err)
	}
	// Por arquivo, a escolha automática só vê o item 1: x é do item 2.
	if _, _, err := Address(doc, get, "", "", flags(0, "x", "b")); err == nil || !strings.Contains(err.Error(), "--server-item 2") {
		t.Errorf("arquivo, x: %v", err)
	}
	semDefault := openapi3.Servers{varServer("https://{h}.example.com", map[string]*openapi3.ServerVariable{"h": {}})}
	doc, get, _ = comServers(semDefault, nil, nil)
	if _, _, err := Address(doc, get, "", "", flags(0, "h", "api")); err == nil || !strings.Contains(err.Error(), "--server") || !strings.Contains(err.Error(), "need a base URL") {
		t.Errorf("sem base: %v", err)
	}
}

// SPEC-011-18: servers de operação: valor do registro aceito vale, fora do
// enum ou de outro nome cai no default; flags na mesma origem; outra origem
// recusa.
func TestAddressEscolhaOperacao(t *testing.T) {
	op := openapi3.Servers{
		varServer("https://outro.example.com/{v}", map[string]*openapi3.ServerVariable{"v": {Default: "a"}}),
		varServer("https://api.example.com/{v}", map[string]*openapi3.ServerVariable{"v": {Default: "v2", Enum: []string{"v2", "v3"}}}),
	}
	doc, get, _ := comServers(nil, nil, op)
	for vars, want := range map[string]string{"v3": "https://api.example.com/v3", "v9": "https://api.example.com/v2"} {
		addr, _, err := Address(doc, get, baseV1, "", Choice{Stored: spec.ServerChoice{Vars: map[string]string{"v": vars}}})
		if err != nil || addr != want {
			t.Errorf("registro %s: %q %v", vars, addr, err)
		}
	}
	if addr, _, err := Address(doc, get, baseV1, "", Choice{Stored: spec.ServerChoice{Vars: map[string]string{"z": "1"}}}); err != nil || addr != "https://api.example.com/v2" {
		t.Errorf("outro nome: %q %v", addr, err)
	}
	// Flag: o item 1 é outra origem e o item 2 é o primeiro na origem.
	if addr, _, err := Address(doc, get, baseV1, "", flags(0, "v", "v3")); err != nil || addr != "https://api.example.com/v3" {
		t.Errorf("flag: %q %v", addr, err)
	}
	if _, _, err := Address(doc, get, baseV1, "", flags(1)); err == nil || !strings.Contains(err.Error(), "https://outro.example.com/a") {
		t.Errorf("item 1: %v", err)
	}
}

// SPEC-011-04, regra 2: com flags, o item gravado no registro vale na lista
// da raiz; sem ele, a seleção automática (decisão 1).
func TestAddressEscolhaItemGravado(t *testing.T) {
	raiz := openapi3.Servers{
		servers("https://api.example.com/a")[0],
		varServer("https://api.example.com/b/{x}", map[string]*openapi3.ServerVariable{"x": {Default: "1"}}),
	}
	doc, get, _ := comServers(raiz, nil, nil)
	ch := Choice{Stored: spec.ServerChoice{Item: 2}, Flags: spec.ServerChoice{Vars: map[string]string{"x": "2"}}}
	if addr, _, err := Address(doc, get, "https://api.example.com/b/1", "", ch); err != nil || addr != "https://api.example.com/b/2" {
		t.Errorf("item gravado: %q %v", addr, err)
	}
	ch.Stored.Item = 0
	if _, _, err := Address(doc, get, "https://api.example.com/b/1", "", ch); err == nil || !strings.Contains(err.Error(), "--server-item 2") {
		t.Errorf("sem item gravado: %v", err)
	}
}

// Decisão 1: registro sem item gravado e base no item 2; --server-var
// escolhe o item 1 (outra origem) e recusa; --server-item 2 chama.
func TestAddressEscolhaDecisao1(t *testing.T) {
	raiz := openapi3.Servers{
		varServer("https://outro.example.com/{x}", map[string]*openapi3.ServerVariable{"x": {Default: "0"}}),
		varServer("https://api.example.com/{x}", map[string]*openapi3.ServerVariable{"x": {Default: "0"}}),
	}
	doc, get, _ := comServers(raiz, nil, nil)
	if _, _, err := Address(doc, get, "https://api.example.com/0", "", flags(0, "x", "1")); err == nil || !strings.Contains(err.Error(), "https://outro.example.com/1") {
		t.Errorf("sem item: %v", err)
	}
	if addr, _, err := Address(doc, get, "https://api.example.com/0", "", flags(2, "x", "1")); err != nil || addr != "https://api.example.com/1" {
		t.Errorf("item 2: %q %v", addr, err)
	}
}
