# 004: Local Makefile and tmux

- **Phase:** 1, Foundations
- **Status:** todo
- **Depends on:** 003
- **Spec:** §2.3, §4

## Goal

One command starts the local dev stack: pgvector Postgres, migrations, and a tmux session for the processes this checkout runs.

## Scope

- Root `compose.yaml` for local development only: `pgvector/pgvector:pg17` on host port `5433`, database/user/password `donna`, a named volume, and a healthcheck. This is separate from `deploy/docker-compose.yml` (008).
- Root `Makefile` modelled on the bouncer/freight-router pattern:
  - `make` / `make help` lists targets
  - `make postgres` starts Compose and waits until Postgres is healthy
  - `make migrate` runs `./migrate-local up`
  - `make server` runs the backend with Air (`backend/.air.toml`)
  - `make dev` starts Postgres, applies migrations, and creates or attaches a tmux session named `donna`. The `server` window runs Air. Later tickets add a `web` window (014). If the session already exists, attach to it.
  - `make stop-tmux`, `make down`, `make stop`
- `make dev` fails with a clear message if `tmux` is missing, or if `backend/.env` is missing.
- Air and `make server` load `config.example.yaml` unless `DONNA_CONFIG` or a local `config.yaml` is set. Document the choice in `DEV.md`.
- Create `DEV.md` describing prerequisites, `make dev`, tmux window switching, `make stop`, tests, and how to create an API key. Do not edit the root `README.md`.

## Out of scope

Web UI (014 onwards). VPS Compose and the production image (008). Inference, Vikunja and other remote services.

## Acceptance criteria

- [ ] On a machine with Docker and tmux, `make dev` starts Postgres, applies migrations, and the API answers `GET /health`.
- [ ] `make stop` kills the tmux session and stops Compose.
- [ ] `DEV.md` exists and matches the Makefile targets.

## Notes

- Tests keep using testcontainers. Do not point `go test` at the Compose database.
- Ticket 014 adds the frontend window to the same tmux session.
