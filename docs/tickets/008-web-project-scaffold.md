# 008: Web project scaffold

- **Phase:** 1, Foundations
- **Status:** todo
- **Depends on:** 003, 004
- **Spec:** §2, §4, §12.1

## Goal

A TypeScript web app with a generated API client, settings, and a shell, ready for capture and the later screens. This is the first client. `make dev` runs it beside the backend.

## Scope

- `web/`: TypeScript, Vite and React. No GPL or AGPL dependencies.
- API client generated from `backend/openapi.yaml`. Document the generate command.
- Settings: server URL and API key. The key is a device key from `donna apikey create --name web`. Store it in `localStorage`. "Test connection" calls an authenticated route (or `/health` plus a trivial authenticated request).
- App shell: navigation with placeholder screens for Inbox, Approvals, Memory and Settings.
- The web app is online-first: it talks to the HTTP API. It has no local replica or outbox. Offline capture is added later with the iOS app.
- The app has no per-integration code. Later screens render actions, lookups and context from `display` fields. The iOS app follows the same rule.
- Vite proxies `/api` (or the API paths) to the local backend during development.
- Update the Makefile: `make web` runs the Vite dev server; `make dev` adds a `web` tmux window; `make generate` regenerates the backend and web clients. Update `DEV.md`.
- Production: the Go binary serves the built static files. If ticket 010 is already done, update the Dockerfile and deploy docs; otherwise leave a note on 010.

## Out of scope

Capture and inbox (009). Approvals, clarifications, memory and follow-ups (later web tickets).

## Acceptance criteria

- [ ] `npm ci && npm test && npm run build` succeeds in `web/`.
- [ ] `make dev` shows `server` and `web` windows; the settings screen saves a key and reports a successful connection against the local backend.
- [ ] The production build is served by the Go process (or 010 is updated to do that).

## Notes

- Ticket 007 left the Woodpecker checks workflow without web steps. Add `npm ci && npm test && npm run build` in `web/` to `.woodpecker/checks.yaml` on pull requests and `main`.
