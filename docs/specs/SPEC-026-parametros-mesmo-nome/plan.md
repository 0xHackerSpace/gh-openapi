---
spec: SPEC-026
criado_em: 2027-01-01
atualizado_em: 2027-01-01
---

# Plano — SPEC-026

Aprovado pelo Ian em 2027-01-01, com as recomendações (A) das decisões pendentes 1 a 3 (seção "Decidido pelo Ian em 2027-01-01" no fim); implementação depois da SPEC-028.

Escrito pelo `planejador` a partir da spec aprovada em 2027-01-01
(decisões 1 a 8, issue #125) e da `main` em a4f18a1. O plano não reabre
nenhuma decisão. As decisões que ele leva ao Ian estão em "Decisões
pendentes", no fim. Nada foi executado para escrever este plano: tudo vem
da leitura do código.

**Revisão:** a mudança toca a credencial. O header da credencial com
homônimo deixa de receber o valor do query ou do path (SPEC-026-18,
SPEC-016-15, `internal/invoke/auth.go:71`). Por isso o `seguranca` entra
na revisão, além do `revisor` e do `verificador`. O `especialista-openapi`
confere a regra de unicidade por `name` + `in` e a caixa do header
(decisão 8).

## Abordagem

O defeito está num ponto só: o valor informado é guardado e lido pelo
nome (`Input.Params`, `used`, `informed`). A correção passa a guardá-lo
pelo lugar (`in` + nome). A regra que define quem é destino real, quem é
ambíguo e como se lê o `-p` qualificado fica num arquivo novo de
`internal/spec`. `catalog`, `invoke`, `cmd` e `mcpserver` usam esse
arquivo. `spec` já importa `credential` (`spec.go:24`), e `catalog` não
importa `invoke`: por isso a regra não fica em `invoke`.

### 1. Regra única: `internal/spec/homonimos.go` (novo)

```go
// Place é um parâmetro pelo par in + nome: path e query podem ter o
// mesmo nome (SPEC-026).
type Place struct{ In, Name string }

// Destinations são os destinos reais do nome na operação: parâmetros de
// path, query ou header com o nome exato, menos o header de credencial
// (creds, comparado sem caixa como em catalog.params). Cookie não conta.
// Sem repetição e em ordem fixa (path, query, header): não depende da
// ordem da declaração nem do path item (SPEC-026-20).
func Destinations(op Operation, creds []string, name string) []Place

// Qualified lê a chave de -p na forma <in>:<nome> (decisão 2). Se a chave
// inteira for o nome de um parâmetro declarado (qualquer in), não é
// qualificada. <in> só pode ser path, query ou header. Em header, o nome
// casa sem caixa com o declarado (decisão 8; devolve o nome declarado). Em
// path e query, a caixa é exata. ok falso quando a chave não é forma
// qualificada ou não aponta para um parâmetro da operação.
func Qualified(op Operation, key string) (Place, bool)
```

Um nome é ambíguo quando `len(Destinations) >= 2`. Com dois headers
declarados que só diferem na caixa (fora de escopo, #131), `Qualified`
escolhe o de caixa exata e, sem ele, o primeiro em `op.Params`. Isso é
determinístico e não tem critério.

`creds` é `credential.Headers(doc)`, a mesma lista que
`catalog.Build` usa para `Param.Credential` (SPEC-003-36). Catálogo e
envio concordam, então, sobre o que é credencial.

### 2. Envio: `internal/invoke/invoke.go`

- **`Input.ByPlace map[spec.Place][]string` (novo).** Guarda os valores de
  um lugar exato: flags do comando gerado, `-p` qualificado e propriedades
  da tool. `Input.Params` continua a guardar o `-p` sem qualificação, pelo
  nome. Trocar o tipo de `Params` quebraria 59 usos em 14 arquivos de
  teste (busca `Params:` e `.Params[` em `*_test.go`), contra SPEC-026-22.
  O tipo `place` (l. 503) passa a ser `spec.Place` (alias ou troca direta).
- **Ambiguidade, antes do laço (l. 252).** Cada chave de `in.Params`, em
  ordem alfabética, com `len(Destinations) >= 2` devolve
  `*AmbiguousError{Name string; Places []spec.Place}`, sem requisição.
  Como o `--dry-run` passa pelo `Prepare`, a recusa vale nele também
  (SPEC-026-05).
- **Laço dos parâmetros (l. 252-342).** O valor de `p` é
  `in.ByPlace[{in, nome}]`. Sem ele, vale `in.Params[nome]`, mas só quando
  `p` é dono do nome: `Destinations` tem um item só e é `p`, ou está vazio
  (caso de hoje: só cookie, ou só o header de credencial, que no `call`
  recebe o valor, SPEC-016-15). Isso tira o valor do header de credencial
  quando há query ou path de mesmo nome (decisão 6) e absorve a regra do
  cookie da SPEC-023. O `continue` de `CookieHomonym` (l. 259) pode ficar
  e `CookieHomonym` continua (o `execute` a usa).
- **`used`, `known` e `informed` passam a ser por `spec.Place`** (l. 244,
  245, 262, 286, 318, 397-416). O `-H` marca `informed` só para o header
  de mesmo nome (sem caixa), nunca para o path ou a query (SPEC-026-08). O
  conjunto dos schemas dos avisos (l. 413) usa o lugar, então o `pattern`
  do homônimo não informado não gera aviso (SPEC-026-06).
- **Parâmetro inexistente (l. 349-353).** O texto é o de hoje. Vale para a
  chave de `Params` sem parâmetro daquele nome e para a de `ByPlace` sem
  parâmetro daquele lugar (a tool e a CLI nunca a produzem; é defesa).
- **`validate` (l. 538), `route` (l. 647) e `optionalAbsent` (l. 699).**
  Leem `informed[{in, nome}]`. `optionalAbsent` mantém a guarda do cookie
  da SPEC-023, que passa a ser natural: o cookie nunca está em `informed`.
- `vfix.query`, `vfix.header`, `pathParams` e `vfix.empty` já são de um
  `in` só e não mudam.

### 3. Catálogo e flags: `internal/catalog/catalog.go`

`params(o, creds)`, em duas passadas, sem depender da ordem:

1. Os parâmetros de path, query e header, como hoje. O header de
   credencial segue com `Credential`, sem flag, e **sai da contagem** de
   `norm(nome)`. Por isso o query `x` (ou `x-key`) ganha `--x` (ou
   `--x-key`) ao lado do header de credencial `x` (ou `X-Key`)
   (decisão 4, SPEC-026-18(a, e)).
2. `Param.Homonym bool` (novo) é verdadeiro quando `Destinations` do nome
   tem 2 ou mais itens. O candidato do homônimo é `in + "-" + norm(nome)`
   (`--query-x`, `--header-x-trace-id`).
3. Os não homônimos seguem a regra de hoje (`count[f] > 1`: todos
   perdem). Só o header de credencial sai da contagem. Os homônimos
   continuam nela, então o query `X` ao lado dos homônimos `x` segue sem
   flag, como hoje. Nomes que só diferem na caixa ou na forma normal
   seguem sem flag (fora de escopo).
4. O candidato do homônimo perde a flag quando for igual a uma flag fixa, a
   `norm(nome)` de um parâmetro não homônimo (com flag ou sem) ou ao
   candidato de outro homônimo. É o desempate da SPEC-026-13: o query
   `query-x` fica com `--query-x`, e o query `x` só tem o `-p query:x`. O
   `NoFlag` diz o motivo (ex.: `flag --query-x is taken by another
   parameter`).

`fields` roda depois de `params` e compara com `norm(p.Name)`. O campo `x`
segue sem flag ao lado dos homônimos `x` (SPEC-002-25). Um campo
`query-x` ganharia `--query-x`, igual à flag do homônimo. Por isso, em
`Build`, depois de `fields`, o homônimo cuja flag repete a de um campo
perde a flag (comportamento esperado: "de campo"). Não há critério para
esse caso, mas o teste da T04 o cobre, porque o `pflag` entraria em pânico
com a flag repetida.

`Param.Key() string` (novo) devolve `in:nome` no homônimo e `nome` nos
demais. A ajuda e os rótulos o usam.

### 4. Comando gerado: `cmd/generated.go`

- **Flags (l. 276-290).** Vão a `ByPlace[{p.In, p.Name}]`, inclusive as de
  não homônimos, que passam a ter um lugar só.
- **`-p` (l. 291-307).** Para cada item:
  1. `spec.Qualified` ok: no header de credencial, recusa como hoje
     (`headerHint`, SPEC-026-18(a)). Com a flag daquele lugar informada,
     recusa com `parameter ... given by --flag and by -p`
     (SPEC-026-10). Senão, acrescenta a `ByPlace`.
  2. Não qualificado: a recusa de credencial só vale quando
     `Destinations(k)` está vazio e um header de credencial casa sem caixa
     com `k`. É a regra de hoje sem o homônimo (decisão 4). Com um destino
     só, o valor vai a `ByPlace` daquele destino, com a mesma recusa de
     conflito se a flag dele foi informada. Assim, `-p query:id=1 -p
     id=2` cai no mesmo lugar: o escalar fica com o último, e a lista
     acumula. Sem perda calada. `Params` fica só para o nome ambíguo
     (recusado pelo `Prepare`) e para o nome sem destino real (cookie, só
     credencial, inexistente), que seguem como hoje.
- **`splitLists`** divide também `ByPlace[{query, nome}]`. Com isso, o
  valor de `-p header:x=c,d` nunca é partido (SPEC-026-09).
- **Ajuda (l. 622-653).** O homônimo sem flag aparece como
  `-p query:x=VALUE`. As dicas `list: repeat -p` e `to send it empty: -p
  x=` usam `Key()`. O homônimo com flag já sai `--query-x  query x: ...`
  (SPEC-026-02). `fixedFlagsHelp` não muda (decisão pendente 2).
- **`genLabel` (l. 490-514).** O default passa a ser `-p ` + `Key()`. A
  checagem da credencial compara também o `in` (hoje `q.Name == p.Name &&
  q.Credential`). Sem isso, um erro do query `x` viraria `credential x`
  quando o header de credencial `x` vem antes no laço.

### 5. `call`: `cmd/call.go`

- **`-p` (l. 102-125).** `spec.Qualified` ok vai a `ByPlace`. Sem
  qualificação e com um destino só, também vai a `ByPlace` (mesma regra
  do gerado). Ambíguo ou sem destino, vai a `Params`, como hoje. A lista
  (`list`) passa a ser por lugar: acumula quando o parâmetro daquele lugar
  é lista ou objeto de query. Sem destino, vale a regra de hoje, por nome
  e sem cookie. Escalar repetido fica com o último.
- **Rótulo.** `callLabel` não recebe `op`. Passa a ser `callLabel(doc,
  op)` (closure): com problema de path, query ou header e nome ambíguo,
  dá `-p in:nome`; senão, `-p nome`, como hoje (SPEC-026-22).
- **`execute` (l. 208-226).** Ganha o ramo de `*invoke.AmbiguousError`.
  Para cada lugar, usa `label(Problem{In, Name})`: no gerado sai a flag ou
  `-p in:nome`; no `call`, `-p in:nome`. Junta ` or -p in:nome=VALUE`
  quando o rótulo for a flag. Texto proposto:

  ```
  -p x is ambiguous: this operation has more than one parameter named x; nothing was sent:
    - query x: --query-x or -p query:x=VALUE
    - header x: --header-x or -p header:x=VALUE
  ```

  O ramo do `-H` (l. 220) e o do cookie (l. 217) não mudam.

### 6. Tool MCP: `internal/mcpserver`

- `propNames` e `build` (`schema.go`) não mudam: o schema é o de hoje
  (SPEC-026-15).
- `arguments` (`server.go` l. 437-501) devolve `map[spec.Place][]string`
  (l. 486 e 497), e o `handler` (l. 356) o passa como `ByPlace`. A tool
  nunca usa `Params`.
- `label` (l. 622-640): a checagem da credencial compara também o `in`,
  como no `genLabel`.

### 7. Credencial (SPEC-026-18, decisão 6)

| Entrada | Vai a | Header de credencial |
|---|---|---|
| gerado `--x` / `-p x` | query `x` (`ByPlace` ou dono único) | login (`attach` não o acha preenchido) |
| gerado `-p header:x` | recusado (`headerHint`) | — |
| `call -p x` | query `x` (dono único) | login |
| `call -p header:x` | header `x` (`ByPlace`) | valor da pessoa; login não vai (SPEC-016-15); `--dry-run` mascara como `*** (-p)` (`AuthHeaders`) |
| tool `x` | query `x` (`ByPlace`) | login |

`attach` (`auth.go:59-87`) não muda. Ele continua a pular a credencial
quando o header já está preenchido. Agora o header só é preenchido pelo
`-H`, pelo `call -p header:` ou pelo `call -p x` sem outro destino.

### 8. Testes

Molde YAML 3.1 inline, gravado em `t.TempDir()`, no padrão de
`cmd/cookiehomonimo_test.go`. Registrado duas vezes: `h`, com o segundo
parâmetro chamado `x`, e `k`, o controle, com ele chamado `y`. Assim
`/pq/{x}` e o controle têm o mesmo path. Operações `GET /qh`, `/pq/{x}` e
`/ph/{x}`, `security: []`. Variantes por parâmetro do molde:

- ordem da declaração;
- um homônimo no path item e o outro na operação;
- query `integer`; header com `pattern: ^[a-z]+$` e com `^(?!z).*$`;
- `required` em cada um;
- query lista `form`/`explode: false` e query objeto.

Fixtures à parte para SPEC-026-11, 13, 18, 19 e 21 (Swagger 2.0). Nenhuma
fixture existente em `testdata/` é alterada.

"Sem requisição" é o contador do destino `httptest` (`novoDestino`).
"Igual à do controle" compara `visto` (método, URI, headers), como a
SPEC-023. Quando o resultado é erro, compara o texto com o rótulo trocado
(`--header-x` contra `--y`, `-p header:x` contra `-p y`, `header_x` contra
`y`).

Os testes de `cmd` usam `isolate(t)`, `chaveiro(t)` (`keyring.MockInit`),
`novoDestino` e, na tool, `servir`/`chamarTool`. Nada de docker, Mealie ou
e2e.

**Vermelho na base:** os testes de CLI e tool falham por assert na
a4f18a1. Flag `--query-x` inexistente dá `unknown flag`, `-p x` é enviado
em vez de recusado, a tool manda o mesmo valor aos dois lugares.
Preferi-los aos unitários, que falham por compilação (`ByPlace`,
`spec.Place`).

## Artefatos

| Arquivo | Ação | Papel |
|---|---|---|
| `internal/spec/homonimos.go` | criar | `Place`, `Destinations`, `Qualified` |
| `internal/spec/homonimos_test.go` | criar | ordem, path item, credencial (com caixa), cookie, literal `query:id`, header sem caixa, `in` inválido |
| `internal/invoke/invoke.go` | alterar | `Input.ByPlace`; `AmbiguousError`; dono do nome; `used`/`known`/`informed` por lugar; `validate`, `route`, `optionalAbsent` |
| `internal/invoke/homonimos_test.go` | criar | `Prepare`: ambiguidade, `ByPlace`, `-H` só no header, `required`, aviso de `pattern`, credencial |
| `internal/invoke/queryparam_test.go` | alterar | `TestQueryMesmoNomeQuePath` (l. 205-221) passa a `ByPlace` (decisão pendente 1) |
| `internal/catalog/catalog.go` | alterar | `Homonym`, `Key()`, flags `--<in>-<nome>`, credencial fora da contagem, colisão com campo |
| `internal/catalog/homonimos_test.go` | criar | flags dos homônimos, 13 em qualquer ordem, campo `query-x`, credencial `x`/`X-Key` |
| `cmd/generated.go` | alterar | flags e `-p` por lugar; recusa de credencial; `splitLists`; ajuda; `genLabel` |
| `cmd/call.go` | alterar | `-p` qualificado; `list` por lugar; `callLabel(doc, op)`; ramo `AmbiguousError` em `execute` |
| `internal/mcpserver/server.go` | alterar | `arguments` por lugar; `label` com `in` na credencial |
| `cmd/homonimos_test.go` | criar | caracterização (T01) e CLI, `--dry-run`, tool, credencial, cookie, ordem, Swagger 2.0, compatibilidade |
| `docs/comandos-gerados.md`, `.pt-BR.md` | alterar | flags `--<in>-<nome>` e `-p <in>:<nome>` |
| `docs/servidor-mcp.md`, `.pt-BR.md` | alterar | cada `<in>_<nome>` informa só o seu parâmetro; frase do cookie (l. 127-128) |
| `docs/limitacoes.md`, `.pt-BR.md` | alterar | l. 32-34: com dois ou mais destinos, `-p` sem qualificação é recusado |
| `docs/login-token.md`, `.pt-BR.md` | alterar | l. 129-133: query ou path de mesmo nome tem flag e `-p`; `call -p header:x` |
| `docs/referencia.md`, `.pt-BR.md` | alterar | l. 29 e 67: `-p [in:]name=value` |
| `docs/specs/SPEC-002-comandos-gerados/spec.md` | alterar | emenda do parágrafo "Flags" |
| `docs/specs/SPEC-003-login-chaveiro/spec.md` | alterar | emenda da SPEC-003-36 |
| `docs/specs/SPEC-023-cookie-mesmo-nome/spec.md` | alterar | emenda da decisão 1 |
| `docs/specs/SPEC-016-seguranca-and/spec.md` | alterar | só se a decisão pendente 3 for (A) |
| `docs/specs/SPEC-026-parametros-mesmo-nome/spec.md` | alterar | `status`, `verificacao`, `implementado_por`, notas (com o resultado da T01) |
| `docs/specs/README.md` | alterar | linha da SPEC-026 no índice |

`cmd/cmd.go` (ajuda geral, l. 102) e `fixedFlagsHelp` não mudam (decisão
pendente 2). `CHANGELOG.md` fica para o release. `go.mod` e `go.sum` não
mudam.

### Docs e guias (inglês, com par `.pt-BR.md` de mesmo sentido)

- `comandos-gerados`, depois do parágrafo das flags (l. 71-84): "Two
  parameters with the same name in different places (e.g. query `x` and
  header `x`) each get `--<in>-<name>` (`--query-x`, `--header-x`); if
  that flag is taken, the parameter goes by `-p <in>:<name>=value`.
  `-p <in>:<name>=value` (`path`, `query`, `header`) works in any
  operation and in `call`; a header name matches without case. `-p
  name=value` with such a name is refused, pointing to both forms."
- `servidor-mcp` (l. 100-102): "each `<in>_<name>` property sets only its
  own parameter". Frase do cookie (l. 127-128): o `-p name=value` vai ao
  parâmetro de mesmo nome quando ele é um só.
- `limitacoes` (l. 32-34): "If exactly one path, query or header parameter
  has the same name, ...; with two or more, use `-p <in>:<name>`."
- `login-token` (l. 129-133): o parâmetro de query ou path com o mesmo
  nome do header de credencial tem flag e `-p` próprios, e o valor nunca
  vai ao header. No `call`, `-p header:<name>` troca a credencial pelo
  valor.
- `referencia` (l. 29, 67): `-p, --param [in:]name=value`.

### Emendas (aplicadas na implementação)

No formato `_Emenda (issue #125, 2027-01-01): ... (Autorizado pelo Ian em
2027-01-01, issue #125.)_`, logo depois do trecho emendado:

- **SPEC-002, "Flags"** (`spec.md:103-115`): homônimos (mesmo nome, `in`
  diferente) ganham `--<in>-<nome>`; `-p <in>:<nome>=valor` em qualquer
  operação e no `call` (SPEC-026, questões 2 e 3).
- **SPEC-003-36** (`spec.md:369`) e o parágrafo "Flags de credencial"
  (l. 147-151): o header de credencial segue sem flag e sem `-p`, mas não
  tira a flag nem o `-p` de um query ou path de mesmo nome (também só com
  caixa diferente). Esse `-p` vai ao outro parâmetro. No `call`, `-p
  header:x=v` segue a SPEC-016-15 (decisão 6).
- **SPEC-023, decisão 1**: segue valendo para o cookie com um destino real
  só. Com dois ou mais, vale a SPEC-026-05.
- **SPEC-016-15**: só se a decisão pendente 3 for (A).

## Cobertura dos critérios

**V** = vermelho na a4f18a1, verde depois. **C** = caracterização, verde
antes e depois. Cada critério das três operações roda em `/qh`, `/pq/{x}`
e `/ph/{x}`, contra o controle `k`.

| Critério | Como é satisfeito | Como é verificado |
|---|---|---|
| SPEC-026-01 | nada muda; T01 grava a base | **C** na a4f18a1 (T01): (a) `call -p x=v` em `/qh` envia `x=v` e `X: v`; (b) tool `{"query_x":"a","header_x":"b"}` envia o mesmo valor nos dois; (c) `--help` sem flag para os homônimos e `--x` = `unknown flag`. Grava o `InputSchema` das três tools. Se algo contradisser, para e registra nas notas da spec antes da T03 |
| SPEC-026-02 | `catalog.params` (candidato `--<in>-<nome>`) e ajuda | **V**. `--help` de `h qh get`, `h pq get`, `h ph get` com as linhas `--query-x  query x:`, `--header-x  header x:`, `--path-x  path x:` |
| SPEC-026-03 | flags a `ByPlace`; dono do nome no `Prepare` | **V**. `--query-x a --header-x b`, só um deles, `--path-x p` com o outro, só `--path-x`; só `--query-x`/`--header-x` em `/pq`/`/ph` recusado com `--path-x: required and missing` e zero requisições; cada um igual ao controle (`--x`, `--y`) |
| SPEC-026-04 | `spec.Qualified` no gerado e no `call` | **V**. os casos de 03 com `-p query:x=`, `-p header:x=`, `-p path:x=`, gerado e `call`: mesma requisição de 03 |
| SPEC-026-05 | `AmbiguousError` no `Prepare`; texto em `execute` | **V**. `-p x=v` nas três, gerado, `call` e `--dry-run`: erro; zero requisições; gerado cita `--query-x` e `-p query:x=VALUE` de cada; `call` só o `-p` |
| SPEC-026-06 | cada valor validado pelo próprio schema; `informed` e avisos por lugar | **V**. query `integer`, header `pattern: ^[a-z]+$`: `--header-x abc` e `--query-x 12` enviados; `--query-x abc` recusado com `--query-x` (`call`: `-p query:x`), texto sem `header`; header `^(?!z).*$` com só `--query-x 12`: stderr sem `pattern` |
| SPEC-026-07 | `required` conferido por lugar (`informed`, `route`) | **V**. header `x` `required` e só `--query-x a`: erro igual ao do controle (header `y` `required`, `--y`) salvo o rótulo `--header-x` (`call`: `-p header:x`); o mesmo com query `required`, e com `/pq` e só `--query-x` |
| SPEC-026-08 | `-H` marca só `informed[{header, x}]` | **C** (query `string` `required`, só `-H "x: b"`: recusado, zero requisições) e **V** (o mesmo com query lista e objeto). `-H "x: b"` com `--header-x c`: `X: b` |
| SPEC-026-09 | `ByPlace` por lugar; `splitLists` só na query | **V**. `-p query:x=a -p query:x=b -p header:x=c,d` e `--query-x a --query-x b --header-x c,d`: URI `/qh?x=a,b`, `X: c,d` |
| SPEC-026-10 | conflito por lugar no gerado | **V** (a segunda parte). `--query-x a -p query:x=b` recusado com `given by --query-x and by -p`; `--query-x a -p header:x=b` envia os dois. **C**: `--x a -p x=b` no controle segue recusado |
| SPEC-026-11 | `Qualified`: literal primeiro; não ambíguo = dono único | **V**. query `id`: `-p query:id=1` igual a `-p id=1` (gerado e `call`); query literal `query:id`: `-p query:id=1` vai a ele |
| SPEC-026-12 | `Qualified` só aceita path/query/header; header sem caixa | **V**. `-p cookie:x=v`, `-p body:x=v`, `-p query:z=v`: `parameter ... does not exist`, zero requisições; `-p header:X=b` igual a `-p header:x=b`; `-p query:X=a` recusado como inexistente |
| SPEC-026-13 | desempate da passada 4 do catálogo | **V**. query `x`, header `x`, query `query-x`, nas 6 ordens: `--query-x` é do `query-x`; ajuda com `-p query:x=VALUE` para o query `x`; `--header-x` presente. Unitário no catálogo |
| SPEC-026-14 | `--dry-run` passa pelo mesmo `Prepare` | **V**. casos de 03, 04 e 09 com `--dry-run`: linha `GET <base><URI>` e headers iguais ao que o destino recebeu sem `--dry-run`; zero requisições |
| SPEC-026-15 | `schema.go` intocado | **C**. `InputSchema` das três tools igual ao gravado em T01 |
| SPEC-026-16 | `arguments` a `ByPlace` | **V**. `{"query_x":"a","header_x":"b"}`, só `query_x`, só `header_x`; `/pq` e `/ph` com `path_x`; sem `path_x`: erro com `path_x: required and missing`; cada um igual à tool do controle |
| SPEC-026-17 | mesmo `Prepare`; `label` da tool | **V**. 06, 07 e 09 pela tool: erro com `query_x`/`header_x`/`path_x`, sem citar o outro; sem aviso de `pattern` |
| SPEC-026-18 | credencial fora de `Destinations` e da contagem; recusa do gerado só sem outro destino; `call -p header:` por `ByPlace` | **V**. apiKey no header `x` declarado + query `x`, login no chaveiro mock: (a) ajuda com `--x`; `--x v` e `-p x=v` dão `?x=v` e `X: <login>`; `-p header:x=v` recusado com `headerHint`; (b) `call -p x=v`: `?x=v` e `X: <login>`; `call -p header:x=v`: `X: v`, login ausente da requisição inteira; `--dry-run` com `X: *** (-p)`; (c) tool `{"x":"v"}`: `?x=v`, `X: <login>`, schema sem propriedade do header; (d) nenhum caso leva `v` ao header; (e) tudo de novo com `X-Key`/`x-key`, `--x-key`, `call -p header:x-key=v` ao `X-Key` |
| SPEC-026-19 | cookie fora de `Destinations`; `continue` da SPEC-023 | **V**. cookie `x`, query `x`, header `x`: 03 a 05 e 16, sem header `Cookie`. **C**: `cmd/cookiehomonimo_test.go` e `internal/invoke/cookiehomonimo_test.go` sem mudança |
| SPEC-026-20 | `Destinations` e o catálogo percorrem a operação inteira | **V**. 03, 04, 05, 13 e 16 em laço: ordem invertida; um homônimo no path item e o outro na operação, e o inverso |
| SPEC-026-21 | a conversão 2.0 já guarda query e header separados: `fix2` marca o `collectionFormat` por `GetByInAndName` (`swagger2.go:453, 465`), e `spec.Collection` lê o próprio parâmetro; `swagger2.go` não muda | **V**. Swagger 2.0 inline com query `x` e header `x`: 03, 05 e 16 |
| SPEC-026-22 | só nomes ambíguos mudam de flag; `Params` mantido | **C**. T01 grava o sha256 da ajuda de todos os comandos e do JSON das tools de `e2e/testdata/mealie-min.yaml`, `testdata/paginacao-30.yaml` e `testdata/upload-30.yaml`, registrados com `--server` fixo (a ajuda imprime o servidor; a porta do `httptest` mudaria o hash); a última tarefa compara igual. `make vet test build`; `git diff main -- go.mod go.sum` vazio; `git diff main --stat -- '*_test.go'` só com os arquivos da tabela |

## Conformidade com o briefing

- Uma regra (`spec/homonimos.go`) para CLI e MCP. Nomes, validação e envio
  saem do mesmo `Prepare`.
- A tool mantém os nomes `<in>_<nome>` (D1 da SPEC-004, decisão 5).
- O token só vai para o host do `servers`. A tool nunca tem entrada para
  o header de credencial. O valor da pessoa nunca ocupa esse header pela
  tool nem pelo gerado. `attach` não muda.
- Parâmetros seguem validados antes do envio, cada um contra o próprio
  schema.
- Apagar: nada muda (`--yes`, anotação).
- Sem dependência nova (`go.mod` e `go.sum` sem diff). A `kin-openapi` do
  `go.mod` é a v0.154.0 (o `CLAUDE.md` diz v0.153.0). A divergência só é
  apontada, nada muda.
- Docs com par `.pt-BR.md`; plano, emendas e tarefas em português.

## O que roda no CI e o que fica sem verificação

- **CI**: `go vet ./...` e `go test ./...` cobrem os testes deste plano;
  `-race` em `./cmd`. O e2e (Mealie 3.1, Gitea 2.0) roda, mas nenhum caso
  dele tem homônimo.
- **Sem verificação**: nenhuma API real conhecida tem homônimos (Mealie e
  NetBox não foram conferidos por inteiro); só fixtures. Cliente MCP real
  não é exercitado, só o do go-sdk. O comportamento de hoje (SPEC-026-01
  (a) a (c), a tool mandando o valor de `query_x` aos dois, o `call -p x`
  levando o valor ao header de credencial) vem só da leitura até a T01.

## Conflitos prováveis

- **SPEC-027 (#126, outro branch)**: altera só `internal/spec/swagger2.go`,
  fixtures e testes próprios, `docs/swagger2*.md`, emendas da SPEC-007/024
  e o índice (lido em
  `docs/specs/SPEC-027-swagger2-produces-responses/plan.md`). Este plano não toca
  `swagger2.go` (SPEC-026-21 usa a conversão como está). O único conflito
  de texto é a linha do índice em `docs/specs/README.md`.
- **SPEC-028 (#129, sem plano; inferido das notas da spec)**: mexe no
  `Prepare` (o `-H` em `extra`, l. 354-356 e 388-390, e o
  `Content-Type`), em `validate` e talvez em `cmd/call.go` e
  `cmd/generated.go` (`--input`, `-f`). Este plano muda o `Prepare` nas
  l. 244-262, 349-356 e 397-416, e `validate` na l. 538. Por isso, conflito
  de texto é provável no trecho 349-416 e no `validate`; em
  `cmd/*.go` é possível, em funções vizinhas (`runEntry`, `call`). A
  lógica não se cruza: um trata o corpo, o outro os parâmetros. Também
  disputa o índice.
- **Ordem sugerida**: juntar a 027 e a 028, que são menores, e esta depois,
  rebaseada. Quem junta por último refaz em cima da `main` e roda a suíte
  inteira.

## Alternativas descartadas

- **Trocar `Input.Params` por `map[Place][]string`**: quebra 59 usos em 14
  arquivos de teste (SPEC-026-22) e o `-p` sem qualificação ainda precisa
  do nome.
- **Codificar o lugar na chave de `Params` (`"query:x"`)**: colide com o
  parâmetro literal `query:x` (SPEC-026-11) e põe parsing de texto no
  envio.
- **Regra de ambiguidade em `invoke`**: `catalog` passaria a importar
  `invoke` (rede, arquivos); `spec` já tem `credential`.
- **Resolver a ambiguidade só na CLI, antes do `Prepare`**: duplicaria a
  regra no gerado e no `call`, e o `--dry-run` dependeria de cada entrada
  lembrar da checagem.
- **Homônimo vence o parâmetro `query-x` na colisão**: mudaria a flag de
  uma operação sem homônimo declarado para aquele nome, contra SPEC-026-13.

## Riscos

- **Teste existente que envia a homônimos pelo nome.**
  `TestQueryMesmoNomeQuePath` (`internal/invoke/queryparam_test.go:205`)
  passa `id` por nome ao path e à query, e espera os dois. Passa a ser
  ambíguo e quebra (decisão pendente 1). Nenhum critério da SPEC-018
  trata desse caso (busca por "mesmo nome" na spec dela: só propriedades
  de objeto). A origem do teste (SPEC-012 ou 018) não foi procurada além
  disso. Só os comentários com "mesmo nome" nos testes foram buscados.
  Sinal: outro teste quebrando na T03.
- **Suíte vermelha no meio.** A recusa da ambiguidade (T03) e as flags
  novas (T04) invertem asserts da T01. Cada tarefa inverte os seus no
  mesmo passo, e a T03 leva junto a troca de `arguments` para `ByPlace`,
  para a tool não cair na recusa entre a T03 e a T10.
- **Credencial.** Se `Destinations` e `catalog` discordarem sobre o que é
  credencial (caixa, esquemas não enviáveis), um valor pode ir ao header
  ou o gerado recusar sem motivo. Os dois usam `credential.Headers(doc)` e
  `HasFold`. Sinal: SPEC-026-18(e).
- **`call -p x=v` com header de credencial declarado muda de destino**
  (passa a ir só à query). Quem usava isso para trocar a credencial perde
  o efeito em silêncio: a chamada sai com o login. Está na
  "Compatibilidade" da spec, e o guia `login-token` passa a dizê-lo.
- **`pflag` com flag repetida entra em pânico.** A flag do homônimo igual
  à de um campo ou à de paginação exige a passada pós-`fields` e
  `freeFlag` com as flags novas (`freeFlag` lê `p.Flag`, então já as
  considera). Sinal: T04 (campo `query-x`).
- **Ordem do erro.** Chamada com `-p x` ambíguo e outro problema (corpo
  inválido, credencial incompleta) dá a recusa da ambiguidade primeiro,
  porque ela vem antes de `attach` e `validate`. É aceitável: nada é
  enviado.
- **Conflito de merge** com a SPEC-028 no `Prepare`.

## Decisões pendentes

Para o Ian, junto da aprovação do plano:

1. **`TestQueryMesmoNomeQuePath` quebra.** A SPEC-026-22 só deixa ajustar
   testes de falta de flag dos homônimos. Esse teste passa `-p id` ao path
   e à query pelo nome, que passa a ser recusado (SPEC-026-05).
   (A) Ajustá-lo para `ByPlace` (`path:id` e `query:id`), com a mesma URL
   esperada. O propósito dele (cada um validado pelo próprio schema)
   continua.
   (B) Mantê-lo e tratar o `Params` sem qualificação de modo diferente no
   `invoke` (sem recusa fora da CLI). Isso contraria a regra única e
   SPEC-026-05.
   **Recomendação: (A).** O teste fixa o defeito que a spec corrige. O
   ajuste é de uma linha e entra na emenda da SPEC-026-22 nas notas da
   spec.
2. **Forma qualificada na ajuda fixa.** `fixedFlagsHelp` (`-p, --param
   name=value`) e a ajuda geral (`cmd/cmd.go:102`) aparecem em toda
   operação. Mudar o texto muda a ajuda de todas, contra SPEC-026-22.
   (A) Não mudar. A forma qualificada aparece nas linhas dos homônimos, na
   mensagem de 05 e nos guias.
   (B) Acrescentar `[in:]` e ajustar SPEC-026-22 por emenda.
   **Recomendação: (A).** Cumpre a 22 como está, e quem precisa da forma a
   vê na ajuda da operação em que ela existe.
3. **Emenda da SPEC-016-15.** Ela diz que "`-p` no header de um esquema"
   conta o esquema como atendido. Pela decisão 6, `call -p x=v` com query
   `x` deixa de ser "`-p` no header". A spec não lista a SPEC-016 nas
   emendas.
   (A) Emendar a SPEC-016-15: com query ou path de mesmo nome, só `-p
   header:<nome>` (ou `-H`) conta; `-p <nome>` vai ao outro parâmetro.
   (B) Não emendar: a SPEC-026-18 já registra o caso.
   **Recomendação: (A).** Quem ler a SPEC-016 sozinha concluiria o
   comportamento antigo, e é regra de credencial.

## Decidido pelo Ian em 2027-01-01

1. (A): a entrada do `TestQueryMesmoNomeQuePath` passa à forma por lugar, mantendo o que ele confere.
2. (A): a ajuda fixa e a ajuda geral não mudam; a forma `-p <in>:<nome>` fica nas linhas dos homônimos e nos guias.
3. (A): a SPEC-016-15 é emendada.
4. Demanda 21: o ajuste de `TestInputSemPular` (`internal/invoke/invoke_test.go`), que passa a listar o campo `ByPlace` de `Input`, fica como está; o campo não pula a validação.
5. Demanda 23: defesa em profundidade no Prepare só com NoSecrets (opção A, demanda 23). Com `NoSecrets`, valor de `ByPlace` no header da credencial (sem caixa) é recusado, sem ecoar o valor; sem ele, nada muda (decisão 6 da spec). Teste: `TestHomonimoCredencialNoSecrets`.
