// Package files abre os arquivos de upload (SPEC-006) com segurança: na CLI
// qualquer caminho e a entrada padrão (Any); no servidor MCP só dentro das
// pastas autorizadas ao iniciar (Dirs, por os.Root). Não sabe de spec, rede
// nem MCP.
package files

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"github.com/cli/go-gh/v2/pkg/config"
)

// Opener abre um arquivo comum para leitura. name é o nome sem a pasta (o
// enviado na parte); size é -1 quando desconhecido (entrada padrão). Os
// erros nunca trazem o conteúdo do arquivo.
type Opener interface {
	Open(path string) (r io.ReadCloser, name string, size int64, err error)
}

// Any é o Opener da CLI: qualquer caminho, e "-" lê de stdin uma vez.
func Any(stdin io.Reader) Opener { return &anyOpener{stdin: stdin} }

type anyOpener struct {
	stdin io.Reader
	used  bool
}

// ErrStdinTwice recusa o segundo "-" da mesma chamada (SPEC-006-09).
var ErrStdinTwice = errors.New("- (entrada padrão) só pode ser usado uma vez por chamada")

func (a *anyOpener) Open(path string) (io.ReadCloser, string, int64, error) {
	if path == "-" {
		if a.used {
			return nil, "", 0, ErrStdinTwice
		}
		a.used = true
		return io.NopCloser(a.stdin), "stdin", -1, nil
	}
	if path == "" {
		return nil, "", 0, errors.New("caminho vazio")
	}
	// Stat é só filtro (socket não abre, FIFO não chega a ser aberto); a
	// decisão é o fstat do descritor aberto.
	if fi, err := os.Stat(path); err == nil && !fi.Mode().IsRegular() {
		return nil, "", 0, notRegular(path, fi.Mode())
	}
	f, err := os.OpenFile(path, openFlags, 0)
	if err != nil {
		return nil, "", 0, reason(path, err)
	}
	return regular(f, path)
}

// regular confere no descritor já aberto (fstat) que é arquivo comum: o que
// se lê é exatamente o que foi conferido.
func regular(f *os.File, path string) (io.ReadCloser, string, int64, error) {
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, "", 0, reason(path, err)
	}
	if !fi.Mode().IsRegular() {
		f.Close()
		return nil, "", 0, notRegular(path, fi.Mode())
	}
	return f, filepath.Base(path), fi.Size(), nil
}

func notRegular(path string, m fs.FileMode) error {
	kind := "tipo especial"
	switch {
	case m.IsDir():
		kind = "pasta"
	case m&fs.ModeNamedPipe != 0:
		kind = "pipe"
	case m&fs.ModeSocket != 0:
		kind = "socket"
	case m&fs.ModeDevice != 0:
		kind = "dispositivo"
	case m&fs.ModeSymlink != 0:
		kind = "link simbólico"
	}
	return fmt.Errorf("%s não é arquivo comum (%s)", path, kind)
}

func reason(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("%s não existe", path)
	case errors.Is(err, fs.ErrPermission):
		return fmt.Errorf("%s: sem permissão de leitura", path)
	}
	var pe *fs.PathError
	if errors.As(err, &pe) {
		err = pe.Err
	}
	return fmt.Errorf("%s não pôde ser aberto (%v)", path, err)
}

// OutsideError é a recusa de caminho fora das pastas autorizadas. O texto é
// o mesmo exista ou não o arquivo, e não traz o caminho (SPEC-006-15).
type OutsideError struct{ Dirs []string }

func (e *OutsideError) Error() string {
	return fmt.Sprintf("o caminho está fora da pasta autorizada (%s); nada foi lido", strings.Join(e.Dirs, ", "))
}

// Dirs é o Opener do servidor MCP: só arquivos dentro das pastas
// autorizadas ao iniciar. Caminho relativo vale para a primeira pasta.
type Dirs struct {
	given []string // como informadas (absolutas)
	paths []string // resolvidas (sem links)
	roots []*os.Root
}

// NewDirs valida as pastas e guarda um descritor de cada (renomear a pasta
// depois não troca o alvo). Recusa a raiz, a pasta pessoal e tudo acima
// dela, /proc, /sys, /dev (e dentro deles) e pasta que contém a
// configuração do gh (decisão D2).
func NewDirs(dirs []string) (*Dirs, error) {
	d := &Dirs{}
	for _, dir := range dirs {
		if strings.TrimSpace(dir) == "" {
			d.Close()
			return nil, fmt.Errorf(`--upload-dir "" recusada: caminho vazio`)
		}
		abs, err := filepath.Abs(dir)
		if err != nil {
			d.Close()
			return nil, fmt.Errorf("--upload-dir %s: %v", dir, err)
		}
		real, err := filepath.EvalSymlinks(abs)
		if err != nil {
			d.Close()
			return nil, fmt.Errorf("--upload-dir %s: %v", dir, reason(dir, err))
		}
		if why := refused(real); why != "" {
			d.Close()
			return nil, fmt.Errorf("--upload-dir %s recusada: %s", dir, why)
		}
		if fi, err := os.Stat(real); err != nil || !fi.IsDir() {
			d.Close()
			return nil, fmt.Errorf("--upload-dir %s: não é pasta", dir)
		}
		root, err := os.OpenRoot(real)
		if err != nil {
			d.Close()
			return nil, fmt.Errorf("--upload-dir %s: %v", dir, reason(dir, err))
		}
		d.given, d.paths, d.roots = append(d.given, abs), append(d.paths, real), append(d.roots, root)
	}
	return d, nil
}

// resolved é o caminho absoluto sem links; o limpo quando não existe.
func resolved(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	if r, err := filepath.EvalSymlinks(abs); err == nil {
		return r
	}
	return abs
}

// within diz se child é parent ou fica dentro dele, por segmentos inteiros.
func within(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// refused diz por que a pasta (já resolvida) não pode ser autorizada.
func refused(real string) string {
	if filepath.Dir(real) == real {
		return "é a raiz do sistema"
	}
	home, err := os.UserHomeDir()
	if err == nil && home != "" && (within(real, resolved(home)) || sameOrAbove(real, home)) {
		return "é a pasta pessoal ou fica acima dela"
	}
	if runtime.GOOS != "windows" {
		for _, sp := range []string{"/proc", "/sys", "/dev"} {
			if within(sp, real) {
				return "fica em " + sp + " (sistema de arquivos especial)"
			}
		}
	}
	gh := []string{config.ConfigDir()}
	if home != "" {
		gh = append(gh, filepath.Join(home, ".config", "gh"))
	}
	for _, c := range gh {
		if within(real, resolved(c)) || sameOrAbove(real, c) {
			return "contém a configuração do gh (" + c + ")"
		}
	}
	return ""
}

// sameOrAbove diz se dir é target ou um ancestral dele pela identidade
// (os.SameFile), não pelo texto: pega o que o caminho esconde, como bind
// mount ou outro nome para a mesma pasta.
func sameOrAbove(dir, target string) bool {
	fi, err := os.Stat(dir)
	if err != nil {
		return false
	}
	abs, err := filepath.Abs(target)
	if err != nil {
		return false
	}
	for p := abs; ; p = filepath.Dir(p) {
		if pi, err := os.Stat(p); err == nil && os.SameFile(fi, pi) {
			return true
		}
		if filepath.Dir(p) == p {
			return false
		}
	}
}

// Paths são as pastas autorizadas como informadas, para a ajuda e o aviso.
func (d *Dirs) Paths() []string { return append([]string(nil), d.given...) }

// Close fecha os descritores das pastas.
func (d *Dirs) Close() {
	for _, r := range d.roots {
		r.Close()
	}
}

// Open abre path dentro de uma pasta autorizada. A pasta e o caminho
// relativo são escolhidos sem tocar o disco; o os.Root resolve o resto,
// componente a componente, sem sair da pasta (links e ".." inclusive).
func (d *Dirs) Open(path string) (io.ReadCloser, string, int64, error) {
	outside := &OutsideError{Dirs: d.Paths()}
	if len(d.roots) == 0 {
		return nil, "", 0, outside
	}
	root, rel := d.roots[0], path
	if filepath.IsAbs(path) {
		best, bestLen := -1, 0
		for i := range d.roots {
			for _, dir := range []string{d.given[i], d.paths[i]} {
				// A mais longa vence; nenhuma limpeza do caminho antes.
				if r, ok := strings.CutPrefix(path, dir+string(filepath.Separator)); ok && len(dir) > bestLen {
					best, bestLen, rel = i, len(dir), r
				}
			}
		}
		if best < 0 {
			return nil, "", 0, outside
		}
		root = d.roots[best]
	}
	if !filepath.IsLocal(rel) {
		return nil, "", 0, outside
	}
	classify := func(err error) error {
		var pe *fs.PathError
		if errors.As(err, &pe) {
			if _, ok := pe.Err.(syscall.Errno); ok {
				return reason(path, err)
			}
		}
		// Erro de escape do os.Root (errors.New, sem tipo): fora da pasta.
		return outside
	}
	// Stat é só um filtro barato (não abre FIFO nem dispositivo no caso
	// comum); a decisão é o fstat do descritor aberto.
	fi, err := root.Stat(rel)
	if err != nil {
		return nil, "", 0, classify(err)
	}
	if !fi.Mode().IsRegular() {
		return nil, "", 0, notRegular(path, fi.Mode())
	}
	f, err := root.OpenFile(rel, openFlags, 0)
	if err != nil {
		return nil, "", 0, classify(err)
	}
	return regular(f, path)
}
