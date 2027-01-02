---
id: SPEC-026
titulo: Parâmetros com o mesmo nome e in diferente não se misturam
status: implementada
verificacao: automatizada
origem: issue
criado_em: 2027-01-01
atualizado_em: 2027-01-01
implementado_por:
  - internal/spec/homonimos.go
  - internal/invoke/invoke.go
  - internal/catalog/catalog.go
  - cmd/generated.go
  - cmd/call.go
  - internal/mcpserver/server.go
---

# SPEC-026 — Parâmetros com o mesmo nome e in diferente não se misturam

Issue de origem: 0xHackerSpace/gh-openapi#125.

## Intenção

No OpenAPI, um parâmetro é único pelo par `name` + `in`. Uma operação pode
declarar, por exemplo, query `x` e header `x`, ou path `x` e query `x`: são
dois parâmetros distintos, cada um com o seu schema e a sua
obrigatoriedade. Neste texto, esses são **homônimos**.

Hoje a extensão guarda o valor informado só pelo nome. Com isso:

- **CLI.** Os homônimos perdem a flag os dois, porque o nome da flag se
  repete. Restam `-p x=v` no comando gerado e no `call`, e esse valor vai a
  **todos** os homônimos. Não há como mandar um valor só para a query ou só
  para o header (exceto o header, por `-H`). Entre path e query não há
  saída nenhuma.
- **Tool MCP.** As propriedades já são distintas (`query_x`, `header_x`,
  `path_x`). Mas o valor de cada uma é guardado pelo nome original, e uma
  sobrescreve a outra. O valor que sobra vai a todos os homônimos.
- **Validação.** Como o valor é de "`x`", o informado para um é conferido
  também contra o schema do outro. O `required` de um parece ficar
  satisfeito pelo valor do outro.

O valor vai a um lugar que a pessoa ou o agente não pediu. Isso é pior que
uma recusa: a requisição sai e a API recebe algo que ninguém informou.

A SPEC-023 tratou só do cookie com homônimo, que tem um destino real só. O
Ian decidiu em 2026-12-31 (decisão 2 da SPEC-023) que o caso geral fica
nesta spec. Aqui há dois ou mais destinos reais, e é preciso decidir como a
pessoa escolhe cada um.

Alternativas descartadas:

- **Recusar a operação inteira com homônimos.** É uma operação válida pela
  OAS e fica inutilizável pelas duas interfaces.
- **Manter o envio a todos e só avisar.** A requisição seguiria levando
  valor a um lugar que ninguém pediu.
- **Agrupar as entradas da tool por `in` (`query`, `header`, ...).** Já
  descartada na D1 do plano da SPEC-004 (2026-12-08). As propriedades
  planas com `<in>_<nome>` já resolvem o nome na tool; o defeito está só no
  destino do valor.

## Comportamento esperado

**Destinos reais.** Um parâmetro é destino real quando é de path, query ou
header e não é o header de uma credencial (SPEC-003-36). Cookie não é
destino real, como na SPEC-023. Um nome é **ambíguo** numa operação quando
dois ou mais destinos reais o usam. As regras abaixo valem só para nomes
ambíguos. Nome com um destino real só segue como hoje, inclusive com um
cookie ou uma credencial de mesmo nome (questão 4).

**Cada valor vai só ao seu parâmetro.** O valor informado pela flag do
comando gerado, pela forma qualificada de `-p` ou pela propriedade da tool
vai só ao parâmetro a que ela pertence. Ele é validado só contra o schema
desse parâmetro e conta como informado só para ele. O homônimo não
informado fica fora da requisição. Se for `required`, a chamada é recusada
pela falta dele, com o mesmo resultado de uma operação igual em que ele tem
outro nome.

**Flags dos homônimos (questão 3).** Cada homônimo de nome ambíguo ganha a
flag `--<in>-<nome>`, com o nome na forma normal das flags (ex.:
`--query-x`, `--header-x`, `--path-x`, `--header-x-trace-id`). Se essa flag
repetir outra flag da operação (de parâmetro, de campo ou fixa), o
homônimo fica sem flag, e a ajuda diz como informá-lo por `-p`. Um campo do
corpo com o mesmo nome dos homônimos segue sem flag, como hoje
(SPEC-002-25).

**`-p` qualificado (questão 2).** `-p <in>:<nome>=valor`, com `<in>` igual
a `path`, `query` ou `header`, informa o parâmetro daquele `in`. Vale no
comando gerado e no `call`, em qualquer operação, e não só com nome
ambíguo. Se a chave inteira (`<in>:<nome>`) for o nome de um parâmetro
declarado, ela é esse parâmetro, e não a forma qualificada. Em
`-p header:<nome>`, o nome casa com o do header declarado sem diferenciar
caixa, como no `-H`; em `path` e `query`, a caixa é exata (decisão 8). Forma
qualificada que não aponta para um parâmetro da operação é recusada como
parâmetro inexistente, como hoje.

**`-p` com nome ambíguo (questão 1).** `-p x=v` sem qualificação, com `x`
ambíguo, é recusado sem requisição, também em `--dry-run`. A mensagem
lista, para cada destino, como informá-lo: a flag, quando existe, e o `-p`
qualificado.

**Tool MCP (questão 5).** O schema de entrada não muda: segue
`<in>_<nome>` para os homônimos (D1 da SPEC-004). Cada propriedade informa
só o seu parâmetro. Erro de validação nomeia a propriedade do parâmetro
que falhou, como hoje.

**Credencial em header com homônimo (decisão 6).** Com o header da
credencial declarado como parâmetro e um query ou path de mesmo nome,
`call -p x=v` vai ao query ou path, e o login segue no header.
`call -p header:x=v` segue a SPEC-016-15: o valor vai ao header, e o
login não é enviado. No comando gerado e na tool, o header da credencial
nunca recebe valor informado: leva só o login, a variável ou o `-H`.

**`-H` de um header homônimo.** Segue valendo o header de `-H` (ele vence
a flag). Ele conta como informado só para o header de mesmo nome, e nunca
para o path ou a query homônimos.

**Lista.** Homônimo de lista acumula só os próprios valores repetidos
(flag ou `-p` qualificado repetidos). Homônimo escalar repetido fica com o
último, como hoje.

**Mensagens.** Na CLI, o erro de validação nomeia a flag do homônimo que
falhou, ou o `-p` qualificado quando ele não tem flag ou quando a entrada
foi o `call`. O erro nunca cita o outro homônimo.

**Ordem.** O resultado não depende da ordem da declaração nem de um
homônimo vir do path item e o outro da operação.

## Critérios de aceitação

Nos exemplos, uma spec 3.1 sem segurança declara as operações abaixo, com
todos os parâmetros `string`, salvo o que o critério disser. Query e
header são opcionais; path é sempre obrigatório (OAS):

- `GET /qh`: query `x` e header `x`;
- `GET /pq/{x}`: path `x` e query `x`;
- `GET /ph/{x}`: path `x` e header `x`;
- uma **operação de controle** para cada uma, igual, com o segundo
  parâmetro chamado `y`.

"Sem requisição" é conferido por um servidor de teste com zero
requisições. "Igual à do controle" compara a requisição recebida, com `y`
trocado por `x`. Quando o resultado é erro, compara tudo (recusa, envio e
texto), salvo o rótulo da entrada: `--header-x`, `-p header:x` ou
`header_x` contra `--y`, `-p y` ou `y`.

### Caracterização

- **SPEC-026-01** — Um teste rodado na `main` em a4f18a1, antes de
  qualquer mudança, registra o comportamento de hoje: (a) em `/qh`,
  `call -p x=v` envia `v` no query e no header; (b) a tool de `/qh` com
  `{"query_x": "a", "header_x": "b"}` envia o mesmo valor nos dois lugares;
  (c) os homônimos de `/qh`, `/pq/{x}` e `/ph/{x}` não têm flag. Se o teste
  contradisser um desses itens, o plano registra o que foi visto antes da
  correção.

### CLI

- **SPEC-026-02** — No comando gerado de `/qh`, `/pq/{x}` e `/ph/{x}`, cada
  homônimo tem a flag `--<in>-x` (questão 3). A ajuda mostra cada uma com o
  `in` e o nome original `x`.
- **SPEC-026-03** — Pelo comando gerado, `--query-x a --header-x b` em
  `/qh` envia `x=a` no query e o header `x: b`. Com só `--query-x a`, o
  header `x` não vai. Com só `--header-x b`, o query `x` não vai. Em
  `/pq/{x}` e `/ph/{x}`, `--path-x p` com `--query-x a` (ou `--header-x b`)
  envia cada valor ao seu lugar; só `--path-x p` envia sem o query (ou o
  header) `x`; só `--query-x a` (ou `--header-x b`) é recusado sem
  requisição pela falta do path, com o erro nomeando `--path-x`. Cada
  resultado é igual ao do controle com os mesmos valores.
- **SPEC-026-04** — `-p query:x=a -p header:x=b`, no comando gerado e no
  `call`, tem o resultado de SPEC-026-03. O mesmo vale para `-p path:x=...`
  nas outras operações.
- **SPEC-026-05** — `-p x=v` em `/qh`, `/pq/{x}` e `/ph/{x}`, no comando
  gerado e no `call`, é recusado sem requisição, também em `--dry-run`. A
  mensagem cita, para cada homônimo, a flag (só no comando gerado) e o `-p`
  qualificado (questão 1).
- **SPEC-026-06** — Com query `x` `integer` e header `x` `string` com
  `pattern: ^[a-z]+$`: `--header-x abc` é enviado, embora `abc` não seja
  inteiro. `--query-x 12` é enviado, embora `12` não satisfaça o `pattern`
  do header. `--query-x abc` é recusado sem requisição, com o erro
  nomeando `--query-x` (no `call`, `-p query:x`), e nenhum erro cita o
  header `x`. Com o header `x` de `pattern` que a extensão avisa não
  conferir (ex.: `^(?!z).*$`), `--query-x 12` sozinho não gera esse aviso.
- **SPEC-026-07** — Com header `x` `required: true`, `--query-x a` sozinho
  em `/qh` é recusado pela falta do header, com o erro nomeando
  `--header-x` (no `call`, `-p header:x`). O resultado é o do controle com
  o header `y` obrigatório, comparado em tudo salvo o rótulo da entrada. O
  mesmo vale com a query `x` obrigatória e só `--header-x b`, e com o path
  `x` de `/pq/{x}` e só `--query-x a`.
- **SPEC-026-08** — `-H "x: b"` em `/qh` informa só o header `x`. Com a
  query `x` obrigatória e só `-H "x: b"`, a chamada é recusada sem
  requisição pela falta da query. Com a query `x` `string`, essa recusa
  parece já existir na `main` (só leitura): o critério a confirma. O novo
  é o mesmo resultado com a query `x` lista ou objeto, que hoje conta como
  informada pelo `-H` do header de mesmo nome. Com `-H "x: b"` e
  `--header-x c`, vai o header `x: b`, como hoje.
- **SPEC-026-09** — Com query `x` lista de `string` (`style: form`,
  `explode: false`) e header `x` `string`:
  `-p query:x=a -p query:x=b -p header:x=c,d` (e as flags equivalentes)
  envia a query `x=a,b` e o header `x: c,d`, inteiro. O valor do header não
  é partido como a lista da query, e nenhum item da query vai ao header.
- **SPEC-026-10** — `--query-x a -p query:x=b` é recusado como valor
  informado pela flag e por `-p`, como hoje para um parâmetro só.
  `--query-x a -p header:x=b` não é conflito e envia os dois valores.
- **SPEC-026-11** — Numa operação sem homônimos, com o query `id`,
  `-p query:id=1` tem o mesmo resultado de `-p id=1`, no comando gerado e
  no `call`. Numa operação com um query chamado literalmente `query:id`,
  `-p query:id=1` informa esse parâmetro.
- **SPEC-026-12** — `-p cookie:x=v`, `-p body:x=v` e `-p query:z=v` (sem
  query `z` na operação) são recusados sem requisição, como parâmetro
  inexistente. Em `-p header:<nome>=v`, o nome casa com o do header
  declarado sem diferenciar caixa, como no `-H`: em `/qh`, `-p header:X=b`
  tem o resultado de `-p header:x=b`. Nos outros `in`, a caixa é exata:
  em `/qh`, `-p query:X=a` é recusado como parâmetro inexistente (decisão
  8).
- **SPEC-026-13** — Numa operação com query `x`, header `x` e query
  `query-x`, o query `query-x` fica com a flag `--query-x`, e o query `x`
  fica sem flag: a ajuda o mostra com `-p query:x=VALUE`. O header `x`
  tem `--header-x`. O resultado é o mesmo em qualquer ordem de declaração.
- **SPEC-026-14** — Em `--dry-run`, a saída de SPEC-026-03, 04 e 09 mostra
  a mesma requisição que seria enviada.

### Tool MCP

- **SPEC-026-15** — O schema de entrada das tools de `/qh`, `/pq/{x}` e
  `/ph/{x}` é igual ao gravado na base em SPEC-026-01: propriedades
  `query_x`, `header_x` e `path_x` (questão 5).
- **SPEC-026-16** — A tool de `/qh` com `{"query_x": "a", "header_x": "b"}`
  envia `x=a` no query e o header `x: b`. Com `{"query_x": "a"}`, o header
  `x` não vai, e com `{"header_x": "b"}`, o query `x` não vai. Em
  `/pq/{x}` e `/ph/{x}`, valem os casos de SPEC-026-03 com `path_x`,
  `query_x` e `header_x`: só `path_x` envia sem o outro, e sem `path_x` a
  chamada é recusada pela falta dele, com o erro nomeando `path_x`. O
  resultado é igual ao da tool do controle.
- **SPEC-026-17** — SPEC-026-06, 07 e 09 valem pela tool, com o erro
  nomeando a propriedade (`query_x`, `header_x` ou `path_x`) do homônimo
  que falhou.

### Credencial e cookie

- **SPEC-026-18** — Numa operação com segurança `apiKey` no header `x`,
  que **declara o header `x` como parâmetro** e declara o query `x`
  (questão 4, decisão 6), com login gravado:
  (a) no comando gerado, o query `x` tem a flag `--x` e aceita `-p x=v`; o
  valor vai só à query, e o header `x` leva o login. `-p header:x=v` é
  recusado como hoje o `-p` do header da credencial;
  (b) no `call`, `-p x=v` vai só à query, e o header `x` leva o login.
  `call -p header:x=v` segue a SPEC-016-15: vai `x: v` no header, e o login
  não vai em lugar nenhum;
  (c) na tool, a propriedade `x` vai só à query, e o header `x` leva o
  login. A tool não tem entrada para o header da credencial;
  (d) fora do `call -p header:`, o header `x` nunca leva um valor
  informado para a query, pela flag, pelo `-p` ou pela tool;
  (e) (a) a (d) valem com o esquema no header `X-Key`, o header `X-Key`
  declarado e o query `x-key`, com `--x-key`, `-p x-key=v` e a propriedade
  `x-key`. Pela decisão 8, `call -p header:x-key=v` vai ao header `X-Key`,
  como em (b).
  Sem o header `x` declarado como parâmetro, o caso já passa hoje e não
  conta para este critério.
- **SPEC-026-19** — Numa operação com cookie `x`, query `x` e header `x`, o
  nome `x` é ambíguo entre query e header: valem SPEC-026-03 a 05 e 16, e o
  cookie não recebe valor. Os critérios da SPEC-023 (um cookie e um
  destino real só) seguem passando.

### Ordem, Swagger 2.0 e compatibilidade

- **SPEC-026-20** — SPEC-026-03, 04, 05, 13 e 16 valem com os homônimos em
  qualquer ordem de declaração, e com um deles no path item e o outro na
  operação.
- **SPEC-026-21** — Numa spec Swagger 2.0 com query `x` e header `x` na
  mesma operação, SPEC-026-03, 05 e 16 valem.
- **SPEC-026-22** — Nas operações sem nome ambíguo, inclusive nas de
  `e2e/testdata/mealie-min.yaml`, `testdata/paginacao-30.yaml` e
  `testdata/upload-30.yaml`, as flags, a ajuda, o schema das tools e as
  requisições são iguais aos de antes. Os testes existentes passam, salvo
  os que conferem a falta de flag dos homônimos, ajustados a esta spec.
  `go.mod` e `go.sum` ficam sem diff contra a `main`.

## Compatibilidade

- **CLI, `-p x=v` com nome ambíguo.** Hoje envia o valor a todos os
  homônimos. Passa a ser recusado (questão 1). Quem contava com o envio
  aos dois precisa informar cada um.
- **CLI, operação com homônimos de path.** Hoje `-p x=v` é a única entrada
  da CLI para ela. Com a questão 1 em (A), toda chamada existente dessas
  operações por `-p x=v` passa a ser recusada, e não só a de quem contava
  com o envio aos dois: é preciso trocar por `--path-x` ou `-p path:x=`.
- **CLI, flags.** Os homônimos ganham `--<in>-<nome>`. A mudança só
  acrescenta: hoje eles não têm flag.
- **CLI, credencial de header (decisões 4 e 6).** Hoje o comando gerado
  recusa `-p x` quando `x` é o nome do header de uma credencial, sem
  diferenciar caixa, mesmo com um query ou path `x`. Passa a aceitar, e o
  valor vai só ao query ou path. O parâmetro ganha a flag do próprio nome,
  que hoje falta. Sem outro parâmetro de mesmo nome, a recusa segue igual.
  Nome que só difere na caixa do header da credencial (query `x-key`,
  header `X-Key`) segue a mesma regra na CLI. No `call`, `-p x=v` com o
  header `x` declarado hoje parece ir também ao header, no lugar do login
  (SPEC-016-15); passa a ir só à query, e o login segue no header. Quem
  quer trocar a credencial pelo valor usa `-p header:x=v` ou `-H`.
- **`-p header:` sem caixa exata (decisão 8).** Forma nova: não muda
  nenhuma chamada de hoje.
- **Tool.** O schema não muda. Chamada com uma só propriedade homônima
  passa a enviar só aquele parâmetro. Chamada com as duas passa a enviar
  cada valor ao seu lugar. Chamada que hoje passa pelo `required` de um
  homônimo graças ao valor do outro passa a ser recusada pela falta dele.
- **Validação.** Valor que hoje é recusado pelo schema do outro homônimo
  passa a ser enviado se o próprio schema o aceita.
- Operações sem nome ambíguo não mudam (SPEC-026-22).

## Fora de escopo

- Parâmetro chamado literalmente `<in>:<nome>` ao lado de homônimos desse
  nome (query `x`, header `x` e query `query:x`). Pela decisão 2, o literal
  vence em `-p query:x` e fica com a flag `--query-x`; o query `x` fica sem
  entrada na CLI (segue pela tool). O teste `TestHomonimosLiteralVence`
  fixa esse comportamento (achado do `especialista-openapi`). A ajuda do
  query `x` e a recusa de `-p x=v` ainda sugerem `-p query:x=VALUE`, que
  leva ao literal (achado do `revisor`, sem correção nesta fatia).
- Nomes que diferem só na caixa ou que só a forma normal da flag repete
  (header `X` e query `x`, `perPage` e `per_page`). Eles já são parâmetros
  com nomes distintos no `-p` e na tool, e seguem sem flag como hoje. A
  exceção é o header de credencial (questão 4).
- Enviar cookie por parâmetro (SPEC-016, SPEC-023).
- Mudar o nome das propriedades da tool ou agrupá-las por `in`.
- Dar flag a um campo do corpo com o mesmo nome de um parâmetro.
- `formData` e `body` do Swagger 2.0, que não são parâmetros de path,
  query ou header depois da conversão.
- Duas declarações com o mesmo `name` e o mesmo `in`: a da operação
  substitui a do path item, como hoje.
- Parâmetro de header chamado `Accept`, `Content-Type` ou `Authorization`,
  que a OAS 3.x manda ignorar, e header declarado duas vezes só com caixa
  diferente (`X-A` no path item, `x-a` na operação). Seguem como hoje,
  na issue #131 (decisão 7).
  _Emenda (issue #131, 2027-01-02): o item passa a ser tratado na SPEC-029.
  (Autorizado pelo Ian em 2027-01-02, issue #131.)_

## Questões em aberto

**[RESOLVIDA] 1. `-p x=v` com nome ambíguo.** Hoje o valor vai a
todos os homônimos.
(A) É recusado sem requisição, e a mensagem aponta a flag e o `-p`
qualificado de cada destino (SPEC-026-05).
(B) Segue indo a todos, com aviso.
(C) Vai a um só, por precedência fixa (path, depois query, depois header).
**Recomendação: (A).** A issue pede que o valor vá só aonde foi pedido. (B)
mantém o defeito, e (C) escolhe um destino que a pessoa não disse, calado.
Com (B), SPEC-026-05 vira envio aos dois, com aviso. Com (C), vira envio a
um só.

**[RESOLVIDA] 2. Forma qualificada do `-p`.** O `call` só tem
`-p`. Sem uma forma qualificada, com (A) na questão 1 os homônimos ficam
sem entrada no `call`.
(A) `-p <in>:<nome>=valor`. Se a chave inteira é o nome de um parâmetro
declarado, vale o parâmetro literal (SPEC-026-11).
(B) `-p <in>.<nome>=valor`, com a mesma regra do literal.
(C) Uma flag fixa nova no `call` e no comando gerado (ex.: `--param-in`).
**Recomendação: (A).** `:` não aparece em nome de header e é raro em nome
de query. `.` é comum em nomes de query (`filter.name`), e (C) cria uma
flag fixa a mais, que toma um nome de todas as operações.

**[RESOLVIDA] 3. Flags dos homônimos no comando gerado.** Hoje
eles ficam sem flag.
(A) Cada um ganha `--<in>-<nome>`. Se repetir outra flag, fica sem flag e
vai por `-p` qualificado (SPEC-026-02).
(B) Seguem sem flag: só `-p` qualificado.
**Recomendação: (A).** Espelha o `<in>_<nome>` da tool e deixa a ajuda
mostrar as duas entradas. O desempate é determinístico e não mexe nas
operações sem homônimos. Com (B), SPEC-026-02 e 03 passam a usar o `-p`
qualificado.

**[RESOLVIDA] 4. Parâmetro com o mesmo nome de uma credencial
de header.** Pela leitura, hoje o query `x` perde a flag por causa do
header de credencial `x`, e o `-p x=v` do comando gerado é recusado como
credencial. Na tool, a propriedade `x` é da query, mas o valor parece ir
também ao header `x`, onde fica a credencial. Nada disso foi executado.
(A) A credencial não é destino real, como o cookie da SPEC-023. O outro
parâmetro fica com o nome simples (`--x`, `-p x`, propriedade `x`), e o
valor nunca vai ao header da credencial (SPEC-026-18).
(B) Fica fora desta spec, com issue própria.
**Recomendação: (A).** É o mesmo defeito, e a parte da tool pode pôr um
valor da pessoa no header da credencial. Precisa do `seguranca` na
revisão. Com (B), SPEC-026-18 sai, e o caso fica registrado em "Fora de
escopo".

**[RESOLVIDA] 5. Nomes das propriedades na tool.** A issue pede
para decidir.
(A) Mantém `<in>_<nome>` para os homônimos, com o schema igual ao de hoje
(SPEC-026-15).
(B) Troca por outra forma (ex.: agrupar por `in`).
**Recomendação: (A).** Já foi decidido na D1 do plano da SPEC-004
(2026-12-08). Os nomes já são distintos, e mudar quebra agentes que já
usam a tool.

## Decisões do dono

1. **`-p x=v` com nome ambíguo.** (A): recusado sem envio, apontando as formas que escolhem o parâmetro. Decidido pelo Ian em 2027-01-01.
2. **Forma qualificada do `-p`.** (A): `-p <in>:<nome>=valor`; se um parâmetro declarado tiver esse nome literal, vale ele. Decidido pelo Ian em 2027-01-01.
3. **Flags dos homônimos.** (A): cada homônimo ganha a flag `--<in>-<nome>`; se ela colidir com outra flag, fica só o `-p` qualificado. Decidido pelo Ian em 2027-01-01.
4. **Parâmetro com o mesmo nome de uma credencial em header.** (A): como o cookie da SPEC-023, o header da credencial nunca recebe o valor, e o outro parâmetro fica com `--x`/`-p x`; emenda a SPEC-003-36, e o `seguranca` entra na revisão. Decidido pelo Ian em 2027-01-01.
5. **Nomes das propriedades na tool.** (A): mantidos os nomes `<in>_<nome>`. Decidido pelo Ian em 2027-01-01.
6. **Credencial no header `x` com query `x`.** `call -p x=v` vai à query; `call -p header:x=v` segue a SPEC-016-15 (vai ao header, e o login não é enviado, porque a credencial é pulada quando o header já está presente). No comando gerado e na tool, o header da credencial nunca recebe valor. O critério exige o header `x` declarado na operação e cobre `X-Key`/`x-key` e o login que segue no header (SPEC-026-18). Decidido pelo Ian em 2027-01-01.
7. **Headers que a OAS manda ignorar e header repetido só na caixa.** Parâmetro de header `Accept`, `Content-Type` ou `Authorization`, e header declarado duas vezes com caixa diferente (`X-A` no path item, `x-a` na operação), ficam fora de escopo e seguem como hoje, na issue #131. Decidido pelo Ian em 2027-01-01.
   _Emenda (issue #131, 2027-01-02): o item passa a ser tratado na SPEC-029.
   (Autorizado pelo Ian em 2027-01-02, issue #131.)_
8. **Caixa no `-p` qualificado.** Em `-p header:Nome=v`, o nome do header casa sem diferenciar caixa, como no `-H`; em `path` e `query`, com caixa exata (SPEC-026-12). Decidido pelo Ian em 2027-01-01.
9. **Trava dos campos de `Input`.** O ajuste de `TestInputSemPular` (guarda da SPEC-002-49), que passa a listar o campo `ByPlace`, fica como está (demanda 21). Decidido pelo Ian em 2027-01-01.
10. **Header da credencial pelo lugar, na tool.** Defesa em profundidade no Prepare só com NoSecrets (opção A, demanda 23): com `NoSecrets` (só o servidor MCP o liga), valor de `ByPlace` no header da credencial, comparado sem caixa, é recusado sem ecoar o valor; sem `NoSecrets`, o `call -p header:` segue trocando o login pelo valor (decisão 6). Pela tool o caminho não é alcançável hoje (o schema não tem a propriedade e chave fora dele é recusada); o teste é em `internal/invoke`. Decidido pelo Ian em 2027-01-01.

## Emendas necessárias

Aplicadas em 2027-01-01 na implementação (issue #125), e também a da
SPEC-016-15 (decisão 3 do plano).

- **SPEC-002**, parágrafo "Flags": parâmetros homônimos (mesmo nome, `in`
  diferente) ganham `--<in>-<nome>`, e existe o `-p` qualificado (questões
  2 e 3).
- **SPEC-003-36**, só com a questão 4 em (A): o header de credencial segue
  sem flag e sem `-p`, mas não tira a flag nem o `-p` de um parâmetro de
  query ou path de mesmo nome (também só com caixa diferente); esse `-p`
  vai ao outro parâmetro. No `call`, `-p header:x=v` segue a SPEC-016-15
  (decisão 6).
- **SPEC-023**, decisão 1: segue valendo para o cookie com um destino real
  só. Com dois ou mais destinos, vale a SPEC-026-05.
- Guias `docs/comandos-gerados*.md` (flags e `-p` qualificado) e
  `docs/servidor-mcp*.md` (cada propriedade `<in>_<nome>` informa só o seu
  parâmetro): o plano confere o texto.

## Notas de estado

Rascunho de 2027-01-01 (`produto`), da `main` em a4f18a1.

Lido: `CLAUDE.md`, `docs/specs/README.md`, o modelo, a SPEC-023 inteira e
trechos da SPEC-002 (Flags, SPEC-002-24 e 25) e do plano da SPEC-004 (D1).
Código lido para situar o problema (não é o COMO):

- `internal/catalog/catalog.go`, `params`: a flag é a forma normal do nome.
  Quando ela se repete (o header de credencial entra na contagem), todos
  perdem a flag (`flag name same as another parameter`).
- `cmd/generated.go` e `cmd/call.go`: flag e `-p` enchem um mapa por nome.
  `genLabel` e `callLabel` nomeiam o erro por nome (`-p x`).
- `internal/mcpserver/schema.go`, `propNames`: nome repetido vira
  `<in>_<nome>`. `internal/mcpserver/server.go` guarda o valor em
  `values[p.Name]`. As chaves são percorridas em ordem alfabética, e
  `query_x` é gravado por último: vence `header_x` e `path_x`.
- `kin-openapi` v0.154.0 (`go.mod`): `openapi3/parameter.go`
  (`GetByInAndName` e `Validate`) compara `name` e `in` com caixa exata;
  `openapi3filter/validate_request.go:65` e `internal/spec/spec.go:618`
  juntam os parâmetros do path item e da operação pelo par.
- Credencial: `internal/invoke/auth.go:71` pula a credencial quando o header já está
  presente (SPEC-016-15). Query `string` obrigatória ausente já é recusada
  com o nome informado por `-H` (`invoke.go:538` só trata lista e objeto;
  `:699`), por isso SPEC-026-08 separa o que é novo.

Ajuste de 2027-01-01 (`produto`), depois da aprovação: decisões 6 a 8 e
ressalvas de texto do `especialista-openapi` em SPEC-026-07, 08, 09, 12,
18 e 22.
- `internal/invoke/invoke.go`, `Prepare`: cada parâmetro busca o valor em
  `in.Params[name]`, e os conjuntos `used` e `informed` são por nome. Um
  header informado por `-H` marca o nome como informado para todos os
  homônimos.

Não verificado:

- Nada foi executado. Este agente não tem `Bash`. O defeito, a ordem de
  quem vence na tool, o `required` satisfeito pelo homônimo e os efeitos da
  credencial de header (questão 4) vêm só da leitura. SPEC-026-01 exige a
  caracterização antes da correção.
- O texto da issue #125 veio do pedido da sessão principal, não de
  `gh issue view`.
- Não li `docs/comandos-gerados*.md`, `docs/servidor-mcp*.md` e
  `docs/limitacoes*.md` inteiros. As emendas de guia ficam para o plano.
- O índice de `docs/specs/README.md` não foi atualizado, por pedido.

Implementação de 2027-01-01 (`implementador`), sobre a `main` em f3c3b08
(a4f18a1 mais a SPEC-027 e a SPEC-028):

- **T01 (SPEC-026-01) na base, antes de mudar o código:** confirmou os
  três itens. (a) `call -p x=v` em `/qh` enviou `?x=v` e `X: v`. (b) A tool
  de `/qh` com `{"query_x": "a", "header_x": "b"}` enviou `?x=a` e `X: a`:
  vence `query_x`, gravado por último. (c) Os homônimos das três operações
  não tinham flag, e `--x` e `--<in>-x` davam `unknown flag`. Também na
  base: query `x` `string` obrigatória só com `-H "x: b"` já era recusada;
  com lista (`explode: false`) ou objeto, era enviada (SPEC-026-08). No
  `call` com o header de credencial `x` declarado, `-p x=v` foi à query, e o
  header `x` não levou o login; a tool com a propriedade `x`, o mesmo. O
  teste não registrou o valor que o header levou (SPEC-026-18). O teste
  `TestHomonimosCaracterizacao` (`cmd/homonimos_test.go`) grava o schema
  das tools e o sha256 da ajuda e das tools de `mealie-min`,
  `paginacao-30` e `upload-30`, e teve (a) a (c) invertidos depois.
- **Vermelhos na base (por assert):** em `cmd/homonimos_test.go`,
  `TestHomonimosEnvio`, `Ajuda`, `Validacao`, `Required`, `HeaderH`,
  `Lista`, `Conflito`, `Qualificado`, `QualificadoRecusado`, `FlagTomada`,
  `Credencial` e `Swagger2`; em `internal/invoke/homonimos_test.go`,
  `TestHomonimoPeloNome` e `TestHomonimoHeaderPorH`. Os unitários com
  símbolos novos (`spec.Place`, `ByPlace`, `Param.Homonym`) não compilam na
  base.
- **Testes existentes ajustados:** `TestQueryMesmoNomeQuePath`
  (`internal/invoke/queryparam_test.go`) passa `path` e `query` `id` por
  `ByPlace`, com a mesma URL esperada (decisão 1 do plano). Fora da tabela
  de artefatos do plano: `TestInputSemPular` (`internal/invoke/invoke_test.go`)
  lista os campos de `Input` e ganhou `ByPlace`; o campo não pula a
  validação. Ajuste aprovado pelo Ian em 2027-01-01 (decisão 9).
- **Não verificado:** nenhuma API real com homônimos; cliente MCP real (só
  o do go-sdk); e2e local. As revisões do `seguranca`, do
  `especialista-openapi`, do `revisor` e do `verificador` foram feitas no
  PR #134, e o CI passou.

