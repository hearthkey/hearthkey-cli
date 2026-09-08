SHELL := /bin/bash
.DEFAULT_GOAL := help

MODULE  := github.com/hearthkey/hearthkey-cli
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w -X $(MODULE)/internal/version.Version=$(VERSION) -X $(MODULE)/internal/version.Commit=$(COMMIT) -X $(MODULE)/internal/version.Date=$(DATE)

.PHONY: help
help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-12s\033[0m %s\n", $$1, $$2}'

.PHONY: build
build: ## Build bin/hearthkey and the bin/hk alias
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/hearthkey .
	ln -sf hearthkey bin/hk

.PHONY: install
install: ## Install hearthkey and hk into $$GOPATH/bin
	go install -trimpath -ldflags "$(LDFLAGS)" .
	ln -sf "$$(go env GOPATH)/bin/hearthkey" "$$(go env GOPATH)/bin/hk"

.PHONY: test
test: ## Run tests
	go test ./...

.PHONY: lint
lint: ## go vet, plus golangci-lint if installed
	go vet ./...
	@command -v golangci-lint >/dev/null && golangci-lint run ./... || echo "golangci-lint not installed; skipped"

.PHONY: fmt
fmt: ## gofmt
	gofmt -w .

.PHONY: tidy
tidy: ## go mod tidy
	go mod tidy

.PHONY: snapshot
snapshot: ## Local goreleaser build without publishing
	goreleaser release --snapshot --clean

.PHONY: clean
clean: ## Remove build outputs
	rm -rf bin dist
