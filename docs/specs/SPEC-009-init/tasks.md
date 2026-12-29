---
spec: SPEC-009
criado_em: 2026-12-20
atualizado_em: 2026-12-20
---

# Tarefas — SPEC-009

## Convenções

- `[ ]` pendente · `[x]` concluída · `[~]` em andamento · `[!]` bloqueada
- Toda tarefa referencia o(s) critério(s) que ajuda a satisfazer

## Tarefas

- [x] **T01** — Extrair `registry.CheckServer` (hoje `spec.CheckServer`, #68) e reservar `init` em `ValidNewName` · _(SPEC-009-08, SPEC-009-15)_
- [x] **T02** — `cmd/init.go`: template, flags, recusa sem `--force`, escrita atômica · _(SPEC-009-01 a 12, 14)_
- [x] **T03** — Despacho e ajuda geral em `cmd/cmd.go` · _(SPEC-009-13)_
- [x] **T04** — Testes em `cmd/init_test.go` · _(SPEC-009-01 a 15)_
- [x] **T05** — Guia `docs/criar-spec.md` (e `.pt-BR`), índices, README e referência · _(SPEC-009-12, SPEC-009-13)_
- [x] **T06** — Schema `Item` de exemplo e `--component` em `cmd/init.go` · _(SPEC-009-16 a 20)_
- [x] **T07** — Testes dos components em `cmd/init_test.go` · _(SPEC-009-16 a 20)_
- [x] **T08** — Docs: `criar-spec` (en e pt-BR), `referencia` (en e pt-BR) · _(SPEC-009-16, SPEC-009-17)_

## Verificação final

- [x] Todo critério de aceitação da spec foi exercitado
- [x] `status` e `verificacao` da spec atualizados para o valor real
- [x] `implementado_por` lista os arquivos que de fato a realizam
- [x] Seção "Notas de estado" da spec preenchida
- [x] Índice de `docs/specs/README.md` atualizado
