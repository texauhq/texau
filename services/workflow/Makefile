# Texau V3 Workflows Makefile

.PHONY: help build run test services stop clean lint fmt mocks coverage test-coverage

# Path to golangci-lint
GOLANGCI_LINT := $(shell which golangci-lint)
ifeq ($(GOLANGCI_LINT),)
GOLANGCI_LINT := $(shell go env GOPATH)/bin/golangci-lint
endif
ifeq ($(wildcard $(GOLANGCI_LINT)),)
GOLANGCI_LINT := ~/go/bin/golangci-lint
endif

# Default target
help: ## Show available commands
	@echo 'Usage: make [target]'
	@echo 'Targets:'
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z_-]+:.*?## / {printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

# Core commands
build: ## Build the application
	go build -o bin/main .

run: ## Run app locally (start services first)
	go run main.go

test: ## Run tests
	go test -v ./...

lint: ## Run linter
	$(GOLANGCI_LINT) run --timeout=5m ./...

fmt: ## Format code
	go fmt ./...

mocks: ## Generate mocks using mockery
	mockery

coverage: ## Run tests with coverage and generate HTML report
	go test -v -coverprofile=coverage.out -covermode=atomic ./...
	go tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report generated: coverage.html"
	@go tool cover -func=coverage.out | grep total | awk '{print "Total Coverage: " $$3}'

test-coverage: ## Run tests and show coverage summary with total
	go test -v -coverprofile=coverage.out -covermode=atomic ./...
	@go tool cover -func=coverage.out
	@echo ""
	@go tool cover -func=coverage.out | grep total | awk '{print "================================\nTotal Coverage: " $$3 "\n================================"}'

# Docker services
COMPOSE := docker compose -f ../../docker-compose.yml

services: ## Start external services (PostgreSQL + migrations, Redis, RabbitMQ) from the root compose file
	$(COMPOSE) up -d --wait postgres migrate redis rabbitmq
	@echo "⏳ Waiting for services..."
	@echo "✅ Services ready! Run: make run"

stop: ## Stop all services
	$(COMPOSE) down

# Testing
test-connections: ## Test service connections
	@echo "Testing connections..."
	@$(COMPOSE) exec -T postgres sh -c 'pg_isready -U "$$POSTGRES_USER"' && echo "✅ PostgreSQL" || echo "❌ PostgreSQL"
	@$(COMPOSE) exec -T redis sh -c 'redis-cli -a "$$REDIS_PASSWORD" --no-auth-warning ping' && echo "✅ Redis" || echo "❌ Redis"
	@$(COMPOSE) exec -T rabbitmq rabbitmqctl status > /dev/null && echo "✅ RabbitMQ" || echo "❌ RabbitMQ"

status: ## Check service status
	@$(COMPOSE) ps

# Cleanup
clean: ## Clean build artifacts and Docker
	rm -rf bin/
	$(COMPOSE) down -v