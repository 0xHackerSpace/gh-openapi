---
spec: SPEC-011
criado_em: 2026-12-29
atualizado_em: 2026-12-29
---

# Tarefas — SPEC-011

Derivadas do `plan.md`, em ordem. O Ian aprovou o plano e decidiu as quatro
questões do fim dele em 2026-12-29. Um PR só, que fecha a issue #93. Cada tarefa
termina com `make vet test build` verde.

## Convenções

- `[ ]` pendente · `[x]` concluída · `[~]` em andamento · `[!]` bloqueada
- Toda tarefa referencia o(s) critério(s) que ajuda a satisfazer
- Tarefa bloqueada declara o que a desbloqueia

## Tarefas

- [x] **T01** — `internal/spec/server.go`: `ServerChoice`, `ServerURL` com
  valores, as conferências de variável e `enum` e `PickServer`, a função única
  de escolha usada por T03 e T04. Testes em `server_test.go`:
  todas as ocorrências; variável sem `default` com valor; variável não
  declarada; `enum` exato; `enum` vazio; valor com `{outra}` sem segunda
  passada; valor com `@`, `?`, `#`, controle e outro esquema recusado sem
  aparecer na mensagem; `/x` e `//host` como hoje.
  · _(SPEC-011-01, SPEC-011-05, SPEC-011-07, SPEC-011-08, SPEC-011-10, SPEC-011-11)_
- [x] **T02** — `internal/spec/swagger2.go`: lista numerada na marca e
  `RootServers`, sem mudar `doc.Servers`. Testes: `[http, https]` (padrão é o
  item 2), `HTTPS` em maiúsculas, `ws` numerado e recusado, sem `host`, sem
  `schemes`; os testes atuais passam sem edição.
  · _(SPEC-011-28, SPEC-011-14)_
- [x] **T03** — `internal/registry/registry.go`: escolha na seleção da base,
  campos `server_item`, `server_chosen` e `server_vars`, `Prepare` com a
  escolha. Testes: item N sem passar a outro; variável sem `default` registra;
  seleção automática com valores (inclusive `[B, A{x}]`, e `[A{enum}, B]`
  com valor fora do `enum`, que recusa sem passar ao B: decisão 4); item fora
  de 1..N; sem escolha, mesma base e JSON sem os campos novos além de
  `server_item`; JSON antigo abre igual. Depende de T01 e T02.
  · _(SPEC-011-02, SPEC-011-04, SPEC-011-05, SPEC-011-09, SPEC-011-13, SPEC-011-14, SPEC-011-28)_
- [x] **T04** — `internal/invoke/server.go`: `Address` com `Choice` e a recusa
  por origem. Testes em `server_test.go`, um por regra da seção 3 do plano, e
  os de credencial: valor que muda host, porta ou esquema, e valor com `@`,
  `/`, `?`, `#` e `{outra}` no host, nunca devolvem endereço em outra origem;
  uso direto sem base recusa; `--server` com flag de escolha recusa; valor do
  registro em `servers` de operação (aceito, fora do `enum`, outro nome).
  Depende de T01 e T02.
  · _(SPEC-011-02, SPEC-011-03, SPEC-011-04, SPEC-011-06, SPEC-011-08, SPEC-011-09, SPEC-011-18, SPEC-011-20, SPEC-011-21)_
- [x] **T05** — `cmd/server_flags.go`, `cmd/api.go` (`api add`, `printEntry`,
  uso) e as duas flags em `catalog.fixedFlags`. Testes em
  `cmd/server_vars_test.go` e `catalog_test.go`: recusas de sintaxe; `--server`
  junto; saída de `api add` e `api show`; chamada sem flags usa a base;
  `--force` descarta a escolha e confirma a troca de origem; recusa não grava
  nem apaga credencial; parâmetro e campo `server-var`/`server-item` seguem
  por `-p`/`-f`. Depende de T03.
  · _(SPEC-011-01, SPEC-011-06, SPEC-011-09, SPEC-011-12, SPEC-011-13, SPEC-011-17, SPEC-011-26)_
- [x] **T06** — `api refresh` reaplica a escolha e, na falha, indica
  `api add --force`. Testes: mantém item e valores; registro sem flags é
  selecionado de novo; registro só com `--server-var` e dois itens, em que o
  item 1 passa a recusar o valor pelo `enum` e o 2 o aceita, falha sem pular
  para o 2 (decisão 4); item some, variável some e `enum` muda (arquivo
  idêntico, byte a byte); troca de origem pede confirmação e apaga a
  credencial. Depende de T05.
  · _(SPEC-011-15, SPEC-011-16)_
- [x] **T07** — Flags em `cmd/call.go` e `cmd/generated.go`, com a ajuda das
  flags fixas. Testes em `cmd/server_vars_test.go`, com os servidores locais
  de `servers_test.go` e variável de porta: mesma origem chama com credencial;
  outra origem dá **zero requisição nos dois servidores**, com login, com
  `GH_OPENAPI_TOKEN_*`, sem credencial, com `--dry-run`, com `--paginate`,
  upload e DELETE (sem renovar OAuth2, sem abrir arquivo, sem perguntar);
  uso direto por arquivo e por URL sem header de credencial; registro e
  chaveiro intactos; `call` e comando gerado dão a mesma URL ou recusa; a
  mensagem de outra origem traz endereço, origem da base, `--server` e outro
  registro. Depende de T04 e T05.
  · _(SPEC-011-01, SPEC-011-02, SPEC-011-03, SPEC-011-06, SPEC-011-11, SPEC-011-12, SPEC-011-19, SPEC-011-20, SPEC-011-21, SPEC-011-22)_
- [x] **T08** — MCP: escolha gravada em `mcpserver.Options` e `cmd/mcp.go`.
  Testes: nenhuma entrada nova; parâmetro da API com nome parecido segue; a
  tool chama a mesma URL do comando gerado sem flags, com item e valores
  gravados e `servers` de operação. Depende de T04 e T05.
  · _(SPEC-011-18, SPEC-011-23)_
- [x] **T09** — `cmd/show.go`: bloco `Servers:` em `show` e na ajuda, e texto
  de ajuda em `cmd/cmd.go`. Testes: numeração, `default`, `enum` completo,
  primeira linha da descrição sem controle, marca do item e dos valores em
  vigor (com item gravado, sem item e sem item igual à base); item inutilizável
  sai com saída 0; um item sem variável mantém a saída atual; Swagger 2.0.
  Depende de T04 e T05.
  · _(SPEC-011-11, SPEC-011-24, SPEC-011-25, SPEC-011-28)_
- [x] **T10** — Documentação em `.md` e `.pt-BR.md`: `comandos-gerados`,
  `registrar-api`, `referencia`, `swagger2`, `servidor-mcp` (registrar com
  outro nome e a escolha) e `limitacoes` (tirar "não há como escolher item nem
  valor"). Verifica: `grep` da frase antiga e conferência dos exemplos com
  `--dry-run`. · _(SPEC-011-27)_
- [x] **T11** — Emendas na SPEC-001 (critérios 28, 43, 47, 48, 52, 54 e "Fora
  de escopo"), com nota datada citando a SPEC-011: escolha de item e valores
  no registro; flag vence a seleção automática, dentro da mesma origem numa
  chamada; variável sem `default` utilizável com valor; `show` e ajuda listam
  itens e variáveis da raiz; recusas na mesma ordem.
  · _(SPEC-011-04, SPEC-011-05, SPEC-011-12, SPEC-011-20, SPEC-011-24)_
- [x] **T12** — Emenda na SPEC-002-24: `--server-var` e `--server-item` são
  flags fixas. · _(SPEC-011-26)_
- [x] **T13** — Emenda na SPEC-007-44: variável sem `default` é utilizável
  quando recebe valor. · _(SPEC-011-05)_

## Verificação final

Executada após a última tarefa, antes de declarar a spec implementada:

- [x] Todo critério de aceitação da spec foi exercitado (27 à mão)
- [x] Testes atuais de `servers` e de Swagger 2.0 passam sem edição
- [ ] `seguranca`, `especialista-openapi`, `revisor` e `verificador`
      aprovaram; CI verde
- [x] `status` e `verificacao` da spec atualizados para o valor real
- [x] `implementado_por` lista os arquivos que de fato a realizam
- [x] Seção "Notas de estado" da spec preenchida com o que foi e o que
      não foi exercitado
- [x] Índice de `docs/specs/README.md` atualizado (a SPEC-011 ainda não está
      nele)
