package spec

import (
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// SPEC-001-46, 47: variáveis pelo default, vazio como "/", e o motivo de
// cada item que não serve.
func TestServerURL(t *testing.T) {
	server := func(u string, vars ...string) *openapi3.Server {
		s := &openapi3.Server{URL: u, Variables: map[string]*openapi3.ServerVariable{}}
		for i := 0; i+1 < len(vars); i += 2 {
			s.Variables[vars[i]] = &openapi3.ServerVariable{Default: vars[i+1]}
		}
		return s
	}
	for _, c := range []struct {
		s         *openapi3.Server
		want, err string
	}{
		{server("https://{h}.example.com/{v}", "h", "api", "v", "v2"), "https://api.example.com/v2", ""},
		{server("HTTP://api.example.com/V1"), "http://api.example.com/V1", ""},
		{server("Https://api.example.com/V1%2fData"), "https://api.example.com/V1%2fData", ""},
		{server("{scheme}://api.example.com/v2", "scheme", "HTTPS"), "https://api.example.com/v2", ""},
		{server(""), "/", ""},
		{server("{v}", "v", "/v2"), "/v2", ""},
		{server("https://{h}.example.com"), "", "{h}"},
		{server("https://api.example.com/{v}", "v", ""), "", "{v}"},
		{server("https://api.example.com:{p}", "p", "abc"), "", "https://api.example.com:{p} does not resolve to a valid URL (invalid port"},
		{nil, "", "null"},
	} {
		raw, u, err := ServerURL(c.s)
		if c.err != "" {
			if err == nil || !strings.Contains(err.Error(), c.err) || strings.Contains(err.Error(), "--server") {
				t.Errorf("%+v: %v", c.s, err)
			}
			continue
		}
		if err != nil || raw != c.want || u.String() != c.want {
			t.Errorf("%+v: %q %v %v", c.s, raw, u, err)
		}
	}
}

// SPEC-001-49: usuário e senha do item não aparecem em mensagem nenhuma,
// também com "/", "?", "#", "@" ou quebra de linha na senha.
func TestServerURLNaoMostraSenha(t *testing.T) {
	const senha = "s3gr3d0"
	for _, u := range []string{
		"https://u53r:" + senha + "@h:x", "https://u53r:" + senha + "/a@h", "https://u53r:" + senha + "?a@h",
		"https://u53r:" + senha + "#a@h", "https://u53r:a/" + senha + "@h", "https://u53r:" + senha + "@a@h:x",
		"//u53r:" + senha + "@h:x", "https://u53r:a\n" + senha + "@h", "https:/u53r:" + senha + "@h",
		"u53r:" + senha + "@h", "https://u53r:" + senha + "/a@{h}", "https://u53r:a{" + senha + "@h/{v}",
	} {
		if s := NoUser(u); strings.Contains(s, senha) || strings.Contains(s, "u53r") || !strings.Contains(s, "@") {
			t.Errorf("NoUser(%q) = %q", u, s)
		}
		if _, _, err := ServerURL(&openapi3.Server{URL: u}); err != nil && (strings.Contains(err.Error(), senha) || strings.Contains(err.Error(), "u53r") || strings.Contains(err.Error(), "\n")) {
			t.Errorf("%q: %v", u, err)
		}
	}
	// A senha pode vir do default da variável.
	s := &openapi3.Server{URL: "https://{c}h:x", Variables: map[string]*openapi3.ServerVariable{"c": {Default: "u53r:" + senha + "/@"}}}
	if _, _, err := ServerURL(s); err == nil || strings.Contains(err.Error(), senha) {
		t.Errorf("senha no default: %v", err)
	}
	if got := NoUser("https://u:p@api.example.com/v2"); got != "https://xxxxx@api.example.com/v2" {
		t.Errorf("NoUser: %q", got)
	}
	if got := NoUser("https://api.example.com/v2"); got != "https://api.example.com/v2" {
		t.Errorf("NoUser sem usuário: %q", got)
	}
}

// #68: a regra de todo --server; a mensagem não repete a URL.
func TestCheckServer(t *testing.T) {
	for _, s := range []string{"https://api.example.com", "http://api.example.com:8080/v1/"} {
		if err := CheckServer(s); err != nil {
			t.Errorf("%s: %v", s, err)
		}
	}
	for _, s := range []string{
		"https://u:s3nh4@api.example.com", "https://u:s3nh4@", "https://api.example.com?k=s3nh4",
		"https://api.example.com/#s3nh4", "ftp://api.example.com", "HTTPS://api.example.com", "api.example.com", "/v1", "%zz",
	} {
		err := CheckServer(s)
		if err == nil || strings.Contains(err.Error(), "s3nh4") || !strings.Contains(err.Error(), "--server") {
			t.Errorf("%s: %v", s, err)
		}
	}
}

// #70: a mensagem não repete query nem fragmento do item, onde pode ir um
// token, também quando há "@" depois do "?" ou "#".
func TestShown(t *testing.T) {
	for s, want := range map[string]string{
		"http://127.0.0.1:8001/api?token=s3nh4":        "http://127.0.0.1:8001/api",
		"https://api.example.com/v1#s3nh4":             "https://api.example.com/v1",
		"/v2?k=s3nh4#s3nh4":                            "/v2",
		"https://u:p@api.example.com/v2?k=s3nh4":       "https://xxxxx@api.example.com/v2",
		"https://api.example.com/v2?e=a@b&token=s3nh4": "https://xxxxx",
		"https://u53r:s3nh4?a@api.example.com":         "https://xxxxx",
		"//api.example.com/#e=a@s3nh4":                 "//xxxxx",
		"https://api.example.com/v2":                   "https://api.example.com/v2",
	} {
		if got := Shown(s); got != want {
			t.Errorf("Shown(%q) = %q, esperava %q", s, got, want)
		}
	}
	for _, s := range []*openapi3.Server{
		{URL: "https://{h}.example.com/v1?token=s3nh4"},
		{URL: "https://api.example.com:x/v1?token=s3nh4"},
		{URL: "https://api.example.com/v1?token=a{s3nh4}b"},
		{URL: "https://api.example.com/v1#{s3nh4}"},
	} {
		if _, _, err := ServerURL(s); err == nil || strings.Contains(err.Error(), "s3nh4") {
			t.Errorf("%q: %v", s.URL, err)
		}
	}
}

// #72: userinfo vazio continua recusado, sem aparentar uma credencial.
func TestUserinfoVazio(t *testing.T) {
	for _, raw := range []string{
		"http://@api.example.com/v2", "https://@api.example.com", "//@api.example.com/v2",
	} {
		if got := NoUser(raw); got != raw {
			t.Errorf("NoUser(%q) = %q", raw, got)
		}
		parsed, u, err := ServerURL(&openapi3.Server{URL: raw})
		if err != nil {
			t.Fatal(err)
		}
		if got := Unusable(parsed, u); got != "it has empty userinfo" {
			t.Errorf("Unusable(%q) = %q", raw, got)
		}
	}
	// Um segundo @ continua ambíguo, e não se relaxa a máscara de
	// credenciais reais, inclusive a senha sem usuário.
	for raw, want := range map[string]string{
		"//@@api.example.com":             "//xxxxx@api.example.com",
		"http://@segredo@api.example.com": "http://xxxxx@api.example.com",
		"http://:segredo@api.example.com": "http://xxxxx@api.example.com",
		"http://ana@api.example.com":      "http://xxxxx@api.example.com",
	} {
		if got := NoUser(raw); got != want {
			t.Errorf("NoUser(%q) = %q, esperava %q", raw, got, want)
		}
	}
	if got := Shown("http://@api.example.com?token=s3nh4"); got != "http://@api.example.com" {
		t.Errorf("Shown: %q", got)
	}
}
