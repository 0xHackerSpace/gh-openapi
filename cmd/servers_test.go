package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/files"
	"github.com/0xHackerSpace/gh-openapi/internal/keystore"
	"github.com/0xHackerSpace/gh-openapi/internal/oauth"
	"github.com/0xHackerSpace/gh-openapi/internal/oauth/oauthtest"
	"github.com/0xHackerSpace/gh-openapi/internal/registry"
)

// specServers tem uma operação por caso de servers (issue #6). O
// operationId é também o apelido do comando e o nome da tool.
const specServers = `openapi: 3.0.3
info: {title: Servers, version: "1"}
servers: [{url: "{{API}}/v1"}]
security: [{token: []}]
paths:
  /itens:
    get:
      operationId: mesma
      servers: [{url: "{{OUTRO}}/v9"}, {url: "{{API}}/v2"}]
      responses: {"200": {description: ok}}
  /caminho:
    servers: [{url: /v2}]
    get:
      operationId: caminho
      responses: {"200": {description: ok}}
  /sem:
    get:
      operationId: sem
      responses: {"200": {description: ok}}
  /pag:
    get:
      operationId: pag
      servers: [{url: /v2}]
      responses:
        "200":
          description: ok
          headers: {Link: {schema: {type: string}}}
          content: {application/json: {schema: {type: array, items: {type: integer}}}}
  /envio:
    post:
      operationId: envio
      servers: [{url: /v2}]
      requestBody: {content: {application/octet-stream: {schema: {type: string, format: binary}}}}
      responses: {"200": {description: ok}}
  /fora:
    servers: [{url: "{{API}}/v2"}]
    get:
      operationId: fora
      servers: [{url: "{{OUTRO}}/v2"}]
      responses: {"200": {description: ok}}
    delete:
      operationId: apaga
      servers: [{url: "{{OUTRO}}/v2"}]
      responses: {"200": {description: ok}}
    post:
      operationId: foraenvio
      servers: [{url: "{{OUTRO}}/v2"}]
      requestBody: {content: {application/octet-stream: {schema: {type: string, format: binary}}}}
      responses: {"200": {description: ok}}
  /publica:
    get:
      operationId: publica
      security: []
      servers: [{url: "{{OUTRO}}/v2"}]
      responses: {"200": {description: ok}}
  /nenhum:
    get:
      operationId: nenhum
      servers: [{url: "v2"}]
      responses: {"200": {description: ok}}
  ".outro.example.com/x":
    post:
      operationId: emenda
      requestBody: {content: {application/octet-stream: {schema: {type: string, format: binary}}}}
      responses: {"200": {description: ok}}
components:
  securitySchemes:
    token: {type: http, scheme: bearer}
`

// recusaveis são as operações de specServers que nenhuma interface chama.
var recusaveis = []string{"fora", "apaga", "foraenvio", "publica", "nenhum"}

func specComServers(api, outro string) string {
	return strings.NewReplacer("{{API}}", api, "{{OUTRO}}", outro).Replace(specServers)
}

// apelidos dá a cada operação de specServers o nome do operationId.
func apelidos(t *testing.T, api string) {
	t.Helper()
	var b strings.Builder
	for _, id := range append([]string{"mesma", "caminho", "sem", "pag", "envio", "emenda"}, recusaveis...) {
		fmt.Fprintf(&b, "%s = %s\n", id, id)
	}
	if err := os.WriteFile(registry.AliasFile(api), []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}

// registraServers registra specServers como loja, com a base no primeiro
// destino; o segundo é a outra origem e nunca pode receber nada.
func registraServers(t *testing.T) (d, outro *destino, arquivoSpec string) {
	t.Helper()
	isolate(t)
	chaveiro(t)
	d, outro = novoDestino(t), novoDestino(t)
	arquivoSpec = arq(t, t.TempDir(), "s.yaml", specComServers(d.URL, outro.URL))
	mustRun(t, "api", "add", "loja", arquivoSpec)
	apelidos(t, "loja")
	t.Cleanup(func() {
		if outro.n() != 0 {
			t.Errorf("a outra origem recebeu %+v", outro.last())
		}
	})
	return d, outro, arquivoSpec
}

// argsTool são os argumentos da tool; a de upload recebe um arquivo.
func argsTool(id, arquivo string) any {
	if strings.HasSuffix(id, "envio") || id == "emenda" {
		return map[string]any{"body": arquivo}
	}
	return nil
}

// SPEC-001-34, 35, 50, 53, 54: na mesma origem, as três interfaces chamam a
// mesma URL, com a credencial, e --dry-run a mostra; sem servers próprio,
// vale a base.
func TestServersMesmaOrigem(t *testing.T) {
	d, _, _ := registraServers(t)
	entrada(t, sentLogin)
	mustRun(t, "api", "login", "loja")
	dir := t.TempDir()
	f := arq(t, dir, "a.bin", conteudo)
	dirs, err := files.NewDirs([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	defer dirs.Close()
	cs, _ := servirUp(t, "loja", dirs)
	for id, uri := range map[string]string{"mesma": "/v2/itens", "caminho": "/v2/caminho", "sem": "/v1/sem", "envio": "/v2/envio"} {
		var extra []string
		if id == "envio" {
			extra = []string{"--input", f}
		}
		for name, chama := range map[string]func(){
			"gerado": func() { mustRun(t, append([]string{"loja", id}, extra...)...) },
			"call":   func() { mustRun(t, append([]string{"call", "loja", id}, extra...)...) },
			"tool": func() {
				if text, isErr := chamarTool(t, cs, id, argsTool(id, "a.bin")); isErr {
					t.Errorf("tool %s: %s", id, text)
				}
			},
		} {
			n := d.n()
			chama()
			got := d.last()
			if d.n() != n+1 || got.URI != uri || got.Header.Get("Authorization") != "Bearer "+sentLogin {
				t.Errorf("%s %s: %s %v", name, id, got.URI, d.n()-n)
			}
			if id == "envio" && got.Body != conteudo {
				t.Errorf("%s: arquivo %q", name, got.Body)
			}
		}
		n := d.n()
		for _, args := range [][]string{{"loja", id}, {"call", "loja", id}} {
			out := mustRun(t, append(append(args, "--dry-run"), extra...)...)
			if !strings.Contains(strings.SplitN(out, "\n", 2)[0], " "+d.URL+uri) || d.n() != n {
				t.Errorf("%v --dry-run: %q", args, out)
			}
		}
	}
}

// SPEC-001-37, 38, 50, 51, 53, 54: recusa igual nas três interfaces, com e
// sem --dry-run, com e sem credencial, antes de abrir o arquivo e de
// perguntar no DELETE.
func TestServersRecusa(t *testing.T) {
	d, outro, _ := registraServers(t)
	origin := credOrigin(d.URL)
	for _, comLogin := range []bool{false, true} {
		if comLogin {
			entrada(t, sentLogin)
			mustRun(t, "api", "login", "loja")
		}
		dirs, err := files.NewDirs([]string{t.TempDir()})
		if err != nil {
			t.Fatal(err)
		}
		defer dirs.Close()
		cs, _ := servirUp(t, "loja", dirs)
		for _, id := range recusaveis {
			var extra []string
			if id == "foraenvio" {
				extra = []string{"--input", "/nao/existe"}
			}
			var msgs []string
			for _, args := range [][]string{{"loja", id}, {"loja", id, "--dry-run"}, {"call", "loja", id}, {"call", "loja", id, "--dry-run"}} {
				terminal(t, "y\n") // o DELETE perguntaria
				out, err := run(t, append(args, extra...)...)
				if err == nil || out != "" {
					t.Errorf("%v: %q %v", args, out, err)
					continue
				}
				msgs = append(msgs, err.Error())
			}
			for _, m := range msgs {
				if m != msgs[0] {
					t.Errorf("%s: mensagens diferentes: %q x %q", id, msgs[0], m)
				}
			}
			text, isErr := chamarTool(t, cs, id, argsTool(id, "nao-existe"))
			if !isErr {
				t.Errorf("tool %s: %q", id, text)
			}
			contem(t, strings.Join(msgs, "\n"), "call refused:", "--server")
			contem(t, text, "call refused:", "the command with --server", "another name")
			if id != "nenhum" {
				contem(t, strings.Join(msgs, "\n"), outro.URL+"/v2", origin, "request data goes there, the API credential does not")
				contem(t, text, outro.URL+"/v2", origin)
			}
		}
		// O servidor segue atendendo.
		if text, isErr := chamarTool(t, cs, "mesma", nil); isErr {
			t.Errorf("depois das recusas: %q", text)
		}
	}
	if d.n() != 2 {
		t.Errorf("%d requisições à API", d.n())
	}
}

// SPEC-001-55: caminho da spec que emenda no host da base é recusado no
// comando gerado, em call e na tool, antes de abrir o arquivo.
func TestCaminhoForaDaOrigemNasTresInterfaces(t *testing.T) {
	isolate(t)
	chaveiro(t)
	f := arq(t, t.TempDir(), "s.yaml", specComServers("https://api.example.com", "https://outro.example.com"))
	mustRun(t, "api", "add", "loja", f, "--server", "https://api")
	apelidos(t, "loja")
	for _, args := range [][]string{{"loja", "emenda"}, {"call", "loja", "emenda"}} {
		for _, extra := range [][]string{nil, {"--dry-run"}, {"--server", "https://api.example.com"}} {
			_, err := run(t, append(append(args, "--input", "/nao/existe"), extra...)...)
			if err == nil || !strings.Contains(err.Error(), "call refused: the path") || !strings.Contains(err.Error(), ".outro.example.com") {
				t.Errorf("%v %v: %v", args, extra, err)
			}
		}
	}
	dirs, err := files.NewDirs([]string{t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer dirs.Close()
	cs, _ := servirUp(t, "loja", dirs)
	if text, isErr := chamarTool(t, cs, "emenda", argsTool("emenda", "nao-existe")); !isErr || !strings.Contains(text, "call refused: the path") {
		t.Errorf("tool: %v %q", isErr, text)
	}
}

// SPEC-001-39: --server vence o servers da operação, na mesma origem e em
// outra (sem a credencial), e não muda o registro.
func TestServersComServer(t *testing.T) {
	d, _, _ := registraServers(t)
	capturaStderr(t)
	entrada(t, sentLogin)
	mustRun(t, "api", "login", "loja")
	before := regFile(t, "loja")
	terceiro := novoDestino(t)
	for _, args := range [][]string{{"loja", "fora"}, {"call", "loja", "fora"}} {
		mustRun(t, append(args, "--server", d.URL+"/v9")...)
		if got := d.last(); got.URI != "/v9/fora" || got.Header.Get("Authorization") != "Bearer "+sentLogin {
			t.Errorf("%v na mesma origem: %+v", args, got)
		}
		mustRun(t, append(args, "--server", terceiro.URL+"/v9")...)
		if got := terceiro.last(); got.URI != "/v9/fora" || got.Header.Get("Authorization") != "" {
			t.Errorf("%v em outra origem: %+v", args, got)
		}
	}
	if string(regFile(t, "loja")) != string(before) {
		t.Error("--server mudou o registro")
	}
}

// SPEC-001-40: com --server no registro, a origem de comparação é a dele.
func TestServersOrigemDoRegistro(t *testing.T) {
	isolate(t)
	f := arq(t, t.TempDir(), "s.yaml", specComServers("https://raiz.example.com", "https://api.example.com"))
	mustRun(t, "api", "add", "loja", f, "--server", "https://api.example.com/v1")
	contem(t, mustRun(t, "call", "loja", "fora", "--dry-run"), "GET https://api.example.com/v2/fora")
	contem(t, mustRun(t, "call", "loja", "mesma", "--dry-run"), "GET https://api.example.com/v9/itens")
	f = arq(t, t.TempDir(), "s.yaml", strings.ReplaceAll(specServers, "{{API}}", "https://raiz.example.com"))
	mustRun(t, "api", "add", "raiz", f, "--server", "https://api.example.com/v1")
	if out, err := run(t, "call", "raiz", "mesma", "--dry-run"); err == nil || !strings.Contains(err.Error(), "https://raiz.example.com/v2") {
		t.Errorf("origem da raiz: %q %v", out, err)
	}
}

// SPEC-001-43: uso direto por arquivo e por URL, com e sem base.
func TestServersUsoDireto(t *testing.T) {
	isolate(t)
	const api, outro = "https://api.example.com", "https://outro.example.com"
	com := specComServers(api, outro)
	sem := strings.Replace(com, `servers: [{url: "`+api+`/v1"}]`, "", 1)
	porURL := newFakeAPI(t, com)
	for _, src := range []string{arq(t, t.TempDir(), "s.yaml", com), porURL.spec()} {
		contem(t, mustRun(t, "call", src, "mesma", "--dry-run"), "GET "+api+"/v2/itens")
		if _, err := run(t, "call", src, "fora", "--dry-run"); err == nil || !strings.Contains(err.Error(), outro+"/v2") {
			t.Errorf("%s: %v", src, err)
		}
	}
	// Sem servers na raiz: por URL, a base é a origem da spec; por arquivo,
	// não há base, e o servers absoluto da operação não vale sozinho.
	porURL.set(sem, 0)
	contem(t, mustRun(t, "call", porURL.spec(), "caminho", "--dry-run"), "GET "+porURL.URL+"/v2/caminho")
	if _, err := run(t, "call", porURL.spec(), "mesma", "--dry-run"); err == nil || !strings.Contains(err.Error(), "call refused") {
		t.Errorf("por URL, outra origem: %v", err)
	}
	f := arq(t, t.TempDir(), "s.yaml", sem)
	if _, err := run(t, "call", f, "fora", "--dry-run"); err == nil || !strings.Contains(err.Error(), "call refused") || !strings.Contains(err.Error(), "--server") {
		t.Errorf("arquivo sem base: %v", err)
	}
	contem(t, mustRun(t, "call", f, "fora", "--server", api, "--dry-run"), "GET "+api+"/fora")
	contem(t, mustRun(t, "show", f, "fora"), "Server: call refused:", outro+"/v2", "no absolute base URL", "--server")
	// Variável sem default no host da raiz: não há base no uso direto; recusa, sem pânico.
	f = arq(t, t.TempDir(), "s.yaml", strings.Replace(com, api+"/v1", "https://{h}.example.com", 1))
	if _, err := run(t, "call", f, "mesma", "--dry-run"); err == nil || !strings.Contains(err.Error(), "no absolute base URL") {
		t.Errorf("variável no host da raiz: %v", err)
	}
	// Senha no servers da raiz não vira base nem aparece no --dry-run (#65).
	f = arq(t, t.TempDir(), "s.yaml", strings.Replace(com, api+"/v1", "https://u:s3gr3d0@api.example.com/v1", 1))
	out, err := run(t, "call", f, "sem", "--dry-run")
	if err == nil || !strings.Contains(err.Error(), "user or password") || strings.Contains(err.Error()+out, "s3gr3d0") {
		t.Errorf("senha no servers da raiz: %q %v", out, err)
	}
}

// SPEC-001-54: a recusa vem antes de renovar a credencial no provedor.
func TestServersRecusaSemRenovar(t *testing.T) {
	w := novoWeb(t, "web", oauthFix)
	b := strings.Replace(mustRead(t, w.spec), "paths:\n", "paths:\n  /fora:\n    get:\n      operationId: fora\n      servers: [{url: \"https://outro.example.com\"}]\n      responses: {\"200\": {description: ok}}\n", 1)
	if err := os.WriteFile(w.spec, []byte(b), 0o600); err != nil {
		t.Fatal(err)
	}
	mustRun(t, "api", "refresh", w.api)
	w.p.Set(func(p *oauthtest.Provider) { p.ExpiresIn = 30 })
	terminalLogin(t, "", "")
	if _, err := w.login(t, "--scheme", "entra", "--auth-url", w.p.AuthURL(), "--token-url", w.p.TokenURL(), "--scope", "a"); err != nil {
		t.Fatal(err)
	}
	oauth.OpenBrowser = naoAbrir
	cs, _ := servir(t, w.api)
	n := w.p.Count("/token")
	for _, args := range [][]string{{w.api, "fora", "get"}, {"call", w.api, "fora"}} {
		if _, err := run(t, args...); err == nil || !strings.Contains(err.Error(), "call refused") {
			t.Errorf("%v: %v", args, err)
		}
	}
	if text, isErr := chamarTool(t, cs, "fora_get", nil); !isErr || !strings.Contains(text, "call refused") {
		t.Errorf("tool: %q", text)
	}
	if w.p.Count("/token") != n || len(w.a.vistos()) != 0 {
		t.Error("a recusa renovou a credencial ou chamou a API")
	}
	// Controle: a chamada que segue renova.
	mustRun(t, "call", w.api, "listItens")
	if w.p.Count("/token") != n+1 {
		t.Error("controle: não renovou")
	}
}

// SPEC-001-54: --paginate parte da URL declarada e não sai da origem.
func TestServersPagina(t *testing.T) {
	isolate(t)
	outro := novoDestino(t)
	var uris []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uris = append(uris, r.URL.RequestURI())
		next := "/v2/pag?page=2"
		if r.URL.Query().Get("page") == "2" {
			next = outro.URL + "/v2/pag?page=3"
		}
		w.Header().Set("Link", "<"+next+`>; rel="next"`)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, "[1]")
	}))
	defer srv.Close()
	capturaStderr(t)
	mustRun(t, "api", "add", "loja", arq(t, t.TempDir(), "s.yaml", specComServers(srv.URL, outro.URL)))
	apelidos(t, "loja")
	if out, err := run(t, "loja", "pag", "--paginate"); err == nil || compacta(t, out) != "[1,1]" {
		t.Errorf("--paginate: %q %v", out, err)
	}
	if got := strings.Join(uris, " "); got != "/v2/pag /v2/pag?page=2" || outro.n() != 0 {
		t.Errorf("páginas: %s; outra origem: %d", got, outro.n())
	}
}

// linhaServer é a linha Server: de uma saída; "" sem ela.
func linhaServer(out string) string {
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "Server: ") {
			return l
		}
	}
	return ""
}

// SPEC-001-52: show e a ajuda mostram o endereço ou a recusa, sem erro; sem
// servers próprio, nada muda.
func TestServersShowEAjuda(t *testing.T) {
	d, outro, f := registraServers(t)
	for id, want := range map[string][]string{
		"mesma":   {"Server: " + d.URL + "/v2"},
		"caminho": {"Server: " + d.URL + "/v2"},
		"fora":    {"Server: call refused:", outro.URL + "/v2", credOrigin(d.URL), "--server"},
		"nenhum":  {"Server: call refused:", " v2 ", "start with /", "--server"},
		"sem":     nil,
	} {
		nome, ajuda, porSpec := linhaServer(mustRun(t, "show", "loja", id)), linhaServer(mustRun(t, "loja", id, "--help")), linhaServer(mustRun(t, "show", f, id))
		if nome != ajuda || nome != porSpec || (nome == "") != (want == nil) {
			t.Errorf("%s: show %q, ajuda %q, por spec %q", id, nome, ajuda, porSpec)
		}
		contem(t, nome, want...)
	}
	// A linha é a única diferença que servers traz ao show por spec.
	semServers := arq(t, t.TempDir(), "s.yaml", strings.Replace(mustRead(t, f), `      servers: [{url: "v2"}]`+"\n", "", 1))
	com, sem := mustRun(t, "show", f, "nenhum"), mustRun(t, "show", semServers, "nenhum")
	if strings.Replace(com, linhaServer(com)+"\n", "", 1) != sem {
		t.Errorf("show mudou além da linha:\n%s\n%s", com, sem)
	}
}

// SPEC-001-51: toda operação continua tool; só a recusável diz isso na
// descrição.
func TestServersDescricaoDaTool(t *testing.T) {
	_, outro, _ := registraServers(t)
	cs, _ := servir(t, "loja")
	ts := nomesDasTools(t, cs)
	if len(ts) != 6+len(recusaveis) {
		t.Errorf("%d tools", len(ts))
	}
	recusavel := map[string]bool{}
	for _, id := range recusaveis {
		recusavel[id] = true
	}
	for id, tool := range ts {
		if strings.Contains(tool.Description, "call refused:") != recusavel[id] || strings.Contains(tool.Description, "Server") {
			t.Errorf("%s: %q", id, tool.Description)
		}
	}
	contem(t, ts["fora"].Description, outro.URL+"/v2", "--server")
}

// SPEC-001-42: a regra vale para um registro gravado antes da mudança, com
// a origem da spec fora do ar.
func TestServersRegistroAntigo(t *testing.T) {
	isolate(t)
	o := newFakeAPI(t, "")
	o.Close()
	if err := registry.Save(&registry.Entry{Name: "velho", Source: o.spec(), Base: "https://api.example.com/v1", BaseFrom: registry.BaseServers,
		Spec: specComServers("https://api.example.com", "https://outro.example.com")}); err != nil {
		t.Fatal(err)
	}
	contem(t, mustRun(t, "call", "velho", "mesma", "--dry-run"), "GET https://api.example.com/v2/itens")
	if _, err := run(t, "call", "velho", "fora", "--dry-run"); err == nil || !strings.Contains(err.Error(), "call refused") {
		t.Errorf("fora: %v", err)
	}
}

// SPEC-001-41: servers de operação não muda a base, não registra spec sem
// base e não faz api refresh perguntar nem apagar a credencial.
func TestServersNaoMudaORegistro(t *testing.T) {
	isolate(t)
	chaveiro(t)
	const api = "http://127.0.0.1:1"
	f := newFakeAPI(t, specComServers(api, "https://outro.example.com"))
	mustRun(t, "api", "add", "loja", f.spec())
	entrada(t, sentLogin)
	mustRun(t, "api", "login", "loja")
	f.set(specComServers(api, "https://novo.example.com"), 0)
	if out := mustRun(t, "api", "refresh", "loja"); strings.Contains(out, "credential") {
		t.Errorf("refresh: %q", out)
	}
	var e registry.Entry
	if err := json.Unmarshal(regFile(t, "loja"), &e); err != nil || e.Base != api+"/v1" || !strings.Contains(e.Spec, "novo.example.com") {
		t.Errorf("registro: %q %v", e.Base, err)
	}
	if c, _ := keystore.Load("loja"); c == nil || c.Value != sentLogin || c.Origin != credOrigin(api) {
		t.Errorf("credencial: %v", c != nil)
	}
	semBase := arq(t, t.TempDir(), "s.yaml", "openapi: 3.0.3\ninfo: {title: x, version: '1'}\npaths:\n  /x:\n    get:\n      servers: [{url: 'https://api.example.com'}]\n      responses: {'200': {description: ok}}\n")
	if _, err := run(t, "api", "add", "sembase", semBase); err == nil || !strings.Contains(err.Error(), "--server") {
		t.Errorf("sem base: %v", err)
	}
	if regFile(t, "sembase") != nil {
		t.Error("gravou registro sem base")
	}
}

// Registro gravado com o rótulo antigo de //host (#61): o refresh corrige o
// rótulo sem perguntar, sem mudar a base e sem apagar a credencial.
func TestRefreshCorrigeRotuloDeHostSemEsquema(t *testing.T) {
	isolate(t)
	chaveiro(t)
	const base = "http://127.0.0.1:1/v1"
	f := newFakeAPI(t, apiSpec("1", "//127.0.0.1:1/v1", 1))
	mustRun(t, "api", "add", "loja", f.spec())
	contem(t, mustRun(t, "api", "show", "loja"), base+" (servers)")
	e, err := registry.Get("loja")
	if err != nil {
		t.Fatal(err)
	}
	e.BaseFrom = registry.BaseOrigem
	if err := registry.Save(e); err != nil {
		t.Fatal(err)
	}
	entrada(t, sentLogin)
	mustRun(t, "api", "login", "loja")
	contem(t, mustRun(t, "api", "refresh", "loja"), base+"  (unchanged)")
	contem(t, mustRun(t, "api", "show", "loja"), base+" (servers)")
	if c, _ := keystore.Load("loja"); c == nil || c.Value != sentLogin || c.Origin != credOrigin(base) {
		t.Errorf("credencial: %v", c != nil)
	}
}

// Issue #65: servers da raiz que não é http(s) não vira a origem calada. O
// add falha nomeando o item; o refresh de API já registrada falha igual, sem
// mexer no registro nem na credencial.
func TestServersRaizSemHTTP(t *testing.T) {
	isolate(t)
	chaveiro(t)
	f := newFakeAPI(t, apiSpec("1", "localhost:8080/api", 1))
	out, err := run(t, "api", "add", "loja", f.spec())
	if err == nil || !strings.Contains(out+err.Error(), "localhost:8080/api") || !strings.Contains(err.Error(), "--server") {
		t.Fatalf("add: %q %v", out, err)
	}
	if _, err := registry.Get("loja"); err == nil {
		t.Fatal("add com falha gravou")
	}
	f.set(apiSpec("1", "/v1", 1), 0)
	mustRun(t, "api", "add", "loja", f.spec())
	entrada(t, sentLogin)
	mustRun(t, "api", "login", "loja")
	before := regFile(t, "loja")
	f.set(apiSpec("2", "ftp://x.example/api", 1), 0)
	if out, err := run(t, "api", "refresh", "loja", "--yes"); err == nil || !strings.Contains(err.Error(), "ftp://x.example/api") {
		t.Errorf("refresh: %q %v", out, err)
	}
	if string(regFile(t, "loja")) != string(before) {
		t.Error("refresh com falha alterou o registro")
	}
	if c, _ := keystore.Load("loja"); c == nil || c.Value != sentLogin {
		t.Error("refresh com falha apagou a credencial")
	}
}

// SPEC-001-34, 42: servers de caminho e de operação decidem o mesmo antes e
// depois do instantâneo, também com $ref externo e path item por $ref.
func TestServersNoInstantaneo(t *testing.T) {
	isolate(t)
	dir := t.TempDir()
	arq(t, dir, "partes.yaml", `P:
  servers: [{url: /ref}]
  get: {operationId: externo, responses: {"200": {description: ok}}}
S: {type: string}
`)
	f := arq(t, dir, "s.yaml", `openapi: 3.1.0
info: {title: x, version: "1"}
servers: [{url: "https://api.example.com/v1"}]
paths:
  /op:
    servers: [{url: /caminho}]
    get:
      operationId: op
      servers: [{url: "https://{h}.example.com/op", variables: {h: {default: api}}}]
      parameters: [{name: q, in: query, schema: {$ref: "partes.yaml#/S"}}]
      responses: {"200": {description: ok}}
    post: {operationId: caminho, responses: {"200": {description: ok}}}
  /interno: {$ref: "#/components/pathItems/I"}
  /externo: {$ref: "partes.yaml#/P"}
  /aolado:
    $ref: "#/components/pathItems/I"
    servers: [{url: /aolado}]
components:
  pathItems:
    I:
      servers: [{url: /interno}]
      get: {responses: {"200": {description: ok}}}
`)
	urls := map[string]string{
		"op": "/op/op", "caminho": "/caminho/op", "GET /interno": "/interno/interno", "externo": "/ref/externo", "GET /aolado": "/aolado/aolado",
	}
	confere := func(src string) {
		t.Helper()
		for op, want := range urls {
			contem(t, mustRun(t, "call", src, op, "--dry-run"), " https://api.example.com"+want+"\n")
		}
	}
	confere(f)
	mustRun(t, "api", "add", "loja", f)
	if err := os.Remove(filepath.Join(dir, "partes.yaml")); err != nil { // o registro não relê
		t.Fatal(err)
	}
	confere("loja")
}

// SPEC-001-39, 51: as ajudas citam a regra.
func TestServersNaAjuda(t *testing.T) {
	isolate(t)
	contem(t, mustRun(t, "help"), "servers of the operation", "another origin", "--server")
	contem(t, mustRun(t, "mcp", "--help"), "servers of the operation", "another origin", "--server")
}
