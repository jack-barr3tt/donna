# 003: Device auth and capture service

- **Phase:** 1, Foundations
- **Status:** done
- **Depends on:** 002
- **Spec:** §5.1, §5.2, §7

## Goal

Per-device API key authentication and a `captures` service that owns capture creation and status transitions, exposed through the simple capture endpoints.

## Scope

- API keys: `donna apikey create --name <device>` subcommand prints a random key once and stores its SHA-256 hash on a new `devices` row; `donna apikey revoke`. Bearer auth middleware on every route except `/health`; it records `last_seen_at`. Mount River UI under `/river` behind the same auth.
- `backend/captures/`: `Create` (insert capture, then either enqueue a `triage` job in the same transaction or set `awaiting_transcript` or `awaiting_attachments` per §5.2), `Dismiss`, `Requeue(note)`, `Retry`, and a single `transition` function that enforces the state machine in §5.2, sets and clears `resolved_at`, and rejects illegal transitions. Creation is idempotent on `id`.
- Capture creation enqueues a `triage` job. Ticket 016 runs the real pipeline on that queue.
- OpenAPI: `POST /captures` (body, source, captured_at, captured_tz, metadata; server generates the ID if absent), `GET /captures/{id}`, `POST /captures/{id}/retry`, `POST /devices` (register APNs token for the calling device). Regenerate and implement.
- `capture.requeue` notes need the synthetic clarification described in §5.2; until 022 exists, store the note in `metadata.notes[]` and add a note to ticket 022 to migrate it.

## Out of scope

Sync ops (005), attachments upload (006).

## Acceptance criteria

- [x] Requests without a valid key get 401; a revoked key stops working.
- [x] Table-driven tests cover every legal and illegal transition in §5.2, including `resolved_at` set on final states and cleared on requeue.
- [x] `POST /captures` twice with the same ID creates one capture and one job.
- [x] A voice capture with an empty body goes to `awaiting_transcript`; a capture listing image attachments not yet uploaded goes to `awaiting_attachments`; others enqueue triage.

## Notes

- River refuses `Start` until at least one worker is registered. Ticket 016 registers the triage worker and starts the client from `main.go`.
- `donna apikey revoke` takes `--id` or `--name` and sets `devices.revoked_at`. Spec §5.1 and §7 were updated.
- `POST /captures` accepts optional `attachments` (`kind`, `content_type`, optional `id`) so a capture can enter `awaiting_attachments` before ticket 006. Ticket 006 still owns upload and creating rows from `capture.create`.
- `GET /captures/{id}` returns the capture row with attachment metadata, triage rounds and actions. Pure-pass results and clarifications are added by later tickets.
- Requeue notes are stored as synthetic clarifications by ticket 022.
- River UI is mounted at `/river` behind the same bearer auth. The UI's own frontend does not send that header, so a browser needs a client that can add `Authorization: Bearer …`.
- HTTP errors use Fiber's `ErrorHandler`: handlers and auth middleware return `fiber.NewError`, and the handler writes the OpenAPI `{"error": "..."}` body. Unexpected errors are logged and returned as a generic 500.
- Ticket 023 replaces device API keys with account login, short-lived JWTs and refresh tokens.
