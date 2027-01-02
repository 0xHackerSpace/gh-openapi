# Limitações conhecidas

[English](limitacoes.md) · **Português**

- Corpo `application/x-www-form-urlencoded` é enviado (ver [comandos
  gerados](comandos-gerados.pt-BR.md)), mas a tool MCP nunca recebe campo de
  senha: operação com senha obrigatória só roda pela CLI. Isso inclui campo
  objeto cujo `const`, todo item do `enum`, todo ramo `anyOf`/`oneOf` ou um
  ramo `allOf` qualquer traz a senha. A chave de senha ainda aparece no
  schema da tool quando está mais funda num valor, está num componente
  alcançado por outro caminho (`items`, `not`, `additionalProperties`...) ou
  usado por outra entrada da mesma tool, ou está em texto livre
  (`description`, `title`); nenhum desses casos a envia. Charset diferente
  de UTF-8 não é convertido, e o aninhamento que a OpenAPI não define é recusado.
- Corpo XML e extensões de fornecedor que mudam comportamento (`x-ms-*`) não
  são suportados. Swagger 1.x também não.
- Parâmetro de path: só os estilos `simple`, `label` e `matrix` (os outros
  são recusados no envio); propriedades de objeto têm de ser escalares, e em
  `label` com `explode` item, nome ou valor não podem ter `.`.
- Parâmetro de query: estilos `form`, `spaceDelimited`, `pipeDelimited` e
  `deepObject`. Lista em `deepObject` (ex.: `expand` do Stripe) é recusada,
  assim como objeto aninhado fora de `deepObject`. `style` e `explode` de
  header e cookie, e parâmetro declarado com `content`, não são suportados.
- `allowReserved` manda `;` literal. Servidor escrito em Go (`net/url`)
  descarta o par inteiro com `;` cru, e outros podem tratá-lo como separador:
  a API responde como se o parâmetro não tivesse sido enviado. Informe `%3B`,
  que vai como está. `&` não pode ser enviado como caractere cru.
  `allowReserved` e `allowEmptyValue` só valem em query: em path, header e
  cookie são ignorados.
- Parâmetro `in: cookie` não vai por flag nem `-p` (a chamada é recusada);
  use `-H "Cookie: nome=valor"`. Se exatamente um parâmetro de path, query
  ou header tem o mesmo nome, a flag e o `-p` vão para ele e a chamada sai;
  com dois ou mais, use `-p <in>:<nome>=valor` ou a flag `--<in>-<nome>`.
- Parâmetros de header chamados `Accept`, `Content-Type` ou `Authorization`
  são ignorados: envie-os com `-H` (CLI) ou pela credencial. Uma API cujo
  único meio de autenticar é um parâmetro assim, sem esquema de segurança
  suportado, não pode ser usada pela tool MCP.
- `servers` de operação ou de caminho em outra origem (esquema, host ou porta)
  só com `--server`. `--server-item` e `--server-var` escolhem o item e os
  valores das variáveis, mas numa chamada nunca saem da origem do endereço
  base: para outra origem, use `--server` ou registre a API com outro nome e
  essa escolha.
- Esquemas de segurança recusados no login: `apiKey` em query ou cookie,
  `http basic`, `mutualTLS`.
- Esquemas que vão juntos: cada esquema precisa do próprio login (sem login
  de vários esquemas num comando, sem logout de um esquema só); requisito
  com dois esquemas no mesmo header nunca é enviado.
- Tetos: 30 s por requisição, 10 MiB por resposta, 64 MiB por leitura remota
  da spec (ela e cada referência externa); paginação com 100 páginas e
  10.000 itens na CLI e 20 páginas, 1.000 itens e 256 KiB na tool MCP; upload
  com 100 MiB na CLI e 20 MiB na tool.
- `pattern` que o regexp do Go não aceita (ex.: lookahead) fica sem
  conferência, com aviso no stderr.
- Login pelo navegador: só cliente público, sem `client_secret`; não há
  revogação do token ao sair; exige chaveiro.
- Hard link e ponto de montagem dentro de uma pasta de `--upload-dir` não são
  detectados.
- A spec de uma API registrada fica fixa até `api refresh`; o servidor MCP lê
  spec e apelidos só ao iniciar.

Detalhes em cada [guia](README.pt-BR.md); justificativas nas
[especificações](specs/README.md).
