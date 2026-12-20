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

Veja o [README](../README.pt-BR.md) e a [SPEC-005](specs/SPEC-005-paginacao/spec.md).
