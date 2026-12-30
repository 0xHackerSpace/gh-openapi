package cmd

import (
	"os"
	"strings"
	"testing"
)

const estilos = "../testdata/estilos.yaml"

// registraEstilos registra testdata/estilos.yaml como "es", com as chamadas
// indo para um alvo que grava a URI crua de cada requisição.
func registraEstilos(t *testing.T) *alvo {
	t.Helper()
	isolate(t)
	body, err := os.ReadFile(estilos)
	if err != nil {
		t.Fatal(err)
	}
	a := novoAlvo(t, 200)
	mustRun(t, "api", "add", "es", newFakeAPI(t, string(body)).spec(), "--server", a.URL)
	return a
}

// SPEC-012-08, 09 e 10: comando gerado, -p no comando, call e --dry-run
// levam ao mesmo caminho, na rede e na linha do --dry-run.
func TestEstilosMesmaURL(t *testing.T) {
	a := registraEstilos(t)
	for _, c := range []struct {
		words []string // comando gerado
		id    string   // operationId para o call
		flag  []string // pela flag do comando
		param []string // por -p
		want  string   // caminho na rede
	}{
		{[]string{"matrix-e-list", "get"}, "matrix-e-list",
			[]string{"--color", "brown", "--color", "a,b", "--color", "black"},
			[]string{"-p", "color=brown", "-p", "color=a,b", "-p", "color=black"},
			"/matrix-e-list/;color=brown;color=a%2Cb;color=black"},
		{[]string{"label-n-list", "get"}, "label-n-list",
			[]string{"--color", "z", "--color", "a"},
			[]string{"-p", "color=z", "-p", "color=a"},
			"/label-n-list/.z,a"},
		{[]string{"matrix-e-object", "get"}, "matrix-e-object",
			[]string{"--color", `{"R":100,"G":200,"B":150}`},
			[]string{"-p", `color={"R":100,"G":200,"B":150}`},
			"/matrix-e-object/;R=100;G=200;B=150"},
		{[]string{"simple-n-object", "get"}, "simple-n-object",
			[]string{"--color", `{"B":1,"A":2}`},
			[]string{"-p", `color={"B":1,"A":2}`},
			"/simple-n-object/B,1,A,2"},
		{[]string{"matrix-n-list", "get"}, "matrix-n-list",
			nil,
			[]string{"-p", "color="},
			"/matrix-n-list/;color"},
	} {
		var runs [][]string
		if c.flag != nil {
			runs = append(runs, append(append([]string{"es"}, c.words...), c.flag...))
		}
		runs = append(runs,
			append(append([]string{"es"}, c.words...), c.param...),
			append([]string{"call", "es", c.id}, c.param...))
		for _, args := range runs {
			dry := mustRun(t, append(args, "--dry-run")...)
			contem(t, dry, "GET "+a.URL+c.want+"\n")
			mustRun(t, args...)
			if got := a.last(); got != "GET "+c.want+" " {
				t.Errorf("%v: na rede %q, quer %q", args, got, c.want)
			}
		}
	}
}

// SPEC-012-11 e 22: a ajuda diz como informar lista e objeto; operação de
// estilo inválido segue listada, e a chamada é recusada antes do envio.
func TestEstilosAjudaERecusa(t *testing.T) {
	a := registraEstilos(t)
	contem(t, mustRun(t, "es", "matrix-e-list", "get", "--help"), "--color", "list: repeat the flag for each item")
	contem(t, mustRun(t, "es", "matrix-e-object", "get", "--help"), `object: give a JSON object, e.g. '{"a":1}'`)
	contem(t, mustRun(t, "es", "bad-form", "get", "--help"), "GET /bad-form/{color}")
	for _, args := range [][]string{
		{"es", "bad-form", "get", "--color", "x"},
		{"es", "bad-form", "get", "--color", "x", "--dry-run"},
		{"call", "es", "bad-form", "-p", "color=x"},
		{"call", "es", "bad-form", "-p", "color=x", "--dry-run"},
	} {
		_, err := run(t, args...)
		if err == nil || !strings.Contains(err.Error(), `style "form" is not valid for a path parameter`) || !strings.Contains(err.Error(), "color") {
			t.Errorf("%v: %v", args, err)
		}
	}
	// SPEC-012-21: flag de lista com "" chega sem itens: não informado.
	for _, args := range [][]string{
		{"es", "matrix-n-list", "get", "--color", ""},
		{"es", "matrix-n-object", "get", "--color", "{}"},
	} {
		_, err := run(t, args...)
		if err == nil || !strings.Contains(err.Error(), "--color: required and missing") {
			t.Errorf("%v: %v", args, err)
		}
	}
	if a.n() != 0 {
		t.Errorf("enviou %d", a.n())
	}
}

// Lista de path declarada por composição (anyOf com null, allOf com $ref):
// itens inteiros aceitos pela flag, por -p e por call, como na main.
func TestEstilosListaPorComposicao(t *testing.T) {
	a := registraEstilos(t)
	for _, args := range [][]string{
		{"es", "v-anyof", "get", "--ids", "1", "--ids", "2"},
		{"es", "v-allof", "get", "--ids", "1", "--ids", "2"},
		{"call", "es", "v-anyof", "-p", "ids=1", "-p", "ids=2"},
		{"call", "es", "v-allof", "-p", "ids=1", "-p", "ids=2"},
	} {
		mustRun(t, args...)
		if got := a.last(); got != "GET /v-anyof/.1,2 " && got != "GET /v-allof/1,2 " {
			t.Errorf("%v: %q", args, got)
		}
	}
}

// Flag de lista de query com "" chega sem itens: omitida, não "does not exist".
func TestListaQueryVazia(t *testing.T) {
	a, _ := registra(t)
	out := mustRun(t, "nm", "recipes", "list", "--tags", "", "--dry-run")
	contem(t, out, "GET "+a.URL+"/api/recipes\n")
}
