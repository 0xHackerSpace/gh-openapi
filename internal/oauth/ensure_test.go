package oauth

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/0xHackerSpace/gh-openapi/internal/keystore"
	"github.com/0xHackerSpace/gh-openapi/internal/oauth/oauthtest"
	"github.com/zalando/go-keyring"
)

// gravarLogin faz o login no provedor e grava a credencial no mock.
func gravarLogin(t *testing.T, p *oauthtest.Provider, api string) *credential.Credential {
	t.Helper()
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	tok, _, err := login(t, p)
	if err != nil {
		t.Fatal(err)
	}
	c := credential.Credential{API: api, Value: tok.Access, Source: "login", Scheme: credential.Scheme{Name: "s", Kind: credential.Bearer, Header: "Authorization"},
		Origin: "https://api.example.com:443", OAuth: &credential.OAuth{ClientID: "cliente", AuthURL: p.AuthURL(), TokenURL: p.TokenURL(),
			Scopes: []string{"a"}, Granted: []string{"a"}, Refresh: tok.Refresh, Expiry: tok.Expiry}}
	if err := keystore.Save(c); err != nil {
		t.Fatal(err)
	}
	got, err := keystore.Load(api)
	if err != nil {
		t.Fatal(err)
	}
	got.Scheme = c.Scheme
	return got
}

// T07: vencendo, renova, grava o par novo e mantém o esquema; válido ou
// sem validade, não renova; variável nunca renova (SPEC-008-25, 28, 30).
func TestEnsure(t *testing.T) {
	p := provedor(t)
	p.Set(func(p *oauthtest.Provider) { p.ExpiresIn = 30 })
	c := gravarLogin(t, p, "api-e")
	antes := p.Count("/token")
	got, err := Ensure(context.Background(), c)
	if err != nil || got.Value == c.Value || got.OAuth.Refresh == c.OAuth.Refresh || got.Scheme.Header != "Authorization" || p.Count("/token") != antes+1 {
		t.Fatalf("renovação: %v", err)
	}
	if s, _ := keystore.Load("api-e"); s.Value != got.Value || s.OAuth.Refresh != got.OAuth.Refresh || s.OAuth.Refused {
		t.Error("o par novo não foi gravado")
	}
	p.Set(func(p *oauthtest.Provider) { p.ExpiresIn = 3600 })
	got, _ = Ensure(context.Background(), got) // ainda vence em 30 s: renova
	n := p.Count("/token")
	if again, err := Ensure(context.Background(), got); err != nil || again.Value != got.Value || p.Count("/token") != n {
		t.Errorf("token válido renovou: %v", err)
	}
	semValidade := *got
	o := *got.OAuth
	o.Expiry = time.Time{}
	semValidade.OAuth = &o
	if again, _ := Ensure(context.Background(), &semValidade); again.Value != got.Value || p.Count("/token") != n {
		t.Error("sem validade renovou")
	}
	env := &credential.Credential{API: "api-e", Value: "x", Source: "env"}
	if again, _ := Ensure(context.Background(), env); again != env || p.Count("/token") != n {
		t.Error("variável renovou")
	}
}

// T07: recusa grava Refused; no refresh token e provedor fora do ar
// dão erro com a instrução de login, sem gravar Refused (SPEC-008-27).
func TestEnsureFalhas(t *testing.T) {
	p := provedor(t)
	p.Set(func(p *oauthtest.Provider) { p.ExpiresIn = 30 })
	c := gravarLogin(t, p, "api-f")
	p.Set(func(p *oauthtest.Provider) { p.TokenMode = oauthtest.TokenRefuse })
	_, err := Ensure(context.Background(), c)
	if err == nil || !strings.Contains(err.Error(), "gh openapi api login --web api-f") || !strings.Contains(err.Error(), "invalid_grant") || strings.Contains(err.Error(), "SENTINELA") {
		t.Errorf("recusa: %v", err)
	}
	if s, _ := keystore.Load("api-f"); !s.OAuth.Refused || s.Value != c.Value {
		t.Error("Refused não gravado")
	}

	c = gravarLogin(t, p, "api-g")
	p.Close()
	_, err = Ensure(context.Background(), c)
	if err == nil || !strings.Contains(err.Error(), "gh openapi api login --web api-g") || strings.Contains(err.Error(), "SENTINELA") {
		t.Errorf("rede: %v", err)
	}
	if s, _ := keystore.Load("api-g"); s.OAuth.Refused {
		t.Error("erro de rede gravou Refused")
	}

	semRenovacao := *c
	o := *c.OAuth
	o.Refresh = ""
	semRenovacao.OAuth = &o
	keystore.Save(semRenovacao)
	if _, err := Ensure(context.Background(), &semRenovacao); err == nil || !strings.Contains(err.Error(), "no refresh token") {
		t.Errorf("sem renovação: %v", err)
	}
}

// T07: duas renovações ao mesmo tempo contra um provedor que troca o token
// de renovação e invalida o anterior: um POST só, e o login que fica ainda
// renova (SPEC-008-29). Goroutines, porque o mock da go-keyring não é
// compartilhado entre processos; a trava de arquivo entre processos de
// verdade está em keystore.TestLockEntreProcessos.
func TestEnsureConcorrente(t *testing.T) {
	p := provedor(t)
	p.Set(func(p *oauthtest.Provider) { p.ExpiresIn = 30 })
	c := gravarLogin(t, p, "api-c")
	p.Set(func(p *oauthtest.Provider) { p.ExpiresIn = 3600 })
	antes := p.Count("/token")
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		cc := *c
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = Ensure(context.Background(), &cc)
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
	if n := p.Count("/token") - antes; n != 1 {
		t.Errorf("%d renovações", n)
	}
	s, _ := keystore.Load("api-c")
	o := *s.OAuth
	o.Expiry = time.Now()
	s.OAuth = &o
	if _, err := Ensure(context.Background(), s); err != nil {
		t.Errorf("a renovação seguinte: %v", err)
	}
}

// SPEC-016-03, 20, D1 e ressalva 10: no conjunto, renova só a credencial do
// navegador; a colada fica igual; a recusa marca Refused só nela, carrega
// ErrRefused e cita --scheme; erro de rede não é recusa definitiva.
func TestEnsureConjunto(t *testing.T) {
	p := provedor(t)
	p.Set(func(p *oauthtest.Provider) { p.ExpiresIn = 30 })
	c := gravarLogin(t, p, "api-s")
	colada := credential.Credential{API: "api-s", Value: "SENTINELA-COLADA", Source: "login", Scheme: credential.Scheme{Name: "api-key"}, Origin: "https://api.example.com:443"}
	if _, err := keystore.Put(colada, []string{"s"}); err != nil {
		t.Fatal(err)
	}
	porEsquema := func() map[string]credential.Credential {
		all, err := keystore.LoadAll("api-s")
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]credential.Credential{}
		for _, x := range all {
			out[x.Scheme.Name] = x
		}
		return out
	}
	got, err := Ensure(context.Background(), c)
	if err != nil || got.Value == c.Value {
		t.Fatalf("renovação: %v", err)
	}
	if s := porEsquema(); s["s"].Value != got.Value || s["api-key"].Value != colada.Value || s["api-key"].OAuth != nil {
		t.Error("o conjunto não ficou com a renovada e a colada igual")
	}
	// Decisão do Ian (2026-12-30): 408 e 429 são passageiros, como rede:
	// sem ErrRefused e sem marcar Refused; outro 4xx (403) é definitivo.
	for _, st := range []int{408, 429} {
		p.Set(func(p *oauthtest.Provider) { p.TokenStatus = st })
		_, err := Ensure(context.Background(), got)
		if err == nil || errors.Is(err, credential.ErrRefused) {
			t.Errorf("%d: %v", st, err)
		}
		if s := porEsquema(); s["s"].OAuth.Refused || s["s"].Value != got.Value {
			t.Errorf("%d marcou recusa ou mudou o login", st)
		}
	}
	p.Set(func(p *oauthtest.Provider) { p.TokenStatus = 403 })
	if _, err := Ensure(context.Background(), got); !errors.Is(err, credential.ErrRefused) {
		t.Errorf("403: %v", err)
	}
	p.Set(func(p *oauthtest.Provider) { p.TokenStatus = 0; p.TokenMode = oauthtest.TokenRefuse })
	_, err = Ensure(context.Background(), got)
	if !errors.Is(err, credential.ErrRefused) || !strings.Contains(err.Error(), "gh openapi api login --web api-s --scheme s;") {
		t.Errorf("recusa: %v", err)
	}
	if s := porEsquema(); !s["s"].OAuth.Refused || s["api-key"].Value != colada.Value {
		t.Error("Refused fora do esquema ou a colada mudou")
	}
	// Ressalva 10: o erro do provedor vai numa linha e cortado em 200.
	p.Set(func(p *oauthtest.Provider) { p.TokenMode = oauthtest.TokenLong })
	_, err = Ensure(context.Background(), got)
	if err == nil {
		t.Fatal("erro longo: sem erro")
	}
	why, _, _ := strings.Cut(strings.TrimPrefix(err.Error(), "refreshing the login of api-s failed ("), "): log in again")
	if len(why) > 203 || !strings.HasSuffix(why, "...") || strings.ContainsAny(err.Error(), "\n\x1b\u202e") || strings.Contains(err.Error(), oauthtest.SentBody) {
		t.Errorf("erro longo (%d bytes): %q", len(why), err)
	}
	p.Close()
	if _, err := Ensure(context.Background(), got); err == nil || errors.Is(err, credential.ErrRefused) {
		t.Errorf("rede: %v", err)
	}
	sem := *got
	o := *got.OAuth
	o.Refresh, o.Refused = "", false
	sem.OAuth = &o
	if _, err := keystore.Put(sem, []string{"api-key"}); err != nil {
		t.Fatal(err)
	}
	if _, err := Ensure(context.Background(), &sem); !errors.Is(err, credential.ErrRefused) || !strings.Contains(err.Error(), "no refresh token") {
		t.Errorf("sem refresh: %v", err)
	}
}
