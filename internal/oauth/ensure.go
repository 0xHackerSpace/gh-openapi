package oauth

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/0xHackerSpace/gh-openapi/internal/keystore"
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
		return fmt.Errorf("a renovação do login de %s falhou (%s): refaça o login com gh openapi api login --web %s; nada foi enviado", api, why, api)
	}
	errGone := errors.New("login apagado")
	cur, err := keystore.Update(ctx, api, func(cur *credential.Credential) (*credential.Credential, error) {
		switch {
		case cur == nil || cur.OAuth == nil:
			return nil, errGone
		case !cur.OAuth.Expiring(now()):
			return nil, nil // outro processo renovou
		case cur.OAuth.Refresh == "":
			return nil, fail("sem token de renovação")
		}
		o := cur.OAuth
		tu, err := url.Parse(o.TokenURL)
		if err != nil {
			return nil, fail("endereço de token gravado inválido")
		}
		t, err := Refresh(ctx, tu, o.ClientID, o.Refresh, o.Scopes)
		var pe *ProviderError
		if errors.As(err, &pe) && pe.Status >= 400 && pe.Status < 500 {
			next := *cur
			oo := *o
			oo.Refused = true
			next.OAuth = &oo
			return &next, fail(err.Error())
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
		return nil, fail("o login não está mais no chaveiro")
	case err != nil:
		return nil, err
	}
	out := *cur
	out.Scheme = c.Scheme
	return &out, nil
}
