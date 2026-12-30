package cmd

import (
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/keystore"
	"github.com/0xHackerSpace/gh-openapi/internal/oauth"
	"github.com/0xHackerSpace/gh-openapi/internal/oauth/oauthtest"
	"github.com/0xHackerSpace/gh-openapi/internal/registry"
)

// specVars (SPEC-011): o item 1 tem a porta e a versão como variáveis; o
// item 2 é outra origem. {{P}} é a porta da API e {{OUTRO}} a outra origem.
const specVars = `openapi: 3.0.3
info: {title: Vars, version: "1"}
servers:
  - url: "http://127.0.0.1:{port}/{v}"
    description: "API"
    variables:
      port: {default: "{{P}}"}
      v: {default: v1, enum: [v1, v2], description: "API version\nsecond line"}
  - url: "{{OUTRO}}/x"
security: [{token: []}]
paths:
  /itens:
    get:
      operationId: lista
      responses:
        "200":
          description: ok
          headers: {Link: {schema: {type: string}}}
          content: {application/json: {schema: {type: array, items: {type: integer}}}}
  /itens/{id}:
    delete:
      operationId: apaga
      parameters: [{name: id, in: path, required: true, schema: {type: string}}]
      responses: {"200": {description: ok}}
  /envio:
    post:
      operationId: envio
      requestBody: {content: {application/octet-stream: {schema: {type: string, format: binary}}}}
      responses: {"200": {description: ok}}
  /op:
    get:
      operationId: op
      servers:
        - url: "http://127.0.0.1:{port}/o/{v}"
          variables:
            port: {default: "{{P}}"}
            v: {default: o1}
      responses: {"200": {description: ok}}
  /campo:
    post:
      operationId: campo
      parameters: [{name: server-var, in: query, schema: {type: string}}]
      requestBody: {content: {application/json: {schema: {type: object, properties: {server-item: {type: string}}}}}}
      responses: {"200": {description: ok}}
components:
  securitySchemes:
    token: {type: http, scheme: bearer}
`

func porta(t *testing.T, u string) string {
	t.Helper()
	p, err := url.Parse(u)
	if err != nil {
		t.Fatal(err)
	}
	return p.Port()
}

func specDeVars(t *testing.T, d, outro *destino) string {
	return strings.NewReplacer("{{P}}", porta(t, d.URL), "{{OUTRO}}", outro.URL).Replace(specVars)
}

// registraVars registra specVars como loja, com args extras no api add; a
// outra origem nunca pode receber nada.
func registraVars(t *testing.T, extra ...string) (d, outro *destino, f string) {
	t.Helper()
	isolate(t)
	chaveiro(t)
	d, outro = novoDestino(t), novoDestino(t)
	f = arq(t, t.TempDir(), "s.yaml", specDeVars(t, d, outro))
	mustRun(t, append([]string{"api", "add", "loja", f}, extra...)...)
	var b strings.Builder
	for _, id := range []string{"lista", "apaga", "envio", "op", "campo"} {
		fmt.Fprintf(&b, "%s = %s\n", id, id)
	}
	if err := os.WriteFile(registry.AliasFile("loja"), []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if outro.n() != 0 {
			t.Errorf("a outra origem recebeu %+v", outro.last())
		}
	})
	return d, outro, f
}

// SPEC-011-06, 09, 11, 12: recusas de sintaxe nas três interfaces, sem
// repetir o valor, sem gravar e sem requisição.
func TestServerVarSintaxe(t *testing.T) {
	d, _, f := registraVars(t)
	before := regFile(t, "loja")
	errBuf := capturaStderr(t)
	bad := [][]string{
		{"--server-var", "s3gr3d0"}, {"--server-var", "=s3gr3d0"}, {"--server-var", "v="},
		{"--server-var", "v=v1", "--server-var", "v=s3gr3d0"},
		{"--server-item", "s3gr3d0"}, {"--server-item", ""}, {"--server-item", "0"}, {"--server-item", "-1"}, {"--server-item", "3"},
		{"--server", "http://127.0.0.1:1", "--server-item", "1"},
		{"--server", "http://127.0.0.1:1", "--server-var", "v=s3gr3d0"},
	}
	for _, b := range bad {
		for _, args := range [][]string{{"api", "add", "nova", f}, {"call", "loja", "lista"}, {"loja", "lista"}, {"loja", "lista", "--dry-run"}} {
			out, err := run(t, append(args, b...)...)
			if err == nil || strings.Contains(err.Error()+out+errBuf.String(), "s3gr3d0") {
				t.Errorf("%v %v: %q %v", args, b, out, err)
			}
		}
	}
	if _, err := registry.Get("nova"); err == nil {
		t.Error("recusa gravou registro")
	}
	if string(regFile(t, "loja")) != string(before) || d.n() != 0 {
		t.Errorf("registro mudou ou %d requisições", d.n())
	}
	_, err := run(t, "call", "loja", "lista", "--server", "http://127.0.0.1:1", "--server-item", "1")
	contem(t, err.Error(), "--server", "not both")
}

// SPEC-011-01, 05, 13, 14, 17: o registro com a escolha.
func TestServerVarRegistro(t *testing.T) {
	d, outro, f := registraVars(t)
	// Sem flags: a base de hoje e nada de escolha no registro nem na saída.
	if out := mustRun(t, "api", "show", "loja"); strings.Contains(out, "Server item") {
		t.Errorf("sem escolha: %s", out)
	}
	p := porta(t, d.URL)
	out := mustRun(t, "api", "add", "loja", f, "--force", "--yes", "--server-var", "v=v2")
	contem(t, out, "http://127.0.0.1:"+p+"/v2", "Server item:       1\n", "v=v2")
	if strings.Contains(out, "(--server-item)") {
		t.Errorf("só --server-var, saída cita --server-item: %s", out)
	}
	contem(t, mustRun(t, "api", "show", "loja"), "http://127.0.0.1:"+p+"/v2", "v=v2 (--server-var)")
	mustRun(t, "loja", "lista")
	mustRun(t, "call", "loja", "lista")
	if got := d.last(); got.URI != "/v2/itens" || d.n() != 2 {
		t.Errorf("sem flags depois da escolha: %+v", got)
	}
	// Variável sem default só registra com valor (05).
	so1 := strings.Replace(specDeVars(t, d, outro), `  - url: "`+outro.URL+`/x"`, "", 1)
	g := arq(t, t.TempDir(), "g.yaml", strings.Replace(so1, `port: {default: "`+p+`"}`, `port: {default: ""}`, 1))
	if _, err := run(t, "api", "add", "semdefault", g); err == nil {
		t.Error("sem valor deveria recusar")
	}
	contem(t, mustRun(t, "api", "add", "semdefault", g, "--server-var", "port="+p), "http://127.0.0.1:"+p+"/v1")
	// --force descarta a escolha (17); troca de origem pede confirmação.
	entrada(t, sentLogin)
	mustRun(t, "api", "login", "loja")
	if _, err := run(t, "api", "add", "loja", f, "--force", "--server-item", "2"); err == nil || !strings.Contains(err.Error(), "confirm with --yes") {
		t.Errorf("troca de origem sem confirmar: %v", err)
	}
	if c, _ := keystore.Load("loja"); c == nil {
		t.Error("a recusa apagou a credencial")
	}
	out = mustRun(t, "api", "add", "loja", f, "--force", "--yes")
	if strings.Contains(out, "Server item") || strings.Contains(string(regFile(t, "loja")), "server_vars") {
		t.Errorf("--force manteve a escolha: %s", out)
	}
	mustRun(t, "api", "add", "loja", f, "--force", "--yes", "--server-item", "2")
	if c, _ := keystore.Load("loja"); c != nil {
		t.Error("a troca de origem manteve a credencial")
	}
	contem(t, mustRun(t, "api", "show", "loja"), outro.URL+"/x", "Server item:  2\n")
}

// SPEC-011-15, 16: api refresh reaplica a escolha; se ela deixou de valer,
// falha sem mudar o registro e indica api add --force.
func TestServerVarRefresh(t *testing.T) {
	d, outro, f := registraVars(t, "--server-var", "v=v2")
	p := porta(t, d.URL)
	contem(t, mustRun(t, "api", "refresh", "loja"), "(unchanged)", "updated")
	if e, _ := registry.Get("loja"); e.Base != "http://127.0.0.1:"+p+"/v2" || e.ServerVars["v"] != "v2" || e.ServerItem != 1 || !e.ServerChosen {
		t.Errorf("refresh perdeu a escolha: %+v", e)
	}
	orig := specDeVars(t, d, outro)
	falha := func(name, spec string) {
		t.Helper()
		os.WriteFile(f, []byte(spec), 0o600)
		before := regFile(t, "loja")
		_, err := run(t, "api", "refresh", "loja", "--yes")
		if err == nil || !strings.Contains(err.Error(), "api add --force") || !strings.Contains(err.Error(), "was not changed") {
			t.Errorf("%s: %v", name, err)
		}
		if string(regFile(t, "loja")) != string(before) {
			t.Errorf("%s: registro mudou", name)
		}
	}
	// enum muda; e, pela decisão 4, não passa ao item 2 que aceitaria v2.
	falha("enum", strings.Replace(orig, "enum: [v1, v2]", "enum: [v1, v3]", 1))
	dois := strings.Replace(orig, `  - url: "`+outro.URL+`/x"`, `  - url: "http://127.0.0.1:`+p+`/b/{v}"`+"\n    variables: {v: {default: v2}}", 1)
	falha("enum, item 2 aceita", strings.Replace(dois, "enum: [v1, v2]", "enum: [v1]", 1))
	semV := strings.Replace(orig, "/{v}\"", "/v1\"", 1)
	semV = strings.Replace(semV, "      v: {default: v1, enum: [v1, v2], description: \"API version\\nsecond line\"}\n", "", 1)
	falha("variável some", semV)
	// Item some.
	os.WriteFile(f, []byte(orig), 0o600)
	mustRun(t, "api", "add", "loja", f, "--force", "--yes", "--server-item", "2")
	falha("item some", strings.Replace(orig, `  - url: "`+outro.URL+`/x"`, "", 1))
	// Troca de origem do item escolhido pede confirmação e apaga a credencial.
	os.WriteFile(f, []byte(orig), 0o600)
	mustRun(t, "api", "refresh", "loja", "--yes")
	entrada(t, sentLogin)
	mustRun(t, "api", "login", "loja")
	terceiro := novoDestino(t)
	os.WriteFile(f, []byte(strings.Replace(orig, outro.URL+"/x", terceiro.URL+"/x", 1)), 0o600)
	if _, err := run(t, "api", "refresh", "loja"); err == nil || !strings.Contains(err.Error(), "origin changes") {
		t.Errorf("sem confirmar: %v", err)
	}
	contem(t, mustRun(t, "api", "refresh", "loja", "--yes"), terceiro.URL+"/x", "log in again")
	if c, _ := keystore.Load("loja"); c != nil {
		t.Error("credencial ficou")
	}
	// Falha que não vem da escolha não indica api add --force.
	os.Remove(f)
	if _, err := run(t, "api", "refresh", "loja", "--yes"); err == nil || strings.Contains(err.Error(), "api add --force") {
		t.Errorf("arquivo ausente: %v", err)
	}
	// Registro sem flags: selecionado de novo (decisão 2).
	os.WriteFile(f, []byte(orig), 0o600)
	mustRun(t, "api", "add", "loja", f, "--force", "--yes")
	os.WriteFile(f, []byte(strings.Replace(orig, "{default: v1, enum", "{default: v2, enum", 1)), 0o600)
	mustRun(t, "api", "refresh", "loja", "--yes")
	if e, _ := registry.Get("loja"); e.Base != "http://127.0.0.1:"+p+"/v2" || e.ServerChosen {
		t.Errorf("sem flags: %+v", e)
	}
}

// SPEC-011-02, 03, 12, 19, 20, 22: numa chamada, a escolha vale só na
// origem da base; fora dela, nada é enviado, com qualquer credencial, e o
// registro e o chaveiro ficam como estavam.
func TestServerVarChamada(t *testing.T) {
	d, outro, _ := registraVars(t)
	p, po := porta(t, d.URL), porta(t, outro.URL)
	for _, modo := range []string{"sem", "login", "env"} {
		want := ""
		switch modo {
		case "login":
			entrada(t, sentLogin)
			mustRun(t, "api", "login", "loja")
			want = "Bearer " + sentLogin
		case "env":
			mustRun(t, "api", "logout", "loja")
			t.Setenv("GH_OPENAPI_TOKEN_LOJA", sentEnv)
			want = "Bearer " + sentEnv
		}
		before := regFile(t, "loja")
		cred, _ := keystore.Load("loja")
		// Mesma origem: chama com a credencial de hoje.
		for _, args := range [][]string{{"loja", "lista"}, {"call", "loja", "lista"}} {
			n := d.n()
			mustRun(t, append(args, "--server-var", "v=v2")...)
			if got := d.last(); d.n() != n+1 || got.URI != "/v2/itens" || got.Header.Get("Authorization") != want {
				t.Errorf("%s %v: %+v", modo, args, got)
			}
			// O registro dá o item 1; --server-item 1 e a porta explícita, também.
			mustRun(t, append(args, "--server-item", "1", "--server-var", "port="+p)...)
			if got := d.last(); got.URI != "/v1/itens" || got.Header.Get("Authorization") != want {
				t.Errorf("%s %v item 1: %+v", modo, args, got)
			}
		}
		// Outra origem: recusa igual, sem nenhuma requisição.
		n := d.n()
		for _, escolha := range [][]string{{"--server-var", "port=" + po}, {"--server-item", "2"}} {
			for _, caso := range []struct {
				id    string
				extra []string
			}{
				{"lista", nil}, {"lista", []string{"--dry-run"}}, {"lista", []string{"--paginate"}},
				{"envio", []string{"--input", "/nao/existe"}}, {"apaga", []string{"--id", "1"}},
			} {
				var msgs []string
				for _, args := range [][]string{{"loja", caso.id}, {"call", "loja", caso.id}} {
					a := append(append(append([]string{}, args...), escolha...), caso.extra...)
					if args[0] == "call" && caso.id == "apaga" {
						a = append(append(append([]string{}, args...), escolha...), "-p", "id=1")
					}
					terminal(t, "y\n") // o DELETE perguntaria
					out, err := run(t, a...)
					if err == nil || out != "" {
						t.Errorf("%s %v: %q %v", modo, a, out, err)
						continue
					}
					msgs = append(msgs, err.Error())
				}
				if len(msgs) == 2 && msgs[0] != msgs[1] {
					t.Errorf("mensagens diferentes: %q x %q", msgs[0], msgs[1])
				}
				all := strings.Join(msgs, "\n")
				contem(t, all, "call refused", "127.0.0.1:"+po, credOrigin(d.URL), "--server", "another name")
				if strings.Contains(all, sentLogin) || strings.Contains(all, sentEnv) {
					t.Errorf("credencial na mensagem: %s", all)
				}
			}
		}
		if d.n() != n || outro.n() != 0 {
			t.Errorf("%s: requisição na recusa (%d, %d)", modo, d.n()-n, outro.n())
		}
		if string(regFile(t, "loja")) != string(before) {
			t.Errorf("%s: o registro mudou", modo)
		}
		if c, _ := keystore.Load("loja"); fmt.Sprint(c) != fmt.Sprint(cred) {
			t.Errorf("%s: o chaveiro mudou", modo)
		}
	}
	// --dry-run mostra a URL final, igual nos dois (22).
	a := mustRun(t, "loja", "lista", "--server-var", "v=v2", "--dry-run")
	b := mustRun(t, "call", "loja", "lista", "--server-var", "v=v2", "--dry-run")
	if a != b || !strings.HasPrefix(a, "GET http://127.0.0.1:"+p+"/v2/itens") {
		t.Errorf("--dry-run: %q x %q", a, b)
	}
}

// SPEC-011-21: uso direto por arquivo e por URL: compara com a base sem as
// flags e nunca envia credencial.
func TestServerVarUsoDireto(t *testing.T) {
	isolate(t)
	chaveiro(t)
	d, outro := novoDestino(t), novoDestino(t)
	s := specDeVars(t, d, outro)
	t.Setenv("GH_OPENAPI_TOKEN_S", sentEnv)
	porURL := newFakeAPI(t, s)
	for _, src := range []string{arq(t, t.TempDir(), "s.yaml", s), porURL.spec()} {
		mustRun(t, "call", src, "lista", "--server-var", "v=v2")
		if got := d.last(); got.URI != "/v2/itens" || got.Header.Get("Authorization") != "" {
			t.Errorf("%s: %+v", src, got)
		}
		n := d.n()
		if _, err := run(t, "call", src, "lista", "--server-item", "2"); err == nil || !strings.Contains(err.Error(), "call refused") || d.n() != n {
			t.Errorf("%s, outra origem: %v", src, err)
		}
	}
	if outro.n() != 0 {
		t.Error("a outra origem recebeu")
	}
	// Sem base: recusa pedindo --server.
	f := arq(t, t.TempDir(), "s.yaml", strings.Replace(s, `port: {default: "`+porta(t, d.URL)+`"}`, `port: {default: ""}`, 1))
	if _, err := run(t, "call", f, "lista", "--server-var", "port="+porta(t, d.URL)); err == nil || !strings.Contains(err.Error(), "--server") {
		t.Errorf("sem base: %v", err)
	}
}

// SPEC-011-18, 23: a tool chama a mesma URL do comando gerado sem flags,
// com item e valores gravados e servers de operação; nenhuma entrada nova.
func TestServerVarMCP(t *testing.T) {
	d, _, _ := registraVars(t, "--server-var", "v=v2")
	cs, _ := servir(t, "loja")
	tools := nomesDasTools(t, cs)
	for name, tool := range tools {
		js := fmt.Sprint(tool.InputSchema)
		if strings.Contains(js, "server_item") || strings.Contains(js, "server_var") || strings.Contains(js, "--server") {
			t.Errorf("%s: entrada nova: %s", name, js)
		}
	}
	// O parâmetro da API chamado server-var segue como entrada da tool.
	if js := fmt.Sprint(tools["campo"].InputSchema); !strings.Contains(js, "server-var") {
		t.Errorf("campo: %s", js)
	}
	for id, uri := range map[string]string{"lista": "/v2/itens", "op": "/o/v2/op"} {
		mustRun(t, "loja", id)
		if got := d.last(); got.URI != uri {
			t.Errorf("gerado %s: %s", id, got.URI)
		}
		if text, isErr := chamarTool(t, cs, id, nil); isErr || d.last().URI != uri {
			t.Errorf("tool %s: %s %s", id, text, d.last().URI)
		}
	}
}

// SPEC-011-26: parâmetro e campo chamados server-var e server-item seguem
// por -p e -f.
func TestServerVarFlagsFixas(t *testing.T) {
	d, _, _ := registraVars(t)
	mustRun(t, "loja", "campo", "-p", "server-var=a", "-f", "server-item=b")
	if got := d.last(); got.URI != "/v1/campo?server-var=a" || !strings.Contains(got.Body, `"server-item":"b"`) {
		t.Errorf("%+v", got)
	}
	contem(t, mustRun(t, "loja", "campo", "--help"), "-p server-var=VALUE", "same as the fixed flag --server-var", "--server-var name=value", "--server-item N")
}

// SPEC-011-24, 25, 28: show e a ajuda listam os itens, numerados, e as
// variáveis, marcando o item e os valores em vigor; item que não serve sai
// com o motivo e sem erro.
func TestServerVarShow(t *testing.T) {
	d, outro, f := registraVars(t)
	p := porta(t, d.URL)
	for _, args := range [][]string{{"show", "loja", "lista"}, {"loja", "lista", "--help"}} {
		out := mustRun(t, args...)
		contem(t, out, "Servers (choose with --server-item N", "* 1. http://127.0.0.1:"+p+"/v1", "2. "+outro.URL+"/x",
			`--server-var v: default "v1"; values: v1, v2; in use: v1; API version`)
		if strings.Contains(out, "second line") {
			t.Errorf("descrição inteira: %s", out)
		}
	}
	// Lista própria da operação: o item em vigor é marcado, mesmo com
	// server_item gravado no registro.
	for _, args := range [][]string{{"show", "loja", "op"}, {"loja", "op", "--help"}} {
		contem(t, mustRun(t, args...), "* 1. http://127.0.0.1:"+p+"/o/o1")
	}
	// Com item gravado: a marca é dele.
	mustRun(t, "api", "add", "loja", f, "--force", "--yes", "--server-item", "2")
	contem(t, mustRun(t, "show", "loja", "lista"), "* 2. "+outro.URL+"/x")
	// Sem item igual à base: nada marcado.
	mustRun(t, "api", "add", "loja", f, "--force", "--yes", "--server", "http://127.0.0.1:"+p+"/z")
	contem(t, mustRun(t, "show", "loja", "lista"), "no item marked")
	// Item que não serve.
	ruim := strings.Replace(specDeVars(t, d, outro), `  - url: "`+outro.URL+`/x"`, "  - url: \"ftp://h.example/x\"\n  - url: \"https://{sem}.example\"\n    variables: {sem: {default: \"\"}}", 1)
	g := arq(t, t.TempDir(), "r.yaml", ruim)
	out := mustRun(t, "show", g, "lista")
	contem(t, out, "2. ftp://h.example/x (cannot be used: only http and https", "3. https://{sem}.example (cannot be used:")
	// Um item sem variável: saída como antes, sem o bloco.
	um := strings.Replace(specDeVars(t, d, outro), `  - url: "`+outro.URL+`/x"`, "", 1)
	um = strings.Replace(um, "http://127.0.0.1:{port}/{v}", "http://127.0.0.1:"+p+"/v1", 1)
	um = um[:strings.Index(um, "    description: \"API\"")] + um[strings.Index(um, "security:"):]
	if out := mustRun(t, "show", arq(t, t.TempDir(), "u.yaml", um), "lista"); strings.Contains(out, "Servers") {
		t.Errorf("um item: %s", out)
	}
	// Swagger 2.0: [http, https], o https marcado.
	sw := arq(t, t.TempDir(), "w.yaml", "swagger: \"2.0\"\ninfo: {title: x, version: \"1\"}\nhost: h.example\nschemes: [http, https]\npaths:\n  /a:\n    get:\n      operationId: a\n      responses: {\"200\": {description: ok}}\n")
	contem(t, mustRun(t, "show", sw, "a"), "  1. http://h.example", "* 2. https://h.example")
	// Por arquivo, a base é o https: o item 1 (http) é outra origem.
	contem(t, mustRun(t, "call", sw, "a", "--server-item", "2", "--dry-run"), "GET https://h.example/a")
	// schemes da operação não muda a lista nem a escolha (SPEC-007-10).
	sw2 := arq(t, t.TempDir(), "w2.yaml", "swagger: \"2.0\"\ninfo: {title: x, version: \"1\"}\nhost: h.example\nschemes: [http, https]\npaths:\n  /a:\n    get:\n      operationId: a\n      schemes: [http]\n      responses: {\"200\": {description: ok}}\n")
	contem(t, mustRun(t, "call", sw2, "a", "--server-item", "2", "--dry-run"), "GET https://h.example/a")
	contem(t, mustRun(t, "show", sw2, "a"), "  1. http://h.example", "* 2. https://h.example")
	if _, err := run(t, "call", sw, "a", "--server-item", "1", "--dry-run"); err == nil || !strings.Contains(err.Error(), "http://h.example") {
		t.Errorf("2.0 item 1: %v", err)
	}
}

// SPEC-011-12: a recusa vem antes de renovar o OAuth2.
func TestServerVarRecusaSemRenovar(t *testing.T) {
	w := novoWeb(t, "web", oauthFix)
	// Um item na raiz em outra origem: --server-item 1 leva a ele.
	b := strings.Replace(mustRead(t, w.spec), "paths:\n", "servers: [{url: \"https://outro.example.com\"}]\npaths:\n", 1)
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
	n := w.p.Count("/token")
	for _, args := range [][]string{{"call", w.api, "listItens"}, {"call", w.api, "listItens", "--dry-run"}, {w.api, "itens", "get"}, {w.api, "itens", "get", "--dry-run"}} {
		for _, escolha := range [][]string{{"--server-item", "1"}, {"--server-item", "9"}, {"--server-var", "nada=1"}} {
			if _, err := run(t, append(args, escolha...)...); err == nil {
				t.Errorf("%v %v: sem erro", args, escolha)
			}
		}
	}
	for _, args := range [][]string{{"call", w.api, "listItens"}, {w.api, "itens", "get"}} {
		if _, err := run(t, append(args, "--server-item", "1")...); err == nil || !strings.Contains(err.Error(), "https://outro.example.com") {
			t.Errorf("%v, outra origem: %v", args, err)
		}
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

// SPEC-016 com SPEC-011 (seguranca, PR #112): requisito com dois esquemas
// juntos; --server-var e --server-item na mesma origem levam as duas
// credenciais; fora dela (--server-var, --server-item) nada sai; --server
// de outra origem sai sem nenhuma das duas.
func TestServerVarAnd(t *testing.T) {
	isolate(t)
	chaveiro(t)
	t.Setenv("GH_OPENAPI_TOKEN_LOJA", "")
	t.Setenv("GH_OPENAPI_TOKEN__LOJA__TOKEN", "")
	t.Setenv("GH_OPENAPI_TOKEN__LOJA__CHAVE", "")
	d, outro, terceiro := novoDestino(t), novoDestino(t), novoDestino(t)
	s := strings.Replace(specDeVars(t, d, outro), "security: [{token: []}]", "security: [{token: [], chave: []}]", 1)
	s = strings.Replace(s, "    token: {type: http, scheme: bearer}\n", "    token: {type: http, scheme: bearer}\n    chave: {type: apiKey, in: header, name: X-Chave}\n", 1)
	mustRun(t, "api", "add", "loja", arq(t, t.TempDir(), "s.yaml", s))
	entrada(t, sentLogin)
	mustRun(t, "api", "login", "loja", "--scheme", "token")
	entrada(t, sentEnv)
	mustRun(t, "api", "login", "loja", "--scheme", "chave")
	p, po := porta(t, d.URL), porta(t, outro.URL)
	for _, args := range [][]string{{"--server-var", "v=v2"}, {"--server-item", "1", "--server-var", "port=" + p}} {
		mustRun(t, append([]string{"call", "loja", "lista"}, args...)...)
		if got := d.last(); got.Header.Get("Authorization") != "Bearer "+sentLogin || got.Header.Get("X-Chave") != sentEnv {
			t.Errorf("%v: sem as duas credenciais", args)
		}
	}
	for _, args := range [][]string{{"--server-var", "port=" + po}, {"--server-item", "2"}} {
		if out, err := run(t, append([]string{"call", "loja", "lista"}, args...)...); err == nil || strings.Contains(out+err.Error(), sentLogin) || strings.Contains(out+err.Error(), sentEnv) {
			t.Errorf("%v: %q %v", args, out, err)
		}
	}
	if outro.n() != 0 {
		t.Error("a outra origem recebeu a chamada")
	}
	errw := capturaStderr(t)
	out, err := run(t, "call", "loja", "lista", "--server", terceiro.URL)
	got := terceiro.last()
	if terceiro.n() != 1 || got.Header.Get("Authorization") != "" || got.Header.Get("X-Chave") != "" {
		t.Errorf("--server de outra origem: %d %v %v", terceiro.n(), err, got.Header)
	}
	semSentinela(t, "--server", out, errw.String())
	for _, v := range []string{sentLogin, sentEnv} {
		if strings.Contains(out+errw.String(), v) {
			t.Error("valor de credencial na saída")
		}
	}
}
