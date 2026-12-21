package credential_test

import (
	"net/url"
	"reflect"
	"testing"
	"time"

	. "github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
)

func load(t *testing.T, path string) *openapi3.T {
	t.Helper()
	doc, err := spec.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestSchemes(t *testing.T) {
	doc := load(t, "../../testdata/auth.yaml")
	sendable, refused := Schemes(doc)
	want := []Scheme{
		{Name: "bearerAuth", Kind: Bearer, Header: "Authorization"}, // security global primeiro
		{Name: "chaveApi", Kind: APIKey, Header: "X-API-Key"},
		{Name: "oauth", Kind: Bearer, Header: "Authorization"},
		{Name: "oidc", Kind: Bearer, Header: "Authorization"},
	}
	if !reflect.DeepEqual(sendable, want) {
		t.Errorf("enviáveis:\n%+v\nquer\n%+v", sendable, want)
	}
	wantRef := []string{"basico (http basic)", "mtls (mutualTLS)", "naQuery (apiKey in query)", "noCookie (apiKey in cookie)"}
	if !reflect.DeepEqual(refused, wantRef) {
		t.Errorf("recusados: %v", refused)
	}
	if h := Headers(doc); !reflect.DeepEqual(h, []string{"Authorization", "X-API-Key"}) {
		t.Errorf("Headers: %v", h)
	}

	// Sem securitySchemes: bearer padrão.
	pet := load(t, "../../testdata/petstore.yaml")
	if s, r := Schemes(pet); len(s) != 1 || s[0] != (Scheme{Kind: Bearer, Header: "Authorization"}) || r != nil {
		t.Errorf("sem securitySchemes: %+v %v", s, r)
	}

	// Tipo desconhecido é recusado.
	odd := &openapi3.T{Components: &openapi3.Components{SecuritySchemes: openapi3.SecuritySchemes{
		"x": {Value: &openapi3.SecurityScheme{Type: "outro"}},
		"y": {Value: &openapi3.SecurityScheme{Type: "apiKey", In: "header"}}, // sem nome de header
	}}}
	if s, r := Schemes(odd); len(s) != 0 || !reflect.DeepEqual(r, []string{"x (outro)", "y (apiKey in header)"}) {
		t.Errorf("desconhecido: %+v %v", s, r)
	}
}

func TestRequires(t *testing.T) {
	doc := load(t, "../../testdata/auth.yaml")
	op := func(path, method string) *openapi3.Operation { return doc.Paths.Value(path).GetOperation(method) }
	bearer := Scheme{Name: "bearerAuth", Kind: Bearer, Header: "Authorization"}
	chave := Scheme{Name: "chaveApi", Kind: APIKey, Header: "X-API-Key"}
	for _, c := range []struct {
		path string
		s    Scheme
		want bool
	}{
		{"/itens", bearer, true},    // global
		{"/itens", chave, false},    // global cita outro
		{"/publico", bearer, false}, // security: []
		{"/chave", chave, true},     // da operação
		{"/chave", bearer, false},   // a da operação vence a global
	} {
		if got := Requires(doc, op(c.path, "GET"), c.s); got != c.want {
			t.Errorf("%s %s: %v", c.path, c.s.Name, got)
		}
	}
	pet := load(t, "../../testdata/petstore.yaml")
	if !Requires(pet, pet.Paths.Value("/pets").Get, Scheme{Kind: Bearer, Header: "Authorization"}) {
		t.Error("spec sem securitySchemes deveria exigir")
	}
	// securitySchemes sem security em lugar nenhum: nada exige.
	solto := &openapi3.T{Components: &openapi3.Components{SecuritySchemes: openapi3.SecuritySchemes{
		"t": {Value: &openapi3.SecurityScheme{Type: "http", Scheme: "bearer"}}}}}
	if Requires(solto, &openapi3.Operation{}, Scheme{Name: "t"}) {
		t.Error("sem security não deveria exigir")
	}
}

func TestOrigin(t *testing.T) {
	o := func(s string) string {
		u, err := url.Parse(s)
		if err != nil {
			t.Fatal(err)
		}
		return Origin(u)
	}
	for in, want := range map[string]string{
		"https://API.Example.com/x":   "https://api.example.com:443",
		"https://api.example.com:443": "https://api.example.com:443",
		"http://h":                    "http://h:80",
		"HTTP://h:8080/a?b":           "http://h:8080",
		"http://[::1]:9/":             "http://[::1]:9",
	} {
		if got := o(in); got != want {
			t.Errorf("%s: %s, quer %s", in, got, want)
		}
	}
	base := o("https://api.example.com")
	for _, other := range []string{"https://x.api.example.com", "https://api.example.com:8443", "http://api.example.com", "https://example.com", "https://apİ.example.com"} {
		if o(other) == base {
			t.Errorf("%s deveria ser outra origem", other)
		}
	}
	if OriginOf("não é url") != "" || OriginOf("https://h") != "https://h:443" {
		t.Error("OriginOf")
	}
}

func TestLoopback(t *testing.T) {
	for h, want := range map[string]bool{
		"localhost": true, "LOCALHOST": true, "127.0.0.1": true, "127.0.0.5": true, "::1": true, "[::1]": true,
		"localhost.evil": false, "10.0.0.1": false, "0.0.0.0": false, "api.example": false, "": false,
	} {
		if Loopback(h) != want {
			t.Errorf("%q: %v", h, !want)
		}
	}
}

func TestEnvName(t *testing.T) {
	for in, want := range map[string]string{
		"mealie-casa": "GH_OPENAPI_TOKEN_MEALIE_CASA",
		"api2":        "GH_OPENAPI_TOKEN_API2",
		"a-b-3":       "GH_OPENAPI_TOKEN_A_B_3",
	} {
		if got := EnvName(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
}

// SPEC-008-25, 28: vence em até 60 s; sem validade nunca vence.
func TestExpiring(t *testing.T) {
	now := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	for secs, want := range map[int]bool{61: false, 60: true, 59: true, 0: true, -10: true} {
		if got := (&OAuth{Expiry: now.Add(time.Duration(secs) * time.Second)}).Expiring(now); got != want {
			t.Errorf("%d s: %v", secs, got)
		}
	}
	if (&OAuth{}).Expiring(now) {
		t.Error("validade desconhecida não vence")
	}
}
