//go:build unix

package files

import (
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// open chama o.Open com prazo de 1 s: abrir FIFO ou dispositivo não pode
// travar.
func open(t *testing.T, o Opener, path string) (string, string, int64, error) {
	t.Helper()
	type res struct {
		data, name string
		size       int64
		err        error
	}
	ch := make(chan res, 1)
	go func() {
		r, name, size, err := o.Open(path)
		if err != nil {
			ch <- res{err: err}
			return
		}
		defer r.Close()
		b, err := io.ReadAll(r)
		ch <- res{string(b), name, size, err}
	}()
	select {
	case r := <-ch:
		return r.data, r.name, r.size, r.err
	case <-time.After(time.Second):
		t.Fatalf("Open(%s) travou", path)
		return "", "", 0, nil
	}
}

func write(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func shortDir(t *testing.T) string {
	t.Helper()
	d, err := os.MkdirTemp("", "gf")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(d) })
	return d
}

func wantErr(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("erro %v, esperava %q", err, want)
	}
}

// SPEC-006-09, 18: a CLI abre arquivo comum e recusa o resto, sem travar.
func TestAny(t *testing.T) {
	dir := shortDir(t)
	f := write(t, filepath.Join(dir, "a", "foto.png"), "SENTINELA")
	o := Any(strings.NewReader("da entrada"))
	if data, name, size, err := open(t, o, f); err != nil || data != "SENTINELA" || name != "foto.png" || size != 9 {
		t.Errorf("arquivo: %q %q %d %v", data, name, size, err)
	}
	if data, name, size, err := open(t, o, "-"); err != nil || data != "da entrada" || name != "stdin" || size != -1 {
		t.Errorf("-: %q %q %d %v", data, name, size, err)
	}
	if _, _, _, err := open(t, o, "-"); !errors.Is(err, ErrStdinTwice) {
		t.Errorf("segundo -: %v", err)
	}
	fifo := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	sock := filepath.Join(dir, "s")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	semLer := filepath.Join(dir, "semler")
	write(t, semLer, "x")
	os.Chmod(semLer, 0)
	for path, want := range map[string]string{
		filepath.Join(dir, "a"):      "(directory)",
		fifo:                         "(pipe)",
		sock:                         "(socket)",
		"/dev/null":                  "(device)",
		filepath.Join(dir, "nenhum"): "does not exist",
		"":                           "empty path",
	} {
		_, _, _, err := open(t, Any(nil), path)
		wantErr(t, err, want)
		if err != nil && strings.Contains(err.Error(), "SENTINELA") {
			t.Error("conteúdo no erro")
		}
	}
	if os.Geteuid() != 0 {
		_, _, _, err := open(t, Any(nil), semLer)
		wantErr(t, err, "no read permission")
	}
}

// SPEC-006-14, 15: Dirs só lê dentro das pastas; a recusa é a mesma exista
// ou não o alvo, e o alvo de fora nunca é aberto.
func TestDirs(t *testing.T) {
	base := shortDir(t)
	a := filepath.Join(base, "a")
	breal := filepath.Join(base, "b-real")
	blink := filepath.Join(base, "b")
	out := filepath.Join(base, "out")
	write(t, filepath.Join(a, "x.txt"), "AAA")
	write(t, filepath.Join(a, "sub", "y.txt"), "SUB")
	write(t, filepath.Join(breal, "z.txt"), "BBB")
	secret := write(t, filepath.Join(out, "secret"), "SEGREDO")
	if err := os.Symlink(breal, blink); err != nil {
		t.Fatal(err)
	}
	links := map[string]string{
		"fora":       "../out/secret",
		"fora-nada":  "../out/nada",
		"abs":        secret,
		"abs-nada":   filepath.Join(out, "nada"),
		"meio":       "../out",
		"null":       "/dev/null",
		"dentro":     "sub/y.txt",
		"abs-dentro": filepath.Join(a, "x.txt"),
	}
	for name, target := range links {
		if err := os.Symlink(target, filepath.Join(a, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := syscall.Mkfifo(filepath.Join(a, "fifo"), 0o600); err != nil {
		t.Fatal(err)
	}

	d, err := NewDirs([]string{a, blink})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if got := strings.Join(d.Paths(), ","); got != a+","+blink {
		t.Errorf("Paths: %s", got)
	}
	for path, want := range map[string]string{
		"x.txt":                       "AAA",
		"sub/y.txt":                   "SUB",
		"sub/../x.txt":                "AAA",
		"dentro":                      "SUB",
		filepath.Join(a, "x.txt"):     "AAA",
		filepath.Join(blink, "z.txt"): "BBB",
		filepath.Join(breal, "z.txt"): "BBB",
	} {
		if data, _, _, err := open(t, d, path); err != nil || data != want {
			t.Errorf("%s: %q %v", path, data, err)
		}
	}

	check := func() {
		t.Helper()
		var first string
		for _, path := range []string{
			"../out/secret", "../out/nada", secret, filepath.Join(out, "nada"),
			a + "/../out/secret", "fora", "fora-nada", "abs", "abs-nada", "meio/secret", "meio/nada",
			"null", "abs-dentro", "/etc/passwd", "", a,
		} {
			_, _, _, err := open(t, d, path)
			var oe *OutsideError
			if !errors.As(err, &oe) {
				t.Errorf("%q: %v, esperava fora da pasta", path, err)
				continue
			}
			if first == "" {
				first = err.Error()
			}
			if err.Error() != first || strings.Contains(err.Error(), "SEGREDO") || strings.Contains(err.Error(), out) {
				t.Errorf("%q: texto diferente ou com o caminho: %v", path, err)
			}
		}
		if !strings.Contains(first, "outside the authorized directory ("+a+", "+blink+"); nothing was read") {
			t.Errorf("texto: %s", first)
		}
	}
	check()
	// Alvo sem permissão: a recusa não muda (nada foi aberto lá).
	os.Chmod(secret, 0)
	os.Chmod(out, 0)
	check()
	os.Chmod(out, 0o700)
	os.Chmod(secret, 0o600)

	for path, want := range map[string]string{"fifo": "(pipe)", "sub": "(directory)", "nenhum": "does not exist"} {
		_, _, _, err := open(t, d, path)
		wantErr(t, err, want)
	}

	// Arquivo trocado por link para fora entre duas chamadas.
	swap := write(t, filepath.Join(a, "swap"), "OK")
	if data, _, _, err := open(t, d, "swap"); err != nil || data != "OK" {
		t.Fatalf("swap: %q %v", data, err)
	}
	os.Remove(swap)
	os.Symlink(secret, swap)
	if _, _, _, err := open(t, d, "swap"); err == nil || strings.Contains(err.Error(), "SEGREDO") {
		t.Errorf("swap por link: %v", err)
	}

	// Pasta trocada por link depois da partida: vale o descritor.
	os.Rename(a, a+"-old")
	os.Symlink(out, a)
	if data, _, _, err := open(t, d, "x.txt"); err != nil || data != "AAA" {
		t.Errorf("pasta renomeada: %q %v", data, err)
	}
	if _, _, _, err := open(t, d, "secret"); err == nil {
		t.Error("pasta trocada por link leu o arquivo de fora")
	}
}

// SPEC-006-16: recusas da partida (D2).
func TestNewDirsRecusa(t *testing.T) {
	base := shortDir(t)
	home := filepath.Join(base, "casa")
	cfg := filepath.Join(base, "cfgpai", "gh")
	ok := filepath.Join(home, "fotos")
	os.MkdirAll(ok, 0o700)
	os.MkdirAll(cfg, 0o700)
	t.Setenv("HOME", home)
	t.Setenv("GH_CONFIG_DIR", cfg)
	arq := write(t, filepath.Join(base, "arq"), "x")
	for dir, want := range map[string]string{
		"/":                           "root",
		home:                          "home directory",
		base:                          "home directory",
		"/proc/self":                  "/proc",
		"/dev":                        "/dev",
		"/sys":                        "/sys",
		filepath.Join(base, "cfgpai"): "gh configuration",
		cfg:                           "gh configuration",
		arq:                           "not a directory",
		filepath.Join(base, "nada"):   "does not exist",
		"":                            "empty path",
		"  ":                          "empty path",
	} {
		if _, err := NewDirs([]string{dir}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, esperava %q", dir, err, want)
		}
	}
	// Uma recusada derruba todas.
	if _, err := NewDirs([]string{ok, "/"}); err == nil {
		t.Error("lista com / aceita")
	}
	d, err := NewDirs([]string{ok})
	if err != nil {
		t.Fatal(err)
	}
	d.Close()
}

// sameOrAbove compara pela identidade da pasta, não pelo texto: o alvo
// por outro nome (link) ainda é reconhecido.
func TestSameOrAbove(t *testing.T) {
	base := shortDir(t)
	home := filepath.Join(base, "casa")
	os.MkdirAll(filepath.Join(home, "fotos"), 0o700)
	os.MkdirAll(filepath.Join(base, "outra"), 0o700)
	os.Symlink(home, filepath.Join(base, "apelido"))
	alvo := filepath.Join(base, "apelido", "fotos")
	for dir, want := range map[string]bool{
		home:                         true,
		base:                         true,
		filepath.Join(home, "fotos"): true,
		filepath.Join(base, "outra"): false,
		filepath.Join(base, "nada"):  false,
	} {
		if got := sameOrAbove(dir, alvo); got != want {
			t.Errorf("%s: %v", dir, got)
		}
	}
}
