package mcpserver

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0xHackerSpace/gh-openapi/internal/spec"
)

// Schema de entrada: parâmetros de path, query e header com tipo,
// obrigatoriedade, enum e descrição; nomes de D1 (SPEC-004-12).
func TestSchemaDosParametros(t *testing.T) {
	cs, _ := conectar(t, mcpFixture, "http://x", nil, nil)
	ts := tools(t, cs)
	list := schemaOf(t, ts["items_list"])
	p := list["properties"].(map[string]any)
	want := []string{"q", "kind", "tagIds", "query_body", "query_filter_name", "n", "code", "X-Mode", "X-Code"}
	if len(p) != len(want) {
		t.Errorf("propriedades: %v", keys(p))
	}
	for _, k := range want {
		if p[k] == nil {
			t.Errorf("missing property %s: %v", k, keys(p))
		}
	}
	if list["additionalProperties"] != false || list["type"] != "object" {
		t.Errorf("raiz: %v", list)
	}
	q := p["q"].(map[string]any)
	if q["type"] != "string" || q["maxLength"] != float64(5) || !strings.Contains(q["description"].(string), `Query parameter "q"`) || !strings.Contains(q["description"].(string), "busca") {
		t.Errorf("q: %v", q)
	}
	if fmt.Sprint(p["kind"].(map[string]any)["enum"]) != "[a b]" || fmt.Sprint(p["X-Mode"].(map[string]any)["enum"]) != "[fast slow]" {
		t.Errorf("enum: %v %v", p["kind"], p["X-Mode"])
	}
	if d := p["query_body"].(map[string]any)["description"].(string); !strings.Contains(d, `Query parameter "body"`) {
		t.Errorf("parâmetro body: %q", d)
	}
	if d := p["query_filter_name"].(map[string]any)["description"].(string); !strings.Contains(d, `Query parameter "filter[name]"`) {
		t.Errorf("filter[name]: %q", d)
	}
	if fmt.Sprint(p["tagIds"].(map[string]any)["type"]) != "[array null]" {
		t.Errorf("tagIds: %v", p["tagIds"])
	}
	if list["required"] != nil {
		t.Errorf("required: %v", list["required"])
	}
	get := schemaOf(t, ts["items_get"])
	if fmt.Sprint(get["required"]) != "[slug]" || get["properties"].(map[string]any)["slug"].(map[string]any)["type"] != "string" {
		t.Errorf("slug obrigatório: %v", get)
	}
	// Header de credencial da spec não vira propriedade (SPEC-003-36).
	ca, _ := conectar(t, authFile, "http://x", nil, nil)
	for name, tool := range tools(t, ca) {
		for k := range props(t, tool) {
			if strings.EqualFold(k, "Authorization") || strings.EqualFold(k, "X-API-Key") {
				t.Errorf("%s: propriedade de credencial %s", name, k)
			}
		}
	}
}

// Corpo JSON em body, com $ref em $defs, ciclo, slug no caminho e no corpo,
// readOnly fora do required (SPEC-004-13, 32).
func TestSchemaDoCorpo(t *testing.T) {
	cs, _ := conectar(t, mcpFixture, "http://x", nil, nil)
	ts := tools(t, cs)
	up := schemaOf(t, ts["items_update"])
	if fmt.Sprint(up["required"]) != "[body slug]" {
		t.Errorf("required: %v", up["required"])
	}
	body := up["properties"].(map[string]any)["body"].(map[string]any)
	if body["$ref"] != "#/$defs/Item" {
		t.Errorf("body: %v", body)
	}
	item := up["$defs"].(map[string]any)["Item"].(map[string]any)
	ip := item["properties"].(map[string]any)
	if ip["slug"] == nil || ip["id"].(map[string]any)["readOnly"] != true || fmt.Sprint(ip["note"].(map[string]any)["type"]) != "[string null]" {
		t.Errorf("Item: %v", item)
	}
	if fmt.Sprint(item["required"]) != "[name]" {
		t.Errorf("Item required: %v", item["required"])
	}
	if p := schemaOf(t, ts["items_patch"]); fmt.Sprint(p["required"]) != "[slug]" {
		t.Errorf("corpo opcional ficou obrigatório: %v", p["required"])
	}
	all := schemaOf(t, ts["compose_all_create"])
	if base := all["$defs"].(map[string]any)["Base"].(map[string]any); fmt.Sprint(base["required"]) != "[name]" {
		t.Errorf("readOnly no required: %v", base)
	}
	node := schemaOf(t, ts["nodes_create"])
	n := node["$defs"].(map[string]any)["Node"].(map[string]any)
	if n["properties"].(map[string]any)["children"].(map[string]any)["items"].(map[string]any)["$ref"] != "#/$defs/Node" {
		t.Errorf("ciclo: %v", n)
	}
	// Corpo não suportado não vira body; GET sem corpo também não. O
	// multipart (upload_create) passou a ter body (SPEC-006-10).
	if props(t, ts["upload_create"])["body"] == nil {
		t.Error("upload_create sem body")
	}
	for _, name := range []string{"search_get", "items_get"} {
		if props(t, ts[name])["body"] != nil {
			t.Errorf("%s com body", name)
		}
	}
	// Nenhuma entrada fora do que a operação aceita (SPEC-004-14).
	for name, tool := range ts {
		for k := range props(t, tool) {
			switch strings.ToLower(k) {
			case "server", "header", "headers", "dry_run", "dry-run", "yes", "token", "authorization", "skip_validation":
				t.Errorf("%s: entrada %s", name, k)
			}
		}
		if _, err := json.Marshal(tool.InputSchema); err != nil {
			t.Errorf("%s: schema não é JSON: %v", name, err)
		}
	}
}

// 3.0: nullable vira o tipo com null; exclusiveMinimum booleano vira
// numérico; TypeName legível (SPEC-004-30).
func TestSchemaNullable30(t *testing.T) {
	cs, _ := conectar(t, mcp30, "http://x", nil, nil)
	ts := tools(t, cs)
	if typ := fmt.Sprint(props(t, ts["things_get"])["label"].(map[string]any)["type"]); typ != "[string null]" {
		t.Errorf("label: %s", typ)
	}
	thing := schemaOf(t, ts["things_create"])["$defs"].(map[string]any)["Thing"].(map[string]any)["properties"].(map[string]any)
	if fmt.Sprint(thing["note"].(map[string]any)["type"]) != "[string null]" || fmt.Sprint(thing["meta"].(map[string]any)["type"]) != "[object null]" {
		t.Errorf("Thing: %v", thing)
	}
	size := thing["size"].(map[string]any)
	if size["exclusiveMinimum"] != float64(0) || size["minimum"] != nil {
		t.Errorf("size: %v", size)
	}
	doc := load(t, mcp30)
	s := doc.Components.Schemas["Thing"].Value.Properties
	if spec.TypeName(s["note"]) != "string|null" || spec.TypeName(s["meta"]) != "object|null" || spec.TypeName(s["size"]) != "integer" {
		t.Errorf("TypeName: %s %s %s", spec.TypeName(s["note"]), spec.TypeName(s["meta"]), spec.TypeName(s["size"]))
	}
}

func keys(m map[string]any) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

// Schema false não aceita nada: vira not {}, nunca {}; true segue {} (#39).
func TestSchemaBooleano(t *testing.T) {
	cs, _ := conectar(t, "../../testdata/mcp-schema31.yaml", "http://x", nil, nil)
	body := props(t, tools(t, cs)["x_create"])["body"].(map[string]any)["properties"].(map[string]any)
	if fmt.Sprint(body["legado"]) != "map[not:map[]]" {
		t.Errorf("legado: %v", body["legado"])
	}
	if fmt.Sprint(body["livre"]) != "map[]" {
		t.Errorf("livre: %v", body["livre"])
	}
}

// Restrições e anotações ao lado do $ref chegam à tool; o $defs segue o
// componente e o $ref sem irmãos fica só (#40).
func TestSchemaIrmaosDoRef(t *testing.T) {
	cs, _ := conectar(t, "../../testdata/mcp-schema31.yaml", "http://x", nil, nil)
	s := schemaOf(t, tools(t, cs)["pagar_create"])
	body := s["properties"].(map[string]any)["body"].(map[string]any)["properties"].(map[string]any)
	valor, troco := body["valor"].(map[string]any), body["troco"].(map[string]any)
	if valor["$ref"] != "#/$defs/Money" || valor["maximum"] != float64(1000) || valor["default"] != float64(10) || valor["description"] != "Valor da compra." || valor["allOf"] != nil {
		t.Errorf("valor: %v", valor)
	}
	if len(troco) != 1 || troco["$ref"] != "#/$defs/Money" {
		t.Errorf("troco: %v", troco)
	}
	if fmt.Sprint(s["$defs"].(map[string]any)["Money"]) != "map[minimum:0 type:integer]" {
		t.Errorf("Money: %v", s["$defs"])
	}
}

// if/then/else, propertyNames, patternProperties, dependent*, contains e
// unevaluated* chegam à tool (#42).
func TestSchemaPalavrasDeSubschema31(t *testing.T) {
	cs, _ := conectar(t, "../../testdata/mcp-schema31.yaml", "http://x", nil, nil)
	body := props(t, tools(t, cs)["pessoa_create"])["body"].(map[string]any)
	want := map[string]string{
		"propertyNames":         "map[pattern:^[a-z-]+$]",
		"patternProperties":     "map[^x-:map[type:string]]",
		"if":                    "map[properties:map[tipo:map[const:pj]]]",
		"then":                  "map[required:[cnpj]]",
		"else":                  "map[required:[cpf]]",
		"dependentRequired":     "map[cnpj:[razao]]",
		"dependentSchemas":      "map[cpf:map[properties:map[nascimento:map[type:string]]]]",
		"unevaluatedProperties": "false",
	}
	for k, v := range want {
		if got := fmt.Sprint(body[k]); got != v {
			t.Errorf("%s: %s, esperava %s", k, got, v)
		}
	}
	tags := body["properties"].(map[string]any)["tags"].(map[string]any)
	if fmt.Sprint(tags["contains"], tags["minContains"], tags["maxContains"], tags["unevaluatedItems"]) != "map[const:ativo] 1 2 map[type:string]" {
		t.Errorf("tags: %v", tags)
	}
}

// nullable da 3.0 ao lado de allOf, anyOf, oneOf ou not: o schema da tool e a
// validação aceitam null, e os dois o recusam sem nullable. Na 3.1 nullable
// não é palavra do OpenAPI: a composição segue como está (SPEC-004-30, #51).
func TestSchemaNullableComposicao(t *testing.T) {
	const nulo = `{"type":"null"}]`
	owner := `{"$ref":"#/$defs/Owner"}`
	casos := []struct {
		versao, schema, want string
		aceita               bool
	}{
		{"3.0.3", `{nullable: true, description: Dono., allOf: [{$ref: "#/components/schemas/Owner"}]}`,
			`{"anyOf":[{"allOf":[` + owner + `]},` + nulo + `,"description":"Dono."}`, true},
		{"3.0.3", `{type: object, nullable: true, allOf: [{$ref: "#/components/schemas/Owner"}]}`,
			`{"anyOf":[{"allOf":[` + owner + `],"type":"object"},` + nulo + `}`, true},
		{"3.0.3", `{nullable: true, anyOf: [{$ref: "#/components/schemas/Owner"}]}`,
			`{"anyOf":[{"anyOf":[` + owner + `]},` + nulo + `}`, true},
		{"3.0.3", `{nullable: true, oneOf: [{$ref: "#/components/schemas/Owner"}]}`,
			`{"anyOf":[{"oneOf":[` + owner + `]},` + nulo + `}`, true},
		{"3.0.3", `{nullable: true, not: {$ref: "#/components/schemas/Owner"}}`,
			`{"anyOf":[{"not":` + owner + `},` + nulo + `}`, true},
		{"3.0.3", `{allOf: [{$ref: "#/components/schemas/Owner"}]}`, `{"allOf":[` + owner + `]}`, false},
		{"3.0.3", `{oneOf: [{$ref: "#/components/schemas/Owner"}]}`, `{"oneOf":[` + owner + `]}`, false},
		{"3.1.0", `{nullable: true, allOf: [{$ref: "#/components/schemas/Owner"}]}`, `{"allOf":[` + owner + `]}`, false},
	}
	for _, c := range casos {
		t.Run(c.versao+" "+c.schema, func(t *testing.T) {
			a := novaAPI(t)
			f := filepath.Join(t.TempDir(), "s.yaml")
			if err := os.WriteFile(f, []byte(`openapi: `+c.versao+`
info: {title: x, version: "1"}
paths:
  /things:
    post:
      requestBody:
        content:
          application/json:
            schema:
              type: object
              properties:
                owner: `+c.schema+`
      responses: {"200": {description: ok}}
components:
  schemas:
    Owner: {type: object, properties: {id: {type: integer}}}
`), 0o600); err != nil {
				t.Fatal(err)
			}
			cs, _ := conectar(t, f, a.URL, nil, nil)
			body := props(t, tools(t, cs)["things_create"])["body"].(map[string]any)["properties"].(map[string]any)
			if got, _ := json.Marshal(body["owner"]); string(got) != c.want {
				t.Errorf("schema: %s\nesperava %s", got, c.want)
			}
			txt, isErr := chamar(t, cs, "things_create", map[string]any{"body": map[string]any{"owner": nil}})
			if isErr == c.aceita || (len(a.pedidos()) == 1) != c.aceita {
				t.Errorf("null aceito = %v, esperava %v: %s", !isErr, c.aceita, txt)
			}
		})
	}
}

// nullable só vale na 3.0: na 3.1 o schema da tool não o mostra, como a
// validação, e o null declarado do jeito da 3.1 segue aparecendo
// (SPEC-004-30, #62).
func TestSchemaNullablePorVersao(t *testing.T) {
	size := `{"$ref":"#/$defs/Size"}`
	casos := []struct {
		versao, schema, want string
		aceita               bool
	}{
		{"3.0.3", `{type: string, nullable: true}`, `{"type":["string","null"]}`, true},
		{"3.1.0", `{type: string, nullable: true}`, `{"type":"string"}`, false},
		{"3.0.3", `{type: string, nullable: true, enum: [a, null]}`, `{"enum":["a",null],"type":["string","null"]}`, true},
		{"3.1.0", `{type: string, nullable: true, enum: [a]}`, `{"enum":["a"],"type":"string"}`, false},
		{"3.0.3", `{nullable: true, allOf: [{$ref: "#/components/schemas/Size"}]}`, `{"anyOf":[{"allOf":[` + size + `]},{"type":"null"}]}`, true},
		{"3.1.0", `{nullable: true, allOf: [{$ref: "#/components/schemas/Size"}]}`, `{"allOf":[` + size + `]}`, false},
		{"3.1.0", `{$ref: "#/components/schemas/Size", nullable: true}`, size, false},
		{"3.1.0", `{$ref: "#/components/schemas/Velho"}`, `{"$ref":"#/$defs/Velho"}`, false},
		{"3.1.0", `{type: [string, "null"]}`, `{"type":["string","null"]}`, true},
		{"3.1.0", `{type: [string, "null"], enum: [a, null]}`, `{"enum":["a",null],"type":["string","null"]}`, true},
		{"3.1.0", `{anyOf: [{type: string}, {type: "null"}]}`, `{"anyOf":[{"type":"string"},{"type":"null"}]}`, true},
		// Patch que a biblioteca não lista: validado como 3.0, null segue aceito (#61).
		{"3.1.9", `{type: string, nullable: true}`, `{"type":["string","null"]}`, true},
	}
	for _, c := range casos {
		t.Run(c.versao+" "+c.schema, func(t *testing.T) {
			a := novaAPI(t)
			f := filepath.Join(t.TempDir(), "s.yaml")
			if err := os.WriteFile(f, []byte(`openapi: `+c.versao+`
info: {title: x, version: "1"}
paths:
  /things:
    post:
      parameters:
        - {name: q, in: query, schema: `+c.schema+`}
      requestBody:
        content:
          application/json:
            schema:
              type: object
              properties:
                campo: `+c.schema+`
      responses: {"200": {description: ok}}
components:
  schemas:
    Size: {type: string}
    Velho: {type: string, nullable: true}
`), 0o600); err != nil {
				t.Fatal(err)
			}
			cs, _ := conectar(t, f, a.URL, nil, nil)
			tool := tools(t, cs)["things_create"]
			ps := props(t, tool)
			campo := ps["body"].(map[string]any)["properties"].(map[string]any)["campo"]
			if got, _ := json.Marshal(campo); string(got) != c.want {
				t.Errorf("campo: %s\nesperava %s", got, c.want)
			}
			q := ps["q"].(map[string]any)
			delete(q, "description")
			if got, _ := json.Marshal(q); string(got) != c.want {
				t.Errorf("parâmetro: %s\nesperava %s", got, c.want)
			}
			if d, ok := schemaOf(t, tool)["$defs"].(map[string]any); ok && d["Velho"] != nil && fmt.Sprint(d["Velho"]) != "map[type:string]" {
				t.Errorf("Velho: %v", d["Velho"])
			}
			txt, isErr := chamar(t, cs, "things_create", map[string]any{"body": map[string]any{"campo": nil}})
			if isErr == c.aceita || (len(a.pedidos()) == 1) != c.aceita {
				t.Errorf("null aceito = %v, esperava %v: %s", !isErr, c.aceita, txt)
			}
		})
	}
}
