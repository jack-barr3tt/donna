# Local development

This file is for working on this repository. Deploying Donna is covered later, with the VPS setup.

Run `make` from the repository root to list targets. Copy `backend/.env.example` to `backend/.env` before starting. The backend and `./migrate-local` read that file, and leave a variable that is already set.

Air and `make server` load `config.example.yaml`. Set `DONNA_CONFIG` to another file, or add a local `config.yaml` at the repository root, to use that instead. `config.yaml` is gitignored. `DONNA_CONFIG` wins over both files.

## Prerequisites

- Go (the version in `backend/go.mod`)
- Docker with Compose
- tmux (`brew install tmux` on macOS)
- A copy of `backend/.env` with `DATABASE_URL` pointing at `127.0.0.1:5433`

Air is run with `go run`, so a separate install is not required.

## Start the stack

`make dev` starts Postgres, applies migrations, and creates a tmux session named `donna`. The `server` window runs Air, which rebuilds the backend on change and listens on `http://127.0.0.1:8080`. If the session already exists, `make dev` attaches to it. Ticket 008 will add a `web` window to the same session.

`make dev` fails if tmux is missing, or if `backend/.env` is missing.

In the session, switch windows with `Ctrl-b` then `n` or `p`, or `Ctrl-b` then `0` (`server`). `Ctrl-b` then `d` detaches and leaves the server running. `make stop-tmux` kills the session. `make down` stops Compose. `make stop` does both.

`make postgres` starts Compose and waits until Postgres is healthy. `make migrate` runs `./migrate-local up`. `make server` runs Air without tmux.

Postgres listens on `127.0.0.1:5433`. The user, password, and database are `donna`. The named volume keeps data across `make down`.

`GET /health` needs no API key:

```bash
curl -sS http://127.0.0.1:8080/health
```

## API key

Create a device key after Postgres is up and migrations are applied:

```bash
cd backend && go run . apikey create --name laptop
```

The command prints the key once. Send it as `Authorization: Bearer <key>` on every route except `/health`. Revoke with `go run . apikey revoke --name laptop` or `--id <uuid>`.

## Tests

From `backend/`:

```bash
go generate ./...
go run -modfile=golangci-lint.mod github.com/golangci/golangci-lint/v2/cmd/golangci-lint run ./...
go test ./...
```

Tests that need Postgres start their own pgvector container with testcontainers. Do not point `go test` at the Compose database.
