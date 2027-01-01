.DEFAULT_GOAL := help

.PHONY: help deps postgres rustfs js-mcp mcp-runner migrate api agent memory server web generate dev stop-tmux down stop

ROOT := $(patsubst %/,%,$(dir $(abspath $(lastword $(MAKEFILE_LIST)))))
COMPOSE ?= docker compose
TMUX_SESSION ?= donna
AIR_VERSION ?= v1.68.0

help:
	@printf '%s\n' \
		'dev          Start Postgres, RustFS, the JavaScript MCP server and mcp-runner, apply migrations, and open a tmux session for api, agent, memory and the web app' \
		'stop         Stop that tmux session and Compose' \
		'deps         Start Postgres, RustFS, the JavaScript MCP server and mcp-runner' \
		'postgres     Start Postgres on port 5433' \
		'rustfs       Start RustFS on port 9000' \
		'js-mcp       Start the JavaScript MCP server on port 8091' \
		'mcp-runner   Start mcp-runner on port 8095' \
		'migrate      Apply migrations using .env' \
		'api          Run the api process with Air' \
		'agent        Run the agent process with Air' \
		'memory       Run the memory process with Air' \
		'server       Run the api process with Air' \
		'web          Run the Vite dev server' \
		'generate     Regenerate the API models, Fiber servers and web client' \
		'stop-tmux    Kill the donna tmux session' \
		'down         Stop the Compose services'

deps:
	cd $(ROOT) && DONNA_JS_CONFIG="$$($(ROOT)/scripts/local-config.sh)" $(COMPOSE) up -d --wait --build postgres rustfs js-mcp mcp-runner

postgres:
	cd $(ROOT) && $(COMPOSE) up -d --wait postgres

rustfs:
	cd $(ROOT) && $(COMPOSE) up -d --wait rustfs

js-mcp:
	cd $(ROOT) && DONNA_JS_CONFIG="$$($(ROOT)/scripts/local-config.sh)" $(COMPOSE) up -d --wait --build js-mcp

mcp-runner:
	cd $(ROOT) && DONNA_JS_CONFIG="$$($(ROOT)/scripts/local-config.sh)" $(COMPOSE) up -d --wait --build mcp-runner

migrate:
	cd $(ROOT) && ./migrate-local up

api:
	@test -f $(ROOT)/.env || { echo ".env is missing. Copy .env.example to .env."; exit 1; }
	cd $(ROOT) && DONNA_DEV_ACCOUNT=1 DONNA_THREADS_SUMMARIES=false go run github.com/air-verse/air@$(AIR_VERSION) -c api/.air.toml

server: api

agent:
	@test -f $(ROOT)/.env || { echo ".env is missing. Copy .env.example to .env."; exit 1; }
	cd $(ROOT) && DONNA_THREADS_SUMMARIES=false go run github.com/air-verse/air@$(AIR_VERSION) -c agent/.air.toml

memory:
	@test -f $(ROOT)/.env || { echo ".env is missing. Copy .env.example to .env."; exit 1; }
	cd $(ROOT) && go run github.com/air-verse/air@$(AIR_VERSION) -c memory/.air.toml

web:
	@command -v npm >/dev/null 2>&1 || { echo "npm is required. Install Node.js."; exit 1; }
	@test -d $(ROOT)/web/node_modules || npm ci --prefix $(ROOT)/web
	cd $(ROOT)/web && npm run dev

generate:
	cd $(ROOT) && go generate . ./api/... ./agent/... ./memory/... ./mcp-runner/... ./shared/...
	@command -v npm >/dev/null 2>&1 || { echo "npm is required. Install Node.js."; exit 1; }
	@test -d $(ROOT)/web/node_modules || npm ci --prefix $(ROOT)/web
	cd $(ROOT)/web && npm run generate

dev:
	@test -f $(ROOT)/.env || { echo ".env is missing. Copy .env.example to .env."; exit 1; }
	@command -v tmux >/dev/null 2>&1 || { echo "tmux is required. Install it (e.g. brew install tmux)."; exit 1; }
	@command -v npm >/dev/null 2>&1 || { echo "npm is required. Install Node.js."; exit 1; }
	$(MAKE) deps
	$(MAKE) migrate
	@if tmux has-session -t "=$(TMUX_SESSION)" 2>/dev/null; then \
		echo "tmux session $(TMUX_SESSION) already exists"; \
	else \
		tmux new-session -d -s $(TMUX_SESSION) -n memory -c "$(ROOT)"; \
		tmux send-keys -t "=$(TMUX_SESSION):memory" 'make memory' C-m; \
		tmux new-window -t "=$(TMUX_SESSION)" -n api -c "$(ROOT)"; \
		tmux send-keys -t "=$(TMUX_SESSION):api" 'make api' C-m; \
		tmux new-window -t "=$(TMUX_SESSION)" -n agent -c "$(ROOT)"; \
		tmux send-keys -t "=$(TMUX_SESSION):agent" 'make agent' C-m; \
		tmux new-window -t "=$(TMUX_SESSION)" -n web -c "$(ROOT)"; \
		tmux send-keys -t "=$(TMUX_SESSION):web" 'make web' C-m; \
	fi
	@if [ -z "$$TMUX" ]; then tmux attach -t "=$(TMUX_SESSION)"; fi

stop-tmux:
	-tmux kill-session -t "=$(TMUX_SESSION)"

down:
	cd $(ROOT) && $(COMPOSE) down

stop: stop-tmux down
