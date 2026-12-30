package keystore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/0xHackerSpace/gh-openapi/internal/registry"
	"github.com/zalando/go-keyring"
)

// Testes do conjunto de credenciais (SPEC-016, T03), sempre sobre o mock.

func colada(api, scheme, value string) credential.Credential {
	return credential.Credential{API: api, Value: value, Source: "login", Scheme: credential.Scheme{Name: scheme}, Origin: "https://and.example:443"}
}

func webDe(api, scheme, value string) credential.Credential {
	c := webCred(api, value, "R-"+value)
	c.Scheme.Name = scheme
	return c
}

// foto é o conteúdo de todos os itens que o rastro conhece.
func (r *rastro) foto(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, u := range r.lista() {
		v, err := keyring.Get(service, u)
		if err != nil {
			t.Fatal(err)
		}
		out[u] = v
	}
	return out
}

func igual(t *testing.T, got, want credential.Credential) {
	t.Helper()
	if want.OAuth != nil {
		mesmo(t, &got, want)
		return
	}
	if got.OAuth != nil || got.Value != want.Value || got.Scheme.Name != want.Scheme.Name || got.Origin != want.Origin || got.AllowHTTP != want.AllowHTTP {
		t.Errorf("credencial %s difere da gravada", want.Scheme.Name)
	}
}

func porEsquema(t *testing.T, api string) map[string]credential.Credential {
	t.Helper()
	all, err := LoadAll(api)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]credential.Credential{}
	for _, c := range all {
		out[c.Scheme.Name] = c
	}
	return out
}

// SPEC-016-35, 36: v1 e v2 de antes são lidos como conjunto de um, sem
// regravar; o login de um esquema que vai junto forma v3 com o antigo igual.
func TestConjuntoMigracao(t *testing.T) {
	for _, bruto := range []bool{false, true} {
		for _, antigo := range []credential.Credential{colada("a", "api-key", "SENTINELA-V1"), webDe("a", "api-key", "SENTINELA-V2")} {
			r := rastrear(t)
			antigo.AllowHTTP = true
			if bruto {
				gravaBruto(t, antigo) // os bytes que o binário anterior grava
			} else if err := Save(antigo); err != nil { // o formato de hoje: V 1 ou V 2
				t.Fatal(err)
			}
			antes := r.foto(t)
			all, err := LoadAll("a")
			if err != nil || len(all) != 1 {
				t.Fatalf("LoadAll: %v %d", err, len(all))
			}
			igual(t, all[0], antigo)
			if d := r.foto(t); !mapsEqual(d, antes) {
				t.Error("LoadAll regravou o chaveiro")
			}
			b := colada("a", "bearer", "SENTINELA-B")
			b.Origin = "https://outra.example:443" // origem e http próprios (SPEC-016-05)
			dropped, err := Put(b, []string{"api-key"})
			if err != nil || len(dropped) != 0 {
				t.Fatalf("Put: %v %v", err, dropped)
			}
			h := cabeca(t, "a")
			if h.V != 3 {
				t.Fatalf("formato %d", h.V)
			}
			got := porEsquema(t, "a")
			igual(t, got["api-key"], antigo)
			igual(t, got["bearer"], b)
			// Ressalva 6: a gen do principal V 3 fica em #pending.
			if p, _ := keyring.Get(service, pendingUser("a")); !strings.Contains(p, h.Gen) {
				t.Errorf("#pending sem a gen do V 3: %q", p)
			}
			// Ressalva 7: as funções de uma credencial dão erro com duas.
			if _, err := Load("a"); err == nil || !strings.Contains(err.Error(), "more than one scheme") {
				t.Errorf("Load: %v", err)
			}
			if _, err := Update(context.Background(), "a", func(c *credential.Credential) (*credential.Credential, error) { return c, nil }); err == nil {
				t.Error("Update com duas não falhou")
			}
			if _, _, err := Effective(&registry.Entry{Name: "a", Base: "https://and.example"}, doc(t, "../../testdata/auth-and.yaml")); err == nil {
				t.Error("Effective com duas não falhou")
			}
			raw, _ := keyring.Get(service, "a")
			if strings.Contains(raw, "SENTINELA") {
				t.Error("principal V 3 com segredo")
			}
			if _, err := Delete("a"); err != nil {
				t.Fatal(err)
			}
			if l := r.lista(); len(l) != 0 {
				t.Errorf("Delete do V 3 deixou %v", l)
			}
		}
	}
}

// gravaBruto grava c como o binário anterior a SPEC-016 grava, com o JSON
// escrito à mão (não passa por Save): V 1 para colada, V 2 com uma parte
// para o navegador.
func gravaBruto(t *testing.T, c credential.Credential) {
	t.Helper()
	if c.OAuth == nil {
		v1 := fmt.Sprintf(`{"v":1,"token":%q,"scheme":%q,"origin":%q,"allow_http":%t}`, c.Value, c.Scheme.Name, c.Origin, c.AllowHTTP)
		if err := set(service, c.API, v1); err != nil {
			t.Fatal(err)
		}
		return
	}
	o := c.OAuth
	q := func(ss []string) string { b, _ := json.Marshal(ss); return string(b) }
	part := fmt.Sprintf(`{"token":%q,"refresh":%q,"expiry":%q,"client_id":%q,"auth_url":%q,"token_url":%q,"issuer":%q,"scopes":%s,"granted":%s,"scheme":%q,"origin":%q,"allow_http":%t}`,
		c.Value, o.Refresh, o.Expiry.UTC().Format(time.RFC3339), o.ClientID, o.AuthURL, o.TokenURL, o.Issuer, q(o.Scopes), q(o.Granted), c.Scheme.Name, c.Origin, c.AllowHTTP)
	sum := sha256.Sum256([]byte(part))
	if err := set(service, c.API+"#g0#0", part); err != nil {
		t.Fatal(err)
	}
	if err := set(service, c.API, fmt.Sprintf(`{"v":2,"gen":"g0","n":1,"sum":%q}`, hex.EncodeToString(sum[:]))); err != nil {
		t.Fatal(err)
	}
}

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// SPEC-016-02, 40: o mesmo esquema substitui só ele; fora de keep sai e
// volta em dropped; conjunto que cai para um volta a V 1/V 2.
func TestConjuntoPut(t *testing.T) {
	r := rastrear(t)
	a := colada("a", "api-key", "SENTINELA-A")
	e := webDe("a", "entra", "SENTINELA-E")
	if _, err := Put(a, []string{"entra"}); err != nil {
		t.Fatal(err)
	}
	if _, err := Put(e, []string{"api-key"}); err != nil {
		t.Fatal(err)
	}
	a2 := colada("a", "api-key", "SENTINELA-A2")
	if _, err := Put(a2, []string{"entra"}); err != nil {
		t.Fatal(err)
	}
	got := porEsquema(t, "a")
	igual(t, got["api-key"], a2)
	igual(t, got["entra"], e)

	// UpdateScheme mexe só na pedida.
	_, err := UpdateScheme(context.Background(), "a", "entra", func(c *credential.Credential) (*credential.Credential, error) {
		n := *c
		n.Value = "SENTINELA-E2"
		return &n, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	got = porEsquema(t, "a")
	igual(t, got["api-key"], a2)
	if got["entra"].Value != "SENTINELA-E2" || got["entra"].OAuth == nil {
		t.Error("UpdateScheme não gravou a renovada")
	}

	// Login em C, que não vai junto de nenhum: as outras saem.
	c := colada("a", "c", "SENTINELA-C")
	dropped, err := Put(c, []string{"x"})
	slices.Sort(dropped)
	if err != nil || strings.Join(dropped, ",") != "api-key,entra" {
		t.Fatalf("dropped %v, %v", dropped, err)
	}
	if h := cabeca(t, "a"); h.V != 0 {
		t.Errorf("conjunto de um não voltou a V 1: %d", h.V)
	}
	if l := r.lista(); strings.Join(l, ",") != "a" {
		t.Errorf("restos ao voltar a V 1 (gen em #pending?): %v", l)
	}
	if got, _ := Load("a"); got == nil || got.Value != c.Value {
		t.Error("Load do conjunto de um")
	}
}

// SPEC-016-34: gravação do conjunto que falha em cada passo deixa o
// anterior inteiro ou o novo inteiro, nunca uma mistura.
func TestConjuntoInterrompido(t *testing.T) {
	r := rastrear(t)
	a := colada("a", "api-key", "SENTINELA-A")
	e := webDe("a", "entra", "SENTINELA-E")
	if _, err := Put(a, []string{"entra"}); err != nil {
		t.Fatal(err)
	}
	if _, err := Put(e, []string{"api-key"}); err != nil {
		t.Fatal(err)
	}
	antes := r.foto(t)
	b := colada("a", "bearer", "SENTINELA-B")
	for _, passo := range []func(op, u, _ string) bool{
		func(op, u, _ string) bool { return op == "set" && strings.HasSuffix(u, "#0") }, // partes
		func(op, u, _ string) bool { return op == "set" && u == "a" },                   // principal
	} {
		r.setFalha(passo)
		if _, err := Put(b, []string{"api-key", "entra"}); err == nil {
			t.Fatal("Put deveria falhar")
		}
		r.setFalha(nil)
		if d := r.foto(t); !mapsEqual(d, antes) {
			t.Errorf("falha deixou mudança: %v", r.lista())
		}
		got := porEsquema(t, "a")
		if len(got) != 2 || got["api-key"].Value != a.Value || got["entra"].Value != e.Value {
			t.Error("o conjunto anterior não ficou inteiro")
		}
	}
	// Limpeza das partes antigas falha: vale o novo inteiro, resto em #pending.
	r.setFalha(func(op, u, _ string) bool {
		return op == "del" && strings.Contains(u, "#") && !strings.HasSuffix(u, "#pending")
	})
	if _, err := Put(b, []string{"api-key", "entra"}); !errors.Is(err, ErrLeftover) {
		t.Fatalf("limpeza: %v", err)
	}
	r.setFalha(nil)
	if got := porEsquema(t, "a"); len(got) != 3 {
		t.Errorf("o novo não vale inteiro: %d", len(got))
	}
	h := cabeca(t, "a")
	if p, _ := keyring.Get(service, pendingUser("a")); !strings.Contains(p, h.Gen) {
		t.Errorf("#pending sem a gen do V 3 depois da limpeza: %q", p)
	}
	if _, err := Delete("a"); err != nil {
		t.Fatal(err)
	}
	if l := r.lista(); len(l) != 0 {
		t.Errorf("Delete deixou %v", l)
	}
}

// Ponto (a) do seguranca no PR #112: principal V 3 com soma ruim e login
// que substitui (sem esquema que vá junto, Save): não sobra parte com
// segredo do conjunto antigo.
func TestConjuntoSomaRuimSubstituida(t *testing.T) {
	r := rastrear(t)
	if err := Save(colada("a", "api-key", "SENTINELA-A")); err != nil {
		t.Fatal(err)
	}
	if _, err := Put(colada("a", "bearer", "SENTINELA-B"), []string{"api-key"}); err != nil {
		t.Fatal(err)
	}
	h := cabeca(t, "a")
	if h.V != 3 {
		t.Fatalf("formato %d", h.V)
	}
	ruim := fmt.Sprintf(`{"v":3,"gen":%q,"n":%d,"sum":"00"}`, h.Gen, h.N)
	if err := set(service, "a", ruim); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadAll("a"); !Illegible(err) {
		t.Fatalf("soma ruim devia ser ilegível: %v", err)
	}
	nova := colada("a", "dup1", "SENTINELA-NOVA")
	if err := Save(nova); err != nil {
		t.Fatal(err)
	}
	all, err := LoadAll("a")
	if err != nil || len(all) != 1 {
		t.Fatalf("LoadAll: %v %d", err, len(all))
	}
	igual(t, all[0], nova)
	for u, v := range r.foto(t) {
		if strings.Contains(v, "SENTINELA-A") || strings.Contains(v, "SENTINELA-B") || strings.Contains(u, h.Gen) {
			t.Errorf("sobrou %s do conjunto antigo", u)
		}
	}
}

// Ressalva 3: erro de leitura não vira conjunto vazio; ilegível manda o
// logout; nada é gravado.
func TestConjuntoLeituraFalha(t *testing.T) {
	r := rastrear(t)
	a := webDe("a", "api-key", "SENTINELA-A")
	if err := Save(a); err != nil {
		t.Fatal(err)
	}
	antes := r.foto(t)
	get = func(s, u string) (string, error) {
		if strings.HasSuffix(u, "#0") {
			return "", errors.New("falha simulada SENTINELA")
		}
		return keyring.Get(s, u)
	}
	_, err := Put(colada("a", "bearer", "SENTINELA-B"), []string{"api-key"})
	get = keyring.Get
	if !errors.Is(err, ErrUnavailable) || !strings.Contains(err.Error(), "nothing was written") || strings.Contains(err.Error(), "SENTINELA") {
		t.Errorf("leitura: %v", err)
	}
	if d := r.foto(t); !mapsEqual(d, antes) {
		t.Error("gravou com a leitura falhando")
	}
	// Ilegível (soma que não confere): recusado, com o logout.
	h := cabeca(t, "a")
	h.Sum = strings.Repeat("0", 64)
	raw, _ := json.Marshal(h)
	keyring.Set(service, "a", string(raw))
	antes = r.foto(t)
	_, err = Put(colada("a", "bearer", "SENTINELA-B"), []string{"api-key"})
	if err == nil || !strings.Contains(err.Error(), "gh openapi api logout a") || !strings.Contains(err.Error(), "nothing was written") {
		t.Errorf("ilegível: %v", err)
	}
	if d := r.foto(t); !mapsEqual(d, antes) {
		t.Error("gravou sobre o ilegível")
	}
}

// Ressalva 5: margem no login do conjunto; a renovação usa o teto cheio.
func TestConjuntoTeto(t *testing.T) {
	rastrear(t)
	a := colada("a", "api-key", "SENTINELA-A")
	if _, err := Put(a, []string{"entra"}); err != nil {
		t.Fatal(err)
	}
	grandeE := webDe("a", "entra", grande("SENTINELA-E-", 25000))
	_, err := Put(grandeE, []string{"api-key"})
	if !errors.Is(err, ErrTooBig) || !strings.Contains(err.Error(), "limit 24000") || strings.Contains(err.Error(), "SENTINELA") {
		t.Fatalf("margem: %v", err)
	}
	medio := webDe("a", "entra", grande("SENTINELA-E-", 10000))
	if _, err := Put(medio, []string{"api-key"}); err != nil {
		t.Fatal(err)
	}
	// A renovação cresce além da margem e ainda grava.
	_, err = UpdateScheme(context.Background(), "a", "entra", func(c *credential.Credential) (*credential.Credential, error) {
		n := *c
		n.Value = grande("SENTINELA-E2-", 18000)
		return &n, nil
	})
	if err != nil {
		t.Fatalf("renovação: %v", err)
	}
	if got := porEsquema(t, "a"); len(got["entra"].Value) != 18000 || got["api-key"].Value != a.Value {
		t.Error("renovação grande não gravou")
	}
}

// Ressalva 6: o binário anterior (que só acha a gen com V 2) apaga, no
// login ou logout dele, as gens de #pending e o principal: nada de V 3
// fica no chaveiro.
func TestConjuntoBinarioAnterior(t *testing.T) {
	for _, op := range []string{"save", "delete"} {
		r := rastrear(t)
		if _, err := Put(colada("a", "api-key", "SENTINELA-A"), []string{"entra"}); err != nil {
			t.Fatal(err)
		}
		if _, err := Put(webDe("a", "entra", "SENTINELA-E"), []string{"api-key"}); err != nil {
			t.Fatal(err)
		}
		// O que o binário anterior faz: state (V 3 não é V 2: sem gen), limpa
		// as gens de #pending e grava V 1 ou apaga o principal.
		p, _ := keyring.Get(service, pendingUser("a"))
		for _, g := range strings.Split(p, ",") {
			if g != "" {
				dropParts("a", g)
			}
		}
		remove(pendingUser("a"))
		if op == "save" {
			put("a", `{"v":1,"token":"SENTINELA-ANTIGO","scheme":"api-key","origin":"https://and.example:443"}`)
		} else {
			remove("a")
		}
		for _, u := range r.lista() {
			if u != "a" {
				t.Errorf("%s: sobrou %s", op, u)
			}
		}
	}
}
