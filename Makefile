# MCPLoom developer tasks.
.DEFAULT_GOAL := help

DB_URL ?= postgres://mcploom:mcploom@localhost:5432/mcploom?sslmode=disable
GO_PACKAGES = $(shell go list ./... | grep -v '/apps/web/node_modules/')

.PHONY: help
help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'

.PHONY: gen-key
gen-key: ## Generate a new AES-256 master key
	@go run ./apps/api gen-key

.PHONY: build
build: ## Build the API binary into ./bin
	@go build -o bin/mcploom-api ./apps/api

.PHONY: run
run: ## Run the API server locally
	@go run ./apps/api

.PHONY: test
test: ## Run unit tests
	@go test $(GO_PACKAGES)

.PHONY: test-integration
test-integration: ## Run integration tests (requires Postgres)
	@MCPLOOM_TEST_DATABASE_URL="$(DB_URL)" go test $(GO_PACKAGES) -count=1

.PHONY: vet
vet: ## Run go vet
	@go vet $(GO_PACKAGES)

.PHONY: tidy
tidy: ## Tidy go modules
	@go mod tidy

# golang-migrate CLI path (alternative to the built-in auto-migrator).
.PHONY: migrate-up
migrate-up: ## Apply migrations with the golang-migrate CLI
	@migrate -path migrations -database "$(DB_URL)" up

.PHONY: migrate-down
migrate-down: ## Roll back the last migration
	@migrate -path migrations -database "$(DB_URL)" down 1

.PHONY: sqlc
sqlc: ## Generate type-safe db code from SQL (requires the sqlc binary)
	@sqlc generate

.PHONY: up
up: ## Start the full stack with docker-compose
	@docker compose up --build

.PHONY: down
down: ## Stop the stack
	@docker compose down

.PHONY: web
web: ## Run the Next.js dev server
	@cd apps/web && npm run dev
