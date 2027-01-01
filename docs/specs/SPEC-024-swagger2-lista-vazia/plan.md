---
spec: SPEC-024
criado_em: 2026-12-31
atualizado_em: 2026-12-31
---

# Plano — SPEC-024

Aprovado pelo Ian em 2026-12-31, com as recomendações (seção "Decidido pelo Ian em 2026-12-31" no fim).

Aguarda aprovação do Ian. A spec foi aprovada em 2026-12-31 (decisões 1 a
5); este plano não reabre nenhuma delas. A decisão 5 (resposta `$ref` para
`#/responses`) prevalece sobre o texto de SPEC-024-07, 08 e 16. As decisões
que o plano leva ao dono estão em "Decisões pendentes", no fim. Base: `main`
em 345ba73; `kin-openapi` v0.154.0 pelo `go.mod` (o `CLAUDE.md` cita
v0.153.0; a divergência só é apontada, nada muda).

## Abordagem

A regra fica onde a conversão 2.0 já decide corpo e resposta:
`internal/spec/swagger2.go`. Ajuda, `show`, catálogo (nome), paginação,
schema da tool e `Prepare` leem o conteúdo 3.x que sai dali (`spec.Format`,
`spec.JSONMediaType`), então o formato do envio, o nome, a paginação e os
textos mudam juntos, sem regra nova em `cmd/`, `internal/catalog`,
`internal/invoke` nem `internal/mcpserver`.

A `kin-openapi` v0.154.0 distingue `[]` de ausente na leitura (conferido
pelo `especialista-openapi`; T01 confere com teste, como a SPEC-021 fez para
`consumes`). As quatro mudanças:

### 1. `consumes: []` em `in: body` (`fixBody`)

Hoje, no ramo `!form`, `len(op2.Consumes) == 0` herda `doc2.Consumes`. Passa
a herdar só com `op2.Consumes == nil`. Com a lista vazia, `types` fica vazio
e cai no padrão de hoje, `application/json` (SPEC-007-19). A biblioteca já
monta o corpo com o global (`ToV3Operation`, `len(operation.Consumes) > 0`),
mas `fixBody` reescreve o conteúdo inteiro, então basta a condição. O
comentário de `fixBody` é atualizado.

Efeitos sem código novo:

- `Format` do conteúdo só `application/json` dá `JSON = "application/json"`:
  o envio sai JSON com o `Content-Type` da chave, sem parâmetros (02), e a
  validação é a do corpo JSON (15).
- Schema binário (`format: binary` ou `type: file`): `Format` escolhe JSON
  antes de olhar arquivo inteiro (`internal/spec/upload.go`, linhas 53 a 86),
  então não é corpo arquivo (03). Base não executada: T02 caracteriza a
  operação binária sem `consumes` nenhum antes da mudança.
- Recusa da SPEC-002-32 (XML): deixa de valer porque o conteúdo não tem mais
  XML (inferido; o código da recusa não foi lido).
- `formData` não passa por esse ramo: SPEC-021-18 intacto (06).

### 2. `produces: []` com resposta inline (`fixResponses`)

A biblioteca já acerta: `ToV3PathItem` só herda o global com
`operation.Produces == nil`, e `ToV3Response` com lista vazia usa
`application/json`. Quem reaplica o global é `fixResponses` (linha 691,
`len(op2.Produces) > 0`). Depois do tratamento do `$ref` (item 3, que vem
antes no código), passa a sair cedo com `op2.Produces != nil`. A
chave ausente segue pelo caminho de hoje (11), e a lista com itens também.

Efeitos sem código novo: `catalog` (`names.go`, verbo `list` pela resposta
200 JSON `array`) e `spec.Pageable` (`paging.go`, resposta de sucesso JSON)
passam a ver `application/json`. Ajuda (flags de paginação), `show`
(`PagingLine`) e tool (entrada de paginação e nome com `_`) seguem.

### 3. `produces: []` com resposta `$ref` para `#/responses` (decisão 5)

`ToV3WithLoader` converte `#/responses` com o `produces` global
(`openapi2_conv.go:106`), e a operação fica com `$ref` para esse componente;
`fixResponses` pula `r2.Ref != ""`. Com `op2.Produces` não nulo e vazio, para
cada resposta `r2` com `Ref` e `r3.Value` resolvido, `fixResponses` troca a
entrada de `op3.Responses` por um `ResponseRef` **novo, sem `Ref`**, com cópia
rasa do `Response` e `Content` **novo**:

- `application/json` com o schema do componente (o mesmo `SchemaRef` que a
  conversão pôs em todos os media types da resposta), só se a resposta de
  origem tem schema (sem schema, ficam só os de `examples`);
- os media types que vêm de `examples` da resposta 2.0 de origem
  (`doc2.Responses[nome]`, nome tirado de `#/responses/<nome>` por
  `unescapePointer`), com o exemplo, como `ToV3Response` faz com lista
  vazia.

O alvo é o mesmo conteúdo da mesma resposta inline em operação sem
`produces` nenhum. **Nunca** alterar o componente no lugar: ele é
compartilhado com as operações que herdam o global. O `$ref` externo chega
aqui já como `#/responses/...` pelo `bundle` (decisão 5); `$ref` que não
comece por `#/responses/` fica como hoje.

Fora desta regra (achado, não tarefa): resposta `$ref` em operação com
`produces` **com itens** também recebe o global hoje; SPEC-024-11 manda não
mudar (decisão pendente 2).

### 4. Instantâneo regravado (`keepEmptyConsumes`)

`Operation.MarshalJSON` (`openapi2/operation.go`, linha 62) só grava
`produces` com itens, como já fazia com `consumes`. Numa API registrada com
`$ref` externo, `fromSwagger2` regrava o instantâneo por `json.Marshal(doc2)`
e `produces: []` viraria ausente na reabertura (16). `keepEmptyConsumes`
passa a fazer o mesmo para `produces` no mesmo laço (extensão
`"produces": []any{}`, tirada no `restore`; o `UnmarshalJSON` já apaga a
chave das extensões e devolve a fatia vazia). Nome novo:
`keepEmptyLists`. `consumes: []` de `in: body` já é preservado hoje (o laço
vale para toda operação, não só `formData`); T01 confere.

## Artefatos

| Arquivo | Ação | Papel |
|---|---|---|
| `internal/spec/swagger2.go` | alterar | `fixBody` (ramo `!form`: `types == nil`); `fixResponses` (`op2.Produces != nil`; cópia da resposta `$ref` com `produces: []`); `keepEmptyConsumes` vira `keepEmptyLists` (também `produces`); chamada em `fromSwagger2` |
| `internal/invoke/formdata_consumes_test.go` | alterar | linha 121: `bVazio` passa de `herda` a `jsonA` em todo global (SPEC-024-19) |
| `testdata/swagger2-lista-vazia-global.yaml` | criar | casos com `consumes: GLOBALC` e `produces: GLOBALP` trocados pelo teste |
| `testdata/swagger2-lista-vazia-split/` | criar | `api.yaml` + `defs.yaml`: `$ref` externo de schema e de resposta, casos 01, 07, 08 |
| `internal/spec/lista_vazia_test.go` | criar | leitura de `produces: []`, conteúdo do corpo e da resposta, componente não alterado, instantâneo, nome e `Pageable`, caracterização |
| `cmd/lista_vazia_test.go` | criar | três interfaces e `--dry-run` contra `httptest`, `Accept`, ajuda e `show`, validação, registrada e reaberta |
| `internal/mcpserver/lista_vazia_test.go` | criar | nome da tool, entrada de paginação, descrição e `body.description` |
| `docs/swagger2.md`, `docs/swagger2.pt-BR.md` | alterar | `consumes: []` e `produces: []` na operação limpam o global em qualquer operação |
| specs de "Emendas" | alterar | emendas aprovadas |

Nenhum arquivo de `cmd/`, `internal/catalog`, `internal/invoke`,
`internal/mcpserver` ou `internal/credential` muda fora de teste.
`docs/specs/README.md` já tem a linha da SPEC-024. `go.mod` e `go.sum` não
mudam.

### Fixtures

- `testdata/swagger2-lista-vazia-global.yaml`: `host` e as linhas
  `consumes: GLOBALC` e `produces: GLOBALP` no topo, trocadas pelo teste (como
  `swagger2-consumes-global.yaml`, `registraConsumes`). Operações:
  - `in: body` objeto (`{a: string}`) com `consumes: []`: inline, por
    `$ref` de `#/parameters` e no path item (01, 02, 04);
  - a mesma sem a chave e com `consumes: [application/json]` (05, 02: base
    "sem global" vem da troca por global ausente);
  - **um** corpo de `#/parameters` usado por uma operação com `consumes: []`
    e por outra sem a chave (risco de mapa compartilhado);
  - `in: body` `type: string, format: binary` e `type: file` com
    `consumes: []` (03);
  - GET de coleção `/itens` (sem `/itens/{id}`) com 200 `array`, `produces:
    []`, inline, e `/itens-ref` com 200 `$ref: '#/responses/Lista'` (07);
  - GET com 200 objeto `{next: string, items: array}` e GET com 200 `array` e
    header `Link`, inline e por `#/responses` (08);
  - **uma** resposta de `#/responses` usada por um GET com `produces: []` e
    por outro sem a chave (o segundo herda: risco de componente alterado);
  - as mesmas de 07 e 08 sem `produces` na operação (11, comparação) e com
    `produces: [application/xml]` (11);
  - `formData` com `consumes: []` (06).
- `testdata/swagger2-lista-vazia-split/`: `api.yaml` com `consumes:
  [application/xml]` e `produces: [application/xml]` globais, o corpo de 01
  com schema por `$ref` para `defs.yaml`, e 07 e 08 com a resposta `$ref`
  para `defs.yaml#/...` (o `bundle` leva para `#/responses`) e inline.
- Spec só com GETs (09) e as de 17 e 18 (3.0 e 3.1): escritas pelo teste
  em diretório temporário.

Globais usados: `[application/xml]`, `[application/json; charset=utf-8]`,
`[application/xml, application/json]`, `["*/*"]`,
`[application/octet-stream]`, `[application/json]`, `[]` e ausente.

## Cobertura dos critérios

"Na rede" é o que um `httptest.Server` recebeu: método, URL, headers e
corpo. Testes de CLI e tool usam `GH_CONFIG_DIR` temporário e
`keyring.MockInit` (helper `isolate`). "Base" é a mesma operação sem a
chave na operação e sem global.

| Critério | Como é satisfeito | Como é verificado |
|---|---|---|
| SPEC-024-01 | `fixBody`: `types == nil` para herdar; `[]` cai em `application/json` | global `[application/xml]`: conteúdo só `application/json`; na rede `application/json` e `{"a":"x"}`; nenhuma recusa da SPEC-002-32 (ajuda sem "unsupported") |
| SPEC-024-02 | idem; a chave do padrão é a constante sem parâmetros | globais `[application/json; charset=utf-8]`, `[application/xml, application/json]`, `["*/*"]`: `Content-Type` exatamente `application/json`, igual à base |
| SPEC-024-03 | idem; `Format` escolhe JSON antes de arquivo inteiro | global `[application/octet-stream]`, schema `format: binary` e `type: file`: na rede `application/json` e `"abc"` para o valor `abc` (string JSON), igual à base (caracterizada em T02); valor não string passa como na operação sem `consumes` (emenda de 2027-01-01, issue #129); nunca o corpo arquivo |
| SPEC-024-04 | `fixBody` recebe os parâmetros efetivos (`effective2`) | 01 e 02 com o `in: body` inline, por `#/parameters` e no path item; a operação irmã do mesmo `#/parameters` sem a chave segue herdando (XML recusado) |
| SPEC-024-05 | ramo com itens e com `nil` intacto | caracterização (T02) antes da mudança: rede byte a byte de op com itens (JSON, XML recusado) e sem a chave (global XML recusado, `octet-stream` binário corpo arquivo); iguais depois |
| SPEC-024-06 | ramo `formData` não muda | testes de SPEC-021-18 (`TestFormDataConsumesTresInterfaces`, `g3`/`g4` `vazio`, `TestFormDataConsumesVazioRegistrado`) sem mudança; mais `formData` `consumes: []` na fixture nova com global `[application/xml]`: urlencoded |
| SPEC-024-07 | `fixResponses` (`!= nil` e cópia do `$ref`) | global `[application/xml]`: `/itens` e `/itens-ref` com verbo `list`, mesmo nome de comando (`... list`) e de tool (`_list`) da base; o GET irmão que herda a mesma resposta de `#/responses` continua `get` e o componente continua só com `application/xml` |
| SPEC-024-08 | idem; `Pageable` lê `application/json` | `next` e `Link`, inline e por `#/responses`: `spec.Pageable` verdadeiro; `--help` com as flags de paginação; tool com a entrada de paginação e a linha "Pageable"; igual à base |
| SPEC-024-09 | a regra não olha o corpo | spec só com GETs (sem `in: body` nem `formData`), global `[application/xml]`: 07 e 08 valem |
| SPEC-024-10 | resultado igual por construção | caracterização (T02): global `[application/json]` com `produces: []`: nome, `Pageable` e conteúdo da resposta; iguais depois |
| SPEC-024-11 | `!= nil` só muda a lista vazia | caracterização (T02): `produces` com itens (`[application/xml]`, `testdata/swagger2.yaml` `text/csv`) e chave ausente com global XML e JSON, inline e `$ref`: nome, `Pageable` e conteúdo; iguais depois |
| SPEC-024-12 | nenhuma mudança em envio | caracterização (T02): sem `Accept` na rede hoje, pelas três interfaces; nos casos 01, 07 e 08: comando gerado, `call` e tool sem header `Accept` na rede; com `-H "Accept: text/plain"` no comando gerado e no `call`, o header chega com esse valor |
| SPEC-024-13 | um caminho só (`Prepare`) | 01 a 04, cada global e cada forma de parâmetro: comando gerado, `call`, tool e a saída do `--dry-run` com o mesmo método, URL, `Content-Type` e corpo |
| SPEC-024-14 | catálogo e `Format` leem o conteúdo novo | 01 a 04: `--help` (`Body (application/json...)`), `show` (`JSON (application/json)`) e tool (descrição e `inputSchema.properties.body.description`, ver decisão pendente 1) com `application/json`, sem `xml`, `charset`, `octet-stream` nem `*/*`; no caso 03 (binário), textos iguais aos da base caracterizada em T02 |
| SPEC-024-15 | validação do corpo JSON (SPEC-007-18) | `{"a":1}` em 01: recusa sem requisição (contador do `httptest` em 0), também em `--dry-run`, pelas três interfaces; o número em 03 passa (emenda de 2027-01-01, issue #129) |
| SPEC-024-16 | `keepEmptyLists`; `$ref` externo levado a `#/responses` | fixture `split` registrada, `defs.yaml` apagado, reaberta pelo nome: 01, 07 e 08 (inline e `$ref`) iguais à spec aberta direto; o instantâneo tem `produces: []` e `consumes: []` (lidos de volta não nulos e vazios) |
| SPEC-024-17 | condição só na operação | caracterização (T02): `consumes: []` e `produces: []` no topo, sem a chave na operação: conteúdo, nome, `Pageable` e rede; iguais depois |
| SPEC-024-18 | `fix2` só roda em 2.0 | caracterização (T02): 3.0 e 3.1 com `requestBody` `application/xml` e GET de coleção com resposta `application/xml`: recusa, `get`, não paginável; iguais depois; testes 3.x existentes sem mudança |
| SPEC-024-19 | só a linha `bVazio` muda | `make vet test`; `git diff main -- go.mod go.sum` vazio; diff dos testes existentes restrito a `internal/invoke/formdata_consumes_test.go:121` |

## Testes existentes afetados

- `internal/invoke/formdata_consumes_test.go:121`: `{"bVazio", b, herda}`
  confere a herança do global com `consumes: []` em `in: body`. Passa a
  `{"bVazio", b, jsonA}` em todo global (SPEC-024-01, 19).
- Busca por `produces` em `*.go` e `testdata/`: nenhum teste tem
  `produces: []` na operação. `testdata/swagger2.yaml` tem global
  `[application/json]` e `text/csv` numa operação (11). Não executado: pode
  haver teste que dependa disso por caminho que a busca não acha.

## O que roda no CI e o que fica sem verificação

- **CI do PR**: `go vet ./...`, `go test` de todos os pacotes, `-race` nos
  pacotes de sempre e o e2e com Mealie (3.1) e Gitea (2.0). Localmente: só
  `make vet test`; nada de docker nem `make e2e`.
- **e2e Gitea:** não se sabe se a spec do Gitea tem `consumes: []` ou
  `produces: []` na operação (ela não está no repo). Se tiver, um nome pode
  mudar de `get` para `list` e o e2e quebrar: é o sinal a observar.
- **Inferido, não lido:** o código da recusa da SPEC-002-32 (que ela
  depende só do conteúdo); `internal/catalog/names.go` além das linhas
  174 a 185 (verbo pela resposta 200 JSON); se algum texto do `show` cita a
  resposta ou o `$ref` dela (a cópia sem `Ref` poderia mudar um texto).
- **Conferido no código, não executado:** `ToV3PathItem` herda o global só
  com `nil`; `ToV3Response` usa JSON com lista vazia; `MarshalJSON` apaga
  `produces: []`; `UnmarshalJSON` tira `produces` das extensões.
- **Só por grep (da spec), não executado:** que nenhum `Accept` sai hoje
  sem `-H`; T02 caracteriza antes da mudança.
- **Sem verificação:** API real com lista vazia na operação (a spec também
  não identificou uma); clientes MCP reais com o nome de tool mudado.

## Emendas (aplicadas na implementação)

No formato
`_Emenda (issue #124, 2026-12-31): ... (Autorizado pelo Ian em 2026-12-31, issue #124.)_`,
ao lado das emendas da SPEC-021 que já existem nesses pontos.

Pedidas pela spec:

- SPEC-007-19: `consumes: []` na operação `in: body` limpa o global; vale a
  regra de "sem nenhum" (SPEC-024-01 a 03).
- SPEC-007-22: `produces: []` na operação limpa o global, também com
  resposta `$ref` para `#/responses`; a resposta é tratada como JSON
  (SPEC-024-07 a 09).
- SPEC-007-28: não vale com `consumes: []` na operação (SPEC-024-03).
- SPEC-002-32: `in: body` com `consumes: []` e global só não JSON deixa de
  ser recusada (SPEC-024-01).
- SPEC-021-12 e o parágrafo "O que não muda" da SPEC-021: `in: body` com
  `consumes: []` segue a SPEC-024.
- SPEC-007, "Fora de escopo", item XML: com `consumes: []` na operação
  `in: body`, o corpo sai JSON (SPEC-024-01).

Achada por este plano (decisão pendente 3):

- SPEC-007, "Comportamento esperado", linhas 103 a 107 ("O formato do corpo
  vem do `consumes` da operação, senão do global"; "A resposta é lida pelo
  `produces` da operação, senão o global, senão JSON"): a lista vazia na
  operação limpa o global.

Documentação (fora de `docs/specs/`): `docs/swagger2.md` (linhas 16-17,
49-51 e 73-75: "An `in: body` operation follows `consumes` as before") e
`docs/swagger2.pt-BR.md` (linhas 14-15, 46-47 e 70-72, pela spec).
`CHANGELOG.md` fica para o release.

## Conflitos prováveis com SPEC-023 e SPEC-025

Rascunhos em andamento na mesma árvore (não lidos). Se uma delas também
alterar `internal/spec/swagger2.go`, o conflito é em `fixBody`,
`fixResponses` ou `keepEmptyConsumes`. A SPEC-025 (senha em
`allOf` na tool) pode mexer em `internal/mcpserver/schema.go`, o que pode
mudar o texto de `body.description` conferido em SPEC-024-14 (as asserções
conferem só presença de `application/json` e ausência dos tipos globais).
`docs/specs/README.md` e as specs emendadas (SPEC-007, SPEC-021): quem junta
depois refaz em cima da `main`.

## Conformidade com o briefing

- Uma fonte (`swagger2.go`) para CLI e MCP; nome, paginação, formato e
  validação saem do mesmo conteúdo.
- Sem dependência nova: `kin-openapi` e biblioteca padrão.
- Não toca credencial, destino nem headers de envio (nenhum `Accept`
  novo); nenhum token em teste (chaveiro mock).
- Docs com par `.pt-BR.md`; spec e plano em português.

## Alternativas descartadas

- Tratar `produces: []` em `catalog`/`paging` (olhar a operação 2.0): duas
  regras, e a ajuda, o `show` e a tool leriam o conteúdo antigo.
- Alterar o componente `#/components/responses` no lugar: mudaria a
  resposta de toda operação que o usa e herda o global.
- Converter `#/responses` de novo por `ToV3Response(r, nil)`: os `$ref` de
  schema do resultado não estariam resolvidos (o `ResolveRefsIn` já rodou).

## Riscos

- **Componente compartilhado** (resposta de `#/responses` ou corpo de
  `#/parameters`). Sinal: o GET irmão que herda passa a `list`, ou a
  operação irmã sem `consumes` deixa de ser recusada.
- **`[]` lido como nil** por algum caminho (JSON, YAML, instantâneo).
  Sinal: T01 falha; volta à sessão principal, porque a regra deixaria de ser
  implementável sem ler o documento cru.
- **Mudança de nome** (`get` para `list`) em spec com `produces: []` e
  global não JSON: quebra scripts, apelidos e clientes MCP (aceito pela
  decisão 4). Um `list` novo pode colidir com outro nome no mesmo caminho;
  o desempate determinístico de hoje resolve, mas o nome final pode não ser
  o esperado. Sinal: teste de nome de SPEC-024-07.
- **Base de SPEC-024-03 não executada**: se o binário sem `consumes` não
  sair JSON, ou a validação recusar, T02 para e volta à sessão principal.
- **Cópia da resposta sem `Ref`**: texto que cite o nome do componente da
  resposta mudaria. Sinal: diff de ajuda/`show` nos testes existentes.
- **e2e Gitea** (acima).

## Decisões pendentes

Para o Ian, junto da aprovação do plano:

1. **SPEC-024-14 na tool.** Para corpo JSON, a descrição da tool
   (`description()` em `internal/mcpserver/server.go`) não tem linha de
   formato; o formato está só em `inputSchema.properties.body.description`
   (`JSON body (application/json).`, `schema.go`). **Recomendação:** contar a
   descrição do `body` como parte da descrição da tool, como decidido na
   SPEC-021 (decisão 4), sem mudar `server.go`. A outra opção é acrescentar a
   linha em `description()`, o que muda toda tool com corpo JSON.
2. **Resposta `$ref` em operação com `produces` com itens.** Hoje também
   recebe o `produces` global (mesma causa da decisão 5), contra
   SPEC-007-22. SPEC-024-11 manda não mudar. **Recomendação:** fora desta
   spec; abrir issue própria. A outra opção é corrigir junto, o que exige
   emendar SPEC-024-11.
3. **Emenda achada** (SPEC-007, "Comportamento esperado", linhas 103 a 107).
   **Recomendação:** aplicar junto com as pedidas pela spec.

## Decidido pelo Ian em 2026-12-31

1. O `body.description` da tool conta como a descrição do corpo, como na SPEC-021.
2. Resposta `$ref` para `#/responses` com `produces` da operação com itens fica fora desta spec: issue #126.
3. Entra a emenda na SPEC-007, "Comportamento esperado", linhas 103 a 107, achada pelo plano.
