package cmd

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/0xHackerSpace/gh-openapi/internal/registry"
	"github.com/spf13/pflag"
	"go.yaml.in/yaml/v3"
)

const initUsage = `gh openapi init — write a minimal, valid OpenAPI 3.1 template

Usage:
  gh openapi init [FILE] [--title TEXT] [--server URL] [--force]

FILE defaults to openapi.yaml (YAML only). The file is written at the
given path; its directory must exist. An existing file is never overwritten
unless --force is given. Nothing is registered: init only writes the file.

Flags:
      --title TEXT    info.title (default "My API")
      --server URL    servers[0].url, an absolute http(s) URL
                      (default https://api.example.com)
      --force         overwrite an existing file
`

type initDoc struct {
	OpenAPI string                   `yaml:"openapi"`
	Info    initInfo                 `yaml:"info"`
	Servers []initServer             `yaml:"servers"`
	Paths   map[string]initPathItems `yaml:"paths"`
}

type initInfo struct {
	Title   string `yaml:"title"`
	Version string `yaml:"version"`
}

type initServer struct {
	URL string `yaml:"url"`
}

type initPathItems struct {
	Get initOp `yaml:"get"`
}

type initOp struct {
	OperationID string                       `yaml:"operationId"`
	Responses   map[string]initResponseEntry `yaml:"responses"`
}

type initResponseEntry struct {
	Description string `yaml:"description"`
}

func initCmd(args []string, out io.Writer) error {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		_, err := fmt.Fprint(out, initUsage)
		return err
	}
	flags := pflag.NewFlagSet("init", pflag.ContinueOnError)
	title := flags.String("title", "My API", "info.title of the template")
	server := flags.String("server", "https://api.example.com", "servers[0].url of the template")
	force := flags.Bool("force", false, "overwrite an existing file")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 1 {
		return errors.New("usage: gh openapi init [FILE] [--title TEXT] [--server URL] [--force]")
	}
	path := "openapi.yaml"
	if flags.NArg() == 1 {
		path = flags.Arg(0)
	}
	if strings.TrimSpace(*title) == "" {
		return errors.New("--title must not be empty")
	}
	if err := registry.CheckServer(*server); err != nil {
		return err
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	err := enc.Encode(initDoc{
		OpenAPI: "3.1.0",
		Info:    initInfo{Title: *title, Version: "0.1.0"},
		Servers: []initServer{{URL: *server}},
		Paths: map[string]initPathItems{"/items": {Get: initOp{
			OperationID: "listItems",
			Responses:   map[string]initResponseEntry{"200": {Description: "ok"}},
		}}},
	})
	if err == nil {
		err = enc.Close()
	}
	if err != nil {
		return err
	}
	data := buf.Bytes()
	if !*force {
		// shortcut: checagem e rename não são atômicos juntos; uma corrida
		// entre dois init no mesmo caminho pode sobrescrever, o que só importa
		// em uso concorrente.
		if _, err := os.Lstat(path); err == nil {
			return fmt.Errorf("%s already exists; use --force to overwrite it", path)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	if err := writeFileAtomic(path, data, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(out, "Wrote %s.\n\nNext steps:\n  gh openapi list %s\n  gh openapi api add <name> %s\n", path, dotSlash(path), dotSlash(path))
	return nil
}

// dotSlash dá ./ a caminho relativo sem diretório, para o nome não ser lido
// como API registrada (um nome registrado ganha do arquivo).
func dotSlash(p string) string {
	if filepath.IsAbs(p) || strings.ContainsRune(p, filepath.Separator) || strings.HasPrefix(p, ".") {
		return p
	}
	return "." + string(filepath.Separator) + p
}

// writeFileAtomic grava em arquivo temporário na mesma pasta e troca por
// rename, para nunca deixar um arquivo pela metade.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // sem efeito depois do rename
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), perm); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
