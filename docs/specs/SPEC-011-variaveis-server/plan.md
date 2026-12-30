---
spec: SPEC-011
criado_em: 2026-12-29
atualizado_em: 2026-12-29
---

# Plano — SPEC-011

## Abordagem

A escolha é um valor só, `spec.ServerChoice{Item int; Vars map[string]string}`
(`Item` 0 = não escolhido). Ela vem das flags ou do registro e entra nas
funções que já decidem o endereço: `registry.baseFor` (registro e uso direto
por URL) e `invoke.Address` (chamada, `show`, ajuda e MCP). Sem escolha, o
caminho de código e o resultado são os de hoje. Nada muda em credencial,
paginação nem envio: a proteção da credencial é recusar, antes de tudo, a URL
que sai da origem. Nenhuma dependência nova.

### 1. Troca de variáveis (`internal/spec/server.go`)

- `ServerURL(s, vars ...map[string]string)`: o valor informado vence o
  `default`, só para variável declarada em `s.Variables`. Variável sem
  `default` com valor deixa de ser "missing". A troca é a mesma
  `ReplaceAllStringFunc` de hoje: uma passada, todas as ocorrências, e um
  valor com `{outra}` não é expandido de novo. Com valores informados, o erro
  de `url.Parse` sai como `invalid URL`, sem o texto do `net/url`.
- `Unusable` é aplicada ao resultado, como hoje. `CheckServer` não muda.
- Novas, pequenas: conferir os valores das flags contra um item (declarada?
  no `enum`, comparação exata, `enum` vazio = sem `enum`; fora do `enum` é
  recusa) e filtrar os valores do registro para um item (só os que ele
  declara e aceita; o filtro vale só para valores do registro).
- Função única de escolha, também aqui: `spec.PickServer` recebe a lista, a
  escolha, o padrão e um filtro opcional (a origem, para lista de operação ou
  de caminho). `registry.baseFor` e `invoke.Address` a chamam; a regra da
  seção 3 não é copiada.
- Mensagens: as recusas de sintaxe, de `enum`, de `url.Parse` e de `Unusable`
  nunca repetem o valor informado. Só a recusa por outra origem mostra o
  endereço resultante (SPEC-011-20), montado depois de `Unusable` passar (sem
  usuário, senha, query nem fragmento) e impresso por `spec.Line`. Nome de
  variável e valores de `enum` passam por `spec.Line(spec.Shown(...))`.

### 2. Lista numerada e Swagger 2.0 (`internal/spec/swagger2.go`)

`doc.Servers` **não muda**: segue com o item único que `servers2` já monta
(`https` quando listado). A marca `swagger2Mark` guarda a lista numerada, um
item por entrada de `schemes`, na ordem da spec (`ws` e `wss` têm número e
são recusados por `Unusable`). `spec.RootServers(doc) (lista, padrao)`
devolve: na 3.x, `doc.Servers` e -1 (seleção automática); no 2.0, a lista da
marca e a posição do item de `doc.Servers`. Sem `host` ou sem `schemes`, a
lista é a de `doc.Servers` (decisão 3).

Assim o caminho sem flags, o `invoke.Base` e o teste que exige um item em
`doc.Servers` (`swagger2_test.go`) ficam como estão.

### 3. Qual item (uma regra por lista)

Valores de um item = os do registro que ele declara e aceita, por cima deles
os das flags.

1. `--server-item N`: o item `N` da lista que vale, sem passar a outro.
2. Chamada a API registrada, lista da raiz, com item gravado: esse item.
3. Lista de operação ou de caminho: a regra de `invoke.Address` de hoje, o
   primeiro utilizável na origem da base.
4. Lista da raiz sem item (`api add`, uso direto, registro sem item gravado):
   a regra de `baseFor` de hoje, o primeiro absoluto utilizável, senão o
   primeiro relativo utilizável. No 2.0, o item `padrao`. Exceção: no uso
   direto por arquivo (`regBase` vazio), o único candidato é o item 1, como
   hoje (SPEC-001-43).

Na escolha automática, os itens são visitados na ordem; o primeiro visitado
que declara uma variável das flags com `enum` que não aceita o valor encerra
a escolha com a mensagem do SPEC-011-07 (nome e valores aceitos), sem tentar
o item seguinte (decisão 4). Do mesmo jeito, item que serve sem os valores
das flags e deixa de servir com eles (outro esquema, porta inválida, sem
host, `?`, `#`, usuário) encerra a escolha com a recusa do SPEC-011-10; item
que já não servia sem esses valores segue pulado, como hoje. Escolhido o item, toda variável das flags
precisa estar declarada nele; senão a chamada é recusada com as variáveis
dele e, se outro item a declara, com o `--server-item` dele. Ex.:
`[B, A{x}]` com `--server-var x=1` recusa e indica `--server-item 2`.

O mesmo desencontro de `enum` tem, portanto, dois desfechos: valor de flag
(também o do registro reenviado como flag no `api refresh`) é recusado (07
e 16); valor do registro em item de operação ou de caminho cai no `default`
(18).

### 4. Registro (`internal/registry/registry.go`)

Campos novos em `Entry`, todos com `omitempty`:

```go
ServerItem   int               `json:"server_item,omitempty"`        // a partir de 1
ServerChosen bool              `json:"server_chosen,omitempty"`      // houve --server-item ou --server-var
ServerVars   map[string]string `json:"server_vars,omitempty"`        // só os de --server-var
```

- `server_item` é gravado quando a base vem de um item de `servers`
  (`base_from` = `servers`) ou quando houve `--server-item` ou `--server-var`
  (também em item relativo, com `base_from` = `origem`). Com `--server` ou
  base tirada da origem sem escolha, não há item.
- Registro anterior não tem os campos e se comporta como hoje. Não há
  migração. Binário antigo ignora os campos; um `api refresh` feito por ele
  os descarta.
- `baseFor` vira um envoltório de uma função que recebe a escolha e devolve
  também o item; `Prepare` ganha `choice ...spec.ServerChoice`. As chamadas
  atuais, inclusive nos testes, seguem compilando.
- `api refresh`, se `ServerChosen`, monta a escolha com `ServerItem` e
  `ServerVars` juntos e chama `Prepare`: mesma conferência do `api add`, e o
  valor gravado nunca pula de item. Falha indica `api add --force` com a nova
  escolha. Sem `ServerChosen`, a base é selecionada de novo, como hoje (decisão 2).
- `api add --force` monta o registro do zero: a escolha anterior some.

### 5. Endereço da chamada (`internal/invoke/server.go`)

`Address(doc, op, regBase, server, choices ...invoke.Choice)`, com
`Choice{Stored, Flags spec.ServerChoice}`. As chamadas atuais seguem
compilando.

- `server` junto de `Flags`: recusa (06).
- Sem `Flags`: lista da raiz devolve a base, sem trocar nada de novo; lista
  de operação ou de caminho usa a regra de hoje com os valores de `Stored`.
- Com `Flags`:
  1. A base sem as flags é **sempre** `invoke.Base(doc, regBase, "")`, com ou
     sem registro. Sem base, recusa e pede `--server`. Consequência: spec em
     arquivo cujo primeiro item tem variável sem `default` não tem base e
     recusa mesmo com `--server-var` (SPEC-011-21). O SPEC-011-05 vale para
     `api add`.
  2. Item pela seção 3, sobre a lista que vale (a da raiz vem de
     `RootServers`).
  3. `ServerURL` com os valores, `Unusable`, resolução contra a base e
     comparação por `credential.Origin` sobre a URL já parseada.
  4. Outra origem: `ServerError` com o endereço resultante, a origem da base
     e a indicação de `--server` ou de registrar com outro nome e a escolha.
     Vale com ou sem credencial. Na mesma origem, a URL sai com esquema, host
     e porta escritos como na base.

A recusa fica onde `Address` já é chamada em `runEntry` e `call`: antes do
corpo, de `effective` (renovação), da abertura de arquivo e da pergunta do
DELETE, e também com `--dry-run`. No `api add`, fica dentro de `Prepare`,
antes de `staleCredential` e de `Save`.

### 6. CLI e MCP

- Um ajudante em `cmd` registra e lê as duas flags para `api add`, `call` e
  os comandos gerados. `--server-var` é `StringArray`; recusa sem `=`, nome
  vazio, valor vazio e nome repetido. `--server-item` é lida como texto e
  convertida no código (inteiro de 1 em diante), para o erro não repetir o
  argumento; o limite superior é conferido com a lista.
- `"server-var"` e `"server-item"` entram em `catalog.fixedFlags`. Parâmetro
  ou campo com esses nomes perde a flag própria e segue por `-p` e `-f`.
- MCP: nenhuma entrada nova. `mcpserver.Options` ganha a escolha gravada e a
  passa a `Address` como `Stored`, para a tool chamar a mesma URL do comando
  gerado em operação com `servers` próprio. `cmd/mcp.go` a preenche.

### 7. O que a pessoa vê (`cmd/show.go`)

`serverLine` (usada por `show` e pela ajuda) recebe a escolha gravada. Quando
a lista que vale tem mais de um item ou alguma variável, imprime um bloco
`Servers:` numerado, com o endereço de cada item e, por variável, nome,
`default`, `enum` completo e `spec.Summary` da descrição. Item que não expande
ou não serve aparece com o modelo (`spec.Shown`) e o motivo, sem erro.

Item em vigor: na lista de operação ou de caminho, o que `Address` escolhe sem
flags; na da raiz, o item gravado; sem item gravado, o primeiro cujo endereço
é igual à base; se nenhum, nada é marcado e o bloco diz que vale a base.
Valores em vigor: o do registro, se o item o aceita, senão o `default`.

`api add` e `api show` (`printEntry`) mostram o item e os valores só quando
houve escolha por flag. Sem escolha, a saída não muda.

## Artefatos

| Arquivo | Ação | Papel |
|---|---|---|
| `internal/spec/server.go`, `server_test.go` | alterar | `ServerChoice`, `ServerURL` com valores, conferências |
| `internal/spec/swagger2.go`, `swagger2_test.go` | alterar | Lista numerada na marca e `RootServers` |
| `internal/registry/registry.go`, `registry_test.go`, `swagger2_test.go` | alterar | Escolha em `baseFor`, `Prepare` e `Entry` |
| `internal/invoke/server.go`, `server_test.go` | alterar | `Address` com escolha e recusa por origem |
| `internal/catalog/catalog.go`, `catalog_test.go` | alterar | Duas flags fixas |
| `internal/mcpserver/server.go`, `server_test.go` | alterar | Escolha gravada em `Options` |
| `cmd/server_flags.go` | criar | Registrar e ler as duas flags |
| `cmd/api.go` | alterar | `api add`, `api refresh`, `printEntry`, uso |
| `cmd/call.go`, `cmd/generated.go` | alterar | Flags, chamada a `Address`, ajuda das flags fixas |
| `cmd/show.go` | alterar | Bloco `Servers:` |
| `cmd/mcp.go`, `cmd/cmd.go` | alterar | Escolha para o MCP; texto de ajuda |
| `cmd/server_vars_test.go` | criar | Testes das três interfaces |
| `docs/{comandos-gerados,registrar-api,referencia,limitacoes,swagger2,servidor-mcp}.md` e `.pt-BR.md` | alterar | Documentação |
| `docs/specs/SPEC-001-*/spec.md`, `SPEC-002-*/spec.md`, `SPEC-007-*/spec.md` | alterar | Emendas |

## Cobertura dos critérios

"Teste" é teste automático em Go; o arquivo está na tarefa do `tasks.md`.

| Critério | Como é satisfeito | Como é verificado |
|---|---|---|
| SPEC-011-01 | Flags nos três comandos; `ServerURL` com valores | Teste: variável repetida na URL, em `api add`, `call` e comando gerado |
| SPEC-011-02 | Seção 3, regra 1 | Teste: item N nos três; item N inutilizável não cai em outro |
| SPEC-011-03 | Valores do item = registro, depois flags | Teste: com e sem valor gravado |
| SPEC-011-04 | Seção 3, regras 1 a 4 | Teste: uma linha por regra, "nenhum item serve" e item com `enum` que recusa não é pulado |
| SPEC-011-05 | `ServerURL` não marca "missing" com valor | Teste: spec recusada sem a flag é registrada com ela |
| SPEC-011-06 | Recusa em `Address` e no `api add` | Teste nos três comandos |
| SPEC-011-07 | Conferência de `enum`, comparação exata, sem pular item (decisão 4) | Teste: mensagem com nome e valores; `EU` contra `eu`; `[A{enum}, B]` recusa |
| SPEC-011-08 | Conferência de declaradas depois de escolher o item | Teste: com e sem outro item que declara |
| SPEC-011-09 | Ajudante de flags; limite superior em `Address` e `baseFor` | Teste em tabela: cada caso, inclusive 0, `a`, N+1 |
| SPEC-011-10 | `Unusable` sobre o resultado | Teste: valor com `@`, `?`, `#`, outro esquema; `/x` e `//host` seguem |
| SPEC-011-11 | Mensagens sem o valor; `Shown` e `Line` | Teste: segredo marcado no valor e na spec não aparece em stdout, stderr nem erro |
| SPEC-011-12 | Recusa antes de renovar, abrir arquivo, perguntar, gravar | Teste: contador do servidor, do provedor e registro intacto, com `--dry-run` |
| SPEC-011-13 | `Prepare` grava base, item e valores; `printEntry` | Teste: saída de `api add`/`api show` e chamada sem flags |
| SPEC-011-14 | Sem escolha, código de hoje; campos `omitempty` | Teste: testes atuais sem alteração; JSON antigo chama a mesma URL |
| SPEC-011-15 | `api refresh` reenvia a escolha a `Prepare` | Teste: refresh mantém item e valores; troca de origem pede confirmação |
| SPEC-011-16 | Conferência estrita no refresh; mensagem | Teste: item some, variável some, `enum` muda; arquivo idêntico |
| SPEC-011-17 | `api add --force` monta do zero | Teste: campos somem; confirmação de origem |
| SPEC-011-18 | Valores de `Stored` filtrados por item | Teste: aceito, fora do `enum` e variável de outro nome; outra origem recusa |
| SPEC-011-19 | Flags não passam por `Save` | Teste: arquivo do registro e chaveiro idênticos depois da chamada |
| SPEC-011-20 | Comparação de origem (seção 5) | Teste: host, porta e esquema diferentes, com login, com variável e sem credencial: zero requisição |
| SPEC-011-21 | Base de `invoke.Base(doc, regBase, "")` | Teste: arquivo e URL; sem base; nenhum header de credencial |
| SPEC-011-22 | Mesma `Address` em `call` e comando gerado | Teste: `--dry-run` dos dois dá a mesma URL ou a mesma recusa |
| SPEC-011-23 | Schema das tools não muda; `Stored` no MCP | Teste: entradas das tools e URL chamada igual à do comando |
| SPEC-011-24 | Bloco `Servers:` | Teste: `show` e `--help`; marcação; um item sem variável sai como antes |
| SPEC-011-25 | Item ruim vira linha com motivo | Teste: item sem `default` e com `ftp://`, saída 0 |
| SPEC-011-28 | `RootServers` e marca do 2.0 | Teste: `[http, https]` sem flag usa https; item 1 usa http; `schemes` de operação sem efeito |
| SPEC-011-26 | `fixedFlags` | Teste: parâmetro e campo `server-var`/`server-item` por `-p`/`-f` |
| SPEC-011-27 | Guias e limitações nos dois idiomas | Manual: revisão; `grep` da frase antiga em `limitacoes*.md` |

## Conformidade com o briefing

- Um lugar só para endereço: as três interfaces passam por `invoke.Address`.
- O token só vai ao host registrado; a escolha numa chamada não troca origem.
- Nada vira parâmetro de tool.
- `list`, `show` e `call` continuam. Sem dependência nova.
- Toca credencial e rede: pede `seguranca`, além de `especialista-openapi`,
  `revisor` e `verificador`.

## Alternativas descartadas

- Emitir um `server` por esquema no `doc.Servers` do 2.0: mudaria `invoke.Base`,
  `baseFor` e a preferência por `https`, contra o SPEC-011-14.
- Gravar a spec ou a base-modelo já trocada: perderia o `api refresh`.
- Aplicar a escolha dentro de `invoke.Base`: ela é usada pelo MCP e pela base
  de comparação, que precisam ignorar as flags.
- Enviar a outra origem sem credencial: descartado pela spec (decisão 1).

## Riscos

- Credencial em outra origem: sinal é um teste de "zero requisição" falhar. A
  camada de envio segue prendendo a credencial à origem, como segunda trava.
- Regressão no uso sem flags: os testes atuais de `servers` e de Swagger 2.0
  precisam passar sem edição.
- Parâmetro de API chamado `server-var` ou `server-item` perde a flag própria
  (previsto no SPEC-011-26).

## Decisões do fim do plano

1. **Flags numa chamada a API registrada sem item gravado (registro antigo,
   `--server` ou base da origem), lista da raiz: qual item?** Decidido pelo
   Ian em 2026-12-29: a regra do registro (primeiro absoluto utilizável,
   senão relativo), leitura literal do SPEC-011-04. Ex.: itens `[a, b]` e
   base em `b`: `--server-var` escolhe `a` e recusa por outra origem; a
   pessoa usa `--server-item 2`.
2. **`api refresh` reaplica o item de um registro feito sem nenhuma das duas
   flags?** Decidido pelo Ian em 2026-12-29: não; a base é selecionada de
   novo, como hoje. Com qualquer das flags, item e valores são reaplicados
   juntos.
3. **Swagger 2.0 sem `host` (ou sem `schemes`): o que é numerado?** Decidido
   pelo Ian em 2026-12-29: a lista de um item de hoje. `ws` e `wss` ocupam
   número quando há `host`.
4. **Escolha automática e `enum`: se o item 1 recusa o valor e o item 2
   aceita, usa o 2?** Decidido pelo Ian em 2026-12-29: não. O item cujo
   `enum` não aceita o valor dado não é pulado: a chamada ou o registro é
   recusado com erro claro, que nomeia a variável e os valores aceitos, sem
   repetir o valor, usuário nem senha. Descartado: pular para o item 2 (a
   recomendação original do plano), porque um valor digitado errado mudaria
   em silêncio o servidor registrado ou chamado.

Aviso: o pedido desta etapa citou emenda à SPEC-003, mas a seção "Emendas" da
SPEC-011 só lista SPEC-001, SPEC-002 e SPEC-007. Nenhuma emenda à SPEC-003 foi
planejada.
