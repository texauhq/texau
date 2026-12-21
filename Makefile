# Texau V3 Workflows - Root Makefile
# This Makefile provides commands for running operations across all services

.PHONY: help up rebuild upgrade restore dev down logs ps reset lint lint-backend lint-workflow lint-web test test-all test-web test-catalog e2e-oss clean fmt fmt-all \
	build-web web-install web-dev build-mcp dist-mcp test-mcp-e2e check-mcp-skills test-mcp-coverage rotate-keys

# Default target
.DEFAULT_GOAL := help

# Colors for output
GREEN  := \033[0;32m
YELLOW := \033[0;33m
RED    := \033[0;31m
BLUE   := \033[0;34m
NC     := \033[0m # No Color

# Path to golangci-lint
GOLANGCI_LINT := $(shell go env GOPATH)/bin/golangci-lint
ifeq ($(wildcard $(GOLANGCI_LINT)),)
GOLANGCI_LINT := ~/go/bin/golangci-lint
endif

## help: Display this help message
help:
	@echo "$(BLUE)Texau V3 Workflows - Root Makefile$(NC)"
	@echo ""
	@echo "$(GREEN)Available targets:$(NC)"
	@grep -E '^## ' $(MAKEFILE_LIST) | sed 's/^## /  /' | sort
	@echo ""

##@ Run the app

## up: Start everything in Docker (web app, backend, workflow, infra); builds only when the code or URLs changed. Only Docker needed
up:
	@sh scripts/up.sh

## rebuild: Like up, but always rebuild the images
rebuild:
	@sh scripts/up.sh --build

## upgrade: Upgrade to the latest release (make upgrade v=v0.2.3 for a given one). Backs up the database first
upgrade:
	@bash scripts/upgrade.sh "$(v)"

## restore: Restore the database from a backup (make restore f=backups/<file>.dump). Drops the database; apps stay stopped
restore:
	@bash scripts/restore.sh "$(f)"

## dev: Infra in Docker plus backend, workflow and web (hot reload) on this machine. Needs Go, Node 22, pnpm
dev:
	@scripts/dev.sh

## down: Stop all containers (data is kept)
down:
	@docker compose down

## logs: Follow container logs (one service: make logs s=backend)
logs:
	@docker compose logs -f --tail=100 $(s)

## ps: Show container status
ps:
	@docker compose ps

## reset: Stop containers and delete all data volumes (DESTRUCTIVE)
reset: infra-reset

##@ Linting

## lint: Run linters across all services (web app: make lint-web)
lint: lint-backend lint-workflow
	@echo "$(GREEN)All services linted successfully!$(NC)"

## lint-backend: Run linter for backend service
lint-backend:
	@echo "$(BLUE)Linting backend service...$(NC)"
	@cd services/backend && $(GOLANGCI_LINT) run --timeout=5m --out-format=colored-line-number 2>&1 || true

## lint-workflow: Run linter for workflow service
lint-workflow:
	@echo "$(BLUE)Linting workflow service...$(NC)"
	@cd services/workflow && $(GOLANGCI_LINT) run --timeout=5m --out-format=colored-line-number 2>&1 || true

## lint-web: Run the web app linters (biome/ultracite; not yet clean, so not part of lint)
lint-web: web-install
	@echo "$(BLUE)Linting web app...$(NC)"
	@cd web && pnpm lint

## lint-fix: Run linter with auto-fix across all services
lint-fix:
	@echo "$(BLUE)Running linter with auto-fix...$(NC)"
	@cd services/backend && $(GOLANGCI_LINT) run --fix 2>&1 || true
	@cd services/workflow && $(GOLANGCI_LINT) run --fix 2>&1 || true
	@echo "$(GREEN)Lint fixes applied!$(NC)"

##@ Formatting

## fmt: Format code across all services
fmt: fmt-backend fmt-workflow
	@echo "$(GREEN)All services formatted!$(NC)"

## fmt-backend: Format backend service code
fmt-backend:
	@echo "$(BLUE)Formatting backend service...$(NC)"
	@cd services/backend && go fmt ./...
	@cd services/backend && goimports -w . 2>/dev/null || true

## fmt-workflow: Format workflow service code
fmt-workflow:
	@echo "$(BLUE)Formatting workflow service...$(NC)"
	@cd services/workflow && go fmt ./...
	@cd services/workflow && goimports -w . 2>/dev/null || true

##@ Testing

## test: Run tests across all services and the web app
test: test-backend test-workflow test-web
	@echo "$(GREEN)All tests passed!$(NC)"

## test-backend: Run tests for backend service
test-backend:
	@echo "$(BLUE)Testing backend service...$(NC)"
	@cd services/backend && $(MAKE) test

## test-workflow: Run tests for workflow service
test-workflow:
	@echo "$(BLUE)Testing workflow service...$(NC)"
	@cd services/workflow && $(MAKE) test

## test-web: Typecheck and run the web app unit tests (vitest)
test-web: web-install
	@echo "$(BLUE)Testing web app...$(NC)"
	@cd web/apps/app && ./node_modules/.bin/tsc --noEmit --emitDeclarationOnly false
	@cd web && pnpm --filter app test

## test-mcp-e2e: Run the texau-mcp end-to-end tests (real binary over stdio against an in-memory API)
test-mcp-e2e:
	@echo "$(BLUE)Running texau-mcp end-to-end tests...$(NC)"
	@cd services/backend && go test -tags e2e ./cmd/texau-mcp/ -count=1

## check-mcp-skills: Validate docs/public/mcp-skills against registered texau-mcp tools and env vars
check-mcp-skills:
	@bash scripts/check-mcp-skills.sh

## test-catalog: Check the offline catalog contract
test-catalog:
	@echo "$(BLUE)Running Tier-1 offline catalog tests...$(NC)"
	@go -C services/backend test -count=1 -run 'TestTemplateCatalog|TestActionCatalog' ./data/

## e2e-oss: Playwright suite against a running stack (make up first; local sign-in, http://localhost:3000)
e2e-oss: web-install
	@cd web && pnpm --filter app e2e:oss

##@ Build

## build: Build all services and the web app
build: build-backend build-workflow build-web
	@echo "$(GREEN)All services built successfully!$(NC)"

## build-backend: Build backend service
build-backend:
	@echo "$(BLUE)Building backend service...$(NC)"
	@cd services/backend && $(MAKE) build

## build-workflow: Build workflow service
build-workflow:
	@echo "$(BLUE)Building workflow service...$(NC)"
	@cd services/workflow && $(MAKE) build

## build-mcp: Build the texau-mcp agent bridge (preview, self-host) into services/backend/bin/texau-mcp
build-mcp:
	@echo "$(BLUE)Building texau-mcp...$(NC)"
	@cd services/backend && go build -o bin/texau-mcp ./cmd/texau-mcp
	@echo "$(GREEN)Built services/backend/bin/texau-mcp$(NC)"

## test-mcp-coverage: Coverage of mcpbridge and the texau-mcp binary (unit + e2e merged); prints uncovered functions
test-mcp-coverage:
	@sh scripts/mcp-coverage.sh $(COVER_OUT)

## dist-mcp: Cross-build static texau-mcp release binaries, archives and checksums into dist/ (VERSION=x.y.z optional)
dist-mcp:
	@sh scripts/dist-mcp.sh "$(VERSION)"

## build-web: Production build of the web app (oss edition; localhost URLs unless NEXT_PUBLIC_* are set)
build-web: web-install
	@echo "$(BLUE)Building web app...$(NC)"
	@cd web/apps/app && \
	  NEXT_PUBLIC_TEXAU_EDITION=$${NEXT_PUBLIC_TEXAU_EDITION:-oss} \
	  NEXT_PUBLIC_APP_URL=$${NEXT_PUBLIC_APP_URL:-http://localhost:3000} \
	  NEXT_PUBLIC_API_URL=$${NEXT_PUBLIC_API_URL:-http://localhost:8080/api/v1} \
	  ./node_modules/.bin/next build

##@ Web app (web/)

## web-install: Install web app dependencies (pnpm via corepack)
web-install:
	@command -v pnpm >/dev/null 2>&1 || { echo "$(RED)pnpm not found. Run: corepack enable (Node 22). Go-only targets: test-backend, test-workflow.$(NC)"; exit 1; }
	@cd web && pnpm install --frozen-lockfile --prefer-offline

## web-dev: Run only the web dev server, against a backend on :8080
web-dev: web-install
	@cd web/apps/app && \
	  NEXT_PUBLIC_TEXAU_EDITION=$${NEXT_PUBLIC_TEXAU_EDITION:-oss} \
	  NEXT_PUBLIC_APP_URL=http://localhost:3000 \
	  NEXT_PUBLIC_API_URL=http://localhost:8080/api/v1 \
	  ./node_modules/.bin/next dev --turbopack -p 3000

##@ Cleanup

## clean: Clean build artifacts across all services
clean: clean-backend clean-workflow
	@echo "$(GREEN)All services cleaned!$(NC)"

## clean-backend: Clean backend service artifacts
clean-backend:
	@echo "$(BLUE)Cleaning backend service...$(NC)"
	@cd services/backend && $(MAKE) clean

## clean-workflow: Clean workflow service artifacts
clean-workflow:
	@echo "$(BLUE)Cleaning workflow service...$(NC)"
	@cd services/workflow && $(MAKE) clean

##@ Pre-Commit & Quality

## pre-commit: Run fmt + lint + test (use before every commit)
pre-commit: fmt lint test
	@echo "$(GREEN)Pre-commit checks passed! Safe to commit.$(NC)"

## pre-commit-backend: Pre-commit for backend only
pre-commit-backend: fmt-backend lint-backend test-backend
	@echo "$(GREEN)Backend pre-commit passed!$(NC)"

## pre-commit-workflow: Pre-commit for workflow only
pre-commit-workflow: fmt-workflow lint-workflow test-workflow
	@echo "$(GREEN)Workflow pre-commit passed!$(NC)"

## check-forbidden: Check for forbidden patterns (fmt.Print, AutoMigrate, panic in libs)
check-forbidden:
	@echo "$(BLUE)Checking for forbidden patterns...$(NC)"
	@! grep -rn 'fmt\.Print' services/ pkg/ --include='*.go' --exclude='*_test.go' | grep -v '//.*fmt\.Print' || (echo "$(RED)ERROR: Found fmt.Print usage. Use logrus instead.$(NC)" && false)
	@! grep -rn 'panic\(' services/ pkg/ --include='*.go' --exclude='*_test.go' || (echo "$(RED)ERROR: Found panic() usage in non-test Go files. Avoid panics in libraries.$(NC)" && false)
	@! grep -rn 'AutoMigrate' services/ pkg/ --include='*.go' --exclude='*_test.go' || (echo "$(RED)ERROR: Found AutoMigrate. Use db/migrations/ for schema changes and db/seeds/ for reference data.$(NC)" && false)
	@echo "$(GREEN)No forbidden patterns found!$(NC)"

##@ Coverage

## coverage-backend: Generate backend test coverage report
coverage-backend:
	@echo "$(BLUE)Generating backend coverage...$(NC)"
	@cd services/backend && go test -coverprofile=coverage.out ./... && go tool cover -func=coverage.out | tail -1

## coverage-workflow: Generate workflow test coverage report
coverage-workflow:
	@echo "$(BLUE)Generating workflow coverage...$(NC)"
	@cd services/workflow && go test -coverprofile=coverage.out ./... && go tool cover -func=coverage.out | tail -1

##@ Infrastructure

INFRA_SERVICES := postgres redis rabbitmq minio

## infra-up: Start infrastructure only (PostgreSQL + migrations, Redis, RabbitMQ, MinIO). Needs .env (see .env.example)
infra-up:
	@echo "$(BLUE)Starting infrastructure...$(NC)"
	@docker compose up -d --wait $(INFRA_SERVICES)
	@docker compose run --build --rm migrate
	@docker compose run --rm minio-init
	@echo "$(GREEN)Infrastructure ready! PostgreSQL:5432 Redis(internal) RabbitMQ UI:15672 MinIO:9000$(NC)"

## stack-up: Same as up
stack-up: up

## infra-down: Stop all containers
infra-down:
	@echo "$(BLUE)Stopping infrastructure...$(NC)"
	@docker compose down
	@echo "$(GREEN)Infrastructure stopped.$(NC)"

## infra-reset: Stop containers and remove volumes (DESTRUCTIVE)
infra-reset:
	@echo "$(RED)Resetting infrastructure (removes all data)...$(NC)"
	@docker compose down -v
	@echo "$(GREEN)Infrastructure reset complete.$(NC)"

## infra-status: Show container status
infra-status:
	@docker compose ps

## db-verify: Apply migrations + seeds to a throwaway database and check them
db-verify:
	@scripts/db/verify.sh

## rotate-keys: Backfill plaintext http_endpoint.headers/auth secrets and rotate enc:v1 encryption keys
rotate-keys:
	@echo "$(BLUE)Rotating encryption keys via texau-admin...$(NC)"
	@cd services/backend && go run ./cmd/texau-admin rotate-encryption-key

##@ CI/CD

## ci: Run CI pipeline (lint + test)
ci: lint test
	@echo "$(GREEN)CI pipeline completed successfully!$(NC)"

## ci-full: Full CI pipeline (fmt + lint + test + check-forbidden)
ci-full: fmt lint test check-forbidden
	@echo "$(GREEN)Full CI pipeline completed!$(NC)"

## install-tools: Install development tools
install-tools:
	@echo "$(BLUE)Installing development tools...$(NC)"
	@which golangci-lint > /dev/null || go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
	@which goimports > /dev/null || go install golang.org/x/tools/cmd/goimports@latest
	@which mockgen > /dev/null || go install go.uber.org/mock/mockgen@latest
	@echo "$(GREEN)Tools installed!$(NC)"
