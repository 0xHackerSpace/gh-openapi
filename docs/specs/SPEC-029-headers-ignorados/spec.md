---
id: SPEC-029
titulo: Headers que a OAS manda ignorar e header repetido só na caixa
status: implementada
verificacao: automatizada
origem: issue
criado_em: 2027-01-01
atualizado_em: 2027-01-02
implementado_por:
  - internal/spec/ignorados.go
  - internal/spec/spec.go
  - internal/invoke/invoke.go
  - cmd/ignorados.go
  - cmd/generated.go
  - cmd/call.go
  - cmd/show.go
---

# SPEC-029 — Headers que a OAS manda ignorar e header repetido só na caixa

Issue de origem: 0xHackerSpace/gh-openapi#131. O caso ficou fora da
SPEC-026 pela decisão 7 dela.

## Intenção

São dois defeitos, ambos em parâmetros de header.

**1. Headers que a OAS manda ignorar.** A OAS 3.x diz que um parâmetro
com `in: header` e nome `Accept`, `Content-Type` ou `Authorization` deve
ser ignorado. O motivo: esses headers já vêm de outro lugar da
especificação. O `Content-Type` vem do `requestBody`, o `Accept` vem das
respostas e o `Authorization` vem dos esquemas de segurança. Neste texto,
esse parâmetro é um **header ignorado**.

Pela leitura do código (nada foi executado), a extensão trata hoje o
header ignorado como um parâmetro comum nas entradas e no envio:

- **`Content-Type`.** O parâmetro ganha a flag `--content-type` e uma
  propriedade na tool. O valor informado parece substituir o tipo que a
  extensão tira do corpo JSON. A requisição pode então sair com um corpo
  JSON e um `Content-Type` que diz outra coisa. A validação do corpo usa
  o `Content-Type` enviado, e por isso o que é conferido pode não ser o
  que a extensão montou.
- **`Authorization`.** Quando nenhum esquema enviável usa esse header, o
  parâmetro ganha a flag `--authorization` e a propriedade `Authorization`
  na tool. O agente pode então mandar uma credencial como argumento de
  tool. Isso contraria a decisão do `CLAUDE.md` de que o token nunca é
  parâmetro de tool. Quando um esquema enviável usa o header, o parâmetro
  já fica sem flag e fora da tool (SPEC-003-36), mas o `call -p` ainda o
  informa (SPEC-016-15).
- **`Accept`.** O parâmetro ganha flag e propriedade na tool, e o valor
  informado é enviado.
- **Validação.** A validação de parâmetros da kin-openapi v0.154.0 (a
  do `go.mod`) já ignora os três headers: compara o nome pela forma
  canônica do header, sem diferenciar caixa, e não confere nem o schema
  nem o `required` deles (achado do `especialista-openapi`). A conferência
  à parte que a extensão faz só cobre path e query. Por isso a validação
  desses três headers não muda. O que esta spec muda é a flag, o `-p`, a
  propriedade na tool e o envio.

**2. Header repetido só na caixa.** O nome de um header HTTP não
diferencia caixa (RFC 9110). Já o OpenAPI trata um parâmetro pelo par
`name` + `in`, com a caixa exata. Se o path item declara o header `X-A` e
a operação declara `x-a`, a OAS os trata como parâmetros distintos, e a
declaração da operação não substitui a do path item. A operação fica com
dois parâmetros para o mesmo header HTTP. Pela leitura:

- os dois perdem a flag, porque a forma normal do nome se repete;
- a tool ganha duas propriedades, `X-A` e `x-a`;
- a requisição leva um header só, com o valor do último declarado;
- o valor é conferido contra os dois schemas, e o `required` de um fica
  satisfeito pelo valor do outro.

Esse é o defeito que a SPEC-026 corrigiu para o nome exato: o valor vai a
um lugar que a pessoa não pediu, ou é recusado por uma regra que não é a
dela.

Alternativas descartadas:

- **Manter como hoje e só documentar.** O `Authorization` seguiria como
  parâmetro de tool, e o `Content-Type` poderia contradizer o corpo
  enviado.
- **Recusar a especificação inteira.** Uma spec com esses headers é
  válida pela OAS e tem outras operações utilizáveis.

## Comportamento esperado

**Header ignorado (decisões 1 e 3).** Um parâmetro de header cujo nome é
`Accept`, `Content-Type` ou `Authorization`, em qualquer caixa, não é
parâmetro da operação em nenhuma das duas interfaces. Vale com o
parâmetro declarado por `schema` ou por `content`. Ele não tem flag nem
propriedade na tool, e o schema dele nunca é conferido. O `required` dele
não recusa a chamada, e ele não é destino real na regra de homônimos da
SPEC-026. Nome que só contém um dos três (`Accept-Language`, `X-Accept`)
não é header ignorado.

**O que o substitui.** Na requisição, esses três headers seguem vindo de
onde vêm hoje:

- o `Content-Type`, do formato do corpo (SPEC-006, SPEC-017). O corpo é
  validado por esse `Content-Type`;
- o `Authorization`, da credencial (SPEC-003, SPEC-016);
- os três, do `-H` da CLI, com as regras de hoje (SPEC-003-24, o
  `-H "Content-Type"` da SPEC-006 e o `-H "Accept"` da SPEC-024-12).

A extensão não passa a enviar `Accept` sozinha.

**`-p` no header ignorado (decisão 2).** `-p Accept=v`, `-p
header:Content-Type=v` e as formas com outra caixa são recusados sem
requisição, no comando gerado e no `call`, também com `--dry-run`. A
mensagem diz que a especificação manda ignorar esse header e aponta o
`-H`. Ela não repete o valor informado.

**Ajuda e `show` (decisão 5).** A ajuda do comando gerado e o `show`
mostram o header ignorado como ignorado, com o motivo e o `-H`. A tool não
o menciona.

**Swagger 2.0 (decisão 4).** A mesma regra vale para uma spec Swagger 2.0.
Nela, o `Content-Type` vem do `consumes`, o `Accept` vem do `produces` e o
`Authorization` vem do `securityDefinitions`.

**Header repetido só na caixa (decisões 6 e 7).** Dois parâmetros de
header cujos nomes só diferem na caixa são o mesmo header HTTP (RFC
9110):

- se um vem do path item e o outro da operação, vale só o da operação,
  como na substituição de hoje pelo nome exato (decisão 6);
- se os dois estão no mesmo nível (os dois no path item ou os dois na
  operação), eles viram um header só na CLI e na tool: uma flag, um `-p`
  e uma propriedade, com o nome do primeiro declarado. O valor vai uma vez
  e é conferido contra os dois schemas. O header é obrigatório se um dos
  dois for `required` (decisão 7).

O header que sobra segue as regras de um parâmetro de header comum: a
flag, o `-p`, a propriedade na tool, a validação e o `-H`. Um header
ignorado que aparece repetido só na caixa continua ignorado.

## Critérios de aceitação

Nos exemplos, uma spec 3.1 sem segurança tem as operações abaixo, salvo o
que o critério disser.

- **`POST /h`**: um corpo `application/json` com schema `type: object`, e
  os headers:
  - `Accept`, com `enum: [application/xml]`;
  - `Content-Type`, com `enum: [text/plain]`;
  - `Authorization`, com `pattern: ^Basic `;
  - `X-Outro`, `string`.
- **`POST /c`**, a **operação de controle**: igual a `/h`, mas só com o
  header `X-Outro`.

"Sem requisição" é conferido por um servidor de teste que recebe zero
requisições. "Igual à do controle" compara a requisição recebida: método,
URI, headers e corpo.

### Caracterização

- **SPEC-029-01** — Um teste rodado na `main` em 0ebeb9a, antes de
  qualquer mudança, registra o comportamento de hoje:
  - (a) o comando gerado de `/h` tem as flags `--accept`,
    `--content-type` e `--authorization`, e a tool tem as propriedades
    `Accept`, `Content-Type` e `Authorization`;
  - (b) `--content-type text/plain` com um corpo JSON envia
    `Content-Type: text/plain`;
  - (c) o valor de `--authorization` e o da propriedade `Authorization`
    vão no header;
  - (d) com `Content-Type` `required: true` e não informado, a chamada
    de `/h` com corpo não é recusada;
  - (e) com o header `X-A` no path item e o `x-a` na operação, nenhum dos
    dois tem flag, a tool tem as duas propriedades, e um só valor vai na
    requisição;
  - (f) numa spec Swagger 2.0 com os três headers declarados,
    `required: true` e não informados, a chamada não é recusada. Isso é
    inferido da conversão pela `openapi2conv`, não executado.

  Se o teste contradisser um desses itens, o plano registra o que foi
  visto antes da correção.

### Header ignorado na CLI

- **SPEC-029-02** — O comando gerado de `/h` não tem as flags `--accept`,
  `--content-type` e `--authorization`. Cada uma é recusada como flag
  desconhecida (SPEC-002-23). A flag `--x-outro` segue existindo.
- **SPEC-029-03** — A ajuda do comando gerado de `/h` e o `show` de `/h`
  listam os três headers como ignorados pela especificação, com o `-H`
  como forma de enviá-los (decisão 5). O `X-Outro` aparece como hoje.
- **SPEC-029-04** — Estas formas são recusadas sem requisição, também com
  `--dry-run`, no comando gerado e no `call`: `-p Accept=v`,
  `-p content-type=v`, `-p Authorization=v` e `-p header:Authorization=v`.
  A mensagem diz que o header é ignorado pela especificação e cita o
  `-H`. Ela não contém `v` (decisão 2).
- **SPEC-029-05** — O comando gerado e o `call` de `/h`, com um corpo JSON
  válido e sem `-H`, fazem uma requisição igual à do controle. O
  `Content-Type` é `application/json`, e o corpo é validado por ele. Os
  headers `Accept` e `Authorization` não vão.
- **SPEC-029-06** — Com `-H "Accept: text/html"`,
  `-H "Authorization: Bearer x"` e `-H "Content-Type: application/json"`,
  a requisição de `/h` é igual à do controle com o mesmo `-H`. Vale mesmo
  quando o valor não cumpre o `enum` ou o `pattern` declarado.
- **SPEC-029-07** — Com os três headers de `/h` `required: true` e nenhum
  informado, a chamada com corpo é enviada, e a requisição é igual à do
  controle. Com o `Authorization` de `pattern` que a extensão avisa não
  conferir (ex.: `^(?!z).*$`), esse aviso não aparece.

### Credencial

- **SPEC-029-08** — Numa operação com segurança `bearer`, com o header
  `Authorization` declarado como parâmetro e com login gravado, a
  requisição leva `Authorization: Bearer <login>`, como hoje. Com
  `-H "Authorization: ..."`, vai o valor do `-H`, como na SPEC-003-24. A
  linha de autenticação da ajuda (SPEC-003-36) segue igual. Nesse caso, a
  ajuda, o `show` e a recusa do `-p` (SPEC-029-03 e 04) apontam o login,
  a variável e o `-H`, como o texto de credencial de hoje, e não só o
  `-H`. O critério também vale com `testdata/auth.yaml`.
- **SPEC-029-09** — Numa operação com segurança `apiKey` no header
  `X-API-Key`, declarado como parâmetro, o comportamento é o de hoje
  (SPEC-003-36, SPEC-016-15, SPEC-026-18). Só os três nomes mudam.

### Tool MCP

- **SPEC-029-10** — O schema de entrada da tool de `/h` não tem
  propriedade para `Accept`, `Content-Type` ou `Authorization`, em nenhuma
  forma (nem `header_...`). A tool com `{"Authorization": "x"}`, ou com
  `{"Content-Type": "x"}`, é recusada sem requisição como chave
  desconhecida (SPEC-004-14). O texto do erro não contém `x`.
- **SPEC-029-11** — A tool de `/h` com um `body` válido faz uma requisição
  igual à da tool do controle. SPEC-029-07 vale pela tool.

### Homônimos, caixa e nomes parecidos

- **SPEC-029-12** — Numa operação com o query `Accept` e o header
  `Accept`, o nome `Accept` não é ambíguo, porque o header é ignorado. O
  query tem a flag `--accept`, `-p Accept=v` e a propriedade `Accept` na
  tool. O valor vai só à query. `-p header:Accept=v` é recusado como em
  SPEC-029-04.
- **SPEC-029-13** — SPEC-029-02, 04, 05, 07 e 10 valem com os headers
  chamados `accept`, `CONTENT-TYPE` e `authorization` (decisão 3).
- **SPEC-029-14** — Os headers `Accept-Language`, `X-Accept` e
  `Content-Type-Options`, declarados numa operação, têm flag, `-p`,
  propriedade na tool e validação, como hoje.

### Swagger 2.0

- **SPEC-029-15** — Numa spec Swagger 2.0, com uma operação de
  `consumes: [application/json]` e os headers `Accept`, `Content-Type` e
  `Authorization` declarados como parâmetros, valem SPEC-029-02, 04, 05,
  07 e 10 (decisão 4).

### Header repetido só na caixa

- **SPEC-029-16** — Numa operação em que o path item declara o header
  `X-A` (`string`, `enum: [a]`) e a operação declara o `x-a`
  (`integer`), existe um só parâmetro, o `x-a` da operação:
  - ele tem a flag `--x-a`, o `-p x-a` e a propriedade `x-a` na tool;
  - a ajuda, o `show` e o schema da tool não citam o `X-A`;
  - `--x-a 7` envia o header `x-a: 7` uma vez;
  - `--x-a a` é recusado sem requisição, com o erro nomeando `--x-a`;
  - `-H "X-A: 7"` é validado só contra o `integer`.

  O resultado é o mesmo em qualquer ordem de declaração (decisão 6).
- **SPEC-029-17** — Numa operação que declara, nesta ordem, os headers
  `X-A` (`string`, `enum: ["1", "2"]`) e `x-a` (`integer`, `required: true`)
  no mesmo nível (decisão 7):
  - existe uma flag só, `--x-a`, e uma propriedade só na tool, `X-A`;
    `-p X-A` e `-p header:x-a` informam o mesmo header;
  - a ajuda, o `show` e o schema da tool mostram um header só;
  - `--x-a 1` envia o header uma vez;
  - `--x-a 3` e `--x-a a` são recusados sem requisição;
  - sem o header, a chamada é recusada pela falta dele.
- **SPEC-029-18** — Com o header `X-A` no path item, o `x-a` na operação
  e o query `x-a`, as flags, o `-p`, as propriedades da tool e a
  requisição são iguais aos da mesma operação sem o `X-A` no path item.
- **SPEC-029-19** — Com o header `Content-Type` no path item e o
  `content-type` na operação, nenhum dos dois é parâmetro (SPEC-029-02 e
  10). O mesmo vale com os dois no mesmo nível.

### Dry-run e compatibilidade

- **SPEC-029-20** — Em `--dry-run`, a saída de SPEC-029-05, 06 e 16 mostra
  a mesma requisição que seria enviada. O `Authorization` segue mascarado
  como na SPEC-003-34.
- **SPEC-029-21** — Fora dos três nomes e do header repetido só na caixa,
  as flags, a ajuda, o schema das tools e as requisições são iguais aos
  de antes. Isso inclui as operações de `e2e/testdata/mealie-min.yaml`,
  `testdata/paginacao-30.yaml` e `testdata/upload-30.yaml`. Os testes
  existentes passam. As exceções são os que fixam o comportamento antigo
  dos três nomes, como `TestCallAuthorizationPorParametro`, ajustados a
  esta spec. `go.mod` e `go.sum` ficam sem diff contra a `main`.

### Parâmetro com `content`

- **SPEC-029-22** — Com os headers `Content-Type`, `Accept` e
  `Authorization` de `/h` declarados com `content` (ex.:
  `content: {text/plain: {schema: {type: string}}}`) em vez de `schema`,
  valem SPEC-029-02, 03, 04, 05 e 10.

## Compatibilidade

- **CLI, flags.** `--accept`, `--content-type` e `--authorization`
  somem das operações que declaram esses headers. Quem as usa passa a
  usar `-H`.
- **CLI, `-p`.** `-p Accept=`, `-p Content-Type=` e `-p Authorization=`
  passam a ser recusados (decisão 2). No `call`, `-p Authorization=v`
  informa hoje o header (SPEC-016-15, SPEC-003-42). Passa a ser recusado,
  e o `-H` segue valendo.
- **Tool.** As propriedades dos três headers somem do schema. Um agente
  que as usa recebe a recusa de chave desconhecida. Numa API que declara o
  `Authorization` como parâmetro, mas não tem esquema de segurança
  enviável, a tool deixa de ter como autenticar. O login e a variável de
  ambiente exigem um esquema na spec. É a consequência da decisão do
  `CLAUDE.md` de que o token nunca é parâmetro de tool.
- **Envio.** O `Content-Type` passa a vir só do corpo (ou do `-H`), e o
  corpo é validado por ele. A validação dos três headers não muda: a
  kin-openapi já os ignora.
- **Header repetido só na caixa.** Com um no path item e outro na
  operação, o header ganha uma flag, e a tool perde a propriedade do path
  item. Com os dois no mesmo nível, o header ganha uma flag, e a tool
  perde a propriedade do segundo declarado.
- **Swagger 2.0 (decisão 4).** A spec 2.0 que usa o header
  `Authorization` como único meio de autenticação perde a flag e a
  propriedade na tool. Pela CLI, segue o `-H`.

## Fora de escopo

- Nomes que diferem só na caixa entre `in` diferentes (header `X-A` e
  query `x-a`). Seguem como na SPEC-026 (fora de escopo lá).
- A extensão passar a enviar `Accept` a partir das respostas.
- O `Content-Type` em `encoding.headers` de multipart e nos headers de
  resposta, que a OAS também manda ignorar.
- Outros headers que a extensão ou o cliente HTTP controlam
  (`Proxy-Authorization`, `Cookie`, `Host`, `Content-Length`).
- Mudar as regras do `-H` (SPEC-003-24, SPEC-006, SPEC-024-12).
- Cookie por parâmetro (SPEC-016, SPEC-023).

## Questões em aberto

**[RESOLVIDA] 1. O que "ignorado" quer dizer.**

- (A) O header ignorado some das duas interfaces. Ele fica sem flag e
  sem propriedade na tool, não é validado, não conta como `required` e
  não é destino real na regra de homônimos. O `-H` segue valendo.
- (B) Ignorar só o `Content-Type` e o `Authorization`, e manter o
  `Accept` como parâmetro comum.
- (C) Manter os três como hoje e só avisar na ajuda e no `show`.

**Recomendação: (A).** É o que a OAS diz, e resolve os dois riscos: o
`Content-Type` que contradiz o corpo e a credencial como argumento de
tool. (B) deixa uma exceção à regra da OAS sem ganho de segurança:
`Accept` pelo `-H` já funciona. (C) mantém o `Authorization` como
parâmetro de tool.

Custo de (A): numa API que declara o `Authorization` como parâmetro e
não tem esquema enviável (ex.: só `basic`, ou nenhum esquema), a tool
fica sem como autenticar, e a CLI só tem o `-H`. O login e a variável
exigem um esquema enviável. Com (A), o `seguranca` entra na revisão.

**[RESOLVIDA] 2. `-p` num header ignorado.** Hoje, no `call`,
`-p Authorization=v` envia o header.

- (A) Recusar sem requisição, com uma mensagem que diz que o header é
  ignorado e aponta o `-H`, sem repetir o valor (SPEC-029-04).
- (B) Recusar como um parâmetro inexistente qualquer.
- (C) Seguir enviando pelo `-p`, sem validar.

**Recomendação: (A).** A pessoa vê o header na spec. Uma mensagem de
"não existe" a confundiria, e o `-H` é a saída que já existe. (C) mantém
dois caminhos para o mesmo header, um deles fora da regra.

**[RESOLVIDA] 3. Caixa dos três nomes.**

- (A) Casam sem diferenciar caixa (`accept`, `CONTENT-TYPE`).
- (B) Só com a caixa exata que a OAS escreve.

**Recomendação: (A).** A OAS 3.0 e 3.1 listam os três nomes com a caixa
exata, e não dizem se `accept` também é ignorado. A base de (A) é outra:
o nome de header HTTP não diferencia caixa (RFC 9110), a OAS 3.2 segue a
RFC em "Parameter Locations", e a kin-openapi já ignora os três sem
diferenciar caixa na validação. Com (B), o `authorization` minúsculo
seguiria como parâmetro de tool.

**[RESOLVIDA] 4. Swagger 2.0.** A regra de ignorar é da OAS 3.x. A
Swagger 2.0 não a tem.

- (A) Vale também para a 2.0 (SPEC-029-15).
- (B) Só para a 3.x. A 2.0 segue como hoje.

**Recomendação: (A).** Na 2.0, o `consumes`, o `produces` e o
`securityDefinitions` têm o mesmo papel, e o conflito é o mesmo. O
`Authorization` como parâmetro de tool é o mesmo risco. A extensão
converte a 2.0 pela `openapi2conv`, e por isso a kin-openapi já ignora
esses headers na validação da 2.0 também. Isso é inferido, não executado
(SPEC-029-01 (f)). O custo: uma spec 2.0 antiga que usa o header
`Authorization` como único meio de autenticação perde a flag e a tool.
Pela CLI, segue o `-H`.

**[RESOLVIDA] 5. Header ignorado na ajuda e no `show`.**

- (A) Aparece como ignorado, com o motivo e o `-H` (SPEC-029-03).
- (B) Some sem aviso.

**Recomendação: (A).** Quem lê a spec vê o header declarado, e o sumiço
calado parece defeito. A tool não o menciona, para não oferecer ao
agente um caminho que ele não tem.

**[RESOLVIDA] 6. Header repetido só na caixa, um no path item e outro
na operação.**

- (A) Vale só o da operação, como na substituição pelo nome exato
  (SPEC-029-16).
- (B) Seguem os dois, como hoje.

**Recomendação: (A).** A OAS trata `X-A` e `x-a` como parâmetros
distintos (nome e lugar, com caixa exata) e não manda substituir. A base
de (A) é a RFC 9110: os dois são o mesmo header HTTP, e a requisição só
pode levar um valor. A extensão aplica a eles a mesma substituição do
nome exato, em que a operação vence o path item.

**[RESOLVIDA] 7. Header repetido só na caixa, os dois no mesmo nível.**

- (A) Viram um header só: uma flag, um `-p` e uma propriedade, com o nome
  do primeiro declarado. O valor é conferido contra os dois schemas, e o
  header é obrigatório se um deles for (SPEC-029-17).
- (B) A chamada da operação é recusada sem requisição, com uma mensagem
  que nomeia as duas declarações.
- (C) Vale só o último declarado, com um aviso.

**Recomendação: (A).** Pela OAS, são dois parâmetros distintos. Pela RFC
9110, são o mesmo header HTTP, e o valor vai ao único lugar possível.
Conferir contra os dois schemas não escolhe um deles às cegas. (B) deixa
inutilizável uma operação válida pela OAS, a mesma alternativa que a
SPEC-026 descartou. (C) ignora uma regra que o autor da spec escreveu.

## Decisões do dono

1. **O que "ignorado" quer dizer.** (A): o header ignorado some das duas interfaces (flag, `-p`, tool, validação e `required`), e o `-H` segue valendo; o `seguranca` entra na revisão. Decidido pelo Ian em 2027-01-02.
2. **`-p` num header ignorado.** (A): recusado sem requisição, com mensagem que aponta o `-H` (ou o login e a variável, com esquema enviável) e não repete o valor. Decidido pelo Ian em 2027-01-02.
3. **Caixa dos três nomes.** (A): casam sem diferenciar caixa, pela RFC 9110 e pelo comportamento da kin-openapi. Decidido pelo Ian em 2027-01-02.
4. **Swagger 2.0.** (A): a mesma regra vale para a 2.0. Decidido pelo Ian em 2027-01-02.
5. **Ajuda e `show`.** (A): o header aparece como ignorado, com o motivo e o `-H`; a tool não o menciona. Decidido pelo Ian em 2027-01-02.
6. **Caixa diferente entre path item e operação.** (A): vale só o da operação. Decidido pelo Ian em 2027-01-02.
7. **Caixa diferente no mesmo nível.** (A): um header só, com o nome do primeiro declarado, conferido contra os dois schemas e obrigatório se um deles for. Decidido pelo Ian em 2027-01-02.

## Emendas necessárias

Aplicadas na implementação (2027-01-02) nas SPEC-002, SPEC-003, SPEC-016 e
SPEC-026, e nos guias.

- **SPEC-002**, parágrafo "Flags": o header ignorado não vira flag, e o
  header repetido só na caixa tem uma flag só.
- **SPEC-003-36**: o header `Authorization` declarado como parâmetro é
  ignorado (SPEC-029), e não mais o parâmetro de credencial. O header do
  `apiKey` segue a SPEC-003-36.
- **SPEC-003-42**: a parte "`-p`" deixa de existir para o
  `Authorization`. O `-H` segue.
- **SPEC-016-15**: o `-p` no header de um esquema deixa de valer para o
  `Authorization` (decisão 2). Vale para os outros headers de esquema.
- **SPEC-026**, "Fora de escopo" e decisão 7: o item passa a ser tratado
  nesta spec.
- Guias `docs/comandos-gerados*.md`, `docs/servidor-mcp*.md` e
  `docs/limitacoes*.md`: o plano confere o texto.

## Notas de estado

Rascunho de 2027-01-01 (`produto`), da `main` em 0ebeb9a. Aprovada pelo
Ian em 2027-01-02, com (A) nas 7 questões. No mesmo dia, o `produto`
aplicou os achados do `especialista-openapi`:

- a validação dos três headers, que a kin-openapi já ignora (Intenção e
  SPEC-029-01 (d));
- a base das questões 3, 6 e 7 na RFC 9110, e não na OAS;
- a validação da 2.0 pela `openapi2conv` (questão 4 e SPEC-029-01 (f));
- o parâmetro declarado com `content` (SPEC-029-22).

Lido: `CLAUDE.md`, `docs/specs/README.md`, o modelo e a SPEC-026 inteira.
Também o texto da SPEC-003-35, 36 e 42 e o da SPEC-016-15. Código lido
para situar o problema (não é o COMO):

- `internal/invoke/invoke.go`, `Prepare`:
  - o header de parâmetro vai por `extra.Set`, e `extra` é aplicado depois
    do `Content-Type` do corpo JSON. O do upload é posto depois, e vence;
  - o `-H` marca como informado todo header de mesmo nome sem caixa;
  - `validate` passa a requisição já com a credencial ao `openapi3filter`.
    O mapa `typed`, conferido à parte, só recebe path e query.
- `openapi3filter` (kin-openapi v0.154.0), `ValidateParameter`: ignora os
  três headers pela forma canônica do nome, inclusive o `required`
  (achado do `especialista-openapi`).
- `internal/catalog/catalog.go`, `params`: a flag é `norm(nome)`, em
  minúsculas. `X-A` e `x-a` repetem a flag e perdem as duas. O
  `Credential` só vale com um esquema enviável no header.
- `internal/mcpserver/schema.go`: `propNames` compara o nome com caixa
  exata, e `build` só tira o parâmetro de credencial.
- `internal/spec/spec.go:616-622`: o path item e a operação se juntam por
  `GetByInAndName`, com caixa exata.
- `internal/spec/homonimos.go`: `Destinations` compara o nome exato.
  `Qualified` compara o nome do header sem caixa.
- `cmd/generated.go` e `cmd/call.go`: o `-p` do header de credencial é
  recusado no comando gerado e aceito no `call`.
- Testes que fixam o comportamento de hoje:
  - `TestCallAuthorizationPorParametro` (`cmd/cmd_test.go`), com
    `-p authorization=meu` numa spec sem segurança;
  - `testdata/auth.yaml`, que declara o `Authorization` como parâmetro,
    com `bearer`;
  - `cmd/lista_vazia_test.go`, que confere o `-H "Accept: ..."`.
- `e2e/testdata/mealie-min.yaml` não declara nenhum dos três headers.

Não verificado:

- Nada foi executado. Este agente não tem `Bash`. O comportamento de
  hoje vem só da leitura e do achado do `especialista-openapi`, e
  SPEC-029-01 exige a caracterização antes da correção. O efeito do
  `Content-Type` do parâmetro na validação do corpo não foi executado. O
  comportamento na 2.0 é inferido da conversão.
- O texto da issue #131 não foi lido, por falta de `gh`. O escopo vem do
  pedido da sessão principal e da decisão 7 da SPEC-026.
- Não li `internal/mcpserver/server.go`, os guias de `docs/` nem a
  SPEC-002, a SPEC-004 e a SPEC-006 inteiras. As emendas de guia ficam
  para o plano.

### Resultado da T01 (2027-01-02, `implementador`, na 0ebeb9a)

Teste `TestIgnoradosCaracterizacao` (`cmd/ignorados_test.go`), verde na
base, nas variantes "sem" (spec sem `securitySchemes`) e "`X-Key`"
(`apiKey` em `X-Key`, `security: []`) do plano.

- **(a)** Confirmado na variante "`X-Key`": as três flags e as três
  propriedades existem. Na variante "sem", como o plano previa (seção 7):
  `--accept` e `--content-type` existem, o `Authorization` fica sem flag
  (`(no flag)` com o texto de login) e fora da tool.
- **(b) Contradiz a leitura.** `--content-type text/plain` com corpo `{}`
  **não** é enviado: a chamada é recusada sem requisição com
  `body: header Content-Type has unexpected value "text/plain"`. Vale
  pela flag, pelo `call -p Content-Type=text/plain` e pela tool, nas duas
  variantes. O `Content-Type` do parâmetro vai à validação do corpo, e o
  `/h` só declara `application/json`. O defeito descrito na Intenção
  existe quando o corpo também declara o tipo: com `requestBody` em
  `application/json` e `text/plain` (`type: string`), o corpo `{}` sai com
  `Content-Type: text/plain`, validado pelo schema de `text/plain`.
- **(c)** Confirmado na variante "`X-Key`" (flag, `call -p` e tool levam
  o valor ao header). Na variante "sem", como previsto: `unknown flag`, a
  tool dá `unknown parameter: Authorization`, e só o `call -p` envia.
- **(d)** Confirmado: com os três `required` ausentes e corpo, enviado
  com `Content-Type: application/json`.
- **(e)** Confirmado: `X-A` do path item e `x-a` da operação ficam sem
  flag (`flag name same as another parameter`), a tool tem as duas
  propriedades, e um valor só vai no header. Diferente da Intenção: com
  um só informado pelo `-p`, o schema do outro não bloqueia (`-p x-a=7` e
  `-p X-A=a` são enviados). Com os dois informados pela tool, o valor
  único é conferido contra os dois.
- **(f)** Confirmado: Swagger 2.0 com os três `required` ausentes,
  enviado.
- SPEC-029-14: `Accept-Language`, `X-Accept` e `Content-Type-Options`
  têm flag, `-p`, propriedade e recusa fora do `enum`.
- SPEC-029-09: `X-API-Key` do `auth.yaml` fica sem flag, com o texto de
  `api login a --scheme chaveApi`; `-p` do gerado recusado sem o valor;
  `call -p X-API-Key=v` enviado; tool sem a propriedade.
- `InputSchema` de `/h` (nas duas variantes), `/c` e (e) gravados em
  `schemasI`. O teste de `hashesCompat` (`TestHomonimosCaracterizacao`)
  passa na base.
- SPEC-029-05 e 11: na base, o `/h` sem flags já sai só com
  `Content-Type: application/json`, sem `Accept` nem `Authorization`.
  Pelo envio sem flags, são **C**, não **V**.

A sessão principal confirmou em 2027-01-02 que o plano segue: o rótulo de
(b) passa a ser a recusa de hoje (e não o envio com `text/plain`), e o teste
cobre também o corpo que declara `text/plain`, o único caso em que a base
enviava o corpo JSON com o `Content-Type` do parâmetro. O achado de (e) fica
registrado acima: na base, com um só header informado, o schema do outro não
bloqueava. SPEC-029-05 e 11 passam na base (rótulo **C**).

### Implementação (2027-01-02, `implementador`)

- `spec.Operations` tira o header ignorado de `Params` (vai a
  `Operation.Ignored`), substitui o header do path item pelo da operação sem
  caixa e junta os do mesmo nível (o segundo vai a `Operation.Folded`; o
  primeiro fica numa cópia com `Required` juntado). `invoke.route` usa a
  mesma `spec.Replaces`; `canonical` dá ao problema de header o nome de
  `Params`; o `pattern` dos de `Folded` entra nos avisos.
- O `-p` no header ignorado é recusado antes de `spec.Qualified` no gerado e
  no `call` (`cmd/ignorados.go`), e a ajuda e o `show` têm uma linha por
  header ignorado. `catalog.go`, `internal/mcpserver`, `swagger2.go` e
  `auth.go` não mudaram.
- Sem comparação de ponteiro com o parâmetro do documento no código (busca
  por `p.Value ==`, `Spec ==` e mapa por `*openapi3.Parameter`). O
  `markParam` marca o parâmetro na conversão, antes de `Operations`, e a
  cópia rasa leva a marca.
- Testes: `cmd/ignorados_test.go` (T01 com (a), (b), (c) e (e) invertidos;
  CLI, `--dry-run`, tool, credencial, caixa, Swagger 2.0, `content`),
  `internal/spec/ignorados_test.go` (a regra e `Operations`; o teste de
  `Operations` ficou neste arquivo, e não em `spec_test.go`) e
  `internal/invoke/ignorados_test.go` (`Prepare`). Vermelhos numa cópia da
  0ebeb9a, menos os de `internal/spec` (não compilam lá) e os casos **C**.
- Ajustados: `TestCallAuthorizationPorParametro` (o `-p` é recusado e o
  teste usa `-H`) e `TestParametroDeCredencialSemFlag` (o `Authorization`
  em `Op.Ignored`; o query `authorization` com flag). Os outros testes
  passam sem mudança, inclusive `hashesCompat`,
  `TestParametroDeCredencialNaCLI` e `TestHomonimosCredencial`.
- Desvio pequeno do plano: o `Folded` serve também a `canonical` e aos
  avisos, e o texto da ajuda e do `show` é o do plano.

Retrabalho 1 do PR #135 (2027-01-02): o erro de `-p` e `-f` sem `=`, e o
de chave inexistente no `Prepare`, citam só o nome (o erro não repete o
valor); o "Used by" de `component:schemas` cita também os de `Folded`;
testes novos para o header do `apiKey` repetido só na caixa, o `--dry-run`
com o login, o `pattern` na 2.0, os dois headers no mesmo nível do path
item, o `show` do `X-Outro` e o `--dry-run` contra a requisição recebida.

Não verificado: API real com os três headers declarados; cliente MCP real
(só o do go-sdk); e2e. A revisão do `seguranca` (T08) e a T14 ficam com os
revisores.
