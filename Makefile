IMAGE := mcp-monday-projects:local
COMPOSE := docker compose -f compose.yaml
TOOL ?= server_info
ARGS ?= {}
SMOKE_BOARD ?=
SMOKE_WORKSPACE ?=
SMOKE_USER ?=
SMOKE_REPORT ?= smoke-report.md
OAUTH_DIR ?= $(HOME)/.config/mcp-monday
OAUTH_TOKEN_FILE ?= $(OAUTH_DIR)/oauth.json

.PHONY: help build up run down logs test race fmt fmt-check vet coverage lint wiki-preview validate clean probe tools smoke smoke-provision docs-tools oauth-login oauth-login-manual oauth-refresh oauth-status oauth-logout

help: ## Show available Docker-first targets
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-14s %s\n", $$1, $$2}'

build: ## Build the production image
	docker build -t $(IMAGE) .

up: build ## Start the Compose MCP service
	$(COMPOSE) up -d mcp

run: build ## Run the stdio MCP server interactively
	$(COMPOSE) run --rm mcp

down: ## Stop Compose services
	$(COMPOSE) down

logs: ## Follow Compose logs
	$(COMPOSE) logs -f mcp

test: ## Run all Go tests inside the builder container
	$(COMPOSE) --profile test run --rm test

race: ## Run race-enabled tests inside the Docker race builder
	docker build --target race-builder -t $(IMAGE)-race-builder .
	docker run --rm $(IMAGE)-race-builder sh -c 'CGO_ENABLED=1 go test -race ./...'

fmt-check: ## Fail if any Go file needs gofmt
	docker build --target builder -t $(IMAGE)-builder .
	docker run --rm $(IMAGE)-builder sh -c 'test -z "$$(gofmt -l .)"'

fmt: ## Rewrite Go files with gofmt (runs in Docker, no host Go needed)
	docker build --target builder -t $(IMAGE)-builder .
	@for f in $$(docker run --rm $(IMAGE)-builder gofmt -l .); do \
		docker run --rm $(IMAGE)-builder gofmt "$$f" > "$$f.fmt" && mv "$$f.fmt" "$$f" && echo "formatted $$f"; \
	done

probe: build ## Call one tool against the real account: make probe TOOL=get_me ARGS='{}'
	python3 scripts/mcp_probe.py $(TOOL) '$(ARGS)'

tools: build ## List registered tools with read/write mode
	python3 scripts/mcp_probe.py --list

smoke: build ## Real-account smoke suite: make smoke SMOKE_BOARD=<sandbox board> [SMOKE_USER=<user id>]
	python3 scripts/smoke.py $(if $(SMOKE_BOARD),--board $(SMOKE_BOARD)) $(if $(SMOKE_USER),--assign-user $(SMOKE_USER)) --report $(SMOKE_REPORT)

smoke-provision: build ## Create a devops template board: make smoke-provision SMOKE_WORKSPACE=<id>
	python3 scripts/smoke.py --provision --workspace $(SMOKE_WORKSPACE) $(if $(SMOKE_USER),--assign-user $(SMOKE_USER)) --report $(SMOKE_REPORT)

oauth-login: build ## Open Monday OAuth 2.1 in a browser and store a per-user token
	mkdir -p "$(OAUTH_DIR)"
	docker run --rm -it --env-file .env \
		-p 127.0.0.1:8765:8765 \
		-e MCP_OAUTH_LISTEN_ADDR=0.0.0.0:8765 -e MCP_OAUTH_CONTAINER_LISTEN=true \
		-e MCP_OAUTH_TOKEN_FILE=/oauth/oauth.json \
		-v "$(OAUTH_DIR):/oauth" \
		--entrypoint /mcp-monday-oauth $(IMAGE) login --no-browser

oauth-login-manual: build ## OAuth login when the browser runs on another machine (paste the redirected URL)
	mkdir -p "$(OAUTH_DIR)"
	docker run --rm -it --env-file .env \
		-e MCP_OAUTH_TOKEN_FILE=/oauth/oauth.json \
		-v "$(OAUTH_DIR):/oauth" \
		--entrypoint /mcp-monday-oauth $(IMAGE) login --manual

oauth-refresh: build ## Refresh the stored Monday OAuth token
	docker run --rm -i --env-file .env \
		-e MCP_OAUTH_TOKEN_FILE=/oauth/oauth.json \
		-v "$(OAUTH_DIR):/oauth" \
		--entrypoint /mcp-monday-oauth $(IMAGE) refresh

oauth-status: build ## Show Monday OAuth token metadata without the token
	docker run --rm -i --env-file .env \
		-e MCP_OAUTH_TOKEN_FILE=/oauth/oauth.json \
		-v "$(OAUTH_DIR):/oauth:ro" \
		--entrypoint /mcp-monday-oauth $(IMAGE) status

oauth-logout: build ## Revoke Monday OAuth authorization and remove the local token
	docker run --rm -i --env-file .env \
		-e MCP_OAUTH_TOKEN_FILE=/oauth/oauth.json \
		-v "$(OAUTH_DIR):/oauth" \
		--entrypoint /mcp-monday-oauth $(IMAGE) logout

docs-tools: build ## Regenerate the tool catalog in docs/TOOLS.md
	python3 scripts/gen_tool_docs.py

vet: ## Run go vet inside Docker
	docker build --target builder -t $(IMAGE)-builder .
	docker run --rm $(IMAGE)-builder go vet ./...

coverage: ## Enforce >= 80% statement coverage on application and monday
	docker build --target builder -t $(IMAGE)-builder .
	docker run --rm $(IMAGE)-builder sh scripts/coverage_gate.sh

validate: build test race fmt-check vet coverage lint ## Run the complete local validation suite
	@echo "Validation passed"

lint: ## YAML, shell, Markdown and doc-link lint (same tools as the PR Checks workflow)
	docker run --rm -v "$(CURDIR)":/src -w /src python:3.12-slim sh -c 'pip -q install yamllint==1.37.1 && yamllint -c .yamllint.yaml . && python3 scripts/check_doc_links.py'
	docker run --rm -v "$(CURDIR)":/src -w /src koalaman/shellcheck-alpine:stable sh -c 'shellcheck scripts/*.sh'
	docker run --rm -v "$(CURDIR)":/src -w /src node:20-alpine npx --yes markdownlint-cli2@0.18.1

wiki-preview: ## Build the Wiki pages from docs/ into ./wiki_out (no push)
	DRY_RUN=1 REPO=jersonmartinez/mcp-monday-projects bash scripts/wiki_sync.sh

clean: ## Remove local images and Compose resources
	$(COMPOSE) down --remove-orphans
	docker image rm $(IMAGE) $(IMAGE)-builder $(IMAGE)-race-builder 2>/dev/null || true
