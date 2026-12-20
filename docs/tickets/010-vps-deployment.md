# 010: VPS deployment and Vikunja

- **Phase:** 1, Foundations
- **Status:** todo
- **Depends on:** 007
- **Spec:** §3.1, §11

## Goal

Donna and Vikunja running on the VPS, deployed by the release workflow, reachable over TLS, and able to reach the home server over Tailscale.

## Scope

- `deploy/Dockerfile`: multi-stage build of the Go binary, goose binary and migrations included, non-root user. Entrypoint applies pending migrations then starts the service (a failed migration must leave the old container running). The image also builds the web app (`npm ci && npm run build` in `web/`) and copies `web/dist` into the image. Set `DONNA_WEB_DIST` to that directory, or place the files at `web/dist` relative to the process working directory, so the Go binary serves the production UI.
- `deploy/docker-compose.yml`: `donna` (host networking, `config.yaml` and `backend/.env` mounted read-only), `rustfs` (S3 API for attachments, data volume, access keys from the host environment, API and console not published through the reverse proxy), `vikunja` (official image, its own Postgres database on the host, file storage volume). Leave a commented placeholder for the `livesync-cli` service added in 042.
- `scripts/ci-deploy.sh` and `scripts/deploy.sh` completing the tag pipeline from 007: pull `ghcr.io/<owner>/donna:<version>` on the host over SSH and restart. Host, user, path and domains come from Woodpecker secrets or the host's own files; the compose file and runbook in the repository use placeholders only (spec §2.4).
- `deploy/README.md` runbook: host prerequisites (Postgres with pgvector, RustFS, Tailscale, reverse proxy with TLS for `donna` and Vikunja), creating the `donna` database and role, creating the RustFS bucket and access keys, first deploy, creating a device API key, creating a dedicated Vikunja user and API token for Donna, setting up mDone on the iPhone against Vikunja, and opening the web app.
- `/health` reports database reachability.

## Out of scope

Home server services (017, 044). Obsidian mirror (042).

## Acceptance criteria

- [ ] `docker compose build` succeeds locally and the container starts against a local Postgres, applying migrations.
- [ ] Runbook steps are complete enough to deploy from scratch; anything that needs the user (DNS, secrets, host access) is listed as a manual step.
- [ ] The user has confirmed (or the ticket records as pending) that the phase 1 exit test works: a capture made in the web app appears in the web inbox. If 009 is not done yet, record that as pending. The iOS flight-mode test is a later milestone on 013.

## Notes

- Deploying to the real VPS needs the user's secrets and access; prepare everything and ask them to run the manual steps.
- Ticket 006 stores attachment bytes in RustFS. Local Compose already runs `rustfs/rustfs:1.0.5`. Production keys must not reuse the local `donna` / `donna-local-secret` values.
- Ticket 007 added `.woodpecker/release.yaml`. The image step skips publish until `deploy/Dockerfile` exists, and the deploy step skips until `scripts/ci-deploy.sh` exists. Fill those in. Image publish uses the existing `registry_user` and `registry_token` secrets. Add tag-only Woodpecker secrets `deploy_ssh_key`, `deploy_host`, `deploy_user` and `deploy_path` for the VPS.
- Ticket 008 serves the built web app from the Go process when `web/dist` or `DONNA_WEB_DIST` is present. The production image must build `web/` and make that directory available to the binary.
