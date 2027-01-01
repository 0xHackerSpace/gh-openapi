---
id: SPEC-021
titulo: Swagger 2.0, formData com consumes JSON vai como formulário
status: implementada
verificacao: automatizada
origem: issue
criado_em: 2026-12-30
atualizado_em: 2026-12-31
implementado_por:
  - internal/spec/swagger2.go
  - internal/invoke/invoke.go
---

# SPEC-021 — Swagger 2.0: formData com consumes JSON vai como formulário

Issue de origem: 0xHackerSpace/gh-openapi#117.

## Intenção

No Swagger 2.0, parâmetros `in: formData` só valem quando o `consumes` é
`application/x-www-form-urlencoded` ou `multipart/form-data`. Specs reais
erram isso: declaram `formData` numa operação cujo `consumes` (da operação ou
global) também lista, ou só lista, `application/json`. Hoje a extensão leva
esse `consumes` ao pé da letra, e, como o JSON tem preferência quando a
operação aceita mais de um formato (SPEC-017-38, decisão 4 da SPEC-006), os
campos `formData` saem como corpo JSON. A API, que espera formulário, recusa
ou lê outra coisa, pela CLI e pela tool.

A SPEC-007 já trata um caso: `formData` não herda `consumes` global sem tipo
de formulário (retrabalho 1 da SPEC-007). Ficaram de fora o `consumes` da
operação e o `consumes` (da operação ou global) que mistura JSON e
formulário.

Esta spec faz toda operação 2.0 com `formData` ir como formulário, nas três
interfaces, qualquer que seja o JSON listado no `consumes`.

Alternativas descartadas:

- **Enviar JSON e avisar.** A spec 2.0 não permite `formData` em JSON: o
  corpo JSON quase nunca é o que a API quer.
- **Aceitar a flag ou o `-H Content-Type` para escolher o formato.** Já fora
  de escopo da SPEC-017 e não resolve a tool.

## Comportamento esperado

"Operação `formData`" é a operação 2.0 com ao menos um parâmetro
`in: formData` (inline, de `#/parameters` ou do path item). "Tipo de
formulário" é `application/x-www-form-urlencoded` ou `multipart/form-data`,
com ou sem parâmetros de media type. Curinga (`*/*`, `multipart/*`,
`application/*` e semelhantes) não é tipo de formulário (decisão 3).

**Quais formatos a operação aceita.** Numa operação `formData`, só os tipos de
formulário do `consumes` contam; os outros tipos da lista (JSON, XML,
curinga ou qualquer outro) são ignorados para essa operação. O `consumes` da
operação vale quando tem tipo de formulário. Pela decisão 1, o `consumes` da
operação com itens, mas sem nenhum tipo de formulário, conta como ausente.
Sem `consumes` da operação, vale o global quando ele tem tipo de formulário
(como hoje). Sem nenhum dos dois, vale o padrão de hoje para `consumes`
ausente: `multipart/form-data` com campo de arquivo,
`application/x-www-form-urlencoded` sem.

**`consumes: []` na operação** (decisão 2). Segue a OAS: a lista vazia na
operação limpa o global. Vale o padrão, e o global é ignorado, mesmo quando
tem tipo de formulário.

**Envio.** Com os formatos acima, valem as regras que já existem: com
arquivo indicado, multipart (SPEC-006, SPEC-007-23, 24); multipart e
urlencoded aceitos, sem arquivo, multipart (SPEC-017-40); só urlencoded,
urlencoded (SPEC-017-34). Por consequência, numa operação `formData` valem
as regras do formato em que o corpo sai: `collectionFormat` (SPEC-017-35,
SPEC-007-26) e `allowEmptyValue` (SPEC-017-61). Campo de senha fora da tool
e mascarado na CLI (SPEC-017-46 a 48, 62) vale só quando o envio sai
urlencoded; quando sai multipart, valem as regras de multipart de hoje, que
esta spec não muda.

**Arquivo sem multipart** (decisão 4). Operação `formData` com parâmetro
`type: file` cujos formatos aceitos, pela regra acima, não incluem multipart
(ex.: `consumes` `[application/json, application/x-www-form-urlencoded]`):
com arquivo indicado, o envio é recusado com mensagem que diz que o arquivo
exige `multipart/form-data` e que nada foi enviado. O arquivo nunca vai
urlencoded. Sem arquivo indicado, a chamada sai urlencoded só com os campos
de texto (decisão 5, SPEC-021-17).

**Ajuda, `show` e tool.** A ajuda do comando gerado, o `show` e a descrição
da tool dizem só os formatos que a operação aceita por esta regra.

**O que não muda.** Operação 2.0 com `in: body` segue o `consumes` como hoje
(SPEC-007-19, 28). Operação `formData` cujo `consumes` só tem tipos de
formulário, ou não tem `consumes`, não muda. Spec 3.0 e 3.1 não mudam: lá
uma operação que declara JSON e urlencoded segue enviando JSON
(SPEC-017-38).
_Emenda (issue #124, 2026-12-31): com `consumes: []` na operação, a
operação `in: body` passa a seguir a SPEC-024: o global é ignorado e o
corpo sai `application/json`. (Autorizado pelo Ian em 2026-12-31, issue
#124.)_

## Critérios de aceitação

Nas tabelas, "op" é o `consumes` da operação e "global" o da spec, com o
outro ausente. "Sem arquivo" é operação sem `formData` de `type: file`;
"com arquivo", com um, indicado ou não na chamada.

### Escolha do formato

- **SPEC-021-01** — Operação `formData` sem arquivo, com
  `[application/json, application/x-www-form-urlencoded]` (em qualquer
  ordem), em op e em global: envia urlencoded, com `Content-Type`
  `application/x-www-form-urlencoded`.
- **SPEC-021-02** — Operação `formData` sem arquivo, com
  `[application/json, multipart/form-data]`, em op e em global: envia
  multipart só com os campos de texto, como a mesma operação com `consumes`
  só multipart (SPEC-006, SPEC-007-24).
- **SPEC-021-03** — Operação `formData` com arquivo, com
  `[application/json, multipart/form-data]`, em op e em global: com arquivo
  indicado, envia multipart com o arquivo; sem arquivo indicado, multipart
  só com os campos de texto. Nunca JSON.
- **SPEC-021-04** — Operação `formData` com os três tipos (JSON, multipart e
  urlencoded), em op e em global: segue SPEC-017-39 e 40 (multipart), com e
  sem arquivo.
- **SPEC-021-05** — Operação `formData` com op só `[application/json]` (ou
  só outros tipos que não são de formulário, ex.: `application/xml`), pela
  recomendação da questão 1 e sem `consumes` global de formulário: sem
  arquivo, envia urlencoded; com arquivo, multipart. Igual ao global só JSON
  de hoje.
- **SPEC-021-16** — Operação `formData` com op só `[application/json]` e
  global com tipo de formulário (ex.: `[multipart/form-data]` ou
  `[application/x-www-form-urlencoded]`), pela recomendação da questão 1:
  envia pelos tipos de formulário do global, como se a operação não tivesse
  `consumes`.
- **SPEC-021-06** — Envio urlencoded: o `Content-Type` é o tipo declarado,
  com os parâmetros dele (ex.: `; charset=utf-8`); quando vale o padrão
  (SPEC-021-05), o tipo padrão, sem parâmetros. Envio multipart: o
  `Content-Type` é `multipart/form-data; boundary=...`, gerado pela
  extensão, sem os parâmetros declarados no `consumes`, como hoje.
- **SPEC-021-07** — Op com tipo de formulário vale sobre o global: op
  `[application/x-www-form-urlencoded]` com global
  `[application/json, multipart/form-data]` envia urlencoded.
- **SPEC-021-17** — Decisão 4: operação `formData` com parâmetro
  `type: file` e `[application/json, application/x-www-form-urlencoded]`,
  em op e em global (sem multipart em nenhum dos dois): com arquivo
  indicado, pelo comando gerado, pelo `call`, em `--dry-run` e pela tool, a
  chamada é recusada sem requisição (um `httptest` confere zero
  requisições), com mensagem que diz que o arquivo exige
  `multipart/form-data` e que nada foi enviado. Nenhum corpo urlencoded
  leva o arquivo. A mesma operação sem arquivo indicado envia
  `application/x-www-form-urlencoded` só com os campos de texto (decisão 5).
- **SPEC-021-18** — Decisão 2: operação `formData` sem arquivo, com
  `consumes: []` na operação e global `[multipart/form-data]`, envia
  urlencoded (o padrão); com arquivo indicado, multipart. O mesmo com
  global `[application/x-www-form-urlencoded]` e arquivo indicado: envia
  multipart, não recusa por SPEC-021-17.
- **SPEC-021-19** — Decisão 3: operação `formData` sem arquivo, com op
  `[*/*]` (ou `[application/json, */*]`, ou `[multipart/*]`) e sem global:
  envia urlencoded; com arquivo indicado, multipart. Com essa op e global
  com tipo de formulário, envia pelos tipos do global, como SPEC-021-16. Com
  global só `[*/*]` e sem op, envia pelo padrão.

### Três interfaces e saídas

- **SPEC-021-08** — Para os mesmos valores, comando gerado, `call`, tool e
  `--dry-run` produzem a mesma requisição (método, URL, `Content-Type` e
  corpo), conferida por um `httptest` em cada caso de SPEC-021-01 a 05, 16,
  18 e 19.
- **SPEC-021-09** — A ajuda do comando gerado, o `show` e a descrição da tool
  de uma operação de SPEC-021-01 a 05, 16, 18 e 19 não citam
  `application/json` nem curinga como formato do corpo e citam o formato
  enviado.
- **SPEC-021-10** — Numa operação de SPEC-021-01, ou de SPEC-021-05 sem
  arquivo, com campo `password` (envio urlencoded), o schema da tool não tem
  o campo e a CLI o mascara no `--dry-run` (SPEC-017-46, 47); lista
  `formData` segue o `collectionFormat` (SPEC-017-35); string vazia segue
  `allowEmptyValue` (SPEC-017-61). Nos casos que saem multipart, o campo
  `password` segue as regras de multipart de hoje.
- **SPEC-021-11** — A validação antes do envio é a do formulário
  (SPEC-017-10, 36; SPEC-007-25): uma recusa não envia nada, também em
  `--dry-run`.

### O que não muda

- **SPEC-021-12** — Operação 2.0 com `in: body` tem os mesmos formatos de
  antes desta spec, com qualquer `consumes` (op, global, JSON, formulário,
  misto).
  _Emenda (issue #124, 2026-12-31): salvo `consumes: []` na operação, que
  passa a seguir a SPEC-024 (`application/json`, SPEC-024-01).
  (Autorizado pelo Ian em 2026-12-31, issue #124.)_
- **SPEC-021-13** — Operação `formData` cujo `consumes` (op ou global) só
  tem tipos de formulário, sem `consumes`, ou sem `consumes` da operação e
  com global só `[application/json]`, envia byte a byte o mesmo de antes
  desta spec.
  _Emenda (issue #117, 2026-12-30): vale para as chamadas sem valor em campo
  de arquivo. Com valor em campo `type: file` de operação cujo `consumes` só
  tem urlencoded (op ou global), a chamada passa a ser recusada como em
  SPEC-021-17 (decisão 6 do plano). (Autorizado pelo Ian em 2026-12-30,
  issue #117.)_
- **SPEC-021-14** — Spec 3.0 ou 3.1 com corpo que aceita JSON e urlencoded
  segue enviando JSON (SPEC-017-38).
- **SPEC-021-15** — Os testes existentes passam, salvo os que conferem JSON
  no conteúdo de operação `formData`, ajustados a esta spec; `go.mod` e
  `go.sum` sem diff contra a `main`.

## Compatibilidade

Mudanças para quem usa a extensão hoje (`main` em 3e5468d), só em spec
Swagger 2.0 com `formData`:

- `consumes` (op ou global) com JSON e tipo de formulário: o corpo deixa de
  ir JSON e passa a ir urlencoded ou multipart. Se a API, apesar da spec,
  aceitava JSON, a chamada que funcionava passa a ir em outro formato.
- `consumes` da operação só JSON (questão 1, recomendação): o corpo deixa de
  ir JSON e vai pelos tipos de formulário do global, ou pelo padrão
  (urlencoded ou multipart).
- `consumes: []` na operação (decisão 2): o global deixa de valer para a
  operação, que vai pelo padrão.
- `consumes` só com curinga (decisão 3): conta como ausente, e o corpo vai
  pelo global de formulário ou pelo padrão.
- Operação com arquivo e `consumes` sem multipart (decisão 4): a chamada com
  arquivo indicado passa a ser recusada sem envio.
- Operação `formData` com campo `type: file` e `consumes` só
  `application/x-www-form-urlencoded` (op ou global; decisão 6 do plano,
  emenda de SPEC-021-13): hoje o valor do campo vai como texto urlencoded
  (ex.: o caminho dado em `--arquivo`); passa a ser recusado sem envio. Sem
  valor no campo, nada muda.
- Na ajuda, no `show` e na tool de operação com arquivo e `consumes` misto
  com outro tipo (ex.: o anexo de release do Gitea, `multipart/form-data` e
  `application/octet-stream`), o tipo que não é de formulário deixa de ser
  citado; o envio segue multipart.
- Na tool das operações cujo corpo passa a sair urlencoded, o corpo segue as
  regras do urlencoded: campo de senha (`password`, `client_secret` ou
  `format: password`) sai do schema, e, se obrigatório, a tool só recusa e
  aponta a CLI (SPEC-017-48). Quando o corpo sai multipart, essa regra não
  se aplica.
- Ajuda, `show` e descrição da tool deixam de citar JSON nessas operações.
- Nada muda em `in: body`, em `formData` com `consumes` só de formulário, nem
  em spec 3.x.

## Fora de escopo

- Escolher o formato por flag ou por `-H Content-Type`.
- Tratar curinga (`*/*`, `multipart/*`) como tipo de formulário: pela
  decisão 3, ele conta como ausente (SPEC-021-19).
- Tipos de formulário além dos dois citados (ex.: `multipart/mixed`).
- Aviso no `api add` ou no `show` sobre o `consumes` inconsistente.
- Spec 3.x que declara JSON e formulário: a escolha de JSON continua
  (SPEC-017-38).
- `in: body` e `in: formData` na mesma operação (já é erro, SPEC-007).

## Questões em aberto

**[RESOLVIDA] 1. `consumes` da operação sem nenhum tipo de
formulário.** Ex.: operação `formData` com `consumes: [application/json]`
na própria operação.
(A) Contar como ausente: vale o global quando ele tem tipo de formulário,
senão o padrão (multipart com arquivo, urlencoded sem), como já acontece
com o global só JSON.
(A2) Ir direto ao padrão, ignorando também o global.
(B) Recusar o envio da operação, com mensagem que diz que `formData` exige
`consumes` de formulário; a operação continua com comando e tool.
(C) Manter como hoje (JSON).
**Recomendação: (A).** Usa o que a spec declara de formulário antes de
adivinhar, segue a regra que o global já tem, e a spec 2.0 não admite
`formData` em JSON; (B) deixa sem uso uma operação que a API provavelmente
atende. Os critérios estão escritos por (A) (SPEC-021-05 e 16); com (A2),
SPEC-021-16 passa a usar o padrão; com (B), 05 e 16 viram recusa; com (C),
05 e 16 saem.

## Decisões do dono

1. **`consumes` da operação sem tipo de formulário.** (A): conta como
   ausente; vale o global quando ele tem tipo de formulário, senão o padrão
   (SPEC-021-05 e 16). Decidido pelo Ian em 2026-12-30.
2. **`consumes: []` na operação.** Segue a OAS: a lista vazia limpa o
   global; vale o padrão e o global é ignorado, mesmo com tipo de formulário
   (SPEC-021-18). Decidido pelo Ian em 2026-12-30.
3. **Curinga no `consumes`.** `*/*` e semelhantes não são tipo de
   formulário: `consumes` só com curinga (ou curinga e tipos que não são de
   formulário) conta como ausente, como na decisão 1 (SPEC-021-19). Decidido
   pelo Ian em 2026-12-30.
4. **Arquivo com `consumes` sem multipart.** Operação com `type: file` e
   `consumes` `[application/json, application/x-www-form-urlencoded]`, sem
   multipart: recusa com mensagem clara, nada enviado; o arquivo não vai
   urlencoded (SPEC-021-17). Decidido pelo Ian em 2026-12-30.
5. **Mesma operação sem arquivo indicado.** Sai urlencoded só com os campos
   de texto (SPEC-021-17). Decidido pelo Ian em 2026-12-30.

## Emendas necessárias

A fazer quando esta spec for aprovada, no formato
`_Emenda (issue #117, 2026-12-30): ... (Autorizado pelo Ian em 2026-12-30, issue #117.)_`
(o mesmo das emendas da SPEC-001):

- **SPEC-002-32**: operação Swagger 2.0 com `formData` e `consumes` só
  `application/xml` (ou outro tipo que não é de formulário) deixa de ser
  recusada e sai como formulário, pelo padrão (SPEC-021-05).
- **SPEC-006**, decisão 4 (JSON por padrão em operação que aceita JSON e
  multipart): não vale para operação `formData` do Swagger 2.0, que nunca
  sai JSON (SPEC-021-02, 03).
- **SPEC-006**, decisão 5 (`*/*` e `application/*` decididos pelo schema):
  não vale para o `consumes` de operação `formData` do Swagger 2.0, onde
  curinga conta como ausente (SPEC-021-19).

- **SPEC-007-19**: o `consumes` de operação `formData` só conta com os tipos
  de formulário (SPEC-021).
- **SPEC-007-24**: vale também com JSON no `consumes` ao lado de multipart.
- **SPEC-007-27**: `formData` sem arquivo vai como formulário também com JSON
  no `consumes`.
- **SPEC-017-34**: urlencoded também com JSON no `consumes` e, pela questão
  1, com `consumes` da operação só JSON.
- **SPEC-017-37**, **SPEC-017-40**: valem com JSON no `consumes`.
- **SPEC-017-38**: a preferência pelo JSON não vale para operação
  `formData` do Swagger 2.0.

Documentação que muda junto (fora de `docs/specs/`, o plano atualiza):
`docs/swagger2.md` e `docs/swagger2.pt-BR.md`, nos itens sobre `consumes` e
`formData` (hoje: "`formData` não herda um `consumes` global sem tipo de
formulário"), passam a dizer que, em operação `formData`, só os tipos de
formulário do `consumes` contam, com as regras de `[]`, curinga e arquivo
sem multipart desta spec.

## Notas de estado

Implementada em 2026-12-30 (`implementador`, ramo
`fix/117-swagger2-formdata-consumes`), com o plano aprovado e as
recomendações 1 a 6 do plano. A regra fica em `fixBody`
(`internal/spec/swagger2.go`): numa operação `formData`, o conteúdo do corpo
só tem os tipos de formulário que contam, e o corpo ganha uma marca de tipo
Go próprio; `Prepare` (`internal/invoke/invoke.go`) recusa valor em campo de
arquivo da operação marcada sem multipart (`spec.FormDataFiles`). O
instantâneo regravado de spec com `$ref` externo perdia `consumes: []` (o
`MarshalJSON` da `kin-openapi` v0.154.0 só grava lista com itens; T01
confirmou): `fromSwagger2` passa a lista vazia pela extensão durante o
`json.Marshal` (recomendação 3).

Exercitado (`go vet ./...`, `go vet -tags e2e ./...`, `go test ./...`,
`go test -race` em `internal/mcpserver`, `internal/invoke` e `cmd`,
`gofmt -l .`), com as fixtures `testdata/swagger2-consumes.yaml` (consumes da
operação), `testdata/swagger2-consumes-global.yaml` (o teste troca o global)
e `testdata/swagger2-consumes-split/` (instantâneo):

- conteúdo do corpo por caso, op e global e ordens trocadas, `formData`
  inline, de `#/parameters` e no path item, e `consumes: []` lido e
  reaberto do instantâneo, em `internal/spec/formdata_consumes_test.go`
  (01 a 07, 12, 16, 18, 19);
- o que chega num `httptest` por `Prepare`, op e global, em
  `internal/invoke/formdata_consumes_test.go` (01 a 07, 10, 11, 16 a 19), e
  a caracterização de 12, 13 e 14, escrita e verde antes de mudar
  `fixBody`, que segue verde (só o caso da emenda de 13 mudou para a
  recusa);
- comando gerado, `call`, tool (com `--upload-dir`) e `--dry-run` na mesma
  requisição em cada caso de 01 a 05, 16, 18 e 19; `Content-Type` com
  `charset`; ajuda e `show`; senha mascarada; validação e recusa de 17 pela
  flag, `-f campo=@x`, `--input` e `--dry-run` com zero requisições, também
  pelo `call` e pela tool com `consumes` global; a fixture `split`
  registrada (instantâneo regravado), com os arquivos apagados, mantém
  `consumes: []`; em `cmd/formdata_consumes_test.go` (06, 08 a 11, 17, 18);
- descrição da tool e do `body` (recomendação 4), senha fora do schema no
  urlencoded e dentro no multipart, envio e recusas com e sem pasta de
  upload, em `internal/mcpserver/formdata_consumes_test.go` (08 a 11, 17);
- 14 por 3.0 e 3.1 com JSON e urlencoded (JSON) e 3.0 só urlencoded com
  campo binário (sem a recusa); 15 pela suíte inteira, com só a linha de
  `TestSwagger2FormDataConsumesGlobal` ajustada e `go.mod`/`go.sum` sem diff.

Não exercitado: `make e2e` (Mealie e Gitea, só no CI; o anexo de release do
Gitea deixa de citar `application/octet-stream` na ajuda e no `show`, e o
envio segue multipart); nenhuma API real com JSON e formulário no `consumes`
de `formData`; se servidores aceitam o urlencoded com `charset`; clientes
MCP reais com as tools mudadas.

Rascunho de 2026-12-30 (`produto`), da `main` em 3e5468d.

Ajuste de 2026-12-30 (`produto`), pela revisão do `especialista-openapi`,
aprovado pelo Ian no mesmo dia: SPEC-021-06 separa urlencoded e multipart
(o multipart sai com `multipart/form-data; boundary=...`, gerado em
`internal/invoke/upload.go`, sem os parâmetros declarados); senha fora da
tool só quando o envio sai urlencoded ("Envio", "Compatibilidade",
SPEC-021-10); decisões 2 a 4 com SPEC-021-17 a 19; "Fora de escopo" deixa
de contradizer o curinga; emendas de SPEC-002-32, decisões 4 e 5 da
SPEC-006 e dos guias `docs/swagger2*`. A emenda da decisão 5 da SPEC-006 não
estava no pedido: entrou porque a decisão 3 desta spec a contraria para
`formData`.

Lido: `CLAUDE.md`, `docs/specs/README.md`, o modelo, SPEC-007 (formato,
upload, critérios 19 a 28, notas do retrabalho 1), SPEC-017 (critérios 34 a
42 e emendas). Código lido para situar o problema (não é o COMO):
`fixBody` em `internal/spec/swagger2.go` monta o conteúdo do corpo com o
`consumes` da operação inteiro, ou o global quando ele tem tipo de
formulário (aí também com o JSON da lista); `Prepare` em
`internal/invoke/invoke.go` escolhe JSON antes de urlencoded e antes de
multipart sem arquivo. `TestSwagger2FormDataConsumesGlobal`
(`internal/spec/swagger2_test.go`) fixa hoje, para global
`[application/json, multipart/form-data]`, o conteúdo
`application/json,multipart/form-data` nas operações `formData`; essa linha
muda com esta spec, a linha de `in: body` não.

Não verificado:

- O texto da issue #117: sem `Bash` nesta sessão, `gh issue view` não rodou.
  O escopo vem do pedido da sessão principal e do código lido.
- Nada foi executado: o envio em JSON dos casos de SPEC-021-01 a 05 vem da
  leitura do código, não de teste.
- O texto oficial do Swagger 2.0 sobre `formData` e `consumes` foi citado de
  memória.
- Nenhuma API real com esse `consumes` misto foi identificada; o pedido cita
  o caso, não a API.
- Se o envio urlencoded de hoje já leva os parâmetros do tipo declarado
  (ex.: `; charset=utf-8`) no `Content-Type`: SPEC-021-06 mantém o texto
  anterior para urlencoded, sem conferir o código.
- Se a tool recebe arquivo em operação `formData`; SPEC-021-17 cita a tool
  supondo que sim, como na SPEC-006.
