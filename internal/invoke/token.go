package invoke

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/0xHackerSpace/gh-openapi/internal/credential"
	"github.com/cli/go-gh/v2/pkg/api"
	"github.com/cli/go-gh/v2/pkg/auth"
	"github.com/cli/go-gh/v2/pkg/config"
)

// Transport fica nil em produção (o go-gh resolve http_unix_socket);
// os testes o trocam para aceitar o certificado do servidor de teste.
var Transport http.RoundTripper

// githubHosts são os únicos hosts do GitHub público que recebem o token de
// github.com; qualquer outro *.github.com fica sem ele.
var githubHosts = []string{"github.com", "api.github.com", "uploads.github.com", "codeload.github.com"}

// client devolve o cliente do go-gh com o token do gh só quando a URL é
// https e o host é um de githubHosts (token de github.com) ou, exatamente, um
// host que o gh conhece (configurado ou GH_HOST), sem normalizar subdomínio.
// Para qualquer outro host não consulta o gh: com GH_ENTERPRISE_TOKEN o go-gh
// devolveria esse token para qualquer host. Com Authorization da pessoa o
// cliente é o mesmo, sem o token (SPEC-003-42).
func client(req *http.Request) (*http.Client, error) {
	key, hosts, token := ghToken(req.URL)
	if token == "" {
		return &http.Client{Transport: Transport}, nil
	}
	// GH_DEBUG=api mostraria o corpo urlencoded, com a senha, no stderr:
	// com esse corpo o log do go-gh fica desligado (SPEC-017-46).
	st := stateOf(req)
	noLog := st != nil && st.form
	if hasAuthorization(req) {
		// Host que nenhuma URL tem e token falso: vazio, o go-gh buscaria o do
		// gh, e o poria no redirect que perdeu o header da pessoa.
		return api.NewHTTPClient(api.ClientOptions{Host: ".", AuthToken: "none", Transport: Transport, LogIgnoreEnv: noLog})
	}
	return api.NewHTTPClient(api.ClientOptions{
		Host: key, AuthToken: token, Transport: Transport,
		CheckRedirect: semTokenFora(key, hosts), LogIgnoreEnv: noLog,
	})
}

// hasAuthorization diz se a pessoa informou Authorization (-H ou -p), também
// vazio.
func hasAuthorization(req *http.Request) bool {
	_, ok := req.Header["Authorization"]
	return ok
}

// ghToken diz se o gh mandaria o token para u, com a regra de client:
// token vazio = não envia. key e hosts servem ao CheckRedirect.
func ghToken(u *url.URL) (key string, hosts []string, token string) {
	h := credential.Host(u)
	key, hosts = h, []string{h}
	if slices.Contains(githubHosts, h) {
		key, hosts = "github.com", githubHosts
	} else if auth.NormalizeHostname(h) != h || !slices.ContainsFunc(auth.KnownHosts(), func(k string) bool {
		return strings.EqualFold(k, h)
	}) {
		return "", nil, ""
	}
	if u.Scheme != "https" {
		return "", nil, ""
	}
	token, _ = auth.TokenForHost(key)
	return key, hosts, token
}

// semTokenFora recusa o redirect que levaria o token para fora de hosts ou
// para http. O headerRoundTripper do go-gh recoloca o token a cada salto em
// todo host igual a key, subdomínio dele ou o api_host configurado.
func semTokenFora(key string, hosts []string) func(*http.Request, []*http.Request) error {
	apiHost := ""
	if cfg, _ := config.Read(nil); cfg != nil {
		apiHost, _ = cfg.Get([]string{"hosts", key, "api_host"})
	}
	return func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		h := strings.ToLower(req.URL.Hostname()) // como o go-gh compara
		recebe := h == key || strings.HasSuffix(h, "."+key) || strings.EqualFold(h, apiHost)
		if recebe && (req.URL.Scheme != "https" || !slices.Contains(hosts, credential.Host(req.URL))) {
			return fmt.Errorf("redirect to %s not followed: it would carry the gh token", req.URL.Redacted())
		}
		return nil
	}
}
