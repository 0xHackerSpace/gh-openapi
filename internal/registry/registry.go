// Package registry guarda as APIs registradas por nome: um arquivo JSON por
// API em <config do gh>/openapi/apis, com o instantâneo da spec e o endereço
// base fixado no registro. Não escreve em terminal: devolve valores e erros.
package registry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/IanOliv/gh-openapi/internal/spec"
	"github.com/cli/go-gh/v2/pkg/config"
	"github.com/getkin/kin-openapi/openapi3"
)

// Entry é uma API registrada. Não há campo de credencial nem de header.
type Entry struct {
	Name       string    `json:"name"`
	Source     string    `json:"source"`    // URL ou caminho absoluto
	Base       string    `json:"base"`      // endereço base das chamadas
	BaseFrom   string    `json:"base_from"` // informado, servers ou origem
	OpenAPI    string    `json:"openapi"`
	Title      string    `json:"title"`
	APIVersion string    `json:"api_version"`
	Operations int       `json:"operations"`
	UpdatedAt  time.Time `json:"updated_at"`
	Spec       string    `json:"spec"` // instantâneo de spec.Read
}

// Origens do endereço base.
const (
	BaseInformado = "informado"
	BaseServers   = "servers"
	BaseOrigem    = "origem"
)

// ErrNotRegistered marca o erro de nome sem registro.
var ErrNotRegistered = errors.New("não está registrada")

func notRegistered(name string) error {
	return fmt.Errorf("API `%s` %w; veja `gh openapi api list`", name, ErrNotRegistered)
}

var (
	nameRe   = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	reserved = map[string]bool{"list": true, "show": true, "call": true, "help": true, "api": true}
)

// ValidName aceita letras minúsculas, dígitos e hífen, começando por letra,
// e recusa os nomes dos comandos da extensão.
func ValidName(name string) error {
	if !nameRe.MatchString(name) {
		return fmt.Errorf("nome inválido %q: use letras minúsculas, dígitos e hífen, começando por letra (ex.: mealie)", name)
	}
	if reserved[name] {
		return fmt.Errorf("nome reservado %q: list, show, call, help e api são comandos da extensão", name)
	}
	return nil
}

// ValidNewName é ValidName para um registro novo: recusa também mcp, o
// comando que serve MCP (SPEC-004-04). Fica fora de ValidName para um
// registro antigo com esse nome seguir em list, show, call e api.
func ValidNewName(name string) error {
	if err := ValidName(name); err != nil {
		return err
	}
	if name == "mcp" {
		return fmt.Errorf("nome reservado %q: é comando da extensão (gh openapi mcp)", name)
	}
	return nil
}

// Dir é a pasta dos registros.
func Dir() string {
	return filepath.Join(config.ConfigDir(), "openapi", "apis")
}

func file(name string) string {
	return filepath.Join(Dir(), name+".json")
}

// AliasFile é o arquivo de apelidos da API, editado pela pessoa.
func AliasFile(name string) string {
	return filepath.Join(Dir(), name+".aliases")
}

// Aliases devolve o conteúdo do arquivo de apelidos, ou nil sem erro quando
// ele não existe.
func Aliases(name string) ([]byte, error) {
	if err := ValidName(name); err != nil {
		return nil, err
	}
	b, err := os.ReadFile(AliasFile(name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return b, err
}

// Get lê o registro de uma API.
func Get(name string) (*Entry, error) {
	if err := ValidName(name); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(file(name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, notRegistered(name)
	}
	if err != nil {
		return nil, err
	}
	var e Entry
	if err := json.Unmarshal(data, &e); err != nil {
		return nil, fmt.Errorf("registro de %q ilegível: %w", name, err)
	}
	return &e, nil
}

// List devolve os registros ordenados por nome.
func List() ([]*Entry, error) {
	files, err := os.ReadDir(Dir())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []*Entry
	for _, f := range files {
		name, ok := strings.CutSuffix(f.Name(), ".json")
		if !ok || f.IsDir() || ValidName(name) != nil {
			continue
		}
		e, err := Get(name)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Remove apaga o registro de uma API e, se existir, o arquivo de apelidos
// dela, para que um novo registro do mesmo nome não os reviva.
func Remove(name string) error {
	if err := ValidName(name); err != nil {
		return err
	}
	err := os.Remove(file(name))
	if errors.Is(err, fs.ErrNotExist) {
		return notRegistered(name)
	}
	if err != nil {
		return err
	}
	if err := os.Remove(AliasFile(name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// rename é trocável em teste para simular falha antes da troca do arquivo.
var rename = os.Rename

// Save grava o registro de forma atômica: arquivo temporário na mesma pasta
// e rename. Pasta 0700, arquivo 0600.
func Save(e *Entry) error {
	if err := ValidName(e.Name); err != nil {
		return err
	}
	if err := os.MkdirAll(Dir(), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(Dir(), "."+e.Name+"-*.tmp") // CreateTemp já cria com 0600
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
	return rename(tmp.Name(), file(e.Name))
}

func isURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// checkURL recusa URL com credencial embutida. A mensagem não repete a URL,
// para não imprimir a senha.
func checkURL(what, s string) error {
	if u, err := url.Parse(s); err == nil && u.User != nil {
		return fmt.Errorf("%s com credencial embutida (usuário:senha@) é recusada", what)
	}
	return nil
}

// Insecure diz se a origem é http:// (sem TLS), para o aviso da CLI.
func Insecure(source string) bool {
	u, err := url.Parse(source)
	return err == nil && u.Scheme == "http"
}

// baseFor escolhe o endereço base (SPEC-001-28): o informado; senão o
// primeiro servers absoluto; senão, com origem URL, o primeiro servers
// relativo resolvido contra ela ("" vale "/", "//host" ganha o esquema da
// origem) ou o esquema+host da origem. Variáveis de servers são trocadas
// pelo default; sem default, é erro. Origem em arquivo sem base absoluta é
// erro. source é o endereço final de onde a spec foi lida.
func baseFor(doc *openapi3.T, source, server string) (string, string, error) {
	if server != "" {
		if !isURL(server) {
			return "", "", fmt.Errorf("--server deve ser uma URL http(s) absoluta")
		}
		if err := checkURL("--server", server); err != nil {
			return "", "", err
		}
		return strings.TrimRight(server, "/"), BaseInformado, nil
	}
	var relative *url.URL
	for _, s := range doc.Servers {
		raw, err := expand(s)
		if err != nil {
			return "", "", err
		}
		if raw == "" {
			raw = "/" // servers url vazio (ex.: NetBox) é a raiz da origem
		}
		u, err := url.Parse(raw)
		if err != nil {
			continue
		}
		if isURL(raw) {
			if err := checkURL("servers da spec", raw); err != nil {
				return "", "", err
			}
			return strings.TrimRight(raw, "/"), BaseServers, nil
		}
		if relative == nil && u.Scheme == "" {
			relative = u
		}
	}
	if !isURL(source) {
		return "", "", fmt.Errorf("a spec não declara um servidor absoluto; informe --server")
	}
	src, _ := url.Parse(source)
	if relative == nil {
		relative = &url.URL{Path: "/"}
	}
	base := src.ResolveReference(relative)
	base.User = nil
	return strings.TrimRight(base.String(), "/"), BaseOrigem, nil
}

var varRe = regexp.MustCompile(`\{([^}]*)\}`)

// expand troca as variáveis de um server pelo default.
func expand(s *openapi3.Server) (string, error) {
	var missing string
	out := varRe.ReplaceAllStringFunc(s.URL, func(m string) string {
		name := m[1 : len(m)-1]
		if v, ok := s.Variables[name]; ok && v != nil && v.Default != "" {
			return v.Default
		}
		if missing == "" {
			missing = name
		}
		return m
	})
	if missing != "" {
		return "", fmt.Errorf("servers da spec usa a variável {%s} sem default (%s); informe --server", missing, s.URL)
	}
	return out, nil
}

// Prepare lê a origem e monta o registro sem gravar, para a CLI mostrar e
// confirmar antes. Devolve também os avisos de validação (até 5) e o total.
func Prepare(name, source, server string) (*Entry, []string, int, error) {
	if err := ValidName(name); err != nil {
		return nil, nil, 0, err
	}
	if err := checkURL("URL de origem", source); err != nil {
		return nil, nil, 0, err
	}
	if !isURL(source) {
		abs, err := filepath.Abs(source)
		if err != nil {
			return nil, nil, 0, err
		}
		source = abs
	}
	doc, data, final, err := spec.Read(source)
	if err != nil {
		return nil, nil, 0, fmt.Errorf("não foi possível abrir a spec: %w", err)
	}
	base, from, err := baseFor(doc, final, server)
	if err != nil {
		return nil, nil, 0, err
	}
	warnings, total := spec.Warnings(context.Background(), doc)
	e := &Entry{
		Name:       name,
		Source:     source,
		Base:       base,
		BaseFrom:   from,
		OpenAPI:    doc.OpenAPI,
		Operations: len(spec.Operations(doc)),
		UpdatedAt:  time.Now().UTC().Truncate(time.Second),
		Spec:       string(data),
	}
	if doc.Info != nil {
		e.Title, e.APIVersion = doc.Info.Title, doc.Info.Version
	}
	return e, warnings, total, nil
}

// Resolve abre o que foi passado no lugar da spec (SPEC-001-31): nome
// registrado (pelo instantâneo, sem ler a origem); URL http(s); arquivo
// existente; nome válido sem registro dá erro. base e Entry só vêm quando
// o argumento é um registro.
func Resolve(arg string) (*openapi3.T, string, *Entry, error) {
	if ValidName(arg) == nil {
		e, err := Get(arg)
		if err == nil {
			doc, err := spec.LoadSnapshot([]byte(e.Spec))
			if err != nil {
				return nil, "", nil, fmt.Errorf("registro de %q: %w", arg, err)
			}
			return doc, e.Base, e, nil
		}
		if !errors.Is(err, ErrNotRegistered) {
			return nil, "", nil, err
		}
		if _, statErr := os.Stat(arg); statErr != nil {
			return nil, "", nil, err
		}
	}
	doc, err := spec.Load(arg)
	return doc, "", nil, err
}
