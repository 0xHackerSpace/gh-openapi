---
id: SPEC-001
titulo: Abrir OpenAPI 3.1 e registrar uma API por nome
status: rascunho
verificacao: ausente
origem: fluxo
criado_em: 2026-12-05
atualizado_em: 2026-12-05
implementado_por: []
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
ou URL continua funcionando como hoje.

**Gerir registros.** A pessoa lista as APIs registradas, vê os detalhes de
uma, remove uma e atualiza uma a partir da origem. Na atualização, a
extensão mostra o que mudou (endereço base, número de operações, versão da
API) antes de gravar; mudança de host do endereço base exige confirmação
explícita.

**Segurança do registro.** O host que recebe as chamadas de uma API
registrada vem do registro, fixado e mostrado no momento em que a pessoa
registrou ou atualizou, e não de uma releitura silenciosa da spec remota.
A spec registrada não usa referências (`$ref`) a recursos fora da origem
permitida (ver questões em aberto). URL de origem com credencial embutida
é recusada.

O comportamento atual de autenticação (token do `gh` só para o host que
o `gh` conhece) não muda nesta fatia.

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
  `show`, `call`, `help` e os comandos de gestão desta spec) são recusados.
- **SPEC-001-10** — Registrar um nome que já existe não altera o registro
  existente, salvo pedido explícito de substituição.
- **SPEC-001-11** — O registro sobrevive ao fim do processo e vale em
  qualquer diretório de trabalho do mesmo usuário.
- **SPEC-001-12** — Nenhum registro contém token, senha ou header de
  autenticação; uma URL de origem com credencial embutida
  (`https://user:senha@host/...`) é recusada.

### Usar pelo nome

- **SPEC-001-13** — `list`, `show` e `call` aceitam o nome registrado no
  lugar da spec, com o mesmo resultado de passar a spec registrada.
- **SPEC-001-14** — Com o nome do Mealie registrado, `call --dry-run` de
  uma operação mostra a URL formada pelo endereço base do registro mais o
  caminho da operação.
- **SPEC-001-15** — Passar caminho de arquivo ou URL continua funcionando
  em `list`, `show` e `call`, sem exigir registro.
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
  no registro, com mensagem que aponta a referência.
- **SPEC-001-25** — Origem `http://` (sem TLS) é aceita, com aviso visível
  no registro e nos detalhes da API.
- **SPEC-001-26** — Nenhuma saída de registro, listagem, detalhes ou erro
  imprime credencial (do `gh` ou de qualquer header).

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

**[PRECISA ESCLARECER] De onde vem o endereço base (o host que vai
receber credencial na fatia 3).** O Mealie, como app FastAPI, pode publicar
a spec sem `servers` absoluto. Alternativas:
(a) sempre informado pela pessoa no registro;
(b) o primeiro `servers` absoluto da spec; se faltar ou for relativo,
derivado da URL de origem; se a origem for arquivo, obrigatório informar;
(c) só da spec, e falha se não houver absoluto.
(a) é o mais explícito, mas pesa no caso comum; (c) não serve ao Mealie.
**Recomendação: (b)**, com o endereço sempre mostrado no registro
(SPEC-001-06) e fixado nele (SPEC-001-23), e opção de informar
explicitamente para sobrescrever.

**[PRECISA ESCLARECER] Guardar cópia da spec ou só a referência.**
(a) Guardar cópia no registro: uso offline, rápido, e a spec remota não
muda o comportamento sem atualização explícita; custa espaço e pode ficar
desatualizada.
(b) Guardar só a origem e reler a cada uso: sempre atual, mas depende de
rede e deixa a spec remota trocar operações e `servers` sem a pessoa ver.
**Recomendação: (a)**. SPEC-001-17, SPEC-001-21 e SPEC-001-22 assumem
essa escolha.

**[PRECISA ESCLARECER] Referências externas (`$ref`).** Hoje a extensão
segue `$ref` externos livremente, o que deixa uma spec remota apontar para
arquivo local ou outro host. Alternativas:
(a) spec remota só referencia a mesma origem (esquema, host e porta);
spec local só referencia arquivos sob a pasta dela; tudo resolvido no
registro;
(b) proibir qualquer `$ref` externo;
(c) manter como está.
(b) quebra specs divididas em vários arquivos; (c) permite ler arquivo
local a partir de spec remota. **Recomendação: (a)**, que é o que
SPEC-001-24 descreve.

**[PRECISA ESCLARECER] `--server` em `call` com API registrada.** Hoje
`--server` troca o servidor. Com nome registrado:
(a) continua permitido, e na fatia 3 a credencial da API nunca acompanha
um host diferente do registrado;
(b) proibido para APIs registradas;
(c) permitido sem restrição.
(c) vaza o token na fatia 3; (b) atrapalha testar outro ambiente.
**Recomendação: (a)**, registrando já aqui que a fatia 3 deve cumprir essa
regra.

**[PRECISA ESCLARECER] Ambiguidade entre nome e arquivo.** Se existir um
arquivo chamado `mealie` na pasta atual e também uma API registrada
`mealie`, qual vale? (a) o registro sempre vence; (b) o arquivo vence;
(c) erro pedindo `./mealie` ou outro desambiguador.
**Recomendação: (a)**, porque o nome é a forma principal de uso; para o
arquivo basta `./mealie`.

**[PRECISA ESCLARECER] Origem `http://`.** O Mealie de teste (CI e
firepanda) roda sem TLS. (a) aceitar com aviso; (b) aceitar só para
`localhost` e rede privada; (c) recusar. **Recomendação: (a)**, como em
SPEC-001-25; endurecer na fatia 3, quando houver credencial, se for o caso.

**[PRECISA ESCLARECER] Spec 3.1 com erros de validação.** Specs reais
costumam ter pequenos desvios do padrão. (a) registrar se a spec é
utilizável e mostrar os avisos; (b) recusar qualquer spec que não passe
na validação completa. **Recomendação: (a)**; (b) arrisca recusar o
próprio Mealie.

**[PRECISA ESCLARECER] Nome dos comandos de gestão.** Opções:
(a) um grupo `gh openapi api add|list|show|remove|refresh`, no estilo de
`gh alias`; (b) comandos soltos `register`, `apis`, `unregister`,
`refresh`. **Recomendação: (a)**: reserva só um nome (`api`) contra
SPEC-001-09 e deixa espaço para a fatia 2 usar `gh openapi <nome> ...`.

## Notas de estado

Ainda não implementada. Fatos sobre o Mealie (288 operações, OpenAPI 3.1,
falha em `exclusiveMinimum` com a biblioteca atual) vêm do briefing e não
foram reconferidos nesta spec; a ausência de `servers` absoluto na spec do
Mealie é suposição, a confirmar pelo `especialista-openapi`.
