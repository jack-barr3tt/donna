# 026: Google Calendar

- **Phase:** 2, Agent loop and first tools
- **Status:** todo
- **Depends on:** 023, 022
- **Spec:** §8.5.4, §7 (Google OAuth), §11

## Goal

Donna can read and change events through Google's Calendar MCP server.

## Scope

- `auth: { type: google }` in `backend/tools/`: `GET /tools/google/start` and `/callback` (state parameter, offline access, required scopes), tokens in `tool_credentials`, automatic refresh. Client ID and secret from the environment. A "Connect" button beside the server in web Settings.
- Document creating the Google OAuth client in `deploy/README.md`.
- Allow-list: event reads as pure; create, update and delete as impure and `manual`. A `note` giving the calendar ID, time zone handling, and whether all-day end dates are exclusive.
- Put the working entry in `config.example.yaml`.
- Follow `docs/tools.md`. If the guide is wrong, incomplete or unclear for this server, update it in the same change.

## Out of scope

A Google Calendar REST client. Other Google services.

## Acceptance criteria

- [ ] OAuth tested with a fake token endpoint, including refresh on expiry and a revoked token shown as unhealthy.
- [ ] Creating, moving and deleting an event each work from a real capture, or are listed as pending with the user's steps.
- [ ] An all-day event across two days covers exactly those days.
- [ ] The weekend-visit example from spec §10 leads to a plan after at most one answer, or is listed as pending with the user's steps.
- [ ] The work follows `docs/tools.md`, and the guide is updated if it was wrong or unclear.

## Notes
