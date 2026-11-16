.PHONY: build test vet install
build:
	go build -o gh-openapi .
test:
	go test ./...
vet:
	go vet ./...
# instala a extensão local no gh (rode 'gh extension remove openapi' antes para reinstalar)
install: build
	gh extension install .
