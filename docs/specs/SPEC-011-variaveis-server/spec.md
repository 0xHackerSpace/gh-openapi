---
id: SPEC-011
titulo: "Variáveis de server: escolher valor e enum"
status: implementada
verificacao: automatizada
origem: issue
criado_em: 2026-12-29
atualizado_em: 2026-12-29
implementado_por:
  - internal/spec/server.go
  - internal/spec/swagger2.go
  - internal/registry/registry.go
  - internal/invoke/server.go
  - internal/catalog/catalog.go
  - internal/mcpserver/server.go
  - cmd/server_flags.go
  - cmd/api.go
  - cmd/call.go
  - cmd/generated.go
  - cmd/show.go
  - cmd/mcp.go
  - cmd/cmd.go
---

# SPEC-011 — Variáveis de server: escolher valor e enum

Issue de origem: 0xHackerSpace/gh-openapi#93.

## Intenção

Muitas APIs publicam o endereço em `servers` com variáveis (região, ambiente,
porta, prefixo) ou com vários itens. Hoje a extensão usa sempre o `default`
da variável, ignora o `enum` e não deixa a pessoa escolher o item da lista.
Para chamar outra região ou ambiente, ela precisa montar a URL inteira à mão e
passar em `--server`, sem conferência contra o que a especificação permite.

A issue diz que só o primeiro item de `servers` vale. Isso é exato no uso
direto sem base própria, como spec em arquivo (SPEC-001-43). No registro, no
uso direto por URL (SPEC-007-41) e no `servers` de operação ou de caminho, a
extensão já pula itens não utilizáveis (SPEC-001-28, 47 e 48), mas a pessoa
continua sem escolha.

Alternativas descartadas:

- Continuar só com `--server`: obriga a conhecer e digitar a URL inteira.
- Perguntar o valor no terminal: não serve para script nem para o MCP.
- Deixar o agente escolher o valor por entrada da tool MCP: o agente passaria
  a escolher para qual host vão os dados da chamada (ver MCP, abaixo).

## Comportamento esperado

**Duas escolhas novas.** A pessoa dá valor a uma variável com
`--server-var nome=valor` (repetível) e escolhe o item da lista com
`--server-item N`, em que `N` é a posição, a partir de 1, como o `show` a
numera. As duas valem em `api add`, em `call` e nos comandos gerados.

**Sobre qual lista.** Vale a lista que já decide a chamada: a da operação,
senão a do caminho, senão a da raiz (SPEC-001-34). Em `api add` vale a da raiz.

**Enum.** Variável com `enum` só aceita um dos valores listados. Sem `enum`,
aceita qualquer valor não vazio. Em todos os casos, a URL que resulta da troca
passa pela mesma regra de endereço utilizável que já vale para `servers` e
`--server` (SPEC-001-39 e 47).

**Registro.** O que a pessoa escolhe em `api add` faz parte do registro: o
endereço base é o resultado, e as chamadas seguintes e o MCP o usam sem
repetir as flags. A credencial fica presa à origem desse resultado, como hoje.

**Numa chamada.** A escolha vale só para aquela chamada, não altera o registro
e só muda o endereço dentro da mesma origem (esquema, host e porta). Se a URL
final cai em outra origem, a chamada é recusada antes de qualquer envio, e a
mensagem indica `--server` ou o registro da API com outro nome e a escolha
desejada. A credencial nunca vai a outra origem por causa de uma variável ou de
um item. No uso direto, sem registro, a comparação é com a origem da base que
esse uso tem sem as flags; sem essa base, a chamada é recusada com a indicação
de `--server` (SPEC-001-43).

**MCP.** As tools não ganham entrada para variável nem para item. O endereço
é o do registro, e o motivo é o de SPEC-004-14 e SPEC-001-37: quem decide o
destino dos dados é a pessoa, não o agente nem a spec. Para outra região ou
ambiente no MCP, a pessoa registra a API com outro nome e a escolha desejada.

**O que a pessoa vê.** `show` e a ajuda do comando gerado listam os itens da
lista que vale, numerados, e, para cada variável, o `default`, o `enum` quando
existe e a descrição. `api add` e `api show` mostram o item e os valores
escolhidos.

## Critérios de aceitação

### Dar valor e escolher item

- **SPEC-011-01** — `api add`, `call` e todo comando gerado aceitam
  `--server-var nome=valor`, repetível, e a URL usada tem o valor informado no
  lugar de `{nome}`, em todas as ocorrências.
- **SPEC-011-02** — Os três aceitam `--server-item N`, com `N` a partir de 1, e
  a URL usada vem do item de posição `N` da lista que vale, sem passar a outro
  item quando esse não serve. Numa chamada, item que leva a outra origem é
  recusado (SPEC-011-20).
- **SPEC-011-03** — Variável não informada usa o valor escolhido no registro,
  quando há; senão o `default`.
- **SPEC-011-04** — O item usado é, nesta ordem: o de `--server-item`; numa
  chamada a API registrada, na lista da raiz, o item gravado no registro; senão,
  o que a seleção automática de hoje escolhe depois de aplicados os valores
  informados. Este último caso cobre `api add`, lista de operação ou de caminho,
  uso direto e registro sem item gravado (feito com `--server`, com base tirada
  da origem ou anterior a esta spec). Se nenhum item serve, a chamada ou o
  registro é recusado com o motivo.
- **SPEC-011-05** — Uma variável sem `default` que recebe valor deixa de tornar
  o item não utilizável: uma spec antes recusada em `api add` por esse motivo é
  registrada quando o valor é informado.
- **SPEC-011-06** — `--server` junto de `--server-var` ou de `--server-item` é
  recusado, com mensagem que diz para usar um ou outro.

### Recusas

- **SPEC-011-07** — Valor fora do `enum` é recusado com mensagem que nomeia a
  variável e lista os valores aceitos. A comparação é exata, com maiúsculas e
  minúsculas.
  _Emenda de esclarecimento (2026-12-29): na seleção automática, o item cujo
  `enum` não aceita o valor dado não é pulado: a recusa acontece ali, sem
  passar ao item seguinte (decisão 4 do plano). (Autorizado pelo Ian em
  2026-12-29, issue #93.)_
- **SPEC-011-08** — Variável que o item usado não declara é recusada com
  mensagem que lista as variáveis dele e, quando outro item a declara, indica
  `--server-item`.
- **SPEC-011-09** — São recusados: argumento sem `=`, nome vazio, valor vazio,
  a mesma variável informada duas vezes e `--server-item` que não seja um
  inteiro entre 1 e o número de itens.
- **SPEC-011-10** — URL resultante que não é endereço utilizável (usuário ou
  senha, query, fragmento, esquema que não é `http` nem `https`, sem host,
  relativa sem `/` inicial, URL inválida) é recusada, inclusive quando o
  problema vem do valor informado. Endereço relativo com `/` e `//host` seguem
  resolvidos como hoje (SPEC-001-44 e 45).
  _Emenda de esclarecimento (2026-12-29): quando é o valor informado que
  torna o item inutilizável, a recusa acontece nesse item, sem passar ao item
  seguinte; item que já não servia sem o valor segue pulado, como hoje.
  (Autorizado pelo Ian em 2026-12-29, issue #93.)_
- **SPEC-011-11** — Nenhuma mensagem repete usuário, senha, query ou fragmento
  vindos da spec ou do valor informado, e texto vindo da spec sai sem
  caracteres de controle.
- **SPEC-011-12** — Toda recusa desta spec termina com código diferente de
  zero, sem requisição à API, sem gravar registro, sem renovar credencial, sem
  abrir arquivo de upload e sem perguntar no DELETE, também com `--dry-run`.

### Registro

- **SPEC-011-13** — Depois de `api add` com as flags, o endereço base é a URL
  resultante, mostrado na saída de `api add` e em `api show`, junto do item e
  dos valores escolhidos; chamadas sem flags usam essa base.
- **SPEC-011-14** — Sem as flags, `api add` escolhe a mesma base que escolhe
  hoje, e registros já existentes chamam a mesma URL de antes.
- **SPEC-011-15** — `api refresh` reaplica o item e os valores do registro.
  Mudança de origem pede a confirmação de hoje (SPEC-001-22, SPEC-003-22).
- **SPEC-011-16** — Se o item escolhido não existe mais, a variável sumiu ou o
  valor saiu do `enum`, `api refresh` falha, o registro fica intacto e a
  mensagem indica `api add --force` com a nova escolha.
- **SPEC-011-17** — Substituir um registro (`api add --force`) descarta a
  escolha anterior, e a mudança de origem pede a confirmação de hoje.
- **SPEC-011-18** — Num item de operação ou de caminho, o valor escolhido no
  registro vale para variável de mesmo nome que o aceite (sem `enum`, ou valor
  dentro dele); senão vale o `default`. A comparação de origem de SPEC-001-36 a
  49 é feita sobre o resultado.

### Numa chamada

- **SPEC-011-19** — As flags em `call` e nos comandos gerados não alteram o
  registro, a base gravada nem a origem a que a credencial fica presa.
- **SPEC-011-20** — Em `call` e nos comandos gerados de API registrada, URL
  resultante na origem da base registrada é chamada com as regras de credencial
  de hoje; em outra origem (inclusive só porta ou esquema diferente), a chamada
  é recusada, com ou sem credencial, e a mensagem mostra o endereço resultante,
  a origem da base e a indicação de `--server` ou de outro registro.
- **SPEC-011-21** — As flags valem também em `call` com spec por arquivo ou
  URL, sem registro. A origem de comparação é a da base que esse uso tem sem as
  flags; outra origem, ou nenhuma base, recusa a chamada com a indicação de
  `--server`. Nenhuma credencial de login ou de variável de ambiente é enviada
  (SPEC-003-23).
- **SPEC-011-22** — `--dry-run` mostra a URL final, já com item e valores, e,
  para os mesmos valores numa mesma API, `call` e o comando gerado chamam a
  mesma URL ou recusam os dois.

### MCP

- **SPEC-011-23** — A extensão não acrescenta a nenhuma tool entrada própria
  para variável, item ou endereço (parâmetro da API com nome parecido segue
  como qualquer outro), e a tool chama a mesma URL que o comando gerado sem
  flags, também quando o registro tem item e valores escolhidos.

### O que a pessoa vê

- **SPEC-011-24** — Quando a lista que vale tem mais de um item ou alguma
  variável, `show` e a ajuda do comando gerado listam os itens numerados, com o
  endereço de cada um, e, por variável, o nome, o `default`, o `enum` completo
  quando existe e a primeira linha da descrição. A saída marca o item e os
  valores em vigor, isto é, os que valem numa chamada sem as flags. Fora desse
  caso, a saída não muda.
- **SPEC-011-25** — Com essa lista, o `show` e a ajuda terminam sem erro mesmo
  que algum item não seja utilizável.

### Compatibilidade

- **SPEC-011-28** — Em Swagger 2.0, cada item numerado é um esquema de
  `schemes` da raiz, e `--server-item` escolhe entre eles. Sem a flag, a escolha
  segue a de hoje (SPEC-007, decisão 2: `https` quando listado), mesmo que ele
  não seja o item 1. `schemes` de operação segue sem efeito (SPEC-007-10).
- **SPEC-011-26** — `--server-var` e `--server-item` são flags fixas:
  parâmetro ou campo com o mesmo nome continua acessível da forma já
  documentada para as demais (SPEC-002-24).
- **SPEC-011-27** — A documentação em inglês e em português descreve as duas
  flags, e as limitações deixam de dizer que não há como escolher item nem
  valor de variável.

## Emendas a specs existentes

A registrar nas specs citadas:

- **SPEC-001-28** — a pessoa pode escolher o item e os valores no registro.
- **SPEC-001-43 e 48** — escolha explícita por flag vence a seleção automática
  do item, sempre dentro da mesma origem numa chamada.
- **SPEC-001-47 e SPEC-007-44** — variável sem `default` é utilizável quando
  recebe valor.
- **SPEC-001-52** — `show` e a ajuda passam a listar itens e variáveis também
  quando só a raiz tem vários itens ou variáveis.
- **SPEC-001-54** — as recusas desta spec entram na mesma ordem.
- **SPEC-001, "Fora de escopo"** — sai "escolher item da lista ou valor de
  variável por flag".
- **SPEC-002-24** — duas flags fixas novas.

SPEC-004-14 não muda.

## Fora de escopo

- Entrada de variável, item ou endereço nas tools MCP.
- Flags em `gh openapi mcp` para trocar a escolha ao iniciar o servidor.
- Flags em `api refresh`: para mudar a escolha, `api add --force`.
- Valor de variável por variável de ambiente ou arquivo de configuração.
- Escolher item por `description` ou outro nome.
- Confirmar uma vez e gravar outra origem como permitida (segue fora, como na
  SPEC-001).
- Passar a recusar `default` fora do `enum` definido pela spec.
- `schemes` de operação no Swagger 2.0 (SPEC-007-10).
- Autocompletar valores no shell.

## Questões em aberto

Nenhuma. Decisões:

1. **Flag que leva a outra origem numa chamada.** Decidido pelo Ian em
   2026-12-29: recusar e pedir `--server` ou outro registro (SPEC-011-20 e 21).
   Mantém o descarte da issue #6 na SPEC-001. Descartado: enviar sem a
   credencial, com aviso.
2. **Identificação do item.** Decidido pelo Ian em 2026-12-29: posição a partir
   de 1 (SPEC-011-02). Descartada: a `description`.
3. **Valor do registro em `servers` de operação.** Decidido pelo Ian em
   2026-12-29: vale também ali (SPEC-011-18). Descartado: usar só o `default`.
4. **`api refresh` com escolha que deixou de valer.** Decidido pelo Ian em
   2026-12-29: falhar e manter o registro anterior (SPEC-011-16). Descartado:
   cair no `default` com aviso.

## Notas de estado

Implementada em 2026-12-29 (issue #93), com as quatro decisões do fim do
plano; pela decisão 4, item cujo `enum` não aceita o valor dado não é pulado:
a chamada ou o registro é recusado.

Teste automático em Go para os critérios 01 a 26 e 28:
`internal/spec/choice_test.go` (01, 02, 04, 05, 07 a 11, 28),
`internal/registry/choice_test.go` (02, 04, 05, 06, 09, 13, 14, 28),
`internal/invoke/choice_test.go` (02 a 04, 06 a 09, 18, 20, 21) e
`cmd/server_vars_test.go` (01 a 03, 05, 06, 09, 11 a 26, 28; inclusive zero
requisição nos dois servidores com login, `GH_OPENAPI_TOKEN_*`, sem
credencial, `--dry-run`, `--paginate`, upload e DELETE, e a recusa antes de
renovar o OAuth2). Os testes de `servers` e de Swagger 2.0 que já existiam
passam sem edição; em `internal/registry/registry_test.go`, duas
comparações de `Entry` com `==` viraram `reflect.DeepEqual`, porque o campo
novo `ServerVars` é um mapa.

A decisão 4 vale para valor de flag e para
o `api refresh`; valor do registro em `servers` de operação segue caindo no
`default` (SPEC-011-18). No Swagger 2.0, numa chamada, `--server-item` de
outro esquema é recusado como outra origem; só o `api add` troca de esquema.

SPEC-011-27 (documentação nos dois idiomas) é manual: os exemplos foram
conferidos à mão com `--dry-run` contra uma spec local. Não exercitado:
`make e2e` (Mealie), o CI do PR e as revisões de `revisor`, `verificador`,
`seguranca` e `especialista-openapi`.
