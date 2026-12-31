package credential_test

import (
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	. "github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/getkin/kin-openapi/openapi3"
)

func TestSchemeEnvName(t *testing.T) {
	for _, c := range []struct{ api, scheme, want string }{
		{"mealie", "api-key", "GH_OPENAPI_TOKEN__MEALIE__API_KEY"},
		{"a-b", "x.Y_z", "GH_OPENAPI_TOKEN__A_B__X_Y_Z"},
		{"a", "café9", "GH_OPENAPI_TOKEN__A__CAF_9"}, // uma runa, um "_"
		{"a", "ſ", "GH_OPENAPI_TOKEN__A___"},         // sem ToUpper Unicode (ſ viraria S)
		{"a", "", ""},                                // bearer padrão: só a variável da API (D3)
	} {
		if got := SchemeEnvName(c.api, c.scheme); got != c.want {
			t.Errorf("%s/%s: %q, esperava %q", c.api, c.scheme, got, c.want)
		}
	}
	// A variável de API (um "_") nunca coincide com a de esquema (dois),
	// porque nome de API começa com letra.
	for _, api := range []string{"a", "a-", "a--b", "x9", "b-c"} {
		for _, other := range []string{"a", "a-b", "_", ""} {
			for _, s := range []string{"b", "c", "_c", "-c"} {
				if v := SchemeEnvName(other, s); v != "" && v == EnvName(api) {
					t.Errorf("%s colide com %s/%s", EnvName(api), other, s)
				}
			}
		}
	}
}

func TestRequisitos(t *testing.T) {
	doc := load(t, "../../testdata/auth-and.yaml")
	op := func(path, method string) *openapi3.Operation { return doc.Paths.Find(path).GetOperation(method) }
	got := OpRequirements(doc, op("/ou", "GET"))
	want := []Requirement{{Schemes: []string{"api-key", "bearer"}}, {Schemes: []string{"entra"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("/ou: %+v", got)
	}
	if got := OpRequirements(doc, op("/misto", "GET")); len(got) != 1 || !reflect.DeepEqual(got[0].Unsent, []string{"naQuery (apiKey in query)"}) || got[0].Label() != "bearer + naQuery (apiKey in query, not sent)" {
		t.Errorf("/misto: %+v", got)
	}
	if got := OpRequirements(doc, op("/publico", "GET")); len(got) != 0 {
		t.Errorf("security: []: %+v", got)
	}
	if got := OpRequirements(doc, nil); !reflect.DeepEqual(got, []Requirement{{Schemes: []string{"bearer"}}}) {
		t.Errorf("global: %+v", got)
	}
	// Sem securitySchemes: o bearer padrão, mesmo com security: [].
	sem := &openapi3.T{}
	vazio := openapi3.SecurityRequirements{}
	if got := OpRequirements(sem, &openapi3.Operation{Security: &vazio}); !reflect.DeepEqual(got, []Requirement{{Schemes: []string{""}}}) {
		t.Errorf("sem securitySchemes: %+v", got)
	}
	// Nome sem definição é não enviável.
	nd := load(t, "../../testdata/auth-and.yaml")
	nd.Security = openapi3.SecurityRequirements{{"fantasma": {}}}
	if got := OpRequirements(nd, nil); len(got) != 1 || got[0].Unsent[0] != "fantasma (no definition)" {
		t.Errorf("sem definição: %+v", got)
	}

	all := AllRequirements(doc)
	var labels []string
	for _, r := range all {
		labels = append(labels, r.Label())
	}
	wantAll := []string{"bearer", "entra", "(anonymous)", "api-key + bearer", "basico (http basic, not sent)", "dup1 + dup2", "bearer + naQuery (apiKey in query, not sent)", "api-key + entra"}
	if strings.Join(labels, "|") != strings.Join(wantAll, "|") {
		t.Errorf("todos:\n%s\nesperava\n%s", strings.Join(labels, "|"), strings.Join(wantAll, "|"))
	}
	// Spec só com security por operação (formato do Mealie) não fica vazia.
	doc.Security = nil
	if len(AllRequirements(doc)) == 0 {
		t.Error("lista vazia sem security global")
	}
}

func TestTogether(t *testing.T) {
	doc := load(t, "../../testdata/auth-and.yaml")
	for scheme, want := range map[string][]string{
		"api-key": {"bearer", "entra"},
		"bearer":  {"api-key"},
		"entra":   {"api-key"},
		"dup1":    {"dup2"},
	} {
		if got := Together(doc, scheme); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v, esperava %v", scheme, got, want)
		}
	}
	// A–B e A–C juntos, B–C não.
	doc.Security = openapi3.SecurityRequirements{{"api-key": {}, "bearer": {}}, {"api-key": {}, "entra": {}}}
	if got := Together(doc, "entra"); !reflect.DeepEqual(got, []string{"api-key"}) {
		t.Errorf("entra: %v", got)
	}
}

const (
	sentA = "SENTINELA-AAAA"
	sentB = "SENTINELA-BBBB"
	sentE = "SENTINELA-EEEE"
)

type escolha struct {
	doc      *openapi3.T
	sendable []Scheme
	creds    map[string]*Credential
	given    []string
	renew    func(*Credential) (*Credential, error)
	renovou  int
	base     string // destino da chamada; vazio = https://and.example
}

func novaEscolha(t *testing.T) *escolha {
	doc := load(t, "../../testdata/auth-and.yaml")
	sendable, _ := Schemes(doc)
	e := &escolha{doc: doc, sendable: sendable, creds: map[string]*Credential{}}
	return e
}

func (e *escolha) com(name, value string) *Credential {
	for _, s := range e.sendable {
		if s.Name == name {
			c := &Credential{API: "a", Value: value, Source: "login", Scheme: s, Origin: "https://and.example:443"}
			e.creds[name] = c
			return c
		}
	}
	panic(name)
}

func (e *escolha) run(path, method string) Choice {
	set := &Set{API: "a"}
	for _, s := range e.sendable {
		if c := e.creds[s.Name]; c != nil {
			set.Creds = append(set.Creds, c)
		}
	}
	if e.renew != nil {
		set.Renew = func(c *Credential) (*Credential, error) {
			e.renovou++
			return e.renew(c)
		}
	}
	base := e.base
	if base == "" {
		base = "https://and.example"
	}
	u, _ := url.Parse(base + path)
	op := e.doc.Paths.Find(path).GetOperation(method)
	return Choose(OpRequirements(e.doc, op), e.sendable, set, u, func(h string) bool { return HasFold(e.given, h) })
}

func nomes(cs []*Credential) string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Scheme.Name)
	}
	return strings.Join(out, ",")
}

func TestChoose(t *testing.T) {
	for _, c := range []struct {
		nome, path, method string
		creds, given       []string
		send               string
		erro               []string
		aviso              string
	}{
		{nome: "12 os dois", path: "/e", creds: []string{"api-key", "bearer"}, send: "api-key,bearer"},
		{nome: "13 só C", path: "/ou", creds: []string{"api-key", "entra"}, send: "entra"},
		{nome: "13 todos", path: "/ou", creds: []string{"api-key", "bearer", "entra"}, send: "api-key,bearer"},
		{nome: "15 -H vence", path: "/e", creds: []string{"api-key", "bearer"}, given: []string{"x-api-key"}, send: "bearer"},
		{nome: "16 {} antes", path: "/anon", creds: []string{"bearer"}, send: "bearer"},
		{nome: "16 {} sem", path: "/anon", send: ""},
		{nome: "16 {} depois, parcial", path: "/anon", method: "POST", creds: []string{"api-key"}, send: ""},
		{nome: "41 -H sozinho", path: "/e", given: []string{"X-API-Key"}, send: ""},
		{nome: "42 não enviável", path: "/misto", creds: []string{"bearer"}, send: "bearer", aviso: "the scheme naQuery (apiKey in query) is not sent by this extension: give it with -p or -H"},
		{nome: "D2 só não enviável", path: "/basico", creds: []string{"bearer"}, send: "bearer"},
		{nome: "D2 anônimo", path: "/basico", send: "", aviso: "basico (http basic)"},
		{nome: "17 mesmo header", path: "/dup", creds: []string{"dup1", "dup2"}, erro: []string{`two schemes use the header "x-dup"`}},
		{nome: "18 parcial", path: "/e", creds: []string{"api-key"}, erro: []string{
			"the credentials of a do not cover any security requirement of this operation; nothing was sent",
			"requirement api-key + bearer: missing bearer (no credential)",
			"bearer: use gh openapi api login a --scheme bearer, the GH_OPENAPI_TOKEN_A or GH_OPENAPI_TOKEN__A__BEARER variable or -H \"Authorization: ...\"",
		}},
		{nome: "19 nada", path: "/e", send: ""},
		{nome: "14 outro requisito", path: "/so", creds: []string{"api-key", "entra"}, send: ""},
	} {
		t.Run(c.nome, func(t *testing.T) {
			e := novaEscolha(t)
			for _, n := range c.creds {
				e.com(n, "SENTINELA-"+n)
			}
			e.given = c.given
			m := c.method
			if m == "" {
				m = "GET"
			}
			ch := e.run(c.path, m)
			semSentinelaNomes(t, ch, c.creds)
			if len(c.erro) > 0 {
				if ch.Err == nil || len(ch.Send) > 0 {
					t.Fatalf("esperava recusa: %v %s", ch.Err, nomes(ch.Send))
				}
				for _, w := range c.erro {
					if !strings.Contains(ch.Err.Error(), w) {
						t.Errorf("erro sem %q:\n%v", w, ch.Err)
					}
				}
				return
			}
			if ch.Err != nil || nomes(ch.Send) != c.send {
				t.Errorf("envia %q, erro %v; esperava %q", nomes(ch.Send), ch.Err, c.send)
			}
			if c.aviso != "" && !strings.Contains(strings.Join(ch.Warnings, "\n"), c.aviso) {
				t.Errorf("avisos sem %q: %v", c.aviso, ch.Warnings)
			}
		})
	}
}

func semSentinelaNomes(t *testing.T, ch Choice, creds []string) {
	t.Helper()
	text := strings.Join(ch.Warnings, "\n")
	if ch.Err != nil {
		text += ch.Err.Error()
	}
	for _, n := range creds {
		if strings.Contains(text, "SENTINELA-"+n) {
			t.Errorf("mensagem com valor de %s: %s", n, text)
		}
	}
}

// SPEC-016-20: credencial que não pode ir conta como ausente, com o motivo.
func TestChooseMotivos(t *testing.T) {
	e := novaEscolha(t)
	e.com("api-key", sentA)
	e.com("bearer", sentB).Origin = "https://outra.example:443"
	ch := e.run("/e", "GET")
	if ch.Err == nil || !strings.Contains(ch.Err.Error(), "missing bearer (pinned to https://outra.example:443, this call goes to https://and.example:443)") {
		t.Errorf("outra origem: %v", ch.Err)
	}
	// Uma só credencial, presa a outra origem: não é parcial; aviso de hoje.
	e = novaEscolha(t)
	e.com("bearer", sentB).Origin = "https://outra.example:443"
	if ch := e.run("/so", "GET"); ch.Err != nil || len(ch.Send) != 0 || !strings.Contains(strings.Join(ch.Warnings, ""), "differs from the origin pinned at login") {
		t.Errorf("aviso de hoje: %+v", ch)
	}
	// http fora de loopback sem confirmação.
	e = novaEscolha(t)
	e.com("api-key", sentA)
	b := e.com("bearer", sentB)
	set := &Set{API: "a", Creds: []*Credential{e.creds["api-key"], b}}
	for _, c := range set.Creds {
		c.Origin = "http://and.example:80"
	}
	u, _ := url.Parse("http://and.example/e")
	ch = Choose(OpRequirements(e.doc, e.doc.Paths.Find("/e").Get), e.sendable, set, u, func(string) bool { return false })
	if ch.Err != nil || len(ch.Send) != 0 || !strings.Contains(strings.Join(ch.Warnings, ""), "http outside loopback") {
		t.Errorf("http: %+v", ch)
	}
	b.AllowHTTP = true
	ch = Choose(OpRequirements(e.doc, e.doc.Paths.Find("/e").Get), e.sendable, set, u, func(string) bool { return false })
	if ch.Err == nil || !strings.Contains(ch.Err.Error(), "missing api-key (http outside loopback)") {
		t.Errorf("http parcial: %v", ch.Err)
	}
}

func comOAuth(c *Credential) {
	c.OAuth = &OAuth{ClientID: "c", Refresh: "r", Expiry: time.Now().Add(-time.Hour)}
}

// D1 e ressalva 1: renovação só do candidato; recusa definitiva cai para o
// próximo com aviso; erro passageiro aborta; o retorno é conferido de novo.
func TestChooseRenovacao(t *testing.T) {
	recusa := fmt.Errorf("refreshing the login of a failed (HTTP 400): log in again; nothing was sent: %w", ErrRefused)
	e := novaEscolha(t)
	comOAuth(e.com("entra", sentE))
	e.com("api-key", sentA)
	e.com("bearer", sentB)
	e.renew = func(c *Credential) (*Credential, error) { return c, nil }
	if ch := e.run("/ou", "GET"); nomes(ch.Send) != "api-key,bearer" || e.renovou != 0 {
		t.Errorf("renovou fora do candidato: %d %s", e.renovou, nomes(ch.Send))
	}
	// /web: {entra, api-key}; recusa definitiva sem outro requisito → erro da SPEC-008-27.
	e.renew = func(c *Credential) (*Credential, error) { return nil, recusa }
	if ch := e.run("/web", "GET"); !errors.Is(ch.Err, ErrRefused) || len(ch.Send) != 0 {
		t.Errorf("recusa sem outro: %+v", ch)
	}
	// [{entra}, {bearer}] com recusa: vai bearer, com aviso.
	e.doc.Paths.Find("/ou").Get.Security = &openapi3.SecurityRequirements{{"entra": {}}, {"bearer": {}}}
	ch := e.run("/ou", "GET")
	if ch.Err != nil || nomes(ch.Send) != "bearer" || !strings.Contains(strings.Join(ch.Warnings, ""), "this call used another security requirement") {
		t.Errorf("recusa com outro: %+v", ch)
	}
	// Com {} depois: a recusa não deixa sair anônima (D1).
	e.doc.Paths.Find("/ou").Get.Security = &openapi3.SecurityRequirements{{"entra": {}}, {}}
	if ch := e.run("/ou", "GET"); !errors.Is(ch.Err, ErrRefused) {
		t.Errorf("recusa com {}: %+v", ch)
	}
	// Erro passageiro aborta, mesmo com outro requisito completo.
	e.doc.Paths.Find("/ou").Get.Security = &openapi3.SecurityRequirements{{"entra": {}}, {"bearer": {}}}
	rede := errors.New("refreshing the login of a failed (connection refused): log in again; nothing was sent")
	e.renew = func(c *Credential) (*Credential, error) { return nil, rede }
	if ch := e.run("/ou", "GET"); ch.Err != rede || len(ch.Send) != 0 {
		t.Errorf("rede: %+v", ch)
	}
	// Ressalva 1: Renew devolve credencial de outra origem → não vai.
	e.renew = func(c *Credential) (*Credential, error) {
		n := *c
		n.Value, n.Origin = "SENTINELA-NOVA", "https://outra.example:443"
		return &n, nil
	}
	ch = e.run("/ou", "GET")
	if ch.Err != nil || nomes(ch.Send) != "bearer" {
		t.Errorf("outra origem na renovação: %+v", ch)
	}
	for _, c := range ch.Send {
		if c.Value == "SENTINELA-NOVA" {
			t.Error("a renovada de outra origem foi")
		}
	}
	// Ressalva 1: em http fora de loopback, Renew que devolve a credencial
	// sem AllowHTTP não vai; cai para bearer, que tem o http confirmado.
	e.base = "http://and.example"
	for _, c := range e.creds {
		c.Origin, c.AllowHTTP = "http://and.example:80", true
	}
	e.renew = func(c *Credential) (*Credential, error) {
		n := *c
		n.Value, n.AllowHTTP = "SENTINELA-NOVA", false
		return &n, nil
	}
	ch = e.run("/ou", "GET")
	if ch.Err != nil || nomes(ch.Send) != "bearer" {
		t.Errorf("http sem AllowHTTP na renovação: %+v", ch)
	}
	for _, c := range ch.Send {
		if c.Value == "SENTINELA-NOVA" {
			t.Error("a renovada sem AllowHTTP foi por http")
		}
	}
	e.base = ""
	for _, c := range e.creds {
		c.Origin, c.AllowHTTP = "https://and.example:443", false
	}
	// --dry-run: sem Renew, a vencida conta e há aviso.
	e.renew = nil
	e.doc.Paths.Find("/ou").Get.Security = &openapi3.SecurityRequirements{{"entra": {}}}
	if ch := e.run("/ou", "GET"); nomes(ch.Send) != "entra" || !strings.Contains(strings.Join(ch.Warnings, ""), "has expired; the real call refreshes it first") {
		t.Errorf("dry-run: %+v", ch)
	}
}

// Ressalva 2: nome de esquema e header hostis não viram comando.
func TestHintHostil(t *testing.T) {
	s := Scheme{Name: "x; rm -rf ~ $(id)", Kind: APIKey, Header: "X-$(id)"}
	h := Hint("a", s, true, false)
	if strings.Contains(h, "--scheme") || strings.Contains(h, "-H") || strings.Contains(h, "$(") || !strings.Contains(h, "GH_OPENAPI_TOKEN__A__X__RM__RF_____ID_") {
		t.Errorf("hostil: %s", h)
	}
	if h := Hint("a", Scheme{Name: "api-key", Header: "X-API-Key"}, true, false); h != `use gh openapi api login a --scheme api-key, the GH_OPENAPI_TOKEN__A__API_KEY variable or -H "X-API-Key: ..."` {
		t.Errorf("seguro: %s", h)
	}
}

// SPEC-020: a recusa de requisito incompleto tem o texto da CLI (igual ao
// de antes) e o da tool, sem -H, com as duas frases fixas uma vez.
func TestIncompleteTool(t *testing.T) {
	e := novaEscolha(t)
	e.com("api-key", sentA)
	ch := e.run("/e", "GET")
	var inc *Incomplete
	if !errors.As(ch.Err, &inc) {
		t.Fatalf("sem Incomplete: %v", ch.Err)
	}
	cli := "the credentials of a do not cover any security requirement of this operation; nothing was sent\n" +
		"  requirement api-key + bearer: missing bearer (no credential)\n" +
		"    bearer: use gh openapi api login a --scheme bearer, the GH_OPENAPI_TOKEN_A or GH_OPENAPI_TOKEN__A__BEARER variable or -H \"Authorization: ...\""
	if inc.Error() != cli {
		t.Errorf("CLI mudou:\n%s", inc.Error())
	}
	tool := "the credentials of a do not cover any security requirement of this operation; nothing was sent\n" +
		"  requirement api-key + bearer: missing bearer (no credential)\n" +
		"    bearer: use gh openapi api login a --scheme bearer, the GH_OPENAPI_TOKEN_A or GH_OPENAPI_TOKEN__A__BEARER variable\n" +
		ToolSetup + "\n" + ToolEnvNote
	if inc.Tool() != tool {
		t.Errorf("tool:\n%s", inc.Tool())
	}
	// O texto aprovado pelo Ian (plano da SPEC-020, F1 e F2).
	if ToolSetup != "The person sets up these credentials in a terminal with the commands above; this tool does not take credentials." ||
		ToolEnvNote != "A variable only applies if it is set in the environment the MCP client starts this server with, and only after the server restarts; a login applies to the next call, without a restart." {
		t.Error("F1/F2 mudaram")
	}
	// Mesmo header: a linha não muda e as frases vão uma vez.
	e = novaEscolha(t)
	e.com("dup1", sentA)
	e.com("dup2", sentB)
	if ch := e.run("/dup", "GET"); !errors.As(ch.Err, &inc) || strings.Count(inc.Tool(), ToolSetup) != 1 || opcaoIsolada.MatchString(inc.Tool()) ||
		!strings.Contains(inc.Tool(), `requirement dup1 + dup2: two schemes use the header "x-dup"`) {
		t.Errorf("mesmo header: %v", ch.Err)
	}
}

// opcaoIsolada é -H ou -p como opção (definição da SPEC-020).
var opcaoIsolada = regexp.MustCompile(`(^|[\s"'])-[Hp]($|[\s"'])`)

// LoginHint é Hint sem a cauda -H; nome inseguro não vira --scheme.
func TestLoginHint(t *testing.T) {
	for _, s := range []Scheme{{Name: "api-key", Header: "X-API-Key"}, {Name: "x; rm -rf ~ $(id)", Kind: APIKey, Header: "X-$(id)"}, {Name: "bearer", Kind: Bearer, Header: "Authorization"}} {
		h, l := Hint("a", s, true, true), LoginHint("a", s, true, true)
		if !strings.HasPrefix(h, l) || opcaoIsolada.MatchString(l) || strings.Contains(l, ": ...") || Safe(s.Header) != opcaoIsolada.MatchString(h) {
			t.Errorf("%s: %q / %q", s.Name, h, l)
		}
		if Safe(s.Name) != strings.Contains(l, "--scheme "+s.Name) {
			t.Errorf("--scheme de %q: %s", s.Name, l)
		}
	}
}
