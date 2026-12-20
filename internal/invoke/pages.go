package invoke

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/0xHackerSpace/gh-openapi/internal/spec"
)

// Limits são os tetos de uma busca de páginas. Bytes 0 = sem teto de lista.
type Limits struct{ Pages, Items, Bytes int }

// Tetos da CLI (mudáveis por flag) e da tool (fixos), decisão 4 da spec.
var (
	CLILimits  = Limits{Pages: 100, Items: 10000}
	ToolLimits = Limits{Pages: 20, Items: 1000, Bytes: 256 << 10}
)

// Response é uma resposta HTTP >= 400 numa busca de páginas.
type Response struct {
	Status string
	Code   int
	Body   []byte
}

// Pages é o resultado de uma busca de páginas.
type Pages struct {
	Items  []json.RawMessage // na ordem recebida, compactos, com os dígitos como vieram
	Count  int               // páginas lidas com sucesso
	Stop   string            // motivo de parada
	Next   string            // URL para continuar (teto ou corte), redigida
	Skip   int               // itens dessa URL que já vieram (corte no meio da página)
	Failed *Response         // HTTP >= 400 na página Count+1
	Err    error             // rede, tempo, tamanho, origem, repetida, formato, cancelamento

	failURL string   // página que falhou, redigida ("" quando ela não foi pedida)
	sendErr bool     // Err veio do envio (rede, tempo, tamanho, cancelamento)
	secrets []string // valores de credencial a mascarar no texto
}

// OK diz se a busca terminou sem erro (fim ou teto).
func (p *Pages) OK() bool { return p.Failed == nil && p.Err == nil }

// FailedFirst diz se a primeira página falhou no envio ou com HTTP >= 400:
// aí o resultado é o mesmo da chamada sem paginar (SPEC-005-27).
func (p *Pages) FailedFirst() bool { return p.Count == 0 && (p.Failed != nil || p.sendErr) }

// List é a lista JSON compacta com os itens de todas as páginas.
func (p *Pages) List() []byte {
	var b bytes.Buffer
	b.WriteByte('[')
	for i, it := range p.Items {
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(it)
	}
	b.WriteByte(']')
	return b.Bytes()
}

// Summary são as linhas do resumo, iguais na CLI e na tool: páginas, itens,
// motivo de parada e, quando há, como continuar.
func (p *Pages) Summary() []string {
	lines := []string{fmt.Sprintf("páginas: %d; itens: %d; parou: %s", p.Count, len(p.Items), p.Stop)}
	if p.Next != "" {
		l := "para continuar: " + p.Next
		if q := query(p.Next); q != "" {
			l += " (query: " + q + ")"
		}
		switch {
		case p.Skip == 1:
			l += "; descarte o primeiro item dessa página"
		case p.Skip > 1:
			l += fmt.Sprintf("; descarte os primeiros %d itens dessa página", p.Skip)
		}
		lines = append(lines, l)
	}
	for i := range lines {
		lines[i] = p.mask(spec.Line(lines[i]))
	}
	return lines
}

// Failure é a linha da página que falhou e o motivo; "" quando OK.
func (p *Pages) Failure() string {
	var why string
	switch {
	case p.Failed != nil:
		// Máscara antes do corte: um valor partido no limite não escaparia.
		body := p.mask(string(p.Failed.Body))
		if len(body) > 1024 {
			body = body[:1024]
		}
		why = "HTTP " + p.Failed.Status
		if b := strings.TrimSpace(body); b != "" {
			why += ": " + b
		}
	case p.Err != nil:
		why = p.Err.Error()
	default:
		return ""
	}
	where := fmt.Sprintf("página %d", p.Count+1)
	if p.failURL != "" {
		where += " (" + p.failURL + ")"
	}
	return p.mask(spec.Line("falhou: " + where + ": " + why))
}

// mask troca por *** o valor da credencial que a API tenha ecoado
// (SPEC-005-17).
func (p *Pages) mask(s string) string {
	for _, v := range p.secrets {
		s = strings.ReplaceAll(s, v, "***")
	}
	return s
}

// query escreve a query de uma URL como "k=v, k=v", em ordem de nome.
func query(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	q := u.Query()
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		for _, v := range q[k] {
			parts = append(parts, k+"="+v)
		}
	}
	return strings.Join(parts, ", ")
}

// secretsOf são os valores de credencial da requisição: os headers que
// AuthHeaders aponta (inteiros e sem o prefixo do esquema) e o token do gh.
func secretsOf(req *http.Request) []string {
	var out []string
	add := func(v string) {
		if len(v) >= 4 && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	for _, a := range AuthHeaders(req) {
		if a.Source == "gh" {
			_, _, token := ghToken(req.URL)
			add(token)
			continue
		}
		for _, v := range req.Header.Values(a.Name) {
			add(v)
			if _, after, ok := strings.Cut(v, " "); ok {
				add(strings.TrimSpace(after))
			}
		}
	}
	// O mais longo primeiro: "Bearer X" antes de "X".
	sort.Slice(out, func(i, j int) bool { return len(out[i]) > len(out[j]) })
	return out
}

// Paginate segue as páginas a partir da requisição de Prepare (página 1).
// Cada página seguinte é um clone dela (mesmos headers e estado da chamada)
// no endereço que a API indicou, conferido antes do envio: http ou https,
// sem usuário ou senha, na origem da primeira e não repetido. Cada página
// vai por send, com prazo, teto de bytes, redirect da origem presa e a
// regra do token do gh, com o mesmo corpo da primeira (body, o de
// Prepare). Nunca pede mais que lim.Pages páginas.
func Paginate(ctx context.Context, first *http.Request, body []byte, pg spec.Paging, lim Limits) *Pages {
	p := &Pages{secrets: secretsOf(first)}
	st := stateOf(first)
	origin := credential.Origin(first.URL)
	firstPath := first.URL.EscapedPath()
	seen := map[string]bool{first.URL.String(): true}
	size := 2 // "[]"
	req := WithContext(first, ctx)
	for {
		if ctx.Err() != nil {
			p.Err, p.sendErr, p.Stop = ErrCanceled, true, "erro"
			p.failURL = req.URL.Redacted()
			return p
		}
		r, data, err := send(req, body)
		if err != nil {
			p.Err, p.sendErr, p.Stop, p.failURL = err, true, "erro", req.URL.Redacted()
			return p
		}
		if r.StatusCode >= 400 {
			p.Failed, p.Stop, p.failURL = &Response{r.Status, r.StatusCode, data}, "erro", req.URL.Redacted()
			return p
		}
		items, next, err := page(data, r.Header, pg)
		if err != nil {
			p.Err, p.Stop, p.failURL = fmt.Errorf("a página %d não tem o formato da spec: %v", p.Count+1, err), "erro", req.URL.Redacted()
			return p
		}
		for i, it := range items {
			var c bytes.Buffer
			if json.Compact(&c, it) != nil {
				p.Err, p.Stop, p.failURL = fmt.Errorf("a página %d não tem o formato da spec: item %d não é JSON", p.Count+1, i), "erro", req.URL.Redacted()
				return p
			}
			add := c.Len()
			if len(p.Items) > 0 {
				add++ // vírgula
			}
			full := len(p.Items) >= lim.Items
			over := lim.Bytes > 0 && size+add > lim.Bytes
			if over && len(p.Items) == 0 {
				p.Err, p.Stop, p.failURL = fmt.Errorf("o primeiro item tem %d bytes, acima do teto de %s da lista", c.Len(), Size(int64(lim.Bytes))), "erro", req.URL.Redacted()
				return p
			}
			if full || over {
				if i > 0 { // a página entrou na lista
					p.Count++
				}
				p.Stop = fmt.Sprintf("teto de %d itens", lim.Items)
				if over {
					p.Stop = "teto de " + Size(int64(lim.Bytes)) + " da lista"
				}
				p.Next, p.Skip = req.URL.Redacted(), i
				return p
			}
			p.Items = append(p.Items, c.Bytes())
			size += add
		}
		p.Count++
		if len(items) == 0 {
			p.Stop = "fim (página sem itens)"
			return p
		}
		if next == "" {
			p.Stop = "fim (a API não indicou próxima página)"
			return p
		}
		// Teto antes de conferir o link: parar por teto não depende dele. A
		// continuação só é mostrada quando o link é válido e da origem.
		capped := ""
		switch {
		case p.Count >= lim.Pages:
			capped = fmt.Sprintf("teto de %d páginas", lim.Pages)
		case len(p.Items) >= lim.Items:
			capped = fmt.Sprintf("teto de %d itens", lim.Items)
		}
		u, err := follow(req.URL, firstPath, next)
		if capped != "" {
			p.Stop = capped
			if err == nil && credential.Origin(u) == origin {
				p.Next = u.Redacted()
			}
			return p
		}
		if err != nil {
			p.Err, p.Stop = err, "erro"
			return p
		}
		if o := credential.Origin(u); o != origin {
			p.Err, p.Stop = fmt.Errorf("a API indicou a próxima página em %s, fora da origem %s; nada foi pedido lá", o, origin), "erro"
			return p
		}
		if seen[u.String()] {
			p.Err, p.Stop = fmt.Errorf("a API indicou de novo a página %s, já buscada; nada foi pedido de novo", u.Redacted()), "erro"
			return p
		}
		seen[u.String()] = true
		ctxSt := ctx
		if st != nil {
			ctxSt = context.WithValue(ctx, stateKey{}, st)
		}
		req = first.Clone(ctxSt)
		req.URL, req.Host = u, ""
	}
}

// page tira de uma resposta os itens e o próximo link ("" = fim).
func page(data []byte, h http.Header, pg spec.Paging) ([]json.RawMessage, string, error) {
	var items []json.RawMessage
	next := ""
	if pg.Items == "" {
		if err := json.Unmarshal(data, &items); err != nil {
			return nil, "", errors.New("a resposta não é uma lista JSON")
		}
	} else {
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(data, &obj); err != nil {
			return nil, "", errors.New("a resposta não é um objeto JSON")
		}
		raw, ok := obj[pg.Items]
		if !ok {
			return nil, "", fmt.Errorf("sem a propriedade %s", spec.Line(pg.Items))
		}
		if json.Unmarshal(raw, &items) != nil {
			return nil, "", fmt.Errorf("%s não é lista", spec.Line(pg.Items))
		}
		if pg.Next == spec.NextBody {
			if v, ok := obj["next"]; ok && !bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
				if json.Unmarshal(v, &next) != nil {
					return nil, "", errors.New("next não é texto")
				}
			}
		}
	}
	if pg.Next == spec.NextLink {
		next = nextLink(h.Values("Link"))
	}
	return items, strings.TrimSpace(next), nil
}

// follow resolve o link da próxima página pela URL da página que o trouxe
// e recusa esquema fora de http/https e usuário ou senha na URL.
//
// Completação (D1 do plano, emenda da SPEC-005-11): link que começa com
// "/" (não "//"), cujo caminho não é o da primeira requisição e é o fim
// dele por segmentos inteiros, ganha o prefixo que falta. O Mealie manda
// "/recipes?page=2" para "/api/recipes". Só o caminho muda; a origem é
// conferida por quem chama, depois desta função.
func follow(base *url.URL, firstPath, raw string) (*url.URL, error) {
	ref, err := url.Parse(raw)
	if err != nil {
		return nil, errors.New("a API indicou uma próxima página que não é URL; nada foi pedido")
	}
	u := base.ResolveReference(ref)
	u.Fragment, u.RawFragment = "", ""
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("a API indicou a próxima página com esquema %q (só http e https); nada foi pedido lá", spec.Line(u.Scheme))
	}
	if u.User != nil {
		return nil, errors.New("a API indicou a próxima página com usuário ou senha na URL; nada foi pedido lá")
	}
	if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") {
		lp := u.EscapedPath()
		if len(lp) > 1 && lp != firstPath && strings.HasSuffix(firstPath, lp) {
			fixed, err := url.Parse(firstPath[:len(firstPath)-len(lp)] + lp)
			if err == nil {
				u.Path, u.RawPath = fixed.Path, fixed.RawPath
			}
		}
	}
	return u, nil
}

// nextLink acha o alvo de rel="next" nos valores do header Link (RFC 8288):
// vários headers, vários valores por vírgula, rel com mais de um valor.
func nextLink(values []string) string {
	for _, v := range values {
		for v != "" {
			v = strings.TrimLeft(v, " \t,")
			if !strings.HasPrefix(v, "<") {
				_, rest, ok := cutOutside(v, ',')
				if !ok {
					break
				}
				v = rest
				continue
			}
			end := strings.IndexByte(v, '>')
			if end < 0 {
				break
			}
			target := v[1:end]
			params, rest, _ := cutOutside(v[end+1:], ',')
			v = rest
			for params != "" {
				var param string
				param, params, _ = cutOutside(params, ';')
				k, val, ok := strings.Cut(param, "=")
				if !ok || !strings.EqualFold(strings.TrimSpace(k), "rel") {
					continue
				}
				for _, rel := range strings.Fields(strings.Trim(strings.TrimSpace(val), `"`)) {
					if strings.EqualFold(rel, "next") {
						return strings.TrimSpace(target)
					}
				}
			}
		}
	}
	return ""
}

// cutOutside corta s no primeiro sep fora de aspas.
func cutOutside(s string, sep byte) (before, after string, found bool) {
	quoted := false
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '"':
			quoted = !quoted
		case s[i] == sep && !quoted:
			return s[:i], s[i+1:], true
		}
	}
	return s, "", false
}
