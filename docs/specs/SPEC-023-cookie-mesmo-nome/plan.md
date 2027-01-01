---
spec: SPEC-023
criado_em: 2026-12-31
atualizado_em: 2026-12-31
---

# Plano — SPEC-023

Aprovado pelo Ian em 2026-12-31, com as recomendações (seção "Decidido pelo Ian em 2026-12-31" no fim).

Escrito pelo `planejador` a partir da spec aprovada (issue #119) e da `main`
em 345ba73. A decisão pendente ("Decisão pendente", no fim) foi tomada
pelo Ian em 2026-12-31 (seção "Decidido pelo Ian em 2026-12-31").

## Abordagem

A regra "cookie com homônimo" fica num só lugar, `internal/invoke`, e é
usada pelo `Prepare` (envio, validação, avisos) e pelo rótulo da CLI. O
catálogo, o schema da tool e as flags não mudam (SPEC-023-11): o defeito
está só na leitura do valor por nome.

### `invoke.CookieHomonym` (novo, `internal/invoke/invoke.go`)

```go
// CookieHomonym diz se a operação tem, além do cookie name, um parâmetro de
// path, query ou header com o mesmo nome (SPEC-023). O valor informado por
// esse nome é do outro parâmetro; o cookie conta como não informado.
func CookieHomonym(op spec.Operation, name string) bool
```

Percorre `op.Params` inteiro (não só os anteriores no laço), então o
resultado não depende da ordem nem de o parâmetro vir do path item ou da
operação (SPEC-023-12; `spec.Operation.Params` já junta os dois e guarda os
dois quando o `in` difere, `internal/spec/spec.go:617-622`). Verdadeiro só
quando existe um parâmetro `in: cookie` com `name` **e** outro com `in`
`path`, `query` ou `header` com o mesmo `name` (comparação exata, como
`in.Params`).

### `Prepare` (`internal/invoke/invoke.go`)

1. **Laço dos parâmetros (l. 233-320).** Logo depois de `known[name] = ...`
   e do `if !ok || len(vs) == 0`, antes de `used[name] = true`:
   `if where == "cookie" && CookieHomonym(op, name) { continue }`. Tem de vir
   antes de `used[name] = true`: com o cookie depois de um objeto de query
   vazio, ele recolocaria `used` que o query tirou (SPEC-018-23). O cookie
   sem homônimo segue em `case "cookie"` e dá `CookieError` como hoje
   (SPEC-023-07, 10). O valor vai só ao parâmetro de path, query ou header,
   que já é montado pelo `case` dele (SPEC-023-01, 02, 08).
2. **Schemas dos avisos (l. 379-394, decisão 3).** O laço que junta
   `schemas` pula `p.Value.In == "cookie"`. Sem homônimo o cookie nunca está
   em `informed` quando se chega ali (a recusa vem antes), então nada muda
   para ele; com homônimo, o `pattern` do cookie deixa de gerar aviso.
3. **`optionalAbsent` (l. 676-686, decisão 4).** Guarda mínima:
   `informed[p.Name] && p.In != "cookie"` no lugar de `informed[p.Name]`.
   Problema de cookie (que só existe quando `-H "Cookie: ..."` o traz ou
   quando ele é `required` e falta) é tratado como de parâmetro não
   informado: opcional é filtrado, `required` segue bloqueando, igual à
   operação sem homônimo. Não troco a chave de `informed` por `place`: os
   outros usos (`validate` l. 516, `route` l. 625) já são só de query e
   homônimos sem cookie são da issue #125.

`validate`, `route` e `problems` não mudam: o `openapi3filter` já lê o
cookie do header `Cookie` da requisição, nunca do valor do homônimo.

### Rótulo do cookie com homônimo na CLI (`cmd/call.go`, decisão 5)

Em `execute` (l. 214-219), que recebe `op` e serve ao comando gerado e ao
`call`, antes do caso do `-H` de header:

```go
if p.In == "cookie" && invoke.CookieHomonym(op, p.Name) {
	name = `-H "Cookie: ` + p.Name + `=..."`
}
```

Texto final da linha: `  - -H "Cookie: sess=...": required and missing`
(ou o motivo de validação do cookie vindo do `-H`, quando `required`). Um
lugar só, sem mudar `callLabel` nem `genLabel`. Sem homônimo o rótulo segue
`-p sess` (o que `callLabel` e `genLabel` dão hoje).

### `-p` repetido em `call` (`cmd/call.go`, l. 108-113)

O mapa `list` é por nome e inclui o cookie: com cookie `array` e query
`string` de mesmo nome, dois `-p sess=` se acumulariam numa lista para um
query escalar, diferente da operação de controle (último vence). O laço
passa a pular `p.Value.In == "cookie"`. Sem homônimo o cookie é recusado de
todo jeito, então nada muda para ele (SPEC-023-05, "outro tipo"; SPEC-023-02).
O comando gerado não precisa: a flag é do parâmetro de query, e `-p` nele
sempre acumula.

### Tool MCP (`internal/mcpserver/server.go`)

Nada muda no código. O ramo `errors.As(err, &ce)` do `handler` (l. 381-382)
**fica**: sem ele um `CookieError` cairia no ramo genérico com o texto da
CLI, que sugere `-H` (contra SPEC-020-09). Pela spec ("Compatibilidade") ele
fica sem caminho pelas entradas de hoje. `label` (l. 622-640) segue dando o
nome do parâmetro para o cookie (`sess`), sem `-H` nem `Cookie:`; ver
"Decisão pendente".

### Testes

Fixture: um molde YAML 3.1 inline com o nome do cookie como parâmetro
(`sess` na operação em teste, `outro` na de controle), gravado em
`t.TempDir()` e registrado como duas APIs (ex.: `h` e `k`), para que a
requisição de controle saia com o mesmo path e query. Operações `/cq`,
`/cp/{sess}`, `/ch`, sem segurança; variantes por parâmetro do molde:
cookie antes e depois, cookie no path item e o outro na operação (e o
inverso), cookie `required`, cookie `integer` e query `string`, cookie com
`pattern: '^[0-9]+$'`, cookie com `pattern` que o Go não compila
(`'^(?=x).*$'`, gera o aviso de `patternWarnings`) e cookie `array`.
`testdata/mcp-credencial.yaml` **não** ganha operação: `toolDe` acha por
prefixo num mapa, e outra `cq_*` deixaria o teste instável.

Os testes de `cmd` usam `isolate(t)` (GH_CONFIG_DIR temporário), o
`keyring.MockInit` de `cmd/cmd_test.go` (`chaveiro(t)`), `novoGravado` ou
`novoDestino` (`httptest`) e, na tool, `servir`/`chamarTool`. Nenhum docker,
Mealie ou e2e.

## Artefatos

| Arquivo | Ação | Papel |
|---|---|---|
| `internal/invoke/invoke.go` | alterar | `CookieHomonym`; `continue` no laço; `schemas` sem cookie; `optionalAbsent` |
| `internal/invoke/cookiehomonimo_test.go` | criar | `CookieHomonym` (ordem, path item); `Prepare`: envio, validação, aviso, `-H Cookie`, `required` |
| `cmd/call.go` | alterar | rótulo do cookie com homônimo em `execute`; `list` sem cookie |
| `cmd/cookiehomonimo_test.go` | criar | CLI (gerado, `call`, `--dry-run`) e tool contra a operação de controle |
| `cmd/mcpcredencial_test.go` | alterar | `TestCredCaracterizacaoCLI` (l. 118-127) e `TestCredToolCookie` (l. 265-275): o homônimo passa a enviar |
| `docs/servidor-mcp.md`, `docs/servidor-mcp.pt-BR.md` | alterar | frase da recusa de cookie na tool (l. 117 / 116) |
| `docs/specs/SPEC-020-mcp-mensagem-credencial/spec.md` | alterar | emendas de 12, 14, "Outras mensagens" e "Fora de escopo" |
| `docs/specs/SPEC-023-cookie-mesmo-nome/spec.md` | alterar | `status`, `verificacao`, `implementado_por`, notas |
| `docs/specs/README.md` | alterar | linha da SPEC-023 (já existe como `aprovada`) |

`docs/limitacoes*.md` não muda (spec, "Compatibilidade"). `CHANGELOG.md`
fica para o release. Nenhum outro guia cita a recusa do homônimo (procurado
`cookie` em `docs/*.md` e `README*.md`: o `README` não cita cookie).

### Docs e guias

Em inglês, com par `.pt-BR.md`, no mesmo parágrafo de hoje
(`servidor-mcp`, "A cookie parameter is refused without suggesting a
header."): trocar por uma frase que diga que o parâmetro de cookie não é
entrada de tool e, se a operação tiver um parâmetro de path, query ou header
com o mesmo nome, a propriedade é desse parâmetro e o cookie não vai.
Ex.: "A cookie parameter is not a tool input; a path, query or header
parameter with the same name keeps its property, and the cookie is not
sent." O `.pt-BR.md` com o mesmo sentido.

### Emendas (aplicadas na implementação)

Em `docs/specs/SPEC-020-mcp-mensagem-credencial/spec.md`, no formato
`_Emenda (issue #119, 2026-12-31): ... (Autorizado pelo Ian em 2026-12-31,
issue #119.)_`, logo depois do trecho emendado:

- **SPEC-020-14**: a chamada da tool que informa o parâmetro de query, path
  ou header de mesmo nome do cookie deixa de ser recusada; o valor vai a
  esse parâmetro (SPEC-023-08).
- **SPEC-020-12**, segunda metade ("e o comando gerado com o nome repetido
  de SPEC-020-14"): deixa de valer (SPEC-023-01, 02); a primeira metade
  (cookie sem homônimo) segue (SPEC-023-07).
- **"Comportamento esperado", "Outras mensagens de credencial na tool"**: a
  recusa de cookie não chega mais à tool pelo nome repetido (SPEC-023).
- **"Fora de escopo"**, item do valor lido como o do cookie: resolvido pela
  SPEC-023.

## Cobertura dos critérios

"Sem requisição" é o contador do `httptest`. "Igual à de controle" compara
método, path, query e headers da requisição recebida (menos os que o Go põe
sozinho), com o nome do cookie trocado de `sess` para `outro` só no YAML.
Cada critério das três operações roda em `/cq`, `/cp/{sess}` e `/ch`.

| Critério | Como é satisfeito | Como é verificado |
|---|---|---|
| SPEC-023-01 | `continue` do cookie com homônimo no laço de `Prepare` | comando gerado `--sess v` nas três: requisição com `v` no lugar, sem `Cookie`, igual à de controle |
| SPEC-023-02 | o mesmo; `-p` só enche `in.Params` por nome | `call -p sess=v` e `-p sess=v` no comando gerado: mesma requisição de 01 |
| SPEC-023-03 | `--dry-run` passa pelo mesmo `Prepare` | saída de `--dry-run` de 01 e 02: `v` na linha do método (`/cq`, `/cp/{sess}`) ou na linha do header `Sess` (`/ch`), sem `Cookie`, sem erro; zero requisições |
| SPEC-023-04 | `-H` segue em `extra`; `optionalAbsent` não vê o cookie como informado (decisão 4) | `/cq` com `-H "Cookie: sess=c"` e `--sess v`: header `Cookie: sess=c` e query `sess=v`; com cookie `integer` e `-H "Cookie: sess=c"`: enviado, como no controle |
| SPEC-023-05 | cookie não informado não é validado; `schemas` sem cookie (decisão 3) | cookie `integer`/query `string`: `--sess v` enviado; query `integer` com `v`: erro com `--sess`, sem `cookie`; cookie `pattern: '^[0-9]+$'`: enviado; cookie com `pattern` não compilável: sem aviso de `pattern` (stderr), e controle positivo com o mesmo `pattern` no query dando o aviso |
| SPEC-023-06 | cookie `required` ausente segue bloqueando pelo `openapi3filter`; rótulo da decisão 5 em `execute` | 01 e 02 com cookie `required`: erro igual ao do controle, trocando só o rótulo (`-p outro` no controle, `-H "Cookie: sess=..."` no homônimo); sem homônimo (operação só com cookie `required`, sem `-p`) o rótulo segue `-p sess` |
| SPEC-023-07 | `case "cookie"` e `CookieError` sem mudança | operação só com cookie: `call -p sess=v` e `-p sess=v` no gerado recusados com o texto de `cliCookie` (`cmd/mcpcredencial_test.go:93`, da `main` em 345ba73), zero requisições |
| SPEC-023-08 | o mesmo de 01 pela tool | tool das três com `{"sess":"v"}`: requisição com `v`, sem `Cookie`; resultado igual ao da tool de controle |
| SPEC-023-09 | 05 e 06 pelo mesmo `Prepare` | tool com os casos de 05 (envio, erro nomeando `sess` sem citar cookie, sem aviso de `pattern`) e de 06 (mesmo resultado da tool de controle, trocando só o nome) |
| SPEC-023-10 | sem mudança; ramo `CookieError` do `handler` fica | tool da operação só com cookie: schema sem `sess`; `{"sess":"v"}` recusado, sem `-H` nem `Cookie:`, zero requisições (o trecho de `TestCredToolCookie` que já faz isso segue) |
| SPEC-023-11 | catálogo e `schema.go` intocados | JSON do `InputSchema` das três tools gravado na caracterização (T01) e comparado igual depois |
| SPEC-023-12 | `CookieHomonym` olha `op.Params` inteiro | 01, 02 e 08 em laço: cookie antes e depois; cookie no path item e o outro na operação, e o inverso; unitário de `CookieHomonym` |
| SPEC-023-13 | só os dois trechos de `mcpcredencial_test.go` mudam | `make vet test build`; `git diff main -- go.mod go.sum` vazio; `git diff main --stat -- '*_test.go'` só com os arquivos da tabela |

## Conformidade com o briefing

- Mesma regra para CLI e MCP: o `Prepare` decide; o catálogo e os nomes
  não mudam.
- Cookie segue sem envio por parâmetro; o token e as credenciais não são
  tocados (não é caso do `seguranca`: nada de credencial nem rede nova).
- Parâmetros seguem validados antes do envio, cada um contra o próprio
  schema.
- Sem dependência nova (`go.mod` e `go.sum` sem diff).
- Docs com par `.pt-BR.md`; plano em português.

## O que roda no CI e o que fica sem verificação

- **CI**: `go vet ./...` e `go test ./...` cobrem todos os testes deste
  plano; `-race` do CI roda em `./cmd`. Nenhum e2e toca esta spec.
- **Sem verificação**: nenhuma API real tem cookie com homônimo (nem Mealie
  nem NetBox); só fixtures. Cliente MCP real não é exercitado, só o do
  go-sdk. Que o `openapi3filter` lê o cookie do header `Cookie` e dá
  `ErrInvalidRequired` com `In: "cookie"` para o `required` ausente foi
  lido no código, não executado; a caracterização (T01) confere antes da
  mudança.

## Conflitos prováveis com o lote (SPEC-024 e SPEC-025)

- **SPEC-025** (senha em `allOf` na tool): pode tocar `internal/invoke`
  (`form.go`, `sanitize`) e `docs/servidor-mcp*`; conflito de texto só se
  mexer no mesmo parágrafo do guia.
- **SPEC-024** (Swagger 2.0, listas vazias): `internal/spec`; sem arquivo
  em comum com este plano, salvo o índice.
- **As três**: `docs/specs/README.md` (índice). Quem entra depois rebaseia;
  nenhum desenho depende do outro.
- Escrito só pelos títulos das SPEC-024 e 025 no índice; as duas specs não
  foram lidas.

## Alternativas descartadas

- **Trocar `in.Params` e `informed` por chave `place` (in + nome)**: muda as
  quatro entradas e a tool, e é a correção dos homônimos sem cookie (issue
  #125), fora desta spec.
- **Tirar o cookie de `op.Params` numa cópia antes do laço**: o
  `openapi3filter` usa a rota, não `op.Params`, e o cookie `required`
  deixaria de ser conferido (contra SPEC-023-06).
- **Rótulo em `callLabel` e `genLabel`**: dois lugares e `callLabel` teria
  de virar closure; `execute` já tem `op` e serve aos dois.
- **Apagar o ramo `CookieError` do `handler`**: um erro que escapasse iria
  com o `-H` da CLI à tool.

## Riscos

- **`openapi3filter` e o cookie `required`.** Se a caracterização mostrar
  que o controle com `outro` `required` e sem `-H` **não** dá erro (o filtro
  não confere cookie ausente), SPEC-023-06 continua valendo (mesmo
  resultado do controle), mas a decisão 5 fica sem caso prático e o teste
  muda de forma. Sinal: T01. Não adivinhar: voltar à sessão principal.
- **`-H "Cookie: ..."` junto do parâmetro** (não verificado na spec). Se o
  Go ou o filtro não levarem os dois, SPEC-023-04 falha. Sinal: T01.
- **`optionalAbsent` com `In: "cookie"`**: o problema do cookie poderia
  chegar com outro `In` (ex.: vazio) e escapar da guarda. Sinal: teste de
  04 com cookie `integer`.
- **Testes existentes com cookie.** Lidos: `testdata/deprecated.yaml`
  (cookie `sess` sem homônimo), `testdata/query-allow.yaml` (cookie `c` sem
  homônimo; `queryallow_test.go:243` segue esperando a recusa),
  `invoke_test.go:536` (`TestCookieRecusado`, sem homônimo) e
  `testdata/auth.yaml` (esquema `apiKey` em cookie, não parâmetro). Só
  `testdata/mcp-credencial.yaml` tem homônimo, e os dois trechos de
  `cmd/mcpcredencial_test.go` são os únicos a ajustar. Sinal de erro: outro
  teste quebrando em T03.
- **Conflito de merge** com SPEC-025 nos guias.

## Decisão pendente

**1. Rótulo do cookie `required` ausente com homônimo, na tool.** A decisão
5 troca `-p sess` por `-H "Cookie: sess=..."` no erro; `-p` é da CLI. Na
tool o rótulo hoje é só `sess` (`label`, `server.go:639`), o mesmo nome da
propriedade que o agente informou, e a SPEC-020 proíbe `-H` e `Cookie:` no
resultado da tool (SPEC-020-09).
(A) A tool fica como está: rótulo `sess` (SPEC-023-09 compara com o
controle trocando só o nome).
(B) A tool diz `cookie sess` (ex.: `  - cookie sess: required and
missing`), sem `-H` nem `Cookie:`, só quando há homônimo.
Consequência de (A): a tool responde `  - sess: required and missing` logo
depois de o agente informar `sess`, a mesma confusão que a decisão 5 tira
da CLI. As duas opções cumprem SPEC-020-09 (sem `-H` nem `Cookie:`).
**Recomendação: (A), com ressalva.** A decisão 5 fala da CLI e (A) não muda
código na tool; (B) é uma linha em `label` e tira a ambiguidade, mas é
mudança de texto que a spec não pede. A escolha é do Ian; T05 segue (A) até
decisão em contrário.

## Decidido pelo Ian em 2026-12-31

1. Na tool, o cookie `required` ausente segue como `sess: required and missing` (opção A da decisão pendente); a T05 segue (A).
