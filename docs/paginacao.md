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

Details below; see also [SPEC-005](specs/SPEC-005-paginacao/spec.md).

## Details

**All pages:** an operation is pageable when it is a GET and the spec's
success response says where the next page is (a `next` field in the object, as
in Mealie and NetBox, or the declared `Link` header, as in GitHub) and where
the items are (the list itself, or the only list property of the object:
`items`, `results`). The command help, `show` and the tool description say
`Pageable: yes` or `Pageable: no`. The fetch only happens when asked:

```bash
gh openapi mealie recipes list --per-page 50 --paginate | jq length
gh openapi mealie recipes list --paginate --max-pages 5 --max-items 200
gh openapi call mealie "GET /api/recipes" -p perPage=50 --paginate
```

`--paginate` (and, in MCP, the `paginate: true` input of pageable tools)
makes the first request as it would be without the flag, with the same
parameters and validation, and follows the URL the API indicates (`next`
or `Link rel="next"`) until it indicates no other page or sends an empty page.
A relative link is resolved from the page's URL; if it starts with `/` and
is only the tail of the requested path (Mealie sends `/recipes?page=2` for
`/api/recipes`), it gets the missing prefix, without changing the origin. The
output is a JSON list with only the items, in the order received (the
envelope, such as `total` and `page`, is dropped); the summary (pages, items,
stop reason and, when there is one, how to continue) goes to stderr in the CLI
and comes before the list in the tool result. On a non-pageable operation,
`--paginate` is refused without sending; `--dry-run --paginate` shows only the
first request. If a parameter or field of the operation is already called
`paginate`, `max-pages` or `max-items`, it keeps the flag and pagination uses
`--openapi-<name>` (in the tool, `openapi_paginate`).

Limits: in the CLI, 100 pages and 10,000 items per fetch (`--max-pages`,
`--max-items`, only works with `--paginate`); in the tool, 20 pages, 1,000 items and
256 KiB of list, fixed. Reaching a limit is not an error: the summary gives the
URL to continue (and, when the cut fell in the middle of a page, how many
items of it to discard). Each page goes to the same origin with the same
credential, redirect and `gh` token rules; a next-page link outside the API's
origin (another host, another port, `https` to `http`), with a user and
password, or with another scheme stops the fetch with an error, without asking
anything there, and the message carries only the origin. A page indicated
again is an error. A failure on a page after the first stops the fetch: the
output carries the items already obtained and the error says the page and the
reason (nonzero exit code; in the tool, an error result). A failure on the
first page comes out as without `--paginate`. The CLI keeps the list in
memory: in the worst case, 100 pages of up to 10 MiB.

**Time and size:** every request to the API (generated command, `call`, tool,
paginated or not) times out after 30 s (upload with a file: its own
rule, below) and reads at most 10 MiB of response; above that, the call
fails with the limit in the error, and nothing is resent. In the tool, the
body of a non-paginated response above 256 KiB becomes an error with the
status and the size (the request was sent; use filters or a smaller page).
Canceling the call in the MCP client, or closing the connection, interrupts
the request in progress and no following page is requested; Ctrl-C does the
same in the CLI.
