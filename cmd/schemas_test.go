package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

const schemas31 = "../testdata/schemas31.yaml"

// SPEC-010-08: lista com tipo e título ou primeira linha do description.
func TestComponentSchemasLista(t *testing.T) {
	out := mustRun(t, "component:schemas", schemas31)
	contem(t, out, "PetInput", "Entrada de pet", "Money", "integer", "Valor em centavos.",
		"Pet ", "Pet completo.", "Animal", "one of: Cat | Dog", "Anything", "any", "Nothing", "none (false)")
	if strings.Contains(out, "Com os campos de leitura") {
		t.Errorf("segunda linha na lista: %s", out)
	}
	if strings.Index(out, "Animal") > strings.Index(out, "PetInput") {
		t.Errorf("fora de ordem: %s", out)
	}
	contem(t, mustRun(t, "component:schemas", petstore), "No schemas in components.schemas.")
}

// SPEC-010-09 a 13: detalhe do schema.
func TestComponentSchemasDetalhe(t *testing.T) {
	out := mustRun(t, "component:schemas", schemas31, "PetInput")
	contem(t, out, "Schema PetInput", "Entrada de pet", "Type: object", "Fields:",
		"name   string, required, max length 40. Nome do pet", "…",
		"kind   string, required (values: cat, dog)",
		"price  Money, minimum 0. Preço de venda.",
		"cost   Money, minimum 0. Valor em centavos.",
		"id     integer, read-only",
		"Used by:", "createPet  POST /pets  request body, response 201", "listPets   GET /pets   response 200")
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "  name") {
			if _, d, _ := strings.Cut(l, ". "); utf8.RuneCountInString(d) > 80 {
				t.Errorf("resumo passa de 80: %q", d)
			}
		}
	}
	contem(t, mustRun(t, "component:schemas", schemas31, "Pet"), "Pet completo.\nCom os campos de leitura.",
		"All of: PetInput | object (fields merged below)", "createdAt  string, required, format date-time, read-only", "kind ")
	contem(t, mustRun(t, "component:schemas", schemas31, "Animal"), "One of: Cat | Dog", "Discriminator: kind (cat = Cat, dog = Dog)")
	contem(t, mustRun(t, "component:schemas", schemas31, "Owner"), "$defs: Local", "pet   Animal",
		"tags  array of string, items 1..5, unique items")
	// Uso por outro schema (Owner -> Animal -> Cat).
	contem(t, mustRun(t, "component:schemas", schemas31, "Cat"), "createOwner  POST /owners  request body")
	contem(t, mustRun(t, "component:schemas", schemas31, "Nothing"), "Type: none (false schema", "no operation")
	contem(t, mustRun(t, "component:schemas", schemas31, "Anything"), "Type: any value")
	contem(t, mustRun(t, "component:schemas", schemas31, "Money"), "Type: integer", "Constraints: minimum 0",
		"listPets   GET /pets   parameter maxPrice, response 200")
}

// SPEC-010-14 a 16: erros, ajuda, API registrada e nome reservado.
func TestComponentSchemasErrosEAjuda(t *testing.T) {
	isolate(t)
	if _, err := run(t, "component:schemas", schemas31, "Nope"); err == nil || !strings.Contains(err.Error(), `"Nope" not found`) {
		t.Errorf("nome inexistente: %v", err)
	}
	for _, args := range [][]string{{"component:schemas"}, {"component:schemas", schemas31, "Pet", "x"}} {
		if _, err := run(t, args...); err == nil || !strings.Contains(err.Error(), "usage") {
			t.Errorf("%v: %v", args, err)
		}
	}
	contem(t, mustRun(t, "component:schemas", "--help"), "component:schemas <spec> [NAME]")
	contem(t, mustRun(t, "help"), "gh openapi component:schemas <spec> [NAME]")
	mustRun(t, "api", "add", "zoo", schemas31)
	contem(t, mustRun(t, "component:schemas", "zoo", "PetInput"), "Schema PetInput", "createPet")
	if _, err := run(t, "api", "add", "component:schemas", schemas31); err == nil {
		t.Error("component:schemas aceito como nome de API")
	}
}

// SPEC-010-03 a 07: --help e show com restrições e resumo; readOnly sem flag.
func TestAjudaComRestricoes(t *testing.T) {
	isolate(t)
	mustRun(t, "api", "add", "zoo", schemas31)
	out := mustRun(t, "zoo", "pets", "list", "--help")
	contem(t, out, "query q: string, pattern ^[a-z ]+$, length 2..80. Busca livre por nome.",
		"query limit: integer, minimum 1, maximum 100, default 20")
	if strings.Contains(out, "Segunda linha") {
		t.Errorf("segunda linha no help: %s", out)
	}
	out = mustRun(t, "zoo", "pets", "create", "--help")
	contem(t, out, "--name", "max length 40", "…", "-f id=VALUE", "field id: integer, read-only; no flag: read-only",
		"field price: integer, minimum 0. Preço de venda.")
	if strings.Contains(out, "--id ") {
		t.Errorf("readOnly virou flag: %s", out)
	}
	if _, err := run(t, "zoo", "pets", "create", "--name", "rex", "--kind", "cat", "--id", "1", "--dry-run"); err == nil {
		t.Error("--id aceito")
	}
	out = mustRun(t, "show", "zoo", "listPets")
	contem(t, out, "q                    query   string, pattern ^[a-z ]+$, length 2..80. Busca livre por nome.")
	out = mustRun(t, "show", "zoo", "createPet")
	contem(t, out, "- name: string, required, max length 40. Nome do pet", "- id: integer, read-only", "- kind: string, required (values: cat, dog)")
}

// SPEC-010-17: o description de um $ref com irmãos (3.1) chega à tool MCP,
// e o $defs vem do componente.
func TestMCPDescriptionAoLadoDoRef(t *testing.T) {
	isolate(t)
	mustRun(t, "api", "add", "zoo", schemas31)
	cs, _ := servir(t, "zoo")
	tool := nomesDasTools(t, cs)["pets_create"]
	if tool == nil {
		t.Fatal("sem pets_create")
	}
	raw, _ := json.Marshal(tool.InputSchema)
	var s map[string]any
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	defs := s["$defs"].(map[string]any)
	props := defs["PetInput"].(map[string]any)["properties"].(map[string]any)
	price, cost := props["price"].(map[string]any), props["cost"].(map[string]any)
	if price["$ref"] != "#/$defs/Money" || price["description"] != "Preço de venda." {
		t.Errorf("price: %v", price)
	}
	if cost["description"] != nil {
		t.Errorf("cost: %v", cost)
	}
	if !strings.HasPrefix(props["name"].(map[string]any)["description"].(string), "Nome do pet") {
		t.Errorf("name: %v", props["name"])
	}
	if d := defs["Money"].(map[string]any)["description"]; d != "Valor em centavos." {
		t.Errorf("Money: %v", d)
	}
}

// SPEC-010-18: enum e restrições de parâmetro e campo por allOf no show, no
// --help do comando gerado e no component:schemas (#6).
func TestEnumERestricoesPorAllOf(t *testing.T) {
	isolate(t)
	f := filepath.Join(t.TempDir(), "allof.yaml")
	if err := os.WriteFile(f, []byte(`openapi: 3.0.3
info: {title: x, version: "1"}
servers: [{url: "https://api.example.com"}]
paths:
  /pets:
    post:
      operationId: addPet
      parameters:
        - {name: sort, in: query, schema: {allOf: [{$ref: "#/components/schemas/Dir"}], default: asc}}
        - {name: limit, in: query, schema: {allOf: [{$ref: "#/components/schemas/Limit"}]}}
      requestBody:
        content:
          application/json:
            schema: {$ref: "#/components/schemas/Pet"}
      responses: {"200": {description: ok}}
  /owners:
    get: {operationId: listOwners, responses: {"200": {description: ok}}}
components:
  schemas:
    Dir: {type: string, enum: [asc, desc]}
    Limit: {type: integer, minimum: 1, maximum: 100}
    Status: {type: string, maxLength: 9, enum: [draft, live]}
    Pet:
      type: object
      properties:
        status: {nullable: true, allOf: [{$ref: "#/components/schemas/Status"}]}
    Final: {allOf: [{$ref: "#/components/schemas/Status"}, {enum: [live]}]}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	contem(t, mustRun(t, "show", f, "addPet"), `string, default "asc" (values: asc, desc)`,
		"integer, minimum 1, maximum 100", "- status: string|null, max length 9 (values: draft, live)")
	contem(t, mustRun(t, "component:schemas", f, "Pet"), "status  all of: Status, max length 9 (values: draft, live)")
	contem(t, mustRun(t, "component:schemas", f, "Final"), "Constraints: max length 9, values: live\n")
	mustRun(t, "api", "add", "zoo", f)
	contem(t, mustRun(t, "zoo", "pets", "create", "--help"), `query sort: string, default "asc" (values: asc, desc)`,
		"query limit: integer, minimum 1, maximum 100", "field status: string|null, max length 9 (values: draft, live)")
	// O erro de validação lista os valores.
	if _, err := run(t, "zoo", "pets", "create", "--sort", "up", "--dry-run"); err == nil || !strings.Contains(err.Error(), "(allowed values: asc, desc)") {
		t.Errorf("fora do enum: %v", err)
	}
}
