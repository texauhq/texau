.PHONY: help build run test clean docker-build docker-run lint fmt install-tools

# Path to golangci-lint
GOLANGCI_LINT := $(shell go env GOPATH)/bin/golangci-lint
ifeq ($(wildcard $(GOLANGCI_LINT)),)
GOLANGCI_LINT := ~/go/bin/golangci-lint
endif

help: ## Show this help message
	@echo 'Usage: make [target]'
	@echo ''
	@echo 'Available targets:'
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z_-]+:.*?## / {printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

build: ## Build the application
	go build -o bin/backend .

run: ## Run the application
	go run .

test: ## Run tests
	go test -v -race -coverprofile=coverage.out ./...

coverage: test ## Show test coverage
	go tool cover -html=coverage.out

clean: ## Clean build artifacts
	rm -rf bin/
	rm -f coverage.out

lint: ## Run linter
	$(GOLANGCI_LINT) run --timeout=5m --out-format=colored-line-number

fmt: ## Format code
	go fmt ./...
	goimports -w .

docker-build: ## Build Docker image (context must be the repo root for go.mod replace paths)
	cd ../.. && docker build -f services/backend/Dockerfile -t texau-backend:latest .

docker-run: ## Run Docker container
	docker run -p 8080:8080 --env-file .env texau-backend:latest

dev: ## Run with hot reload (requires air)
	air

install-tools: ## Install development tools
	go install github.com/cosmtrek/air@latest
	go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
	go install golang.org/x/tools/cmd/goimports@latest
