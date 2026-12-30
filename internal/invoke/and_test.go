package invoke

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/getkin/kin-openapi/openapi3"
)

// Envio com vários esquemas juntos (SPEC-016, T06), sempre em httptest.

const (
	sentKey    = "SENTINELA-KEY-1"
	sentBearer = "SENTINELA-BEARER-2"
	sentEntra  = "SENTINELA-ENTRA-3"
)

type visto struct {
	mu   sync.Mutex
	reqs map[string]http.Header
}

func (v *visto) get(path string) (http.Header, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	h, ok := v.reqs[path]
	return h, ok
}

func servidorAnd(t *testing.T, redirect string) (*httptest.Server, *visto) {
	t.Helper()
	v := &visto{reqs: map[string]http.Header{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v.mu.Lock()
		v.reqs[r.URL.Path] = r.Header.Clone()
		v.mu.Unlock()
		if r.URL.Path == "/e" && redirect != "" {
			http.Redirect(w, r, redirect, http.StatusFound)
			return
		}
		w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)
	return srv, v
}

func conjunto(t *testing.T, doc *openapi3.T, base string, values map[string]string) *credential.Set {
	t.Helper()
	set := &credential.Set{API: "a"}
	for _, n := range []string{"api-key", "bearer", "entra"} {
		if v, ok := values[n]; ok {
			c := cred(doc, t, n, base)
			c.API, c.Value = "a", v
			set.Creds = append(set.Creds, c)
		}
	}
	return set
}

func enviarAnd(t *testing.T, doc *openapi3.T, id, base string, in Input) (*http.Request, error) {
	t.Helper()
	req, body, err := Prepare(doc, mustFind(t, doc, id), base, in)
	if err != nil {
		return nil, err
	}
	if _, _, _, err := Send(req, body); err != nil {
		return req, err
	}
	return req, nil
}

func semValor(t *testing.T, h http.Header, values ...string) {
	t.Helper()
	for k, vs := range h {
		for _, v := range vs {
			for _, s := range values {
				if strings.Contains(v, s) {
					t.Errorf("header %s levou %s", k, s)
				}
			}
		}
	}
}

// SPEC-016-12, 14, 28: os dois headers na mesma requisição, cada um com a
// fonte própria; só os do requisito escolhido.
func TestAndDoisHeaders(t *testing.T) {
	doc := loadFile(t, "../../testdata/auth-and.yaml")
	srv, v := servidorAnd(t, "")
	set := conjunto(t, doc, srv.URL, map[string]string{"api-key": sentKey, "bearer": sentBearer, "entra": sentEntra})
	set.Creds[1].Source = "env"
	req, err := enviarAnd(t, doc, "getOu", srv.URL, Input{Set: set})
	if err != nil {
		t.Fatal(err)
	}
	h, _ := v.get("/ou")
	if h.Get("X-API-Key") != sentKey || h.Get("Authorization") != "Bearer "+sentBearer {
		t.Errorf("headers: %q %q", h.Get("X-API-Key"), h.Get("Authorization"))
	}
	semValor(t, h, sentEntra)
	fontes := map[string]string{}
	for _, a := range AuthHeaders(req) {
		fontes[http.CanonicalHeaderKey(a.Name)] = a.Source
	}
	if fontes["X-Api-Key"] != "login" || fontes["Authorization"] != "env" {
		t.Errorf("fontes: %v", fontes)
	}
	// A paginação mascara as duas.
	secrets := strings.Join(secretsOf(req), "|")
	if !strings.Contains(secrets, sentKey) || !strings.Contains(secrets, sentBearer) {
		t.Error("secretsOf sem as duas credenciais")
	}
}

// SPEC-016-15: -H e -p no header de um esquema vencem; o valor da API
// daquele esquema não vai em lugar nenhum.
func TestAndHeaderDaPessoa(t *testing.T) {
	doc := loadFile(t, "../../testdata/auth-and.yaml")
	srv, v := servidorAnd(t, "")
	set := conjunto(t, doc, srv.URL, map[string]string{"api-key": sentKey, "bearer": sentBearer})
	if _, err := enviarAnd(t, doc, "getE", srv.URL, Input{Set: set, Header: http.Header{"X-Api-Key": {"da-pessoa"}}}); err != nil {
		t.Fatal(err)
	}
	h, _ := v.get("/e")
	if h.Get("X-API-Key") != "da-pessoa" || h.Get("Authorization") != "Bearer "+sentBearer {
		t.Errorf("headers: %q %q", h.Get("X-API-Key"), h.Get("Authorization"))
	}
	semValor(t, h, sentKey)
}

// SPEC-016-18: requisito incompleto é recusado antes do envio, sem valor.
func TestAndRecusa(t *testing.T) {
	doc := loadFile(t, "../../testdata/auth-and.yaml")
	srv, v := servidorAnd(t, "")
	set := conjunto(t, doc, srv.URL, map[string]string{"api-key": sentKey})
	_, err := enviarAnd(t, doc, "getE", srv.URL, Input{Set: set})
	var ae *AuthError
	if !errors.As(err, &ae) || !strings.Contains(err.Error(), "missing bearer (no credential)") || strings.Contains(err.Error(), sentKey) {
		t.Fatalf("recusa: %v", err)
	}
	if _, ok := v.get("/e"); ok {
		t.Error("a requisição saiu")
	}
}

// SPEC-016-19, 21: sem fonte, o token do gh segue a regra de hoje; com
// qualquer fonte (mesmo sem enviar nada), nunca vai.
func TestAndTokenDoGh(t *testing.T) {
	ambienteGh(t, "and.example") // host conhecido do gh
	doc := loadFile(t, "../../testdata/auth-and.yaml")
	const base = "https://and.example"
	gh := func(in Input) bool {
		req, _, err := Prepare(doc, mustFind(t, doc, "getSo"), base, in)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range AuthHeaders(req) {
			if a.Source == "gh" {
				return true
			}
		}
		return false
	}
	if !gh(Input{}) {
		t.Error("sem fonte: o token do gh deveria valer (regra de hoje)")
	}
	if gh(Input{Set: conjunto(t, doc, base, map[string]string{"api-key": sentKey})}) {
		t.Error("com credencial de outro esquema, o token do gh foi")
	}
	if gh(Input{Set: &credential.Set{API: "a"}}) {
		t.Error("com fonte sem credencial (órfã, colisão), o token do gh foi")
	}
}

// SPEC-016-22: redirect na mesma origem leva as duas; para outra origem não
// é seguido e o destino não recebe nada.
func TestAndRedirect(t *testing.T) {
	doc := loadFile(t, "../../testdata/auth-and.yaml")
	srv, v := servidorAnd(t, "/e2")
	set := conjunto(t, doc, srv.URL, map[string]string{"api-key": sentKey, "bearer": sentBearer})
	if _, err := enviarAnd(t, doc, "getE", srv.URL, Input{Set: set}); err != nil {
		t.Fatal(err)
	}
	h, _ := v.get("/e2")
	if h.Get("X-API-Key") != sentKey || h.Get("Authorization") != "Bearer "+sentBearer {
		t.Errorf("mesma origem: %q %q", h.Get("X-API-Key"), h.Get("Authorization"))
	}
	outro, vo := servidorAnd(t, "")
	srv2, _ := servidorAnd(t, outro.URL+"/x")
	set = conjunto(t, doc, srv2.URL, map[string]string{"api-key": sentKey, "bearer": sentBearer})
	if _, err := enviarAnd(t, doc, "getE", srv2.URL, Input{Set: set}); err == nil || !strings.Contains(err.Error(), "not followed") {
		t.Errorf("outra origem: %v", err)
	}
	if _, ok := vo.get("/x"); ok {
		t.Error("o redirect para outra origem foi seguido")
	}
}
