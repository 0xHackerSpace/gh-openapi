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
	"slices"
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

// errIgnored: o chaveiro respondeu sucesso sem fazer. No Linux a go-keyring
// devolve nil quando a pessoa cancela a confirmação.
var errIgnored = errors.New("the system keychain did not apply the change (was its prompt canceled?)")

// put grava e confere relendo. Toda gravação do pacote passa por aqui.
func put(user, value string) error {
	if err := set(service, user, value); err != nil {
		return err
	}
	switch got, err := get(service, user); {
	case err != nil && !errors.Is(err, keyring.ErrNotFound):
		return err
	case err != nil || got != value:
		return errIgnored
	}
	return nil
}

// remove apaga e confere relendo; o que já não existia (ErrNotFound) não é
// relido. Toda remoção do pacote passa por aqui.
func remove(user string) error {
	if err := del(service, user); err != nil {
		return err
	}
	switch _, err := get(service, user); {
	case errors.Is(err, keyring.ErrNotFound):
		return nil
	case err != nil:
		return err
	}
	return errIgnored
}

// ErrUnavailable marca system keychain unavailable.
var ErrUnavailable = errors.New("system keychain unavailable")

// ErrTooBig marca credencial maior que um item do chaveiro aceita.
var ErrTooBig = errors.New("credential too large for the system keychain")

// ErrLeftover marca partes de um login que ficaram, ou podem ter ficado, no
// chaveiro. A mensagem que o envolve já diz o que vale e o que fazer
// (SPEC-008-42): quem a mostra não acrescenta "nothing was written".
var ErrLeftover = errors.New("login items with secrets left in the system keychain")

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
	case errors.Is(err, errIgnored):
		return errIgnored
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
// logins. <api>#pending lista, separadas por vírgula, a gen em gravação e as
// que ainda não foram apagadas, para os restos serem achados sem listar o
// chaveiro; a gen do principal nunca é resto.
const (
	partSize = 2000
	maxParts = 16
)

type head struct {
	V   int    `json:"v"`
	Gen string `json:"gen"`
	N   int    `json:"n"`
	Sum string `json:"sum"`
	raw string // o item principal como lido, V 2 ou não; vazio se não há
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

// errIllegible marca o item que existe e não se lê (JSON, partes ou soma).
var errIllegible = errors.New("keychain item unreadable")

// Illegible diz se err é de item que existe no chaveiro e não se lê.
func Illegible(err error) bool { return errors.Is(err, errIllegible) }

func illegible(api string) error {
	return fmt.Errorf("%w; log in again (gh openapi api login %s)", errIllegible, api)
}

// Conjunto (SPEC-016): com duas ou mais credenciais, o principal é V 3,
// igual ao V 2 (sem segredo), e as partes levam {"creds":[...]}. Uma só
// continua V 1 ou V 2, como antes. Com V 3, a gen do principal fica também
// em #pending: o binário anterior não lê V 3 e, no logout ou login dele,
// só acha as partes por ali (ressalva 6 do seguranca).
type entry struct {
	OAuth bool `json:"oauth"`
	web
}

type setData struct {
	Creds []entry `json:"creds"`
}

// v3Margin é a folga do login que forma um conjunto: a renovação usa o teto
// cheio e não pode perder o par que o provedor já trocou (ressalva 5).
const v3Margin = 8000

func toWeb(c credential.Credential) web {
	w := web{Token: c.Value, Scheme: c.Scheme.Name, Origin: c.Origin, AllowHTTP: c.AllowHTTP}
	if o := c.OAuth; o != nil {
		w.Refresh, w.Expiry, w.ClientID, w.AuthURL, w.TokenURL = o.Refresh, o.Expiry, o.ClientID, o.AuthURL, o.TokenURL
		w.Issuer, w.Scopes, w.Granted, w.Refused = o.Issuer, o.Scopes, o.Granted, o.Refused
	}
	return w
}

func fromWeb(api string, w web, oauth bool) credential.Credential {
	c := credential.Credential{API: api, Value: w.Token, Source: "login",
		Scheme: credential.Scheme{Name: w.Scheme}, Origin: w.Origin, AllowHTTP: w.AllowHTTP}
	if oauth {
		c.OAuth = &credential.OAuth{ClientID: w.ClientID, AuthURL: w.AuthURL, TokenURL: w.TokenURL, Issuer: w.Issuer,
			Scopes: w.Scopes, Granted: w.Granted, Refresh: w.Refresh, Expiry: w.Expiry, Refused: w.Refused}
	}
	return c
}

// Save grava (ou substitui) a credencial da API, sob a trava da API, e
// apaga as de outros esquemas: é Put sem nada que fica. Com
// restos que não saem, falha: antes de gravar, se são antigos; depois, com a
// nova já valendo, se são do login que ela substituiu (ErrLeftover).
func Save(c credential.Credential) error {
	_, err := Put(c, nil)
	return err
}

// Put grava a credencial do esquema de c, sob a trava da API (SPEC-016):
// tira a do mesmo esquema e as de esquemas fora de keep (dropped, por nome)
// e mantém as de keep, num só Set do principal. Com keep vazio substitui
// tudo sem ler o que havia. Erro de leitura nunca vira "conjunto vazio":
// nada é gravado (ressalva 3); conjunto ilegível manda rodar o logout.
func Put(c credential.Credential, keep []string) (dropped []string, err error) {
	unlock, err := Lock(context.Background(), c.API)
	if err != nil {
		return nil, err
	}
	defer unlock()
	old, gens, err := state(c.API)
	if err != nil {
		return nil, err
	}
	if left := clean(c.API, gens, old.Gen, old.V == 3); len(left) > 0 {
		return nil, leftover(c.API, "nothing was written and the stored login, if any, did not change", "unlock the keychain and repeat the login", left)
	}
	creds := []credential.Credential{c}
	limit := partSize * maxParts
	if len(keep) > 0 {
		cur, err := loadAll(c.API)
		switch {
		case errors.Is(err, errIllegible):
			return nil, fmt.Errorf("the stored credentials of %s are unreadable; nothing was written; run gh openapi api logout %s and log in again to each scheme", c.API, c.API)
		case err != nil:
			return nil, fmt.Errorf("%w; nothing was written", err)
		}
		creds = nil
		for _, x := range cur {
			switch {
			case x.Scheme.Name == c.Scheme.Name:
			case slices.Contains(keep, x.Scheme.Name):
				creds = append(creds, x)
			default:
				dropped = append(dropped, x.Scheme.Name)
			}
		}
		creds = append(creds, c)
		if len(creds) > 1 {
			limit -= v3Margin
		}
	}
	left, err := saveSet(c.API, creds, limit)
	if err == nil && len(left) > 0 {
		return dropped, leftover(c.API, "the new login was saved and is in effect, but the previous one was not fully deleted", "unlock the keychain; the next login, refresh or logout deletes them", left)
	}
	if err != nil {
		return nil, err
	}
	return dropped, nil
}

// saveSet grava o conjunto sem a trava; quem chama já a tem. Uma credencial
// vai como V 1 ou V 2 (como antes); duas ou mais, como V 3. Com erro, o
// conjunto novo não vale; sem erro, vale, e left são as gens que não saíram
// (seguem em #pending). limit é o teto do JSON das partes.
func saveSet(api string, creds []credential.Credential, limit int) (left []string, err error) {
	old, gens, err := state(api)
	if err != nil {
		return nil, err
	}
	var h head // vazio no token colado
	var data, main []byte
	c := creds[0]
	if len(creds) == 1 && c.OAuth == nil {
		main, err = json.Marshal(item{V: 1, Token: c.Value, Scheme: c.Scheme.Name, Origin: c.Origin, AllowHTTP: c.AllowHTTP})
		if err != nil {
			return nil, err
		}
	} else {
		h.V = 2
		what := "browser login credential"
		if len(creds) == 1 {
			data, err = json.Marshal(toWeb(c))
		} else {
			h.V, what = 3, "credentials"
			var sd setData
			for _, x := range creds {
				sd.Creds = append(sd.Creds, entry{OAuth: x.OAuth != nil, web: toWeb(x)})
			}
			data, err = json.Marshal(sd)
		}
		if err != nil {
			return nil, err
		}
		if len(data) > limit {
			return nil, fmt.Errorf("%w: %s too large for the keychain (%d bytes; limit %d); nothing was written", ErrTooBig, what, len(data), limit)
		}
		var g [8]byte
		if _, err := rand.Read(g[:]); err != nil {
			return nil, err
		}
		h.Gen, h.N = hex.EncodeToString(g[:]), (len(data)+partSize-1)/partSize
		sum := sha256.Sum256(data)
		h.Sum = hex.EncodeToString(sum[:])
		main, _ = json.Marshal(h)
	}
	// A nova e a antiga entram em #pending antes de tudo: parando em qualquer
	// ponto, a que o principal não apontar é achada depois.
	gens = add(add(gens, old.Gen), h.Gen)
	if len(gens) > 0 {
		if err := setPending(api, gens); err != nil {
			return nil, wrap(err)
		}
	}
	undo := func(err error) error {
		if left := clean(api, gens, old.Gen, old.V == 3); len(left) > 0 {
			return leftover(api, wrap(err).Error()+": the new login was not saved and the stored one, if any, did not change", "unlock the keychain and repeat the login", left)
		}
		return wrap(err)
	}
	for i := 0; i < h.N; i++ {
		if err := put(partUser(api, h.Gen, i), string(data[i*partSize:min(len(data), (i+1)*partSize)])); err != nil {
			return nil, undo(err)
		}
	}
	if err := put(api, string(main)); err != nil {
		// O chaveiro pode ter gravado e falhado ao responder, ou perdido o
		// item: só desfaz se o principal ainda é o antigo. No resto nada é
		// apagado, e #pending segue com a nova e a antiga.
		now, gerr := get(service, api)
		if errors.Is(gerr, keyring.ErrNotFound) {
			now, gerr = "", nil
		}
		switch {
		case gerr == nil && now == string(main):
		case gerr == nil && now == old.raw:
			return nil, undo(err)
		default:
			return nil, unsure(api, err)
		}
	}
	// Daqui em diante a credencial nova já vale.
	return clean(api, gens, h.Gen, h.V == 3), nil
}

// state lê o item principal como V 2 ou V 3 (vazio se não for) e as gens de
// #pending. Erro do chaveiro não vira "sem restos": eles se perderiam.
func state(api string) (h head, gens []string, err error) {
	s, err := get(service, api)
	if err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return head{}, nil, unreadable(api, api, err)
	}
	if json.Unmarshal([]byte(s), &h) != nil || h.V != 2 && h.V != 3 {
		h = head{}
	}
	h.raw = s
	p, err := get(service, pendingUser(api))
	if err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return head{}, nil, unreadable(api, pendingUser(api), err)
	}
	for _, g := range strings.Split(p, ",") {
		gens = add(gens, g)
	}
	return h, gens, nil
}

// unreadable nomeia o item que o chaveiro não lê e a saída manual: apagar só
// ele perderia o rastro das partes.
func unreadable(api, user string, err error) error {
	return fmt.Errorf("%w: could not read the item %s; unlock the keychain and try again; if it persists, delete the items %s and every %s#... (service %s) in the system keychain manager and log in again",
		wrap(err), user, api, api, service)
}

// unsure é o erro de quando não dá para saber que login ficou.
func unsure(api string, err error) error {
	return fmt.Errorf("%w: could not confirm which login of %s is stored, if any, and there may be %w; unlock the keychain, check gh openapi api status %s and log in again, or run gh openapi api logout %s",
		wrap(err), api, ErrLeftover, api, api)
}

// add junta gen a gens, sem vazia nem repetida.
func add(gens []string, gen string) []string {
	if gen == "" || slices.Contains(gens, gen) {
		return gens
	}
	return append(gens, gen)
}

// shortcut: a lista cabe num item do chaveiro (cerca de 150 gens no
// Windows); dividir se a renovação acumular tantas sem o chaveiro apagar.
func setPending(api string, gens []string) error {
	return put(pendingUser(api), strings.Join(gens, ","))
}

// dropParts apaga as partes da gen (todas as posições possíveis) e diz se
// nenhuma ficou.
func dropParts(api, gen string) bool {
	ok := true
	for i := 0; i < maxParts; i++ {
		if err := remove(partUser(api, gen, i)); err != nil && !errors.Is(err, keyring.ErrNotFound) {
			ok = false
		}
	}
	return ok
}

// clean apaga as partes de gens, salvo keep (a do principal), e devolve as
// gens que não saíram; #pending segue apontando para elas. Com pin (o
// principal é V 3), keep fica sempre em #pending. Falha ao mexer em
// #pending não perde nada: sobra uma lista maior que o necessário.
func clean(api string, gens []string, keep string, pin bool) (left []string) {
	for _, g := range gens {
		if g != keep && !dropParts(api, g) {
			left = append(left, g)
		}
	}
	want := slices.Clone(left)
	if pin {
		want = add(want, keep)
	}
	same := len(want) == len(gens)
	for _, g := range want {
		same = same && slices.Contains(gens, g)
	}
	switch {
	case same: // nada mudou
	case len(want) == 0:
		remove(pendingUser(api))
	default:
		setPending(api, want)
	}
	return left
}

// leftover diz o que vale, os itens que sobraram (nomes, nunca valores) e o
// que fazer (todo).
func leftover(api, now, todo string, left []string) error {
	var names []string
	for _, g := range left {
		names = append(names, fmt.Sprintf("%q to #%d", partUser(api, g, 0), maxParts-1))
	}
	return fmt.Errorf("%s; %w: %s; %s; if they remain, delete these items (service %s) in the system keychain manager",
		now, ErrLeftover, strings.Join(names, ", "), todo, service)
}

// errMany: Load, Update e Effective servem a uma credencial só; com duas
// ou mais, nunca escolhem uma (ressalva 7).
func errMany(api string) error {
	return fmt.Errorf("the keychain has credentials for more than one scheme of %s; this operation handles only one", api)
}

// Load lê a credencial gravada da API; nil, nil quando não há; erro com
// duas ou mais (use LoadAll). O esquema volta só com o nome: o envio vem da
// spec atual (Effective).
func Load(api string) (*credential.Credential, error) {
	all, err := loadAll(api)
	switch {
	case err != nil:
		return nil, err
	case len(all) == 0:
		return nil, nil
	case len(all) > 1:
		return nil, errMany(api)
	}
	return &all[0], nil
}

// LoadAll lê o conjunto gravado da API, na ordem gravada; nil, nil quando
// não há. Item que não se lê dá erro: nunca "a primeira" nem conjunto
// vazio.
func LoadAll(api string) ([]credential.Credential, error) { return loadAll(api) }

func loadAll(api string) ([]credential.Credential, error) {
	s, err := get(service, api)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, wrap(err)
	}
	var h head
	if json.Unmarshal([]byte(s), &h) == nil && (h.V == 2 || h.V == 3) {
		data, err := loadParts(api, h)
		if err != nil {
			return nil, err
		}
		if h.V == 2 {
			var w web
			if json.Unmarshal(data, &w) != nil || w.Token == "" {
				return nil, illegible(api)
			}
			return []credential.Credential{fromWeb(api, w, true)}, nil
		}
		var sd setData
		if json.Unmarshal(data, &sd) != nil || len(sd.Creds) < 2 {
			return nil, illegible(api)
		}
		var out []credential.Credential
		for _, e := range sd.Creds {
			if e.Token == "" {
				return nil, illegible(api)
			}
			out = append(out, fromWeb(api, e.web, e.OAuth))
		}
		return out, nil
	}
	var it item
	if json.Unmarshal([]byte(s), &it) != nil || it.V != 1 || it.Token == "" {
		return nil, illegible(api)
	}
	return []credential.Credential{{API: api, Value: it.Token, Source: "login",
		Scheme: credential.Scheme{Name: it.Scheme}, Origin: it.Origin, AllowHTTP: it.AllowHTTP}}, nil
}

// loadParts junta as partes da gen de h e confere quantidade e soma: parte
// faltando ou de outro login dá ilegível, nunca uma mistura.
func loadParts(api string, h head) ([]byte, error) {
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
	if hex.EncodeToString(sum[:]) != h.Sum {
		return nil, illegible(api)
	}
	return data, nil
}

// Delete apaga tudo o que o login gravou para a API (item principal,
// partes e restos de gravação interrompida), sob a trava, e diz se havia
// credencial. As partes entram em #pending antes: as que não saírem dão
// ErrLeftover e são achadas no logout seguinte.
func Delete(api string) (bool, error) {
	unlock, err := Lock(context.Background(), api)
	if err != nil {
		return false, err
	}
	defer unlock()
	h, gens, err := state(api)
	if err != nil {
		return false, err
	}
	if h.Gen != "" {
		gens = add(gens, h.Gen)
		if err := setPending(api, gens); err != nil {
			return false, wrap(err)
		}
	}
	err = remove(api)
	had := !errors.Is(err, keyring.ErrNotFound)
	if err != nil && had {
		// Pode ter apagado e falhado ao responder: só o que se lê vale.
		if _, gerr := get(service, api); gerr == nil {
			return false, wrap(err)
		} else if !errors.Is(gerr, keyring.ErrNotFound) {
			return false, unsure(api, err)
		}
	}
	if left := clean(api, gens, "", false); len(left) > 0 {
		return true, leftover(api, "no login for "+api+" is in effect anymore, but it was not fully deleted", "unlock the keychain and run gh openapi api logout "+api, left)
	}
	return had || len(gens) > 0, nil
}

// Update relê a credencial da API sob a trava e passa a fn; o que fn
// devolver (não nil) é gravado antes de Update voltar. Devolve a
// credencial que ficou e o erro de fn. Serve à renovação: outro processo
// pode ter renovado antes (SPEC-008-29). Restos que não saem não falham aqui:
// o provedor já trocou o par, e recusar perderia o login. Eles seguem em
// #pending até a próxima gravação, o logout ou o api remove (SPEC-008-43).
func Update(ctx context.Context, api string, fn func(cur *credential.Credential) (*credential.Credential, error)) (*credential.Credential, error) {
	return update(ctx, api, func(all []credential.Credential) (int, error) {
		switch len(all) {
		case 0:
			return -1, nil
		case 1:
			return 0, nil
		}
		return -1, errMany(api)
	}, fn)
}

// UpdateScheme é Update na credencial do esquema scheme do conjunto: as
// outras são regravadas iguais (SPEC-016-03). Sem credencial do esquema, fn
// recebe nil.
func UpdateScheme(ctx context.Context, api, scheme string, fn func(cur *credential.Credential) (*credential.Credential, error)) (*credential.Credential, error) {
	return update(ctx, api, func(all []credential.Credential) (int, error) {
		for i, c := range all {
			if c.Scheme.Name == scheme {
				return i, nil
			}
		}
		return -1, nil
	}, fn)
}

func update(ctx context.Context, api string, pick func([]credential.Credential) (int, error), fn func(cur *credential.Credential) (*credential.Credential, error)) (*credential.Credential, error) {
	unlock, err := Lock(ctx, api)
	if err != nil {
		return nil, err
	}
	defer unlock()
	all, err := loadAll(api)
	if err != nil {
		return nil, err
	}
	i, err := pick(all)
	if err != nil {
		return nil, err
	}
	var cur *credential.Credential
	if i >= 0 {
		c := all[i]
		cur = &c
	}
	// Antes de fn: se save não puder ler #pending, o par que o provedor já
	// trocou se perderia.
	if _, _, err := state(api); err != nil {
		return cur, err
	}
	next, ferr := fn(cur)
	if next != nil {
		if i >= 0 {
			all[i] = *next
		} else {
			all = append(all, *next)
		}
		if _, err := saveSet(api, all, partSize*maxParts); err != nil {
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
