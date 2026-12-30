package invoke

// Mecanismo comum de serialização por style e explode (SPEC-018, reusado
// pela SPEC-019 e pela SPEC-017). Não recusa por política de produto, só o
// que a tabela "Style Examples" da OpenAPI não define; as recusas de cada
// lugar (query, corpo) ficam com quem chama.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"

	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/getkin/kin-openapi/openapi3"
)

// Kind é a forma de um Value.
type Kind int

const (
	KindScalar Kind = iota
	KindList
	KindObject
	KindNull
)

// Value é um valor lido, em ordem.
type Value struct {
	Kind  Kind
	Text  string  // escalar: o texto como informado (número com os dígitos)
	Items []Value // lista
	Props []Prop  // objeto, na ordem informada
}

// Prop é uma propriedade de objeto.
type Prop struct {
	Name  string
	Value Value
}

// errNotJSON é a recusa do texto que não é um valor JSON só.
var errNotJSON = errors.New("the value is not valid JSON")

// ReadJSON lê um valor JSON por tokens (UseNumber): guarda a ordem das
// propriedades, recusa nome repetido em qualquer nível e sobra depois do
// valor, e devolve também o valor tipado (map[string]any, []any,
// json.Number, string, bool, nil) para o VisitJSON. Não recusa aninhamento
// nem null: isso é política de quem chama.
func ReadJSON(raw string) (Value, any, error) {
	d := json.NewDecoder(strings.NewReader(raw))
	d.UseNumber()
	v, typed, err := readValue(d)
	if err != nil {
		return Value{}, nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return Value{}, nil, errNotJSON
	}
	return v, typed, nil
}

func readValue(d *json.Decoder) (Value, any, error) {
	tok, err := d.Token()
	if err != nil {
		return Value{}, nil, errNotJSON
	}
	switch t := tok.(type) {
	case json.Delim:
		if t == '[' {
			out, typed := Value{Kind: KindList}, []any{}
			for d.More() {
				it, ti, err := readValue(d)
				if err != nil {
					return Value{}, nil, err
				}
				out.Items, typed = append(out.Items, it), append(typed, ti)
			}
			_, err := d.Token() // ']'
			if err != nil {
				return Value{}, nil, errNotJSON
			}
			return out, typed, nil
		}
		if t != '{' {
			return Value{}, nil, errNotJSON
		}
		out, typed := Value{Kind: KindObject}, map[string]any{}
		for d.More() {
			tok, err := d.Token()
			if err != nil {
				return Value{}, nil, errNotJSON
			}
			k := tok.(string) // dentro de objeto, o Decoder só devolve nome como string
			if _, dup := typed[k]; dup {
				return Value{}, nil, fmt.Errorf("property %q is repeated", spec.Line(k))
			}
			pv, pt, err := readValue(d)
			if err != nil {
				return Value{}, nil, err
			}
			out.Props, typed[k] = append(out.Props, Prop{k, pv}), pt
		}
		if _, err := d.Token(); err != nil { // '}'
			return Value{}, nil, errNotJSON
		}
		return out, typed, nil
	case string:
		return Value{Text: t}, t, nil
	case json.Number:
		return Value{Text: t.String()}, t, nil
	case bool:
		return Value{Text: strconv.FormatBool(t)}, t, nil
	}
	return Value{Kind: KindNull}, nil, nil
}

// Escaper codifica nomes e dados. Space é "%20" (query) ou "+" (corpo
// form-urlencoded). Reserved é o allowReserved (SPEC-019), que só Data
// consulta; Name nunca o recebe.
type Escaper struct {
	Space    string
	Reserved bool
}

// Name codifica nome de parâmetro e de propriedade.
func (e Escaper) Name(s string) string {
	// QueryEscape só deixa A-Za-z0-9-_.~ e troca o espaço por "+"; o "+" do
	// dado já saiu "%2B", então só o espaço é trocado.
	return strings.ReplaceAll(url.QueryEscape(s), "+", e.Space)
}

// reservedLiteral são os reservados da RFC 3986 que vão literais com
// allowReserved: todos menos & # + [ ] (decisões 1 e 7 da SPEC-019).
const reservedLiteral = ":/?@!$'()*,;="

// Data codifica um dado sozinho, antes de juntar. sep é o separador cru do
// estilo (",", " ", "|", "\t" ou ""): dentro do dado ele sai sempre
// escapado. Com Reserved, os reservados de reservedLiteral vão literais
// (menos sep), %XX válido vai como veio e o resto segue o caminho normal
// (SPEC-019-02 a 06, SPEC-018-38).
func (e Escaper) Data(s, sep string) string {
	if !e.Reserved {
		return strings.ReplaceAll(url.QueryEscape(s), "+", e.Space)
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '%' && i+2 < len(s) && ishex(s[i+1]) && ishex(s[i+2]):
			b.WriteString(s[i : i+3])
			i += 2
		case strings.IndexByte(reservedLiteral, c) >= 0 && string(c) != sep:
			b.WriteByte(c)
		default:
			b.WriteString(Escaper{Space: e.Space}.Data(s[i:i+1], sep))
		}
	}
	return b.String()
}

func ishex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

// Pair é um par da query (ou do corpo form-urlencoded), já codificado.
type Pair struct{ Key, Val string }

// Join junta os pares como "k=v&k=v".
func Join(ps []Pair) string {
	parts := make([]string, len(ps))
	for i, p := range ps {
		parts[i] = p.Key + "=" + p.Val
	}
	return strings.Join(parts, "&")
}

// Delimited junta itens num par só, cada um por Data, com o separador já
// codificado ("," literal, "%20", "%7C", "%09"): form, spaceDelimited e
// pipeDelimited sem explode e o collectionFormat do Swagger 2.0.
func Delimited(name string, items []string, sep string, e Escaper) Pair {
	raw, _ := url.PathUnescape(sep)
	coded := make([]string, len(items))
	for i, it := range items {
		coded[i] = e.Data(it, raw)
	}
	return Pair{e.Name(name), strings.Join(coded, sep)}
}

// StyleError é uma combinação de estilo, explode e forma do valor que a
// tabela da OpenAPI não define. Path é o caminho da propriedade, quando há.
type StyleError struct {
	Path   []string
	Reason string
}

func (e *StyleError) Error() string {
	if len(e.Path) == 0 {
		return e.Reason
	}
	return fmt.Sprintf("property %q: %s", spec.Line(strings.Join(e.Path, "/")), e.Reason)
}

// styleSep é o separador cru e o codificado de cada estilo sem explode.
var styleSep = map[string][2]string{
	openapi3.SerializationForm:           {",", ","},
	openapi3.SerializationSpaceDelimited: {" ", "%20"},
	openapi3.SerializationPipeDelimited:  {"|", "%7C"},
}

// Serialize monta um valor no estilo e explode declarados ("" vale form).
// Devolve *StyleError para o que a tabela da OpenAPI não define: deepObject
// com escalar, lista ou explode false; spaceDelimited e pipeDelimited com
// objeto e explode true; propriedade objeto ou lista fora de deepObject;
// lista dentro de deepObject; null; estilo desconhecido.
func Serialize(name string, v Value, style string, explode bool, e Escaper) ([]Pair, error) {
	if style == "" {
		style = openapi3.SerializationForm
	}
	deep := style == openapi3.SerializationDeepObject
	sep, known := styleSep[style]
	if !known && !deep {
		return nil, &StyleError{Reason: fmt.Sprintf("style %s is not defined for this value", spec.Line(style))}
	}
	switch v.Kind {
	case KindNull:
		return nil, &StyleError{Reason: "null cannot be sent"}
	case KindScalar:
		if deep {
			return nil, &StyleError{Reason: "style deepObject only takes an object; this value is a scalar"}
		}
		return []Pair{{e.Name(name), e.Data(v.Text, "")}}, nil
	case KindList:
		if deep {
			return nil, &StyleError{Reason: "style deepObject only takes an object; this value is a list"}
		}
		items := make([]string, len(v.Items))
		for i, it := range v.Items {
			if it.Kind != KindScalar {
				return nil, &StyleError{Path: []string{strconv.Itoa(i + 1)}, Reason: "a list item can only be text, number or boolean"}
			}
			items[i] = it.Text
		}
		if !explode {
			return []Pair{Delimited(name, items, sep[1], e)}, nil
		}
		out := make([]Pair, len(items))
		for i, it := range items {
			out[i] = Pair{e.Name(name), e.Data(it, "")}
		}
		return out, nil
	}
	if deep {
		if !explode {
			return nil, &StyleError{Reason: "style deepObject is only defined with explode true"}
		}
		return deepPairs(e.Name(name), nil, v, e)
	}
	if explode && style != openapi3.SerializationForm {
		return nil, &StyleError{Reason: fmt.Sprintf("style %s with explode true is not defined for an object", style)}
	}
	var out []Pair
	var flat []string
	for _, p := range v.Props {
		if p.Value.Kind != KindScalar {
			return nil, &StyleError{Path: []string{p.Name}, Reason: nested(p.Value, style)}
		}
		if explode {
			out = append(out, Pair{e.Name(p.Name), e.Data(p.Value.Text, "")})
			continue
		}
		flat = append(flat, e.Name(p.Name), e.Data(p.Value.Text, sep[0]))
	}
	if explode {
		return out, nil
	}
	return []Pair{{e.Name(name), strings.Join(flat, sep[1])}}, nil
}

// nested é o motivo da propriedade que não é escalar.
func nested(v Value, style string) string {
	switch v.Kind {
	case KindNull:
		return "null cannot be sent"
	case KindList:
		if style == openapi3.SerializationDeepObject {
			return "a list is not defined in style deepObject"
		}
	}
	return fmt.Sprintf("only text, number or boolean is accepted in style %s", style)
}

// deepPairs monta deepObject: name[a][b]=v em qualquer profundidade, com os
// colchetes sempre %5B e %5D.
func deepPairs(key string, path []string, v Value, e Escaper) ([]Pair, error) {
	var out []Pair
	for _, p := range v.Props {
		at := append(append([]string(nil), path...), p.Name)
		k := key + "%5B" + e.Name(p.Name) + "%5D"
		switch p.Value.Kind {
		case KindScalar:
			out = append(out, Pair{k, e.Data(p.Value.Text, "")})
		case KindObject:
			sub, err := deepPairs(k, at, p.Value, e)
			if err != nil {
				return nil, err
			}
			out = append(out, sub...)
		default:
			return nil, &StyleError{Path: at, Reason: nested(p.Value, openapi3.SerializationDeepObject)}
		}
	}
	return out, nil
}
