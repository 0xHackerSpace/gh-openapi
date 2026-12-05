---
id: SPEC-002
titulo: Comandos e flags gerados da especificação, com apelidos
status: rascunho
verificacao: ausente
origem: fluxo
criado_em: 2026-12-05
atualizado_em: 2026-12-05
implementado_por: []
---

# SPEC-002 — Comandos e flags gerados da especificação, com apelidos

## Intenção

Depois da SPEC-001, a pessoa registra o Mealie com um nome, mas ainda chama
cada operação por `call`, com o `operationId` ou `"METHOD /path"` e pares
`-p nome=valor`. Os `operationId` do Mealie são longos e gerados pelo
framework (ex.: `get_recipe_exports_api_recipes_exports_get`), e nada diz
quais parâmetros uma operação aceita sem antes rodar `show`. Para usar o
Mealie pelo terminal no dia a dia, como no fluxo da fatia 4 (criar, listar,
alterar e apagar receitas), a pessoa precisa de comandos com nome previsível
e flags próprias de cada operação, com ajuda e erro antes do envio.

Esta fatia cria, **em tempo de execução**, a partir da spec de uma API
registrada, um comando por operação, com nome tirado do caminho mais um
verbo padrão, flags para os parâmetros e o corpo, validação contra o schema
antes do envio e confirmação antes de apagar. A regra de nomes desta fatia
é a mesma que a fatia 4 usa para as tools MCP (o mesmo nome com `_`), por
isso o nome é tratado aqui como contrato estável.

Alternativas descartadas, por decisão já tomada no briefing: gerar código
por API; usar o `operationId` como nome do comando. Também descartado gerar
comandos para spec passada por caminho ou URL: sem registro não há onde
pendurar apelidos nem, na fatia 3, a credencial.

## Comportamento esperado

**Invocação.** Os comandos de uma API registrada ficam sob o nome dela:
`gh openapi <api> <recurso...> <verbo> [flags]` (forma sujeita à questão
"Forma do comando"). Um nome registrado não colide com os comandos fixos
da extensão (SPEC-001-09), então `list`, `show`, `call`, `api` e `help`
continuam com o comportamento atual. A pessoa descobre os comandos pela
ajuda: a da API lista os recursos, a de um recurso lista os verbos, e a de
um comando mostra a operação de origem (`METHOD /path`), o resumo da spec e
as flags.

**Nomes.** O nome de cada operação vem das partes literais do caminho (sem
os parâmetros `{...}`) seguidas de um verbo determinado pelo método e pelo
tipo de alvo:

| Método | Alvo | Verbo |
|---|---|---|
| GET | item (caminho termina em parâmetro) | `get` |
| GET | coleção | `list` (ver questão "GET de coleção sem item") |
| POST | qualquer | `create` |
| PUT | item | `update` |
| PATCH | item | `patch` |
| DELETE | item | `delete` |
| PUT, PATCH, DELETE | coleção, quando o mesmo método existe no item dela | `bulk-update`, `bulk-patch`, `bulk-delete` |

Nomes usam só letras minúsculas, dígitos e hífen; partes do caminho com
outros caracteres (ex.: `validate.txt` no Mealie) são normalizadas da mesma
forma sempre. O nome de uma operação depende só da spec registrada: não
muda com a ordem das operações no documento nem entre execuções.

**Colisões.** Quando duas operações chegam ao mesmo nome, um desempate
determinístico dá a cada uma um nome distinto (regra na questão
"Desempate"). A ajuda e o `show` dizem qual nome cada operação recebeu.

**Apelidos.** Cada API registrada pode ter um arquivo opcional de
apelidos, editado pela pessoa, que dá outro nome a uma operação. O
apelido identifica a operação de forma que não dependa do nome gerado
(pelo `operationId` ou por `METHOD /path`, como `show` e `call` já
aceitam). Um apelido inválido, duplicado ou que colide com outro nome é
recusado com mensagem que aponta a entrada. Sem o arquivo, valem os nomes
gerados.

**Flags.** Cada parâmetro de path, query e header da operação vira uma
flag do comando, com tipo, obrigatoriedade, valores permitidos (`enum`) e
descrição da spec na ajuda. O corpo JSON pode vir das flags geradas para
os campos do corpo, de `-f chave=valor` ou de `--input` (questão "Campos do
corpo como flags"). Os comandos gerados aceitam as mesmas flags fixas de
`call` que valem para qualquer operação (`-H`, `--input`, `-f`, `--server`,
`--dry-run`), com o mesmo significado. Saída, código de saída e regra de
envio do token do `gh` são os de `call` (PR #7, SPEC-001-30).

**Validação antes do envio** (decisão do briefing, entra nesta fatia).
Antes de qualquer requisição, inclusive em `--dry-run`, os parâmetros e o
corpo JSON são conferidos contra o schema da operação: obrigatórios
presentes, tipo, `enum` e as restrições do schema. Se algo não confere,
nada é enviado e a mensagem diz qual parâmetro ou campo falhou e por quê.
Se `call` também passa a validar é questão em aberto.

**Confirmação ao apagar** (decisão do briefing, entra nesta fatia). Um
comando gerado de método DELETE (`delete`, `bulk-delete`) pede confirmação
no terminal antes de enviar; `--yes` pula a pergunta. Sem terminal
interativo e sem `--yes`, recusa sem enviar. `--dry-run` não pergunta e
não envia. Se `call` com DELETE também pede confirmação é questão em
aberto.

**Corpo que não é JSON.** Operações cujo corpo só aceita outro formato
(no Mealie: 10 `multipart/form-data` e 1 `application/x-www-form-urlencoded`,
o login em `/api/auth/token`) têm comando e ajuda, mas recusam o envio com
mensagem que diz o formato não suportado, sem enviar nada.

## Critérios de aceitação

### Invocação e ajuda

- **SPEC-002-01** — Com uma API registrada, toda operação da spec registrada
  é executável por um comando gerado sob o nome da API, sem `call`.
- **SPEC-002-02** — Os comandos gerados vêm da spec gravada no registro
  (SPEC-001-17); nenhum arquivo de código ou de comandos por API é criado
  ao registrar ou ao usar.
- **SPEC-002-03** — A ajuda da API lista os recursos; a de um recurso lista
  os comandos dele; a de um comando mostra `METHOD /path`, o resumo da
  operação e cada flag com tipo, obrigatoriedade, `enum` e descrição da spec.
- **SPEC-002-04** — `show` de uma operação de API registrada mostra o nome do
  comando gerado (ou o apelido) dessa operação.
- **SPEC-002-05** — Um comando ou recurso inexistente gera erro que nomeia o
  que não foi achado e diz como ver os comandos da API, sem enviar nada.
- **SPEC-002-06** — Caminho ou URL de spec no lugar do nome não gera
  comandos; `list`, `show` e `call` seguem aceitando caminho e URL
  (SPEC-001-15).

### Nomes

- **SPEC-002-07** — O nome de toda operação segue a tabela de verbos desta
  spec, a partir das partes literais do caminho.
- **SPEC-002-08** — `bulk-<verbo>` é dado a PUT, PATCH ou DELETE na coleção
  exatamente quando o mesmo método existe no item dessa coleção. No Mealie,
  `PUT /api/recipes`, `PATCH /api/recipes`, `PUT /api/households/cookbooks`,
  `PUT /api/households/shopping/items` e
  `DELETE /api/households/shopping/items` recebem `bulk-*`.
- **SPEC-002-09** — Todo nome gerado (e todo apelido aceito) usa só letras
  minúsculas, dígitos e hífen em cada palavra.
- **SPEC-002-10** — Os nomes não mudam ao reordenar caminhos e métodos no
  documento, nem entre duas execuções sobre a mesma spec.
- **SPEC-002-11** — Nenhum par de operações da mesma API fica com o mesmo
  nome, nem com nomes que só diferem por `-` e `_` (forma MCP da fatia 4).

### Colisões

- **SPEC-002-12** — Na spec do Mealie, as operações que colidem na regra
  básica recebem nomes distintos pelo desempate; hoje são três pares
  (ver Notas de estado: medição).
- **SPEC-002-13** — O desempate só altera os nomes das operações em
  colisão; as demais mantêm o nome da regra básica.
- **SPEC-002-14** — O resultado do desempate é o mesmo em toda execução e
  não depende da ordem das operações no documento.
- **SPEC-002-15** — Um nome que é ao mesmo tempo comando e grupo de outros
  comandos (no Mealie, `recipes create` e `recipes create url ...`) continua
  executável, e os comandos abaixo dele também.

### Apelidos

- **SPEC-002-16** — Sem arquivo de apelidos, a API funciona só com os nomes
  gerados.
- **SPEC-002-17** — Com um apelido para uma operação, o comando roda pelo
  apelido e a ajuda e o `show` mostram o apelido e a operação de origem.
- **SPEC-002-18** — O apelido identifica a operação por `operationId` ou por
  `METHOD /path`; uma entrada que não acha operação na spec é recusada com
  mensagem que aponta a entrada.
- **SPEC-002-19** — Apelido com formato inválido, repetido ou igual ao nome
  de outra operação é recusado com mensagem que aponta a entrada; nenhum
  comando passa a apontar para a operação errada.
- **SPEC-002-20** — `gh openapi api show <nome>` diz se há arquivo de
  apelidos, onde ele fica e quantos apelidos valem.
- **SPEC-002-21** — Remover a API (`api remove`) faz os apelidos dela
  deixarem de valer; atualizar (`api refresh`) mantém os apelidos e avisa os
  que deixaram de achar operação.

### Flags

- **SPEC-002-22** — Todo parâmetro de path, query e header da operação está
  disponível como flag do comando gerado; parâmetro obrigatório ausente é
  recusado com mensagem que nomeia a flag.
- **SPEC-002-23** — Flag que não existe na operação é recusada com mensagem
  que sugere ver a ajuda do comando.
- **SPEC-002-24** — Nenhuma flag gerada esconde uma flag fixa (`-H`,
  `--input`, `-f`, `--server`, `--dry-run`, `--yes`, `--help`); se um
  parâmetro ou campo tiver o mesmo nome, ele continua acessível de forma
  documentada na ajuda.
- **SPEC-002-25** — Parâmetro e campo do corpo com o mesmo nome (no Mealie,
  `slug` em `PUT` e `PATCH /api/recipes/{slug}`) são ambos informáveis, e a
  ajuda diz qual flag vai para onde.
- **SPEC-002-26** — Com `--dry-run`, um comando gerado mostra a mesma
  requisição que `call --dry-run` mostraria para a mesma operação e os
  mesmos valores.
- **SPEC-002-27** — Saída da resposta, código de saída (diferente de zero
  em HTTP >= 400) e regra de envio do token do `gh` são os mesmos de `call`.

### Validação antes do envio

- **SPEC-002-28** — Parâmetro com valor fora do tipo (ex.: texto em inteiro)
  ou fora do `enum` é recusado antes de qualquer requisição, com mensagem
  que nomeia o parâmetro e a regra violada.
- **SPEC-002-29** — Corpo JSON que não confere com o schema da operação
  (campo obrigatório ausente, tipo errado, valor fora do `enum`, outras
  restrições do schema) é recusado antes de qualquer requisição, com
  mensagem que aponta o campo e a regra violada.
- **SPEC-002-30** — A validação vale para o corpo vindo de flags, de `-f` e
  de `--input`, e também com `--dry-run`.
- **SPEC-002-31** — Valores válidos não são alterados pela validação: a
  requisição enviada tem os mesmos valores informados.
- **SPEC-002-32** — Operação cujo corpo só aceita formato diferente de JSON
  tem comando e ajuda, e recusa o envio com mensagem que nomeia o formato,
  sem enviar nada.

### Confirmação ao apagar

- **SPEC-002-33** — Um comando gerado de método DELETE pergunta antes de
  enviar, mostrando `METHOD` e a URL; resposta diferente de sim não envia.
- **SPEC-002-34** — Com `--yes`, o DELETE é enviado sem pergunta.
- **SPEC-002-35** — Sem terminal interativo e sem `--yes`, o DELETE é
  recusado sem enviar, com mensagem que cita `--yes`.
- **SPEC-002-36** — Com `--dry-run`, o DELETE não pergunta e não envia.
- **SPEC-002-37** — Comandos de outros métodos nunca pedem confirmação.

### Compatibilidade

- **SPEC-002-38** — `list`, `show`, `call` e `api` mantêm os critérios da
  SPEC-001, e os testes existentes passam.

### Mealie real

- **SPEC-002-39** — Um teste de ponta a ponta no CI, contra Mealie
  `v3.32.0` registrado pela URL da spec dele, cria, lista, lê, altera e apaga
  (com `--yes`) uma receita só por comandos gerados, autenticando com `-H`.
- **SPEC-002-40** — No mesmo teste, um corpo inválido para criar receita é
  recusado sem requisição (o Mealie não registra a tentativa), e o DELETE
  sem `--yes` e sem terminal é recusado e a receita continua existindo.

## Fora de escopo

- Login e token no chaveiro (fatia 3). Nesta fatia a autenticação do Mealie
  é por `-H "Authorization: ..."`, como em `call`.
- Servidor MCP e tools (fatia 4); aqui só o nome, que a fatia 4 reusa.
- Busca automática de todas as páginas (fatia 5): `page`, `perPage` e
  semelhantes são flags comuns.
- Upload de arquivos e corpo `multipart/form-data` (fatia 6) e corpo
  `application/x-www-form-urlencoded`: só recusados (SPEC-002-32).
- Swagger 2.0 (fatia 7) e login pelo navegador, OAuth2/Entra ID (fatia 8).
- Validar a resposta contra o schema.
- Autocompletar no shell.
- Comandos gerados para spec por caminho ou URL, sem registro.
- Confirmação para operações que apagam por outro método (ex.: POST de
  "remover"): o destrutivo vem só do método, como no briefing.
- Achados da issue #6 (fatia 1), salvo onde tocam um critério desta spec.
- NetBox e desempenho com specs grandes: teste de escala posterior.

## Questões em aberto

**[PRECISA ESCLARECER] Forma do comando.** Palavras separadas
(`gh openapi mealie recipes list`, como os grupos do `gh`) ou um nome só
com hífen (`gh openapi mealie recipes-list`). As palavras separadas dão
ajuda por recurso, mas criam o caso folha-e-grupo (`recipes create`, 1 no
Mealie). O nome único evita esse caso, mas a ajuda vira uma lista de 288.
**Recomendação:** palavras separadas; a tool MCP junta as palavras com `_`
(`recipes_list`).

**[PRECISA ESCLARECER] Prefixo comum dos caminhos.** Os 288 caminhos do
Mealie começam com `/api/`; manter o prefixo põe `api` em todo nome
(`mealie api recipes list`). **Recomendação:** omitir dos nomes o prefixo
literal comum a todos os caminhos da spec, desde que toda operação fique
com ao menos uma palavra de recurso.

**[PRECISA ESCLARECER] GET de coleção sem item.** Pela tabela, todo GET que
não termina em parâmetro é `list`. No Mealie são 47; 36 deles devolvem um
objeto único, não lista (`app about`, `users self`), e virariam
`app about list`. **Recomendação:** `list` quando existe o GET do item
correspondente ou a resposta é lista ou página; senão `get`.

**[PRECISA ESCLARECER] Desempate.** Os três pares do Mealie diferem por um
parâmetro no caminho (ex.: `GET /api/recipes/exports` e
`GET /api/recipes/{slug}/exports`). Alternativas: sufixo numérico pela
ordem do caminho (instável quando a spec ganha operação); `operationId`
(longo); nome do parâmetro. **Recomendação:** a operação com menos
parâmetros de caminho fica com o nome; a outra ganha `-by-<parâmetro>` no
verbo (`recipes exports list-by-slug`); se ainda colidir, ordem
alfabética de `METHOD /path` com sufixo numérico.

**[PRECISA ESCLARECER] Apelido substitui ou acrescenta.** Se acrescenta, a
operação tem dois nomes na CLI e a fatia 4 precisa escolher um para a tool
MCP. **Recomendação:** substitui: o nome gerado deixa de valer e o apelido
vale na CLI e, na fatia 4, no MCP (um nome por operação).

**[PRECISA ESCLARECER] Nome das flags.** O Mealie mistura `perPage`,
`orderBy` e `item_id`, `group_slug`. **Recomendação:** flags em minúsculas
com hífen (`--per-page`, `--item-id`), com o nome original na ajuda;
parâmetro e campo do corpo com o mesmo nome (SPEC-002-25): o parâmetro fica
com a flag e o campo vai por `-f`.

**[PRECISA ESCLARECER] Campos do corpo como flags.** Os 103 corpos JSON do
Mealie têm 456 campos de primeiro nível, 192 deles objeto, lista ou
composição; 11 corpos não são objeto (ex.: lista). **Recomendação:** só os
campos escalares de primeiro nível viram flags; o resto vai por `-f` ou
`--input`.

**[PRECISA ESCLARECER] `call` valida e confirma DELETE.** O briefing diz
que parâmetros e corpo são validados e que a CLI confirma ao apagar, e
`call` é CLI; aplicar muda o comportamento atual de `call`.
**Recomendação:** sim, `call` passa a validar e a pedir confirmação no
DELETE, com a mesma regra e o mesmo `--yes` (regras num lugar só).

**[PRECISA ESCLARECER] Desvio da validação.** Uma spec com schema errado
impediria uma chamada legítima sem saída. **Recomendação:** sem desvio
nesta fatia; reavaliar no teste de escala com NetBox.

## Notas de estado

Rascunho; nada implementado.

**Medição (2026-12-05, `produto`).** Spec pública de `demo.mealie.io`
(`openapi: 3.1.0`, `info.version: nightly`, não a `v3.32.0` fixada no CI),
baixada para pasta temporária e analisada por script fora do repo, com a
regra de nomes desta spec, sem o prefixo `/api` e com GET de coleção
sempre `list`:

- 288 operações em 200 caminhos (128 GET, 85 POST, 39 PUT, 33 DELETE,
  3 PATCH); todas com `operationId`; todos os caminhos começam com `/api/`.
- 285 nomes distintos; 3 colisões, 6 operações:
  `POST /api/groups/ai-providers/providers/test` e
  `.../providers/{provider_id}/test`;
  `POST /api/households/shopping/lists/{item_id}/recipe` e
  `.../recipe/{recipe_id}`; `GET /api/recipes/exports` e
  `GET /api/recipes/{slug}/exports`.
- 5 `bulk-*` (listados em SPEC-002-08); 5 POST em caminho que termina em
  parâmetro (ex.: `POST /api/users/{id}/favorites/{slug}`), que ficam
  `create`.
- 1 caso folha-e-grupo: `recipes create`.
- 1 parte de caminho fora de `[a-z0-9-]`: `validate.txt`.
- 47 GET de coleção sem GET de item: 8 devolvem lista, 3 paginados, 36
  objeto único.
- Parâmetros: 302 query, 268 header (todos `accept-language`), 165 path;
  67 nomes, 16 em camelCase. Nenhum coincide com flag fixa; existem
  `token` (query) e `force` (query) em uma operação cada.
- Corpo: 114 operações; 103 JSON, 10 `multipart/form-data`,
  1 `application/x-www-form-urlencoded`.

Não verificado: a mesma medição na `v3.32.0` (os números podem diferir da
`nightly`); NetBox.
