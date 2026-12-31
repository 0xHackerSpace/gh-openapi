package catalog

import (
	"slices"
	"testing"
)

// T03 (SPEC-022-01, 10): ValueSecrets só em campo explodido do urlencoded;
// Secret, SecretProps e SecretRequired como antes.
func TestFieldValueSecrets(t *testing.T) {
	creds := `{type: object, properties: {user: {type: string}, password: {type: string}}, const: {user: u, password: S1}}`
	c, _ := Build(loadText(t, `openapi: 3.1.0
info: {title: x, version: '1'}
paths:
  /form:
    post:
      requestBody:
        content:
          application/x-www-form-urlencoded:
            schema:
              type: object
              properties: {creds: `+creds+`, json: `+creds+`}
            encoding:
              creds: {style: form, explode: true}
      responses: {'200': {description: ok}}
  /json:
    post:
      requestBody:
        content:
          application/json:
            schema:
              type: object
              properties: {creds: `+creds+`}
      responses: {'200': {description: ok}}
`), nil)
	n := 0
	for _, e := range c.Entries {
		for _, f := range e.Fields {
			n++
			explodido := e.Op.Path == "/form" && f.Name == "creds"
			if got := f.ValueSecrets; explodido != (len(got.Required) > 0) || !explodido && (got.Keys != nil || got.Values != nil) {
				t.Errorf("%s %s: %+v", e.Op.Path, f.Name, got)
			}
			if explodido && (!slices.Equal(f.ValueSecrets.Keys, []string{"password"}) || !slices.Equal(f.SecretProps, []string{"password"}) || f.SecretRequired != nil) {
				t.Errorf("creds: %+v", f)
			}
			if f.Secret || !explodido && f.SecretProps != nil {
				t.Errorf("%s %s: Secret %v, SecretProps %v", e.Op.Path, f.Name, f.Secret, f.SecretProps)
			}
		}
	}
	if n != 3 {
		t.Fatalf("%d campos", n)
	}
}
