package keystore

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/0xHackerSpace/gh-openapi/internal/registry"
	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/zalando/go-keyring"
)

const sentinela = "SENTINELA-3f9c"

// TestMain troca o chaveiro real pelo mock da biblioteca: nenhum teste
// toca o chaveiro desta máquina.
func TestMain(m *testing.M) {
	if os.Getenv(helperEnv) != "" {
		helperLock() // subprocesso do teste da trava
		return
	}
	keyring.MockInit()
	// As travas ficam na configuração do gh: nunca a desta máquina.
	dir, err := os.MkdirTemp("", "gh-openapi-keystore-")
	if err != nil {
		panic(err)
	}
	os.Setenv("GH_CONFIG_DIR", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func mock(t *testing.T) {
	t.Helper()
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
}

func TestSaveLoadDelete(t *testing.T) {
	mock(t)
	c := credential.Credential{API: "a", Value: sentinela, Scheme: credential.Scheme{Name: "s"}, Origin: "https://h:443"}
	if err := Save(c); err != nil {
		t.Fatal(err)
	}
	if err := Save(credential.Credential{API: "b", Value: "outro", Origin: "https://b:443"}); err != nil {
		t.Fatal(err)
	}
	got, err := Load("a")
	if err != nil || got == nil || got.Value != sentinela || got.Source != "login" || got.Scheme.Name != "s" || got.Origin != "https://h:443" || got.AllowHTTP {
		t.Fatalf("Load: %+v %v", got, err)
	}
	c.Value, c.AllowHTTP = "novo", true
	if err := Save(c); err != nil {
		t.Fatal(err)
	}
	if got, _ := Load("a"); got.Value != "novo" || !got.AllowHTTP {
		t.Errorf("segundo Save não trocou: %+v", got)
	}
	if got, _ := Load("b"); got == nil || got.Value != "outro" {
		t.Errorf("item de outra API mudou: %+v", got)
	}
	if had, err := Delete("a"); !had || err != nil {
		t.Errorf("Delete com item: %v %v", had, err)
	}
	if had, err := Delete("a"); had || err != nil {
		t.Errorf("Delete sem item: %v %v", had, err)
	}
	if got, err := Load("a"); got != nil || err != nil {
		t.Errorf("Load depois do Delete: %+v %v", got, err)
	}
	if Probe() != nil {
		t.Error("Probe com mock")
	}
}

func TestIndisponivel(t *testing.T) {
	keyring.MockInitWithError(errors.New("dbus caiu " + sentinela))
	t.Cleanup(keyring.MockInit)
	errs := []error{Probe(), Save(credential.Credential{API: "a", Value: sentinela})}
	_, err := Load("a")
	errs = append(errs, err)
	_, err = Delete("a")
	errs = append(errs, err)
	for i, err := range errs {
		if !errors.Is(err, ErrUnavailable) || strings.Contains(err.Error(), sentinela) {
			t.Errorf("%d: %v", i, err)
		}
	}
}

func TestItemIlegivel(t *testing.T) {
	mock(t)
	keyring.Set(service, "a", "não é json "+sentinela)
	if _, err := Load("a"); err == nil || strings.Contains(err.Error(), sentinela) {
		t.Errorf("ilegível: %v", err)
	}
}

func doc(t *testing.T, path string) *openapi3.T {
	t.Helper()
	d, err := spec.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestEffective(t *testing.T) {
	auth := doc(t, "../../testdata/auth.yaml")
	e := &registry.Entry{Name: "minha-api", Base: "https://api.example.com/v1"}
	env := credential.EnvName("minha-api")
	login := credential.Credential{API: "minha-api", Value: "do-chaveiro", Scheme: credential.Scheme{Name: "chaveApi"}, Origin: "https://api.example.com:443"}

	t.Run("nada", func(t *testing.T) {
		mock(t)
		t.Setenv(env, "")
		c, st, err := Effective(e, auth)
		if c != nil || err != nil || st.Stored != nil || st.Current != "https://api.example.com:443" {
			t.Errorf("%+v %+v %v", c, st, err)
		}
	})
	t.Run("só item", func(t *testing.T) {
		mock(t)
		t.Setenv(env, "")
		Save(login)
		c, st, err := Effective(e, auth)
		if err != nil || c == nil || c.Value != "do-chaveiro" || c.Source != "login" || c.Scheme.Header != "X-API-Key" || st.Ignored {
			t.Errorf("%+v %+v %v", c, st, err)
		}
	})
	t.Run("só variável", func(t *testing.T) {
		mock(t)
		t.Setenv(env, "da-env")
		c, st, err := Effective(&registry.Entry{Name: "minha-api", Base: "http://api.example.com"}, auth)
		// D2: primeiro esquema em ordem estável; D4: nunca AllowHTTP.
		if err != nil || c == nil || c.Value != "da-env" || c.Source != "env" || c.Scheme.Name != "bearerAuth" ||
			c.Origin != "http://api.example.com:80" || c.AllowHTTP || st.Ignored {
			t.Errorf("%+v %+v %v", c, st, err)
		}
	})
	t.Run("os dois: vale a variável", func(t *testing.T) {
		mock(t)
		t.Setenv(env, "da-env")
		Save(login)
		c, st, _ := Effective(e, auth)
		if c == nil || c.Value != "da-env" || !st.Ignored || st.Stored == nil {
			t.Errorf("%+v %+v", c, st)
		}
	})
	t.Run("variável vazia conta como ausente", func(t *testing.T) {
		mock(t)
		t.Setenv(env, "")
		Save(login)
		if c, _, _ := Effective(e, auth); c == nil || c.Source != "login" {
			t.Errorf("%+v", c)
		}
	})
	t.Run("indisponível", func(t *testing.T) {
		keyring.MockInitWithError(errors.New("sem dbus"))
		t.Cleanup(keyring.MockInit)
		t.Setenv(env, "")
		c, st, err := Effective(e, auth)
		if c != nil || err != nil || !st.Unavailable {
			t.Errorf("sem variável: %+v %+v %v", c, st, err)
		}
		t.Setenv(env, "da-env")
		c, st, err = Effective(e, auth)
		if c == nil || c.Source != "env" || err != nil || !st.Unavailable {
			t.Errorf("com variável: %+v %+v %v", c, st, err)
		}
	})
	t.Run("base mudou depois do login", func(t *testing.T) {
		mock(t)
		t.Setenv(env, "")
		Save(login)
		c, st, _ := Effective(&registry.Entry{Name: "minha-api", Base: "https://novo.example.com"}, auth)
		if c == nil || c.Origin == st.Current {
			t.Errorf("deveria diferir: %+v %+v", c, st)
		}
	})
	t.Run("esquema sumiu da spec", func(t *testing.T) {
		mock(t)
		t.Setenv(env, "")
		Save(login)
		c, st, _ := Effective(e, doc(t, "../../testdata/auth-um.yaml"))
		if c != nil || !st.SchemeMissing {
			t.Errorf("%+v %+v", c, st)
		}
	})
}
