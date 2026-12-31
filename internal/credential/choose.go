package credential

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// ErrRefused marca a recusa definitiva da renovação de um login pelo
// navegador (4xx do provedor ou sem refresh token). Só ela deixa a chamada
// seguir com outro requisito completo; erro passageiro aborta (D1).
var ErrRefused = errors.New("refresh refused")

// Frases fixas que só a tool MCP mostra no requisito incompleto (SPEC-020-03, 05).
const (
	ToolSetup   = "The person sets up these credentials in a terminal with the commands above; this tool does not take credentials."
	ToolEnvNote = "A variable only applies if it is set in the environment the MCP client starts this server with, and only after the server restarts; a login applies to the next call, without a restart."
)

// Incomplete é a recusa de requisito incompleto (SPEC-016-18). Error é a
// mensagem da CLI; Tool, a do resultado da tool MCP (SPEC-020).
type Incomplete struct{ cli, tool string }

func (e *Incomplete) Error() string { return e.cli }
func (e *Incomplete) Tool() string  { return e.tool }

// Choice é o que Choose decidiu para uma chamada.
type Choice struct {
	Send     []*Credential // do requisito escolhido; vazio = nenhuma
	Warnings []string
	Err      error // requisito incompleto (SPEC-016-18) ou renovação (SPEC-008-27)
}

// slot é o estado de um esquema enviável nesta chamada.
type slot struct {
	given   bool        // o header já está na requisição (-H ou -p)
	cred    *Credential // pode ir; nil = ausente
	stored  *Credential // a do conjunto, mesmo que não possa ir
	why     string      // por que está ausente
	renewed bool
}

// Choose escolhe, sem I/O, o primeiro requisito completo da operação
// (SPEC-016-12 a 20, 41, 42) e as credenciais que vão. given diz se o header
// já está na requisição; to é o destino. A renovação vem de set.Renew, só
// para as credenciais do candidato, e o que ela devolve passa de novo pelas
// regras de origem e de http (ressalva 1).
func Choose(reqs []Requirement, sendable []Scheme, set *Set, to *url.URL, given func(header string) bool) Choice {
	var ch Choice
	ch.Warnings = append(ch.Warnings, set.Warnings...)
	byName := map[string]Scheme{}
	for _, s := range sendable {
		byName[s.Name] = s
	}
	first := ""
	if len(sendable) > 0 {
		first = sendable[0].Name
	}
	origin := Origin(to)
	block := func(c *Credential) string {
		switch {
		case c.Origin != origin:
			return fmt.Sprintf("pinned to %s, this call goes to %s", c.Origin, origin)
		case to.Scheme != "https" && !Loopback(to.Hostname()) && !c.AllowHTTP:
			return "http outside loopback"
		}
		return ""
	}
	slots := map[string]*slot{}
	get := func(name string) *slot {
		if sl, ok := slots[name]; ok {
			return sl
		}
		sl := &slot{why: "no credential"}
		s, ok := byName[name]
		if ok && given(s.Header) {
			sl.given = true
		}
		for _, c := range set.Creds {
			if c != nil && c.Scheme.Name == name {
				sl.stored = c
				if sl.why = block(c); sl.why == "" {
					sl.cred = c
				}
				break
			}
		}
		slots[name] = sl
		return sl
	}
	scheme := func(name string) Scheme {
		if s, ok := byName[name]; ok {
			return s
		}
		return Scheme{Name: name}
	}

	type partial struct {
		req     Requirement
		missing []string
		dup     string
	}
	var partials []partial
	var refusals []error
	var anon *Requirement
	for i := range reqs {
		req := reqs[i]
		if len(req.Schemes) == 0 {
			if anon == nil {
				anon = &reqs[i] // D2: só com não enviáveis vale como {}
			}
			continue
		}
		usable := 0
		var missing []string
		for _, n := range req.Schemes {
			sl := get(n)
			switch {
			case sl.given:
			case sl.cred != nil:
				usable++
			default:
				missing = append(missing, n)
			}
		}
		if h := dupHeader(req, scheme); h != "" {
			if usable > 0 {
				partials = append(partials, partial{req: req, dup: h})
			}
			continue
		}
		if len(missing) > 0 {
			if usable > 0 {
				partials = append(partials, partial{req: req, missing: missing})
			}
			continue
		}
		// Candidato: renova só o que ele usa.
		ok := true
		for _, n := range req.Schemes {
			sl := get(n)
			if sl.given || sl.renewed || sl.cred.OAuth == nil {
				continue
			}
			if set.Renew == nil {
				if sl.cred.Source == "login" && sl.cred.OAuth.Expiring(time.Now()) {
					ch.Warnings = append(ch.Warnings, fmt.Sprintf("the browser login of %s (scheme %s) has expired; the real call refreshes it first", set.API, Clean(scheme(n).Label())))
				}
				sl.renewed = true
				continue
			}
			c, err := set.Renew(sl.cred)
			sl.renewed = true
			switch {
			case err != nil && !errors.Is(err, ErrRefused):
				ch.Err = err
				return ch
			case err != nil:
				refusals = append(refusals, err)
				sl.cred, sl.why = nil, "refresh refused by the provider"
				ok = false
			case c == nil || c.Scheme.Name != n:
				sl.cred, sl.why = nil, "the login changed during the refresh"
				ok = false
			case block(c) != "":
				sl.cred, sl.why = nil, block(c)
				ok = false
			default:
				sl.cred = c
			}
		}
		if !ok {
			partials = append(partials, partial{req: req, missing: missingOf(req, get)})
			continue
		}
		for _, n := range req.Schemes {
			if sl := get(n); !sl.given {
				ch.Send = append(ch.Send, sl.cred)
			}
		}
		for _, err := range refusals {
			ch.Warnings = append(ch.Warnings, Clean(strings.TrimSuffix(err.Error(), "; nothing was sent"))+"; this call used another security requirement")
		}
		ch.Warnings = append(ch.Warnings, unsent(req)...)
		return ch
	}
	if len(refusals) > 0 {
		ch.Err = refusals[0] // D1: sem outro completo, nem {} vale
		return ch
	}
	if len(partials) > 0 && anon == nil {
		// b é a mensagem da CLI; tb, a da tool, com o mesmo texto sem o -H.
		var b, tb strings.Builder
		both := func(format string, a ...any) {
			fmt.Fprintf(&b, format, a...)
			fmt.Fprintf(&tb, format, a...)
		}
		both("the credentials of %s do not cover any security requirement of this operation; nothing was sent", set.API)
		for _, p := range partials {
			if p.dup != "" {
				both("\n  requirement %s: two schemes use the header %q; this extension cannot send them together", p.req.Label(), Clean(p.dup))
				continue
			}
			var why []string
			for _, n := range p.missing {
				why = append(why, fmt.Sprintf("%s (%s)", Clean(scheme(n).Label()), get(n).why))
			}
			both("\n  requirement %s: missing %s", p.req.Label(), strings.Join(why, ", "))
			for _, n := range p.missing {
				s := scheme(n)
				fmt.Fprintf(&b, "\n    %s: %s", Clean(s.Label()), Hint(set.API, s, true, n == first))
				fmt.Fprintf(&tb, "\n    %s: %s", Clean(s.Label()), LoginHint(set.API, s, true, n == first))
			}
		}
		tb.WriteString("\n" + ToolSetup + "\n" + ToolEnvNote)
		ch.Err = &Incomplete{cli: b.String(), tool: tb.String()}
		return ch
	}
	if anon != nil {
		ch.Warnings = append(ch.Warnings, unsent(*anon)...)
	}
	// Sem requisito completo nem parcial: sai sem credencial da API, com os
	// avisos de hoje (SPEC-003-18) das que a origem ou o http barraram.
	seen := map[*Credential]bool{}
	for _, req := range reqs {
		for _, n := range req.Schemes {
			sl := get(n)
			c := sl.stored
			if sl.given || c == nil || sl.cred != nil || seen[c] {
				continue
			}
			seen[c] = true
			switch {
			case strings.HasPrefix(sl.why, "pinned"):
				ch.Warnings = append(ch.Warnings, fmt.Sprintf("the credential for %s was not sent: %s differs from the origin pinned at login (%s)", set.API, origin, c.Origin))
			case sl.why == "http outside loopback":
				ch.Warnings = append(ch.Warnings, fmt.Sprintf("the credential for %s was not sent: %s is http outside loopback (unencrypted)", set.API, origin))
			}
		}
	}
	return ch
}

func missingOf(req Requirement, get func(string) *slot) []string {
	var out []string
	for _, n := range req.Schemes {
		if sl := get(n); !sl.given && sl.cred == nil {
			out = append(out, n)
		}
	}
	return out
}

// dupHeader é o header que dois esquemas do requisito usam (sem caixa);
// "" se nenhum.
func dupHeader(req Requirement, scheme func(string) Scheme) string {
	var seen []string
	for _, n := range req.Schemes {
		h := scheme(n).Header
		if HasFold(seen, h) {
			return h
		}
		seen = append(seen, h)
	}
	return ""
}

// UnsentCLI é o fim do aviso de esquema não enviado que só vale na CLI: o
// MCP o tira, para não convidar o agente a pôr segredo em argumento de tool
// (decisão do Ian em 2026-12-30).
const UnsentCLI = ": give it with -p or -H"

// unsent são os avisos da decisão 4: o esquema que a extensão não envia
// fica por conta da pessoa.
func unsent(req Requirement) []string {
	var out []string
	for _, u := range req.Unsent {
		out = append(out, "the scheme "+Clean(u)+" is not sent by this extension"+UnsentCLI)
	}
	return out
}
