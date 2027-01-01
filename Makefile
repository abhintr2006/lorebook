.PHONY: help demo server web test build

ifeq ($(OS),Windows_NT)
  SERVER_BIN = bin/server.exe
else
  SERVER_BIN = bin/server
endif

help: ## Show available targets
	@echo "Targets:"
	@echo "  make demo    Start Go API server (8081) and Vite frontend (8080) together"
	@echo "  make server  Start only the Go API server"
	@echo "  make web     Start only the Vite frontend"
	@echo "  make test    Run Go vet/tests and frontend typecheck/lint"
	@echo "  make build   Build Go server binary and frontend production bundle"

demo: ## Start all local services for testing (Ctrl+C stops both)
	node scripts/demo.mjs

server: ## Start only the Go API server
	cd server && go run ./cmd/server

web: ## Start only the Vite frontend dev server
	pnpm run dev

test: ## Run Go and frontend checks
	cd server && go vet ./... && go test -count=1 ./...
	pnpm exec tsc --noEmit
	pnpm run lint

build: ## Build Go server and frontend
	cd server && go build -o $(SERVER_BIN) ./cmd/server
	pnpm run build
