package keystore

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/cli/go-gh/v2/pkg/config"
	"github.com/zalando/go-keyring"
)

// rastro troca set, get e del por versões que passam pelo mock da
// go-keyring (nunca o chaveiro real), anotam os itens que existem e podem
// aplicar o limite de um sistema ou falhar uma operação.
type rastro struct {
	mu    sync.Mutex
	itens map[string]bool
	limit func(user, pass string) bool     // true = grande demais
	falha func(op, user, pass string) bool // true = a operação falha
	mudo  func(op, user string) bool       // true = devolve nil sem fazer nada
}

func rastrear(t *testing.T) *rastro {
	t.Helper()
	mock(t)
	r := &rastro{itens: map[string]bool{}}
	set = func(s, u, p string) error {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.limit != nil && r.limit(u, p) {
			return keyring.ErrSetDataTooBig
		}
		if r.falha != nil && r.falha("set", u, p) {
			return errors.New("falha simulada")
		}
		if r.mudo != nil && r.mudo("set", u) {
			return nil
		}
		if err := keyring.Set(s, u, p); err != nil {
			return err
		}
		r.itens[u] = true
		return nil
	}
	del = func(s, u string) error {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.falha != nil && r.falha("del", u, "") {
			return errors.New("falha simulada")
		}
		if r.mudo != nil && r.itens[u] && r.mudo("del", u) {
			return nil
		}
		err := keyring.Delete(s, u)
		if err == nil {
			delete(r.itens, u)
		}
		return err
	}
	t.Cleanup(func() { set, get, del = keyring.Set, keyring.Get, keyring.Delete })
	return r
}

func (r *rastro) lista() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for u := range r.itens {
		out = append(out, u)
	}
	sort.Strings(out)
	return out
}

func (r *rastro) setFalha(f func(op, user, pass string) bool) {
	r.mu.Lock()
	r.falha = f
	r.mu.Unlock()
}

// Limites copiados da go-keyring v0.2.8: Windows recusa senha acima de 2560
// bytes (keyring_windows.go); macOS recusa o comando do security acima de
// 4096 bytes, com a senha em base64 (keyring_darwin.go; aqui sempre entre
// aspas, o caso maior).
func limiteWindows(_, p string) bool { return len(p) > 2560 }
func limiteMac(u, p string) bool {
	cmd := fmt.Sprintf("add-generic-password -U -s '%s' -a '%s' -w '%s'\n", service, u, "go-keyring-base64:"+base64.StdEncoding.EncodeToString([]byte(p)))
	return len(cmd) > 4096
}

func webCred(api, access, refresh string) credential.Credential {
	return credential.Credential{API: api, Value: access, Source: "login", Scheme: credential.Scheme{Name: "entra"},
		Origin: "https://graph.example.com:443",
		OAuth: &credential.OAuth{ClientID: "cliente-1", AuthURL: "https://login.example.com/authorize", TokenURL: "https://login.example.com/token",
			Issuer: "https://login.example.com", Scopes: []string{"a", "offline_access"}, Granted: []string{"a"},
			Refresh: refresh, Expiry: time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)}}
}

func cabeca(t *testing.T, api string) head {
	t.Helper()
	h, _, err := state(api)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// semApagarPartes falha ao apagar as partes dos logins (não o #pending); só
// as de gen, se dada.
func semApagarPartes(gen string) func(op, user, pass string) bool {
	return func(op, u, _ string) bool {
		return op == "del" && strings.Contains(u, "#"+gen) && !strings.HasSuffix(u, "#pending")
	}
}

// soDe exige que o chaveiro só tenha os itens do login atual da API.
func (r *rastro) soDe(t *testing.T, api string) {
	t.Helper()
	h := cabeca(t, api)
	want := []string{api}
	for i := 0; i < h.N; i++ {
		want = append(want, partUser(api, h.Gen, i))
	}
	sort.Strings(want)
	if l := r.lista(); strings.Join(l, ",") != strings.Join(want, ",") {
		t.Errorf("chaveiro com %v, esperava %v", l, want)
	}
}

func grande(prefixo string, n int) string { return prefixo + strings.Repeat("x", n-len(prefixo)) }

// mesmo compara a credencial lida com a gravada.
func mesmo(t *testing.T, got *credential.Credential, want credential.Credential) {
	t.Helper()
	if got == nil || got.OAuth == nil || want.OAuth == nil {
		t.Fatalf("lida: %v", got != nil)
	}
	g, w := *got.OAuth, *want.OAuth
	if got.Value != want.Value || got.Scheme.Name != want.Scheme.Name || got.Origin != want.Origin || got.AllowHTTP != want.AllowHTTP ||
		g.ClientID != w.ClientID || g.AuthURL != w.AuthURL || g.TokenURL != w.TokenURL || g.Issuer != w.Issuer ||
		strings.Join(g.Scopes, " ") != strings.Join(w.Scopes, " ") || strings.Join(g.Granted, " ") != strings.Join(w.Granted, " ") ||
		g.Refresh != w.Refresh || !g.Expiry.Equal(w.Expiry) || g.Refused != w.Refused {
		t.Errorf("credencial lida difere da gravada (campos sem valor de token: client_id %q, escopos %v)", g.ClientID, g.Scopes)
	}
}

// T02: 8 KiB de acesso e 4 KiB de renovação cabem com os limites de item do
// Windows e do macOS simulados (SPEC-008-20).
func TestWebTokensGrandesComLimites(t *testing.T) {
	for nome, limite := range map[string]func(string, string) bool{"windows": limiteWindows, "macos": limiteMac} {
		t.Run(nome, func(t *testing.T) {
			r := rastrear(t)
			r.limit = limite
			c := webCred("graph", grande("SENTINELA-ACESSO-", 8192), grande("SENTINELA-RENOVACAO-", 4096))
			if err := Save(c); err != nil {
				t.Fatal(err)
			}
			got, err := Load("graph")
			if err != nil {
				t.Fatal(err)
			}
			mesmo(t, got, c)
			if n := len(r.lista()); n < 8 {
				t.Errorf("%d itens: esperava várias partes", n)
			}
			// O colado grande segue num item só: o erro diz tamanho, não indisponível.
			err = Save(credential.Credential{API: "colado", Value: grande("SENTINELA-", 3000)})
			if !errors.Is(err, ErrTooBig) || errors.Is(err, ErrUnavailable) || strings.Contains(err.Error(), "SENTINELA") {
				t.Errorf("colado grande: %v", err)
			}
		})
	}
}

// T02: acima do teto, nada é gravado e o erro diz o tamanho (SPEC-008-21).
func TestWebAcimaDoTeto(t *testing.T) {
	r := rastrear(t)
	c := webCred("graph", grande("SENTINELA-ACESSO-", partSize*maxParts), "r")
	err := Save(c)
	if !errors.Is(err, ErrTooBig) || !strings.Contains(err.Error(), "bytes; limit 32000") || !strings.Contains(err.Error(), "nothing was written") || strings.Contains(err.Error(), "SENTINELA") {
		t.Errorf("teto: %v", err)
	}
	if l := r.lista(); len(l) != 0 {
		t.Errorf("gravou itens: %v", l)
	}
}

// T02: gravação interrompida deixa a anterior inteira ou a nova inteira,
// nunca uma mistura, e o resto sai na gravação seguinte (SPEC-008-21).
func TestWebGravacaoInterrompida(t *testing.T) {
	r := rastrear(t)
	a := webCred("graph", grande("SENTINELA-A-", 5000), "ra")
	if err := Save(a); err != nil {
		t.Fatal(err)
	}
	itensA := r.lista()
	b := webCred("graph", grande("SENTINELA-B-", 5000), "rb")

	// Passo 2: falha na segunda parte.
	r.setFalha(func(op, u, _ string) bool {
		return op == "set" && strings.HasSuffix(u, "#1") && !strings.Contains(u, "pending")
	})
	if err := Save(b); err == nil {
		t.Fatal("Save deveria falhar")
	}
	got, err := Load("graph")
	if err != nil {
		t.Fatal(err)
	}
	mesmo(t, got, a)
	if l := r.lista(); strings.Join(l, ",") != strings.Join(itensA, ",") {
		t.Errorf("passo 2 deixou resto: %v (antes %v)", l, itensA)
	}

	// Passo 3: falha no item principal.
	r.setFalha(func(op, u, _ string) bool { return op == "set" && u == "graph" })
	if err := Save(b); err == nil {
		t.Fatal("Save deveria falhar")
	}
	if got, _ := Load("graph"); got == nil || got.Value != a.Value {
		t.Error("passo 3: a anterior não ficou")
	}
	if l := r.lista(); strings.Join(l, ",") != strings.Join(itensA, ",") {
		t.Errorf("passo 3 deixou resto: %v", l)
	}

	// Passo 4: falha ao apagar as partes antigas: vale a nova, inteira.
	r.setFalha(func(op, u, _ string) bool {
		return op == "del" && strings.Contains(u, "#") && !strings.HasSuffix(u, "#pending")
	})
	if err := Save(b); !errors.Is(err, ErrLeftover) || !strings.Contains(err.Error(), "saved and is in effect") {
		t.Fatalf("passo 4: %v", err)
	}
	if got, _ := Load("graph"); got == nil || got.Value != b.Value {
		t.Error("passo 4: a nova não vale")
	}
	r.setFalha(nil)
	c := webCred("graph", "SENTINELA-C", "rc")
	if err := Save(c); err != nil {
		t.Fatal(err)
	}
	h := cabeca(t, "graph")
	want := []string{"graph", partUser("graph", h.Gen, 0)}
	if l := r.lista(); strings.Join(l, ",") != strings.Join(want, ",") {
		t.Errorf("resto não saiu na gravação seguinte: %v", l)
	}
}

// T02: parte de outro login, faltando ou alterada dá ilegível.
func TestWebMisturaIlegivel(t *testing.T) {
	r := rastrear(t)
	_ = r
	if err := Save(webCred("graph", grande("SENTINELA-A-", 5000), "ra")); err != nil {
		t.Fatal(err)
	}
	h := cabeca(t, "graph")
	keyring.Set(service, partUser("graph", h.Gen, 1), strings.Repeat("y", partSize))
	if _, err := Load("graph"); err == nil || !strings.Contains(err.Error(), "unreadable; log in again") {
		t.Errorf("parte trocada: %v", err)
	}
	keyring.Delete(service, partUser("graph", h.Gen, 1))
	if _, err := Load("graph"); err == nil || !strings.Contains(err.Error(), "unreadable") {
		t.Errorf("parte faltando: %v", err)
	}
	// Principal apontando para outra gen: nunca junta partes de duas.
	keyring.Set(service, "graph", `{"v":2,"gen":"outra","n":1,"sum":"00"}`)
	if _, err := Load("graph"); err == nil || !strings.Contains(err.Error(), "unreadable") {
		t.Errorf("outra gen: %v", err)
	}
}

// T02: colado, navegador, colado, navegador: o chaveiro só tem os itens do
// login atual; Delete apaga tudo e não toca outra API (SPEC-008-22, 35).
func TestWebSubstituiEApaga(t *testing.T) {
	r := rastrear(t)
	colado := credential.Credential{API: "graph", Value: "SENTINELA-COLADO", Origin: "https://graph.example.com:443"}
	outra := credential.Credential{API: "outra", Value: "SENTINELA-OUTRA", Origin: "https://o:443"}
	if err := Save(outra); err != nil {
		t.Fatal(err)
	}
	web := webCred("graph", grande("SENTINELA-W-", 4500), "rw")
	for i, c := range []credential.Credential{colado, web, colado, web} {
		if err := Save(c); err != nil {
			t.Fatal(err)
		}
		want := []string{"graph", "outra"}
		if c.OAuth != nil {
			h := cabeca(t, "graph")
			for j := 0; j < h.N; j++ {
				want = append(want, partUser("graph", h.Gen, j))
			}
			sort.Strings(want)
		}
		if l := r.lista(); strings.Join(l, ",") != strings.Join(want, ",") {
			t.Errorf("passo %d: %v, esperava %v", i, l, want)
		}
		got, err := Load("graph")
		if err != nil || got.Value != c.Value || (got.OAuth != nil) != (c.OAuth != nil) {
			t.Errorf("passo %d: Load %v", i, err)
		}
	}
	// Resto de gravação interrompida também sai no Delete.
	keyring.Set(service, pendingUser("graph"), "velha")
	r.itens[pendingUser("graph")] = true
	keyring.Set(service, partUser("graph", "velha", 0), "x")
	r.itens[partUser("graph", "velha", 0)] = true
	if had, err := Delete("graph"); !had || err != nil {
		t.Fatalf("Delete: %v %v", had, err)
	}
	if l := r.lista(); strings.Join(l, ",") != "outra" {
		t.Errorf("Delete deixou: %v", l)
	}
	if got, _ := Load("outra"); got == nil || got.Value != outra.Value {
		t.Error("Delete tocou outra API")
	}
}

// T02: nenhum arquivo da configuração (travas inclusive) tem token (SPEC-008-19).
func TestWebNenhumArquivoComToken(t *testing.T) {
	rastrear(t)
	if err := Save(webCred("graph", "SENTINELA-ACESSO-arq", "SENTINELA-RENOVACAO-arq")); err != nil {
		t.Fatal(err)
	}
	filepath.WalkDir(config.ConfigDir(), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if b, _ := os.ReadFile(p); strings.Contains(string(b), "SENTINELA") {
				t.Errorf("%s tem token", p)
			}
		}
		return nil
	})
}

// SPEC-008-42: restos que não saem recusam o login novo antes de gravar, colado
// ou pelo navegador; a credencial anterior segue inteira e nada se perde.
func TestLoginRecusadoComRestos(t *testing.T) {
	r := rastrear(t)
	a, b := webCred("graph", grande("SENTINELA-A-", 5000), "ra"), webCred("graph", grande("SENTINELA-B-", 5000), "rb")
	if err := Save(a); err != nil {
		t.Fatal(err)
	}
	genA := cabeca(t, "graph").Gen
	r.setFalha(semApagarPartes(""))
	err := Save(b)
	if !errors.Is(err, ErrLeftover) || !strings.Contains(err.Error(), "graph#"+genA+"#0") || strings.Contains(err.Error(), "SENTINELA") {
		t.Fatalf("restos do login trocado: %v", err)
	}
	antes := r.lista()
	for _, c := range []credential.Credential{webCred("graph", "SENTINELA-C", "rc"), {API: "graph", Value: "SENTINELA-COLADO"}} {
		err := Save(c)
		if !errors.Is(err, ErrLeftover) || !strings.Contains(err.Error(), "nothing was written") || strings.Contains(err.Error(), "SENTINELA") {
			t.Errorf("com restos: %v", err)
		}
		got, _ := Load("graph")
		mesmo(t, got, b)
		if l := r.lista(); strings.Join(l, ",") != strings.Join(antes, ",") {
			t.Errorf("mudou o chaveiro: %v, antes %v", l, antes)
		}
	}
	r.setFalha(nil)
	if err := Save(webCred("graph", "SENTINELA-C", "rc")); err != nil {
		t.Fatal(err)
	}
	r.soDe(t, "graph")
}

// SPEC-008-42: colado sobre o do navegador também avisa o que sobrou.
func TestColadoSobreWebComRestos(t *testing.T) {
	r := rastrear(t)
	if err := Save(webCred("graph", grande("SENTINELA-A-", 5000), "ra")); err != nil {
		t.Fatal(err)
	}
	r.setFalha(semApagarPartes(""))
	if err := Save(credential.Credential{API: "graph", Value: "SENTINELA-COLADO"}); !errors.Is(err, ErrLeftover) || !strings.Contains(err.Error(), "saved and is in effect") {
		t.Fatalf("colado: %v", err)
	}
	if got, _ := Load("graph"); got == nil || got.Value != "SENTINELA-COLADO" {
		t.Error("o colado não vale")
	}
	r.setFalha(nil)
	if had, err := Delete("graph"); !had || err != nil || len(r.lista()) != 0 {
		t.Errorf("logout deixou %v (%v)", r.lista(), err)
	}
}

// SPEC-008-42: gravar falha e desfazer também: a anterior segue inteira e a
// parte nova que ficou é achada depois.
func TestFalhaAoDesfazer(t *testing.T) {
	r := rastrear(t)
	a := webCred("graph", grande("SENTINELA-A-", 5000), "ra")
	if err := Save(a); err != nil {
		t.Fatal(err)
	}
	r.setFalha(func(op, u, p string) bool {
		return semApagarPartes("")(op, u, p) || op == "set" && strings.HasSuffix(u, "#1")
	})
	err := Save(webCred("graph", grande("SENTINELA-B-", 5000), "rb"))
	if !errors.Is(err, ErrLeftover) || !strings.Contains(err.Error(), "was not saved") || strings.Contains(err.Error(), "SENTINELA") {
		t.Fatalf("desfazer: %v", err)
	}
	got, _ := Load("graph")
	mesmo(t, got, a)
	r.setFalha(nil)
	if had, err := Delete("graph"); !had || err != nil || len(r.lista()) != 0 {
		t.Errorf("logout deixou %v (%v)", r.lista(), err)
	}
}

// SPEC-008-42: o chaveiro grava o principal e responde com erro: o login que
// vale nunca perde as partes.
func TestPrincipalGravadoComErro(t *testing.T) {
	r := rastrear(t)
	if err := Save(webCred("graph", "SENTINELA-A", "ra")); err != nil {
		t.Fatal(err)
	}
	antes := set
	set = func(s, u, p string) error {
		err := antes(s, u, p)
		if u == "graph" {
			return errors.New("sem resposta")
		}
		return err
	}
	b := webCred("graph", "SENTINELA-B", "rb")
	if err := Save(b); err != nil {
		t.Fatal(err)
	}
	got, _ := Load("graph")
	mesmo(t, got, b)
	r.soDe(t, "graph")

	// Sem poder reler, nada é apagado, e a pessoa fica sabendo.
	gravou := false
	comErro := set
	set = func(s, u, p string) error { gravou = gravou || u == "graph"; return comErro(s, u, p) }
	get = func(s, u string) (string, error) {
		if gravou {
			return "", errors.New("sem resposta")
		}
		return keyring.Get(s, u)
	}
	c := webCred("graph", "SENTINELA-C", "rc")
	if err := Save(c); !errors.Is(err, ErrLeftover) || !strings.Contains(err.Error(), "could not confirm") {
		t.Errorf("sem reler: %v", err)
	}
	set, get = antes, keyring.Get
	got, _ = Load("graph")
	mesmo(t, got, c)
	if had, err := Delete("graph"); !had || err != nil || len(r.lista()) != 0 {
		t.Errorf("logout deixou %v (%v)", r.lista(), err)
	}
}

// SPEC-008-42: logout que não apaga uma parte falha, deixa a API sem
// credencial, e o logout seguinte limpa tudo.
func TestDeleteComRestos(t *testing.T) {
	r := rastrear(t)
	if err := Save(webCred("graph", grande("SENTINELA-A-", 5000), "ra")); err != nil {
		t.Fatal(err)
	}
	gen := cabeca(t, "graph").Gen
	r.setFalha(func(op, u, _ string) bool { return op == "del" && u == partUser("graph", gen, 1) })
	for range 2 {
		had, err := Delete("graph")
		if !had || !errors.Is(err, ErrLeftover) || !strings.Contains(err.Error(), "api logout graph") || strings.Contains(err.Error(), "SENTINELA") {
			t.Fatalf("Delete: %v %v", had, err)
		}
		if got, err := Load("graph"); got != nil || err != nil {
			t.Error("a credencial ainda vale")
		}
	}
	r.setFalha(nil)
	if had, err := Delete("graph"); !had || err != nil || len(r.lista()) != 0 {
		t.Errorf("logout seguinte deixou %v (%v)", r.lista(), err)
	}
	// Sem poder ler ou registrar os restos, nada é apagado.
	a := webCred("graph", "SENTINELA-A", "ra")
	if err := Save(a); err != nil {
		t.Fatal(err)
	}
	r.setFalha(func(op, u, _ string) bool { return op == "set" && u == pendingUser("graph") })
	if _, err := Delete("graph"); !errors.Is(err, ErrUnavailable) {
		t.Errorf("sem registrar: %v", err)
	}
	got, _ := Load("graph")
	mesmo(t, got, a)
}

// SPEC-008-43: a renovação grava o par novo mesmo com restos presos, várias
// vezes, e nenhum resto se perde.
func TestUpdateComRestos(t *testing.T) {
	r := rastrear(t)
	if err := Save(webCred("graph", grande("SENTINELA-0-", 5000), "r0")); err != nil {
		t.Fatal(err)
	}
	r.setFalha(semApagarPartes(""))
	for i := 1; i <= 3; i++ {
		next := webCred("graph", grande(fmt.Sprintf("SENTINELA-%d-", i), 5000), fmt.Sprintf("r%d", i))
		got, err := Update(t.Context(), "graph", func(*credential.Credential) (*credential.Credential, error) { return &next, nil })
		if err != nil {
			t.Fatal(err)
		}
		mesmo(t, got, next)
		got, _ = Load("graph")
		mesmo(t, got, next)
	}
	if err := Save(webCred("graph", "SENTINELA-N", "rn")); !errors.Is(err, ErrLeftover) {
		t.Errorf("login com restos da renovação: %v", err)
	}
	r.setFalha(nil)
	if err := Save(webCred("graph", "SENTINELA-N", "rn")); err != nil {
		t.Fatal(err)
	}
	r.soDe(t, "graph")
}

func (r *rastro) setMudo(f func(op, user string) bool) {
	r.mu.Lock()
	r.mudo = f
	r.mu.Unlock()
}

// SPEC-008-44: confirmação cancelada no Linux faz o chaveiro devolver nil sem
// gravar. Em qualquer item, o login falha e o anterior segue inteiro.
func TestSetSemEfeito(t *testing.T) {
	for nome, mudo := range map[string]func(op, u string) bool{
		"pending":   func(op, u string) bool { return op == "set" && u == "graph#pending" },
		"parte":     func(op, u string) bool { return op == "set" && strings.HasSuffix(u, "#1") },
		"principal": func(op, u string) bool { return op == "set" && u == "graph" },
	} {
		t.Run(nome, func(t *testing.T) {
			r := rastrear(t)
			a := webCred("graph", grande("SENTINELA-A-", 5000), "ra")
			if err := Save(a); err != nil {
				t.Fatal(err)
			}
			r.setMudo(mudo)
			if err := Save(webCred("graph", grande("SENTINELA-B-", 5000), "rb")); err == nil || strings.Contains(err.Error(), "unavailable") || !strings.Contains(err.Error(), "did not apply") {
				t.Errorf("Save: %v", err)
			}
			got, _ := Load("graph")
			mesmo(t, got, a)
			r.soDe(t, "graph")
			if nome == "principal" {
				if err := Save(credential.Credential{API: "graph", Value: "SENTINELA-COLADO"}); err == nil {
					t.Error("colado sem efeito deu sucesso")
				}
				got, _ := Load("graph")
				mesmo(t, got, a)
			}
		})
	}
}

// SPEC-008-44: remoção cancelada não vira sucesso nem tira o resto de #pending.
func TestDeleteSemEfeito(t *testing.T) {
	r := rastrear(t)
	a := webCred("graph", grande("SENTINELA-A-", 5000), "ra")
	if err := Save(a); err != nil {
		t.Fatal(err)
	}
	r.setMudo(func(op, u string) bool { return op == "del" && u == "graph" })
	if had, err := Delete("graph"); had || err == nil || errors.Is(err, ErrLeftover) {
		t.Errorf("principal: %v %v", had, err)
	}
	got, _ := Load("graph")
	mesmo(t, got, a)
	r.setMudo(func(op, u string) bool { return op == "del" && strings.HasSuffix(u, "#1") })
	if err := Save(webCred("graph", "SENTINELA-B", "rb")); !errors.Is(err, ErrLeftover) {
		t.Errorf("Save: %v", err)
	}
	if had, err := Delete("graph"); !had || !errors.Is(err, ErrLeftover) {
		t.Errorf("parte: %v %v", had, err)
	}
	r.setMudo(nil)
	if had, err := Delete("graph"); !had || err != nil || len(r.lista()) != 0 {
		t.Errorf("logout seguinte deixou %v (%v)", r.lista(), err)
	}
}

// Processo morto logo após gravar o principal: o login novo vale, e as
// partes do antigo saem depois (SPEC-008-42).
func TestMorteAposPrincipal(t *testing.T) {
	r := rastrear(t)
	if err := Save(webCred("graph", grande("SENTINELA-A-", 5000), "ra")); err != nil {
		t.Fatal(err)
	}
	b := webCred("graph", grande("SENTINELA-B-", 5000), "rb")
	grava := set
	set = func(s, u, p string) error {
		err := grava(s, u, p)
		if u == "graph" {
			panic("morte simulada")
		}
		return err
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("não morreu")
			}
		}()
		Save(b)
	}()
	set = grava
	got, _ := Load("graph")
	mesmo(t, got, b)
	if had, err := Delete("graph"); !had || err != nil || len(r.lista()) != 0 {
		t.Errorf("sobrou %v (%v)", r.lista(), err)
	}
}

// Item que o chaveiro nunca lê: login e logout param sem mudar nada e dizem
// qual item é.
func TestItemQueNaoLe(t *testing.T) {
	for _, user := range []string{"graph", "graph#pending"} {
		r := rastrear(t)
		a := webCred("graph", "SENTINELA-A", "ra")
		if err := Save(a); err != nil {
			t.Fatal(err)
		}
		get = func(s, u string) (string, error) {
			if u == user {
				return "", errors.New("falha simulada SENTINELA")
			}
			return keyring.Get(s, u)
		}
		_, derr := Delete("graph")
		for _, err := range []error{Save(webCred("graph", "SENTINELA-B", "rb")), derr} {
			if !errors.Is(err, ErrUnavailable) || !strings.Contains(err.Error(), "read the item "+user+";") || strings.Contains(err.Error(), "SENTINELA") {
				t.Errorf("%s: %v", user, err)
			}
		}
		get = keyring.Get
		got, _ := Load("graph")
		mesmo(t, got, a)
		r.soDe(t, "graph")
	}
}

// Principal que some ao ser trocado: as partes antigas ficam em #pending até
// saírem, e o erro não diz que nada mudou.
func TestPrincipalSome(t *testing.T) {
	r := rastrear(t)
	if err := Save(webCred("graph", grande("SENTINELA-A-", 5000), "ra")); err != nil {
		t.Fatal(err)
	}
	grava := set
	set = func(s, u, p string) error {
		if u == "graph" {
			del(s, u)
			return errors.New("falha simulada")
		}
		return grava(s, u, p)
	}
	err := Save(webCred("graph", "SENTINELA-B", "rb"))
	if !errors.Is(err, ErrLeftover) || strings.Contains(err.Error(), "did not change") {
		t.Errorf("Save: %v", err)
	}
	set = grava
	if had, err := Delete("graph"); !had || err != nil || len(r.lista()) != 0 {
		t.Errorf("sobrou %v (%v)", r.lista(), err)
	}
}

// Principal que sai com erro na resposta: o logout segue e limpa tudo; sem
// poder reler, não diz que nada foi apagado.
func TestDeletePrincipalComErro(t *testing.T) {
	r := rastrear(t)
	apaga := del
	for _, cego := range []bool{false, true} {
		if err := Save(webCred("graph", "SENTINELA-A", "ra")); err != nil {
			t.Fatal(err)
		}
		saiu := false
		del = func(s, u string) error {
			err := apaga(s, u)
			if u == "graph" {
				saiu = true
				return errors.New("sem resposta")
			}
			return err
		}
		get = func(s, u string) (string, error) {
			if cego && saiu {
				return "", errors.New("sem resposta")
			}
			return keyring.Get(s, u)
		}
		had, err := Delete("graph")
		if cego && !errors.Is(err, ErrLeftover) || !cego && (!had || err != nil) {
			t.Errorf("cego %v: %v %v", cego, had, err)
		}
		del, get = apaga, keyring.Get
		if cego {
			Delete("graph")
		}
		if l := r.lista(); len(l) != 0 {
			t.Errorf("cego %v deixou %v", cego, l)
		}
	}
}

// #pending adulterado: nunca apaga o login que vale nem leva caractere de
// controle ao terminal.
func TestPendingAdulterado(t *testing.T) {
	r := rastrear(t)
	a := webCred("graph", grande("SENTINELA-A-", 5000), "ra")
	if err := Save(a); err != nil {
		t.Fatal(err)
	}
	ruim := "x\x1b[2J\n"
	if err := set(service, pendingUser("graph"), ",,"+cabeca(t, "graph").Gen+","+ruim); err != nil {
		t.Fatal(err)
	}
	r.setFalha(func(op, u, _ string) bool { return op == "del" && strings.Contains(u, "x\x1b") })
	err := Save(webCred("graph", "SENTINELA-B", "rb"))
	if !errors.Is(err, ErrLeftover) || strings.ContainsAny(err.Error(), "\x1b\n") {
		t.Errorf("Save: %q", err)
	}
	got, _ := Load("graph")
	mesmo(t, got, a)
	r.setFalha(nil)
	b := webCred("graph", "SENTINELA-B", "rb")
	if err := Save(b); err != nil {
		t.Fatal(err)
	}
	r.soDe(t, "graph")
}

// SPEC-008-43: #pending que não se lê impede a renovação antes de falar com o
// provedor, que invalidaria o par gravado.
func TestUpdateSemLerPending(t *testing.T) {
	rastrear(t)
	a := webCred("graph", "SENTINELA-A", "ra")
	if err := Save(a); err != nil {
		t.Fatal(err)
	}
	get = func(s, u string) (string, error) {
		if u == pendingUser("graph") {
			return "", errors.New("falha simulada")
		}
		return keyring.Get(s, u)
	}
	_, err := Update(t.Context(), "graph", func(cur *credential.Credential) (*credential.Credential, error) {
		t.Error("renovou sem poder gravar")
		return cur, nil
	})
	if !errors.Is(err, ErrUnavailable) || !strings.Contains(err.Error(), "graph#pending") {
		t.Errorf("Update: %v", err)
	}
	got, _ := Load("graph")
	mesmo(t, got, a)
}
