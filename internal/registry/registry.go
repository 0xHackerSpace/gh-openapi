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

	"github.com/0xHackerSpace/gh-openapi/internal/spec"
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
	// Escolha de servers (SPEC-011-13): o item (a partir de 1) quando a base
	// vem de um item de servers ou houve escolha por flag; ServerChosen diz
	// se houve --server-item ou --server-var, e ServerVars são os valores
	// de --server-var. Registro anterior não tem os campos.
	ServerItem   int               `json:"server_item,omitempty"`
	ServerChosen bool              `json:"server_chosen,omitempty"`
	ServerVars   map[string]string `json:"server_vars,omitempty"`
}

// Choice é a escolha gravada, para a chamada e o MCP.
func (e *Entry) Choice() spec.ServerChoice {
	return spec.ServerChoice{Item: e.ServerItem, Vars: e.ServerVars}
}

// Origens do endereço base.
const (
	BaseInformado = "informado"
	BaseServers   = "servers"
	BaseOrigem    = "origem"
)

// ErrNotRegistered marca o erro de nome sem registro.
var ErrNotRegistered = errors.New("is not registered")

func notRegistered(name string) error {
	return fmt.Errorf("API `%s` %w; see `gh openapi api list`", name, ErrNotRegistered)
}

var (
	nameRe   = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	reserved = map[string]bool{"list": true, "show": true, "call": true, "help": true, "api": true}
)

// ValidName aceita letras minúsculas, dígitos e hífen, começando por letra,
// e recusa os nomes dos comandos da extensão.
func ValidName(name string) error {
	if !nameRe.MatchString(name) {
		return fmt.Errorf("invalid name %q: use lowercase letters, digits and hyphens, starting with a letter (e.g. mealie)", spec.NoUser(name))
	}
	if reserved[name] {
		return fmt.Errorf("reserved name %q: list, show, call, help and api are extension commands", name)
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
	// component:schemas já cai em nameRe (":"); fica aqui para a lista dos
	// comandos reservados ficar inteira (SPEC-010).
	if name == "mcp" || name == "init" || name == "component:schemas" {
		return fmt.Errorf("reserved name %q: it is an extension command (gh openapi %s)", name, name)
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
		return nil, fmt.Errorf("registration of %q unreadable: %w", name, err)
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

// Names são os nomes das APIs registradas, em ordem, sem abrir os
// registros: um registro ruim não impede de ver os outros.
func Names() ([]string, error) {
	files, err := os.ReadDir(Dir())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, f := range files {
		if name, ok := strings.CutSuffix(f.Name(), ".json"); ok && !f.IsDir() && ValidName(name) == nil {
			out = append(out, name)
		}
	}
	sort.Strings(out)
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
		return fmt.Errorf("%s with embedded credential (user:password@) is refused", what)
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
// pelo default. Um item que não expande (variável sem default), não vira
// URL válida ou que spec.Unusable recusa (outro esquema, relativo sem "/",
// query; #65) é pulado; se nenhum servir, o erro é o do primeiro que falhou,
// nunca a origem calada (SPEC-007-44, 45). Usuário e senha em item http(s)
// absoluto param com erro. Origem em arquivo sem base
// absoluta é erro. Swagger 2.0 só com schemes ws/wss não tem base
// (SPEC-007-09). source é o endereço final de onde a spec foi lida. O segundo
// valor diz de onde veio o host: "//host" conta como servers (#61).
func baseFor(doc *openapi3.T, source, server string) (string, string, error) {
	base, from, _, err := baseChoice(doc, source, server, spec.ServerChoice{})
	return base, from, err
}

// baseChoice é baseFor com a escolha das flags (SPEC-011-02, 04, 05) e o
// item usado (a partir de 1; 0 quando a base não vem de um item de
// servers). Sem escolha, a regra é a de baseFor; no Swagger 2.0, o item
// padrão de spec.RootServers.
func baseChoice(doc *openapi3.T, source, server string, c spec.ServerChoice) (string, string, int, error) {
	if server != "" {
		if !c.Empty() {
			return "", "", 0, errors.New("use --server or --server-var/--server-item, not both")
		}
		if err := spec.CheckServer(server); err != nil {
			return "", "", 0, err
		}
		return strings.TrimRight(server, "/"), BaseInformado, 0, nil
	}
	if why := spec.NoBase(doc); why != "" {
		return "", "", 0, fmt.Errorf("%s; provide --server", why)
	}
	list, def := spec.RootServers(doc)
	i, raw, u, err := spec.PickServer(list, c, nil, def, nil)
	if err != nil {
		// Erro de flag já diz o que fazer; o do item pede --server, com a
		// mesma frase da chamada direta (#72).
		if strings.HasPrefix(err.Error(), "--server-") {
			return "", "", 0, err
		}
		return "", "", 0, fmt.Errorf("%w; provide --server", err)
	}
	if u != nil && u.Scheme != "" {
		return strings.TrimRight(raw, "/"), BaseServers, i + 1, nil
	}
	if !isURL(source) {
		return "", "", 0, fmt.Errorf("the spec does not declare an absolute server; provide --server")
	}
	src, _ := url.Parse(source)
	relative := &url.URL{Path: "/"}
	if u != nil {
		relative = u
	}
	base := src.ResolveReference(relative)
	base.User = nil
	from, item := BaseOrigem, 0
	if relative.Host != "" {
		from, item = BaseServers, i+1
	}
	if !c.Empty() {
		item = i + 1
	}
	return strings.TrimRight(base.String(), "/"), from, item, nil
}

// ChoiceError marca a recusa que vem da escolha de servers (--server-item,
// --server-var ou a gravada), para o api refresh indicar api add --force.
type ChoiceError struct{ Err error }

func (e *ChoiceError) Error() string { return e.Err.Error() }
func (e *ChoiceError) Unwrap() error { return e.Err }

// Prepare lê a origem e monta o registro sem gravar, para a CLI mostrar e
// confirmar antes. Devolve também os avisos de validação (até 5) e o total.
// choice é a escolha de --server-item e --server-var (SPEC-011-13); em
// api refresh, a gravada (SPEC-011-15).
func Prepare(name, source, server string, choice ...spec.ServerChoice) (*Entry, []string, int, error) {
	var c spec.ServerChoice
	if len(choice) > 0 {
		c = choice[0]
	}
	if err := ValidName(name); err != nil {
		return nil, nil, 0, err
	}
	if err := checkURL("source URL", source); err != nil {
		return nil, nil, 0, err
	}
	// Antes do filepath.Abs, que faria da URL inválida um caminho.
	if err := spec.CheckURL(source); err != nil {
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
		return nil, nil, 0, fmt.Errorf("could not open the spec: %w", err)
	}
	base, from, item, err := baseChoice(doc, final, server, c)
	if err != nil {
		if !c.Empty() {
			err = &ChoiceError{err}
		}
		return nil, nil, 0, err
	}
	warnings, total := spec.Warnings(context.Background(), doc)
	e := &Entry{
		Name:       name,
		Source:     source,
		Base:       base,
		BaseFrom:   from,
		OpenAPI:    spec.Version(doc),
		Operations: len(spec.Operations(doc)),
		UpdatedAt:  time.Now().UTC().Truncate(time.Second),
		Spec:       string(data),
		ServerItem: item,
	}
	if !c.Empty() {
		e.ServerChosen = true
		if len(c.Vars) > 0 {
			e.ServerVars = c.Vars
		}
	}
	if doc.Info != nil {
		e.Title, e.APIVersion = doc.Info.Title, doc.Info.Version
	}
	return e, warnings, total, nil
}

// Resolve abre o que foi passado no lugar da spec (SPEC-001-31): nome
// registrado (pelo instantâneo, sem ler a origem); URL http(s); arquivo
// existente; nome válido sem registro dá erro. Entry só vem quando o
// argumento é um registro; base vem do registro ou, por URL, de baseFor.
func Resolve(arg string) (*openapi3.T, string, *Entry, error) {
	if ValidName(arg) == nil {
		e, err := Get(arg)
		if err == nil {
			doc, err := spec.LoadSnapshot([]byte(e.Spec))
			if err != nil {
				return nil, "", nil, fmt.Errorf("registration of %q: %w", arg, err)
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
	if !isURL(arg) {
		doc, err := spec.Load(arg)
		return doc, "", nil, err
	}
	// Por URL, a base é a que o registro pela mesma URL daria: servers
	// relativo e Swagger 2.0 sem host resolvem contra a URL final
	// (SPEC-007-07, 41). Sem base, segue vazia: o call pede --server.
	doc, _, final, err := spec.Read(arg)
	if err != nil {
		return nil, "", nil, err
	}
	base, _, berr := baseFor(doc, final, "")
	if berr != nil || checkURL("source URL", arg) != nil {
		base = ""
	}
	return doc, base, nil, nil
}
