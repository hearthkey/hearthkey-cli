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

# go install would name the binary after the module (hearthkey-cli), so build
# straight into the Go bin directory under the names people type.
GOBIN_DIR := $(or $(shell go env GOBIN),$(shell go env GOPATH)/bin)

.PHONY: install
install: ## Install hearthkey and hk into $$GOBIN (or $$GOPATH/bin)
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o "$(GOBIN_DIR)/hearthkey" .
	ln -sf hearthkey "$(GOBIN_DIR)/hk"
	@rm -f "$(GOBIN_DIR)/hearthkey-cli"
	@echo "installed $(GOBIN_DIR)/hearthkey and $(GOBIN_DIR)/hk"

.PHONY: test
test: ## Run tests
	go test ./...

.PHONY: lint
lint: ## go vet, plus golangci-lint if installed
	go vet ./...
	@if command -v golangci-lint >/dev/null; then golangci-lint run ./...; else echo "golangci-lint not installed; skipped"; fi

.PHONY: fmt
fmt: ## gofmt
	gofmt -w .

.PHONY: tidy
tidy: ## go mod tidy
	go mod tidy

IMAGE ?= src.rnda.dev/hearthkey/hearthkey-cli

.PHONY: image
image: ## Build the CLI image (a static /hk on scratch)
	docker build --build-arg VERSION=$(VERSION) --build-arg COMMIT=$(COMMIT) --build-arg DATE=$(DATE) -t $(IMAGE):$(VERSION) -t $(IMAGE):latest .

.PHONY: snapshot
snapshot: ## Local goreleaser build without publishing
	goreleaser release --snapshot --clean

.PHONY: clean
clean: ## Remove build outputs
	rm -rf bin dist
