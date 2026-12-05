//go:build e2e

// Package e2e testa a extensão contra um Mealie de teste (ver
// scripts/mealie-ci.sh).
package e2e

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/IanOliv/gh-openapi/cmd"
)

func TestChamadaAutenticadaNoMealie(t *testing.T) {
	url, token := os.Getenv("MEALIE_URL"), os.Getenv("MEALIE_TOKEN")
	if url == "" || token == "" {
		t.Fatal("defina MEALIE_URL e MEALIE_TOKEN")
	}
	// spec mínima: a do próprio Mealie é 3.1, que só abre a partir da fatia 1
	var out bytes.Buffer
	err := cmd.Run([]string{"call", "testdata/mealie-min.yaml", "whoami",
		"--server", url, "-H", "Authorization: Bearer " + token}, &out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "changeme@example.com") {
		t.Error("resposta sem o usuário de teste")
	}
}
