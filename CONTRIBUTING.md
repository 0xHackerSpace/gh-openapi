# Contribuindo

Obrigado por querer contribuir. Este projeto segue o
[Código de Conduta](CODE_OF_CONDUCT.md). Vulnerabilidades: veja
[SECURITY.md](SECURITY.md), não abra issue pública.

## Ambiente

Precisa de Go (a versão está no `go.mod`) e do [GitHub CLI](https://cli.github.com).

```bash
make build    # compila ./gh-openapi
make test     # go test ./...
make vet      # go vet ./...
make install  # instala a extensão local no gh
make e2e      # contra Mealie e Gitea de teste (veja o Makefile)
```

O `make e2e` exige `MEALIE_URL`, `MEALIE_TOKEN`, `GITEA_URL` e `GITEA_TOKEN`
(`scripts/mealie-ci.sh` e `scripts/gitea-ci.sh` preparam os alvos); o CI roda
isso sozinho. Sem esses alvos, `make vet test` basta para um PR.

## Fluxo

1. Abra uma issue (bug ou funcionalidade) antes de uma mudança grande.
2. Crie uma branch a partir da `main` e faça mudanças pequenas e focadas.
3. Rode `make vet test` e acrescente testes para o que mudou.
4. Abra o PR contra a `main` preenchendo o template. O CI precisa passar.

## Especificações

Mudança de comportamento passa por uma especificação em
[`docs/specs/`](docs/specs/README.md): especificar, planejar e só então
implementar. Mudou o comportamento de algo já especificado? Altere a spec
existente no mesmo PR. Correção de bug e de documentação não precisam de spec.

## Commits

[Conventional Commits](https://www.conventionalcommits.org/pt-br/), em
português, como no histórico: `feat(SPEC-008): login pelo navegador`,
`fix(call): enviar token do gh só por https`, `docs: ...`, `test: ...`,
`ci: ...`. O `CHANGELOG.md` é gerado a partir deles (`make changelog`, exige
o [git-cliff](https://git-cliff.org)).

## Licença

Ao contribuir, você concorda que sua contribuição fica sob a
[MPL-2.0](LICENSE).
