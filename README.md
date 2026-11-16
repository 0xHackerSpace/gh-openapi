# gh-openapi

Extensão do [GitHub CLI](https://cli.github.com) (`gh`), escrita em Go com
[go-gh](https://github.com/cli/go-gh).

## Desenvolvimento

```bash
make build     # compila ./gh-openapi
make test      # go test ./...
make install   # instala a extensão local: gh extension install .
gh openapi help
```

Estrutura:

- `main.go` — ponto de entrada, só repassa os argumentos
- `cmd/` — comandos da extensão (testáveis sem subir o processo)
- `.github/workflows/ci.yml` — vet e testes em PR e na `main`
- `.github/workflows/release.yml` — a cada tag `v*`, publica binários
  pré-compilados (`cli/gh-extension-precompile`)

## Release

```bash
git tag v0.1.0 && git push origin v0.1.0
```

Depois, qualquer pessoa instala com `gh extension install IanOliv/gh-openapi`.
