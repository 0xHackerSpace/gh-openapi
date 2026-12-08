---
id: SPEC-005
titulo: Busca automática de todas as páginas, com limites de resposta, timeout e cancelamento
status: rascunho
verificacao: ausente
origem: fluxo
criado_em: 2026-12-08
atualizado_em: 2026-12-08
implementado_por: []
---

# SPEC-005 — Busca automática de todas as páginas, com limites de resposta, timeout e cancelamento

## Intenção

Hoje uma listagem paginada devolve só a página pedida. No Mealie,
`recipes list` traz 50 receitas por padrão; quem quer todas precisa repetir
o comando mudando `--page` até `next` vir nulo. Um agente faz o mesmo, uma
chamada de tool por página, gastando turnos e contexto. A fatia 5
(`CLAUDE.md`, Versão 1) faz a extensão buscar as páginas seguintes sozinha,
quando pedido, no comando gerado, no `call` e na tool MCP, com as mesmas
regras nas três (`CLAUDE.md`, Produto).

Buscar muitas páginas expõe três riscos que a chamada única já tem, só que
menores: resposta grande demais (memória da extensão e contexto do agente),
servidor que não responde, e agente que desiste da chamada sem que ela pare.
Por isso a fatia também fecha os itens da issue #10 sobre limite de tamanho
de resposta, tempo máximo e cancelamento pelo cliente MCP, que valem para
toda chamada, paginada ou não.

Formatos reais considerados (specs de referência, só leitura):

| API | Pedido | Resposta |
|---|---|---|
| Mealie (3.1) | `page`, `perPage` | objeto com `items`, `total`, `total_pages`, `next` (texto ou `null`) |
| NetBox (3.0) | `limit`, `offset` | objeto com `results`, `count`, `next` (URL absoluta ou `null`) |
| GitHub, outros | `page`, `per_page` | lista; próxima página no header `Link` (`rel="next"`) |
| Stripe | `starting_after` (cursor) | objeto com `data`, `has_more`; sem link |
| Immich | corpo de POST | objeto com `items`, `nextCursor` |
| Authentik | `page`, `page_size` | `results` e `pagination.next` como número de página |
| Jellyfin | `startIndex`, `limit` | `Items`, `TotalRecordCount`; sem link |

Alternativas descartadas: buscar todas as páginas sempre, sem pedir (um
agente que só quer a primeira receita traria a coleção inteira); configurar
o formato de paginação por API num arquivo (contraria "a API é registrada
uma vez"; pode voltar depois da v1 se um formato real ficar de fora);
reconstruir as páginas a partir de parâmetros conhecidos (`page + 1`,
`offset + limit`) sem olhar o que a API diz (adivinha a regra de cada API e
erra quando ela muda o tamanho da página).

## Comportamento esperado

**Quais operações.** Uma operação é paginável quando é GET e a spec diz,
na resposta de sucesso, onde está a próxima página: um campo `next` no
objeto da resposta (Mealie, NetBox) ou um header `Link` declarado. Os
itens de cada página são a própria resposta, quando ela é uma lista, ou a
única propriedade lista do objeto da página (`items` no Mealie, `results`
no NetBox). Operação sem isso não oferece a busca de todas as páginas.
Outros formatos (cursor, número de página sem link, POST de busca) ficam
para depois, salvo decisão do dono (questão 1).

**Pedir.** A busca de todas as páginas é pedida explicitamente (questão 2):
pela pessoa, com uma flag no comando gerado e no `call`; pelo agente, com
uma entrada da tool, presente só nas tools de operação paginável. Sem
pedido, tudo funciona como antes: uma requisição, uma resposta.

**Seguir.** A primeira requisição é a que o comando ou a tool montaria, com
os parâmetros informados (ex.: `perPage`, filtros, `page` de início). A
seguinte é a indicada pela API (campo `next` ou `Link rel="next"`); link
relativo vale a partir do endereço da API. A busca termina quando a API não
indica próxima página (`next` ausente, `null` ou vazio; sem `Link
rel="next"`) ou quando uma página vem sem itens.

**Credencial e origem.** Cada página segue as regras da SPEC-003 e da
SPEC-004 (origem presa, `security`, `https` ou loopback, redirect, token do
`gh`). Um link de próxima página fora da origem da API (outro host, outra
porta, ou `https` virando `http`) não leva credencial; o que acontece com
ele é a questão 3.

**Fim forçado.** A busca para, sem laço infinito, quando a API indica de
novo uma página já buscada e quando atinge o teto de páginas ou de itens
(questão 4). Parar por teto não é erro: o resultado diz que parou, quantos
itens traz e como continuar. Parar por página repetida é erro.

**Resultado.** Com todas as páginas, o resultado é uma só lista com os
itens de todas as páginas, na ordem em que vieram (questão 5). Na CLI, a
lista vai para a saída padrão e o resumo (páginas, itens, motivo de parada)
para o stderr. Na tool, o resultado traz a lista e o mesmo resumo.

**Erro no meio.** Se uma página depois da primeira falha (HTTP >= 400,
rede, tempo, tamanho, redirect recusado), a busca para: a CLI mostra os
itens já obtidos, diz qual página falhou e por quê, e sai com código
diferente de zero; a tool devolve resultado de erro com os itens já obtidos
e a mesma explicação. O resultado nunca parece completo quando não é.

**Tamanho (issue #10).** Toda resposta da API, paginada ou não, tem um
teto de bytes lidos; acima dele a extensão para de ler, não guarda o resto
e devolve erro que diz o teto. No MCP há ainda um teto para o resultado da
tool, menor, pensado para o contexto de um agente; o que acontece acima
dele é a questão 6.

**Tempo (issue #10).** Toda requisição à API tem um tempo máximo; ao
estourar, a chamada falha com erro que diz o tempo, e nada é reenviado.

**Cancelamento (issue #10).** Quando o cliente MCP cancela uma chamada de
tool, ou fecha a conexão, a requisição em andamento é interrompida e
nenhuma página seguinte é pedida; o servidor segue atendendo as outras
chamadas. Na CLI, interromper o processo (Ctrl-C) para a busca sem pedir
outra página.

## Critérios de aceitação

### Operações pagináveis

- **SPEC-005-01** — Uma operação é paginável se, e só se, é GET e a
  resposta de sucesso declara um campo `next` no objeto ou um header
  `Link`, e os itens são identificáveis (resposta lista, ou objeto com uma
  única propriedade lista). No Mealie `v3.32.0`, `GET /api/recipes` é
  paginável; no NetBox, `GET /api/dcim/devices/` é paginável.
- **SPEC-005-02** — A ajuda do comando gerado e o `show` dizem se a
  operação é paginável; a descrição da tool também.
- **SPEC-005-03** — Operação não paginável não tem a flag de todas as
  páginas no comando gerado nem a entrada na tool; usar a flag nela é
  recusado com erro que diz que a operação não é paginável, sem enviar.

### Pedir todas as páginas

- **SPEC-005-04** — O comando gerado de operação paginável tem uma flag
  que pede todas as páginas, descrita na ajuda; sem ela, o comando envia
  uma só requisição, como antes.
- **SPEC-005-05** — `call` aceita a mesma flag em operação GET; em
  operação paginável segue as páginas pela mesma regra do comando gerado,
  e na que não é, recusa sem enviar (SPEC-005-03).
- **SPEC-005-06** — A tool de operação paginável tem uma entrada booleana
  que pede todas as páginas, com descrição; ausente ou falsa, a tool envia
  uma só requisição, como na SPEC-004.
- **SPEC-005-07** — A entrada de todas as páginas nunca colide com
  parâmetro da spec: numa operação com parâmetro de mesmo nome, o
  parâmetro da API mantém o nome e a entrada usa outro, de forma
  determinística (o mesmo em toda execução sobre a mesma spec).
- **SPEC-005-08** — Para os mesmos valores, comando gerado, `call` e tool
  fazem a mesma sequência de requisições (método, URL, headers) e chegam à
  mesma lista de itens.
- **SPEC-005-09** — Com `--dry-run` e a flag de todas as páginas, o
  comando mostra só a primeira requisição e diz que seguiria as páginas;
  nada é enviado.

### Seguir as páginas

- **SPEC-005-10** — A primeira requisição é a mesma da chamada sem a flag
  (mesmos parâmetros, validação e credencial); parâmetros informados, como
  tamanho e número da página inicial, são respeitados.
- **SPEC-005-11** — Cada página seguinte é pedida no endereço que a API
  indicou: o campo `next` do corpo ou o `Link rel="next"`; link relativo é
  resolvido a partir do endereço da API.
- **SPEC-005-12** — A busca termina, sem erro, quando a última resposta
  não indica próxima página (`next` ausente, `null` ou texto vazio; sem
  `Link rel="next"`) ou vem sem itens.
- **SPEC-005-13** — Contra um servidor que indica como próxima uma página
  já buscada, a busca para com erro que diz a página repetida, sem nova
  requisição a ela.

### Credencial e origem

- **SPEC-005-14** — Cada página com link na origem da API leva a
  credencial pelas mesmas regras da primeira (SPEC-003, SPEC-004-22),
  inclusive redirect não seguido para fora da origem presa.
- **SPEC-005-15** — Um link de próxima página fora da origem da API (outro
  host, outra porta ou `https` para `http`) nunca leva a credencial da API
  nem o token do `gh`; um teste com servidor que aponta `next` para outro
  host confere que lá não chega credencial.
- **SPEC-005-16** — O tratamento do link fora da origem segue a decisão do
  dono na questão 3, e o resultado diz o host indicado, sem credencial nem
  segredo no texto.
- **SPEC-005-17** — O valor da credencial não aparece no resumo, nos
  avisos, nos erros nem no resultado de uma busca de páginas.

### Tetos

- **SPEC-005-18** — A busca tem teto de páginas e teto de itens, com os
  valores da questão 4, documentados na ajuda do comando e na descrição da
  tool.
- **SPEC-005-19** — Ao atingir um teto, a busca para sem pedir outra
  página e o resultado não é erro: diz que parou pelo teto, quantas páginas
  e itens traz e o endereço ou os valores de parâmetro para continuar numa
  nova chamada.
- **SPEC-005-20** — Nenhuma busca, contra nenhum servidor, faz mais
  requisições que o teto de páginas.

### Resultado

- **SPEC-005-21** — Com todas as páginas, o resultado é uma lista JSON com
  os itens de todas as páginas, na ordem recebida, sem perder nem repetir
  item que a API mandou uma vez (forma conforme a questão 5).
- **SPEC-005-22** — Na CLI, a lista vai para a saída padrão; o resumo
  (páginas, itens, motivo de parada) vai para o stderr, e a saída padrão
  continua sendo JSON válido.
- **SPEC-005-23** — Na tool, o resultado traz a lista e o mesmo resumo.

### Erro no meio

- **SPEC-005-24** — Falha numa página depois da primeira (HTTP >= 400,
  rede, tempo, tamanho, redirect recusado) para a busca; nenhuma página
  seguinte é pedida.
- **SPEC-005-25** — Nesse caso a CLI mostra os itens já obtidos, diz no
  stderr qual página falhou e por quê, e sai com código diferente de zero.
- **SPEC-005-26** — Nesse caso a tool devolve resultado marcado como erro,
  com os itens já obtidos, a página que falhou e o motivo; o servidor segue
  atendendo.
- **SPEC-005-27** — Falha na primeira página tem o mesmo resultado da
  chamada sem a flag (SPEC-002, SPEC-004-19).

### Tamanho da resposta (issue #10)

- **SPEC-005-28** — Toda resposta da API, em comando gerado, `call` e
  tool, paginada ou não, tem um teto de bytes lidos (valor da questão 4);
  acima dele a extensão para de ler e devolve erro que diz o teto, sem
  consumir memória além do teto.
- **SPEC-005-29** — Toda tool tem um teto de tamanho do resultado,
  documentado; acima dele vale a decisão do dono na questão 6, e o
  resultado diz que foi limitado e por quê.
- **SPEC-005-30** — Resposta acima do teto não encerra o servidor MCP: a
  chamada seguinte é atendida.

### Tempo e cancelamento (issue #10)

- **SPEC-005-31** — Toda requisição à API, em comando gerado, `call` e
  tool, tem tempo máximo (valor da questão 4); contra um servidor que não
  responde, a chamada falha nesse tempo com erro que diz o limite, e nada
  é reenviado.
- **SPEC-005-32** — Quando o cliente MCP cancela uma chamada de tool em
  andamento, a requisição HTTP dela é interrompida e nenhuma página
  seguinte é pedida; um teste com servidor lento confere que a conexão
  fecha logo após o cancelamento.
- **SPEC-005-33** — Quando o cliente MCP fecha a conexão, as requisições
  em andamento são interrompidas.
- **SPEC-005-34** — Cancelar uma chamada não afeta outra chamada
  simultânea do mesmo servidor, e a chamada seguinte é atendida.

### Mealie de ponta a ponta

- **SPEC-005-35** — Um teste de ponta a ponta no CI, contra Mealie
  `v3.32.0`, cria mais receitas que o tamanho de página pedido e, com
  tamanho de página pequeno e a busca de todas as páginas, obtém pelo
  comando gerado, pelo `call` e pela tool a mesma lista, com todas as
  receitas criadas e quantidade igual ao `total` informado pelo Mealie; no
  fim apaga o que criou.
- **SPEC-005-36** — No mesmo teste, com teto de páginas menor que o
  necessário, o resultado para no teto e diz como continuar.
- **SPEC-005-37** — O log do CI não contém o token de teste do Mealie.

### Compatibilidade

- **SPEC-005-38** — Sem a flag ou a entrada de todas as páginas, comandos
  gerados, `call` e tools mantêm os critérios das SPEC-001 a 004, e os
  testes existentes passam; as únicas mudanças sem pedido são os tetos de
  tamanho e de tempo (28 a 31) e a ajuda, o `show` e a descrição das tools
  (02, 04, 06).

## Fora de escopo

- Paginação por cursor (Stripe `starting_after`, Immich `nextCursor`), por
  número de página sem link (Authentik `pagination.next`, Jellyfin
  `startIndex`) e por POST de busca, salvo decisão na questão 1.
- Arquivo de configuração de paginação por API.
- Valor especial de "tudo numa página" de uma API (ex.: `perPage=-1` no
  Mealie): segue como parâmetro comum.
- Consistência entre páginas: item criado ou apagado durante a busca pode
  aparecer duas vezes ou faltar; a extensão não deduplica.
- Saída em fluxo (uma página por vez na saída padrão) e formatação de
  saída (`--jq`, tabela).
- Mudar tetos e tempo por API registrada ou por variável de ambiente.
- Retentar página que falhou.
- Upload (fatia 6), Swagger 2.0 (fatia 7), login pelo navegador (fatia 8).
- Demais itens da issue #10 não citados aqui.

## Questões em aberto

**[PRECISA ESCLARECER] 1. Formatos da v1.** (A) Só link de próxima página:
campo `next` (Mealie, NetBox) e header `Link` (GitHub e similares).
(B) A + número de página sem link, quando a resposta traz total de páginas
(Authentik, e o Mealie mesmo sem `next`). (C) B + cursor (Stripe, Immich).
A cobre os dois casos reais da decisão (Mealie e NetBox) e o `call` contra
o GitHub; B e C exigem adivinhar qual parâmetro avança. **Recomendação: A.**

**[PRECISA ESCLARECER] 2. Pedido explícito ou automático.** (A) Só com
pedido: flag no comando e no `call` (como `gh api --paginate`), entrada
booleana na tool, padrão uma página. (B) Automático na CLI, pedido na tool.
(C) Automático nas duas. B e C mudam o resultado de comandos que já existem
e enchem o contexto do agente sem ele pedir. **Recomendação: A.**

**[PRECISA ESCLARECER] 3. `next` fora da origem.** (A) Parar com erro que
diz o host; nada é pedido lá. (B) Pedir lá sem credencial e juntar o que
vier. (C) Usar só caminho e query do link na origem da API. Atenção: o
NetBox atrás de proxy costuma devolver `next` com `http://` mesmo servido
por `https`; com A, a busca para nesse caso até a pessoa ajustar o NetBox.
B mistura dados de outro servidor no resultado; C ignora o que a API disse.
**Recomendação: A**, igual ao redirect da SPEC-003.

**[PRECISA ESCLARECER] 4. Valores dos tetos e do tempo.** Proposta: 100
páginas e 10.000 itens por busca na CLI; na tool, 20 páginas e 1.000 itens;
10 MiB por resposta; 30 s por requisição (o mesmo da leitura de spec). A
pessoa pode mudar os tetos de páginas e itens por flag no comando; o
agente não pode passar dos tetos do servidor. **Recomendação: estes
valores, com flag só na CLI.**

**[PRECISA ESCLARECER] 5. Forma do resultado.** (A) Uma lista JSON só com
os itens; os campos de envelope (`total`, `page`, `count`) somem e o resumo
diz páginas e itens. (B) Uma lista de páginas, cada uma como veio (como
`gh api --paginate --slurp`). (C) As páginas uma após a outra, sem
juntar. A é a que uma pessoa e um agente usam direto; B preserva tudo, mas
o agente tem de juntar. **Recomendação: A.**

**[PRECISA ESCLARECER] 6. Resultado de tool acima do teto de tamanho.**
(A) Com todas as páginas, cortar no último item que cabe, como o teto de
itens (SPEC-005-19); sem paginar, erro que diz o tamanho e sugere filtro ou
página menor. (B) Sempre erro. (C) Cortar o texto no teto (o JSON fica
inválido). Valor proposto: 256 KiB. **Recomendação: A.**

## Notas de estado

Rascunho de 2026-12-08 (`produto`). Lido: `CLAUDE.md`, SPEC-001 a 004, o
briefing (seção 2), `internal/invoke`, `internal/mcpserver`, `cmd/call.go`,
`cmd/generated.go` e as specs reais de referência (Mealie, NetBox,
Authentik, Immich, Stripe, Grafana, Jellyfin).

Achado no código atual, relevante para 28 a 34: a resposta é lida inteira,
sem teto; o cliente HTTP das chamadas à API não tem tempo máximo (só a
leitura de spec tem, 30 s); a requisição não recebe o contexto da chamada
de tool, então cancelar no cliente MCP não a interrompe.

Não verificado:

- O texto das issues #15 e #10 (sem acesso ao GitHub nesta etapa): os
  itens da #10 vêm do pedido da sessão principal; conferir contra a issue.
- A forma real do `next` do Mealie `v3.32.0` (relativo ou absoluto, com ou
  sem o prefixo `/api`): a spec só diz `string | null`. O e2e (35) confere.
- Quantas operações do Mealie e do NetBox ficam pagináveis por SPEC-005-01
  (no Mealie, 31 operações têm `page` em query; não medido quantas
  declaram `next`).
- Se o GitHub declara o header `Link` nas respostas da spec dele (afeta se
  o `call` contra o GitHub segue páginas por SPEC-005-01).
- O comportamento do NetBox atrás de proxy com `next` em `http://`: conhecido
  de uso, não testado aqui.
