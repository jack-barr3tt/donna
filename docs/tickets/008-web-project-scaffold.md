# 008: Web project scaffold

- **Phase:** 1, Foundations
- **Status:** done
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
- The app has no per-integration code. Later screens render actions, pure-action results and context from `display` fields. The iOS app follows the same rule.
- Vite proxies `/api` (or the API paths) to the local backend during development.
- Update the Makefile: `make web` runs the Vite dev server; `make dev` adds a `web` tmux window; `make generate` regenerates the backend and web clients. Update `DEV.md`.
- Production: `donna-web` serves the built static files and proxies `/api` to the api process.

## Out of scope

Capture and inbox (009). Approvals, clarifications, memory and follow-ups (later web tickets).

## Acceptance criteria

- [x] `npm ci && npm run lint && npm run build` succeeds in `web/`.
- [x] `make dev` shows `server` and `web` windows; the settings screen saves a key and reports a successful connection against the local backend.
- [x] The production build is served separately from the api process, which serves the HTTP API under `/api`.

## Notes

- Ticket 007 left the Woodpecker checks workflow without web steps. Add `npm ci && npm run lint && npm run build` in `web/` to `.woodpecker/checks.yaml` on pull requests and `main`. Verify user-visible web changes with the Cursor browser tool.
- The TypeScript client is `web/src/api/generated.ts`, generated with Orval (`npm run generate` in `web/`). `make generate` regenerates that file and `backend/api/gen.go`. CI fails if the committed client is stale. The UI uses Flowbite React with a plain serif theme, sharp corners, TanStack Router with the route table in `web/src/router.tsx`, TanStack Query, oxlint and TypeScript 7.
- The web app uses the page origin. Vite proxies `/api` to `http://127.0.0.1:8080`. Test connection calls `GET /api/health` and `GET /api/sync/pull`.
- The HTTP API is served under `/api`. API auth and API paths come from `api/openapi.yaml`. Ticket 010 builds `web/` into the `donna-web` image.
- CORS allows browser calls when a client uses a different origin.
