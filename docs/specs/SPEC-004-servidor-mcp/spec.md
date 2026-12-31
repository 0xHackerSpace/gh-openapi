---
id: SPEC-004
titulo: Servidor MCP com todas as operações como tools
status: parcial
verificacao: automatizada
origem: fluxo
criado_em: 2026-12-08
atualizado_em: 2026-12-30
implementado_por:
  - internal/mcpserver/server.go
  - internal/mcpserver/schema.go
  - cmd/mcp.go
  - cmd/cmd.go
  - cmd/api.go
  - cmd/call.go
  - cmd/generated.go
  - cmd/show.go
  - internal/catalog/catalog.go
  - internal/catalog/names.go
  - internal/invoke/invoke.go
  - internal/invoke/auth.go
  - internal/spec/spec.go
  - internal/registry/registry.go
  - e2e/mcp_test.go
---

# SPEC-004 — Servidor MCP com todas as operações como tools

## Intenção

Depois das SPEC-001 a 003, uma pessoa registra o Mealie, faz login uma vez
e usa comandos gerados no terminal. Falta a outra metade do produto
(`CLAUDE.md`, Produto): um agente usar a mesma API registrada, com os
mesmos nomes, a mesma validação e a mesma credencial, sem que ninguém
escreva código por API nem cole o token na configuração do agente.

Esta fatia faz a extensão servir, ela mesma, um servidor MCP em que cada
operação da API registrada é uma tool. Com ela fecha o fluxo do Mealie de
ponta a ponta: registrar, logar, criar, listar, alterar e apagar receitas
pelo terminal, e um agente montar o cardápio da semana pelo MCP, com o
resultado visível na tela do Mealie.

Decisões já tomadas, que esta spec só aplica (`CLAUDE.md`, Decisões):
todas as operações viram tools e o filtro é do cliente; a tool usa o nome
do comando com `_`; `readOnlyHint` e `destructiveHint` vêm do método; o
token só vai para o host da API e nunca é parâmetro de tool; parâmetros e
corpo são validados antes do envio; apagar no MCP fica só com a anotação;
SDK oficial `github.com/modelcontextprotocol/go-sdk`, sem
`evcc-io/openapi-mcp` nem geradores.

Alternativas descartadas: um processo MCP separado ou gerado por API (a
regra ficaria em dois lugares); filtrar tools no servidor (decisão:
o filtro é do cliente); pedir confirmação ao agente antes de DELETE
(decisão: só a anotação).

A fatia também fecha os itens da issue #10 anotados para a fatia 4, porque
eles mudam o que um agente recebe ou consegue enviar (ver "Itens da issue
#10").

## Comportamento esperado

**Servir.** A pessoa inicia o servidor MCP de uma API registrada pelo nome,
por um comando da própria extensão, e o configura no cliente MCP (ex.:
Claude Code) como servidor local, falando pela entrada e saída padrão. O
servidor serve até o cliente fechar a conexão. Só API registrada é servida:
caminho ou URL de spec não. Na saída padrão só passam mensagens do
protocolo; avisos e diagnósticos vão para o stderr. Cada processo serve uma
só API, pelo nome (`gh openapi mcp <api>`), com as tools sem prefixo; várias
APIs são várias entradas no cliente (decisão 1).

**Tools.** Cada operação da spec registrada é exatamente uma tool, inclusive
as que esta versão ainda recusa enviar (corpo não JSON, SPEC-002-32), que
existem e explicam a recusa. O nome da tool é o nome do comando gerado (ou
do apelido, SPEC-002-17) com as palavras unidas por `_` e `-` trocado por
`_` (ex.: `recipes_list`, `recipes_exports_get_by_slug`). A descrição traz
`METHOD /path`, o resumo e a descrição da operação na spec. O schema de
entrada descreve o que a operação aceita: cada parâmetro de path, query e
header, com tipo, obrigatoriedade, `enum` e descrição, e o corpo JSON como
dado estruturado segundo o schema da spec, não como texto. O parâmetro no
lugar da credencial não aparece (SPEC-003-36). Não há entrada para
credencial, header livre, endereço do servidor, `--dry-run`, `--yes` nem
para pular a validação.
_Emenda (SPEC-012, aprovação da SPEC-012, 2026-12-29): a tool aceita array e
objeto em parâmetro de path conforme o schema, enviados no `style`
declarado; objeto em qualquer outro parâmetro continua recusado._
_Emenda (SPEC-018, 2026-12-30): a tool aceita objeto em parâmetro de query
conforme o schema, enviado no `style` declarado; objeto em header continua
recusado._
_Emenda (SPEC-019, 2026-12-30): parâmetro de query com `allowEmptyValue`
aceita `""` (e `[""]` em lista) em qualquer tipo, e vai como `nome=`
(SPEC-019-25)._

**Anotações.** GET, HEAD e OPTIONS são só leitura. DELETE, PUT e PATCH são
destrutivos (alteram o que existe); POST não (decisão 2). As anotações são
as mesmas em toda execução sobre a mesma spec.

**Chamada.** Uma chamada de tool passa pela mesma validação, montagem de
requisição, credencial e envio de um comando gerado com os mesmos valores
(SPEC-002-26 a 32, 48, 49). Se a validação recusa, nada é enviado e o
resultado é um erro que nomeia o parâmetro ou campo e a regra. Se a API
responde, o resultado traz o status HTTP e o corpo da resposta; status
>= 400 vem marcado como erro. Erro de rede, de redirect recusado ou de
validação é resultado de erro, e o servidor continua atendendo. DELETE é
enviado sem pergunta; a proteção é a anotação. Chamadas simultâneas não
misturam valores, resultados nem avisos entre si.

**Credencial.** Vale tudo da SPEC-003 sem o `-H`: a credencial da API
(variável de ambiente, senão chaveiro) vai só para a origem presa, só nas
operações cujo `security` a exige, só por `https` ou loopback (ou `http`
confirmado no login), e redirect para outra origem não é seguido. Sem
credencial da API, vale a regra do token do `gh` (PR #7). Login e logout
feitos com o servidor no ar valem a partir da chamada seguinte, sem
reiniciar. Sem nenhuma credencial o servidor sobe e lista as tools; a
chamada que exige autenticação devolve o erro da API (ex.: 401). O valor da
credencial nunca aparece em tool, schema, descrição, resultado, erro ou
stderr.
_Emenda (issue #103, 2026-12-30): o servidor escolhe o requisito e envia as
credenciais de todos os esquemas dele pela mesma regra da CLI; requisito
incompleto vira resultado de erro da tool com os esquemas que faltam e o
comando de login, não um 401 da API (SPEC-016-24, 25). (Autorizado pelo Ian
em 2026-12-30, issue #103.)_

**Spec e apelidos.** As tools vêm da spec gravada no registro e do arquivo
de apelidos lidos ao iniciar (SPEC-001-17); mudança no registro ou nos
apelidos vale ao reiniciar o servidor.

**Fluxo do Mealie.** Com o Mealie `v3.32.0` registrado e com login: pelo
terminal, a pessoa cria, lista, altera e apaga receitas (já coberto pela
SPEC-003-37, aqui ampliado com amostra por verbo); pelo MCP, um agente lista
receitas, monta o plano de refeições de uma semana (uma entrada por dia,
no recurso de planos de refeição do Mealie) e consulta o plano da semana.
O que o agente cria aparece no planejador de refeições da interface do
Mealie.

### Itens da issue #10

Itens anotados para a fatia 4, conforme a lista passada pela sessão
principal (o texto da issue não foi lido por este agente):

- **Aviso de pattern.** Um `pattern` que o RE2 não compila continua sem
  recusar valor (SPEC-002-29); o aviso chega em toda chamada que o usa,
  também num processo longo como o servidor MCP, e chamadas simultâneas
  não perdem nem trocam avisos. No MCP, o aviso vai no resultado da tool.
- **Nome de tool acima de 64 caracteres.** Clientes MCP recusam nomes
  maiores. Toda tool tem nome de até 64 caracteres, só com `[a-z0-9_]`; só
  o nome da tool encurta, de forma determinística, e o comando segue com o
  nome inteiro (decisão 3).
- **Segmento misto no nome.** Hoje um segmento de caminho com parte literal
  e parâmetro (ex.: `/files/{name}.json`, `/report-{year}`) perde a parte
  literal no nome. A parte literal passa a entrar no nome (decisão 4;
  emenda SPEC-002-07).
- **`nullable` da 3.0.** Em spec 3.0, campo ou parâmetro com
  `nullable: true` tem o mesmo resultado que o tipo equivalente com
  `null` na 3.1: flag e propriedade da tool quando o tipo base é escalar
  (SPEC-002-47), `null` aceito no corpo, tipo legível em ajuda, `show` e
  schema da tool.
- **Query `["array", "null"]`.** Parâmetro de query com esse tipo (Immich
  `tagIds`) aceita valor válido, em comando gerado, `call` e tool.
- **`readOnly` sob composição (3.1).** Campo `readOnly` obrigatório omitido
  no corpo não bloqueia o envio também quando o campo vem por `allOf`,
  `anyOf` ou `oneOf`.
- **Precisão de inteiro grande.** Inteiro do corpo ou de parâmetro é
  enviado exatamente como informado, sem passar por arredondamento de ponto
  flutuante, em comando gerado, `call` e tool.
- **Amostra e2e por verbo.** O e2e exercita contra o Mealie real ao menos
  uma operação de cada verbo presente na spec dele.
- **Erro de validação de header sem o valor.** Já coberto pela SPEC-003-35
  para CLI e `call`; esta fatia o estende às tools.

## Critérios de aceitação

### Servidor

- **SPEC-004-01** — Um comando da extensão serve MCP pela entrada e saída
  padrão para uma API registrada, e um cliente MCP conectado a ele lista
  as tools e chama uma delas.
- **SPEC-004-02** — Com nome não registrado, o servidor não sobe: código de
  saída diferente de zero e a mensagem de SPEC-001-16 no stderr. Caminho ou
  URL de spec no lugar do nome também é recusado.
- **SPEC-004-03** — Durante toda a sessão, a saída padrão do servidor só
  contém mensagens do protocolo MCP; avisos e diagnósticos saem no stderr.
- **SPEC-004-04** — O nome do comando que serve MCP (`mcp`) é reservado e
  não pode ser registrado como API (emenda SPEC-001-09). Registro anterior
  com esse nome segue em `list`, `show`, `call` e `api`, perde os comandos
  gerados, e a extensão avisa para renomear (decisão 5).
- **SPEC-004-05** — A ajuda geral e a ajuda do comando mostram como iniciar
  o servidor de uma API e como configurá-lo num cliente MCP.
- **SPEC-004-06** — As tools vêm da spec do registro e dos apelidos lidos ao
  iniciar, sem ler a origem remota (SPEC-001-17); depois de `api refresh` ou
  de mudar os apelidos, um servidor reiniciado mostra a mudança.
- **SPEC-004-07** — Um erro numa chamada de tool (validação, rede, redirect
  recusado, HTTP >= 400, formato não suportado) não encerra o servidor: a
  chamada seguinte é atendida.

### Tools

- **SPEC-004-08** — Toda operação da spec registrada é exatamente uma tool;
  com o Mealie `v3.32.0` são 288 tools. Nenhuma operação é omitida por
  método, formato de corpo ou falta de credencial.
- **SPEC-004-09** — O nome de cada tool é o nome do comando gerado ou do
  apelido da mesma operação, com palavras unidas por `_` e `-` trocado por
  `_` (no Mealie, `GET /api/recipes` é `recipes_list` e
  `GET /api/recipes/{slug}/exports` é `recipes_exports_get_by_slug`),
  salvo o encurtamento de SPEC-004-28.
- **SPEC-004-10** — Nenhum par de tools da mesma API tem o mesmo nome, e os
  nomes são os mesmos em toda execução sobre a mesma spec e apelidos.
- **SPEC-004-11** — A descrição de cada tool traz `METHOD /path` e o resumo
  e a descrição da operação na spec, sem caracteres de controle.
  _Emenda (issue #88, 2026-12-29): a descrição da tool de operação deprecated
  traz `Deprecated` depois de `METHOD /path` (SPEC-014-08). (Autorizado pelo
  Ian em 2026-12-29, issue #88.)_
- **SPEC-004-41** — Quando um valor ou nome do schema de entrada (`enum`,
  `default`, `const`, `pattern`, nome de propriedade...) tem caractere de
  controle (menos quebra de linha e tab) ou de formato (bidi, largura zero, tags), ele segue exato no schema,
  e a descrição da tool o mostra com escapes `\u`, até 20 textos e 100 caracteres
  de cada, e diz quantos ficaram de fora. Uma chamada com o valor exato
  passa na validação. (Autorizado pelo Ian em 2026-12-21; achado da revisão do
  PR #55.)
  _Emenda (issue #102, 2026-12-29): vale também para os exemplos do schema
  (SPEC-013-24); os textos vindos só de exemplos entram depois dos demais e
  não tiram do limite de 20 os de `enum`, `const`, `default`, `pattern` e
  nomes de propriedade. (Autorizado pelo Ian em 2026-12-29, issue #102.)_
- **SPEC-004-12** — O schema de entrada de cada tool declara cada parâmetro
  de path, query e header da operação, com tipo, obrigatoriedade, `enum` e
  descrição da spec, exceto o parâmetro no lugar da credencial
  (SPEC-003-36).
  _Emenda (issue #102, 2026-12-29): o schema também declara `examples` com os
  exemplos da spec, pelas regras da SPEC-013. (Autorizado pelo Ian em
  2026-12-29, issue #102.)_
  _Emenda (SPEC-012, 2026-12-29): parâmetro de path lista aceita array e
  parâmetro de path objeto aceita objeto JSON, conforme o schema (antes,
  objeto era recusado em qualquer parâmetro). SPEC-004-17 e 18 passam a
  cobrir esses valores, sem mudar de texto._
  _Emenda (SPEC-019, 2026-12-30): o parâmetro de query com
  `allowEmptyValue` aceita `""` mesmo quando o tipo não é texto (`anyOf` com
  `{"const": ""}`), e a descrição diz que ele pode ir vazio (SPEC-019-25)._
  _Emenda (issue #88, 2026-12-29): o schema de entrada declara `deprecated` do
  parâmetro (SPEC-014-09). (Autorizado pelo Ian em 2026-12-29, issue #88.)_
  _Emenda (issue #99, 2026-12-30): a descrição de cada união discriminada no
  schema de entrada informa a propriedade discriminadora e a variante que
  cada valor reconhecido indica, sem restringir o schema (SPEC-015-19 a 21).
  (Autorizado pelo Ian em 2026-12-30, issue #99.)_
  _Emenda (SPEC-018, 2026-12-30): parâmetro de query objeto aceita objeto
  JSON, conforme o schema (SPEC-018-12); objeto em header continua recusado.
  SPEC-004-17 e 18 passam a cobrir esses valores, sem mudar de texto._
- **SPEC-004-13** — Uma operação com corpo JSON aceita o corpo como dado
  estruturado segundo o schema da spec; corpo obrigatório é obrigatório na
  tool. Parâmetro e campo do corpo de mesmo nome (no Mealie, `slug` em
  `PUT /api/recipes/{slug}`) são os dois informáveis pela tool.
  _Emenda (issue #102, 2026-12-29): o schema do corpo e dos campos declara
  `examples` com os exemplos da spec, pelas regras da SPEC-013. (Autorizado
  pelo Ian em 2026-12-29, issue #102.)_
  _Emenda (issue #99, 2026-12-30): a descrição de cada união discriminada no
  schema de entrada informa a propriedade discriminadora e a variante que
  cada valor reconhecido indica, sem restringir o schema (SPEC-015-19 a 21).
  (Autorizado pelo Ian em 2026-12-30, issue #99.)_
  _Emenda (issue #80, 2026-12-30): o corpo urlencoded é recebido como objeto
  estruturado, sem os campos de senha (SPEC-017-08, 62). (Autorizado pelo Ian
  em 2026-12-30, issue #80.)_
- **SPEC-004-14** — Nenhuma tool tem entrada para credencial, header livre,
  endereço do servidor, simulação (`--dry-run`), confirmação (`--yes`) ou
  para pular a validação.
  _Emenda (issue #80, 2026-12-30): nem campo de senha do corpo urlencoded
  (SPEC-017-47). (Autorizado pelo Ian em 2026-12-30, issue #80.)_
- **SPEC-004-15** — Tools de GET, HEAD e OPTIONS têm `readOnlyHint`
  verdadeiro e `destructiveHint` falso; tools de DELETE (`delete`,
  `bulk-delete`) têm `readOnlyHint` falso e `destructiveHint` verdadeiro;
  as de PUT e PATCH também têm `readOnlyHint` falso e `destructiveHint`
  verdadeiro; as de POST têm `readOnlyHint` falso e `destructiveHint`
  falso (decisão 2). Todas as anotações vêm explícitas.
- **SPEC-004-16** — Tool de operação cujo corpo esta versão não envia
  (SPEC-002-32) existe, a descrição diz o formato, e a chamada é recusada
  sem enviar, com a mesma exceção de GET e DELETE com corpo opcional.
  _Emenda (SPEC-006-04, decisões 1 e 6 da SPEC-006, 2026-12-08): tool de
  operação de upload deixa de ser recusada por formato; recebe os
  caminhos dos arquivos e só lê dentro da pasta autorizada ao iniciar o
  servidor (SPEC-006-10 a 16). A recusa continua para os outros formatos
  não JSON, como `application/x-www-form-urlencoded`._
  _Emenda (issue #80, 2026-12-30): a tool de operação urlencoded deixa de ser
  recusada por formato; a descrição diz o formato e que a senha só vai pela
  CLI; com senha obrigatória, a chamada é recusada (SPEC-017-48). (Autorizado
  pelo Ian em 2026-12-30, issue #80.)_

### Chamada

- **SPEC-004-17** — Para os mesmos valores, a chamada de uma tool envia a
  mesma requisição (método, URL, headers, corpo) que o comando gerado da
  mesma operação enviaria.
- **SPEC-004-18** — Valor que não confere com o schema (obrigatório
  ausente, tipo, `enum`, outras restrições) é recusado antes de qualquer
  requisição, e o resultado de erro nomeia o parâmetro ou campo e a regra.
  _Emenda (issue #99, 2026-12-30): o erro de união discriminada nomeia a
  variante indicada e os campos dela que falharam, ou a propriedade e os
  valores reconhecidos (SPEC-015-09 a 11).
  (Autorizado pelo Ian em 2026-12-30, issue #99.)_
- **SPEC-004-19** — Com resposta da API, o resultado traz o status HTTP e o
  corpo; status >= 400 vem marcado como erro, com status e corpo.
  _Emenda (issue #88, 2026-12-29): além de status e corpo, o resultado pode
  trazer o aviso de operação deprecated (SPEC-014-15). (Autorizado pelo Ian em
  2026-12-29, issue #88.)_
- **SPEC-004-20** — A tool de DELETE envia sem pedir confirmação.
- **SPEC-004-21** — Chamadas simultâneas a tools do mesmo servidor
  devolvem cada uma o próprio resultado e os próprios avisos.

### Credencial

- **SPEC-004-22** — Com login ou variável `GH_OPENAPI_TOKEN_<NOME>`, as
  tools autenticam pelas regras da SPEC-003 (origem, esquema, `security`,
  `https` ou loopback, redirect), sem `-H`; sem credencial da API, vale a
  regra do token do `gh` (PR #7, SPEC-003-26).
  _Emenda (issue #103, 2026-12-30): com credencial de cada esquema, pela
  mesma escolha de requisito da CLI (SPEC-016-24). (Autorizado pelo Ian em
  2026-12-30, issue #103.)_
- **SPEC-004-23** — Login e logout feitos com o servidor no ar valem a
  partir da chamada seguinte, sem reiniciar.
- **SPEC-004-24** — Sem credencial, o servidor sobe e lista as tools; a
  chamada que exige autenticação devolve como erro a resposta da API.
  _Emenda (issue #103, 2026-12-30): com parte das credenciais de um
  requisito, a tool dá resultado de erro antes do envio, e o servidor segue
  no ar (SPEC-016-25). (Autorizado pelo Ian em 2026-12-30, issue #103.)_
  _Emenda (issue #113, 2026-12-30): o texto desse resultado de erro segue a
  SPEC-020, sem o `-H` de exemplo. (Autorizado pelo Ian em 2026-12-30,
  issue #113.)_
- **SPEC-004-25** — O valor da credencial (chaveiro, variável ou token do
  `gh`) não aparece na lista de tools, em schema, descrição, resultado,
  erro nem stderr.
  _Emenda (issue #103, 2026-12-30): vale para a credencial de todos os
  esquemas (SPEC-016-38). (Autorizado pelo Ian em 2026-12-30, issue #103.)_
- **SPEC-004-26** — Erro de validação de parâmetro de header numa tool
  nomeia o header e a regra e não repete o valor (SPEC-003-35).

### Itens da issue #10

- **SPEC-004-27** — Um `pattern` que o RE2 não compila não recusa valor, e
  o aviso de que o formato não foi conferido aparece em toda chamada que
  usa esse pattern: no stderr do comando gerado e de `call`, e no resultado
  da tool, inclusive na segunda chamada do mesmo servidor.
- **SPEC-004-28** — Toda tool tem nome de até 64 caracteres, só com
  `[a-z0-9_]`; uma operação cujo nome passaria disso tem só o nome da tool
  encurtado, de forma determinística (o mesmo em toda execução sobre a
  mesma spec e apelidos, sem colidir com outra tool), e o comando gerado
  segue com o nome inteiro; o `show` e a ajuda do comando dizem o nome da
  tool (decisão 3).
- **SPEC-004-29** — A parte literal de um segmento de caminho com parte
  literal e parâmetro entra no nome (`/report-{year}` dá a palavra
  `report`; emenda SPEC-002-07, decisão 4), e os nomes das operações sem
  segmento misto não mudam (no Mealie, todos os nomes conferidos pelo e2e
  da SPEC-002).
- **SPEC-004-30** — Em spec 3.0, campo ou parâmetro com `nullable: true`
  tem o mesmo resultado que o tipo com `null` em 3.1: flag e propriedade da
  tool quando o tipo base é escalar, `null` aceito no corpo e tipo legível
  (ex.: `string|null`) na ajuda, no `show` e no schema da tool.
  _Emenda (issue #51, 2026-12-21): com `nullable: true` ao lado de `allOf`,
  `anyOf`, `oneOf` ou `not`, com ou sem `type`, o schema da tool também aceita
  `null`, como a validação; sem `nullable`, os dois o recusam._
  _Emenda (issue #62, 2026-12-21): em spec 3.1, que não tem a palavra
  `nullable`, ela não acrescenta `null` ao schema da tool, ao `show`, à ajuda
  nem ao `component:schemas`, como a validação, que não muda; o campo mantém a
  flag. O `null` declarado do jeito da 3.1 (`type: [string, "null"]`, `anyOf`
  com `type: "null"`, `null` no `enum`) segue aparecendo. Spec 3.0 e Swagger
  2.0 não mudam. (Autorizado pelo Ian em 2026-12-21, issue #62.)_
- **SPEC-004-31** — Parâmetro de query do tipo `["array", "null"]` aceita
  valor válido no comando gerado, em `call` e na tool, e valor inválido
  segue recusado.
- **SPEC-004-32** — Em spec 3.1, campo `readOnly` obrigatório omitido não
  bloqueia o envio também quando vem por `allOf`, `anyOf` ou `oneOf`; os
  demais obrigatórios sob composição seguem exigidos.
- **SPEC-004-33** — Inteiro acima de 2^53 (ex.: `9007199254740993`) e até
  o limite de 64 bits, informado em parâmetro ou corpo, é enviado com os
  mesmos dígitos, em comando gerado, `call` e tool.

### Mealie de ponta a ponta

- **SPEC-004-34** — Um teste de ponta a ponta no CI, contra Mealie
  `v3.32.0` registrado pela URL da spec e com login pela entrada padrão,
  inicia o servidor MCP e, por um cliente MCP, confere: 288 tools; as
  anotações de `recipes_list` e da tool de apagar receita; nenhuma tool com
  entrada de credencial.
- **SPEC-004-35** — No mesmo teste, pelas tools: cria receitas, lista-as,
  cria no plano de refeições uma entrada por dia de uma semana com essas
  receitas, e a consulta ao plano dessa semana devolve as sete entradas com
  as receitas certas; no fim, apaga o que criou.
- **SPEC-004-36** — No mesmo teste, uma chamada de tool com corpo inválido
  é recusada sem requisição (a contagem no Mealie não muda), e uma chamada
  sem credencial (logout e sem variável) recebe o 401 do Mealie como erro.
- **SPEC-004-37** — O e2e executa contra o Mealie, com sucesso, ao menos
  uma operação de cada verbo presente na spec dele (`list`, `get`,
  `create`, `update`, `patch`, `delete`, `bulk-update`, `bulk-patch`,
  `bulk-delete`), pelo comando gerado e pela tool.
- **SPEC-004-38** — O log do CI não contém o token de teste do Mealie.
- **SPEC-004-39** — Manual: com um cliente MCP real (ex.: Claude Code)
  ligado ao servidor de um Mealie com login, um agente monta o cardápio da
  semana, e as entradas aparecem no planejador de refeições da interface do
  Mealie; o `testador-real` registra a evidência na issue. Mealie no
  homelab só com ok prévio do Ian (`CLAUDE.md`, Perguntar antes).

### Compatibilidade

- **SPEC-004-40** — `list`, `show`, `call`, `api` e os comandos gerados
  mantêm os critérios das SPEC-001 a 003, e os testes existentes passam;
  as únicas mudanças na CLI são as de SPEC-004-04, 27 a 33.

## Fora de escopo

- Transporte MCP por HTTP ou SSE; só entrada e saída padrão.
- Resources, prompts e outros recursos do MCP além de tools.
- Filtrar tools no servidor (decisão: o filtro é do cliente).
- Confirmação de DELETE pelo cliente (elicitation) ou qualquer pergunta do
  servidor ao agente.
- `idempotentHint`, `openWorldHint` e `outputSchema` derivados da spec.
- Validar a resposta contra o schema.
- Simulação (`--dry-run`) e troca de servidor (`--server`) pelas tools.
- Busca automática de todas as páginas (fatia 5): `page` e `perPage` são
  entradas comuns da tool.
- Upload e corpo `multipart/form-data` (fatia 6); Swagger 2.0 (fatia 7);
  login pelo navegador, OAuth2/Entra ID (fatia 8). _Emenda de 2026-12-08
  pela SPEC-008: o servidor renova o token de um login pelo navegador sem
  abrir navegador nem perguntar (SPEC-008-31 a 33); nenhuma tool inicia
  login._
- Login por usuário e senha (SPEC-003, decisão 1).
- Recarregar spec ou apelidos sem reiniciar o servidor.
- Desempenho com NetBox (1.256 tools): teste de escala posterior.
- Demais itens da issue #10 (ex.: redirect 307/308 de DELETE; deepObject;
  pattern não RE2 sob `not` ou `oneOf`).

## Decisões do dono

Decididas pelo Ian em 2026-12-08, todas como recomendado:

1. **Escopo do servidor (A).** Um servidor por API
   (`gh openapi mcp <api>`); tools sem prefixo, como diz a decisão de
   nomes; várias APIs = várias entradas no cliente.
2. **`destructiveHint` (B).** DELETE, PUT e PATCH são destrutivos (alteram
   o que existe); POST não (o MCP define `destructiveHint` falso como "só
   acrescenta"). Cliente que libera tool não destrutiva sem perguntar não
   sobrescreve receita.
3. **Nome de tool acima de 64 caracteres (A).** Só a tool encurta, de
   forma determinística (corte e sufixo curto estável); o comando segue
   com o nome inteiro; `show` e a ajuda do comando dizem o nome da tool.
4. **Segmento misto no nome (A).** A parte literal vira palavra
   (`/report-{year}` dá `report`); muda o nome dessas operações (emenda
   SPEC-002-07).
5. **API já registrada como `mcp` (A).** Novo registro com esse nome é
   recusado; o antigo segue em `list`, `show`, `call` e `api`, os comandos
   gerados dele ficam inacessíveis, e a extensão avisa para renomear.

## Notas de estado

Rascunho de 2026-12-08 (`produto`); aprovada pelo Ian no mesmo dia (ver
"Decisões do dono"). Não verificado:

- O texto da issue #10: os itens vêm da lista passada pela sessão principal
  e das Notas de estado da SPEC-002; conferir contra a issue.
- O recurso de planos de refeição do Mealie `v3.32.0` (caminho, campos de
  data e de receita) e se há segmento misto ou nome acima de 64 caracteres
  na spec dele: não medido (sem docker nem rede nesta etapa).
- Se o SDK MCP escolhido aceita chamadas simultâneas por padrão
  (SPEC-004-21).
- O Mealie do homelab: inacessível no briefing; SPEC-004-39 depende dele
  ou de outro Mealie que o Ian veja.

**Implementação (2026-12-08, `implementador`, ramo `docs/spec-fatia-4`):
parcial.** T01 a T14 com código e teste; T15 escrito e não rodado; T16
local; T17 (manual) não feito. SDK: `github.com/modelcontextprotocol/go-sdk`
**v1.9.1** (a estável mais recente no proxy em 2026-12-08), única
dependência direta nova; indiretas novas: `google/jsonschema-go`,
`segmentio/encoding`, `segmentio/asm`, `yosida95/uritemplate/v3`,
`golang.org/x/oauth2`, `golang.org/x/sync`, `golang.org/x/time`.

Exercitado por teste unitário (`go test ./...` e `go test -race ./...`,
chaveiro sempre pelo mock, cliente MCP do próprio SDK por transporte em
memória ou por pipes): 01 a 33 e 40. Não exercitado: 34 a 38 (e2e em
`e2e/mcp_test.go`, `go vet -tags e2e` verde, sem Mealie nem docker nesta
etapa; falta o job `e2e` do PR) e 39 (manual, `testador-real`). O binário
real por stdio só foi exercitado no caminho de erro (nome não registrado:
código 1, saída padrão vazia); o caminho feliz em processo separado está
no e2e.

Conferido na implementação:

- O SDK v1.9.1 **não** valida argumentos no `AddTool` de baixo nível (o
  handler recebe `json.RawMessage`) e aceita o schema 2020-12 com `$defs`
  como `json.RawMessage`. `ToolAnnotations.ReadOnlyHint` é `bool` sem
  `omitempty`: `readOnlyHint` falso sai explícito, então o texto de 15
  vale como está (D4 não precisou ser aplicada). `idempotentHint` também
  sai sempre, falso (fora de escopo derivá-lo).
- O SDK atende `tools/call` em paralelo (`jsonrpc2.Async` para toda
  chamada fora do `initialize`); o teste de 21 roda 20 chamadas
  simultâneas com `-race`.
- A kin-openapi v0.153.0 recusa parâmetro de query com tipo
  `["array","null"]` no decodificador ("schema has non primitive type
  null"); a validação usa uma cópia do parâmetro sem o `null` quando há
  valor (31, `shortcut:` em `invoke.route`).
- Com a 3.1 a kin-openapi só usa o validador 2020-12 quando o schema tem
  recurso da 2020-12 (ex.: tipo com `null`); com `$ref` interno e sem esse
  recurso, cai no validador 3.0, que já ignorava `readOnly` sob
  composição. O teste de 32 usa o caminho 2020-12.
- Inteiro até `9223372036854775807` com `format: int64` passa a validação
  e vai com os mesmos dígitos (33), no comando, no `call -f` e na tool.
- O aviso de pattern varre o schema inteiro do corpo enviado (não só os
  campos informados): um pattern não RE2 em qualquer campo do corpo avisa
  em toda chamada com corpo.
- Plano de refeições e `bulk-*` do Mealie `v3.32.0`: conferidos no
  código-fonte, não na spec servida (ver T15).

Mudanças em testes antigos (40): `invoke/auth_test.go` (`avisos` lê
`Warnings(req)`), `invoke/invoke_test.go` (`TestPatternForaDoRE2` lê
`Warnings(req)`), `cmd/api_test.go` (`TestUsoPeloNome` aceita a linha
`Tool MCP:` no `show` por nome, SPEC-004-28).

Não verificado: segmento misto e nomes acima de 64 caracteres na spec do
Mealie (o e2e da SPEC-002 confere os nomes; se mudarem, ele falha);
tamanho da resposta de `tools/list` no Mealie (o e2e registra no log);
cliente MCP real (Claude Code); o texto da issue #10.

**CI do PR (2026-12-08, run 47983699940):** `test` verde; `e2e` falhou em
`TestMCPNoMealie` por dois erros do teste, não do servidor: (1) a
asserção de 34 recusava a entrada `token` de `households_mealplans_ical_get`
e `utils_download_get`, que é parâmetro de query da própria API (token de
compartilhamento) e deve ser declarado (12); agora o teste só aceita esses
nomes quando a spec os declara como path ou query; (2) o `bulk-delete`
pela CLI ia sem `--yes`. Até a falha passaram: 288 tools, anotações,
nomes, `tools/list` com 456.578 bytes, o cardápio da semana (35) e os
verbos `list`, `get`, `create`, `patch`, `update`, `bulk-update` e
`bulk-patch` pelo comando e pela tool. Ainda não rodaram: `bulk-delete`,
`delete`, a conferência dos verbos, 36 e o processo separado.

**CI do PR (2026-12-08, run 47984419873, `47d710d`):** `test` e `e2e`
verdes contra o Mealie `v3.32.0`, com o chaveiro real do runner:
`TestMCPNoMealie` passou (34 a 38), o que substitui o estado "não
exercitado" acima.

**Teste manual (2026-12-08, `testador-real`, Mealie de teste do
homelab):** passou. Registro, `api login` em pty, receitas pelo terminal
e o cardápio de 08 a 14/12 montado por um cliente real (`claude -p`) só com
as tools do servidor. Falta, para 39: o Ian ver o resultado na tela do
Mealie. Por isso a spec segue `parcial`.

