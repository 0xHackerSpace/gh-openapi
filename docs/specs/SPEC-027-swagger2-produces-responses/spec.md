---
id: SPEC-027
titulo: Swagger 2.0, resposta $ref para #/responses segue o produces da operação
status: implementada
verificacao: automatizada
origem: issue
criado_em: 2027-01-01
atualizado_em: 2027-01-01
implementado_por:
  - internal/spec/swagger2.go
---

# SPEC-027 — Swagger 2.0: resposta `$ref` para `#/responses` segue o `produces` da operação

Issue de origem: 0xHackerSpace/gh-openapi#126 (achado do `planejador` ao
planejar a SPEC-024; o Ian decidiu em 2026-12-31 que fica numa issue à
parte).

## Intenção

A SPEC-007-22 diz que a resposta é tratada pelo `produces` da operação,
senão pelo global, senão como JSON. Isso vale hoje para a resposta
declarada inline na operação, mas não para a resposta que é `$ref` para
`#/responses`: essa é tratada sempre pelo `produces` global (ou como JSON,
sem global), mesmo quando a operação declara um `produces` próprio com
itens. A SPEC-024 (decisão 5) corrigiu só o caso `produces: []`.

Comportamento atual, pela leitura do código e dos testes da `main` em
a4f18a1 (não executado para os casos desta spec):

- a entrada de `#/responses` vira uma resposta com os tipos do `produces`
  global (sem global, `application/json`), mais os tipos dos `examples`;
- a operação que aponta para ela por `$ref` recebe esses tipos, qualquer
  que seja o seu `produces` com itens; a mesma resposta declarada inline
  recebe os tipos do `produces` da operação;
- a lista vazia (`produces: []`) já é tratada pela SPEC-024, também com
  apelido local, apelido de apelido e `$ref` externo juntado na spec.

Efeito visível: o tipo da resposta de sucesso decide o verbo (`list` ou
`get`, SPEC-002) e se um GET é paginável (SPEC-005). Exemplos:

- op `produces: [application/json]`, global `[application/xml]`, GET de
  coleção com resposta `$ref` de schema `array`: hoje recebe `get`;
  inline receberia `list`. Com campo `next` ou header `Link` na resposta,
  hoje não é paginável; inline seria;
- op `produces: [application/xml]`, global `[application/json]` ou sem
  global: hoje a resposta `$ref` é tratada como JSON (o mesmo GET recebe
  `list` e, com `next` ou `Link`, é paginável); inline não seria.

Alternativa descartada: **manter e só documentar** (hoje
`docs/swagger2.md` já avisa da issue #126). A mesma resposta teria dois
tratamentos conforme esteja inline ou em `#/responses`, contra a
SPEC-007-22 e contra a regra que a SPEC-024 já aplica ao `produces: []`.

## Comportamento esperado

**Regra.** Numa spec Swagger 2.0, a resposta de uma operação que é `$ref`
para `#/responses` é tratada como se a mesma resposta estivesse declarada
inline nessa operação: mesmos tipos de mídia, mesmo schema, mesmos
exemplos e mesmos headers. Com isso o `produces` da operação (com itens)
vale para ela, como a SPEC-007-22 já diz. Vale para todo código de
resposta, não só o 200; os efeitos conhecidos (verbo e paginação) vêm da
resposta de sucesso de um GET.

**Resposta compartilhada.** Uma entrada de `#/responses` pode ser usada
por várias operações com `produces` diferentes. Cada operação recebe o
tratamento do seu próprio `produces`; uma não influencia a outra, e os
nomes de path e os métodos delas não mudam o resultado. A operação sem a chave
`produces` continua herdando o global.

**Apelidos e `$ref` externo.** A regra vale igual quando a entrada de
`#/responses` é apelido de outra (inclusive apelido de apelido) e quando a
resposta vem de um `$ref` externo, também na spec registrada e reaberta
pelo nome depois de apagar os arquivos referenciados (SPEC-001-17).

**Três interfaces.** O nome do comando gerado e o da tool (com `_`), as
flags de paginação na ajuda e a entrada de paginação da tool seguem o
tipo da resposta assim tratado.

**A requisição.** Nada muda no que é enviado: a extensão não acrescenta
`Accept` a partir do `produces` (como na SPEC-024).

**O que não muda.** Operação sem a chave `produces`; operação com
`produces: []` (SPEC-024); resposta inline; operação cujo `produces` tem os
mesmos tipos do global; spec 3.0 e 3.1.

## Critérios de aceitação

Nos critérios, "op" é o `produces` da operação, "global" o do topo da
spec, e "resposta `$ref`" é a resposta `$ref` para uma entrada de
`#/responses` com schema. "Igual à inline" quer dizer: igual ao resultado
da mesma operação com a mesma resposta declarada inline. Onde não se diz
o contrário, os critérios estão escritos pelas recomendações das questões
em aberto.

### Operação com `produces` com itens

- **SPEC-027-01** — GET de coleção (sem operação de item irmã) com
  resposta 200 `$ref` de schema `array`, op `[application/json]` e global
  `[application/xml]`: recebe o verbo `list` e o mesmo nome de comando e de
  tool que a inline.
- **SPEC-027-02** — GET com resposta 200 `$ref` que declara campo `next`
  ou header `Link` (SPEC-005), op `[application/json]` e global
  `[application/xml]`: é paginável; a ajuda do comando gerado mostra as
  flags de paginação e a tool tem a entrada de paginação.
- **SPEC-027-03** — Os casos de 01 e 02 com op `[application/xml]` e global
  `[application/json]`: a resposta não é tratada como JSON; o GET de
  coleção recebe `get`, e o GET de 02 não é paginável; igual à inline.
- **SPEC-027-04** — Questão 2: os casos de 03 sem `produces` global (ou
  com `produces: []` no topo): igual à inline, não JSON.
- **SPEC-027-05** — Op com JSON com parâmetros
  (`application/json; charset=utf-8`) ou terminado em `+json`, e global
  `[application/xml]`: a resposta `$ref` é tratada como JSON, igual à inline.
- **SPEC-027-06** — Para toda operação com op com itens e todo código de
  resposta, a resposta `$ref` tem os mesmos tipos de mídia, schema,
  exemplos e headers da inline. Questão 4: um tipo que só aparece nos
  `examples` da resposta continua nela, como na inline.

### Apelidos e `$ref` externo

- **SPEC-027-07** — 01 a 03 valem com a resposta `$ref` para uma entrada
  de `#/responses` que é apelido de outra e apelido de apelido.
- **SPEC-027-08** — 01 a 03 valem com a resposta vinda de `$ref` externo
  (a resposta no arquivo e a entrada de `#/responses` que aponta para
  outro arquivo); registrada e reaberta pelo nome depois de apagar os
  arquivos referenciados, o resultado é o da spec aberta direto.

### Resposta compartilhada

- **SPEC-027-09** — Uma mesma entrada de `#/responses`, usada na resposta
  200 de um GET com op `[application/json]`, de outro com op
  `[application/xml]`, de outro sem a chave `produces` e de outro com
  `produces: []`, com global `[text/plain]`: o primeiro é tratado como
  JSON, o segundo como XML, o terceiro pelo global (não JSON) e o quarto
  como JSON (SPEC-024).
- **SPEC-027-10** — 09 dá o mesmo resultado com as quatro operações com
  nomes de path e métodos variados e com a entrada de `#/responses` usada
  por apelido em parte delas.
- **SPEC-027-19** — Invariante de 09 e 10: a entrada de `#/responses`
  convertida (em `components.responses`) continua com os tipos do
  `produces` global, como antes desta spec; a resposta da operação com op
  com itens é uma cópia sem `Ref`, com os tipos de SPEC-027-06.

### O que não muda

- **SPEC-027-11** — Operação sem a chave `produces`, com resposta inline ou
  `$ref`: nome, paginação e tipos da resposta iguais aos de antes desta
  spec.
- **SPEC-027-12** — Operação com `produces: []`: resultado da SPEC-024, sem
  mudança (SPEC-024-07 a 10, 16).
- **SPEC-027-13** — Resposta inline: nome, paginação e tipos da resposta
  iguais aos de antes desta spec.
- **SPEC-027-14** — Op com os mesmos tipos do global (em qualquer ordem):
  nome e paginação iguais aos de antes desta spec.
- **SPEC-027-15** — Questão 3: resposta `$ref` que não chega a uma
  resposta com conteúdo em `#/responses` (apelido em ciclo, alvo que não
  existe): mesmo resultado de antes desta spec. Nota: o alvo que não
  existe provavelmente já falha ao abrir a spec, na resolução de
  referências da biblioteca (`loader.ResolveRefsIn`), antes da correção
  das respostas; o plano confirma.
- **SPEC-027-16** — Em nenhum caso desta spec a requisição muda: comando
  gerado, `call`, tool e `--dry-run` enviam o mesmo método, URL, headers e
  corpo de antes, sem `Accept` que a pessoa não deu; um `httptest` confere
  os casos de 01 e 03.
- **SPEC-027-17** — Spec 3.0 e 3.1: mesmo resultado de antes desta spec.
- **SPEC-027-18** — Os testes existentes passam sem ajuste: nenhum teste
  ou fixture tem hoje operação com op com itens e resposta `$ref` para
  `#/responses` (`relatorio`, em `testdata/swagger2.yaml`, é inline);
  `go.mod` e `go.sum` sem diff contra a `main`.

## Compatibilidade

Mudanças para quem usa a extensão hoje (`main` em a4f18a1), só em spec
Swagger 2.0 com resposta `$ref` para `#/responses` em operação cujo
`produces` tem itens e difere do global (ou não há global):

- **O nome do comando e da tool pode mudar nos dois sentidos**: de `get`
  para `list` (op JSON, global não JSON) e de `list` para `get` (op não
  JSON, global JSON ou ausente). Isso quebra scripts, apelidos e clientes
  MCP que usam o nome antigo; o arquivo de apelidos (SPEC-002) cobre quem
  precisa dele.
- Um GET pode passar a ser paginável, ou deixar de ser.
- Os tipos de mídia da resposta da operação mudam. O `component:schemas`
  percorre esses tipos para dizer onde um schema é usado
  (`cmd/schemas.go:309`); a linha que ele imprime cita o código da
  resposta, não o tipo, e todos os tipos da resposta levam o mesmo schema.
  Não se conhece mudança visível ali; o plano confere.
- A requisição não muda.
- Specs reais: na spec do Gitea (Swagger 2.0, usada no e2e; conferida na
  `release/v1.24` pelo `especialista-openapi`), o `produces` global é
  `[application/json, text/html]`. Mudam de tipo de resposta:
  - `POST /markdown`, `POST /markdown/raw` e `POST /markup` (`text/html`,
    resposta `$ref` para `MarkdownRender` e `MarkupRender`): de JSON e
    `text/html` para só `text/html`; o nome não muda (são POST, verbo
    `create`), e não há paginação em POST;
  - três GET com `produces: [text/plain]` e 200 `$ref` para resposta
    `string` (`git/commits/{sha}.{diffType}`, `pulls/{index}.{diffType}` e
    `/user/gpg_key_token`): passam a `text/plain`, sem mudar nome nem
    paginação (a resposta `string` não é lista nem página);
  - as operações com `produces: [application/json]` e resposta `$ref` só
    perdem o `text/html`; nome e paginação não mudam.

## Fora de escopo

- Enviar `Accept` a partir do `produces`.
- Mudar a regra de `produces: []` (SPEC-024) ou da chave ausente.
- Aviso no `api add` ou no `show` sobre respostas afetadas ou nomes que
  mudaram.
- `$ref` para `#/responses` em parâmetros ou em outras chaves; `consumes`.
- Spec 3.0 e 3.1 (`components/responses` já tem `content` próprio).

## Questões em aberto

**[RESOLVIDA] 1. Aceitar a mudança de nome e de paginação.**
(A) Corrigir: a resposta `$ref` segue o `produces` da operação, aceitando
que nomes mudem de `get` para `list` e de `list` para `get`, e que a
paginação apareça ou suma.
(B) Corrigir só quando o resultado passa a ser JSON (evita `list` para
`get`).
(C) Manter como hoje e só documentar.
**Recomendação: (A).** É o que a SPEC-007-22 já diz e o que a SPEC-024
(decisões 4 e 5) aceitou para `produces: []`; (B) deixa a mesma resposta
com dois tratamentos; (C) fecha a issue sem corrigir. Os critérios estão
escritos por (A); com (B), 03 e 04 saem; com (C), a spec vira só
documentação.

**[RESOLVIDA] 2. Op com itens sem `produces` global.** Hoje a
resposta `$ref` vira JSON (o padrão de "nada declarado"), mesmo com op
`[application/xml]`.
(A) Vale a mesma regra: segue o `produces` da operação.
(B) Só corrigir quando há `produces` global.
**Recomendação: (A).** A inline já segue a operação nesse caso, e a regra
fica uma só. SPEC-027-04 está escrito por (A); com (B), sai.

**[RESOLVIDA] 3. Resposta `$ref` que não resolve.** Apelido em
ciclo ou alvo que não existe em `#/responses`.
(A) Mesmo resultado de hoje, como a SPEC-024 fez para `produces: []`.
(B) Recusar a spec no `api add`, com mensagem que cita a resposta.
**Recomendação: (A).** Não é o problema desta issue, e (B) pode recusar
spec que hoje abre. SPEC-027-15 está escrito por (A); com (B), vira recusa.
Não verificado se hoje essa spec chega a abrir.

**[RESOLVIDA] 4. Tipos que só aparecem em `examples`.** Na
resposta inline, um tipo de `examples` fora do `produces` da operação
continua na resposta (só com o exemplo, sem schema).
(A) Igual à inline: continua.
(B) Só os tipos do `produces` da operação.
**Recomendação: (A).** "Igual à inline" sem exceção, como na cópia da
SPEC-024; o tipo sem schema não muda verbo nem paginação. SPEC-027-06 está
escrito por (A); com (B), 06 diz que esses tipos saem.
_Nota (`especialista-openapi`, 2027-01-01): a OAS 2.0 exige que a chave de
`examples` seja um dos tipos do `produces` da operação; manter o tipo que
não está lá é mais permissivo que o padrão, e igual ao que a inline já
faz._

## Decisões do dono

1. **Mudança de nome e de paginação.** (A): aceita; a resposta `$ref` dá o mesmo resultado da inline, mesmo que o nome troque entre `get` e `list` e a paginação apareça ou suma. Decidido pelo Ian em 2027-01-01.
2. **Operação com itens sem `produces` global.** (A): segue o `produces` da operação, como a inline. Decidido pelo Ian em 2027-01-01.
3. **Resposta `$ref` que não resolve.** (A): fica como hoje. Decidido pelo Ian em 2027-01-01.
4. **Tipos que só aparecem em `examples`.** (A): continuam na resposta, como na inline. Decidido pelo Ian em 2027-01-01.

## Emendas necessárias

A fazer quando esta spec for aprovada, no formato
`_Emenda (issue #126, AAAA-MM-DD): ... (Autorizado pelo Ian em AAAA-MM-DD, issue #126.)_`:

- **SPEC-024-11**: com resposta `$ref` para `#/responses`, op `produces`
  com itens deixa de herdar o global; vale a SPEC-027.
- **SPEC-007-22**: o `produces` da operação com itens vale também para a
  resposta `$ref` para `#/responses` (SPEC-027-01 a 08), como a emenda da
  issue #124 já diz para `produces: []`.
- **SPEC-007, parágrafo de corpo e resposta** (emenda da issue #124,
  linhas 111-113): sai a frase "Resposta `$ref` para `#/responses` em
  operação com `produces` com itens ainda segue o global (issue #126)".

Sem emenda, só contexto histórico: as notas de estado da SPEC-024 (linhas
315-316) e o `plan.md` e o `tasks.md` dela citam a issue #126 como fora de
escopo.

Documentação que muda junto (fora de `docs/specs/`, o plano atualiza):
`docs/swagger2.md` (linhas 53-54) e `docs/swagger2.pt-BR.md` (linhas
49-51), no item de corpo e resposta, tiram a ressalva de que a resposta `$ref` para
`#/responses` ainda segue o global (issue #126).

## Notas de estado

Implementada em 2027-01-01 (`implementador`), sobre a `main` em a4f18a1.
`internal/spec/swagger2.go`: `emptyProduces` virou `ownProduces`, com os
tipos do `produces` da operação (`application/json` com a lista vazia);
`fixResponses` chama `ownProduces` sempre que a operação tem a chave
`produces` (vazia ou com itens). O bloco da chave ausente saiu (decisão 1
do plano, (A)): com a `kin-openapi` v0.154.0 a operação sem a chave já
herda o global na biblioteca; a caracterização de 11 ficou verde antes e
depois. O comentário de `fixResponses` foi corrigido.

Exercitado por teste (`go test`, `-race` em `cmd`, `invoke`, `mcpserver`):
01 a 19. Testes: `internal/spec/produces_ref_test.go`,
`cmd/produces_ref_test.go`, `internal/mcpserver/produces_ref_test.go`;
fixtures `testdata/swagger2-produces-ref.yaml` e
`testdata/swagger2-produces-ref-split/`. Nenhum teste nem fixture existente
mudou; `go.mod` e `go.sum` sem diff.

Na base a4f18a1, antes da correção: vermelhos `TestProducesRefOperacao`,
`TestProducesRefCompartilhada`, `TestProducesRefInstantaneo`
(`internal/spec`), `TestProducesRefAjuda`, `TestProducesRefRegistrada`
(`cmd`) e `TestProducesRefTool` (`internal/mcpserver`), pelo tipo, nome ou
paginação (o de 08 com o global da fixture `split` em XML e em JSON, para
cobrir 01 e 03); verdes `TestProducesRefBase`, `TestProducesRefNaoResolve`,
`TestProducesRef3x`, `TestProducesRefBaseCLI` e `TestProducesRefSchemas`.

Questão 3, pela execução na base: o apelido em ciclo abre a spec, e a
resposta da operação fica com o `Ref` do componente e sem valor (não
paginável); o alvo que não existe falha em `Load` com
`Swagger 2.0 spec unusable: failed to resolve "X" ...`, na resolução de
referências, antes da correção das respostas. Igual depois.

Retrabalho 1 (2027-01-01): a spec `split` registrada também com global
JSON (03 por `$ref` externo falha na base); `igualGemea` compara o schema
e a descrição dos headers; resposta `$ref` sem schema, só com headers
(`SoHeaders`), sai sem content e com os headers; o caso do bloco removido
(`application/json` só em `examples`, global XML, sem a chave) fica
caracterizado em `TestProducesRefBase`.
`component:schemas Item` dá a mesma saída antes e depois (global JSON e
XML).

Não exercitado: e2e (Mealie e Gitea; na spec do Gitea, `POST /markdown`,
`POST /markdown/raw` e `POST /markup` devem passar a `text/html`, sem
mudança de nome); APIs reais além do Gitea; clientes MCP reais com nome de
tool mudado. A remoção do bloco da chave ausente depende da herança do
global na `kin-openapi` v0.154.0.

Rascunho anterior:

Rascunho de 2027-01-01 (`produto`), da `main` em a4f18a1.

Lido: `CLAUDE.md`, `docs/specs/README.md`, o modelo, SPEC-024 inteira,
SPEC-007-19 a 28, `internal/spec/swagger2.go` (conversão de respostas,
cópia da SPEC-024, seguimento de apelidos), `internal/spec/lista_vazia_test.go`,
`testdata/swagger2-lista-vazia-global.yaml` e
`testdata/swagger2-lista-vazia-split/` (as duas formas de `$ref` externo
de SPEC-027-08), a conversão de respostas da
`kin-openapi` (`openapi2conv`), `internal/spec/paging.go`,
`internal/catalog/names.go` e `JSONMediaType` (só `application/json` e
`+json` contam como JSON na resposta).

Revisão de 2027-01-01 (`produto`), com as ressalvas do
`especialista-openapi`, depois da aprovação (decisões sem mudança):

- O `go.mod` usa a `kin-openapi` v0.154.0, não a v0.153.0 citada no
  rascunho. Nela (`openapi2conv/openapi2_conv.go`): a entrada de
  `#/responses` é convertida com o `produces` global (linha 106); a
  operação sem a chave `produces` já herda o global na própria biblioteca
  (`ToV3PathItem`, linhas 145-151; a lista vazia não herda); a resposta
  inline usa o `produces` da operação (linha 220); a resposta `$ref` vira
  só a referência (`ToV3Response`, linhas 518-519). A conclusão do problema
  continua a mesma.
- Para o plano: conferir se o comentário de `fixResponses` ("a biblioteca
  põe application/json") e o bloco da chave ausente
  (`internal/spec/swagger2.go:715-738`) ficaram redundantes com a v0.154.0.
- Critérios: 10 sem "em qualquer ordem" (a correção percorre paths e
  métodos em ordem fixa), 19 novo (invariante do componente), 15 com a
  nota sobre `loader.ResolveRefsIn`, 18 com "nenhum hoje",
  compatibilidade com `component:schemas` e o Gitea.

Não verificado:

- Nada foi executado: o comportamento atual vem da leitura do código (o
  item "Confirmar com teste" da issue segue aberto).
- A spec do Gitea não foi aberta por este agente: o `produces` global e as
  três operações afetadas vêm do `especialista-openapi`, num trecho da
  spec, não nela inteira.
- Se a spec com apelido em ciclo abre hoje, e se o alvo inexistente falha
  em `loader.ResolveRefsIn` (questão 3).
- A formatação da saída da chamada não foi lida; o `component:schemas`
  foi lido só em `cmd/schemas.go:280-321`.
