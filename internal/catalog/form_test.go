package catalog

import (
	"strings"
	"testing"
)

// SPEC-017-02, 05, 62: BodyForm com os campos como os do JSON, marca de
// senha, e o urlencoded que não é objeto recusado com o motivo.
func TestCatalogoForm(t *testing.T) {
	c, _ := Build(load(t, "../../testdata/form-31.yaml"), nil)
	e := entry(t, c, "POST /token")
	if e.Body.Kind != BodyForm || e.Body.MediaType != "application/x-www-form-urlencoded; charset=utf-8" || !e.Body.Required {
		t.Fatalf("token: %+v", e.Body)
	}
	got := map[string]Field{}
	for _, f := range e.Fields {
		got[f.Name] = f
	}
	for name, want := range map[string]struct {
		flag, noFlag string
		secret       bool
	}{
		"username":      {"username", "", false},
		"client_secret": {"client-secret", "", true},
		"password":      {"", "flag name same as another field", true},
		"Password":      {"", "flag name same as another field", true},
		"passwd":        {"passwd", "", false},
		"creds":         {"", "object, list or composition", false},
	} {
		f := got[name]
		if f.Flag != want.flag || f.NoFlag != want.noFlag || f.Secret != want.secret {
			t.Errorf("%s: %+v", name, f)
		}
	}
	if e := entry(t, c, "POST /texto"); e.Body.Kind != BodyUnsupported || !strings.Contains(e.Body.Reason, "schema is not an object (string)") {
		t.Errorf("texto: %+v", e.Body)
	}
	for k, kind := range map[string]string{"POST /misto-json": BodyJSON, "POST /misto-multipart": BodyMultipart, "POST /xml": BodyForm, "POST /semschema": BodyForm, "POST /cores": BodyForm} {
		if e := entry(t, c, k); e.Body.Kind != kind {
			t.Errorf("%s: %+v", k, e.Body)
		}
	}
	for _, f := range entry(t, c, "POST /misto-json").Fields {
		if f.Secret {
			t.Errorf("campo de JSON marcado como senha: %+v", f)
		}
	}
}
