package keystore

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/0xHackerSpace/gh-openapi/internal/registry"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/zalando/go-keyring"
)

func fonte(t *testing.T, r Resolved, scheme string) Source {
	t.Helper()
	for _, s := range r.Sources {
		if s.Scheme.Name == scheme {
			return s
		}
	}
	t.Fatalf("sem fonte de %s", scheme)
	return Source{}
}

// SPEC-016-08, 09, 11: ordem das fontes por esquema.
func TestResolveOrdem(t *testing.T) {
	t.Setenv("GH_CONFIG_DIR", t.TempDir())
	d := doc(t, "../../testdata/auth-and.yaml") // primeiro enviável: bearer (security global)
	e := &registry.Entry{Name: "a", Base: "https://and.example"}
	apiVar, keyVar, bearerVar := credential.EnvName("a"), credential.SchemeEnvName("a", "api-key"), credential.SchemeEnvName("a", "bearer")
	for _, v := range []string{apiVar, keyVar, bearerVar} {
		t.Setenv(v, "")
	}
	mock(t)
	if _, err := Put(colada("a", "api-key", "SENTINELA-KA"), []string{"bearer"}); err != nil {
		t.Fatal(err)
	}
	if _, err := Put(colada("a", "bearer", "SENTINELA-KB"), []string{"api-key"}); err != nil {
		t.Fatal(err)
	}
	r, err := Resolve(e, d)
	if err != nil || fonte(t, r, "api-key").Cred.Value != "SENTINELA-KA" || fonte(t, r, "bearer").Cred.Source != "login" || !r.Any("a") {
		t.Fatalf("só chaveiro: %v", err)
	}
	// A variável da API vale só para o primeiro enviável, acima do chaveiro.
	t.Setenv(apiVar, "SENTINELA-API")
	r, _ = Resolve(e, d)
	if b := fonte(t, r, "bearer"); b.Cred.Value != "SENTINELA-API" || b.Cred.Source != "env" || strings.Join(b.Ignored, ",") != "keychain" || !b.APIVar {
		t.Errorf("variável da API: %+v", b.Ignored)
	}
	if k := fonte(t, r, "api-key"); k.Cred.Value != "SENTINELA-KA" || k.APIVar {
		t.Error("a variável da API valeu para outro esquema")
	}
	// A variável do esquema vence as duas.
	t.Setenv(bearerVar, "SENTINELA-VB")
	r, _ = Resolve(e, d)
	if b := fonte(t, r, "bearer"); b.Cred.Value != "SENTINELA-VB" || strings.Join(b.Ignored, ",") != apiVar+",keychain" || b.Cred.AllowHTTP || b.Cred.Origin != "https://and.example:443" {
		t.Errorf("variável do esquema: %+v", b.Ignored)
	}
	// Vazia = ausente.
	t.Setenv(bearerVar, "")
	t.Setenv(apiVar, "")
	if r, _ := Resolve(e, d); fonte(t, r, "bearer").Cred.Value != "SENTINELA-KB" {
		t.Error("vazia não contou como ausente")
	}
	// Sem chaveiro: a variável do esquema ainda vale, presa à origem atual.
	keyring.MockInitWithError(errors.New("sem dbus"))
	t.Setenv(keyVar, "SENTINELA-VK")
	r, err = Resolve(&registry.Entry{Name: "a", Base: "http://h.example"}, d)
	if k := fonte(t, r, "api-key"); err != nil || !r.Unavailable || k.Cred == nil || k.Cred.Value != "SENTINELA-VK" || k.Cred.AllowHTTP || k.Cred.Origin != "http://h.example:80" {
		t.Errorf("sem chaveiro: %v %+v", err, r)
	}
	keyring.MockInit()
	// Órfã: gravada com esquema que a spec não envia mais.
	t.Setenv(keyVar, "")
	if _, err := Put(colada("a", "sumiu", "SENTINELA-O"), nil); err != nil {
		t.Fatal(err)
	}
	if r, _ := Resolve(e, d); len(r.Orphans) != 1 || !r.Any("a") || fonte(t, r, "bearer").Cred != nil {
		t.Errorf("órfã: %+v", r.Orphans)
	}
}

func registrar(t *testing.T, name, specText string) {
	t.Helper()
	if err := registry.Save(&registry.Entry{Name: name, Base: "https://x.example", Spec: specText}); err != nil {
		t.Fatal(err)
	}
}

func specCom(schemes ...string) string {
	var parts []string
	for _, s := range schemes {
		parts = append(parts, `"`+s+`":{"type":"apiKey","in":"header","name":"X-`+strings.ReplaceAll(s, "_", "")+`"}`)
	}
	return `{"openapi":"3.1.0","info":{"title":"t","version":"1"},"paths":{},"components":{"securitySchemes":{` + strings.Join(parts, ",") + `}}}`
}

// SPEC-016-10 e ressalva 4: colisão dentro da API e entre APIs; registro
// ilegível de outra API com o prefixo conta como colisão.
func TestResolveColisao(t *testing.T) {
	mock(t)
	t.Setenv("GH_CONFIG_DIR", t.TempDir())
	// Dentro da API: api-key e api_key leem a mesma variável.
	d := &openapi3.T{}
	if err := d.UnmarshalJSON([]byte(specCom("api-key", "api_key"))); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GH_OPENAPI_TOKEN__A__API_KEY", "SENTINELA-V")
	r, err := Resolve(&registry.Entry{Name: "a", Base: "https://x.example"}, d)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range r.Sources {
		if s.Cred != nil || len(s.Clash) != 2 {
			t.Errorf("%s: %+v clash %v", s.Scheme.Name, s.Cred, s.Clash)
		}
	}
	if !r.Any("a") {
		t.Error("variável em colisão não conta como fonte (ressalva 8)")
	}

	// Entre APIs: a--b/c e a/b-_c leem GH_OPENAPI_TOKEN__A__B__C.
	registrar(t, "a--b", specCom("c"))
	registrar(t, "a", specCom("b-_c"))
	t.Setenv("GH_OPENAPI_TOKEN__A__B__C", "SENTINELA-V")
	db := &openapi3.T{}
	db.UnmarshalJSON([]byte(specCom("c")))
	r, err = Resolve(&registry.Entry{Name: "a--b", Base: "https://x.example"}, db)
	if c := fonte(t, r, "c"); err != nil || c.Cred != nil || strings.Join(c.Clash, ",") != "a--b/c,a/b-_c" {
		t.Errorf("entre APIs: %v %v", err, c.Clash)
	}
	// Outra API ilegível com o prefixo: colisão, sem erro.
	os.WriteFile(filepath.Join(registry.Dir(), "a.json"), []byte("{ruim"), 0o600)
	r, err = Resolve(&registry.Entry{Name: "a--b", Base: "https://x.example"}, db)
	if c := fonte(t, r, "c"); err != nil || c.Cred != nil || !strings.Contains(strings.Join(c.Clash, ","), "a/(unreadable registration)") {
		t.Errorf("ilegível: %v %v", err, c.Clash)
	}
	// Sem prefixo que bate, o registro ruim não importa.
	t.Setenv("GH_OPENAPI_TOKEN__A__B__C", "")
	t.Setenv("GH_OPENAPI_TOKEN__Z__C", "SENTINELA-Z")
	dz := &openapi3.T{}
	dz.UnmarshalJSON([]byte(specCom("c")))
	if r, err := Resolve(&registry.Entry{Name: "z", Base: "https://x.example"}, dz); err != nil || fonte(t, r, "c").Cred == nil {
		t.Errorf("sem prefixo: %v", err)
	}
	// Pasta do registro que não se lê (aqui um arquivo no lugar dela, que
	// falha também como root): colisão, a variável não é usada, sem erro.
	t.Setenv("GH_CONFIG_DIR", t.TempDir())
	os.MkdirAll(filepath.Dir(registry.Dir()), 0o700)
	if err := os.WriteFile(registry.Dir(), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r, err := Resolve(&registry.Entry{Name: "z", Base: "https://x.example"}, dz); err != nil || fonte(t, r, "c").Cred != nil || strings.Join(fonte(t, r, "c").Clash, ",") != "(unreadable registry)" {
		t.Errorf("pasta ilegível: %v", err)
	}
}
