# CLAUDE.md — gh-openapi

Extensão do `gh` em Go. Escreva em pt-BR; código e commits seguem o padrão do
repo. Comandos: `make vet test build`; `make e2e` precisa de um Mealie de teste.

## Produto

Aponta para uma especificação OpenAPI e cria, **em tempo de execução**, duas
interfaces com a mesma fonte e as mesmas regras: comandos com flags em
`gh openapi` (pessoas) e tools MCP servidas pela mesma extensão (agentes).
Nomes, parâmetros, validação, autenticação e chamada HTTP ficam num só lugar.

## Decisões (tomadas: não reabrir)

- Caso real: Mealie (OpenAPI 3.1). Depois NetBox (3.0) como teste de escala.
- A API é registrada uma vez com um nome; nada de gerar código por API.
- Nomes: caminho da API mais verbo (`list`, `get`, `create`, `update`,
  `patch`, `delete`; `bulk-<verbo>` para ação na coleção quando existe a mesma
  no item), com arquivo opcional de apelidos. A tool MCP usa o mesmo nome com
  `_`. Colisão restante tem desempate determinístico.
- MCP: todas as operações viram tools, com `readOnlyHint` e `destructiveHint`
  derivados do método. O filtro é do cliente.
- Credenciais: login uma vez, token no chaveiro do sistema
  (`github.com/zalando/go-keyring`); sem chaveiro, variável de ambiente. O
  token só vai para o host do `servers` da API e nunca é parâmetro de tool.
- Bibliotecas: `kin-openapi` v0.153.0 e `github.com/modelcontextprotocol/go-sdk`.
  Sem `evcc-io/openapi-mcp` nem geradores. Outra dependência: perguntar antes.
- `list`, `show` e `call` continuam existindo.
- Parâmetros e corpo são validados contra o schema antes do envio.
- Apagar: a CLI pede confirmação (`--yes` pula); no MCP fica a anotação.
- O repo é público. README e guias de `docs/` em inglês, com par `.pt-BR.md`;
  specs, changelog e issues em português.

## Versão 1: fatias, nesta ordem

1. Abrir OpenAPI 3.1 e registrar uma API por nome.
2. Comandos e flags gerados da especificação, com apelidos.
3. Login com o token no chaveiro.
4. Servidor MCP com todas as tools (fluxo do Mealie de ponta a ponta).
5. Busca automática de todas as páginas.
6. Upload de arquivos.
7. Swagger 2.0.
8. Login pelo navegador (OAuth2/Entra ID).

Cada fatia: uma especificação, uma issue principal e um ou mais PRs.

## Processo

Concepção (especificar, esclarecer, planejar, tarefas): **Ian aprova** a
especificação e o plano. Construção (implementar, revisar, testar): agentes.
Operação (Mealie real, documentação): release é **só do Ian**.
Detalhes em [`docs/specs/README.md`](docs/specs/README.md).

A sessão principal orquestra os agentes de `.claude/agents/`. Cada um só entra
quando a tarefa precisa (ajuste pequeno: `implementador`, `revisor`,
`verificador`; `seguranca` só quando toca credencial ou rede). Retrabalho
volta ao `implementador` no máximo 2 vezes; depois a tarefa fica bloqueada,
com o motivo.

## Issues

- Uma por fatia, e outras quando fizer sentido: contexto e checklist, com as
  concluídas marcadas.
- Cada agente registra o que fez, decidiu ou achou. Todo comentário começa com
  o papel (`**[revisor]**`). Agente sem `Bash` devolve o texto e a sessão
  principal posta.
- Cite outro papel entre crases. **Nunca use `@`**.
- Labels de fase (`fase:*`) e papel (`papel:*`).

## Pull requests e merge

- Todo PR fecha ou referencia a issue e segue o modelo.
- Conventional Commits, sem linhas de coautoria. Squash: um commit por fatia.
- Os agentes juntam na `main` só quando **tudo** for verdade: especificação e
  plano da fatia aprovados pelo Ian; CI do PR verde; `revisor` e `verificador`
  aprovaram, e `seguranca` e `especialista-openapi` quando a mudança pede.
- A `main` não é protegida pelo GitHub: essa trava é o processo. Nunca push
  forçado, nunca reescrever a `main`. **Release e tag: só o Ian.**

## Perguntar antes (sessão `sessão principal`, via `SendMessage`)

- Dúvida de processo, permissão ou decisão não coberta aqui.
- Container ou volume no homelab; configuração do GitHub (visibilidade,
  permissões, segredos); release; dependência nova; qualquer ação destrutiva.
- Comando bloqueado pelo Claude Code: não contornar.
- Enquanto espera, seguir no que não depende da resposta.

Avisar a mesma sessão, em até 5 linhas com links, ao abrir ou juntar PR, ao
terminar ou bloquear uma fatia, ou quando precisar do Ian.

## Segredos e Mealie de teste

Nunca imprimir nem commitar token, senha ou `.env`. No CI cada PR sobe um
Mealie `v3.32.0` descartável (`scripts/mealie-ci.sh`).
