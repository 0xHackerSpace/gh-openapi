package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/0xHackerSpace/gh-openapi/internal/keystore"
	"github.com/0xHackerSpace/gh-openapi/internal/oauth/oauthtest"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/zalando/go-keyring"
)

// SPEC-016: vários esquemas juntos (AND), de ponta a ponta na CLI e no MCP,
// sempre com o chaveiro mock e GH_CONFIG_DIR temporário.

const (
	authAnd    = "../testdata/auth-and.yaml"
	sw2And     = "../testdata/swagger2-and.yaml"
	sentKey    = "SENTINELA-AND-KEY-7d1"
	sentBearer = "SENTINELA-AND-BEARER-7d1"
	sentVar    = "SENTINELA-AND-VAR-7d1"
)

var sentsAnd = []string{sentKey, sentBearer, sentVar, sentKey + "2", oauthtest.SentAccess, oauthtest.SentRefresh}

func semAnd(t *testing.T, what string, ss ...string) {
	t.Helper()
	semSentinela(t, what, ss...)
	for _, s := range ss {
		for _, v := range sentsAnd {
			if strings.Contains(s, v) {
				t.Errorf("%s: valor de credencial na saída: %q", what, s)
			}
		}
	}
}

// limparVars garante que nenhuma variável de credencial da máquina vale.
func limparVars(t *testing.T, api string, schemes ...string) {
	t.Helper()
	t.Setenv(credential.EnvName(api), "")
	for _, s := range schemes {
		t.Setenv(credential.SchemeEnvName(api, s), "")
	}
}

func loginEsquema(t *testing.T, api, scheme, token string) string {
	t.Helper()
	entrada(t, token)
	return mustRun(t, "api", "login", api, "--scheme", scheme)
}

func registraAnd(t *testing.T, fixture string) *gravado {
	t.Helper()
	isolate(t)
	chaveiro(t)
	limparVars(t, "a", "api-key", "bearer", "entra", "outra", "dup1", "dup2")
	srv := novoGravado(t)
	mustRun(t, "api", "add", "a", fixture, "--server", srv.URL)
	return srv
}

func esquemasGravados(t *testing.T, api string) map[string]string {
	t.Helper()
	all, err := keystore.LoadAll(api)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, c := range all {
		out[c.Scheme.Name] = c.Value
	}
	return out
}

// T08: login por esquema acumula só o que vai junto, diz o que falta e o que
// saiu (SPEC-016-01, 02, 04, 07, 40).
func TestAndLogin(t *testing.T) {
	registraAnd(t, authAnd)
	out := loginEsquema(t, "a", "api-key", sentKey)
	for _, want := range []string{
		"Requirement api-key + bearer still needs: bearer (use gh openapi api login a --scheme bearer, the GH_OPENAPI_TOKEN_A or GH_OPENAPI_TOKEN__A__BEARER variable",
		"Requirement api-key + entra still needs: entra (use gh openapi api login a --scheme entra, the GH_OPENAPI_TOKEN__A__ENTRA variable",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("login sem %q:\n%s", want, out)
		}
	}
	out = loginEsquema(t, "a", "bearer", sentBearer)
	if strings.Contains(out, "still needs: bearer") || strings.Contains(out, "deleted") {
		t.Errorf("segundo login: %s", out)
	}
	if g := esquemasGravados(t, "a"); g["api-key"] != sentKey || g["bearer"] != sentBearer {
		t.Errorf("gravadas: %d", len(g))
	}
	// De novo em api-key: substitui só ela.
	loginEsquema(t, "a", "api-key", sentKey+"2")
	if g := esquemasGravados(t, "a"); g["api-key"] != sentKey+"2" || g["bearer"] != sentBearer {
		t.Error("o login de novo mexeu em outro esquema")
	}
	st := mustRun(t, "api", "status", "a")
	for _, want := range []string{"Scheme:", "api-key (apikey in X-API-Key)", "bearer (bearer in Authorization)", "GH_OPENAPI_TOKEN__A__API_KEY", "Requirements:", "api-key + bearer:", "complete", "missing entra", "naQuery (apiKey in query, not sent)"} {
		if !strings.Contains(st, want) {
			t.Errorf("status sem %q:\n%s", want, st)
		}
	}
	// dup1 nunca vai junto de api-key nem de bearer: as duas saem (decisão 5).
	out = loginEsquema(t, "a", "dup1", "SENTINELA-AND-DUP")
	if !strings.Contains(out, "Credential for scheme api-key deleted (it is never required together with dup1)") || !strings.Contains(out, "scheme bearer deleted") {
		t.Errorf("decisão 5: %s", out)
	}
	// dup1 + dup2 no mesmo header nunca é escolhido: não sugerir completar.
	if !strings.Contains(out, "Requirement dup1 + dup2 cannot be sent (two schemes in the same header).") || strings.Contains(out, "still needs: dup2") {
		t.Errorf("mesmo header: %s", out)
	}
	if g := esquemasGravados(t, "a"); len(g) != 1 {
		t.Errorf("sobrou %d", len(g))
	}
	semAnd(t, "login", out, st)
	// Ajuda de api login cita as variáveis (SPEC-016-07).
	if _, err := run(t, "api", "login"); err == nil || !strings.Contains(err.Error(), "GH_OPENAPI_TOKEN__<NAME>__<SCHEME>") {
		t.Errorf("ajuda: %v", err)
	}
}

// SPEC-016-40 numa spec sem AND: o login em outro esquema substitui, como
// hoje, e diz qual saiu.
func TestAndLoginSemAnd(t *testing.T) {
	isolate(t)
	chaveiro(t)
	limparVars(t, "b", "chaveApi", "bearerAuth")
	srv := novoGravado(t)
	mustRun(t, "api", "add", "b", authVarios, "--server", srv.URL)
	loginEsquema(t, "b", "chaveApi", sentKey)
	out := loginEsquema(t, "b", "bearerAuth", sentBearer)
	if !strings.Contains(out, "Credential for scheme chaveApi deleted (it is never required together with bearerAuth)") || strings.Contains(out, "still needs") {
		t.Errorf("sem AND: %s", out)
	}
	if g := esquemasGravados(t, "b"); len(g) != 1 || g["bearerAuth"] != sentBearer {
		t.Error("não substituiu")
	}
}

// SPEC-016-40 com A-B e A-C: login em C mantém A (vai junto de C) e apaga B
// (nunca junto de C), dizendo qual saiu.
func TestAndLoginTrocaParceiro(t *testing.T) {
	isolate(t)
	chaveiro(t)
	limparVars(t, "c", "ka", "kb", "kc")
	spec := filepath.Join(t.TempDir(), "abc.yaml")
	os.WriteFile(spec, []byte(`openapi: 3.1.0
info: {title: abc, version: "1"}
servers: [{url: "https://abc.example"}]
components:
  securitySchemes:
    ka: {type: apiKey, in: header, name: X-A}
    kb: {type: apiKey, in: header, name: X-B}
    kc: {type: apiKey, in: header, name: X-C}
paths:
  /ab:
    get:
      operationId: getAB
      security: [{ka: [], kb: []}]
      responses: {"200": {description: ok}}
  /ac:
    get:
      operationId: getAC
      security: [{ka: [], kc: []}]
      responses: {"200": {description: ok}}
`), 0o600)
	mustRun(t, "api", "add", "c", spec)
	loginEsquema(t, "c", "ka", sentKey)
	loginEsquema(t, "c", "kb", sentBearer)
	out := loginEsquema(t, "c", "kc", sentVar)
	if !strings.Contains(out, "Credential for scheme kb deleted (it is never required together with kc).") || strings.Contains(out, "scheme ka deleted") {
		t.Errorf("40: %s", out)
	}
	if g := esquemasGravados(t, "c"); len(g) != 2 || g["ka"] != sentKey || g["kc"] != sentVar {
		t.Errorf("gravadas: %d", len(g))
	}
	semAnd(t, "troca de parceiro", out)
}

// SPEC-016-36: credencial gravada por versão anterior (V 1) fica igual ao
// entrar o segundo esquema que vai junto.
func TestAndCompatibilidade(t *testing.T) {
	srv := registraAnd(t, authAnd)
	antigo := credential.Credential{API: "a", Value: sentKey, Source: "login", Scheme: credential.Scheme{Name: "api-key"}, Origin: credential.OriginOf(srv.URL)}
	if err := keystore.Save(antigo); err != nil { // formato de hoje
		t.Fatal(err)
	}
	// Autentica o que autenticava sem novo login (SPEC-016-35): /web exige entra junto.
	mustRun(t, "call", "a", "getPublico")
	if _, err := run(t, "call", "a", "getWeb"); err == nil || !strings.Contains(err.Error(), "missing entra") {
		t.Errorf("/web só com api-key: %v", err)
	}
	loginEsquema(t, "a", "bearer", sentBearer)
	if g := esquemasGravados(t, "a"); g["api-key"] != sentKey || g["bearer"] != sentBearer {
		t.Error("a antiga não ficou")
	}
}

// T09: envio pela CLI (SPEC-016-12, 13, 15, 16, 17, 18, 19, 28, 41, 42).
func TestAndEnvio(t *testing.T) {
	srv := registraAnd(t, authAnd)
	errw := capturaStderr(t)
	// Sem credencial nenhuma: sai como hoje (19), e -H sozinho não é parcial (41).
	mustRun(t, "call", "a", "getE")
	mustRun(t, "call", "a", "getE", "-H", "X-API-Key: "+sentVar)
	if srv.header("/e", "X-API-Key") != sentVar {
		t.Error("-H sozinho não foi")
	}
	loginEsquema(t, "a", "api-key", sentKey)
	// Parcial: recusado antes do envio, com o que falta (18).
	srv.reset()
	_, err := run(t, "call", "a", "getE")
	if err == nil || !strings.Contains(err.Error(), "missing bearer (no credential)") || !strings.Contains(err.Error(), "gh openapi api login a --scheme bearer") ||
		!strings.Contains(err.Error(), `-H "Authorization: ..."`) || srv.hits != 0 {
		t.Errorf("parcial: %v (%d requisições)", err, srv.hits)
	}
	// --dry-run termina igual (28).
	if _, derr := run(t, "call", "a", "getE", "--dry-run"); derr == nil || derr.Error() != err.Error() {
		t.Errorf("--dry-run: %v", derr)
	}
	// {} depois do parcial: sai sem credencial, sem erro (16).
	mustRun(t, "call", "a", "postAnon")
	if srv.header("/anon", "X-API-Key") != "" {
		t.Error("parcial com {} levou credencial")
	}
	loginEsquema(t, "a", "bearer", sentBearer)
	srv.reset()
	mustRun(t, "call", "a", "getE")
	if srv.header("/e", "X-API-Key") != sentKey || srv.header("/e", "Authorization") != "Bearer "+sentBearer {
		t.Errorf("12: %q %q", srv.header("/e", "X-API-Key"), srv.header("/e", "Authorization"))
	}
	// -H no header de um esquema vence (15).
	mustRun(t, "call", "a", "getE", "-H", "X-API-Key: da-pessoa")
	if srv.header("/e", "X-API-Key") != "da-pessoa" || srv.header("/e", "Authorization") != "Bearer "+sentBearer {
		t.Error("15")
	}
	// -p no header de um esquema (parâmetro da operação) também vence (15).
	mustRun(t, "call", "a", "getParam", "-p", "X-API-Key=da-pessoa-p")
	if srv.header("/param", "X-API-Key") != "da-pessoa-p" || srv.header("/param", "Authorization") != "Bearer "+sentBearer {
		t.Errorf("15 com -p: %q", srv.header("/param", "X-API-Key"))
	}
	// --dry-run com a fonte de cada (28), com a variável do esquema.
	t.Setenv("GH_OPENAPI_TOKEN__A__BEARER", sentVar)
	dry := mustRun(t, "call", "a", "getE", "--dry-run")
	if !strings.Contains(dry, "X-Api-Key: *** (login)") || !strings.Contains(dry, "Authorization: *** (env)") {
		t.Errorf("--dry-run: %s", dry)
	}
	dry = mustRun(t, "call", "a", "getE", "--dry-run", "-H", "X-API-Key: "+sentH)
	if !strings.Contains(dry, "X-Api-Key: *** (-H)") {
		t.Errorf("--dry-run -H: %s", dry)
	}
	mustRun(t, "call", "a", "getE")
	if srv.header("/e", "Authorization") != "Bearer "+sentVar {
		t.Error("a variável do esquema não valeu")
	}
	t.Setenv("GH_OPENAPI_TOKEN__A__BEARER", "")
	// Não enviável: vai o bearer, com aviso (42).
	errw.Reset()
	mustRun(t, "call", "a", "getMisto")
	if srv.header("/misto", "Authorization") != "Bearer "+sentBearer || !strings.Contains(errw.String(), "the scheme naQuery (apiKey in query) is not sent by this extension: give it with -p or -H") {
		t.Errorf("42: %q", errw.String())
	}
	// Mesmo header: nunca completo (17).
	loginEsquema(t, "a", "dup1", "SENTINELA-AND-DUP")
	loginEsquema(t, "a", "dup2", "SENTINELA-AND-DUP")
	if _, err := run(t, "call", "a", "getDup"); err == nil || !strings.Contains(err.Error(), "two schemes use the header") {
		t.Errorf("17: %v", err)
	}
	semAnd(t, "envio", errw.String(), dry)
}

// SPEC-016-15 com -p: só com bearer gravado, o -p no header de api-key
// completa o requisito e vai o valor da pessoa. No comando gerado o -p no
// header de credencial é recusado (SPEC-003-36), com a dica do esquema
// daquele header.
func TestAndParamNoHeader(t *testing.T) {
	srv := registraAnd(t, authAnd)
	loginEsquema(t, "a", "bearer", sentBearer)
	if _, err := run(t, "call", "a", "getParam"); err == nil || srv.hits != 0 {
		t.Fatalf("sem -p devia ser parcial: %v", err)
	}
	mustRun(t, "call", "a", "getParam", "-p", "X-API-Key=da-pessoa", "-p", "q=1")
	if srv.header("/param", "X-API-Key") != "da-pessoa" || srv.header("/param", "Authorization") != "Bearer "+sentBearer {
		t.Errorf("15: %q %q", srv.header("/param", "X-API-Key"), srv.header("/param", "Authorization"))
	}
	var out string
	var err error
	for _, verb := range []string{"list", "get"} {
		if out, err = run(t, "a", "param", verb, "-p", "X-API-Key=x"); err == nil || !strings.Contains(err.Error(), "neither a command") {
			break
		}
	}
	if err == nil || !strings.Contains(err.Error(), "-p X-API-Key refused") || !strings.Contains(err.Error(), "--scheme api-key") || !strings.Contains(err.Error(), "GH_OPENAPI_TOKEN__A__API_KEY") {
		t.Errorf("comando gerado: %q %v", out, err)
	}
}

// SPEC-016-13 e 20 pela CLI: primeiro completo; credencial presa a outra
// origem conta como ausente, com o motivo.
func TestAndAlternativasEOrigem(t *testing.T) {
	srv := registraAnd(t, authAnd)
	origin := credential.OriginOf(srv.URL)
	put := func(scheme, value, origem string) {
		t.Helper()
		c := credential.Credential{API: "a", Value: value, Source: "login", Scheme: credential.Scheme{Name: scheme}, Origin: origem}
		if _, err := keystore.Put(c, []string{"api-key", "bearer", "entra"}); err != nil {
			t.Fatal(err)
		}
	}
	put("entra", "SENTINELA-AND-ENTRA", origin)
	put("api-key", sentKey, origin)
	mustRun(t, "call", "a", "getOu")
	if srv.header("/ou", "Authorization") != "Bearer SENTINELA-AND-ENTRA" || srv.header("/ou", "X-API-Key") != "" {
		t.Error("13: só entra")
	}
	put("bearer", sentBearer, "https://outra.example:443")
	if _, err := run(t, "call", "a", "getE"); err == nil || !strings.Contains(err.Error(), "missing bearer (pinned to https://outra.example:443, this call goes to "+origin+")") {
		t.Errorf("20: %v", err)
	}
	put("bearer", sentBearer, origin)
	mustRun(t, "call", "a", "getOu")
	if srv.header("/ou", "Authorization") != "Bearer "+sentBearer || srv.header("/ou", "X-API-Key") != sentKey {
		t.Error("13: A e B primeiro")
	}
}

// SPEC-016-10 pela CLI: a variável que dois esquemas leem não vale; aviso.
func TestAndColisaoNaCLI(t *testing.T) {
	isolate(t)
	chaveiro(t)
	srv := novoGravado(t)
	f := filepath.Join(t.TempDir(), "colide.yaml")
	os.WriteFile(f, []byte(`openapi: 3.1.0
info: {title: c, version: "1"}
components:
  securitySchemes:
    api-key: {type: apiKey, in: header, name: X-A}
    api_key: {type: apiKey, in: header, name: X-B}
paths:
  /x:
    get:
      operationId: getX
      security: [{api-key: []}]
      responses: {"200": {description: ok}}
`), 0o600)
	t.Setenv("GH_OPENAPI_TOKEN_C", "")
	t.Setenv("GH_OPENAPI_TOKEN__C__API_KEY", sentVar)
	mustRun(t, "api", "add", "c", f, "--server", srv.URL)
	errw := capturaStderr(t)
	mustRun(t, "call", "c", "getX")
	if srv.header("/x", "X-A") != "" || !strings.Contains(errw.String(), "the variable GH_OPENAPI_TOKEN__C__API_KEY is read by more than one scheme (c/api-key, c/api_key): it was not used") {
		t.Errorf("colisão: %q %q", srv.header("/x", "X-A"), errw.String())
	}
	st := mustRun(t, "api", "status", "c")
	if !strings.Contains(st, "GH_OPENAPI_TOKEN__C__API_KEY ignored: also read by c/api_key") {
		t.Errorf("status: %s", st)
	}
	semAnd(t, "colisão", errw.String(), st)
}

// T10: ajuda e api show (SPEC-016-27, 31).
func TestAndAjudaEShow(t *testing.T) {
	registraAnd(t, authAnd)
	ajuda := func(id string) string {
		t.Helper()
		word := strings.ToLower(strings.TrimPrefix(id, "get"))
		for _, verb := range []string{"list", "get"} {
			out, err := run(t, "a", word, verb, "--help")
			if err == nil && strings.Contains(out, "/"+word) {
				return out
			}
		}
		t.Fatalf("sem ajuda de %s", id)
		return ""
	}
	ou := ajuda("getOu")
	for _, want := range []string{"Authentication (any one line; schemes joined by + go together):", "api-key + bearer: api-key: use gh openapi api login a --scheme api-key", "entra: entra: use gh openapi api login a --scheme entra"} {
		if !strings.Contains(ou, want) {
			t.Errorf("ajuda /ou sem %q:\n%s", want, ou)
		}
	}
	// /e: um requisito com os dois esquemas juntos (27).
	if e := ajuda("getE"); !strings.Contains(e, "Authentication (any one line; schemes joined by + go together):\n  api-key + bearer: api-key: use gh openapi api login a --scheme api-key, the GH_OPENAPI_TOKEN__A__API_KEY variable") ||
		!strings.Contains(e, "; bearer: use gh openapi api login a --scheme bearer, the GH_OPENAPI_TOKEN_A or GH_OPENAPI_TOKEN__A__BEARER variable") {
		t.Errorf("ajuda /e:\n%s", e)
	}
	// Parâmetro no header de api-key: a dica é a do esquema, com --scheme.
	if p := ajuda("getParam"); !strings.Contains(p, "(no flag)  header X-API-Key: string; use gh openapi api login a --scheme api-key, the GH_OPENAPI_TOKEN__A__API_KEY variable") {
		t.Errorf("ajuda /param:\n%s", p)
	}
	if m := ajuda("getMisto"); !strings.Contains(m, "Not sent by this extension (give with -p or -H): naQuery (apiKey in query)") {
		t.Errorf("ajuda /misto:\n%s", m)
	}
	if so := ajuda("getSo"); !strings.Contains(so, "Authentication: use gh openapi api login a, the GH_OPENAPI_TOKEN_A variable (or GH_OPENAPI_TOKEN__A__BEARER)") {
		t.Errorf("ajuda /so:\n%s", so)
	}
	if p := ajuda("getPublico"); strings.Contains(p, "Authentication") {
		t.Errorf("ajuda /publico:\n%s", p)
	}
	show := mustRun(t, "api", "show", "a")
	for _, want := range []string{"Security requirements (schemes joined by + go together):", "  api-key + bearer\n", "  (anonymous)\n", "  bearer + naQuery (apiKey in query, not sent)\n", "  basico (http basic, not sent)\n"} {
		if !strings.Contains(show, want) {
			t.Errorf("show sem %q:\n%s", want, show)
		}
	}
	// Não consulta chaveiro nem variáveis.
	t.Setenv("GH_OPENAPI_TOKEN__A__BEARER", sentVar)
	semChaveiro(t)
	if again := mustRun(t, "api", "show", "a"); again != show {
		t.Error("api show mudou com chaveiro e variáveis")
	}
}

// T13: logout e mudança de origem com o conjunto (SPEC-016-32, 33).
func TestAndLogoutERemove(t *testing.T) {
	srv := registraAnd(t, authAnd)
	loginEsquema(t, "a", "api-key", sentKey)
	loginEsquema(t, "a", "bearer", sentBearer)
	// Mudança de origem: a confirmação lista os esquemas antes de gravar.
	_, err := run(t, "api", "add", "a", authAnd, "--server", "https://outra.example", "--force")
	if err == nil || !strings.Contains(err.Error(), "the login credentials for a (schemes api-key, bearer) will be deleted") {
		t.Errorf("origem: %v", err)
	}
	if g := esquemasGravados(t, "a"); len(g) != 2 {
		t.Error("recusada, mas mudou")
	}
	t.Setenv("GH_OPENAPI_TOKEN__A__BEARER", sentVar)
	out := mustRun(t, "api", "logout", "a")
	if !strings.Contains(out, "Credentials for a deleted from the keychain (schemes api-key, bearer).") || !strings.Contains(out, "the GH_OPENAPI_TOKEN__A__BEARER variable is set and still applies") {
		t.Errorf("logout: %s", out)
	}
	if g := esquemasGravados(t, "a"); len(g) != 0 {
		t.Error("logout deixou credencial")
	}
	if out := mustRun(t, "api", "logout", "a"); !strings.Contains(out, "There was no credential for a in the keychain.") {
		t.Errorf("logout sem nada: %s", out)
	}
	t.Setenv("GH_OPENAPI_TOKEN__A__BEARER", "")
	loginEsquema(t, "a", "api-key", sentKey)
	loginEsquema(t, "a", "bearer", sentBearer)
	mustRun(t, "api", "add", "a", authAnd, "--server", "https://outra.example", "--force", "--yes")
	if g := esquemasGravados(t, "a"); len(g) != 0 {
		t.Error("mudança de origem deixou credencial")
	}
	mustRun(t, "api", "add", "a", authAnd, "--server", srv.URL, "--force", "--yes")
	loginEsquema(t, "a", "api-key", sentKey)
	loginEsquema(t, "a", "bearer", sentBearer)
	mustRun(t, "api", "remove", "a")
	if g := esquemasGravados(t, "a"); len(g) != 0 {
		t.Error("remove deixou credencial")
	}
}

// SPEC-016-33 por api refresh: a spec muda de origem e a confirmação lista
// os esquemas; com --yes, as duas credenciais saem.
func TestAndRefreshMudaOrigem(t *testing.T) {
	isolate(t)
	chaveiro(t)
	limparVars(t, "a", "api-key", "bearer")
	raw, err := os.ReadFile(authAnd)
	if err != nil {
		t.Fatal(err)
	}
	f := newFakeAPI(t, string(raw))
	mustRun(t, "api", "add", "a", f.spec())
	loginEsquema(t, "a", "api-key", sentKey)
	loginEsquema(t, "a", "bearer", sentBearer)
	f.set(strings.Replace(string(raw), "https://and.example", "https://outra.example", 1), 0)
	_, err = run(t, "api", "refresh", "a")
	if err == nil || !strings.Contains(err.Error(), "the login credentials for a (schemes api-key, bearer) will be deleted") || !strings.Contains(err.Error(), "--yes") {
		t.Errorf("sem --yes: %v", err)
	}
	if g := esquemasGravados(t, "a"); len(g) != 2 {
		t.Error("recusada, mas mudou")
	}
	out := mustRun(t, "api", "refresh", "a", "--yes")
	if !strings.Contains(out, "deleted from the keychain") {
		t.Errorf("--yes: %s", out)
	}
	if g := esquemasGravados(t, "a"); len(g) != 0 {
		t.Errorf("sobrou %d credencial", len(g))
	}
	semAnd(t, "refresh", out, err.Error())
}

// Ressalva 1 do seguranca no PR #112 com um conjunto V 3 de verdade: soma
// ruim no principal, troca de origem com --yes; não sobra principal, parte
// nem #pending.
func TestAndIlegivelTrocaOrigem(t *testing.T) {
	registraAnd(t, authAnd)
	loginEsquema(t, "a", "api-key", sentKey)
	loginEsquema(t, "a", "bearer", sentBearer)
	raw, _ := keyring.Get("gh-openapi", "a")
	var h struct {
		V   int    `json:"v"`
		Gen string `json:"gen"`
		N   int    `json:"n"`
	}
	if json.Unmarshal([]byte(raw), &h) != nil || h.V != 3 || h.N < 1 {
		t.Fatalf("principal: v%d n%d", h.V, h.N)
	}
	keyring.Set("gh-openapi", "a", fmt.Sprintf(`{"v":3,"gen":%q,"n":%d,"sum":"00"}`, h.Gen, h.N))
	if _, err := run(t, "api", "add", "a", authAnd, "--server", "https://outra.example", "--force"); err == nil || !strings.Contains(err.Error(), "unreadable login credentials for a will be deleted") {
		t.Errorf("sem --yes: %v", err)
	}
	mustRun(t, "api", "add", "a", authAnd, "--server", "https://outra.example", "--force", "--yes")
	users := []string{"a", "a#pending"}
	for i := 0; i < h.N; i++ {
		users = append(users, fmt.Sprintf("a#%s#%d", h.Gen, i))
	}
	for _, u := range users {
		if _, err := keyring.Get("gh-openapi", u); err == nil {
			t.Errorf("sobrou %s", u)
		}
	}
}

// T12: Swagger 2.0 com dois esquemas no mesmo item (SPEC-016-23).
func TestAndSwagger2(t *testing.T) {
	srv := registraAnd(t, sw2And)
	loginEsquema(t, "a", "api-key", sentKey)
	if _, err := run(t, "call", "a", "getE"); err == nil || !strings.Contains(err.Error(), "missing bearer") {
		t.Errorf("18: %v", err)
	}
	if _, err := run(t, "call", "a", "getE", "--dry-run"); err == nil || !strings.Contains(err.Error(), "missing bearer") {
		t.Errorf("18 --dry-run: %v", err)
	}
	mustRun(t, "call", "a", "getAnon") // {} antes: sai sem credencial (16)
	loginEsquema(t, "a", "bearer", sentBearer)
	mustRun(t, "call", "a", "getE")
	if srv.header("/e", "X-API-Key") != sentKey || srv.header("/e", "Authorization") != sentBearer {
		t.Errorf("12: %q %q", srv.header("/e", "X-API-Key"), srv.header("/e", "Authorization"))
	}
	mustRun(t, "call", "a", "getOu")
	if srv.header("/ou", "X-API-Key") != sentKey || srv.header("/ou", "X-Outra") != "" {
		t.Error("13")
	}
	dry := mustRun(t, "call", "a", "getE", "--dry-run")
	if !strings.Contains(dry, "X-Api-Key: *** (login)") || !strings.Contains(dry, "Authorization: *** (login)") {
		t.Errorf("--dry-run: %s", dry)
	}
}

// T07 e SPEC-016-03, 28: colado e navegador convivem; --dry-run com o login
// do navegador vencido não fala com o provedor; a chamada real renova só o
// do navegador.
func TestAndWeb(t *testing.T) {
	w := novoWeb(t, "a", authAnd)
	limparVars(t, "a", "api-key", "bearer", "entra")
	errw := capturaStderr(t)
	w.p.Set(func(p *oauthtest.Provider) { p.ExpiresIn = 30 })
	loginEsquema(t, "a", "api-key", sentKey)
	terminalLogin(t, "", "")
	out, err := w.login(t, "--scheme", "entra", "--auth-url", w.p.AuthURL(), "--token-url", w.p.TokenURL(), "--scope", "a")
	if err != nil || strings.Contains(out, "deleted") {
		t.Fatalf("--web: %v %s", err, out)
	}
	if g := esquemasGravados(t, "a"); g["api-key"] != sentKey || len(g) != 2 {
		t.Error("colado e navegador não convivem")
	}
	tokens := w.p.Count("/token")
	dry := mustRun(t, "call", "a", "getWeb", "--dry-run")
	if !strings.Contains(dry, "Authorization: *** (login)") || !strings.Contains(dry, "X-Api-Key: *** (login)") || w.p.Count("/token") != tokens ||
		!strings.Contains(errw.String(), "the browser login of a (scheme entra) has expired; the real call refreshes it first") {
		t.Errorf("--dry-run: %s %q", dry, errw.String())
	}
	// Operação que não usa o navegador não renova.
	mustRun(t, "call", "a", "getPublico")
	if w.p.Count("/token") != tokens {
		t.Error("renovou sem usar o login do navegador")
	}
	mustRun(t, "call", "a", "getWeb")
	if w.p.Count("/token") != tokens+1 || w.a.ultimo().Header.Get("X-API-Key") != sentKey {
		t.Error("a chamada real não renovou ou não levou a colada")
	}
	if g := esquemasGravados(t, "a"); g["api-key"] != sentKey {
		t.Error("a renovação mexeu na colada")
	}
	st := mustRun(t, "api", "status", "a")
	if !strings.Contains(st, "keychain (browser login)") || !strings.Contains(st, "client_id:") {
		t.Errorf("status: %s", st)
	}
	semAnd(t, "web", dry, errw.String(), st, out)
	for _, s := range w.segredos() {
		if strings.Contains(dry+errw.String()+st+out, s) {
			t.Error("segredo do navegador na saída")
		}
	}
}

// T11: MCP (SPEC-016-24, 25, 26, 42).
func TestAndMCP(t *testing.T) {
	d := novoDestino(t)
	isolate(t)
	chaveiro(t)
	limparVars(t, "a", "api-key", "bearer", "entra")
	mustRun(t, "api", "add", "a", authAnd, "--server", d.URL)
	loginEsquema(t, "a", "api-key", sentKey)
	cs, errw := servir(t, "a")
	tools := nomesDasTools(t, cs)
	var nome string
	for n := range tools {
		if strings.HasPrefix(n, "e_") {
			nome = n
		}
	}
	if nome == "" {
		t.Fatalf("sem tool de /e: %v", tools)
	}
	// /param tem parâmetro X-API-Key no header: a checagem abaixo não é vazia.
	param := false
	for n := range tools {
		param = param || strings.HasPrefix(n, "param_")
	}
	if !param {
		t.Fatalf("sem tool de /param: %v", tools)
	}
	// Nenhuma tool tem entrada de credencial nem de header de esquema (26).
	for n, tool := range tools {
		b, _ := json.Marshal(tool.InputSchema)
		for _, h := range []string{"X-API-Key", "Authorization", "X-Dup", "token"} {
			if strings.Contains(strings.ToLower(string(b)), strings.ToLower(h)) {
				t.Errorf("tool %s com %s na entrada", n, h)
			}
		}
	}
	text, isErr := chamarTool(t, cs, nome, map[string]any{})
	if !isErr || !strings.Contains(text, "missing bearer (no credential)") || !strings.Contains(text, "gh openapi api login a --scheme bearer") || d.n() != 0 {
		t.Errorf("25: %v %q", isErr, text)
	}
	// Login depois vale na chamada seguinte, sem reiniciar.
	c := credential.Credential{API: "a", Value: sentBearer, Source: "login", Scheme: credential.Scheme{Name: "bearer"}, Origin: credential.OriginOf(d.URL)}
	if _, err := keystore.Put(c, []string{"api-key"}); err != nil {
		t.Fatal(err)
	}
	text2, isErr := chamarTool(t, cs, nome, map[string]any{})
	if isErr || d.last().Header.Get("X-API-Key") != sentKey || d.last().Header.Get("Authorization") != "Bearer "+sentBearer {
		t.Errorf("24: %v %q", isErr, text2)
	}
	var misto string
	for n := range tools {
		if strings.HasPrefix(n, "misto_") {
			misto = n
		}
	}
	text3, _ := chamarTool(t, cs, misto, map[string]any{})
	if !strings.Contains(text3, "warning: the scheme naQuery (apiKey in query) is not sent by this extension\n") && !strings.HasSuffix(text3, "warning: the scheme naQuery (apiKey in query) is not sent by this extension") {
		t.Errorf("42: %q", text3)
	}
	// Decisão do Ian (2026-12-30): no MCP o aviso não sugere -p nem -H.
	for _, l := range strings.Split(text3, "\n") {
		if strings.HasPrefix(l, "warning:") && (strings.Contains(l, "-p") || strings.Contains(l, "-H")) {
			t.Errorf("aviso do MCP sugere -p ou -H: %q", l)
		}
	}
	semAnd(t, "mcp", text, text2, text3, errw.String())
	_ = context.Background
	_ = mcp.ErrConnectionClosed
}

// T14: nenhum arquivo em GH_CONFIG_DIR tem valor de credencial de nenhum
// esquema (SPEC-016-06, 38).
func TestAndSigiloArquivos(t *testing.T) {
	registraAnd(t, authAnd)
	loginEsquema(t, "a", "api-key", sentKey)
	loginEsquema(t, "a", "bearer", sentBearer)
	var outs []string
	for _, args := range [][]string{{"api", "status"}, {"api", "show", "a"}, {"call", "a", "getE", "--dry-run"}, {"api", "logout", "a"}} {
		outs = append(outs, mustRun(t, args...))
	}
	semAnd(t, "varredura", outs...)
	filepath.WalkDir(os.Getenv("GH_CONFIG_DIR"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, _ := os.ReadFile(p)
		for _, v := range sentsAnd {
			if strings.Contains(string(b), v) {
				t.Errorf("%s tem valor de credencial", p)
			}
		}
		return nil
	})
}

// D1 pela CLI com a renovação de verdade (SPEC-016-20): recusa definitiva
// sem outro requisito dá o erro da SPEC-008-27, com --scheme e sem envio;
// com outro requisito completo, ele vale, com aviso; erro de rede aborta.
func TestAndRenovacaoRecusada(t *testing.T) {
	w := novoWeb(t, "a", authAnd)
	limparVars(t, "a", "api-key", "bearer", "entra")
	w.p.Set(func(p *oauthtest.Provider) { p.ExpiresIn = 30 })
	loginEsquema(t, "a", "api-key", sentKey)
	terminalLogin(t, "", "")
	if _, err := w.login(t, "--scheme", "entra", "--auth-url", w.p.AuthURL(), "--token-url", w.p.TokenURL(), "--scope", "a"); err != nil {
		t.Fatal(err)
	}
	w.p.Set(func(p *oauthtest.Provider) { p.TokenMode = oauthtest.TokenRefuse })
	n := len(w.a.vistos())
	_, err := run(t, "call", "a", "getWeb")
	if err == nil || !strings.Contains(err.Error(), "refreshing the login of a failed") || !strings.Contains(err.Error(), "gh openapi api login --web a --scheme entra;") || len(w.a.vistos()) != n {
		t.Errorf("recusa sem outro: %v (%d requisições)", err, len(w.a.vistos())-n)
	}
	// [{entra}, {bearer}]: a recusa deixa o bearer (variável) valer, com aviso.
	t.Setenv("GH_OPENAPI_TOKEN__A__BEARER", sentVar)
	errw := capturaStderr(t)
	mustRun(t, "call", "a", "getAlt")
	if w.a.ultimo().Header.Get("Authorization") != "Bearer "+sentVar || !strings.Contains(errw.String(), "this call used another security requirement") {
		t.Errorf("recusa com outro: %q", errw.String())
	}
	// Erro passageiro (provedor fora do ar): aborta, sem trocar de requisito.
	w.p.Close()
	n = len(w.a.vistos())
	if _, err := run(t, "call", "a", "getAlt"); err == nil || !strings.Contains(err.Error(), "refreshing the login of a failed") || len(w.a.vistos()) != n {
		t.Errorf("rede: %v (%d requisições)", err, len(w.a.vistos())-n)
	}
	semAnd(t, "D1", errw.String())
}

// SPEC-016-35: v1 e v2 gravados antes autenticam sem novo login, e nada é
// regravado por status, chamada e tool.
func TestAndFormatoAntigo(t *testing.T) {
	for _, web := range []bool{false, true} {
		srv := registraAnd(t, authAnd)
		c := credential.Credential{API: "a", Value: sentBearer, Source: "login", Scheme: credential.Scheme{Name: "entra"}, Origin: credential.OriginOf(srv.URL)}
		if web {
			c.OAuth = &credential.OAuth{ClientID: "c", TokenURL: "https://login.example/token", Refresh: "SENTINELA-AND-R", Expiry: time.Now().Add(24 * time.Hour)}
		}
		if err := keystore.Save(c); err != nil { // V 1 ou V 2, como antes
			t.Fatal(err)
		}
		foto := func() string {
			main, _ := keyring.Get("gh-openapi", "a")
			p, _ := keyring.Get("gh-openapi", "a#pending")
			return main + "|" + p
		}
		antes := foto()
		mustRun(t, "api", "status", "a")
		mustRun(t, "call", "a", "getOu")
		if srv.header("/ou", "Authorization") != "Bearer "+sentBearer {
			t.Errorf("web=%v: não autenticou", web)
		}
		cs, _ := servir(t, "a")
		for n := range nomesDasTools(t, cs) {
			if strings.HasPrefix(n, "ou_") {
				if text, isErr := chamarTool(t, cs, n, map[string]any{}); isErr {
					t.Errorf("tool: %s", text)
				}
			}
		}
		if foto() != antes {
			t.Errorf("web=%v: o chaveiro foi regravado", web)
		}
	}
}

// Ressalva 2: nome de esquema e header hostis da spec nunca viram comando
// pronto para colar (status, ajuda, login, recusa de 18).
func TestAndNomesHostis(t *testing.T) {
	isolate(t)
	chaveiro(t)
	srv := novoGravado(t)
	f := filepath.Join(t.TempDir(), "hostil.yaml")
	os.WriteFile(f, []byte(`openapi: 3.1.0
info: {title: h, version: "1"}
components:
  securitySchemes:
    'evil$(id)': {type: apiKey, in: header, name: 'X-Evil`+"`id`"+`'}
    ok-key: {type: apiKey, in: header, name: X-Ok}
paths:
  /h:
    get:
      operationId: getH
      security: [{'evil$(id)': [], ok-key: []}]
      responses: {"200": {description: ok}}
`), 0o600)
	t.Setenv("GH_OPENAPI_TOKEN_H", "")
	mustRun(t, "api", "add", "h", f, "--server", srv.URL)
	var outs []string
	outs = append(outs, loginEsquema(t, "h", "ok-key", sentKey))
	outs = append(outs, mustRun(t, "api", "status", "h"))
	help, _ := run(t, "h", "h", "list", "--help")
	if help == "" {
		help, _ = run(t, "h", "h", "get", "--help")
	}
	outs = append(outs, help)
	_, err := run(t, "call", "h", "getH")
	if err == nil || !strings.Contains(err.Error(), "missing evil$(id)") {
		t.Fatalf("18: %v", err)
	}
	outs = append(outs, err.Error())
	for _, o := range outs {
		if strings.Contains(o, "--scheme evil") || strings.Contains(o, "-H \"X-Evil") || strings.Contains(o, "--scheme 'evil") {
			t.Errorf("comando com nome hostil: %s", o)
		}
	}
	if !strings.Contains(err.Error(), "choose the scheme in the terminal") || !strings.Contains(help, "Authentication") {
		t.Errorf("sem a saída sem comando: %v\n%s", err, help)
	}
	semAnd(t, "hostil", outs...)
}

// SPEC-016-05 pela CLI: cada login guarda a própria confirmação de http.
func TestAndHTTPConfirmadoPorLogin(t *testing.T) {
	isolate(t)
	chaveiro(t)
	limparVars(t, "a", "api-key", "bearer")
	mustRun(t, "api", "add", "a", authAnd, "--server", "http://h.example")
	for _, s := range []string{"api-key", "bearer"} {
		terminalLogin(t, "y\n", "SENTINELA-AND-"+s)
		if out := mustRun(t, "api", "login", "a", "--scheme", s); !strings.Contains(out, "unencrypted") {
			t.Errorf("%s sem a confirmação: %s", s, out)
		}
	}
	all, err := keystore.LoadAll("a")
	if err != nil || len(all) != 2 || !all[0].AllowHTTP || !all[1].AllowHTTP {
		t.Errorf("AllowHTTP por login: %v %+v", err, len(all))
	}
}

// SPEC-016-09, 29: status com órfã, origem diferente e a variável da API
// ignorada pela do esquema.
func TestAndStatusFontes(t *testing.T) {
	registraAnd(t, authAnd)
	keystore.Save(credential.Credential{API: "a", Value: sentKey, Scheme: credential.Scheme{Name: "sumiu"}, Origin: "https://x.example:443"})
	st := mustRun(t, "api", "status", "a")
	if !strings.Contains(st, "keychain, with the scheme sumiu that the spec no longer sends (log in again)") {
		t.Errorf("órfã: %s", st)
	}
	keystore.Save(credential.Credential{API: "a", Value: sentBearer, Scheme: credential.Scheme{Name: "bearer"}, Origin: "https://antiga.example:443"})
	if st := mustRun(t, "api", "status", "a"); !strings.Contains(st, "https://antiga.example:443 (differs: log in again)") {
		t.Errorf("origem: %s", st)
	}
	t.Setenv("GH_OPENAPI_TOKEN_A", sentVar)
	t.Setenv("GH_OPENAPI_TOKEN__A__BEARER", sentVar+"2")
	st = mustRun(t, "api", "status", "a")
	if !strings.Contains(st, "GH_OPENAPI_TOKEN__A__BEARER variable (GH_OPENAPI_TOKEN_A also set, ignored) (the keychain also has one, ignored)") {
		t.Errorf("ignoradas: %s", st)
	}
	semAnd(t, "status", st)
}

// Conjunto ilegível: o login de junção é recusado e manda o logout; o que
// substitui tudo avisa que trocou o item (nunca em silêncio).
func TestAndIlegivel(t *testing.T) {
	registraAnd(t, authAnd)
	keyring.Set("gh-openapi", "a", "não é json")
	entrada(t, sentKey)
	_, err := run(t, "api", "login", "a", "--scheme", "api-key")
	if err == nil || !strings.Contains(err.Error(), "gh openapi api logout a") || !strings.Contains(err.Error(), "nothing was written") {
		t.Errorf("junção: %v", err)
	}
	if raw, _ := keyring.Get("gh-openapi", "a"); raw != "não é json" {
		t.Error("gravou sobre o ilegível")
	}
	srv := novoGravado(t)
	t.Setenv("GH_OPENAPI_TOKEN_B", "")
	mustRun(t, "api", "add", "b", authUm, "--server", srv.URL)
	keyring.Set("gh-openapi", "b", "não é json")
	entrada(t, sentKey)
	if out := mustRun(t, "api", "login", "b"); !strings.Contains(out, "Warning: the stored credential of b could not be read and was replaced by this login.") {
		t.Errorf("substituição: %s", out)
	}
}
