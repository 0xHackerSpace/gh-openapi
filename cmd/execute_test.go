package cmd

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

const nomes = "../testdata/nomes.yaml"

// Os testes nunca perguntam no terminal de quem roda go test.
func init() { isTerminal = func() bool { return false } }

// terminal simula um terminal interativo com a resposta dada.
func terminal(t *testing.T, resposta string) {
	t.Helper()
	isTerminal, stdin = func() bool { return true }, strings.NewReader(resposta)
	t.Cleanup(func() { isTerminal, stdin = func() bool { return false }, nil })
}

// alvo é um servidor que guarda as requisições recebidas.
type alvo struct {
	*httptest.Server
	mu   sync.Mutex
	reqs []string // "METHOD /path?query corpo"
	auth string
}

func novoAlvo(t *testing.T, status int) *alvo {
	t.Helper()
	a := &alvo{}
	a.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		a.mu.Lock()
		a.reqs = append(a.reqs, r.Method+" "+r.URL.RequestURI()+" "+string(b))
		a.auth = r.Header.Get("Authorization")
		a.mu.Unlock()
		w.WriteHeader(status)
		w.Write([]byte(`{"ok":true,"n":[1,2]}`))
	}))
	t.Cleanup(a.Close)
	return a
}

func (a *alvo) n() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.reqs)
}

func (a *alvo) last() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.reqs) == 0 {
		return ""
	}
	return a.reqs[len(a.reqs)-1]
}

func TestCallDeleteConfirma(t *testing.T) {
	a := novoAlvo(t, 200)
	del := []string{"call", nomes, "deleteRecipe", "-p", "slug=bolo", "--server", a.URL}

	out, err := run(t, del...)
	if err == nil || !strings.Contains(err.Error(), "--yes") || a.n() != 0 || strings.Contains(out, "[y/N]") {
		t.Fatalf("sem terminal: %q %v (%d)", out, err, a.n())
	}
	for _, resposta := range []string{"n\n", "\n", "maybe\n", "s\n", "sim\n", ""} {
		terminal(t, resposta)
		out, err := run(t, del...)
		if err == nil || a.n() != 0 || !strings.Contains(out, "DELETE "+a.URL+"/api/recipes/bolo") || !strings.Contains(out, "[y/N]") {
			t.Errorf("resposta %q: %q %v (%d)", resposta, out, err, a.n())
		}
	}
	terminal(t, "y\n")
	if out, err := run(t, del...); err != nil || a.last() != "DELETE /api/recipes/bolo " {
		t.Errorf("resposta s: %q %v %q", out, err, a.last())
	}
	terminal(t, "yes\n")
	if _, err := run(t, del...); err != nil || a.n() != 2 {
		t.Errorf("resposta sim: %v", err)
	}
	isTerminal = func() bool { return false }
	if out, err := run(t, append(del, "--yes")...); err != nil || a.n() != 3 || strings.Contains(out, "[y/N]") {
		t.Errorf("--yes: %q %v", out, err)
	}
	terminal(t, "y\n")
	if out, err := run(t, append(del, "--dry-run")...); err != nil || a.n() != 3 || strings.Contains(out, "[y/N]") || !strings.HasPrefix(out, "DELETE ") {
		t.Errorf("--dry-run perguntou ou enviou: %q %v", out, err)
	}
}

func TestCallOutrosMetodosNaoPerguntam(t *testing.T) {
	a := novoAlvo(t, 200)
	for _, args := range [][]string{
		{"getRecipe", "-p", "slug=x"},
		{"createRecipe", "-f", "name=a"},
		{"updateRecipe", "-p", "slug=x", "-f", "name=a"},
		{"patchRecipe", "-p", "slug=x", "-f", "name=a"},
	} {
		n := a.n()
		out, err := run(t, append([]string{"call", nomes}, append(args, "--server", a.URL)...)...)
		if err != nil || a.n() != n+1 || strings.Contains(out, "[y/N]") {
			t.Errorf("%v: %q %v", args, out, err)
		}
	}
}

func TestCallValida(t *testing.T) {
	a := novoAlvo(t, 200)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"listRecipes", "-p", "perPage=abc"}, "-p perPage"},
		{[]string{"listRecipes", "-p", "orderDirection=up"}, "asc, desc"},
		{[]string{"getRecipe"}, "-p slug"},
		{[]string{"createRecipe", "-f", "name=1"}, "field name (-f name=...)"},
		{[]string{"createRecipe", "-f", "servings=0", "-f", "name=a"}, "field servings"},
		{[]string{"createRecipe"}, "body"},
		// SPEC-006: multipart deixou de ser recusado; o corpo obrigatório ausente, não.
		{[]string{"uploadRecipeImage", "-p", "slug=x"}, "body"},
	} {
		for _, dry := range []bool{false, true} {
			args := append([]string{"call", nomes}, append(c.args, "--server", a.URL)...)
			if dry {
				args = append(args, "--dry-run")
			}
			out, err := run(t, args...)
			if err == nil || !strings.Contains(err.Error(), c.want) || out != "" || a.n() != 0 {
				t.Errorf("%v: %q %v (%d)", args, out, err, a.n())
			}
		}
	}
}
