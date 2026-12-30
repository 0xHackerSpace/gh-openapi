package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/0xHackerSpace/gh-openapi/internal/files"
	"github.com/0xHackerSpace/gh-openapi/internal/invoke"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	upFixture   = "../testdata/upload.yaml"
	up30Fixture = "../testdata/upload-30.yaml"
	conteudo    = "SENTINELA-ARQ-6c1f"
	sentUp      = "SENTINELA-CRED-up6"
)

// pedido é uma requisição de upload vista pelo servidor de teste.
type pedido struct {
	Method, URI string
	Header      http.Header
	Parts       []string // "nome|arquivo|tipo|conteúdo"
	Body        string   // corpo que não é multipart
}

// upAlvo grava as requisições de upload; redir != "" responde 307.
type upAlvo struct {
	*httptest.Server
	mu    sync.Mutex
	reqs  []pedido
	redir string
}

func novoUpAlvo(t *testing.T) *upAlvo {
	t.Helper()
	a := &upAlvo{}
	a.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := pedido{Method: r.Method, URI: r.URL.RequestURI(), Header: r.Header.Clone()}
		mt, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if mt == "multipart/form-data" {
			mr := multipart.NewReader(r.Body, params["boundary"])
			for {
				part, err := mr.NextPart()
				if err != nil {
					break
				}
				b, _ := io.ReadAll(part)
				p.Parts = append(p.Parts, fmt.Sprintf("%s|%s|%s|%s", part.FormName(), part.FileName(), part.Header.Get("Content-Type"), b))
			}
		} else {
			b, _ := io.ReadAll(r.Body)
			p.Body = string(b)
		}
		a.mu.Lock()
		a.reqs = append(a.reqs, p)
		redir := a.redir
		a.mu.Unlock()
		if redir != "" {
			http.Redirect(w, r, redir, http.StatusTemporaryRedirect)
			return
		}
		w.Write([]byte(`{"image":"abcd"}`))
	}))
	t.Cleanup(a.Close)
	return a
}

func (a *upAlvo) n() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.reqs)
}

func (a *upAlvo) last() pedido {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.reqs) == 0 {
		return pedido{}
	}
	return a.reqs[len(a.reqs)-1]
}

// registraUp registra a fixture de upload como api, com as chamadas indo
// para um alvo que grava as requisições.
func registraUp(t *testing.T, api, fixture string) *upAlvo {
	t.Helper()
	isolate(t)
	a := novoUpAlvo(t)
	o := novaOrigem(t, fixture)
	mustRun(t, "api", "add", api, o.URL+"/openapi.yaml", "--server", a.URL)
	return a
}

// arq cria um arquivo com o conteúdo na pasta e devolve o caminho.
func arq(t *testing.T, dir, name, data string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// servirUp sobe ServeMCP com as pastas dadas (nil: sem upload).
func servirUp(t *testing.T, api string, dirs *files.Dirs) (*mcp.ClientSession, *bytes.Buffer) {
	t.Helper()
	var errw bytes.Buffer
	st, ct := mcp.NewInMemoryTransports()
	done := make(chan error, 1)
	go func() { done <- ServeMCP(context.Background(), api, st, &errw, dirs) }()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "teste", Version: "1"}, nil).Connect(context.Background(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cs.Close()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("ServeMCP não terminou")
		}
	})
	return cs, &errw
}

func semConteudo(t *testing.T, what string, ss ...string) {
	t.Helper()
	for _, s := range ss {
		if strings.Contains(s, conteudo) || strings.Contains(s, sentUp) {
			t.Errorf("%s: conteúdo do arquivo ou credencial na saída: %q", what, s)
		}
	}
}

// T07: comando gerado (SPEC-006-03, 05, 06, 07, 09, 22, 30, 31, 32, 35).
func TestUploadGerado(t *testing.T) {
	a := registraUp(t, "up", upFixture)
	dir := t.TempDir()
	foto := arq(t, dir, "foto.png", conteudo+"-foto")
	doc := arq(t, dir, "b.txt", "B")
	errOut := capturaStderr(t)

	// Lista na ordem informada; texto, enum e booleano como flags.
	out := mustRun(t, "up", "ai", "create", "--kind", "fast", "--tagged", "--count", "2", "--images", doc, "--images", foto)
	if got := strings.Join(a.last().Parts, "\n"); got != "count|||2\nkind|||fast\ntagged|||true\nimages|b.txt|text/plain; charset=utf-8|B\nimages|foto.png|image/png|"+conteudo+"-foto" {
		t.Errorf("lista: %s", got)
	}
	semConteudo(t, "saída", out, errOut.String())
	n := a.n()
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"ai", "create", "--kind", "fast", "--cover", foto, "--cover", foto}, "--cover takes a single file"},
		{[]string{"ai", "create", "--kind", "zzz", "--images", foto}, "kind"},                  // 17
		{[]string{"recipes", "image", "update", "--slug", "x", "--extension", "png"}, "image"}, // 18: obrigatório
		{[]string{"recipes", "image", "update", "--slug", "x", "--extension", "png", "--image", filepath.Join(dir, "nada")}, "does not exist"},
		{[]string{"recipes", "image", "update", "--slug", "x", "--extension", "png", "--image", dir}, "(directory)"},
		{[]string{"ai", "create", "--kind", "fast", "--images", "-", "--images", "-"}, "once per call"}, // 09
		{[]string{"ai", "create", "--kind", "fast", "--images", foto, "--openapi-max-upload", "0"}, "from 1 to 1024"},
		{[]string{"recipes", "image", "update", "--slug", "x", "--extension", "png", "--image", foto, "--max-upload", "1025"}, "from 1 to 1024"},
		{[]string{"splash", "create", "--input", doc}, "does not indicate a type that fits"},              // 35
		{[]string{"splash", "create", "--input", foto, "-H", "Content-Type: text/plain"}, "does not fit"}, // 35
		{[]string{"raw", "create", "--input", foto, "-f", "a=1"}, "use only --input"},                     // 07
		{[]string{"ai", "create", "--kind", "fast", "-f", "kind=@x"}, "not a file field"},                 // 08
		{[]string{"ai", "create", "--kind", "fast", "-f", "cover=x"}, "use -f cover=@PATH"},               // 08
		{[]string{"recipes", "image", "update", "--slug", "x", "--extension", "png", "--image", foto, "-H", "Content-Type: image/png"}, "boundary"},
	} {
		for _, dry := range []bool{false, true} {
			args := append([]string{"up"}, c.args...)
			if dry {
				args = append(args, "--dry-run")
			}
			entrada(t, "entrada")
			out, err := run(t, args...)
			if err == nil || !strings.Contains(err.Error(), c.want) || a.n() != n {
				t.Errorf("%v: %q %v (%d)", args, out, err, a.n()-n)
			}
			if err != nil {
				semConteudo(t, "erro", err.Error())
			}
		}
	}
	// Teto: --max-upload 1 com 2 MiB; o nome alternativo quando um campo já
	// tem a flag (fixture: campo max-upload), igual em duas montagens.
	big := arq(t, dir, "big.bin", strings.Repeat("x", 2<<20))
	for _, args := range [][]string{
		{"up", "recipes", "image", "update", "--slug", "x", "--extension", "png", "--image", big, "--max-upload", "1"},
		{"up", "ai", "create", "--kind", "fast", "--images", big, "--openapi-max-upload", "1", "--max-upload", "texto"},
	} {
		for _, dry := range []bool{false, true} {
			if dry {
				args = append(args, "--dry-run")
			}
			if _, err := run(t, args...); err == nil || !strings.Contains(err.Error(), "the per-call limit is 1 MiB (--") || a.n() != n {
				t.Errorf("%v: %v", args, err)
			}
		}
	}
	help := mustRun(t, "up", "ai", "create", "--help")
	contem(t, help, "--images PATH", "repeatable", "--openapi-max-upload N", "default 100", "after 30 s without progress", "10 min", "never follows a redirect", "-f field=@PATH")
	if mustRun(t, "up", "ai", "create", "--help") != help {
		t.Error("ajuda muda entre montagens")
	}
	contem(t, mustRun(t, "up", "recipes", "image", "update", "--help"), "--max-upload N", "--image PATH")
	contem(t, mustRun(t, "up", "splash", "create", "--help"), "whole file, use --input PATH", "-H \"Content-Type: <type>\"")

	// Entrada padrão e corpo inteiro.
	entrada(t, conteudo+"-stdin")
	mustRun(t, "up", "recipes", "image", "update", "--slug", "x", "--extension", "png", "--image", "-")
	if got := a.last().Parts; len(got) != 2 || got[1] != "image|stdin|application/octet-stream|"+conteudo+"-stdin" {
		t.Errorf("stdin: %v", got)
	}
	mustRun(t, "up", "raw", "create", "--input", foto)
	if l := a.last(); l.Header.Get("Content-Type") != "application/octet-stream" || l.Body != conteudo+"-foto" {
		t.Errorf("octet-stream: %+v", l)
	}
	mustRun(t, "up", "splash", "create", "--input", foto)
	if l := a.last(); l.Header.Get("Content-Type") != "image/png" || l.Body != conteudo+"-foto" {
		t.Errorf("image/*: %+v", l)
	}
	mustRun(t, "up", "splash", "create", "--input", doc, "-H", "Content-Type: image/webp")
	if l := a.last(); l.Header.Get("Content-Type") != "image/webp" || l.Body != "B" {
		t.Errorf("image/* com -H: %+v", l)
	}

	// --dry-run: partes sem conteúdo, nada enviado (30).
	n = a.n()
	out = mustRun(t, "up", "recipes", "image", "update", "--slug", "x", "--extension", "png", "--image", foto, "--dry-run")
	contem(t, out, "Body: multipart/form-data", `field extension: text "png"`,
		"field image: file "+foto+", sent as foto.png, "+fmt.Sprint(len(conteudo)+5)+" bytes, image/png")
	out2 := mustRun(t, "up", "raw", "create", "--input", foto, "--dry-run")
	contem(t, out2, "Body: application/octet-stream", "file "+foto+", sent as foto.png")
	semConteudo(t, "--dry-run", out, out2)
	if a.n() != n {
		t.Error("--dry-run enviou")
	}
}

// T07 (NetBox) e T08: call, -f @ e @@, JSON puro, show (SPEC-006-03, 07, 08, 32).
func TestUploadCallEShow(t *testing.T) {
	a := registraUp(t, "nb", up30Fixture)
	dir := t.TempDir()
	foto := arq(t, dir, "frente.png", "F")
	mustRun(t, "nb", "device-types", "create", "--model", "m", "--u-height", "1")
	if l := a.last(); l.Header.Get("Content-Type") != "application/json" || l.Body != `{"model":"m","u_height":1}` {
		t.Errorf("NetBox sem arquivo: %+v", l)
	}
	mustRun(t, "nb", "device-types", "create", "--model", "m", "--u-height", "1", "--front-image", foto)
	if got := strings.Join(a.last().Parts, ","); got != "model|||m,u_height|||1,front_image|frente.png|image/png|F" {
		t.Errorf("NetBox com arquivo: %s", got)
	}

	b := registraUp(t, "up", upFixture)
	mustRun(t, "call", "up", "updateRecipeImage", "-p", "slug=x", "-f", "image=@"+foto, "-f", "extension=@@png")
	if got := strings.Join(b.last().Parts, ","); got != "extension|||@png,image|frente.png|image/png|F" {
		t.Errorf("call @ e @@: %s", got)
	}
	n := b.n()
	for _, args := range [][]string{
		{"call", "up", "updateRecipeImage", "-p", "slug=x", "-f", "image=@" + foto, "-f", "extension=@png"},
		{"call", "up", "updateRecipeImage", "-p", "slug=x", "-f", "image=" + foto, "-f", "extension=png"},
		{"call", "up", "updateRecipeImage", "-p", "slug=x", "-f", "image=@@x", "-f", "extension=png"},
		{"call", "up", "createTextJSON", "-f", "name=a", "--max-upload", "5"},
	} {
		if _, err := run(t, args...); err == nil || b.n() != n {
			t.Errorf("%v: %v", args, err)
		}
	}
	// --max-upload sem arquivo: a mesma recusa no call e no gerado.
	for _, args := range [][]string{
		{"call", "up", "createTextJSON", "-f", "name=a", "--max-upload", "5"},
		{"call", "up", "createWithAI", "-f", "kind=fast", "--max-upload", "5"},
		{"up", "ai", "create", "--kind", "fast", "--openapi-max-upload", "5"},
	} {
		if _, err := run(t, args...); err == nil || !strings.Contains(err.Error(), "only works with a file") || b.n() != n {
			t.Errorf("%v: %v", args, err)
		}
	}
	// JSON puro: -f x=@y segue texto, como hoje.
	mustRun(t, "call", "up", "createTextJSON", "-f", "name=@y")
	if l := b.last(); l.Body != `{"name":"@y"}` || l.Header.Get("Content-Type") != "text/json" {
		t.Errorf("JSON puro: %+v", l)
	}
	mustRun(t, "up", "textjson", "create", "--name", "b") // 33: flag de campo em text/json
	if l := b.last(); l.Body != `{"name":"b"}` || l.Header.Get("Content-Type") != "text/json" {
		t.Errorf("text/json pela flag: %+v", l)
	}
	mustRun(t, "call", "up", "uploadRaw", "--input", foto)
	if l := b.last(); l.Body != "F" || l.Header.Get("Content-Type") != "application/octet-stream" {
		t.Errorf("call --input: %+v", l)
	}
	for _, s := range []string{"up", upFixture} {
		out := mustRun(t, "show", s, "createWithAI")
		contem(t, out, "sent as: multipart/form-data; files: cover (path), documents (several paths), images (several paths), thumb (path)")
	}
	contem(t, mustRun(t, "show", upFixture, "uploadSplash"), "sent as: whole file (image/*), via --input PATH")
	contem(t, mustRun(t, "show", up30Fixture, "createDeviceType"), "sent as: JSON (application/json); with a file given, multipart/form-data; files: front_image (path), rear_image (path)")
	contem(t, mustRun(t, "show", upFixture, "getToken"), "sent as: form-urlencoded (application/x-www-form-urlencoded)") // SPEC-017-03
	contem(t, mustRun(t), "--max-upload N", "-f field=@PATH", "--upload-dir")
}

// toolArgs são os argumentos da tool com o corpo dado.
func toolCorpo(slug string, body map[string]any) map[string]any {
	a := map[string]any{"body": body}
	if slug != "" {
		a["slug"] = slug
	}
	return a
}

// T09: tool (SPEC-006-03, 04, 10, 12, 13, 16, 22, 25, 32, 37).
func TestUploadTool(t *testing.T) {
	a := registraUp(t, "up", upFixture)
	base := t.TempDir()
	dir := filepath.Join(base, "pasta")
	arq(t, dir, "foto.png", conteudo)
	fora := arq(t, base, "fora.txt", "FORA")
	os.Symlink(fora, filepath.Join(dir, "link"))

	// Sem pasta: upload recusado sem requisição; JSON segue atendido.
	cs, errw := servirUp(t, "up", nil)
	if !strings.Contains(errw.String(), "upload through the tool is off: no --upload-dir") {
		t.Errorf("aviso: %q", errw.String())
	}
	ts := nomesDasTools(t, cs)
	if d := ts["recipes_image_update"].Description; !strings.Contains(d, "image takes the path of one file") || !strings.Contains(d, "disabled") {
		t.Errorf("descrição sem pasta: %q", d)
	}
	text, isErr := chamarTool(t, cs, "recipes_image_update", toolCorpo("x", map[string]any{"image": "foto.png", "extension": "png"}))
	if !isErr || !strings.Contains(text, "--upload-dir") || a.n() != 0 {
		t.Errorf("sem pasta: %q", text)
	}
	// A falta de pasta vem antes de qualquer outra validação.
	for _, args := range []map[string]any{
		{"slug": "x", "nada": 1, "body": map[string]any{"image": "foto.png"}},
		{"slug": "x", "body": map[string]any{"image": 5, "extension": 7}},
	} {
		if text, isErr := chamarTool(t, cs, "recipes_image_update", args); !isErr || !strings.Contains(text, "--upload-dir") || a.n() != 0 {
			t.Errorf("sem pasta, antes do resto: %q", text)
		}
	}
	if text, isErr := chamarTool(t, cs, "textjson_create", map[string]any{"body": map[string]any{"name": "a"}}); isErr || a.n() != 1 {
		t.Errorf("JSON depois: %q", text)
	}

	d, err := files.NewDirs([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	cs, errw = servirUp(t, "up", d)
	contem(t, errw.String(), "upload through the tool: files only from "+dir, "limit of 20 MiB per call")
	ts = nomesDasTools(t, cs)
	desc := ts["ai_create"].Description
	contem(t, desc, "images takes a list of paths", "cover takes the path of one file", dir, "20 MiB", "never follows redirects")
	body := props(t, ts["ai_create"])["body"].(map[string]any)["properties"].(map[string]any)
	if fmt.Sprint(body["images"].(map[string]any)["type"]) != "array" || fmt.Sprint(body["cover"].(map[string]any)["type"]) != "[string null]" ||
		fmt.Sprint(body["documents"].(map[string]any)["type"]) != "[array null]" || body["kind"].(map[string]any)["enum"] == nil {
		t.Errorf("schema: %v", body)
	}
	if fmt.Sprint(props(t, ts["raw_create"])["body"].(map[string]any)["type"]) != "string" {
		t.Errorf("corpo inteiro: %v", props(t, ts["raw_create"]))
	}
	for name, tool := range ts {
		for k := range props(t, tool) {
			if strings.Contains(strings.ToLower(k), "upload") || strings.Contains(strings.ToLower(k), "dir") {
				t.Errorf("%s: entrada %s", name, k)
			}
		}
	}
	if !strings.Contains(sessaoInstr(t, cs), "inside "+dir) {
		t.Error("Instructions sem a pasta")
	}

	n := a.n()
	text, isErr = chamarTool(t, cs, "recipes_image_update", toolCorpo("x", map[string]any{"image": "foto.png", "extension": "png"}))
	if isErr || a.n() != n+1 || strings.Join(a.last().Parts, ",") != "extension|||png,image|foto.png|image/png|"+conteudo {
		t.Errorf("dentro: %q %v", text, a.last().Parts)
	}
	semConteudo(t, "resultado", text)
	n = a.n()
	var first string
	for _, p := range []string{fora, "../fora.txt", "link", filepath.Join(base, "nada.txt"), "../nada.txt"} {
		text, isErr := chamarTool(t, cs, "recipes_image_update", toolCorpo("x", map[string]any{"image": p, "extension": "png"}))
		if first == "" {
			first = text
		}
		if !isErr || text != first || !strings.Contains(text, "outside the authorized directory") || a.n() != n || strings.Contains(text, "FORA") {
			t.Errorf("%s: %q", p, text)
		}
	}
	for _, c := range []struct {
		args map[string]any
		want string
	}{
		{map[string]any{"slug": "x", "upload_dir": "/", "body": map[string]any{"image": "foto.png", "extension": "png"}}, "unknown parameter: upload_dir"},
		{toolCorpo("x", map[string]any{"image": 5, "extension": "png"}), "body/image: provide the file path"},
		{toolCorpo("x", map[string]any{"image": map[string]any{"a": 1}, "extension": "png"}), "body/image: provide the file path"},
		{toolCorpo("x", map[string]any{"image": []string{"foto.png"}, "extension": "png"}), "body/image: provide the file path"},
	} {
		text, isErr := chamarTool(t, cs, "recipes_image_update", c.args)
		if !isErr || !strings.Contains(text, c.want) || a.n() != n {
			t.Errorf("%v: %q", c.args, text)
		}
	}
	old := invoke.ToolMaxUpload
	invoke.ToolMaxUpload = 5
	text, isErr = chamarTool(t, cs, "recipes_image_update", toolCorpo("x", map[string]any{"image": "foto.png", "extension": "png"}))
	invoke.ToolMaxUpload = old
	if !isErr || !strings.Contains(text, "the per-call limit is 5 bytes (fixed)") || a.n() != n {
		t.Errorf("teto: %q", text)
	}
	if text, isErr := chamarTool(t, cs, "raw_create", map[string]any{"body": "foto.png"}); isErr || a.last().Body != conteudo {
		t.Errorf("corpo inteiro: %q", text)
	}
	if text, isErr := chamarTool(t, cs, "raw_create", map[string]any{"body": 1}); !isErr || !strings.Contains(text, "body: provide the file path") {
		t.Errorf("corpo inteiro número: %q", text)
	}

	// NetBox pela tool: sem caminho JSON, com caminho multipart.
	b := registraUp(t, "nb", up30Fixture)
	nbDir := t.TempDir()
	arq(t, nbDir, "f.png", "F")
	nd, _ := files.NewDirs([]string{nbDir})
	defer nd.Close()
	ncs, _ := servirUp(t, "nb", nd)
	chamarTool(t, ncs, "device_types_create", map[string]any{"body": map[string]any{"model": "m", "u_height": 1}})
	if l := b.last(); l.Body != `{"model":"m","u_height":1}` || l.Header.Get("Content-Type") != "application/json" {
		t.Errorf("NetBox tool JSON: %+v", l)
	}
	chamarTool(t, ncs, "device_types_create", map[string]any{"body": map[string]any{"model": "m", "u_height": 1, "front_image": "f.png"}})
	if got := strings.Join(b.last().Parts, ","); got != "model|||m,u_height|||1,front_image|f.png|image/png|F" {
		t.Errorf("NetBox tool multipart: %s", got)
	}
}

func sessaoInstr(t *testing.T, cs *mcp.ClientSession) string {
	t.Helper()
	return cs.InitializeResult().Instructions
}

// T09: --upload-dir recusado ao iniciar e na ajuda (SPEC-006-16).
func TestMCPUploadDir(t *testing.T) {
	registraUp(t, "up", upFixture)
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, d := range []string{"/", home, "/proc", ""} {
		if _, err := run(t, "mcp", "up", "--upload-dir", d); err == nil || !strings.Contains(err.Error(), "refused") {
			t.Errorf("%s: %v", d, err)
		}
	}
	contem(t, mustRun(t, "mcp", "--help"), "--upload-dir", "20 MiB", "Hard link")
}

// T09: cancelar a chamada durante envio lento fecha a conexão (SPEC-006-25).
func TestUploadToolCancela(t *testing.T) {
	isolate(t)
	fechou, chegou := make(chan time.Time, 4), make(chan struct{}, 4)
	lento := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/textjson" {
			w.Write([]byte(`{}`))
			return
		}
		chegou <- struct{}{}
		// Lê em ritmo que não acaba antes do cancelamento, mas esvazia os
		// buffers do loopback logo depois dele.
		buf := make([]byte, 256<<10)
		for {
			if _, err := r.Body.Read(buf); err == io.EOF {
				return // corpo inteiro: o cancelamento não interrompeu
			} else if err != nil {
				fechou <- time.Now() // corpo incompleto: a conexão fechou
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
	}))
	defer lento.Close()
	o := novaOrigem(t, upFixture)
	mustRun(t, "api", "add", "up", o.URL+"/openapi.yaml", "--server", lento.URL)
	dir := t.TempDir()
	arq(t, dir, "grande.bin", strings.Repeat("g", 64<<20)) // maior que os buffers do loopback
	old := invoke.ToolMaxUpload
	invoke.ToolMaxUpload = 128 << 20
	t.Cleanup(func() { invoke.ToolMaxUpload = old })
	d, _ := files.NewDirs([]string{dir})
	defer d.Close()
	cs, _ := servirUp(t, "up", d)
	ctx, cancel := context.WithCancel(context.Background())
	errc := make(chan error, 1)
	go func() {
		_, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "raw_create", Arguments: map[string]any{"body": "grande.bin"}})
		errc <- err
	}()
	select {
	case <-chegou:
	case <-time.After(10 * time.Second):
		t.Fatal("o upload não chegou ao servidor")
	}
	time.Sleep(100 * time.Millisecond)
	cancel()
	at := time.Now()
	if err := <-errc; err == nil {
		t.Error("chamada cancelada voltou sem erro")
	}
	select {
	case got := <-fechou:
		if got.Sub(at) > time.Second {
			t.Errorf("conexão fechou %v depois", got.Sub(at))
		}
	case <-time.After(2 * time.Second):
		t.Error("o servidor não viu a conexão fechar")
	}
	if text, isErr := chamarTool(t, cs, "textjson_create", map[string]any{"body": map[string]any{"name": "a"}}); isErr {
		t.Errorf("chamada seguinte: %q", text)
	}
}

// norm tira da requisição o que muda entre envios equivalentes: o
// separador do multipart e os headers que o cliente HTTP põe.
func norm(p pedido) string {
	h := p.Header.Clone()
	ct := h.Get("Content-Type")
	if strings.HasPrefix(ct, "multipart/form-data;") {
		ct = "multipart/form-data"
	}
	h.Set("Content-Type", ct)
	for _, k := range []string{"Accept-Encoding", "User-Agent", "Content-Length"} {
		h.Del(k)
	}
	keys := make([]string, 0, len(h))
	for k := range h {
		keys = append(keys, k+"="+strings.Join(h[k], ","))
	}
	sort.Strings(keys)
	return fmt.Sprintf("%s %s\n%s\n%s\n%s", p.Method, p.URI, strings.Join(keys, "\n"), strings.Join(p.Parts, "\n"), p.Body)
}

// T10: comando gerado, call e tool mandam a mesma requisição; credencial
// só na origem; redirect recusado pelas três; nada do arquivo nem da
// credencial na saída (SPEC-006-11, 27, 28, 29).
func TestUploadEquivalencia(t *testing.T) {
	a := registraUp(t, "up", upFixture)
	t.Setenv("GH_OPENAPI_TOKEN_UP", sentUp)
	errOut := capturaStderr(t)
	dir := t.TempDir()
	arq(t, dir, "foto.png", conteudo+"-png")
	arq(t, dir, "anexo.txt", conteudo+"-txt")
	arq(t, dir, "a.bin", "A")
	d, err := files.NewDirs([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	cs, _ := servirUp(t, "up", d)
	p := func(n string) string { return filepath.Join(dir, n) }
	for _, c := range []struct {
		name string
		gen  []string
		call []string
		tool string
		args map[string]any
	}{
		{"foto",
			[]string{"recipes", "image", "update", "--slug", "bolo", "--image", p("foto.png"), "--extension", "png"},
			[]string{"updateRecipeImage", "-p", "slug=bolo", "-f", "image=@" + p("foto.png"), "-f", "extension=png"},
			"recipes_image_update", toolCorpo("bolo", map[string]any{"image": p("foto.png"), "extension": "png"})},
		{"anexo",
			[]string{"recipes", "assets", "create", "--slug", "bolo", "--file", p("anexo.txt"), "--name", "nota", "--icon", "mdi-file", "--extension", "txt"},
			[]string{"uploadAsset", "-p", "slug=bolo", "-f", "file=@" + p("anexo.txt"), "-f", "name=nota", "-f", "icon=mdi-file", "-f", "extension=txt"},
			"recipes_assets_create", toolCorpo("bolo", map[string]any{"file": "anexo.txt", "name": "nota", "icon": "mdi-file", "extension": "txt"})},
		{"lista",
			[]string{"ai", "create", "--kind", "fast", "--images", p("foto.png"), "--images", p("a.bin"), "-f", `meta={"id":1}`},
			[]string{"createWithAI", "-f", "kind=fast", "-f", "images=@" + p("foto.png"), "-f", "images=@" + p("a.bin"), "-f", `meta={"id":1}`},
			"ai_create", map[string]any{"body": map[string]any{"kind": "fast", "images": []string{"foto.png", p("a.bin")}, "meta": map[string]any{"id": 1}}}},
		{"corpo inteiro",
			[]string{"raw", "create", "--input", p("foto.png")},
			[]string{"uploadRaw", "--input", p("foto.png")},
			"raw_create", map[string]any{"body": "foto.png"}},
	} {
		var got []string
		out := mustRun(t, append([]string{"up"}, c.gen...)...)
		got = append(got, norm(a.last()))
		out2 := mustRun(t, append([]string{"call", "up"}, c.call...)...)
		got = append(got, norm(a.last()))
		text, isErr := chamarTool(t, cs, c.tool, c.args)
		got = append(got, norm(a.last()))
		if isErr || got[0] != got[1] || got[0] != got[2] {
			t.Errorf("%s: diferentes:\n%s\n---\n%s\n---\n%s", c.name, got[0], got[1], got[2])
		}
		if a.last().Header.Get("Authorization") != "Bearer "+sentUp {
			t.Errorf("%s: sem credencial na origem", c.name)
		}
		semConteudo(t, c.name, out, out2, text, errOut.String())
	}

	// --server de outra origem: sem credencial, com o aviso (27).
	outro := novoUpAlvo(t)
	mustRun(t, "up", "raw", "create", "--input", p("a.bin"), "--server", outro.URL)
	if outro.last().Header.Get("Authorization") != "" || !strings.Contains(errOut.String(), "was not sent") {
		t.Errorf("--server: %v %q", outro.last().Header, errOut.String())
	}

	// Redirect (307, mesma origem): recusado pelas três, sem levar nada (28).
	a.mu.Lock()
	a.redir = a.URL + "/dest?eco=" + sentUp
	a.mu.Unlock()
	n := a.n()
	_, e1 := run(t, "up", "raw", "create", "--input", p("foto.png"))
	_, e2 := run(t, "call", "up", "uploadRaw", "--input", p("foto.png"))
	text, isErr := chamarTool(t, cs, "raw_create", map[string]any{"body": "foto.png"})
	if e1 == nil || e2 == nil || !isErr || a.n() != n+3 || !strings.Contains(e1.Error(), "redirected the upload (HTTP 307)") || !strings.Contains(text, "redirected") {
		t.Errorf("redirect: %v | %v | %q (%d)", e1, e2, text, a.n()-n)
	}
	for _, r := range a.reqs[n:] {
		if strings.HasPrefix(r.URI, "/dest") {
			t.Error("redirect seguido")
		}
	}
	semConteudo(t, "redirect", e1.Error(), e2.Error(), text, errOut.String())
	a.mu.Lock()
	a.redir = ""
	a.mu.Unlock()

	// Sentinela nas falhas: validação, teto, fora da pasta.
	_, e3 := run(t, "up", "recipes", "image", "update", "--slug", "x", "--image", p("foto.png"), "--extension", "png", "--max-upload", "1", "--dry-run")
	_, e4 := run(t, "up", "ai", "create", "--kind", "zzz", "--images", p("foto.png"))
	t5, _ := chamarTool(t, cs, "raw_create", map[string]any{"body": "../" + filepath.Base(dir) + "/foto.png"})
	t6, _ := chamarTool(t, cs, "ai_create", map[string]any{"body": map[string]any{"kind": "zzz", "images": []string{"foto.png"}}})
	semConteudo(t, "falhas", fmt.Sprint(e3), fmt.Sprint(e4), t5, t6, errOut.String())
}

// props são as propriedades do schema de entrada da tool.
func props(t *testing.T, tool *mcp.Tool) map[string]any {
	t.Helper()
	b, _ := json.Marshal(tool.InputSchema)
	var s struct {
		Properties map[string]any `json:"properties"`
	}
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	return s.Properties
}
