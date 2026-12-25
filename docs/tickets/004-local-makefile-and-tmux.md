# 004: Local Makefile and tmux

- **Phase:** 1, Foundations
- **Status:** done
- **Depends on:** 003
- **Spec:** §2.3, §4

## Goal

One command starts the local dev stack: pgvector Postgres, migrations, and a tmux session for the processes this checkout runs.

## Scope

- Root `compose.yaml` for local development only: `pgvector/pgvector:pg17` on host port `5433`, database/user/password `donna`, a named volume, and a healthcheck. This is separate from `deploy/docker-compose.yml` (010).
- Root `Makefile` modelled on the bouncer/freight-router pattern:
  - `make` / `make help` lists targets
  - `make postgres` starts Compose and waits until Postgres is healthy
  - `make migrate` runs `./migrate-local up`
  - `make server` runs the backend with Air (`backend/.air.toml`)
  - `make dev` starts Postgres, applies migrations, and creates or attaches a tmux session named `donna`. The `server` window runs Air. Later tickets add a `web` window (008). If the session already exists, attach to it.
  - `make stop-tmux`, `make down`, `make stop`
- `make dev` fails with a clear message if `tmux` is missing, or if `backend/.env` is missing.
- Air and `make server` load `config.example.yaml` unless `DONNA_CONFIG` or a local `config.yaml` is set. Document the choice in `DEV.md`.
- Create `DEV.md` describing prerequisites, `make dev`, tmux window switching, `make stop`, tests, and how to create an API key. Do not edit the root `README.md`.

## Out of scope

Web UI (008 onwards). VPS Compose and the production image (010). Inference, Vikunja and other remote services.

## Acceptance criteria

- [x] On a machine with Docker and tmux, `make dev` starts Postgres, applies migrations, and the API answers `GET /api/health`.
- [x] `make stop` kills the tmux session and stops Compose.
- [x] `DEV.md` exists and matches the Makefile targets.

## Notes

- Tests keep using testcontainers. Do not point `go test` at the Compose database.
- Ticket 008 added the `web` window, `make web` and `make generate` to the same tmux session.
- Ticket 006 added RustFS to `compose.yaml` (S3 API on host port 9000). `make deps` starts Postgres and RustFS. `make postgres` starts only Postgres. `make rustfs` starts only RustFS. `make dev` calls `make deps`.
- Ticket 031 added the JavaScript MCP server to `compose.yaml` on host port 8091. `make deps` starts it with Postgres and RustFS. `make js-mcp` rebuilds and starts only that service.
- Air is run with `go run github.com/air-verse/air@v1.68.0`. `backend/.air.toml` starts `scripts/run-local-server.sh`, which loads `DONNA_CONFIG`, else `config.yaml`, else `config.example.yaml`.
- `backend/.env.example` now uses host port 5433 to match Compose.
- tmux targets use `=donna` so a session whose name only starts with `donna` is not treated as the dev session.
- `make server` sets `DONNA_DEV_ACCOUNT=1` so local browser checks can log in. `backend/.env.example` does not include that flag.
