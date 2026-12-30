package keystore

import (
	"errors"
	"os"
	"strings"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/0xHackerSpace/gh-openapi/internal/registry"
	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
)

// Source é de onde vem a credencial de um esquema enviável (SPEC-016-09).
type Source struct {
	Scheme  credential.Scheme
	Cred    *credential.Credential // a que vale; nil = nenhuma
	Stored  *credential.Credential // a do chaveiro, se houver
	Var     string                 // variável do esquema; "" no bearer padrão
	APIVar  bool                   // recebe GH_OPENAPI_TOKEN_<NOME> (o primeiro enviável)
	Ignored []string               // o que ficou de lado: "keychain", nome de variável
	Clash   []string               // pares "api/esquema" que também leem Var (a variável não foi usada)
}

// Resolved são as fontes de todos os esquemas enviáveis da API.
type Resolved struct {
	Sources     []Source                // um por esquema enviável, na ordem de credential.Schemes
	Orphans     []credential.Credential // gravadas com esquema que a spec não envia mais
	Unavailable bool                    // chaveiro indisponível
	Current     string                  // origem atual do endereço base
}

// Any diz se a API tem alguma fonte de credencial: que vale, gravada,
// órfã, variável em colisão ou variável da API definida. Com ela, o token
// do gh nunca vai (SPEC-016-21, ressalva 8).
func (r Resolved) Any(api string) bool {
	if len(r.Orphans) > 0 || Env(api) != "" {
		return true
	}
	for _, s := range r.Sources {
		if s.Cred != nil || s.Stored != nil || len(s.Clash) > 0 {
			return true
		}
	}
	return false
}

// Resolve acha a credencial de cada esquema enviável da API registrada: a
// variável do esquema (sem colisão); só no primeiro enviável, a variável da
// API; senão a do chaveiro (SPEC-016-09). Variável vazia conta como ausente;
// variável presa à origem atual e nunca com http fora de loopback.
// Chaveiro indisponível não é erro: as variáveis ainda valem.
func Resolve(e *registry.Entry, doc *openapi3.T) (Resolved, error) {
	r := Resolved{Current: credential.OriginOf(e.Base)}
	sendable, _ := credential.Schemes(doc)
	stored, err := loadAll(e.Name)
	switch {
	case errors.Is(err, ErrUnavailable):
		r.Unavailable = true
	case err != nil:
		return r, err
	}
	used := map[string]bool{}
	for i, s := range sendable {
		src := Source{Scheme: s, Var: credential.SchemeEnvName(e.Name, s.Name), APIVar: i == 0}
		for j := range stored {
			if stored[j].Scheme.Name == s.Name && !used[s.Name] {
				c := stored[j]
				c.Scheme = s
				src.Stored = &c
				used[s.Name] = true
			}
		}
		env := func(v string) *credential.Credential {
			return &credential.Credential{API: e.Name, Value: v, Source: "env", Scheme: s, Origin: r.Current}
		}
		if src.Var != "" {
			if v := os.Getenv(src.Var); v != "" {
				if src.Clash = clashes(e.Name, src.Var, sendable, s.Name); len(src.Clash) == 0 {
					src.Cred = env(v)
				}
			}
		}
		if v := Env(e.Name); src.APIVar && v != "" {
			if src.Cred == nil {
				src.Cred = env(v)
			} else {
				src.Ignored = append(src.Ignored, credential.EnvName(e.Name))
			}
		}
		if src.Stored != nil {
			if src.Cred == nil {
				src.Cred = src.Stored
			} else {
				src.Ignored = append(src.Ignored, "keychain")
			}
		}
		r.Sources = append(r.Sources, src)
	}
	for _, c := range stored {
		if !used[c.Scheme.Name] {
			r.Orphans = append(r.Orphans, c)
		}
	}
	return r, nil
}

// clashes são os outros pares (API, esquema) que leem a mesma variável
// (SPEC-016-10). Só é chamada com a variável definida. Registro ou spec
// que não se lê de outra API cujo nome bate o prefixo conta como colisão
// (ressalva 4): a variável não é usada.
func clashes(api, v string, sendable []credential.Scheme, scheme string) []string {
	var out []string
	for _, s := range sendable {
		if s.Name != scheme && credential.SchemeEnvName(api, s.Name) == v {
			out = append(out, api+"/"+spec.Line(s.Name))
		}
	}
	names, err := registry.Names()
	if err != nil {
		return append(out, "(unreadable registry)")
	}
	for _, n := range names {
		if n == api || !strings.HasPrefix(v, "GH_OPENAPI_TOKEN__"+strings.TrimPrefix(credential.EnvName(n), "GH_OPENAPI_TOKEN_")+"__") {
			continue
		}
		other, err := registry.Get(n)
		var doc *openapi3.T
		if err == nil {
			doc, err = spec.LoadSnapshot([]byte(other.Spec))
		}
		if err != nil {
			out = append(out, n+"/(unreadable registration)")
			continue
		}
		ss, _ := credential.Schemes(doc)
		for _, s := range ss {
			if credential.SchemeEnvName(n, s.Name) == v {
				out = append(out, n+"/"+spec.Line(s.Name))
			}
		}
	}
	if len(out) > 0 {
		out = append([]string{api + "/" + spec.Line(scheme)}, out...)
	}
	return out
}
