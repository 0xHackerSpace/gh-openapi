# Changelog

Todas as mudanças relevantes. Gerado por git-cliff a partir de Conventional Commits.

## [1.3.4] - 2026-12-29


### Correções

- **Segurança:** a recusa de um `servers` da spec não repete mais a query nem o fragmento da URL, onde pode haver um token. O nome de uma variável sem `default` que fique na query também não aparece na mensagem (#70, #75)
- `servers` com esquema em maiúsculas (`HTTP://…`, `Https://…`) é gravado normalizado no `api add`, e a chamada passa a reconhecê-lo (#71, #74)
- `servers` com `@` sem usuário (`http://@host`) aparece como `@` na recusa, e não mais como `xxxxx@`. `api add` e a chamada direta por arquivo recusam usuário em `servers` com a mesma mensagem (#72, #77)

## [1.3.3] - 2026-12-23


### Correções

- `--server` de `call` e dos comandos gerados passa pela mesma regra do registro, também com `--dry-run` e antes de qualquer chamada à API: precisa ser um endereço `http://` ou `https://` absoluto, com host, sem usuário e senha (`usuário:senha@`), query nem fragmento. Antes era aceito sem checagem. As mensagens de recusa não repetem o endereço. **Muda em relação à v1.3.2:** `api add --server` e `init --server` passam a recusar endereço com query (`?…`) ou fragmento (`#…`); `api refresh` de uma API registrada com uma base assim falha, sem mudar o registro, até você registrar de novo com `api add --force --server` (#68, #69)

## [1.3.2] - 2026-12-21


### Correções

- **Segurança:** no uso direto, sem registro nem `--server`, usuário e senha embutidos no primeiro `servers` da spec podiam ir para o servidor como Basic auth, quando a chamada não levava outro `Authorization`. Agora a chamada é recusada antes do envio, sem repetir a senha na mensagem. Atualize, sobretudo se você usa specs de terceiros. **Muda em relação à v1.3.1:** esse item também é recusado se tiver query, fragmento, variável sem `default` ou não for um endereço `http(s)` válido; informe `--server`. Variável com `default` passa a ser trocada por ele (#65, #67)
- `api add` e `api refresh` não trocam mais, sem avisar, um `servers` que não serve de endereço pela origem da spec, nem aceitam na base um com query ou fragmento. Não serve o item com esquema diferente de `http` e `https` (`ftp://…`, `localhost:8080/api`), relativo sem `/` inicial, com query ou fragmento, ou `//usuário:senha@host`. Ele é pulado quando há outro que serve. **Muda em relação à v1.3.1:** sem nenhum, o comando termina com erro e pede `--server`; uma API já registrada assim continua funcionando, mas o `api refresh` falha até você registrar de novo com `api add --force --server` (#65)
- Swagger 2.0 sem `host`: `basePath` sem `/` inicial (`api/v1`) vale a partir da raiz (`/api/v1`), e não mais da pasta da spec (#65)
- `api show` diz que a base veio de `servers`, e não da origem da spec, quando o host veio de um `servers` do tipo `//host`. O endereço usado não muda; numa API já registrada, o `api refresh` corrige o texto (#61)
- Spec 3.1: `nullable`, que a 3.1 não tem, não faz mais o `null` aparecer no schema da tool MCP, no `show`, na ajuda nem no `component:schemas`, já que a chamada o recusava. **Muda em relação à v1.3.1:** em campo `string` marcado assim, `--campo null` envia o texto `"null"`. O `null` declarado do jeito da 3.1 e as specs 3.0 e Swagger 2.0 não mudam (#62)

## [1.3.1] - 2026-12-21


### Correções

- **Segurança:** numa chamada sem a credencial da API (login ou variável), um redirect para outra origem podia repetir lá a escrita e levar o corpo e os headers informados por `-H` e `-p`. Todas as versões até a v1.3.0 são afetadas: atualize. **Muda em relação à v1.3.0:** o redirect 307 ou 308 que repetiria `POST`, `PUT`, `PATCH` ou `DELETE` em outra origem é recusado com erro; `GET` e `HEAD` seguem sem o corpo e, dos headers informados por `-H` ou `-p`, só com o `Accept`. De `http` para `https` no mesmo host também é outra origem: use o endereço `https` no registro ou em `--server` (#10)
- **Segurança:** a chamada com `Authorization` seu (`-H` ou `-p`) podia levar o token do `gh` quando o header estava vazio ou era retirado num redirect, sempre em hosts que o `gh` conhece. Todas as versões até a v1.3.0 são afetadas. **Muda em relação à v1.3.0:** informar `Authorization`, também vazio, dispensa o token do `gh` em toda a chamada, incluindo redirects e páginas (#10)
- **Segurança:** a senha embutida numa URL podia aparecer no `--dry-run` e em mensagens de erro, como as de URL inválida e de redirect. Nesses casos ela não aparece mais, e uma origem `http(s)` inválida dá erro próprio, sem ser tratada como arquivo (#10)
- **Segurança:** caracteres invisíveis ou que invertem a ordem do texto, vindos da spec, saem do que a CLI mostra e dos resumos e descrições das tools MCP. No schema da tool os valores seguem exatos, e a descrição mostra com escapes `\u` os que têm esses caracteres (#10)
- **Segurança:** `api login` e `api logout` podiam terminar com sucesso e deixar no chaveiro partes de um login pelo navegador. **Muda em relação à v1.3.0:** o login novo é recusado, e o atual continua valendo, enquanto houver restos antigos que o chaveiro não apaga; se o que sobra é do login recém-substituído ou removido, o comando também termina com erro. A mensagem diz qual login vale, os itens que sobraram e o que fazer. No Linux, cancelar a confirmação do chaveiro passa a contar como falha. A renovação automática continua funcionando com restos presos (#24)
- Lista declarada por `allOf`, `anyOf` ou `oneOf`: `-p` repetido no `call` leva todos os valores, e não só o último. **Muda em relação à v1.3.0:** em query com `explode: false`, essa lista vai num valor só (`ids=1%2C2` no lugar de `ids=1&ids=2`), no `call`, nos comandos gerados e no MCP, e todos os itens são validados (#10)
- `show`, a ajuda dos comandos gerados e `component:schemas` mostram o enum e as restrições declarados por `allOf`; do enum, só os valores que todas as partes aceitam (#6)
- Na leitura da spec, redirect e `$ref` externo comparam a origem com a mesma regra da credencial: a porta padrão escrita na URL (ex.: `:443` em `https`) conta como a mesma origem (#10)
- MCP: em spec 3.0, o schema da tool aceita `null` em campo `nullable` com `allOf`, `anyOf`, `oneOf` ou `not`, como a validação já aceitava (#51)

### Build e CI

- Bump go.yaml.in/yaml/v3 from 3.0.5 to 3.0.6 (#54)

## [1.3.0] - 2026-12-21


### Funcionalidades

- O `servers` declarado na operação ou no caminho passa a valer, na CLI e no MCP, quando está na mesma origem (esquema, host e porta) do endereço base; a ordem é `--server`, operação, caminho e base. **Muda em relação à v1.2.2**, que ignorava esse `servers`: a URL da operação pode ganhar outro prefixo (ex.: `/v2` no lugar de `/v1`), e a operação cujo `servers` é de outra origem, ou não serve de endereço, é recusada antes do envio e passa a exigir `--server`, que não leva a credencial da API a outra origem. No MCP, a tool recusa a chamada e explica o que fazer. `show`, `--help` e `--dry-run` mostram o endereço ou a recusa (#6)

### Correções

- **Segurança:** um caminho malformado na spec podia levar a chamada, com os dados dela, a uma origem diferente da do endereço base e, em casos específicos, levar junto a credencial. Agora a chamada é recusada antes do envio, e a comparação de hosts que decide o envio da credencial da API e do token do `gh` ficou mais estrita, também em redirect. A v1.2.2 e as anteriores são afetadas: atualize, sobretudo se você usa specs de terceiros (#52)
- `--help` e `-h` mostram a ajuda em todos os subcomandos e em qualquer posição, sem executar nada; `show`, `api list`, `api show`, `api remove`, `api status` e `api logout` os tratavam como argumento e saíam com código 1 (#47)
- `show` e a ajuda dos comandos gerados mostram o tipo de parâmetro e campo declarado por `allOf`; nos comandos gerados, header de lista declarado assim leva todos os valores (#6)

## [1.2.2] - 2026-12-20


### Correções

- `--help` de `api add`, `call`, `list`, `api refresh` e `api login` sai com código 0, sem o erro `pflag: help requested`; `--paginate`, `--max-pages` e `--max-items` ganharam descrição (#41)
- MCP: o schema da tool leva `if/then/else`, `propertyNames`, `patternProperties`, `dependentRequired`, `dependentSchemas`, `contains` e `unevaluated*` (#42)
- `components.pathItems` (OpenAPI 3.1) não gera mais o aviso falso de validação (#43)

## [1.2.1] - 2026-12-20


### Correções

- MCP: schema `false` vira `{"not":{}}` em vez de `{}`, e as restrições escritas ao lado de um `$ref` chegam ao schema da tool (#39, #40)
- Teto de 64 MiB na leitura da spec remota e de cada `$ref` externo (#6)
- `show` mostra o tipo de parâmetro declarado por `content`, sem `string` repetido (#6)
- Grupo chamado com flag e sem verbo dá erro (#10)
- Parâmetro `in: cookie` informado por `-p` é recusado, com a dica de usar `-H` (#10)
- Lista em query com `explode: false`, `spaceDelimited` ou `pipeDelimited` vai num valor só (#10)

## [1.2.0] - 2026-12-20


### Funcionalidades

- Comando `component:schemas`: lista os schemas de `components.schemas` e mostra um deles com campos, restrições, composição, discriminator, `$defs` e as operações que o usam (#37)
- A ajuda dos comandos gerados e o `show` mostram em cada parâmetro e campo o tipo, as restrições e o resumo do `description`; campos `readOnly` deixam de virar flag de corpo e continuam aceitos por `-f` (#37)

### Correções

- MCP: o `description` escrito ao lado de um `$ref` (OpenAPI 3.1) chega ao schema da tool (#37)

## [1.1.0] - 2026-12-20


### Funcionalidades

- Comando `init`: grava um template mínimo e válido de OpenAPI 3.1 (`openapi.yaml` por padrão), com schema em `components` e `--title`, `--server`, `--component` (repetível) e `--force` (#33)

### Correções

- Spec com `$ref` para `$defs` aninhado em propriedade registrava, mas o snapshot não reabria e todos os comandos da API falhavam; o registro agora também confere que o snapshot reabre (#35)

## [1.0.1] - 2026-12-20


### Correções

- Revisão do inglês da CLI e do README: o prefixo de erro saía como `erro:`; termos padronizados (limit, directory, registration, refresh, canceled) e alinhamento do `api show`

## [1.0.0] - 2026-12-20


### Funcionalidades

- [**breaking**] README e mensagens da CLI em inglês; a confirmação passa de `[s/N]` para `[y/N]` e só aceita y/yes (em scripts, use `--yes`)

## [1.0.0-rc.2] - 2026-12-20


### Build e CI

- Baixa o Gitea do e2e de docker.gitea.com


### Refatoração

- Módulo Go passa a github.com/0xHackerSpace/gh-openapi

## [1.0.0-rc.1] - 2026-12-16


### Build e CI

- Bump golang.org/x/term from 0.47.0 to 0.49.0 (#26)
- Bump github.com/spf13/pflag from 1.0.5 to 1.1.0 (#27)
- Bump github.com/getkin/kin-openapi from 0.153.0 to 0.154.0 (#28)
- Bump github.com/cli/go-gh/v2 from 2.17.0 to 2.17.1 (#29)
- Bump github.com/zalando/go-keyring from 0.2.8 to 0.2.9 (#31)


### Correções

- **call:** Enviar token do gh só por https ao host dele (#7)


### Documentação

- **SPEC-008:** Registra o teste manual no Entra real (T14)
- **SPEC-008:** Revisão do seguranca e spec implementada
- Práticas de open source, docs por recurso e summaries no CI e no release (#23) (#25)


### Funcionalidades

- Base da extensão gh-openapi
- Listar, detalhar e chamar operações de uma spec OpenAPI
- **SPEC-001:** Abrir OpenAPI 3.1 e registrar uma API por nome (#4)
- **SPEC-002:** Comandos e flags gerados da especificação, com apelidos (#9)
- **SPEC-003:** Login com o token no chaveiro (#12)
- **SPEC-004:** Servidor MCP com todas as operações como tools (#14)
- **SPEC-005:** Buscar todas as páginas, com limites de resposta e cancelamento (#16)
- **SPEC-006:** Upload de arquivos (#18)
- **SPEC-007:** Suporte a Swagger 2.0 (#20)
- **SPEC-008:** Login pelo navegador (OAuth2/Entra ID) (#22)


### Outros

- Preparar processo, agentes, modelos e CI com Mealie (#3)


### Testes

- **SPEC-008:** Espera o Browse antes de ler as páginas em TestLoginWebNavegador (#30)

