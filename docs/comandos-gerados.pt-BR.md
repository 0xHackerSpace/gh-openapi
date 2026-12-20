# Comandos gerados e apelidos

[English](comandos-gerados.md) · **Português**

Cada operação de uma API registrada vira um comando, montado em tempo de
execução a partir da spec gravada (nenhum código é gerado). O nome são as
palavras do caminho, sem o prefixo comum a todos, mais um verbo: `list`,
`get`, `create`, `update`, `patch`, `delete` e `bulk-<verbo>`. Colisões
recebem `-by-<parâmetro>` e, se preciso, um sufixo numérico.

```bash
gh openapi mealie --help                         # recursos
gh openapi mealie recipes --help                 # comandos do recurso
gh openapi mealie recipes list --per-page 10     # GET /api/recipes?perPage=10
gh openapi mealie recipes create --name Bolo
gh openapi mealie recipes delete --slug bolo     # pergunta; --yes pula
```

- Parâmetros de path, query e header viram flags em minúsculas com hífen
  (`perPage` vira `--per-page`); campos escalares de primeiro nível do corpo
  JSON também, menos os `readOnly`. O resto vai por `-p nome=valor`,
  `-f chave=valor` ou `--input`.
- O `--help` do comando mostra, para cada flag, o tipo, `required`, as
  restrições em forma curta e a primeira linha do description (cortada em 80
  caracteres); veja [Schemas de components](schemas.pt-BR.md).
- Antes de enviar (também em `--dry-run`), parâmetros e corpo são validados
  contra o schema da operação; se algo não confere, nada é enviado.
- DELETE pergunta no terminal; `--yes` pula e é obrigatório sem terminal.
- `show` de uma API registrada mostra o comando gerado.

## Apelidos

O arquivo opcional `<config do gh>/openapi/apis/<api>.aliases` dá outro nome a
uma operação, e esse nome substitui o gerado:

```
# <apelido> = <operationId | METHOD /path>
receitas listar = GET /api/recipes
receitas nova = create_one_api_recipes_post
```

Palavras só com letras minúsculas, dígitos e hífen. Entrada inválida é
recusada com o número da linha e a operação fica com o nome gerado.

Veja o [README](../README.pt-BR.md) e a [SPEC-002](specs/SPEC-002-comandos-gerados/spec.md).
