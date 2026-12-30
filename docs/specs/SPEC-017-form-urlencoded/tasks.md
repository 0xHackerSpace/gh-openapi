---
spec: SPEC-017
criado_em: 2026-12-30
atualizado_em: 2026-12-30
---

# Tarefas — SPEC-017

Passos executáveis derivados do `plan.md`, em ordem de execução. Cada
tarefa é pequena o bastante para ser concluída e verificada isoladamente.

Pré-requisito de todas, menos a T01: a branch sai da `main` depois do merge
da SPEC-018 (#94) e da SPEC-019 (#97). A T05 espera também as respostas do
Ian para D1 a D4 do plano. Nenhum teste toca o chaveiro do sistema
(`keyring.MockInit()`), e toda senha e credencial de teste é sentinela.

## Convenções

- `[ ]` pendente · `[x]` concluída · `[~]` em andamento · `[!]` bloqueada
- Toda tarefa referencia o(s) critério(s) que ajuda a satisfazer
- Tarefa bloqueada declara o que a desbloqueia

## Tarefas

- [ ] **T01** — **Sonda no Mealie de teste (`testador-real`), antes do
  código.** No Mealie `v3.32.0` de teste, sem container nem volume novo, sem
  imprimir nem gravar senha ou token fora de arquivo 0600 na pasta de
  rascunho (apagado no fim):
  - o schema de `POST /api/auth/token` (campos, obrigatórios, `format`,
    `$ref`) e o media type exato;
  - a lista de operações urlencoded, JSON e multipart do catálogo de hoje
    (só método e caminho), que vira a referência do critério 04;
  - status e forma da resposta com senha certa (campo do token, sem o
    valor) e com senha errada;
  - uma listagem que responde 200 com o token de sessão em `Authorization:
    Bearer`.

  _Não feita pelo `implementador` (sem acesso a Mealie fora do CI)._

  Comentário `**[testador-real]**` na issue #80 com o que foi medido e o que
  não foi.
  · _(SPEC-017-04, SPEC-017-49, SPEC-017-50)_
- [x] **T02** — **Fixtures.** Criar `testdata/form-30.yaml`,
  `testdata/form-31.yaml` e `testdata/swagger2-form.yaml` com o conteúdo de
  "Fixtures" no plano (inclui a operação JSON gêmea de `/validar` para o
  critério 10). Atualizar o comentário de `/token` em `testdata/upload.yaml`.
  As fixtures carregam pelo registro (`api add`), com os avisos esperados do
  `encoding` inválido (`matrix`, estilo inexistente, `deepObject` com
  `explode: false`). Se o registro recusar, seguir o risco "Fixture com
  `encoding` inválido" do plano.
  _Feito: `form-31.yaml` e `swagger2-form.yaml`; a versão 3.0.3 é gerada
  no teste trocando a linha `openapi` (o plano permite), sem
  `form-30.yaml`. A fixture registra sem erro com os estilos inválidos._
  · _(SPEC-017-23, SPEC-017-34, SPEC-017-35, SPEC-017-61)_
- [x] **T03** — **`internal/spec`.** `BodyFormat.Form`, `FormObject`,
  `Secret` e `SecretName` (`internal/spec/form.go`). Testes de unidade em
  3.0, 3.1 e 2.0 convertido:
  - `Form` com e sem `; charset=utf-8`; junto de JSON, multipart, `xml` e
    `octet-stream`; `File` igual ao de hoje;
  - `FormObject`: ausente, `object`, só `properties`, `$ref`, `allOf` de
    objetos são objeto; `string` e `array` não, com o tipo;
  - 2.0: `formData` sem arquivo com `consumes` ausente e só urlencoded dá
    `Form`; com arquivo, multipart como hoje;
  - `Secret`: `format: password` (também em `anyOf` com `null`),
    `password`, `client_secret`, `Password`, `CLIENT_SECRET` sim; `passwd`,
    `secret` não.

  · _(SPEC-017-01, SPEC-017-02, SPEC-017-34, SPEC-017-38, SPEC-017-40,
  SPEC-017-41, SPEC-017-62)_
- [x] **T04** — **Catálogo.** `BodyForm`, precedência em `body()` (a do
  plano, com D1), `fields()` no `BodyForm`, `Field.Secret`. Testes: flags,
  tipos, `enum`, motivos de "sem flag" e colisões iguais às do JSON para o
  mesmo schema; `/texto` é `BodyUnsupported` com o motivo; campo de senha
  com flag e `Secret`.
  · _(SPEC-017-02, SPEC-017-05, SPEC-017-62)_
- [x] **T05** — **`invoke`: plano, normalização e validação.** Precedência
  em `Prepare`, `UnsupportedBodyError.Reason`, `planForm` (passos 1 a 4 do
  plano, seção 4), estado `form`/`secrets` e `scrub`. Testes contra
  `httptest` com contador:
  - `--input`/`Body` que não é objeto JSON (inclusive `a=1&b=2`) recusado
    com a mensagem;
  - cada caso de `/validar` com a mesma lista de problemas da operação JSON
    gêmea; `qtd=007` em string enviado igual; `007` em `integer` recusado
    como no JSON;
  - `[]` e `{}` contam como não informados (obrigatório recusado como
    ausente); `null` aceito omitido, `null` recusado pela validação;
  - 2.0: tipo, `enum`, limites recusados; `default` não preenchido;
    `allowEmptyValue` com `""` aceito e sem ele recusado com o campo;
  - `/misto-json` envia JSON; `/xml` envia urlencoded; `/texto` recusado;
  - sentinela de senha (com `"`, `\`, espaço e `ç`) e senha numérica em
    erro de `maxLength`, `format` e `enum` do campo e em `ve.Warnings`:
    nenhum texto contém o valor, cru ou escapado em JSON; o motivo do campo
    de senha é o texto fixo do plano;
  - `-H Content-Type` recusado; nome repetido no topo vale o último;
  - toda recusa com contador 0.

  Desbloqueia: respostas do Ian para D1 a D4.
  · _(SPEC-017-01, SPEC-017-02, SPEC-017-07, SPEC-017-10, SPEC-017-11,
  SPEC-017-13, SPEC-017-26, SPEC-017-27, SPEC-017-36, SPEC-017-38,
  SPEC-017-41, SPEC-017-46, SPEC-017-61)_
- [x] **T06** — **`invoke`: serialização** (plano, seções 5 e 6), reusando o
  núcleo de estilos da SPEC-018 e o escape de `allowReserved` da SPEC-019,
  com o espaço `+` e o separador ativo como parâmetro. Porta: os testes da
  018 e da 019 passam sem mudança; se a query mudar, parar e avisar a sessão
  principal. Testes em tabela, cada célula em `form-30.yaml` e
  `form-31.yaml`, conferindo o corpo recebido pelo `httptest`:
  - critérios 14, 15, 16, 17, 18, 19 (objeto conforme D2), 20, 57 e 58;
  - recusas de 20, 21, 28, 58, 59 com campo e estilo; `null` aninhado
    conforme D3;
  - `encoding` órfão (22); `contentType` JSON e `text/plain` (29);
  - ordem: vários campos, propriedades fora de ordem alfabética, 20
    execuções iguais (24); colisão de 25;
  - `""` dá `n=` (26); inteiro acima de 2^53 em campo, item e propriedade
    (12);
  - escape: 30, 31, 32, 33, 55, 56, 60, com os corpos exatos da spec;
  - 2.0: `csv`, ausente, `ssv`, `tsv`, `pipes`, `multi` (35);
  - `Shown` com `password=***` e o resto igual ao corpo enviado.

  Pedir a revisão do `especialista-openapi` sobre a tabela.
  · _(SPEC-017-12, SPEC-017-14, SPEC-017-15, SPEC-017-16, SPEC-017-17,
  SPEC-017-18, SPEC-017-19, SPEC-017-20, SPEC-017-21, SPEC-017-22,
  SPEC-017-23, SPEC-017-24, SPEC-017-25, SPEC-017-26, SPEC-017-27,
  SPEC-017-28, SPEC-017-29, SPEC-017-30, SPEC-017-31, SPEC-017-32,
  SPEC-017-33, SPEC-017-35, SPEC-017-55, SPEC-017-56, SPEC-017-57,
  SPEC-017-58, SPEC-017-59, SPEC-017-60)_
- [x] **T07** — **`invoke`: envio.** `Content-Type` por `cleanType(Form)`;
  `send` sem mudança. Testes: `; charset=utf-8` no header recebido; 2.0 sem
  `consumes` com `application/x-www-form-urlencoded`; `-H Content-Type`
  recusado sem envio nas formas da CLI; credencial só na
  origem presa, `--server` de outra origem sem credencial, redirect pela
  regra do JSON, prazo de 30 s e teto de resposta, todos com corpo
  urlencoded.
  · _(SPEC-017-42, SPEC-017-43)_
- [x] **T08** — **CLI.** Ajuda do `BodyForm` com marca de senha e linha de
  JSON + urlencoded; `show` (`bodyFormatLine`); `--dry-run` com
  `invoke.Shown`; erro de `FieldValue` de senha sem o valor; uso do `call` e
  texto do 2.0 em `cmd/cmd.go`. Testes em `cmd/form_test.go`:
  - ajuda e `show` com o formato e sem "unsupported format"; `/misto-json`
    com os dois formatos e o enviado;
  - flags, `-f` com lista, objeto e texto, `--input` objeto, `--input`
    `a=1&b=2` recusado, `--input` + `-f` recusado, no gerado e no `call`;
  - `--dry-run`: método, URL, headers mascarados, corpo exato com
    `password=***`, contador 0;
  - os casos de recusa de 10, 20, 21, 25, 28, 59 e 61 falham igual com e sem
    `--dry-run`;
  - senha por flag e por `-f` chega ao `httptest` e não aparece em stdout,
    stderr nem erro.

  · _(SPEC-017-03, SPEC-017-05, SPEC-017-06, SPEC-017-07, SPEC-017-38,
  SPEC-017-44, SPEC-017-45, SPEC-017-46)_
- [x] **T09** — **Tool MCP.** `formBody` campo a campo sem senha; descrição;
  recusa de senha obrigatória (com o comando gerado) e de chave de senha
  (por campo e por `SecretName`). Testes em
  `internal/mcpserver/form_test.go`:
  - schema de `/token` sem `password`, `client_secret` e `Password`, com
    `username` e `required` certos; `body` obrigatório quando o corpo é;
  - descrição com o formato, sem "unsupported format", e com a frase da
    senha;
  - chamada com `password` e com `PASSWORD` recusada sem eco, contador 0;
    `/token` sem senha enviado;
  - `/login` aparece em `tools/list` e toda chamada é recusada com o comando
    gerado, contador 0.

  · _(SPEC-017-03, SPEC-017-08, SPEC-017-47, SPEC-017-48)_
- [x] **T10** — **Equivalência e sigilo nas três interfaces.** Em
  `cmd/form_test.go`, o mesmo conjunto de valores pelo gerado, pelo `call` e
  pela tool (`ServeMCP` em memória): método, URL, headers e corpo iguais byte
  a byte, sem campo de senha na tool; mesma ordem; `/token`, `/semschema`,
  `/cores` e o 2.0 enviados; recusas de validação e de estilo iguais nas
  três, contador 0. Varredura do sentinela de senha (com `"`, `\`, espaço e
  `ç`, cru e escapado em JSON) em stdout, stderr, erros, avisos e resultado
  da tool, em sucesso e em cada tipo de recusa; com D4 = A, também a
  propriedade `password` de objeto explodido.
  · _(SPEC-017-01, SPEC-017-09, SPEC-017-10, SPEC-017-13, SPEC-017-21,
  SPEC-017-24, SPEC-017-34, SPEC-017-46)_
- [x] **T11** — **Compatibilidade.** Ajustar só os testes que afirmam a
  recusa de urlencoded (lista em "Conferido" no plano, mais o que a suíte
  acusar), mantendo a recusa
  testada com outro formato (`application/xml`). Rodar a suíte inteira com
  `-race` em `invoke`, `mcpserver` e `cmd`. Conferir:
  - multipart com arquivo e `type: file` do 2.0 seguem multipart, também
    com `consumes` multipart + urlencoded (37, 39);
  - multipart + urlencoded sem arquivo seguem multipart só com texto, nas
    três interfaces, em 3.x e 2.0 (40);
  - `git diff main` sem mudança em `cmd/auth.go`, `internal/keystore`,
    `internal/oauth`, e testes de login verdes (53);
  - `git diff main -- go.mod go.sum` vazio (54).

  Listar no PR os testes alterados e o motivo.
  · _(SPEC-017-37, SPEC-017-39, SPEC-017-40, SPEC-017-52, SPEC-017-53,
  SPEC-017-54)_
- [~] **T12** — **Ponta a ponta no CI.** `scripts/mealie-ci.sh` exporta
  `MEALIE_USER` e `MEALIE_PASSWORD` com `::add-mask::`; `redact` cobre
  `MEALIE_PASSWORD` e os tokens obtidos; `e2e/form_test.go` com
  `TestFormNoMealie` (plano, seção 9), com a referência de operações da T01.
  _Escrito e compilado (`go vet -tags e2e ./e2e`), não executado: roda no CI.
  Sem a T01, o critério 04 é conferido pela estrutura (ver `plan.md`,
  "Implementação")._
  · _(SPEC-017-04, SPEC-017-49, SPEC-017-50, SPEC-017-51)_
- [x] **T13** — **Docs.** `docs/limitacoes.md`, `docs/swagger2.md`,
  `docs/upload.md`, `docs/comandos-gerados.md`, `docs/servidor-mcp.md` e os
  pares `.pt-BR.md`: urlencoded enviado, como informar, tabela curta de
  estilos, campo de senha (mascarado no `--dry-run`, fora da tool, operação
  com senha obrigatória só pela CLI), `--input -` com o JSON pela entrada
  padrão para não deixar a senha na linha de comando, `api login` sem
  mudança.
  · _(SPEC-017-03, SPEC-017-46, SPEC-017-47, SPEC-017-48, SPEC-017-53)_
- [x] **T14** — **Emendas**, no formato `_Emenda (issue #80, <data>):
  <texto>. (Autorizado pelo Ian em <data>, issue #80.)_`, logo abaixo de
  cada item:
  - `SPEC-002-comandos-gerados/spec.md`, **SPEC-002-32**: "o corpo
    `application/x-www-form-urlencoded` com schema objeto ou sem schema é
    enviado (SPEC-017); a recusa segue para os demais formatos e para
    urlencoded com schema que não é objeto". **SPEC-002-47**: "vale também
    para os campos do corpo urlencoded (SPEC-017-05)". **SPEC-002-29** e
    **30**: "valem também para o corpo urlencoded, validado como objeto
    antes de virar texto (SPEC-017-10)". Parágrafos "Flags" e "Corpo que não
    é JSON" com a mesma nota.
  - `SPEC-003-login-chaveiro/spec.md`, "Fora de escopo": "o corpo
    urlencoded é enviado pela SPEC-017; o login por usuário e senha segue
    fora (SPEC-017-53)".
  - `SPEC-004-servidor-mcp/spec.md`, **SPEC-004-13**: "o corpo urlencoded é
    recebido como objeto estruturado, sem os campos de senha
    (SPEC-017-08, 62)". **SPEC-004-14**: "nem campo de senha do corpo
    urlencoded (SPEC-017-47)". **SPEC-004-16**: "a tool de operação
    urlencoded deixa de ser recusada por formato; a descrição diz o formato
    e que a senha só vai pela CLI; com senha obrigatória, a chamada é
    recusada (SPEC-017-48)".
  - `SPEC-006-upload-arquivos/spec.md`, **SPEC-006-04** e **SPEC-006-39**,
    decisão 6 e "Fora de escopo": "urlencoded passa a ser enviado pela
    SPEC-017; na tool, o motivo da decisão 6 segue valendo para campo de
    senha (decisões 1 e 7 da SPEC-017)".
  - `SPEC-007-swagger-2/spec.md`, **SPEC-007-19**, **SPEC-007-27**, decisão
    3 e "Fora de escopo": "`formData` sem arquivo vai como urlencoded
    (SPEC-017-34 a 36, 61)". SPEC-007-24 não muda.
  - `SPEC-019-allowreserved/spec.md`, "Fora de escopo": "a regra de
    `allowReserved` vale também para o `encoding` do corpo urlencoded, com
    o espaço `+` (SPEC-017-33, 55, 56, 60)". Se a SPEC-019 já trouxer a
    emenda no merge, só conferir.

  · _(SPEC-017-34, SPEC-017-52, SPEC-017-53)_
- [x] **T15** — **Revisão do `seguranca`** (obrigatória): nenhum caminho
  leva o valor de senha a erro, aviso, `--dry-run` ou resultado de tool
  (`FieldValue`, `problems`, explicação da SPEC-015, `--dry-run`); motivo
  fixo do campo de senha e `scrub` em todo erro do caminho urlencoded;
  propriedade de senha de objeto explodido conforme D4; schema da tool sem o campo e
  recusa da chave sem eco; tool com senha obrigatória sempre recusada;
  credencial e redirect pelas regras do JSON; `mealie-ci.sh` e `redact` sem
  vazamento; nenhuma dependência nova. Retrabalho volta ao `implementador` no
  máximo 2 vezes.
  · _(SPEC-017-43, SPEC-017-46, SPEC-017-47, SPEC-017-48, SPEC-017-51,
  SPEC-017-54)_
  _Revisado pelo `seguranca` no PR #116 (com ressalvas); as ressalvas
  entraram no Retrabalho 1._
- [ ] **T16** — **Fechamento.** `make vet test build` e `make e2e` no CI; o
  `verificador` lê o log do job do e2e atrás da senha e dos tokens.
  Atualizar `status`, `verificacao` e `implementado_por` da spec; Notas de
  estado com o que foi e o que não foi exercitado (NetBox e Stripe só em
  fixture, MCP real só se o `testador-real` rodar); índice de
  `docs/specs/README.md`.
  · _(SPEC-017-01, SPEC-017-02, SPEC-017-03, SPEC-017-04, SPEC-017-05,
  SPEC-017-06, SPEC-017-07, SPEC-017-08, SPEC-017-09, SPEC-017-10,
  SPEC-017-11, SPEC-017-12, SPEC-017-13, SPEC-017-14, SPEC-017-15,
  SPEC-017-16, SPEC-017-17, SPEC-017-18, SPEC-017-19, SPEC-017-20,
  SPEC-017-21, SPEC-017-22, SPEC-017-23, SPEC-017-24, SPEC-017-25,
  SPEC-017-26, SPEC-017-27, SPEC-017-28, SPEC-017-29, SPEC-017-30,
  SPEC-017-31, SPEC-017-32, SPEC-017-33, SPEC-017-34, SPEC-017-35,
  SPEC-017-36, SPEC-017-37, SPEC-017-38, SPEC-017-39, SPEC-017-40,
  SPEC-017-41, SPEC-017-42, SPEC-017-43, SPEC-017-44, SPEC-017-45,
  SPEC-017-46, SPEC-017-47, SPEC-017-48, SPEC-017-49, SPEC-017-50,
  SPEC-017-51, SPEC-017-52, SPEC-017-53, SPEC-017-54, SPEC-017-55,
  SPEC-017-56, SPEC-017-57, SPEC-017-58, SPEC-017-59, SPEC-017-60,
  SPEC-017-61, SPEC-017-62: verificação final)_

## Verificação final

Executada após a última tarefa, antes de declarar a spec implementada:

- [~] Todo critério de aceitação da spec foi exercitado (menos 04 e 49 a
      51, só no e2e do CI; ver "Notas de estado")
- [x] `status` e `verificacao` da spec atualizados para o valor real
- [x] `implementado_por` lista os arquivos que de fato a realizam
- [x] Seção "Notas de estado" da spec preenchida com o que foi e o que
      não foi exercitado
- [x] Índice de `docs/specs/README.md` atualizado

## Retrabalho 1 (2026-12-30)

Revisões do PR #116: `seguranca` e `especialista-openapi` com ressalvas,
`revisor` e `verificador` aprovaram. Decisões R1 a R3 do Ian no `plan.md`.

- [x] R1: senha de objeto explodido fora do schema da tool, na descrição, e
  obrigatória só pela CLI (`spec.FormExploded`, `spec.FormSecretProps`,
  `catalog.Field.SecretProps`, `mcpserver`).
- [x] R2: `LogIgnoreEnv` no cliente do go-gh com corpo urlencoded
  (`internal/invoke/token.go`), com teste.
- [x] R3: emenda no critério 13 e na "Compatibilidade" da SPEC-019.
- [x] `-H Content-Type` recusado só com corpo informado; GET sem corpo e
  com o header segue enviado.
- [x] Motivo fixo do campo de senha fora do `scrub` (senha de 1 caractere).
- [x] `contentType` em lista com JSON vale como JSON.
- [x] Notas de estado: `catalog.fields` só lê `properties` do topo.
- [x] Testes: 21 (`simple`), 29 (`+json` e lista), 38 (`-f`/`--input` em
  `misto-json`), 40 (`call` e 2.0), 07 (comando gerado), GET com corpo
  urlencoded informado.
- [x] Texto: "Nada implementado" da spec; itens de pronto; T15.

## Retrabalho 2 (2026-12-30)

`seguranca` e `revisor` aprovaram o Retrabalho 1 com ressalvas; CI verde.

- [x] R-a: `dropProps` tira as chaves de senha de `example`, `examples`,
  `default` e `enum` do objeto, com teste.
- [x] R-b: `dropProps` guarda as cópias feitas; ciclo aponta para a cópia,
  com teste (antes, `stack overflow`).
- [x] `TestFormSenhaCurta` falha se não vier problema em `pin`.
- [x] Docs: Notas de estado (revisões feitas), `implementado_por` com
  `internal/invoke/token.go`, SPEC-017-29 e `docs/comandos-gerados` com a
  lista de `contentType`.
