---
spec: SPEC-016
criado_em: 2026-12-29
atualizado_em: 2026-12-30
---

# Tarefas — SPEC-016

Passos derivados do `plan.md`, em ordem de execução. Decidido pelo Ian em
2026-12-30: D1 (cai para outro requisito só com recusa definitiva), D2
(requisito só com não enviados vale como `{}`, com `own`), D3 (bearer
padrão sem variável própria), conjunto ilegível recusa o login de junção
(manda `api logout`), e as ressalvas 1 a 10 do `seguranca` (issue #103),
distribuídas nas tarefas abaixo.

## Convenções

- `[ ]` pendente · `[x]` concluída · `[~]` em andamento · `[!]` bloqueada
- Toda tarefa referencia o(s) critério(s) que ajuda a satisfazer
- Cada tarefa de código entra com os testes dela e `make vet test build`
  verde
- Testes: sempre `keyring.MockInit()` (ou `MockInitWithError`), nunca o
  chaveiro real; `GH_CONFIG_DIR` temporário (`isolate(t)` em `cmd`,
  `t.Setenv` nos pacotes); `httptest` e o provedor falso `oauthtest` em
  loopback; sentinelas distintos por esquema
- Testes que já existem não mudam (SPEC-016-37): `Input.Auth`,
  `Options.Auth`, `keystore.Save/Load/Update/Effective` e `saveCredential`
  ficam com o contrato de hoje; o novo entra ao lado

## Tarefas

- [x] **T01** — `internal/credential`: `SchemeEnvName`, `Requirement`,
      `OpRequirements`, `AllRequirements`, `Together`, `Set`; fixtures
      `testdata/auth-and.yaml` e `testdata/swagger2-and.yaml` (plano, parte
      8) · _(SPEC-016-07, 30, 40)_
      Testes: `mealie`/`api-key` → `GH_OPENAPI_TOKEN__MEALIE__API_KEY`;
      ponto, hífen, maiúsculas, `é` (uma runa vira um `_`); bearer padrão →
      `""` (D3); `EnvName(n) != SchemeEnvName(m, s)` para nomes gerados;
      requisitos da operação, global, `security: []`, sem
      `securitySchemes`; nome sem definição e não enviável em `Unsent`;
      `AllRequirements` sem repetir (mesmo conjunto em ordem diferente) e
      não vazio numa spec só com `security` por operação; `Together` com
      A–B, A–C e B–C não. Ressalva 9: só `a-z` vira `A-Z`; `0-9` fica.
- [x] **T02** — `internal/credential/choose.go`: `Choose`, `Missing`, texto
      da recusa, com renovação injetada; D1 e D2 como o Ian decidir ·
      _(SPEC-016-12, 13, 14, 15, 16, 17, 18, 19, 20, 41, 42)_
      Testes (tabela, `Renew` falso com contador): `{A,B}` completo;
      `[{A,B},{C}]` nas duas combinações; só o escolhido em `Send`; `given`
      tira o esquema de `Send`; `{}` antes e depois; `-H` sozinho não é
      parcial; não enviável com aviso; mesmo header nunca completo;
      parcial → `Err` com API, esquema, `--scheme`, variável e `-H`; sem
      credencial → nada, sem erro; outra origem, `http` sem confirmação e
      renovação recusada viram motivo; `Renew` chamado só para o
      candidato completo; mensagem sem sentinela. D1: recusa definitiva
      (`ErrRefused`) cai para o próximo com aviso; erro passageiro aborta;
      recusa sem outro completo, também com `{}`, dá o erro da SPEC-008-27.
      Ressalva 1: `Renew` falso que devolve outra origem → não vai. Ressalva
      2: esquema e header hostis não viram comando.
- [x] **T03** — `internal/keystore`: conjunto no item da API (v1/v2 com uma
      credencial, v3 com duas ou mais; gen v3 também em `#pending`),
      `LoadAll`, `Put(c, keep)`, `UpdateScheme`; `save`, `state`, `clean`,
      `Delete` para o conjunto; `Save`, `Load`, `Update` como atalhos do
      contrato de hoje · _(SPEC-016-01, 02, 03, 05, 34, 35, 36, 40)_
      Testes (`set_test.go`): v1 e v2 gravados no formato bruto de hoje
      lidos como conjunto de um, e nada regravado por `LoadAll`; `Put` de
      outro esquema junto sobre v1 e sobre v2 → v3 com o antigo idêntico
      (valor, origem, `AllowHTTP`, OAuth); mesmo esquema substitui só ele;
      fora de `keep` sai e volta em `dropped`; conjunto que cai para um
      volta a v1/v2 e a gen sai de `#pending`; `set` que falha em cada
      passo (partes, principal, limpeza) → conjunto anterior inteiro ou o
      novo inteiro, nunca mistura; `del` sem efeito, `get` que falha e
      restos como nos testes da SPEC-008-42 a 44; teto de 32.000 bytes
      com o conjunto; origens e `AllowHTTP` diferentes por entrada;
      `UpdateScheme` mexe só na entrada pedida; `Delete` de v3 deixa o mock
      vazio para a API; `Delete` simulado do binário anterior (apaga o
      principal e as gens de `#pending`) não deixa parte v3. Ressalvas: 3
      (`Put` com leitura que falha não grava e diz "nothing was written";
      conjunto ilegível recusado com `api logout`), 5 (margem de 24.000 no
      login v3; renovação com o teto cheio), 6 (gen v3 sempre em
      `#pending`; `Save` simulado do binário anterior sobre v3), 7 (`Load`,
      `Update` e `Effective` com 2+ dão erro).
- [x] **T04** — `internal/keystore/resolve.go`: `Resolve` (fontes por
      esquema, `Ignored`, órfãs, colisão dentro da API e entre APIs só com
      a variável definida), `Effective` derivada dela ·
      _(SPEC-016-07, 08, 09, 10, 11, 35)_
      Testes (`resolve_test.go`): variável do esquema, da API (só no
      primeiro enviável) e chaveiro, cada combinação, com o ignorado;
      vazia = ausente; `MockInitWithError` com variável do esquema;
      variável nunca com `AllowHTTP`; `api-key` e `api_key` na mesma spec;
      APIs `a--b` (esquema `c`) e `a` (esquema `b-_c`) registradas em
      `GH_CONFIG_DIR` temporário; outra API com registro corrompido não
      dá erro; nenhuma leitura de outro registro quando nenhuma variável de
      esquema está definida; `TestEffective` de hoje sem mudança. Ressalva
      4: registro ou spec ilegível de outra API com o prefixo conta como
      colisão (variável não usada, aviso).
- [x] **T05** — `internal/oauth/ensure.go` com `keystore.UpdateScheme` ·
      _(SPEC-016-03, 20)_
      Testes: conjunto colado + navegador vencido → renova só o do
      navegador e a colada fica igual; recusa grava `Refused` só nele;
      recusa 4xx e sem refresh carregam `ErrRefused`, rede não; ressalva
      10: `--scheme` só com 2+ gravadas, erro do provedor limpo e curto;
      testes de hoje sem mudança.
- [x] **T06** — `internal/invoke`: `Input.Set` (com `Auth` como atalho),
      `attach` com `Choose`, `callState.sent`, `own` com qualquer
      fonte da API (ressalva 8: também órfã e variável em colisão), `AuthError` em `Prepare` com avisos, `AuthHeaders` por
      header, `send`/`sameOrigin` com vários headers · _(SPEC-016-12, 14,
      15, 18, 19, 21, 22, 28)_
      Testes (`and_test.go`, `httptest`): dois headers na mesma
      requisição; só os do escolhido; `-H` e `-p` em header vencem e o
      sentinela não aparece; recusa sem requisição; sem credencial e host
      conhecido do `gh` → regra de hoje; com credencial e `{}` escolhido →
      sem token do `gh`; redirect de mesma origem leva os dois, de outra
      não é seguido; `AuthHeaders` com fonte de cada; paginação mascara os
      dois; testes de `auth_test.go` de hoje sem mudança.
- [x] **T07** — `cmd`: `credentials(reg, doc, dry)` no lugar de
      `effective`, em `call.go` e `generated.go`; `execute` mostra os
      avisos de `AuthError` · _(SPEC-016-08, 12, 19, 28)_
      Testes: `call` e comando gerado com o `Set`; `--dry-run` sem `Renew`
      (contador do provedor 0).
- [x] **T08** — Login colado e `--web`: `keep = Together`; sem AND,
      `saveCredential` de hoje; com AND, o seam novo `putCredential`
      (`keystore.Put`); `dropped` de um `LoadAll` antes; saída do que saiu (decisão 5) e
      do que falta, `warnEnv` com a variável do esquema, ajuda de `api
      login` com as variáveis · _(SPEC-016-01, 02, 03, 04, 05, 07, 36,
      40)_
      Testes (`cmd/and_test.go`): `api-key` e depois `bearer` → as duas;
      de novo `api-key` → `bearer` igual; `auth.yaml` (sem AND) troca e
      diz qual saiu; três esquemas A–B, A–C → login em C apaga B; colado
      em `api-key` + `--web` em `entra` (`/web`) convivem; login só de
      `api-key` → código zero e saída com `bearer`, o comando e a
      variável; base `http` confirmada por login; v1 antigo + `bearer` →
      antigo mantido; `TestLogin*` de hoje sem mudança.
- [x] **T09** — Envio pela CLI de ponta a ponta: comando gerado e `call`
      sobre `auth-and.yaml`, com login, variáveis e `-H` ·
      _(SPEC-016-08, 10, 12, 13, 15, 16, 17, 18, 19, 20, 28, 41, 42)_
      Testes: cada caso das linhas 12 a 20, 41 e 42 da tabela de
      cobertura com o `httptest` contando requisições; aviso de colisão no
      stderr; `--dry-run` com `*** (login)`, `*** (env)` e `*** (-H)`,
      recusa com o mesmo código da chamada real e aviso de token vencido
      sem falar com o provedor.
- [x] **T10** — Ajuda do comando gerado, `api status` por esquema e
      requisitos, `api show` com requisitos · _(SPEC-016-07, 09, 10, 27,
      29, 30, 31)_
      Testes: `--help` de `/e`, `/ou`, `/misto`; `/so` com a linha de hoje;
      `/publico` sem linha; `status` com colada, navegador (campos da
      SPEC-008-34), variável do esquema e da API com o ignorado, colisão,
      origem diferente, órfã, lista de requisitos (fixture no formato do
      Mealie não vazia); `show` igual com `MockInitWithError` e variáveis
      definidas; `TestLogoutEStatus` de hoje sem mudança.
- [x] **T11** — MCP: `mcpserver.Options.Set` (com `Auth` como atalho),
      `AuthError` como resultado de erro, `Renew` sob o mesmo `sync.Mutex`
      em `cmd/mcp.go` · _(SPEC-016-24, 25, 26, 42)_
      Testes (transporte em memória): tool de `/e` com os dois headers,
      iguais aos do comando gerado; só `api-key` → erro com `bearer` e o
      comando, servidor no ar, `keystore.Put` de `bearer`, chamada
      seguinte autentica; aviso de `naQuery` no resultado; schema de toda
      tool sem entrada de credencial nem header de esquema; `-race`.
- [x] **T12** — Swagger 2.0: `swagger2-and.yaml` pelo mesmo caminho ·
      _(SPEC-016-23)_
      Testes: 12, 13, 16, 18 e `--dry-run` sobre a fixture.
- [x] **T13** — `api logout`, `api remove`, `api refresh` e `api add
      --force` com o conjunto; `staleCredential` com `LoadAll` e a lista
      de esquemas · _(SPEC-016-32, 33, 34, 35)_
      Testes: logout com duas → mock vazio para a API, saída com os dois
      esquemas e cada variável definida; logout sem nada → texto de hoje;
      remove e mudança de origem → confirmação lista os esquemas antes de
      gravar; confirmada → mock vazio; recusada → nada muda; v1 e v2
      antigos autenticam sem novo login e o mock fica idêntico depois de
      `status`, chamada e tool.
- [x] **T14** — Sigilo: sentinelas em dois esquemas (colado, navegador e
      variável) · _(SPEC-016-06, 38)_
      Testes: varrer stdout, stderr e erros de login, logout, `status`,
      `show`, ajuda, `--dry-run`, recusa de 18, aviso de colisão,
      resultado e erro de tool e stderr do servidor MCP; varrer todo
      arquivo em `GH_CONFIG_DIR`.
- [x] **T15** — Emendas nas specs e guias. Não reescrever o texto aprovado:
      acrescentar, no fim de cada item citado, a nota
      `_Emenda (issue #103, 2026-12-30): <o que muda>. (Autorizado pelo Ian
      em 2026-12-30, issue #103.)_` · _(SPEC-016-07, 27, 31, 37)_
      - **SPEC-003**: parágrafo "Relação com o `-H` e com o token do `gh`"
        (vale uma credencial por esquema; vão todas as do requisito
        escolhido, SPEC-016); "Variável de ambiente" (variável por
        esquema, ordem de SPEC-016-09); critérios 06 (substitui só o mesmo
        esquema; outro esquema fica quando vai junto, decisão 5 da
        SPEC-016), 08 a 11 (variável por esquema, ordem, colisão), 14 (um
        esquema por login, repetível com `--scheme`), 16 (envio pelo
        requisito escolhido, não por esquema citado), 22 (apaga todas, a
        confirmação lista os esquemas), 24 (`-H` por esquema), 25 (com
        credencial de qualquer esquema), 27 e 28 (estado por esquema e
        requisitos), 29 a 31 (logout e remoção de todas), 34 (fonte por
        header), 36 (todos os esquemas enviáveis); "Fora de escopo" (sai
        "mais de uma credencial por API e requisitos que exigem dois
        esquemas juntos").
      - **SPEC-008**: critérios 22 (substitui só o mesmo esquema), 23 e 27
        (renovação que falha no requisito escolhido derruba a chamada
        inteira, com D1), 30 (variável por esquema), 34 (estado por
        esquema), 35 (logout apaga todas); "Fora de escopo" ("mais de um
        login por API" passa a valer por esquema).
      - **SPEC-004**: parágrafo "Credencial" (requisito incompleto vira
        erro da tool, não 401) e critérios 22, 24 e 25 (a mesma escolha da
        CLI; erro de requisito incompleto; sigilo de todos os esquemas).
      - **SPEC-001**: critério 19 (`api show` mostra os requisitos da
        spec).
      - **SPEC-002**: critério 22 (a SPEC-002 não tem critério da linha de
        autenticação; ela nasceu na SPEC-003-36: a nota cita as duas e diz
        que a linha nomeia todos os esquemas de cada requisito).
      - Atualizar `atualizado_em` de cada spec emendada.
      - Guias (inglês e `.pt-BR.md`): `docs/login-token`,
        `docs/login-navegador`, `docs/referencia`, `docs/servidor-mcp`,
        `docs/limitacoes` (variáveis por esquema, `--scheme` repetido,
        requisito incompleto, `api show`/`api status`). O `README` só lista
        os guias e não descreve login nem credenciais: fica como está.
- [~] **T16** — Fechamento: `make vet test build`; `go test -race` nos
      pacotes tocados; `git diff main -- go.mod go.sum` vazio; `GOOS=windows`
      e `GOOS=darwin go build ./...`; job `e2e` do CI verde (Mealie) ·
      _(SPEC-016-37, 39)_
- [ ] **T17** — Revisão do `seguranca` (credencial, chaveiro, migração,
      sigilo) e do `especialista-openapi` (requisitos, Swagger 2.0) sobre
      o PR · _(SPEC-016-06, 22, 34, 38)_

### Retrabalho 1 (revisões do `revisor` e do `seguranca` no PR #112)

- [x] Dica do parâmetro no header de credencial (`cmd/generated.go`) com
      o esquema daquele header (`--scheme` e a variável própria)
- [x] `testdata/auth-and.yaml` com `/param` (header `X-API-Key`): `-p` no
      header de `api-key` completa o requisito (15); tool MCP sem o
      parâmetro (26)
- [x] Testes pela CLI: `--help` de `/e` (27), `api refresh` com troca de
      origem (33), login em C com A–B/A–C (40)
- [x] `afterLogin` não sugere completar requisito com dois esquemas no
      mesmo header; diz que não pode ser enviado
- [x] Guias `limitacoes` e `referencia` (en e pt-BR); `README` fora do
      plano e da T15
- [x] `TestConjuntoMigracao` também com V 1 e V 2 gravados em bytes, como
      o binário anterior; seção "Compatibilidade" da spec lista as
      mensagens que mudam para quem tem uma credencial só
- [x] Testes do `seguranca`: AND com `--server`, `--server-var` e
      `--server-item`; paginação com dois segredos; `Renew` que devolve
      credencial sem `AllowHTTP` em http fora de loopback; pasta do registro
      ilegível; corte de 200 no `Ensure`; principal V 3 com soma ruim
      substituído pelo login sem sobrar parte
- [x] Ressalva 1 do `seguranca`: credencial ilegível na troca de origem
      conta como presa à antiga e é apagada com a mesma confirmação
- [x] Dependiam do Ian: resolvidos no retrabalho 2

### Retrabalho 2 (decisões do Ian em 2026-12-30, PR #112)

- [x] Registrados no `plan.md` ("Pontos para o Ian"): login sem esquema
      que vá junto sobre item ilegível substitui e avisa; margem de 24.000
      no login que junta credenciais e 32.000 na renovação
- [x] Aviso de esquema não enviado no resultado da tool MCP sem `-p` nem
      `-H` (`credential.UnsentCLI`, `mcpserver.withWarnings`); CLI igual;
      teste em `TestAndMCP`
- [x] 408 e 429 do provedor na renovação são passageiros; outro 4xx e sem
      refresh token, recusa definitiva; testes em `TestEnsureConjunto`
      (408, 429, 403)
- [x] Spec (SPEC-016-20, 42 e decisão 4; emenda da SPEC-008-27) e guias
      `login-token`, `login-navegador`, `servidor-mcp` (en e pt-BR)

## Verificação final

Executada após a última tarefa, antes de declarar a spec implementada:

- [~] Todo critério de aceitação da spec foi exercitado (42 critérios),
      salvo o e2e do Mealie da SPEC-016-37 (job do CI)
- [x] `status` e `verificacao` da spec atualizados para o valor real
- [x] `implementado_por` lista os arquivos que de fato a realizam
- [x] Seção "Notas de estado" da spec preenchida com o que foi e o que
      não foi exercitado (inclusive o binário anterior com v3 e o chaveiro
      real de macOS e Windows)
- [x] Índice de `docs/specs/README.md` atualizado
