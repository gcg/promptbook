BINARY := promptbook
PKG := ./cmd/promptbook
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -ldflags "-X main.version=$(VERSION)"

.PHONY: help build install test vet check fmt tidy outdated update clean

help: ## Show available targets
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-10s\033[0m %s\n", $$1, $$2}'

build: ## Build binary to bin/promptbook
	go build $(LDFLAGS) -o bin/$(BINARY) $(PKG)

install: ## Install promptbook into GOBIN/GOPATH/bin
	go install $(LDFLAGS) $(PKG)

test: ## Run tests with race detector
	go test -race -count=1 ./...

vet: ## Run go vet
	go vet ./...

check: vet test build ## Run vet, tests, and build

fmt: ## Format Go source files
	gofmt -s -w .

tidy: ## Tidy go.mod and go.sum
	go mod tidy

outdated: ## List direct dependencies with newer versions available
	@go list -u -m -f '{{if and (not .Indirect) .Update}}{{.Path}}: {{.Version}} -> {{.Update.Version}}{{end}}' all | grep . || echo "All direct dependencies are up to date."

update: ## Update dependencies and tidy go.mod
	go get -u ./...
	go mod tidy

clean: ## Remove build artifacts
	rm -rf bin
