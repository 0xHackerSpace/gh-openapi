package oauth

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
)

// Timeout é quanto o receptor espera o retorno do navegador; trocável em
// teste.
var Timeout = 5 * time.Minute

// Receiver é o receptor temporário do retorno do provedor (RFC 8252): só
// em 127.0.0.1, porta escolhida pelo sistema, só GET /callback.
type Receiver struct {
	ln   net.Listener
	host string // 127.0.0.1:<porta>
	once sync.Once
}

// Listen abre o receptor; ele só atende depois de Wait.
func Listen() (*Receiver, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("could not open the listener on 127.0.0.1: %v", err)
	}
	return &Receiver{ln: ln, host: ln.Addr().String()}, nil
}

// RedirectURI é http://127.0.0.1:<porta>/callback (D1).
func (r *Receiver) RedirectURI() string { return "http://" + r.host + "/callback" }

// Close fecha o receptor sem esperar retorno; pode ser chamado de novo.
func (r *Receiver) Close() { r.once.Do(func() { r.ln.Close() }) }

type result struct {
	code string
	err  error
}

// Wait atende o retorno até o primeiro válido (o state certo com code ou
// com error), Timeout ou o fim de ctx; fecha o receptor em todos os casos.
// Retorno sem o state certo recebe página de erro e o receptor segue
// esperando.
func (r *Receiver) Wait(ctx context.Context, state string) (string, error) {
	ch := make(chan result, 1)
	srv := &http.Server{Handler: r.handler(state, func(res result) { ch <- res }), ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(r.ln)
	defer func() {
		// Shutdown espera o handler terminar a página; Close garante o fim.
		sctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		srv.Shutdown(sctx)
		srv.Close()
		r.Close()
	}()
	timer := time.NewTimer(Timeout)
	defer timer.Stop()
	select {
	case res := <-ch:
		return res.code, res.err
	case <-timer.C:
		return "", fmt.Errorf("no response from the browser within %s; nothing was written", Timeout)
	case <-ctx.Done():
		return "", errors.New("login interrupted; nothing was written")
	}
}

// handler atende o retorno; send recebe o primeiro válido, uma vez só.
func (r *Receiver) handler(state string, send func(result)) http.Handler {
	var mu sync.Mutex
	done := false
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		host, _, _ := net.SplitHostPort(req.RemoteAddr)
		switch {
		case !credential.Loopback(host):
			w.WriteHeader(http.StatusForbidden)
			return
		case req.Host != r.host:
			page(w, http.StatusBadRequest, pageInvalid)
			return
		case req.URL.Path != "/callback" || req.Method != http.MethodGet:
			w.WriteHeader(http.StatusNotFound)
			return
		}
		q := req.URL.Query()
		if subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(state)) != 1 {
			page(w, http.StatusBadRequest, pageInvalid)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		switch {
		case done:
			page(w, http.StatusOK, pageDone)
		case q.Get("error") != "":
			done = true
			page(w, http.StatusOK, pageRefused)
			send(result{err: &ProviderError{Code: Clean(q.Get("error")), Desc: Clean(q.Get("error_description"))}})
		case q.Get("code") == "":
			page(w, http.StatusBadRequest, pageInvalid)
		default:
			done = true
			page(w, http.StatusOK, pageOK)
			send(result{code: q.Get("code")})
		}
	})
}

// Páginas fixas: nunca refletem parâmetro nenhum (SPEC-008-17).
const (
	pageOK      = "Login complete. You can close this tab and return to the terminal."
	pageRefused = "The provider refused the login; see the message in the terminal. You can close this tab."
	pageInvalid = "Invalid response for this login (state missing or mismatched). You can close this tab."
	pageDone    = "This login was already completed. You can close this tab."
)

func page(w http.ResponseWriter, status int, msg string) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	fmt.Fprintf(w, "<!doctype html><meta charset=\"utf-8\"><title>gh openapi</title><p>%s</p>\n", msg)
}
