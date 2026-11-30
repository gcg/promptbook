.PHONY: build test vet

build:
	go build -o bin/promptbook ./cmd/promptbook

test:
	go test -race ./...

vet:
	go vet ./...
