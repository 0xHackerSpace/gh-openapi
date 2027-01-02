package cmd

import (
	"fmt"
	"net/http"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/getkin/kin-openapi/openapi3"
)

// ignoredHint diz por onde enviar o header ignorado (SPEC-029): com esquema
// enviável naquele header, o texto de credencial (headerHint); senão, o -H.
// api vazio (call com spec por caminho): só o -H.
func ignoredHint(api string, doc *openapi3.T, name string) string {
	if api != "" && credential.HasFold(credential.Headers(doc), name) {
		return headerHint(api, doc, name)
	}
	return fmt.Sprintf("use -H \"%s: ...\"", http.CanonicalHeaderKey(name))
}

// ignoredWhy é o motivo por nome: de onde a OAS tira o header.
func ignoredWhy(name string) string {
	switch http.CanonicalHeaderKey(name) {
	case "Content-Type":
		return "it comes from the request body"
	case "Accept":
		return "it comes from the responses"
	}
	return "it comes from the security schemes"
}

// ignoredRefused é a recusa do -p no header ignorado, sem o valor.
func ignoredRefused(api string, doc *openapi3.T, key, name string) error {
	return fmt.Errorf("-p %s refused: the spec declares the header %s, but OpenAPI says to ignore it (%s); %s; nothing was sent", line(key), line(name), ignoredWhy(name), line(ignoredHint(api, doc, name)))
}

// ignoredLine é a descrição do header ignorado na ajuda e no show.
func ignoredLine(api string, doc *openapi3.T, name string) string {
	return fmt.Sprintf("ignored by the spec (OpenAPI: %s); %s", ignoredWhy(name), line(ignoredHint(api, doc, name)))
}
