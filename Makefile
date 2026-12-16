.PHONY: build test vet install e2e changelog
build:
	go build -o gh-openapi .
test:
	go test ./...
vet:
	go vet ./...
# instala a extensão local no gh (rode 'gh extension remove openapi' antes para reinstalar)
install: build
	gh extension install .
# testes contra um Mealie e um Gitea de teste: exigem MEALIE_URL e MEALIE_TOKEN
# (scripts/mealie-ci.sh) e GITEA_URL e GITEA_TOKEN (scripts/gitea-ci.sh)
e2e:
	go test -v -count=1 -tags e2e ./e2e
# gera o CHANGELOG.md a partir dos commits (Conventional Commits); exige o git-cliff
changelog:
	git cliff -o CHANGELOG.md
