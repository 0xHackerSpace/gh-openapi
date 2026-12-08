.PHONY: build test vet install e2e
build:
	go build -o gh-openapi .
test:
	go test ./...
vet:
	go vet ./...
# instala a extensão local no gh (rode 'gh extension remove openapi' antes para reinstalar)
install: build
	gh extension install .
# testes contra um Mealie de teste: exige MEALIE_URL e MEALIE_TOKEN
e2e:
	go test -v -count=1 -tags e2e ./e2e
