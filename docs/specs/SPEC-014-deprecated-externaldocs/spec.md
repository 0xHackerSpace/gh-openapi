---
id: SPEC-014
titulo: deprecated e externalDocs na listagem, no show, na ajuda e no MCP
status: implementada
verificacao: automatizada
origem: issue
criado_em: 2026-12-29
atualizado_em: 2026-12-30
implementado_por:
  - internal/spec/docs.go
  - internal/spec/spec.go
  - internal/invoke/invoke.go
  - cmd/list.go
  - cmd/generated.go
  - cmd/show.go
  - cmd/schemas.go
  - internal/mcpserver/server.go
  - internal/mcpserver/schema.go
---

# SPEC-014 — deprecated e externalDocs na listagem, no show, na ajuda e no MCP

Issue de origem: 0xHackerSpace/gh-openapi#88.

## Intenção

A spec de uma API diz quais operações e parâmetros estão em desuso
(`deprecated`) e onde está a documentação (`externalDocs`). Hoje nada disso
chega a quem usa: só o `deprecated` de schema aparece (SPEC-010). Uma pessoa
ou um agente usa uma operação em desuso sem saber, e precisa abrir a spec à
mão para achar o link da documentação.

Alternativas descartadas: esconder ou recusar operações deprecated (todas as
operações viram comandos e tools, `CLAUDE.md`, e operação deprecated ainda
funciona); baixar a documentação externa para mostrar o conteúdo (a extensão
não lê endereço que a chamada não pede).

## Comportamento esperado

**Marca de deprecated.** Operação deprecated é marcada onde a pessoa ou o
agente a escolhe: `list`, `show`, listagem de comandos de um recurso, ajuda
do comando gerado e descrição da tool. Parâmetro deprecated é marcado onde os
parâmetros são descritos: `show`, ajuda do comando e schema de entrada da
tool. Vale o nome `deprecated`, o mesmo já usado nas restrições (SPEC-010,
decisão 2). A marca não muda nomes, flags, apelidos, validação, envio nem as
anotações da tool.

**Aviso ao chamar.** Chamar uma operação deprecated, por comando gerado ou
`call`, escreve um aviso no stderr. No MCP, o aviso vai no resultado da tool.
A chamada segue normalmente: saída padrão e código de saída não mudam. Não há
flag nem pergunta. Usar um parâmetro deprecated não gera aviso.

**Documentação externa.** O `show` de uma operação mostra os links de
`externalDocs` que valem para ela: o da operação, o das tags dela e o da raiz
da spec, cada um dizendo de onde vem, com a URL inteira e a primeira linha da
descrição (a regra de resumo da SPEC-010, decisão 1). O
`component:schemas <spec> NOME` mostra o do schema. Nada é baixado nem
aberto.

**Texto da spec.** URL e descrição são dados de terceiro: saem sem
caracteres de controle ou invisíveis (mesma regra da SPEC-004), e a URL sai
sem usuário e senha.

**Swagger 2.0.** `deprecated` de operação e `externalDocs` (raiz, operação,
tag e schema) existem no 2.0 e valem como na 3.x. `deprecated` de parâmetro
**não** existe no 2.0 (a issue diz o contrário): só a 3.x o tem.

## Critérios de aceitação

### Marca de deprecated

- **SPEC-014-01** — No `list`, o campo do resumo de uma operação deprecated
  começa por `[deprecated]`, também quando a operação não tem resumo; o
  número de colunas não muda.
- **SPEC-014-02** — A marca não entra no texto que `list --filter` pesquisa:
  `--filter deprecated` só acha operação que já tem essa palavra no id,
  caminho ou resumo. `--tag` não muda.
- **SPEC-014-03** — O `show` de uma operação deprecated diz que ela é
  deprecated, antes da descrição, por spec registrada, arquivo ou URL.
- **SPEC-014-04** — A ajuda de um comando gerado de operação deprecated diz
  que ela é deprecated, pelo nome gerado ou pelo apelido.
- **SPEC-014-05** — A listagem de comandos (da API ou de um recurso) marca
  cada comando de operação deprecated.
- **SPEC-014-06** — No `show` e na ajuda do comando, um parâmetro deprecated
  tem `deprecated` na linha dele, junto das restrições, inclusive o
  parâmetro que não vira flag.
- **SPEC-014-07** — Parâmetro com `deprecated` no parâmetro e no schema dele
  mostra a marca uma só vez.
- **SPEC-014-08** — A descrição da tool de uma operação deprecated diz
  `Deprecated` logo depois de `METHOD /path`.
- **SPEC-014-09** — No schema de entrada da tool, a propriedade de um
  parâmetro deprecated tem `deprecated: true`.
- **SPEC-014-10** — Operação deprecated continua sendo comando e tool, com o
  mesmo nome, flags, anotações e requisição que teria sem a marca.

### Aviso ao chamar

- **SPEC-014-11** — Uma chamada de operação deprecated por comando gerado ou
  `call`, enviada ou com `--dry-run`, escreve no stderr um aviso que diz
  `deprecated`, o método e o caminho.
- **SPEC-014-12** — Numa operação DELETE deprecated, o aviso aparece antes da
  pergunta de confirmação.
- **SPEC-014-13** — Com o aviso, a saída padrão e o código de saída são
  iguais aos de uma operação não deprecated com a mesma resposta.
- **SPEC-014-14** — Com `--paginate`, o aviso aparece uma vez por chamada,
  não uma por página.
- **SPEC-014-15** — O resultado de uma tool de operação deprecated cuja
  requisição foi enviada traz o mesmo aviso, em toda chamada, inclusive a
  segunda no mesmo servidor, com ou sem paginação e também em resposta
  >= 400; o resultado não vira erro por causa dele. Chamada recusada na
  validação ou na montagem (ex.: valor inválido), na CLI ou na tool, não traz
  o aviso. DELETE recusado na confirmação, ou sem terminal e sem `--yes`, já
  passou pela validação e mostra o aviso (decidido pelo Ian em 2026-12-30).

### externalDocs

- **SPEC-014-16** — O `show` mostra o link de `externalDocs` da operação, com
  a primeira linha da descrição quando houver.
- **SPEC-014-17** — O `show` mostra o link de cada tag da operação que tem
  `externalDocs` na lista de tags da spec, dizendo o nome da tag.
- **SPEC-014-18** — O `show` mostra o link de `externalDocs` da raiz da spec,
  identificado como o da API.
- **SPEC-014-19** — `component:schemas <spec> NOME` mostra o link de
  `externalDocs` do schema.
- **SPEC-014-20** — A URL aparece inteira, sem corte, com query e fragmento.
- **SPEC-014-21** — A descrição aparece sem caracteres de controle ou de
  formato (inclusive ESC, quebra de linha, bidi e largura zero).
- **SPEC-014-22** — Usuário e senha da URL não aparecem em saída nenhuma, nem
  mascarados, nem em mensagem de erro (como em SPEC-001-49, para `servers`);
  o resto da URL é mostrado.
- **SPEC-014-23** — Se a URL não é `http` ou `https` absoluta com host, não é
  válida ou traz caractere de controle ou de formato, o link inteiro é
  omitido, com a descrição, e o comando termina sem erro por causa dele.
- **SPEC-014-24** — Nenhum comando nem o servidor MCP faz requisição ao
  endereço de um `externalDocs`.
- **SPEC-014-25** — Sem `externalDocs` e sem `deprecated`, as saídas de
  `list`, `show`, ajuda, listagem de comandos, `component:schemas` e a lista
  de tools são iguais às de antes desta spec.

### Swagger 2.0

- **SPEC-014-26** — Numa spec 2.0, os critérios 01 a 05, 08, 10 a 15 valem
  para operação deprecated, e os 16 a 24 para `externalDocs`, por arquivo,
  URL e nome registrado.

## Emendas necessárias

Feitas nas próprias specs na implementação.

- **SPEC-002-03** — a ajuda do comando e a listagem do recurso mostram a
  marca de deprecated.
- **SPEC-004-11** — a descrição da tool traz `Deprecated`.
- **SPEC-004-12** — o schema de entrada declara `deprecated` do parâmetro.
- **SPEC-004-19** — o resultado pode trazer o aviso de deprecated, além de
  status e corpo.
- **SPEC-010**, decisão 3, SPEC-010-03 e 06 — a linha do parâmetro (ajuda e
  `show`) inclui o `deprecated` do parâmetro, não só o do schema.
- **SPEC-010**, decisão 6 e SPEC-010-09 — o detalhe do schema mostra
  `externalDocs`.
- **SPEC-007** — nenhuma identificada: a diferença do 2.0 fica registrada
  aqui.

## Fora de escopo

- Aviso ao usar parâmetro deprecated, ou campo de corpo deprecated.
- Filtrar, esconder ou recusar operações deprecated.
- Flag para suprimir o aviso.
- `externalDocs` em `api show`, na ajuda ou na tool.
- `externalDocs` de campo ou de parâmetro; o de schema só aparece no detalhe
  do próprio schema em `components`.
- `x-deprecated`, data de remoção, headers `Deprecation` e `Sunset` da
  resposta.
- Ocultar segredo na query da URL ou dentro do texto da descrição.
- Abrir o link no navegador.

## Questões em aberto

Nenhuma.

1. **Forma do aviso.** Decidido pelo Ian em 2026-12-29: na CLI, no stderr,
   sem flag de supressão; no MCP, na descrição da tool e no resultado de cada
   chamada. A anotação da tool não serve: as anotações do SDK MCP em uso
   (v1.9.1) não têm campo de depreciação (o texto do protocolo não foi
   conferido).
2. **Marca no `list`.** Decidido pelo Ian em 2026-12-29: `[deprecated]` no
   começo do resumo, sem coluna nova, e sem que `--filter deprecated` ache as
   marcadas.
3. **Link de tag e da raiz.** Decidido pelo Ian em 2026-12-29: os links de
   operação, tag e raiz aparecem no `show` da operação.
4. **URL fora do esperado.** Decidido pelo Ian em 2026-12-29: só
   `http`/`https` absoluta, sem usuário e senha, mantendo query e fragmento; o
   resto é omitido.
5. **Link fora do `show`.** Decidido pelo Ian em 2026-12-29: o link aparece
   só no `show` e, o do schema, no `component:schemas`; não na ajuda nem no
   MCP.

## Notas de estado

Rascunho de 2026-12-29 (`produto`); aprovada pelo Ian no mesmo dia, com as
cinco recomendações (aprovação repassada pela sessão principal). Não
verificado: o texto da issue #88 (só
o resumo recebido); coerência com specs de número 011 a 013, ausentes neste
ramo; SPEC-003, 005, 006, 008 e 009 não foram lidas, e SPEC-001 e 007 só por
busca de texto; nada foi executado (a ausência de `deprecated` de parâmetro no 2.0 e a
passagem de `externalDocs` na conversão foram lidas no código da biblioteca);
se a spec do Mealie usa `deprecated` ou `externalDocs`.

Implementada em 2026-12-30 (`implementador`). Exercitado por testes
automatizados (`go test`, fixtures `testdata/deprecated*.yaml`, 3.1 e 2.0).
SPEC-014-25 conferido comparando o binário de antes com o de depois em
`list`, `show`, ajuda, listagem de comandos, `component:schemas` e
`tools/list` das fixtures sem os campos: saídas iguais. Posições escolhidas: o
bloco `External docs:` vem depois da descrição da operação e antes dos
parâmetros; no `component:schemas`, depois da descrição do schema. Não
verificado: `e2e` e Mealie real; se a spec do Mealie usa esses campos.
