# PeerDrop developer entry points. Scripts use POSIX sh and work on Linux,
# macOS, and Windows Git Bash (`make` is optional; the scripts can be run
# directly).
SHELL := /bin/sh
.DEFAULT_GOAL := help

.PHONY: help install dev test test-web test-go test-e2e lint typecheck format \
	check-web check-go check-compose check-licenses audit validate build \
	docker-build up down

help: ## Show available targets
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z0-9_-]+:.*## / {printf "  %-16s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

install: ## Install frontend dependencies from the lockfile
	cd apps/web && npm ci --no-audit --no-fund

dev: ## Run the Go signaling service (terminal 1) and Vite dev server (terminal 2) - see README
	@echo "Terminal 1: cd services/signaling && PEERDROP_ENV=development ALLOWED_ORIGINS=http://localhost:5173 go run ./cmd/server"
	@echo "Terminal 2: cd apps/web && npm run dev"

test: test-web test-go ## Run frontend and Go unit tests

test-web: ## Run frontend unit tests
	cd apps/web && npm test

test-go: ## Run Go tests
	cd services/signaling && go test ./... -count=1

test-e2e: ## Run Playwright Chromium E2E (requires `npx playwright install chromium`)
	sh scripts/check-e2e.sh

lint: ## Run frontend lint and Go vet
	cd apps/web && npm run lint
	cd services/signaling && go vet ./...

typecheck: ## Run strict TypeScript typecheck
	cd apps/web && npm run typecheck

format: ## Format frontend sources and Go code
	cd apps/web && npm run format
	cd services/signaling && gofmt -w .

check-web: ## Format check, lint, typecheck, unit tests and production build
	sh scripts/check-web.sh

check-go: ## gofmt check, vet, tests and build for the signaling service
	sh scripts/check-go.sh

check-compose: ## Validate Compose files and the Caddyfile
	sh scripts/check-compose.sh

check-licenses: ## Verify dependency license policy
	node scripts/check-licenses.mjs

audit: ## Run npm audit and govulncheck
	sh scripts/check-dependencies.sh

validate: ## Run all non-network quality gates
	sh scripts/validate.sh

build: ## Build the frontend production bundle and Go binary
	cd apps/web && npm run build
	cd services/signaling && go build -trimpath -o ../../dist-signaling-server ./cmd/server

docker-build: ## Build the three production images locally
	docker build -f services/signaling/Dockerfile -t peerdrop-signaling:local .
	docker build -f deploy/caddy/Dockerfile -t peerdrop-caddy:local .
	docker build -f deploy/coturn/Dockerfile -t peerdrop-coturn:local .

up: ## Start the development stack with Docker Compose
	docker compose -f deploy/compose.dev.yaml up --build

down: ## Stop the development stack
	docker compose -f deploy/compose.dev.yaml down -v --remove-orphans
