# Paginação

[English](paginacao.md) · **Português**

Uma operação é paginável quando é GET e a spec diz onde está a próxima página
(campo `next` no objeto ou header `Link`) e onde estão os itens. A ajuda do
comando e `show` dizem `Paginável: sim` ou `não`. A busca só acontece quando
pedida:

```bash
gh openapi mealie recipes list --per-page 50 --paginate | jq length
gh openapi mealie recipes list --paginate --max-pages 5 --max-items 200
gh openapi call mealie "GET /api/recipes" -p perPage=50 --paginate
```

- A saída é uma lista JSON só com os itens; o resumo (páginas, itens, motivo
  de parada) vai para o stderr.
- Tetos na CLI: 100 páginas e 10.000 itens (`--max-pages`, `--max-items`). Na
  tool MCP: 20 páginas, 1.000 itens e 256 KiB, fixos. Atingir um teto não é
  erro: o resumo diz como continuar.
- Link de próxima página fora da origem da API encerra a busca com erro.
- Em operação não paginável, `--paginate` é recusado sem enviar.
- Toda requisição tem tempo máximo de 30 s e resposta máxima de 10 MiB.

Detalhes abaixo; veja também a [SPEC-005](specs/SPEC-005-paginacao/spec.md).

## Detalhes

**Todas as páginas:** uma operação é paginável quando é GET e a resposta de
sucesso da spec diz onde está a próxima página (um campo `next` no objeto,
como no Mealie e no NetBox, ou o header `Link` declarado, como no GitHub) e
onde estão os itens (a própria lista, ou a única propriedade lista do
objeto: `items`, `results`). A ajuda do comando, `show` e a descrição da tool
dizem `Paginável: sim` ou `não`. A busca só acontece quando pedida:

```bash
gh openapi mealie recipes list --per-page 50 --paginate | jq length
gh openapi mealie recipes list --paginate --max-pages 5 --max-items 200
gh openapi call mealie "GET /api/recipes" -p perPage=50 --paginate
```

`--paginate` (e, no MCP, a entrada `paginate: true` das tools pagináveis)
faz a primeira requisição como sem a flag, com os mesmos parâmetros e
validação, e segue o endereço que a API indicar (`next` ou `Link
rel="next"`) até ela não indicar outra página ou mandar uma página vazia.
Link relativo vale a partir do endereço da página; se começa com `/` e é só
o fim do caminho pedido (o Mealie manda `/recipes?page=2` para
`/api/recipes`), ganha o prefixo que falta, sem mudar a origem. A saída é
uma lista JSON só com os itens, na ordem recebida (o envelope, como `total`
e `page`, sai); o resumo (páginas, itens, motivo de parada e, quando há,
como continuar) vai para o stderr na CLI e vem antes da lista no resultado
da tool. Em operação não paginável, `--paginate` é recusado sem enviar;
`--dry-run --paginate` mostra só a primeira requisição. Se um parâmetro ou
campo da operação já se chama `paginate`, `max-pages` ou `max-items`, ele
fica com a flag e a paginação usa `--openapi-<nome>` (na tool,
`openapi_paginate`).

Tetos: na CLI, 100 páginas e 10.000 itens por busca (`--max-pages`,
`--max-items`, só com `--paginate`); na tool, 20 páginas, 1.000 itens e
256 KiB de lista, fixos. Atingir um teto não é erro: o resumo diz o endereço
para continuar (e, quando o corte caiu no meio de uma página, quantos itens
dela descartar). Cada página vai à mesma origem com as mesmas regras de
credencial, redirect e token do `gh`; um link de próxima página fora da
origem da API (outro host, outra porta, `https` para `http`), com usuário e
senha ou com outro esquema para a busca com erro, sem pedir nada lá, e a
mensagem traz só a origem. Página indicada de novo é erro. Falha numa página
depois da primeira para a busca: a saída traz os itens já obtidos e o erro
diz a página e o motivo (código de saída diferente de zero; na tool,
resultado de erro). Falha na primeira página sai como sem `--paginate`. A
CLI guarda a lista em memória: no pior caso, 100 páginas de até 10 MiB.

**Tempo e tamanho:** toda requisição à API (comando gerado, `call`, tool,
paginada ou não) tem tempo máximo de 30 s (upload com arquivo: regra
própria, abaixo) e toda resposta, teto de 10 MiB lidos; acima, a chamada
falha com o limite no erro, e nada é reenviado. Na tool, o corpo de uma
resposta sem paginar acima de 256 KiB vira erro com o status e o tamanho
(a requisição foi enviada; use filtros ou página menor).
Cancelar a chamada no cliente MCP, ou fechar a conexão, interrompe a
requisição em andamento e nenhuma página seguinte é pedida; Ctrl-C faz o
mesmo na CLI.
