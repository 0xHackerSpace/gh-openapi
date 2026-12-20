package oauth

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type retorno struct {
	code string
	err  error
}

// esperar abre o receptor e espera em segundo plano.
func esperar(t *testing.T, ctx context.Context, state string) (*Receiver, chan retorno) {
	t.Helper()
	r, err := Listen()
	if err != nil {
		t.Fatal(err)
	}
	ch := make(chan retorno, 1)
	go func() {
		c, err := r.Wait(ctx, state)
		ch <- retorno{c, err}
	}()
	return r, ch
}

func pedir(t *testing.T, method, u, host string) (int, http.Header, string) {
	t.Helper()
	req, _ := http.NewRequest(method, u, nil)
	if host != "" {
		req.Host = host
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, string(b)
}

const stateOK = "STATE-certo-0123456789-0123456789-0123456789"

// T05: só 127.0.0.1, só GET /callback com o Host certo; state ausente ou
// errado não conclui; página fixa com no-store, no-referrer e CSP; segundo
// retorno: já concluído (SPEC-008-13, 14, 17).
func TestReceptor(t *testing.T) {
	r, ch := esperar(t, context.Background(), stateOK)
	cb := r.RedirectURI()
	if !strings.HasPrefix(cb, "http://127.0.0.1:") || !strings.HasSuffix(cb, "/callback") {
		t.Fatalf("redirect_uri %s", cb)
	}
	if host, _, _ := net.SplitHostPort(r.ln.Addr().String()); host != "127.0.0.1" {
		t.Errorf("escuta em %s", host)
	}
	if c, _, _ := pedir(t, "GET", cb+"?code=X&state="+stateOK, "localhost.evil.example"); c != 400 {
		t.Errorf("Host diferente: %d", c)
	}
	base := strings.TrimSuffix(cb, "/callback")
	if c, _, _ := pedir(t, "GET", base+"/outro?code=X&state="+stateOK, ""); c != 404 {
		t.Errorf("outro caminho: %d", c)
	}
	if c, _, _ := pedir(t, "POST", cb+"?code=X&state="+stateOK, ""); c != 404 {
		t.Errorf("POST: %d", c)
	}
	for _, q := range []string{"?code=SENTINELA-CODIGO-1", "?code=SENTINELA-CODIGO-1&state=errado", "?error=access_denied&state=errado"} {
		c, h, body := pedir(t, "GET", cb+q, "")
		if c != 400 || strings.Contains(body, "SENTINELA") || strings.Contains(body, "errado") || h.Get("Cache-Control") != "no-store" {
			t.Errorf("%s: %d %q", q, c, body)
		}
	}
	select {
	case got := <-ch:
		t.Fatalf("concluiu sem retorno válido: %+v", got)
	default:
	}
	c, h, body := pedir(t, "GET", cb+"?code=SENTINELA-CODIGO-2&state="+stateOK, "")
	if c != 200 || !strings.Contains(body, "You can close this tab") || strings.Contains(body, "SENTINELA") || strings.Contains(body, stateOK) ||
		h.Get("Cache-Control") != "no-store" || h.Get("Referrer-Policy") != "no-referrer" || h.Get("Content-Security-Policy") != "default-src 'none'" {
		t.Errorf("sucesso: %d %v %q", c, h, body)
	}
	if got := <-ch; got.err != nil || got.code != "SENTINELA-CODIGO-2" {
		t.Errorf("Wait: %+v", got)
	}
	// Depois do fim o receptor fecha.
	if _, err := http.Get(cb + "?code=Y&state=" + stateOK); err == nil {
		t.Error("receptor segue aberto depois do login")
	}
}

// T05: RemoteAddr de fora é recusado (handler chamado direto, como se a
// conexão viesse de outra máquina; o receptor real só escuta em loopback).
func TestReceptorRemoteAddr(t *testing.T) {
	if !checkRemote("203.0.113.7:4444") || checkRemote("127.0.0.1:5") {
		t.Error("RemoteAddr de fora deveria ser recusado, e o de loopback aceito")
	}
}

// checkRemote diz se o handler recusaria a conexão vinda de addr.
func checkRemote(addr string) bool {
	r := &Receiver{host: "127.0.0.1:1"}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "http://127.0.0.1:1/callback?state="+stateOK+"&code=x", nil)
	req.RemoteAddr = addr
	r.handler(stateOK, func(result) {}).ServeHTTP(rec, req)
	return rec.Code == http.StatusForbidden
}

// T05: error do provedor com o state certo encerra com a linha saneada
// (SPEC-008-15).
func TestReceptorErroDoProvedor(t *testing.T) {
	r, ch := esperar(t, context.Background(), stateOK)
	c, _, body := pedir(t, "GET", r.RedirectURI()+"?error=access_denied&error_description=n%C3%A3o%0Aquis%E2%80%AE&state="+stateOK, "")
	got := <-ch
	if c != 200 || strings.Contains(body, "access_denied") || got.err == nil || !strings.Contains(got.err.Error(), "access_denied: não quis") || strings.ContainsAny(got.err.Error(), "\n‮") {
		t.Errorf("%d %q %v", c, body, got.err)
	}
}

// T05: tempo esgotado e ctx cancelado fecham o receptor (SPEC-008-16).
func TestReceptorTempoECancelamento(t *testing.T) {
	old := Timeout
	Timeout = 100 * time.Millisecond
	r, ch := esperar(t, context.Background(), stateOK)
	got := <-ch
	Timeout = old
	if got.err == nil || !strings.Contains(got.err.Error(), "nothing was written") {
		t.Errorf("tempo: %v", got.err)
	}
	if _, err := net.DialTimeout("tcp", r.host, time.Second); err == nil {
		t.Error("porta segue aberta depois do tempo")
	}
	ctx, cancel := context.WithCancel(context.Background())
	r, ch = esperar(t, ctx, stateOK)
	cancel()
	if got := <-ch; got.err == nil || !strings.Contains(got.err.Error(), "interrupted") {
		t.Errorf("cancelado: %v", got.err)
	}
	if _, err := net.DialTimeout("tcp", r.host, time.Second); err == nil {
		t.Error("porta segue aberta depois do cancelamento")
	}
}

// T05: o lançador recebe a URL como argumento único, sem shell; lançador
// inexistente dá erro (SPEC-008-11).
func TestOpen(t *testing.T) {
	dir := t.TempDir()
	saida := filepath.Join(dir, "args")
	script := filepath.Join(dir, "navegador")
	os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s\\n' \"$#\" \"$1\" > "+saida+"\n"), 0o700)
	u := "https://login.example.com/authorize?a=1&b=$(id);x y"
	t.Setenv("GH_BROWSER", script)
	if err := open(u); err != nil {
		t.Fatal(err)
	}
	var b []byte
	for i := 0; i < 100 && len(b) == 0; i++ {
		time.Sleep(20 * time.Millisecond)
		b, _ = os.ReadFile(saida)
	}
	if string(b) != "1\n"+u+"\n" {
		t.Errorf("argumentos: %q", b)
	}
	t.Setenv("GH_BROWSER", filepath.Join(dir, "nao-existe"))
	if err := open(u); err == nil {
		t.Error("lançador inexistente")
	}
}

// T05: depois do primeiro código, outro retorno recebe "já concluído" e
// send não é chamado de novo.
func TestReceptorSegundoRetorno(t *testing.T) {
	r := &Receiver{host: "127.0.0.1:1"}
	n := 0
	h := r.handler(stateOK, func(result) { n++ })
	for i := 0; i < 2; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "http://127.0.0.1:1/callback?state="+stateOK+"&code=SENTINELA-CODIGO-9", nil)
		req.RemoteAddr = "127.0.0.1:5"
		h.ServeHTTP(rec, req)
		if i == 1 && (!strings.Contains(rec.Body.String(), "already completed") || strings.Contains(rec.Body.String(), "SENTINELA")) {
			t.Errorf("segundo: %q", rec.Body.String())
		}
	}
	if n != 1 {
		t.Errorf("send chamado %d vezes", n)
	}
}
