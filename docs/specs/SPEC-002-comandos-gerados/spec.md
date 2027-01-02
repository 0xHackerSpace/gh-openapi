---
id: SPEC-002
titulo: Comandos e flags gerados da especificação, com apelidos
status: implementada
verificacao: automatizada
origem: fluxo
criado_em: 2026-12-05
atualizado_em: 2026-12-31
implementado_por:
  - internal/catalog/names.go
  - internal/catalog/catalog.go
  - internal/catalog/aliases.go
  - internal/invoke/invoke.go
  - internal/invoke/token.go
  - internal/spec/spec.go
  - internal/registry/registry.go
  - cmd/generated.go
  - cmd/call.go
  - cmd/api.go
  - cmd/cmd.go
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
antes do envio e confirmação antes de apagar. Validação e confirmação valem
também para `call`, para que as regras da CLI fiquem num lugar só. A regra
de nomes desta fatia é a mesma que a fatia 4 usa para as tools MCP (o mesmo
nome com `_`), por isso o nome é tratado aqui como contrato estável.

Alternativas descartadas, por decisão já tomada no briefing: gerar código
por API; usar o `operationId` como nome do comando. Também descartados:
gerar comandos para spec passada por caminho ou URL (sem registro não há
onde pendurar apelidos nem, na fatia 3, a credencial); um nome único com
hífen por operação (`recipes-list`), porque a ajuda viraria uma lista de 288
comandos sem agrupamento por recurso.

## Comportamento esperado

**Invocação.** Os comandos de uma API registrada ficam sob o nome dela, em
palavras separadas: `gh openapi <api> <recurso...> <verbo> [flags]` (ex.:
`gh openapi mealie recipes list`). Um nome registrado não colide com os
comandos fixos da extensão (SPEC-001-09). A pessoa descobre os comandos pela
ajuda: a da API lista os recursos, a de um recurso lista os verbos, e a de
um comando mostra a operação de origem (`METHOD /path`), o resumo da spec e
as flags. Na fatia 4, a tool MCP é o mesmo nome com as palavras unidas por
`_` (ex.: `recipes_list`).

**Nomes.** O nome de cada operação vem das partes literais do caminho (sem
os parâmetros `{...}`), seguidas de um verbo determinado pelo método e pelo
tipo de alvo. O prefixo literal comum a todos os caminhos da spec (no
Mealie, `/api`) não entra nos nomes, desde que toda operação fique com ao
menos uma palavra de recurso.

| Método | Alvo | Verbo |
|---|---|---|
| GET | item (caminho termina em parâmetro) | `get` |
| GET | coleção com GET do item correspondente, ou cuja resposta é lista ou página | `list` |
| GET | outro caminho que não termina em parâmetro (objeto único) | `get` |
| POST | qualquer | `create` |
| PUT | item | `update` |
| PATCH | item | `patch` |
| DELETE | item | `delete` |
| PUT, PATCH, DELETE | coleção, quando o mesmo método existe no item dela | `bulk-update`, `bulk-patch`, `bulk-delete` |
| PUT, PATCH, DELETE | fora de item, sem o mesmo método no item (ex.: `foods merge update`) | `update`, `patch`, `delete` |

Nomes usam só letras minúsculas, dígitos e hífen; partes do caminho com
outros caracteres (ex.: `validate.txt` no Mealie) são normalizadas da mesma
forma sempre. O nome de uma operação depende só da spec registrada: não
muda com a ordem das operações no documento nem entre execuções.

**Colisões.** Quando duas ou mais operações chegam ao mesmo nome, a de menos
parâmetros de caminho fica com o nome, e cada outra recebe
`-by-<parâmetro>` no verbo, com o nome do parâmetro de caminho que a
distingue (ex.: `GET /api/recipes/{slug}/exports` vira
`recipes exports get-by-slug`). Se ainda houver colisão, as operações
empatadas são ordenadas alfabeticamente por `METHOD /path`, e a partir da
segunda recebem sufixo numérico. A ajuda e o `show` dizem qual nome cada
operação recebeu.

**Apelidos.** Cada API registrada pode ter um arquivo opcional de
apelidos, editado pela pessoa, que dá outro nome a uma operação. O
apelido identifica a operação de forma que não dependa do nome gerado
(pelo `operationId` ou por `METHOD /path`, como `show` e `call` já
aceitam). O apelido **substitui** o nome gerado: o nome gerado deixa de
valer, e o apelido vale na CLI e, na fatia 4, no MCP (um nome por operação).
Um apelido inválido, duplicado ou que colide com outro nome é recusado com
mensagem que aponta a entrada. Sem o arquivo, valem os nomes gerados.

**Flags.** Cada parâmetro de path, query e header da operação vira uma
flag do comando, em minúsculas com hífen (`perPage` vira `--per-page`,
`item_id` vira `--item-id`), com o nome original, o tipo, a
obrigatoriedade, os valores permitidos (`enum`) e a descrição da spec na
ajuda. Os campos escalares de primeiro nível do corpo JSON também viram
flags (inclusive os que aceitam escalar ou `null`); campos objeto, lista ou
outra composição, e corpos que não são objeto, vêm
por `-f chave=valor` ou `--input`. Quando um parâmetro e um campo do corpo
têm o mesmo nome, o parâmetro fica com a flag e o campo vai por `-f`. Os
comandos gerados aceitam as mesmas flags fixas de `call` que valem para
qualquer operação (`-H`, `--input`, `-f`, `--server`, `--dry-run`), com o
mesmo significado. Saída, código de saída e regra de envio do token do `gh`
são os de `call` (PR #7, SPEC-001-30).
_Emenda (SPEC-012, aprovação da SPEC-012, 2026-12-29): parâmetro de path
lista é informado repetindo a flag (ou o `-p`), um item por vez, e
parâmetro de path objeto, por objeto JSON no valor da flag ou do `-p`,
também na 3.x; o valor vai no `style` e no `explode` declarados._
_Emenda (SPEC-018, 2026-12-30): parâmetro de query objeto também é informado
por objeto JSON no valor da flag ou do `-p`, enviado no `style` e no
`explode` declarados; repetir a flag ou o `-p` dele é recusado
(SPEC-018-13 e 14)._
_Emenda (SPEC-019, 2026-12-30): parâmetro de query com `allowEmptyValue`
(estilo `form` ou ausente) pode ser informado vazio por `--nome=` ou
`-p nome=` (booleano só assim; `--nome ""` em booleano segue erro) e vai como
`nome=`; a ajuda diz como (SPEC-019-15 a 18)._
_Emenda (issue #80, 2026-12-30): os campos escalares de primeiro nível do
corpo `application/x-www-form-urlencoded` viram flags como os do corpo JSON
(SPEC-017-05). (Autorizado pelo Ian em 2026-12-30, issue #80.)_
_Emenda (issue #125, 2027-01-01): parâmetros de path, query e header com o
mesmo nome e `in` diferente (homônimos) ganham cada um a flag
`--<in>-<nome>` (`--query-x`, `--header-x`); se ela repetir uma flag fixa,
de outro parâmetro ou de campo, o homônimo fica sem flag e vai por `-p`
qualificado. `-p <in>:<nome>=valor` (`path`, `query` ou `header`) vale em
qualquer operação e no `call`; um parâmetro com o nome literal vence.
`-p nome=valor` com nome de dois ou mais homônimos é recusado (SPEC-026,
decisões 1 a 3). (Autorizado pelo Ian em 2027-01-01, issue #125.)_
_Emenda (issue #131, 2027-01-02): parâmetro de header chamado `Accept`,
`Content-Type` ou `Authorization` (em qualquer caixa) não vira flag nem
aceita `-p`, e a ajuda o lista como ignorado; dois parâmetros de header cujos
nomes só diferem na caixa são um header só, com uma flag (SPEC-029).
(Autorizado pelo Ian em 2027-01-02, issue #131.)_

**Validação antes do envio** (decisão do briefing). Antes de qualquer
requisição de um comando gerado ou de `call`, inclusive em `--dry-run`, os
parâmetros e o corpo JSON são conferidos contra o schema da operação:
obrigatórios presentes, tipo, `enum` e as restrições do schema. Se algo não
confere, nada é enviado e a mensagem diz qual parâmetro ou campo falhou e
por quê. Não há como pular a validação nesta fatia. Um `pattern` que o
regexp do Go (RE2) não compila (ex.: lookahead) é a única regra ignorada:
esse pattern não recusa valor, um aviso diz que o formato não foi
conferido, e o resto da validação continua (decisão do Ian, 2026-12-05).
_Emenda (SPEC-019, 2026-12-30): o vazio de parâmetro de query com
`allowEmptyValue` não é conferido contra o schema; com `allowReserved`, o
valor é validado como o servidor o lê (`a%2Fb` como `a/b`) (SPEC-019-10 e
20)._

**Confirmação ao apagar** (decisão do briefing). Um comando gerado de
método DELETE (`delete`, `bulk-delete`) e `call` de uma operação DELETE
pedem confirmação no terminal antes de enviar; `--yes` pula a pergunta. Sem
terminal interativo e sem `--yes`, recusam sem enviar. `--dry-run` não
pergunta e não envia. Isso muda o `call` atual, que envia DELETE sem
perguntar.

**Corpo que não é JSON.** Operações cujo corpo só aceita outro formato
(no Mealie: 10 `multipart/form-data` e 1 `application/x-www-form-urlencoded`,
o login em `/api/auth/token`) têm comando e ajuda, mas recusam o envio com
mensagem que diz o formato não suportado, sem enviar nada. Exceção (decisão
do Ian, 2026-12-05): GET e DELETE cujo corpo não JSON é opcional são
enviados sem corpo quando nenhum corpo é informado (o DELETE continua
pedindo confirmação). Corpo não JSON obrigatório, POST, PUT e PATCH só não
JSON e qualquer corpo informado para operação só não JSON seguem
recusados, até a fatia 6.
_Emenda (issue #80, 2026-12-30): o corpo `application/x-www-form-urlencoded`
com schema objeto ou sem schema é enviado (SPEC-017); a recusa segue para os
demais formatos e para urlencoded com schema que não é objeto. (Autorizado
pelo Ian em 2026-12-30, issue #80.)_

## Critérios de aceitação

### Invocação e ajuda

- **SPEC-002-01** — Com uma API registrada, toda operação da spec registrada
  é executável por um comando gerado sob o nome da API, sem `call`.
- **SPEC-002-02** — Os comandos gerados vêm da spec gravada no registro
  (SPEC-001-17); nenhum arquivo de código ou de comandos por API é criado
  ao registrar ou ao usar.
- **SPEC-002-03** — A ajuda da API lista os recursos; a de um recurso lista
  os comandos dele; a de um comando mostra `METHOD /path`, o resumo da
  operação e cada flag com nome original, tipo, obrigatoriedade, `enum` e
  descrição da spec (desde a SPEC-010: restrições em forma curta e só a
  primeira linha da descrição, cortada em 80 caracteres).
  _Emenda (issue #88, 2026-12-29): a ajuda do comando e a listagem do recurso
  mostram a marca de deprecated (SPEC-014-04, 05). (Autorizado pelo Ian em
  2026-12-29, issue #88.)_
- **SPEC-002-04** — `show` de uma operação de API registrada mostra o nome do
  comando gerado (ou o apelido) dessa operação.
- **SPEC-002-05** — Um comando ou recurso inexistente gera erro que nomeia o
  que não foi achado e diz como ver os comandos da API, sem enviar nada.
- **SPEC-002-06** — Caminho ou URL de spec no lugar do nome não gera
  comandos; `list`, `show` e `call` seguem aceitando caminho e URL
  (SPEC-001-15).
- **SPEC-002-41** — O comando gerado tem a forma
  `gh openapi <api> <recurso...> <verbo>`, em palavras separadas (ex.:
  `gh openapi mealie recipes list` executa `GET /api/recipes`).

### Nomes

- **SPEC-002-07** — O nome de toda operação segue a tabela de verbos desta
  spec, a partir das partes literais do caminho.
  _Emenda (SPEC-004-29, decisão 4 da SPEC-004, 2026-12-08): a parte
  literal de um segmento com parte literal e parâmetro também entra no
  nome (`/report-{year}` dá `report`; `/files/{name}.json` dá `json`).
  Antes, o segmento inteiro era descartado. Nomes sem segmento misto não
  mudam._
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
  nome, nem com nomes que só diferem por `-`, `_` e espaço (forma MCP da
  fatia 4).
- **SPEC-002-42** — O prefixo literal comum a todos os caminhos não aparece
  nos nomes quando toda operação mantém ao menos uma palavra de recurso; no
  Mealie, nenhum nome começa por `api`.
- **SPEC-002-43** — Um GET em caminho que não termina em parâmetro é `list`
  se existe o GET do item correspondente ou se a resposta é lista ou
  página; senão é `get`. No Mealie, `GET /api/app/about` é `app about get` e
  `GET /api/recipes` é `recipes list`.

### Colisões

- **SPEC-002-12** — Na spec do Mealie, as operações que colidem na regra
  básica recebem nomes distintos pelo desempate (ver Notas de estado:
  medição).
- **SPEC-002-13** — O desempate só altera os nomes das operações em
  colisão; as demais mantêm o nome da regra básica.
- **SPEC-002-14** — O resultado do desempate é o mesmo em toda execução e
  não depende da ordem das operações no documento.
- **SPEC-002-15** — Um nome que é ao mesmo tempo comando e grupo de outros
  comandos (no Mealie, `recipes create` e `recipes create url ...`) continua
  executável, e os comandos abaixo dele também.
- **SPEC-002-44** — Em colisão, a operação com menos parâmetros de caminho
  fica com o nome, e cada outra recebe `-by-<parâmetro>` no verbo (no
  Mealie, `GET /api/recipes/exports` é `recipes exports get` e
  `GET /api/recipes/{slug}/exports` é `recipes exports get-by-slug`).
- **SPEC-002-45** — Se ainda houver colisão depois de `-by-<parâmetro>`, as
  operações empatadas, em ordem alfabética de `METHOD /path`, recebem
  sufixo numérico a partir da segunda.

### Apelidos

- **SPEC-002-16** — Sem arquivo de apelidos, a API funciona só com os nomes
  gerados.
- **SPEC-002-17** — Com um apelido para uma operação, o comando roda pelo
  apelido, o nome gerado dessa operação deixa de ser aceito, e a ajuda e o
  `show` mostram o apelido e a operação de origem.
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
  recusado com mensagem que nomeia a flag. Única exceção, desde a SPEC-003
  (decisão do Ian, 2026-12-07): o parâmetro de header no lugar da
  credencial não vira flag (SPEC-003-36); o `-H` cobre o uso manual.
  _Emenda (SPEC-012, 2026-12-29): parâmetro de path lista é informado pela
  flag repetida e parâmetro de path objeto, por objeto JSON no valor da flag
  (SPEC-012-09 e 10)._
  _Emenda (SPEC-018, 2026-12-30): parâmetro de query objeto é informado por
  objeto JSON no valor da flag ou do `-p`, como o de path (SPEC-018-13)._
  _Emenda (issue #103, 2026-12-30): a linha de autenticação da ajuda
  (nascida na SPEC-003-36) nomeia todos os esquemas de cada requisito da
  operação, os que vão juntos unidos por `+` e as alternativas em linhas
  separadas (SPEC-016-27). (Autorizado pelo Ian em 2026-12-30, issue #103.)_
- **SPEC-002-23** — Flag que não existe na operação é recusada com mensagem
  que sugere ver a ajuda do comando.
- **SPEC-002-24** — Nenhuma flag gerada esconde uma flag fixa (`-H`,
  `--input`, `-f`, `--server`, `--dry-run`, `--yes`, `--help`); se um
  parâmetro ou campo tiver o mesmo nome, ele continua acessível de forma
  documentada na ajuda.
  _Emenda (issue #93, 2026-12-29): `--server-var` e `--server-item` também são
  flags fixas (SPEC-011-26). (Autorizado pelo Ian em 2026-12-29, issue #93.)_
- **SPEC-002-25** — Quando parâmetro e campo do corpo têm o mesmo nome (no
  Mealie, `slug` em `PUT` e `PATCH /api/recipes/{slug}`), a flag é do
  parâmetro e o campo é informável por `-f`; a ajuda diz isso.
- **SPEC-002-26** — Com `--dry-run`, um comando gerado mostra a mesma
  requisição que `call --dry-run` mostraria para a mesma operação e os
  mesmos valores.
- **SPEC-002-27** — Saída da resposta, código de saída (diferente de zero
  em HTTP >= 400) e regra de envio do token do `gh` são os mesmos de `call`.
- **SPEC-002-46** — Os nomes de flag são o nome do parâmetro ou campo em
  minúsculas com hífen (no Mealie, `perPage` é `--per-page` e `item_id` é
  `--item-id`).
- **SPEC-002-47** — Os campos escalares de primeiro nível do corpo JSON são
  flags do comando; um campo que aceita um escalar ou `null` (ex.:
  `string|null`) conta como escalar. Campos objeto, lista ou outra
  composição, campos `readOnly` (SPEC-010) e corpos que não são objeto, são
  informáveis por `-f` ou `--input`.
  _Emenda (issue #80, 2026-12-30): vale também para os campos do corpo
  urlencoded (SPEC-017-05). (Autorizado pelo Ian em 2026-12-30, issue #80.)_

### Validação antes do envio

- **SPEC-002-28** — Parâmetro com valor fora do tipo (ex.: texto em inteiro)
  ou fora do `enum` é recusado antes de qualquer requisição, com mensagem
  que nomeia o parâmetro e a regra violada.
- **SPEC-002-29** — Corpo JSON que não confere com o schema da operação
  (campo obrigatório ausente, tipo errado, valor fora do `enum`, outras
  restrições do schema) é recusado antes de qualquer requisição, com
  mensagem que aponta o campo e a regra violada. Um `pattern` que o regexp
  do Go não compila não recusa valor e gera aviso (vale também para
  parâmetros, SPEC-002-28).
  _Emenda (issue #99, 2026-12-30): em união discriminada do corpo JSON, o
  erro aponta a variante indicada pelo valor da propriedade, ou lista os
  valores reconhecidos (SPEC-015); vale também para `call` (SPEC-002-48).
  (Autorizado pelo Ian em 2026-12-30, issue #99.)_
  _Emenda (issue #80, 2026-12-30): vale também para o corpo urlencoded,
  validado como objeto antes de virar texto (SPEC-017-10). (Autorizado pelo
  Ian em 2026-12-30, issue #80.)_
- **SPEC-002-30** — A validação vale para o corpo vindo de flags, de `-f` e
  de `--input`, e também com `--dry-run`.
  _Emenda (issue #80, 2026-12-30): vale também para o corpo urlencoded,
  validado como objeto antes de virar texto (SPEC-017-10). (Autorizado pelo
  Ian em 2026-12-30, issue #80.)_
- **SPEC-002-31** — Valores válidos não são alterados pela validação: a
  requisição enviada tem os mesmos valores informados.
  _Emenda (SPEC-019, 2026-12-30): com `allowReserved`, o valor informado não
  muda; muda a forma na URL (reservados literais, SPEC-019-02 a 09)._
- **SPEC-002-32** — Operação cujo corpo só aceita formato diferente de JSON
  tem comando e ajuda, e recusa o envio com mensagem que nomeia o formato,
  sem enviar nada. Exceção: GET e DELETE com corpo não JSON opcional, sem
  corpo informado, são enviados sem corpo (no comando gerado e em `call`).
  _Emenda (SPEC-006-04, decisões 4 a 6 da SPEC-006, 2026-12-08): operação
  de upload (`multipart/form-data`, ou corpo inteiro arquivo, como
  `application/octet-stream` e `image/*`) deixa de ser recusada e envia
  pelas regras da SPEC-006; `text/json` conta como JSON, e `*/*` e
  `application/*` são JSON ou arquivo pelo schema. A recusa continua para
  os outros formatos, como `application/x-www-form-urlencoded`._
  _Emenda (issue #80, 2026-12-30): o corpo `application/x-www-form-urlencoded`
  com schema objeto ou sem schema é enviado (SPEC-017); a recusa segue para os
  demais formatos e para urlencoded com schema que não é objeto. (Autorizado
  pelo Ian em 2026-12-30, issue #80.)_
  _Emenda (issue #117, 2026-12-30): operação Swagger 2.0 com `formData` e
  `consumes` só `application/xml` (ou outro tipo que não é de formulário)
  deixa de ser recusada e sai como formulário, pelo padrão (SPEC-021-05).
  (Autorizado pelo Ian em 2026-12-30, issue #117.)_
  _Emenda (issue #124, 2026-12-31): operação Swagger 2.0 com `in: body`,
  `consumes: []` na operação e `consumes` global só não JSON deixa de ser
  recusada: o corpo sai `application/json` (SPEC-024-01).
  (Autorizado pelo Ian em 2026-12-31, issue #124.)_
- **SPEC-002-48** — `call` aplica a mesma validação de SPEC-002-28 a 30, com
  o mesmo resultado que o comando gerado da mesma operação.
- **SPEC-002-49** — Não existe flag nem configuração que pule a validação.

### Confirmação ao apagar

- **SPEC-002-33** — Um comando gerado de método DELETE, e `call` de uma
  operação DELETE, perguntam antes de enviar, mostrando `METHOD` e a URL;
  resposta diferente de sim não envia.
- **SPEC-002-34** — Com `--yes`, o DELETE é enviado sem pergunta, no comando
  gerado e em `call`.
- **SPEC-002-35** — Sem terminal interativo e sem `--yes`, o DELETE é
  recusado sem enviar, com mensagem que cita `--yes`, no comando gerado e
  em `call`.
- **SPEC-002-36** — Com `--dry-run`, o DELETE não pergunta e não envia.
- **SPEC-002-37** — Comandos gerados e `call` de outros métodos nunca pedem
  confirmação.

### Compatibilidade

- **SPEC-002-38** — `list`, `show`, `call` e `api` mantêm os critérios da
  SPEC-001, e os testes existentes passam. Em `call`, as únicas mudanças de
  comportamento são a validação (SPEC-002-48) e a confirmação do DELETE
  (SPEC-002-33 a 35); teste existente que envie DELETE ou dados inválidos
  por `call` é ajustado a elas.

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
- Pular a validação (flag ou configuração): reavaliar no teste de escala
  com NetBox.
- Apelido que acrescenta um segundo nome à operação: o apelido substitui.
- Nome único com hífen por operação (`recipes-list`) como forma do comando.
- Validar a resposta contra o schema.
- Autocompletar no shell.
- Comandos gerados para spec por caminho ou URL, sem registro.
- Confirmação para operações que apagam por outro método (ex.: POST de
  "remover"): o destrutivo vem só do método, como no briefing.
- Achados da issue #6 (fatia 1), salvo onde tocam um critério desta spec.
- NetBox e desempenho com specs grandes: teste de escala posterior.

## Questões em aberto

Nenhuma. As nove dúvidas do rascunho foram decididas em 2026-12-05: o Ian
aprovou as recomendações sem mudanças, ciente de que a confirmação do
DELETE e a validação mudam o `call` atual (SPEC-002-41 a 49 e os ajustes em
11, 17, 25, 33 a 35, 37 e 38). Depois, no plano, o Ian decidiu que campo
`string|null` conta como escalar e vira flag (SPEC-002-47), e que PUT, PATCH
ou DELETE fora de item, sem o mesmo método no item, recebe o verbo simples
(tabela de verbos).

## Notas de estado

**Implementação (2026-12-05, `implementador`, ramo `docs/spec-fatia-2`):
parcial.** Exercitado por teste unitário (`go test ./...`, fixture
`testdata/nomes.yaml`): 01 a 38 e 41 a 49 (12, 42, 43 e 44 nas formas
reproduzidas na fixture; 33 com terminal simulado). SPEC-002-04 e o `show`
de 17 entraram com a exceção registrada em SPEC-001-13 (decisão do Ian,
opção A).

Retrabalhos da revisão: pattern fora do RE2 não recusa valor (aviso no
stderr); campo `readOnly` obrigatório omitido não bloqueia em 3.1; header
array vai como `a,b`; palavra de apelido começa por letra ou dígito;
inteiro `+5` ou `007` nomeia a flag; segmento `.` ou `..` montado a partir
de parâmetro de caminho é recusado; texto da spec sai sem caracteres de
controle (ajuda, `list`, `show`, `api add/list/show`, erro de validação,
headers do `--dry-run`); `--x=false` na ajuda; parâmetro do path item
redefinido pela operação vai uma vez; `application/json; charset=utf-8`
conta como JSON; GET e DELETE com corpo não JSON opcional e sem corpo são
enviados (SPEC-002-32, decisão do Ian), e a ajuda deles diz isso em vez de
"recusa o envio"; parâmetro opcional não informado não bloqueia a
validação, mesmo com style que a biblioteca não decodifica (deepObject em
array, o `expand` do Stripe; fixture `testdata/deepobject.yaml`), e
obrigatório ausente e parâmetros informados seguem validados como antes
(commit `5ed434a`). Header da spec enviado só por `-H` conta como
informado e é validado, no `call` e no comando gerado (nome sem caixa;
com `-H` repetido vale o último; o erro nomeia `-H <nome>`): antes,
opcional inválido via `-H` passava. Query embutida no caminho do `call`
não acha operação, então não abre o mesmo buraco.

**Matriz com specs reais (2026-12-05):** `invoke.Prepare` sem rede sobre
Mealie, NetBox, Stripe e Immich, comparando `4fe5706`, `4811a10` e esta
versão (parâmetros de path, query e header por `-p` e `-H`, válidos,
inválidos e ausentes, e corpo). Sem regressão; o único caso que mudou é
o header opcional inválido via `-H` (Immich), que volta a ser recusado.

**CI (2026-12-05, commit `11f7d2c`, run 47484094003):** `test` e `e2e`
verdes contra Mealie `v3.32.0`, incluindo `TestComandosGeradosNoMealie`
(SPEC-002-39 e 40 e as asserções de nome na spec real). O CI de
`4811a10` (run 47484738082) também passou.

**SPEC-002-33 em terminal real (2026-12-08):** a pergunta do DELETE foi
testada num pty real contra o Mealie `v3.32.0`, com `n` (nada enviado) e
`s` (enviado). Era o único item que mantinha o status `parcial`; a spec
passa a `implementada`.

Limites conhecidos (a lista da issue #10 não foi lida aqui: o
`implementador` trabalha sem acesso ao GitHub; conferir contra ela):

- Parâmetro informado com style que a `kin-openapi` não decodifica (ex.:
  deepObject em array) segue recusado: o suporte não foi ampliado.
  Parâmetro deepObject obrigatório (Stripe: `scope`, `filter`) também
  não tem como ser enviado.
  _Emenda (SPEC-018, 2026-12-30): o limite passa a valer só para lista em
  `deepObject` (SPEC-018-07 e 22); objeto em `deepObject` é enviado._
- Parâmetro de query com tipo `["array", "null"]` (Immich `tagIds`) é
  recusado mesmo com valor válido ("schema has non primitive type null",
  da `kin-openapi`).
- Pattern não RE2 sob `not` ou `oneOf`: o pattern trocado aceita tudo, e
  isso ainda pode recusar um valor válido (`shortcut:` em
  `internal/invoke/invoke.go`).
- O aviso de pattern sai uma vez por processo e por pattern: a
  `kin-openapi` guarda o pattern compilado num cache global; num processo
  longo (MCP, fatia 4) ele não se repete.
- `readOnly` ausente é ignorado só quando o campo é achado por
  `properties` e `items` a partir do schema do corpo; sob `allOf`,
  `anyOf` ou `oneOf` o validador 2020-12 ainda o exige.
- Mensagens de validação vêm da `kin-openapi` (frases em inglês, formato
  diferente entre 3.0 e 2020-12); os testes conferem campo e regra.
  _Emenda (issue #99, 2026-12-30): exceção em união discriminada do corpo
  JSON: a variante indicada e os valores reconhecidos vêm da extensão, e as
  regras de cada campo seguem vindo da biblioteca (SPEC-015).
  (Autorizado pelo Ian em 2026-12-30, issue #99.)_
- "Página" é objeto com `items` array; APIs com `results` ou `data` dão
  `get` em vez de `list`.
- Operações HEAD, OPTIONS e TRACE usam o método como verbo.
- Cada comando abre o instantâneo e monta o catálogo; desempenho com specs
  grandes (NetBox) não medido.

**Medição (2026-12-05, `produto`).** Spec pública de `demo.mealie.io`
(`openapi: 3.1.0`, `info.version: nightly`, não a `v3.32.0` fixada no CI),
baixada para pasta temporária e analisada por script fora do repo, com a
regra de nomes do rascunho: sem o prefixo `/api` e com GET de coleção
sempre `list` (antes da regra de SPEC-002-43 e do desempate):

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
  objeto único (estes viram `get` por SPEC-002-43).
- Parâmetros: 302 query, 268 header (todos `accept-language`), 165 path;
  67 nomes, 16 em camelCase. Nenhum coincide com flag fixa; existem
  `token` (query) e `force` (query) em uma operação cada.
- Corpo: 114 operações; 103 JSON, 10 `multipart/form-data`,
  1 `application/x-www-form-urlencoded`. Nos 103 JSON, 456 campos de
  primeiro nível, 192 objeto, lista ou composição; 11 corpos não são objeto.

Remedido com a regra final de SPEC-002-43 (antes do desempate): continuam
285 nomes, as mesmas 3 colisões e o mesmo caso folha-e-grupo; o par de
`exports` passa a colidir em `recipes exports get`.

Não verificado: a mesma medição na `v3.32.0` (os números podem diferir da
`nightly`); NetBox.
