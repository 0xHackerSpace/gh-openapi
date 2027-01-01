---
spec: SPEC-027
criado_em: 2027-01-01
atualizado_em: 2027-01-01
---

# Plano — SPEC-027

Aprovado pelo Ian em 2027-01-01, com a recomendação (A) da decisão pendente 1 (seção "Decidido pelo Ian em 2027-01-01" no fim).

A spec foi aprovada em 2027-01-01 (decisões 1 a 4); este plano não reabre
nenhuma delas. A decisão que o plano leva ao dono está em "Decisões
pendentes", no fim. Base: `main` em a4f18a1; `kin-openapi` v0.154.0 pelo
`go.mod` (o `CLAUDE.md` cita v0.153.0; a divergência só é apontada, nada
muda). Nada foi executado para escrever este plano: tudo o que segue vem da
leitura do código.

## Abordagem

A regra fica onde a SPEC-024 já pôs a cópia da resposta `$ref`:
`fixResponses` e `emptyProduces`, em `internal/spec/swagger2.go`. Catálogo
(verbo, `internal/catalog/names.go:174-185`), paginação
(`internal/spec/paging.go`, `success`) e `component:schemas`
(`cmd/schemas.go:302-315`) são os únicos leitores das respostas fora de
`internal/spec` (busca por `Responses` em `cmd/`, `internal/catalog`,
`internal/invoke` e `internal/mcpserver`). Todos leem o conteúdo 3.x que
sai da conversão. Ajuda, `show`, nome da tool e entrada de paginação
seguem o catálogo e `spec.Pageable`, sem regra nova fora de `internal/spec`.

### 1. O que a biblioteca faz hoje (v0.154.0, lido)

- `ToV3WithLoader` converte cada entrada de `#/responses` com o `produces`
  global (`openapi2_conv.go:106`).
- `ToV3PathItem` (linhas 145-151) dá o global à operação **sem a chave**
  `produces`; `[]` e lista com itens ficam como estão.
- `ToV3Operation` converte a resposta inline com o `produces` da operação
  (linha 220); `ToV3Response` com lista vazia usa `application/json`
  (linhas 526-529); resposta `$ref` vira só a referência (linhas 518-519),
  resolvida depois por `loader.ResolveRefsIn` para o componente.

Logo a resposta `$ref` de operação com itens fica com os tipos do global:
é o defeito da issue #126.

### 2. A correção: a cópia da SPEC-024 vale para toda lista declarada

`emptyProduces` passa a receber os tipos da operação e vira
`ownProduces` (nome novo, mesma função):

- tipos: `op2.Produces`; com a lista vazia, `["application/json"]` (o que
  `ToV3Response` faz);
- para cada resposta `r2` da operação que `localResponse` resolve
  (`$ref` para `#/responses`, com apelidos, guarda de ciclo), troca a
  entrada de `op3.Responses` por `ResponseRef` **novo, sem `Ref`**, com
  cópia rasa do `Response` resolvido (descrição, headers e extensões vêm
  junto) e `Content` novo: cada tipo com o **mesmo** `SchemaRef` que a
  conversão pôs no componente (só se a resposta de origem tem schema),
  mais os tipos de `examples` da resposta 2.0 de origem, com o exemplo;
- o componente nunca é alterado no lugar (SPEC-027-19).

`fixResponses` passa a chamar `ownProduces` com `op2.Produces != nil` (lista
vazia ou com itens) e sair. É a mesma construção de `ToV3Response`, por isso
a cópia é igual à inline (SPEC-027-06), inclusive com tipo só de
`examples` (decisão 4). `localResponse` devolve `ok` falso para a resposta
inline (ref vazio), que fica como a biblioteca a converteu.

`JSONMediaType` (`internal/spec/spec.go:535`) compara o tipo base, sem
parâmetros, e aceita `+json`: SPEC-027-05 sai sem código novo.

`$ref` externo: o `bundle` já leva a resposta externa para `#/responses`
antes da conversão (SPEC-024, decisão 5); o instantâneo regravado mantém
`produces` com itens (o `MarshalJSON` só apaga a lista vazia, que
`keepEmptyLists` já trata). `keepEmptyLists` não muda.

### 3. Pontos que a spec mandou conferir

- **Bloco da chave ausente (`swagger2.go:715-738`) e o comentário de
  `fixResponses`.** Na v0.153.0 `ToV3PathItem` não herdava o global (lido em
  `kin-openapi@v0.153.0/openapi2conv/openapi2_conv.go`: só
  `ToV3Response(response, operation.Produces)`); na v0.154.0 herda. Com a
  herança da biblioteca, a resposta inline já chega com todos os tipos do
  global, cada um com o schema; o bloco então: (a) sem `application/json`
  no conteúdo, pula; (b) com `application/json` no global, não apaga nada e
  todos os tipos já têm schema; (c) com `application/json` só em
  `examples`, não apaga (é exemplo) e os tipos do global já têm schema.
  Conclusão pela leitura: o bloco não muda nada e o comentário ("a
  biblioteca põe application/json") está velho. Remover não é pedido por
  critério: vai para a decisão pendente 1. O comentário é corrigido em
  qualquer caso.
- **Alvo inexistente.** `ToV3Ref` leva `#/responses/X` para
  `#/components/responses/X`; `resolveResponseRef` chama `resolveComponent`,
  e, se ele falhar no componente ausente, `fromSwagger2` devolve
  `Swagger 2.0 spec unusable: ...` antes de `fix2`. O corpo de
  `resolveComponent` não foi lido: provável, não confirmado nem executado.
  T02 caracteriza na base (erro ou não) e o mesmo resultado vale depois
  (SPEC-027-15). Os outros `Responses[n] != nil` achados
  (`swagger2.go:1063`, `spec.go:260`) são desempate de nome, não conferem
  o alvo; `bundle` e `checkOperations2` não foram lidos por inteiro para
  esse caso.
- **Apelido em ciclo.** `resolveResponseRef` tem `shouldVisitRef`; não se
  sabe, sem executar, se a spec abre (com a resposta sem `Value`) ou falha.
  `localResponse` já devolve `ok` falso no ciclo, e `ownProduces` pula. T02
  caracteriza na base; o resultado não muda (SPEC-027-15).
- **`cmd/schemas.go:302-315`.** `add("response "+código, mt)` recebe o
  `SchemaRef` de cada tipo (não o nome do tipo), o rótulo é só o código e
  repetido não entra (`slices.Contains`). Como a cópia reusa o mesmo
  `SchemaRef` do componente (mesmo `Ref`), a linha impressa para uma
  resposta com schema é a mesma qualquer que seja a lista de tipos; tipo só
  de `examples` tem schema nil e não conta. A linha de "Used by"
  (`cmd/schemas.go:154`) imprime `op.ID` (o `operationId`, ou
  `METHOD /path`), o método e o path, não o nome do comando: a troca de
  verbo não aparece ali. Sem mudança visível; T02 fixa a
  saída de `component:schemas` na base para um schema de `#/definitions`
  usado numa resposta `$ref` com op `[application/xml]` e global JSON.

## Artefatos

| Arquivo | Ação | Papel |
|---|---|---|
| `internal/spec/swagger2.go` | alterar | `emptyProduces` vira `ownProduces(doc2, op2, op3)` com os tipos da operação; `fixResponses` chama com `op2.Produces != nil`; comentário de `fixResponses` corrigido; bloco 715-738 removido se a decisão 1 for (A) |
| `testdata/swagger2-produces-ref.yaml` | criar | fixture com linha `produces: GLOBALP` trocada pelo teste; gêmeos inline e `$ref` (ver Fixtures) |
| `testdata/swagger2-produces-ref-split/` | criar | `api.yaml` + `defs.yaml`: resposta `$ref` externa direto na operação e entrada de `#/responses` que aponta para `defs.yaml` (08) |
| `internal/spec/produces_ref_test.go` | criar | caracterização (verde na base) e conteúdo, nome, `Pageable`, cópia sem `Ref`, componente intacto (vermelho na base) |
| `cmd/produces_ref_test.go` | criar | ajuda (nome e flags de paginação), `component:schemas`, rede pelo comando gerado, `call`, tool e `--dry-run` contra `httptest`, registrada e reaberta |
| `internal/mcpserver/produces_ref_test.go` | criar | nome da tool com `_` e entrada de paginação (cliente em memória) |
| `docs/swagger2.md`, `docs/swagger2.pt-BR.md` | alterar | tira a ressalva da issue #126 (linhas 53-54 e 49-51) |
| `docs/specs/SPEC-024-swagger2-lista-vazia/spec.md`, `docs/specs/SPEC-007-swagger-2/spec.md` | alterar | emendas |
| `docs/specs/README.md` | alterar | linha da SPEC-027 no índice |

Fixtures novas, não as da SPEC-024: estender
`swagger2-lista-vazia-global.yaml` mudaria testes existentes (SPEC-027-18).
Nenhum arquivo de `cmd/`, `internal/catalog`, `internal/invoke`,
`internal/mcpserver` ou `internal/credential` muda fora de teste. `go.mod` e
`go.sum` não mudam.

### Fixtures

`testdata/swagger2-produces-ref.yaml`: `host`, `schemes: [http]`, linha
`produces: GLOBALP` (como `comListas`/`registraListas`); sem
`consumes`. `#/definitions/Item` (objeto) para o `component:schemas`.
`#/responses`:

- `Lista` (200 `array` de `Item`, `examples: {text/plain: "a"}`);
- `PaginaNext` (objeto com `next` e `items`), `PaginaLink` (`array`, header
  `Link`);
- `ListaApelido` (apelido de `Lista`), `ListaApelido2` (apelido do
  apelido), `PaginaNextApelido`.

Operações (GET de coleção sem operação de item irmã), cada uma com gêmea
inline de mesmo schema, exemplo e headers:

- op `[application/json]`: `Lista`, `ListaApelido2`, `PaginaNext`,
  `PaginaNextApelido`, `PaginaLink` (01, 02, 07);
- op `[application/xml]`: as mesmas (03, 04, 07);
- op `[application/json; charset=utf-8]` e `[application/vnd.x+json]`:
  `Lista` (05);
- op `[application/xml, application/json]`: `Lista` (14, com global na
  outra ordem);
- sem a chave: `Lista` e `PaginaNext` (11);
- `produces: []`: `Lista` e `PaginaNext` (12);
- um POST e um PUT com op `[application/json]` e `[application/xml]` usando
  `Lista` em 200 e 404, e paths com nomes fora da ordem alfabética das
  demais (10, 06 "todo código").

Globais usados: `[application/xml]`, `[application/json]`, `[text/plain]`,
`[application/json, application/xml]`, `[]` e ausente.

Escritas pelo teste em diretório temporário: 09 (uma entrada de
`#/responses` em quatro GETs: op JSON, op XML, sem a chave, `[]`; global
`[text/plain]`) e 10 (as mesmas com paths e métodos trocados e apelido em
parte delas); 15 (apelido em ciclo; alvo inexistente); 17 (3.0 e 3.1).

`testdata/swagger2-produces-ref-split/`: `api.yaml` com global
`[application/xml]`, op `[application/json]` e `[application/xml]` com a
resposta `$ref: 'defs.yaml#/responses/Lista'` direto e por uma entrada de
`#/responses` que aponta para `defs.yaml`, e as gêmeas inline.

## Cobertura dos critérios

"Na rede" é o que um `httptest.Server` recebeu: método, URL, headers e
corpo. Testes de CLI e tool usam `GH_CONFIG_DIR` temporário e
`keyring.MockInit` (helper `isolate`). "Gêmea" é a mesma operação com a
mesma resposta inline. **V** = vermelho na base a4f18a1, verde depois;
**C** = caracterização, verde antes e depois.

| Critério | Como é satisfeito | Como é verificado |
|---|---|---|
| SPEC-027-01 | `ownProduces` com `op2.Produces` com itens | **V**. global `[application/xml]`, op `[application/json]`: catálogo dá `list`; nome de comando e de tool iguais aos da gêmea e com `list`; `--help` do comando `... list` |
| SPEC-027-02 | idem; `Pageable` lê o conteúdo copiado | **V**. `next` e `Link`, op JSON, global XML: `spec.Pageable` verdadeiro; `--help` com as flags de paginação; tool com a entrada de paginação |
| SPEC-027-03 | idem | **V**. op `[application/xml]`, global `[application/json]`: conteúdo sem JSON, `get`, não paginável, igual à gêmea |
| SPEC-027-04 | idem; a regra não olha o global | **V**. os casos de 03 sem global e com `produces: []` no topo: igual à gêmea |
| SPEC-027-05 | `JSONMediaType` já aceita parâmetros e `+json` | **V**. op `[application/json; charset=utf-8]` e `[application/vnd.x+json]`, global XML: tipo JSON, `list`, igual à gêmea |
| SPEC-027-06 | cópia construída como `ToV3Response` | **V**. para cada operação com op com itens e cada código (200 e 404, GET, POST, PUT): mesmos tipos, `mesmoSchema`, exemplo e headers (`Link`) da gêmea; `text/plain` de `examples` presente com op `[application/xml]` |
| SPEC-027-07 | `localResponse` segue apelidos | **V**. 01 a 03 com `ListaApelido2` e `PaginaNextApelido` |
| SPEC-027-08 | `bundle` leva a `#/responses`; instantâneo mantém a lista | **V**. fixture `split` aberta direto e registrada, `defs.yaml` apagado, reaberta pelo nome: nome, paginação e tipos iguais nas duas e à gêmea |
| SPEC-027-09 | cópia por operação; componente intacto | **V**. global `[text/plain]`: op JSON com JSON, op XML com XML, sem a chave com `text/plain`, `[]` com JSON |
| SPEC-027-10 | `fix2` percorre paths e métodos em ordem fixa; cópia não altera o componente | **V**. 09 com paths e métodos trocados e apelido em parte: mesmos tipos por operação |
| SPEC-027-11 | ramo `nil` não passa por `ownProduces` | **C**. op sem a chave, inline e `$ref`, globais XML, JSON, `text/plain`, ausente: tipos, nome e `Pageable` fixados na base |
| SPEC-027-12 | lista vazia segue pela mesma função, com `application/json` | **C**. testes da SPEC-024 (`TestListaVaziaResposta`, `TestListaVaziaBase`, `cmd` e `mcpserver`) sem mudança; mais `[]` na fixture nova |
| SPEC-027-13 | inline não tem `Ref`: `localResponse` pula | **C**. gêmeas inline de todos os casos: tipos, nome e `Pageable` fixados na base |
| SPEC-027-14 | mesmos tipos, mesma ordem de `JSONMediaType` | **C** para nome e paginação (op `[application/xml, application/json]`, global na outra ordem) |
| SPEC-027-15 | `localResponse` devolve `ok` falso; `ownProduces` pula | **C**. spec com apelido em ciclo e com alvo inexistente, op com itens: resultado de `Load` (erro e mensagem, ou conteúdo) fixado na base e igual depois |
| SPEC-027-16 | nenhuma mudança em envio | **C**. casos de 01 e 03: comando gerado, `call`, tool e `--dry-run` com o mesmo método, URL, headers e corpo, sem `Accept`; fixado na base. O nome do comando e da tool troca entre base e correção: o teste o acha pelo `operationId` no catálogo e compara só método, URL, headers e corpo |
| SPEC-027-17 | `fix2` só roda em 2.0 | **C**. 3.0 e 3.1 com resposta `application/xml` por `components/responses`: `get`, não paginável |
| SPEC-027-18 | fixtures novas | `make vet test`; `git diff main -- go.mod go.sum` vazio; `git diff main --stat` sem teste existente alterado |
| SPEC-027-19 | componente nunca alterado; cópia sem `Ref` | **C** (componente com o global, na base) e **V** (resposta da operação sem `Ref`, com os tipos de 06) |

## Testes existentes afetados

Nenhum, pela leitura. Busca por `produces` em `*_test.go` e `testdata/`:
operação com itens só em `relatorio` (`testdata/swagger2.yaml` e `.json`,
inline), `itensXml` (`swagger2-lista-vazia-global.yaml`, inline) e
`internal/spec/swagger2_test.go:272` (inline). `swagger2-split-unico.yaml`
tem `$ref` para `NaoEncontrado`, sem `produces` na operação. Não
executado.

## O que roda no CI e o que fica sem verificação

- **CI do PR**: `go vet ./...`, `go test` de todos os pacotes, `-race` nos
  pacotes de sempre e o e2e com Mealie (3.1) e Gitea (2.0). Localmente: só
  `make vet test` e `gofmt -l .`; nada de docker nem `make e2e`.
- **e2e Gitea:** o e2e não chama `markdown` nem `markup` (busca no repo).
  A spec do Gitea não está no repo: se outra operação GET tiver `produces`
  não JSON e resposta `$ref`, um nome pode mudar e o e2e quebrar. É o sinal.
- **Lido, não executado:** herança do global na v0.154.0; falha de
  `resolveComponent` no alvo inexistente; comportamento de
  `shouldVisitRef` no ciclo.
- **Sem verificação:** APIs reais além do Gitea; clientes MCP reais com o
  nome de tool mudado.

## Emendas (aplicadas na implementação)

No formato
`_Emenda (issue #126, 2027-01-01): ... (Autorizado pelo Ian em 2027-01-01, issue #126.)_`
(a data da autorização é a da aprovação da spec):

- SPEC-024-11 (`SPEC-024.../spec.md:139-141`): com resposta `$ref` para
  `#/responses`, op `produces` com itens deixa de herdar o global; vale a
  SPEC-027.
- SPEC-007-22 (`SPEC-007.../spec.md:240-245`): o `produces` da operação com
  itens vale também para a resposta `$ref` para `#/responses` (SPEC-027-01
  a 08).
- SPEC-007, parágrafo de corpo e resposta (emenda da issue #124, linhas
  111-113): sai a frase "Resposta `$ref` para `#/responses` em operação com
  `produces` com itens ainda segue o global (issue #126)". Só a frase sai,
  como a spec pede; a emenda da SPEC-007-22 acima registra a mudança.

Documentação (fora de `docs/specs/`): `docs/swagger2.md` (linhas 53-54) e
`docs/swagger2.pt-BR.md` (linhas 49-51) tiram a ressalva; podem dizer que a
resposta `$ref` segue o `produces` da operação como a inline. `CHANGELOG.md`
fica para o release.

## Conflitos prováveis com SPEC-026 e SPEC-028

Rascunhos sem commit na mesma árvore (não lidos). A SPEC-028 (binário sem
`consumes`) deve mexer em `fixBody`, no mesmo `swagger2.go`, e talvez em
`docs/swagger2*.md`; as duas tocam a linha de índice do
`docs/specs/README.md`, que hoje vai até a SPEC-025. Quem junta depois
refaz em cima da `main`.

## Conformidade com o briefing

- Uma fonte (`swagger2.go`) para CLI e MCP; nome, paginação e tipos saem do
  mesmo conteúdo.
- Sem dependência nova: `kin-openapi` e biblioteca padrão.
- Não toca credencial, destino nem headers de envio (nenhum `Accept`
  novo); nenhum token em teste (chaveiro mock).
- Docs com par `.pt-BR.md`; spec e plano em português.

## Alternativas descartadas

- Alterar o componente `#/components/responses` no lugar: mudaria a
  resposta de toda operação que o usa com outro `produces` (09, 19).
- Converter a entrada de `#/responses` de novo com `ToV3Response(r,
  op2.Produces)`: os `$ref` de schema do resultado não estariam resolvidos
  (o `ResolveRefsIn` já rodou), e o `component:schemas` poderia mudar.
- Olhar o `produces` 2.0 em `catalog`/`paging`: duas regras, e a cópia
  da SPEC-024 já está no lugar certo.

## Riscos

- **Componente compartilhado.** Sinal: o GET sem a chave que usa a mesma
  entrada muda de tipo (09, 19).
- **Mudança de nome** (`get`/`list`) e de paginação em specs reais:
  aceita pela decisão 1. Um `list` novo pode colidir com outro nome no
  mesmo caminho; o desempate determinístico resolve, mas o nome final pode
  não ser o esperado. Sinal: testes de nome de 01 e 03.
- **Cópia sem `Ref`**: passa a valer para mais operações. Nenhum leitor de
  `Ref` de resposta foi achado fora de `internal/spec`; texto que cite o
  nome do componente mudaria. Sinal: diff de ajuda, `show` ou
  `component:schemas` nos testes existentes.
- **Remoção do bloco (decisão 1, se A)**: depende da herança da v0.154.0;
  um rebaixamento da biblioteca traria de volta o defeito da chave
  ausente. Sinal: a caracterização de 11 falha.
- **Base de 15 não executada**: se a spec com alvo inexistente abrir, ou a
  de ciclo falhar de outro jeito, T02 só fixa o que acontece; se o
  resultado mudar depois da correção, volta à sessão principal.
- **e2e Gitea** (acima).

## Decisões pendentes

Para o Ian, junto da aprovação do plano:

1. **Bloco da chave ausente em `fixResponses` (`swagger2.go:715-738`).**
   Pela leitura, não faz nada com a `kin-openapi` v0.154.0 (seção 3).
   (A) Remover o bloco e corrigir o comentário, numa tarefa à parte,
   depois da caracterização de 11 (T02) verde. (B) Manter o bloco e só
   corrigir o comentário. **Recomendação: (A).** Código morto que descreve
   um comportamento que a biblioteca não tem mais; 11 protege. Com (B), a
   T07 não muda código (o comentário já é corrigido na T06).

## Decidido pelo Ian em 2027-01-01

1. (A): o bloco da chave ausente em `fixResponses` sai, numa tarefa à parte (T07), depois da caracterização (T02) verde.
