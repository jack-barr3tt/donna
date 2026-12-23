# 010: VPS deployment

- **Phase:** 1, Foundations
- **Status:** done
- **Depends on:** 007
- **Spec:** §3.1, §11

## Goal

Donna running on the VPS, deployed by the release workflow, reachable over TLS, and able to reach the home server over Tailscale.

## Scope

- `deploy/Dockerfile`: multi-stage build of the Go binary, goose binary and migrations included, non-root user. Entrypoint applies pending migrations then starts the service (a failed migration must leave the old container running). The image also builds the web app (`npm ci && npm run build` in `web/`) and copies `web/dist` into the image. Set `DONNA_WEB_DIST` to that directory, or place the files at `web/dist` relative to the process working directory, so the Go binary serves the production UI.
- `deploy/docker-compose.yml`: `postgres` (pgvector, data volume, Compose network only), `donna` (`config.yaml` and `backend/.env` mounted read-only, HTTP published on localhost) and `rustfs` (S3 API for attachments, data volume, access keys from the host environment, API and console not published on the host or through the reverse proxy). Do not deploy integration services.
- `scripts/ci-deploy.sh` and `scripts/deploy.sh` completing the tag pipeline from 007: pull `${REGISTRY}/donna:${IMAGE_TAG}` on the host over SSH and restart. Host, user, path and domains come from Woodpecker secrets or the host's own files.
- `deploy/README.md` runbook: host prerequisites (Docker, Tailscale, reverse proxy with TLS for `donna`), Compose Postgres and RustFS, creating the RustFS bucket and access keys, first deploy, creating a device API key, and opening the web app.
- `/health` reports database reachability.

## Out of scope

Home server inference (040). Integration services, including Vikunja, a notes MCP server and a web MCP server: the user hosts those. MCP servers are added from Settings.

## Acceptance criteria

- [x] `docker compose build` succeeds locally and the container starts against a local Postgres, applying migrations.
- [x] Runbook steps are complete enough to deploy from scratch; anything that needs the user (DNS, secrets, host access) is listed as a manual step.
- [ ] The user has confirmed (or the ticket records as pending) that the phase 1 exit test works: a capture made in the web app appears in the web inbox. If 009 is not done yet, record that as pending. The iOS flight-mode test is a later milestone on 043, after the web client is complete and 040 is done.

## Notes

- Deploying to the real VPS needs the user's secrets and access. The image, compose file, scripts and runbook are ready. Pending manual steps: DNS, TLS proxy, Postgres password, RustFS keys, Woodpecker secrets `deploy_ssh_key`, `deploy_host`, `deploy_user` and `deploy_path`, first deploy, device key, and the web inbox exit test.
- Ticket 009 is done. The phase 1 exit test is pending until the stack is running on the VPS.
- Local check: `docker compose -f deploy/docker-compose.yml build donna` produced `donna:local`. Compose Postgres applied goose migrations 1–4 on an empty database. `GET /health` returned `{"status":"ok","database":"ok"}`, and `/` served the web app. A failed `DONNA_MIGRATE_ONLY=1` run left a separate running container up.
- Postgres and RustFS publish no host ports. Donna publishes `127.0.0.1:${DONNA_PORT:-8080}:8080` for the reverse proxy.
- Donna reaches Postgres as `postgres` and RustFS as `rustfs`. Compose sets `DATABASE_URL` and `DONNA_STORAGE_ENDPOINT` to those names. Tailnet traffic uses the VPS Tailscale install.
- `scripts/deploy.sh` pulls the new image, runs `DONNA_MIGRATE_ONLY=1` with that image, then `docker compose up -d`. The entrypoint also migrates on normal start.
- Production Compose expects `config.yaml`, `.env` and `backend/.env` next to `docker-compose.yml` in `deploy_path`. CI copies `docker-compose.yml`, `.env.example` and `deploy.sh` there and does not overwrite the host secrets.
- Donna's Compose stack is Postgres, Donna and RustFS. Integration services are hosted separately so Donna is not tied to a preferred task, note or search backend.
- Ticket 006 stores attachment bytes in RustFS. Local Compose already runs `rustfs/rustfs:1.0.5`. Production keys must not reuse the local `donna` / `donna-local-secret` values.
- Ticket 007 added `.woodpecker/release.yaml`. Image publish uses the existing `registry_user` and `registry_token` secrets. Tag-only Woodpecker secrets `deploy_ssh_key`, `deploy_host`, `deploy_user` and `deploy_path` still need to be added in Woodpecker.
- Ticket 008 serves the built web app from the Go process when `web/dist` or `DONNA_WEB_DIST` is present. The production image builds `web/` and sets `DONNA_WEB_DIST=/app/web/dist`.
- Capture create validates `captured_tz` with `time.LoadLocation`. The Go binary imports `time/tzdata`, and the Alpine image installs `tzdata`, so IANA zones such as `Europe/London` load in the container.
