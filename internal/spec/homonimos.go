package spec

import (
	"strings"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
)

// Place é um parâmetro pelo par in + nome: path e query podem ter o mesmo
// nome (SPEC-026).
type Place struct{ In, Name string }

// Destinations são os destinos reais do nome na operação: parâmetros de
// path, query ou header com o nome exato, menos o header de credencial
// (creds, comparado sem caixa como no catálogo). Cookie não conta. Sem
// repetição e em ordem fixa (path, query, header): não depende da ordem da
// declaração nem do path item (SPEC-026-20). Com dois ou mais, o nome é
// ambíguo.
func Destinations(op Operation, creds []string, name string) []Place {
	var out []Place
	for _, in := range []string{"path", "query", "header"} {
		if in == "header" && credential.HasFold(creds, name) {
			continue
		}
		for _, p := range op.Params {
			if p.Value != nil && p.Value.In == in && p.Value.Name == name {
				out = append(out, Place{in, name})
				break
			}
		}
	}
	return out
}

// Qualified lê a chave de -p na forma <in>:<nome> (SPEC-026, decisão 2).
// Se a chave inteira for o nome de um parâmetro declarado (qualquer in),
// ela não é qualificada. <in> só pode ser path, query ou header. Em header o
// nome casa sem caixa com o declarado, e volta o nome declarado (decisão
// 8); em path e query, a caixa é exata. ok falso quando a chave não é forma
// qualificada ou não aponta para um parâmetro da operação.
func Qualified(op Operation, key string) (Place, bool) {
	for _, p := range op.Params {
		if p.Value != nil && p.Value.Name == key {
			return Place{}, false
		}
	}
	in, name, ok := strings.Cut(key, ":")
	if !ok || in != "path" && in != "query" && in != "header" {
		return Place{}, false
	}
	var fold *Place
	for _, p := range op.Params {
		v := p.Value
		switch {
		case v == nil || v.In != in:
		case v.Name == name:
			return Place{in, v.Name}, true
		case in == "header" && fold == nil && strings.EqualFold(v.Name, name):
			fold = &Place{in, v.Name}
		}
	}
	if fold != nil {
		return *fold, true
	}
	return Place{}, false
}
