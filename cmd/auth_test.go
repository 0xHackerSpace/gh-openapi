package cmd

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/0xHackerSpace/gh-openapi/internal/keystore"
	"github.com/0xHackerSpace/gh-openapi/internal/registry"
	"github.com/zalando/go-keyring"
)

// Sentinelas falsos, um por fonte, para provar por onde nenhum vaza.
const (
	sentLogin = "SENTINELA-login-3f9c"
	sentEnv   = "SENTINELA-env-3f9c"
	sentH     = "SENTINELA-h-3f9c"
)

const (
	authUm     = "../testdata/auth-um.yaml"
	authVarios = "../testdata/auth.yaml"
)

func init() {
	ttyIn = func() bool { return false }
	readPassword = func() ([]byte, error) { return nil, errors.New("sem terminal no teste") }
}

// chaveiro dá ao teste um chaveiro mock vazio; nunca o real.
func chaveiro(t *testing.T) {
	t.Helper()
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
}

func semChaveiro(t *testing.T) {
	t.Helper()
	keyring.MockInitWithError(errors.New("sem serviço de segredos"))
	t.Cleanup(keyring.MockInit)
}

// entrada põe s na entrada padrão (sem terminal).
func entrada(t *testing.T, s string) {
	t.Helper()
	stdin = strings.NewReader(s)
	t.Cleanup(func() { stdin = nil })
}

// terminalLogin simula terminal com as respostas em linhas e o token digitado.
func terminalLogin(t *testing.T, respostas, token string) {
	t.Helper()
	isTerminal, ttyIn, stdin = func() bool { return true }, func() bool { return true }, strings.NewReader(respostas)
	readPassword = func() ([]byte, error) { return []byte(token), nil }
	t.Cleanup(func() {
		isTerminal, ttyIn, stdin = func() bool { return false }, func() bool { return false }, nil
		readPassword = func() ([]byte, error) { return nil, errors.New("sem terminal no teste") }
	})
}

// capturaStderr devolve o que os avisos escreveram.
func capturaStderr(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	stderr = &buf
	t.Cleanup(func() { stderr = os.Stderr })
	return &buf
}

// gravado grava os headers recebidos por caminho.
type gravado struct {
	*httptest.Server
	mu   sync.Mutex
	seen map[string]http.Header
	hits int
}

func novoGravado(t *testing.T) *gravado {
	t.Helper()
	a := &gravado{seen: map[string]http.Header{}}
	a.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		a.seen[r.URL.Path] = r.Header.Clone()
		a.hits++
		a.mu.Unlock()
		w.Write([]byte(`{}`))
	}))
	t.Cleanup(a.Close)
	return a
}

func (a *gravado) header(path, h string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.seen[path].Get(h)
}

func (a *gravado) reset() {
	a.mu.Lock()
	a.seen, a.hits = map[string]http.Header{}, 0
	a.mu.Unlock()
}

// login registra api com spec e base e faz login com o token pela entrada.
func login(t *testing.T, api, spec, base, token string, extra ...string) string {
	t.Helper()
	mustRun(t, "api", "add", api, spec, "--server", base)
	entrada(t, token)
	return mustRun(t, append([]string{"api", "login", api}, extra...)...)
}

func semSentinela(t *testing.T, what string, ss ...string) {
	t.Helper()
	for _, s := range ss {
		for _, v := range []string{sentLogin, sentEnv, sentH, fakeToken} {
			if strings.Contains(s, v) {
				t.Errorf("%s: valor de credencial na saída: %q", what, s)
			}
		}
	}
}

func TestLoginPelaEntradaEUso(t *testing.T) {
	isolate(t)
	chaveiro(t)
	srv := novoGravado(t)
	out := login(t, "a", authUm, srv.URL, "  "+sentLogin+"\n")
	origin := credential.OriginOf(srv.URL)
	if !strings.Contains(out, "scheme token") || !strings.Contains(out, "pinned to "+origin) {
		t.Errorf("saída do login: %q", out)
	}
	semSentinela(t, "login", out)
	if c, _ := keystore.Load("a"); c == nil || c.Value != sentLogin || c.Origin != origin {
		t.Fatalf("item: %+v", c)
	}
	// Outro diretório, nova execução: gerado e call autenticam sem -H (01).
	t.Chdir(t.TempDir())
	mustRun(t, "a", "itens", "get")
	if got := srv.header("/itens", "Authorization"); got != "Bearer "+sentLogin {
		t.Errorf("gerado: %q", got)
	}
	srv.reset()
	mustRun(t, "call", "a", "listItens")
	if got := srv.header("/itens", "Authorization"); got != "Bearer "+sentLogin {
		t.Errorf("call: %q", got)
	}
	// security: [] sai sem.
	mustRun(t, "a", "publico", "get")
	if got := srv.header("/publico", "Authorization"); got != "" {
		t.Errorf("security []: %q", got)
	}
}

func TestLoginRecusas(t *testing.T) {
	isolate(t)
	chaveiro(t)
	srv := novoGravado(t)
	mustRun(t, "api", "add", "a", authUm, "--server", srv.URL)
	for _, c := range []struct {
		args  []string
		in    string
		want  string
		wantN string // texto que não pode aparecer
	}{
		{[]string{"api", "login", "a", sentLogin}, sentLogin, "usage: gh openapi api login", ""},
		{[]string{"api", "login", "a", "--token", sentLogin}, sentLogin, "unknown flag: --token", ""},
		{[]string{"api", "login", "a", "--with-token"}, sentLogin, "unknown flag: --with-token", ""},
		{[]string{"api", "login", "a"}, "  \n", "empty token", ""},
		{[]string{"api", "login", "a"}, "abc\x1b[2J" + sentLogin, "control character", ""},
		{[]string{"api", "login", "a"}, sentLogin + "\nlinha2", "control character", ""},
		{[]string{"api", "login", "naoexiste"}, sentLogin, "is not registered", ""},
	} {
		entrada(t, c.in)
		out, err := run(t, c.args...)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: %v", c.args, err)
			continue
		}
		semSentinela(t, strings.Join(c.args, " "), out, err.Error())
	}
	if got, _ := keystore.Load("a"); got != nil {
		t.Error("recusa gravou")
	}
	if got, _ := keystore.Load("naoexiste"); got != nil {
		t.Error("API sem registro gravou")
	}
}

func TestLoginSubstituiSoAMesmaAPI(t *testing.T) {
	isolate(t)
	chaveiro(t)
	srv := novoGravado(t)
	login(t, "a", authUm, srv.URL, "um")
	login(t, "b", authUm, srv.URL, "outra")
	entrada(t, "dois")
	mustRun(t, "api", "login", "a")
	if c, _ := keystore.Load("a"); c.Value != "dois" {
		t.Errorf("a: %q", c.Value)
	}
	if c, _ := keystore.Load("b"); c.Value != "outra" {
		t.Errorf("b mudou: %q", c.Value)
	}
}

func TestLoginSemChaveiro(t *testing.T) {
	isolate(t)
	semChaveiro(t)
	srv := novoGravado(t)
	mustRun(t, "api", "add", "minha-api", authUm, "--server", srv.URL)
	before := dirFiles(t)
	r := strings.NewReader(sentLogin)
	stdin = r
	t.Cleanup(func() { stdin = nil })
	out, err := run(t, "api", "login", "minha-api")
	if err == nil || !strings.Contains(err.Error(), "GH_OPENAPI_TOKEN_MINHA_API") {
		t.Fatalf("sem chaveiro: %v", err)
	}
	semSentinela(t, "sem chaveiro", out, err.Error())
	if r.Len() != len(sentLogin) {
		t.Error("a entrada foi lida antes de conferir o chaveiro")
	}
	if after := dirFiles(t); after != before {
		t.Errorf("arquivo novo: %s -> %s", before, after)
	}
	// Com a variável, gerado e call autenticam mesmo sem chaveiro (09).
	t.Setenv("GH_OPENAPI_TOKEN_MINHA_API", sentEnv)
	mustRun(t, "minha-api", "itens", "get")
	if got := srv.header("/itens", "Authorization"); got != "Bearer "+sentEnv {
		t.Errorf("variável no gerado: %q", got)
	}
	srv.reset()
	mustRun(t, "call", "minha-api", "listItens")
	if got := srv.header("/itens", "Authorization"); got != "Bearer "+sentEnv {
		t.Errorf("variável no call: %q", got)
	}
	// Outra origem não recebe e avisa.
	errOut := capturaStderr(t)
	outro := novoGravado(t)
	mustRun(t, "minha-api", "itens", "get", "--server", outro.URL)
	if got := outro.header("/itens", "Authorization"); got != "" {
		t.Errorf("--server de outra origem recebeu: %q", got)
	}
	if !strings.Contains(errOut.String(), "was not sent") {
		t.Errorf("sem aviso: %q", errOut.String())
	}
	semSentinela(t, "aviso", errOut.String())
}

// dirFiles lista os arquivos sob GH_CONFIG_DIR.
func dirFiles(t *testing.T) string {
	t.Helper()
	var names []string
	filepath.WalkDir(os.Getenv("GH_CONFIG_DIR"), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			names = append(names, p)
		}
		return nil
	})
	return strings.Join(names, ",")
}

func TestLoginVariosEsquemas(t *testing.T) {
	isolate(t)
	chaveiro(t)
	srv := novoGravado(t)
	mustRun(t, "api", "add", "a", authVarios, "--server", srv.URL)

	// Sem terminal e sem --scheme: recusa com os nomes.
	entrada(t, sentLogin)
	_, err := run(t, "api", "login", "a")
	if err == nil || !strings.Contains(err.Error(), "--scheme") || !strings.Contains(err.Error(), "chaveApi") {
		t.Errorf("sem terminal: %v", err)
	}
	// Esquema recusado e inexistente.
	for scheme, want := range map[string]string{"basico": "basico (http basic)", "naQuery": "apiKey in query", "nada": "does not declare"} {
		entrada(t, sentLogin)
		if _, err := run(t, "api", "login", "a", "--scheme", scheme); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("--scheme %s: %v", scheme, err)
		}
	}
	if c, _ := keystore.Load("a"); c != nil {
		t.Fatal("recusa gravou")
	}
	// --scheme escolhe.
	entrada(t, sentLogin)
	mustRun(t, "api", "login", "a", "--scheme", "chaveApi")
	if c, _ := keystore.Load("a"); c == nil || c.Scheme.Name != "chaveApi" {
		t.Fatalf("--scheme: %+v", c)
	}
	mustRun(t, "a", "chave", "get")
	if got := srv.header("/chave", "X-API-Key"); got != sentLogin {
		t.Errorf("apiKey: %q", got)
	}
	// Terminal: escolhe pelo número (ordem estável: bearerAuth, chaveApi, oauth, oidc).
	terminalLogin(t, "3\n", sentLogin)
	out := mustRun(t, "api", "login", "a")
	if !strings.Contains(out, "3. oauth") || !strings.Contains(out, "scheme oauth") {
		t.Errorf("pergunta: %q", out)
	}
	if c, _ := keystore.Load("a"); c.Scheme.Name != "oauth" {
		t.Errorf("escolha pelo número: %+v", c.Scheme)
	}
}

func TestLoginSoRecusados(t *testing.T) {
	isolate(t)
	chaveiro(t)
	dir := t.TempDir()
	p := filepath.Join(dir, "s.yaml")
	os.WriteFile(p, []byte(`openapi: 3.1.0
info: {title: x, version: '1'}
components:
  securitySchemes:
    b: {type: http, scheme: basic}
paths: {}
`), 0o600)
	mustRun(t, "api", "add", "s", p, "--server", "https://s.example")
	entrada(t, sentLogin)
	if _, err := run(t, "api", "login", "s"); err == nil || !strings.Contains(err.Error(), "b (http basic)") {
		t.Errorf("só recusados: %v", err)
	}
	if c, _ := keystore.Load("s"); c != nil {
		t.Error("gravou")
	}
}

func TestLoginHTTPForaDeLoopback(t *testing.T) {
	isolate(t)
	chaveiro(t)
	mustRun(t, "api", "add", "a", authUm, "--server", "http://api.exemplo.test")
	// Sem terminal: recusa.
	entrada(t, sentLogin)
	if _, err := run(t, "api", "login", "a"); err == nil || !strings.Contains(err.Error(), "unencrypted") {
		t.Errorf("sem terminal: %v", err)
	}
	// "n": recusa.
	terminalLogin(t, "n\n", sentLogin)
	if _, err := run(t, "api", "login", "a"); err == nil || !strings.Contains(err.Error(), "canceled") {
		t.Errorf("n: %v", err)
	}
	if c, _ := keystore.Load("a"); c != nil {
		t.Fatal("recusa gravou")
	}
	// "s": grava com allow_http.
	terminalLogin(t, "y\n", sentLogin)
	if out := mustRun(t, "api", "login", "a"); !strings.Contains(out, "unencrypted") {
		t.Errorf("confirmação sem o aviso: %q", out)
	}
	if c, _ := keystore.Load("a"); c == nil || !c.AllowHTTP {
		t.Errorf("allow_http: %+v", c)
	}
}

func TestLoginAvisaVariavel(t *testing.T) {
	isolate(t)
	chaveiro(t)
	srv := novoGravado(t)
	t.Setenv("GH_OPENAPI_TOKEN_A", sentEnv)
	out := login(t, "a", authUm, srv.URL, sentLogin)
	if !strings.Contains(out, "the GH_OPENAPI_TOKEN_A variable is set and takes precedence over the keychain") {
		t.Errorf("sem aviso da variável: %q", out)
	}
	semSentinela(t, "login", out)
}

func TestLogoutEStatus(t *testing.T) {
	isolate(t)
	chaveiro(t)
	srv := novoGravado(t)
	t.Setenv("GH_OPENAPI_TOKEN_A", "")
	t.Setenv("GH_OPENAPI_TOKEN_B", "")
	login(t, "a", authUm, srv.URL, sentLogin)
	mustRun(t, "api", "add", "b", authVarios, "--server", srv.URL)
	origin := credential.OriginOf(srv.URL)

	out := mustRun(t, "api", "status", "a")
	for _, want := range []string{"Credential:", "keychain", "Scheme:", "token (bearer in Authorization)", "Pinned origin:", origin, "Current origin:"} {
		if !strings.Contains(out, want) {
			t.Errorf("status sem %q: %q", want, out)
		}
	}
	// Sem nome: as duas, em ordem.
	out = mustRun(t, "api", "status")
	ia, ib := regexp.MustCompile(`API:\s+a\n`).FindStringIndex(out), regexp.MustCompile(`API:\s+b\n`).FindStringIndex(out)
	if ia == nil || ib == nil || ib[0] < ia[0] || !strings.Contains(out, "none") {
		t.Errorf("status de todas: %q", out)
	}
	// Variável e chaveiro: vale a variável, item ignorado.
	t.Setenv("GH_OPENAPI_TOKEN_A", sentEnv)
	out = mustRun(t, "api", "status", "a")
	if !strings.Contains(out, "GH_OPENAPI_TOKEN_A variable (the keychain also has one, ignored)") {
		t.Errorf("status com os dois: %q", out)
	}
	semSentinela(t, "status", out)
	// Logout com a variável: apaga e avisa.
	out = mustRun(t, "api", "logout", "a")
	if !strings.Contains(out, "deleted") || !strings.Contains(out, "still applies") {
		t.Errorf("logout: %q", out)
	}
	t.Setenv("GH_OPENAPI_TOKEN_A", "")
	srv.reset()
	mustRun(t, "a", "itens", "get")
	if got := srv.header("/itens", "Authorization"); got != "" {
		t.Errorf("depois do logout: %q", got)
	}
	// Logout sem item: sem erro.
	if out := mustRun(t, "api", "logout", "a"); !strings.Contains(out, "There was no credential") {
		t.Errorf("logout sem item: %q", out)
	}
	// Origem que difere: item plantado com outra origem.
	keystore.Save(credential.Credential{API: "a", Value: sentLogin, Scheme: credential.Scheme{Name: "token"}, Origin: "https://antiga.example:443"})
	if out := mustRun(t, "api", "status", "a"); !strings.Contains(out, "(differs: log in again)") {
		t.Errorf("origem que difere: %q", out)
	}
	// http confirmado.
	keystore.Save(credential.Credential{API: "a", Value: sentLogin, Scheme: credential.Scheme{Name: "token"}, Origin: origin, AllowHTTP: true})
	if out := mustRun(t, "api", "status", "a"); !strings.Contains(out, "confirmed at login") {
		t.Errorf("http confirmado: %q", out)
	}
	// Chaveiro indisponível.
	semChaveiro(t)
	if out := mustRun(t, "api", "status", "a"); !strings.Contains(out, "Keychain:") || !strings.Contains(out, "unavailable") {
		t.Errorf("indisponível: %q", out)
	}
}

func TestApiUsoComLogin(t *testing.T) {
	_, err := run(t, "api")
	for _, sub := range []string{"login", "logout", "status"} {
		if err == nil || !strings.Contains(err.Error(), "api "+sub) {
			t.Errorf("uso sem %s: %v", sub, err)
		}
	}
}

func TestRemoveEAddApagamCredencial(t *testing.T) {
	isolate(t)
	chaveiro(t)
	srv := novoGravado(t)
	login(t, "a", authUm, srv.URL, sentLogin)
	if out := mustRun(t, "api", "remove", "a"); !strings.Contains(out, "deleted from the keychain") {
		t.Errorf("remove: %q", out)
	}
	if c, _ := keystore.Load("a"); c != nil {
		t.Error("remove deixou o item")
	}
	// Item que sobrou (ex.: remoção com o chaveiro fora) some no add.
	keystore.Save(credential.Credential{API: "a", Value: sentLogin, Origin: credential.OriginOf(srv.URL)})
	out := mustRun(t, "api", "add", "a", authUm, "--server", srv.URL)
	if c, _ := keystore.Load("a"); c != nil || !strings.Contains(out, "left over") {
		t.Errorf("add de nome novo não apagou a sobra: %q", out)
	}
	srv.reset()
	mustRun(t, "a", "itens", "get")
	if got := srv.header("/itens", "Authorization"); got != "" {
		t.Errorf("registrar de novo recuperou a credencial: %q", got)
	}
	// remove com chaveiro fora: avisa e remove.
	semChaveiro(t)
	if out := mustRun(t, "api", "remove", "a"); !strings.Contains(out, "Warning") {
		t.Errorf("remove sem chaveiro: %q", out)
	}
	if _, err := registry.Get("a"); err == nil {
		t.Error("registro ficou")
	}
}

// refresh e add --force que mudam a origem pedem confirmação que cita a
// credencial; recusada nada muda; confirmada, o item some (SPEC-003-22).
func TestMudancaDeOrigemApagaCredencial(t *testing.T) {
	for _, via := range []string{"refresh", "add --force"} {
		t.Run(via, func(t *testing.T) {
			isolate(t)
			chaveiro(t)
			f := newFakeAPI(t, apiSpec("1", "http://h1.example", 1))
			mustRun(t, "api", "add", "rec", f.spec())
			keystore.Save(credential.Credential{API: "rec", Value: sentLogin, Origin: "http://h1.example:80", AllowHTTP: true})
			// Só o esquema muda (http -> https) no mesmo host.
			f.set(apiSpec("1", "https://h1.example", 1), 0)
			cmdArgs := []string{"api", "refresh", "rec"}
			if via != "refresh" {
				cmdArgs = []string{"api", "add", "rec", f.spec(), "--force"}
			}
			before := regFile(t, "rec")
			out, err := run(t, cmdArgs...)
			if err == nil || !strings.Contains(err.Error(), "login credential for rec will be deleted") || !strings.Contains(err.Error(), "--yes") {
				t.Errorf("sem terminal: %q %v", out, err)
			}
			terminalLogin(t, "n\n", "")
			out, err = run(t, cmdArgs...)
			if err == nil || !strings.Contains(out, "will be deleted") {
				t.Errorf("n: %q %v", out, err)
			}
			if string(regFile(t, "rec")) != string(before) {
				t.Error("recusa gravou")
			}
			if c, _ := keystore.Load("rec"); c == nil {
				t.Fatal("recusa apagou o item")
			}
			semSentinela(t, "confirmação", out, err.Error())
			out = mustRun(t, append(cmdArgs, "--yes")...)
			if !strings.Contains(out, "deleted from the keychain") {
				t.Errorf("--yes: %q", out)
			}
			if c, _ := keystore.Load("rec"); c != nil {
				t.Error("--yes não apagou o item")
			}
			if e, _ := registry.Get("rec"); e.Base != "https://h1.example" {
				t.Errorf("registro: %s", e.Base)
			}
		})
	}
	// Sem item: add --force segue sem perguntar, como hoje.
	isolate(t)
	chaveiro(t)
	f := newFakeAPI(t, apiSpec("1", "http://h1.example", 1))
	mustRun(t, "api", "add", "rec", f.spec())
	f.set(apiSpec("1", "http://h2.example", 1), 0)
	mustRun(t, "api", "add", "rec", f.spec(), "--force")
}

// Credencial ilegível não diz a origem: na troca de origem conta como presa
// à antiga e passa pela mesma confirmação; na mesma origem fica (ressalva 1
// do seguranca no PR #112).
func TestMudancaDeOrigemApagaIlegivel(t *testing.T) {
	for _, via := range []string{"refresh", "add --force"} {
		t.Run(via, func(t *testing.T) {
			isolate(t)
			chaveiro(t)
			f := newFakeAPI(t, apiSpec("1", "http://h1.example", 1))
			mustRun(t, "api", "add", "rec", f.spec())
			keyring.Set("gh-openapi", "rec", "não é json")
			cmdArgs := []string{"api", "refresh", "rec"}
			if via != "refresh" {
				cmdArgs = []string{"api", "add", "rec", f.spec(), "--force"}
			}
			mustRun(t, cmdArgs...)
			if raw, _ := keyring.Get("gh-openapi", "rec"); raw != "não é json" {
				t.Fatal("mesma origem apagou o ilegível")
			}
			f.set(apiSpec("1", "http://h2.example", 1), 0)
			out, err := run(t, cmdArgs...)
			if err == nil || !strings.Contains(err.Error(), "unreadable login credentials for rec will be deleted") || !strings.Contains(err.Error(), "--yes") {
				t.Errorf("sem terminal: %q %v", out, err)
			}
			if _, err := keyring.Get("gh-openapi", "rec"); err != nil {
				t.Fatal("recusa apagou o item")
			}
			out = mustRun(t, append(cmdArgs, "--yes")...)
			if !strings.Contains(out, "deleted from the keychain") {
				t.Errorf("--yes: %q", out)
			}
			if _, err := keyring.Get("gh-openapi", "rec"); err == nil {
				t.Error("--yes não apagou o ilegível")
			}
		})
	}
}

// --server de outra origem sai sem a credencial; na mesma, vai. call sem
// registro nunca leva credencial de login nem de variável (SPEC-003-18, 23).
func TestCredencialSoComRegistro(t *testing.T) {
	isolate(t)
	chaveiro(t)
	srv := novoGravado(t)
	login(t, "auth-um", authUm, srv.URL, sentLogin)
	t.Setenv("GH_OPENAPI_TOKEN_AUTH_UM", "")
	mustRun(t, "call", "auth-um", "listItens", "--server", srv.URL+"/")
	if got := srv.header("/itens", "Authorization"); got != "Bearer "+sentLogin {
		t.Errorf("--server na mesma origem: %q", got)
	}
	cwd, _ := os.Getwd()
	abs := filepath.Join(cwd, authUm)
	t.Chdir(filepath.Dir(abs))
	t.Setenv("GH_OPENAPI_TOKEN_AUTH_UM", sentEnv)
	for _, args := range [][]string{
		{"call", "./auth-um.yaml", "listItens", "--server", srv.URL},
		{"call", abs, "listItens", "--server", srv.URL},
	} {
		srv.reset()
		mustRun(t, args...)
		if got := srv.header("/itens", "Authorization"); got != "" {
			t.Errorf("%v: %q", args, got)
		}
	}
	srvSpec := newFakeAPI(t, "")
	body, _ := os.ReadFile(abs)
	srvSpec.set(string(body), 0)
	if _, err := run(t, "call", srvSpec.spec(), "listItens", "--server", srv.URL); err != nil {
		t.Fatal(err)
	}
	if srvSpec.auth {
		t.Error("URL sem registro levou credencial")
	}
}

func TestRedirectRecusadoPelaCLI(t *testing.T) {
	isolate(t)
	chaveiro(t)
	outro := novoGravado(t)
	origem := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, outro.URL+"/x", http.StatusFound)
	}))
	defer origem.Close()
	login(t, "a", authUm, origem.URL, sentLogin)
	_, err := run(t, "a", "itens", "get")
	if err == nil || !strings.Contains(err.Error(), "not followed") {
		t.Errorf("redirect: %v", err)
	}
	if outro.hits != 0 {
		t.Error("destino recebeu requisição")
	}
	semSentinela(t, "redirect", err.Error())
}

func TestDryRunMascara(t *testing.T) {
	isolate(t)
	chaveiro(t)
	srv := novoGravado(t)
	t.Setenv("GH_OPENAPI_TOKEN_A", "")
	login(t, "a", authVarios, srv.URL, sentLogin, "--scheme", "bearerAuth")
	out := mustRun(t, "a", "itens", "get", "--dry-run")
	if !strings.Contains(out, "Authorization: *** (login)") {
		t.Errorf("login: %q", out)
	}
	t.Setenv("GH_OPENAPI_TOKEN_A", sentEnv)
	if out := mustRun(t, "a", "itens", "get", "--dry-run"); !strings.Contains(out, "Authorization: *** (env)") {
		t.Errorf("env: %q", out)
	}
	if out := mustRun(t, "a", "itens", "get", "--dry-run", "-H", "Authorization: Bearer "+sentH); !strings.Contains(out, "Authorization: *** (-H)") {
		t.Errorf("-H: %q", out)
	}
	// apiKey: o header do esquema e o -H de outro esquema da spec, mascarados.
	t.Setenv("GH_OPENAPI_TOKEN_A", "")
	entrada(t, sentLogin)
	mustRun(t, "api", "login", "a", "--scheme", "chaveApi")
	out = mustRun(t, "call", "a", "getChave", "--dry-run", "-H", "Authorization: "+sentH)
	if !strings.Contains(out, "X-Api-Key: *** (login)") || !strings.Contains(out, "Authorization: *** (-H)") {
		t.Errorf("apiKey: %q", out)
	}
	semSentinela(t, "dry-run", out)
}

func TestSigiloEmMensagens(t *testing.T) {
	isolate(t)
	chaveiro(t)
	srv := novoGravado(t)
	errOut := capturaStderr(t)
	login(t, "a", authVarios, srv.URL, sentLogin, "--scheme", "bearerAuth")
	var all []string
	add := func(args ...string) {
		out, err := run(t, args...)
		all = append(all, out)
		if err != nil {
			all = append(all, err.Error())
		}
	}
	add("api", "status", "a")
	add("api", "show", "a")
	add("a", "--help")
	add("a", "itens", "get", "--help")
	add("a", "itens", "get", "--dry-run")
	add("call", "a", "listItens", "--dry-run")
	add("a", "itens", "get", "-H", "Bearer "+sentH) // -H sem ':'
	add("a", "itens", "get", "-H", "X-Pattern: "+sentH)
	add("a", "itens", "get", "--x-num", sentH)
	add("call", "a", "listItens", "-p", "X-Curto="+sentH)
	add("a", "itens", "get", "--server", "http://localhost:1")
	t.Setenv("GH_OPENAPI_TOKEN_A", sentEnv)
	add("api", "status")
	add("a", "itens", "get", "--dry-run")
	add("api", "logout", "a")
	add("api", "remove", "a")
	all = append(all, errOut.String())
	semSentinela(t, "varredura", all...)
	// Nenhum arquivo da extensão tem o valor.
	filepath.WalkDir(os.Getenv("GH_CONFIG_DIR"), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := os.ReadFile(p)
			if bytes.Contains(b, []byte(sentLogin)) || bytes.Contains(b, []byte(sentEnv)) {
				t.Errorf("valor em %s", p)
			}
		}
		return nil
	})
}

// A leitura da spec em add e refresh nunca leva credencial, mesmo na origem
// da base (parte 6 do plano).
func TestLeituraDaSpecSemCredencial(t *testing.T) {
	isolate(t)
	chaveiro(t)
	body, _ := os.ReadFile(authUm)
	f := newFakeAPI(t, string(body))
	mustRun(t, "api", "add", "a", f.spec(), "--server", f.URL)
	entrada(t, sentLogin)
	mustRun(t, "api", "login", "a")
	t.Setenv("GH_OPENAPI_TOKEN_A", sentEnv)
	mustRun(t, "api", "refresh", "a")
	mustRun(t, "api", "add", "a", f.spec(), "--server", f.URL, "--force")
	if f.auth {
		t.Error("a leitura da spec levou Authorization")
	}
}

func TestParametroDeCredencialNaCLI(t *testing.T) {
	isolate(t)
	chaveiro(t)
	srv := novoGravado(t)
	mustRun(t, "api", "add", "a", authVarios, "--server", srv.URL)
	if _, err := run(t, "a", "itens", "get", "--authorization", "x"); err == nil || !strings.Contains(err.Error(), "unknown flag") {
		t.Errorf("--authorization: %v", err)
	}
	if _, err := run(t, "a", "itens", "get", "-p", "authorization=x"); err == nil || !strings.Contains(err.Error(), "api login a") {
		t.Errorf("-p Authorization: %v", err)
	}
	if srv.hits != 0 {
		t.Error("requisição enviada")
	}
	out := mustRun(t, "a", "itens", "get", "--help")
	for _, want := range []string{"Authentication: use gh openapi api login a, the GH_OPENAPI_TOKEN_A variable", "header Authorization", "header X-API-Key", "--x-trace"} {
		if !strings.Contains(out, want) {
			t.Errorf("ajuda sem %q:\n%s", want, out)
		}
	}
	if out := mustRun(t, "a", "publico", "get", "--help"); strings.Contains(out, "Authentication:") {
		t.Errorf("security [] com linha de autenticação:\n%s", out)
	}
}

func TestApiHelp(t *testing.T) {
	for _, arg := range []string{"--help", "-h", "help"} {
		out, err := run(t, "api", arg)
		if err != nil || !strings.Contains(out, "api login <name>") {
			t.Errorf("api %s: %q %v", arg, out, err)
		}
	}
}

// Registro ilegível: add --force substitui como antes, e a credencial
// antiga presa a outra origem passa pela confirmação e é apagada.
func TestAddForceRegistroIlegivel(t *testing.T) {
	isolate(t)
	chaveiro(t)
	srv := novoGravado(t)
	ilegivel := func() {
		os.MkdirAll(registry.Dir(), 0o700)
		os.WriteFile(filepath.Join(registry.Dir(), "a.json"), []byte("{não é json"), 0o600)
	}
	ilegivel()
	if _, err := run(t, "api", "add", "a", authUm, "--server", srv.URL); err == nil {
		t.Error("sem --force deveria falhar")
	}
	mustRun(t, "api", "add", "a", authUm, "--server", srv.URL, "--force")
	if e, err := registry.Get("a"); err != nil || e.Base != srv.URL {
		t.Fatalf("não substituiu: %+v %v", e, err)
	}
	ilegivel()
	keystore.Save(credential.Credential{API: "a", Value: sentLogin, Scheme: credential.Scheme{Name: "token"}, Origin: "https://antiga.example:443"})
	if _, err := run(t, "api", "add", "a", authUm, "--server", srv.URL, "--force"); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Errorf("credencial de outra origem sem confirmação: %v", err)
	}
	out := mustRun(t, "api", "add", "a", authUm, "--server", srv.URL, "--force", "--yes")
	if c, _ := keystore.Load("a"); c != nil || !strings.Contains(out, "deleted") {
		t.Errorf("credencial antiga ficou: %q", out)
	}
	mustRun(t, "a", "itens", "get")
	if got := srv.header("/itens", "Authorization"); got != "" {
		t.Errorf("credencial antiga enviada: %q", got)
	}
}

// A variável vale mas não pode ir por http fora de loopback: o status diz.
func TestStatusVariavelHTTP(t *testing.T) {
	isolate(t)
	chaveiro(t)
	mustRun(t, "api", "add", "a", authUm, "--server", "http://api.exemplo.test")
	t.Setenv("GH_OPENAPI_TOKEN_A", sentEnv)
	out := mustRun(t, "api", "status", "a")
	if !strings.Contains(out, "no (http outside loopback") || !strings.Contains(out, "the variable is never") {
		t.Errorf("status: %q", out)
	}
	semSentinela(t, "status", out)
	// Loopback: sem a linha.
	mustRun(t, "api", "add", "b", authUm, "--server", "http://127.0.0.1:9")
	t.Setenv("GH_OPENAPI_TOKEN_B", sentEnv)
	if out := mustRun(t, "api", "status", "b"); strings.Contains(out, "not sent") {
		t.Errorf("loopback: %q", out)
	}
}

// SPEC-008-42: com restos no chaveiro, login (colado e pelo navegador) e logout
// falham sem contradizer o que ficou gravado; remove avisa.
func TestRestosNoChaveiro(t *testing.T) {
	w := novoWeb(t, "web", oauthFix)
	terminalLogin(t, "", "")
	resto := fmt.Errorf("the new login was saved; %w: web#abc#0", keystore.ErrLeftover)
	save, del := saveCredential, deleteCredential
	t.Cleanup(func() { saveCredential, deleteCredential = save, del })
	saveCredential = func(credential.Credential) error { return resto }
	t.Setenv(credential.EnvName(w.api), "x")
	out, err := w.login(t, "--scheme", "entra", "--auth-url", w.p.AuthURL(), "--token-url", w.p.TokenURL(), "--scope", "a")
	if err == nil || err.Error() != resto.Error() || !strings.Contains(out, "takes precedence") {
		t.Errorf("login --web: %q %v", out, err)
	}
	srv := novoGravado(t)
	mustRun(t, "api", "add", "a", authUm, "--server", srv.URL)
	ttyIn = func() bool { return false }
	entrada(t, sentLogin)
	t.Setenv(credential.EnvName("a"), "x")
	if out, err := run(t, "api", "login", "a"); err == nil || err.Error() != resto.Error() || strings.Contains(out, "saved in the keychain") || !strings.Contains(out, "takes precedence") {
		t.Errorf("login colado: %q %v", out, err)
	}
	deleteCredential = func(string) (bool, error) { return true, resto }
	out, err = run(t, "api", "logout", "a")
	if err == nil || err.Error() != resto.Error() || strings.Contains(out, "deleted from the keychain") || !strings.Contains(out, "still applies") {
		t.Errorf("logout: %q %v", out, err)
	}
	if out := mustRun(t, "api", "remove", "a"); !strings.Contains(out, "Warning: "+resto.Error()) || strings.Contains(out, "was not deleted") {
		t.Errorf("remove: %q", out)
	}
}
