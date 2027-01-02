# Servidor MCP

[English](servidor-mcp.md) · **Português**

A API registrada vira um servidor MCP local, pela entrada e saída padrão, com
uma tool por operação. Um processo serve uma API; para várias, uma entrada por
API no cliente. Só API registrada.

```bash
claude mcp add mealie -- gh openapi mcp mealie   # Claude Code
gh openapi mcp --help
```

- Nome da tool: o do comando gerado (ou do apelido) com `_` no lugar de espaço
  e hífen (`recipes list` vira `recipes_list`). Acima de 64 caracteres é
  encurtado de forma estável; `show` e o `--help` do comando mostram
  `Tool MCP: <nome>`.
- Entrada: uma propriedade por parâmetro e o corpo JSON em `body`. Não há
  entrada para credencial, header livre, servidor, `--dry-run` ou `--yes`.
  O description e as restrições de cada parâmetro e campo vão inteiros ao
  schema de entrada, inclusive um description escrito ao lado de um `$ref`
  (3.1). Valores e nomes de propriedade vão sem mudança; se um deles tem
  caractere invisível, a descrição da tool o mostra com escapes `\u`. Um
  `oneOf` ou `anyOf` com `discriminator` utilizável ganha, no fim da
  descrição, a propriedade e a variante que cada valor reconhecido indica
  (`Discriminator: property "petType"; "Cat" = Cat, "Dog" = Dog, "cat" = Cat,
  "dog" = Dog.`: as chaves do `mapping` e os nomes de componente); nada mais
  muda no schema.
- Corpo de formulário (`application/x-www-form-urlencoded`): `body` é um
  objeto com os campos, codificado pelo servidor como a CLI faz. Campo de
  senha (`format: password`, ou chamado `password` ou `client_secret`, sem
  diferenciar maiúsculas) não é entrada e é recusado se enviado; a descrição
  diz isso. O mesmo vale para a propriedade de senha de campo objeto enviado
  explodido (como `creds/password`), também quando declarada num ramo
  `allOf` do campo; a chave dela, em qualquer caixa e declarada ou não, sai
  também do `const`, `example`, `examples`, `default` e `enum` do campo no
  schema, inclusive dentro de ramos `allOf` (como um `$ref` com `const` ou
  `enum` ao lado, na 3.1); o ramo `anyOf`/`oneOf` do campo que a exige sai
  inteiro do schema, e, quando todo ramo a exige, com o campo obrigatório
  toda chamada é recusada, como abaixo. Campo cujo `const`, todo item
  do `enum`, todo ramo `anyOf`/`oneOf` ou um ramo `allOf` qualquer traz a senha também é
  campo de senha: se opcional, fica fora da tool, que envia sem ele e recusa
  a chamada que o traz. Se o campo de senha for obrigatório, a tool existe,
  mas toda chamada é recusada com o comando da CLI a rodar no lugar. Erro de
  validação que citaria uma senha do schema tem o motivo escondido, também
  quando ela vem de outra declaração do campo nos ramos `allOf`, `anyOf` ou
  `oneOf` do corpo.
- Exemplos: os exemplos da spec vão ao schema de entrada na palavra `examples`
  do JSON Schema (nunca `example`), só os valores: no máximo 3 por lugar, e um
  exemplo acima de 2.000 caracteres fica de fora, nunca cortado. Os do
  parâmetro ou do media type substituem os do schema na propriedade; um
  `externalValue` nunca vai à tool nem é buscado. Entradas de caminho de
  arquivo não têm exemplos; com campo de arquivo, a propriedade `body` em si
  também não, e os campos de texto mantêm os seus.
- GET, HEAD e OPTIONS são só leitura; DELETE, PUT e PATCH são destrutivos;
  POST não. DELETE vai sem perguntar: a proteção é a anotação no cliente.
- Mesma validação, credencial e envio do comando gerado. Login e logout valem
  na chamada seguinte; spec e apelidos são lidos ao iniciar. O erro numa
  união com `discriminator` nomeia a variante indicada e os campos dela que
  falharam, ou os valores reconhecidos; um `discriminator` que não dá para
  usar é ignorado, com aviso no resultado (ver
  [Comandos gerados](comandos-gerados.pt-BR.md)).
- Operação cujo `security` pede esquemas juntos recebe as credenciais de
  todos; com só parte delas, a tool devolve erro com os esquemas que faltam e
  o comando de login, antes do envio (não um 401 da API). O login no esquema
  que falta vale na chamada seguinte.
- Operação com `servers` (dela ou do caminho) em outra origem continua sendo
  tool, mas a descrição diz que a chamada é recusada, e a chamada devolve erro.
  A tool não tem entrada para o endereço: use o comando com `--server` ou
  registre a API com outro nome e esse endereço em `--server`. O mesmo vale
  para o item e os valores das variáveis de `servers`: as tools não têm
  entrada para eles e usam a escolha gravada no registro; para outra região ou
  ambiente, registre a API com outro nome e `--server-item`/`--server-var` e
  sirva esse nome.
- Upload: `--upload-dir PASTA` (repetível). Sem ele, as tools de upload
  recusam arquivo. Veja [Upload](upload.pt-BR.md).

Veja a [SPEC-004](specs/SPEC-004-servidor-mcp/spec.md).

## Detalhes

**Servidor MCP:** a mesma API registrada vira um servidor MCP local, pela
entrada e saída padrão, em que cada operação é uma tool. Um processo serve
uma API; para várias, uma entrada por API no cliente. Só API registrada
(não arquivo nem URL).

```bash
claude mcp add mealie -- gh openapi mcp mealie   # Claude Code
gh openapi mcp --help
```

A tool tem o nome do comando gerado (ou do apelido) com `_` no lugar de
espaço e hífen (`recipes list` vira `recipes_list`). Nome acima de 64
caracteres é encurtado de forma estável (55 caracteres, `_` e 8 dígitos do
sha256 do nome inteiro); o comando segue com o nome inteiro, e `show` e o
`--help` do comando mostram `Tool MCP: <nome>`. A entrada da tool tem uma
propriedade por parâmetro de path, query e header (menos `Accept`,
`Content-Type` e `Authorization`, que a OpenAPI manda ignorar; dois headers
que só diferem na caixa são uma propriedade), com o nome original
(`<in>_<nome>` quando ele se repete, é `body` ou tem caractere fora de
`[A-Za-z0-9_.-]`), e o corpo JSON em `body`, como objeto. Cada propriedade
`<in>_<nome>` informa só o seu parâmetro. Parâmetro de path
lista recebe um array, e objeto, um objeto JSON, enviados no `style`
declarado e com as propriedades na ordem recebida (veja
[Estilos de parâmetro de path](comandos-gerados.pt-BR.md#estilos-de-parâmetro-de-path)).
Parâmetro de query objeto também recebe um objeto JSON, enviado no `style`
declarado (veja
[Estilos de parâmetro de query](comandos-gerados.pt-BR.md#estilos-de-parâmetro-de-query));
objeto em header é recusado. Parâmetro de query com `allowEmptyValue` também
aceita `""` (e `[""]` quando é lista), qualquer que seja o tipo, e a descrição
diz `May be sent empty ("").`; `""` vai como `nome=`, e `null` e `[]` contam
como não informados. O `allowReserved` vale como no comando (veja
[`allowReserved` e `allowEmptyValue` em query](comandos-gerados.pt-BR.md#allowreserved-e-allowemptyvalue-em-query)). Não há entrada
para credencial, header livre, servidor, `--dry-run`, `--yes` nem para pular
a validação. GET, HEAD e OPTIONS são só leitura; DELETE, PUT e PATCH são
destrutivos; POST não. A chamada passa pela mesma validação, credencial e
envio do comando gerado, e DELETE vai sem perguntar (a proteção é a
anotação no cliente). O resultado traz `HTTP <status>` e o corpo da
resposta; status >= 400 vem como erro. Avisos (pattern não conferido,
discriminator ignorado, credencial não enviada) vêm no fim do resultado; para
esquema de segurança que a extensão não envia, o aviso só o nomeia e não
sugere argumento de tool para o segredo. Quando falta parte das credenciais
de um requisito de segurança, o resultado nomeia os esquemas que faltam e o
comando de login que a pessoa roda no terminal, sem o `-H` de exemplo; uma
variável só vale depois de reiniciar o servidor. Parâmetro de cookie não é
entrada de tool; um parâmetro de path, query ou header com o mesmo nome
mantém a propriedade, e o cookie não é enviado. Na CLI, `-p nome=valor` vai
ao parâmetro de path, query ou header com o mesmo nome quando ele é um só, e
o cookie vai por `-H "Cookie: nome=..."`. A credencial vem do login
ou da variável, com as regras acima; login e logout valem na chamada
seguinte, sem reiniciar. Spec e apelidos são lidos ao iniciar.

Operação deprecated continua sendo tool: a descrição traz `Deprecated` depois de
`METHOD /path`, parâmetro deprecated tem `deprecated: true` no schema de
entrada, e o resultado de toda requisição enviada termina com
`warning: deprecated operation: METHOD /path` (isso não transforma o resultado
em erro). Os links de `externalDocs` não vão para as tools.

`mcp` é comando da extensão e não pode ser nome de API registrada; um
registro antigo com esse nome segue em `list`, `show`, `call` e `api`, perde
os comandos gerados (a extensão avisa para renomear) e pode ser servido com
`gh openapi mcp mcp`.
