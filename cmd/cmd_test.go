package cmd

import (
	"bytes"
	"strings"
	"testing"
)

func TestSemArgumentosMostraAjuda(t *testing.T) {
	var out bytes.Buffer
	if err := Run(nil, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "gh openapi") {
		t.Errorf("ajuda inesperada: %q", out.String())
	}
}

func TestComandoDesconhecido(t *testing.T) {
	var out bytes.Buffer
	if err := Run([]string{"xyz"}, &out); err == nil {
		t.Error("esperava erro para comando desconhecido")
	}
}
