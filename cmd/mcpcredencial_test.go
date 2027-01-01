package cmd

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/0xHackerSpace/gh-openapi/internal/keystore"
	"github.com/0xHackerSpace/gh-openapi/internal/oauth/oauthtest"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// SPEC-020: mensagens de credencial na tool MCP sem sugerir -H; a CLI não
// muda. Sempre com o chaveiro mock e GH_CONFIG_DIR temporário.

const credFix = "../testdata/mcp-credencial.yaml"

// opcaoIsolada é -H ou -p como opção (definição de "Tool MCP" da SPEC-020):
// my-portal e X-Hub não contam.
var opcaoIsolada = regexp.MustCompile(`(^|[\s"'])-[Hp]($|[\s"'])`)

// semOpcao confere que o texto não sugere -H/-p nem traz exemplo de header.
func semOpcao(t *testing.T, what, text string) {
	t.Helper()
	if opcaoIsolada.MatchString(text) || strings.Contains(text, ": ...") {
		t.Errorf("%s sugere -H/-p ou exemplo de header:\n%s", what, text)
	}
}

func temLinha(t *testing.T, what, text, line string) {
	t.Helper()
	for _, l := range strings.Split(text, "\n") {
		if l == line {
			return
		}
	}
	t.Errorf("%s sem a linha %q:\n%s", what, line, text)
}

// registraCred registra a fixture como c, com as chamadas indo para srv.
func registraCred(t *testing.T, srv string) {
	t.Helper()
	isolate(t)
	chaveiro(t)
	limparVars(t, "c", "X-API-Key", "bearer", "my-portal", "evil$(id)", "extra")
	mustRun(t, "api", "add", "c", credFix, "--server", srv)
}

// soCom deixa no chaveiro só a credencial do esquema s.
func soCom(t *testing.T, srv, s, value string) {
	t.Helper()
	c := credential.Credential{API: "c", Value: value, Source: "login", Scheme: credential.Scheme{Name: s}, Origin: credential.OriginOf(srv)}
	if _, err := keystore.Put(c, nil); err != nil {
		t.Fatal(err)
	}
}

// gerado roda o comando gerado de word, com o verbo que existir.
func gerado(t *testing.T, word string, extra ...string) error {
	t.Helper()
	var err error
	for _, verb := range []string{"list", "get"} {
		if _, err = run(t, append([]string{"c", word, verb}, extra...)...); err == nil || !strings.Contains(err.Error(), "neither a command") {
			break
		}
	}
	return err
}

const incompletoCab = "the credentials of c do not cover any security requirement of this operation; nothing was sent"

// Mensagens da CLI na main em 3e5468d (SPEC-020-10): cada caso deixa só
// uma credencial no chaveiro.
var cliIncompleto = []struct {
	word, id, com, msg string
}{
	{"e", "getE", "X-API-Key", incompletoCab + `
  requirement X-API-Key + bearer: missing bearer (no credential)
    bearer: use gh openapi api login c --scheme bearer, the GH_OPENAPI_TOKEN__C__BEARER variable or -H "Authorization: ..."`},
	{"e", "getE", "bearer", incompletoCab + `
  requirement X-API-Key + bearer: missing X-API-Key (no credential)
    X-API-Key: use gh openapi api login c --scheme X-API-Key, the GH_OPENAPI_TOKEN_C or GH_OPENAPI_TOKEN__C__X_API_KEY variable or -H "X-API-Key: ..."`},
	{"portal", "getPortal", "bearer", incompletoCab + `
  requirement bearer + my-portal: missing my-portal (no credential)
    my-portal: use gh openapi api login c --scheme my-portal, the GH_OPENAPI_TOKEN__C__MY_PORTAL variable or -H "X-Hub: ..."`},
	{"ruim", "getRuim", "bearer", incompletoCab + `
  requirement bearer + evil$(id): missing evil$(id) (no credential)
    evil$(id): use gh openapi api login c (choose the scheme in the terminal), the GH_OPENAPI_TOKEN__C__EVIL__ID_ variable or -H "X-Ruim: ..."`},
}

const cliCookie = `parameter "sess" is a cookie and is not sent as a parameter; use -H "Cookie: sess=..."; nothing was sent`

// T01/T07: a CLI mostra as mesmas mensagens de antes, com o -H de exemplo
// (SPEC-020-10, 11, 12).
func TestCredCaracterizacaoCLI(t *testing.T) {
	srv := novoGravado(t)
	registraCred(t, srv.URL)
	for _, c := range cliIncompleto {
		soCom(t, srv.URL, c.com, "SENTINELA-CRED-"+c.com)
		errs := map[string]error{"gerado": gerado(t, c.word)}
		_, errs["call"] = run(t, "call", "c", c.id)
		_, errs["--dry-run"] = run(t, "call", "c", c.id, "--dry-run")
		for como, err := range errs {
			if err == nil || err.Error() != c.msg {
				t.Errorf("%s %s com %s:\n%v\nesperava:\n%s", como, c.id, c.com, err, c.msg)
			}
		}
		// Controle positivo: o helper acha o -H e o exemplo na CLI.
		if !opcaoIsolada.MatchString(c.msg) || !strings.Contains(c.msg, ": ...") {
			t.Errorf("helper não acha -H em %s", c.id)
		}
	}
	if srv.hits != 0 {
		t.Errorf("%d requisições", srv.hits)
	}
	// Cookie: call -p recusado (12, primeira metade).
	if _, err := run(t, "call", "c", "getCookie", "-p", "sess=v"); err == nil || err.Error() != cliCookie {
		t.Errorf("call -p cookie: %v", err)
	}
	if srv.hits != 0 {
		t.Errorf("cookie: %d requisições", srv.hits)
	}
	// O nome repetido vai ao query (SPEC-023, emenda da segunda metade de 12).
	if err := gerado(t, "cq", "--sess", "v"); err != nil || srv.hits != 1 {
		t.Errorf("gerado /cq: %v (%d requisições)", err, srv.hits)
	}
	// api login, api status e api show (11).
	keystore.Delete("c")
	out := loginEsquema(t, "c", "X-API-Key", "SENTINELA-CRED-LOGIN")
	for _, l := range []string{
		`Requirement X-API-Key + bearer still needs: bearer (use gh openapi api login c --scheme bearer, the GH_OPENAPI_TOKEN__C__BEARER variable or -H "Authorization: ...").`,
		`Requirement X-API-Key + bearer + extra still needs: bearer (use gh openapi api login c --scheme bearer, the GH_OPENAPI_TOKEN__C__BEARER variable or -H "Authorization: ...").`,
		`Requirement X-API-Key + bearer + extra still needs: extra (use gh openapi api login c --scheme extra, the GH_OPENAPI_TOKEN__C__EXTRA variable or -H "X-Extra: ...").`,
	} {
		temLinha(t, "api login", out, l)
	}
	st := mustRun(t, "api", "status", "c")
	for _, l := range []string{
		`Credential:      none (gh openapi api login c --scheme bearer, the GH_OPENAPI_TOKEN__C__BEARER variable or -H "Authorization: ...")`,
		`Credential:      none (gh openapi api login c (choose the scheme in the terminal), the GH_OPENAPI_TOKEN__C__EVIL__ID_ variable or -H "X-Ruim: ...")`,
		`Credential:      none (gh openapi api login c --scheme extra, the GH_OPENAPI_TOKEN__C__EXTRA variable or -H "X-Extra: ...")`,
		`Credential:      none (gh openapi api login c --scheme my-portal, the GH_OPENAPI_TOKEN__C__MY_PORTAL variable or -H "X-Hub: ...")`,
		`  X-API-Key + bearer: missing bearer`,
	} {
		temLinha(t, "api status", st, l)
	}
	show := mustRun(t, "api", "show", "c")
	if !strings.Contains(show, "Security requirements (schemes joined by + go together):\n  X-API-Key + bearer\n  bearer + my-portal\n  bearer + evil$(id)\n  X-API-Key + bearer + extra\n") {
		t.Errorf("api show:\n%s", show)
	}
}

// caudaH é o -H de exemplo que só a CLI mostra.
var caudaH = regexp.MustCompile(` or -H "[^"]*: \.\.\."`)

// toolDe acha a tool cujo nome começa por prefix.
func toolDe(t *testing.T, cs map[string]*mcp.Tool, prefix string) string {
	t.Helper()
	for n := range cs {
		if strings.HasPrefix(n, prefix) {
			return n
		}
	}
	t.Fatalf("sem tool %s*", prefix)
	return ""
}

// T05: requisito incompleto pela tool (SPEC-020-01 a 05, 07, 08): a linha
// de cada esquema é a da CLI sem o -H, com as duas frases uma vez.
func TestCredToolIncompleto(t *testing.T) {
	d := novoDestino(t)
	registraCred(t, d.URL)
	cs, errw := servir(t, "c")
	tools := nomesDasTools(t, cs)
	var textos []string
	for _, c := range cliIncompleto {
		soCom(t, d.URL, c.com, sentKey)
		nome := toolDe(t, tools, c.word+"_")
		text, isErr := chamarTool(t, cs, nome, map[string]any{})
		textos = append(textos, text)
		want := caudaH.ReplaceAllString(c.msg, "") + "\n" + credential.ToolSetup + "\n" + credential.ToolEnvNote
		if !isErr || text != want {
			t.Errorf("%s com %s: %v\n%s\nesperava:\n%s", nome, c.com, isErr, text, want)
		}
		semOpcao(t, nome, text)
		if strings.Count(text, credential.ToolSetup) != 1 || strings.Count(text, credential.ToolEnvNote) != 1 {
			t.Errorf("%s: frases fixas fora de uma vez:\n%s", nome, text)
		}
		if !strings.Contains(text, "gh openapi api login c") {
			t.Errorf("%s sem o login: %s", nome, text)
		}
	}
	for i, want := range []string{
		"bearer: use gh openapi api login c --scheme bearer, the GH_OPENAPI_TOKEN__C__BEARER variable\n",
		"X-API-Key: use gh openapi api login c --scheme X-API-Key, the GH_OPENAPI_TOKEN_C or GH_OPENAPI_TOKEN__C__X_API_KEY variable\n",
		"my-portal: use gh openapi api login c --scheme my-portal, the GH_OPENAPI_TOKEN__C__MY_PORTAL variable\n",
		"evil$(id): use gh openapi api login c (choose the scheme in the terminal), the GH_OPENAPI_TOKEN__C__EVIL__ID_ variable\n",
	} {
		if !strings.Contains(textos[i], want) {
			t.Errorf("caso %d sem %q:\n%s", i, want, textos[i])
		}
	}
	if strings.Contains(textos[1], "X-API-Key: ...") || strings.Contains(textos[3], "--scheme evil") {
		t.Error("02/04")
	}
	if d.n() != 0 {
		t.Errorf("%d requisições", d.n())
	}
	// 07: o login depois do erro vale na chamada seguinte, sem reiniciar.
	soCom(t, d.URL, "X-API-Key", sentKey)
	e := toolDe(t, tools, "e_")
	if _, isErr := chamarTool(t, cs, e, map[string]any{}); !isErr {
		t.Fatal("sem bearer devia falhar")
	}
	c := credential.Credential{API: "c", Value: sentBearer, Source: "login", Scheme: credential.Scheme{Name: "bearer"}, Origin: credential.OriginOf(d.URL)}
	if _, err := keystore.Put(c, []string{"X-API-Key"}); err != nil {
		t.Fatal(err)
	}
	if text, isErr := chamarTool(t, cs, e, map[string]any{}); isErr || d.last().Header.Get("X-API-Key") != sentKey || d.last().Header.Get("Authorization") != "Bearer "+sentBearer {
		t.Errorf("07: %v %q", isErr, text)
	}
	semAnd(t, "tool", append(textos, errw.String())...)
}

// SPEC-020-06: dois valores reais (login e variável) e o requisito segue
// incompleto; nenhum valor no resultado nem no stderr do servidor.
func TestCredToolSentinelas(t *testing.T) {
	d := novoDestino(t)
	registraCred(t, d.URL)
	soCom(t, d.URL, "X-API-Key", sentKey)
	t.Setenv("GH_OPENAPI_TOKEN__C__BEARER", sentVar)
	cs, errw := servir(t, "c")
	text, isErr := chamarTool(t, cs, toolDe(t, nomesDasTools(t, cs), "tres_"), map[string]any{})
	if !isErr || !strings.Contains(text, "missing extra (no credential)") || strings.Contains(text, "missing X-API-Key") || d.n() != 0 {
		t.Errorf("06: %v %q (%d requisições)", isErr, text, d.n())
	}
	semOpcao(t, "06", text)
	semAnd(t, "06", text, errw.String())
}

// T05: cookie pela tool (SPEC-020-09, 14): sem entrada própria; o nome
// repetido em path, query ou header vai a esse parâmetro (SPEC-023-08).
func TestCredToolCookie(t *testing.T) {
	d := novoDestino(t)
	registraCred(t, d.URL)
	cs, _ := servir(t, "c")
	tools := nomesDasTools(t, cs)
	ck := toolDe(t, tools, "cookie_")
	if b, _ := json.Marshal(tools[ck].InputSchema); strings.Contains(string(b), "sess") {
		t.Errorf("09: cookie na entrada: %s", b)
	}
	semCookie := func(what, text string) {
		t.Helper()
		semOpcao(t, what, text)
		if strings.Contains(text, "Cookie:") {
			t.Errorf("%s com Cookie: %s", what, text)
		}
	}
	text, isErr := chamarTool(t, cs, ck, map[string]any{"sess": "v"})
	if !isErr {
		t.Errorf("09: aceitou %q", text)
	}
	semCookie("09", text)
	if d.n() != 0 {
		t.Errorf("%d requisições", d.n())
	}
	for _, p := range []string{"cq_", "cp_", "ch_"} {
		text, isErr := chamarTool(t, cs, toolDe(t, tools, p), map[string]any{"sess": "v"})
		if isErr || d.last().Header.Get("Cookie") != "" {
			t.Errorf("SPEC-023-08 %s: %v %q", p, isErr, text)
		}
	}
	if d.n() != 3 {
		t.Errorf("%d requisições, esperava 3", d.n())
	}
}

// T06: SPEC-020-08 nos outros caminhos de credencial: aviso de esquema não
// enviado (resultado inteiro) e renovação recusada, sem e com outro requisito.
func TestCredToolOutrosCaminhos(t *testing.T) {
	t.Run("não enviado", func(t *testing.T) {
		d := novoDestino(t)
		isolate(t)
		chaveiro(t)
		limparVars(t, "a", "api-key", "bearer", "entra")
		mustRun(t, "api", "add", "a", authAnd, "--server", d.URL)
		loginEsquema(t, "a", "bearer", sentBearer)
		cs, _ := servir(t, "a")
		text, _ := chamarTool(t, cs, toolDe(t, nomesDasTools(t, cs), "misto_"), map[string]any{})
		if !strings.Contains(text, "warning: the scheme naQuery (apiKey in query) is not sent by this extension") {
			t.Errorf("sem o aviso: %q", text)
		}
		semOpcao(t, "não enviado", text)
	})
	t.Run("renovação recusada", func(t *testing.T) {
		w := novoWeb(t, "a", authAnd)
		limparVars(t, "a", "api-key", "bearer", "entra")
		w.p.Set(func(p *oauthtest.Provider) { p.ExpiresIn = 30 })
		loginEsquema(t, "a", "api-key", sentKey)
		terminalLogin(t, "", "")
		if _, err := w.login(t, "--scheme", "entra", "--auth-url", w.p.AuthURL(), "--token-url", w.p.TokenURL(), "--scope", "a"); err != nil {
			t.Fatal(err)
		}
		w.p.Set(func(p *oauthtest.Provider) { p.TokenMode = oauthtest.TokenRefuse })
		cs, errw := servir(t, "a")
		tools := nomesDasTools(t, cs)
		n := len(w.a.vistos())
		text, isErr := chamarTool(t, cs, toolDe(t, tools, "web_"), map[string]any{})
		if !isErr || !strings.Contains(text, "refreshing the login of a failed") || !strings.Contains(text, "gh openapi api login --web a --scheme entra") || len(w.a.vistos()) != n {
			t.Errorf("sem outro: %v %q", isErr, text)
		}
		semOpcao(t, "renovação sem outro", text)
		// [{entra}, {bearer}]: o bearer (variável) vale, com aviso.
		t.Setenv("GH_OPENAPI_TOKEN__A__BEARER", sentVar)
		text2, isErr := chamarTool(t, cs, toolDe(t, tools, "alt_"), map[string]any{})
		if isErr || !strings.Contains(text2, "this call used another security requirement") {
			t.Errorf("com outro: %v %q", isErr, text2)
		}
		semOpcao(t, "renovação com outro", text2)
		semAnd(t, "renovação", text, text2, errw.String())
		w.semSegredo(t, text, text2, errw.String())
	})
}
