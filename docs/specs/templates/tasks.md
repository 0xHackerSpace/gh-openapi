---
spec: SPEC-NNN
criado_em: <YYYY-MM-DD>
atualizado_em: <YYYY-MM-DD>
---

# Tarefas — SPEC-NNN

Passos executáveis derivados do `plan.md`, em ordem de execução. Cada
tarefa é pequena o bastante para ser concluída e verificada isoladamente.

## Convenções

- `[ ]` pendente · `[x]` concluída · `[~]` em andamento · `[!]` bloqueada
- Toda tarefa referencia o(s) critério(s) que ajuda a satisfazer
- Tarefa bloqueada declara o que a desbloqueia

## Tarefas

- [ ] **T01** — <ação concreta> · _(SPEC-NNN-01, SPEC-NNN-02)_
- [ ] **T02** — <ação concreta> · _(SPEC-NNN-03)_
- [ ] **T03** — <ação concreta> · _(SPEC-NNN-04)_

## Verificação final

Executada após a última tarefa, antes de declarar a spec implementada:

- [ ] Todo critério de aceitação da spec foi exercitado
- [ ] `status` e `verificacao` da spec atualizados para o valor real
- [ ] `implementado_por` lista os arquivos que de fato a realizam
- [ ] Seção "Notas de estado" da spec preenchida com o que foi e o que
      não foi exercitado
- [ ] Índice de `docs/specs/README.md` atualizado
