---
id: SPEC-020
titulo: Mensagens da tool MCP sobre credencial sem sugerir -H
status: implementada
verificacao: automatizada
origem: issue
criado_em: 2026-12-30
atualizado_em: 2026-12-31
implementado_por:
  - internal/credential/credential.go
  - internal/credential/choose.go
  - internal/invoke/invoke.go
  - internal/mcpserver/server.go
---

# SPEC-020 — Mensagens da tool MCP sobre credencial sem sugerir -H

Issue de origem: 0xHackerSpace/gh-openapi#113.

## Intenção

A credencial nunca é parâmetro de tool (`CLAUDE.md`, Decisões; SPEC-004-14,
SPEC-016-26). Mesmo assim, quando falta parte das credenciais de um requisito
de segurança, o resultado de erro da tool repete a mensagem da CLI
(SPEC-016-18, 25): para cada esquema que falta, o comando de login, a variável
e um exemplo `-H "<Header>: ..."`. Para o agente que lê o resultado, o `-H` é
um convite a pôr o segredo em algum lugar que ele controla: no argumento de
outra tool, num comando de terminal que ele mesmo roda ou na conversa. A
SPEC-016 já tirou o `-p` e o `-H` do aviso de esquema não enviado na tool
(SPEC-016-42, decidido pelo Ian no PR #112); a mensagem de requisito
incompleto ficou de fora.

Esta spec faz toda mensagem de credencial que chega ao resultado de uma tool
orientar a **pessoa** a configurar a credencial pela CLI, sem sugerir forma de
o agente enviar o segredo. A CLI não muda: lá quem lê é a pessoa, e o `-H` é
uma opção legítima dela.

Alternativas descartadas:

- **Tirar a mensagem e devolver só "credencial ausente".** A pessoa perde o
  comando de login, que é o que resolve, e a SPEC-016-25 exige os esquemas
  que faltam e o comando.
- **Mesma mensagem nas duas interfaces, sem `-H` também na CLI.** Muda a CLI
  sem motivo: lá o `-H` é da pessoa, e a SPEC-016-18 o pede.

## Comportamento esperado

**Requisito incompleto na tool.** O resultado de erro continua nomeando a API,
os requisitos considerados e os esquemas que faltam em cada um, com o motivo
de cada esquema (SPEC-016-18, 20, 25). Para cada esquema que falta, diz o
comando de login que a pessoa roda no terminal, com `--scheme` quando o nome
do esquema é seguro para colar (a mesma regra da CLI). A variável de ambiente
segue a questão 1. O resultado diz, em uma frase, que a credencial é
configurada pela pessoa fora da tool e que a tool não recebe credencial. O
resultado não traz `-H`, `-p` nem um header de exemplo com valor (`<Header>:
...`). A linha de cada esquema começa pelo nome dele, seguido de `:` e da
orientação de login, como hoje; um esquema chamado `X-API-Key` gera
`X-API-Key: use gh openapi api login ...`, o que é permitido, porque não é
exemplo de header.

**Outras mensagens de credencial na tool.** O aviso de esquema não enviado já
sai sem `-p` nem `-H` (SPEC-016-42) e não muda. Parâmetro `in: cookie` não
vira entrada de tool, mas a recusa de cookie com `-H "Cookie: ..."` chega à
tool quando a operação tem um parâmetro de path, query ou header com o mesmo
nome do cookie e a chamada o informa. Na tool, essa recusa diz que o
parâmetro de cookie não é enviado pela extensão e que nada foi enviado, sem
`-H` nem `Cookie:`.
_Emenda (issue #119, 2026-12-31): a recusa de cookie não chega mais à tool
pelo nome repetido; o valor vai ao parâmetro de path, query ou header de
mesmo nome (SPEC-023). (Autorizado pelo Ian em 2026-12-31, issue #119.)_

**CLI.** Comando gerado, `call`, `--dry-run`, `api login`, `api status` e
`api show` mostram as mesmas mensagens de antes, com o `-H` de exemplo.

## Critérios de aceitação

### Tool MCP

Nesta seção, "contém `-H`" ou "contém `-p`" quer dizer que o texto tem `-H`
ou `-p` como opção isolada (precedido de início, espaço ou aspas e seguido
de fim, espaço ou aspas), não como parte de outra palavra: `my-portal` ou
`X-Hub` não contam. Vale para SPEC-020-02, 08, 09 e 14.

- **SPEC-020-01** — Com requisito incompleto (SPEC-016-18), o resultado de
  erro da tool contém o nome da API, cada esquema que falta e, para cada um,
  o comando `gh openapi api login <api>` com `--scheme <esquema>` quando o
  nome do esquema só tem `[A-Za-z0-9._-]`.
- **SPEC-020-02** — Esse resultado não contém `-H`, `-p`, nem um exemplo de
  header com valor no formato `<Header>: ...` (ex.: `X-API-Key: ...`,
  `Authorization: ...`). Conferido com um esquema `apiKey` em header e um
  `http` `bearer`. O nome do esquema seguido de `:` e da orientação de login
  não conta como exemplo: com um esquema `apiKey` chamado `X-API-Key` no
  header `X-API-Key`, o resultado contém `X-API-Key: use gh openapi api
  login` (exigido por SPEC-020-01) e não contém `X-API-Key: ...`.
- **SPEC-020-03** — Esse resultado contém uma frase fixa que diz que a pessoa
  configura a credencial no terminal e que a tool não recebe credencial (o
  texto exato fica no plano).
- **SPEC-020-04** — Esquema cujo nome tem caractere fora de `[A-Za-z0-9._-]`
  não entra no comando: o resultado diz que a pessoa escolhe o esquema no
  terminal, como na CLI.
- **SPEC-020-05** — Variável de ambiente (decisão 1): para cada esquema que
  falta, o resultado cita as mesmas variáveis que a mensagem da CLI cita
  para ele (hoje, a variável do esquema e, no primeiro esquema enviável, a
  variável da API). O resultado diz que a variável só vale se estiver no
  ambiente com que o cliente MCP sobe o servidor, e só depois de reiniciar o
  servidor.
- **SPEC-020-06** — Nenhum valor de credencial aparece no resultado: um teste
  com valores sentinela em dois esquemas confere o requisito incompleto pela
  tool (SPEC-016-38).
- **SPEC-020-07** — O servidor segue no ar depois do erro, e um login feito
  depois vale na chamada seguinte, sem reiniciar (SPEC-016-25, SPEC-004-23).
- **SPEC-020-08** — Nenhum resultado de tool (erro ou aviso) nos caminhos de
  credencial contém `-H` ou `-p` como sugestão: requisito incompleto,
  esquema não enviado (SPEC-016-42) e renovação de login pelo navegador
  recusada (SPEC-016-20).
- **SPEC-020-09** — Uma operação com parâmetro `in: cookie` não tem entrada
  para ele na tool; uma chamada com o nome do cookie como chave é recusada
  sem requisição, e o resultado não contém `-H` nem `Cookie:`.
- **SPEC-020-14** — Numa operação com um parâmetro `in: cookie` e um
  parâmetro `in: query` com o mesmo nome, a chamada da tool que informa o de
  query é recusada sem requisição (um `httptest` confere zero requisições),
  e o resultado nomeia o parâmetro de cookie, diz que nada foi enviado e
  não contém `-H` nem `Cookie:`. O mesmo com path e header no lugar de
  query.
  _Emenda (issue #119, 2026-12-31): a chamada da tool que informa o
  parâmetro de query, path ou header de mesmo nome do cookie deixa de ser
  recusada; o valor vai a esse parâmetro (SPEC-023-08). (Autorizado pelo
  Ian em 2026-12-31, issue #119.)_

### CLI

- **SPEC-020-10** — Pelo comando gerado, pelo `call` e em `--dry-run`, a
  mensagem de requisito incompleto é a mesma de antes desta spec (com o
  `-H` de exemplo), conferida contra a `main` em 3e5468d.
- **SPEC-020-11** — As saídas de `api login`, `api status` e `api show` que
  citam como dar a credencial não mudam.
- **SPEC-020-12** — `call -p` com parâmetro de cookie, e o comando gerado com
  o nome repetido de SPEC-020-14, seguem recusados sem envio, com a mesma
  mensagem de antes.
  _Emenda (issue #119, 2026-12-31): a segunda metade ("e o comando gerado
  com o nome repetido de SPEC-020-14") deixa de valer: o valor vai ao
  parâmetro de path, query ou header (SPEC-023-01, 02); a primeira metade
  (cookie sem homônimo) segue (SPEC-023-07). (Autorizado pelo Ian em
  2026-12-31, issue #119.)_

### Compatibilidade do código

- **SPEC-020-13** — Os testes existentes passam, salvo os que conferem o
  `-H` no resultado da tool, ajustados a esta spec; `go.mod` e `go.sum` sem
  diff contra a `main`.

## Compatibilidade

- Cliente MCP (agente) que lia o resultado de requisito incompleto: a
  mensagem perde o `-H` de exemplo e ganha a frase de SPEC-020-03 (e a nota
  da variável, se a questão 1 ficar com a recomendação). Quem fazia parse do
  texto pode quebrar; o texto não é contrato.
- CLI: nada muda.
- Nenhuma tool ganha nem perde entrada.

## Fora de escopo

- A mensagem de upload que sugere `-H "Content-Type: <type>"` quando a
  extensão do arquivo não indica o tipo: não é credencial e já diz "on the
  CLI".
- Enviar parâmetro `in: cookie` (pela CLI ou pela tool) e esquema `apiKey` em
  cookie (SPEC-003-15).
- Mudar a mensagem da CLI para parâmetro de cookie, que também sugere `-H`.
- O valor de um parâmetro de path, query ou header ser lido também como o
  do cookie de mesmo nome, recusando a chamada (CLI e tool): defeito à parte,
  para issue própria; esta spec só muda o texto da recusa na tool.
  _Emenda (issue #119, 2026-12-31): resolvido pela SPEC-023. (Autorizado
  pelo Ian em 2026-12-31, issue #119.)_
- Ensinar o agente a rodar `api login` por conta própria: o login colado lê o
  token do terminal da pessoa (SPEC-003).
- Mensagens de erro vindas da própria API (corpo da resposta).

## Questões em aberto

**[RESOLVIDA] 1. A variável de ambiente na mensagem da tool.** A
SPEC-016-25 só exige o comando de login. A variável é a saída sem chaveiro
(`CLAUDE.md`), mas o servidor MCP lê o ambiente do próprio processo: definir
a variável depois não vale sem reiniciar o servidor.
(A) Só o comando de login. Mensagem mais curta; quem não tem chaveiro não
vê a alternativa.
(B) Comando de login e nome da variável, com a nota de que ela só vale ao
reiniciar o servidor MCP (SPEC-020-05).
(C) Login e variável, sem nota, como hoje.
**Recomendação: (B).** Mantém a saída sem chaveiro e evita que a pessoa
defina a variável e veja o mesmo erro. Os critérios estão escritos por ela;
com (A), SPEC-020-05 sai; com (C), perde a nota.

## Decisões do dono

1. **Variável de ambiente na mensagem.** (B): a mensagem cita o comando de
   login e o nome da variável, com a nota de que ela só vale ao reiniciar o
   servidor MCP (SPEC-020-05). Decidido pelo Ian em 2026-12-30.

## Emendas necessárias

A fazer quando esta spec for aprovada. Aplicadas em 2026-12-30 (issue
#113), no formato do plano:

- **SPEC-016**, parágrafo "MCP" ("com a mesma informação da CLI") e
  **SPEC-016-25**: na tool, sem o `-H` de exemplo (SPEC-020-01 a 05).
  SPEC-016-18 não muda (vale para a CLI).
- **SPEC-004-24** (emenda da issue #103): o erro da tool segue a SPEC-020.

## Notas de estado

Rascunho de 2026-12-30 (`produto`), da `main` em 3e5468d.

Ajuste de 2026-12-30 (`produto`), pela revisão do `especialista-openapi`,
aprovado pelo Ian no mesmo dia: SPEC-020-02 proíbe só o exemplo de header
com valor, não o nome do esquema seguido da orientação (`choose.go` escreve
`<esquema>: <dica>`); `-H` e `-p` contam como opção isolada (definição no
topo de "Tool MCP", vale para 02, 08, 09 e 14); SPEC-020-05 cita as mesmas
variáveis da CLI (`Hint`: a do esquema por `SchemeEnvName` e, no primeiro
esquema enviável, a da API por `EnvName`) e diz que a variável vale no
ambiente com que o cliente MCP sobe o servidor, só depois de reiniciá-lo.

Lido: `CLAUDE.md`, `docs/specs/README.md`, o modelo, SPEC-016 (critérios
15 a 26, 38 a 42), SPEC-017 e SPEC-019 (estilo), SPEC-004 (14, 22 a 26).
Código lido para situar o problema (não é o COMO): `Hint` em
`internal/credential/credential.go` monta login, variável e `-H`; a recusa
de requisito incompleto em `internal/credential/choose.go` usa `Hint` e
chega à tool pelo `AuthError` em `internal/mcpserver/server.go`, que repassa
o texto; `withWarnings` já tira o `UnsentCLI` dos avisos. A recusa de cookie
em `internal/invoke/invoke.go` sugere `-H "Cookie: ..."`, mas
`internal/catalog/catalog.go` (`params`) só leva path, query e header, então
o cookie não vira entrada de tool. Mesmo assim, `arguments`
(`internal/mcpserver/server.go`) guarda os valores pelo nome do parâmetro,
sem o `in`, e `Prepare` os busca só pelo nome: um cookie com o mesmo nome de
um parâmetro de path, query ou header recebe o valor dele e cai na recusa
com `-H "Cookie: ..."` (SPEC-020-14). Que o valor de outro parâmetro seja
lido como o do cookie é um defeito à parte (ver "Fora de escopo"). As outras
chamadas de `Hint` estão em `cmd/auth.go` (só CLI).

Não verificado:

- O texto da issue #113: sem `Bash` nesta sessão, `gh issue view` não rodou.
  O escopo vem do pedido da sessão principal e do código lido.
- Nada foi executado; a leitura de que o servidor MCP não vê variável
  definida depois de subir vem do código (o ambiente é o do processo), não
  de teste.
- Se a renovação recusada (SPEC-016-20) chega à tool com algum `-H`: pela
  leitura, a mensagem cita `gh openapi api login --web`, sem `-H`.

Implementada em 2026-12-30 (`implementador`, issue #113), pelo plano
aprovado. `credential.LoginHint` é `Hint` sem a cauda `-H`; a recusa de
requisito incompleto virou `credential.Incomplete`, com o texto da CLI
(`Error()`, igual ao de antes) e o da tool (`Tool()`, com as frases fixas
`ToolSetup` e `ToolEnvNote`); a recusa de cookie virou `invoke.CookieError`,
com o mesmo `Error()`, e o `handler` do MCP troca os dois textos.

Exercitado por testes automatizados (chaveiro mock, `GH_CONFIG_DIR`
temporário, `httptest`), com a fixture `testdata/mcp-credencial.yaml`: 10 a
12 em `cmd/mcpcredencial_test.go` (`TestCredCaracterizacaoCLI`, mensagens
inteiras da CLI escritas e passando na `main` em 3e5468d antes do código, e
de novo depois); 01 a 05 e 07 em `TestCredToolIncompleto` (o texto da tool é
o da CLI sem o `-H`, mais as duas frases uma vez; o teste falha com o
`handler` da `main`); 06 em `TestCredToolSentinelas`; 09 e 14 em
`TestCredToolCookie`; 08 nos três caminhos (`TestCredToolIncompleto`,
`TestCredToolOutrosCaminhos`); unitários em `TestIncompleteTool`,
`TestLoginHint` e `TestCookieRecusado`; 13 pela suíte inteira sem relaxar
teste e `go.mod`/`go.sum` sem diff.

Não exercitado: o reinício real do servidor MCP para a variável valer (só o
texto de F2 é testado; em processo a variável é lida a cada chamada);
clientes MCP reais lendo o resultado; a mensagem de renovação com texto do
provedor (o `why` vem do provedor e pode, em tese, ter `-H`); `make e2e`
contra o Mealie (só no CI).
