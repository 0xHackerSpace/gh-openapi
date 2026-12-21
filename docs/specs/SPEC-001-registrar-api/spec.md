---
id: SPEC-001
titulo: Abrir OpenAPI 3.1 e registrar uma API por nome
status: implementada
verificacao: automatizada
origem: fluxo
criado_em: 2026-12-05
atualizado_em: 2026-12-05
implementado_por:
  - internal/spec/spec.go
  - internal/registry/registry.go
  - cmd/api.go
  - cmd/cmd.go
  - cmd/list.go
  - cmd/show.go
  - cmd/call.go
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
  comando gerado, em `call` e na tool MCP. (Decisão do Ian em 2026-12-21; 34 a
  54 estão reservados à proposta de `servers` por operação, issue #6.)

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

## Questões em aberto

Nenhuma. As oito dúvidas do rascunho foram decididas em 2026-12-05: o Ian
aprovou as recomendações sem mudanças (SPEC-001-23 a 25 e 28 a 33).

## Notas de estado

Implementada em 2026-12-05 (ramo `docs/spec-fatia-1`). Todos os critérios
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
