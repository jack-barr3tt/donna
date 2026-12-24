# 058: Process runtime

- **Phase:** 5, JavaScript, images, file arguments, approval rules and follow-ups
- **Status:** done
- **Depends on:** 057
- **Spec:** §3.1, §4

## Goal

Local development, CI and the VPS run the api, agent and memory processes.

## Scope

- `make dev` starts api, agent, memory and web.
- Production Compose: `donna-api`, `donna-agent`, `donna-memory`, plus `js-mcp`, Postgres and RustFS. Only api publishes HTTP.
- Dockerfiles for the three Go images. Migrations still run before api starts.
- CI builds and tests the root Go module. Image publish covers the three Go images plus `donna-js-mcp`.
- Update `DEV.md`, `deploy/README.md`, `RELEASING.md` and `AGENTS.md`.

## Out of scope

Home GPU server (040).

## Acceptance criteria

- [x] `make dev` brings up all three processes and the web app.
- [x] Production Compose starts the three Go services.
- [x] Checks run from the repository root.

## Notes

Local secrets are in `.env` at the repository root. Production Compose reads one host `.env` for image tags, Postgres, RustFS and Donna secrets. Agent and memory wait until goose migrations are current; the api image still applies them. `make api`, `make agent` and `make memory` run Air for each process. `make server` still starts the api process.
