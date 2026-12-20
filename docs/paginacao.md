# Pagination

**English** · [Português](paginacao.pt-BR.md)

An operation is pageable when it is a GET and the spec says where the next page
is (a `next` field in the object, or the `Link` header) and where the items
are. The command help and `show` print `Pageable: yes` or `Pageable: no`.
Pages are fetched only when requested:

```bash
gh openapi mealie recipes list --per-page 50 --paginate | jq length
gh openapi mealie recipes list --paginate --max-pages 5 --max-items 200
gh openapi call mealie "GET /api/recipes" -p perPage=50 --paginate
```

- The output is a JSON list with only the items; the summary (pages, items,
  reason for stopping) goes to stderr.
- Limits in the CLI: 100 pages and 10,000 items (`--max-pages`, `--max-items`).
  In the MCP tool: 20 pages, 1,000 items and 256 KiB, fixed. Reaching a limit is
  not an error: the summary says how to continue.
- A next-page link outside the API's origin stops the fetch with an error.
- On a non-pageable operation, `--paginate` is refused without sending.
- Every request has a 30 s timeout and a 10 MiB response limit.

See the [README](../README.md) and [SPEC-005](specs/SPEC-005-paginacao/spec.md).
