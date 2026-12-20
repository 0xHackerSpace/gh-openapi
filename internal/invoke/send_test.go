package invoke

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
)

// tetos troca Timeout e MaxBody no teste.
func tetos(t *testing.T, d time.Duration, max int64) {
	t.Helper()
	oldT, oldM := Timeout, MaxBody
	Timeout, MaxBody = d, max
	t.Cleanup(func() { Timeout, MaxBody = oldT, oldM })
}

// contaLeitura é um corpo sem fim que conta os bytes lidos.
type contaLeitura struct{ n atomic.Int64 }

func (c *contaLeitura) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'a'
	}
	c.n.Add(int64(len(p)))
	return len(p), nil
}
func (c *contaLeitura) Close() error { return nil }

// T02: corpo acima do teto para de ler e diz o teto e o status (SPEC-005-28).
func TestSendTetoDeBytes(t *testing.T) {
	tetos(t, time.Second, 1000)
	corpo := &contaLeitura{}
	Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Status: "200 OK", Body: corpo, Header: http.Header{}, Request: r}, nil
	})
	t.Cleanup(func() { Transport = nil })
	req, body, err := prepare(t, nomes, "listRecipes", Input{})
	if err != nil {
		t.Fatal(err)
	}
	_, _, data, err := Send(req, body)
	var tl *TooLargeError
	if !errors.As(err, &tl) || data != nil || !strings.Contains(err.Error(), "1000 bytes") || !strings.Contains(err.Error(), "HTTP 200 OK") {
		t.Fatalf("%v %d", err, len(data))
	}
	// O leitor entrega em blocos; o LimitReader pede no máximo MaxBody+1.
	if n := corpo.n.Load(); n > 1001 {
		t.Errorf("leu %d bytes, teto 1000", n)
	}
	if Size(10<<20) != "10 MiB" || Size(256<<10) != "256 KiB" || Size(7) != "7 bytes" {
		t.Error("Size")
	}
	// No teto exato passa.
	Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Status: "200 OK", Body: io.NopCloser(strings.NewReader(strings.Repeat("a", 1000))), Header: http.Header{}, Request: r}, nil
	})
	if _, _, data, err := Send(req, body); err != nil || len(data) != 1000 {
		t.Errorf("no teto: %v %d", err, len(data))
	}
}

// T02: servidor que não responde: erro com o limite, uma só requisição
// (SPEC-005-31).
func TestSendPrazo(t *testing.T) {
	tetos(t, 200*time.Millisecond, MaxBody)
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		io.ReadAll(r.Body) // o servidor só nota a conexão fechada depois do corpo
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	t.Cleanup(srv.Close)
	for _, id := range []string{"listRecipes", "createRecipe"} {
		n.Store(0)
		in := Input{}
		if id == "createRecipe" {
			in.Body = []byte(`{"name":"a"}`)
		}
		doc, o := op(t, nomes, id)
		req, body, err := Prepare(doc, o, srv.URL, in)
		if err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		_, _, _, err = Send(req, body)
		if err == nil || !strings.Contains(err.Error(), "did not respond within 200ms") || !strings.Contains(err.Error(), "nothing was resent") {
			t.Errorf("%s: %v", id, err)
		}
		if pode := strings.Contains(err.Error(), "may have reached"); pode != (id == "createRecipe") {
			t.Errorf("%s: %v", id, err)
		}
		if d := time.Since(start); d > time.Second {
			t.Errorf("%s: demorou %v", id, d)
		}
		if n.Load() != 1 {
			t.Errorf("%s: %d requisições", id, n.Load())
		}
	}
	if Seconds(30*time.Second) != "30 s" {
		t.Error("seconds")
	}
}

// T02: contexto de quem chama cancelado: erro de cancelamento e a conexão
// fecha; WithContext mantém o estado da chamada.
func TestSendCancelamentoEWithContext(t *testing.T) {
	fechou := make(chan struct{})
	chegou := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(chegou)
		<-r.Context().Done()
		close(fechou)
	}))
	t.Cleanup(srv.Close)
	auth := loadFile(t, "../../testdata/auth.yaml")
	o := mustFind(t, auth, "listItens")
	a := cred(auth, t, "bearerAuth", srv.URL)
	req, body, err := Prepare(auth, o, srv.URL, Input{Auth: a})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	r2 := WithContext(req, ctx)
	if st := stateOf(r2); st == nil || !st.attached || st.origin != a.Origin {
		t.Fatalf("WithContext perdeu o estado: %+v", st)
	}
	if got := AuthHeaders(r2); len(got) != 1 || got[0].Source != "login" {
		t.Errorf("AuthHeaders: %+v", got)
	}
	if len(Warnings(r2)) != len(Warnings(req)) {
		t.Error("Warnings")
	}
	errc := make(chan error, 1)
	go func() { _, _, _, err := Send(r2, body); errc <- err }()
	<-chegou
	cancel()
	select {
	case <-fechou:
	case <-time.After(time.Second):
		t.Fatal("a conexão não fechou após o cancelamento")
	}
	if err := <-errc; !errors.Is(err, ErrCanceled) {
		t.Errorf("erro: %v", err)
	}
}

// WithContext mantém o CheckRedirect da origem presa.
func TestWithContextRedirect(t *testing.T) {
	auth := loadFile(t, "../../testdata/auth.yaml")
	outro := novoGravador(t, false)
	origemSrv := novoGravador(t, false)
	origemSrv.redir, origemSrv.code = outro.URL+"/x", 302
	a := cred(auth, t, "bearerAuth", origemSrv.URL)
	req, body, err := Prepare(auth, mustFind(t, auth, "listItens"), origemSrv.URL, Input{Auth: a})
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, err = Send(WithContext(req, context.Background()), body)
	if err == nil || !strings.Contains(err.Error(), "not followed") {
		t.Errorf("%v", err)
	}
	if _, ok := outro.got("/x", "Authorization"); ok {
		t.Error("redirect seguido")
	}
}

func mustFind(t *testing.T, doc *openapi3.T, id string) spec.Operation {
	t.Helper()
	o, err := spec.Find(doc, id)
	if err != nil {
		t.Fatal(err)
	}
	return o
}
