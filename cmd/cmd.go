// Package cmd concentra os comandos da extensão. Fica separado do main
// para ser testável sem executar o processo.
package cmd

import (
	"errors"
	"fmt"
	"io"

	"github.com/0xHackerSpace/gh-openapi/internal/registry"
)

const usageText = `gh openapi — consulta APIs descritas por uma especificação OpenAPI

Uso:
  gh openapi <api> <recurso...> <verbo> [flags]
  gh openapi list <spec> [--tag T] [--filter TEXTO]
  gh openapi show <spec> <operationId | "METHOD /path">
  gh openapi call <spec> <operationId | "METHOD /path"> [flags]
  gh openapi api <add|list|show|remove|refresh|login|logout|status> ...
  gh openapi mcp <api> [--upload-dir PASTA]...
  gh openapi help

<spec> é o nome de uma API registrada, um arquivo local ou uma URL http(s)
(JSON ou YAML; Swagger 2.0, OpenAPI 3.0 ou 3.1). Um nome registrado vence um
arquivo de mesmo nome; use ./nome para o arquivo. Referências externas
($ref) só são seguidas dentro da origem da spec.

Swagger 2.0: a base vem de host, basePath e schemes (https se listado,
senão http; sem schemes, o esquema de onde a spec foi lida; sem host, a
origem dela); ws e wss não contam. Lista em query, header, path e formData
vai pelo collectionFormat (csv quando ausente). formData com arquivo é
upload multipart; formData sem arquivo seria urlencoded e é recusado.

api (registro por nome, guardado na configuração do gh):
  api add <nome> <origem> [--server URL] [--force] [--yes]
                           registra a spec e fixa o endereço base das chamadas
  api list                 lista as APIs registradas
  api show <nome>          mostra os detalhes de uma API
  api remove <nome>        remove o registro
  api refresh <nome> [--yes]
                           relê a origem e mostra o que mudou antes de gravar;
                           mudança de origem do endereço base (esquema, host
                           ou porta) pede confirmação e apaga a credencial
  api login <nome> [--scheme NOME]
                           guarda a credencial no chaveiro do sistema; o token
                           vem do terminal (sem eco) ou da entrada padrão
  api login <nome> --web --client-id ID [--issuer URL | --auth-url URL
            --token-url URL] [--scope ESCOPO]... [--scheme NOME]
                           login pelo navegador (OAuth2 authorization code com
                           PKCE, retorno em http://127.0.0.1:<porta>/callback);
                           só cliente público (App Registration sem segredo).
                           Endereços: as flags, senão o fluxo
                           authorizationCode ou o openIdConnectUrl do
                           esquema; da spec e fora da origem da API, pedem
                           confirmação no terminal.
                           Escopos: --scope, senão os do fluxo; offline_access
                           entra se a descoberta o listar. O token é renovado
                           sozinho antes do envio (CLI e MCP, nunca no
                           --dry-run); se a renovação falhar, refaça o login.
                           Exige o chaveiro do sistema
  api logout <nome>        apaga a credencial do chaveiro (o login pelo
                           navegador não é revogado no provedor)
  api status [<nome>]      de onde vem a credencial, esquema e origem (nunca o valor)

Comandos gerados (só para API registrada): cada operação vira um comando
com as palavras do caminho mais um verbo (list, get, create, update, patch,
delete; bulk-<verbo> na coleção), ex.: gh openapi mealie recipes list.
  gh openapi <api> [<recurso...>] --help   lista os comandos de cada nível
  gh openapi <api> <comando> --help        operação, flags e campos do corpo
Cada parâmetro e campo escalar do corpo vira flag (perPage -> --per-page);
os sem flag (igual a flag fixa, objeto, lista) vão por -p nome=valor e
-f chave=valor. As flags fixas são as de call, mais --yes e --help.
Apelidos: <config do gh>/openapi/apis/<api>.aliases, uma linha por
apelido, "<palavras> = <operationId | METHOD /path>"; o apelido substitui o
nome gerado. api show mostra o arquivo e as entradas recusadas.

Valores de parâmetros e corpo são validados contra a spec antes do envio,
também em --dry-run, nos comandos gerados e em call; não há como pular.
DELETE pede confirmação no terminal; --yes envia sem perguntar e, sem
terminal, é obrigatório.

Servidor MCP: gh openapi mcp <api> serve a API registrada como tools MCP
pela entrada e saída padrão (uma API por processo). Cada operação é uma
tool com o nome do comando com "_" (recipes list -> recipes_list; acima de
64 caracteres, encurtado). GET, HEAD e OPTIONS são só leitura; DELETE, PUT
e PATCH, destrutivos. A tool valida como o comando, envia DELETE sem
perguntar e usa a credencial do login ou da variável; nunca a recebe como
entrada. Upload pela tool só lê arquivos das pastas dadas por
--upload-dir (sem ela, recusado). "mcp" não pode ser nome de API.
Exemplo de cliente:
  claude mcp add mealie -- gh openapi mcp mealie
Detalhes: gh openapi mcp --help.

call:
  -p, --param nome=valor   parâmetro de path, query ou header (repetível)
  -f, --field chave=valor  campo do corpo JSON (repetível; valor JSON ou texto)
      --input arquivo      corpo da requisição de um arquivo ('-' = stdin)
  -H, --header K:V         header extra (repetível)
      --server URL         sobrescreve o servidor (da spec ou do registro) só nesta chamada
      --dry-run            mostra a requisição sem enviar
      --yes                envia DELETE sem perguntar
      --paginate           segue as páginas indicadas pela API (operação GET
                           paginável: a spec declara next ou o header Link);
                           a saída é uma lista só com os itens, o resumo vai
                           para o stderr
      --max-pages N        teto de páginas (padrão 100; só com --paginate)
      --max-items N        teto de itens (padrão 10000; só com --paginate)
      --max-upload N       teto do total de arquivos da chamada, em MiB
                           (padrão 100, de 1 a 1024)

Upload de arquivos (corpo multipart/form-data ou arquivo inteiro): no
multipart, -f campo=@CAMINHO indica um arquivo ('-' = entrada padrão, uma
vez por chamada) e -f campo=@@texto envia o texto "@texto"; os outros
campos vão por -f como texto. Corpo que é o arquivo inteiro vai por --input
CAMINHO; com tipo curinga (image/*), o tipo vem da extensão ou de
-H "Content-Type: ...". Nos comandos gerados, cada campo de arquivo é uma
flag que recebe o caminho (repetível na lista). Com arquivo, o envio falha
se ficar 30 s sem progresso; a resposta tem 30 s depois do envio; a chamada
inteira, 10 min. Upload nunca segue redirect, nem na mesma origem, e nada é
reenviado. --dry-run mostra as partes (caminho, nome, tamanho e tipo), nunca
o conteúdo. application/x-www-form-urlencoded segue recusado.

Cada requisição tem tempo máximo de 30 s, e cada resposta, teto de 10 MiB
lidos; nada é reenviado. Com --paginate, cada página vai à origem da API
com as mesmas regras de credencial; link de próxima página fora dela para a
busca com erro, sem pedir nada lá. Os comandos gerados de operação
paginável têm as mesmas flags (openapi-<nome> se um parâmetro já tem o
nome), e a tool MCP, a entrada paginate.

Credencial de uma API registrada: api login, ou a variável
GH_OPENAPI_TOKEN_<NOME> (maiúsculas, "-" vira "_"), que vale sobre o chaveiro.
Ela vai só para a origem (esquema, host e porta) do endereço base do login,
nas operações cujo security a exige; por http, só a loopback ou com
confirmação no login (a variável, nunca). Redirect para outra origem não é
seguido. Por chamada vale uma credencial: -H no mesmo header, senão a da API,
senão o token do gh. O header de credencial da spec não vira flag; no
--dry-run aparece mascarado com a fonte (login, env, -H, gh).

O token do gh (só sem credencial da API) vai só por https. O de github.com
vai só para github.com, api.github.com, uploads.github.com e
codeload.github.com; outro host que o gh conhece (configurado no gh ou em
GH_HOST) recebe o próprio token só no host exato, sem subdomínio. http e
qualquer outro host nunca recebem o token; um redirect que o levaria para
eles não é seguido. Para outra API, use -H "Authorization: ...".
`

// Run executa a extensão com os argumentos (sem o nome do binário).
func Run(args []string, out io.Writer) error {
	if len(args) == 0 {
		_, err := fmt.Fprint(out, usageText)
		return err
	}
	rest := args[1:]
	switch args[0] {
	case "list":
		return list(rest, out)
	case "show":
		return show(rest, out)
	case "call":
		return call(rest, out)
	case "api":
		return apiCmd(rest, out)
	case "mcp":
		return mcpCmd(rest, out)
	case "help", "-h", "--help":
		_, err := fmt.Fprint(out, usageText)
		return err
	default:
		// Uma API registrada vira grupo de comandos; caminho ou URL nunca é
		// nome válido (SPEC-002-06).
		if registry.ValidName(args[0]) == nil {
			_, err := registry.Get(args[0])
			if err == nil {
				return runAPI(args[0], rest, out)
			}
			if !errors.Is(err, registry.ErrNotRegistered) {
				return err
			}
		}
		return fmt.Errorf("comando desconhecido %q (use 'gh openapi help')", args[0])
	}
}
