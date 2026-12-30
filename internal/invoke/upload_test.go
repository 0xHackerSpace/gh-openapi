package invoke

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/0xHackerSpace/gh-openapi/internal/files"
)

const (
	upload31 = "../../testdata/upload.yaml"
	upload30 = "../../testdata/upload-30.yaml"
)

// falsos é um Opener de teste: conteúdo por caminho; size -2 = o real,
// outro valor = o declarado (arquivo que cresce, entrada padrão).
type falsos struct {
	mu    sync.Mutex
	data  map[string]string
	size  map[string]int64
	opens int
}

func (f *falsos) Open(path string) (io.ReadCloser, string, int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.opens++
	d, ok := f.data[path]
	if !ok {
		return nil, "", 0, fmt.Errorf("%s does not exist", path)
	}
	size := int64(len(d))
	if s, ok := f.size[path]; ok {
		size = s
	}
	return io.NopCloser(strings.NewReader(d)), filepath.Base(path), size, nil
}

// parte recebida pelo servidor de teste.
type parte struct {
	name, filename, ctype, data string
}

// recebido é um servidor que lê o multipart (ou o corpo inteiro) e conta as
// requisições.
type recebido struct {
	*httptest.Server
	mu     sync.Mutex
	n      int
	ctype  string
	auth   string
	partes []parte
	body   []byte
}

func novoRecebido(t *testing.T) *recebido {
	t.Helper()
	r := &recebido{}
	r.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.n++
		r.ctype, r.auth, r.partes, r.body = req.Header.Get("Content-Type"), req.Header.Get("Authorization"), nil, nil
		mt, params, _ := mime.ParseMediaType(r.ctype)
		if mt == "multipart/form-data" {
			mr := multipart.NewReader(req.Body, params["boundary"])
			for {
				p, err := mr.NextPart()
				if err != nil {
					break
				}
				b, _ := io.ReadAll(p)
				r.partes = append(r.partes, parte{p.FormName(), p.FileName(), p.Header.Get("Content-Type"), string(b)})
			}
		} else {
			r.body, _ = io.ReadAll(req.Body)
		}
		w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(r.Close)
	return r
}

func (r *recebido) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.n
}

func enviar(t *testing.T, file, id string, in Input, base string) (*http.Request, error) {
	t.Helper()
	doc, o := op(t, file, id)
	req, body, err := Prepare(doc, o, base, in)
	if err != nil {
		return nil, err
	}
	_, _, _, err = Send(req, body)
	return req, err
}

func aleatorio(t *testing.T, n int) []byte {
	t.Helper()
	b := make([]byte, n)
	rand.Read(b)
	copy(b[n/2:], "\r\n--boundary\r\n")
	return b
}

// SPEC-006-19, 21: partes com nome, nome de arquivo sem a pasta, tipo pela
// extensão (octet-stream do Mealie cai para ela) e bytes idênticos.
func TestUploadMultipartBytes(t *testing.T) {
	s := novoRecebido(t)
	dir := t.TempDir()
	foto := filepath.Join(dir, "foto.png")
	orig := aleatorio(t, 1<<20)
	os.WriteFile(foto, orig, 0o600)
	req, err := enviar(t, upload31, "updateRecipeImage", Input{
		Params: map[string][]string{"slug": {"bolo"}},
		Body:   []byte(`{"extension":"png"}`),
		Files:  []File{{Field: "image", Path: foto}},
		Open:   files.Any(nil),
	}, s.URL)
	if err != nil {
		t.Fatal(err)
	}
	if s.count() != 1 || !strings.HasPrefix(s.ctype, "multipart/form-data; boundary=") || len(s.partes) != 2 {
		t.Fatalf("%d %q %+v", s.count(), s.ctype, len(s.partes))
	}
	if p := s.partes[0]; p.name != "extension" || p.data != "png" || p.filename != "" {
		t.Errorf("texto: %+v", p)
	}
	if p := s.partes[1]; p.name != "image" || p.filename != "foto.png" || p.ctype != "image/png" || !bytes.Equal([]byte(p.data), orig) {
		t.Errorf("arquivo: %s %s %s %d", p.name, p.filename, p.ctype, len(p.data))
	}
	format, parts, ok := Upload(req)
	if !ok || format != "multipart/form-data" || len(parts) != 2 || parts[1].Size != 1<<20 || parts[1].Path != foto || parts[0].Text != "png" {
		t.Errorf("Upload: %v %q %+v", ok, format, parts)
	}
}

// SPEC-006-19, 20: ordem do tipo da parte e regras dos campos de texto.
func TestUploadPartesETipos(t *testing.T) {
	s := novoRecebido(t)
	fo := &falsos{data: map[string]string{
		"d/a.zzz": "A", "d/b.txt": "B", "thumb.bin": "T", "c.jpg": "C", "d/x\"y\nz.png": "Q",
	}}
	_, err := enviar(t, upload31, "createWithAI", Input{
		Body: []byte(`{"kind":"fast","tagged":true,"count":12345678901234567890,"note":null,"tags":["a","b"],"meta":{"id":1},"metas":[{"id":1}]}`),
		Files: []File{
			{Field: "images", Path: "d/a.zzz"}, {Field: "thumb", Path: "thumb.bin"}, {Field: "images", Path: "d/b.txt"},
			{Field: "cover", Path: "c.jpg"}, {Field: "documents", Path: "d/x\"y\nz.png"},
		},
		Open: fo,
	}, s.URL)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range s.partes {
		got = append(got, fmt.Sprintf("%s|%s|%s|%s", p.name, p.filename, p.ctype, p.data))
	}
	want := []string{
		"count|||12345678901234567890",
		"kind|||fast",
		"meta||application/json|{\"id\":1}",
		"metas||application/json|[{\"id\":1}]",
		"tagged|||true",
		"tags|||a", "tags|||b",
		"cover|c.jpg|image/jpeg|C",           // encoding image/* não é concreto: extensão
		"documents|x\"y%0Az.png|image/png|Q", // nome escapado (o leitor não desfaz %0A)
		"images|a.zzz|application/octet-stream|A",
		"images|b.txt|text/plain; charset=utf-8|B",
		"thumb|thumb.bin|image/png|T", // encoding concreto vence a extensão
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("partes:\n%s\nesperava:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// SPEC-006-13, 17, 18, 23: recusas antes de enviar, sem ler arquivo quando a
// validação falha.
func TestUploadRecusas(t *testing.T) {
	s := novoRecebido(t)
	big := strings.Repeat("x", 100)
	for _, c := range []struct {
		name, file, id string
		in             Input
		want           string
		opens          int
	}{
		{"enum", upload31, "createWithAI", Input{Body: []byte(`{"kind":"zzz"}`), Files: []File{{"images", "a"}}}, "kind", 0},
		{"tipo", upload31, "createWithAI", Input{Body: []byte(`{"kind":"fast","count":"x"}`)}, "count", 0},
		{"mínimo", upload31, "createWithAI", Input{Body: []byte(`{"kind":"fast","count":0}`)}, "count", 0},
		{"texto obrigatório", upload31, "createWithAI", Input{Files: []File{{"images", "a"}}}, "kind", 0},
		{"arquivo obrigatório", upload31, "updateRecipeImage", Input{Params: map[string][]string{"slug": {"x"}}, Body: []byte(`{"extension":"png"}`)}, "image", 0},
		{"inexistente", upload31, "updateRecipeImage", Input{Params: map[string][]string{"slug": {"x"}}, Body: []byte(`{"extension":"png"}`), Files: []File{{"image", "nada"}}}, "field image: nada does not exist", 1},
		{"campo não arquivo", upload31, "createWithAI", Input{Body: []byte(`{"kind":"fast"}`), Files: []File{{"kind", "a"}}}, "kind is not a file field", 0},
		{"dois num campo só", upload31, "createWithAI", Input{Body: []byte(`{"kind":"fast"}`), Files: []File{{"cover", "a"}, {"cover", "a"}}}, "takes a single file", 0},
		{"arquivo por texto", upload31, "createWithAI", Input{Body: []byte(`{"kind":"fast","cover":"a"}`)}, "cover is a file", 0},
		{"sem campo", upload31, "createWithAI", Input{Body: []byte(`{"kind":"fast"}`), Files: []File{{"", "a"}}}, "give each file", 0},
		{"-H em multipart", upload31, "createWithAI", Input{Body: []byte(`{"kind":"fast"}`), Header: http.Header{"Content-Type": {"image/png"}}}, "boundary", 0},
		{"teto pela soma", upload31, "createWithAI", Input{Body: []byte(`{"kind":"fast"}`), Files: []File{{"images", "a"}, {"images", "big"}}, MaxUpload: 50, LimitNote: "--max-upload"}, "the files total 101 bytes; the per-call limit is 50 bytes (--max-upload)", 2},
		{"arquivo que cresce", upload31, "createWithAI", Input{Body: []byte(`{"kind":"fast"}`), Files: []File{{"images", "cresce"}}, MaxUpload: 50}, "exceeded the limit while being read", 1},
		{"entrada padrão grande", upload31, "createWithAI", Input{Body: []byte(`{"kind":"fast"}`), Files: []File{{"images", "stdin"}}, MaxUpload: 50}, "exceeded the limit", 1},
		{"JSON com arquivo", upload31, "createTextJSON", Input{Body: []byte(`{"name":"a"}`), Files: []File{{"", "a"}}}, "does not take a file", 0},
		{"corpo inteiro com campo", upload31, "uploadRaw", Input{Files: []File{{"x", "a"}}}, "field x", 0},
		{"corpo inteiro com -f", upload31, "uploadRaw", Input{Body: []byte(`{"a":1}`), Files: []File{{"", "a"}}}, "only the file path", 0},
		{"corpo inteiro ausente", upload31, "uploadRaw", Input{}, "required: provide the file path", 0},
		{"urlencoded", upload31, "getToken", Input{Files: []File{{"username", "a"}}}, "does not take a file", 0}, // SPEC-017: urlencoded não leva arquivo
		{"image/* sem tipo", upload31, "uploadSplash", Input{Files: []File{{"", "x.bin"}}}, `the extension ".bin" does not indicate a type`, 1},
		{"-H que não cabe", upload31, "uploadSplash", Input{Files: []File{{"", "x.bin"}}, Header: http.Header{"Content-Type": {"text/plain"}}}, "does not fit", 1},
		{"application/* com png", upload31, "uploadAppFile", Input{Files: []File{{"", "x.png"}}}, "does not indicate a type", 1},
	} {
		for _, dry := range []bool{true, false} {
			fo := &falsos{data: map[string]string{"a": "A", "big": big, "cresce": big, "stdin": big, "x.bin": "B", "x.png": "P"},
				size: map[string]int64{"cresce": 5, "stdin": -1}}
			c.in.Open = fo
			doc, o := op(t, c.file, c.id)
			req, body, err := Prepare(doc, o, s.URL, c.in)
			if err == nil && !dry {
				_, _, _, err = Send(req, body)
			}
			if err == nil || !strings.Contains(err.Error(), c.want) || s.count() != 0 || fo.opens != c.opens {
				t.Errorf("%s: %v (requisições %d, aberturas %d)", c.name, err, s.count(), fo.opens)
			}
			if err != nil && strings.Contains(err.Error(), big) {
				t.Errorf("%s: conteúdo no erro", c.name)
			}
		}
	}
	// Sem Opener (MCP sem pasta): recusa sem requisição (SPEC-006-13).
	_, err := enviar(t, upload31, "createWithAI", Input{Body: []byte(`{"kind":"fast"}`), Files: []File{{"images", "a"}}}, s.URL)
	if !errors.Is(err, ErrNoUploadDir) || !strings.Contains(err.Error(), "--upload-dir") || s.count() != 0 {
		t.Errorf("sem pasta: %v", err)
	}
	// Mesmo sem Opener, o resto segue: JSON e multipart só com texto.
	if _, err := enviar(t, upload31, "createWithAI", Input{Body: []byte(`{"kind":"fast"}`)}, s.URL); err != nil || s.count() != 1 {
		t.Errorf("multipart só com texto: %v", err)
	}
}

// SPEC-006-32, 33, 34, 35 e marcador da validação 3.0: formatos.
func TestUploadFormatos(t *testing.T) {
	s := novoRecebido(t)
	fo := &falsos{data: map[string]string{"f.png": "PNG", "f.bin": "BIN", "f.pdf": "PDF", "foto.png": "IMG"}}
	type caso struct {
		name, file, id string
		in             Input
		ctype, body    string
	}
	for _, c := range []caso{
		{"NetBox sem arquivo é JSON", upload30, "createDeviceType", Input{Body: []byte(`{"model":"m","u_height":1.5}`)}, "application/json", `{"model":"m","u_height":1.5}`},
		{"text/json", upload31, "createTextJSON", Input{Body: []byte(`{"name":"a"}`)}, "text/json", `{"name":"a"}`},
		{"*/* objeto", upload31, "createAnyJSON", Input{Body: []byte(`{"name":"a"}`)}, "application/json", `{"name":"a"}`},
		{"*/* binário", upload31, "uploadAnyFile", Input{Files: []File{{"", "f.png"}}}, "image/png", "PNG"},
		{"application/* binário", upload31, "uploadAppFile", Input{Files: []File{{"", "f.pdf"}}}, "application/pdf", "PDF"},
		{"octet-stream", upload31, "uploadRaw", Input{Files: []File{{"", "f.png"}}}, "application/octet-stream", "PNG"},
		{"image/* pela extensão", upload31, "uploadSplash", Input{Files: []File{{"", "f.png"}}}, "image/png", "PNG"},
		{"image/* com -H", upload31, "uploadSplash", Input{Files: []File{{"", "f.bin"}}, Header: http.Header{"Content-Type": {"image/webp"}}}, "image/webp", "BIN"},
		{"Petstore 3.0", upload30, "uploadFile", Input{Params: map[string][]string{"petId": {"1"}}, Files: []File{{"", "f.bin"}}}, "application/octet-stream", "BIN"},
	} {
		c.in.Open = fo
		if _, err := enviar(t, c.file, c.id, c.in, s.URL); err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if s.ctype != c.ctype || string(s.body) != c.body {
			t.Errorf("%s: %q %q", c.name, s.ctype, s.body)
		}
	}
	// text/json valida como JSON.
	if _, err := enviar(t, upload31, "createTextJSON", Input{Body: []byte(`{"name":1}`)}, s.URL); err == nil || !strings.Contains(err.Error(), "name") {
		t.Errorf("text/json inválido: %v", err)
	}
	// NetBox com arquivo: multipart com todos os campos; marcador aceito no 3.0.
	_, err := enviar(t, upload30, "createImageAttachment", Input{Body: []byte(`{"object_type":"dcim.site","object_id":7,"name":"n"}`),
		Files: []File{{"image", "foto.png"}}, Open: fo}, s.URL)
	var got []string
	for _, p := range s.partes {
		got = append(got, p.name+"="+p.data)
	}
	if err != nil || strings.Join(got, ",") != "name=n,object_id=7,object_type=dcim.site,image=IMG" {
		t.Errorf("NetBox com arquivo: %v %v", err, got)
	}
	// NetBox sem arquivo: JSON igual ao de hoje, inclusive na recusa do
	// campo obrigatório que só o multipart envia (image).
	if _, err := enviar(t, upload30, "createImageAttachment", Input{Body: []byte(`{"object_type":"dcim.site","object_id":7}`)}, s.URL); err == nil || !strings.Contains(err.Error(), "image") {
		t.Errorf("NetBox JSON sem image: %v", err)
	}
	_, err = enviar(t, upload30, "createDeviceType", Input{Body: []byte(`{"model":"m","u_height":1}`),
		Files: []File{{"front_image", "foto.png"}, {"rear_image", "f.png"}}, Open: fo}, s.URL)
	got = nil
	for _, p := range s.partes {
		got = append(got, p.name+"="+p.data)
	}
	if err != nil || strings.Join(got, ",") != "model=m,u_height=1,front_image=IMG,rear_image=PNG" {
		t.Errorf("NetBox device type com arquivos: %v %v", err, got)
	}
	// Immich: lista de objetos vai como uma parte JSON; nullable no 3.0.
	_, err = enviar(t, upload30, "uploadAsset", Input{Body: []byte(`{"deviceId":"d","metadata":[{"key":"k","value":"v"}]}`),
		Files: []File{{"assetData", "foto.png"}}, Open: fo}, s.URL)
	if err != nil || len(s.partes) != 3 || s.partes[1].ctype != "application/json" {
		t.Errorf("Immich: %v %+v", err, s.partes)
	}
}

// uploadTempo troca os prazos do upload no teste.
func uploadTempo(t *testing.T, idle, resp, total time.Duration) {
	t.Helper()
	oi, ot, tt := UploadIdle, Timeout, UploadTotal
	UploadIdle, Timeout, UploadTotal = idle, resp, total
	t.Cleanup(func() { UploadIdle, Timeout, UploadTotal = oi, ot, tt })
}

// lento é um servidor de upload que segue o comportamento dado e conta as
// requisições e quando o corpo deixou de ser lido (conexão fechada).
type lento struct {
	*httptest.Server
	n      atomic.Int32
	closed chan time.Time
}

func novoLento(t *testing.T, h func(w http.ResponseWriter, r *http.Request) error) *lento {
	t.Helper()
	l := &lento{closed: make(chan time.Time, 10)}
	l.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		l.n.Add(1)
		if err := h(w, r); err != nil {
			l.closed <- time.Now()
		}
	}))
	t.Cleanup(l.Close)
	return l
}

func grande(t *testing.T, n int) (Input, *falsos) {
	t.Helper()
	fo := &falsos{data: map[string]string{"grande.bin": strings.Repeat("z", n)}}
	return Input{Files: []File{{"", "grande.bin"}}, Open: fo, MaxUpload: int64(n)}, fo
}

// SPEC-006-24, 25: sem progresso, resposta, teto total e cancelamento.
func TestUploadTempo(t *testing.T) {
	const n = 64 << 20 // maior que os buffers do loopback
	parado := make(chan struct{})
	semLer := novoLento(t, func(w http.ResponseWriter, r *http.Request) error {
		select {
		case <-parado:
		case <-r.Context().Done():
		}
		return nil
	})
	dorme := novoLento(t, func(w http.ResponseWriter, r *http.Request) error {
		io.Copy(io.Discard, r.Body)
		select {
		case <-parado:
		case <-r.Context().Done():
		}
		return nil
	})
	devagar := novoLento(t, func(w http.ResponseWriter, r *http.Request) error {
		buf := make([]byte, 256<<10)
		for {
			if _, err := r.Body.Read(buf); err != nil {
				return err
			}
			time.Sleep(5 * time.Millisecond)
		}
	})
	t.Cleanup(func() { close(parado) }) // antes de fechar os servidores
	for _, c := range []struct {
		name string
		srv  *lento
		want string
	}{
		{"sem progresso", semLer, "made no progress for 200ms; nothing was resent"},
		{"resposta", dorme, "did not respond within 200ms after the upload"},
		{"teto total", devagar, "exceeded the limit of 700ms"},
	} {
		uploadTempo(t, 200*time.Millisecond, 200*time.Millisecond, 700*time.Millisecond)
		if c.name != "sem progresso" {
			UploadIdle = 2 * time.Second
		}
		size := n
		if c.name == "resposta" {
			size = 1 << 20
		}
		in, _ := grande(t, size)
		start := time.Now()
		_, err := enviar(t, upload31, "uploadRaw", in, c.srv.URL)
		if err == nil || !strings.Contains(err.Error(), c.want) || time.Since(start) > 3*time.Second || c.srv.n.Load() != 1 {
			t.Errorf("%s: %v em %v (%d requisições)", c.name, err, time.Since(start), c.srv.n.Load())
		}
	}

	// Cancelar durante envio lento: a conexão fecha logo e o erro é ErrCanceled.
	uploadTempo(t, 5*time.Second, 5*time.Second, time.Minute)
	in, _ := grande(t, n)
	doc, o := op(t, upload31, "uploadRaw")
	req, body, err := Prepare(doc, o, devagar.URL, in)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(200 * time.Millisecond); cancel() }()
	_, _, _, err = Send(WithContext(req, ctx), body)
	at := time.Now()
	if !errors.Is(err, ErrCanceled) {
		t.Errorf("cancelado: %v", err)
	}
	select {
	case closed := <-devagar.closed:
		// o teto total anterior também fechou uma conexão: pega a mais nova
		for len(devagar.closed) > 0 {
			closed = <-devagar.closed
		}
		if closed.Sub(at) > time.Second {
			t.Errorf("conexão fechou %v depois", closed.Sub(at))
		}
	case <-time.After(time.Second):
		t.Error("o servidor não viu a conexão fechar")
	}

	// Sem arquivo: o prazo de hoje, com a mensagem de hoje.
	tetos(t, 100*time.Millisecond, MaxBody)
	_, err = enviar(t, upload31, "createTextJSON", Input{Body: []byte(`{"name":"a"}`)}, dorme.URL)
	if err == nil || !strings.Contains(err.Error(), "did not respond within 100ms (per-request limit)") {
		t.Errorf("sem arquivo: %v", err)
	}
	// Multipart só com texto: o prazo de hoje, não o do upload (SPEC-006-24),
	// e o --dry-run ainda vê as partes.
	doc, o = op(t, upload31, "createWithAI")
	req, body, err = Prepare(doc, o, dorme.URL, Input{Body: []byte(`{"kind":"fast"}`)})
	if err != nil {
		t.Fatal(err)
	}
	if f, parts, ok := Upload(req); !ok || f != "multipart/form-data" || len(parts) != 1 || parts[0].File {
		t.Errorf("dry-run só com texto: %v %s %+v", ok, f, parts)
	}
	_, _, _, err = Send(req, body)
	if err == nil || !strings.Contains(err.Error(), "did not respond within 100ms (per-request limit)") {
		t.Errorf("multipart só com texto: %v", err)
	}
}

// SPEC-006-26: a resposta de um upload tem o teto de hoje.
func TestUploadRespostaGrande(t *testing.T) {
	tetos(t, 5*time.Second, 10)
	s := novoRecebido(t)
	in, _ := grande(t, 100)
	_, err := enviar(t, upload31, "uploadRaw", in, s.URL)
	var tl *TooLargeError
	if !errors.As(err, &tl) {
		t.Errorf("%v", err)
	}
}

// SPEC-006-28: upload nunca segue redirect, nem na mesma origem, com a
// credencial própria e pelo cliente do gh.
func TestUploadRedirect(t *testing.T) {
	var destino atomic.Int32
	dst := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { destino.Add(1) }))
	defer dst.Close()
	for _, code := range []int{301, 302, 303, 307, 308} {
		for _, alvo := range []string{"mesma", "fora"} {
			var origem atomic.Int32
			var src *httptest.Server
			src = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/dest" {
					destino.Add(1)
					return
				}
				origem.Add(1)
				io.Copy(io.Discard, r.Body)
				to := dst.URL + "/dest?x=SENTINELA-TOKEN"
				if alvo == "mesma" {
					to = src.URL + "/dest"
				}
				http.Redirect(w, r, to, code)
			}))
			destino.Store(0)
			in, _ := grande(t, 10)
			in.Auth = cred(loadFile(t, upload31), t, "bearer", src.URL)
			in.Auth.Value = "SENTINELA-TOKEN"
			_, err := enviar(t, upload31, "uploadRaw", in, src.URL)
			var re *RedirectError
			if !errors.As(err, &re) || re.Status != code || !strings.Contains(err.Error(), "/dest") || origem.Load() != 1 || destino.Load() != 0 {
				t.Errorf("%d %s: %v (origem %d, destino %d)", code, alvo, err, origem.Load(), destino.Load())
			}
			if err != nil && strings.Contains(err.Error(), "SENTINELA") {
				t.Errorf("%d %s: credencial no erro: %v", code, alvo, err)
			}
			src.Close()
		}
	}

	// Cliente do gh (host conhecido, https): o redirect na mesma origem, que
	// a regra do token seguiria, é recusado no upload.
	ambienteGh(t, "ghe.corp")
	t.Setenv("GH_TOKEN", "falso")
	var vistos []string
	Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		vistos = append(vistos, r.URL.String())
		resp := &http.Response{StatusCode: 307, Status: "307", Header: http.Header{"Location": {"https://ghe.corp/outro"}}, Body: http.NoBody, Request: r}
		return resp, nil
	})
	t.Cleanup(func() { Transport = nil })
	in, _ := grande(t, 10)
	_, err := enviar(t, upload31, "uploadRaw", in, "https://ghe.corp")
	var re *RedirectError
	if !errors.As(err, &re) || len(vistos) != 1 || strings.Contains(err.Error(), "falso") {
		t.Errorf("gh: %v %v", err, vistos)
	}

	// Multipart só com texto: a regra de redirect de hoje (mesma origem
	// segue no cliente do gh).
	vistos = nil
	Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		vistos = append(vistos, r.URL.String())
		if len(vistos) == 1 {
			return &http.Response{StatusCode: 307, Status: "307", Header: http.Header{"Location": {"https://ghe.corp/outro"}}, Body: http.NoBody, Request: r}, nil
		}
		return &http.Response{StatusCode: 200, Status: "200", Header: http.Header{}, Body: io.NopCloser(strings.NewReader("{}")), Request: r}, nil
	})
	if _, err := enviar(t, upload31, "createWithAI", Input{Body: []byte(`{"kind":"fast"}`)}, "https://ghe.corp"); err != nil || len(vistos) != 2 {
		t.Errorf("gh só com texto: %v %v", err, vistos)
	}
}
