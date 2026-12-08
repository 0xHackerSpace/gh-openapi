package keystore

import (
	"bufio"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cli/go-gh/v2/pkg/config"
)

const helperEnv = "GH_OPENAPI_TESTE_TRAVA"

// helperLock é o subprocesso: trava a API, avisa e espera a entrada fechar
// ou o processo ser morto.
func helperLock() {
	unlock, err := Lock(context.Background(), os.Getenv(helperEnv))
	if err != nil {
		os.Stdout.WriteString("erro\n")
		os.Exit(1)
	}
	os.Stdout.WriteString("travado\n")
	io.Copy(io.Discard, os.Stdin)
	unlock()
}

// T03: outro processo com a trava faz este esperar; a morte dele solta a
// trava; o arquivo é vazio, 0600, numa pasta 0700 (SPEC-008-29).
func TestLockEntreProcessos(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), helperEnv+"=api-trava")
	in, _ := cmd.StdinPipe()
	defer in.Close()
	out, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if l, _ := bufio.NewReader(out).ReadString('\n'); l != "travado\n" {
		t.Fatalf("subprocesso: %q", l)
	}
	old := lockWait
	lockWait = 300 * time.Millisecond
	t.Cleanup(func() { lockWait = old })
	start := time.Now()
	if _, err := Lock(context.Background(), "api-trava"); err == nil || !strings.Contains(err.Error(), "api-trava") {
		t.Fatalf("trava ocupada: %v", err)
	}
	if time.Since(start) < 250*time.Millisecond {
		t.Error("não esperou")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Lock(ctx, "api-trava"); err == nil {
		t.Error("ctx vencido deveria falhar")
	}
	// Outra API não espera.
	if u, err := Lock(context.Background(), "outra-api"); err != nil {
		t.Fatal(err)
	} else {
		u()
	}

	cmd.Process.Kill()
	cmd.Wait()
	lockWait = 5 * time.Second
	unlock, err := Lock(context.Background(), "api-trava")
	if err != nil {
		t.Fatalf("depois da morte do subprocesso: %v", err)
	}
	unlock()

	dir := filepath.Join(config.ConfigDir(), "openapi", "locks")
	if st, err := os.Stat(dir); err != nil || st.Mode().Perm() != 0o700 {
		t.Errorf("pasta: %v %v", st.Mode(), err)
	}
	if st, err := os.Stat(filepath.Join(dir, "api-trava.lock")); err != nil || st.Mode().Perm() != 0o600 || st.Size() != 0 {
		t.Errorf("arquivo: %v %v", st, err)
	}
}
