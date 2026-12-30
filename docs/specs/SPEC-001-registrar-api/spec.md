---
id: SPEC-001
titulo: Abrir OpenAPI 3.1 e registrar uma API por nome
status: implementada
verificacao: automatizada
origem: fluxo
criado_em: 2026-12-05
atualizado_em: 2026-12-30
implementado_por:
  - internal/spec/spec.go
  - internal/spec/server.go
  - internal/registry/registry.go
  - cmd/api.go
  - cmd/cmd.go
  - cmd/list.go
  - cmd/show.go
  - cmd/call.go
  - cmd/generated.go
  - cmd/mcp.go
  - internal/invoke/invoke.go
  - internal/invoke/server.go
  - internal/mcpserver/server.go
  - e2e/mealie_test.go
  - testdata/openapi31.yaml
---

# SPEC-001 — Abrir OpenAPI 3.1 e registrar uma API por nome

## Intenção

Hoje o `gh openapi` recebe o caminho ou a URL da especificação em toda
chamada (`list`, `show`, `call`) e lê o documento de novo a cada vez. Dois
problemas impedem o caso real da versão 1, o Mealie
(`ghcr.io/mealie-recipes/mealie` `v3.32.0`, OpenAPI 3.1, 288 operações):

1. A especificação do Mealie não abre: a leitura falha em documentos 3.1
   (erro em `exclusiveMinimum`).
2. Repetir a URL da spec em todo comando é incômodo e frágil, e as fatias
   seguintes (comandos gerados, login, MCP) precisam de um nome estável
   para a API, ao qual se ligam apelidos, token e tools.

Esta fatia resolve as duas coisas: a extensão passa a abrir OpenAPI 3.1, e
a pessoa registra uma API **uma vez**, com um nome, e daí em diante usa o
nome no lugar da spec.

Alternativa descartada: gerar código por API. Decisão já tomada no
briefing (a API vira comando em tempo de execução). Também descartado
manter só a spec por caminho: não dá onde pendurar credencial e apelidos.

Registrar uma API decide, na prática, **para qual host uma credencial vai
ser enviada** na fatia 3. Por isso o registro é tratado aqui como fronteira
de confiança, mesmo sem login nesta fatia.

## Comportamento esperado

**Abrir a spec.** A extensão lê documentos OpenAPI 3.0 e 3.1, em JSON ou
YAML, de arquivo local ou de URL http(s). A especificação publicada por um
Mealie `v3.32.0` abre sem erro, e todas as suas operações aparecem em
`list`, podem ser detalhadas em `show` e montadas em `call`. Construções
próprias da 3.1 que a extensão já exibe hoje (por exemplo tipo como lista,
`["string", "null"]`) aparecem de forma legível, sem quebrar a saída.

**Registrar.** A pessoa dá um nome e a origem da spec (arquivo ou URL).
O registro só é gravado se a spec abrir; em caso de falha nada fica
gravado, e a mensagem diz o motivo. Ao registrar, a extensão mostra o que
ficou valendo: nome, origem, versão OpenAPI, título e versão da API,
número de operações e **o endereço base para onde as chamadas vão**. O
registro pertence ao usuário (vale em qualquer pasta e entre sessões) e
nunca contém credencial.

**Usar pelo nome.** Em `list`, `show` e `call`, onde hoje vai a spec,
pode ir o nome registrado. O resultado é o mesmo que passar a spec
registrada diretamente, com o endereço base do registro. Passar caminho
ou URL continua funcionando como hoje, com a mesma regra de `$ref` do
registro (SPEC-001-24 e SPEC-001-29).

**Gerir registros.** A pessoa lista as APIs registradas, vê os detalhes de
uma, remove uma e atualiza uma a partir da origem. Na atualização, a
extensão mostra o que mudou (endereço base, número de operações, versão da
API) antes de gravar; mudança de host do endereço base exige confirmação
explícita.

**Segurança do registro.** O host que recebe as chamadas de uma API
registrada vem do registro, fixado e mostrado no momento em que a pessoa
registrou ou atualizou, e não de uma releitura silenciosa da spec remota.
A spec registrada não usa referências (`$ref`) a recursos fora da origem
permitida (SPEC-001-24 e SPEC-001-29). URL de origem com credencial embutida
é recusada.

A regra de autenticação vigente (PR #7: token do `gh` só por `https`, o de
`github.com` só para `github.com`, `api.github.com`, `uploads.github.com` e
`codeload.github.com`, e outro host que o `gh` conhece só no host exato)
não muda nesta fatia e vale também para o endereço base de uma API
registrada.

**`servers` do caminho ou da operação (issue #6, aprovada pelo Ian em
2026-12-21).** Antes, a extensão ignorava `servers` declarado
num caminho ou numa operação e chamava sempre o endereço base, que podia ser o
endereço errado. Agora o endereço da chamada segue a especificação:
o da operação, senão o do caminho, senão a base. A spec, porém, não escolhe
para qual host a chamada vai: o endereço declarado só vale na mesma
**origem** (esquema, host e porta) da base. Em outra origem, a chamada é
recusada antes de qualquer envio, e a mensagem diz como usar `--server`, que
é escolha da pessoa. A regra é uma só para comando gerado, `call` e tool
MCP. Descartado: seguir a outra origem sem credencial (a spec ainda
escolheria quem recebe o corpo, o arquivo e o `-H`) e continuar ignorando a
declaração em silêncio.

## Critérios de aceitação

### Abrir OpenAPI 3.1

- **SPEC-001-01** — A spec servida por um Mealie `v3.32.0` abre sem erro
  em `list`, `show` e `call --dry-run`, tanto pela URL quanto por cópia em
  arquivo local.
- **SPEC-001-02** — `list` sobre a spec do Mealie `v3.32.0` mostra 288
  operações.
- **SPEC-001-03** — `show` de toda operação do Mealie termina sem erro, e
  parâmetros cujo tipo na spec é uma lista (ex.: `["string", "null"]`)
  aparecem com o tipo legível, nunca vazio.
- **SPEC-001-04** — As specs que já abriam antes desta fatia (a de
  `testdata/` e a descrição da API REST do GitHub, 3.0) continuam abrindo,
  e os testes existentes passam.
- **SPEC-001-05** — Uma spec com versão OpenAPI diferente de 3.0.x e 3.1.x
  (ex.: Swagger 2.0) é recusada com mensagem que nomeia a versão
  encontrada, sem stack trace.
  _Emenda (SPEC-007-04, aprovação da SPEC-007, 2026-12-08): Swagger 2.0
  (`swagger: "2.0"`) passa a ser aceito e usado como uma 3.x (SPEC-007).
  Outro valor em `swagger` (ex.: `1.2`) e OpenAPI fora de 3.0.x e 3.1.x
  (ex.: `3.2.0`) seguem recusados, com a versão na mensagem._

### Registrar

- **SPEC-001-06** — Registrar com nome e origem válidos grava a API e
  mostra nome, origem, versão OpenAPI, título e versão da API, número de
  operações e endereço base.
- **SPEC-001-07** — Se a origem não abre (arquivo ausente, rede fora,
  documento inválido), nenhum registro é criado nem alterado, e a mensagem
  diz o motivo.
- **SPEC-001-08** — O nome registrado aceita só letras minúsculas, dígitos
  e hífen, começando por letra; outro formato é recusado com mensagem que
  mostra o formato aceito.
- **SPEC-001-09** — Nomes que coincidem com comandos da extensão (`list`,
  `show`, `call`, `help` e `api`) são recusados.
  _Emenda (SPEC-004-04, decisão 5 da SPEC-004, 2026-12-08): `mcp` também
  é recusado em registro novo. Registro anterior chamado `mcp` segue em
  `list`, `show`, `call` e `api`, sem comandos gerados, com aviso para
  renomear._
- **SPEC-001-10** — Registrar um nome que já existe não altera o registro
  existente, salvo pedido explícito de substituição.
- **SPEC-001-11** — O registro sobrevive ao fim do processo e vale em
  qualquer diretório de trabalho do mesmo usuário.
- **SPEC-001-12** — Nenhum registro contém token, senha ou header de
  autenticação; uma URL de origem com credencial embutida
  (`https://user:senha@host/...`) é recusada.

### Usar pelo nome

- **SPEC-001-13** — `list`, `show` e `call` aceitam o nome registrado no
  lugar da spec, com o mesmo resultado de passar a spec registrada. Única
  exceção, desde a SPEC-002 (decisão do Ian, 2026-12-05): `show` por nome
  mostra também a linha `Comando: gh openapi <api> <nome>` (SPEC-002-04).
- **SPEC-001-14** — Com o nome do Mealie registrado, `call --dry-run` de
  uma operação mostra a URL formada pelo endereço base do registro mais o
  caminho da operação.
  _Emenda (issue #6, aprovada em 2026-12-21):
  operação ou caminho com `servers` próprio segue SPEC-001-34 a 54._
- **SPEC-001-15** — Passar caminho de arquivo ou URL continua funcionando
  em `list`, `show` e `call`, sem exigir registro. A regra de `$ref`
  externo de SPEC-001-24 e SPEC-001-29 vale também nesse uso: uma spec com
  `$ref` fora da origem permitida é recusada, com mensagem que aponta a
  referência.
- **SPEC-001-16** — Um nome não registrado, que também não é arquivo nem
  URL, gera erro que diz que a API não está registrada e como listar as
  registradas.
- **SPEC-001-17** — Usar uma API pelo nome não faz nova leitura da origem
  remota; a spec usada é a gravada no registro ou na última atualização.

### Gerir registros

- **SPEC-001-18** — Há como listar as APIs registradas, com nome, título,
  origem e endereço base de cada uma.
- **SPEC-001-19** — Há como ver os detalhes de uma API registrada (os
  mesmos campos de SPEC-001-06 e a data do registro ou da última
  atualização).
  _Emenda (issue #103, 2026-12-30): `api show` mostra também os requisitos
  de segurança distintos da spec, com os esquemas que vão juntos agrupados e
  os não enviados marcados, sem consultar chaveiro nem variáveis
  (SPEC-016-31). (Autorizado pelo Ian em 2026-12-30, issue #103.)_
- **SPEC-001-20** — Remover uma API registrada faz o nome deixar de
  funcionar em `list`, `show` e `call`, sem afetar os outros registros.
- **SPEC-001-21** — Atualizar uma API relê a origem e, antes de gravar,
  mostra o que mudou em endereço base, número de operações e versão da
  API; se a nova leitura falha, o registro anterior fica intacto.
- **SPEC-001-22** — Se a atualização muda o host do endereço base, nada é
  gravado sem confirmação explícita; sem terminal interativo e sem a flag
  de confirmação, a atualização é recusada.

### Segurança

- **SPEC-001-23** — O endereço base de uma API registrada só muda por
  registro, substituição ou atualização confirmada; nunca por mudança
  silenciosa na spec remota.
- **SPEC-001-24** — Uma spec remota com `$ref` para arquivo local
  (`file:` ou caminho do disco) ou para host diferente da origem é recusada
  no registro e no uso direto por caminho ou URL (SPEC-001-15), com mensagem
  que aponta a referência.
- **SPEC-001-25** — Origem `http://` (sem TLS) é aceita, com aviso visível
  no registro e nos detalhes da API.
- **SPEC-001-26** — Nenhuma saída de registro, listagem, detalhes ou erro
  imprime credencial (do `gh` ou de qualquer header).
- **SPEC-001-28** — O endereço base registrado é o informado pela pessoa; se
  não informado, o primeiro `servers` absoluto da spec; se faltar ou for
  relativo, o derivado da URL de origem. Origem em arquivo sem `servers`
  absoluto e sem endereço informado é recusada.
  _Emenda (issue #93, 2026-12-29): a pessoa pode escolher, no registro, o
  item de `servers` (`--server-item`) e os valores das variáveis
  (`--server-var`); a base é o resultado, e a escolha faz parte do registro
  (SPEC-011-13 a 17). (Autorizado pelo Ian em 2026-12-29, issue #93.)_
- **SPEC-001-29** — `$ref` externo só é aceito, e resolvido no registro,
  quando aponta para a mesma origem (esquema, host e porta) numa spec remota,
  ou para arquivo sob a pasta da spec numa spec local.
- **SPEC-001-30** — `--server` em `call` com API registrada troca o endereço
  só naquela chamada, sem alterar o registro. (A fatia 3 deve garantir que a
  credencial da API não acompanha host diferente do registrado.)
- **SPEC-001-31** — Quando um nome registrado coincide com um arquivo da
  pasta atual, vale o registro; `./nome` usa o arquivo.
- **SPEC-001-32** — Uma spec 3.1 utilizável, mas com desvios de validação, é
  registrada e os avisos são mostrados.
- **SPEC-001-33** — A gestão de registros é feita por `gh openapi api add`,
  `list`, `show`, `remove` e `refresh`.

- **SPEC-001-55** — O caminho escrito na spec não muda a origem (esquema,
  host e porta) da chamada: se a URL final cai fora da origem do endereço base
  ou do `--server` (ex.: caminho `.outro.example/x` ou `@outro.example/x`, sem
  `/` inicial), a chamada é recusada antes do envio e de abrir arquivo de upload, no
  comando gerado, em `call` e na tool MCP. (Decisão do Ian em
  2026-12-21; já implementado, PR #52.)
- **SPEC-001-56** — Origem que começa com `http://` ou `https://` (sem
  diferenciar maiúsculas; também com uma barra só, ou depois de espaço ou
  caractere invisível) e não é URL válida (ex.: senha com `/` sem escape) dá
  erro de URL inválida e nunca é lida como arquivo. O erro não repete
  usuário, senha nem parte deles, também quando a URL vem em `--server` ou no
  lugar de um nome, recurso, operação, schema ou comando. Nos outros argumentos
  a CLI tira usuário e senha só quando o erro os repete como foram digitados.
  Limites: valor de `-p` que o erro mostra codificado (`%3A`) ou cortado no
  `=`; URL no lugar do arquivo do `init`; e senha só de dígitos até uma `/`,
  `?` ou `#` (`user:2024/resto@host`), que forma uma URL válida com host
  `user` e porta `2024`. (Autorizado pelo Ian em 2026-12-21; achado da revisão
  do PR #55.)

### `servers` do caminho ou da operação (issue #6)

Critérios aprovados pelo Ian em 2026-12-21.
"Base" é o endereço base da SPEC-001-28;
"endereço declarado" é o `servers` da operação ou do caminho que vale para a
chamada; "recusada" quer dizer: nenhuma requisição sai, e o comando termina
com código diferente de zero.

Escolha do endereço:

- **SPEC-001-34** — Com `servers` na operação e no caminho, vale só o da
  operação; só no caminho, vale o do caminho, para todas as operações dele;
  em nenhum dos dois, vale a base, como antes. Lista vazia conta como
  ausente.
- **SPEC-001-35** — O endereço declarado substitui a base inteira, inclusive
  o prefixo de caminho: com base `https://api.example.com/v1` e operação `/itens`
  com `servers` `https://api.example.com/v2`, a URL é
  `https://api.example.com/v2/itens`.
- **SPEC-001-36** — Endereço declarado na mesma origem da base é usado sem
  pergunta. Porta padrão explícita ou omitida e maiúsculas no host não mudam
  a origem; subdomínio, outra porta e outro esquema (`http` e `https`) mudam.
- **SPEC-001-37** — Endereço declarado em outra origem faz a chamada ser
  recusada, com ou sem credencial, também em operação com `security: []`. Ela
  nunca vai, em silêncio, para o `servers` do caminho nem para a base.
- **SPEC-001-38** — A mensagem da recusa mostra o endereço declarado, a
  origem da base e a dica de repetir com `--server` e o endereço completo, e
  diz que a credencial da API não acompanha outra origem (SPEC-003-18).

`--server` e registro:

- **SPEC-001-39** — `--server` na chamada vence o `servers` da operação, do
  caminho e a base, na mesma origem ou em outra: a URL é o valor de
  `--server` mais o caminho da operação, sem o prefixo do endereço declarado.
  O registro não muda (SPEC-001-30).
  _Emenda (issue #68, 2026-12-22): todo `--server` (`api add`, `init`,
  `call` e comandos gerados, também com `--dry-run`) passa pela mesma regra:
  URL `http` ou `https` absoluta (esquema em minúsculas), com host, sem
  usuário e senha, query nem fragmento. Fora disso, o comando é recusado
  antes de qualquer chamada à API e antes de renovar a credencial, sem
  repetir o endereço (a spec por URL ainda é baixada). Na chamada, o `--server` recusado não cai na base nem
  no `servers` da spec. Antes, `api add` e `init` (SPEC-009-08) aceitavam
  query e fragmento: uma API registrada assim continua chamando pelo nome,
  mas o `api refresh` falha, com a dica de `api add --force --server`. (Autorizado pelo
  Ian em 2026-12-22, issue #68.)_
- **SPEC-001-40** — Numa API registrada com `--server`, a origem de
  comparação é a do endereço informado no registro: `servers` da operação ou
  do caminho na mesma origem vale; em outra, a chamada é recusada.
- **SPEC-001-41** — `servers` de operação ou de caminho não altera a base
  registrada, nem a origem a que a credencial fica presa, nem pede
  confirmação em `api refresh`. Registro sem base continua recusado
  (SPEC-001-28), mesmo que toda operação declare `servers` absoluto.
- **SPEC-001-42** — A regra vale para APIs já registradas, sem registrar de
  novo nem atualizar, e usar a API pelo nome segue sem ler a origem da spec
  (SPEC-001-17).

Uso direto, sem registro:

- **SPEC-001-43** — Em `call` com spec por arquivo ou URL, a origem de
  comparação é a da base que esse uso já tem hoje, e valem SPEC-001-34 a 39.
  Sem base e sem `--server`, a chamada é recusada com a dica de `--server`,
  mesmo que a operação declare `servers` absoluto.
  _Emenda (issue #65, 2026-12-21): quando esse uso não tem base e cai no
  primeiro `servers` da spec, o item passa pela mesma regra da SPEC-001-47
  (variável trocada pelo default; usuário e senha, query ou fragmento,
  esquema que não é http(s), endereço sem host ou relativo, variável sem
  default e URL inválida recusam a chamada com a dica de `--server`, sem
  repetir usuário nem senha). Diferente do registro, aqui só o primeiro item
  conta: um item recusado não passa a vez ao seguinte. (Autorizado pelo Ian
  em 2026-12-21.)_
  _Emenda (issue #93, 2026-12-29): escolha explícita por `--server-item` ou
  `--server-var` vence a seleção automática do item, sempre dentro da origem
  da base sem as flags; sem essa base, a chamada é recusada com a dica de
  `--server` (SPEC-011-21). (Autorizado pelo Ian em 2026-12-29, issue #93.)_

Endereço relativo, variáveis e vários itens:

- **SPEC-001-44** — Endereço declarado que começa com `/` (ou vazio, que vale
  `/`) fica na origem da base e troca o caminho dela: com base
  `https://api.example.com/v1`, `/v2` dá `https://api.example.com/v2`. Relativo sem
  `/` inicial (`v2`, `../v2`) não é utilizável.
- **SPEC-001-45** — `//host/caminho` recebe o esquema da base e segue a mesma
  comparação: no host e porta da base, vale; em outro, a chamada é recusada.
- **SPEC-001-46** — Variável com default é trocada pelo default antes da
  comparação de origem; o resultado, e não o modelo, decide se a origem é a
  mesma.
- **SPEC-001-47** — Não são utilizáveis: item com variável sem default (ou
  com default vazio, SPEC-007-43), item que não vira URL válida, item de
  esquema diferente de `http` e `https` e item com usuário e senha na URL.
  Eles não impedem o uso de outro item da mesma lista.
  _Emenda (issue #93, 2026-12-29): variável sem default é utilizável quando
  recebe valor por `--server-var` (SPEC-011-05). (Autorizado pelo Ian em 2026-12-29, issue #93.)_
- **SPEC-001-48** — Com vários itens na lista que vale, usa-se o primeiro
  utilizável na mesma origem da base, mesmo que itens anteriores apontem para
  outra origem.
  _Emenda (issue #93, 2026-12-29): `--server-item` vence a seleção
  automática, e numa chamada continua preso à mesma origem (SPEC-011-02 e
  20). (Autorizado pelo Ian em 2026-12-29, issue #93.)_
- **SPEC-001-49** — Se nenhum item serve, a chamada é recusada com a dica de
  `--server`. Havendo item em outra origem, a mensagem é a de SPEC-001-38;
  senão, ela diz o motivo (ex.: o nome da variável sem default). Nenhuma
  saída repete usuário ou senha que venha no endereço.

Mesma regra nas três interfaces:

- **SPEC-001-50** — Para a mesma operação e os mesmos valores numa API
  registrada, comando gerado, `call` e tool MCP chamam a mesma URL ou recusam
  os três. Operação sem `servers` próprio mantém a URL de antes.
- **SPEC-001-51** — No MCP, o servidor sobe e toda operação continua sendo
  tool (SPEC-004-08). A tool de operação recusável diz isso na descrição, e a
  chamada devolve um resultado de erro, sem encerrar o servidor. Como a tool
  não tem `--server` (SPEC-004-14), o erro diz que a pessoa pode usar o
  comando com `--server` ou registrar a API com outro nome e esse endereço em
  `--server`.

O que a pessoa vê:

- **SPEC-001-52** — Para operação com `servers` próprio ou do caminho, `show`
  e a ajuda do comando gerado mostram o endereço que a chamada usaria ou, se
  ela seria recusada, o endereço declarado, o motivo e `--server`. Os dois
  terminam sem erro. Sem `servers` próprio, a saída não muda. `show` por nome
  e por spec só difere nessa linha quando as bases diferem (SPEC-001-13).
  _Emenda (issue #93, 2026-12-29): `show` e a ajuda passam a listar, numerados,
  os itens e as variáveis da lista que vale também quando só a raiz tem
  vários itens ou variáveis (SPEC-011-24 e 25). (Autorizado pelo Ian em 2026-12-29, issue #93.)_
- **SPEC-001-53** — `--dry-run` mostra a URL final, com o endereço declarado
  já resolvido, e recusa o que o envio recusaria, com a mesma mensagem e
  código diferente de zero.

Credencial, paginação e upload:

- **SPEC-001-54** — A recusa acontece antes de renovar credencial no
  provedor, de abrir arquivo de upload e de perguntar no DELETE. Na mesma
  origem, credencial, paginação e upload seguem as regras de antes: a
  credencial só vai à origem presa (SPEC-003-17), `--paginate` parte da URL
  resolvida e só segue páginas na origem dela (SPEC-005-14 e 15), e o arquivo
  vai para a URL resolvida (SPEC-006-27 e 28).
  _Emenda (issue #93, 2026-12-29): as recusas de `--server-item` e
  `--server-var` entram na mesma ordem, também com `--dry-run`
  (SPEC-011-12). (Autorizado pelo Ian em 2026-12-29, issue #93.)_

### Mealie real

- **SPEC-001-27** — Um teste de ponta a ponta no CI sobe Mealie
  `v3.32.0`, registra a API pela URL da spec dele e confere
  SPEC-001-02, SPEC-001-13 e SPEC-001-14 contra esse Mealie.

## Fora de escopo

- Comandos e flags gerados da spec e arquivo de apelidos (fatia 2).
- Login e token no chaveiro; envio de credencial do registro (fatia 3).
- Servidor MCP (fatia 4).
- Busca automática de todas as páginas (fatia 5).
- Upload de arquivos (fatia 6).
- Swagger 2.0 (fatia 7): nesta fatia é só recusado (SPEC-001-05).
- Login pelo navegador, OAuth2/Entra ID (fatia 8).
- Validação de parâmetros e corpo contra o schema antes do envio.
- NetBox (3.0, 1.256 operações) e outras specs grandes: teste de escala
  posterior, sem critério de desempenho aqui.
- Compartilhar registros entre máquinas ou usuários, e importar/exportar
  registros.
- Mudar a regra atual de quando o token do `gh` é enviado.
- No `servers` do caminho ou da operação (issue #6): confirmar uma vez e gravar
  outra origem como permitida; avisar em `api add` ou `api refresh` quantas
  operações seriam recusadas; mudar como a base é escolhida no uso direto por
  arquivo (hoje sem trocar variáveis do `servers` da raiz); `schemes` de
  operação no Swagger 2.0 (SPEC-007-10).
  _Emenda (issue #93, 2026-12-29): sai daqui "escolher item da lista ou valor
  de variável por flag", agora coberto pela SPEC-011. (Autorizado pelo Ian em 2026-12-29, issue #93.)_

## Questões em aberto

Nenhuma. As oito dúvidas do rascunho foram decididas em 2026-12-05: o Ian
aprovou as recomendações sem mudanças (SPEC-001-23 a 25 e 28 a 33).

As quatro de `servers` do caminho ou da operação (issue #6) foram decididas
pelo Ian em 2026-12-21, todas como recomendado (opção A):

1. **API registrada com `--server`:** a origem de comparação é a informada no
   registro; outra origem é recusada (SPEC-001-40). Descartado: o endereço
   do registro vencer o da operação, que podia chamar o prefixo errado.
2. **Uso direto, sem registro:** compara com a base que esse uso já tem; sem
   base, pede `--server` (SPEC-001-43). Descartado: aceitar o endereço da
   operação, que deixaria a spec escolher o host.
3. **Endereço relativo:** resolve contra a base, e sem `/` inicial não é
   utilizável (SPEC-001-44 e 45). Descartado: resolver contra a URL da spec,
   que falha com spec em arquivo ou em outra origem.
4. **Vários itens:** vale o primeiro utilizável na mesma origem da base
   (SPEC-001-48). Descartado: considerar só o primeiro utilizável.

## Notas de estado

**`servers` do caminho ou da operação (issue #6): implementada em
2026-12-21.** SPEC-001-34 a 54 têm teste automático, com servidores locais e
endereços de exemplo; SPEC-001-55 (PR #52) ganhou teste no comando gerado, em
`call` e na tool. A regra fica nesta spec porque decide para onde a chamada
vai, com ou sem credencial. Item com query ou fragmento conta como não
utilizável (decidido na aprovação do plano). Na mesma origem, a URL sai com o
esquema, o host e a porta escritos como na base. Conferido: o registro gravado
preserva `servers` de caminho e de operação, também com `$ref` externo e path
item por `$ref`. Não exercitado: nenhuma API real com `servers` de caminho ou
de operação foi chamada (uma spec real de AAP declara esse caso, na mesma
origem e com outro prefixo), e o e2e não rodou localmente.

O restante foi implementado em 2026-12-05 (ramo `docs/spec-fatia-1`). Os critérios 01 a 33
têm teste automático (`go test ./...`), exceto o que segue.

- **Mealie `v3.32.0` (01, 02, 03, 13, 14, 27).** O e2e rodou no CI contra o
  Mealie `v3.32.0` no commit `c07758d`, segundo a sessão principal (não
  conferido pelo `implementador`). Os commits seguintes, a partir do
  `5450090`, ainda dependem do CI final. Localmente, o mesmo teste passou
  contra a spec `nightly` de `demo.mealie.io` servida por `http.server`:
  288 operações, `openapi: 3.1.0`, sem `servers`, nenhum tipo vazio em
  `show`.
- **SPEC-001-04, API REST do GitHub:** conferido só localmente: a descrição
  3.0 (14 MB, do `main` de `github/rest-api-description`) abre e lista
  1.288 operações. Sem teste automático.
- **SPEC-001-22, pergunta `s/N`:** exercitada só num pseudo-terminal
  (`script`): `N` não grava, `s` grava. Não testada num terminal operado
  por pessoa. Recusa sem terminal e `--yes` têm teste automático.
- **SPEC-001-24, caminho absoluto em spec remota:** a biblioteca o trata
  como arquivo; a política recusa antes de ler o disco, com a referência na
  mensagem.
- **SPEC-001-05, patch não listado pela kin-openapi** (ex.: `3.1.9`): é
  aceito, mas a biblioteca o carrega com a semântica da 3.0; os avisos de
  validação usam as regras da 3.1.
- Não exercitados: Windows e macOS; redirecionamento entre origens só em
  teste unitário. Pendências registradas na issue #6.
