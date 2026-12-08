// Package keystore guarda a credencial de cada API registrada no chaveiro
// do sistema e resolve a credencial efetiva (variável de ambiente, senão
// chaveiro). É a única parte que toca o chaveiro e o ambiente. Nada vai para
// arquivo; erros nunca citam o valor.
package keystore

import (
	"encoding/json"
	"errors"
	"os"

	"github.com/IanOliv/gh-openapi/internal/credential"
	"github.com/IanOliv/gh-openapi/internal/registry"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/zalando/go-keyring"
)

// service é o serviço dos itens no chaveiro; o usuário é o nome da API.
const service = "gh-openapi"

// ErrUnavailable marca chaveiro do sistema indisponível.
var ErrUnavailable = errors.New("chaveiro do sistema indisponível")

// unavailable tem texto fixo: o erro da biblioteca só fica como causa, para
// nunca aparecer numa mensagem.
type unavailable struct{ cause error }

func (u *unavailable) Error() string   { return ErrUnavailable.Error() }
func (u *unavailable) Unwrap() []error { return []error{ErrUnavailable, u.cause} }

func wrap(err error) error {
	if err == nil {
		return nil
	}
	return &unavailable{cause: err}
}

// item é o segredo guardado: valor e vínculo vão e voltam juntos.
type item struct {
	V         int    `json:"v"`
	Token     string `json:"token"`
	Scheme    string `json:"scheme"`
	Origin    string `json:"origin"`
	AllowHTTP bool   `json:"allow_http"`
}

// Save grava (ou substitui) a credencial da API.
func Save(c credential.Credential) error {
	data, err := json.Marshal(item{V: 1, Token: c.Value, Scheme: c.Scheme.Name, Origin: c.Origin, AllowHTTP: c.AllowHTTP})
	if err != nil {
		return err
	}
	return wrap(keyring.Set(service, c.API, string(data)))
}

// Load lê a credencial gravada da API; nil, nil quando não há. O esquema
// volta só com o nome: o envio vem da spec atual (Effective).
func Load(api string) (*credential.Credential, error) {
	s, err := keyring.Get(service, api)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, wrap(err)
	}
	var it item
	if json.Unmarshal([]byte(s), &it) != nil || it.V != 1 || it.Token == "" {
		return nil, errors.New("item do chaveiro ilegível; refaça o login (gh openapi api login)")
	}
	return &credential.Credential{API: api, Value: it.Token, Source: "login",
		Scheme: credential.Scheme{Name: it.Scheme}, Origin: it.Origin, AllowHTTP: it.AllowHTTP}, nil
}

// Delete apaga a credencial da API e diz se havia uma.
func Delete(api string) (bool, error) {
	err := keyring.Delete(service, api)
	if errors.Is(err, keyring.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, wrap(err)
	}
	return true, nil
}

// Probe diz se o chaveiro responde, sem gravar nada: lê um item que não
// pode existir (nome de API nunca começa com hífen).
func Probe() error {
	_, err := keyring.Get(service, "-probe")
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
