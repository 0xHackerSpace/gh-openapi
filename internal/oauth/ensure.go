package oauth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/0xHackerSpace/gh-openapi/internal/keystore"
	"github.com/0xHackerSpace/gh-openapi/internal/spec"
)

// now é o relógio da renovação; trocável em teste.
var now = time.Now

// Ensure renova o token de acesso de um login pelo navegador que venceu ou
// vence em até 60 s, antes do envio (SPEC-008-25 a 30). Variável, token
// colado e login sem validade voltam como vieram. A renovação acontece sob
// a trava da API e relê o chaveiro: outro processo pode ter renovado. O
// esquema de c (da spec atual) é mantido. Nunca abre o navegador.
func Ensure(ctx context.Context, c *credential.Credential) (*credential.Credential, error) {
	if c == nil || c.Source != "login" || c.OAuth == nil || !c.OAuth.Expiring(now()) {
		return c, nil
	}
	api := c.API
	fail := func(why string) error {
		why = spec.Line(why)
		if len(why) > 200 { // o erro do provedor vai limpo e curto (ressalva 10)
			why = strings.ToValidUTF8(why[:200], "") + "..."
		}
		cmd := "gh openapi api login --web " + api
		// Com mais de um esquema gravado, o login diz qual (ressalva 10).
		if all, err := keystore.LoadAll(api); err == nil && len(all) > 1 && credential.Safe(c.Scheme.Name) {
			cmd += " --scheme " + c.Scheme.Name
		}
		return fmt.Errorf("refreshing the login of %s failed (%s): log in again with %s; nothing was sent", api, why, cmd)
	}
	// refused é a recusa definitiva (D1): só ela deixa outro requisito valer.
	refused := func(why string) error { return refusal{fail(why)} }
	errGone := errors.New("login deleted")
	cur, err := keystore.UpdateScheme(ctx, api, c.Scheme.Name, func(cur *credential.Credential) (*credential.Credential, error) {
		switch {
		case cur == nil || cur.OAuth == nil:
			return nil, errGone
		case !cur.OAuth.Expiring(now()):
			return nil, nil // outro processo renovou
		case cur.OAuth.Refresh == "":
			return nil, refused("no refresh token")
		}
		o := cur.OAuth
		tu, err := url.Parse(o.TokenURL)
		if err != nil {
			return nil, fail("stored token URL invalid")
		}
		t, err := Refresh(ctx, tu, o.ClientID, o.Refresh, o.Scopes)
		var pe *ProviderError
		// 408 e 429 são passageiros, como erro de rede (decisão do Ian em
		// 2026-12-30); os demais 4xx são recusa definitiva.
		if errors.As(err, &pe) && pe.Status >= 400 && pe.Status < 500 && pe.Status != http.StatusRequestTimeout && pe.Status != http.StatusTooManyRequests {
			next := *cur
			oo := *o
			oo.Refused = true
			next.OAuth = &oo
			return &next, refused(err.Error())
		}
		if err != nil {
			return nil, fail(err.Error())
		}
		next := *cur
		oo := *o
		next.Value, oo.Refresh, oo.Expiry, oo.Refused = t.Access, t.Refresh, t.Expiry, false
		if len(t.Granted) > 0 {
			oo.Granted = t.Granted
		}
		next.OAuth = &oo
		return &next, nil
	})
	switch {
	case errors.Is(err, errGone):
		return nil, fail("the login is no longer in the keychain")
	case err != nil:
		return nil, err
	}
	out := *cur
	out.Scheme = c.Scheme
	return &out, nil
}

// refusal é o erro de recusa definitiva: o texto de sempre (SPEC-008-27) e
// errors.Is(err, credential.ErrRefused).
type refusal struct{ error }

func (refusal) Is(target error) bool { return target == credential.ErrRefused }
