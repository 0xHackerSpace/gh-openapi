---
id: SPEC-023
titulo: Parâmetro com o mesmo nome de um cookie não recusa a chamada
status: implementada
verificacao: automatizada
origem: issue
criado_em: 2026-12-31
atualizado_em: 2026-12-31
implementado_por:
  - internal/invoke/invoke.go
  - cmd/call.go
---

# SPEC-023 — Parâmetro com o mesmo nome de um cookie não recusa a chamada

Issue de origem: 0xHackerSpace/gh-openapi#119.

## Intenção

A extensão não envia parâmetro `in: cookie`: informado, ele é recusado sem
envio, e a pessoa usa `-H "Cookie: nome=valor"` (SPEC-020-12,
`docs/limitacoes`). Uma operação pode declarar, além do cookie, um parâmetro
de path, query ou header com o **mesmo nome** (o `in` diferente faz deles
parâmetros distintos no OpenAPI). Hoje o valor informado para esse outro
parâmetro é lido também como o do cookie, e a chamada inteira é recusada
como se a pessoa tivesse informado o cookie. Na CLI o comando gerado mostra
uma flag que, usada, sempre falha; na tool MCP a propriedade existe no schema
e toda chamada que a usa é recusada. A operação fica inutilizável para esse
parâmetro, pelas duas interfaces.

A SPEC-020 registrou o defeito em "Fora de escopo" e só trocou o texto da
recusa na tool (SPEC-020-14). Esta spec faz o valor ir só ao parâmetro a que
ele pertence.

Alternativas descartadas:

- **Manter a recusa com uma mensagem melhor.** A operação segue sem uso pelo
  parâmetro que a extensão sabe enviar; a recusa não protege nada, porque o
  cookie nunca vai pelo valor do parâmetro.
- **Enviar também o cookie com o mesmo valor.** Enviar cookie é outra
  capacidade (fora de escopo desde a SPEC-016) e mandaria o valor a um lugar
  que a pessoa não pediu.

## Comportamento esperado

**Valor no parâmetro certo.** Numa operação com um cookie e um parâmetro de
path, query ou header com o mesmo nome, o valor informado pela flag do
comando gerado, pela propriedade da tool ou por `-p` (questão 1) vai ao
parâmetro de path, query ou header, é validado só contra o schema dele, e a
chamada é enviada como seria se o cookie tivesse outro nome. O cookie de
mesmo nome conta como não informado: nada dele vai na requisição, e o
tratamento dele é o mesmo de uma operação em que ele existe com outro nome e
não é informado (inclusive quando é `required`).

**Cookie pelo header.** Com `-H "Cookie: nome=valor"`, o cookie vai pelo
header, como hoje, e o parâmetro de mesmo nome vai no lugar dele: os dois
chegam à API.

**Cookie sem homônimo.** Nada muda: informado por `-p` na CLI, é recusado
com a mesma mensagem de hoje (SPEC-020-12, primeira metade); na tool, não
tem entrada e a chave é recusada (SPEC-020-09).

**Ordem da declaração.** O resultado não depende de o cookie vir antes ou
depois do outro parâmetro na lista da operação, nem de estar declarado no
caminho ou na operação.

## Critérios de aceitação

Nos exemplos, uma spec 3.1 declara as operações `/cq` (cookie `sess` e
query `sess`), `/cp/{sess}` (cookie `sess` e path `sess`) e `/ch` (cookie
`sess` e header `sess`), sem segurança, e uma operação de controle igual a
cada uma, com o cookie chamado `outro`. "Sem requisição" é conferido por um
servidor de teste com zero requisições.

### CLI

- **SPEC-023-01** — Pelo comando gerado, `--sess v` em `/cq`, `/cp/{sess}`
  e `/ch` envia a requisição com `v` no query, no path ou no header `sess`,
  e sem header `Cookie`. A requisição é igual à da operação de controle com
  `--sess v`.
- **SPEC-023-02** — Pelo `call`, `-p sess=v` nas mesmas operações tem o
  resultado de SPEC-023-01 (questão 1). O mesmo vale para `-p sess=v` no
  comando gerado.
- **SPEC-023-03** — Em `--dry-run`, a saída de SPEC-023-01 e 02 mostra a
  requisição com `v` no lugar do parâmetro de path, query ou header, sem
  `Cookie`, e sem erro de cookie.
- **SPEC-023-04** — Com `-H "Cookie: sess=c"` junto de `--sess v` em
  `/cq`, a requisição leva o header `Cookie: sess=c` e o query `sess=v`.
- **SPEC-023-05** — Com o cookie `sess` de outro tipo ou com `pattern` que
  `v` não satisfaz (ex.: cookie `integer`, query `string`), `--sess v` é
  validado só contra o schema do parâmetro de query, path ou header:
  enviado se esse schema aceita `v`, recusado com o erro de validação dele
  (com a flag `--sess`) se não aceita. Nenhum erro cita o cookie.
- **SPEC-023-06** — Com o cookie `sess` `required: true`, as chamadas de
  SPEC-023-01 e 02 têm o mesmo resultado (envio ou erro, e o mesmo texto)
  da operação de controle com o cookie `outro` `required: true` e o mesmo
  argumento.
- **SPEC-023-07** — Numa operação só com o cookie `sess`, `call -p sess=v`
  e `-p sess=v` no comando gerado seguem recusados sem requisição, com a
  mesma mensagem de hoje (texto conferido contra a `main` em 345ba73).

### Tool MCP

- **SPEC-023-08** — A tool de `/cq`, `/cp/{sess}` e `/ch` chamada com
  `{"sess": "v"}` envia a requisição com `v` no query, no path ou no
  header, sem `Cookie`, e o resultado é o da resposta da API, igual ao da
  tool da operação de controle.
- **SPEC-023-09** — SPEC-023-05 e 06 valem pela tool: validação só contra o
  schema do parâmetro de query, path ou header, e cookie `required` com o
  mesmo resultado da operação de controle.
- **SPEC-023-10** — SPEC-020-09 segue valendo: numa operação só com o
  cookie `sess`, a tool não tem entrada `sess` e a chamada com essa chave é
  recusada sem requisição, sem `-H` nem `Cookie:`.
- **SPEC-023-11** — O schema de entrada das tools de `/cq`, `/cp/{sess}` e
  `/ch` é igual ao de antes desta spec (uma propriedade `sess`, do
  parâmetro de query, path ou header).

### Ordem e compatibilidade

- **SPEC-023-12** — SPEC-023-01, 02 e 08 valem com o cookie declarado antes
  e depois do outro parâmetro, e com um deles declarado no caminho e o outro
  na operação.
- **SPEC-023-13** — Os testes existentes passam, salvo os que conferem a
  recusa de SPEC-020-14 e a segunda metade de SPEC-020-12, ajustados a esta
  spec; `go.mod` e `go.sum` sem diff contra a `main`.

## Compatibilidade

- Chamada com o parâmetro de mesmo nome do cookie, que hoje sempre é
  recusada, passa a ser enviada (CLI e tool). Nada que funcionava deixa de
  funcionar.
- A recusa de cookie da tool (SPEC-020-14) fica sem caminho que a alcance
  pelas entradas de hoje: o cookie não vira entrada de tool, e a chave só
  com o nome do cookie já é recusada antes (SPEC-020-09). A frase de
  `docs/servidor-mcp*.md` sobre a recusa de cookie na tool precisa de
  revisão no plano.
- `docs/limitacoes*.md` segue correto (cookie não vai por flag nem `-p`).

## Fora de escopo

- Enviar parâmetro `in: cookie` pela CLI ou pela tool, e esquema `apiKey` em
  cookie, que segue recusado no login (SPEC-003-15) e não interage com
  parâmetros.
- Mudar a mensagem de recusa do cookie sem homônimo, na CLI ou na tool.
- Swagger 2.0: não tem `in: cookie`.
- Homônimos sem cookie (questão 2): vão para a issue #125.
- Header `Cookie` declarado como parâmetro `in: header`.

## Questões em aberto

**[RESOLVIDA] 1. `-p sess=v` com cookie e outro parâmetro de mesmo
nome.** A flag do comando gerado e a propriedade da tool pertencem a um
parâmetro só (o cookie não tem flag nem entrada de tool). Já `-p nome=valor`
só traz o nome, e pode ser lido como o cookie ou como o outro.
(A) `-p` vai ao parâmetro de path, query ou header, calado, como a flag
(SPEC-023-02).
(B) Vai ao outro parâmetro, com aviso de que o cookie de mesmo nome não foi
enviado e que ele vai por `-H "Cookie: ..."`.
(C) Segue recusado só no `-p`, com mensagem que aponta a flag.
**Recomendação: (A).** O cookie nunca vai por `-p`, então o único destino
possível é o outro parâmetro; a regra fica igual nas quatro entradas, e quem
quer o cookie já tem `-H`, citado na ajuda e em `docs/limitacoes`. Com (B),
SPEC-023-02 ganha o aviso; com (C), SPEC-023-02 vira recusa com a flag na
mensagem.

**[RESOLVIDA] 2. Homônimos sem cookie.** O mesmo defeito parece
existir entre parâmetros que a extensão envia, como query `x` e header `x`,
ou path `x` e query `x`: pela leitura, o valor informado para um iria também
ao outro, e na tool as duas propriedades (`query_x`, `header_x`) caem no
mesmo nome, uma sobrescrevendo a outra. Aqui o valor vai a um lugar que a
pessoa não pediu, o que é pior que a recusa.
(A) Fica fora desta spec; abrir issue própria, com spec própria.
(B) Entra nesta spec: cada valor vai só ao parâmetro da flag ou da
propriedade, e `-p` com nome ambíguo segue uma regra a definir.
**Recomendação: (A).** A issue #119 fala só de cookie, a correção aqui é
pequena e fecha uma recusa; homônimos enviáveis pedem decidir o `-p`
ambíguo entre dois destinos reais e mexem no schema da tool. Não foi
verificado com execução; só leitura.

## Decisões do dono

1. **`-p sess=v` com cookie e outro parâmetro de mesmo nome.** (A): `-p` vai ao parâmetro de path, query ou header, calado, como a flag; nunca ao cookie (SPEC-023-02). Decidido pelo Ian em 2026-12-31.
   _Emenda (issue #125, 2027-01-01): segue valendo para o cookie com um só
   parâmetro de path, query ou header de mesmo nome; com dois ou mais, o
   `-p` sem qualificação é recusado (SPEC-026-05). (Autorizado pelo Ian em 2027-01-01, issue #125.)_
2. **Homônimos sem cookie.** (A): ficam fora desta spec, com issue e spec próprias (issue #125). Decidido pelo Ian em 2026-12-31.
3. **Aviso de `pattern` do cookie homônimo.** O cookie homônimo não informado também não gera aviso de `pattern` (hoje vem de `patternWarnings`, `internal/invoke/invoke.go:375-394`), não só erro (SPEC-023-05). Decidido pelo Ian em 2026-12-31, após a conferência do `especialista-openapi`; prevalece sobre o texto do critério citado.
4. **Cookie opcional inválido por `-H "Cookie: ..."`.** Com homônimo, o erro do cookie é filtrado e a chamada segue, igual a quando não há homônimo (hoje `optionalAbsent`, `invoke.go:677`, vê `informed[sess]` e recusa) (SPEC-023-04, 05). Decidido pelo Ian em 2026-12-31, após a conferência do `especialista-openapi`; prevalece sobre o texto do critério citado.
5. **Rótulo do cookie `required` ausente.** Só quando há homônimo, a mensagem aponta `-H "Cookie: sess=..."` em vez de `-p sess`, que iria para o outro parâmetro; sem homônimo, o texto fica como hoje (SPEC-023-06). Decidido pelo Ian em 2026-12-31, após a conferência do `especialista-openapi`; prevalece sobre o texto do critério citado.

## Emendas necessárias

Aplicadas em 2026-12-31 (issue #119):

- **SPEC-020-14**: a chamada da tool que informa o parâmetro de query, path
  ou header de mesmo nome do cookie deixa de ser recusada (SPEC-023-08).
- **SPEC-020-12**, segunda metade ("e o comando gerado com o nome repetido
  de SPEC-020-14, seguem recusados"): deixa de valer (SPEC-023-01, 02); a
  primeira metade (cookie sem homônimo) segue (SPEC-023-07).
- **SPEC-020**, "Comportamento esperado", parágrafo "Outras mensagens de
  credencial na tool": a recusa de cookie não chega mais à tool pelo nome
  repetido.
- **SPEC-020**, "Fora de escopo": o item do valor lido como o do cookie
  aponta para a SPEC-023.

## Notas de estado

Rascunho de 2026-12-31 (`produto`), da `main` em 345ba73.

Lido: `CLAUDE.md`, `docs/specs/README.md`, o modelo, SPEC-020 (inteira) e
SPEC-022 (estilo). Código lido para situar o problema (não é o COMO): em
`internal/invoke/invoke.go`, `Prepare` percorre os parâmetros da operação e
busca o valor em `in.Params` só pelo nome; o cookie de mesmo nome acha o
valor do outro e cai em `CookieError`. As quatro entradas enchem esse mapa
só pelo nome: flag e `-p` do comando gerado (`cmd/generated.go`), `-p` do
`call` (`cmd/call.go`) e `arguments` da tool (`internal/mcpserver/server.go`,
`values[p.Name]`). O catálogo (`internal/catalog/catalog.go`) só leva path,
query e header, então a tool tem uma propriedade `sess` só. O conjunto
`informed` da validação também é por nome.

Não verificado:

- O texto da issue #119: sem `Bash` nesta sessão, `gh issue view` não rodou.
  O escopo vem do pedido da sessão principal, da SPEC-020 e do código lido.
- Nada foi executado. Não conferi o que acontece hoje com cookie `required`
  não informado (SPEC-023-06 compara com a operação de controle para não
  depender disso), nem se o validador, com o conjunto `informed` por nome,
  confere o schema do cookie depois de a recusa sair (SPEC-023-05 cobre).
- Que `-H "Cookie: ..."` chega hoje à API junto de um parâmetro enviado
  (SPEC-023-04): vem de `docs/limitacoes`, não de teste.
- O defeito irmão da questão 2: só leitura de código.

Implementada em 2026-12-31 (`implementador`, ramo `119-cookie-mesmo-nome`),
com o plano aprovado e a opção (A) da decisão do plano (T05).

Caracterização (T01) rodada na base, antes da mudança: o cookie `required`
ausente do controle bloqueia com `-p outro: required and missing` nas três
operações e nas três entradas; `-H "Cookie: outro=c"` chega junto de
`sess=v`; o `Problem` do cookie vem com `In: "cookie"`; cookie opcional
inválido por `-H` é filtrado sem homônimo. O `InputSchema` das três tools
ficou gravado em `cmd/cookiehomonimo_test.go` (SPEC-023-11).

Exercitado (`go vet ./...`, `go vet -tags e2e ./...`, `go test ./...`,
`make vet test build`, `gofmt -l .` vazio, `go.mod` e `go.sum` sem diff;
`go test -race` de `internal/mcpserver`, `internal/invoke` e `cmd`, só
local): SPEC-023-01 a 13, em `internal/invoke/cookiehomonimo_test.go` e
`cmd/cookiehomonimo_test.go`, com as quatro variantes de declaração (cookie
antes, depois, no path item, o outro no path item). Os testes novos de
`cmd` falham com o `cmd/call.go` da base (rótulo e `-p` de cookie `array`);
os de `invoke` falham sem cada uma das guardas das decisões 3 e 4.

Não verificado: API real com cookie homônimo (nem Mealie nem NetBox têm),
cliente MCP real (só o do go-sdk), CI do PR e e2e.
