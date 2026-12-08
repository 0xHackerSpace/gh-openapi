---
id: SPEC-005
titulo: Busca automática de todas as páginas, com limites de resposta, timeout e cancelamento
status: implementada
verificacao: automatizada
origem: fluxo
criado_em: 2026-12-08
atualizado_em: 2026-12-08
implementado_por:
  - internal/spec/paging.go
  - internal/invoke/invoke.go
  - internal/invoke/pages.go
  - internal/mcpserver/schema.go
  - internal/mcpserver/server.go
  - cmd/call.go
  - cmd/generated.go
  - cmd/show.go
  - cmd/cmd.go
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
para depois (decisão 1).

**Pedir.** A busca de todas as páginas é pedida explicitamente (decisão 2):
pela pessoa, com uma flag no comando gerado e no `call`; pelo agente, com
uma entrada da tool, presente só nas tools de operação paginável. Sem
pedido, tudo funciona como antes: uma requisição, uma resposta.

**Seguir.** A primeira requisição é a que o comando ou a tool montaria, com
os parâmetros informados (ex.: `perPage`, filtros, `page` de início). A
seguinte é a indicada pela API (campo `next` ou `Link rel="next"`); link
relativo vale a partir do endereço da API. Link relativo que começa com
`/` e é só o fim do caminho pedido (o Mealie manda `/recipes?...` para
`/api/recipes`) ganha o prefixo que falta; isso muda só o caminho, nunca
a origem (emenda de 2026-12-08, D1 do plano). A busca termina quando a API não
indica próxima página (`next` ausente, `null` ou vazio; sem `Link
rel="next"`) ou quando uma página vem sem itens.

**Credencial e origem.** Cada página segue as regras da SPEC-003 e da
SPEC-004 (origem presa, `security`, `https` ou loopback, redirect, token do
`gh`). Um link de próxima página fora da origem da API (outro host, outra
porta, ou `https` virando `http`) não leva credencial: a busca para com
erro que diz o host, e nada é pedido lá (decisão 3).

**Fim forçado.** A busca para, sem laço infinito, quando a API indica de
novo uma página já buscada e quando atinge o teto de páginas ou de itens
(decisão 4). Parar por teto não é erro: o resultado diz que parou, quantos
itens traz e como continuar. Parar por página repetida é erro.

**Resultado.** Com todas as páginas, o resultado é uma só lista com os
itens de todas as páginas, na ordem em que vieram (decisão 5). Na CLI, a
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
tool, menor, pensado para o contexto de um agente; acima dele, a busca de
páginas corta no último item que cabe e diz como continuar, e a chamada
sem paginar é erro (decisão 6).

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
  resolvido a partir do endereço da API. Emenda (D1 do plano, aprovada
  em 2026-12-08): link relativo que começa com `/`, não é o caminho
  pedido e é o fim dele por segmentos inteiros (`/recipes` para
  `/api/recipes`) é completado com o prefixo que falta (`/api`); a
  completação muda só o caminho, nunca esquema, host ou porta, e a
  origem é conferida depois dela, antes de cada página.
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
- **SPEC-005-16** — Link de próxima página fora da origem para a busca
  com erro, sem nenhuma requisição a ele (decisão 3); o erro diz o host
  indicado, sem credencial nem segredo no texto, e os itens já obtidos
  seguem as regras de erro no meio (24 a 26).
- **SPEC-005-17** — O valor da credencial não aparece no resumo, nos
  avisos, nos erros nem no resultado de uma busca de páginas.

### Tetos

- **SPEC-005-18** — A busca tem teto de páginas e teto de itens
  (decisão 4): na CLI, 100 páginas e 10.000 itens, que a pessoa muda por
  flag no comando gerado e no `call`; na tool, 20 páginas e 1.000 itens,
  fixos (o agente não muda). Os valores estão na ajuda do comando e na
  descrição da tool.
- **SPEC-005-19** — Ao atingir um teto, a busca para sem pedir outra
  página e o resultado não é erro: diz que parou pelo teto, quantas páginas
  e itens traz e o endereço ou os valores de parâmetro para continuar numa
  nova chamada.
- **SPEC-005-20** — Nenhuma busca, contra nenhum servidor, faz mais
  requisições que o teto de páginas.

### Resultado

- **SPEC-005-21** — Com todas as páginas, o resultado é uma lista JSON com
  os itens de todas as páginas, na ordem recebida, sem perder nem repetir
  item que a API mandou uma vez; os campos de envelope (`total`, `page`,
  `count`) não entram (decisão 5).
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
  tool, paginada ou não, tem um teto de 10 MiB lidos (decisão 4);
  acima dele a extensão para de ler e devolve erro que diz o teto, sem
  consumir memória além do teto.
- **SPEC-005-29** — Toda tool tem um teto de 256 KiB para o resultado,
  documentado (decisão 6). Com todas as páginas, acima dele a lista para
  no último item que cabe, sem ser erro, e o resultado diz que foi
  limitado e como continuar; sem paginar, acima dele o resultado é erro
  que diz o tamanho e sugere filtro ou página menor.
- **SPEC-005-30** — Resposta acima do teto não encerra o servidor MCP: a
  chamada seguinte é atendida.

### Tempo e cancelamento (issue #10)

- **SPEC-005-31** — Toda requisição à API, em comando gerado, `call` e
  tool, tem tempo máximo de 30 s (decisão 4); contra um servidor que não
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
  `startIndex`) e por POST de busca (decisão 1).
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

## Decisões do dono

Decididas pelo Ian em 2026-12-08, todas como recomendado:

1. **Formatos da v1 (A).** Só link de próxima página: campo `next` no
   corpo (Mealie, NetBox) e header `Link` com `rel="next"` (GitHub e
   similares). Número de página sem link e cursor ficam fora (exigem
   adivinhar qual parâmetro avança).
2. **Pedido explícito (A).** Só quando pedido: flag no comando gerado e no
   `call` (como `gh api --paginate`), entrada booleana na tool; o padrão é
   uma página. Nada muda em comando que já existe sem o pedido.
3. **`next` fora da origem (A).** A busca para com erro que diz o host;
   nada é pedido lá, como no redirect da SPEC-003. NetBox atrás de proxy
   que devolve `next` em `http://` para nesse ponto até a pessoa ajustar o
   NetBox.
4. **Tetos e tempo (como propostos).** CLI: 100 páginas e 10.000 itens por
   busca, mudáveis por flag. Tool: 20 páginas e 1.000 itens, fixos. Toda
   resposta: 10 MiB. Toda requisição: 30 s.
5. **Forma do resultado (A).** Uma lista JSON só com os itens; o envelope
   (`total`, `page`, `count`) sai; o resumo (stderr na CLI, no resultado
   da tool) diz páginas, itens e motivo de parada.
6. **Tool acima do teto de tamanho (A).** Teto de 256 KiB. Com todas as
   páginas, cortar no último item que cabe e dizer como continuar; sem
   paginar, erro que diz o tamanho e sugere filtro ou página menor.

## Notas de estado

Rascunho de 2026-12-08 (`produto`); aprovada pelo Ian no mesmo dia (ver
"Decisões do dono"). Lido: `CLAUDE.md`, SPEC-001 a 004, o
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
- A forma real do `next` do Mealie `v3.32.0`: conferida depois na sonda
  (T01): relativo, sem `/api`, com os filtros; ver a emenda da
  SPEC-005-11. O e2e (35) confere de novo.
- Quantas operações do Mealie e do NetBox ficam pagináveis por SPEC-005-01
  (no Mealie, 31 operações têm `page` em query; não medido quantas
  declaram `next`).
- Se o GitHub declara o header `Link` nas respostas da spec dele (afeta se
  o `call` contra o GitHub segue páginas por SPEC-005-01).
- O comportamento do NetBox atrás de proxy com `next` em `http://`: conhecido
  de uso, não testado aqui.

**Implementação (2026-12-08, `implementador`, ramo `docs/spec-fatia-5`):
parcial.** T01 (sonda, feita antes) e T02 a T11 com código e teste; o e2e
(T11) rodou e passou no job `e2e` do PR (run 47991533425, antes do
retrabalho 1); T12 local; T13
(manual) não feito. Nenhuma
dependência nova (`go.mod` e `go.sum` sem diff contra a `main`). D1
(completar o prefixo do `next` relativo pelo caminho da operação) emenda a
SPEC-005-11; D2 aceita o pior caso de memória da CLI.

Exercitado por teste unitário (`go test ./...` e `go test -race ./...`,
chaveiro sempre pelo mock, servidores `httptest`, cliente MCP do SDK por
transporte em memória): 01 a 34 e 38. 35 e 36 pelo e2e (`e2e/paginacao_test.go`, run
47991533425). Falta: a leitura do log do job pelo `verificador` (37) e o
manual (T13).

Achados da implementação:

- Fechar a sessão pelo `ClientSession.Close` do SDK v1.9.1 é gracioso:
  espera a chamada em andamento terminar antes de fechar o transporte, então
  o servidor só vê a conexão cair depois. O teste de 33 fecha o transporte
  do cliente direto (o que acontece quando o cliente cai ou fecha a entrada
  padrão): o servidor cancela a chamada e a requisição HTTP fecha em menos
  de 1 s, como o plano leu no código.
- O `net/http` repete uma vez, por conta própria, um GET cuja conexão
  reusada (keep-alive) cai antes de qualquer resposta. É do transporte
  padrão, valia antes desta fatia e não atinge o prazo (30 s): estouro de
  prazo nunca é repetido. Numa busca de páginas isso pode pedir a mesma
  página duas vezes, nunca a seguinte; o teste de 24 aceita isso.
- Retrabalho 1 (`revisor`): GET paginável com corpo manda o mesmo corpo
  em cada página (a primeira igual à sem paginar); o corpo de erro é
  mascarado antes do corte de 1 KiB; o teto de páginas ou de itens para a
  busca antes de conferir o próximo link (a continuação só aparece se o
  link for válido e da origem); paginável por corpo só quando o schema de
  `next` aceita texto; corte por bytes no primeiro item de uma página não
  conta a página.
- `NetBox` e header `Link` seguem só em fixture; Ctrl-C na CLI sem teste
  automatizado (padrão do Go, a observar no manual).

**2026-12-08, manual (T13) feito; estado: implementada.** No Mealie `v3.32.0`
de teste passaram `--paginate` (comando gerado e `call`), teto e continuação,
busca preservada, `--dry-run`, Ctrl-C e um cliente MCP real. Não exercitado
contra API real: tetos da tool e padrão da CLI, 10 MiB, 30 s, erro no meio,
cancelamento MCP, NetBox e header `Link` (só testes automatizados). A busca sem
aspas do Mealie é difusa. Falta o plural em "teto de 1 páginas".
