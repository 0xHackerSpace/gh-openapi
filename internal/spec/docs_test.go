package spec

import (
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// SPEC-014-16, 20 a 23.
func TestDocLink(t *testing.T) {
	longa := "https://docs.example.com/" + strings.Repeat("a", 250) + "?x=1&y=a@b#parte"
	if got := DocLink(nil); got != "" {
		t.Errorf("nil: %q", got)
	}
	for _, c := range []struct{ url, desc, want string }{
		{"https://docs.example.com/a", "", "https://docs.example.com/a"},
		{"HTTP://docs.example.com/a", "um\ndois", "HTTP://docs.example.com/a — um"},
		{"https://docs.example.com", "\x1b[31ma\u202eb\u200bc", "https://docs.example.com — [31ma b c"},
		{"https://usuario:SENHA-falsa@docs.example.com/a?q=1#f", "", "https://docs.example.com/a?q=1#f"},
		{"https://@docs.example.com/a", "", "https://docs.example.com/a"},
		{"https://docs.example.com/?mail=a@b", "", "https://docs.example.com/?mail=a@b"},
		{longa, "", longa},
		{"/relativa", "d", ""},
		{"//docs.example.com/a", "d", ""},
		{"ftp://docs.example.com/a", "", ""},
		{"mailto:a@example.com", "", ""},
		{"http:///caminho", "", ""},
		{"http://:80/", "", ""},
		{"https://usuario:SENHA-falsa@docs.example.com/%zz", "d", ""},
		{"https://docs.example.com/a b", "", ""},
		{"https://docs.example.com/\u202e", "", ""},
		{"https://docs.example.com/\u200b", "", ""},
		{"https://docs.example.com/\x1b", "", ""},
		{"https://docs.example.com/\n", "", ""},
		{"", "d", ""},
	} {
		got := DocLink(&openapi3.ExternalDocs{URL: c.url, Description: c.desc})
		if got != c.want {
			t.Errorf("%q: %q, esperava %q", c.url, got, c.want)
		}
	}
}
