.DEFAULT_GOAL := help

.PHONY: help deps postgres rustfs migrate server dev stop-tmux down stop

ROOT := $(patsubst %/,%,$(dir $(abspath $(lastword $(MAKEFILE_LIST)))))
COMPOSE ?= docker compose
TMUX_SESSION ?= donna
AIR_VERSION ?= v1.68.0

help:
	@printf '%s\n' \
		'dev          Start Postgres and RustFS, apply migrations, and open a tmux session for the server' \
		'stop         Stop that tmux session and Compose' \
		'deps         Start Postgres and RustFS' \
		'postgres     Start Postgres on port 5433' \
		'rustfs       Start RustFS on port 9000' \
		'migrate      Apply migrations using backend/.env' \
		'server       Run this checkout with Air' \
		'stop-tmux    Kill the donna tmux session' \
		'down         Stop the Compose services'

deps:
	cd $(ROOT) && $(COMPOSE) up -d --wait postgres rustfs

postgres:
	cd $(ROOT) && $(COMPOSE) up -d --wait postgres

rustfs:
	cd $(ROOT) && $(COMPOSE) up -d --wait rustfs

migrate:
	cd $(ROOT) && ./migrate-local up

server:
	@test -f $(ROOT)/backend/.env || { echo "backend/.env is missing. Copy backend/.env.example to backend/.env."; exit 1; }
	cd $(ROOT)/backend && go run github.com/air-verse/air@$(AIR_VERSION) -c .air.toml

dev:
	@test -f $(ROOT)/backend/.env || { echo "backend/.env is missing. Copy backend/.env.example to backend/.env."; exit 1; }
	@command -v tmux >/dev/null 2>&1 || { echo "tmux is required. Install it (e.g. brew install tmux)."; exit 1; }
	$(MAKE) deps
	$(MAKE) migrate
	@if tmux has-session -t "=$(TMUX_SESSION)" 2>/dev/null; then \
		echo "tmux session $(TMUX_SESSION) already exists"; \
	else \
		tmux new-session -d -s $(TMUX_SESSION) -n server -c "$(ROOT)"; \
		tmux send-keys -t "=$(TMUX_SESSION):server" 'make server' C-m; \
	fi
	@if [ -z "$$TMUX" ]; then tmux attach -t "=$(TMUX_SESSION)"; fi

stop-tmux:
	-tmux kill-session -t "=$(TMUX_SESSION)"

down:
	cd $(ROOT) && $(COMPOSE) down

stop: stop-tmux down
