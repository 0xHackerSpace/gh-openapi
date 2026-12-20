// Package keystore guarda a credencial de cada API registrada no chaveiro
// do sistema e resolve a credencial efetiva (variável de ambiente, senão
// chaveiro). É a única parte que toca o chaveiro e o ambiente. Nada vai para
// arquivo; erros nunca citam o valor.
package keystore

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/0xHackerSpace/gh-openapi/internal/registry"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/zalando/go-keyring"
)

// service é o serviço dos itens no chaveiro; o usuário é o nome da API.
const service = "gh-openapi"

// set, get e del são o chaveiro; os testes os trocam para simular os
// limites de tamanho de cada sistema (sempre sobre keyring.MockInit).
var (
	set = keyring.Set
	get = keyring.Get
	del = keyring.Delete
)

// ErrUnavailable marca chaveiro do sistema indisponível.
var ErrUnavailable = errors.New("chaveiro do sistema indisponível")

// ErrTooBig marca credencial maior que um item do chaveiro aceita.
var ErrTooBig = errors.New("credencial grande demais para o chaveiro do sistema")

// unavailable tem texto fixo: o erro da biblioteca só fica como causa, para
// nunca aparecer numa mensagem.
type unavailable struct{ cause error }

func (u *unavailable) Error() string   { return ErrUnavailable.Error() }
func (u *unavailable) Unwrap() []error { return []error{ErrUnavailable, u.cause} }

func wrap(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, keyring.ErrSetDataTooBig):
		return ErrTooBig
	}
	return &unavailable{cause: err}
}

// item é o segredo guardado: valor e vínculo vão e voltam juntos. V 1 é o
// token colado, num item só.
type item struct {
	V         int    `json:"v"`
	Token     string `json:"token"`
	Scheme    string `json:"scheme"`
	Origin    string `json:"origin"`
	AllowHTTP bool   `json:"allow_http"`
}

// Login pelo navegador (V 2, SPEC-008 decisão 4): o item principal (usuário
// <api>) só aponta para as partes, sem segredo; as partes (<api>#<gen>#<i>)
// levam o JSON de web em pedaços de partSize bytes, que cabem no limite de
// item do Windows (2560) e do macOS (comando de 4096). A gen nova é gravada
// inteira antes do principal apontar para ela: a leitura nunca mistura dois
// logins. <api>#pending guarda a gen em gravação, para os restos de uma
// gravação interrompida serem achados (a go-keyring não lista itens).
const (
	partSize = 2000
	maxParts = 16
)

type head struct {
	V   int    `json:"v"`
	Gen string `json:"gen"`
	N   int    `json:"n"`
	Sum string `json:"sum"`
}

type web struct {
	Token     string    `json:"token"`
	Refresh   string    `json:"refresh,omitempty"`
	Expiry    time.Time `json:"expiry,omitzero"`
	ClientID  string    `json:"client_id"`
	AuthURL   string    `json:"auth_url"`
	TokenURL  string    `json:"token_url"`
	Issuer    string    `json:"issuer,omitempty"`
	Scopes    []string  `json:"scopes"`
	Granted   []string  `json:"granted"`
	Refused   bool      `json:"refused,omitempty"`
	Scheme    string    `json:"scheme"`
	Origin    string    `json:"origin"`
	AllowHTTP bool      `json:"allow_http"`
}

func partUser(api, gen string, i int) string { return fmt.Sprintf("%s#%s#%d", api, gen, i) }
func pendingUser(api string) string          { return api + "#pending" }

func illegible(api string) error {
	return fmt.Errorf("item do chaveiro ilegível; refaça o login (gh openapi api login %s)", api)
}

// Save grava (ou substitui) a credencial da API, sob a trava da API.
func Save(c credential.Credential) error {
	unlock, err := Lock(context.Background(), c.API)
	if err != nil {
		return err
	}
	defer unlock()
	return save(c)
}

// save grava sem a trava; quem chama já a tem.
func save(c credential.Credential) error {
	old := readHead(c.API)
	dropPending(c.API, old.Gen) // restos de uma gravação interrompida
	if c.OAuth == nil {
		data, err := json.Marshal(item{V: 1, Token: c.Value, Scheme: c.Scheme.Name, Origin: c.Origin, AllowHTTP: c.AllowHTTP})
		if err != nil {
			return err
		}
		if err := set(service, c.API, string(data)); err != nil {
			return wrap(err)
		}
		retire(c.API, old) // login colado sobre o do navegador: nada sobra (SPEC-008-22)
		return nil
	}
	o := c.OAuth
	data, err := json.Marshal(web{Token: c.Value, Refresh: o.Refresh, Expiry: o.Expiry, ClientID: o.ClientID,
		AuthURL: o.AuthURL, TokenURL: o.TokenURL, Issuer: o.Issuer, Scopes: o.Scopes, Granted: o.Granted,
		Refused: o.Refused, Scheme: c.Scheme.Name, Origin: c.Origin, AllowHTTP: c.AllowHTTP})
	if err != nil {
		return err
	}
	if len(data) > partSize*maxParts {
		return fmt.Errorf("%w: credencial do login pelo navegador grande demais para o chaveiro (%d bytes; limite %d); nada foi gravado", ErrTooBig, len(data), partSize*maxParts)
	}
	var g [8]byte
	if _, err := rand.Read(g[:]); err != nil {
		return err
	}
	h := head{V: 2, Gen: hex.EncodeToString(g[:]), N: (len(data) + partSize - 1) / partSize}
	sum := sha256.Sum256(data)
	h.Sum = hex.EncodeToString(sum[:])
	if err := set(service, pendingUser(c.API), h.Gen); err != nil {
		return wrap(err)
	}
	fail := func(err error) error {
		dropParts(c.API, h)
		del(service, pendingUser(c.API))
		return wrap(err)
	}
	for i := 0; i < h.N; i++ {
		if err := set(service, partUser(c.API, h.Gen, i), string(data[i*partSize:min(len(data), (i+1)*partSize)])); err != nil {
			return fail(err)
		}
	}
	hd, _ := json.Marshal(h)
	if err := set(service, c.API, string(hd)); err != nil {
		return fail(err)
	}
	// Daqui em diante a credencial nova já vale.
	retire(c.API, old)
	return nil
}

// readHead lê o item principal como V 2; vazio se não for.
func readHead(api string) head {
	var h head
	if s, err := get(service, api); err == nil && json.Unmarshal([]byte(s), &h) == nil && h.V == 2 {
		return h
	}
	return head{}
}

// dropParts apaga as partes da gen de h (todas as posições possíveis) e
// diz se nenhuma ficou.
func dropParts(api string, h head) bool {
	ok := true
	for i := 0; h.Gen != "" && i < maxParts; i++ {
		if err := del(service, partUser(api, h.Gen, i)); err != nil && !errors.Is(err, keyring.ErrNotFound) {
			ok = false
		}
	}
	return ok
}

// retire apaga as partes do login anterior; #pending aponta para elas até
// sumirem todas, para o resto sair na gravação seguinte, no logout ou no
// api remove.
func retire(api string, h head) {
	if h.Gen != "" {
		set(service, pendingUser(api), h.Gen)
		if !dropParts(api, h) {
			return
		}
	}
	del(service, pendingUser(api))
}

// dropPending apaga as partes da gen em #pending, salvo keep, e o #pending.
func dropPending(api, keep string) {
	gen, err := get(service, pendingUser(api))
	if err != nil {
		return
	}
	if gen != keep && !dropParts(api, head{Gen: gen}) {
		return
	}
	del(service, pendingUser(api))
}

// Load lê a credencial gravada da API; nil, nil quando não há. O esquema
// volta só com o nome: o envio vem da spec atual (Effective).
func Load(api string) (*credential.Credential, error) {
	s, err := get(service, api)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, wrap(err)
	}
	var h head
	if json.Unmarshal([]byte(s), &h) == nil && h.V == 2 {
		return loadWeb(api, h)
	}
	var it item
	if json.Unmarshal([]byte(s), &it) != nil || it.V != 1 || it.Token == "" {
		return nil, illegible(api)
	}
	return &credential.Credential{API: api, Value: it.Token, Source: "login",
		Scheme: credential.Scheme{Name: it.Scheme}, Origin: it.Origin, AllowHTTP: it.AllowHTTP}, nil
}

// loadWeb junta as partes da gen de h e confere quantidade e soma: parte
// faltando ou de outro login dá ilegível, nunca uma mistura.
func loadWeb(api string, h head) (*credential.Credential, error) {
	if h.Gen == "" || h.N < 1 || h.N > maxParts {
		return nil, illegible(api)
	}
	var b strings.Builder
	for i := 0; i < h.N; i++ {
		p, err := get(service, partUser(api, h.Gen, i))
		if errors.Is(err, keyring.ErrNotFound) {
			return nil, illegible(api)
		}
		if err != nil {
			return nil, wrap(err)
		}
		b.WriteString(p)
	}
	data := []byte(b.String())
	sum := sha256.Sum256(data)
	var w web
	if hex.EncodeToString(sum[:]) != h.Sum || json.Unmarshal(data, &w) != nil || w.Token == "" {
		return nil, illegible(api)
	}
	return &credential.Credential{API: api, Value: w.Token, Source: "login",
		Scheme: credential.Scheme{Name: w.Scheme}, Origin: w.Origin, AllowHTTP: w.AllowHTTP,
		OAuth: &credential.OAuth{ClientID: w.ClientID, AuthURL: w.AuthURL, TokenURL: w.TokenURL, Issuer: w.Issuer,
			Scopes: w.Scopes, Granted: w.Granted, Refresh: w.Refresh, Expiry: w.Expiry, Refused: w.Refused}}, nil
}

// Delete apaga tudo o que o login gravou para a API (item principal,
// partes e restos de gravação interrompida), sob a trava, e diz se havia
// credencial.
func Delete(api string) (bool, error) {
	unlock, err := Lock(context.Background(), api)
	if err != nil {
		return false, err
	}
	defer unlock()
	h := readHead(api)
	err = del(service, api)
	if errors.Is(err, keyring.ErrNotFound) {
		dropPending(api, "")
		return false, nil
	}
	if err != nil {
		return false, wrap(err)
	}
	dropParts(api, h)
	dropPending(api, "")
	return true, nil
}

// Update relê a credencial da API sob a trava e passa a fn; o que fn
// devolver (não nil) é gravado antes de Update voltar. Devolve a
// credencial que ficou e o erro de fn. Serve à renovação: outro processo
// pode ter renovado antes (SPEC-008-29).
func Update(ctx context.Context, api string, fn func(cur *credential.Credential) (*credential.Credential, error)) (*credential.Credential, error) {
	unlock, err := Lock(ctx, api)
	if err != nil {
		return nil, err
	}
	defer unlock()
	cur, err := Load(api)
	if err != nil {
		return nil, err
	}
	next, ferr := fn(cur)
	if next != nil {
		if err := save(*next); err != nil {
			return cur, err
		}
		cur = next
	}
	return cur, ferr
}

// Probe diz se o chaveiro responde, sem gravar nada: lê um item que não
// pode existir (nome de API nunca começa com hífen).
func Probe() error {
	_, err := get(service, "-probe")
	if err == nil || errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return wrap(err)
}

// Status é o que api status mostra além da credencial efetiva.
type Status struct {
	Stored        *credential.Credential // item do chaveiro, se houver
	Ignored       bool                   // o item existe, mas a variável vale
	Unavailable   bool                   // chaveiro indisponível
	SchemeMissing bool                   // o esquema gravado não é mais enviável pela spec
	Current       string                 // origem atual do endereço base
}

// Env lê a variável da API; vazia conta como ausente.
func Env(api string) string {
	return os.Getenv(credential.EnvName(api))
}

// Effective resolve a credencial de uma API registrada (decisão 4): a
// variável não vazia vale, presa à origem atual, com o primeiro esquema
// enviável e sem http fora de loopback; senão o item do chaveiro; senão
// nil. Chaveiro indisponível sem variável dá nil sem erro.
func Effective(e *registry.Entry, doc *openapi3.T) (*credential.Credential, Status, error) {
	st := Status{Current: credential.OriginOf(e.Base)}
	sendable, _ := credential.Schemes(doc)
	stored, err := Load(e.Name)
	switch {
	case errors.Is(err, ErrUnavailable):
		st.Unavailable = true
	case err != nil:
		return nil, st, err
	}
	st.Stored = stored

	if v := Env(e.Name); v != "" {
		st.Ignored = stored != nil
		if len(sendable) == 0 {
			return nil, st, nil
		}
		return &credential.Credential{API: e.Name, Value: v, Source: "env", Scheme: sendable[0], Origin: st.Current}, st, nil
	}
	if stored == nil {
		return nil, st, nil
	}
	for _, s := range sendable {
		if s.Name == stored.Scheme.Name {
			c := *stored
			c.Scheme = s
			return &c, st, nil
		}
	}
	st.SchemeMissing = true
	return nil, st, nil
}
